package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// streamGen is a scripted streaming model: it emits pieces, then either finishes, fails, or waits to be cancelled.
type streamGen struct {
	mu        sync.Mutex
	pieces    []string
	err       error
	hang      bool // after the first piece, wait until the request is cancelled
	cancelled chan struct{}
	calls     int
}

func (g *streamGen) Name() string { return "stream-model" }
func (g *streamGen) Generate(ctx context.Context, r assistant.GenRequest) (assistant.GenResult, error) {
	return g.Stream(ctx, r, func(string) error { return nil })
}
func (g *streamGen) Stream(ctx context.Context, _ assistant.GenRequest, on func(string) error) (assistant.GenResult, error) {
	g.mu.Lock()
	g.calls++
	pieces, err, hang := g.pieces, g.err, g.hang
	g.mu.Unlock()
	var all strings.Builder
	for i, p := range pieces {
		if e := on(p); e != nil {
			return assistant.GenResult{}, e
		}
		all.WriteString(p)
		if hang && i == 0 {
			<-ctx.Done()
			close(g.cancelled)
			return assistant.GenResult{}, ctx.Err()
		}
	}
	if err != nil {
		return assistant.GenResult{}, err
	}
	return assistant.GenResult{Text: all.String(), Model: "stream-model", InputTokens: 7, OutputTokens: 4}, nil
}
func (g *streamGen) script(pieces []string, err error, hang bool) {
	g.mu.Lock()
	g.pieces, g.err, g.hang, g.cancelled = pieces, err, hang, make(chan struct{})
	g.mu.Unlock()
}

type sseEvent struct {
	Name string
	Data map[string]any
}

func readEvents(t *testing.T, body io.Reader) []sseEvent {
	t.Helper()
	var out []sseEvent
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64<<10), 4<<20)
	var name string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			var d map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &d); err != nil {
				t.Fatalf("bad event data %q: %v", line, err)
			}
			out = append(out, sseEvent{name, d})
		}
	}
	return out
}

