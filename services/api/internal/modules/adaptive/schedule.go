package adaptive

import (
	"math"
	"time"
)

// Answer is one past attempt at a question, oldest first in a history.
type Answer struct {
	Correct bool
	Conf    *int // 1-3, optional
	At      time.Time
}

// Review is where a question stands in its spaced-repetition schedule.
type Review struct {
	Reps         int       // consecutive correct answers since the last miss
	IntervalDays int       // days to leave it after the last answer
	Ease         float64   // multiplier that grows for easy questions and shrinks for hard ones
	Due          time.Time // last answer + interval
}

const (
	startEase = 2.5
	minEase   = 1.3
)

// quality maps an answer to SM-2's 0-5 scale. A wrong answer is 1 (2 if it was a guess, since the miss was
// less of a surprise); a right answer is 3 if it was a guess, 4 by default, 5 if the student was very sure.
func quality(a Answer) int {
	c := 0
	if a.Conf != nil {
		c = *a.Conf
	}
	if !a.Correct {
		if c == 1 {
			return 2
		}
		return 1
	}
	switch c {
	case 1:
		return 3
	case 3:
		return 5
	}
	return 4
}

// Schedule folds a history into a review state. It is the SuperMemo SM-2 update with two changes of ours:
// the first intervals depend on how sure the student was (1, 2 or 4 days), and the second is 6 days.
// A miss resets the run and the interval to 1 day. It is a stateless function of the history, so the same
// attempts always give the same schedule. SM-2's constants are a published convention, not fitted to
// this student; treat the intervals as a sensible default rather than an optimum.
func Schedule(h []Answer) (Review, bool) {
	if len(h) == 0 {
		return Review{}, false
	}
	r := Review{Ease: startEase}
	for _, a := range h {
		q := quality(a)
		d := float64(5 - q)
		r.Ease = math.Max(minEase, r.Ease+0.1-d*(0.08+d*0.02))
		if q < 3 {
			r.Reps, r.IntervalDays = 0, 1
		} else {
			r.Reps++
			switch r.Reps {
			case 1:
				r.IntervalDays = map[int]int{3: 1, 4: 2, 5: 4}[q]
			case 2:
				r.IntervalDays = 6
			default:
				r.IntervalDays = int(math.Round(float64(r.IntervalDays) * r.Ease))
			}
		}
		r.Due = a.At.AddDate(0, 0, r.IntervalDays)
	}
	return r, true
}

// ---- topic estimates ----

// HalfLifeDays is how fast old answers count for less in a topic estimate. A convention, not a fitted value.
const HalfLifeDays = 30.0

type TopicEstimate struct {
	NodeID          string  `json:"node_id"`
	Title           string  `json:"title"`
	Attempts        int     `json:"attempts"` // raw count of answers
	EffectiveN      float64 `json:"effective_n"`
	Enough          bool    `json:"enough_evidence"` // EffectiveN >= MinEvidence
	Estimate        *int    `json:"estimate"`        // whole percent; nil unless Enough
	Low             *int    `json:"low"`
	High            *int    `json:"high"`
	ConfidentErrors int     `json:"confident_errors"` // wrong while very sure
	GuessedRight    int     `json:"guessed_right"`    // right while guessing
	Questions       int     `json:"questions"`
	DueNow          int     `json:"due_now"` // linked questions whose review date has passed
}

// Estimates summarises the student's answers to the questions linked to each confirmed topic as a
// recency-weighted Beta(1+right, 1+wrong) posterior: its mean and an approximate 95% interval. Each answer
// counts 0.5^(age/HalfLifeDays). The interval is a normal approximation and shows how little a handful of
// answers can say; it is an estimate of the student's own recent performance on their own questions, not a
// measure of knowledge or of an exam outcome.
func Estimates(s Snapshot, now time.Time) []TopicEstimate {
	type acc struct {
		right, wrong float64
		raw, ce, gr  int
		qs, due      int
	}
	by := map[string]*acc{}
	for _, q := range s.Questions {
		h := q.history()
		rv, hasRev := Schedule(h)
		for _, n := range q.Nodes {
			a := by[n]
			if a == nil {
				a = &acc{}
				by[n] = a
			}
			a.qs++
			if hasRev && !rv.Due.After(now) {
				a.due++
			}
			for _, x := range h {
				w := math.Pow(0.5, math.Max(0, now.Sub(x.At).Hours()/24)/HalfLifeDays)
				a.raw++
				if x.Correct {
					a.right += w
					if x.Conf != nil && *x.Conf == 1 {
						a.gr++
					}
				} else {
					a.wrong += w
					if x.Conf != nil && *x.Conf == 3 {
						a.ce++
					}
				}
			}
		}
	}
	out := make([]TopicEstimate, 0, len(by))
	for id, a := range by {
		t := TopicEstimate{NodeID: id, Attempts: a.raw, EffectiveN: math.Round((a.right+a.wrong)*100) / 100, ConfidentErrors: a.ce, GuessedRight: a.gr, Questions: a.qs, DueNow: a.due}
		if n, ok := s.Nodes[id]; ok {
			t.Title = n.Title
		}
		if t.EffectiveN >= MinEvidence { // compared after rounding, so three answers given seconds ago count as three
			mean, lo, hi := posterior(a.right, a.wrong)
			pct := func(v float64) *int { r := int(math.Round(v * 100)); return &r }
			t.Enough, t.Estimate, t.Low, t.High = true, pct(mean), pct(lo), pct(hi)
		}
		out = append(out, t)
	}
	sortEstimates(out)
	return out
}

// posterior returns the mean of Beta(1+right, 1+wrong) and an approximate 95% interval (normal
// approximation of that posterior, clamped to 0-1). The simulated coverage check (sim.go) measures how often
// it contains the true rate: 88% to 100% in cells with 3 to 10 answers, about 93% to 98% at 30 answers and 94% to 95% at 100. A
// Wilson interval was tried as a replacement and was not clearly better (its worst small-sample cell was
// lower), so the original was kept and the shortfall is documented in docs/adaptive-evaluation.md.
func posterior(right, wrong float64) (mean, lo, hi float64) {
	al, be := 1+right, 1+wrong
	mean = al / (al + be)
	sd := math.Sqrt(al * be / ((al + be) * (al + be) * (al + be + 1)))
	return mean, math.Min(1, math.Max(0, mean-1.96*sd)), math.Min(1, math.Max(0, mean+1.96*sd))
}
