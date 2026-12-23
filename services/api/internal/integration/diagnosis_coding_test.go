package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestCodingDiagnosis(t *testing.T) {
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
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Diagnosis: diagnosis.NewHandler(diagnosis.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "dc-a-"+suffix+"@example.com", "dc-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	var uid string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	call := func(want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return id
	}
	prob := one(`INSERT INTO coding_problems (user_id, title, statement) VALUES ($1::uuid, 'Sum of numbers', 'Add them') RETURNING id::text`, uid)
	now := time.Now()
	submit := func(ago time.Duration, verdict string, passed, total int) string {
		return one(`INSERT INTO coding_submissions (user_id, problem_id, problem_title, kind, language, source, status, verdict, passed, total, created_at)
VALUES ($1::uuid, $2::uuid, 'Sum of numbers', 'submit', 'python', 'print(1)', 'done', $3, $4, $5, $6) RETURNING id::text`, uid, prob, verdict, passed, total, now.Add(-ago))
	}
	result := func(sub string, pos int, verdict, stdout, stderr, input, expected string) {
		if _, err := pool.Exec(ctx, `INSERT INTO coding_results (submission_id, user_id, position, verdict, stdout, stderr, input, expected) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)`,
			sub, uid, pos, verdict, stdout, stderr, input, expected); err != nil {
			t.Fatal(err)
		}
	}
	h := time.Hour
	crash1 := submit(5*h, "runtime_error", 0, 1)
	result(crash1, 1, "runtime_error", "", "Traceback (most recent call last):\n  File \"/tmp/main.py\", line 3, in <module>\n    print(totl)\nNameError: name 'totl' is not defined\n", "1 2", "3")
	crash2 := submit(4*h, "runtime_error", 0, 1)
	result(crash2, 1, "runtime_error", "", "Traceback (most recent call last):\n  File \"/tmp/main.py\", line 3, in <module>\n    print(totl)\nNameError: name 'totl' is not defined\n", "1 2", "3")
	edge := submit(3*h, "wrong_answer", 2, 3)
	result(edge, 1, "accepted", "6", "", "1 2 3", "6")
	result(edge, 2, "accepted", "9", "", "4 5", "9")
	result(edge, 3, "wrong_answer", "0", "", "", "EXPECTED-ZERO-INPUT")
	crash3 := submit(2*h, "runtime_error", 0, 1)
	result(crash3, 1, "runtime_error", "", "NameError: name 'totl' is not defined\n", "1 2", "3")
	ok := submit(h, "accepted", 3, 3)
	run := one(`INSERT INTO coding_submissions (user_id, kind, language, source, status, verdict) VALUES ($1::uuid, 'run', 'python', 'print(1)', 'done', 'ran') RETURNING id::text`, uid)

	call(401, "GET", "/diagnosis/coding/recent", "", nil)
	call(404, "GET", "/diagnosis/coding/"+edge, tokB, nil)
	call(404, "PUT", "/diagnosis/coding/"+edge+"/feedback", tokB, map[string]any{"verdict": "agree"})
	call(404, "GET", "/diagnosis/coding/not-a-uuid", tokA, nil)
	call(404, "GET", "/diagnosis/coding/"+run, tokA, nil) // "run" submissions are not judged
	if r := call(200, "GET", "/diagnosis/coding/recent", tokB, nil); len(objs(r, "items")) != 0 {
		t.Fatalf("B sees A's submissions: %v", r)
	}

	// The third NameError in a row: the repeat is noted, and the line number comes from the traceback.
	r := call(200, "GET", "/diagnosis/coding/"+crash2, tokA, nil)
	sub, _ := r["submission"].(map[string]any)
	d, _ := sub["diagnosis"].(map[string]any)
	if str(d, "primary") != "runtime_error" || str(d, "label") != "likely" {
		t.Fatalf("crash diagnosis: %v", d)
	}
	if ev := fmt.Sprint(objs(d, "hypotheses")[0]["evidence"]); !strings.Contains(ev, "NameError on line 3") || !strings.Contains(ev, "second attempt in a row") {
		t.Fatalf("evidence: %s", ev)
	}

	// Progressive hints: levels 1 and 2 never carry a test; level 3 carries the student's own failing test.
	hint := func(sid string, lvl int) map[string]any {
		r := call(200, "GET", fmt.Sprintf("/diagnosis/coding/%s?hint=%d", sid, lvl), tokA, nil)
		h, _ := r["hint"].(map[string]any)
		return h
	}
	for lvl := 1; lvl <= 2; lvl++ {
		h := hint(edge, lvl)
		if h["test"] != nil || strings.Contains(fmt.Sprint(h), "EXPECTED-ZERO-INPUT") {
			t.Fatalf("level %d leaks the test: %v", lvl, h)
		}
	}
	h3 := hint(edge, 3)
	tv, _ := h3["test"].(map[string]any)
	if str(tv, "expected_output") != "EXPECTED-ZERO-INPUT" || h3["has_next"] != false {
		t.Fatalf("level 3: %v", h3)
	}
	sub, _ = call(200, "GET", "/diagnosis/coding/"+edge, tokA, nil)["submission"].(map[string]any)
	if dd, _ := sub["diagnosis"].(map[string]any); str(dd, "primary") != "edge_case_failure" {
		t.Fatalf("edge diagnosis: %v", dd)
	}
	call(422, "GET", "/diagnosis/coding/"+edge+"?hint=4", tokA, nil)
	call(409, "GET", "/diagnosis/coding/"+ok+"?hint=1", tokA, nil)
	if s, _ := call(200, "GET", "/diagnosis/coding/"+ok, tokA, nil)["submission"].(map[string]any); s["diagnosis"] != nil {
		t.Fatalf("accepted submission diagnosed: %v", s)
	}

	// Feedback.
	call(409, "PUT", "/diagnosis/coding/"+ok+"/feedback", tokA, map[string]any{"verdict": "agree"})
	call(422, "PUT", "/diagnosis/coding/"+edge+"/feedback", tokA, map[string]any{"verdict": "agree", "corrected_category": "logic_error"})
	call(422, "PUT", "/diagnosis/coding/"+edge+"/feedback", tokA, map[string]any{"verdict": "disagree", "corrected_category": "careless_slip"})
	call(200, "PUT", "/diagnosis/coding/"+edge+"/feedback", tokA, map[string]any{"verdict": "disagree", "corrected_category": "logic_error"})
	sub, _ = call(200, "GET", "/diagnosis/coding/"+edge, tokA, nil)["submission"].(map[string]any)
	if f, _ := sub["feedback"].(map[string]any); str(f, "verdict") != "disagree" || str(f, "shown_category") != "edge_case_failure" {
		t.Fatalf("feedback: %v", sub["feedback"])
	}

	// Recent excludes accepted and run submissions; patterns respect the minimum.
	if items := objs(call(200, "GET", "/diagnosis/coding/recent", tokA, nil), "items"); len(items) != 4 {
		t.Fatalf("recent: %d", len(items))
	}
	p := call(200, "GET", "/diagnosis/coding/patterns", tokA, nil)
	cats := objs(p, "categories")
	if p["failed_submissions"].(float64) != 4 || len(cats) != 1 || str(cats[0], "category") != "runtime_error" || cats[0]["count"].(float64) != 3 {
		t.Fatalf("patterns: %v", p)
	}
	if rep := objs(p, "problems_failed_repeatedly"); len(rep) != 1 || rep[0]["failures"].(float64) != 4 {
		t.Fatalf("repeated problems: %v", rep)
	}
	// Deleting the submission removes its feedback.
	if _, err := pool.Exec(ctx, `DELETE FROM coding_submissions WHERE id = $1::uuid`, edge); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM coding_diagnosis_feedback WHERE submission_id = $1::uuid`, edge).Scan(&n); err != nil || n != 0 {
		t.Fatalf("feedback not cascaded: %d %v", n, err)
	}
}
