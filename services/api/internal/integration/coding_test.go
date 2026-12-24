package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/coding"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// fakeRunner stands in for the sandbox: the source says what happens and the input is echoed upper-case.
// "BLOCK" waits until released, so queue limits can be tested without sleeping.
type fakeRunner struct {
	gate chan struct{}
	mu   sync.Mutex
	runs int
}

func (f *fakeRunner) Languages(context.Context) ([]coding.Language, error) {
	return []coding.Language{{ID: "python", Label: "Python 3"}, {ID: "javascript", Label: "JavaScript (Node.js)"}}, nil
}

func (f *fakeRunner) Run(ctx context.Context, r coding.RunRequest) (coding.RunResponse, error) {
	f.mu.Lock()
	f.runs++
	f.mu.Unlock()
	switch {
	case strings.Contains(r.Source, "BLOCK"):
		select {
		case <-f.gate:
		case <-ctx.Done():
			return coding.RunResponse{}, ctx.Err()
		}
	case strings.Contains(r.Source, "INFRA"):
		return coding.RunResponse{}, fmt.Errorf("connection refused")
	case strings.Contains(r.Source, "TLE"):
		return coding.RunResponse{Status: "time_limit", TimeMS: r.TimeoutMS}, nil
	case strings.Contains(r.Source, "CRASH"):
		return coding.RunResponse{Status: "runtime_error", ExitCode: 1, Stderr: "Traceback: boom"}, nil
	}
	return coding.RunResponse{Status: "ok", Stdout: strings.ToUpper(r.Stdin) + "\n", TimeMS: 7}, nil
}

