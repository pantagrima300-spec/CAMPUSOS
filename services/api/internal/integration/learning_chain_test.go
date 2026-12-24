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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/learning"
	lwire "github.com/AgrimaPant/campusos/services/api/internal/modules/learning/wire"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// TestStudyLoopChain walks the whole loop through the public API, one hop at a time, and asserts what each
// module hands to the next:
//
//	syllabus -> planner topics -> knowledge graph (linked, confirmed) -> planned sessions -> practice answers
//	-> adaptive estimates + mistakes -> learning profile -> revision suggestion -> back to the planner (as advice only)
//
// Every assertion names its link, so removing any hop fails with a message that says which one broke.
func TestStudyLoopChain(t *testing.T) {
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
	pstore := practice.NewPGStore(pool)
	astore := adaptive.NewPGStore(pool)
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(pstore),
		Knowledge: knowledge.NewHandler(knowledge.NewPGStore(pool)), Adaptive: adaptive.NewHandler(astore, pstore),
		Diagnosis: diagnosis.NewHandler(diagnosis.NewPGStore(pool)),
		Learning: learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool),
			lwire.Mastery(astore), lwire.Mistakes(diagnosis.NewPGStore(pool))),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "chain-a-"+suffix+"@example.com", "chain-b-"+suffix+"@example.com"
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
	sessionRows := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM study_sessions s JOIN users u ON u.id = s.user_id WHERE u.email = $1`, emailA).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	suggestionFor := func(tok, topicID string) (map[string]any, map[string]any) {
		t.Helper()
		rep := call(200, "GET", "/learning/revision-suggestions", tok, nil)
		for _, s := range objs(rep, "items") {
			if str(s, "topic_id") == topicID {
				return s, rep
			}
		}
		return nil, rep
	}

	// Link 1: the syllabus becomes planner topics.
	sub := str(call(201, "POST", "/academics/subjects", tokA, map[string]any{"name": "Programming in C", "semester": 2}), "id")
	syllabus := "Pointers\nArrays\nRecursion"
	if r := call(201, "POST", "/planner/subjects/"+sub+"/import", tokA, map[string]any{"text": syllabus}); r["created"] != 3.0 {
		t.Fatalf("link syllabus -> planner topics: %v", r)
	}
	topicID := map[string]string{}
	for _, tp := range objs(call(200, "GET", "/planner/topics", tokA, nil), "items") {
		topicID[str(tp, "title")] = str(tp, "id")
	}
	if len(topicID) != 3 || topicID["Pointers"] == "" {
		t.Fatalf("link syllabus -> planner topics: topics are %v", topicID)
	}

	// Link 2: the same syllabus in the knowledge graph attaches each node to its planner topic; the student confirms them.
	if r := call(201, "POST", "/knowledge/import", tokA, map[string]any{"subject_id": sub, "text": syllabus}); r["linked_topics"] != 3.0 {
		t.Fatalf("link planner topics -> graph: import should link all 3 nodes to topics: %v", r)
	}
	nodeID := map[string]string{}
	for _, n := range objs(call(200, "GET", "/knowledge/graph?subject_id="+sub, tokA, nil), "nodes") {
		if n["topic_id"] == nil || str(n, "topic_id") != topicID[str(n, "title")] {
			t.Fatalf("link planner topics -> graph: node %v is not tied to its planner topic", n)
		}
		nodeID[str(n, "title")] = str(n, "id")
		call(200, "PUT", "/knowledge/nodes/"+str(n, "id")+"/status", tokA, map[string]any{"status": "confirmed"})
	}
	if len(nodeID) != 3 {
		t.Fatalf("link planner topics -> graph: nodes are %v", nodeID)
	}

	// Nothing has been practised yet: the profile and the suggestions are honestly empty.
	if s, rep := suggestionFor(tokA, topicID["Pointers"]); s != nil || rep["considered"] != 0.0 {
		t.Fatalf("a new student must get no suggestions: %v", rep)
	}

	// Link 3: the planner schedules sessions for those topics (next Monday and Tuesday).
	call(200, "PUT", "/planner/settings", tokA, map[string]any{"max_minutes_per_day": 240, "session_minutes": 50, "break_minutes": 10,
		"windows": []any{map[string]any{"day_of_week": 1, "start_time": "08:00", "end_time": "12:00"}, map[string]any{"day_of_week": 2, "start_time": "08:00", "end_time": "12:00"}}})
	today := time.Now()
	monday := today.AddDate(0, 0, 1)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	plan := call(200, "POST", "/planner/plan/generate", tokA, map[string]any{"week_start": monday.Format("2006-01-02"), "now_local": today.Format("2006-01-02") + "T00:00"})
	var pointerSessions []string
	for _, s := range objs(plan, "sessions") {
		if str(s, "topic_id") == topicID["Pointers"] {
			pointerSessions = append(pointerSessions, str(s, "id"))
		}
	}
	if len(pointerSessions) == 0 {
		t.Fatalf("link graph/topics -> planned sessions: no session for Pointers: %v", plan)
	}
	planned := sessionRows()

	// Link 4: practice. Six wrong answers on Pointers, four right on Recursion, all through the real endpoints.
	mk := func(prompt, node string) string {
		id := str(call(201, "POST", "/practice/questions", tokA, map[string]any{"subject_id": sub, "kind": "short", "prompt": prompt, "model_answer": "m", "difficulty": 2}), "id")
		call(201, "POST", "/knowledge/nodes/"+node+"/links", tokA, map[string]any{"question_id": id})
		return id
	}
	type q struct {
		id      string
		correct bool
	}
	var qs []q
	for i := 0; i < 6; i++ {
		qs = append(qs, q{mk(fmt.Sprintf("pointer %d", i), nodeID["Pointers"]), false})
	}
	for i := 0; i < 4; i++ {
		qs = append(qs, q{mk(fmt.Sprintf("recursion %d", i), nodeID["Recursion"]), true})
	}
	sess := str(call(201, "POST", "/practice/sessions", tokA, map[string]any{"subject_id": sub, "count": 10, "unit": ""}), "id")
	for _, x := range qs {
		call(201, "POST", "/practice/sessions/"+sess+"/answers", tokA, map[string]any{"question_id": x.id, "self_correct": x.correct, "seconds": 5})
	}

	// Link 5: the adaptive engine now holds an estimate for each linked topic.
	var pointers map[string]any
	for _, e := range objs(call(200, "GET", "/adaptive/topics?subject_id="+sub, tokA, nil), "items") {
		if str(e, "node_id") == nodeID["Pointers"] {
			pointers = e
		}
	}
	if pointers == nil || pointers["enough_evidence"] != true || pointers["estimate"].(float64) >= 50 {
		t.Fatalf("link practice -> adaptive estimates: Pointers should have an estimate under 50, got %v", pointers)
	}

	// Link 6: the learning profile reflects both the estimate and the mistakes.
	prof := call(200, "GET", "/learning/profile", tokA, nil)
	seen := false
	for _, m := range objs(prof, "mastery") {
		if str(m, "node_id") == nodeID["Pointers"] && m["estimate"] != nil {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("link adaptive -> profile: Pointers mastery missing: %v", prof["mastery"])
	}
	if w := prof["mistakes"].(map[string]any)["wrong_answers"]; w != 6.0 {
		t.Fatalf("link practice -> diagnosis -> profile: wrong_answers = %v, want 6", w)
	}

	// Link 7: back to the planner. Pointers is weak, but a session is already planned, so it is not suggested again.
	if s, rep := suggestionFor(tokA, topicID["Pointers"]); s != nil || rep["already_planned"] != 1.0 {
		t.Fatalf("link profile -> revision: a topic with a planned session must not be suggested: %v", rep)
	}
	// Once those sessions are skipped, the weak topic is suggested, with its reason and evidence. Recursion (4/4) is not.
	for _, id := range pointerSessions {
		call(200, "PATCH", "/planner/sessions/"+id+"/status", tokA, map[string]any{"status": "skipped"})
	}
	s, rep := suggestionFor(tokA, topicID["Pointers"])
	if s == nil {
		t.Fatalf("link profile -> revision: weak Pointers should now be suggested: %v", rep)
	}
	if s["reason"] != "weak" || s["attempts"] != 6.0 || str(s, "text") == "" || str(s, "subject") != "Programming in C" || str(s, "topic") != "Pointers" {
		t.Fatalf("suggestion lacks its reason or evidence: %v", s)
	}
	if r, _ := suggestionFor(tokA, topicID["Recursion"]); r != nil {
		t.Fatalf("a topic answered 4/4 must not be suggested: %v", r)
	}

	// Suggestions are advice only: reading them changed no study session.
	if got := sessionRows(); got != planned {
		t.Fatalf("revision suggestions must never write to the plan: %d sessions before, %d after", planned, got)
	}

	// Another student sees none of this, and unauthenticated calls are refused.
	if o, rep := suggestionFor(tokB, topicID["Pointers"]); o != nil || len(objs(rep, "items")) != 0 {
		t.Fatalf("student B must not see A's suggestions: %v", rep)
	}
	call(401, "GET", "/learning/revision-suggestions", "", nil)
}