func TestAssistantStreaming(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := auth.NewService(auth.NewPGStore(pool, log), auth.NewTokenIssuer([]byte("integration-test-secret-0123456789"), time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	gen := &streamGen{}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health:    health.New(pool, "it"),
		Auth:      auth.NewHandler(svc, false),
		Catalog:   catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:   profile.NewHandler(profile.NewPGStore(pool)),
		Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Assistant: assistant.NewHandler(assistant.NewPGStore(pool), log, assistant.Options{Generator: gen, Embedder: fakeEmb{}, DailyLimit: 12, MinSimilarity: 0.5, AskBurst: 100, UploadBurst: 100}),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "st-a-"+suffix+"@example.com", "st-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	call := func(want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	call(204, "PUT", "/assistant/consent", tokA, nil)
	call(204, "PUT", "/assistant/consent", tokB, nil)

	// A document for Alice so answers can be grounded.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "cells.txt")
	_, _ = part.Write([]byte("Mitochondria are the powerhouse of the cell. They produce ATP through respiration."))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.base+"/assistant/documents", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tokA)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var up map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&up)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d %v", resp.StatusCode, up)
	}
	docID := str(up, "id")
	conv := str(call(201, "POST", "/assistant/conversations", tokA, map[string]any{}), "id")
	conv2 := str(call(201, "POST", "/assistant/conversations", tokB, map[string]any{}), "id")

	stream := func(tok, convID string, body any, cancelCtx context.Context) (*http.Response, error) {
		b, _ := json.Marshal(body)
		if cancelCtx == nil {
			cancelCtx = context.Background()
		}
		rq, _ := http.NewRequestWithContext(cancelCtx, "POST", c.base+"/assistant/conversations/"+convID+"/messages/stream", bytes.NewReader(b))
		rq.Header.Set("Content-Type", "application/json")
		rq.Header.Set("Authorization", "Bearer "+tok)
		return http.DefaultClient.Do(rq)
	}
	messages := func(tok, convID string) int {
		return len(objs(call(200, "GET", "/assistant/conversations/"+convID, tok, nil), "messages"))
	}
	remaining := func(tok string) float64 {
		return call(200, "GET", "/assistant/status", tok, nil)["daily_remaining"].(float64)
	}
	ask := map[string]any{"content": "Where is ATP made by mitochondria?", "mode": "ask", "document_ids": []string{docID}}
	startRemaining := remaining(tokA)

	// 1. A normal answer: pieces arrive first as a draft, then "done" carries the checked final message.
	gen.script([]string{"Mitochondria produce ", "ATP [1] and [7]."}, nil, false)
	r, err := stream(tokA, conv, ask, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/event-stream") || r.Header.Get("Cache-Control") != "no-store" {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("stream headers: %d %v %s", r.StatusCode, r.Header, b)
	}
	evs := readEvents(t, r.Body)
	r.Body.Close()
	var names []string
	var draft strings.Builder
	for _, e := range evs {
		names = append(names, e.Name)
		if e.Name == "delta" {
			draft.WriteString(e.Data["text"].(string))
		}
	}
	if strings.Join(names, ",") != "start,delta,delta,done" {
		t.Fatalf("events: %v", names)
	}
	if draft.String() != "Mitochondria produce ATP [1] and [7]." {
		t.Fatalf("draft: %q", draft.String())
	}
	done := evs[len(evs)-1].Data
	am := done["assistant_message"].(map[string]any)
	if strings.Contains(str(am, "content"), "[7]") || !strings.Contains(str(am, "content"), "[1]") || done["dropped_citations"].(float64) != 1 || str(am, "basis") != "grounded" {
		t.Fatalf("final message not reconciled: %v", done)
	}
	if len(objs(am, "sources")) != 1 || str(done, "user_message", "content") != "Where is ATP made by mitochondria?" {
		t.Fatalf("sources/user message: %v", done)
	}
	if messages(tokA, conv) != 2 || remaining(tokA) != startRemaining-1 {
		t.Fatalf("saved %d messages, remaining %v (start %v)", messages(tokA, conv), remaining(tokA), startRemaining)
	}

	// 2. The provider fails after some text: an error event, nothing saved, quota not used.
	gen.script([]string{"partial "}, assistant.ErrProviderBusy, false)
	r, _ = stream(tokA, conv, ask, nil)
	evs = readEvents(t, r.Body)
	r.Body.Close()
	last := evs[len(evs)-1]
	if last.Name != "error" || str(last.Data, "code") != "ai_busy" {
		t.Fatalf("failure events: %v", evs)
	}
	if messages(tokA, conv) != 2 || remaining(tokA) != startRemaining-1 {
		t.Fatalf("a failed stream left state behind: %d messages, %v remaining", messages(tokA, conv), remaining(tokA))
	}

	// 3. Nothing to ground on and general knowledge off: answered without calling the model.
	before := gen.calls
	r, _ = stream(tokB, conv2, map[string]any{"content": "What is entropy?", "mode": "ask"}, nil)
	evs = readEvents(t, r.Body)
	r.Body.Close()
	if gen.calls != before || evs[len(evs)-1].Name != "done" || str(evs[len(evs)-1].Data, "assistant_message", "basis") != "insufficient" {
		t.Fatalf("insufficient path: calls %d→%d events %v", before, gen.calls, evs)
	}

	// 4. Problems found before streaming starts are ordinary JSON errors, and conversations are private.
	for _, tc := range []struct {
		name string
		tok  string
		conv string
		body any
		want int
	}{
		{"empty question", tokA, conv, map[string]any{"content": "  "}, 422},
		{"bad mode", tokA, conv, map[string]any{"content": "x", "mode": "nope"}, 422},
		{"someone else's conversation", tokB, conv, ask, 404},
		{"someone else's document", tokB, conv2, ask, 422},
		{"no token", "", conv, ask, 401},
	} {
		r, _ := stream(tc.tok, tc.conv, tc.body, nil)
		var e map[string]any
		_ = json.NewDecoder(r.Body).Decode(&e)
		r.Body.Close()
		if r.StatusCode != tc.want || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: got %d %s %v, want %d JSON", tc.name, r.StatusCode, r.Header.Get("Content-Type"), e, tc.want)
		}
	}
	if messages(tokB, conv2) != 2 { // only the deterministic answer from case 3 (question + reply)
		t.Fatalf("bob's conversation: %d messages", messages(tokB, conv2))
	}

	// 5. The student presses Stop mid-answer: the model call is cancelled and nothing is kept or counted.
	gen.script([]string{"first piece ", "never sent"}, nil, true)
	cctx, cancel := context.WithCancel(ctx)
	r, err = stream(tokA, conv, ask, cctx)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() && !strings.Contains(sc.Text(), "first piece") {
	}
	cancel()
	r.Body.Close()
	select {
	case <-gen.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the model call was not cancelled when the client left")
	}
	deadline := time.Now().Add(5 * time.Second)
	for messages(tokA, conv) != 2 || remaining(tokA) != startRemaining-1 {
		if time.Now().After(deadline) {
			t.Fatalf("a stopped answer left state: %d messages, %v remaining", messages(tokA, conv), remaining(tokA))
		}
		time.Sleep(50 * time.Millisecond)
	}
}
