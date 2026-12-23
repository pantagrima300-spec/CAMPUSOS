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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestPracticeTimedRevisionProgress(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first so it runs after the user-deleting cleanup below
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(practice.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "prc-a-"+suffix+"@example.com", "prc-b-"+suffix+"@example.com"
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
	P := func(p string) string { return "/practice" + p }
	sub := str(call(201, "POST", "/academics/subjects", tokA, map[string]any{"name": "Operating Systems", "semester": 3}), "id")
	mk := func(prompt, unit string) string {
		return str(call(201, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "unit": unit, "kind": "short", "prompt": prompt, "model_answer": "m"}), "id")
	}
	q1, q2, q3, q4 := mk("one", "Unit 1"), mk("two", "Unit 1"), mk("three", "Unit 1"), mk("four", "Unit 2")

	// nothing attempted yet: empty but well-formed progress, no revision candidates
	pr := call(200, "GET", P("/progress"), tokA, nil)
	if o := pr["overall"].(map[string]any); o["attempts"] != 0.0 || o["accuracy"] != nil || o["needs_revision"] != 0.0 {
		t.Fatalf("empty progress: %v", o)
	}
	if len(pr["daily"].([]any)) != 30 {
		t.Fatalf("daily has %d days", len(pr["daily"].([]any)))
	}
	call(400, "GET", P("/progress?subject_id=nope"), tokA, nil)
	call(401, "GET", P("/progress"), "", nil)
	call(422, "POST", P("/sessions"), tokA, map[string]any{"needs_revision": true, "count": 5}) // nothing to revise yet

	// --- a timed session ---
	call(422, "POST", P("/sessions"), tokA, map[string]any{"time_limit_minutes": 181, "count": 5})
	s1 := call(201, "POST", P("/sessions"), tokA, map[string]any{"time_limit_minutes": 10, "count": 4, "order": "random"})
	sid := str(s1, "id")
	if s1["time_limit_seconds"] != 600.0 || s1["deadline"] == nil || s1["server_time"] == nil || s1["expired"] != false {
		t.Fatalf("timed session view: %v", s1)
	}
	if u := call(201, "POST", P("/sessions"), tokA, map[string]any{"count": 1}); u["time_limit_seconds"] != nil || u["deadline"] != nil {
		t.Fatalf("untimed session has a deadline: %v", u)
	}
	answer := func(want int, sess, qid string, right bool) {
		call(want, "POST", P("/sessions/"+sess+"/answers"), tokA, map[string]any{"question_id": qid, "self_correct": right, "seconds": 12})
	}
	answer(201, sid, q1, true)
	answer(201, sid, q2, false)
	answer(201, sid, q3, false)
	// the server clock ends the session: move its start 11 minutes back
	if _, err := pool.Exec(ctx, `UPDATE practice_sessions SET created_at = now() - interval '11 minutes' WHERE id = $1::uuid`, sid); err != nil {
		t.Fatal(err)
	}
	answer(409, sid, q4, true)
	ex := call(200, "GET", P("/sessions/"+sid), tokA, nil)
	if ex["expired"] != true {
		t.Fatalf("expired flag: %v", ex["expired"])
	}
	call(200, "POST", P("/sessions/"+sid+"/complete"), tokA, nil) // finishing is always allowed
	// within the grace period an answer still lands
	s2 := call(201, "POST", P("/sessions"), tokA, map[string]any{"time_limit_minutes": 1, "count": 1, "unit": "Unit 2"})
	sid2 := str(s2, "id")
	if _, err := pool.Exec(ctx, `UPDATE practice_sessions SET created_at = now() - interval '62 seconds' WHERE id = $1::uuid`, sid2); err != nil {
		t.Fatal(err)
	}
	answer(201, sid2, q4, true)

	// --- revise what you last got wrong ---
	if fx := call(200, "GET", P("/facets"), tokA, nil); fx["needs_revision"] != 2.0 {
		t.Fatalf("needs_revision facet: %v", fx["needs_revision"])
	}
	rev := call(201, "POST", P("/sessions"), tokA, map[string]any{"needs_revision": true, "count": 10})
	ids := map[string]bool{}
	for _, x := range rev["questions"].([]any) {
		ids[str(x.(map[string]any), "id")] = true
	}
	if len(ids) != 2 || !ids[q2] || !ids[q3] {
		t.Fatalf("revision session drew %v", ids)
	}
	// getting one right later removes it from the revision pool
	rid := str(rev, "id")
	answer(201, rid, q2, true)
	if fx := call(200, "GET", P("/facets"), tokA, nil); fx["needs_revision"] != 1.0 {
		t.Fatalf("needs_revision after revising: %v", fx["needs_revision"])
	}
	if n := len(list2(call(200, "GET", P("/questions"), tokA, nil), "items")); n != 4 {
		t.Fatalf("bank changed: %d", n)
	}

	// --- progress ---
	pr = call(200, "GET", P("/progress"), tokA, nil)
	o := pr["overall"].(map[string]any)
	if o["attempts"] != 5.0 || o["correct"] != 3.0 || o["accuracy"] != 60.0 || o["questions_attempted"] != 4.0 || o["currently_right"] != 3.0 || o["needs_revision"] != 1.0 || o["avg_seconds"] != 12.0 || o["active_days"] != 1.0 {
		t.Fatalf("overall: %v", o)
	}
	days := pr["daily"].([]any)
	if last := days[len(days)-1].(map[string]any); last["attempts"] != 5.0 {
		t.Fatalf("today: %v", last)
	}
	subs := pr["subjects"].([]any)
	if len(subs) != 1 || subs[0].(map[string]any)["bank"] != 4.0 || subs[0].(map[string]any)["needs_revision"] != 1.0 {
		t.Fatalf("subjects: %v", subs)
	}
	weak := pr["weak_units"].([]any)
	if len(weak) != 1 || str(weak[0].(map[string]any), "unit") != "Unit 1" || weak[0].(map[string]any)["accuracy"] != 50.0 {
		t.Fatalf("weak units (Unit 2 has too few attempts): %v", weak)
	}
	if !strings.Contains(str(pr, "statement"), "not a measure of verified knowledge") {
		t.Fatal("statement missing")
	}
	// filtering by subject, and isolation
	if o2 := call(200, "GET", P("/progress?subject_id="+sub), tokA, nil)["overall"].(map[string]any); o2["attempts"] != 5.0 {
		t.Fatalf("subject filter: %v", o2)
	}
	ob := call(200, "GET", P("/progress"), tokB, nil)["overall"].(map[string]any)
	if ob["attempts"] != 0.0 {
		t.Fatalf("B sees A's attempts: %v", ob)
	}
	if ob2 := call(200, "GET", P("/progress?subject_id="+sub), tokB, nil); len(ob2["subjects"].([]any)) != 0 {
		t.Fatalf("B reads A's subject: %v", ob2)
	}
	call(404, "GET", P("/sessions/"+sid), tokB, nil)
}

func TestTimedSessionsDownMigration(t *testing.T) {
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
	down, err := os.ReadFile("../../migrations/down/0016_timed_sessions.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'practice_sessions' AND column_name = 'time_limit_seconds'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("column remains: %d %v", n, err)
	}
}
