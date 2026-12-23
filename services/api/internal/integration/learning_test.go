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

func TestLearningProfile(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Learning: learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(adaptive.NewPGStore(pool)), lwire.Mistakes(diagnosis.NewPGStore(pool))),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "lp-a-"+suffix+"@example.com", "lp-b-"+suffix+"@example.com"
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

	sub := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'Maths', 2) RETURNING id::text`, uid)
	other := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'Empty subject', 1) RETURNING id::text`, uid)
	_ = other
	for i, st := range []string{"done", "in_progress", "not_started", "not_started"} {
		if _, err := pool.Exec(ctx, `INSERT INTO topics (user_id, subject_id, title, status) VALUES ($1::uuid, $2::uuid, $3, $4)`, uid, sub, fmt.Sprintf("Topic %d", i), st); err != nil {
			t.Fatal(err)
		}
	}
	day := 24 * time.Hour
	now := time.Now()
	sess := one(`INSERT INTO practice_sessions (user_id) VALUES ($1::uuid) RETURNING id::text`, uid)
	for i := 0; i < 12; i++ {
		q := one(`INSERT INTO questions (user_id, subject_id, kind, prompt, model_answer) VALUES ($1::uuid, $2::uuid, 'short', $3, 'm') RETURNING id::text`, uid, sub, fmt.Sprintf("Q%d", i))
		if _, err := pool.Exec(ctx, `INSERT INTO question_attempts (user_id, session_id, question_id, is_correct, created_at) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5)`,
			uid, sess, q, i < 9, now.Add(-time.Duration(i%3)*day)); err != nil {
			t.Fatal(err)
		}
	}
	topic := one(`SELECT id::text FROM topics WHERE user_id = $1::uuid AND title = 'Topic 0'`, uid)
	for i, st := range []string{"done", "done", "done", "done", "skipped"} {
		if _, err := pool.Exec(ctx, `INSERT INTO study_sessions (user_id, topic_id, on_date, start_time, end_time, minutes, status) VALUES ($1::uuid, $2::uuid, $3::date, '09:00', '10:00', 60, $4)`,
			uid, topic, now.Add(-time.Duration(i)*time.Hour*0).Format("2006-01-02"), st); err != nil {
			t.Fatal(err)
		}
	}

	call(401, "GET", "/learning/profile", "", nil)
	p := call(200, "GET", "/learning/profile", tokA, nil)
	subs := objs(p, "subjects")
	if len(subs) != 2 {
		t.Fatalf("subjects: %v", p["subjects"])
	}
	var maths, empty map[string]any
	for _, s := range subs {
		if str(s, "name") == "Maths" {
			maths = s
		} else {
			empty = s
		}
	}
	if maths["planner_done_percent"].(float64) != 25 || maths["practice_answers"].(float64) != 12 || maths["practice_accuracy_percent"].(float64) != 75 {
		t.Fatalf("maths: %v", maths)
	}
	if empty["planner_done_percent"] != nil || empty["practice_accuracy_percent"] != nil || str(empty, "accuracy_withheld_reason") == "" {
		t.Fatalf("empty subject reported something: %v", empty)
	}
	cons := p["consistency"].(map[string]any)
	if cons["active_days"].(float64) < 1 || len(list2(cons, "weeks")) != 8 {
		t.Fatalf("consistency: %v", cons)
	}
	wl := p["workload"].(map[string]any)
	if wl["completion_percent"].(float64) != 80 {
		t.Fatalf("completion: %v", wl)
	}
	if p["mistakes"].(map[string]any)["wrong_answers"].(float64) != 3 {
		t.Fatalf("mistakes: %v", p["mistakes"])
	}
	if p["revision"].(map[string]any)["stale_in_progress_topics"].(float64) != 1 {
		t.Fatalf("revision: %v", p["revision"])
	}
	if len(list2(p, "metrics")) == 0 || str(p, "statement") == "" {
		t.Fatalf("definitions missing: %v", p)
	}

	// Another student sees only their own, empty, profile.
	b := call(200, "GET", "/learning/profile", tokB, nil)
	if len(objs(b, "subjects")) != 0 || b["workload"].(map[string]any)["completion_percent"] != nil || b["mistakes"].(map[string]any)["wrong_answers"].(float64) != 0 {
		t.Fatalf("B sees A's data: %v", b)
	}
}
