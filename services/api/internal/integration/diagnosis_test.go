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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestErrorDiagnosis(t *testing.T) {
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
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Diagnosis: diagnosis.NewHandler(diagnosis.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "dg-a-"+suffix+"@example.com", "dg-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	var uid string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uid); err != nil {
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
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return id
	}

	sub := one(`INSERT INTO subjects (user_id, name, semester) VALUES ($1::uuid, 'C Programming', 2) RETURNING id::text`, uid)
	node := func(title string) string {
		return one(`INSERT INTO knowledge_nodes (user_id, subject_id, kind, title, origin, status) VALUES ($1::uuid, $2::uuid, 'topic', $3, 'student', 'confirmed') RETURNING id::text`, uid, sub, title)
	}
	pointers, arrays := node("Pointers"), node("Arrays")
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_edges (user_id, from_id, to_id, kind, origin, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 'REQUIRES', 'student', 'confirmed')`, uid, pointers, arrays); err != nil {
		t.Fatal(err)
	}
	short := func(prompt string) string {
		return one(`INSERT INTO questions (user_id, subject_id, kind, prompt, model_answer) VALUES ($1::uuid, $2::uuid, 'short', $3, 'm') RETURNING id::text`, uid, sub, prompt)
	}
	link := func(n, q string) {
		if _, err := pool.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id, question_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, uid, n, q); err != nil {
			t.Fatal(err)
		}
	}
	qa1, qa2, qa3, qp2 := short("Array index of last element?"), short("Array decay?"), short("2D array layout?"), short("What is a null pointer?")
	qp := one(`INSERT INTO questions (user_id, subject_id, kind, prompt, numeric_answer, numeric_tolerance) VALUES ($1::uuid, $2::uuid, 'numerical', 'Address of a[3] if a starts at 100 and ints are 4 bytes, minus 100?', 12, 0.01) RETURNING id::text`, uid, sub)
	for _, q := range []string{qa1, qa2, qa3} {
		link(arrays, q)
	}
	link(pointers, qp)
	link(pointers, qp2)
	doc := one(`INSERT INTO documents (user_id, title, filename, mime_type, size_bytes, page_count, extracted_text) VALUES ($1::uuid, 'Array notes', 'a.txt', 'text/plain', 5, 0, 'x') RETURNING id::text`, uid)
	if _, err := pool.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id, document_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, uid, arrays, doc); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	attempt := func(q string, ago time.Duration, ok bool, resp *float64, conf *int) string {
		sess := one(`INSERT INTO practice_sessions (user_id) VALUES ($1::uuid) RETURNING id::text`, uid)
		return one(`INSERT INTO question_attempts (user_id, session_id, question_id, is_correct, numeric_response, confidence, created_at) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7) RETURNING id::text`,
			uid, sess, q, ok, resp, conf, now.Add(-ago))
	}
	day := 24 * time.Hour
	attempt(qa1, 5*day, false, nil, nil)
	attempt(qa2, 4*day, false, nil, nil)
	attempt(qa3, 3*day, false, nil, nil)
	wrongQA1Again := attempt(qa1, 2*day, false, nil, nil)
	minus := -12.0
	calc := attempt(qp, day, false, &minus, nil)
	prereq := attempt(qp2, day, false, nil, nil)
	right := attempt(qa2, time.Hour, true, nil, nil)

	call(401, "GET", "/diagnosis/recent", "", nil)
	call(404, "GET", "/diagnosis/attempts/not-a-uuid", tokA, nil)
	call(404, "GET", "/diagnosis/attempts/"+calc, tokB, nil)
	call(404, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokB, map[string]any{"verdict": "agree"})
	if r := call(200, "GET", "/diagnosis/recent", tokB, nil); len(objs(r, "items")) != 0 {
		t.Fatalf("B sees A's attempts: %v", r)
	}

	// Sign flip plus a weak prerequisite: calculation ranks first, prerequisite stays as an alternative.
	r := call(200, "GET", "/diagnosis/attempts/"+calc, tokA, nil)
	a, _ := r["attempt"].(map[string]any)
	d, _ := a["diagnosis"].(map[string]any)
	if str(d, "primary") != "calculation_error" || str(d, "label") != "likely" || str(d, "limits") == "" {
		t.Fatalf("calc diagnosis: %v", d)
	}
	hyps := objs(d, "hypotheses")
	if len(hyps) < 2 || str(hyps[1], "category") != "missing_prerequisite" || !strings.Contains(fmt.Sprint(hyps[1]["evidence"]), "Arrays") {
		t.Fatalf("hypotheses: %v", hyps)
	}
	if notes := objs(r, "notes"); len(notes) != 1 || str(notes[0], "title") != "Array notes" {
		t.Fatalf("notes: %v", notes)
	}
	prac := objs(r, "practice")
	if len(prac) == 0 || !strings.Contains(str(prac[0], "reason"), "prerequisite") {
		t.Fatalf("practice: %v", prac)
	}
	for _, p := range prac {
		if str(p, "question_id") == qp {
			t.Fatal("the missed question itself was recommended")
		}
	}

	// A short answer on the same topic: the weak prerequisite is the leading hypothesis.
	d, _ = call(200, "GET", "/diagnosis/attempts/"+prereq, tokA, nil)["attempt"].(map[string]any)
	if dd, _ := d["diagnosis"].(map[string]any); str(dd, "primary") != "missing_prerequisite" {
		t.Fatalf("prereq diagnosis: %v", dd)
	}
	// The repeated miss on qa1 gets a history-based hypothesis, never a certain one.
	d, _ = call(200, "GET", "/diagnosis/attempts/"+wrongQA1Again, tokA, nil)["attempt"].(map[string]any)
	if dd, _ := d["diagnosis"].(map[string]any); str(dd, "label") == "certain" || str(dd, "primary") == "" {
		t.Fatalf("repeat diagnosis: %v", dd)
	}
	// A correct answer has no diagnosis, no recommendations, and cannot receive feedback.
	r = call(200, "GET", "/diagnosis/attempts/"+right, tokA, nil)
	if a, _ := r["attempt"].(map[string]any); a["diagnosis"] != nil || len(objs(r, "practice")) != 0 {
		t.Fatalf("correct attempt diagnosed: %v", r)
	}
	call(409, "PUT", "/diagnosis/attempts/"+right+"/feedback", tokA, map[string]any{"verdict": "agree"})

	// Feedback: validation, store, change, and it shows up on the attempt.
	call(422, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokA, map[string]any{"verdict": "maybe"})
	call(422, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokA, map[string]any{"verdict": "agree", "corrected_category": "careless_slip"})
	call(422, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokA, map[string]any{"verdict": "disagree", "corrected_category": "telepathy"})
	call(200, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokA, map[string]any{"verdict": "agree"})
	fb := call(200, "PUT", "/diagnosis/attempts/"+calc+"/feedback", tokA, map[string]any{"verdict": "disagree", "corrected_category": "careless_slip"})
	if str(fb, "shown_category") != "calculation_error" {
		t.Fatalf("feedback: %v", fb)
	}
	a, _ = call(200, "GET", "/diagnosis/attempts/"+calc, tokA, nil)["attempt"].(map[string]any)
	if f, _ := a["feedback"].(map[string]any); str(f, "verdict") != "disagree" || str(f, "corrected_category") != "careless_slip" {
		t.Fatalf("stored feedback: %v", a["feedback"])
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM diagnosis_feedback WHERE attempt_id = $1::uuid`, calc).Scan(&n); err != nil || n != 1 {
		t.Fatalf("feedback rows: %d %v", n, err)
	}

	// Recent and patterns.
	rec := objs(call(200, "GET", "/diagnosis/recent", tokA, nil), "items")
	if len(rec) != 6 {
		t.Fatalf("recent wrong attempts: %d", len(rec))
	}
	p := call(200, "GET", "/diagnosis/patterns", tokA, nil)
	if p["wrong_answers"].(float64) != 6 || p["min_observations"].(float64) != 3 {
		t.Fatalf("patterns: %v", p)
	}
	for _, cc := range objs(p, "categories") {
		if cc["count"].(float64) < 3 && str(cc, "category") != "unclear" {
			t.Fatalf("a category below the minimum was reported: %v", cc)
		}
	}
	// Follow-up report: nothing is old enough yet, then ten old misses that were each answered right later.
	call(401, "GET", "/diagnosis/followup", "", nil)
	if f := call(200, "GET", "/diagnosis/followup", tokA, nil); f["enough_data"] != false || f["missed_at_least_a_week_ago"].(float64) != 0 {
		t.Fatalf("followup before data: %v", f)
	}
	for i := 0; i < 10; i++ {
		q := short(fmt.Sprintf("Follow-up question %d", i))
		link(arrays, q)
		attempt(q, 20*day, false, nil, nil)
		attempt(q, 10*day, true, nil, nil)
	}
	f := call(200, "GET", "/diagnosis/followup", tokA, nil)
	if f["enough_data"] != true || f["answered_again_later"].(float64) != 10 || f["right_next_time"].(float64) != 10 || str(f, "note") == "" {
		t.Fatalf("followup: %v", f)
	}
	for _, row := range objs(f, "by_cause") {
		if row["followed_up"].(float64) < 3 {
			t.Fatalf("cause below minimum reported: %v", row)
		}
	}
	if fb := call(200, "GET", "/diagnosis/followup", tokB, nil); fb["answered_again_later"].(float64) != 0 || fb["enough_data"] != false {
		t.Fatalf("B sees A's follow-ups: %v", fb)
	}
	// Deleting the attempt's owner data cascades the feedback.
	if _, err := pool.Exec(ctx, `DELETE FROM question_attempts WHERE id = $1::uuid`, calc); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM diagnosis_feedback WHERE attempt_id = $1::uuid`, calc).Scan(&n); err != nil || n != 0 {
		t.Fatalf("feedback not cascaded: %d %v", n, err)
	}
}
