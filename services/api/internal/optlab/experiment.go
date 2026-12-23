package optlab

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"time"
)

// Registry maps an algorithm name to its implementation.
func Registry() map[string]Algorithm {
	return map[string]Algorithm{"greedy": Greedy{}, "greedy_edf": GreedyEDF{}, "random": RandomSearch{}, "ga": GA{}, "pso": PSO{}, "gwo": GWO{}}
}

// Config fully determines an experiment (apart from run times). Re-running it prints the same numbers.
type Config struct {
	Workload   string   `json:"workload"`
	Instances  int      `json:"instances"`   // different generated problems (seeds 1..Instances)
	Repeats    int      `json:"repeats"`     // runs per instance with different algorithm seeds
	Evaluation int      `json:"evaluations"` // objective evaluations per run
	Algorithms []string `json:"algorithms"`
	Weights    string   `json:"weights"` // preset name; "" means default
	// CustomWeights, when set, replaces the preset.
	CustomWeights *Weights `json:"custom_weights,omitempty"`
}

// RunSeed derives the algorithm's random seed from the instance, repeat and algorithm, so adding or removing
// another algorithm never changes anyone else's results.
func RunSeed(instance, repeat int, algo string) int64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%d/%s", instance, repeat, algo)
	return int64(h.Sum64() >> 1)
}

type AlgoResult struct {
	Algorithm   string    `json:"algorithm"`
	Runs        int       `json:"runs"`
	FeasiblePct float64   `json:"feasible_percent"` // share of runs whose schedule passed the independent validator
	Score       Stat      `json:"objective"`
	Coverage    Stat      `json:"coverage"`
	Deadline    Stat      `json:"deadline"`
	Balance     Stat      `json:"balance"`
	Switching   Stat      `json:"switching"`
	Preference  Stat      `json:"preference"`
	Revision    Stat      `json:"revision"`
	Unscheduled Stat      `json:"unscheduled_tasks"`
	RuntimeMs   Stat      `json:"runtime_ms"`
	Stability   float64   `json:"stability_sd"` // mean over instances of the SD of the objective across repeats
	Convergence []float64 `json:"convergence"`  // mean best-so-far at 20 points of the budget (nil for greedy)
}

// Paired compares an algorithm with a deterministic baseline, or with another search algorithm, on the same
// instances (Baseline names the second algorithm).
type Paired struct {
	Algorithm string `json:"algorithm"`
	Baseline  string `json:"baseline"`
	Diff      Stat   `json:"objective_difference"` // algorithm minus baseline, per instance (mean over repeats)
	Wins      int    `json:"wins"`
	Losses    int    `json:"losses"`
	Ties      int    `json:"ties"`
}

type Report struct {
	Config  Config       `json:"config"`
	Results []AlgoResult `json:"results"`
	Paired  []Paired     `json:"paired_vs_baselines"`
}

type run struct {
	b        Breakdown
	unsched  int
	feasible bool
	ms       float64
	curve    []float64
}

// Version identifies the model, objective and algorithms. It changes whenever a change could alter results,
// and is stored with every experiment so a result can be tied to the code that produced it.
const Version = "1.0"

// Run executes the experiment. The deterministic baselines run once per instance.
func Run(cfg Config) (Report, error) { return RunCtx(context.Background(), cfg) }

