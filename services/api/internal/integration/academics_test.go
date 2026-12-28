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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func list(m map[string]any) []any { l, _ := m["items"].([]any); return l }

func TestAcademicsEndToEnd(t *testing.T) {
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
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "acad-a-"+suffix+"@example.com", "acad-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })

	register := func(email, name string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": name})
		if code != 201 {
			t.Fatalf("register %s: %d %v", email, code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA, "Alice"), register(emailB, "Bob")
	expect := func(want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, "/academics"+path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}

	for _, p := range []string{"/subjects", "/timetable", "/assignments", "/exams", "/attendance", "/attendance/summary", "/overview"} {
		expect(401, "GET", p, "", nil)
	}

	subA := expect(201, "POST", "/subjects", tokA, map[string]any{"name": "  Data Structures ", "semester": 3, "code": "CS201", "attendance_target": 75})
	idA := str(subA, "id")
	if str(subA, "name") != "Data Structures" || str(subA, "colour") != academics.DefaultColour {
		t.Fatalf("subject not normalised: %v", subA)
	}
	expect(422, "POST", "/subjects", tokA, map[string]any{"name": "", "semester": 99})
	expect(409, "POST", "/subjects", tokA, map[string]any{"name": "data structures", "semester": 3})
	subB := expect(201, "POST", "/subjects", tokB, map[string]any{"name": "Data Structures", "semester": 3})
	idB := str(subB, "id")
	expect(400, "POST", "/subjects", tokA, map[string]any{"name": "X", "semester": 1, "unknown": true})

	if n := len(list(expect(200, "GET", "/subjects", tokB, nil))); n != 1 {
		t.Fatalf("B should see only their own subject, saw %d", n)
	}
	expect(404, "PUT", "/subjects/"+idA, tokB, map[string]any{"name": "Hijacked", "semester": 3})
	expect(404, "DELETE", "/subjects/"+idA, tokB, nil)
	expect(404, "DELETE", "/subjects/not-a-uuid", tokA, nil)

	day := "2026-03-09"
	expect(422, "POST", "/timetable", tokB, map[string]any{"subject_id": idA, "day_of_week": 1, "start_time": "09:00", "end_time": "10:00"})
	expect(422, "POST", "/assignments", tokB, map[string]any{"subject_id": idA, "title": "x", "due_at": "2030-01-01T10:00:00Z"})
	expect(422, "POST", "/exams", tokB, map[string]any{"subject_id": idA, "title": "x", "starts_at": "2030-01-01T10:00:00Z"})
	expect(422, "PUT", "/attendance", tokB, map[string]any{"subject_id": idA, "on_date": day, "status": "present"})

	expect(422, "POST", "/timetable", tokA, map[string]any{"subject_id": idA, "day_of_week": 1, "start_time": "10:00", "end_time": "09:00"})
	slot := expect(201, "POST", "/timetable", tokA, map[string]any{"subject_id": idA, "day_of_week": 1, "start_time": "09:00", "end_time": "09:50", "room": " B-204 "})
	if str(slot, "start_time") != "09:00" || str(slot, "room") != "B-204" || str(slot, "kind") != "lecture" {
		t.Fatalf("slot: %v", slot)
	}
	slotID := str(slot, "id")
	if clash := expect(422, "POST", "/timetable", tokA, map[string]any{"subject_id": idA, "day_of_week": 1, "start_time": "09:30", "end_time": "10:20"}); !strings.Contains(fmt.Sprint(clash), "clashes") {
		t.Fatalf("overlapping class must be refused: %v", clash)
	}
	expect(200, "PUT", "/timetable/"+slotID, tokA, map[string]any{"subject_id": idA, "day_of_week": 1, "start_time": "09:00", "end_time": "09:55", "room": "B-204"})
	expect(404, "PUT", "/timetable/"+slotID, tokB, map[string]any{"subject_id": idB, "day_of_week": 2, "start_time": "09:00", "end_time": "10:00"})
	if n := len(list(expect(200, "GET", "/timetable", tokB, nil))); n != 0 {
		t.Fatalf("B sees %d of A's slots", n)
	}

	asg := expect(201, "POST", "/assignments", tokA, map[string]any{"subject_id": idA, "title": "Lab report", "due_at": "2030-01-01T10:00:00Z"})
	asgID := str(asg, "id")
	if asg["completed_at"] != nil || str(asg, "status") != "todo" {
		t.Fatalf("new assignment: %v", asg)
	}
	done := expect(200, "PATCH", "/assignments/"+asgID+"/status", tokA, map[string]any{"status": "done"})
	if done["completed_at"] == nil {
		t.Fatalf("done must set completed_at: %v", done)
	}
	reopened := expect(200, "PATCH", "/assignments/"+asgID+"/status", tokA, map[string]any{"status": "todo"})
	if reopened["completed_at"] != nil {
		t.Fatalf("reopening must clear completed_at: %v", reopened)
	}
	expect(422, "PATCH", "/assignments/"+asgID+"/status", tokA, map[string]any{"status": "nope"})
	expect(404, "PATCH", "/assignments/"+asgID+"/status", tokB, map[string]any{"status": "done"})
	expect(400, "GET", "/assignments?status=bogus", tokA, nil)

	expect(422, "POST", "/exams", tokA, map[string]any{"subject_id": idA, "title": "Midterm", "starts_at": "2030-02-01T09:00:00Z", "max_marks": 50, "marks_obtained": 60})
	exam := expect(201, "POST", "/exams", tokA, map[string]any{"subject_id": idA, "title": "Midterm", "kind": "midterm", "starts_at": time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339), "max_marks": 50, "marks_obtained": 41.5})
	if exam["marks_obtained"] != 41.5 {
		t.Fatalf("exam: %v", exam)
	}

	expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": day, "status": "absent"})
	rec := expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": day, "status": "present"})
	expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": "2026-03-10", "status": "absent"})
	expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": "2026-03-11", "status": "cancelled"})
	if n := len(list(expect(200, "GET", "/attendance?subject_id="+idA, tokA, nil))); n != 3 {
		t.Fatalf("upsert must not duplicate: %d records", n)
	}
	expect(422, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": "2099-01-01", "status": "present"})
	expect(404, "DELETE", "/attendance/"+str(rec, "id"), tokB, nil)

	monday := "2026-03-16"
	classRec := expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": monday, "status": "present", "slot_id": slotID})
	otherRec := expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": monday, "status": "absent"})
	if str(classRec, "id") == str(otherRec, "id") {
		t.Fatalf("a class entry and a whole-day entry must be separate records")
	}
	again := expect(200, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": monday, "status": "absent", "slot_id": slotID})
	if str(again, "id") != str(classRec, "id") {
		t.Fatalf("marking the same class twice must update, not add")
	}
	expect(404, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": "2026-03-17", "status": "present", "slot_id": slotID})
	expect(422, "PUT", "/attendance", tokA, map[string]any{"subject_id": idA, "on_date": monday, "status": "present", "slot_id": "nope"})
	expect(404, "PUT", "/attendance", tokB, map[string]any{"subject_id": idB, "on_date": monday, "status": "present", "slot_id": slotID})
	expect(204, "DELETE", "/attendance/"+str(classRec, "id"), tokA, nil)
	expect(204, "DELETE", "/attendance/"+str(otherRec, "id"), tokA, nil)

	sums := list(expect(200, "GET", "/attendance/summary", tokA, nil))
	if len(sums) != 1 {
		t.Fatalf("summary rows: %v", sums)
	}
	s := sums[0].(map[string]any)

	if s["present"] != 1.0 || s["absent"] != 1.0 || s["cancelled"] != 1.0 || s["percent"] != 50.0 || s["status"] != "below" || s["must_attend"] != 2.0 {
		t.Fatalf("summary maths: %v", s)
	}

	ov := expect(200, "GET", "/overview?date="+day, tokA, nil)
	classes := ov["today_classes"].([]any)
	if len(classes) != 1 || classes[0].(map[string]any)["marked"] != "present" || classes[0].(map[string]any)["subject_name"] != "Data Structures" {
		t.Fatalf("today's classes: %v", ov["today_classes"])
	}
	if len(ov["assignments"].([]any)) != 0 {
		t.Fatalf("assignments outside window: %v", ov["assignments"])
	}
	if len(ov["exams"].([]any)) != 1 {
		t.Fatalf("exam within 30 days missing: %v", ov["exams"])
	}
	expect(400, "GET", "/overview?date=garbage", tokA, nil)
	ovB := expect(200, "GET", "/overview?date="+day, tokB, nil)
	if len(ovB["today_classes"].([]any)) != 0 || len(ovB["exams"].([]any)) != 0 || ovB["subject_count"] != 1.0 {
		t.Fatalf("B's overview leaks A's data: %v", ovB)
	}

	expect(204, "DELETE", "/subjects/"+idA, tokA, nil)
	for _, p := range []string{"/timetable", "/assignments", "/exams", "/attendance"} {
		if n := len(list(expect(200, "GET", p, tokA, nil))); n != 0 {
			t.Fatalf("%s still has %d rows after the subject was deleted", p, n)
		}
	}
	if n := len(list(expect(200, "GET", "/subjects", tokB, nil))); n != 1 {
		t.Fatal("deleting A's subject must not touch B's")
	}
}
