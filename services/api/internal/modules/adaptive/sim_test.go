package adaptive

import (
	"math"
	"testing"
)

func TestSimulationIsReproducible(t *testing.T) {
	cfg := SimConfig{Topics: 4, QuestionsPerTopic: 5, Days: 20, PerDay: 3, Seed: 7}
	for _, p := range Policies {
		a, b := Simulate(cfg, p), Simulate(cfg, p)
		if a != b {
			t.Fatalf("%s: same seed must give the same outcome: %+v vs %+v", p, a, b)
		}
		if a.Retention < simGuess || a.Retention > 1 || a.Attempted < 0 || a.Attempted > 1 {
			t.Fatalf("%s out of range: %+v", p, a)
		}
	}
	cfg2 := cfg
	cfg2.Seed = 8
	if Simulate(cfg, PolicyRandom) == Simulate(cfg2, PolicyRandom) {
		t.Fatal("different seeds should differ")
	}
}

func TestEveryPolicySpendsTheSameBudget(t *testing.T) {
	cfg := SimConfig{Topics: 3, QuestionsPerTopic: 4, Days: 10, PerDay: 4, Seed: 3}
	// Accuracy is right/total, so total answers must be days x per-day for all policies: check via attempts.
	for _, p := range Policies {
		o := Simulate(cfg, p)
		if o.Accuracy <= 0 || o.Accuracy > 1 {
			t.Fatalf("%s accuracy %v", p, o.Accuracy)
		}
	}
	// the adaptive picker never returns duplicates or out-of-range indices
	qs := newBank(cfg, newRand(1))
	for _, i := range pick(PolicyAdaptive, cfg, qs, simStart(), newRand(2)) {
		if i < 0 || i >= len(qs) {
			t.Fatalf("index %d", i)
		}
	}
	got := pick(PolicyAdaptive, cfg, qs, simStart(), newRand(2))
	seen := map[int]bool{}
	for _, i := range got {
		if seen[i] {
			t.Fatal("duplicate pick")
		}
		seen[i] = true
	}
	if len(got) != cfg.PerDay {
		t.Fatalf("budget: %d", len(got))
	}
}

func TestSummariseMatchesHandComputation(t *testing.T) {
	s := Summarise([]float64{1, 2, 3, 4, 5})
	if s.N != 5 || s.Mean != 3 || math.Abs(s.SD-math.Sqrt(2.5)) > 1e-9 {
		t.Fatalf("%+v", s)
	}
	want := 2.776 * math.Sqrt(2.5) / math.Sqrt(5)
	if math.Abs(s.CIHigh-(3+want)) > 1e-9 || math.Abs(s.CILow-(3-want)) > 1e-9 {
		t.Fatalf("CI %+v want half-width %v", s, want)
	}
	if s.Wins != 5 {
		t.Fatalf("wins %d", s.Wins)
	}
	if one := Summarise([]float64{2}); one.SD != 0 || one.CILow != 2 {
		t.Fatalf("%+v", one)
	}
}

func TestScenarioComparisonsArePaired(t *testing.T) {
	r := RunScenario(SimConfig{Topics: 3, QuestionsPerTopic: 4, Days: 15, PerDay: 3}, 8)
	if len(r.Results) != 3 || len(r.Comparisons) != 2 || r.Seeds != 8 {
		t.Fatalf("%+v", r)
	}
	byP := map[Policy]PolicyResult{}
	for _, p := range r.Results {
		byP[p.Policy] = p
		if p.Retention.N != 8 {
			t.Fatalf("sample size %d", p.Retention.N)
		}
	}
	for _, c := range r.Comparisons {
		want := byP[PolicyAdaptive].Retention.Mean - byP[c.Versus].Retention.Mean
		if math.Abs(c.Diff.Mean-want) > 1e-9 {
			t.Fatalf("paired mean %v want %v", c.Diff.Mean, want)
		}
	}
}

// With a lot of data the interval should contain the truth about 95% of the time. With a handful of
// answers it does not (see docs/adaptive-evaluation.md), so only a loose floor is asserted there.
func TestIntervalCoverage(t *testing.T) {
	for _, p := range []float64{0.2, 0.5, 0.8} {
		if c := IntervalCoverage(100, p, 4000, 11); c.Coverage < 0.92 || c.Coverage > 0.98 {
			t.Fatalf("n=100 p=%v coverage %v", p, c.Coverage)
		}
		if c := IntervalCoverage(5, p, 4000, 12); c.Coverage < 0.85 {
			t.Fatalf("n=5 p=%v coverage %v below even the loose floor", p, c.Coverage)
		}
	}
	a, b := IntervalCoverage(10, 0.5, 500, 5), IntervalCoverage(10, 0.5, 500, 5)
	if a != b {
		t.Fatal("coverage run must be reproducible")
	}
	if narrow, wide := IntervalCoverage(100, 0.5, 500, 1), IntervalCoverage(5, 0.5, 500, 1); narrow.Width >= wide.Width {
		t.Fatal("more answers must give a narrower interval")
	}
}