// RunCtx is Run with cancellation, checked between algorithm runs.
func RunCtx(ctx context.Context, cfg Config) (Report, error) {
	reg := Registry()
	if cfg.Instances < 1 || cfg.Repeats < 1 || cfg.Evaluation < 1 || len(cfg.Algorithms) == 0 {
		return Report{}, fmt.Errorf("instances, repeats, evaluations and algorithms must all be set")
	}
	for _, n := range cfg.Algorithms {
		if _, ok := reg[n]; !ok {
			return Report{}, fmt.Errorf("unknown algorithm %q", n)
		}
	}
	runs := map[string][][]run{} // algorithm -> instance -> repeats
	var instances []*Problem
	for i := 1; i <= cfg.Instances; i++ {
		p, err := Generate(cfg.Workload, int64(i))
		if err != nil {
			return Report{}, err
		}
		if cfg.CustomWeights != nil {
			p.W = *cfg.CustomWeights
		} else if cfg.Weights != "" {
			w, ok := WeightPresets[cfg.Weights]
			if !ok {
				return Report{}, fmt.Errorf("unknown weight preset %q", cfg.Weights)
			}
			p.W = w
		}
		instances = append(instances, p)
	}
	algos := append([]string(nil), cfg.Algorithms...)
	have := map[string]bool{}
	for _, a := range algos {
		have[a] = true
	}
	for _, b := range []string{"greedy_edf", "greedy"} { // baselines are always run
		if !have[b] {
			algos = append([]string{b}, algos...)
		}
	}
	for _, name := range algos {
		alg := reg[name]
		for i, p := range instances {
			reps := cfg.Repeats
			if isBaseline(name) {
				reps = 1
			}
			var rr []run
			for r := 0; r < reps; r++ {
				if err := ctx.Err(); err != nil {
					return Report{}, err
				}
				t0 := time.Now()
				sol := alg.Solve(p, Budget{Evaluations: cfg.Evaluation}, rand.New(rand.NewSource(RunSeed(i+1, r, name))))
				ms := float64(time.Since(t0).Microseconds()) / 1000
				rr = append(rr, run{b: sol.Breakdown, unsched: p.Unscheduled(sol.Schedule), feasible: len(p.Violations(sol.Schedule)) == 0, ms: ms, curve: sol.Convergence})
			}
			runs[name] = append(runs[name], rr)
		}
	}
	rep := Report{Config: cfg}
	col := func(rs [][]run, f func(run) float64) Stat {
		var x []float64
		for _, inst := range rs {
			for _, r := range inst {
				x = append(x, f(r))
			}
		}
		return Summarise(x)
	}
	for _, name := range algos {
		rs := runs[name]
		ar := AlgoResult{Algorithm: name}
		feas, total := 0, 0
		var sds []float64
		for _, inst := range rs {
			var sc []float64
			for _, r := range inst {
				total++
				if r.feasible {
					feas++
				}
				sc = append(sc, r.b.Score)
			}
			sds = append(sds, Summarise(sc).SD)
		}
		ar.Runs, ar.FeasiblePct = total, 100*float64(feas)/float64(total)
		ar.Score = col(rs, func(r run) float64 { return r.b.Score })
		ar.Coverage = col(rs, func(r run) float64 { return r.b.Coverage })
		ar.Deadline = col(rs, func(r run) float64 { return r.b.Deadline })
		ar.Balance = col(rs, func(r run) float64 { return r.b.Balance })
		ar.Switching = col(rs, func(r run) float64 { return r.b.Switching })
		ar.Preference = col(rs, func(r run) float64 { return r.b.Preference })
		ar.Revision = col(rs, func(r run) float64 { return r.b.Revision })
		ar.Unscheduled = col(rs, func(r run) float64 { return float64(r.unsched) })
		ar.RuntimeMs = col(rs, func(r run) float64 { return r.ms })
		ar.Stability = Summarise(sds).Mean
		if rs[0][0].curve != nil {
			ar.Convergence = make([]float64, curvePoints)
			n := 0.0
			for _, inst := range rs {
				for _, r := range inst {
					for k, v := range r.curve {
						ar.Convergence[k] += v
					}
					n++
				}
			}
			for k := range ar.Convergence {
				ar.Convergence[k] /= n
			}
		}
		rep.Results = append(rep.Results, ar)
	}
	for _, name := range algos {
		if isBaseline(name) {
			continue
		}
		for _, base := range []string{"greedy", "greedy_edf"} {
			var d []float64
			pr := Paired{Algorithm: name, Baseline: base}
			for i := range instances {
				var m float64
				for _, r := range runs[name][i] {
					m += r.b.Score
				}
				m /= float64(len(runs[name][i]))
				diff := m - runs[base][i][0].b.Score
				d = append(d, diff)
				switch {
				case math.Abs(diff) < 1e-9:
					pr.Ties++
				case diff > 0:
					pr.Wins++
				default:
					pr.Losses++
				}
			}
			pr.Diff = Summarise(d)
			rep.Paired = append(rep.Paired, pr)
		}
	}
	// Head to head between search algorithms (alphabetical pairs, a minus b), paired by instance.
	var search []string
	for _, n := range algos {
		if !isBaseline(n) {
			search = append(search, n)
		}
	}
	sort.Strings(search)
	for i := 0; i < len(search); i++ {
		for j := i + 1; j < len(search); j++ {
			var d []float64
			pr := Paired{Algorithm: search[i], Baseline: search[j]}
			for k := range instances {
				mean := func(n string) float64 {
					var m float64
					for _, r := range runs[n][k] {
						m += r.b.Score
					}
					return m / float64(len(runs[n][k]))
				}
				diff := mean(search[i]) - mean(search[j])
				d = append(d, diff)
				switch {
				case math.Abs(diff) < 1e-9:
					pr.Ties++
				case diff > 0:
					pr.Wins++
				default:
					pr.Losses++
				}
			}
			pr.Diff = Summarise(d)
			rep.Paired = append(rep.Paired, pr)
		}
	}
	sort.SliceStable(rep.Paired, func(i, j int) bool {
		if rep.Paired[i].Algorithm != rep.Paired[j].Algorithm {
			return rep.Paired[i].Algorithm < rep.Paired[j].Algorithm
		}
		return rep.Paired[i].Baseline < rep.Paired[j].Baseline
	})
	return rep, nil
}

func isBaseline(name string) bool { return name == "greedy" || name == "greedy_edf" }
