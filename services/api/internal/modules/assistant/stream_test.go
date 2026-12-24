package assistant

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sseServer(t *testing.T, status int, body string, gotBody *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotBody != nil {
			b, _ := io.ReadAll(r.Body)
			*gotBody = string(b)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

const goodStream = `event: message_start
data: {"type":"message_start","message":{"model":"m-1","usage":{"input_tokens":21,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: ping
data: {"type":"ping"}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Mito"}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"chondria make ATP [1]."}}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":9}}

event: message_stop
data: {"type":"message_stop"}

`

func TestAnthropicStream(t *testing.T) {
	var sent string
	srv := sseServer(t, 200, goodStream, &sent)
	defer srv.Close()
	var pieces []string
	res, err := NewAnthropicGenerator(srv.URL, "k", "m-1").Stream(context.Background(), GenRequest{System: "s", Messages: []Msg{{Role: "user", Content: "q"}}, MaxTokens: 50},
		func(s string) error { pieces = append(pieces, s); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(pieces, "|") != "Mito|chondria make ATP [1]." || res.Text != "Mitochondria make ATP [1]." {
		t.Fatalf("pieces=%v res=%+v", pieces, res)
	}
	if res.Model != "m-1" || res.InputTokens != 21 || res.OutputTokens != 9 {
		t.Fatalf("usage: %+v", res)
	}
	if !strings.Contains(sent, `"stream":true`) {
		t.Fatalf("request did not ask for a stream: %s", sent)
	}
}

func TestAnthropicStreamFailures(t *testing.T) {
	g := func(srv *httptest.Server) *AnthropicGenerator { return NewAnthropicGenerator(srv.URL, "k", "m") }
	noop := func(string) error { return nil }
	cases := map[string]struct {
		status int
		body   string
		want   error
	}{
		"429":            {429, `{"error":"secret document text"}`, ErrProviderBusy},
		"500":            {500, `{"error":"secret document text"}`, ErrProvider},
		"overloaded":     {200, "data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\"}}\n\n", ErrProviderBusy},
		"other error":    {200, "data: {\"type\":\"error\",\"error\":{\"type\":\"api_error\"}}\n\n", ErrProvider},
		"ends early":     {200, strings.Split(goodStream, "event: message_delta")[0], ErrProvider},
		"garbage":        {200, "data: not json\n\n", ErrProvider},
		"empty answer":   {200, "data: {\"type\":\"message_stop\"}\n\n", ErrProvider},
		"only keepalive": {200, ": ping\n\n", ErrProvider},
	}
	for name, c := range cases {
		srv := sseServer(t, c.status, c.body, nil)
		_, err := g(srv).Stream(context.Background(), GenRequest{MaxTokens: 1}, noop)
		srv.Close()
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "secret document") {
			t.Errorf("%s: provider body leaked into the error", name)
		}
	}
}

func TestAnthropicStreamStopsWhenTheConsumerFails(t *testing.T) {
	srv := sseServer(t, 200, goodStream, nil)
	defer srv.Close()
	stop := errors.New("client went away")
	_, err := NewAnthropicGenerator(srv.URL, "k", "m").Stream(context.Background(), GenRequest{MaxTokens: 1}, func(string) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("got %v", err)
	}
}

func TestAnthropicStreamHonoursCancellation(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"type\":\"message_start\",\"message\":{\"model\":\"m\"}}\n\n"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done() // the provider keeps the stream open until the caller hangs up
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	_, err := NewAnthropicGenerator(srv.URL, "k", "m").Stream(ctx, GenRequest{MaxTokens: 1}, func(string) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}
