package diagnosis

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

func pf(v float64) *float64 { return &v }
func pi(v int) *int         { return &v }

func num3(resp, ans, tol float64) Facts {
	return Facts{Kind: "numerical", NumericResponse: pf(resp), NumericAnswer: pf(ans), Tolerance: pf(tol)}
}

func TestCorrectAnswerHasNoDiagnosis(t *testing.T) {
	if Diagnose(Facts{Kind: "mcq", Correct: true, Confidence: pi(3), PriorRight: 3}) != nil {
		t.Fatal("a correct attempt was diagnosed")
	}
}

func TestCalculationRules(t *testing.T) {
	cases := []struct {
		name  string
		f     Facts
		fires bool
		str   Strength
	}{
		{"sign flip", num3(-12.5, 12.5, 0.01), true, Medium},
		{"times ten", num3(125, 12.5, 0.01), true, Medium},
		{"divided by 100", num3(0.125, 12.5, 0.01), true, Medium},
		{"near miss within 5x tolerance", num3(12.53, 12.5, 0.01), true, Medium},
		{"near miss only by percent", num3(12.9, 12.5, 0.01), true, Weak},
		{"far away", num3(40, 12.5, 0.01), false, 0},
		{"zero response", num3(0, 12.5, 0.01), false, 0},
		{"zero answer cannot use ratios", num3(5, 0, 0.01), false, 0},
	}
	for _, c := range cases {
		h := calculation(c.f)
		if (h != nil) != c.fires {
			t.Errorf("%s: fired=%v want %v", c.name, h != nil, c.fires)
			continue
		}
		if h != nil && h.Strength != c.str {
			t.Errorf("%s: strength %v want %v", c.name, h.Strength, c.str)
		}
	}
	// Only numerical questions can be calculation errors.
	f := num3(-12.5, 12.5, 0.01)
	f.Kind = "mcq"
	if calculation(f) != nil {
		t.Error("calculation rule fired on a non-numerical question")
	}
}

func TestPrerequisiteNeedsEnoughEvidence(t *testing.T) {
	if prerequisite(Facts{WeakPrereqs: []Prereq{{Title: "Arrays", Attempts: 2, Correct: 0}}}) != nil {
		t.Error("two attempts are not enough")
	}
	if prerequisite(Facts{WeakPrereqs: []Prereq{{Title: "Arrays", Attempts: 4, Correct: 3}}}) != nil {
		t.Error("a strong prerequisite flagged")
	}
	h := prerequisite(Facts{WeakPrereqs: []Prereq{{Title: "Arrays", Attempts: 4, Correct: 1}}})
	if h == nil || h.Strength != Medium || len(h.Evidence) != 1 {
		t.Fatalf("%+v", h)
	}
}

func TestConceptualRules(t *testing.T) {
	if h := conceptual(Facts{Kind: "mcq", Confidence: pi(3)}); h == nil || h.Strength != Medium {
		t.Errorf("confident wrong: %+v", h)
	}
	if conceptual(Facts{Kind: "mcq", Confidence: pi(1)}) != nil {
		t.Error("an unsure wrong answer is not evidence of a misconception")
	}
	if h := conceptual(Facts{Kind: "short", PriorWrong: 2}); h == nil || h.Strength != Medium {
		t.Errorf("repeated: %+v", h)
	}
	if conceptual(Facts{Kind: "short", PriorWrong: 2, PriorRight: 1}) != nil {
		t.Error("repeated misses with an earlier success should not count")
	}
	if h := conceptual(Facts{Kind: "short", TopicAttempts: 5, TopicCorrect: 1}); h == nil || h.Strength != Weak {
		t.Errorf("weak topic: %+v", h)
	}
	if conceptual(Facts{Kind: "short", TopicAttempts: 3, TopicCorrect: 0}) != nil {
		t.Error("three topic attempts are not enough")
	}
	if h := conceptual(Facts{Kind: "numerical", Confidence: pi(3)}); h == nil || h.Strength != Weak {
		t.Errorf("confident numerical: %+v", h)
	}
}

func TestSlipRules(t *testing.T) {
	when := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if h := slip(Facts{PriorRight: 1, LastPriorRight: &when}); h == nil || h.Strength != Medium {
		t.Errorf("right last time: %+v", h)
	}
	if h := slip(Facts{PriorRight: 2, LastPriorRight: &when, LastPriorWrong: true}); h == nil || h.Strength != Weak {
		t.Errorf("right earlier but wrong last time: %+v", h)
	}
	if slip(Facts{Seconds: pi(2), MedianSeconds: nil}) != nil {
		t.Error("speed signal used without a personal median")
	}
	if h := slip(Facts{Seconds: pi(5), MedianSeconds: pi(40)}); h == nil {
		t.Error("rushed answer missed")
	}
	if slip(Facts{Seconds: pi(30), MedianSeconds: pi(40)}) != nil {
		t.Error("normal speed flagged")
	}
}

