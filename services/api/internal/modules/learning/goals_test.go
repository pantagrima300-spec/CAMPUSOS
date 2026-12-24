package learning

import (
	"testing"
	"time"
)

var goalToday = time.Date(2026, 3, 10, 15, 30, 0, 0, time.UTC)

const subjUUID = "3b241101-e2bb-4255-8caf-4136c566a962"

func TestEvaluateGoal(t *testing.T) {
	g := Goal{Kind: KindStudyMinutes, Target: 600, StartDate: "2026-03-01", DueDate: "2026-03-14"}
	// 240 of 600 minutes done: 40%, 360 left; today is 10 March, so 10..14 March = 5 days left including the due date.
	v := Evaluate(g, 240, goalToday)
	if v.Percent != 40 || v.Remaining != 360 || v.DaysLeft != 5 || v.Status != "active" {
		t.Errorf("active goal: %+v", v)
	}
	// Reaching the target is "met" even if the date has passed.
	if v := Evaluate(g, 600, goalToday.AddDate(0, 0, 30)); v.Status != "met" || v.Percent != 100 || v.Remaining != 0 {
		t.Errorf("met goal: %+v", v)
	}
	// Past the due date and short of the target is "missed", with no days left.
	if v := Evaluate(g, 599, goalToday.AddDate(0, 0, 5)); v.Status != "missed" || v.DaysLeft != 0 {
		t.Errorf("missed goal: %+v", v)
	}
	// Overshooting caps the percentage at 100 and never reports negative remaining.
	if v := Evaluate(g, 900, goalToday); v.Percent != 100 || v.Remaining != 0 {
		t.Errorf("overshoot: %+v", v)
	}
	// A goal that starts in the future is "upcoming".
	f := Goal{Kind: KindPracticeDays, Target: 3, StartDate: "2026-03-20", DueDate: "2026-03-30"}
	if v := Evaluate(f, 0, goalToday); v.Status != "upcoming" {
		t.Errorf("future goal: %+v", v)
	}
	// On the due date itself there is exactly one day left.
	if v := Evaluate(g, 0, time.Date(2026, 3, 14, 23, 59, 0, 0, time.UTC)); v.DaysLeft != 1 || v.Status != "active" {
		t.Errorf("due today: %+v", v)
	}
}

func TestValidateGoal(t *testing.T) {
	sub := subjUUID
	ok := func(in GoalInput, topics int) {
		t.Helper()
		if f := ValidateGoal(in, goalToday, topics, false); len(f) != 0 {
			t.Errorf("%+v should be valid, got %v", in, f)
		}
	}
	bad := func(field string, in GoalInput, topics int) {
		t.Helper()
		if f := ValidateGoal(in, goalToday, topics, false); f[field] == "" {
			t.Errorf("%+v should fail on %s, got %v", in, field, f)
		}
	}
	ok(GoalInput{Kind: KindTopicsDone, SubjectID: &sub, Target: 5, DueDate: "2026-04-01"}, 8)
	ok(GoalInput{Kind: KindPracticeDays, Target: 14, DueDate: "2026-03-23"}, 0)  // exactly 14 days from 10 to 23 March
	ok(GoalInput{Kind: KindStudyMinutes, Target: 300, DueDate: "2026-03-10"}, 0) // due today is allowed

	bad("kind", GoalInput{Kind: "predict_my_marks", Target: 1, DueDate: "2026-04-01"}, 0)
	bad("subject_id", GoalInput{Kind: KindTopicsDone, Target: 1, DueDate: "2026-04-01"}, 5)
	bad("subject_id", GoalInput{Kind: KindStudyMinutes, SubjectID: &sub, Target: 60, DueDate: "2026-04-01"}, 0)
	bad("target", GoalInput{Kind: KindTopicsDone, SubjectID: &sub, Target: 9, DueDate: "2026-04-01"}, 8) // more than the topics that exist
	bad("target", GoalInput{Kind: KindTopicsDone, SubjectID: &sub, Target: 1, DueDate: "2026-04-01"}, 0) // subject with no topics
	bad("target", GoalInput{Kind: KindPracticeDays, Target: 15, DueDate: "2026-03-23"}, 0)               // 15 days do not fit in 14
	bad("target", GoalInput{Kind: KindStudyMinutes, Target: 0, DueDate: "2026-04-01"}, 0)
	bad("due_date", GoalInput{Kind: KindStudyMinutes, Target: 60, DueDate: "2026-03-09"}, 0) // already past
	bad("due_date", GoalInput{Kind: KindStudyMinutes, Target: 60, DueDate: "next friday"}, 0)
	bad("due_date", GoalInput{Kind: KindStudyMinutes, Target: 60, DueDate: "2027-03-20"}, 0) // longer than a year
	bad("due_date", GoalInput{Kind: KindStudyMinutes, Target: 60, StartDate: "2026-03-20", DueDate: "2026-03-15"}, 0)
	long := make([]rune, MaxTitleRunes+1)
	for i := range long {
		long[i] = 'x'
	}
	bad("title", GoalInput{Kind: KindStudyMinutes, Target: 60, Title: string(long), DueDate: "2026-04-01"}, 0)

	// An update may keep a due date that has already passed (to fix the title or target of a missed goal).
	in := GoalInput{Kind: KindStudyMinutes, Target: 60, StartDate: "2026-02-01", DueDate: "2026-03-01"}
	if f := ValidateGoal(in, goalToday, 0, true); len(f) != 0 {
		t.Errorf("keeping a past due date on update: %v", f)
	}
}
