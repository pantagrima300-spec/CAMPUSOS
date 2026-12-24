package integration

import (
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

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/middleware"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/account"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/learning"
	lwire "github.com/AgrimaPant/campusos/services/api/internal/modules/learning/wire"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// Foreign keys to users that are deliberately NOT cascades. Anything else that is not a cascade would either
// block account deletion (NO ACTION) or leave a student's rows behind, so a new one must be added here on purpose.
var expectedNonCascade = map[string]string{
	"universities.created_by": "SET NULL", "departments.created_by": "SET NULL", "programmes.created_by": "SET NULL",
	"audit_log.user_id": "SET NULL", "room_removed.removed_by": "SET NULL", "room_tasks.created_by": "SET NULL",
	"room_messages.sender_id": "SET NULL", "room_resources.added_by": "SET NULL", "room_timers.updated_by": "SET NULL",
	"room_reports.reporter_id": "SET NULL",
}

func TestAccountSchemaDeletionGuarantees(t *testing.T) {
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

	// 1. Every foreign key that points at users is a cascade, or is in the reviewed allow-list.
	rows, err := pool.Query(ctx, `
SELECT c.conrelid::regclass::text || '.' || a.attname,
       CASE c.confdeltype WHEN 'c' THEN 'CASCADE' WHEN 'n' THEN 'SET NULL' WHEN 'a' THEN 'NO ACTION' WHEN 'r' THEN 'RESTRICT' ELSE 'OTHER' END
  FROM pg_constraint c JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
 WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass`)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for rows.Next() {
		var col, rule string
		if err := rows.Scan(&col, &rule); err != nil {
			t.Fatal(err)
		}
		seen[col] = rule
	}
	rows.Close()
	for col, rule := range seen {
		want, listed := expectedNonCascade[col]
		switch {
		case rule == "CASCADE" && listed:
			t.Errorf("%s is now a cascade but is still in the allow-list; remove it", col)
		case rule != "CASCADE" && (!listed || want != rule):
			t.Errorf("%s references users with %s. Account deletion would %s. Make it ON DELETE CASCADE, or add it to expectedNonCascade after review", col, rule, map[string]string{"NO ACTION": "fail", "RESTRICT": "fail", "SET NULL": "leave rows behind"}[rule])
		}
	}
	for col := range expectedNonCascade {
		if _, ok := seen[col]; !ok {
			t.Errorf("allow-listed %s no longer references users; remove it from expectedNonCascade", col)
		}
	}

	// 2. Every table that carries a user_id column is reachable from users through cascading foreign keys,
	//    including the composite ones that go through a parent table.
	var unreachable []string
	rows, err = pool.Query(ctx, `
WITH RECURSIVE reach(tbl) AS (
  SELECT 'users'::regclass
  UNION
  SELECT c.conrelid FROM pg_constraint c JOIN reach r ON c.confrelid = r.tbl WHERE c.contype = 'f' AND c.confdeltype = 'c'
)
SELECT c.table_name FROM information_schema.columns c
  JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
 WHERE c.table_schema = 'public' AND c.column_name = 'user_id'
   AND c.table_name::regclass NOT IN (SELECT tbl FROM reach)
 ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		unreachable = append(unreachable, n)
	}
	rows.Close()
	// audit_log keeps its rows with the user cleared (SET NULL), on purpose.
	for _, n := range unreachable {
		if n != "audit_log" {
			t.Errorf("table %s has a user_id column but is not removed when the user is deleted", n)
		}
	}
}

func TestAccountDeleteAndExport(t *testing.T) {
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
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000, Env: "production"}
	pstore, astore := practice.NewPGStore(pool), adaptive.NewPGStore(pool)
	acct := account.NewHandler(account.NewPGStore(pool), audit.PG(pool))
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:   profile.NewHandler(profile.NewPGStore(pool)).WithRoutes(acct.Mount(middleware.RateLimit(1000, 1000))),
		Academics: academics.NewHandler(academics.NewPGStore(pool)), Planner: planner.NewHandler(planner.NewPGStore(pool)), Practice: practice.NewHandler(pstore),
		Learning: learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(astore), lwire.Mistakes(diagnosis.NewPGStore(pool))).
			WithGoals(learning.NewPGGoals(pool)).WithAudit(audit.PG(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emails := map[string]string{"a": "acc-a-" + suffix + "@example.com", "b": "acc-b-" + suffix + "@example.com", "c": "acc-c-" + suffix + "@example.com"}
	t.Cleanup(func() {
		for _, e := range emails {
			_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, e)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM audit_log WHERE action LIKE 'account.%' AND created_at > now() - interval '10 minutes' AND user_id IS NULL`)
	})
	const pw = "a-long-enough-password"
	tok, uid := map[string]string{}, map[string]string{}
	for k, e := range emails {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": e, "password": pw, "display_name": "T" + k})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		tok[k] = str(r, "access_token")
		var id string
		if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, e).Scan(&id); err != nil {
			t.Fatal(err)
		}
		uid[k] = id
	}
	call := func(want int, method, path, token string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, token, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return s
	}

	// ---- seed student A across several modules, and a private marker for B ----
	sub := str(call(201, "POST", "/academics/subjects", tok["a"], map[string]any{"name": "A-MARKER-Maths", "semester": 2}), "id")
	call(201, "POST", "/planner/subjects/"+sub+"/import", tok["a"], map[string]any{"text": "Limits\nSeries"})
	q := str(call(201, "POST", "/practice/questions", tok["a"], map[string]any{"subject_id": sub, "kind": "short", "prompt": "A-MARKER-question", "model_answer": "m", "difficulty": 2}), "id")
	sess := str(call(201, "POST", "/practice/sessions", tok["a"], map[string]any{"subject_id": sub, "count": 5, "unit": ""}), "id")
	call(201, "POST", "/practice/sessions/"+sess+"/answers", tok["a"], map[string]any{"question_id": q, "self_correct": true, "seconds": 5})
	call(201, "POST", "/learning/goals", tok["a"], map[string]any{"kind": "study_minutes", "target": 60, "due_date": time.Now().AddDate(0, 0, 5).Format("2006-01-02")})
	call(201, "POST", "/academics/subjects", tok["b"], map[string]any{"name": "B-PRIVATE-MARKER", "semester": 1})
	doc := one(`INSERT INTO documents (user_id, title, filename, mime_type, size_bytes) VALUES ($1::uuid, 'A notes', 'a.txt', 'text/plain', 5) RETURNING id::text`, uid["a"])
	exec(`INSERT INTO document_chunks (document_id, user_id, chunk_index, content, embedding) VALUES ($1::uuid, $2::uuid, 0, 'A-MARKER-chunk', '[0.1,0.2,0.3]'::vector)`, doc, uid["a"])

	// rooms: R1 A owns with B (older) and C; R2 A owns alone; R3 B owns with A as a member
	room := func(owner, title string) string {
		return one(`INSERT INTO study_rooms (owner_id, title, visibility, invite_code) VALUES ($1::uuid, $2, 'private', upper(substr(md5(random()::text), 1, 10))) RETURNING id::text`, uid[owner], title)
	}
	member := func(r, u, role string, ago time.Duration) {
		exec(`INSERT INTO room_members (room_id, user_id, role, joined_at) VALUES ($1::uuid, $2::uuid, $3, $4)`, r, uid[u], role, time.Now().Add(-ago))
	}
	say := func(r, u, text string) {
		exec(`INSERT INTO room_messages (room_id, sender_id, content) VALUES ($1::uuid, $2::uuid, $3)`, r, uid[u], text)
	}
	r1, r2, r3 := room("a", "R1"), room("a", "R2"), room("b", "R3")
	member(r1, "a", "owner", 10*24*time.Hour)
	member(r1, "b", "member", 5*24*time.Hour)
	member(r1, "c", "member", 24*time.Hour)
	member(r2, "a", "owner", time.Hour)
	member(r3, "b", "owner", 9*24*time.Hour)
	member(r3, "a", "member", 3*24*time.Hour)
	say(r1, "a", "a-in-r1")
	say(r1, "b", "b-in-r1")
	say(r2, "a", "a-in-r2")
	say(r3, "a", "a-in-r3")
	exec(`INSERT INTO learning_sharing (user_id, room_id, metric) VALUES ($1::uuid, $2::uuid, 'weekly_active_days')`, uid["a"], r3)

	userTables := func() []string {
		var out []string
		rows, err := pool.Query(ctx, `SELECT c.table_name FROM information_schema.columns c JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
 WHERE c.table_schema = 'public' AND c.column_name = 'user_id' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			_ = rows.Scan(&n)
			out = append(out, n)
		}
		return out
	}
	rowsFor := func(userID string) map[string]int {
		m := map[string]int{}
		for _, tbl := range userTables() {
			var n int
			if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %q WHERE user_id = $1::uuid`, tbl), userID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				m[tbl] = n
			}
		}
		return m
	}
	before := rowsFor(uid["a"])
	if len(before) < 10 {
		t.Fatalf("the seeded student should have rows in many tables so the deletion check means something; got %d: %v", len(before), before)
	}
	bBefore := rowsFor(uid["b"])

	// ---- export ----
	get := func(token, path string) (int, string, http.Header) {
		req, _ := http.NewRequest("GET", c.base+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}
	if code, _, _ := get("", "/me/export"); code != 401 {
		t.Fatalf("export without a token: %d", code)
	}
	code, body, hdr := get(tok["a"], "/me/export")
	if hdr.Get("Strict-Transport-Security") == "" {
		t.Error("production responses must carry HSTS")
	}
	if code != 200 || !strings.HasPrefix(hdr.Get("Content-Disposition"), "attachment;") || hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("export: %d %v", code, hdr)
	}
	var exp struct {
		SchemaVersion int                         `json:"schema_version"`
		Account       map[string]any              `json:"account"`
		Tables        map[string][]map[string]any `json:"tables"`
	}
	if err := json.Unmarshal([]byte(body), &exp); err != nil {
		t.Fatalf("export is not valid JSON: %v", err)
	}
	if exp.SchemaVersion != 1 || exp.Account["email"] != emails["a"] {
		t.Fatalf("export header: %+v", exp.Account)
	}
	for _, want := range []string{"subjects", "topics", "questions", "question_attempts", "documents", "document_chunks", "learning_goals", "room_members", "room_messages_written"} {
		if len(exp.Tables[want]) == 0 {
			t.Errorf("export is missing table %s", want)
		}
	}
	for _, banned := range []string{"refresh_tokens", "audit_log"} {
		if _, ok := exp.Tables[banned]; ok {
			t.Errorf("export must not include %s", banned)
		}
	}
	for _, chunk := range exp.Tables["document_chunks"] {
		if _, ok := chunk["embedding"]; ok {
			t.Error("embeddings must be left out of the export")
		}
	}
	for _, leak := range []string{"B-PRIVATE-MARKER", "b-in-r1", "argon2", "password_hash", emails["b"]} {
		if strings.Contains(body, leak) {
			t.Errorf("export leaks %q", leak)
		}
	}
	if !strings.Contains(body, "a-in-r1") || !strings.Contains(body, "a-in-r3") || !strings.Contains(body, "A-MARKER-chunk") {
		t.Error("export should contain the student's own messages and document text")
	}
	if _, b, _ := get(tok["b"], "/me/export"); strings.Contains(b, "A-MARKER") || strings.Contains(b, "a-in-r1") {
		t.Error("B's export contains A's data")
	}
	if n := one(`SELECT count(*)::text FROM audit_log WHERE user_id = $1::uuid AND action = 'account.exported'`, uid["a"]); n != "1" {
		t.Errorf("export should be audited once, got %s", n)
	}

	// ---- refusing to delete ----
	call(401, "DELETE", "/me", "", map[string]any{"password": pw})
	call(422, "DELETE", "/me", tok["a"], map[string]any{})
	call(422, "DELETE", "/me", tok["a"], map[string]any{"password": "wrong-password-entirely"})
	if n := one(`SELECT count(*)::text FROM audit_log WHERE user_id = $1::uuid AND action = 'account.delete_denied'`, uid["a"]); n != "1" {
		t.Errorf("a wrong password should be audited, got %s", n)
	}
	if n := one(`SELECT count(*)::text FROM users WHERE id = $1::uuid`, uid["a"]); n != "1" {
		t.Fatal("the account must survive a refused deletion")
	}

	// ---- delete ----
	res := call(200, "DELETE", "/me", tok["a"], map[string]any{"password": pw})
	if res["deleted"] != true || res["rooms_handed_over"] != 1.0 || res["rooms_deleted"] != 1.0 || str(res, "statement") == "" {
		t.Fatalf("delete result: %v", res)
	}
	if left := rowsFor(uid["a"]); len(left) != 0 {
		t.Fatalf("rows left behind for the deleted student: %v", left)
	}
	for _, q := range []string{
		`SELECT count(*) FROM users WHERE id = $1::uuid`,
		`SELECT count(*) FROM refresh_tokens WHERE user_id = $1::uuid`,
		`SELECT count(*) FROM room_members WHERE user_id = $1::uuid`,
		`SELECT count(*) FROM learning_sharing WHERE user_id = $1::uuid`,
	} {
		if n := one(strings.Replace(q, "count(*)", "count(*)::text", 1), uid["a"]); n != "0" {
			t.Errorf("%s -> %s", q, n)
		}
	}
	// R1 passes to B (joined before C); one owner; C still a member; messages stay, A's without a name.
	if owner := one(`SELECT owner_id::text FROM study_rooms WHERE id = $1::uuid`, r1); owner != uid["b"] {
		t.Errorf("R1 owner should be B, got %s", owner)
	}
	if roles := one(`SELECT string_agg(role, ',' ORDER BY role) FROM room_members WHERE room_id = $1::uuid`, r1); roles != "member,owner" {
		t.Errorf("R1 roles should be member,owner, got %s", roles)
	}
	if n := one(`SELECT count(*)::text FROM study_rooms WHERE id = $1::uuid`, r2); n != "0" {
		t.Error("R2 had no other members and should be gone")
	}
	if n := one(`SELECT count(*)::text FROM room_messages WHERE room_id IN ($1::uuid, $2::uuid) AND sender_id IS NULL`, r1, r3); n != "2" {
		t.Errorf("A's two surviving messages should have no author, got %s", n)
	}
	if n := one(`SELECT count(*)::text FROM room_messages WHERE room_id = $1::uuid AND content = 'b-in-r1'`, r1); n != "1" {
		t.Error("B's message must survive")
	}
	if n := one(`SELECT count(*)::text FROM study_rooms WHERE id = $1::uuid AND owner_id = $2::uuid`, r3, uid["b"]); n != "1" {
		t.Error("R3 must be untouched")
	}
	// B and C are untouched.
	bAfter := rowsFor(uid["b"])
	for tbl, n := range bBefore {
		if tbl == "audit_log" {
			continue // B exported earlier in this test, which is correctly logged
		}
		if bAfter[tbl] != n {
			t.Errorf("B's rows in %s changed from %d to %d", tbl, n, bAfter[tbl])
		}
	}
	// The event exists without any user id.
	if n := one(`SELECT count(*)::text FROM audit_log WHERE user_id IS NULL AND action = 'account.deleted:rooms_handed_over=1:rooms_deleted=1' AND created_at > now() - interval '5 minutes'`); n == "0" {
		t.Error("the deletion should be recorded in the security log without a user id")
	}
	// The old tokens and credentials are useless.
	call(401, "POST", "/auth/login", "", map[string]any{"email": emails["a"], "password": pw})
	call(401, "DELETE", "/me", tok["a"], map[string]any{"password": pw})
	if code, _, _ := get(tok["a"], "/me/export"); code != 401 {
		t.Errorf("export after deletion: %d", code)
	}
}

func TestPurgeRemovesOnlyOldRows(t *testing.T) {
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
	marker := fmt.Sprintf("purge-test-%d", time.Now().UnixNano())
	now := time.Now()
	for _, age := range []time.Duration{400 * 24 * time.Hour, 10 * 24 * time.Hour} {
		if _, err := pool.Exec(ctx, `INSERT INTO audit_log (user_id, action, created_at) VALUES (NULL, $1, $2)`, marker, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM audit_log WHERE action = $1`, marker) })
	// Purge deletes across the whole table; the assertion is that this marker's old row is gone and its recent row is kept.
	if _, _, err := audit.Purge(ctx, pool, now, 365*24*time.Hour, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1`, marker).Scan(&n)
	if n != 1 {
		t.Fatalf("expected only the recent row to remain, got %d", n)
	}
}
