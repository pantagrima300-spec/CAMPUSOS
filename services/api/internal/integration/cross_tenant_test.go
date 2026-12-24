package integration

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/app"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// uncoveredTables lists tables with a user_id column in which the seeded victim has NO rows, so the sweep cannot
// say anything about them. The test fails when the real list differs, so a new table is noticed, and shrinking
// this list is the way to improve coverage. Reviewed reasons are in docs/security-review.md.
var uncoveredTables = map[string]bool{}

// seededIDs returns every id (and room id) the victim owns, as the sweep's pool of "ids that must not be reachable".
func victimIDs(t *testing.T, ctx context.Context, pool *pgxpool.Pool, uid string) (all []string, byTable map[string][]string, covered map[string]int) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT c.table_name FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
		WHERE c.table_schema = 'public' AND c.column_name = 'user_id' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	byTable, covered = map[string][]string{}, map[string]int{}
	seen := map[string]bool{}
	add := func(tbl, id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		all = append(all, id)
		byTable[tbl] = append(byTable[tbl], id)
	}
	for _, tbl := range tables {
		var n int
		if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %q WHERE user_id = $1::uuid`, tbl), uid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		covered[tbl] = n
		var hasID bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name='id')`, tbl).Scan(&hasID)
		if !hasID || n == 0 {
			continue
		}
		r, err := pool.Query(ctx, fmt.Sprintf(`SELECT id::text FROM %q WHERE user_id = $1::uuid ORDER BY 1 LIMIT 3`, tbl), uid)
		if err != nil {
			t.Fatal(err)
		}
		for r.Next() {
			var id string
			_ = r.Scan(&id)
			add(tbl, id)
		}
		r.Close()
	}
	// Rooms the victim owns, and everything keyed by them.
	r, _ := pool.Query(ctx, `SELECT id::text FROM study_rooms WHERE owner_id = $1::uuid`, uid)
	for r.Next() {
		var id string
		_ = r.Scan(&id)
		add("study_rooms", id)
	}
	r.Close()
	for _, tbl := range []string{"room_tasks", "room_resources", "room_messages", "room_timers", "room_reports", "room_blocks"} {
		var exists bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name='room_id')`, tbl).Scan(&exists)
		if !exists {
			continue
		}
		q := fmt.Sprintf(`SELECT x.id::text FROM %q x JOIN study_rooms s ON s.id = x.room_id WHERE s.owner_id = $1::uuid ORDER BY 1 LIMIT 3`, tbl)
		rr, err := pool.Query(ctx, q, uid)
		if err != nil {
			continue
		}
		for rr.Next() {
			var id string
			_ = rr.Scan(&id)
			add(tbl, id)
		}
		rr.Close()
	}
	return
}

// victimDigest hashes every row the victim owns, plus rows keyed by the victim's rooms, so any change made by
// another student (edit or delete) shows up.
func victimDigest(t *testing.T, ctx context.Context, pool *pgxpool.Pool, uid string, userTables []string) map[string]string {
	t.Helper()
	out := map[string]string{}
	h := func(label, q string) {
		var s *string
		if err := pool.QueryRow(ctx, q, uid).Scan(&s); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		v := ""
		if s != nil {
			sum := md5.Sum([]byte(*s))
			v = hex.EncodeToString(sum[:])
		}
		out[label] = v
	}
	for _, tbl := range userTables {
		if tbl == "audit_log" || tbl == "refresh_tokens" {
			continue // written by every request by design
		}
		h(tbl, fmt.Sprintf(`SELECT string_agg(x::text, '|' ORDER BY x::text) FROM %q x WHERE x.user_id = $1::uuid`, tbl))
	}
	h("study_rooms", `SELECT string_agg(x::text, '|' ORDER BY x::text) FROM study_rooms x WHERE x.owner_id = $1::uuid`)
	for _, tbl := range []string{"room_tasks", "room_resources", "room_messages", "room_timers", "room_members", "room_reports", "room_events", "room_blocks"} {
		var exists bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name='room_id')`, tbl).Scan(&exists)
		if exists {
			h("room:"+tbl, fmt.Sprintf(`SELECT string_agg(x::text, '|' ORDER BY x::text) FROM %q x WHERE x.room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`, tbl))
		}
	}
	return out
}

