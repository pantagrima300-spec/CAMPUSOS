package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	// ErrNotConfigured means no AI provider is configured; the feature that needs it is unavailable.
	ErrNotConfigured = errors.New("ai provider not configured")
	// ErrProviderBusy is a rate limit or overload at the provider (retry later).
	ErrProviderBusy = errors.New("ai provider is busy")
	// ErrProvider is any other provider failure. Its message never contains request or response bodies,
	// which hold the student's private text.
	ErrProvider = errors.New("ai provider request failed")
)

// Msg is one conversation turn sent to the model.
type Msg struct {
	Role    string `json:"role"` // user | assistant
	Content string `json:"content"`
}

type GenRequest struct {
	System    string
	Messages  []Msg
	MaxTokens int
	Tools     []Tool // optional: actions the model may propose (it never runs them)
}

// Tool describes one action the model may propose. Schema is a JSON Schema object for its input.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
}

// ToolCall is one proposal from the model. Input is untrusted JSON and is validated before anything is stored.
type ToolCall struct {
	Name  string
	Input json.RawMessage
}

type GenResult struct {
	Text         string
	Model        string
	InputTokens  int
	OutputTokens int
	ToolCalls    []ToolCall
}

// ToolCapable is implemented by generators that can return tool calls. Without it the assistant never
// offers actions.
type ToolCapable interface{ SupportsTools() bool }

// anthropicTools converts tool definitions to the Messages API shape.
func anthropicTools(ts []Tool) []map[string]any {
	out := make([]map[string]any, len(ts))
	for i, t := range ts {
		out[i] = map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Schema}
	}
	return out
}

func (g *AnthropicGenerator) SupportsTools() bool { return true }

// Generator produces text from a model. Implementations: AnthropicGenerator; tests use a fake.
type Generator interface {
	Generate(ctx context.Context, req GenRequest) (GenResult, error)
	Name() string
}

// Embedder turns texts into vectors. Implementations: OpenAIEmbedder (any OpenAI-compatible
// /embeddings endpoint). When none is configured retrieval is keyword-only.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Model() string
}

func newHTTPClient() *http.Client { return &http.Client{Timeout: 60 * time.Second} }

// doJSON posts body and decodes a JSON reply, mapping failures to the sentinel errors above.
func doJSON(ctx context.Context, c *http.Client, url string, headers map[string]string, body, out any) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return ErrProvider
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: network error", ErrProvider)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("%w: reading reply", ErrProvider)
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == 529:
		return ErrProviderBusy
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("%w: status %d", ErrProvider, resp.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: unreadable reply", ErrProvider)
	}
	return nil
}

// ---- Anthropic Messages API ----

type AnthropicGenerator struct {
	baseURL, apiKey, model string
	client                 *http.Client
}

func NewAnthropicGenerator(baseURL, apiKey, model string) *AnthropicGenerator {
	return &AnthropicGenerator{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, model: model, client: newHTTPClient()}
}

func (g *AnthropicGenerator) Name() string { return g.model }

func (g *AnthropicGenerator) Generate(ctx context.Context, r GenRequest) (GenResult, error) {
	body := map[string]any{"model": g.model, "max_tokens": r.MaxTokens, "system": r.System, "messages": r.Messages}
	if len(r.Tools) > 0 {
		body["tools"] = anthropicTools(r.Tools)
	}
	var reply struct {
		Model   string `json:"model"`
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		Usage struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		} `json:"usage"`
	}
	hdr := map[string]string{"x-api-key": g.apiKey, "anthropic-version": "2023-06-01"}
	if err := doJSON(ctx, g.client, g.baseURL+"/v1/messages", hdr, body, &reply); err != nil {
		return GenResult{}, err
	}
	var sb strings.Builder
	var calls []ToolCall
	for _, c := range reply.Content {
		switch c.Type {
		case "text":
			sb.WriteString(c.Text)
		case "tool_use":
			calls = append(calls, ToolCall{Name: c.Name, Input: c.Input})
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" && len(calls) == 0 {
		return GenResult{}, fmt.Errorf("%w: empty reply", ErrProvider)
	}
	model := reply.Model
	if model == "" {
		model = g.model
	}
	return GenResult{Text: text, Model: model, InputTokens: reply.Usage.In, OutputTokens: reply.Usage.Out, ToolCalls: calls}, nil
}

// ---- OpenAI-compatible embeddings ----

type OpenAIEmbedder struct {
	baseURL, apiKey, model string
	client                 *http.Client
}

func NewOpenAIEmbedder(baseURL, apiKey, model string) *OpenAIEmbedder {
	return &OpenAIEmbedder{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, model: model, client: newHTTPClient()}
}

func (e *OpenAIEmbedder) Model() string { return e.model }

const embedBatch = 64

func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatch {
		end := min(start+embedBatch, len(texts))
		var reply struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
		}
		hdr := map[string]string{}
		if e.apiKey != "" {
			hdr["Authorization"] = "Bearer " + e.apiKey
		}
		if err := doJSON(ctx, e.client, e.baseURL+"/embeddings", hdr, map[string]any{"model": e.model, "input": texts[start:end]}, &reply); err != nil {
			return nil, err
		}
		if len(reply.Data) != end-start {
			return nil, fmt.Errorf("%w: wrong number of embeddings", ErrProvider)
		}
		batch := make([][]float32, end-start)
		for _, d := range reply.Data {
			if d.Index < 0 || d.Index >= len(batch) || batch[d.Index] != nil || len(d.Embedding) == 0 {
				return nil, fmt.Errorf("%w: malformed embeddings", ErrProvider)
			}
			batch[d.Index] = d.Embedding
		}
		out = append(out, batch...)
	}
	dim := len(out[0])
	for _, v := range out {
		if len(v) != dim {
			return nil, fmt.Errorf("%w: inconsistent embedding size", ErrProvider)
		}
	}
	return out, nil
}
