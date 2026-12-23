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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/docintel"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestDocumentIntelligence(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), DocIntel: docintel.NewHandler(docintel.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "di-a-"+suffix+"@example.com", "di-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	var uidA string
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uidA); err != nil {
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

	prose := strings.Repeat("The course introduces data structures and how they are implemented and analysed in practice. ", 4)
	p1 := "Syllabus\nCourse Code: CS 2101  Credits: 4\nPrerequisites: Programming\nUnit 1: Arrays\n1.1 Pointers\n1.2 Strings\nUnit 2: Trees\n2.1 Binary trees\nText Books\nReference Books\n" + prose
	p2 := "Name    Marks    Grade\nAsha    82       A\nRavi    74       B\nMeena   91       A+\n" + prose
	var docID string
	if err := pool.QueryRow(ctx, `INSERT INTO documents (user_id, title, filename, mime_type, size_bytes, page_count, extracted_text) VALUES ($1::uuid, 'DS syllabus', 'ds.pdf', 'application/pdf', 1000, 2, $2) RETURNING id::text`,
		uidA, p1+"\f"+p2).Scan(&docID); err != nil {
		t.Fatal(err)
	}

	call(401, "GET", "/docintel/documents", "", nil)
	list := objs(call(200, "GET", "/docintel/documents", tokA, nil), "items")
	if len(list) != 1 || str(list[0], "status") != "not_analysed" {
		t.Fatalf("list: %v", list)
	}
	if d := call(200, "GET", "/docintel/documents/"+docID, tokA, nil); d["analysed"] != false {
		t.Fatalf("detail before analysis: %v", d)
	}

	// Another student sees nothing and can do nothing.
	if l := objs(call(200, "GET", "/docintel/documents", tokB, nil), "items"); len(l) != 0 {
		t.Fatalf("B list: %v", l)
	}
	call(404, "GET", "/docintel/documents/"+docID, tokB, nil)
	call(404, "POST", "/docintel/documents/"+docID+"/analyse", tokB, nil)
	call(404, "PUT", "/docintel/documents/"+docID+"/type", tokB, map[string]any{"doc_type": "other"})
	call(404, "POST", "/docintel/documents/"+docID+"/review", tokB, nil)
	call(404, "GET", "/docintel/documents/not-a-uuid", tokA, nil)

	d := call(200, "POST", "/docintel/documents/"+docID+"/analyse", tokA, nil)
	if str(d, "doc_type") != "syllabus" || str(d, "status") != "needs_review" || str(d, "doc_type_method") != "rules" {
		t.Fatalf("analysis: %v", d)
	}
	pages := objs(d, "pages")
	if len(pages) != 2 {
		t.Fatalf("pages: %v", pages)
	}
	if fl := fmt.Sprint(pages[1]["flags"]); !strings.Contains(fl, "table_suspected") {
		t.Fatalf("page 2 flags: %v", fl)
	}
	items := objs(d, "items")
	var topic, meta map[string]any
	nTopics := 0
	for _, it := range items {
		if str(it, "kind") == "syllabus_item" {
			nTopics++
			if topic == nil {
				topic = it
			}
			if it["page_number"] == nil || str(it, "method") == "" || str(it, "status") != "suggested" {
				t.Fatalf("item without provenance: %v", it)
			}
		}
		if str(it, "kind") == "metadata" && str(it, "label") == "course_code" {
			meta = it
		}
	}
	if nTopics < 4 || meta == nil || str(meta, "value") != "CS 2101" {
		t.Fatalf("items: topics=%d meta=%v", nTopics, meta)
	}

	// Review: confirm, correct, reject, and a foreign student cannot touch an item.
	topicID := str(topic, "id")
	call(404, "PATCH", "/docintel/items/"+topicID, tokB, map[string]any{"status": "confirmed"})
	call(422, "PATCH", "/docintel/items/"+topicID, tokA, map[string]any{"status": "authoritative"})
	call(422, "PATCH", "/docintel/items/"+topicID, tokA, map[string]any{"status": "confirmed", "value": "x"})
	call(422, "PATCH", "/docintel/items/"+topicID, tokA, map[string]any{"value": "   "})
	if it := call(200, "PATCH", "/docintel/items/"+topicID, tokA, map[string]any{"status": "confirmed"}); str(it, "status") != "confirmed" {
		t.Fatalf("confirm: %v", it)
	}
	metaID := str(meta, "id")
	fixed := call(200, "PATCH", "/docintel/items/"+metaID, tokA, map[string]any{"value": " CS  2102 "})
	if str(fixed, "status") != "corrected" || str(fixed, "value") != "CS 2102" || str(fixed, "original_value") != "CS 2101" {
		t.Fatalf("correct: %v", fixed)
	}
	var other map[string]any
	for _, it := range items {
		if str(it, "kind") == "syllabus_item" && str(it, "id") != topicID {
			other = it
			break
		}
	}
	call(200, "PATCH", "/docintel/items/"+str(other, "id"), tokA, map[string]any{"status": "rejected"})

	// Re-analysis keeps reviewed items and does not duplicate them.
	d = call(200, "POST", "/docintel/documents/"+docID+"/analyse", tokA, nil)
	statusOf := map[string]int{}
	for _, it := range objs(d, "items") {
		statusOf[str(it, "status")]++
		if str(it, "kind") == "metadata" && str(it, "label") == "course_code" && str(it, "value") == "CS 2101" {
			t.Fatalf("a corrected value came back as a new suggestion: %v", it)
		}
	}
	if statusOf["confirmed"] != 1 || statusOf["corrected"] != 1 || statusOf["rejected"] != 1 {
		t.Fatalf("reviewed items lost or duplicated: %v", statusOf)
	}

	// Student type override sticks across re-analysis and suppresses the outline.
	call(422, "PUT", "/docintel/documents/"+docID+"/type", tokA, map[string]any{"doc_type": "poem"})
	d = call(200, "PUT", "/docintel/documents/"+docID+"/type", tokA, map[string]any{"doc_type": "lecture_notes"})
	if str(d, "doc_type") != "lecture_notes" || str(d, "doc_type_method") != "student" {
		t.Fatalf("override: %v", d)
	}
	d = call(200, "POST", "/docintel/documents/"+docID+"/analyse", tokA, nil)
	if str(d, "doc_type") != "lecture_notes" || str(d, "doc_type_method") != "student" {
		t.Fatalf("override lost on re-analysis: %v", d)
	}
	for _, it := range objs(d, "items") {
		if str(it, "kind") == "syllabus_item" && str(it, "status") == "suggested" {
			t.Fatalf("outline suggested for a non-syllabus: %v", it)
		}
	}
	d = call(200, "POST", "/docintel/documents/"+docID+"/review", tokA, nil)
	if str(d, "status") != "ready" || d["reviewed_at"] == nil {
		t.Fatalf("review: %v", d)
	}
	l := objs(call(200, "GET", "/docintel/documents", tokA, nil), "items")
	if str(l[0], "status") != "ready" {
		t.Fatalf("list after review: %v", l)
	}

	// Plain text: a single page, and an empty-ish document is flagged rather than rejected.
	var tiny string
	if err := pool.QueryRow(ctx, `INSERT INTO documents (user_id, title, filename, mime_type, size_bytes, page_count, extracted_text) VALUES ($1::uuid, 'tiny', 't.txt', 'text/plain', 10, 0, 'hello') RETURNING id::text`, uidA).Scan(&tiny); err != nil {
		t.Fatal(err)
	}
	d = call(200, "POST", "/docintel/documents/"+tiny+"/analyse", tokA, nil)
	if str(d, "status") != "needs_review" || str(d, "doc_type") != "other" {
		t.Fatalf("tiny: %v", d)
	}
	if p := objs(d, "pages"); len(p) != 1 || str(p[0], "method") != "plain_text" {
		t.Fatalf("tiny pages: %v", p)
	}

	// Deleting a document removes everything derived from it.
	if _, err := pool.Exec(ctx, `DELETE FROM documents WHERE id = $1::uuid`, docID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM document_analyses WHERE document_id = $1::uuid) + (SELECT count(*) FROM document_pages WHERE document_id = $1::uuid) + (SELECT count(*) FROM document_extractions WHERE document_id = $1::uuid)`, docID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("derived rows left after delete: %d %v", n, err)
	}
}
