// Command optlab runs the seeded optimisation experiments and prints a Markdown report. It reads no database
// and no user data. The same flags always print the same numbers (run times excepted).
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

func main() {
	instances := flag.Int("instances", 20, "generated problems per workload (seeds 1..N)")
	repeats := flag.Int("repeats", 3, "runs per instance with different algorithm seeds")
	evals := flag.Int("evals", 4000, "objective evaluations per run")
	algos := flag.String("algos", "greedy,greedy_edf,random,ga,pso,gwo", "comma-separated algorithms (the two greedy baselines always run)")
	workloads := flag.String("workloads", strings.Join(optlab.Workloads, ","), "comma-separated workloads")
	weights := flag.String("weights", "default", "objective weight preset: default, coverage_first, deadline_first, equal")
	flag.Parse()
	if *instances < 5 || *instances > 200 || *repeats < 1 || *repeats > 20 || *evals < 100 {
		fmt.Fprintln(os.Stderr, "instances 5-200, repeats 1-20, evals at least 100")
		os.Exit(2)
	}
	if _, ok := optlab.WeightPresets[*weights]; !ok {
		fmt.Fprintln(os.Stderr, "unknown weight preset", *weights)
		os.Exit(2)
	}
	fmt.Printf("# Optimisation Research Lab: experiment report\n\nGenerated problems (synthetic weeks, see `generate.go`), not real students. Instances 1..%d per workload, %d repeats per instance with different algorithm seeds, %d objective evaluations per run, Go %s.\n\n", *instances, *repeats, *evals, runtime.Version())
	fmt.Printf("Objective weights (%s): %+v. Mean, SD and 95%% t-interval over runs. Feasible %% is the share of runs whose schedule passed the independent hard-constraint validator.\n\n", *weights, optlab.WeightPresets[*weights])
	for _, w := range strings.Split(*workloads, ",") {
		rep, err := optlab.Run(optlab.Config{Workload: w, Instances: *instances, Repeats: *repeats, Evaluation: *evals, Algorithms: strings.Split(*algos, ","), Weights: *weights})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Printf("## %s workload\n\n| Algorithm | Feasible %% | Objective (mean, SD) | 95%% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n", w)
		for _, r := range rep.Results {
			fmt.Printf("| %s | %.0f | %.3f, %.3f | %.3f to %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.3f | %.2f | %.1f | %.4f |\n", r.Algorithm, r.FeasiblePct, r.Score.Mean, r.Score.SD, r.Score.CILow, r.Score.CIHigh, r.Coverage.Mean, r.Deadline.Mean, r.Balance.Mean, r.Switching.Mean, r.Preference.Mean, r.Revision.Mean, r.Unscheduled.Mean, r.RuntimeMs.Mean, r.Stability)
		}
		fmt.Printf("\nPaired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):\n\n| First | Second | Mean difference | 95%% CI | Better | Worse | Equal |\n| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, p := range rep.Paired {
			fmt.Printf("| %s | %s | %+.3f | %+.3f to %+.3f | %d | %d | %d |\n", p.Algorithm, p.Baseline, p.Diff.Mean, p.Diff.CILow, p.Diff.CIHigh, p.Wins, p.Losses, p.Ties)
		}
		fmt.Printf("\nConvergence (mean best objective at 5%%, 25%%, 50%%, 100%% of the budget):\n\n")
		for _, r := range rep.Results {
			if r.Convergence != nil {
				c := r.Convergence
				fmt.Printf("- %s: %.3f, %.3f, %.3f, %.3f\n", r.Algorithm, c[0], c[4], c[9], c[19])
			}
		}
		fmt.Println()
	}
}
