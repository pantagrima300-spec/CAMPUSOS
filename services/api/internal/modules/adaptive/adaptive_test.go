package adaptive

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func b(v bool) *bool { return &v }
func i(v int) *int   { return &v }
func ago(d int) *time.Time {
	t := now.AddDate(0, 0, -d)
	return &t
}

func find(r Result, id string) *Recommendation {
	for k := range r.Items {
		if r.Items[k].QuestionID == id {
			return &r.Items[k]
		}
	}
	return nil
}

func codes(r *Recommendation) string {
	var c []string
	for _, x := range r.Reasons {
		c = append(c, x.Code)
	}
	return strings.Join(c, ",")
}

func TestRankOrdersByReason(t *testing.T) {
	s := Snapshot{Questions: []Question{
		{ID: "a-wrong", Attempts: 1, Correct: 0, LastCorrect: b(false), LastAt: ago(2)},
		{ID: "b-unseen"},
		{ID: "c-fresh-right", Attempts: 1, Correct: 1, LastCorrect: b(true), LastAt: ago(0)},
		{ID: "d-due", Attempts: 1, Correct: 1, LastCorrect: b(true), LastAt: ago(10), LastConf: i(3)},
	}}
	r := Rank(s, now, 10)
	if find(r, "c-fresh-right") != nil {
		t.Fatal("a question answered right today is not recommended")
	}
	if len(r.Items) != 3 || r.Items[0].QuestionID != "a-wrong" {
		t.Fatalf("order: %+v", r.Items)
	}
	// the due question (15) ranks below an unseen one (20)
	if r.Items[1].QuestionID != "b-unseen" || r.Items[2].QuestionID != "d-due" {
		t.Fatalf("order: %v %v", r.Items[1].QuestionID, r.Items[2].QuestionID)
	}
	if r.Considered != 4 || r.Statement == "" {
		t.Fatalf("meta: %+v", r)
	}
}

func TestConfidenceChangesTheScore(t *testing.T) {
	base := Question{Attempts: 1, LastCorrect: b(false), LastAt: ago(1)}
	sure, unsure := base, base
	sure.ID, sure.LastConf = "sure", i(3)
	unsure.ID, unsure.LastConf = "unsure", i(1)
	r := Rank(Snapshot{Questions: []Question{unsure, sure}}, now, 5)
	if r.Items[0].QuestionID != "sure" || r.Items[0].Score != PtsWrongLast+PtsConfidentWrong || r.Items[1].Score != PtsWrongLast {
		t.Fatalf("confident-wrong should rank first: %+v", r.Items)
	}
	// a correct answer given as a guess is flagged even though it was right
	g := Question{ID: "g", Attempts: 1, Correct: 1, LastCorrect: b(true), LastAt: ago(2), LastConf: i(1)}
	rg := Rank(Snapshot{Questions: []Question{g}}, now, 5)
	if len(rg.Items) != 1 || codes(&rg.Items[0]) != "lucky_right,due" || rg.Items[0].Score != PtsLuckyRight+PtsDue {
		t.Fatalf("lucky right: %+v", rg.Items)
	}
	// ... but not on the same day it was answered
	g.LastAt = ago(0)
	if len(Rank(Snapshot{Questions: []Question{g}}, now, 5).Items) != 0 {
		t.Fatal("answered today and not due: nothing to suggest")
	}
}

func TestReviewIntervalDependsOnConfidence(t *testing.T) {
	q := func(id string, conf *int) Question {
		return Question{ID: id, Attempts: 1, Correct: 1, LastCorrect: b(true), LastAt: ago(3), LastConf: conf}
	}
	r := Rank(Snapshot{Questions: []Question{q("guess", i(1)), q("sure", i(3)), q("mid", i(2))}}, now, 10)
	if find(r, "guess") == nil || find(r, "mid") == nil {
		t.Fatalf("3 days is past the 1- and 2-day first intervals: %+v", r.Items)
	}
	if find(r, "sure") != nil {
		t.Fatal("a very sure first answer is not due for 4 days")
	}
}

func graph() map[string]Node {
	return map[string]Node{
		"arrays":   {ID: "arrays", Title: "Arrays", Prereqs: []string{"pointers"}},
		"pointers": {ID: "pointers", Title: "Pointers"},
	}
}

