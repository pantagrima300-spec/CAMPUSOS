package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestPlannerEndToEnd(t *testing.T) {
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
		Health:    health.New(pool, "it"),
		Auth:      auth.NewHandler(svc, false),
		Catalog:   catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:   profile.NewHandler(profile.NewPGStore(pool)),
		Academics: academics.NewHandler(academics.NewPGStore(pool)),
		Planner:   planner.NewHandler(planner.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "plan-a-"+suffix+"@example.com", "plan-b-"+suffix+"@example.com"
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
	P := func(p string) string { return "/planner" + p }

	for _, p := range []string{"/topics", "/settings", "/plan?week_start=2026-01-05&now_local=2026-01-05T08:00"} {
		call(401, "GET", P(p), "", nil)
	}

	// --- subjects, a class, an exam and an assignment for A ---
	mk := func(name string) string {
		return str(call(201, "POST", "/academics/subjects", tokA, map[string]any{"name": name, "semester": 3}), "id")
	}
	ds, osub := mk("Data Structures"), mk("Operating Systems")
	call(201, "POST", "/academics/timetable", tokA, map[string]any{"subject_id": ds, "day_of_week": 1, "start_time": "09:00", "end_time": "10:00"})
	call(201, "POST", "/academics/exams", tokA, map[string]any{"subject_id": ds, "title": "Midterm", "kind": "midterm", "starts_at": time.Now().Add(5 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	call(201, "POST", "/academics/assignments", tokA, map[string]any{"subject_id": ds, "title": "Lab", "due_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)})

	// --- topics: validation, import, duplicate handling, isolation ---
	call(422, "POST", P("/topics"), tokA, map[string]any{"subject_id": ds, "title": "X", "difficulty": 9})
	call(422, "POST", P("/topics"), tokA, map[string]any{"subject_id": ds, "title": " ", "difficulty": 3})
	call(400, "POST", P("/topics"), tokA, map[string]any{"subject_id": ds, "title": "X", "bogus": 1})
	imp := call(201, "POST", P("/subjects/"+ds+"/import"), tokA, map[string]any{"text": "Unit 1: Arrays\n1. Linked lists\n- Stacks\nTrees\nGraphs\nlinked lists"})
	if imp["created"] != 5.0 || imp["skipped"] != 1.0 {
		t.Fatalf("import: %v", imp)
	}
	again := call(201, "POST", P("/subjects/"+ds+"/import"), tokA, map[string]any{"text": "Arrays\nHeaps"})
	if again["created"] != 1.0 || again["skipped"] != 1.0 {
		t.Fatalf("re-import must skip existing titles: %v", again)
	}
	call(422, "POST", P("/subjects/"+ds+"/import"), tokA, map[string]any{"text": "  \n\n"})
	call(404, "POST", P("/subjects/"+ds+"/import"), tokB, map[string]any{"text": "Stolen"})
	call(422, "POST", P("/topics"), tokB, map[string]any{"subject_id": ds, "title": "Stolen", "difficulty": 3, "estimated_minutes": 60})
	if n := len(list(call(200, "GET", P("/topics"), tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's topics", n)
	}
	call(409, "POST", P("/topics"), tokA, map[string]any{"subject_id": ds, "title": "ARRAYS", "difficulty": 3, "estimated_minutes": 60})

	// a topic in a subject with no exam or assignment, otherwise identical
	osTopic := call(200, "POST", P("/topics"), tokA, map[string]any{"subject_id": osub, "title": "Arrays", "difficulty": 3, "estimated_minutes": 60})
	if str(osTopic, "title") != "Arrays" {
		t.Fatalf("topic: %v", osTopic)
	}
	var dsScore, osScore float64
	for _, x := range list(call(200, "GET", P("/topics"), tokA, nil)) {
		m := x.(map[string]any)
		sc := m["priority"].(map[string]any)["score"].(float64)
		switch {
		case m["subject_id"] == ds && m["title"] == "Arrays":
			dsScore = sc
		case m["subject_id"] == osub:
			osScore = sc
		}
	}
	if !(dsScore > osScore) {
		t.Fatalf("a topic with an exam and a deadline must outrank an identical one without: %v vs %v", dsScore, osScore)
	}

	// --- settings ---
	plan0 := call(200, "POST", P("/plan/generate"), tokA, map[string]any{"week_start": "2026-01-05", "now_local": "2026-01-05T00:00"})
	if plan0["needs_availability"] != true || len(plan0["sessions"].([]any)) != 0 {
		t.Fatalf("without availability: %v", plan0)
	}
	overlap := map[string]any{"max_minutes_per_day": 240, "session_minutes": 50, "break_minutes": 10,
		"windows": []any{map[string]any{"day_of_week": 1, "start_time": "08:00", "end_time": "11:00"}, map[string]any{"day_of_week": 1, "start_time": "10:00", "end_time": "12:00"}}}
	call(422, "PUT", P("/settings"), tokA, overlap)
	call(422, "PUT", P("/settings"), tokA, map[string]any{"max_minutes_per_day": 10, "session_minutes": 50, "break_minutes": 10, "windows": []any{}})
	call(422, "PUT", P("/settings"), tokA, map[string]any{"max_minutes_per_day": 240, "session_minutes": 50, "break_minutes": 10,
		"windows": []any{map[string]any{"day_of_week": 1, "start_time": "12:00", "end_time": "08:00"}}})
	good := map[string]any{"max_minutes_per_day": 240, "session_minutes": 50, "break_minutes": 10,
		"windows": []any{map[string]any{"day_of_week": 1, "start_time": "08:00", "end_time": "12:00"}, map[string]any{"day_of_week": 2, "start_time": "08:00", "end_time": "10:00"}}}
	call(200, "PUT", P("/settings"), tokA, good)
	if n := len(call(200, "GET", P("/settings"), tokA, nil)["windows"].([]any)); n != 2 {
		t.Fatalf("settings round trip: %d windows", n)
	}
	if n := len(call(200, "GET", P("/settings"), tokB, nil)["windows"].([]any)); n != 0 {
		t.Fatal("B must not see A's availability")
	}

	// --- generate a plan for next Monday (everything is in the future) ---
	today := time.Now()
	monday := today.AddDate(0, 0, 1)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	week := monday.Format("2006-01-02")
	nowLocal := today.Format("2006-01-02") + "T00:00"
	gen := map[string]any{"week_start": week, "now_local": nowLocal}
	call(422, "POST", P("/plan/generate"), tokA, map[string]any{"week_start": "nope", "now_local": nowLocal})
	call(422, "POST", P("/plan/generate"), tokA, map[string]any{"week_start": "2031-01-05", "now_local": nowLocal})

	plan := call(200, "POST", P("/plan/generate"), tokA, gen)
	sessions := plan["sessions"].([]any)
	if len(sessions) == 0 {
		t.Fatalf("no sessions planned: %v", plan)
	}
	type sess struct {
		id, topic, subject, date string
		start, end, minutes      int
	}
	parse := func(sl []any) []sess {
		var out []sess
		for _, x := range sl {
			m := x.(map[string]any)
			a, _ := planner.ParseHHMM(m["start_time"].(string))
			b, _ := planner.ParseHHMM(m["end_time"].(string))
			out = append(out, sess{m["id"].(string), m["topic_id"].(string), m["subject_id"].(string), m["on_date"].(string), a, b, int(m["minutes"].(float64))})
		}
		return out
	}
	ps := parse(sessions)
	perDay := map[string]int{}
	for _, s := range ps {
		perDay[s.date] += s.minutes
		d, _ := time.Parse("2006-01-02", s.date)
		wd := planner.IsoWeekday(d)
		inside := (wd == 1 && s.start >= 8*60 && s.end <= 12*60) || (wd == 2 && s.start >= 8*60 && s.end <= 10*60)
		if !inside {
			t.Fatalf("session outside availability: %+v", s)
		}
		if wd == 1 && s.start < 10*60 && s.end > 9*60 {
			t.Fatalf("session overlaps the Monday 09:00-10:00 class: %+v", s)
		}
		if s.end-s.start != s.minutes {
			t.Fatalf("minutes mismatch: %+v", s)
		}
	}
	for d, m := range perDay {
		if m > 240 {
			t.Fatalf("%s: %d minutes exceeds the daily limit", d, m)
		}
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].date != ps[j].date {
			return ps[i].date < ps[j].date
		}
		return ps[i].start < ps[j].start
	})
	for i := 1; i < len(ps); i++ {
		if ps[i].date == ps[i-1].date && ps[i].start < ps[i-1].end {
			t.Fatalf("overlapping sessions: %+v %+v", ps[i-1], ps[i])
		}
	}
	// The earliest slot goes to the highest-priority work, which is the subject with the exam and the deadline.
	if ps[0].subject != ds {
		t.Fatalf("first session should be for the highest-priority subject, got %+v", ps[0])
	}

	// Nothing is silently dropped: planned minutes + unscheduled minutes == estimated minutes of unfinished topics.
	total := 0
	for _, x := range list(call(200, "GET", P("/topics"), tokA, nil)) {
		total += int(x.(map[string]any)["estimated_minutes"].(float64))
	}
	planned := 0
	for _, s := range ps {
		planned += s.minutes
	}
	left := 0
	for _, u := range plan["unscheduled"].([]any) {
		m := u.(map[string]any)
		left += int(m["remaining_minutes"].(float64))
		if strings.TrimSpace(m["reason"].(string)) == "" {
			t.Fatalf("unscheduled item without a reason: %v", m)
		}
	}
	if planned+left != total {
		t.Fatalf("minutes lost: planned %d + unscheduled %d != estimated %d", planned, left, total)
	}
	if left == 0 {
		t.Fatalf("this test needs more work than capacity to prove overflow is reported (total %d, planned %d)", total, planned)
	}

	// GET /plan returns the same sessions and still lists what did not fit
	got := call(200, "GET", P("/plan?week_start="+week+"&now_local="+nowLocal), tokA, nil)
	if len(got["sessions"].([]any)) != len(sessions) || len(got["unscheduled"].([]any)) == 0 {
		t.Fatalf("GET /plan differs: %v", got)
	}
	// B has an empty plan
	if n := len(call(200, "GET", P("/plan?week_start="+week+"&now_local="+nowLocal), tokB, nil)["sessions"].([]any)); n != 0 {
		t.Fatal("B sees A's sessions")
	}

	// --- regenerating is idempotent ---
	key := func(sl []sess) string {
		var parts []string
		for _, s := range sl {
			parts = append(parts, fmt.Sprintf("%s|%s|%d|%d", s.topic, s.date, s.start, s.end))
		}
		sort.Strings(parts)
		return strings.Join(parts, ",")
	}
	again2 := parse(call(200, "POST", P("/plan/generate"), tokA, gen)["sessions"].([]any))
	if key(again2) != key(ps) {
		t.Fatalf("regenerating changed the plan:\n%s\n%s", key(ps), key(again2))
	}

	// --- completing a session updates progress; others cannot touch it ---
	target := again2[0]
	call(404, "PATCH", P("/sessions/"+target.id+"/status"), tokB, map[string]any{"status": "done"})
	call(422, "PATCH", P("/sessions/"+target.id+"/status"), tokA, map[string]any{"status": "later"})
	call(200, "PATCH", P("/sessions/"+target.id+"/status"), tokA, map[string]any{"status": "done"})
	var tp map[string]any
	for _, x := range list(call(200, "GET", P("/topics"), tokA, nil)) {
		if m := x.(map[string]any); m["id"] == target.topic {
			tp = m
		}
	}
	if tp["status"] != "in_progress" || int(tp["studied_minutes"].(float64)) != target.minutes || tp["last_studied_on"] != target.date {
		t.Fatalf("completing a session must record progress: %v", tp)
	}
	// after regeneration the completed session survives and the planned ones are rebuilt around it
	after := parse(call(200, "POST", P("/plan/generate"), tokA, gen)["sessions"].([]any))
	foundDone := false
	for _, s := range after {
		if s.id == target.id {
			foundDone = true
		}
	}
	if !foundDone {
		t.Fatal("a completed session must survive regeneration")
	}
	perDay = map[string]int{}
	for _, s := range after {
		perDay[s.date] += s.minutes
	}
	for d, m := range perDay {
		if m > 240 {
			t.Fatalf("%s: %d minutes exceeds the limit after regeneration", d, m)
		}
	}

	// --- marking a topic done removes it from scheduling; deleting cascades ---
	call(200, "PATCH", P("/topics/"+target.topic+"/status"), tokA, map[string]any{"status": "done"})
	call(404, "PATCH", P("/topics/"+target.topic+"/status"), tokB, map[string]any{"status": "done"})
	call(404, "DELETE", P("/topics/"+target.topic), tokB, nil)
	call(204, "DELETE", P("/topics/"+target.topic), tokA, nil)
	for _, s := range parse(call(200, "GET", P("/plan?week_start="+week+"&now_local="+nowLocal), tokA, nil)["sessions"].([]any)) {
		if s.topic == target.topic {
			t.Fatal("deleting a topic must delete its sessions")
		}
	}
	// deleting the subject removes everything beneath it
	call(204, "DELETE", "/academics/subjects/"+ds, tokA, nil)
	for _, x := range list(call(200, "GET", P("/topics"), tokA, nil)) {
		if x.(map[string]any)["subject_id"] == ds {
			t.Fatal("topics of a deleted subject must be gone")
		}
	}
}
