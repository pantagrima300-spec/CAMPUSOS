package adaptive

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"
)

// Offline simulation harness. EVERYTHING HERE IS SIMULATED: students are generated from a forgetting model
// that we wrote. It can show that the code behaves as designed and how policies compare *inside that model*;
// it cannot show that anything works for real learners, and results depend on the assumptions below.
//
// Model: each question has a stability S (days). The chance of answering correctly after a gap of t days is
// guess + (1-guess)·exp(-t/S) (guess 0.25); a never-seen question is answered at the guess rate. After every
// answer the student sees the solution and S grows (x2 if right, x1.2 if wrong). Confidence follows the true
// chance with noise. Topics differ in how easily they are retained (S0 base from 1 to 4 days).

// SimConfig describes one scenario. The same Seed always gives the same result.
type SimConfig struct {
	Topics, QuestionsPerTopic int
	Days, PerDay              int
	Seed                      int64
}

const simGuess = 0.25

type simQ struct {
	topic  int
	s      float64
	seen   bool
	lastAt time.Time
	hist   []Answer
}

func (q *simQ) recall(now time.Time) float64 {
	if !q.seen {
		return simGuess
	}
	t := now.Sub(q.lastAt).Hours() / 24
	return simGuess + (1-simGuess)*math.Exp(-t/q.s)
}

type Policy string

const (
	PolicyRandom   Policy = "random"
	PolicyOldest   Policy = "oldest_first"
	PolicyAdaptive Policy = "adaptive"
)

var Policies = []Policy{PolicyRandom, PolicyOldest, PolicyAdaptive}

// SimOutcome is what one simulated student ends up with under one policy.
type SimOutcome struct {
	Retention float64 // mean true recall chance over all questions on the last day
	Attempted float64 // share of questions answered at least once
	Accuracy  float64 // share of answers that were right
}

func newRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func simStart() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }

func newBank(cfg SimConfig, r *rand.Rand) []*simQ {
	var qs []*simQ
	for t := 0; t < cfg.Topics; t++ {
		ease := 1 + 3*r.Float64()
		for k := 0; k < cfg.QuestionsPerTopic; k++ {
			qs = append(qs, &simQ{topic: t, s: ease * math.Exp(0.3*r.NormFloat64())})
		}
	}
	return qs
}

func simSnapshot(cfg SimConfig, qs []*simQ) Snapshot {
	snap := Snapshot{Nodes: map[string]Node{}}
	for t := 0; t < cfg.Topics; t++ {
		id := fmt.Sprintf("t%d", t)
		snap.Nodes[id] = Node{ID: id, Title: id}
	}
	for i, q := range qs {
		sq := Question{ID: fmt.Sprintf("q%03d", i), SubjectID: "s", Nodes: []string{fmt.Sprintf("t%d", q.topic)}, Difficulty: 2, History: q.hist}
		sq.Attempts = len(q.hist)
		for _, a := range q.hist {
			if a.Correct {
				sq.Correct++
			}
		}
		if n := len(q.hist); n > 0 {
			l := q.hist[n-1]
			c, at, cf := l.Correct, l.At, l.Conf
			sq.LastCorrect, sq.LastAt, sq.LastConf = &c, &at, cf
		}
		snap.Questions = append(snap.Questions, sq)
	}
	return snap
}

func pick(p Policy, cfg SimConfig, qs []*simQ, now time.Time, r *rand.Rand) []int {
	idx := make([]int, len(qs))
	for i := range idx {
		idx[i] = i
	}
	oldest := func() []int {
		o := append([]int(nil), idx...)
		sort.SliceStable(o, func(a, b int) bool {
			qa, qb := qs[o[a]], qs[o[b]]
			if qa.seen != qb.seen {
				return !qa.seen
			}
			return qa.lastAt.Before(qb.lastAt)
		})
		return o
	}
	switch p {
	case PolicyRandom:
		r.Shuffle(len(idx), func(i, j int) { idx[i], idx[j] = idx[j], idx[i] })
		return idx[:cfg.PerDay]
	case PolicyOldest:
		return oldest()[:cfg.PerDay]
	}
	res := Rank(simSnapshot(cfg, qs), now, cfg.PerDay)
	var out []int
	chosen := map[int]bool{}
	for _, it := range res.Items {
		var n int
		fmt.Sscanf(it.QuestionID, "q%d", &n)
		out = append(out, n)
		chosen[n] = true
	}
	// Top up with the least recently practised so every policy spends the same daily budget.
	for _, i := range oldest() {
		if len(out) >= cfg.PerDay {
			break
		}
		if !chosen[i] {
			out = append(out, i)
		}
	}
	return out
}

// Simulate runs one student for cfg.Days under a policy. All policies see the same bank for a given seed.
func Simulate(cfg SimConfig, p Policy) SimOutcome {
	bankR := rand.New(rand.NewSource(cfg.Seed))
	qs := newBank(cfg, bankR)
	r := rand.New(rand.NewSource(cfg.Seed*7919 + 13)) // answer noise and random picks
	start := simStart()
	right, total := 0, 0
	for d := 0; d < cfg.Days; d++ {
		now := start.AddDate(0, 0, d)
		for _, i := range pick(p, cfg, qs, now, r) {
			q := qs[i]
			pr := q.recall(now)
			ok := r.Float64() < pr
			conf := 2
			switch {
			case pr > 0.75:
				conf = 3
			case pr < 0.45:
				conf = 1
			}
			if r.Float64() < 0.15 {
				conf = 1 + r.Intn(3)
			}
			c := conf
			q.hist = append(q.hist, Answer{Correct: ok, Conf: &c, At: now})
			if ok {
				q.s *= 2
				right++
			} else {
				q.s *= 1.2
			}
			q.seen, q.lastAt = true, now
			total++
		}
	}
	end := start.AddDate(0, 0, cfg.Days)
	var ret float64
	seen := 0
	for _, q := range qs {
		ret += q.recall(end)
		if q.seen {
			seen++
		}
	}
	o := SimOutcome{Retention: ret / float64(len(qs)), Attempted: float64(seen) / float64(len(qs))}
	if total > 0 {
		o.Accuracy = float64(right) / float64(total)
	}
	return o
}

