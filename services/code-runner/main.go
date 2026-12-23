// Command code-runner executes untrusted student code in throwaway Docker containers.
//
// It holds no database or storage credentials and knows nothing about problems or test cases: the API
// sends one program and one input and gets back the output, exit status and measured time.
// The docker socket is root-equivalent on the host, so run this service on its own machine or VM,
// bound to a private interface, with a strong RUNNER_TOKEN. See docs/security.md.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"
)

type server struct {
	token string
	sb    *Sandbox
	slots chan struct{}
	log   *slog.Logger
}

func (s *server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) languages(w http.ResponseWriter, _ *http.Request) {
	out := make([]Language, 0, len(s.sb.Langs))
	for _, id := range []string{"python", "javascript"} {
		if l, ok := s.sb.Langs[id]; ok {
			out = append(out, l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"languages": out})
}

func (s *server) run(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxSourceBytes+MaxStdinBytes+4096)
	var j Job
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&j); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid job"})
		return
	}
	if err := j.Validate(s.sb.Langs); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-time.After(30 * time.Second):
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "runner is busy"})
		return
	case <-r.Context().Done():
		return
	}
	res := s.sb.Run(r.Context(), j)
	if res.Status == StatusInternalError {
		s.log.Warn("sandbox internal error", slog.String("language", j.Language), slog.String("detail", res.Stderr))
	}
	writeJSON(w, http.StatusOK, res)
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	token := os.Getenv("RUNNER_TOKEN")
	if len(token) < 32 {
		log.Error("RUNNER_TOKEN must be set to a random value of at least 32 characters")
		os.Exit(1)
	}
	addr := envOr("RUNNER_ADDR", "127.0.0.1:8090")
	conc, _ := strconv.Atoi(envOr("RUNNER_CONCURRENCY", "2"))
	if conc < 1 || conc > 16 {
		conc = 2
	}
	sb := &Sandbox{
		Docker: envOr("RUNNER_DOCKER_BIN", "docker"),
		Langs:  Languages(map[string]string{"python": os.Getenv("RUNNER_IMAGE_PYTHON"), "javascript": os.Getenv("RUNNER_IMAGE_JAVASCRIPT")}),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := sb.Cleanup(ctx); err != nil {
		log.Warn("could not clean up old containers (is docker running?)", slog.String("err", err.Error()))
	}
	s := &server{token: token, sb: sb, slots: make(chan struct{}, conc), log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /v1/languages", s.authed(s.languages))
	mux.HandleFunc("POST /v1/run", s.authed(s.run))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 3 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Info("code-runner listening", slog.String("addr", addr), slog.Int("concurrency", conc))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server failed", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
