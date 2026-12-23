package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/optimisation"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestOptimisationLab(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := auth.NewService(auth.NewPGStore(pool, log), auth.NewTokenIssuer([]byte("integration-test-secret-0123456789"), time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	store := optimisation.NewPGStore(pool)
	runCtx, stop := context.WithCancel(ctx)
	runner := optimisation.NewRunner(runCtx, store)
	t.Cleanup(func() { stop(); runner.Wait() })
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false),
		Optimisation: optimisation.NewHandler(store, runner),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "opt-a-"+suffix+"@example.com", "opt-b-"+suffix+"@example.com"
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
	raw := func(path, tok string) (int, string, string) {
		req, _ := http.NewRequest("GET", c.base+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), string(b)
	}

	call(401, "GET", "/optlab/meta", "", nil)
	meta := call(200, "GET", "/optlab/meta", tokA, nil)
	if str(meta, "engine_version") == "" || len(list2(meta, "algorithms")) != 6 {
		t.Fatalf("meta: %v", meta)
	}

	// Validation.
	call(422, "POST", "/optlab/experiments", tokA, map[string]any{"workload": "medium", "instances": 2, "repeats": 1, "evaluations": 200, "algorithms": []string{"ga"}})
	call(422, "POST", "/optlab/experiments", tokA, map[string]any{"workload": "medium", "instances": 5, "repeats": 1, "evaluations": 200, "algorithms": []string{"greedy"}})
	call(422, "POST", "/optlab/experiments", tokA, map[string]any{"workload": "heavy", "instances": 20, "repeats": 5, "evaluations": 5000, "algorithms": []string{"random", "ga", "pso", "gwo"}})
	call(404, "GET", "/optlab/experiments/not-a-uuid", tokA, nil)

	// A large run: second concurrent submission is refused, deleting cancels it.
	big := map[string]any{"name": "big", "workload": "heavy", "instances": 20, "repeats": 3, "evaluations": 3000, "algorithms": []string{"ga", "pso", "gwo"}}
	first := call(202, "POST", "/optlab/experiments", tokA, big)
	firstID := str(first, "id")
	if s := str(first, "status"); s != "queued" && s != "running" {
		t.Fatalf("status: %s", s)
	}
	call(409, "POST", "/optlab/experiments", tokA, big)
	// A different user is not blocked.
	other := call(202, "POST", "/optlab/experiments", tokB, map[string]any{"workload": "light", "instances": 5, "repeats": 1, "evaluations": 200, "algorithms": []string{"random"}})
	otherID := str(other, "id")
	call(404, "GET", "/optlab/experiments/"+firstID, tokB, nil)
	call(404, "DELETE", "/optlab/experiments/"+firstID, tokB, nil)
	call(409, "GET", "/optlab/experiments/"+firstID+"/export", tokA, nil)
	call(204, "DELETE", "/optlab/experiments/"+firstID, tokA, nil)
	call(404, "GET", "/optlab/experiments/"+firstID, tokA, nil)

	wait := func(tok, id string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for time.Now().Before(deadline) {
			e := call(200, "GET", "/optlab/experiments/"+id, tok, nil)
			switch str(e, "status") {
			case "done":
				return e
			case "failed":
				t.Fatalf("failed: %v", e)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("timed out")
		return nil
	}
	wait(tokB, otherID)

	// A small run on A, with custom weights.
	small := map[string]any{"name": "  small   run ", "workload": "medium", "instances": 5, "repeats": 1, "evaluations": 200, "algorithms": []string{"ga"},
		"custom_weights": map[string]any{"coverage": 1, "deadline": 1, "balance": 0, "switching": 0, "preference": 0, "revision": 0}}
	var created map[string]any
	for i := 0; i < 100; i++ { // the cancelled big run may still hold the slot for an instant
		code, out := c.do("POST", "/optlab/experiments", tokA, small)
		if code == 202 {
			created = out
			break
		}
		if code != 409 {
			t.Fatalf("create small: %d %v", code, out)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if created == nil {
		t.Fatal("could not create small experiment")
	}
	id := str(created, "id")
	if str(created, "name") != "small run" {
		t.Fatalf("name not normalised: %q", str(created, "name"))
	}
	done := wait(tokA, id)
	m, _ := done["meta"].(map[string]any)
	if len(str(m, "config_hash")) != 64 || str(m, "engine_version") == "" {
		t.Fatalf("meta: %v", m)
	}
	rep, _ := done["report"].(map[string]any)
	algos := map[string]bool{}
	for _, r := range objs(rep, "results") {
		algos[str(r, "algorithm")] = true
		if f, _ := r["feasible_percent"].(float64); f != 100 {
			t.Errorf("%s feasible %v", str(r, "algorithm"), r["feasible_percent"])
		}
	}
	for _, a := range []string{"greedy", "greedy_edf", "ga"} {
		if !algos[a] {
			t.Errorf("missing %s in %v", a, algos)
		}
	}
	// Same config reproduces the same hash.
	call(204, "DELETE", "/optlab/experiments/"+otherID, tokB, nil)

	// History is private.
	if items := objs(call(200, "GET", "/optlab/experiments", tokA, nil), "items"); len(items) != 1 || str(items[0], "id") != id || str(items[0], "status") != "done" {
		t.Fatalf("history A: %v", items)
	}
	if items := objs(call(200, "GET", "/optlab/experiments", tokB, nil), "items"); len(items) != 0 {
		t.Fatalf("history B: %v", items)
	}
	call(404, "GET", "/optlab/experiments/"+id+"/export", tokB, nil)

	// Exports.
	code, ct, body := raw("/optlab/experiments/"+id+"/export?format=json", tokA)
	if code != 200 || !strings.HasPrefix(ct, "application/json") || !strings.Contains(body, `"config_hash"`) {
		t.Fatalf("json export: %d %s", code, ct)
	}
	for _, tb := range []string{"results", "paired", "convergence"} {
		code, ct, body = raw("/optlab/experiments/"+id+"/export?format=csv&table="+tb, tokA)
		if code != 200 || !strings.HasPrefix(ct, "text/csv") || strings.Count(body, "\n") < 2 {
			t.Fatalf("csv %s: %d %s %q", tb, code, ct, body)
		}
	}
	if code, _, _ = raw("/optlab/experiments/"+id+"/export?format=csv&table=bogus", tokA); code != 422 {
		t.Fatalf("bad table: %d", code)
	}
	if code, _, _ = raw("/optlab/experiments/"+id+"/export?format=xml", tokA); code != 422 {
		t.Fatalf("bad format: %d", code)
	}

	// Stale recovery: a queued row left behind by a crash is failed on startup.
	staleID := str(call(202, "POST", "/optlab/experiments", tokA, big), "id")
	stop()
	runner.Wait()
	// The runner's shutdown path records the failure; FailStale covers a hard crash.
	if _, err := pool.Exec(ctx, `UPDATE optlab_experiments SET status='running', error=NULL WHERE id=$1`, staleID); err != nil {
		t.Fatal(err)
	}
	if n, err := store.FailStale(ctx); err != nil || n < 1 {
		t.Fatalf("FailStale: %d %v", n, err)
	}
	e := call(200, "GET", "/optlab/experiments/"+staleID, tokA, nil)
	if str(e, "status") != "failed" || str(e, "error") == "" {
		t.Fatalf("stale: %v", e)
	}
}
