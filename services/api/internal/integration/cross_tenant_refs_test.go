package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/app"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// TestCrossTenantReferences closes a gap in the route sweep. The sweep sends every route generic bodies, and most
// create/update routes answer 422 to those before they ever look at an id inside the body, so "the sweep passed"
// said little about references. Here each case is a REAL request with a VALID body that refers to other objects
// (subject_id, question_id, document_id, room id, ...). Each case runs twice:
//
//	control: every id belongs to the caller. It must succeed (2xx, or 409 "already exists"), which proves the body
//	         is valid and the route really reaches its reference handling.
//	attack:  the same request with one id swapped for the victim's. It must be refused (never 2xx, never 5xx),
//	         reveal nothing of the victim, and leave the victim's data and the caller's rows free of the victim's ids.
//
// A case whose control fails means the case is wrong, not the server, and fails the test, so a bad body cannot
// silently turn the attack into a vacuous pass.
func TestCrossTenantReferences(t *testing.T) {
	baseURL := os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithCancel(context.Background())
	pool, err := database.Connect(ctx, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); pool.Close() })
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		Env: "test", JWTSecret: []byte("cross-tenant-secret-0123456789abcdef"), AccessTTL: 10 * time.Minute, RefreshTTL: time.Hour,
		RateLimitRPS: 1e6, RateLimitBurst: 1e6, AuthRateLimitRPS: 1e6, AuthRateLimitBurst: 1e6, AuditRetention: 365 * 24 * time.Hour,
		CORSOrigins: []string{"http://localhost:5173"},
	}
	mods, err := app.Build(ctx, cfg, log, pool, "refs")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.NewRouter(cfg, log, mods))
	defer srv.Close()
	c := client{t: t, base: srv.URL + "/api/v1"}
	hc := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxConnsPerHost: 8, MaxIdleConnsPerHost: 8}}
	defer hc.CloseIdleConnections()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emails := map[string]string{"victim": "xr-victim-" + suffix + "@example.com", "attacker": "xr-attacker-" + suffix + "@example.com", "member": "xr-member-" + suffix + "@example.com"}
	t.Cleanup(func() {
		for _, e := range emails {
			_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, e)
		}
	})
	tok, uid := map[string]string{}, map[string]string{}
	for k, e := range emails {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": e, "password": "a-long-enough-password", "display_name": "T" + k})
		if code != 201 {
			t.Fatalf("register %s: %d %v", k, code, r)
		}
		tok[k] = str(r, "access_token")
		var id string
		_ = pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, e).Scan(&id)
		uid[k] = id
	}
	seedVictim(t, ctx, pool, c, tok["victim"], uid["victim"], uid["member"])

	// The attacker gets a complete, ordinary account of their own (workspace, consent, subject, questions, a room,
	// ...), so that control requests are valid and attack requests are not refused merely for a missing prerequisite.
	soon := time.Now().AddDate(0, 0, 5).Format("2006-01-02")
	atok, auid := tok["attacker"], uid["attacker"]
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed attacker: %v\n%s", err, sql)
		}
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("seed attacker: %v\n%s", err, sql)
		}
		return s
	}
	mustDo := func(want int, method, path string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, atok, body)
		if code != want {
			t.Fatalf("seed attacker %s %s: got %d want %d: %v", method, path, code, want, out)
		}
		return out
	}
	uni := one(`SELECT id::text FROM universities ORDER BY name LIMIT 1`)
	exec(`INSERT INTO workspaces (user_id, university_id, current_semester, academic_year) VALUES ($1::uuid, $2::uuid, 2, '2025-26')`, auid, uni)
	exec(`INSERT INTO assistant_consent (user_id) VALUES ($1::uuid) ON CONFLICT DO NOTHING`, auid)
	subA := str(mustDo(201, "POST", "/academics/subjects", map[string]any{"name": "Own Maths", "semester": 2}), "id")
	mustDo(201, "POST", "/planner/subjects/"+subA+"/import", map[string]any{"text": "Limits\nSeries\nIntegrals"})
	qA := str(mustDo(201, "POST", "/practice/questions", map[string]any{"subject_id": subA, "kind": "short", "prompt": "own question", "model_answer": "m", "difficulty": 2}), "id")
	qA2 := str(mustDo(201, "POST", "/practice/questions", map[string]any{"subject_id": subA, "kind": "short", "prompt": "own question two", "model_answer": "m", "difficulty": 2}), "id")
	sessA := str(mustDo(201, "POST", "/practice/sessions", map[string]any{"subject_id": subA, "count": 5, "unit": ""}), "id")
	mustDo(201, "POST", "/practice/sessions/"+sessA+"/answers", map[string]any{"question_id": qA2, "self_correct": false, "seconds": 5})
	mustDo(201, "POST", "/practice/collections", map[string]any{"name": "own set"})
	collA := one(`SELECT id::text FROM question_collections WHERE user_id = $1::uuid LIMIT 1`, auid)
	n1 := str(mustDo(201, "POST", "/knowledge/nodes", map[string]any{"subject_id": subA, "kind": "topic", "title": "own node one"}), "id")
	n2 := str(mustDo(201, "POST", "/knowledge/nodes", map[string]any{"subject_id": subA, "kind": "concept", "title": "own node two"}), "id")
	docA := one(`INSERT INTO documents (user_id, title, filename, mime_type, size_bytes) VALUES ($1::uuid, 'own notes', 'a.txt', 'text/plain', 5) RETURNING id::text`, auid)
	exec(`INSERT INTO document_chunks (document_id, user_id, chunk_index, content, embedding) VALUES ($1::uuid, $2::uuid, 0, 'own chunk about limits', '[0.1,0.2,0.3]'::vector)`, docA, auid)
	roomA := one(`INSERT INTO study_rooms (owner_id, title, visibility, invite_code) VALUES ($1::uuid, 'own room', 'private', upper(substr(md5(random()::text), 1, 10))) RETURNING id::text`, auid)
	exec(`INSERT INTO room_members (room_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'owner')`, roomA, auid)
	exec(`INSERT INTO room_timers (room_id) VALUES ($1::uuid)`, roomA)
	oppA := one(`INSERT INTO opportunities (user_id, kind, title, source_label) VALUES ($1::uuid, 'internship', 'own intern', 'x') RETURNING id::text`, auid)
	probA := one(`INSERT INTO coding_problems (user_id, title, statement) VALUES ($1::uuid, 'own problem', 'own statement') RETURNING id::text`, auid)
	exec(`INSERT INTO coding_tests (user_id, problem_id, position, input, expected_output) VALUES ($1::uuid, $2::uuid, 1, '1', '1')`, auid, probA)
	subm := one(`INSERT INTO coding_submissions (user_id, problem_id, problem_title, kind, language, source, status, verdict) VALUES ($1::uuid, $2::uuid, 'own problem', 'submit', 'python', 'print(1)', 'done', 'wrong_answer') RETURNING id::text`, auid, probA)
	topicA := one(`SELECT id::text FROM topics WHERE user_id = $1::uuid ORDER BY sort_order LIMIT 1`, auid)
	attA := one(`SELECT id::text FROM question_attempts WHERE user_id = $1::uuid LIMIT 1`, auid)

	// The victim's counterparts, by the same names.
	first := func(sql string) string { return one(sql, uid["victim"]) }
	vic := map[string]string{
		"subject":    first(`SELECT id::text FROM subjects WHERE user_id = $1::uuid ORDER BY created_at, id LIMIT 1`),
		"topic":      first(`SELECT id::text FROM topics WHERE user_id = $1::uuid ORDER BY sort_order LIMIT 1`),
		"question":   first(`SELECT id::text FROM questions WHERE user_id = $1::uuid ORDER BY created_at, id LIMIT 1`),
		"session":    first(`SELECT id::text FROM practice_sessions WHERE user_id = $1::uuid ORDER BY created_at, id LIMIT 1`),
		"collection": first(`SELECT id::text FROM question_collections WHERE user_id = $1::uuid LIMIT 1`),
		"node":       first(`SELECT id::text FROM knowledge_nodes WHERE user_id = $1::uuid ORDER BY title LIMIT 1`),
		"node2":      first(`SELECT id::text FROM knowledge_nodes WHERE user_id = $1::uuid ORDER BY title DESC LIMIT 1`),
		"doc":        first(`SELECT id::text FROM documents WHERE user_id = $1::uuid LIMIT 1`),
		"room":       first(`SELECT id::text FROM study_rooms WHERE owner_id = $1::uuid LIMIT 1`),
		"opp":        first(`SELECT id::text FROM opportunities WHERE user_id = $1::uuid LIMIT 1`),
		"attempt":    first(`SELECT id::text FROM question_attempts WHERE user_id = $1::uuid LIMIT 1`),
		"problem":    first(`SELECT id::text FROM coding_problems WHERE user_id = $1::uuid LIMIT 1`),
		"submission": first(`SELECT id::text FROM coding_submissions WHERE user_id = $1::uuid LIMIT 1`),
	}
	own := map[string]string{
		"subject": subA, "topic": topicA, "question": qA, "session": sessA, "collection": collA, "node": n1, "node2": n2,
		"doc": docA, "room": roomA, "opp": oppA, "attempt": attA, "problem": probA, "submission": subm,
	}
	var victimIDsList []string
	for _, v := range vic {
		victimIDsList = append(victimIDsList, v)
	}

	_, byTable, _ := victimIDs(t, ctx, pool, uid["victim"])
	var tables []string
	rows, _ := pool.Query(ctx, `SELECT c.table_name FROM information_schema.columns c JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE' WHERE c.table_schema = 'public' AND c.column_name = 'user_id' ORDER BY 1`)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	var allVictimIDs []string
	for _, ids := range byTable {
		allVictimIDs = append(allVictimIDs, ids...)
	}
	before := victimDigest(t, ctx, pool, uid["victim"], tables)

	type result struct {
		code int
		body []byte
	}
	send := func(method, path string, body any) result {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+"/api/v1"+path, rd)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+atok)
		res, err := hc.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return result{res.StatusCode, b}
	}

	rfc := func(d int) string { return time.Now().AddDate(0, 0, d).UTC().Format(time.RFC3339) }
	type tcase struct {
		name    string
		foreign []string // names of ids swapped for the victim's in the attack
		build   func(id func(string) string) (method, path string, body any)
		control []int // extra status codes accepted for the control (default 2xx and 409)
	}
	cases := []tcase{
		{"create question in another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/practice/questions", map[string]any{"subject_id": id("subject"), "kind": "short", "prompt": "p", "model_answer": "m", "difficulty": 2}
		}, nil},
		{"create question under another student's topic", []string{"topic"}, func(id func(string) string) (string, string, any) {
			return "POST", "/practice/questions", map[string]any{"subject_id": id("own-subject"), "topic_id": id("topic"), "kind": "short", "prompt": "p", "model_answer": "m", "difficulty": 2}
		}, nil},
		{"start a practice session in another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/practice/sessions", map[string]any{"subject_id": id("subject"), "count": 3, "unit": ""}
		}, nil},
		{"answer another student's question in my session", []string{"question"}, func(id func(string) string) (string, string, any) {
			return "POST", "/practice/sessions/" + id("session") + "/answers", map[string]any{"question_id": id("question"), "self_correct": true, "seconds": 3}
		}, nil},
		{"answer into another student's session", []string{"session"}, func(id func(string) string) (string, string, any) {
			return "POST", "/practice/sessions/" + id("session") + "/answers", map[string]any{"question_id": id("question"), "self_correct": true, "seconds": 3}
		}, nil},
		{"put another student's question in my collection", []string{"question"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/practice/collections/" + id("collection") + "/questions/" + id("question"), nil
		}, nil},
		{"put my question in another student's collection", []string{"collection"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/practice/collections/" + id("collection") + "/questions/" + id("question"), nil
		}, nil},
		{"bookmark another student's question", []string{"question"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/practice/questions/" + id("question") + "/bookmark", nil
		}, nil},
		{"read another student's question", []string{"question"}, func(id func(string) string) (string, string, any) {
			return "GET", "/practice/questions/" + id("question"), nil
		}, nil},
		{"create a graph node in another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes", map[string]any{"subject_id": id("subject"), "kind": "concept", "title": "ref-node"}
		}, nil},
		{"create a graph node under another student's topic", []string{"topic"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes", map[string]any{"subject_id": id("own-subject"), "topic_id": id("topic"), "kind": "topic", "title": "ref-topic-node"}
		}, nil},
		{"create a graph node under another student's parent node", []string{"node"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes", map[string]any{"subject_id": id("own-subject"), "parent_id": id("node"), "kind": "concept", "title": "ref-child"}
		}, nil},
		{"draw an edge from another student's node", []string{"node"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/edges", map[string]any{"from_id": id("node"), "to_id": id("node2"), "kind": "REQUIRES"}
		}, nil},
		{"draw an edge to another student's node", []string{"node2"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/edges", map[string]any{"from_id": id("node"), "to_id": id("node2"), "kind": "REQUIRES"}
		}, nil},
		{"link another student's question to a node", []string{"question"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes/" + id("node") + "/links", map[string]any{"question_id": id("question")}
		}, nil},
		{"link a question to another student's node", []string{"node"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes/" + id("node") + "/links", map[string]any{"question_id": id("question")}
		}, nil},
		{"link another student's document to a node", []string{"doc"}, func(id func(string) string) (string, string, any) {
			return "POST", "/knowledge/nodes/" + id("node") + "/links", map[string]any{"document_id": id("doc")}
		}, nil},
		{"read another student's graph", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "GET", "/knowledge/graph?subject_id=" + id("subject"), nil
		}, nil},
		{"create a goal for another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/learning/goals", map[string]any{"kind": "topics_done", "target": 2, "due_date": soon, "subject_id": id("subject")}
		}, nil},
		{"share metrics with a room I am not in", []string{"room"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/learning/sharing/" + id("room"), map[string]any{"metrics": []string{"weekly_active_days"}}
		}, nil},
		{"add a planner topic to another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/planner/topics", map[string]any{"subject_id": id("subject"), "title": "ref-topic", "difficulty": 3, "estimated_minutes": 45}
		}, nil},
		{"add a timetable slot to another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/academics/timetable", map[string]any{"subject_id": id("subject"), "day_of_week": 3, "start_time": "11:00", "end_time": "12:00"}
		}, nil},
		{"add an assignment to another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/academics/assignments", map[string]any{"subject_id": id("subject"), "title": "ref-assignment", "due_at": rfc(3)}
		}, nil},
		{"add an exam to another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "POST", "/academics/exams", map[string]any{"subject_id": id("subject"), "title": "ref-exam", "starts_at": rfc(9)}
		}, nil},
		{"mark attendance in another student's subject", []string{"subject"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/academics/attendance", map[string]any{"subject_id": id("subject"), "on_date": time.Now().Format("2006-01-02"), "status": "present"}
		}, nil},
		{"add an event to another student's opportunity", []string{"opp"}, func(id func(string) string) (string, string, any) {
			return "POST", "/career/opportunities/" + id("opp") + "/events", map[string]any{"kind": "note", "note": "ref", "at": rfc(0)}
		}, nil},
		{"give feedback on another student's attempt diagnosis", []string{"attempt"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/diagnosis/attempts/" + id("attempt") + "/feedback", map[string]any{"verdict": "agree"}
		}, []int{409}},
		{"give feedback on another student's coding diagnosis", []string{"submission"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/diagnosis/coding/" + id("submission") + "/feedback", map[string]any{"verdict": "agree"}
		}, []int{409}},
		{"submit code to another student's problem", []string{"problem"}, func(id func(string) string) (string, string, any) {
			return "POST", "/coding/problems/" + id("problem") + "/submissions", map[string]any{"language": "python", "source": "print(1)"}
		}, []int{503}},
		{"read another student's submission", []string{"submission"}, func(id func(string) string) (string, string, any) {
			return "GET", "/coding/submissions/" + id("submission"), nil
		}, nil},
		{"change another student's document type", []string{"doc"}, func(id func(string) string) (string, string, any) {
			return "PUT", "/docintel/documents/" + id("doc") + "/type", map[string]any{"doc_type": "lecture_notes"}
		}, nil},
		{"analyse another student's document", []string{"doc"}, func(id func(string) string) (string, string, any) {
			return "POST", "/docintel/documents/" + id("doc") + "/analyse", nil
		}, nil},
		{"search another student's document", []string{"doc"}, func(id func(string) string) (string, string, any) {
			return "POST", "/assistant/search", map[string]any{"query": "limits", "document_ids": []string{id("doc")}}
		}, nil},
		{"read chunks of another student's document", []string{"doc"}, func(id func(string) string) (string, string, any) {
			return "GET", "/assistant/documents/" + id("doc") + "/chunks", nil
		}, nil},
		{"post in a room I am not in", []string{"room"}, func(id func(string) string) (string, string, any) {
			return "POST", "/rooms/" + id("room") + "/messages", map[string]any{"content": "hello"}
		}, nil},
		{"add a task to a room I am not in", []string{"room"}, func(id func(string) string) (string, string, any) {
			return "POST", "/rooms/" + id("room") + "/tasks", map[string]any{"title": "ref-task"}
		}, nil},
		{"read a room I am not in", []string{"room"}, func(id func(string) string) (string, string, any) {
			return "GET", "/rooms/" + id("room"), nil
		}, nil},
	}

	own["own-subject"] = subA
	refused := map[int]bool{400: true, 403: true, 404: true, 409: true, 422: true, 503: true}
	leaks := func(b []byte) string {
		for _, id := range append(append([]string{}, allVictimIDs...), victimIDsList...) {
			if len(id) == 36 && bytes.Contains(b, []byte(id)) {
				return id
			}
		}
		for _, m := range []string{"VICTIM-MARKER", emails["victim"], "Tvictim"} {
			if bytes.Contains(b, []byte(m)) {
				return m
			}
		}
		return ""
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			// control: everything is mine
			m, p, body := tc.build(func(n string) string { return own[n] })
			ctl := send(m, p, body)
			ok := ctl.code >= 200 && ctl.code < 300 || ctl.code == 409
			for _, extra := range tc.control {
				ok = ok || ctl.code == extra
			}
			if !ok {
				t.Fatalf("CONTROL FAILED (the case is wrong, not the server): %s %s answered %d: %.300s", m, p, ctl.code, ctl.body)
			}
			// attack: swap the named ids for the victim's
			swap := map[string]bool{}
			for _, f := range tc.foreign {
				swap[f] = true
			}
			m, p, body = tc.build(func(n string) string {
				if swap[n] {
					return vic[n]
				}
				return own[n]
			})
			res := send(m, p, body)
			if res.code >= 200 && res.code < 300 {
				t.Errorf("ACCEPTED: %s %s with another student's %v answered %d: %.300s", m, p, tc.foreign, res.code, res.body)
			}
			if res.code >= 500 && res.code != 503 || (res.code == 503 && !bytes.Contains(res.body, []byte("unavailable")) && !bytes.Contains(res.body, []byte("runner"))) {
				t.Errorf("SERVER ERROR: %s %s answered %d: %.300s", m, p, res.code, res.body)
			}
			if !refused[res.code] && res.code < 200 {
				t.Errorf("unexpected status %d for %s %s", res.code, m, p)
			}
			if l := leaks(res.body); l != "" {
				// echoing the id the caller just supplied is not a leak; anything else is
				stripped := bytes.ReplaceAll(res.body, []byte(vic[tc.foreign[0]]), nil)
				if leaks(stripped) != "" {
					t.Errorf("LEAK: %s %s answered %d containing %q: %.300s", m, p, res.code, l, res.body)
				}
			}
		})
	}

	after := victimDigest(t, ctx, pool, uid["victim"], tables)
	for k, v := range before {
		if after[k] != v {
			t.Errorf("the victim's data in %s changed", k)
		}
	}
	for _, tbl := range tables {
		for _, id := range victimIDsList {
			var n int
			if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %q x WHERE x.user_id = $1::uuid AND x::text LIKE '%%' || $2 || '%%'`, tbl), auid, id).Scan(&n); err == nil && n > 0 {
				t.Errorf("a row of the attacker's in %s now contains the victim's id %s", tbl, id)
			}
		}
	}
	_ = strings.TrimSpace
}