func TestCodingEndToEnd(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
	store := coding.NewPGStore(pool)
	rn := &fakeRunner{gate: make(chan struct{})}
	worker := coding.NewWorker(store, rn, log, 2)
	workerDone := make(chan struct{})
	go func() { worker.Run(ctx); close(workerDone) }()

	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	mk := func(opt coding.Options) *httptest.Server {
		return httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
			Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
			Profile: profile.NewHandler(profile.NewPGStore(pool)), Coding: coding.NewHandler(store, opt).WithAudit(audit.PG(pool)),
		}))
	}
	ts := mk(coding.Options{Runner: rn, Notify: worker.Notify, MaxQueued: 2, DailyLimit: 1000})
	defer ts.Close()
	off := mk(coding.Options{}) // no runner configured
	defer off.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}
	cOff := client{t: t, base: off.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "code-a-"+suffix+"@example.com", "code-b-"+suffix+"@example.com"
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB)
	})
	register := func(email, name string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": name})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA, "Alice"), register(emailB, "Bob")
	call := func(want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	P := func(p string) string { return "/coding" + p }
	wait := func(tok, id string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(40 * time.Second)
		for time.Now().Before(deadline) {
			s := call(200, "GET", P("/submissions/"+id), tok, nil)
			if s["status"] == "done" {
				return s
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("submission %s never finished", id)
		return nil
	}

	for _, p := range []string{"/status", "/problems", "/submissions"} {
		call(401, "GET", P(p), "", nil)
	}
	if st := call(200, "GET", P("/status"), tokA, nil); st["enabled"] != true || len(st["languages"].([]any)) != 2 {
		t.Fatalf("status: %v", st)
	}
	codeOff, offStatus := cOff.do("GET", P("/status"), tokA, nil)
	if codeOff != 200 || offStatus["enabled"] != false || !strings.Contains(str(offStatus, "reason"), "not configured") {
		t.Fatalf("status without a runner: %d %v", codeOff, offStatus)
	}

	// --- problems ---
	prob := func(title string) map[string]any {
		return map[string]any{"title": title, "statement": "Print the input in capitals.", "tests": []any{
			map[string]any{"input": "abc", "expected_output": "ABC"}, map[string]any{"input": "hello world", "expected_output": "HELLO WORLD\n"},
		}}
	}
	call(422, "POST", P("/problems"), tokA, map[string]any{"title": "x", "statement": "y", "tests": []any{}})
	call(422, "POST", P("/problems"), tokA, map[string]any{"title": "", "statement": "y", "tests": []any{map[string]any{"input": "", "expected_output": "z"}}})
	call(400, "POST", P("/problems"), tokA, map[string]any{"title": "x", "bogus": 1})
	p1 := call(201, "POST", P("/problems"), tokA, prob("Shout"))
	pid := str(p1, "id")
	if len(p1["tests"].([]any)) != 2 || p1["solved"] != false || p1["time_limit_ms"] != 2000.0 {
		t.Fatalf("problem: %v", p1)
	}
	if n := len(list(call(200, "GET", P("/problems"), tokA, nil))); n != 1 {
		t.Fatalf("A sees %d problems", n)
	}
	// isolation
	if n := len(list(call(200, "GET", P("/problems"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's problems", n)
	}
	call(404, "GET", P("/problems/"+pid), tokB, nil)
	call(404, "PUT", P("/problems/"+pid), tokB, prob("Stolen"))
	call(404, "DELETE", P("/problems/"+pid), tokB, nil)
	call(404, "POST", P("/problems/"+pid+"/submissions"), tokB, map[string]any{"language": "python", "source": "print(1)"})
	call(404, "GET", P("/problems/not-a-uuid"), tokA, nil)

	upd := prob("Shout loudly")
	upd["time_limit_ms"] = 3000
	if u := call(200, "PUT", P("/problems/"+pid), tokA, upd); str(u, "title") != "Shout loudly" || u["time_limit_ms"] != 3000.0 {
		t.Fatalf("update: %v", u)
	}
	old := coding.MaxProblems
	coding.MaxProblems = 2
	call(201, "POST", P("/problems"), tokA, prob("Second"))
	call(409, "POST", P("/problems"), tokA, prob("Third"))
	coding.MaxProblems = old

	// --- no runner: refuse instead of queueing forever ---
	if code, out := cOff.do("POST", P("/runs"), tokA, map[string]any{"language": "python", "source": "print(1)"}); code != 503 {
		t.Fatalf("run without runner: %d %v", code, out)
	}
	var queued int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM coding_submissions WHERE user_id = (SELECT id FROM users WHERE email = $1)`, emailA).Scan(&queued)
	if queued != 0 {
		t.Fatalf("%d submissions queued with no runner", queued)
	}

	// --- submit: validation, accepted, wrong answer, time limit, crash ---
	sub := func(src string) string {
		out := call(202, "POST", P("/problems/"+pid+"/submissions"), tokA, map[string]any{"language": "python", "source": src})
		if out["status"] != "queued" || out["kind"] != "submit" || str(out, "problem_title") != "Shout loudly" {
			t.Fatalf("queued submission: %v", out)
		}
		return str(out, "id")
	}
	call(422, "POST", P("/problems/"+pid+"/submissions"), tokA, map[string]any{"language": "cobol", "source": "x"})
	call(422, "POST", P("/problems/"+pid+"/submissions"), tokA, map[string]any{"language": "python", "source": " "})
	call(422, "POST", P("/problems/"+pid+"/submissions"), tokA, map[string]any{"language": "python", "source": strings.Repeat("x", 16001)})

	ok := wait(tokA, sub("print(input().upper())"))
	if ok["verdict"] != "accepted" || ok["passed"] != 2.0 || ok["total"] != 2.0 || ok["max_time_ms"] != 7.0 || len(ok["results"].([]any)) != 2 {
		t.Fatalf("accepted: %v", ok)
	}
	if str(ok, "source") != "print(input().upper())" {
		t.Fatal("detail view should include the source")
	}
	if g := call(200, "GET", P("/problems/"+pid), tokA, nil); g["solved"] != true || g["attempts"] != 1.0 {
		t.Fatalf("solved flag: %v", g)
	}

	tle := wait(tokA, sub("TLE"))
	if tle["verdict"] != "time_limit" || tle["passed"] != 0.0 || tle["results"].([]any)[1].(map[string]any)["verdict"] != "skipped" {
		t.Fatalf("tle: %v", tle)
	}
	crash := wait(tokA, sub("CRASH"))
	if crash["verdict"] != "runtime_error" || !strings.Contains(str(crash["results"].([]any)[0].(map[string]any), "stderr"), "boom") {
		t.Fatalf("crash: %v", crash)
	}
	// a wrong answer: change the expected output so the echo no longer matches
	wrong := prob("Wrong")
	wrong["tests"] = []any{map[string]any{"input": "abc", "expected_output": "nope"}}
	wid := str(call(200, "PUT", P("/problems/"+pid), tokA, wrong), "id")
	wa := wait(tokA, str(call(202, "POST", P("/problems/"+wid+"/submissions"), tokA, map[string]any{"language": "python", "source": "x"}), "id"))
	r0 := wa["results"].([]any)[0].(map[string]any)
	if wa["verdict"] != "wrong_answer" || r0["expected"] != "nope" || r0["stdout"] != "ABC\n" || r0["input"] != "abc" {
		t.Fatalf("wrong answer: %v", wa)
	}

	// --- free run ---
	run := call(202, "POST", P("/runs"), tokA, map[string]any{"language": "javascript", "source": "x", "stdin": "hello"})
	var ran, submitted int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE action = 'code.run:javascript'), count(*) FILTER (WHERE action = 'code.submit:python')
		FROM audit_log WHERE user_id = (SELECT id FROM users WHERE email = $1)`, emailA).Scan(&ran, &submitted)
	if ran != 1 || submitted < 1 {
		t.Fatalf("code executions should be audited by kind and language only: run=%d submit=%d", ran, submitted)
	}
	if run["kind"] != "run" || run["problem_id"] != nil {
		t.Fatalf("run: %v", run)
	}
	done := wait(tokA, str(run, "id"))
	if done["verdict"] != "ran" || done["results"].([]any)[0].(map[string]any)["stdout"] != "HELLO\n" {
		t.Fatalf("run result: %v", done)
	}

	// --- history and isolation of submissions ---
	hist := list(call(200, "GET", P("/submissions?problem_id="+pid), tokA, nil))
	if len(hist) != 4 {
		t.Fatalf("history: %d", len(hist))
	}
	if hist[0].(map[string]any)["source"] != "" {
		t.Fatal("list view leaks source")
	}
	if n := len(list(call(200, "GET", P("/submissions"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's submissions", n)
	}
	call(404, "GET", P("/submissions/"+str(ok, "id")), tokB, nil)
	call(404, "DELETE", P("/submissions/"+str(ok, "id")), tokB, nil)

	// --- queue limit (2 waiting per student) ---
	b1 := str(call(202, "POST", P("/runs"), tokA, map[string]any{"language": "python", "source": "BLOCK"}), "id")
	b2 := str(call(202, "POST", P("/runs"), tokA, map[string]any{"language": "python", "source": "BLOCK"}), "id")
	call(429, "POST", P("/runs"), tokA, map[string]any{"language": "python", "source": "x"})
	call(202, "POST", P("/runs"), tokB, map[string]any{"language": "python", "source": "x"}) // B is not affected by A's queue
	call(409, "DELETE", P("/submissions/"+b1), tokA, nil)                                    // still waiting
	close(rn.gate)
	wait(tokA, b1)
	wait(tokA, b2)
	call(204, "DELETE", P("/submissions/"+b1), tokA, nil)
	call(404, "GET", P("/submissions/"+b1), tokA, nil)

	// --- infrastructure failure: retried, then closed with an internal error, never a wrong verdict ---
	inf := wait(tokA, str(call(202, "POST", P("/runs"), tokA, map[string]any{"language": "python", "source": "INFRA"}), "id"))
	if inf["verdict"] != "internal_error" || !strings.Contains(str(inf, "error"), "several tries") {
		t.Fatalf("infra: %v", inf)
	}

	// --- deleting a problem keeps its history ---
	call(204, "DELETE", P("/problems/"+pid), tokA, nil)
	kept := call(200, "GET", P("/submissions/"+str(ok, "id")), tokA, nil)
	if kept["problem_id"] != nil || str(kept, "problem_title") != "Shout loudly" || kept["verdict"] != "accepted" {
		t.Fatalf("history after deleting the problem: %v", kept)
	}

	// --- store-level checks: daily limit, stale-lock recovery, problem deleted before judging ---
	var uidA string
	_ = pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uidA)
	cancel() // stop the worker so it cannot race the direct Claim calls below
	<-workerDone
	var today int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM coding_submissions WHERE user_id = $1::uuid`, uidA).Scan(&today)
	if _, err := store.Enqueue(context.Background(), uidA, coding.NewSubmission{Kind: "run", Language: "python", Source: "x"}, 100, today); err != coding.ErrDailyLimit {
		t.Fatalf("daily limit: %v", err)
	}
	id, err := store.Enqueue(context.Background(), uidA, coding.NewSubmission{Kind: "run", Language: "python", Source: "x"}, 100, today+5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE coding_submissions SET status='running', attempts=1, locked_until = now() - interval '1 minute' WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	job, err := store.Claim(context.Background())
	if err != nil || job == nil || job.ID != id {
		t.Fatalf("stale lock was not reclaimed: %v %v", job, err)
	}
	var attempts int
	_ = pool.QueryRow(context.Background(), `SELECT attempts FROM coding_submissions WHERE id = $1::uuid`, id).Scan(&attempts)
	if attempts != 2 {
		t.Fatalf("attempts after reclaim: %d", attempts)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE coding_submissions SET status='queued', attempts=3 WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if job, err := store.Claim(context.Background()); err != nil || job != nil {
		t.Fatalf("a submission tried 3 times must not be claimed again: %v %v", job, err)
	}
	var verdict string
	_ = pool.QueryRow(context.Background(), `SELECT verdict FROM coding_submissions WHERE id = $1::uuid`, id).Scan(&verdict)
	if verdict != "internal_error" {
		t.Fatalf("verdict: %q", verdict)
	}
}
