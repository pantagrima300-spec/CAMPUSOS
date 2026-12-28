package academics

import (
	"strings"
	"testing"
	"time"
)

func TestSummarise(t *testing.T) {
	tests := []struct {
		name                       string
		present, absent, cancelled int
		target                     int
		status                     string
		canMiss                    int
		mustAttend                 *int
	}{
		{"no classes held", 0, 0, 3, 75, "no_data", 0, nil},
		{"cancelled only never counts", 0, 0, 10, 75, "no_data", 0, nil},
		{"comfortably above", 18, 2, 0, 75, "safe", 4, nil},
		{"exactly on target", 3, 1, 0, 75, "at_edge", 0, nil},
		{"just below needs one", 5, 2, 0, 75, "below", 0, ptr(1)},
		{"well below", 6, 6, 0, 75, "below", 0, ptr(12)},
		{"all present", 10, 0, 0, 75, "safe", 3, nil},
		{"target 100 reachable only if never absent", 5, 0, 0, 100, "at_edge", 0, nil},
		{"target 100 after one absence is unreachable", 5, 1, 0, 100, "below", 0, nil},
		{"low target", 1, 1, 0, 25, "safe", 2, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := Summarise(tc.present, tc.absent, tc.cancelled, tc.target)
			if s.Status != tc.status || s.CanMiss != tc.canMiss {
				t.Fatalf("got status=%s canMiss=%d, want %s/%d", s.Status, s.CanMiss, tc.status, tc.canMiss)
			}
			if (s.MustAttend == nil) != (tc.mustAttend == nil) || (s.MustAttend != nil && *s.MustAttend != *tc.mustAttend) {
				t.Fatalf("mustAttend = %v, want %v", deref(s.MustAttend), deref(tc.mustAttend))
			}
		})
	}
}

func TestSummariseIsConsistentWithDefinition(t *testing.T) {
	meets := func(p, h, target int) bool { return p*100 >= target*h }
	for target := 1; target <= 99; target += 7 {
		for present := 0; present <= 30; present++ {
			for absent := 0; absent <= 30; absent++ {
				if present+absent == 0 {
					continue
				}
				s := Summarise(present, absent, 0, target)
				held := present + absent
				if meets(present, held, target) {
					if !meets(present, held+s.CanMiss, target) || meets(present, held+s.CanMiss+1, target) {
						t.Fatalf("canMiss wrong for p=%d a=%d t=%d: %d", present, absent, target, s.CanMiss)
					}
				} else {
					n := *s.MustAttend
					if !meets(present+n, held+n, target) || (n > 0 && meets(present+n-1, held+n-1, target)) {
						t.Fatalf("mustAttend wrong for p=%d a=%d t=%d: %d", present, absent, target, n)
					}
				}
			}
		}
	}
}

func ptr(i int) *int { return &i }
func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestSubjectValidation(t *testing.T) {
	ok := SubjectInput{Name: "  Data Structures ", Semester: 3}
	ok.Normalise()
	if f := ok.Validate(); len(f) != 0 || ok.Name != "Data Structures" || ok.AttendanceTarget != 75 || ok.Colour != DefaultColour {
		t.Fatalf("valid input rejected or not defaulted: %v %+v", f, ok)
	}
	bad := SubjectInput{Name: strings.Repeat("x", 121), Semester: 25, Colour: "red", AttendanceTarget: 101}
	bad.Normalise()
	credits := 99.0
	bad.Credits = &credits
	f := bad.Validate()
	for _, k := range []string{"name", "semester", "colour", "attendance_target", "credits"} {
		if f[k] == "" {
			t.Errorf("expected an error for %s, got %v", k, f)
		}
	}
	blank := SubjectInput{Name: "   ", Semester: 1}
	blank.Normalise()
	if blank.Validate()["name"] == "" {
		t.Error("whitespace-only name must be rejected")
	}
}

func TestSlotValidation(t *testing.T) {
	id := "11111111-1111-1111-1111-111111111111"
	cases := []struct {
		name  string
		in    SlotInput
		field string
	}{
		{"end before start", SlotInput{SubjectID: id, DayOfWeek: 1, StartTime: "10:00", EndTime: "09:00"}, "end_time"},
		{"end equals start", SlotInput{SubjectID: id, DayOfWeek: 1, StartTime: "10:00", EndTime: "10:00"}, "end_time"},
		{"bad time format", SlotInput{SubjectID: id, DayOfWeek: 1, StartTime: "9:00", EndTime: "10:00"}, "start_time"},
		{"hour 24", SlotInput{SubjectID: id, DayOfWeek: 1, StartTime: "24:00", EndTime: "23:59"}, "start_time"},
		{"day 0", SlotInput{SubjectID: id, DayOfWeek: 0, StartTime: "09:00", EndTime: "10:00"}, "day_of_week"},
		{"day 8", SlotInput{SubjectID: id, DayOfWeek: 8, StartTime: "09:00", EndTime: "10:00"}, "day_of_week"},
		{"subject not uuid", SlotInput{SubjectID: "x", DayOfWeek: 1, StartTime: "09:00", EndTime: "10:00"}, "subject_id"},
		{"unknown kind", SlotInput{SubjectID: id, DayOfWeek: 1, StartTime: "09:00", EndTime: "10:00", Kind: "party"}, "kind"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.Normalise()
			if tc.in.Validate()[tc.field] == "" {
				t.Fatalf("expected error on %s", tc.field)
			}
		})
	}
	good := SlotInput{SubjectID: id, DayOfWeek: 7, StartTime: "09:00", EndTime: "09:50"}
	good.Normalise()
	if f := good.Validate(); len(f) != 0 {
		t.Fatalf("valid slot rejected: %v", f)
	}
}

