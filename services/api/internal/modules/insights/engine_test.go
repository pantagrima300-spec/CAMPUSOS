package insights

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func ago(days int) *time.Time { t := now.AddDate(0, 0, -days); return &t }

func skill(subject, name string, attempts, correct int, over func(*SkillRow)) SkillRow {
	r := SkillRow{SubjectID: subject, SubjectName: "Sub " + subject, SubjectColour: "#fff", Name: name, Questions: max(attempts, 3), Attempts: attempts, Correct: correct, LastAt: ago(1)}
	if over != nil {
		over(&r)
	}
	return r
}

func find(r Report, subject, name string) Skill {
	for _, s := range r.Subjects {
		if s.ID == subject {
			for _, k := range s.Skills {
				if k.Name == name {
					return k
				}
			}
		}
	}
	return Skill{}
}

func TestWilsonKnownValues(t *testing.T) {
	lo, hi := Wilson(5, 10)
	if math.Abs(lo-0.2366) > 0.002 || math.Abs(hi-0.7634) > 0.002 {
		t.Fatalf("5/10 interval = %.4f..%.4f", lo, hi)
	}
	if lo, hi := Wilson(0, 0); lo != 0 || hi != 1 {
		t.Fatalf("no data must be the whole range, got %v..%v", lo, hi)
	}
	if lo, hi := Wilson(10, 10); hi != 1 || lo < 0.69 || lo > 0.73 {
		t.Fatalf("10/10 interval = %.3f..%.3f", lo, hi)
	}
}

func TestLevelsNeedEnoughData(t *testing.T) {
	cases := []struct {
		n, c int
		want string
	}{{0, 0, LevelUnknown}, {4, 4, LevelUnknown}, {5, 5, LevelStrong}, {5, 4, LevelStrong}, {5, 3, LevelDeveloping}, {10, 6, LevelDeveloping}, {10, 5, LevelWeak}, {5, 0, LevelWeak}}
	for _, c := range cases {
		if got := levelFor(c.c, c.n); got != c.want {
			t.Errorf("%d/%d = %s, want %s", c.c, c.n, got, c.want)
		}
	}
}

func TestTrendNeedsBothWindows(t *testing.T) {
	mk := func(rn, rc, pn, pc int) SkillRow {
		return SkillRow{RecentAttempts: rn, RecentCorrect: rc, PriorAttempts: pn, PriorCorrect: pc}
	}
	cases := []struct {
		r    SkillRow
		want string
	}{
		{mk(3, 3, 10, 2), TrendUnknown}, // too few recent attempts: no trend from three answers
		{mk(10, 8, 3, 1), TrendUnknown},
		{mk(10, 8, 10, 5), TrendImproving},
		{mk(10, 4, 10, 8), TrendDeclining},
		{mk(10, 6, 10, 6), TrendSteady},
		{mk(10, 6, 10, 5), TrendImproving}, // exactly +10 points counts
	}
	for i, c := range cases {
		if got, _, _ := trendFor(c.r); got != c.want {
			t.Errorf("case %d: got %s want %s", i, got, c.want)
		}
	}
}

func TestReviewDueUsesExpandingIntervals(t *testing.T) {
	r := Analyse(Snapshot{Skills: []SkillRow{
		skill("a", "weak-fresh", 10, 2, func(r *SkillRow) { r.LastAt = ago(1) }),
		skill("a", "weak-old", 10, 2, func(r *SkillRow) { r.LastAt = ago(2) }),
		skill("a", "strong-recent", 10, 9, func(r *SkillRow) { r.LastAt = ago(13) }),
		skill("a", "strong-old", 10, 9, func(r *SkillRow) { r.LastAt = ago(14) }),
	}}, now)
	for name, want := range map[string]bool{"weak-fresh": false, "weak-old": true, "strong-recent": false, "strong-old": true} {
		if got := find(r, "a", name).ReviewDue; got != want {
			t.Errorf("%s review due = %v, want %v", name, got, want)
		}
	}
}

func TestEmptyStudentGetsHonestGuidanceNotNumbers(t *testing.T) {
	r := Analyse(Snapshot{}, now)
	if r.Totals.Accuracy != nil || len(r.Subjects) != 0 {
		t.Fatalf("no data must give no figures: %+v", r.Totals)
	}
	if len(r.Recommendations) != 1 || r.Recommendations[0].Kind != "empty_bank" || r.Recommendations[0].Action.Type != "question_bank" {
		t.Fatalf("want a single add-questions recommendation, got %+v", r.Recommendations)
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "empty") {
		t.Fatalf("notes should explain: %v", r.Notes)
	}
}

