package adaptive

import (
	"math"
	"time"
)

type Answer struct {
	Correct bool
	Conf    *int
	At      time.Time
}

type Review struct {
	Reps         int
	IntervalDays int
	Ease         float64
	Due          time.Time
}

const (
	startEase = 2.5
	minEase   = 1.3
)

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

const HalfLifeDays = 30.0

type TopicEstimate struct {
	NodeID          string  `json:"node_id"`
	Title           string  `json:"title"`
	Attempts        int     `json:"attempts"`
	EffectiveN      float64 `json:"effective_n"`
	Enough          bool    `json:"enough_evidence"`
	Estimate        *int    `json:"estimate"`
	Low             *int    `json:"low"`
	High            *int    `json:"high"`
	ConfidentErrors int     `json:"confident_errors"`
	GuessedRight    int     `json:"guessed_right"`
	Questions       int     `json:"questions"`
	DueNow          int     `json:"due_now"`
}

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
		if t.EffectiveN >= MinEvidence {
			mean, lo, hi := posterior(a.right, a.wrong)
			pct := func(v float64) *int { r := int(math.Round(v * 100)); return &r }
			t.Enough, t.Estimate, t.Low, t.High = true, pct(mean), pct(lo), pct(hi)
		}
		out = append(out, t)
	}
	sortEstimates(out)
	return out
}

func posterior(right, wrong float64) (mean, lo, hi float64) {
	al, be := 1+right, 1+wrong
	mean = al / (al + be)
	sd := math.Sqrt(al * be / ((al + be) * (al + be) * (al + be + 1)))
	return mean, math.Min(1, math.Max(0, mean-1.96*sd)), math.Min(1, math.Max(0, mean+1.96*sd))
}
