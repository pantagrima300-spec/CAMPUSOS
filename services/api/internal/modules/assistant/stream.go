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

type Streamer interface {
	Stream(ctx context.Context, req GenRequest, onDelta func(string) error) (GenResult, error)
}

func newStreamClient() *http.Client { return &http.Client{} }

const maxStreamLine = 1 << 20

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
		tools    = map[int]*toolAcc{}
		order    []int
	)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), maxStreamLine)
	for sc.Scan() {
		line := sc.Text()
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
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

func (h *Handler) askStream(w http.ResponseWriter, r *http.Request, uid string) {
	plan, ok := h.prepareAsk(w, r, uid)
	if !ok {
		return
	}
	rc := http.NewResponseController(w)

	_ = rc.SetWriteDeadline(time.Now().Add(streamWriteWindow))
	hdr := w.Header()
	hdr.Set("Content-Type", "text/event-stream")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := &sse{w: w, rc: rc}
	if err := out.send("start", map[string]any{"user_message": plan.user}); err != nil {
		plan.undo()
		return
	}
	fail := func(err error) {
		plan.undo()
		if r.Context().Err() != nil {
			return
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
				return nil
			}
			return out.send("delta", map[string]string{"text": t})
		}
		var res GenResult
		var err error
		if st, ok := h.gen.(Streamer); ok {
			res, err = st.Stream(gctx, req, emit)
		} else {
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
