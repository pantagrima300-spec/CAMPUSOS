package optlab

import (
	"math"
	"math/rand"
	"sort"
)

// ---- particle swarm optimisation ----

// PSO is the global-best particle swarm of Kennedy and Eberhart (1995) with the inertia-weight form of Shi
// and Eberhart (1998) and the Clerc-Kennedy constriction-derived constants (w 0.7298, c1 = c2 = 1.49618).
// Velocities are clamped to MaxVel of the 0-1 range; a particle that leaves the range is put on the
// boundary with its velocity on that axis zeroed. Defaults are standard values, not tuned.
type PSO struct {
	Swarm  int     // default 30
	W      float64 // inertia, default 0.7298
	C1, C2 float64 // cognitive and social, default 1.49618
	MaxVel float64 // default 0.2
}

func (PSO) Name() string { return "pso" }

func (s PSO) Solve(p *Problem, b Budget, rng *rand.Rand) Solution {
	e := newEvaluator(p, b)
	s.run(e, p.Dim(), rng)
	return e.solution()
}

func (s PSO) run(e *evaluator, dim int, rng *rand.Rand) {
	n, w, c1, c2, vmax := def(s.Swarm, 30), s.W, s.C1, s.C2, s.MaxVel
	if w == 0 {
		w = 0.7298
	}
	if c1 == 0 {
		c1 = 1.49618
	}
	if c2 == 0 {
		c2 = 1.49618
	}
	if vmax == 0 {
		vmax = 0.2
	}
	x := make([][]float64, 0, n)
	v := make([][]float64, 0, n)
	pb := make([][]float64, 0, n)
	pf := make([]float64, 0, n)
	gb, gf := []float64(nil), -1.0
	for len(x) < n && !e.done() {
		pos := randomVec(rng, dim)
		vel := make([]float64, dim)
		for j := range vel {
			vel[j] = (rng.Float64()*2 - 1) * vmax
		}
		f := e.eval(pos)
		x, v, pb, pf = append(x, pos), append(v, vel), append(pb, append([]float64(nil), pos...)), append(pf, f)
		if f > gf {
			gb, gf = append([]float64(nil), pos...), f
		}
	}
	for !e.done() {
		for i := range x {
			if e.done() {
				break
			}
			for j := 0; j < dim; j++ {
				v[i][j] = w*v[i][j] + c1*rng.Float64()*(pb[i][j]-x[i][j]) + c2*rng.Float64()*(gb[j]-x[i][j])
				v[i][j] = math.Max(-vmax, math.Min(vmax, v[i][j]))
				x[i][j] += v[i][j]
				if x[i][j] < 0 || x[i][j] > 1 {
					x[i][j], v[i][j] = clamp01(x[i][j]), 0
				}
			}
			f := e.eval(x[i])
			if f > pf[i] {
				pf[i] = f
				copy(pb[i], x[i])
				if f > gf {
					gf = f
					copy(gb, x[i])
				}
			}
		}
	}
}

// ---- grey wolf optimiser ----

// GWO is the Grey Wolf Optimizer of Mirjalili, Mirjalili and Lewis (2014, Advances in Engineering Software
// 69:46-61): the three best wolves (alpha, beta, delta) guide the pack; every wolf moves to the mean of three
// positions X_k = leader_k - A * |C * leader_k - X| with A = 2a*r1 - a, C = 2*r2 and a falling linearly from 2
// to 0 over the budget. Positions are clamped to the 0-1 range. This is the original algorithm only; no
// modified variant is implemented (its formulation could not be verified).
type GWO struct{ Pack int } // default 30

func (GWO) Name() string { return "gwo" }

func (g GWO) Solve(p *Problem, b Budget, rng *rand.Rand) Solution {
	e := newEvaluator(p, b)
	g.run(e, p.Dim(), rng)
	return e.solution()
}

func (g GWO) run(e *evaluator, dim int, rng *rand.Rand) {
	n := def(g.Pack, 30)
	x := make([][]float64, 0, n)
	f := make([]float64, 0, n)
	for len(x) < n && !e.done() {
		v := randomVec(rng, dim)
		x, f = append(x, v), append(f, e.eval(v))
	}
	for !e.done() {
		idx := make([]int, len(x))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, c int) bool { return f[idx[a]] > f[idx[c]] })
		// copy the leaders: the pack is moved in place below
		var lead [3][]float64
		for k := 0; k < 3; k++ {
			lead[k] = append([]float64(nil), x[idx[min(k, len(idx)-1)]]...)
		}
		a := 2 * (1 - float64(e.used)/float64(e.budget))
		for i := range x {
			if e.done() {
				break
			}
			for j := 0; j < dim; j++ {
				var sum float64
				for k := 0; k < 3; k++ {
					A := 2*a*rng.Float64() - a
					C := 2 * rng.Float64()
					d := math.Abs(C*lead[k][j] - x[i][j])
					sum += lead[k][j] - A*d
				}
				x[i][j] = clamp01(sum / 3)
			}
			f[i] = e.eval(x[i])
		}
	}
}
