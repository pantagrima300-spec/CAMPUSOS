package optlab

import (
	"math"
	"math/rand"
	"sort"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

// Budget is the number of objective evaluations an algorithm may spend. Every search algorithm gets the
// same budget on the same instance, so they are compared at equal cost (not equal iterations).
type Budget struct{ Evaluations int }

// Solution is what an algorithm returns.
type Solution struct {
	Schedule    Schedule
	Breakdown   Breakdown
	Evaluations int
	// Convergence is the best score found so far at 20 evenly spaced points of the budget (nil for greedy).
	Convergence []float64
}

type Algorithm interface {
	Name() string
	Solve(p *Problem, b Budget, rng *rand.Rand) Solution
}

const curvePoints = 20

// evaluator spends the budget, tracks the best vector and records the convergence curve.
type evaluator struct {
	fn     func([]float64) float64 // objective over a key vector (replaceable in tests)
	p      *Problem
	budget int
	used   int
	best   float64
	keys   []float64
	curve  []float64
}

func newEvaluator(p *Problem, b Budget) *evaluator {
	e := &evaluator{p: p, budget: max(1, b.Evaluations), best: -1}
	e.fn = func(k []float64) float64 { return p.Evaluate(p.Decode(k)).Score }
	return e
}

func (e *evaluator) done() bool { return e.used >= e.budget }

// eval scores a vector, or returns -1 without scoring once the budget is spent.
func (e *evaluator) eval(keys []float64) float64 {
	if e.done() {
		return -1
	}
	e.used++
	s := e.fn(keys)
	if s > e.best {
		e.best = s
		e.keys = append(e.keys[:0], keys...)
	}
	for len(e.curve) < curvePoints && e.used*curvePoints >= (len(e.curve)+1)*e.budget {
		e.curve = append(e.curve, e.best)
	}
	return s
}

func (e *evaluator) solution() Solution {
	for len(e.curve) < curvePoints {
		e.curve = append(e.curve, e.best)
	}
	s := e.p.Decode(e.keys)
	return Solution{Schedule: s, Breakdown: e.p.Evaluate(s), Evaluations: e.used, Convergence: e.curve}
}

func randomVec(rng *rand.Rand, n int) []float64 {
	v := make([]float64, n)
	for i := range v {
		v[i] = rng.Float64()
	}
	return v
}

func clamp01(x float64) float64 { return math.Min(1, math.Max(0, x)) }

// ---- greedy baseline: the scheduler CampusOS already ships ----

// Greedy runs planner.Schedule unchanged: higher priority first, each session on the lightest day with room.
// It knows nothing about deadlines, subjects, preferences or revision, which is the point of the baseline.
type Greedy struct{}

func (Greedy) Name() string { return "greedy" }

func (Greedy) Solve(p *Problem, _ Budget, _ *rand.Rand) Solution {
	p.prepare()
	jobs := make([]planner.Job, len(p.Tasks))
	for i, t := range p.Tasks {
		jobs[i] = planner.Job{TopicID: t.ID, Priority: t.Priority, RemainingMinutes: t.Minutes}
	}
	res := planner.Schedule(p.Days, jobs, p.Settings)
	day := map[string]int{}
	for i, d := range p.Days {
		day[d.Date] = i
	}
	var s Schedule
	for _, pl := range res.Placed {
		s.Sessions = append(s.Sessions, Session{Task: p.idx[pl.TopicID], Day: day[pl.Date], Start: pl.Start, End: pl.End})
	}
	return Solution{Schedule: s, Breakdown: p.Evaluate(s), Evaluations: 1}
}

// ---- deadline-aware greedy: a heuristic that knows the objective ----

// GreedyEDF is a deterministic heuristic, not a search: units are ordered by earliest deadline then higher
// priority (tasks without a deadline last), every unit asks for the earliest day with room, and revision
// units ask for the last day. It uses the same decoder as the metaheuristics, so it shares their constraints.
// It exists so that a search algorithm has to beat a sensible rule that knows about deadlines, not only the
// scheduler CampusOS ships.
type GreedyEDF struct{}

func (GreedyEDF) Name() string { return "greedy_edf" }

func (GreedyEDF) Solve(p *Problem, _ Budget, _ *rand.Rand) Solution {
	p.prepare()
	u := len(p.units)
	order := make([]int, u)
	for i := range order {
		order[i] = i
	}
	due := func(i int) int {
		if d := p.Tasks[p.units[i].task].DueDay; d >= 0 {
			return d
		}
		return len(p.Days) + 1
	}
	sort.SliceStable(order, func(a, b int) bool {
		ta, tb := p.Tasks[p.units[order[a]].task], p.Tasks[p.units[order[b]].task]
		if (ta.RevisionOf != "") != (tb.RevisionOf != "") {
			return ta.RevisionOf == ""
		}
		if da, db := due(order[a]), due(order[b]); da != db {
			return da < db
		}
		return ta.Priority > tb.Priority
	})
	keys := make([]float64, 2*u)
	for rank, ui := range order {
		keys[ui] = (float64(rank) + 0.5) / float64(u)
		if p.Tasks[p.units[ui].task].RevisionOf != "" {
			keys[u+ui] = 0.999
		}
	}
	s := p.Decode(keys)
	return Solution{Schedule: s, Breakdown: p.Evaluate(s), Evaluations: 1}
}

// ---- random search: the sanity baseline for every metaheuristic ----

type RandomSearch struct{}

func (RandomSearch) Name() string { return "random" }

func (RandomSearch) Solve(p *Problem, b Budget, rng *rand.Rand) Solution {
	e := newEvaluator(p, b)
	for !e.done() {
		e.eval(randomVec(rng, p.Dim()))
	}
	return e.solution()
}

// ---- genetic algorithm ----

// GA is a real-coded genetic algorithm (Holland 1975; Goldberg 1989): tournament selection, BLX-alpha blend
// crossover (alpha 0.5, after Eshelman and Schaffer 1993), Gaussian mutation, elitism. Parameters are
// textbook defaults, not tuned; tuning is part of the experiment's stated limitations.
type GA struct {
	Pop       int     // population size (default 40)
	Elite     int     // individuals copied unchanged (default 2)
	Tourney   int     // tournament size (default 3)
	Crossover float64 // crossover probability (default 0.9)
	Sigma     float64 // mutation standard deviation (default 0.15)
}

func (GA) Name() string { return "ga" }

func (g GA) Solve(p *Problem, b Budget, rng *rand.Rand) Solution {
	e := newEvaluator(p, b)
	g.run(e, p.Dim(), rng)
	return e.solution()
}

func (g GA) run(e *evaluator, dim int, rng *rand.Rand) {
	pop, elite, tour, cx, sigma := def(g.Pop, 40), def(g.Elite, 2), def(g.Tourney, 3), g.Crossover, g.Sigma
	if cx == 0 {
		cx = 0.9
	}
	if sigma == 0 {
		sigma = 0.15
	}
	x := make([][]float64, 0, pop)
	f := make([]float64, 0, pop)
	for len(x) < pop && !e.done() {
		v := randomVec(rng, dim)
		x, f = append(x, v), append(f, e.eval(v))
	}
	pick := func() int {
		best := rng.Intn(len(x))
		for k := 1; k < tour; k++ {
			if c := rng.Intn(len(x)); f[c] > f[best] {
				best = c
			}
		}
		return best
	}
	for !e.done() {
		idx := make([]int, len(x))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool { return f[idx[a]] > f[idx[b]] })
		nx, nf := make([][]float64, 0, pop), make([]float64, 0, pop)
		for _, i := range idx[:min(elite, len(idx))] {
			nx, nf = append(nx, x[i]), append(nf, f[i])
		}
		for len(nx) < pop && !e.done() {
			a, bb := x[pick()], x[pick()]
			c := make([]float64, dim)
			for j := range c {
				c[j] = a[j]
				if rng.Float64() < cx {
					lo, hi := math.Min(a[j], bb[j]), math.Max(a[j], bb[j])
					d := hi - lo
					c[j] = lo - 0.5*d + rng.Float64()*(d*2)
				}
				if rng.Float64() < 1.5/float64(dim) {
					c[j] += rng.NormFloat64() * sigma
				}
				c[j] = clamp01(c[j])
			}
			nx, nf = append(nx, c), append(nf, e.eval(c))
		}
		x, f = nx, nf
	}
}

func def(v, d int) int {
	if v <= 0 {
		return d
	}
	return v
}