func TestRankingAndUnclear(t *testing.T) {
	// Sign flip (medium) beats a weak topic signal.
	f := num3(-5, 5, 0.01)
	f.TopicAttempts, f.TopicCorrect = 5, 1
	d := Diagnose(f)
	if d.Primary != CatCalculation || d.Label != "likely" || len(d.Hypotheses) != 2 {
		t.Fatalf("%+v", d)
	}
	// Equal strength: fixed order, calculation before prerequisite before conceptual.
	g := num3(-5, 5, 0.01)
	g.WeakPrereqs = []Prereq{{Title: "x", Attempts: 4, Correct: 0}}
	g.Kind = "numerical"
	if d := Diagnose(g); d.Primary != CatCalculation || d.Hypotheses[1].Category != CatPrereq {
		t.Fatalf("tie-break: %+v", d)
	}
	u := Diagnose(Facts{Kind: "mcq", Confidence: pi(2)})
	if u.Primary != CatUnclear || u.Label != "unclear" || len(u.Hypotheses) != 0 || u.Explanation == "" {
		t.Fatalf("unclear: %+v", u)
	}
}

func TestBuildPatternsMinimumObservations(t *testing.T) {
	mk := func(q string, f Facts) Item { return Item{QuestionID: q, Prompt: q, Facts: f} }
	two := BuildPatterns([]Item{mk("a", num3(-1, 1, 0.01)), mk("b", num3(-2, 2, 0.01))})
	if len(two.Categories) != 0 || len(two.Repeated) != 0 {
		t.Fatalf("two observations reported as a pattern: %+v", two)
	}
	if two.Note == "" {
		t.Fatal("no note")
	}
	var items []Item
	for i := 0; i < 3; i++ {
		items = append(items, mk("same", num3(-1, 1, 0.01)))
	}
	items = append(items, mk("u1", Facts{Kind: "mcq"}))
	rep := BuildPatterns(items)
	if len(rep.Categories) != 2 || rep.Categories[0].Category != CatCalculation || rep.Categories[0].Count != 3 {
		t.Fatalf("%+v", rep)
	}
	if rep.Categories[1].Category != CatUnclear || rep.Categories[1].Count != 1 {
		t.Fatalf("unclear share must stay visible: %+v", rep.Categories)
	}
	if len(rep.Repeated) != 1 || rep.Repeated[0].Misses != 3 {
		t.Fatalf("repeated: %+v", rep.Repeated)
	}
}

// TestInjectedCauses checks only that the rules recover causes that were injected following the rules'
// own definitions, and how often they fire on random wrong answers. It cannot say whether the rules match
// real students' reasons: that needs the feedback the API collects.
func TestInjectedCauses(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	const n = 2000
	hit := map[string]int{}
	for i := 0; i < n; i++ {
		ans := 1 + rng.Float64()*99
		switch rng.Intn(3) {
		case 0:
			if Diagnose(num3(-ans, ans, 0.01)).Primary == CatCalculation {
				hit["sign"]++
			}
		case 1:
			if Diagnose(num3(ans*10, ans, 0.01)).Primary == CatCalculation {
				hit["x10"]++
			}
		case 2:
			f := Facts{Kind: "short", WeakPrereqs: []Prereq{{Title: "p", Attempts: 3 + rng.Intn(5), Correct: 0}}}
			if Diagnose(f).Primary == CatPrereq {
				hit["prereq"]++
			}
		}
	}
	total := hit["sign"] + hit["x10"] + hit["prereq"]
	if total < n-5 {
		t.Fatalf("injected causes missed: %v of %d", hit, n)
	}
	// Random wrong numerical answers (log-uniform over 4 orders of magnitude, no history) should seldom trigger a calculation hypothesis.
	fired := 0
	for i := 0; i < n; i++ {
		ans := 1 + rng.Float64()*99
		resp := ans * pow10(rng.Float64()*4-2)
		if h := calculation(num3(resp, ans, 0.01)); h != nil {
			fired++
		}
	}
	t.Logf("calculation rule fired on %d of %d random wrong numerical answers (%.1f%%)", fired, n, 100*float64(fired)/n)
	if float64(fired)/n > 0.15 {
		t.Fatalf("too many false alarms: %d/%d", fired, n)
	}
}

func pow10(x float64) float64 { return math.Pow(10, x) }

func TestFollowupReport(t *testing.T) {
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	var items []Item
	next := map[string]bool{}
	mk := func(id string, age time.Duration, f Facts, right *bool) {
		items = append(items, Item{AttemptID: id, At: now.Add(-age), Facts: f})
		if right != nil {
			next[id] = *right
		}
	}
	yes, no := true, false
	week := 7 * 24 * time.Hour
	for i := 0; i < 8; i++ {
		mk("c"+string(rune('a'+i)), 2*week, num3(-1, 1, 0.01), &yes)
	}
	mk("cx", 2*week, num3(-1, 1, 0.01), &no)
	mk("u1", 2*week, Facts{Kind: "mcq"}, &no)
	mk("never", 2*week, Facts{Kind: "mcq"}, nil)
	mk("recent", 2*24*time.Hour, Facts{Kind: "mcq"}, &yes)
	r := BuildFollowup(items, next, now)
	if r.Eligible != 11 || r.FollowedUp != 10 || r.RightNext != 8 || !r.Reported {
		t.Fatalf("%+v", r)
	}
	if len(r.ByCause) != 1 || r.ByCause[0].Category != CatCalculation || r.ByCause[0].FollowedUp != 9 {
		t.Fatalf("by cause (unclear has only 1 follow-up and must be hidden): %+v", r.ByCause)
	}
	few := BuildFollowup(items[:5], next, now)
	if few.Reported || len(few.ByCause) != 0 || few.Note == "" {
		t.Fatalf("too little data was reported: %+v", few)
	}
}
