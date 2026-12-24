package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/learning"
	lwire "github.com/AgrimaPant/campusos/services/api/internal/modules/learning/wire"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestLearningGoals(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false),
		Learning: learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(adaptive.NewPGStore(pool)),
			lwire.Mistakes(diagnosis.NewPGStore(pool))).WithGoals(learning.NewPGGoals(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "goal-a-"+suffix+"@example.com", "goal-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	var uidA, uidB string
	for email, dst := range map[string]*string{emailA: &uidA, emailB: &uidB} {
		if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, email).Scan(dst); err != nil {
			t.Fatal(err)
		}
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}

	today := time.Now().UTC()
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	find := func(tok, id string) map[string]any {
		t.Helper()
		for _, g := range objs(call(200, "GET", "/learning/goals", tok, nil), "items") {
			if str(g, "id") == id {
				return g
			}
		}
		return nil
	}

	call(401, "GET", "/learning/goals", "", nil)
	if l := call(200, "GET", "/learning/goals", tokA, nil); len(objs(l, "items")) != 0 || str(l, "statement") == "" || len(objs(l, "kinds")) != 3 {
		t.Fatalf("a new student has no goals: %v", l)
	}

	sub := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'Maths', 2) RETURNING id::text`, uidA)
	for i, st := range []string{"done", "done", "in_progress", "not_started"} {
		exec(`INSERT INTO topics (user_id, subject_id, title, status) VALUES ($1::uuid, $2::uuid, $3, $4)`, uidA, sub, fmt.Sprintf("T%d", i), st)
	}
	foreignSub := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'B subject', 1) RETURNING id::text`, uidB)

	// Validation, with the field named.
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "predict_marks", "target": 1, "due_date": day(5)})
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "topics_done", "subject_id": sub, "target": 5, "due_date": day(5)})        // only 4 topics
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "topics_done", "subject_id": foreignSub, "target": 1, "due_date": day(5)}) // not A's subject
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "study_minutes", "target": 60, "due_date": day(-1)})
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "practice_days", "target": 99, "due_date": day(5)})
	call(400, "POST", "/learning/goals", tokA, "not json")

	// Topics goal: two of four topics are done today, so 2 of 3 is 66%.
	tg := call(201, "POST", "/learning/goals", tokA, map[string]any{"kind": "topics_done", "subject_id": sub, "title": "  Finish Maths  ", "target": 3, "due_date": day(30)})
	if tg["progress"] != 2.0 || tg["percent"] != 66.0 || tg["remaining"] != 1.0 || tg["status"] != "active" || tg["title"] != "Finish Maths" || str(tg, "subject_name") != "Maths" {
		t.Fatalf("topics goal: %v", tg)
	}
	tgID := str(tg, "id")

	// Practice-days goal counts distinct UTC days with answers inside the range, not answers and not days outside it.
	sess := one(`INSERT INTO practice_sessions (user_id) VALUES ($1::uuid) RETURNING id::text`, uidA)
	pg := call(201, "POST", "/learning/goals", tokA, map[string]any{"kind": "practice_days", "target": 3, "start_date": day(-6), "due_date": day(7)})
	for i, off := range []int{-1, -1, -3, -20} { // two answers one day ago, one three days ago, one before the goal began
		q := one(`INSERT INTO questions (user_id, subject_id, kind, prompt, model_answer) VALUES ($1::uuid, $3::uuid, 'short', $2, 'm') RETURNING id::text`, uidA, fmt.Sprintf("q%d", i), sub)
		exec(`INSERT INTO question_attempts (user_id, session_id, question_id, is_correct, created_at) VALUES ($1::uuid, $2::uuid, $3::uuid, true, $4)`,
			uidA, sess, q, today.AddDate(0, 0, off))
	}
	if g := find(tokA, str(pg, "id")); g["progress"] != 2.0 || g["remaining"] != 1.0 {
		t.Fatalf("practice days should be 2 (three answers on two in-range days; the old one is excluded): %v", g)
	}

	// Study-minutes goal sums only sessions marked done, dated inside the range.
	topic := one(`SELECT id::text FROM topics WHERE user_id = $1::uuid AND title = 'T0'`, uidA)
	mg := call(201, "POST", "/learning/goals", tokA, map[string]any{"kind": "study_minutes", "target": 100, "due_date": day(10)})
	for _, s := range []struct {
		off    int
		mins   int
		status string
	}{{0, 40, "done"}, {1, 30, "done"}, {2, 60, "planned"}, {3, 20, "skipped"}, {-5, 90, "done"}} { // only 40 + 30 count
		exec(`INSERT INTO study_sessions (user_id, topic_id, on_date, start_time, end_time, minutes, status) VALUES ($1::uuid, $2::uuid, $3::date, '09:00', '10:00', $4, $5)`,
			uidA, topic, day(s.off), s.mins, s.status)
	}
	if g := find(tokA, str(mg, "id")); g["progress"] != 70.0 || g["remaining"] != 30.0 {
		t.Fatalf("study minutes should be 70: %v", g)
	}
	// Progress follows the underlying data: finish a topic and the goal moves without anyone typing a number.
	exec(`UPDATE topics SET status = 'done' WHERE user_id = $1::uuid AND title = 'T2'`, uidA)
	if g := find(tokA, tgID); g["progress"] != 3.0 || g["status"] != "met" {
		t.Fatalf("goal should be met after the third topic is done: %v", g)
	}

	// Update changes the title, target and due date only; validation applies.
	up := call(200, "PUT", "/learning/goals/"+tgID, tokA, map[string]any{"title": "Maths", "target": 4, "due_date": day(40)})
	if up["target"] != 4.0 || up["status"] != "active" || up["kind"] != "topics_done" {
		t.Fatalf("update: %v", up)
	}
	call(422, "PUT", "/learning/goals/"+tgID, tokA, map[string]any{"title": "x", "target": 5, "due_date": day(40)})
	call(422, "PUT", "/learning/goals/"+tgID, tokA, map[string]any{"title": "x", "target": 2, "due_date": day(-2)})

	// Isolation: B sees none of A's goals and cannot read, change or delete them (404, like a missing id).
	if l := call(200, "GET", "/learning/goals", tokB, nil); len(objs(l, "items")) != 0 {
		t.Fatalf("B sees A's goals: %v", l)
	}
	call(404, "PUT", "/learning/goals/"+tgID, tokB, map[string]any{"title": "x", "target": 1, "due_date": day(5)})
	call(404, "DELETE", "/learning/goals/"+tgID, tokB, nil)
	call(404, "DELETE", "/learning/goals/not-a-uuid", tokA, nil)
	if find(tokA, tgID) == nil {
		t.Fatal("B's delete attempt removed A's goal")
	}

	// A missed goal: a due date in the past is rejected on create, so age one directly and check the status.
	exec(`UPDATE learning_goals SET start_date = $2::date, due_date = $3::date WHERE id = $1::uuid`, str(mg, "id"), day(-10), day(-1))
	if g := find(tokA, str(mg, "id")); g["status"] != "missed" || g["days_left"] != 0.0 {
		t.Fatalf("a goal past its date and short of its target is missed: %v", g)
	}
	// Editing the title of a missed goal does not force a new date.
	call(200, "PUT", "/learning/goals/"+str(mg, "id"), tokA, map[string]any{"title": "retry", "target": 100, "due_date": day(-1)})

	// Delete; deleting a subject removes its goal (cascade); the 20-goal limit holds.
	call(204, "DELETE", "/learning/goals/"+str(pg, "id"), tokA, nil)
	call(404, "DELETE", "/learning/goals/"+str(pg, "id"), tokA, nil)
	exec(`DELETE FROM subjects WHERE id = $1::uuid`, sub)
	if find(tokA, tgID) != nil {
		t.Fatal("deleting a subject should delete its goals")
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM learning_goals WHERE user_id = $1::uuid`, uidA).Scan(&n)
	for i := n; i < learning.MaxGoals; i++ {
		call(201, "POST", "/learning/goals", tokA, map[string]any{"kind": "study_minutes", "target": 10, "due_date": day(5)})
	}
	call(422, "POST", "/learning/goals", tokA, map[string]any{"kind": "study_minutes", "target": 10, "due_date": day(5)})
}
