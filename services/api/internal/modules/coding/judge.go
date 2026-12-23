package coding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// RunRequest and RunResponse mirror the code-runner's /v1/run contract.
type RunRequest struct {
	Language  string `json:"language"`
	Source    string `json:"source"`
	Stdin     string `json:"stdin"`
	TimeoutMS int    `json:"time_limit_ms"`
	MemoryMB  int    `json:"memory_mb"`
}

type RunResponse struct {
	Status   string `json:"status"` // ok, runtime_error, time_limit, memory_limit, output_limit, internal_error
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	TimeMS   int    `json:"time_ms"`
}

// Runner executes one program in the sandbox. The only implementation talks HTTP to services/code-runner.
type Runner interface {
	Run(ctx context.Context, r RunRequest) (RunResponse, error)
	Languages(ctx context.Context) ([]Language, error)
}

type HTTPRunner struct {
	base, token string
	client      *http.Client
}

func NewHTTPRunner(base, token string) *HTTPRunner {
	return &HTTPRunner{base: strings.TrimRight(base, "/"), token: token, client: &http.Client{Timeout: 2 * time.Minute}}
}

func (h *HTTPRunner) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("runner answered %d", resp.StatusCode)
	}
	return json.Unmarshal(data, out)
}

func (h *HTTPRunner) Run(ctx context.Context, r RunRequest) (RunResponse, error) {
	var out RunResponse
	return out, h.do(ctx, http.MethodPost, "/v1/run", r, &out)
}

func (h *HTTPRunner) Languages(ctx context.Context) ([]Language, error) {
	var out struct {
		Languages []Language `json:"languages"`
	}
	return out.Languages, h.do(ctx, http.MethodGet, "/v1/languages", nil, &out)
}

// verdictOf maps a runner status to a verdict. "ok" is not a verdict: the caller grades the output.
func verdictOf(status string) string {
	switch status {
	case "time_limit":
		return VTimeLimit
	case "memory_limit":
		return VMemoryLimit
	case "output_limit":
		return VOutputLimit
	case "runtime_error":
		return VRuntimeError
	default:
		return VInternalError
	}
}

// ErrInfrastructure marks a failure that is not the student's fault (runner down, sandbox could not start).
// The worker retries these instead of recording a verdict.
var ErrInfrastructure = errors.New("code execution is unavailable")

// Judge runs a claimed job through the runner and returns the final judgement.
func Judge(ctx context.Context, rn Runner, job *Job, beat func()) (Final, error) {
	if job.Kind == "run" {
		res, err := rn.Run(ctx, RunRequest{Language: job.Language, Source: job.Source, Stdin: job.Stdin, TimeoutMS: job.TimeLimitMS, MemoryMB: job.MemoryMB})
		if err != nil {
			return Final{}, fmt.Errorf("%w: %v", ErrInfrastructure, err)
		}
		if res.Status == "internal_error" {
			return Final{}, fmt.Errorf("%w: %s", ErrInfrastructure, clip(res.Stderr, 200))
		}
		v := VRan
		if res.Status != "ok" {
			v = verdictOf(res.Status)
		}
		return Final{Verdict: v, Total: 1, MaxTimeMS: res.TimeMS, Results: []Result{{
			Position: 1, Verdict: v, TimeMS: res.TimeMS, Stdout: clip(res.Stdout, 4000), Stderr: clip(res.Stderr, 2000), Input: clip(job.Stdin, 1000),
		}}}, nil
	}

	f := Final{Total: len(job.Tests)}
	failed := false
	for i, t := range job.Tests {
		r := Result{Position: i + 1, Input: clip(t.Input, 1000), Expected: clip(t.ExpectedOutput, 1000)}
		if failed {
			r.Verdict = VSkipped
			f.Results = append(f.Results, r)
			continue
		}
		beat()
		res, err := rn.Run(ctx, RunRequest{Language: job.Language, Source: job.Source, Stdin: t.Input, TimeoutMS: job.TimeLimitMS, MemoryMB: job.MemoryMB})
		if err != nil {
			return Final{}, fmt.Errorf("%w: %v", ErrInfrastructure, err)
		}
		if res.Status == "internal_error" {
			return Final{}, fmt.Errorf("%w: %s", ErrInfrastructure, clip(res.Stderr, 200))
		}
		r.TimeMS, r.Stdout, r.Stderr = res.TimeMS, clip(res.Stdout, 2000), clip(res.Stderr, 1500)
		switch {
		case res.Status != "ok":
			r.Verdict = verdictOf(res.Status)
		case Equivalent(t.ExpectedOutput, res.Stdout):
			r.Verdict = VAccepted
			f.Passed++
		default:
			r.Verdict = VWrongAnswer
		}
		if res.TimeMS > f.MaxTimeMS {
			f.MaxTimeMS = res.TimeMS
		}
		if r.Verdict != VAccepted {
			failed = true
			f.Verdict = r.Verdict
		}
		f.Results = append(f.Results, r)
	}
	if f.Verdict == "" {
		f.Verdict = VAccepted
	}
	return f, nil
}

// Worker pulls queued submissions and judges them. Run starts n goroutines and returns when ctx ends.
type Worker struct {
	Store  Store
	Runner Runner
	Log    *slog.Logger
	N      int
	wake   chan struct{}
}

func NewWorker(s Store, r Runner, log *slog.Logger, n int) *Worker {
	return &Worker{Store: s, Runner: r, Log: log, N: n, wake: make(chan struct{}, 16)}
}

// Notify tells idle workers that something was queued.
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	done := make(chan struct{}, w.N)
	for i := 0; i < w.N; i++ {
		go func() {
			w.loop(ctx)
			done <- struct{}{}
		}()
	}
	for i := 0; i < w.N; i++ {
		<-done
	}
}

func (w *Worker) loop(ctx context.Context) {
	for ctx.Err() == nil {
		job, err := w.Store.Claim(ctx)
		if err != nil {
			if ctx.Err() == nil {
				w.Log.Error("claim submission", slog.String("err", err.Error()))
			}
		}
		if job == nil || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-w.wake:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		w.process(ctx, job)
	}
}

func (w *Worker) process(ctx context.Context, job *Job) {
	f, err := Judge(ctx, w.Runner, job, func() { _ = w.Store.Heartbeat(ctx, job.ID) })
	if err != nil {
		w.Log.Warn("judging failed", slog.String("submission", job.ID), slog.String("err", err.Error()))
		// Put it back for another try; Claim gives up after a few attempts and records an internal error.
		if rerr := w.Store.Release(context.WithoutCancel(ctx), job.ID); rerr != nil {
			w.Log.Error("release submission", slog.String("err", rerr.Error()))
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
		return
	}
	if err := w.Store.Finish(context.WithoutCancel(ctx), job, f); err != nil {
		w.Log.Error("save judgement", slog.String("submission", job.ID), slog.String("err", err.Error()))
	}
}
