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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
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

func objs(m map[string]any, k string) []map[string]any {
	var out []map[string]any
	for _, v := range list2(m, k) {
		if o, ok := v.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

func TestAdaptiveNextAndConfidence(t *testing.T) {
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
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)), Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(pstore),
		Knowledge: knowledge.NewHandler(knowledge.NewPGStore(pool)),
		Adaptive:  adaptive.NewHandler(adaptive.NewPGStore(pool), pstore),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "adp-a-"+suffix+"@example.com", "adp-b-"+suffix+"@example.com"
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
	sub := str(call(201, "POST", "/academics/subjects", tokA, map[string]any{"name": "Programming in C", "semester": 2}), "id")
	node := func(title string) string {
		return str(call(201, "POST", "/knowledge/nodes", tokA, map[string]any{"subject_id": sub, "kind": "topic", "title": title}), "id")
	}
	pointers, arrays := node("Pointers"), node("Arrays")
	call(201, "POST", "/knowledge/edges", tokA, map[string]any{"from_id": arrays, "to_id": pointers, "kind": "REQUIRES"})
	mk := func(prompt string, nodeID string) string {
		id := str(call(201, "POST", "/practice/questions", tokA, map[string]any{"subject_id": sub, "kind": "short", "prompt": prompt, "model_answer": "m", "difficulty": 2}), "id")
		if nodeID != "" {
			call(201, "POST", "/knowledge/nodes/"+nodeID+"/links", tokA, map[string]any{"question_id": id})
		}
		return id
	}
	p1, p2, p3 := mk("pointer one", pointers), mk("pointer two", pointers), mk("pointer three", pointers)
	a1, loose := mk("array one", arrays), mk("loose one", "")

	// Before any answers: everything is unseen, but the array question waits on its prerequisite only once
	// that prerequisite has enough evidence, so nothing is held back yet.
	first := call(200, "GET", "/adaptive/next?subject_id="+sub+"&limit=10", tokA, nil)
	if n := len(list2(first, "items")); n != 5 || first["considered"] != 5.0 || str(first, "statement") == "" {
		t.Fatalf("fresh bank: %v", first)
	}

	// Answer the three pointer questions wrong; the first with high confidence.
	sess := str(call(201, "POST", "/practice/sessions", tokA, map[string]any{"subject_id": sub, "count": 10, "unit": ""}), "id")
	ans := func(want int, qid string, conf any) map[string]any {
		body := map[string]any{"question_id": qid, "self_correct": false, "seconds": 5}
		if conf != nil {
			body["confidence"] = conf
		}
		return call(want, "POST", "/practice/sessions/"+sess+"/answers", tokA, body)
	}
	ans(422, p1, 4.0)
	ans(422, p1, 0.0)
	if r := ans(201, p1, 3.0); r["confidence"] != 3.0 {
		t.Fatalf("confidence is echoed back: %v", r)
	}
	if r := ans(201, p2, nil); r["confidence"] != nil {
		t.Fatalf("confidence is optional: %v", r)
	}
	ans(201, p3, 2.0)
	if v := call(200, "GET", "/practice/sessions/"+sess, tokA, nil); len(list2(v, "questions")) != 5 {
		t.Fatalf("session: %v", v)
	}

	r := call(200, "GET", "/adaptive/next?subject_id="+sub+"&limit=10", tokA, nil)
	items := objs(r, "items")
	ids := []string{}
	for _, it := range items {
		ids = append(ids, str(it, "question_id"))
	}
	if len(ids) != 4 || ids[0] != p1 || ids[3] != loose {
		t.Fatalf("order: want p1 first and loose last, array question held back: %v", ids)
	}
	for _, id := range ids {
		if id == a1 {
			t.Fatal("array question must wait for its weak prerequisite")
		}
	}
	first0 := items[0]
	sum := 0.0
	codes := map[string]bool{}
	for _, x := range objs(first0, "reasons") {
		sum += x["points"].(float64)
		codes[str(x, "code")] = true
	}
	if sum != first0["score"].(float64) || !codes["wrong_last"] || !codes["confident_wrong"] || !codes["weak_topic"] || !codes["prereq_for"] {
		t.Fatalf("reasons: %v", first0)
	}

	// A session built from the recommendations keeps their order and only holds the user's questions.
	s := call(201, "POST", "/adaptive/session", tokA, map[string]any{"subject_id": sub, "limit": 3})
	qs := objs(call(200, "GET", "/practice/sessions/"+str(s, "session_id"), tokA, nil), "questions")
	if len(qs) != 3 || str(qs[0], "id") != p1 {
		t.Fatalf("adaptive session: %v", qs)
	}

	// validation and isolation
	call(422, "GET", "/adaptive/next?limit=0", tokA, nil)
	call(422, "GET", "/adaptive/next?limit=21", tokA, nil)
	call(422, "GET", "/adaptive/next?subject_id=nope", tokA, nil)
	call(401, "GET", "/adaptive/next", "", nil)
	if other := call(200, "GET", "/adaptive/next?subject_id="+sub, tokB, nil); len(list2(other, "items")) != 0 || other["considered"] != 0.0 {
		t.Fatalf("another user sees nothing: %v", other)
	}
	call(422, "POST", "/adaptive/session", tokB, map[string]any{"subject_id": sub})

	// topic estimates: three misses on Pointers are enough to show a (wide) estimate; Arrays is listed but has no answers, so no estimate
	te := call(200, "GET", "/adaptive/topics?subject_id="+sub, tokA, nil)
	ts2 := objs(te, "items")
	if len(ts2) != 2 || str(ts2[0], "title") != "Pointers" || ts2[1]["enough_evidence"] != false || ts2[1]["estimate"] != nil || ts2[0]["enough_evidence"] != true || ts2[0]["confident_errors"] != 1.0 || ts2[0]["attempts"] != 3.0 {
		t.Fatalf("topic estimates: %v", te)
	}
	if lo, hi := ts2[0]["low"].(float64), ts2[0]["high"].(float64); lo != 0 || hi < 20 || hi > 60 {
		t.Fatalf("a wide interval after 3 answers: %v-%v", lo, hi)
	}
	if str(te, "statement") == "" {
		t.Fatal("estimate statement missing")
	}
	if r2 := call(200, "GET", "/adaptive/next?subject_id="+sub, tokA, nil); r2["due_for_review"] != 0.0 {
		t.Fatalf("only wrong answers so far, none is a review: %v", r2["due_for_review"])
	}
	if o := call(200, "GET", "/adaptive/topics", tokB, nil); len(objs(o, "items")) != 0 {
		t.Fatalf("another user: %v", o)
	}
	call(401, "GET", "/adaptive/topics", "", nil)
	call(422, "GET", "/adaptive/topics?subject_id=nope", tokA, nil)

	// evaluation: three answers so far, so everything is reported with its sample size and no verdict
	ev := call(200, "GET", "/adaptive/evaluation?subject_id="+sub, tokA, nil)
	fc := ev["forecast"].(map[string]any)
	cov := ev["coverage"].(map[string]any)
	if cov["attempts"] != 3.0 || cov["questions"] != 5.0 || cov["attempted"] != 3.0 || cov["attempts_with_confidence"] != 2.0 {
		t.Fatalf("coverage: %v", cov)
	}
	if !strings.Contains(str(fc, "verdict"), "Too few") || len(objs(ev, "calibration")) != 3 || len(list2(ev, "not_measured")) == 0 {
		t.Fatalf("evaluation: %v", ev)
	}
	if eng := ev["engagement"].(map[string]any); eng["adaptive_sessions"] != 1.0 || eng["sessions"] != 2.0 {
		t.Fatalf("engagement: %v", eng)
	}
	if o := call(200, "GET", "/adaptive/evaluation", tokB, nil); o["coverage"].(map[string]any)["attempts"] != 0.0 {
		t.Fatalf("another user: %v", o)
	}
	call(401, "GET", "/adaptive/evaluation", "", nil)
	call(422, "GET", "/adaptive/evaluation?subject_id=nope", tokA, nil)
}
