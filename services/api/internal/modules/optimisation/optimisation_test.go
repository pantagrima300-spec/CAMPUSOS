package optimisation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

func valid() Input {
	return Input{Workload: "medium", Instances: 5, Repeats: 1, Evaluations: 200, Algorithms: []string{"ga"}}
}

func TestValidate(t *testing.T) {
	if f := valid().Validate(); len(f) != 0 {
		t.Fatalf("valid input rejected: %v", f)
	}
	cases := map[string]func(*Input){
		"workload":       func(i *Input) { i.Workload = "huge" },
		"instances":      func(i *Input) { i.Instances = 4 },
		"repeats":        func(i *Input) { i.Repeats = 6 },
		"evaluations":    func(i *Input) { i.Evaluations = 199 },
		"algorithms":     func(i *Input) { i.Algorithms = []string{"ga", "ga"} },
		"weights_preset": func(i *Input) { i.WeightsPreset = "nope" },
		"custom_weights": func(i *Input) { i.CustomWeights = &optlab.Weights{Coverage: -1} },
		"name":           func(i *Input) { i.Name = strings.Repeat("x", 81) },
	}
	for field, mut := range cases {
		in := valid()
		mut(&in)
		if f := in.Validate(); f[field] == "" {
			t.Errorf("%s: expected an error, got %v", field, f)
		}
	}
	in := valid()
	in.Algorithms = nil
	if in.Validate()["algorithms"] == "" {
		t.Error("empty algorithms accepted")
	}
	in = valid()
	in.Algorithms = []string{"greedy"}
	if in.Validate()["algorithms"] == "" {
		t.Error("greedy is not selectable")
	}
	in = valid()
	in.WeightsPreset = "equal"
	in.CustomWeights = &optlab.Weights{Coverage: 1}
	if in.Validate()["weights_preset"] == "" {
		t.Error("preset and custom weights together accepted")
	}
	in = valid()
	in.CustomWeights = &optlab.Weights{}
	if in.Validate()["custom_weights"] == "" {
		t.Error("all-zero weights accepted")
	}
	big := Input{Workload: "heavy", Instances: 20, Repeats: 5, Evaluations: 5000, Algorithms: SearchAlgorithms}
	if big.Validate()["evaluations"] == "" {
		t.Error("total evaluation cap not enforced")
	}
}

func TestConfigHashDeterministic(t *testing.T) {
	a, b := valid().Config(), valid().Config()
	if hashConfig(a) != hashConfig(b) {
		t.Fatal("hash differs for equal configs")
	}
	b.Instances++
	if hashConfig(a) == hashConfig(b) {
		t.Fatal("hash ignores config")
	}
	if a.Weights != "default" {
		t.Fatalf("default preset expected, got %q", a.Weights)
	}
}

func TestCSVRows(t *testing.T) {
	rep := optlab.Report{Config: optlab.Config{Workload: "light"}, Results: []optlab.AlgoResult{{Algorithm: "ga", Runs: 5, Convergence: []float64{0.1, 0.2}}}}
	for _, tb := range []string{"results", "paired", "convergence"} {
		rows, ok := CSVRows(rep, tb)
		if !ok || len(rows) == 0 {
			t.Fatalf("%s: no rows", tb)
		}
		w := len(rows[0])
		for _, r := range rows {
			if len(r) != w {
				t.Fatalf("%s: ragged row", tb)
			}
		}
	}
	if rows, _ := CSVRows(rep, "convergence"); len(rows) != 3 {
		t.Fatalf("convergence rows: %d", len(rows))
	}
	if _, ok := CSVRows(rep, "bogus"); ok {
		t.Fatal("unknown table accepted")
	}
}

type fakeStore struct {
	mu     sync.Mutex
	status map[string]string
	errMsg map[string]string
}

