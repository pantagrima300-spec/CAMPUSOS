package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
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

func TestLearningSharing(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Learning: learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(adaptive.NewPGStore(pool)), lwire.Mistakes(diagnosis.NewPGStore(pool))).WithAudit(audit.PG(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB, emailC := "ls-a-"+suffix+"@example.com", "ls-b-"+suffix+"@example.com", "ls-c-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2, $3)`, emailA, emailB, emailC) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB, tokC := register(emailA), register(emailB), register(emailC)
	uidOf := func(email string) string {
		var id string
		if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	uidA, uidB := uidOf(emailA), uidOf(emailB)
	_ = tokC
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
	room := one(`INSERT INTO study_rooms (owner_id, title, visibility, invite_code) VALUES ($1::uuid, 'Exam group', 'private', upper(substr(md5(random()::text), 1, 10))) RETURNING id::text`, uidB)
	for _, m := range [][]string{{uidB, "owner"}, {uidA, "member"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO room_members (room_id, user_id, role) VALUES ($1::uuid, $2::uuid, $3)`, room, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	sub := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'Maths', 2) RETURNING id::text`, uidA)
	q := one(`INSERT INTO questions (user_id, subject_id, kind, prompt, model_answer) VALUES ($1::uuid, $2::uuid, 'short', 'Secret question', 'm') RETURNING id::text`, uidA, sub)
	sess := one(`INSERT INTO practice_sessions (user_id) VALUES ($1::uuid) RETURNING id::text`, uidA)
	if _, err := pool.Exec(ctx, `INSERT INTO question_attempts (user_id, session_id, question_id, is_correct) VALUES ($1::uuid, $2::uuid, $3::uuid, false)`, uidA, sess, q); err != nil {
		t.Fatal(err)
	}
	view := func(tok string) []map[string]any {
		return objs(call(200, "GET", "/learning/rooms/"+room, tok, nil), "members")
	}

	call(401, "GET", "/learning/sharing", "", nil)
	// Private by default.
	mine := objs(call(200, "GET", "/learning/sharing", tokA, nil), "rooms")
	if len(mine) != 1 || len(list2(mine[0], "metrics")) != 0 {
		t.Fatalf("default is not private: %v", mine)
	}
	if len(view(tokB)) != 0 {
		t.Fatal("a member saw data nobody shared")
	}
	// Validation and membership.
	call(422, "PUT", "/learning/sharing/"+room, tokA, map[string]any{"metrics": []string{"mastery"}})
	call(404, "PUT", "/learning/sharing/"+room, tokC, map[string]any{"metrics": []string{"weekly_active_days"}})
	call(404, "PUT", "/learning/sharing/not-a-uuid", tokA, map[string]any{"metrics": []string{}})
	call(404, "GET", "/learning/rooms/"+room, tokC, nil)

	// Share one metric: the other member sees exactly that.
	call(204, "PUT", "/learning/sharing/"+room, tokA, map[string]any{"metrics": []string{"weekly_active_days"}})
	var shared int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1`, "learning.sharing:"+room+":weekly_active_days").Scan(&shared)
	if shared != 1 {
		t.Fatalf("a sharing change should be audited once (room id and metric names only), got %d", shared)
	}
	got := view(tokB)
	if len(got) != 1 || got[0]["you"] != false {
		t.Fatalf("view: %v", got)
	}
	vals := got[0]["values"].(map[string]any)
	if len(vals) != 1 || vals["weekly_active_days"].(float64) != 1 {
		t.Fatalf("values: %v", vals)
	}
	raw, _ := json.Marshal(got)
	for _, leak := range []string{"Secret question", "Maths", "mastery", "wrong_answers", "weekly_study_minutes"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("leaked %q: %s", leak, raw)
		}
	}
	// The sharer sees themselves marked "you".
	if me := view(tokA); len(me) != 1 || me[0]["you"] != true {
		t.Fatalf("self view: %v", me)
	}

	// A block in either direction hides the sharer from that viewer.
	if _, err := pool.Exec(ctx, `INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1::uuid, $2::uuid)`, uidB, uidA); err != nil {
		t.Fatal(err)
	}
	if len(view(tokB)) != 0 {
		t.Fatal("blocked sharer still visible to the blocker")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1::uuid`, uidB); err != nil {
		t.Fatal(err)
	}

	// Replacing with an empty list stops sharing.
	call(204, "PUT", "/learning/sharing/"+room, tokA, map[string]any{"metrics": []string{}})
	if len(view(tokB)) != 0 {
		t.Fatal("still shared after turning it off")
	}

	// Leaving the room ends visibility and deletes the choice.
	call(204, "PUT", "/learning/sharing/"+room, tokA, map[string]any{"metrics": []string{"weekly_active_days", "weekly_study_minutes"}})
	if len(view(tokB)) != 1 {
		t.Fatal("share not visible")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM room_members WHERE room_id = $1::uuid AND user_id = $2::uuid`, room, uidA); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM learning_sharing WHERE user_id = $1::uuid`, uidA).Scan(&n); err != nil || n != 0 {
		t.Fatalf("choices survived leaving: %d %v", n, err)
	}
	if len(view(tokB)) != 0 {
		t.Fatal("a former member is still visible")
	}
	call(404, "GET", "/learning/rooms/"+room, tokA, nil)
}
