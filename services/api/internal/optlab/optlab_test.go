package optlab

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

func tiny() *Problem {
	return &Problem{
		Days:     []planner.Day{{Date: "2026-03-02", Windows: []planner.Interval{{Start: 540, End: 660}}}, {Date: "2026-03-03", Windows: []planner.Interval{{Start: 540, End: 660}}}},
		Tasks:    []Task{{ID: "A", Subject: "X", Minutes: 50, Priority: 1, DueDay: 0}, {ID: "B", Subject: "Y", Minutes: 50, Priority: 1, DueDay: -1}},
		Settings: planner.Settings{MaxMinutesPerDay: 240, SessionMinutes: 50, BreakMinutes: 10},
		W:        DefaultWeights,
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestObjectiveMatchesHandComputation(t *testing.T) {
	p := tiny()
	s := Schedule{Sessions: []Session{{Task: 0, Day: 0, Start: 540, End: 590}, {Task: 1, Day: 0, Start: 600, End: 650}}}
	if v := p.Violations(s); len(v) != 0 {
		t.Fatalf("should be feasible: %v", v)
	}
	b := p.Evaluate(s)
	// coverage 1, deadline 1, balance 1/(1+50/50)=0.5, switching 0 (X then Y), preference 1 (none set), revision 1
	want := 0.35*1 + 0.25*1 + 0.15*0.5 + 0.10*0 + 0.10*1 + 0.05*1
	if !near(b.Coverage, 1) || !near(b.Deadline, 1) || !near(b.Balance, 0.5) || !near(b.Switching, 0) || !near(b.Preference, 1) || !near(b.Revision, 1) || !near(b.Score, want) {
		t.Fatalf("%+v want score %v", b, want)
	}
	// moving A after its deadline loses the deadline term; leaving B out loses half the coverage
	late := Schedule{Sessions: []Session{{Task: 0, Day: 1, Start: 540, End: 590}}}
	bl := p.Evaluate(late)
	if !near(bl.Deadline, 0) || !near(bl.Coverage, 0.5) {
		t.Fatalf("late: %+v", bl)
	}
	if p.Unscheduled(late) != 1 || p.Unscheduled(s) != 0 {
		t.Fatal("unscheduled count")
	}
}

func TestPreferenceAndRevisionTerms(t *testing.T) {
	p := tiny()
	p.Preferred = []planner.Interval{{Start: 600, End: 660}}
	p.Tasks = append(p.Tasks, Task{ID: "Br", Subject: "Y", Minutes: 20, Priority: 0.5, DueDay: -1, RevisionOf: "B"})
	s := Schedule{Sessions: []Session{
		{Task: 1, Day: 0, Start: 600, End: 650}, // B fully preferred
		{Task: 2, Day: 1, Start: 540, End: 560}, // revision the day after B: ok, outside preferred
	}}
	b := p.Evaluate(s)
	if !near(b.Preference, 50.0/70.0) || !near(b.Revision, 1) {
		t.Fatalf("%+v", b)
	}
	same := Schedule{Sessions: []Session{{Task: 1, Day: 0, Start: 540, End: 590}, {Task: 2, Day: 0, Start: 600, End: 620}}}
	if b := p.Evaluate(same); !near(b.Revision, 0) {
		t.Fatalf("revision on the same day as its base does not count: %+v", b)
	}
}

func TestValidatorCatchesEveryHardConstraint(t *testing.T) {
	p := tiny()
	p.Days[0].Blocked = []planner.Interval{{Start: 600, End: 630}}
	cases := map[string]Schedule{
		"outside free time": {Sessions: []Session{{Task: 0, Day: 0, Start: 500, End: 550}}},
		"class":             {Sessions: []Session{{Task: 0, Day: 0, Start: 590, End: 640}}},
		"overlap":           {Sessions: []Session{{Task: 0, Day: 1, Start: 540, End: 590}, {Task: 1, Day: 1, Start: 580, End: 630}}},
		"between sessions":  {Sessions: []Session{{Task: 0, Day: 1, Start: 540, End: 590}, {Task: 1, Day: 1, Start: 595, End: 645}}},
		"requested":         {Sessions: []Session{{Task: 0, Day: 1, Start: 540, End: 590}, {Task: 0, Day: 1, Start: 600, End: 650}}},
		"malformed":         {Sessions: []Session{{Task: 9, Day: 0, Start: 1, End: 2}}},
	}
	for want, s := range cases {
		v := p.Violations(s)
		if len(v) == 0 || !strings.Contains(strings.Join(v, ";"), map[string]string{"outside free time": "outside free time", "class": "outside free time", "overlap": "overlap", "between sessions": "minutes between", "requested": "requested", "malformed": "malformed"}[want]) {
			t.Fatalf("%s not caught: %v", want, v)
		}
	}
	q := tiny()
	q.Settings.MaxMinutesPerDay = 60
	if v := q.Violations(Schedule{Sessions: []Session{{Task: 0, Day: 0, Start: 540, End: 590}, {Task: 1, Day: 0, Start: 600, End: 650}}}); !strings.Contains(strings.Join(v, ";"), "daily limit") {
		t.Fatalf("daily limit: %v", v)
	}
	q.Days[0].Used = 30 // minutes already studied count against the limit
	if v := q.Violations(Schedule{Sessions: []Session{{Task: 0, Day: 0, Start: 540, End: 590}}}); !strings.Contains(strings.Join(v, ";"), "daily limit") {
		t.Fatalf("used minutes: %v", v)
	}
}

// The decoder must produce a feasible schedule for ANY key vector, on every workload. This is the property
// the whole comparison rests on, so it is tested with many random and extreme vectors.
func TestDecoderIsAlwaysFeasible(t *testing.T) {
	for _, w := range Workloads {
		for seed := int64(1); seed <= 8; seed++ {
			p, err := Generate(w, seed)
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewSource(seed))
			vecs := [][]float64{make([]float64, p.Dim()), randomVec(rng, p.Dim())}
			ones := make([]float64, p.Dim())
			for i := range ones {
				ones[i] = 1
			}
			vecs = append(vecs, ones)
			for k := 0; k < 40; k++ {
				vecs = append(vecs, randomVec(rng, p.Dim()))
			}
			for _, v := range vecs {
				if viol := p.Violations(p.Decode(v)); len(viol) != 0 {
					t.Fatalf("%s seed %d: %v", w, seed, viol)
				}
			}
		}
	}
}

func TestBaselinesAreFeasible(t *testing.T) {
	for _, w := range Workloads {
		p, _ := Generate(w, 3)
		for _, a := range []Algorithm{Greedy{}, GreedyEDF{}} {
			s := a.Solve(p, Budget{}, nil)
			if v := p.Violations(s.Schedule); len(v) != 0 {
				t.Fatalf("%s %s: %v", a.Name(), w, v)
			}
		}
	}
}

func TestGenerationIsReproducibleAndShaped(t *testing.T) {
	a, _ := Generate("heavy", 5)
	b, _ := Generate("heavy", 5)
	c, _ := Generate("heavy", 6)
	if len(a.Tasks) != len(b.Tasks) || a.Tasks[3] != b.Tasks[3] || a.Days[1].Date != b.Days[1].Date {
		t.Fatal("same seed must give the same problem")
	}
	if len(a.Tasks) == len(c.Tasks) && a.Tasks[0] == c.Tasks[0] {
		t.Fatal("different seeds should differ")
	}
	light, _ := Generate("light", 5)
	over, _ := Generate("overloaded", 5)
	sum := func(p *Problem) (m int) {
		for _, t := range p.Tasks {
			m += t.Minutes
		}
		return
	}
	if sum(over) <= sum(light) {
		t.Fatal("overloaded must ask for more work than light")
	}
	if _, err := Generate("nope", 1); err == nil {
		t.Fatal("unknown workload")
	}
}

func TestCheckRejectsBadProblems(t *testing.T) {
	bad := []func(*Problem){
		func(p *Problem) { p.Tasks = nil },
		func(p *Problem) { p.Tasks[0].Minutes = 5 },
		func(p *Problem) { p.Tasks[1].ID = "A" },
		func(p *Problem) { p.Tasks[0].Priority = 0 },
		func(p *Problem) { p.Tasks[0].DueDay = 9 },
		func(p *Problem) { p.Tasks[0].RevisionOf = "nope" },
		func(p *Problem) { p.W = Weights{} },
		func(p *Problem) { p.Settings.SessionMinutes = 1 },
	}
	for i, f := range bad {
		p := tiny()
		f(p)
		if p.Check() == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
	if err := tiny().Check(); err != nil {
		t.Fatal(err)
	}
}

func TestSearchAlgorithmsRespectBudgetAndAreDeterministic(t *testing.T) {
	p, _ := Generate("medium", 2)
	for _, a := range []Algorithm{RandomSearch{}, GA{}, PSO{}, GWO{}} {
		s1 := a.Solve(p, Budget{Evaluations: 500}, rand.New(rand.NewSource(7)))
		s2 := a.Solve(p, Budget{Evaluations: 500}, rand.New(rand.NewSource(7)))
		if s1.Evaluations != 500 || s1.Breakdown != s2.Breakdown {
			t.Fatalf("%s: evals %d, same seed must give the same result", a.Name(), s1.Evaluations)
		}
		if v := p.Violations(s1.Schedule); len(v) != 0 {
			t.Fatalf("%s infeasible: %v", a.Name(), v)
		}
		if len(s1.Convergence) != curvePoints {
			t.Fatalf("curve length %d", len(s1.Convergence))
		}
		for i := 1; i < len(s1.Convergence); i++ {
			if s1.Convergence[i] < s1.Convergence[i-1] {
				t.Fatalf("%s: best-so-far must not decrease", a.Name())
			}
		}
		if !near(s1.Convergence[curvePoints-1], s1.Breakdown.Score) {
			t.Fatalf("%s: final curve point must equal the returned score", a.Name())
		}
	}
	// a budget smaller than the population still works
	for _, a := range []Algorithm{GA{}, PSO{}, GWO{}} {
		if s := a.Solve(p, Budget{Evaluations: 10}, rand.New(rand.NewSource(1))); s.Evaluations != 10 {
			t.Fatalf("%s tiny budget: %d", a.Name(), s.Evaluations)
		}
	}
}

func TestExperimentIsReproducibleAndPaired(t *testing.T) {
	cfg := Config{Workload: "medium", Instances: 5, Repeats: 2, Evaluation: 300, Algorithms: []string{"ga", "random"}}
	a, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Run(cfg)
	for i := range a.Results {
		x, y := a.Results[i], b.Results[i]
		x.RuntimeMs, y.RuntimeMs = Stat{}, Stat{}
		if x.Score != y.Score || x.Stability != y.Stability || x.FeasiblePct != y.FeasiblePct {
			t.Fatalf("%s not reproducible", x.Algorithm)
		}
	}
	names := map[string]bool{}
	for _, r := range a.Results {
		names[r.Algorithm] = true
		if r.FeasiblePct != 100 {
			t.Fatalf("%s: %v%% feasible", r.Algorithm, r.FeasiblePct)
		}
	}
	if !names["greedy"] || !names["greedy_edf"] || !names["ga"] || !names["random"] {
		t.Fatalf("baselines must always run: %v", names)
	}
	if len(a.Paired) != 5 { // ga and random, each against two baselines, plus ga against random
		t.Fatalf("paired: %d", len(a.Paired))
	}
	for _, p := range a.Paired {
		if p.Wins+p.Losses+p.Ties != 5 || p.Diff.N != 5 {
			t.Fatalf("%+v", p)
		}
	}
	if _, err := Run(Config{Workload: "medium", Instances: 1, Repeats: 1, Evaluation: 10, Algorithms: []string{"nope"}}); err == nil {
		t.Fatal("unknown algorithm")
	}
}

func TestRunSeedIgnoresOtherAlgorithms(t *testing.T) {
	if RunSeed(3, 1, "ga") != RunSeed(3, 1, "ga") || RunSeed(3, 1, "ga") == RunSeed(3, 1, "random") || RunSeed(3, 1, "ga") == RunSeed(3, 2, "ga") {
		t.Fatal("seed derivation")
	}
}

func TestSummarise(t *testing.T) {
	s := Summarise([]float64{1, 2, 3, 4, 5})
	if s.Mean != 3 || !near(s.SD, math.Sqrt(2.5)) || !near(s.CIHigh-3, 2.776*math.Sqrt(2.5)/math.Sqrt(5)) {
		t.Fatalf("%+v", s)
	}
	if one := Summarise([]float64{2}); one.SD != 0 || one.CILow != 2 {
		t.Fatalf("%+v", one)
	}
}

// Sanity: on a smooth test function every search algorithm must beat random sampling at equal budget and get
// close to the optimum. This checks the update rules independently of the scheduling problem.
func TestSearchAlgorithmsOptimiseASphereFunction(t *testing.T) {
	const dim, budget, seeds = 10, 3000, 8
	target := make([]float64, dim)
	for i := range target {
		target[i] = 0.3 + 0.04*float64(i)
	}
	score := func(x []float64) float64 {
		var d float64
		for i := range x {
			d += (x[i] - target[i]) * (x[i] - target[i])
		}
		return 1 / (1 + d)
	}
	mean := func(run func(e *evaluator, rng *rand.Rand)) float64 {
		var m float64
		for s := int64(1); s <= seeds; s++ {
			e := &evaluator{fn: score, budget: budget, best: -1}
			run(e, rand.New(rand.NewSource(s)))
			m += e.best
		}
		return m / seeds
	}
	rnd := mean(func(e *evaluator, rng *rand.Rand) {
		for !e.done() {
			e.eval(randomVec(rng, dim))
		}
	})
	for name, run := range map[string]func(e *evaluator, rng *rand.Rand){
		"ga":  func(e *evaluator, rng *rand.Rand) { GA{}.run(e, dim, rng) },
		"pso": func(e *evaluator, rng *rand.Rand) { PSO{}.run(e, dim, rng) },
		"gwo": func(e *evaluator, rng *rand.Rand) { GWO{}.run(e, dim, rng) },
	} {
		got := mean(run)
		if got <= rnd {
			t.Fatalf("%s reached %.4f, no better than random sampling at %.4f", name, got, rnd)
		}
		if got < 0.9 {
			t.Fatalf("%s should get close to the optimum on a sphere, got %.4f", name, got)
		}
	}
}

func TestWeightPresetsChangeTheObjective(t *testing.T) {
	base := Config{Workload: "heavy", Instances: 4, Repeats: 1, Evaluation: 200, Algorithms: []string{"greedy"}}
	a, err := Run(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Weights = "coverage_first"
	b, err := Run(base)
	if err != nil {
		t.Fatal(err)
	}
	if a.Results[0].Score.Mean == b.Results[0].Score.Mean && a.Results[len(a.Results)-1].Score.Mean == b.Results[len(b.Results)-1].Score.Mean {
		t.Fatal("a different weighting should change the scores")
	}
	// component values do not depend on the weights, only the combined score does
	if !near(a.Results[0].Coverage.Mean, b.Results[0].Coverage.Mean) {
		t.Fatal("coverage itself must not change with weights")
	}
	base.Weights = "nope"
	if _, err := Run(base); err == nil {
		t.Fatal("unknown preset")
	}
	for name, w := range WeightPresets {
		if w.sum() <= 0 {
			t.Fatalf("preset %s", name)
		}
	}
}
