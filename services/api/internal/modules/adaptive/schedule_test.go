package adaptive

import (
	"math"
	"strings"
	"testing"
	"time"
)

func ans(correct bool, conf *int, daysAgo int) Answer {
	return Answer{Correct: correct, Conf: conf, At: now.AddDate(0, 0, -daysAgo)}
}

func TestScheduleIntervalsGrowAndReset(t *testing.T) {
	if _, ok := Schedule(nil); ok {
		t.Fatal("no history, no schedule")
	}
	// first correct answers: 1, 2 or 4 days by confidence
	for conf, want := range map[int]int{1: 1, 2: 2, 3: 4} {
		c := conf
		r, _ := Schedule([]Answer{ans(true, &c, 0)})
		if r.IntervalDays != want || r.Reps != 1 {
			t.Fatalf("conf %d: %+v", conf, r)
		}
	}
	// a run of right answers: second is 6 days, later ones scale by the ease factor
	h := []Answer{ans(true, nil, 20), ans(true, nil, 18), ans(true, nil, 12)}
	r, _ := Schedule(h)
	if r.Reps != 3 || r.IntervalDays <= 6 || r.Ease < startEase {
		t.Fatalf("growth: %+v", r)
	}
	if !r.Due.Equal(h[2].At.AddDate(0, 0, r.IntervalDays)) {
		t.Fatalf("due = last answer + interval: %v", r.Due)
	}
	// a miss resets the run and lowers the ease, never below the floor
	m, _ := Schedule(append(h, ans(false, nil, 1)))
	if m.Reps != 0 || m.IntervalDays != 1 || m.Ease >= r.Ease {
		t.Fatalf("miss: %+v vs %+v", m, r)
	}
	many := make([]Answer, 30)
	for k := range many {
		many[k] = ans(false, nil, 30-k)
	}
	if f, _ := Schedule(many); f.Ease != minEase {
		t.Fatalf("ease floor: %v", f.Ease)
	}
}

func TestScheduleIsDeterministic(t *testing.T) {
	h := []Answer{ans(true, nil, 9), ans(false, nil, 7), ans(true, nil, 5), ans(true, nil, 3)}
	a, _ := Schedule(h)
	b, _ := Schedule(h)
	if a != b {
		t.Fatal("same history must give the same schedule")
	}
}

func TestRankUsesTheWholeHistory(t *testing.T) {
	three := []Answer{ans(true, nil, 12), ans(true, nil, 10), ans(true, nil, 4)}
	last := now.AddDate(0, 0, -4)
	q := Question{ID: "x", Attempts: 3, Correct: 3, LastCorrect: b(true), LastAt: &last, History: three}
	rv, _ := Schedule(three)
	if rv.IntervalDays <= 4 {
		t.Fatalf("expected a long interval, got %d", rv.IntervalDays)
	}
	r := Rank(Snapshot{Questions: []Question{q}}, now, 5)
	if len(r.Items) != 0 || r.DueForReview != 0 {
		t.Fatalf("a question on a long interval is not due: %+v", r)
	}
	// the same last answer with a single, early history is due
	q.History = []Answer{ans(true, nil, 4)}
	r = Rank(Snapshot{Questions: []Question{q}}, now, 5)
	if len(r.Items) != 1 || r.DueForReview != 1 || !strings.Contains(codes(&r.Items[0]), "due") {
		t.Fatalf("expected due: %+v", r)
	}
}

func TestEstimatesAreCautious(t *testing.T) {
	nodes := map[string]Node{"n": {ID: "n", Title: "Pointers"}, "m": {ID: "m", Title: "Arrays"}}
	hist := func(k int, right bool, conf *int) []Answer {
		h := make([]Answer, k)
		for i := range h {
			h[i] = ans(right, conf, 1)
		}
		return h
	}
	s := Snapshot{Nodes: nodes, Questions: []Question{
		{ID: "1", Nodes: []string{"n"}, History: hist(5, false, i(3))},
		{ID: "2", Nodes: []string{"m"}, History: hist(2, true, i(1))},
	}}
	e := Estimates(s, now)
	if len(e) != 2 || e[0].Title != "Pointers" || !e[0].Enough || e[1].Enough || e[1].Estimate != nil {
		t.Fatalf("order/enough: %+v", e)
	}
	if e[0].ConfidentErrors != 5 || e[1].GuessedRight != 2 || e[1].Attempts != 2 {
		t.Fatalf("counters: %+v", e)
	}
	if *e[0].Low > *e[0].Estimate || *e[0].Estimate > *e[0].High || *e[0].High-*e[0].Low < 20 {
		t.Fatalf("5 answers leave a wide interval: %d-%d-%d", *e[0].Low, *e[0].Estimate, *e[0].High)
	}
	// more of the same evidence narrows the interval
	big := Snapshot{Nodes: nodes, Questions: []Question{{ID: "1", Nodes: []string{"n"}, History: hist(60, false, nil)}}}
	w := Estimates(big, now)[0]
	if *w.High-*w.Low >= *e[0].High-*e[0].Low {
		t.Fatalf("interval should narrow: %v", w)
	}
}

func TestEstimatesDiscountOldAnswers(t *testing.T) {
	nodes := map[string]Node{"n": {ID: "n", Title: "T"}}
	old := make([]Answer, 6)
	recent := make([]Answer, 6)
	for k := range old {
		old[k] = ans(false, nil, 180)
		recent[k] = ans(true, nil, 1)
	}
	e := Estimates(Snapshot{Nodes: nodes, Questions: []Question{{ID: "q", Nodes: []string{"n"}, History: append(old, recent...)}}}, now)[0]
	if e.Attempts != 12 || e.EffectiveN >= 12 || *e.Estimate <= 60 {
		t.Fatalf("recent right answers should outweigh 6-month-old misses: %+v", e)
	}
	w := math.Pow(0.5, 180.0/HalfLifeDays)
	if w > 0.02 {
		t.Fatalf("half-life sanity: %v", w)
	}
	_ = time.Now
}

func TestEstimateWording(t *testing.T) {
	for _, bad := range []string{"mastery", "mastered", "predict", "will appear"} {
		if strings.Contains(strings.ToLower(EstimateStatement), bad) {
			t.Fatalf("overclaiming %q", bad)
		}
	}
}
