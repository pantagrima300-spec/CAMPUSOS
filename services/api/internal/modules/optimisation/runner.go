package optimisation

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

// Runner executes experiments in the background with a global concurrency cap. Each experiment's context is
// cancelled by Cancel (when the student deletes it) or when the server shuts down.
type Runner struct {
	store   Store
	base    context.Context
	sem     chan struct{}
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
	run     func(ctx context.Context, cfg optlab.Config) (optlab.Report, error)
}

func NewRunner(base context.Context, s Store) *Runner {
	return &Runner{store: s, base: base, sem: make(chan struct{}, MaxConcurrent), cancels: map[string]context.CancelFunc{}, run: optlab.RunCtx}
}

func (r *Runner) Submit(id string, cfg optlab.Config) {
	ctx, cancel := context.WithCancel(r.base)
	r.mu.Lock()
	r.cancels[id] = cancel
	r.mu.Unlock()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			cancel()
			r.mu.Lock()
			delete(r.cancels, id)
			r.mu.Unlock()
		}()
		defer func() {
			if p := recover(); p != nil {
				_ = r.store.Fail(context.Background(), id, fmt.Sprintf("the experiment crashed: %v", p))
			}
		}()
		select {
		case r.sem <- struct{}{}:
			defer func() { <-r.sem }()
		case <-ctx.Done():
			r.stopped(id, ctx)
			return
		}
		bg := context.Background()
		if err := r.store.MarkRunning(bg, id); err != nil {
			return
		}
		t0 := time.Now()
		rep, err := r.run(ctx, cfg)
		switch {
		case ctx.Err() != nil:
			r.stopped(id, ctx)
		case err != nil:
			_ = r.store.Fail(bg, id, "The experiment could not run: "+err.Error())
		default:
			if err := r.store.Finish(bg, id, rep, buildMeta(cfg, rep, time.Since(t0))); err != nil {
				_ = r.store.Fail(bg, id, "The result could not be saved.")
			}
		}
	}()
}

// stopped records a server shutdown; if the student deleted the experiment the row is already gone and the
// update matches nothing.
func (r *Runner) stopped(id string, ctx context.Context) {
	if r.base.Err() != nil {
		_ = r.store.Fail(context.Background(), id, "The server stopped before this experiment finished. Run it again.")
	}
}

func (r *Runner) Cancel(id string) {
	r.mu.Lock()
	c := r.cancels[id]
	r.mu.Unlock()
	if c != nil {
		c()
	}
}

// Wait blocks until every submitted experiment has finished (used by tests and graceful shutdown).
func (r *Runner) Wait() { r.wg.Wait() }
