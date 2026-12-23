// Command adaptive-eval runs the offline, SIMULATED evaluation of the adaptive engine and prints a
// Markdown report. It reads no database and no user data; the same flags always print the same numbers.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
)

func main() {
	seeds := flag.Int("seeds", 30, "simulated students per scenario (seeds 1..N)")
	trials := flag.Int("trials", 5000, "trials per interval-coverage cell")
	flag.Parse()
	if *seeds < 5 || *seeds > 500 || *trials < 100 {
		fmt.Fprintln(os.Stderr, "seeds must be 5-500 and trials at least 100")
		os.Exit(2)
	}
	fmt.Printf("# Adaptive engine: simulated evaluation\n\nSIMULATED students from a forgetting model written for this test (see `sim.go`). This shows how the code behaves and how policies compare inside that model. It says nothing about real learners.\n\n")
	fmt.Printf("Seeds 1..%d per scenario; mean, SD and 95%% t-interval over seeds; 6 topics x 8 questions, 60 days.\n\n", *seeds)
	for _, per := range []int{2, 5, 10} {
		r := adaptive.RunScenario(adaptive.SimConfig{Topics: 6, QuestionsPerTopic: 8, Days: 60, PerDay: per}, *seeds)
		fmt.Printf("## %d questions per day (n = %d simulated students)\n\n| Policy | Retention at day 60 | SD | 95%% CI | Share attempted | Accuracy of answers |\n| --- | --- | --- | --- | --- | --- |\n", per, r.Seeds)
		for _, p := range r.Results {
			fmt.Printf("| %s | %.3f | %.3f | %.3f to %.3f | %.2f | %.2f |\n", p.Policy, p.Retention.Mean, p.Retention.SD, p.Retention.CILow, p.Retention.CIHigh, p.Attempted.Mean, p.Accuracy.Mean)
		}
		fmt.Printf("\nPaired difference in retention, adaptive minus other (same simulated student):\n\n| Versus | Mean | 95%% CI | Seeds where adaptive was higher |\n| --- | --- | --- | --- |\n")
		for _, c := range r.Comparisons {
			fmt.Printf("| %s | %+.3f | %+.3f to %+.3f | %d of %d |\n", c.Versus, c.Diff.Mean, c.Diff.CILow, c.Diff.CIHigh, c.Diff.Wins, c.Diff.N)
		}
		fmt.Println()
	}
	fmt.Printf("## Does the topic-estimate 95%% interval contain the true chance? (known truth, %d trials per cell)\n\n| Answers | True chance | Coverage | Mean width |\n| --- | --- | --- | --- |\n", *trials)
	for _, n := range []int{3, 5, 10, 30, 100} {
		for _, p := range []float64{0.1, 0.3, 0.5, 0.8, 0.95} {
			c := adaptive.IntervalCoverage(n, p, *trials, int64(n*1000)+int64(p*100))
			fmt.Printf("| %d | %.2f | %.3f | %.2f |\n", c.N, c.P, c.Coverage, c.Width)
		}
	}
}
