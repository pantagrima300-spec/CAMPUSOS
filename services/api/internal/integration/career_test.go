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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/career"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestCareerEndToEnd(t *testing.T) {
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
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Career: career.NewHandler(career.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "car-a-"+suffix+"@example.com", "car-b-"+suffix+"@example.com"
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
	K := func(p string) string { return "/career" + p }

	for _, p := range []string{"/overview", "/dsa", "/projects", "/opportunities"} {
		call(401, "GET", K(p), "", nil)
	}

	// ---- DSA ----
	call(422, "POST", K("/dsa"), tokA, map[string]any{"title": "x", "topic": "astrology"})
	call(422, "POST", K("/dsa"), tokA, map[string]any{"title": "x", "topic": "arrays", "url": "javascript:alert(1)"})
	d1 := call(201, "POST", K("/dsa"), tokA, map[string]any{"title": "Two Sum", "topic": "hashing", "difficulty": 1, "platform": "LeetCode", "url": "https://leetcode.com/problems/two-sum"})
	if d1["status"] != "todo" || d1["solved_at"] != nil || d1["last_practiced_at"] != nil {
		t.Fatalf("a new todo has no timestamps: %v", d1)
	}
	id1 := str(d1, "id")
	upd := func(id, status string) map[string]any {
		return call(200, "PUT", K("/dsa/"+id), tokA, map[string]any{"title": "Two Sum", "topic": "hashing", "difficulty": 1, "status": status})
	}
	if u := upd(id1, "attempted"); u["last_practiced_at"] == nil || u["solved_at"] != nil {
		t.Fatalf("attempted: %v", u)
	}
	solved := upd(id1, "solved")
	if solved["solved_at"] == nil {
		t.Fatalf("solved: %v", solved)
	}
	stamp := solved["solved_at"]
	if again := upd(id1, "solved"); again["solved_at"] != stamp {
		t.Fatalf("re-saving a solved item must not move solved_at: %v vs %v", again["solved_at"], stamp)
	}
	if back := upd(id1, "todo"); back["solved_at"] != nil {
		t.Fatalf("back to todo clears solved_at: %v", back)
	}
	upd(id1, "solved")
	call(201, "POST", K("/dsa"), tokA, map[string]any{"title": "Reverse list", "topic": "linked_list", "status": "revisit"})
	if l := list(call(200, "GET", K("/dsa?topic=hashing"), tokA, nil)); len(l) != 1 {
		t.Fatalf("topic filter: %v", l)
	}
	if l := list(call(200, "GET", K("/dsa?q=reverse"), tokA, nil)); len(l) != 1 {
		t.Fatalf("search: %v", l)
	}
	call(400, "GET", K("/dsa?topic=nope"), tokA, nil)

	// ---- isolation ----
	call(404, "PUT", K("/dsa/"+id1), tokB, map[string]any{"title": "hijack", "topic": "arrays"})
	call(404, "DELETE", K("/dsa/"+id1), tokB, nil)
	call(404, "DELETE", K("/dsa/not-an-id"), tokA, nil)
	if l := list(call(200, "GET", K("/dsa"), tokB, nil)); len(l) != 0 {
		t.Fatalf("B sees A's items: %v", l)
	}

	// ---- cap, enforced under the advisory lock ----
	saved := career.MaxDSA
	career.MaxDSA = 2
	call(409, "POST", K("/dsa"), tokA, map[string]any{"title": "Third", "topic": "arrays"})
	career.MaxDSA = saved

	// ---- projects ----
	call(422, "POST", K("/projects"), tokA, map[string]any{"title": "P", "repo_url": "ftp://x.org/r"})
	call(422, "POST", K("/projects"), tokA, map[string]any{"title": "P", "highlights": []string{"1", "2", "3", "4", "5", "6"}})
	p := call(201, "POST", K("/projects"), tokA, map[string]any{"title": "CampusOS", "summary": "A student-first workspace for coursework, practice and placement preparation.", "tech": []string{"Go", "go", "React"}, "status": "shipped", "featured": true, "started_on": "2026-01-15"})
	if len(p["tech"].([]any)) != 2 || p["started_on"] != "2026-01-15" || len(p["gaps"].([]any)) != 2 {
		t.Fatalf("project: %v", p) // shipped without repo link and without highlights
	}
	pid := str(p, "id")
	p = call(200, "PUT", K("/projects/"+pid), tokA, map[string]any{"title": "CampusOS", "summary": "A student-first workspace for coursework, practice and placement preparation.", "tech": []string{"Go"}, "status": "shipped", "repo_url": "https://github.com/AgrimaPant/campusos", "highlights": []string{"Isolated code runner"}})
	if len(p["gaps"].([]any)) != 0 || p["started_on"] != nil || p["featured"] != false {
		t.Fatalf("updated project: %v", p)
	}
	call(404, "PUT", K("/projects/"+pid), tokB, map[string]any{"title": "hijack"})
	call(404, "DELETE", K("/projects/"+pid), tokB, nil)

	// ---- opportunities ----
	call(422, "POST", K("/opportunities"), tokA, map[string]any{"kind": "job", "title": "SDE"}) // no source
	call(422, "POST", K("/opportunities"), tokA, map[string]any{"kind": "lottery", "title": "SDE", "source_label": "x"})
	dl := time.Now().Add(3 * 24 * time.Hour).UTC().Format(time.RFC3339)
	o := call(201, "POST", K("/opportunities"), tokA, map[string]any{"kind": "internship", "title": "SDE Intern", "organisation": "Acme", "source_label": "Placement cell notice", "url": "https://acme.example/jobs/1", "deadline": dl})
	oid := str(o, "id")
	if o["status"] != "saved" || len(o["events"].([]any)) != 0 || o["applied_at"] != nil {
		t.Fatalf("new opportunity: %v", o)
	}
	o = call(200, "PUT", K("/opportunities/"+oid+"/status"), tokA, map[string]any{"status": "applied", "note": "Submitted on portal"})
	appliedAt := o["applied_at"]
	if appliedAt == nil || len(o["events"].([]any)) != 1 || o["events"].([]any)[0].(map[string]any)["status_to"] != "applied" {
		t.Fatalf("applied: %v", o)
	}
	o = call(200, "PUT", K("/opportunities/"+oid+"/status"), tokA, map[string]any{"status": "applied"}) // no change: no new history
	if len(o["events"].([]any)) != 1 {
		t.Fatalf("same status must not add history: %v", o["events"])
	}
	call(422, "PUT", K("/opportunities/"+oid+"/status"), tokA, map[string]any{"status": "hired"})
	at := time.Now().Add(30 * time.Hour).UTC().Format(time.RFC3339)
	call(422, "POST", K("/opportunities/"+oid+"/events"), tokA, map[string]any{"kind": "status_change", "at": at})
	o = call(201, "POST", K("/opportunities/"+oid+"/events"), tokA, map[string]any{"kind": "interview", "at": at, "note": "Round 1, DSA"})
	var evID string
	for _, e := range o["events"].([]any) {
		if e.(map[string]any)["kind"] == "interview" {
			evID = str(e.(map[string]any), "id")
		}
	}
	if evID == "" {
		t.Fatalf("event not stored: %v", o)
	}
	var statusEv string
	for _, e := range o["events"].([]any) {
		if e.(map[string]any)["kind"] == "status_change" {
			statusEv = str(e.(map[string]any), "id")
		}
	}
	call(404, "DELETE", K("/opportunities/"+oid+"/events/"+statusEv), tokA, nil) // history is not editable
	call(404, "DELETE", K("/opportunities/"+oid+"/events/"+evID), tokB, nil)
	call(404, "GET", K("/opportunities/"+oid), tokB, nil)
	call(404, "PUT", K("/opportunities/"+oid+"/status"), tokB, map[string]any{"status": "offer"})
	call(404, "POST", K("/opportunities/"+oid+"/events"), tokB, map[string]any{"kind": "note", "at": at})
	call(404, "DELETE", K("/opportunities/"+oid), tokB, nil)
	o = call(200, "PUT", K("/opportunities/"+oid), tokA, map[string]any{"kind": "internship", "title": "SDE Intern (updated)", "organisation": "Acme", "source_label": "Placement cell notice", "deadline": dl})
	if o["title"] != "SDE Intern (updated)" || o["status"] != "applied" || o["url"] != nil || len(o["events"].([]any)) != 2 {
		t.Fatalf("edit must keep status and history: %v", o)
	}
	late := call(201, "POST", K("/opportunities"), tokA, map[string]any{"kind": "hackathon", "title": "Hack", "source_label": "Friend", "status": "applying", "deadline": time.Now().Add(2 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	if len(late["events"].([]any)) != 1 {
		t.Fatalf("creating in a later status records it: %v", late)
	}
	if l := list(call(200, "GET", K("/opportunities?status=applied"), tokA, nil)); len(l) != 1 {
		t.Fatalf("status filter: %v", l)
	}
	if l := list(call(200, "GET", K("/opportunities?q=acme"), tokA, nil)); len(l) != 1 {
		t.Fatalf("search by organisation: %v", l)
	}

	// ---- checklist ----
	call(404, "PUT", K("/checklist/bribe"), tokA, map[string]any{"done": true})
	call(204, "PUT", K("/checklist/resume"), tokA, map[string]any{"done": true})
	call(204, "PUT", K("/checklist/resume"), tokA, map[string]any{"done": true}) // idempotent

	// ---- overview ----
	ov := call(200, "GET", K("/overview"), tokA, nil)
	dsa := ov["dsa"].(map[string]any)
	if dsa["total"] != 2.0 || dsa["solved"] != 1.0 || dsa["covered_topics"] != 1.0 {
		t.Fatalf("dsa: %v", dsa)
	}
	if pr := ov["projects"].(map[string]any); pr["total"] != 1.0 || pr["shipped"] != 1.0 || pr["with_gaps"] != 0.0 {
		t.Fatalf("projects: %v", pr)
	}
	opp := ov["opportunities"].(map[string]any)
	if opp["total"] != 2.0 || opp["open"] != 2.0 || len(opp["events"].([]any)) != 1 || len(opp["deadlines"].([]any)) != 1 {
		t.Fatalf("opportunities: %v", opp)
	}
	if ck := ov["checklist"].([]any); ck[0].(map[string]any)["key"] != "resume" || ck[0].(map[string]any)["done"] != true || ck[1].(map[string]any)["done"] != false {
		t.Fatalf("checklist: %v", ck)
	}
	recs := list2(ov, "recommendations")
	kinds := map[string]bool{}
	for _, r := range recs {
		kinds[r.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["event_soon"] || !kinds["deadline_soon"] {
		t.Fatalf("an interview and a deadline within days must both be recommended: %v", recs)
	}
	ovB := call(200, "GET", K("/overview"), tokB, nil)
	if ovB["dsa"].(map[string]any)["total"] != 0.0 || ovB["opportunities"].(map[string]any)["total"] != 0.0 || ovB["projects"].(map[string]any)["total"] != 0.0 {
		t.Fatalf("B must see none of A's data: %v", ovB)
	}

	// ---- deleting an opportunity removes its history ----
	call(204, "DELETE", K("/opportunities/"+oid), tokA, nil)
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM opportunity_events WHERE opportunity_id = $1::uuid`, oid).Scan(&left); err != nil || left != 0 {
		t.Fatalf("events left after delete: %d %v", left, err)
	}
	call(404, "GET", K("/opportunities/"+oid), tokA, nil)
	call(204, "DELETE", K("/dsa/"+id1), tokA, nil)
	call(204, "DELETE", K("/projects/"+pid), tokA, nil)
}
