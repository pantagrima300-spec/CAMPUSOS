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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestKnowledgeLinksEndToEnd(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(practice.NewPGStore(pool)),
		Knowledge: knowledge.NewHandler(knowledge.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "kl-a-"+suffix+"@example.com", "kl-b-"+suffix+"@example.com"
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
	K := func(p string) string { return "/knowledge" + p }
	subject := func(tok, name string) string {
		return str(call(201, "POST", "/academics/subjects", tok, map[string]any{"name": name, "semester": 3}), "id")
	}
	ds, bsub := subject(tokA, "Data Structures"), subject(tokB, "Biology")
	question := func(tok, sub, prompt string, extra map[string]any) string {
		body := map[string]any{"subject_id": sub, "kind": "mcq", "prompt": prompt, "options": []map[string]any{{"body": "yes", "is_correct": true}, {"body": "no", "is_correct": false}}}
		for k, v := range extra {
			body[k] = v
		}
		return str(call(201, "POST", "/practice/questions", tok, body), "id")
	}
	q1 := question(tokA, ds, "Explain the complexity of binary search", nil)
	q2 := question(tokA, ds, "Binary search on a sorted array: find the index", map[string]any{"source_kind": "pyq", "source_year": 2023})
	q3 := question(tokA, ds, "How does a heap insert work?", nil)
	qB := question(tokB, bsub, "What is a cell?", nil)
	var doc, docB string
	if err := pool.QueryRow(ctx, `INSERT INTO documents (user_id, subject_id, title, filename, mime_type, size_bytes)
		SELECT user_id, id, 'Binary search notes', 'bs.txt', 'text/plain', 10 FROM subjects WHERE id = $1::uuid RETURNING id::text`, ds).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO documents (user_id, subject_id, title, filename, mime_type, size_bytes)
		SELECT user_id, id, 'Cell notes', 'cell.txt', 'text/plain', 10 FROM subjects WHERE id = $1::uuid RETURNING id::text`, bsub).Scan(&docB); err != nil {
		t.Fatal(err)
	}
	node := func(title string) string {
		return str(call(201, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "topic", "title": title}), "id")
	}
	bs, heaps := node("Binary search"), node("Heaps")

	// ---- suggestions are lexical, explained, and never stored ----
	sug := list(call(200, "GET", K("/nodes/"+bs+"/suggestions"), tokA, nil))
	got := map[string][]any{}
	for _, s := range sug {
		m := s.(map[string]any)
		got[str(m, "id")] = m["matched"].([]any)
	}
	if len(sug) != 3 || got[q1] == nil || got[q2] == nil || got[doc] == nil || got[q3] != nil || len(got[q2]) != 2 {
		t.Fatalf("suggestions: %v", sug)
	}
	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_links`).Scan(&stored); err != nil {
		t.Fatal(err)
	}

	// ---- linking ----
	call(422, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{})
	call(422, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"document_id": doc, "question_id": q1})
	call(201, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"question_id": q1})
	call(201, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"question_id": q2})
	l := call(201, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"document_id": doc})
	call(409, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"question_id": q1}) // duplicate
	rel := map[string]string{}
	for _, q := range list2(l, "questions") {
		m := q.(map[string]any)
		rel[str(m, "id")] = str(m, "relation")
	}
	if rel[q1] != "PRACTISED_BY" || rel[q2] != "ASSESSED_BY" || len(list2(l, "documents")) != 1 {
		t.Fatalf("relations are derived from the question's source: %v", l)
	}
	if after := list(call(200, "GET", K("/nodes/"+bs+"/suggestions"), tokA, nil)); len(after) != 0 {
		t.Fatalf("linked items are not suggested again: %v", after)
	}
	g := call(200, "GET", K("/graph?subject_id="+ds), tokA, nil)
	if lc := g["links"].(map[string]any)[bs].(map[string]any); lc["documents"] != 1.0 || lc["questions"] != 2.0 {
		t.Fatalf("graph link counts: %v", g["links"])
	}

	// ---- isolation ----
	call(404, "GET", K("/nodes/"+bs+"/links"), tokB, nil)
	call(404, "GET", K("/nodes/"+bs+"/suggestions"), tokB, nil)
	call(404, "POST", K("/nodes/"+bs+"/links"), tokB, map[string]any{"question_id": qB})
	call(404, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"question_id": qB}) // another student's question
	call(404, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"document_id": docB})
	var linkID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM knowledge_links WHERE question_id = $1::uuid`, q1).Scan(&linkID); err != nil {
		t.Fatal(err)
	}
	call(404, "DELETE", K("/links/"+linkID), tokB, nil)
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id, question_id) SELECT n.user_id, n.id, $2::uuid FROM knowledge_nodes n WHERE n.id = $1::uuid`, bs, qB); err == nil {
		t.Fatal("the database must refuse a link to another student's question")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id) SELECT n.user_id, n.id FROM knowledge_nodes n WHERE n.id = $1::uuid`, bs); err == nil {
		t.Fatal("a link needs exactly one target")
	}

	// ---- recommendations come from confirmed structure and links, with reasons ----
	rep := call(200, "GET", K("/recommendations?subject_id="+ds), tokA, nil)
	kinds := map[string]bool{}
	for _, r := range list2(rep, "recommendations") {
		m := r.(map[string]any)
		kinds[str(m, "id")] = true
		if str(m, "reason") == "" {
			t.Fatalf("every recommendation needs a reason: %v", m)
		}
	}
	if !kinds["practice:"+heaps] || !kinds["material:"+heaps] || kinds["practice:"+bs] || kinds["material:"+bs] {
		t.Fatalf("recommendations: %v", kinds)
	}
	call(404, "GET", K("/recommendations?subject_id="+ds), tokB, nil)

	// ---- cap, rejected nodes, cascades ----
	saved := knowledge.MaxLinksPerNode
	knowledge.MaxLinksPerNode = 3
	call(409, "POST", K("/nodes/"+bs+"/links"), tokA, map[string]any{"question_id": q3})
	knowledge.MaxLinksPerNode = saved
	call(200, "PUT", K("/nodes/"+heaps+"/status"), tokA, map[string]any{"status": "rejected"})
	call(409, "POST", K("/nodes/"+heaps+"/links"), tokA, map[string]any{"question_id": q3})
	call(204, "DELETE", K("/links/"+linkID), tokA, nil)
	call(204, "DELETE", "/practice/questions/"+q2, tokA, nil) // deleting the question removes its link
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_links WHERE node_id = $1::uuid`, bs).Scan(&n); err != nil || n != 1 {
		t.Fatalf("links left: %d %v", n, err)
	}
	call(204, "DELETE", K("/nodes/"+bs), tokA, nil)
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_links`).Scan(&n); err != nil || n != stored {
		t.Fatalf("deleting a node removes its links: %d %v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM documents WHERE id = $1::uuid`, doc).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the document itself must survive: %d %v", n, err)
	}
}

func TestKnowledgeLinksDownMigration(t *testing.T) {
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
	sqlText, err := os.ReadFile("../../migrations/down/0013_knowledge_links.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, string(sqlText)); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	var tables, docs int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM information_schema.tables WHERE table_name = 'knowledge_links'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("table after down: %d %v", tables, err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM information_schema.tables WHERE table_name IN ('knowledge_nodes', 'documents', 'questions')`).Scan(&docs); err != nil || docs != 3 {
		t.Fatalf("the down script must leave the other tables alone: %d %v", docs, err)
	}
}
