// Package optimisation exposes the Optimisation Research Lab to students: run seeded comparisons of
// scheduling algorithms on generated study weeks, keep a private history, and export the results. It reads no
// student data; the instances come from optlab.Generate. Runs are bounded (size, concurrency, count) because
// they use server CPU.
package optimisation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

const (
	MinInstances, MaxInstances = 5, 20
	MaxRepeats                 = 5
	MinEvals, MaxEvals         = 200, 5000
	MaxTotalEvals              = 1_000_000 // instances x repeats x search algorithms x evaluations
	MaxStored                  = 50
	MaxConcurrent              = 2
)

var (
	ErrNotFound = errors.New("not found")
	ErrFull     = errors.New("too many stored experiments")
	ErrBusy     = errors.New("an experiment is already running")
)

// SearchAlgorithms are the algorithms a student may select. The two greedy baselines always run.
var SearchAlgorithms = []string{"random", "ga", "pso", "gwo"}

type Input struct {
	Name          string          `json:"name"`
	Workload      string          `json:"workload"`
	Instances     int             `json:"instances"`
	Repeats       int             `json:"repeats"`
	Evaluations   int             `json:"evaluations"`
	Algorithms    []string        `json:"algorithms"`
	WeightsPreset string          `json:"weights_preset"`
	CustomWeights *optlab.Weights `json:"custom_weights"`
}

func (in *Input) Normalise() {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
}

func oneOf(v string, set []string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func (in Input) Validate() map[string]string {
	f := map[string]string{}
	if len([]rune(in.Name)) > 80 {
		f["name"] = "must be at most 80 characters"
	}
	if !oneOf(in.Workload, optlab.Workloads) {
		f["workload"] = "must be one of " + strings.Join(optlab.Workloads, ", ")
	}
	if in.Instances < MinInstances || in.Instances > MaxInstances {
		f["instances"] = "must be between 5 and 20"
	}
	if in.Repeats < 1 || in.Repeats > MaxRepeats {
		f["repeats"] = "must be between 1 and 5"
	}
	if in.Evaluations < MinEvals || in.Evaluations > MaxEvals {
		f["evaluations"] = "must be between 200 and 5000"
	}
	seen := map[string]bool{}
	for _, a := range in.Algorithms {
		if !oneOf(a, SearchAlgorithms) || seen[a] {
			f["algorithms"] = "choose from random, ga, pso and gwo, each at most once (the two greedy baselines always run)"
		}
		seen[a] = true
	}
	if len(in.Algorithms) == 0 {
		f["algorithms"] = "choose at least one search algorithm"
	}
	if in.WeightsPreset != "" && in.CustomWeights != nil {
		f["weights_preset"] = "use either a preset or custom weights, not both"
	}
	if in.WeightsPreset != "" {
		if _, ok := optlab.WeightPresets[in.WeightsPreset]; !ok {
			f["weights_preset"] = "must be default, coverage_first, deadline_first or equal"
		}
	}
	if w := in.CustomWeights; w != nil {
		sum := 0.0
		for _, v := range []float64{w.Coverage, w.Deadline, w.Balance, w.Switching, w.Preference, w.Revision} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 10 {
				f["custom_weights"] = "each weight must be between 0 and 10"
			}
			sum += v
		}
		if f["custom_weights"] == "" && sum <= 0 {
			f["custom_weights"] = "at least one weight must be above zero"
		}
	}
	if len(f) == 0 && in.Instances*in.Repeats*len(in.Algorithms)*in.Evaluations > MaxTotalEvals {
		f["evaluations"] = "this experiment is too large (instances x repeats x algorithms x evaluations must be at most 1,000,000)"
	}
	return f
}

func (in Input) Config() optlab.Config {
	preset := in.WeightsPreset
	if preset == "" && in.CustomWeights == nil {
		preset = "default"
	}
	return optlab.Config{Workload: in.Workload, Instances: in.Instances, Repeats: in.Repeats, Evaluation: in.Evaluations, Algorithms: in.Algorithms, Weights: preset, CustomWeights: in.CustomWeights}
}

// Meta ties a result to everything needed to reproduce it.
type Meta struct {
	EngineVersion    string         `json:"engine_version"`
	GoVersion        string         `json:"go_version"`
	ConfigHash       string         `json:"config_hash"`
	Dataset          string         `json:"dataset"`
	InstanceSeeds    string         `json:"instance_seeds"`
	RunSeedRule      string         `json:"run_seed_rule"`
	ObjectiveWeights optlab.Weights `json:"objective_weights"`
	DurationMS       int64          `json:"duration_ms"`
	BestAlgorithm    string         `json:"best_algorithm"`
	BestMean         float64        `json:"best_mean_objective"`
	Notes            []string       `json:"notes"`
}

func hashConfig(c optlab.Config) string {
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func buildMeta(c optlab.Config, r optlab.Report, took time.Duration) Meta {
	w := optlab.DefaultWeights
	if c.CustomWeights != nil {
		w = *c.CustomWeights
	} else if p, ok := optlab.WeightPresets[c.Weights]; ok {
		w = p
	}
	m := Meta{
		EngineVersion: optlab.Version, GoVersion: runtime.Version(), ConfigHash: hashConfig(c),
		Dataset:          "Synthetic study weeks produced by the engine's generator (no real student data).",
		InstanceSeeds:    "Instance i uses generator seed i, for i = 1.." + itoa(c.Instances) + ".",
		RunSeedRule:      "Each run's seed is FNV-64a of \"instance/repeat/algorithm\", so adding or removing an algorithm never changes another algorithm's numbers.",
		ObjectiveWeights: w, DurationMS: took.Milliseconds(),
		Notes: []string{
			"Re-running the same configuration with the same engine version gives the same numbers, except run times.",
			"Objective weights, instances and the encoding are our own modelling choices; results describe these synthetic weeks only.",
		},
	}
	for i, a := range r.Results {
		if i == 0 || a.Score.Mean > m.BestMean {
			m.BestAlgorithm, m.BestMean = a.Algorithm, a.Score.Mean
		}
	}
	return m
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

type Experiment struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Status     string         `json:"status"`
	Error      *string        `json:"error"`
	Config     optlab.Config  `json:"config"`
	CreatedAt  time.Time      `json:"created_at"`
	StartedAt  *time.Time     `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at"`
	Report     *optlab.Report `json:"report"`
	Meta       *Meta          `json:"meta"`
}

type Summary struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	Workload      string     `json:"workload"`
	Algorithms    []string   `json:"algorithms"`
	Instances     int        `json:"instances"`
	Repeats       int        `json:"repeats"`
	Evaluations   int        `json:"evaluations"`
	CreatedAt     time.Time  `json:"created_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	BestAlgorithm *string    `json:"best_algorithm"`
}

type Store interface {
	Create(ctx context.Context, uid, name string, cfg optlab.Config) (string, error)
	Get(ctx context.Context, uid, id string) (Experiment, error)
	List(ctx context.Context, uid string) ([]Summary, error)
	Delete(ctx context.Context, uid, id string) error
	MarkRunning(ctx context.Context, id string) error
	Finish(ctx context.Context, id string, r optlab.Report, m Meta) error
	Fail(ctx context.Context, id, msg string) error
	FailStale(ctx context.Context) (int64, error)
}