func newFake() *fakeStore {
	return &fakeStore{status: map[string]string{}, errMsg: map[string]string{}}
}
func (f *fakeStore) set(id, s, m string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status[id], f.errMsg[id] = s, m
}
func (f *fakeStore) get(id string) (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status[id], f.errMsg[id]
}
func (f *fakeStore) Create(context.Context, string, string, optlab.Config) (string, error) {
	return "", nil
}
func (f *fakeStore) Get(context.Context, string, string) (Experiment, error) {
	return Experiment{}, ErrNotFound
}
func (f *fakeStore) List(context.Context, string) ([]Summary, error) { return nil, nil }
func (f *fakeStore) Delete(context.Context, string, string) error    { return nil }
func (f *fakeStore) MarkRunning(_ context.Context, id string) error {
	f.set(id, "running", "")
	return nil
}
func (f *fakeStore) Finish(_ context.Context, id string, _ optlab.Report, _ Meta) error {
	f.set(id, "done", "")
	return nil
}
func (f *fakeStore) Fail(_ context.Context, id, m string) error { f.set(id, "failed", m); return nil }
func (f *fakeStore) FailStale(context.Context) (int64, error)   { return 0, nil }

func TestRunnerOutcomes(t *testing.T) {
	fs := newFake()
	r := NewRunner(context.Background(), fs)
	r.run = func(ctx context.Context, cfg optlab.Config) (optlab.Report, error) {
		switch cfg.Workload {
		case "boom":
			panic("kaboom")
		case "err":
			return optlab.Report{}, errors.New("bad")
		}
		return optlab.Report{Config: cfg}, nil
	}
	r.Submit("ok", optlab.Config{Workload: "light"})
	r.Submit("pan", optlab.Config{Workload: "boom"})
	r.Submit("er", optlab.Config{Workload: "err"})
	r.Wait()
	if s, _ := fs.get("ok"); s != "done" {
		t.Errorf("ok: %s", s)
	}
	if s, m := fs.get("pan"); s != "failed" || !strings.Contains(m, "crashed") {
		t.Errorf("panic: %s %s", s, m)
	}
	if s, _ := fs.get("er"); s != "failed" {
		t.Errorf("err: %s", s)
	}
}

func TestRunnerCancelAndShutdown(t *testing.T) {
	fs := newFake()
	base, stop := context.WithCancel(context.Background())
	r := NewRunner(base, fs)
	started := make(chan struct{}, 2)
	r.run = func(ctx context.Context, cfg optlab.Config) (optlab.Report, error) {
		started <- struct{}{}
		<-ctx.Done()
		return optlab.Report{}, ctx.Err()
	}
	r.Submit("a", optlab.Config{})
	r.Submit("b", optlab.Config{})
	<-started
	<-started
	r.Cancel("a") // deleted by the student: base is alive, so nothing is recorded
	time.Sleep(50 * time.Millisecond)
	if s, _ := fs.get("a"); s != "running" {
		t.Errorf("cancelled experiment should be left to the delete: %s", s)
	}
	stop() // server shutdown
	r.Wait()
	if s, m := fs.get("b"); s != "failed" || !strings.Contains(m, "server stopped") {
		t.Errorf("shutdown: %s %s", s, m)
	}
}

func TestRunnerConcurrencyCap(t *testing.T) {
	fs := newFake()
	r := NewRunner(context.Background(), fs)
	var mu sync.Mutex
	cur, peak := 0, 0
	r.run = func(ctx context.Context, cfg optlab.Config) (optlab.Report, error) {
		mu.Lock()
		cur++
		if cur > peak {
			peak = cur
		}
		mu.Unlock()
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		cur--
		mu.Unlock()
		return optlab.Report{}, nil
	}
	for i := 0; i < 6; i++ {
		r.Submit(string(rune('a'+i)), optlab.Config{})
	}
	r.Wait()
	if peak > MaxConcurrent {
		t.Fatalf("peak concurrency %d > %d", peak, MaxConcurrent)
	}
}