func TestFewAttemptsAreNotGraded(t *testing.T) {
	r := Analyse(Snapshot{Skills: []SkillRow{skill("a", "Trees", 3, 0, nil)}}, now)
	k := find(r, "a", "Trees")
	if k.Level != LevelUnknown || k.Accuracy == nil || *k.Accuracy != 0 {
		t.Fatalf("0/3 must show the raw 0%% but no grade: %+v", k)
	}
	hasData := false
	for _, rec := range r.Recommendations {
		if rec.Kind == "weak_skill" {
			t.Fatal("recommended a 'weak' skill from three attempts")
		}
		hasData = hasData || rec.Kind == "needs_data"
	}
	if !hasData {
		t.Fatalf("a skill with too few attempts should get a gentle 'practise to find out' nudge: %+v", r.Recommendations)
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "fewer than 5") {
		t.Fatalf("notes: %v", r.Notes)
	}
}

func TestExamProximityRaisesPriority(t *testing.T) {
	snap := Snapshot{
		Skills: []SkillRow{skill("a", "Graphs", 10, 4, nil), skill("b", "Heaps", 10, 4, nil)},
		Exams:  []ExamRow{{ID: "e", SubjectID: "b", SubjectName: "Sub b", Title: "Midterm", Kind: "midterm", StartsAt: now.AddDate(0, 0, 3)}},
	}
	r := Analyse(snap, now)
	if len(r.Recommendations) < 2 || r.Recommendations[0].Action.SubjectID != "b" {
		t.Fatalf("the subject with an exam in 3 days must come first: %+v", r.Recommendations)
	}
	if !strings.Contains(r.Recommendations[0].Reason, "Midterm is in 3 days") {
		t.Fatalf("reason should cite the exam: %q", r.Recommendations[0].Reason)
	}
	if r.Subjects[1].NextExam == nil || r.Subjects[1].NextExam.DaysLeft != 3 {
		t.Fatalf("next exam: %+v", r.Subjects[1].NextExam)
	}
	// An exam far away must not boost.
	snap.Exams[0].StartsAt = now.AddDate(0, 0, 40)
	r = Analyse(snap, now)
	if r.Recommendations[0].Action.SubjectID != "a" && r.Recommendations[0].Score != r.Recommendations[1].Score {
		t.Fatalf("a distant exam must not outrank: %+v", r.Recommendations[:2])
	}
}

func TestExamGapWithAndWithoutQuestions(t *testing.T) {
	exam := ExamRow{ID: "e", SubjectID: "a", SubjectName: "Sub a", Title: "Quiz", Kind: "quiz", StartsAt: now.AddDate(0, 0, 5)}
	with := Analyse(Snapshot{Skills: []SkillRow{skill("a", "General", 0, 0, func(r *SkillRow) { r.Questions = 4; r.LastAt = nil })}, Exams: []ExamRow{exam}}, now)
	if got := with.Recommendations[0]; got.Kind != "exam_gap" || got.Action.Type != "practice" {
		t.Fatalf("with questions: %+v", got)
	}
	// A subject with no questions has no skill rows at all; it is invisible to analytics, which is stated, not guessed.
	none := Analyse(Snapshot{Exams: []ExamRow{exam}}, now)
	if len(none.Subjects) != 0 {
		t.Fatalf("subjects come only from the question bank: %+v", none.Subjects)
	}
}

func TestRecommendationsAreCappedAndVaried(t *testing.T) {
	var sk []SkillRow
	for _, n := range []string{"u1", "u2", "u3", "u4", "u5"} {
		sk = append(sk, skill("a", n, 10, 1, nil))
	}
	for _, n := range []string{"v1", "v2"} {
		sk = append(sk, skill("b", n, 10, 5, nil))
	}
	r := Analyse(Snapshot{Skills: sk}, now)
	per := map[string]int{}
	for _, rec := range r.Recommendations {
		per[rec.Action.SubjectID]++
	}
	if per["a"] != MaxRecsPerSub || per["b"] == 0 || len(r.Recommendations) > MaxRecs {
		t.Fatalf("one subject must not crowd out the rest: %v", per)
	}
}

func TestAnalyseIsDeterministic(t *testing.T) {
	snap := Snapshot{Skills: []SkillRow{skill("a", "x", 10, 3, nil), skill("a", "y", 10, 3, nil), skill("b", "z", 10, 9, func(r *SkillRow) { r.LastAt = ago(30) })}, FailedVerdicts: map[string]int{"wrong_answer": 2, "time_limit": 2}}
	first := Analyse(snap, now)
	for i := 0; i < 20; i++ {
		if got := Analyse(snap, now); !reflect.DeepEqual(got, first) {
			t.Fatal("same input produced a different report (map order or unstable sort)")
		}
	}
	if first.Coding.TopFailure != "time_limit" { // ties break alphabetically
		t.Fatalf("top failure %q", first.Coding.TopFailure)
	}
}

