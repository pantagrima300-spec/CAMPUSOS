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

// Evolution Phase 2 slice A: new written-answer kinds, marks/time/hints, personal collections.
func TestPracticeAdvancedEndToEnd(t *testing.T) {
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
	emailA, emailB := "pradv-a-"+suffix+"@example.com", "pradv-b-"+suffix+"@example.com"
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

	// --- new kinds, marks, estimated time, hints ---
	long := call(201, "POST", P("/questions"), tokA, map[string]any{
		"subject_id": sub, "kind": "long", "prompt": "Explain paging and segmentation.", "model_answer": "Paging uses fixed blocks...",
		"marks": 10, "estimated_minutes": 15, "hints": []string{"Think about fragmentation", "Compare page tables and segment tables"},
	})
	lid := str(long, "id")
	if long["marks"] != 10.0 || long["estimated_minutes"] != 15.0 || len(long["hints"].([]any)) != 2 {
		t.Fatalf("created long: %v", long)
	}
	con := str(call(201, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "conceptual", "prompt": "Why does thrashing happen?", "model_answer": "Too little memory per process."}), "id")
	call(201, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "interview", "prompt": "Mutex vs semaphore?", "model_answer": "A mutex has an owner."})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "long", "prompt": "no model answer"})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "programming", "prompt": "x", "model_answer": "y"})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "long", "prompt": "p", "model_answer": "m", "marks": 101})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": sub, "kind": "long", "prompt": "p", "model_answer": "m", "hints": []string{"1", "2", "3", "4"}})
	// the database itself refuses a long question without a model answer
	if _, err := pool.Exec(ctx, `UPDATE questions SET model_answer = NULL WHERE id = $1::uuid`, lid); err == nil {
		t.Fatal("DB accepted a long question with no model answer")
	}

	// --- update keeps/clears the new fields ---
	up := call(200, "PUT", P("/questions/"+lid), tokA, map[string]any{"subject_id": sub, "kind": "long", "prompt": "Explain paging and segmentation.", "model_answer": "v2", "hints": []string{}})
	if up["marks"] != nil || len(up["hints"].([]any)) != 0 || str(up, "model_answer") != "v2" {
		t.Fatalf("update: %v", up)
	}
	call(200, "PUT", P("/questions/"+lid), tokA, map[string]any{"subject_id": sub, "kind": "long", "prompt": "Explain paging and segmentation.", "model_answer": "v2", "marks": 10, "hints": []string{"Think about fragmentation", "Compare tables"}})

	// --- collections ---
	call(401, "GET", P("/collections"), "", nil)
	call(422, "POST", P("/collections"), tokA, map[string]any{"name": " "})
	r := call(201, "POST", P("/collections"), tokA, map[string]any{"name": "Exam week", "description": "last-minute"})
	cid := str(list(r)[0].(map[string]any), "id")
	call(409, "POST", P("/collections"), tokA, map[string]any{"name": "exam WEEK"})
	call(204, "PUT", P("/collections/"+cid+"/questions/"+lid), tokA, nil)
	call(204, "PUT", P("/collections/"+cid+"/questions/"+lid), tokA, nil) // idempotent
	call(204, "PUT", P("/collections/"+cid+"/questions/"+con), tokA, nil)
	if got := list(call(200, "GET", P("/collections"), tokA, nil))[0].(map[string]any)["questions"]; got != 2.0 {
		t.Fatalf("collection count: %v", got)
	}
	if n := len(list(call(200, "GET", P("/questions?collection_id="+cid), tokA, nil))); n != 2 {
		t.Fatalf("collection filter returned %d", n)
	}
	call(400, "GET", P("/questions?collection_id=nope"), tokA, nil)
	if ids := call(200, "GET", P("/questions/"+lid+"/collections"), tokA, nil)["collection_ids"].([]any); len(ids) != 1 || ids[0] != cid {
		t.Fatalf("question collections: %v", ids)
	}
	upd := call(200, "PUT", P("/collections/"+cid), tokA, map[string]any{"name": "Revision"})
	if str(list(upd)[0].(map[string]any), "name") != "Revision" {
		t.Fatalf("rename: %v", upd)
	}

	// --- isolation: B cannot see, filter by, change or add to A's collections ---
	if n := len(list(call(200, "GET", P("/collections"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d collections", n)
	}
	call(404, "PUT", P("/collections/"+cid), tokB, map[string]any{"name": "x"})
	call(404, "DELETE", P("/collections/"+cid), tokB, nil)
	call(404, "PUT", P("/collections/"+cid+"/questions/"+lid), tokB, nil)
	call(404, "GET", P("/questions/"+lid+"/collections"), tokB, nil)
	bsub := str(call(201, "POST", "/academics/subjects", tokB, map[string]any{"name": "Biology", "semester": 1}), "id")
	bq := str(call(201, "POST", P("/questions"), tokB, map[string]any{"subject_id": bsub, "kind": "short", "prompt": "p", "model_answer": "m"}), "id")
	call(404, "PUT", P("/collections/"+cid+"/questions/"+bq), tokA, nil) // A's collection, B's question
	if n := len(list(call(200, "GET", P("/questions?collection_id="+cid), tokB, nil))); n != 0 {
		t.Fatalf("B filtered by A's collection and got %d", n)
	}

	// --- sessions from a collection, hints and self-graded answers ---
	sess := call(201, "POST", P("/sessions"), tokA, map[string]any{"collection_id": cid, "count": 10})
	sid := str(sess, "id")
	qs := sess["questions"].([]any)
	if len(qs) != 2 {
		t.Fatalf("session from collection has %d questions", len(qs))
	}
	var longQ map[string]any
	for _, x := range qs {
		if m := x.(map[string]any); str(m, "id") == lid {
			longQ = m
		}
	}
	if longQ["hint_count"] != 2.0 || longQ["marks"] != 10.0 {
		t.Fatalf("session question: %v", longQ)
	}
	if _, leaked := longQ["hints"]; leaked {
		t.Fatal("hints must be fetched one at a time")
	}
	if _, leaked := longQ["model_answer"]; leaked {
		t.Fatal("model answer leaked before answering")
	}
	h := call(200, "GET", P("/sessions/"+sid+"/questions/"+lid+"/hints/1"), tokA, nil)
	if str(h, "hint") != "Think about fragmentation" || h["of"] != 2.0 {
		t.Fatalf("hint: %v", h)
	}
	call(404, "GET", P("/sessions/"+sid+"/questions/"+lid+"/hints/3"), tokA, nil)
	call(404, "GET", P("/sessions/"+sid+"/questions/"+lid+"/hints/0"), tokA, nil)
	call(404, "GET", P("/sessions/"+sid+"/questions/"+lid+"/hints/1"), tokB, nil)
	call(404, "GET", P("/sessions/"+sid+"/questions/"+bq+"/hints/1"), tokA, nil)
	call(200, "POST", P("/sessions/"+sid+"/questions/"+lid+"/reveal"), tokA, nil)
	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": lid})
	res := call(201, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": lid, "self_correct": true})
	if res["is_correct"] != true || str(res, "model_answer") != "v2" {
		t.Fatalf("result: %v", res)
	}
	// a collection in someone else's session filter cannot be used
	call(422, "POST", P("/sessions"), tokB, map[string]any{"collection_id": cid, "count": 5})

	// --- deleting a collection keeps the questions; deleting a question leaves collections consistent ---
	call(204, "DELETE", P("/questions/"+con), tokA, nil)
	if got := list(call(200, "GET", P("/collections"), tokA, nil))[0].(map[string]any)["questions"]; got != 1.0 {
		t.Fatalf("count after deleting a question: %v", got)
	}
	call(204, "DELETE", P("/collections/"+cid), tokA, nil)
	call(200, "GET", P("/questions/"+lid), tokA, nil)
}

// The 0014 rollback must refuse to run while questions of the new kinds exist, and restore 0008's rules.
func TestPracticeAdvancedDownMigration(t *testing.T) {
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
	down, err := os.ReadFile("../../migrations/down/0014_practice_advanced.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("down script on a database without new-kind questions: %v", err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'questions' AND column_name IN ('marks','estimated_minutes','hints')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("columns remain after rollback: %d %v", n, err)
	}
}
