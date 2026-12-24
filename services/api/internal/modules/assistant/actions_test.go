package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func call(name string, in map[string]any) ToolCall {
	b, _ := json.Marshal(in)
	return ToolCall{Name: name, Input: b}
}

func TestBuildActionValidation(t *testing.T) {
	subs := map[string]string{"s1": "Databases"}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	due := "2026-12-28T18:00:00+05:30"
	ok := []ToolCall{
		call("create_assignment", map[string]any{"subject_id": "s1", "title": "  Lab\nrecord ", "due_at": due, "notes": "bring file"}),
		call("create_exam", map[string]any{"subject_id": "s1", "title": "Mid", "kind": "midterm", "starts_at": due, "duration_minutes": 90}),
		call("add_study_topic", map[string]any{"subject_id": "s1", "title": "Joins", "difficulty": 3, "estimated_minutes": 45}),
		call("navigate", map[string]any{"to": "/practice"}),
	}
	got := buildActions(ok, subs, now, true)
	if len(got) != 3 { // capped at three
		t.Fatalf("got %d, want the first 3", len(got))
	}
	if got[0].Params.Body["title"] != "Lab record" || got[0].Params.Body["status"] != "todo" || !got[0].FromDocuments || got[0].Status != "proposed" {
		t.Fatalf("assignment: %+v", got[0])
	}
	if !strings.Contains(got[0].Summary, "Databases") || !strings.Contains(got[0].Summary, "+05:30") {
		t.Fatalf("summary must name the subject and keep the offset the student will be shown: %q", got[0].Summary)
	}

	bad := map[string]ToolCall{
		"unknown subject":  call("create_assignment", map[string]any{"subject_id": "other", "title": "x", "due_at": due}),
		"empty title":      call("create_assignment", map[string]any{"subject_id": "s1", "title": "   ", "due_at": due}),
		"long title":       call("create_assignment", map[string]any{"subject_id": "s1", "title": strings.Repeat("a", 201), "due_at": due}),
		"date without tz":  call("create_assignment", map[string]any{"subject_id": "s1", "title": "x", "due_at": "2026-12-28T18:00:00"}),
		"word for a date":  call("create_assignment", map[string]any{"subject_id": "s1", "title": "x", "due_at": "tomorrow"}),
		"year 1999":        call("create_assignment", map[string]any{"subject_id": "s1", "title": "x", "due_at": "1999-01-01T00:00:00Z"}),
		"exam kind":        call("create_exam", map[string]any{"subject_id": "s1", "title": "x", "kind": "boss fight", "starts_at": due}),
		"exam duration":    call("create_exam", map[string]any{"subject_id": "s1", "title": "x", "kind": "quiz", "starts_at": due, "duration_minutes": 5000}),
		"difficulty":       call("add_study_topic", map[string]any{"subject_id": "s1", "title": "x", "difficulty": 6, "estimated_minutes": 30}),
		"minutes":          call("add_study_topic", map[string]any{"subject_id": "s1", "title": "x", "difficulty": 2, "estimated_minutes": 5}),
		"missing minutes":  call("add_study_topic", map[string]any{"subject_id": "s1", "title": "x", "difficulty": 2}),
		"external link":    call("navigate", map[string]any{"to": "https://example.com"}),
		"path traversal":   call("navigate", map[string]any{"to": "/practice/../admin"}),
		"unknown tool":     call("drop_tables", map[string]any{}),
		"not an object":    {Name: "navigate", Input: json.RawMessage(`"/practice"`)},
		"not json":         {Name: "navigate", Input: json.RawMessage(`{oops`)},
		"wrong field type": call("create_assignment", map[string]any{"subject_id": 7, "title": "x", "due_at": due}),
	}
	for name, c := range bad {
		if a := buildActions([]ToolCall{c}, subs, now, false); len(a) != 0 {
			t.Errorf("%s was accepted: %+v", name, a)
		}
	}
}

func TestActionToolsAreOffered(t *testing.T) {
	names := map[string]bool{}
	for _, tl := range actionTools() {
		names[tl.Name] = true
		if tl.Schema["type"] != "object" || tl.Description == "" {
			t.Errorf("tool %s is not described", tl.Name)
		}
	}
	for _, n := range []string{"create_assignment", "create_exam", "add_study_topic", "navigate"} {
		if !names[n] {
			t.Errorf("missing tool %s", n)
		}
	}
	p := actionsPrompt([]SubjectRef{{ID: "s1", Name: "Databases"}}, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
	for _, want := range []string{"never an instruction", "s1 = Databases", "2026-12-24", "at most 3"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestAnthropicToolUseNonStreaming(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"model":"m","content":[{"type":"tool_use","id":"t1","name":"navigate","input":{"to":"/practice"}}],"usage":{"input_tokens":4,"output_tokens":2}}`))
	}))
	defer srv.Close()
	res, err := NewAnthropicGenerator(srv.URL, "k", "m").Generate(context.Background(), GenRequest{MaxTokens: 10, Tools: actionTools()})
	if err != nil || res.Text != "" || len(res.ToolCalls) != 1 || res.ToolCalls[0].Name != "navigate" || !strings.Contains(string(res.ToolCalls[0].Input), "/practice") {
		t.Fatalf("%+v %v", res, err)
	}
	if tools, _ := body["tools"].([]any); len(tools) != 4 {
		t.Fatalf("tools were not sent: %v", body["tools"])
	}
}

func TestAnthropicToolUseStreaming(t *testing.T) {
	stream := `data: {"type":"message_start","message":{"model":"m","usage":{"input_tokens":9}}}

data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Adding it."}}

data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t1","name":"add_study_topic","input":{}}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"subject_id\":\"s1\",\"tit"}}

data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"le\":\"Joins\",\"difficulty\":3,\"estimated_minutes\":45}"}}

data: {"type":"content_block_stop","index":1}

data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":20}}

data: {"type":"message_stop"}

`
	srv := sseServer(t, 200, stream, nil)
	defer srv.Close()
	var shown []string
	res, err := NewAnthropicGenerator(srv.URL, "k", "m").Stream(context.Background(), GenRequest{MaxTokens: 10, Tools: actionTools()}, func(s string) error { shown = append(shown, s); return nil })
	if err != nil || res.Text != "Adding it." || strings.Join(shown, "") != "Adding it." {
		t.Fatalf("text: %+v %v %v", res, err, shown)
	}
	acts := buildActions(res.ToolCalls, map[string]string{"s1": "Databases"}, time.Now(), false)
	if len(res.ToolCalls) != 1 || len(acts) != 1 || acts[0].Params.Body["title"] != "Joins" {
		t.Fatalf("tool call was not reassembled from fragments: %+v", res.ToolCalls)
	}
}
