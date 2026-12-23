package adaptive

import (
	"math"
	"sort"
	"time"
)

// This file measures how well the engine's own signals hold up on a student's real history. Every figure
// carries its sample size, small samples are labelled as such, and nothing here is a causal claim.

// MinForVerdict is the number of scored answers below which no comparison is called.
const MinForVerdict = 30

// MinPerBin is the number of answers a confidence level needs before it is compared with the others.
const MinPerBin = 5

type CalBin struct {
	Confidence int      `json:"confidence"`
	N          int      `json:"n"`
	Correct    int      `json:"correct"`
	Accuracy   *float64 `json:"accuracy"`
	Low        *float64 `json:"low"`
	High       *float64 `json:"high"`
}

type Forecast struct {
	N             int      `json:"n"`              // answers scored
	Brier         *float64 `json:"brier"`          // topic estimate (lower is better)
	BaselineBrier *float64 `json:"baseline_brier"` // the student's running overall accuracy
	Verdict       string   `json:"verdict"`
}

type ReviewTiming struct {
	Repeats      int      `json:"repeats"` // answers to a question that had been answered before
	BeforeN      int      `json:"before_due_n"`
	BeforeAcc    *float64 `json:"before_due_accuracy"`
	AtOrAfterN   int      `json:"at_or_after_due_n"`
	AtOrAfterAcc *float64 `json:"at_or_after_due_accuracy"`
	Note         string   `json:"note"`
}

type Coverage struct {
	Questions          int `json:"questions"`
	Attempted          int `json:"attempted"`
	LinkedToTopic      int `json:"linked_to_topic"`
	Topics             int `json:"topics"`
	TopicsWithEvidence int `json:"topics_with_evidence"`
	AttemptsWithConf   int `json:"attempts_with_confidence"`
	Attempts           int `json:"attempts"`
}

type Trend struct {
	FirstN    int      `json:"first_half_n"`
	FirstAcc  *float64 `json:"first_half_accuracy"`
	SecondN   int      `json:"second_half_n"`
	SecondAcc *float64 `json:"second_half_accuracy"`
}

type Engagement struct {
	Sessions         int `json:"sessions"`
	AdaptiveSessions int `json:"adaptive_sessions"`
	ActiveDays       int `json:"active_days"`
}

type Evaluation struct {
	Calibration     []CalBin     `json:"calibration"`
	CalibrationNote string       `json:"calibration_note"`
	Forecast        Forecast     `json:"forecast"`
	Reviews         ReviewTiming `json:"reviews"`
	Coverage        Coverage     `json:"coverage"`
	Trend           Trend        `json:"trend"`
	Engagement      Engagement   `json:"engagement"`
	NotMeasured     []string     `json:"not_measured"`
	Statement       string       `json:"statement"`
}

const EvaluationStatement = "These figures describe your own answers so far, with the number of answers behind each one. " +
	"With few answers they are mostly noise, and none of them shows that the suggestions made you learn faster."

type event struct {
	at      time.Time
	correct bool
	conf    *int
	group   string
	qid     string
}

func events(s Snapshot) []event {
	var ev []event
	for _, q := range s.Questions {
		g := "subject:" + q.SubjectID
		if len(q.Nodes) > 0 {
			g = q.Nodes[0]
		}
		for _, a := range q.History {
			ev = append(ev, event{a.At, a.Correct, a.Conf, g, q.ID})
		}
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].at.Before(ev[j].at) })
	return ev
}

func accOf(c, n int) *float64 { return ratio(c, n) }

func ratio(c, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := float64(c) / float64(n)
	return &v
}

