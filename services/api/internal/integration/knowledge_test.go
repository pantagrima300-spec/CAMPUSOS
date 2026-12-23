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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestKnowledgeGraphEndToEnd(t *testing.T) {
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
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Knowledge: knowledge.NewHandler(knowledge.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "kg-a-"+suffix+"@example.com", "kg-b-"+suffix+"@example.com"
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
	call(401, "GET", K("/graph?subject_id=x"), "", nil)

	subject := func(tok, name string) string {
		return str(call(201, "POST", "/academics/subjects", tok, map[string]any{"name": name, "semester": 3}), "id")
	}
	ds, osub, bsub := subject(tokA, "Data Structures"), subject(tokA, "Operating Systems"), subject(tokB, "Biology")
	topic := func(title string) string {
		return str(call(200, "POST", "/planner/topics", tokA, map[string]any{"subject_id": ds, "title": title, "difficulty": 3, "estimated_minutes": 60}), "id")
	}
	tPointers, tArrays := topic("Pointers"), topic("Arrays")
	setTopic := func(id, status string) {
		if _, err := pool.Exec(ctx, `UPDATE topics SET status = $2 WHERE id = $1::uuid`, id, status); err != nil {
			t.Fatal(err)
		}
	}

	// ---- import: everything lands as a suggestion ----
	text := "Unit 1: Foundations\n1. Pointers\n2. Arrays\n2.1 Indexing\n"
	call(422, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": "   "})
	imp := call(201, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": text})
	if imp["created_nodes"] != 4.0 || imp["created_edges"] != 3.0 || imp["linked_topics"] != 2.0 || imp["skipped"] != 0.0 {
		t.Fatalf("import: %v", imp)
	}
	again := call(201, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": text})
	if again["created_nodes"] != 0.0 || again["created_edges"] != 0.0 || again["skipped"] != 4.0 {
		t.Fatalf("re-import must add nothing: %v", again)
	}
	g := call(200, "GET", K("/graph?subject_id="+ds), tokA, nil)
	byTitle := map[string]map[string]any{}
	for _, n := range list2(g, "nodes") {
		m := n.(map[string]any)
		byTitle[str(m, "title")] = m
		if m["origin"] != "extracted" || m["status"] != "suggested" || m["confidence"] == nil || m["method"] == nil {
			t.Fatalf("extracted nodes must carry provenance and wait for review: %v", m)
		}
	}
	if len(byTitle) != 4 || byTitle["Pointers"]["topic_id"] != tPointers || byTitle["Arrays"]["topic_id"] != tArrays || byTitle["Indexing"]["topic_id"] != nil {
		t.Fatalf("nodes: %v", byTitle)
	}
	for _, e := range list2(g, "edges") {
		if m := e.(map[string]any); m["kind"] != "CONTAINS" || m["status"] != "suggested" || m["origin"] != "extracted" {
			t.Fatalf("edge: %v", m)
		}
	}
	pointers, arrays, indexing := str(byTitle["Pointers"], "id"), str(byTitle["Arrays"], "id"), str(byTitle["Indexing"], "id")

	// ---- isolation ----
	call(404, "GET", K("/graph?subject_id="+ds), tokB, nil)
	call(404, "POST", K("/import"), tokB, map[string]any{"subject_id": ds, "text": "Unit 1"})
	call(404, "PUT", K("/nodes/"+arrays+"/status"), tokB, map[string]any{"status": "confirmed"})
	call(404, "DELETE", K("/nodes/"+arrays), tokB, nil)
	call(404, "GET", K("/nodes/"+arrays+"/prerequisites"), tokB, nil)
	bnode := str(call(201, "POST", K("/nodes"), tokB, map[string]any{"subject_id": bsub, "kind": "topic", "title": "Cells"}), "id")
	call(404, "POST", K("/edges"), tokB, map[string]any{"from_id": bnode, "to_id": arrays, "kind": "REQUIRES"})
	call(404, "POST", K("/edges"), tokA, map[string]any{"from_id": arrays, "to_id": bnode, "kind": "REQUIRES"})
	call(404, "POST", K("/nodes"), tokB, map[string]any{"subject_id": ds, "kind": "topic", "title": "Hijack"})
	if gb := call(200, "GET", K("/graph?subject_id="+bsub), tokB, nil); len(list2(gb, "nodes")) != 1 {
		t.Fatalf("B sees: %v", gb)
	}

	// ---- constraints in the database itself ----
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_nodes (user_id, subject_id, kind, title, origin, status)
		SELECT user_id, id, 'topic', 'forged', 'student', 'suggested' FROM subjects WHERE id = $1::uuid`, ds); err == nil {
		t.Fatal("a student-made node must not be allowed to be merely suggested")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_edges (user_id, from_id, to_id, kind, origin, status)
		SELECT s.user_id, $1::uuid, $2::uuid, 'REQUIRES', 'student', 'confirmed' FROM subjects s WHERE s.id = $3::uuid`, arrays, bnode, ds); err == nil {
		t.Fatal("an edge between two students' nodes must be impossible")
	}

	// ---- prerequisites, gaps and the confirmed-only rule ----
	gaps := call(200, "GET", K("/gaps?subject_id="+ds), tokA, nil)
	if len(list2(gaps, "gaps")) != 0 {
		t.Fatalf("no confirmed relationships yet: %v", gaps)
	}
	call(201, "POST", K("/edges"), tokA, map[string]any{"from_id": arrays, "to_id": pointers, "kind": "REQUIRES"})
	setTopic(tArrays, "in_progress")
	gaps = call(200, "GET", K("/gaps?subject_id="+ds), tokA, nil)
	gl := list2(gaps, "gaps")
	if len(gl) != 1 || !strings.Contains(str(gl[0].(map[string]any), "reason"), `"Arrays", which needs "Pointers"`) {
		t.Fatalf("gaps: %v", gaps)
	}
	setTopic(tPointers, "in_progress")
	if gaps = call(200, "GET", K("/gaps?subject_id="+ds), tokA, nil); len(list2(gaps, "gaps")) != 0 {
		t.Fatalf("started prerequisite is no gap: %v", gaps)
	}
	setTopic(tPointers, "not_started")
	memory := str(call(201, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "concept", "title": "Memory"}), "id")
	call(201, "POST", K("/edges"), tokA, map[string]any{"from_id": pointers, "to_id": memory, "kind": "REQUIRES"})
	pre := list(call(200, "GET", K("/nodes/"+arrays+"/prerequisites"), tokA, nil))
	if len(pre) != 2 || pre[0].(map[string]any)["depth"] != 1.0 || pre[1].(map[string]any)["depth"] != 2.0 || pre[1].(map[string]any)["all_confirmed"] != true {
		t.Fatalf("transitive prerequisites: %v", pre)
	}
	if rep := call(200, "GET", K("/gaps?subject_id="+ds), tokA, nil); rep["unlinked_prerequisites"] != 1.0 { // Memory has no planner topic
		t.Fatalf("unlinked: %v", rep)
	}
	// A suggested prerequisite is visible only when asked for, and never counts as confirmed.
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_edges (user_id, from_id, to_id, kind, origin, method, confidence, status)
		SELECT user_id, $1::uuid, $2::uuid, 'REQUIRES', 'extracted', 'test', 0.4, 'suggested' FROM knowledge_nodes WHERE id = $1::uuid`, indexing, pointers); err != nil {
		t.Fatal(err)
	}
	if p := list(call(200, "GET", K("/nodes/"+indexing+"/prerequisites"), tokA, nil)); len(p) != 0 {
		t.Fatalf("suggested edges are hidden by default: %v", p)
	}
	if p := list(call(200, "GET", K("/nodes/"+indexing+"/prerequisites?include_suggested=true"), tokA, nil)); len(p) != 2 || p[0].(map[string]any)["all_confirmed"] != false {
		t.Fatalf("include_suggested: %v", p)
	}

	// ---- structural rules ----
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": memory, "to_id": arrays, "kind": "REQUIRES"})   // cycle through the chain
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": pointers, "to_id": arrays, "kind": "REQUIRES"}) // direct cycle
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": arrays, "to_id": pointers, "kind": "REQUIRES"}) // duplicate
	unit2 := str(call(201, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "unit", "title": "Unit 2"}), "id")
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": unit2, "to_id": arrays, "kind": "CONTAINS"})   // already has a parent
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": indexing, "to_id": unit2, "kind": "CONTAINS"}) // a subtopic cannot contain a unit
	osNode := str(call(201, "POST", K("/nodes"), tokA, map[string]any{"subject_id": osub, "kind": "topic", "title": "Memory management"}), "id")
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": unit2, "to_id": osNode, "kind": "CONTAINS"}) // not across subjects
	call(201, "POST", K("/edges"), tokA, map[string]any{"from_id": osNode, "to_id": pointers, "kind": "RELATED_TO"})
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": pointers, "to_id": osNode, "kind": "RELATED_TO"}) // symmetric duplicate
	if g = call(200, "GET", K("/graph?subject_id="+ds), tokA, nil); len(list2(g, "external")) != 1 {
		t.Fatalf("cross-subject neighbour should be listed as external: %v", g["external"])
	}
	call(422, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "topic", "title": "x", "parent_id": "nope"})
	call(409, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "concept", "title": "memory"}) // duplicate title, any case
	child := call(201, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "topic", "title": "Linked lists", "parent_id": unit2})
	if child["origin"] != "student" || child["status"] != "confirmed" {
		t.Fatalf("student node: %v", child)
	}
	call(422, "PUT", K("/nodes/"+str(child, "id")+"/status"), tokA, map[string]any{"status": "suggested"})
	call(404, "PUT", K("/nodes/"+str(child, "id")), tokA, map[string]any{"title": "Linked lists", "topic_id": "11111111-1111-4111-8111-111111111111"})

	// ---- review ----
	n := call(200, "PUT", K("/nodes/"+indexing+"/status"), tokA, map[string]any{"status": "confirmed"})
	if n["status"] != "confirmed" || n["origin"] != "extracted" {
		t.Fatalf("confirming keeps provenance: %v", n)
	}
	var placement string
	if err := pool.QueryRow(ctx, `SELECT status FROM knowledge_edges WHERE to_id = $1::uuid AND kind = 'CONTAINS'`, indexing).Scan(&placement); err != nil || placement != "confirmed" {
		t.Fatalf("confirming a node confirms its placement: %q %v", placement, err)
	}
	call(200, "PUT", K("/nodes/"+arrays+"/status"), tokA, map[string]any{"status": "rejected"})
	if gaps = call(200, "GET", K("/gaps?subject_id="+ds), tokA, nil); len(list2(gaps, "gaps")) != 0 {
		t.Fatalf("a rejected node leaves no gaps: %v", gaps)
	}
	if p := list(call(200, "GET", K("/nodes/"+pointers+"/prerequisites"), tokA, nil)); len(p) != 1 { // still needs Memory
		t.Fatalf("prerequisites after reject: %v", p)
	}
	call(409, "POST", K("/edges"), tokA, map[string]any{"from_id": arrays, "to_id": memory, "kind": "REQUIRES"}) // rejected node
	var rejectedEdge string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM knowledge_edges WHERE from_id = $1::uuid AND to_id = $2::uuid AND kind = 'REQUIRES'`, arrays, pointers).Scan(&rejectedEdge); err != nil {
		t.Fatal(err)
	}
	call(409, "PUT", K("/edges/"+rejectedEdge+"/status"), tokA, map[string]any{"status": "confirmed"}) // cannot revive onto a rejected node
	call(200, "PUT", K("/nodes/"+arrays+"/status"), tokA, map[string]any{"status": "confirmed"})
	call(200, "PUT", K("/edges/"+rejectedEdge+"/status"), tokA, map[string]any{"status": "confirmed"})

	// ---- bulk review: first settle what the import above left suggested, so the counts below are exact ----
	call(200, "POST", K("/bulk"), tokA, map[string]any{"subject_id": ds, "action": "confirm_suggested"})
	call(201, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": "Unit 9\nTrees"})
	b := call(200, "POST", K("/bulk"), tokA, map[string]any{"subject_id": ds, "action": "discard_suggested"})
	if b["nodes"] != 2.0 || b["edges"] != 1.0 {
		t.Fatalf("discard: %v", b)
	}
	call(201, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": "Unit 9\nTrees"})
	b = call(200, "POST", K("/bulk"), tokA, map[string]any{"subject_id": ds, "action": "confirm_suggested"})
	if b["nodes"] != 2.0 || b["edges"] != 1.0 {
		t.Fatalf("confirm: %v", b)
	}
	call(422, "POST", K("/bulk"), tokA, map[string]any{"subject_id": ds, "action": "nuke"})

	// ---- caps ----
	savedNodes := knowledge.MaxNodes
	knowledge.MaxNodes = 0
	call(409, "POST", K("/nodes"), tokA, map[string]any{"subject_id": ds, "kind": "topic", "title": "Over the cap"})
	call(409, "POST", K("/import"), tokA, map[string]any{"subject_id": ds, "text": "Another"})
	knowledge.MaxNodes = savedNodes

	// ---- delete cascades ----
	call(204, "DELETE", K("/nodes/"+pointers), tokA, nil)
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_edges WHERE from_id = $1::uuid OR to_id = $1::uuid`, pointers).Scan(&left); err != nil || left != 0 {
		t.Fatalf("edges left: %d %v", left, err)
	}
	call(404, "DELETE", K("/nodes/"+pointers), tokA, nil)
	// Deleting the planner topic keeps the node and only unlinks it.
	call(204, "DELETE", "/planner/topics/"+tArrays, tokA, nil)
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_nodes WHERE id = $1::uuid AND topic_id IS NULL`, arrays).Scan(&left); err != nil || left != 1 {
		t.Fatalf("node should survive topic deletion unlinked: %d %v", left, err)
	}
	// Deleting a subject takes its graph with it.
	call(204, "DELETE", "/academics/subjects/"+osub, tokA, nil)
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_nodes WHERE id = $1::uuid`, osNode).Scan(&left); err != nil || left != 0 {
		t.Fatalf("subject deletion should remove its nodes: %d %v", left, err)
	}
}

// The down migration is applied by hand, so prove it works (inside a transaction that is rolled back).
func TestKnowledgeDownMigration(t *testing.T) {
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
	// Rollbacks run newest first: 0015 and 0013 depend on the tables 0012 creates.
	var sqlText []byte
	for _, f := range []string{"0015_pyq", "0013_knowledge_links", "0012_knowledge_graph"} {
		b, err := os.ReadFile("../../migrations/down/" + f + ".down.sql")
		if err != nil {
			t.Fatal(err)
		}
		sqlText = append(sqlText, b...)
		sqlText = append(sqlText, '\n')
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, string(sqlText)); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	var tables, rows int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM information_schema.tables WHERE table_name IN ('knowledge_nodes', 'knowledge_edges')`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("tables after down: %d %v", tables, err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM schema_migrations WHERE version = '0012'`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("bookkeeping row after down: %d %v", rows, err)
	}
}