func pluralTables(param string) []string {
	base := strings.TrimSuffix(param, "_id")
	return []string{base + "s", base + "es", strings.TrimSuffix(base, "y") + "ies", "practice_" + base + "s", "study_" + base + "s", "knowledge_" + base + "s", "coding_" + base + "s"}
}

// TestCrossTenantSweep: a victim student owns data in as many modules as can be seeded; an attacker with a
// valid account calls EVERY route using the victim's real ids (path, query and body). Required: no response to
// the attacker contains anything of the victim's, nothing answers 5xx, and the victim's rows are byte-for-byte
// unchanged afterwards. It proves refusal for ids that exist; "route X was never given an id of the right kind"
// is a limit listed in docs/security-review.md, and the covered/uncovered table lists make that visible.
func TestCrossTenantSweep(t *testing.T) { crossTenantSweep(t, "attacker") }

// TestCrossTenantSweepAsRoomMember repeats the sweep as a student who legitimately shares one room with the
// victim: the harder case, because that student is allowed to see some of the victim's room, and nothing else.
func TestCrossTenantSweepAsRoomMember(t *testing.T) { crossTenantSweep(t, "member") }

func crossTenantSweep(t *testing.T, who string) {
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
		Env: "test", JWTSecret: []byte("cross-tenant-secret-0123456789abcdef"), AccessTTL: time.Minute * 10, RefreshTTL: time.Hour,
		RateLimitRPS: 1e6, RateLimitBurst: 1e6, AuthRateLimitRPS: 1e6, AuthRateLimitBurst: 1e6, AuditRetention: 365 * 24 * time.Hour,
		CORSOrigins: []string{"http://localhost:5173"},
	}
	mods, err := app.Build(ctx, cfg, log, pool, "sweep")
	if err != nil {
		t.Fatal(err)
	}
	router := server.NewRouter(cfg, log, mods)
	srv := httptest.NewServer(router)
	defer srv.Close()
	c := client{t: t, base: srv.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emails := map[string]string{"victim": "xt-victim-" + suffix + "@example.com", "attacker": "xt-attacker-" + suffix + "@example.com", "member": "xt-member-" + suffix + "@example.com"}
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

	ids, byTable, covered := victimIDs(t, ctx, pool, uid["victim"])
	var tables []string
	for tbl := range covered {
		tables = append(tables, tbl)
	}
	sort.Strings(tables)
	var uncovered []string
	for _, tbl := range tables {
		if covered[tbl] == 0 && tbl != "refresh_tokens" {
			uncovered = append(uncovered, tbl)
		}
	}
	t.Logf("victim owns rows in %d of %d user tables; %d ids in the pool", len(tables)-len(uncovered), len(tables), len(ids))
	if len(uncovered) > 0 {
		t.Logf("NOT COVERED (no victim rows): %s", strings.Join(uncovered, ", "))
	}
	for _, tbl := range uncovered {
		if !uncoveredTables[tbl] {
			t.Errorf("table %s has a user_id column but the victim has no rows in it: seed it in seedVictim, or add it to uncoveredTables with a reason", tbl)
		}
	}
	for tbl := range uncoveredTables {
		if covered[tbl] > 0 {
			t.Errorf("uncoveredTables lists %s but it is now seeded: remove it from the list", tbl)
		}
	}
	if len(ids) < 40 {
		t.Fatalf("only %d victim ids; seeding is too thin for the sweep to mean anything", len(ids))
	}
	// What this student may legitimately see. For an unrelated attacker nothing; for the room member, the one room
	// they share with the victim (its id, its contents and the victim's display name there), never anything else.
	allowedIDs, allowedMarkers := map[string]bool{}, []string{}
	if who == "member" {
		var room string
		if err := pool.QueryRow(ctx, `SELECT room_id::text FROM room_members WHERE user_id = $1::uuid AND room_id IN (SELECT id FROM study_rooms WHERE owner_id = $2::uuid)`, uid["member"], uid["victim"]).Scan(&room); err != nil {
			t.Fatal(err)
		}
		allowedIDs[room], allowedIDs[uid["victim"]] = true, true
		for _, tbl := range []string{"room_tasks", "room_resources", "room_messages", "room_timers", "room_members"} {
			rr, err := pool.Query(ctx, fmt.Sprintf(`SELECT id::text FROM %q WHERE room_id = $1::uuid`, tbl), room)
			if err != nil {
				continue
			}
			for rr.Next() {
				var id string
				_ = rr.Scan(&id)
				allowedIDs[id] = true
			}
			rr.Close()
		}
		allowedMarkers = []string{"VICTIM-MARKER room", "VICTIM-MARKER hello", "Tvictim"}
	}
	// A room member may legitimately change a shared room by being in it: leave (membership row gone, event
	// counter bumped, a "members.changed" event), chat, add tasks. What they may NOT do is alter or remove anything
	// the victim made or change the room's settings. So for the member run the room tables are compared by "every
	// row that existed before still exists unchanged" (settings columns only for study_rooms, without the counters),
	// not by a hash of the whole table.
	roomQueries := map[string]string{
		"study_rooms":    `SELECT (owner_id, title, goal, subject_label, visibility, invite_code, status, closed_at)::text FROM study_rooms WHERE owner_id = $1::uuid`,
		"room_members":   `SELECT x::text FROM room_members x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid) AND user_id <> $2::uuid`,
		"room_events":    `SELECT x::text FROM room_events x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`,
		"room_messages":  `SELECT x::text FROM room_messages x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`,
		"room_tasks":     `SELECT x::text FROM room_tasks x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`,
		"room_resources": `SELECT x::text FROM room_resources x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`,
		"room_timers":    `SELECT x::text FROM room_timers x WHERE room_id IN (SELECT id FROM study_rooms WHERE owner_id = $1::uuid)`,
	}
	roomRows := func(tbl string) map[string]bool {
		out := map[string]bool{}
		q := roomQueries[tbl]
		var rows pgx.Rows
		var err error
		if strings.Contains(q, "$2") {
			rows, err = pool.Query(ctx, q, uid["victim"], uid["member"])
		} else {
			rows, err = pool.Query(ctx, q, uid["victim"])
		}
		if err != nil {
			t.Fatalf("%s: %v", tbl, err)
		}
		defer rows.Close()
		for rows.Next() {
			var r string
			_ = rows.Scan(&r)
			out[r] = true
		}
		return out
	}
	roomBefore := map[string]map[string]bool{}
	for tbl := range roomQueries {
		roomBefore[tbl] = roomRows(tbl)
	}
	before := victimDigest(t, ctx, pool, uid["victim"], tables)

	// ---- the sweep ----
	chiRoutes := router.(chi.Routes)
	type route struct{ method, path string }
	var routes []route
	seen := map[string]bool{}
	_ = chi.Walk(chiRoutes, func(method, rt string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		rt = strings.ReplaceAll(rt, "/*", "")
		k := method + " " + rt
		if seen[k] || method == "OPTIONS" || method == "HEAD" {
			return nil
		}
		seen[k] = true
		if _, public := publicRoutes[k]; public {
			return nil
		}
		if method == "DELETE" && rt == "/api/v1/me" { // would delete the attacker; covered by account tests
			return nil
		}
		routes = append(routes, route{method, rt})
		return nil
	})
	sort.Slice(routes, func(i, j int) bool { return routes[i].method+routes[i].path < routes[j].method+routes[j].path })

	idParamTable := func(param string) []string {
		var out []string
		for _, cand := range pluralTables(param) {
			out = append(out, byTable[cand]...)
		}
		return out
	}
	queryNames := []string{"subject_id", "topic_id", "node_id", "paper_id", "document_id", "question_id", "session_id", "room_id", "problem_id", "collection_id", "attempt_id", "experiment_id", "goal_id", "analysis_id", "from_node_id", "to_node_id", "id"}
	rng := rand.New(rand.NewSource(7))
	var (
		mu       sync.Mutex
		requests int
		failures []string
		byClass  = map[int]int{}
	)
	record := func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		if len(failures) < 60 {
			failures = append(failures, fmt.Sprintf(format, a...))
		}
	}
	routeStatus := map[string]map[int]int{} // route pattern -> status -> count: shows which routes were never judged on the ids
	// One bounded client for ~24k requests: the default client may open a connection per request, which on Windows
	// runs out of sockets and threads (the crashes seen in review were exactly this, not a server fault).
	hc := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxConnsPerHost: 16, MaxIdleConnsPerHost: 16, IdleConnTimeout: 30 * time.Second}}
	defer hc.CloseIdleConnections()
	do := func(key, method, path string, body []byte, supplied map[string]string) {
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok[who])
		res, err := hc.Do(req)
		if err != nil {
			record("%s %s: %v", method, path, err)
			return
		}
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		mu.Lock()
		requests++
		byClass[res.StatusCode/100]++
		if routeStatus[key] == nil {
			routeStatus[key] = map[int]int{}
		}
		routeStatus[key][res.StatusCode]++
		mu.Unlock()
		if res.StatusCode == 503 && (bytes.Contains(b, []byte("ai_unavailable")) || bytes.Contains(b, []byte("runner"))) {
			return // an optional provider that is not configured here; says nothing about tenancy
		}
		if res.StatusCode >= 500 {
			record("%s %s answered %d: %.200s", method, path, res.StatusCode, b)
			return
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			// A handler may echo back a filter it was given ("subject_id": <the id I sent>) next to an empty
			// result. That reveals nothing the attacker did not already send, so only that exact form is ignored.
			// An object returned under "id", or any other victim id, still counts as a leak.
			for name, v := range supplied {
				b = bytes.ReplaceAll(b, []byte(`"`+name+`":"`+v+`"`), nil)
			}
			for id := range allowedIDs {
				b = bytes.ReplaceAll(b, []byte(id), nil)
			}
			for _, m := range allowedMarkers {
				b = bytes.ReplaceAll(b, []byte(m), nil)
			}
			for _, id := range ids {
				if bytes.Contains(b, []byte(id)) {
					record("LEAK %s %s answered %d containing victim id %s: %.300s", method, path, res.StatusCode, id, b)
					return
				}
			}
			for _, marker := range []string{"VICTIM-MARKER", emails["victim"], "Tvictim"} {
				if bytes.Contains(b, []byte(marker)) {
					record("LEAK %s %s answered %d containing %q: %.300s", method, path, res.StatusCode, marker, b)
					return
				}
			}
		}
	}

	var jobs []func()
	for _, rt := range routes {
		rt := rt
		var params []string
		for p := rt.path; strings.Contains(p, "{"); {
			i, j := strings.Index(p, "{"), strings.Index(p, "}")
			params = append(params, p[i+1:j])
			p = p[j+1:]
		}
		// Candidate ids per parameter: the matching table's ids first, then the whole pool.
		cands := make([][]string, len(params))
		for i, p := range params {
			if p == "n" || p == "seq" || p == "index" {
				cands[i] = []string{"1"}
				continue
			}
			cands[i] = append(idParamTable(p), ids...)
		}
		combos := [][]string{{}}
		for _, cs := range cands {
			var next [][]string
			for _, prefix := range combos {
				for _, c := range cs {
					next = append(next, append(append([]string{}, prefix...), c))
				}
			}
			combos = next
			if len(combos) > 4000 { // keep routes with several parameters bounded: random sample, fixed seed
				rng.Shuffle(len(combos), func(a, b int) { combos[a], combos[b] = combos[b], combos[a] })
				combos = combos[:4000]
			}
		}
		for _, combo := range combos {
			path := rt.path
			for _, v := range combo {
				i, j := strings.Index(path, "{"), strings.Index(path, "}")
				path = path[:i] + v + path[j+1:]
			}
			// Also pass ids the handler may read from the query string or the body.
			q := url.Values{}
			body := map[string]any{}
			for _, name := range queryNames {
				pick := ids[rng.Intn(len(ids))]
				if m := idParamTable(name); len(m) > 0 {
					pick = m[rng.Intn(len(m))]
				}
				q.Set(name, pick)
				body[name] = pick
			}
			body["ids"] = ids[:5]
			body["room_ids"] = ids[:5]
			body["name"], body["title"], body["prompt"], body["text"], body["content"] = "x", "x", "x", "x", "x"
			supplied := map[string]string{}
			for _, name := range queryNames {
				if name != "id" {
					supplied[name] = q.Get(name)
				}
			}
			full := path
			var raw []byte
			if rt.method == "GET" || rt.method == "DELETE" {
				full += "?" + q.Encode()
			} else {
				raw = jsonBytes(body)
			}
			jobs = append(jobs, func() { do(rt.method+" "+rt.path, rt.method, full, raw, supplied) })
		}
	}
	rng.Shuffle(len(jobs), func(a, b int) { jobs[a], jobs[b] = jobs[b], jobs[a] })
	ch := make(chan func())
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				j()
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	t.Logf("sweep: %d routes, %d requests as the attacker, status classes %v", len(routes), requests, byClass)

	// Coverage: a route whose every answer was 401/403/422/429 was refused for another reason (missing workspace,
	// consent, a validation error) before it could look at any id, so the sweep says nothing about its isolation.
	var blind []string
	for key, st := range routeStatus {
		judged := false
		for code := range st {
			if code == 404 || (code >= 200 && code < 300) || code == 409 || code == 400 {
				judged = true
			}
		}
		if !judged {
			var parts []string
			for code, n := range st {
				parts = append(parts, fmt.Sprintf("%d×%d", code, n))
			}
			sort.Strings(parts)
			blind = append(blind, key+"  "+strings.Join(parts, " "))
		}
	}
	sort.Strings(blind)
	t.Logf("routes never judged on ids (only 401/403/422/429): %d of %d", len(blind), len(routes))
	for _, b := range blind {
		t.Logf("  BLIND %s", b)
	}
	for _, f := range failures {
		t.Error(f)
	}
	after := victimDigest(t, ctx, pool, uid["victim"], tables)
	memberRoomKey := func(k string) bool { return who == "member" && (k == "study_rooms" || strings.HasPrefix(k, "room:")) }
	for k, v := range before {
		if memberRoomKey(k) {
			continue // judged below with the weaker, still strict, rule
		}
		if after[k] != v {
			t.Errorf("the victim's data in %s changed during the sweep", k)
		}
	}
	if who == "member" {
		for tbl, rowsBefore := range roomBefore {
			rowsAfter := roomRows(tbl)
			for r := range rowsBefore {
				if !rowsAfter[r] {
					t.Errorf("the room member altered or removed a victim-owned row in %s: %s", tbl, r)
				}
			}
		}
	}
	// Nothing of the attacker's may now reference the victim.
	for _, tbl := range tables {
		for _, id := range ids {
			if allowedIDs[id] || len(id) != 36 {
				continue // short numeric ids would match by chance inside hashes and timestamps
			}
			var n int
			if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %q x WHERE x.user_id = $1::uuid AND x::text LIKE '%%' || $2 || '%%'`, tbl), uid[who], id).Scan(&n); err == nil && n > 0 {
				t.Errorf("a row of the attacker's in %s now contains the victim's id %s", tbl, id)
			}
		}
	}
}

func jsonBytes(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// seedVictim gives the victim rows in as many modules as can be seeded. Everything text-like carries the marker
// "VICTIM-MARKER" so a leaked response is recognisable even when it does not contain an id.
func seedVictim(t *testing.T, ctx context.Context, pool *pgxpool.Pool, c client, token, uid, otherMember string) {
	t.Helper()
	call := func(want int, method, path string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, token, body)
		if code != want {
			t.Fatalf("seed %s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
		return s
	}
	soon := time.Now().AddDate(0, 0, 5).Format("2006-01-02")

	sub := str(call(201, "POST", "/academics/subjects", map[string]any{"name": "VICTIM-MARKER Maths", "semester": 2}), "id")
	call(201, "POST", "/planner/subjects/"+sub+"/import", map[string]any{"text": "VICTIM-MARKER Limits\nSeries\nIntegrals"})
	q := str(call(201, "POST", "/practice/questions", map[string]any{"subject_id": sub, "kind": "short", "prompt": "VICTIM-MARKER question", "model_answer": "m", "difficulty": 2}), "id")
	sess := str(call(201, "POST", "/practice/sessions", map[string]any{"subject_id": sub, "count": 5, "unit": ""}), "id")
	call(201, "POST", "/practice/sessions/"+sess+"/answers", map[string]any{"question_id": q, "self_correct": true, "seconds": 5})
	call(201, "POST", "/learning/goals", map[string]any{"kind": "study_minutes", "target": 60, "due_date": soon})
	call(201, "POST", "/academics/subjects", map[string]any{"name": "VICTIM-MARKER Physics", "semester": 2})
	doc := one(`INSERT INTO documents (user_id, title, filename, mime_type, size_bytes) VALUES ($1::uuid, 'VICTIM-MARKER notes', 'a.txt', 'text/plain', 5) RETURNING id::text`, uid)
	exec(`INSERT INTO document_chunks (document_id, user_id, chunk_index, content, embedding) VALUES ($1::uuid, $2::uuid, 0, 'VICTIM-MARKER chunk', '[0.1,0.2,0.3]'::vector)`, doc, uid)

	room := func(title string) string {
		return one(`INSERT INTO study_rooms (owner_id, title, visibility, invite_code) VALUES ($1::uuid, $2, 'private', upper(substr(md5(random()::text), 1, 10))) RETURNING id::text`, uid, title)
	}
	r1 := room("VICTIM-MARKER room")
	exec(`INSERT INTO room_members (room_id, user_id, role, joined_at) VALUES ($1::uuid, $2::uuid, 'owner', now() - interval '3 days')`, r1, uid)
	exec(`INSERT INTO room_members (room_id, user_id, role, joined_at) VALUES ($1::uuid, $2::uuid, 'member', now() - interval '1 day')`, r1, otherMember)
	exec(`INSERT INTO room_timers (room_id) VALUES ($1::uuid)`, r1) // the room detail view needs it; without it the view answered 404 to everyone
	exec(`INSERT INTO room_messages (room_id, sender_id, content) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER hello')`, r1, uid)
	exec(`INSERT INTO learning_sharing (user_id, room_id, metric) VALUES ($1::uuid, $2::uuid, 'weekly_active_days')`, uid, r1)

	topic := one(`SELECT id::text FROM topics WHERE user_id = $1::uuid ORDER BY sort_order LIMIT 1`, uid)
	uni := one(`SELECT id::text FROM universities ORDER BY name LIMIT 1`)
	exec(`INSERT INTO workspaces (user_id, university_id, current_semester, academic_year) VALUES ($1::uuid, $2::uuid, 2, '2025-26')`, uid, uni)
	exec(`INSERT INTO planner_settings (user_id, max_minutes_per_day, session_minutes, break_minutes) VALUES ($1::uuid, 120, 45, 10) ON CONFLICT (user_id) DO NOTHING`, uid)
	exec(`INSERT INTO availability_windows (user_id, day_of_week, start_time, end_time) VALUES ($1::uuid, 1, '18:00', '20:00')`, uid)
	exec(`INSERT INTO timetable_slots (user_id, subject_id, day_of_week, start_time, end_time) VALUES ($1::uuid, $2::uuid, 2, '09:00', '10:00')`, uid, sub)
	exec(`INSERT INTO attendance_records (user_id, subject_id, on_date, status) VALUES ($1::uuid, $2::uuid, current_date, 'present')`, uid, sub)
	exec(`INSERT INTO exams (user_id, subject_id, title, starts_at) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER exam', now() + interval '10 days')`, uid, sub)
	exec(`INSERT INTO study_sessions (user_id, topic_id, on_date, start_time, end_time, minutes) VALUES ($1::uuid, $2::uuid, current_date + 1, '10:00', '10:45', 45)`, uid, topic)

	// practice extras
	exec(`INSERT INTO question_options (user_id, question_id, position, body) VALUES ($1::uuid, $2::uuid, 1, 'VICTIM-MARKER option')`, uid, q)
	exec(`INSERT INTO question_bookmarks (user_id, question_id) VALUES ($1::uuid, $2::uuid)`, uid, q)
	coll := one(`INSERT INTO question_collections (user_id, name) VALUES ($1::uuid, 'VICTIM-MARKER set') RETURNING id::text`, uid)
	exec(`INSERT INTO question_collection_items (user_id, collection_id, question_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, uid, coll, q)

	// knowledge graph
	n1 := one(`INSERT INTO knowledge_nodes (user_id, subject_id, topic_id, kind, title, origin, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 'topic', 'VICTIM-MARKER node one', 'student', 'confirmed') RETURNING id::text`, uid, sub, topic)
	n2 := one(`INSERT INTO knowledge_nodes (user_id, subject_id, kind, title, origin, status) VALUES ($1::uuid, $2::uuid, 'concept', 'VICTIM-MARKER node two', 'student', 'confirmed') RETURNING id::text`, uid, sub)
	exec(`INSERT INTO knowledge_edges (user_id, from_id, to_id, kind, origin, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 'REQUIRES', 'student', 'confirmed')`, uid, n1, n2)
	exec(`INSERT INTO knowledge_links (user_id, node_id, question_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`, uid, n1, q)

	// previous-year papers
	paper := one(`INSERT INTO pyq_papers (user_id, subject_id, title, exam_year) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER paper', 2023) RETURNING id::text`, uid, sub)
	exec(`INSERT INTO pyq_questions (user_id, paper_id, subject_id, position, prompt, kind, status) VALUES ($1::uuid, $2::uuid, $3::uuid, 1, 'VICTIM-MARKER pyq', 'short', 'confirmed')`, uid, paper, sub)

	// document intelligence
	exec(`INSERT INTO document_analyses (user_id, document_id, engine_version, status, doc_type, doc_type_method, doc_type_confidence, text_confidence) VALUES ($1::uuid, $2::uuid, 'v1', 'ready', 'syllabus', 'rules', 0.9, 0.9)`, uid, doc)
	exec(`INSERT INTO document_pages (user_id, document_id, page_number, chars, confidence, method) VALUES ($1::uuid, $2::uuid, 1, 100, 0.9, 'text')`, uid, doc)
	exec(`INSERT INTO document_extractions (user_id, document_id, kind, position, value, confidence, method) VALUES ($1::uuid, $2::uuid, 'heading', 1, 'VICTIM-MARKER heading', 0.8, 'rules')`, uid, doc)

	exec(`INSERT INTO document_originals (document_id, user_id, content, sha256) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER original'::bytea, 'x')`, doc, uid)
	exec(`INSERT INTO document_ocr_runs (user_id, document_id, pages, model) VALUES ($1::uuid, $2::uuid, 2, 'm')`, uid, doc)

	// assistant
	conv := one(`INSERT INTO assistant_conversations (user_id, title) VALUES ($1::uuid, 'VICTIM-MARKER chat') RETURNING id::text`, uid)
	msg := one(`INSERT INTO assistant_messages (user_id, conversation_id, role, content) VALUES ($1::uuid, $2::uuid, 'assistant', 'VICTIM-MARKER answer') RETURNING id::text`, uid, conv)
	chunk := one(`SELECT id::text FROM document_chunks WHERE user_id = $1::uuid LIMIT 1`, uid)
	exec(`INSERT INTO assistant_message_sources (user_id, message_id, chunk_id, ref, score) VALUES ($1::uuid, $2::uuid, $3::uuid, 1, 0.5)`, uid, msg, chunk)
	exec(`INSERT INTO assistant_actions (user_id, conversation_id, message_id, kind, params, summary, status, expires_at) VALUES ($1::uuid, $2::uuid, $3::uuid, 'create_assignment', '{"title":"VICTIM-MARKER"}'::jsonb, 'VICTIM-MARKER action', 'proposed', now() + interval '10 minutes')`, uid, conv, msg)
	exec(`INSERT INTO insights_ai_uses (user_id) VALUES ($1::uuid)`, uid)

	// coding arena
	prob := one(`INSERT INTO coding_problems (user_id, title, statement) VALUES ($1::uuid, 'VICTIM-MARKER problem', 'VICTIM-MARKER statement') RETURNING id::text`, uid)
	exec(`INSERT INTO coding_tests (user_id, problem_id, position, input, expected_output) VALUES ($1::uuid, $2::uuid, 1, '1', '1')`, uid, prob)
	subm := one(`INSERT INTO coding_submissions (user_id, problem_id, problem_title, kind, language, source, status, verdict) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER problem', 'submit', 'python', 'print(1) # VICTIM-MARKER', 'done', 'wrong_answer') RETURNING id::text`, uid, prob)
	exec(`INSERT INTO coding_results (user_id, submission_id, position, verdict) VALUES ($1::uuid, $2::uuid, 1, 'wrong_answer')`, uid, subm)
	exec(`INSERT INTO coding_diagnosis_feedback (user_id, submission_id, shown_category, shown_label, verdict, engine_version) VALUES ($1::uuid, $2::uuid, 'logic_error', 'likely', 'agree', 'v1')`, uid, subm)
	att := one(`SELECT id::text FROM question_attempts WHERE user_id = $1::uuid LIMIT 1`, uid)
	exec(`INSERT INTO diagnosis_feedback (user_id, attempt_id, shown_category, shown_label, verdict, engine_version) VALUES ($1::uuid, $2::uuid, 'careless_slip', 'possible', 'agree', 'v1')`, uid, att)

	// career
	exec(`INSERT INTO dsa_items (user_id, title, topic) VALUES ($1::uuid, 'VICTIM-MARKER two sum', 'arrays')`, uid)
	exec(`INSERT INTO projects (user_id, title) VALUES ($1::uuid, 'VICTIM-MARKER project')`, uid)
	opp := one(`INSERT INTO opportunities (user_id, kind, title, source_label) VALUES ($1::uuid, 'internship', 'VICTIM-MARKER intern', 'x') RETURNING id::text`, uid)
	exec(`INSERT INTO opportunity_events (user_id, opportunity_id, kind) VALUES ($1::uuid, $2::uuid, 'note')`, uid, opp)
	exec(`INSERT INTO career_checklist (user_id, key, done_at) VALUES ($1::uuid, 'resume', now())`, uid)

	// optimisation lab
	exec(`INSERT INTO optlab_experiments (user_id, config, status) VALUES ($1::uuid, '{"note":"VICTIM-MARKER"}'::jsonb, 'queued')`, uid)

	exec(`INSERT INTO assignments (user_id, subject_id, title, due_at) VALUES ($1::uuid, $2::uuid, 'VICTIM-MARKER assignment', now() + interval '3 days')`, uid, sub)
	exec(`INSERT INTO assistant_consent (user_id) VALUES ($1::uuid) ON CONFLICT DO NOTHING`, uid)
	// the victim was removed from a room that someone else owns
	other := one(`INSERT INTO study_rooms (owner_id, title, visibility, invite_code) VALUES ($1::uuid, 'other room', 'private', upper(substr(md5(random()::text), 1, 10))) RETURNING id::text`, otherMember)
	exec(`INSERT INTO room_members (room_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'owner')`, other, otherMember)
	exec(`INSERT INTO room_removed (room_id, user_id) VALUES ($1::uuid, $2::uuid)`, other, uid)
}
