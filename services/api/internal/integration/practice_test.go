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

func TestPracticeEndToEnd(t *testing.T) {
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
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health:    health.New(pool, "it"),
		Auth:      auth.NewHandler(svc, false),
		Catalog:   catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:   profile.NewHandler(profile.NewPGStore(pool)),
		Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner:   planner.NewHandler(planner.NewPGStore(pool)),
		Practice:  practice.NewHandler(practice.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "prac-a-"+suffix+"@example.com", "prac-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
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
	P := func(p string) string { return "/practice" + p }

	for _, p := range []string{"/questions", "/facets", "/sessions"} {
		call(401, "GET", P(p), "", nil)
	}

	mkSub := func(tok, name string) string {
		return str(call(201, "POST", "/academics/subjects", tok, map[string]any{"name": name, "semester": 3}), "id")
	}
	ds, osub, bSub := mkSub(tokA, "Data Structures"), mkSub(tokA, "Operating Systems"), mkSub(tokB, "Biology")
	topic := str(call(200, "POST", "/planner/topics", tokA, map[string]any{"subject_id": ds, "title": "Graphs", "difficulty": 3, "estimated_minutes": 60}), "id")

	// --- validation ---
	mcqBody := func(sub, prompt string, opts ...map[string]any) map[string]any {
		return map[string]any{"subject_id": sub, "kind": "mcq", "prompt": prompt, "options": opts}
	}
	opt := func(b string, ok bool) map[string]any { return map[string]any{"body": b, "is_correct": ok} }
	call(422, "POST", P("/questions"), tokA, mcqBody(ds, "No correct", opt("a", false), opt("b", false)))
	call(422, "POST", P("/questions"), tokA, mcqBody(ds, "Two correct", opt("a", true), opt("b", true)))
	call(422, "POST", P("/questions"), tokA, mcqBody(ds, " ", opt("a", true), opt("b", false)))
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": ds, "kind": "numerical", "prompt": "n"})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": ds, "kind": "short", "prompt": "s"})
	call(422, "POST", P("/questions"), tokA, map[string]any{"subject_id": ds, "kind": "short", "prompt": "s", "model_answer": "m", "source_kind": "pyq"})
	call(400, "POST", P("/questions"), tokA, map[string]any{"subject_id": ds, "kind": "short", "prompt": "s", "model_answer": "m", "bogus": 1})
	// another student's subject or topic is refused by the database's composite keys
	call(422, "POST", P("/questions"), tokB, mcqBody(ds, "Stolen subject", opt("a", true), opt("b", false)))
	bad := mcqBody(bSub, "Stolen topic", opt("a", true), opt("b", false))
	bad["topic_id"] = topic
	call(422, "POST", P("/questions"), tokB, bad)

	// --- create one of each kind ---
	q1 := call(201, "POST", P("/questions"), tokA, map[string]any{
		"subject_id": ds, "topic_id": topic, "unit": "Unit 3", "kind": "mcq", "prompt": "Which structure is FIFO?", "difficulty": 1, "tags": []string{"Queues", "basics"},
		"explanation": "A queue serves the oldest item first.", "options": []any{opt("Stack", false), opt("Queue", true), opt("Heap", false)},
	})
	id1 := str(q1, "id")
	if q1["bookmarked"] != false || q1["attempts"] != 0.0 || len(q1["options"].([]any)) != 3 || str(q1, "unit") != "Unit 3" {
		t.Fatalf("created mcq: %v", q1)
	}
	q2 := call(201, "POST", P("/questions"), tokA, map[string]any{
		"subject_id": ds, "unit": "Unit 3", "kind": "numerical", "prompt": "Height of a complete binary tree with 15 nodes?", "difficulty": 2,
		"numeric_answer": 3, "numeric_tolerance": 0, "source_kind": "pyq", "source_year": 2022, "source_label": "End-sem", "tags": []string{"trees"},
	})
	id2 := str(q2, "id")
	q3 := call(201, "POST", P("/questions"), tokA, map[string]any{
		"subject_id": osub, "kind": "short", "prompt": "Define a deadlock.", "difficulty": 3, "model_answer": "Processes waiting on each other forever.",
		"explanation": "Needs mutual exclusion, hold and wait, no pre-emption and circular wait.", "source_kind": "pyq", "source_year": 2021,
	})
	id3 := str(q3, "id")
	var dept any
	_ = pool.QueryRow(ctx, `SELECT department_id FROM questions WHERE id = $1::uuid`, id1).Scan(&dept) // no workspace yet: stays NULL
	if dept != nil {
		t.Fatalf("department should be empty without a workspace: %v", dept)
	}

	// --- isolation ---
	if n := len(list(call(200, "GET", P("/questions"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's questions", n)
	}
	call(404, "GET", P("/questions/"+id1), tokB, nil)
	call(404, "PUT", P("/questions/"+id1+"/bookmark"), tokB, nil)
	call(404, "DELETE", P("/questions/"+id1), tokB, nil)
	call(404, "GET", P("/questions/not-a-uuid"), tokA, nil)
	if f := call(200, "GET", P("/facets"), tokB, nil); f["total"] != 0.0 {
		t.Fatalf("B facets: %v", f)
	}

	// --- filters and bookmarks ---
	count := func(qs string) int {
		t.Helper()
		out := call(200, "GET", P("/questions"+qs), tokA, nil)
		if int(out["total"].(float64)) != len(list(out)) {
			t.Fatalf("%s: total %v != items %d", qs, out["total"], len(list(out)))
		}
		return len(list(out))
	}
	for qs, want := range map[string]int{
		"": 3, "?kind=mcq": 1, "?difficulty=3": 1, "?source_kind=pyq": 2, "?source_year=2022": 1, "?tag=queues": 1, "?tag=nothing": 0,
		"?unit=unit%203": 2, "?subject_id=" + osub: 1, "?q=fifo": 1, "?q=%25": 0, "?q=_": 0, "?bookmarked=true": 0,
	} {
		if got := count(qs); got != want {
			t.Errorf("GET /practice/questions%s: got %d, want %d", qs, got, want)
		}
	}
	call(400, "GET", P("/questions?kind=essay"), tokA, nil)
	call(400, "GET", P("/questions?limit=0"), tokA, nil)
	call(204, "PUT", P("/questions/"+id1+"/bookmark"), tokA, nil)
	call(204, "PUT", P("/questions/"+id1+"/bookmark"), tokA, nil) // idempotent
	if count("?bookmarked=true") != 1 {
		t.Fatal("bookmark filter")
	}
	call(204, "DELETE", P("/questions/"+id1+"/bookmark"), tokA, nil)
	if count("?bookmarked=true") != 0 {
		t.Fatal("bookmark removal")
	}
	call(204, "PUT", P("/questions/"+id1+"/bookmark"), tokA, nil)
	fac := call(200, "GET", P("/facets"), tokA, nil)
	if fac["total"] != 3.0 || len(fac["subjects"].([]any)) != 2 || len(fac["years"].([]any)) != 2 || fac["years"].([]any)[0] != 2022.0 || len(fac["tags"].([]any)) != 3 {
		t.Fatalf("facets: %v", fac)
	}

	// --- edit ---
	upd := call(200, "PUT", P("/questions/"+id1), tokA, map[string]any{
		"subject_id": ds, "unit": "Unit 3", "kind": "mcq", "prompt": "Which structure is first-in, first-out?", "difficulty": 1, "tags": []string{"queues"},
		"options": []any{opt("Stack", false), opt("Queue", true)},
	})
	if len(upd["options"].([]any)) != 2 || upd["bookmarked"] != true || upd["topic_id"] != nil {
		t.Fatalf("update: %v", upd)
	}
	call(404, "PUT", P("/questions/"+id1), tokB, mcqBody(bSub, "x", opt("a", true), opt("b", false)))
	call(404, "PUT", P("/questions/00000000-0000-0000-0000-000000000000"), tokA, mcqBody(ds, "x", opt("a", true), opt("b", false)))

	// --- sessions ---
	call(422, "POST", P("/sessions"), tokA, map[string]any{"count": 5, "tag": "nothing"})
	call(422, "POST", P("/sessions"), tokB, map[string]any{"count": 5})
	call(422, "POST", P("/sessions"), tokA, map[string]any{"count": 99})
	call(422, "POST", P("/sessions"), tokA, map[string]any{"subject_id": bSub}) // B's subject: nothing of A's matches
	// topic filter: only questions linked to that planner topic, never another student's
	call(422, "POST", P("/sessions"), tokA, map[string]any{"topic_id": "not-an-id", "count": 5})
	linkedQ := str(call(201, "POST", P("/questions"), tokA, map[string]any{"subject_id": ds, "topic_id": topic, "kind": "short", "prompt": "Topic-linked", "model_answer": "x"}), "id")
	var linked int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM questions WHERE topic_id = $1::uuid`, topic).Scan(&linked); err != nil || linked == 0 {
		t.Fatalf("expected some questions linked to the topic: %d %v", linked, err)
	}
	topicSess := call(201, "POST", P("/sessions"), tokA, map[string]any{"topic_id": topic, "count": 10})
	if got := len(topicSess["questions"].([]any)); got != linked {
		t.Fatalf("topic session drew %d questions, want %d", got, linked)
	}
	call(422, "POST", P("/sessions"), tokB, map[string]any{"topic_id": topic, "count": 5}) // B has no such questions
	call(204, "DELETE", P("/sessions/"+str(topicSess, "id")), tokA, nil)
	call(204, "DELETE", P("/questions/"+linkedQ), tokA, nil) // leave the bank as the rest of the test expects
	sess := call(201, "POST", P("/sessions"), tokA, map[string]any{"count": 10})
	sid := str(sess, "id")
	qs := sess["questions"].([]any)
	if len(qs) != 3 || sess["status"] != "active" {
		t.Fatalf("session: %v", sess)
	}
	// answers must not be present before answering
	raw, _ := json.Marshal(call(200, "GET", P("/sessions/"+sid), tokA, nil))
	for _, leak := range []string{`"is_correct"`, `"model_answer":"Processes`, `"numeric_answer":3`, "oldest item", "Needs mutual exclusion"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("unanswered session leaks %s: %s", leak, raw)
		}
	}
	byID := map[string]map[string]any{}
	for _, x := range qs {
		m := x.(map[string]any)
		byID[str(m, "id")] = m
		if m["result"] != nil {
			t.Fatalf("result before answering: %v", m)
		}
	}
	call(404, "GET", P("/sessions/"+sid), tokB, nil)
	call(404, "POST", P("/sessions/"+sid+"/answers"), tokB, map[string]any{"question_id": id1, "selected_option_id": id1})
	call(404, "POST", P("/sessions/"+sid+"/complete"), tokB, nil)

	optIDs := func(qid string) (right, wrong string) {
		for _, o := range byID[qid]["options"].([]any) {
			m := o.(map[string]any)
			if m["body"] == "Queue" {
				right = str(m, "id")
			} else {
				wrong = str(m, "id")
			}
		}
		return
	}
	right, wrong := optIDs(id1)
	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1})
	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1, "selected_option_id": id2}) // not one of its options
	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1, "selected_option_id": wrong, "seconds": 99999})
	res := call(201, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1, "selected_option_id": wrong, "seconds": 12})
	if res["is_correct"] != false || str(res, "correct_option_id") != right {
		t.Fatalf("wrong mcq answer: %v", res)
	}
	call(409, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1, "selected_option_id": right})

	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id2})
	if r := call(201, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id2, "numeric_response": 3, "seconds": 30}); r["is_correct"] != true || r["numeric_answer"] != 3.0 {
		t.Fatalf("numeric: %v", r)
	}

	call(422, "POST", P("/sessions/"+sid+"/questions/"+id1+"/reveal"), tokA, nil) // server-graded kinds cannot be peeked at
	call(404, "POST", P("/sessions/"+sid+"/questions/"+id3+"/reveal"), tokB, nil)
	rv := call(200, "POST", P("/sessions/"+sid+"/questions/"+id3+"/reveal"), tokA, nil)
	if !strings.Contains(str(rv, "model_answer"), "forever") {
		t.Fatalf("reveal: %v", rv)
	}
	call(422, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id3})
	call(201, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id3, "self_correct": false, "seconds": 45})

	done := call(200, "POST", P("/sessions/"+sid+"/complete"), tokA, nil)
	sum := done["summary"].(map[string]any)
	if done["status"] != "completed" || sum["total"] != 3.0 || sum["answered"] != 3.0 || sum["correct"] != 1.0 || sum["seconds"] != 87.0 {
		t.Fatalf("completed: %v", done)
	}
	call(200, "POST", P("/sessions/"+sid+"/complete"), tokA, nil) // idempotent
	call(409, "POST", P("/sessions/"+sid+"/answers"), tokA, map[string]any{"question_id": id1, "selected_option_id": right})

	// the bank now shows history
	got := call(200, "GET", P("/questions/"+id1), tokA, nil)
	if got["attempts"] != 1.0 || got["correct"] != 0.0 || got["last_correct"] != false {
		t.Fatalf("stats: %v", got)
	}

	// needs_work puts the missed questions first; the one answered correctly goes last
	for i := 0; i < 5; i++ {
		s2 := call(201, "POST", P("/sessions"), tokA, map[string]any{"count": 3, "order": "needs_work"})
		last := s2["questions"].([]any)[2].(map[string]any)
		if str(last, "id") != id2 {
			t.Fatalf("needs_work should end with the question last answered correctly: %v", s2["questions"])
		}
	}
	// a session of one chosen by filter, then edit the question mid-session: history is kept
	s3 := call(201, "POST", P("/sessions"), tokA, map[string]any{"count": 1, "kind": "numerical"})
	if len(s3["questions"].([]any)) != 1 || s3["filters"].(map[string]any)["kind"] != "numerical" {
		t.Fatalf("filtered session: %v", s3)
	}
	hist := call(200, "GET", P("/sessions"), tokA, nil)
	if len(list(hist)) != 7 {
		t.Fatalf("history: %d sessions", len(list(hist)))
	}
	if n := len(list(call(200, "GET", P("/sessions"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's sessions", n)
	}

	// --- deleting a question removes it from sessions and its attempts ---
	call(204, "DELETE", P("/questions/"+id2), tokA, nil)
	call(404, "GET", P("/questions/"+id2), tokA, nil)
	if after := call(200, "GET", P("/sessions/"+sid), tokA, nil); len(after["questions"].([]any)) != 2 {
		t.Fatalf("deleted question still in session: %v", after)
	}
	var orphans int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM question_attempts WHERE question_id = $1::uuid`, id2).Scan(&orphans)
	if orphans != 0 {
		t.Fatalf("%d orphaned attempts", orphans)
	}
	call(204, "DELETE", P("/sessions/"+sid), tokA, nil)
	call(404, "GET", P("/sessions/"+sid), tokA, nil)
	call(404, "DELETE", P("/sessions/"+sid), tokA, nil)

	// deleting a subject removes its questions
	call(204, "DELETE", "/academics/subjects/"+osub, tokA, nil)
	call(404, "GET", P("/questions/"+id3), tokA, nil)
}