func TestPrerequisiteGapPromotesTheFoundation(t *testing.T) {
	wrong := func(id string, node string) Question {
		return Question{ID: id, Nodes: []string{node}, Attempts: 1, Correct: 0, LastCorrect: b(false), LastAt: ago(1)}
	}
	s := Snapshot{Nodes: graph(), Questions: []Question{
		wrong("p1", "pointers"), wrong("p2", "pointers"), wrong("p3", "pointers"),
		{ID: "a1", Nodes: []string{"arrays"}}, // unseen, but its prerequisite is weak
	}}
	r := Rank(s, now, 10)
	if find(r, "a1") != nil {
		t.Fatalf("a question whose prerequisite is weak is held back: %+v", find(r, "a1"))
	}
	p := find(r, "p1")
	if p == nil || !strings.Contains(codes(p), "weak_topic") || !strings.Contains(codes(p), "prereq_for") {
		t.Fatalf("pointer question: %+v", p)
	}
	for _, x := range p.Reasons {
		if x.Code == "weak_topic" && x.Text != "Your answers in Pointers are 0 of 3 right." {
			t.Fatalf("reason text: %q", x.Text)
		}
	}
	// Too little evidence: two answers do not make a topic weak, so nothing is held back.
	s.Questions = []Question{wrong("p1", "pointers"), wrong("p2", "pointers"), {ID: "a1", Nodes: []string{"arrays"}}}
	if find(Rank(s, now, 10), "a1") == nil {
		t.Fatal("two answers are not enough evidence to hold back a question")
	}
}

func TestScoreIsTheSumOfItsReasonsAndOrderIsStable(t *testing.T) {
	s := Snapshot{Nodes: graph()}
	for k := 0; k < 6; k++ {
		s.Questions = append(s.Questions, Question{ID: string(rune('a' + k)), Nodes: []string{"pointers"}, Difficulty: 2})
	}
	r1, r2 := Rank(s, now, 10), Rank(s, now, 10)
	for k, it := range r1.Items {
		sum := 0
		for _, x := range it.Reasons {
			sum += x.Points
			if x.Text == "" || x.Code == "" {
				t.Fatalf("empty reason: %+v", x)
			}
		}
		if sum != it.Score {
			t.Fatalf("score %d != reasons %d", it.Score, sum)
		}
		if it.QuestionID != r2.Items[k].QuestionID {
			t.Fatal("ranking is not deterministic")
		}
	}
	if got := Rank(s, now, 2); len(got.Items) != 2 {
		t.Fatalf("limit: %d", len(got.Items))
	}
}

func TestNoOverclaiming(t *testing.T) {
	r := Rank(Snapshot{Questions: []Question{{ID: "x"}}}, now, 5)
	all := strings.ToLower(r.Statement)
	for _, it := range r.Items {
		for _, x := range it.Reasons {
			all += " " + strings.ToLower(x.Text)
		}
	}
	for _, bad := range []string{"mastered", "mastery", "you know this", "will appear", "likely to appear", "predict"} {
		if strings.Contains(all, bad) {
			t.Fatalf("overclaiming wording %q in %q", bad, all)
		}
	}
	if empty := Rank(Snapshot{}, now, 5); empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("empty result must be an empty list, got %#v", empty.Items)
	}
}

func TestDifficultyFit(t *testing.T) {
	s := Snapshot{Nodes: graph(), Questions: []Question{
		{ID: "h1", Nodes: []string{"pointers"}, Attempts: 4, Correct: 1, LastCorrect: b(true), LastAt: ago(30), LastConf: i(3), Difficulty: 1},
		{ID: "hard", Nodes: []string{"pointers"}, Difficulty: 3},
		{ID: "easy", Nodes: []string{"pointers"}, Difficulty: 1},
	}}
	r := Rank(s, now, 10)
	hard, easy := find(r, "hard"), find(r, "easy")
	if hard == nil || easy == nil || !strings.Contains(codes(hard), "too_hard") || !strings.Contains(codes(easy), "difficulty_fit") || easy.Score <= hard.Score {
		t.Fatalf("difficulty: hard=%+v easy=%+v", hard, easy)
	}
}