func TestCodingAndStudySignals(t *testing.T) {
	snap := Snapshot{
		Coding:              []CodingRow{{ProblemID: "p1", Title: "Two sum", Attempts: 4, LastVerdict: "wrong_answer"}, {ProblemID: "p2", Title: "Easy", Attempts: 1, Solved: true}},
		FailedVerdicts:      map[string]int{"wrong_answer": 4},
		AcceptedSubmissions: 1,
		Study:               StudyRow{Done: 1, Skipped: 2, Missed: 3},
	}
	r := Analyse(snap, now)
	if r.Coding.Problems != 2 || r.Coding.Solved != 1 || r.Coding.Submissions != 5 || r.Coding.Accepted != 1 || r.Coding.TopFailure != "wrong_answer" {
		t.Fatalf("coding: %+v", r.Coding)
	}
	if r.Study.Consistency == nil || math.Abs(*r.Study.Consistency-1.0/6) > 1e-9 {
		t.Fatalf("consistency: %+v", r.Study)
	}
	kinds := map[string]bool{}
	for _, rec := range r.Recommendations {
		kinds[rec.Kind] = true
	}
	if !kinds["coding_stuck"] || !kinds["consistency"] {
		t.Fatalf("expected coding and consistency recommendations, got %v", kinds)
	}
	if got := Analyse(Snapshot{Study: StudyRow{Done: 1, Skipped: 1}}, now).Study.Consistency; got != nil {
		t.Fatal("two sessions are too few to call a consistency figure")
	}
}

func TestPastExamPercentages(t *testing.T) {
	mx, got := 50.0, 36.0
	r := Analyse(Snapshot{Exams: []ExamRow{{ID: "e", SubjectID: "a", SubjectName: "Sub a", Title: "Quiz 1", Kind: "quiz", StartsAt: now.AddDate(0, 0, -20), MaxMarks: &mx, MarksObtained: &got}, {ID: "f", SubjectID: "a", SubjectName: "Sub a", Title: "No marks", Kind: "quiz", StartsAt: now.AddDate(0, 0, -5)}}}, now)
	if len(r.PastExams) != 1 || r.PastExams[0].Percent != 72 {
		t.Fatalf("past exams: %+v", r.PastExams)
	}
}

func TestPathOrdersStudyThenWeakThenUnknownThenReview(t *testing.T) {
	snap := Snapshot{
		Skills: []SkillRow{
			skill("a", "strong-stale", 10, 9, func(r *SkillRow) { r.LastAt = ago(20) }),
			skill("a", "dev", 10, 7, nil),
			skill("a", "new", 2, 1, nil),
			skill("a", "weak", 10, 2, nil),
			skill("a", "strong-fresh", 10, 9, nil),
		},
		Topics: []TopicRow{{ID: "t2", SubjectID: "a", Title: "Second", Status: "not_started", EstMinutes: 90, SortOrder: 2}, {ID: "t1", SubjectID: "a", Title: "First", Status: "not_started", EstMinutes: 60, SortOrder: 1}, {ID: "t0", SubjectID: "a", Title: "Doing", Status: "in_progress", EstMinutes: 30, SortOrder: 9}, {ID: "t9", SubjectID: "a", Title: "Done", Status: "done", EstMinutes: 99}},
	}
	rep := Analyse(snap, now)
	p, ok := BuildPath(rep, snap, "a")
	if !ok {
		t.Fatal("subject not found")
	}
	var titles []string
	for _, s := range p.Steps {
		titles = append(titles, s.Title)
	}
	want := []string{"Study: Doing", "Study: First", "Study: Second", "Practise: weak", "Practise: new", "Practise: dev", "Practise: strong-stale"}
	if !reflect.DeepEqual(titles, want) {
		t.Fatalf("path:\n got %v\nwant %v", titles, want)
	}
	if p.TotalMinutes != 30+60+90+20+15+15+10 {
		t.Fatalf("minutes %d", p.TotalMinutes)
	}
	if _, ok := BuildPath(rep, snap, "other-student's-subject"); ok {
		t.Fatal("an unknown subject must not produce a path")
	}
}

func TestPathIsCapped(t *testing.T) {
	var topics []TopicRow
	for i := 0; i < 30; i++ {
		topics = append(topics, TopicRow{ID: string(rune('a' + i)), SubjectID: "a", Title: "T", Status: "not_started", EstMinutes: 15, SortOrder: i})
	}
	snap := Snapshot{Skills: []SkillRow{skill("a", "x", 10, 9, nil)}, Topics: topics}
	p, _ := BuildPath(Analyse(snap, now), snap, "a")
	if len(p.Steps) != MaxPathSteps {
		t.Fatalf("steps %d", len(p.Steps))
	}
}
