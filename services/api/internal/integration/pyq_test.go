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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/pyq"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

const pyqPaper2021 = `1. Define a stack. [2]
2. Explain Dijkstra's shortest path algorithm with an example. [10]
3. What is hashing and why are collisions a problem? [5]
`
const pyqPaper2022 = `1. Describe Dijkstra shortest path algorithm working with an example. [8]
2. Define a binary tree. [2]
3. Calculate the height of a complete binary tree with 15 nodes. [3]
`

func TestPYQEndToEnd(t *testing.T) {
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
	ps := practice.NewPGStore(pool)
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(ps),
		Knowledge: knowledge.NewHandler(knowledge.NewPGStore(pool)), PYQ: pyq.NewHandler(pyq.NewPGStore(pool, ps)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "pyq-a-"+suffix+"@example.com", "pyq-b-"+suffix+"@example.com"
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
	Y := func(p string) string { return "/pyq" + p }
	sub := str(call(201, "POST", "/academics/subjects", tokA, map[string]any{"name": "Data Structures", "semester": 3}), "id")
	bsub := str(call(201, "POST", "/academics/subjects", tokB, map[string]any{"name": "Biology", "semester": 1}), "id")

	call(401, "GET", Y("/papers"), "", nil)
	call(401, "GET", Y("/analysis?subject_id="+sub), "", nil)

	// graph nodes the questions can be mapped to (confirmed, because the student made them)
	node := func(title string) string {
		return str(call(201, "POST", "/knowledge/nodes", tokA, map[string]any{"subject_id": sub, "kind": "topic", "title": title}), "id")
	}
	paths, hashing, trees, heaps := node("Shortest path"), node("Hashing"), node("Binary tree"), node("Heaps")
	_ = trees

	// --- validation ---
	paper := func(title string, year int, text string) map[string]any {
		return map[string]any{"subject_id": sub, "title": title, "exam_year": year, "text": text}
	}
	call(422, "POST", Y("/papers"), tokA, paper("x", 2022, ""))
	call(422, "POST", Y("/papers"), tokA, paper("x", 1980, "1. Define x"))
	call(422, "POST", Y("/papers"), tokA, paper("x", 2022, "no numbered questions here at all"))
	call(422, "POST", Y("/papers"), tokB, paper("Stolen subject", 2022, "1. Define a stack. [2]"))
	call(422, "POST", Y("/papers"), tokA, map[string]any{"subject_id": sub, "title": "x", "exam_year": 2022, "document_id": "11111111-1111-4111-8111-111111111111"})
	call(400, "POST", Y("/papers"), tokA, map[string]any{"subject_id": sub, "title": "x", "exam_year": 2022, "text": "1. Define x", "bogus": 1})

	// --- ingestion from pasted text and from the student's own document ---
	p1 := call(201, "POST", Y("/papers"), tokA, paper("End-sem 2021", 2021, pyqPaper2021))
	pid1 := str(p1["paper"].(map[string]any), "id")
	qs1 := p1["questions"].([]any)
	if len(qs1) != 3 {
		t.Fatalf("extracted %d questions: %v", len(qs1), qs1)
	}
	for _, x := range qs1 {
		if q := x.(map[string]any); q["status"] != "suggested" {
			t.Fatalf("extracted questions must start as suggestions: %v", q)
		}
	}
	dijk := qs1[1].(map[string]any)
	if dijk["kind"] != "long" || dijk["marks"] != 10.0 || str(dijk, "node_id") != paths || dijk["node_method"] != "title_match" {
		t.Fatalf("dijkstra question: %v", dijk)
	}
	var docID string
	if err := pool.QueryRow(ctx, `INSERT INTO documents (user_id, subject_id, title, filename, mime_type, size_bytes, extracted_text)
	 SELECT id, $2::uuid, 'Paper 2022', 'p22.txt', 'text/plain', 100, $3 FROM users WHERE email = $1 RETURNING id::text`, emailA, sub, pyqPaper2022).Scan(&docID); err != nil {
		t.Fatal(err)
	}
	p2 := call(201, "POST", Y("/papers"), tokA, map[string]any{"subject_id": sub, "title": "End-sem 2022", "exam_year": 2022, "document_id": docID})
	pid2 := str(p2["paper"].(map[string]any), "id")
	if len(p2["questions"].([]any)) != 3 {
		t.Fatalf("document paper: %v", p2)
	}
	// B cannot use A's document
	call(422, "POST", Y("/papers"), tokB, map[string]any{"subject_id": bsub, "title": "x", "exam_year": 2022, "document_id": docID})

	// --- nothing counts until confirmed ---
	an := call(200, "GET", Y("/analysis?subject_id="+sub), tokA, nil)
	if o := an["observed"].(map[string]any); o["confirmed"] != 0.0 || o["pending"] != 6.0 || len(o["topics"].([]any)) != 0 {
		t.Fatalf("unconfirmed questions were counted: %v", o)
	}

	// --- review: edit, confirm, discard ---
	hq := qs1[2].(map[string]any) // hashing question
	if str(hq, "node_id") != hashing {
		t.Fatalf("hashing question mapped to %v", hq["node_id"])
	}
	up := call(200, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"kind": "conceptual", "marks": 6})
	if up["kind"] != "conceptual" || up["kind_method"] != "student" || up["marks"] != 6.0 {
		t.Fatalf("edit: %v", up)
	}
	call(200, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"clear_marks": true})
	call(422, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"marks": 5, "clear_marks": true})
	call(422, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{})
	call(422, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"node_id": "nope"})
	// student mapping decisions are protected from re-mapping; a foreign node is refused
	call(200, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"node_id": heaps})
	bn := str(call(201, "POST", "/knowledge/nodes", tokB, map[string]any{"subject_id": bsub, "kind": "topic", "title": "Cells"}), "id")
	call(422, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"node_id": bn})
	rm := call(200, "POST", Y("/papers/"+pid1+"/remap"), tokA, nil)
	for _, x := range rm["questions"].([]any) {
		if q := x.(map[string]any); str(q, "id") == str(hq, "id") && (str(q, "node_id") != heaps || q["node_method"] != "student") {
			t.Fatalf("remap overwrote a student decision: %v", q)
		}
	}
	call(200, "PUT", Y("/questions/"+str(hq, "id")), tokA, map[string]any{"node_id": ""})
	call(204, "DELETE", Y("/questions/"+str(qs1[0].(map[string]any), "id")), tokA, nil) // not a question: discard
	call(422, "POST", Y("/papers/"+pid1+"/review"), tokA, map[string]any{"action": "explode"})
	call(200, "POST", Y("/papers/"+pid1+"/review"), tokA, map[string]any{"action": "confirm"})
	call(200, "POST", Y("/papers/"+pid2+"/review"), tokA, map[string]any{"action": "confirm"})

	// --- analysis: observed vs recommendations ---
	an = call(200, "GET", Y("/analysis?subject_id="+sub), tokA, nil)
	o := an["observed"].(map[string]any)
	if o["confirmed"] != 5.0 || o["pending"] != 0.0 || o["papers"] != 2.0 {
		t.Fatalf("observed totals: %v", o)
	}
	topics := o["topics"].([]any)
	byTitle := map[string]map[string]any{}
	for _, x := range topics {
		m := x.(map[string]any)
		byTitle[str(m, "title")] = m
	}
	// both "Shortest path" and "Binary tree" have two questions; only the first spans two years
	if sp := byTitle["Shortest path"]; sp == nil || sp["count"] != 2.0 || sp["years_seen"] != 2.0 {
		t.Fatalf("shortest path: %v", topics)
	}
	if bt := byTitle["Binary tree"]; bt == nil || bt["count"] != 2.0 || bt["years_seen"] != 1.0 {
		t.Fatalf("binary tree: %v", topics)
	}
	rec := o["recurring"].([]any)
	if len(rec) != 1 || len(rec[0].(map[string]any)["items"].([]any)) != 2 {
		t.Fatalf("recurring: %v", rec)
	}
	r := an["recommendations"].(map[string]any)
	gaps := fmt.Sprint(r["not_observed"])
	if !strings.Contains(gaps, "Heaps") || !strings.Contains(gaps, "Hashing") || strings.Contains(gaps, "Shortest path") {
		t.Fatalf("gaps: %v", gaps)
	}
	if !strings.Contains(str(an, "notice"), "not a forecast") {
		t.Fatal("notice missing")
	}
	set := r["practice_set"].([]any)
	if len(set) == 0 || !strings.Contains(str(set[0].(map[string]any), "reason"), "different years") {
		t.Fatalf("practice set: %v", set)
	}
	call(400, "GET", Y("/analysis"), tokA, nil)
	if o2 := call(200, "GET", Y("/analysis?subject_id="+bsub), tokB, nil)["observed"].(map[string]any); o2["confirmed"] != 0.0 {
		t.Fatalf("B sees A's questions: %v", o2)
	}
	if o3 := call(200, "GET", Y("/analysis?subject_id="+sub), tokB, nil)["observed"].(map[string]any); o3["confirmed"] != 0.0 {
		t.Fatalf("B reads A's subject: %v", o3)
	}

	// --- similar ---
	sid := str(set[0].(map[string]any), "id")
	sim := call(200, "GET", Y("/questions/"+sid+"/similar"), tokA, nil)
	if len(list(sim)) != 1 {
		t.Fatalf("similar: %v", sim)
	}
	call(404, "GET", Y("/questions/"+sid+"/similar"), tokB, nil)

	// --- isolation ---
	if n := len(list(call(200, "GET", Y("/papers"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d papers", n)
	}
	call(404, "GET", Y("/papers/"+pid1), tokB, nil)
	call(404, "DELETE", Y("/papers/"+pid1), tokB, nil)
	call(404, "POST", Y("/papers/"+pid1+"/review"), tokB, map[string]any{"action": "confirm"})
	call(404, "POST", Y("/papers/"+pid1+"/remap"), tokB, nil)
	call(404, "PUT", Y("/questions/"+sid), tokB, map[string]any{"marks": 3})
	call(404, "DELETE", Y("/questions/"+sid), tokB, nil)
	call(404, "POST", Y("/questions/"+sid+"/promote"), tokB, map[string]any{})
	if n := len(list(call(200, "GET", Y("/papers?subject_id="+sub), tokA, nil))); n != 2 {
		t.Fatalf("A papers: %d", n)
	}

	// --- promote into the bank: the student supplies the answer side ---
	call(422, "POST", Y("/questions/"+sid+"/promote"), tokA, map[string]any{}) // long question needs a model answer
	done := call(201, "POST", Y("/questions/"+sid+"/promote"), tokA, map[string]any{"model_answer": "Greedy relaxation with a priority queue.", "difficulty": 3})
	bankID := str(done, "question_id")
	bq := call(200, "GET", "/practice/questions/"+bankID, tokA, nil)
	if bq["source_kind"] != "pyq" || bq["kind"] == "" || bq["source_year"] == nil || bq["marks"] == nil {
		t.Fatalf("bank question: %v", bq)
	}
	if str(bq, "prompt") == "" {
		t.Fatal("prompt lost")
	}
	call(409, "POST", Y("/questions/"+sid+"/promote"), tokA, map[string]any{"model_answer": "again"})
	var links int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_links WHERE question_id = $1::uuid AND node_id = $2::uuid`, bankID, paths).Scan(&links); err != nil || links != 1 {
		t.Fatalf("knowledge link: %d %v", links, err)
	}
	an = call(200, "GET", Y("/analysis?subject_id="+sub), tokA, nil)
	for _, x := range an["recommendations"].(map[string]any)["practice_set"].([]any) {
		if str(x.(map[string]any), "id") == sid {
			t.Fatal("promoted question suggested again")
		}
	}
	// unconfirmed questions cannot be promoted
	p3 := call(201, "POST", Y("/papers"), tokA, paper("Mid 2023", 2023, "1. Define a heap. [2]"))
	call(409, "POST", Y("/questions/"+str(p3["questions"].([]any)[0].(map[string]any), "id")+"/promote"), tokA, map[string]any{"model_answer": "x"})
	call(200, "POST", Y("/papers/"+str(p3["paper"].(map[string]any), "id")+"/review"), tokA, map[string]any{"action": "discard"})

	// --- deleting a paper keeps promoted bank questions; deleting the bank question detaches ---
	call(204, "DELETE", Y("/papers/"+pid1), tokA, nil)
	call(200, "GET", "/practice/questions/"+bankID, tokA, nil)
	call(404, "GET", Y("/papers/"+pid1), tokA, nil)
	call(204, "DELETE", "/practice/questions/"+bankID, tokA, nil)
}

func TestPYQDownMigration(t *testing.T) {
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
	down, err := os.ReadFile("../../migrations/down/0015_pyq.down.sql")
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
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name IN ('pyq_papers','pyq_questions')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tables remain: %d %v", n, err)
	}
}
