package learning

import (
	"testing"
	"time"
)

var now = time.Date(2026, 3, 18, 15, 0, 0, 0, time.UTC) // a Wednesday; its Monday is 2026-03-16

func ip(v int) *int { return &v }

func TestSubjectProgressAndWithholding(t *testing.T) {
	p := Build(Inputs{Now: now, Subjects: []SubjectRow{
		{ID: "a", Name: "Maths", Done: 1, InProgress: 1, NotStarted: 2, Attempts: 20, Correct: 15},
		{ID: "b", Name: "Empty"},
		{ID: "c", Name: "Few", Done: 0, InProgress: 0, NotStarted: 1, Attempts: 9, Correct: 9},
	}})
	a, b, c := p.Subjects[0], p.Subjects[1], p.Subjects[2]
	if *a.PlannerDonePct != 25 || a.TopicsTotal != 4 || *a.AccuracyPct != 75 {
		t.Fatalf("%+v", a)
	}
	// Wilson 95% for 15/20 is about 53%..89%.
	if *a.AccuracyLow != 53 || *a.AccuracyHigh != 89 {
		t.Fatalf("interval %d..%d", *a.AccuracyLow, *a.AccuracyHigh)
	}
	if b.PlannerDonePct != nil || b.AccuracyPct != nil || b.AccuracyReason == "" {
		t.Fatalf("a subject with no data must report nothing: %+v", b)
	}
	if c.AccuracyPct != nil || c.AccuracyReason == "" {
		t.Fatalf("nine perfect answers must not be shown as 100%%: %+v", c)
	}
}

func TestConsistencyWeeks(t *testing.T) {
	p := Build(Inputs{Now: now, Answers: map[string]int{
		"2026-03-16": 4, "2026-03-17": 2, // this week
		"2026-03-09": 5, // last week (Monday)
		"2026-01-01": 9, // before the 8-week range: ignored
		"2026-03-19": 7, // in the future: ignored
	}})
	c := p.Consistency
	if len(c.Weeks) != 8 || c.Weeks[7].Start != "2026-03-16" || c.Weeks[0].Start != "2026-01-26" {
		t.Fatalf("weeks: %+v", c.Weeks)
	}
	if c.Weeks[7].ActiveDays != 2 || c.Weeks[7].Answers != 6 || c.Weeks[6].ActiveDays != 1 || c.Weeks[6].Answers != 5 {
		t.Fatalf("buckets: %+v", c.Weeks)
	}
	if c.ActiveDays != 3 || !c.Sufficient {
		t.Fatalf("%+v", c)
	}
	// Active on 9, 16, 17 March: the gap between the 9th and 16th is 6 whole days.
	if c.LongestGap == nil || *c.LongestGap != 6 {
		t.Fatalf("gap: %v", c.LongestGap)
	}
}

func TestConsistencyWithheldWhenSparse(t *testing.T) {
	p := Build(Inputs{Now: now, Answers: map[string]int{"2026-03-16": 3}})
	if p.Consistency.Sufficient || p.Consistency.LongestGap != nil || p.Consistency.WithheldNote == "" {
		t.Fatalf("%+v", p.Consistency)
	}
	empty := Build(Inputs{Now: now})
	if empty.Consistency.ActiveDays != 0 || len(empty.Consistency.Weeks) != 8 {
		t.Fatalf("an empty profile still has its 8 real, zero weeks: %+v", empty.Consistency)
	}
}

func TestWorkloadAndCompletion(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse("2006-01-02", s); return x }
	var ss []SessionRow
	for i := 0; i < 3; i++ {
		ss = append(ss, SessionRow{d("2026-03-16"), "done", 60})
	}
	ss = append(ss, SessionRow{d("2026-03-17"), "skipped", 30}, SessionRow{d("2026-03-10"), "done", 45},
		SessionRow{d("2026-03-20"), "planned", 90}, SessionRow{d("2025-12-01"), "done", 600})
	p := Build(Inputs{Now: now, Sessions: ss})
	w := p.Workload
	if w.Weeks[7].Done != 180 || w.Weeks[7].Skipped != 30 || w.Weeks[7].Planned != 90 || w.Weeks[6].Done != 45 {
		t.Fatalf("%+v", w.Weeks)
	}
	if w.FinishedCount != 5 || w.CompletionPct == nil || *w.CompletionPct != 80 { // 4 done of 5 finished
		t.Fatalf("completion: %+v", w)
	}
	few := Build(Inputs{Now: now, Sessions: ss[:2]})
	if few.Workload.CompletionPct != nil || few.Workload.WithheldNote == "" {
		t.Fatalf("a rate from 2 sessions must be withheld: %+v", few.Workload)
	}
}

func TestRevisionAndPassThrough(t *testing.T) {
	p := Build(Inputs{Now: now, Stale: 2,
		Mastery:  []Mastery{{Title: "a", DueNow: 3}, {Title: "b"}, {Title: "c", DueNow: 1, Estimate: ip(40)}},
		Mistakes: Mistakes{WrongAnswers: 4}})
	if p.Revision.TopicsWithDueQuestions != 2 || p.Revision.StaleInProgressTopics != 2 || p.Mistakes.WrongAnswers != 4 {
		t.Fatalf("%+v", p.Revision)
	}
	if p.Mistakes.Categories == nil || p.Mistakes.Repeated == nil || len(p.Metrics) == 0 || p.Statement == "" {
		t.Fatal("lists must be empty arrays, not null, and metric definitions must ship")
	}
	for _, m := range p.Metrics {
		if m.Definition == "" || m.Source == "" || m.MinEvidence == "" {
			t.Fatalf("metric without a definition, source or minimum: %+v", m)
		}
	}
}

func TestSharedValuesNeverIncludeUnsharedMetrics(t *testing.T) {
	p := Build(Inputs{Now: now, Answers: map[string]int{"2026-03-16": 2, "2026-03-17": 1}, Mastery: []Mastery{{Title: "secret topic", Estimate: ip(10)}}, Mistakes: Mistakes{WrongAnswers: 9}})
	if v := sharedValues(p, nil); len(v) != 0 {
		t.Fatalf("nothing enabled but got %v", v)
	}
	v := sharedValues(p, []string{"weekly_active_days"})
	if len(v) != 1 || v["weekly_active_days"] != 2 {
		t.Fatalf("%v", v)
	}
	if _, ok := sharedValues(p, []string{"mastery", "mistakes"})["mastery"]; ok {
		t.Fatal("an unknown key must never be emitted")
	}
}