// ---- summary statistics ----

type Stat struct {
	N        int     `json:"n"`
	Mean     float64 `json:"mean"`
	SD       float64 `json:"sd"`
	CILow    float64 `json:"ci_low"`
	CIHigh   float64 `json:"ci_high"`
	Wins     int     `json:"wins,omitempty"` // for paired differences: seeds where the difference was > 0
	Positive bool    `json:"-"`
}

var tCrit = map[int]float64{4: 2.776, 9: 2.262, 14: 2.145, 19: 2.093, 24: 2.064, 29: 2.045, 39: 2.023, 49: 2.009, 99: 1.984}

// tValue is the two-sided 95% Student-t critical value for df degrees of freedom (table, nearest lower entry).
func tValue(df int) float64 {
	best, v := 0, 1.96
	for d, c := range tCrit {
		if d <= df && d >= best {
			best, v = d, c
		}
	}
	if df < 4 {
		return 3.18
	}
	return v
}

func Summarise(x []float64) Stat {
	n := len(x)
	s := Stat{N: n}
	if n == 0 {
		return s
	}
	for _, v := range x {
		s.Mean += v
		if v > 0 {
			s.Wins++
		}
	}
	s.Mean /= float64(n)
	if n > 1 {
		for _, v := range x {
			s.SD += (v - s.Mean) * (v - s.Mean)
		}
		s.SD = math.Sqrt(s.SD / float64(n-1))
		h := tValue(n-1) * s.SD / math.Sqrt(float64(n))
		s.CILow, s.CIHigh = s.Mean-h, s.Mean+h
	} else {
		s.CILow, s.CIHigh = s.Mean, s.Mean
	}
	return s
}

type PolicyResult struct {
	Policy    Policy `json:"policy"`
	Retention Stat   `json:"retention"`
	Attempted Stat   `json:"attempted"`
	Accuracy  Stat   `json:"accuracy"`
}

type Comparison struct {
	Versus Policy `json:"versus"`
	Diff   Stat   `json:"retention_difference"` // adaptive minus the other, paired by seed
}

type ScenarioResult struct {
	Config      SimConfig      `json:"config"`
	Seeds       int            `json:"seeds"`
	Results     []PolicyResult `json:"results"`
	Comparisons []Comparison   `json:"comparisons"`
}

// RunScenario runs seeds 1..seeds for every policy.
func RunScenario(cfg SimConfig, seeds int) ScenarioResult {
	res := ScenarioResult{Config: cfg, Seeds: seeds}
	by := map[Policy][]SimOutcome{}
	for s := 1; s <= seeds; s++ {
		c := cfg
		c.Seed = int64(s)
		for _, p := range Policies {
			by[p] = append(by[p], Simulate(c, p))
		}
	}
	col := func(p Policy, f func(SimOutcome) float64) []float64 {
		var o []float64
		for _, x := range by[p] {
			o = append(o, f(x))
		}
		return o
	}
	for _, p := range Policies {
		res.Results = append(res.Results, PolicyResult{p,
			Summarise(col(p, func(o SimOutcome) float64 { return o.Retention })),
			Summarise(col(p, func(o SimOutcome) float64 { return o.Attempted })),
			Summarise(col(p, func(o SimOutcome) float64 { return o.Accuracy }))})
	}
	for _, p := range []Policy{PolicyRandom, PolicyOldest} {
		var d []float64
		for i := range by[PolicyAdaptive] {
			d = append(d, by[PolicyAdaptive][i].Retention-by[p][i].Retention)
		}
		res.Comparisons = append(res.Comparisons, Comparison{Versus: p, Diff: Summarise(d)})
	}
	return res
}

// ---- interval coverage on known truth ----

type CoverageRow struct {
	N        int     `json:"n"`
	P        float64 `json:"true_p"`
	Trials   int     `json:"trials"`
	Coverage float64 `json:"coverage"`
	Width    float64 `json:"mean_width"`
}

// IntervalCoverage draws n answers with a fixed true chance p, builds the topic-estimate interval, and
// counts how often it contains p. A 95% interval should contain it about 95% of the time.
func IntervalCoverage(n int, p float64, trials int, seed int64) CoverageRow {
	r := rand.New(rand.NewSource(seed))
	hit := 0
	var w float64
	for t := 0; t < trials; t++ {
		right := 0
		for i := 0; i < n; i++ {
			if r.Float64() < p {
				right++
			}
		}
		_, lo, hi := posterior(float64(right), float64(n-right))
		if lo <= p && p <= hi {
			hit++
		}
		w += hi - lo
	}
	return CoverageRow{N: n, P: p, Trials: trials, Coverage: float64(hit) / float64(trials), Width: w / float64(trials)}
}
