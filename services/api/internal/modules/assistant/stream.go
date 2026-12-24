package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

// Streamer is implemented by generators that can deliver the answer piece by piece. onDelta is called with
// each new piece of text, in order; if it returns an error the stream is abandoned with that error. The
// returned GenResult holds the complete text and usage, as Generate does.
type Streamer interface {
	Stream(ctx context.Context, req GenRequest, onDelta func(string) error) (GenResult, error)
}

// streamClient has no overall timeout: a stream can legitimately run for a minute or more, so its lifetime
// is bounded by the request context instead.
func newStreamClient() *http.Client { return &http.Client{} }

// maxStreamLine bounds one SSE line from the provider; a longer one is treated as a broken stream.
const maxStreamLine = 1 << 20

// Stream calls the Anthropic Messages API with stream=true and parses its server-sent events.
func (g *AnthropicGenerator) Stream(ctx context.Context, r GenRequest, onDelta func(string) error) (GenResult, error) {
	payload := map[string]any{"model": g.model, "max_tokens": r.MaxTokens, "system": r.System, "messages": r.Messages, "stream": true}
	if len(r.Tools) > 0 {
		payload["tools"] = anthropicTools(r.Tools)
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return GenResult{}, ErrProvider
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/v1/messages", bytes.NewReader(buf))
	if err != nil {
		return GenResult{}, ErrProvider
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("x-api-key", g.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := newStreamClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return GenResult{}, ctx.Err()
		}
		return GenResult{}, fmt.Errorf("%w: network error", ErrProvider)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 529:
		return GenResult{}, ErrProviderBusy
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return GenResult{}, fmt.Errorf("%w: status %d", ErrProvider, resp.StatusCode)
	}

	type toolAcc struct {
		name string
		json strings.Builder
	}
	var (
		sb       strings.Builder
		res      GenResult
		finished bool
		tools    = map[int]*toolAcc{} // tool_use blocks by index; their input arrives as JSON fragments
		order    []int
	)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), maxStreamLine)
	for sc.Scan() {
		line := sc.Text()
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue // "event:" names, comments and blank separators carry nothing we need
		}
		var ev struct {
			Type  string `json:"type"`
			Index int    `json:"index"`
			Block struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
				JSON string `json:"partial_json"`
			} `json:"delta"`
			Message struct {
				Model string `json:"model"`
				Usage struct {
					In int `json:"input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage struct {
				Out int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(data)), &ev); err != nil {
			return GenResult{}, fmt.Errorf("%w: unreadable stream", ErrProvider)
		}
		switch ev.Type {
		case "message_start":
			res.Model, res.InputTokens = ev.Message.Model, ev.Message.Usage.In
		case "content_block_start":
			if ev.Block.Type == "tool_use" {
				tools[ev.Index] = &toolAcc{name: ev.Block.Name}
				order = append(order, ev.Index)
			}
		case "content_block_delta":
			if ev.Delta.Type == "input_json_delta" {
				if t := tools[ev.Index]; t != nil && t.json.Len() < 64<<10 {
					t.json.WriteString(ev.Delta.JSON)
				}
			}
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				sb.WriteString(ev.Delta.Text)
				if err := onDelta(ev.Delta.Text); err != nil {
					return GenResult{}, err
				}
			}
		case "message_delta":
			if ev.Usage.Out > 0 {
				res.OutputTokens = ev.Usage.Out
			}
		case "error":
			if ev.Error.Type == "overloaded_error" || ev.Error.Type == "rate_limit_error" {
				return GenResult{}, ErrProviderBusy
			}
			return GenResult{}, fmt.Errorf("%w: stream error", ErrProvider)
		case "message_stop":
			finished = true
		}
		if finished {
			break
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return GenResult{}, ctx.Err()
		}
		return GenResult{}, fmt.Errorf("%w: reading stream", ErrProvider)
	}
	if !finished {
		if ctx.Err() != nil {
			return GenResult{}, ctx.Err()
		}
		return GenResult{}, fmt.Errorf("%w: stream ended early", ErrProvider)
	}
	res.Text = strings.TrimSpace(sb.String())
	for _, i := range order {
		t := tools[i]
		in := strings.TrimSpace(t.json.String())
		if in == "" {
			in = "{}"
		}
		res.ToolCalls = append(res.ToolCalls, ToolCall{Name: t.name, Input: json.RawMessage(in)})
	}
	if res.Text == "" && len(res.ToolCalls) == 0 {
		return GenResult{}, fmt.Errorf("%w: empty reply", ErrProvider)
	}
	if res.Model == "" {
		res.Model = g.model
	}
	return res, nil
}

// ---- the streaming endpoint ----

// sse writes server-sent events and flushes each one so the browser sees it at once.
type sse struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (s *sse) send(event string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return err
	}
	return s.rc.Flush()
}

// askStream is ask with the answer delivered as it is written:
//
//	event: start  {user_message}
//	event: delta  {text}              (zero or more; raw model text, not yet checked)
//	event: done   {user_message, assistant_message, dropped_citations}
//	event: error  {code, message}
//
// The streamed text is a draft. Citation markers are checked against the supplied sources only once the
// answer is complete, so the client must replace the draft with assistant_message from "done". If the
// student stops the request (or the stream fails) nothing is saved, the question is removed and it does
// not count towards the daily limit.
func (h *Handler) askStream(w http.ResponseWriter, r *http.Request, uid string) {
	plan, ok := h.prepareAsk(w, r, uid) // validation, quota and provider-availability errors are plain JSON responses
	if !ok {
		return
	}
	rc := http.NewResponseController(w)
	// The API's WriteTimeout (60 s) is shorter than a long answer; allow this response what the model call may take.
	_ = rc.SetWriteDeadline(time.Now().Add(streamWriteWindow))
	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-Accel-Buffering", "no") // ask proxies not to buffer
	w.WriteHeader(http.StatusOK)
	out := &sse{w: w, rc: rc}
	if err := out.send("start", map[string]any{"user_message": plan.user}); err != nil {
		plan.undo()
		return
	}
	fail := func(err error) {
		plan.undo()
		if r.Context().Err() != nil {
			return // the student left or pressed Stop: nobody to tell
		}
		e := &httpx.Error{Status: 502, Code: "ai_error", Message: "the AI provider could not answer; try again"}
		var he *httpx.Error
		switch {
		case errors.Is(err, ErrProviderBusy):
			e = &httpx.Error{Status: 503, Code: "ai_busy", Message: "the AI provider is busy; try again in a minute"}
		case errors.As(err, &he):
			e = he
		case errors.Is(err, context.DeadlineExceeded):
			e = &httpx.Error{Status: 504, Code: "ai_timeout", Message: "the AI provider took too long; try again"}
		default:
			h.log.Warn("assistant stream failed", "err", err.Error())
		}
		_ = out.send("error", map[string]string{"code": e.Code, "message": e.Message})
	}

	var ans answer
	if plan.insufficient {
		ans = answer{msg: plan.insufficientMessage(), shown: plan.srcViews}
	} else {
		gctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		req := GenRequest{System: plan.sys, Messages: plan.msgs, MaxTokens: plan.maxTokens, Tools: plan.tools}
		emit := func(t string) error {
			if plan.toolOnly {
				return nil // text is discarded in actions-only mode, so it is never shown as a draft
			}
			return out.send("delta", map[string]string{"text": t})
		}
		var res GenResult
		var err error
		if st, ok := h.gen.(Streamer); ok {
			res, err = st.Stream(gctx, req, emit)
		} else { // a generator that cannot stream still works: the whole answer arrives as one piece
			if res, err = h.gen.Generate(gctx, req); err == nil && res.Text != "" {
				err = emit(res.Text)
			}
		}
		if err != nil {
			fail(err)
			return
		}
		ans = plan.finish(res)
	}
	am, err := h.persist(r, uid, plan, ans)
	if err != nil {
		plan.undo()
		code, text := "server_error", "could not save the answer; try again"
		if errors.Is(err, ErrBadRef) {
			code, text = "source_changed", "a source document changed while answering; ask again"
		}
		_ = out.send("error", map[string]string{"code": code, "message": text})
		return
	}
	_ = out.send("done", askOut{UserMessage: plan.user, AssistantMessage: am, DroppedCitations: ans.dropped})
}

const streamWriteWindow = 3 * time.Minute