func TestExamMarksValidation(t *testing.T) {
	id := "11111111-1111-1111-1111-111111111111"
	at := time.Now().Add(time.Hour)
	mk := func(max, got *float64) map[string]string {
		in := ExamInput{SubjectID: id, Title: "Midterm", StartsAt: at, MaxMarks: max, MarksObtained: got}
		in.Normalise()
		return in.Validate()
	}
	f := func(v float64) *float64 { return &v }
	if len(mk(f(50), f(42))) != 0 {
		t.Error("valid marks rejected")
	}
	if mk(f(50), f(51))["marks_obtained"] == "" {
		t.Error("marks above maximum must be rejected")
	}
	if mk(nil, f(10))["marks_obtained"] == "" {
		t.Error("marks without maximum must be rejected")
	}
	if mk(f(0), nil)["max_marks"] == "" {
		t.Error("zero maximum must be rejected")
	}
	if mk(f(50), f(-1))["marks_obtained"] == "" {
		t.Error("negative marks must be rejected")
	}
}

func TestAssignmentValidation(t *testing.T) {
	in := AssignmentInput{SubjectID: "11111111-1111-1111-1111-111111111111", Title: " ", DueAt: time.Time{}, Status: "later"}
	in.Normalise()
	f := in.Validate()
	for _, k := range []string{"title", "due_at", "status"} {
		if f[k] == "" {
			t.Errorf("expected error on %s: %v", k, f)
		}
	}
}

func TestAttendanceInputValidation(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	id := "11111111-1111-1111-1111-111111111111"
	for name, c := range map[string]struct {
		in    AttendanceInput
		field string
	}{
		"bad date":    {AttendanceInput{SubjectID: id, OnDate: "10/03/2026", Status: "present"}, "on_date"},
		"far future":  {AttendanceInput{SubjectID: id, OnDate: "2026-04-01", Status: "present"}, "on_date"},
		"ancient":     {AttendanceInput{SubjectID: id, OnDate: "2020-01-01", Status: "present"}, "on_date"},
		"bad status":  {AttendanceInput{SubjectID: id, OnDate: "2026-03-10", Status: "late"}, "status"},
		"bad subject": {AttendanceInput{SubjectID: "nope", OnDate: "2026-03-10", Status: "present"}, "subject_id"},
	} {
		if c.in.Validate(now)[c.field] == "" {
			t.Errorf("%s: expected error on %s", name, c.field)
		}
	}
	for _, d := range []string{"2026-03-10", "2026-03-11", "2026-03-12"} {
		if f := (AttendanceInput{SubjectID: id, OnDate: d, Status: "absent"}).Validate(now); len(f) != 0 {
			t.Errorf("%s should be accepted: %v", d, f)
		}
	}
}

func TestClash(t *testing.T) {
	existing := []Slot{
		{ID: "a", DayOfWeek: 1, StartTime: "09:00", EndTime: "09:50"},
		{ID: "b", DayOfWeek: 1, StartTime: "11:00", EndTime: "11:50"},
	}
	for name, c := range map[string]struct {
		in     SlotInput
		skip   string
		clash  bool
		withID string
	}{
		"exact duplicate":      {SlotInput{DayOfWeek: 1, StartTime: "09:00", EndTime: "09:50"}, "", true, "a"},
		"partial overlap":      {SlotInput{DayOfWeek: 1, StartTime: "09:30", EndTime: "10:20"}, "", true, "a"},
		"inside another":       {SlotInput{DayOfWeek: 1, StartTime: "11:10", EndTime: "11:20"}, "", true, "b"},
		"back to back is fine": {SlotInput{DayOfWeek: 1, StartTime: "09:50", EndTime: "10:40"}, "", false, ""},
		"other day is fine":    {SlotInput{DayOfWeek: 2, StartTime: "09:00", EndTime: "09:50"}, "", false, ""},
		"editing itself":       {SlotInput{DayOfWeek: 1, StartTime: "09:10", EndTime: "09:50"}, "a", false, ""},
	} {
		got, ok := Clash(existing, c.in, c.skip)
		if ok != c.clash || got.ID != c.withID {
			t.Errorf("%s: got clash=%v with %q, want %v with %q", name, ok, got.ID, c.clash, c.withID)
		}
	}
}