// Evaluate computes the student-level report from a snapshot (its histories must be filled in).
func Evaluate(s Snapshot, now time.Time) Evaluation {
	ev := events(s)
	out := Evaluation{Statement: EvaluationStatement}

	// ---- confidence calibration: does "very sure" go with more right answers than "guessing"? ----
	bins := [3]CalBin{{Confidence: 1}, {Confidence: 2}, {Confidence: 3}}
	withConf := 0
	for _, e := range ev {
		if e.conf != nil && *e.conf >= 1 && *e.conf <= 3 {
			b := &bins[*e.conf-1]
			b.N++
			if e.correct {
				b.Correct++
			}
			withConf++
		}
	}
	enough := true
	for i := range bins {
		b := &bins[i]
		b.Accuracy = accOf(b.Correct, b.N)
		if b.N > 0 {
			lo, hi := wilson(b.Correct, b.N)
			b.Low, b.High = &lo, &hi
		}
		if b.N < MinPerBin {
			enough = false
		}
	}
	out.Calibration = bins[:]
	switch {
	case !enough:
		out.CalibrationNote = "Not enough rated answers at every level to compare them (each level needs at least 5)."
	case *bins[0].Accuracy <= *bins[1].Accuracy && *bins[1].Accuracy <= *bins[2].Accuracy:
		out.CalibrationNote = "Your confidence rises with your accuracy, which is what a useful rating should do."
	default:
		out.CalibrationNote = "Your confidence does not track your accuracy yet (a higher rating did not always mean more right answers), so treat the confidence-based reasons with care."
	}

	// ---- walk-forward forecast: would the topic estimate have predicted each answer better than a flat guess? ----
	type tally struct{ right, wrong float64 }
	groups := map[string]*tally{}
	var seen []event
	var sumEst, sumBase float64
	scored := 0
	allRight, allN := 0.0, 0.0
	for _, e := range ev {
		g := groups[e.group]
		if g == nil {
			g = &tally{}
			groups[e.group] = g
		}
		// decay the group's earlier answers to this answer's time
		var r, w float64
		for _, p := range seen {
			if p.group != e.group {
				continue
			}
			wt := math.Pow(0.5, math.Max(0, e.at.Sub(p.at).Hours()/24)/HalfLifeDays)
			if p.correct {
				r += wt
			} else {
				w += wt
			}
		}
		if r+w >= MinEvidence {
			est := (1 + r) / (2 + r + w)
			base := 0.5
			if allN > 0 {
				base = allRight / allN
			}
			y := 0.0
			if e.correct {
				y = 1
			}
			sumEst += (est - y) * (est - y)
			sumBase += (base - y) * (base - y)
			scored++
		}
		seen = append(seen, e)
		allN++
		if e.correct {
			allRight++
		}
	}
	out.Forecast.N = scored
	if scored > 0 {
		b, bb := sumEst/float64(scored), sumBase/float64(scored)
		out.Forecast.Brier, out.Forecast.BaselineBrier = &b, &bb
	}
	switch {
	case scored < MinForVerdict:
		out.Forecast.Verdict = "Too few answers to judge (needs at least 30 answers on topics with 3 or more earlier answers)."
	case sumEst < sumBase:
		out.Forecast.Verdict = "The topic estimate predicted your answers somewhat better than your overall accuracy alone."
	default:
		out.Forecast.Verdict = "The topic estimate did not predict your answers better than your overall accuracy alone."
	}

	// ---- do answers at or after the review date go worse than answers before it? ----
	var bn, bc, an, ac int
	for _, q := range s.Questions {
		for k := 1; k < len(q.History); k++ {
			rv, _ := Schedule(q.History[:k])
			if q.History[k].At.Before(rv.Due) {
				bn++
				if q.History[k].Correct {
					bc++
				}
			} else {
				an++
				if q.History[k].Correct {
					ac++
				}
			}
		}
	}
	out.Reviews = ReviewTiming{Repeats: bn + an, BeforeN: bn, BeforeAcc: accOf(bc, bn), AtOrAfterN: an, AtOrAfterAcc: accOf(ac, an),
		Note: "If the schedule is useful, repeats made after the review date should go somewhat worse than ones made before it. Repeats also differ in question and timing, so this is only a hint."}

	// ---- coverage ----
	cv := Coverage{Questions: len(s.Questions), Attempts: len(ev), AttemptsWithConf: withConf}
	for _, q := range s.Questions {
		if len(q.History) > 0 {
			cv.Attempted++
		}
		if len(q.Nodes) > 0 {
			cv.LinkedToTopic++
		}
	}
	for _, t := range Estimates(s, now) {
		cv.Topics++
		if t.Enough {
			cv.TopicsWithEvidence++
		}
	}
	out.Coverage = cv

	// ---- descriptive trend ----
	h := len(ev) / 2
	count := func(es []event) (int, int) {
		c := 0
		for _, e := range es {
			if e.correct {
				c++
			}
		}
		return c, len(es)
	}
	c1, n1 := count(ev[:h])
	c2, n2 := count(ev[h:])
	out.Trend = Trend{FirstN: n1, FirstAcc: accOf(c1, n1), SecondN: n2, SecondAcc: accOf(c2, n2)}

	// ---- engagement ----
	days := map[string]bool{}
	for _, e := range ev {
		days[e.at.UTC().Format("2006-01-02")] = true
	}
	out.Engagement = Engagement{Sessions: s.Sessions, AdaptiveSessions: s.AdaptiveSessions, ActiveDays: len(days)}

	out.NotMeasured = []string{
		"Whether following the suggestions improves learning: that needs a controlled comparison, which one student's history cannot give.",
		"Whether the suggested questions were the most relevant ones: suggestions are not logged, only whether a session was started from them.",
		"Any link to exam marks: CampusOS has no verified results.",
	}
	return out
}
