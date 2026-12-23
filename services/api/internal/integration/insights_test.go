package integration

import (
	"context"
	"errors"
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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/insights"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestInsightsEndToEnd(t *testing.T) {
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
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	gen := &fakeGen{}
	astore := assistant.NewPGStore(pool)
	mk := func(opt insights.Options) *httptest.Server {
		return httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
			Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
			Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
			Planner: planner.NewHandler(planner.NewPGStore(pool)), Insights: insights.NewHandler(insights.NewPGStore(pool), opt),
		}))
	}
	ts := mk(insights.Options{Generator: gen, Consent: astore.Consent, DailyLimit: 3})
	defer ts.Close()
	noAI := mk(insights.Options{})
	defer noAI.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}
	cNo := client{t: t, base: noAI.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "ins-a-"+suffix+"@example.com", "ins-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email, name string) (string, string) {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": name})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		var uid string
		if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, email).Scan(&uid); err != nil {
			t.Fatal(err)
		}
		return str(r, "access_token"), uid
	}
	tokA, uidA := register(emailA, "Alice")
	tokB, uidB := register(emailB, "Bob")
	call := func(cl client, want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := cl.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	I := func(p string) string { return "/insights" + p }

	for _, p := range []string{"/overview", "/path?subject_id=x", "/status"} {
		call(c, 401, "GET", I(p), "", nil)
	}
	call(c, 401, "POST", I("/explain"), "", nil)

	// --- a student with nothing gets honest guidance, not numbers ---
	o := call(c, 200, "GET", I("/overview"), tokB, nil)
	recs := list2(o, "recommendations")
	if len(list2(o, "subjects")) != 0 || len(recs) != 1 || recs[0].(map[string]any)["kind"] != "empty_bank" || o["totals"].(map[string]any)["accuracy"] != nil {
		t.Fatalf("empty overview: %v", o)
	}

	// --- seed student A ---
	subA := str(call(c, 201, "POST", "/academics/subjects", tokA, map[string]any{"name": "Data Structures", "semester": 3}), "id")
	subB := str(call(c, 201, "POST", "/academics/subjects", tokB, map[string]any{"name": "Biology", "semester": 3}), "id")
	call(c, 200, "POST", "/planner/topics", tokA, map[string]any{"subject_id": subA, "title": "Heaps", "difficulty": 3, "estimated_minutes": 45})
	topicID := str(call(c, 200, "GET", "/planner/topics", tokA, nil)["items"].([]any)[0].(map[string]any), "id")

	var counter int
	newQ := func(uid, sub, unit string) string {
		counter++
		var id string
		err := pool.QueryRow(ctx, `INSERT INTO questions (user_id, subject_id, unit, kind, prompt, model_answer)
			VALUES ($1::uuid, $2::uuid, $3, 'short', $4, 'x') RETURNING id::text`, uid, sub, unit, fmt.Sprintf("SECRET-PROMPT-%d", counter)).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// attempts puts one attempt per question in one new session, daysAgo days back.
	attempts := func(uid string, qs []string, correct int, daysAgo int) {
		var sid string
		if err := pool.QueryRow(ctx, `INSERT INTO practice_sessions (user_id) VALUES ($1::uuid) RETURNING id::text`, uid).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		for i, q := range qs {
			if _, err := pool.Exec(ctx, `INSERT INTO practice_session_questions (session_id, user_id, position, question_id) VALUES ($1::uuid,$2::uuid,$3,$4::uuid)`, sid, uid, i+1, q); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO question_attempts (user_id, session_id, question_id, self_correct, is_correct, seconds, created_at)
				VALUES ($1::uuid,$2::uuid,$3::uuid,$4,$4,10, now() - make_interval(days => $5))`, uid, sid, q, i < correct, daysAgo); err != nil {
				t.Fatal(err)
			}
		}
	}
	batch := func(sub, unit string, n int) []string {
		var ids []string
		for i := 0; i < n; i++ {
			ids = append(ids, newQ(uidA, sub, unit))
		}
		return ids
	}
	trees := batch(subA, "Trees", 10)
	attempts(uidA, trees, 3, 1) // 3/10 recently: weak
	graphs := batch(subA, "Graphs", 10)
	attempts(uidA, graphs[:5], 5, 20) // 5/5 three weeks ago
	attempts(uidA, graphs[5:], 2, 2)  // 2/5 this week: declining overall developing
	sorting := batch(subA, "Sorting", 6)
	attempts(uidA, sorting[:2], 2, 1) // only two attempts: not graded
	if _, err := pool.Exec(ctx, `INSERT INTO exams (user_id, subject_id, title, kind, starts_at) VALUES ($1::uuid,$2::uuid,'Midterm','midterm', now() + interval '4 days')`, uidA, subA); err != nil {
		t.Fatal(err)
	}
	for i, st := range []string{"done", "skipped", "planned"} {
		if _, err := pool.Exec(ctx, `INSERT INTO study_sessions (user_id, topic_id, on_date, start_time, end_time, minutes, status) VALUES ($1::uuid,$2::uuid, current_date - $3::int, '09:00','10:00',60,$4)`, uidA, topicID, i+2, st); err != nil {
			t.Fatal(err)
		}
	}
	var pid string
	if err := pool.QueryRow(ctx, `INSERT INTO coding_problems (user_id, title, statement) VALUES ($1::uuid,'Two sum','s') RETURNING id::text`, uidA).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	sub := func(verdict string) {
		if _, err := pool.Exec(ctx, `INSERT INTO coding_submissions (user_id, problem_id, problem_title, kind, language, source, status, verdict) VALUES ($1::uuid,$2::uuid,'Two sum','submit','python','x','done',$3)`, uidA, pid, verdict); err != nil {
			t.Fatal(err)
		}
	}
	sub("wrong_answer")
	sub("wrong_answer")
	sub("time_limit")
	sub("internal_error") // the judge's fault: must not count against the student

	// --- overview ---
	o = call(c, 200, "GET", I("/overview"), tokA, nil)
	tot := o["totals"].(map[string]any)
	if tot["attempts"] != 22.0 || tot["correct"] != 12.0 || tot["questions"] != 26.0 {
		t.Fatalf("totals: %v", tot)
	}
	subs := list2(o, "subjects")
	if len(subs) != 1 {
		t.Fatalf("subjects: %v", subs)
	}
	ds := subs[0].(map[string]any)
	byName := map[string]map[string]any{}
	for _, k := range ds["skills"].([]any) {
		m := k.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if byName["Trees"]["level"] != "weak" || byName["Graphs"]["level"] != "developing" || byName["Graphs"]["trend"] != "declining" || byName["Sorting"]["level"] != "not_enough_data" {
		t.Fatalf("skills: %v", byName)
	}
	if byName["Sorting"]["questions"] != 6.0 || byName["Sorting"]["attempts"] != 2.0 {
		t.Fatalf("an unattempted question must still count in the bank: %v", byName["Sorting"])
	}
	if ds["skills"].([]any)[0].(map[string]any)["name"] != "Trees" {
		t.Fatalf("weakest skill must come first: %v", ds["skills"])
	}
	if ds["next_exam"].(map[string]any)["days_left"] != 4.0 || ds["topics"].(map[string]any)["not_started"] != 1.0 {
		t.Fatalf("exam/topics: %v", ds)
	}
	cod := o["coding"].(map[string]any)
	if cod["problems"] != 1.0 || cod["solved"] != 0.0 || cod["submissions"] != 3.0 || cod["top_failure"] != "wrong_answer" {
		t.Fatalf("coding (judge errors must not count): %v", cod)
	}
	study := o["study"].(map[string]any)
	if study["done"] != 1.0 || study["skipped"] != 1.0 || study["missed"] != 1.0 || study["consistency"] == nil {
		t.Fatalf("study: %v", study)
	}
	kinds := []string{}
	for _, r := range list2(o, "recommendations") {
		kinds = append(kinds, r.(map[string]any)["kind"].(string))
	}
	first := list2(o, "recommendations")[0].(map[string]any)
	if first["kind"] != "weak_skill" || !strings.Contains(first["reason"].(string), "Midterm is in 4 days") || first["action"].(map[string]any)["subject_id"] != subA {
		t.Fatalf("first recommendation: %v (all: %v)", first, kinds)
	}
	for _, want := range []string{"declining", "coding_stuck", "consistency"} {
		found := false
		for _, k := range kinds {
			found = found || k == want
		}
		if !found {
			t.Errorf("missing %s in %v", want, kinds)
		}
	}

	// --- learning path ---
	p := call(c, 200, "GET", I("/path?subject_id="+subA), tokA, nil)
	steps := list2(p, "steps")
	if len(steps) < 3 || steps[0].(map[string]any)["kind"] != "study_topic" || steps[1].(map[string]any)["title"] != "Practise: Trees" || p["total_minutes"].(float64) < 45 {
		t.Fatalf("path: %v", p)
	}
	call(c, 422, "GET", I("/path"), tokA, nil)
	call(c, 422, "GET", I("/path?subject_id=nope"), tokA, nil)

	// --- isolation between students ---
	call(c, 404, "GET", I("/path?subject_id="+subA), tokB, nil) // B asking for A's subject
	call(c, 404, "GET", I("/path?subject_id="+subB), tokA, nil)
	ob := call(c, 200, "GET", I("/overview"), tokB, nil)
	if len(list2(ob, "subjects")) != 0 || ob["coding"].(map[string]any)["problems"] != 0.0 {
		t.Fatalf("B must see none of A's data: %v", ob)
	}

	// --- AI explanation: optional, consented, private, bounded ---
	call(cNo, 503, "POST", I("/explain"), tokA, nil) // no provider configured: the rest still works
	call(cNo, 200, "GET", I("/overview"), tokA, nil)
	if st := call(c, 200, "GET", I("/status"), tokA, nil); st["ai"] != true || st["consent"] != false || st["daily_remaining"] != 3.0 {
		t.Fatalf("status: %v", st)
	}
	call(c, 403, "POST", I("/explain"), tokA, nil) // no consent yet
	if n, _ := gen.snapshot(); n != 0 {
		t.Fatal("the model was called without consent")
	}
	if err := astore.SetConsent(ctx, uidA, true); err != nil {
		t.Fatal(err)
	}
	if err := astore.SetConsent(ctx, uidB, true); err != nil {
		t.Fatal(err)
	}
	call(c, 409, "POST", I("/explain"), tokB, nil) // nothing to explain
	gen.set("Trees need work first.", nil)
	ex := call(c, 200, "POST", I("/explain"), tokA, nil)
	if ex["text"] != "Trees need work first." || ex["model"] != "fake-model" || !strings.Contains(ex["notice"].(string), "can be wrong") {
		t.Fatalf("explain: %v", ex)
	}
	_, req := gen.snapshot()
	sent := req.System + req.Messages[0].Content
	if !strings.Contains(sent, "Trees") || !strings.Contains(sent, "Data Structures") {
		t.Fatalf("the model should get skill names and levels: %s", sent)
	}
	for _, secret := range []string{"SECRET-PROMPT", "Alice", emailA, "Two sum"} {
		if strings.Contains(sent, secret) {
			t.Fatalf("private text %q was sent to the AI provider", secret)
		}
	}
	gen.set("", errors.New("boom"))
	call(c, 502, "POST", I("/explain"), tokA, nil)
	gen.set("", assistant.ErrProviderBusy)
	call(c, 503, "POST", I("/explain"), tokA, nil)
	call(c, 429, "POST", I("/explain"), tokA, nil) // three uses (one ok, two failures) exhaust the daily limit of 3
	if n, _ := gen.snapshot(); n != 3 {
		t.Fatalf("provider calls: %d", n)
	}
	if st := call(c, 200, "GET", I("/status"), tokA, nil); st["daily_remaining"] != 0.0 {
		t.Fatalf("status after use: %v", st)
	}
	if st := call(c, 200, "GET", I("/status"), tokB, nil); st["daily_remaining"] != 3.0 {
		t.Fatalf("another student's quota must be separate: %v", st)
	}
}

func list2(m map[string]any, k string) []any { l, _ := m[k].([]any); return l }
