// Package diagnosis suggests possible causes of a student's wrong practice answers using simple, visible
// rules over the student's own history. It is a baseline: every output is a hypothesis with its evidence and
// a "likely"/"possible" label, never a verdict, and the data cannot separate several causes (for example an
// incorrect formula from a reasoning error), which are then reported as unclear. No language model is used.
package diagnosis

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const EngineVersion = "1.0"

const (
	CatCalculation = "calculation_error"
	CatPrereq      = "missing_prerequisite"
	CatConceptual  = "conceptual_misunderstanding"
	CatSlip        = "careless_slip"
	CatUnclear     = "unclear"
)

var Categories = []string{CatCalculation, CatPrereq, CatConceptual, CatSlip, CatUnclear}

// Strength orders evidence; it is not a probability.
type Strength int

const (
	Weak Strength = iota + 1
	Medium
)

func (s Strength) Label() string {
	if s >= Medium {
		return "likely"
	}
	return "possible"
}

type Prereq struct {
	ID       string
	Title    string
	Attempts int
	Correct  int
}

// Facts is everything the rules may look at for one wrong attempt.
type Facts struct {
	Kind            string // mcq, numerical, short
	Correct         bool
	Confidence      *int // 1..3, self-reported
	Seconds         *int // client-reported, unverified
	MedianSeconds   *int // the student's own median over timed attempts, nil when fewer than 10
	NumericResponse *float64
	NumericAnswer   *float64
	Tolerance       *float64
	PriorWrong      int        // earlier wrong attempts at this question
	PriorRight      int        // earlier right attempts
	LastPriorRight  *time.Time // when the most recent earlier right attempt happened
	LastPriorWrong  bool       // the most recent earlier attempt was wrong
	TopicAttempts   int        // recent attempts across the question's linked topics (90 days), including this one
	TopicCorrect    int
	WeakPrereqs     []Prereq // confirmed prerequisites with enough attempts and low accuracy
}

type Hypothesis struct {
	Category string   `json:"category"`
	Strength Strength `json:"-"`
	Label    string   `json:"label"` // likely | possible
	Evidence []string `json:"evidence"`
}

type Diagnosis struct {
	Primary       string       `json:"primary"`
	Label         string       `json:"label"` // likely | possible | unclear
	Hypotheses    []Hypothesis `json:"hypotheses"`
	Explanation   string       `json:"explanation"`
	Limits        string       `json:"limits"`
	EngineVersion string       `json:"engine_version"`
}

const (
	MinPrereqAttempts = 3
	WeakPrereqBelow   = 0.5
	minTopicAttempts  = 4
	topicWeakBelow    = 0.4
	nearMissRel       = 0.05
	rushedFraction    = 0.25
)

// Diagnose returns the ranked hypotheses for one attempt. A correct attempt yields nil.
func Diagnose(f Facts) *Diagnosis {
	if f.Correct {
		return nil
	}
	var hs []Hypothesis
	add := func(h *Hypothesis) {
		if h != nil {
			h.Label = h.Strength.Label()
			hs = append(hs, *h)
		}
	}
	add(calculation(f))
	add(prerequisite(f))
	add(conceptual(f))
	add(slip(f))
	// Ranked: strength first, then a fixed order so equal strengths are deterministic.
	order := map[string]int{CatCalculation: 0, CatPrereq: 1, CatConceptual: 2, CatSlip: 3}
	sort.SliceStable(hs, func(i, j int) bool {
		if hs[i].Strength != hs[j].Strength {
			return hs[i].Strength > hs[j].Strength
		}
		return order[hs[i].Category] < order[hs[j].Category]
	})
	d := &Diagnosis{Hypotheses: hs, EngineVersion: EngineVersion, Limits: limits}
	if len(hs) == 0 {
		d.Primary, d.Label = CatUnclear, "unclear"
		d.Hypotheses = []Hypothesis{}
		d.Explanation = Explain(CatUnclear)
		return d
	}
	d.Primary, d.Label = hs[0].Category, hs[0].Label
	d.Explanation = Explain(d.Primary)
	return d
}

const limits = "These are hypotheses from simple rules over your own answer history, not findings. The data cannot tell an incorrect formula from a reasoning error, and it contains none of your working. Tell us when a diagnosis is wrong: that is how its accuracy can be checked."

func calculation(f Facts) *Hypothesis {
	if f.Kind != "numerical" || f.NumericResponse == nil || f.NumericAnswer == nil {
		return nil
	}
	r, a := *f.NumericResponse, *f.NumericAnswer
	if math.IsNaN(r) || math.IsInf(r, 0) || a == 0 {
		return nil
	}
	if almost(r, -a) {
		return &Hypothesis{Category: CatCalculation, Strength: Medium, Evidence: []string{fmt.Sprintf("Your answer %s is the expected answer with its sign flipped.", num(r))}}
	}
	if r != 0 {
		ratio := math.Abs(r / a)
		for k := -3; k <= 3; k++ {
			if k == 0 {
				continue
			}
			if almost(ratio, math.Pow(10, float64(k))) {
				return &Hypothesis{Category: CatCalculation, Strength: Medium, Evidence: []string{fmt.Sprintf("Your answer %s is the expected answer times 10^%d (a slipped decimal point or unit).", num(r), k)}}
			}
		}
	}
	rel := math.Abs(r-a) / math.Abs(a)
	tol := 0.0
	if f.Tolerance != nil {
		tol = *f.Tolerance
	}
	if rel <= nearMissRel {
		s := Weak
		if tol > 0 && math.Abs(r-a) <= 5*tol {
			s = Medium
		}
		return &Hypothesis{Category: CatCalculation, Strength: s, Evidence: []string{fmt.Sprintf("Your answer %s is within %.1f%% of the expected answer but outside the accepted tolerance (rounding or an arithmetic slip).", num(r), rel*100)}}
	}
	return nil
}

func almost(x, y float64) bool {
	if x == y {
		return true
	}
	d := math.Abs(x - y)
	return d <= 1e-6*math.Max(math.Abs(x), math.Abs(y))
}

func num(v float64) string { return fmt.Sprintf("%g", v) }

func prerequisite(f Facts) *Hypothesis {
	var ev []string
	for _, p := range f.WeakPrereqs {
		if p.Attempts >= MinPrereqAttempts && float64(p.Correct)/float64(p.Attempts) < WeakPrereqBelow {
			ev = append(ev, fmt.Sprintf("Prerequisite “%s”: %d of %d answers right recently.", p.Title, p.Correct, p.Attempts))
		}
	}
	if len(ev) == 0 {
		return nil
	}
	return &Hypothesis{Category: CatPrereq, Strength: Medium, Evidence: ev}
}

func conceptual(f Facts) *Hypothesis {
	var ev []string
	s := Weak
	sure := f.Confidence != nil && *f.Confidence == 3
	if sure && f.Kind != "numerical" {
		ev = append(ev, "You said you were very sure, yet the answer was wrong.")
		s = Medium
	}
	if f.PriorWrong >= 2 && f.PriorRight == 0 {
		ev = append(ev, fmt.Sprintf("You have now missed this question %d times and never got it right.", f.PriorWrong+1))
		s = Medium
	}
	if f.TopicAttempts >= minTopicAttempts && float64(f.TopicCorrect)/float64(f.TopicAttempts) < topicWeakBelow {
		ev = append(ev, fmt.Sprintf("Only %d of %d recent answers on this topic were right.", f.TopicCorrect, f.TopicAttempts))
	}
	if sure && f.Kind == "numerical" && len(ev) == 0 {
		ev = append(ev, "You said you were very sure of a numerical answer that was wrong and matches no simple slip.")
	}
	if len(ev) == 0 {
		return nil
	}
	return &Hypothesis{Category: CatConceptual, Strength: s, Evidence: ev}
}

func slip(f Facts) *Hypothesis {
	var ev []string
	s := Weak
	if f.PriorRight > 0 && f.LastPriorRight != nil && !f.LastPriorWrong {
		ev = append(ev, fmt.Sprintf("You answered this correctly last time (%s).", f.LastPriorRight.Format("2 Jan")))
		s = Medium
	} else if f.PriorRight > 0 {
		ev = append(ev, "You have answered this correctly before.")
	}
	if f.Seconds != nil && f.MedianSeconds != nil && *f.MedianSeconds > 0 && float64(*f.Seconds) <= rushedFraction*float64(*f.MedianSeconds) {
		ev = append(ev, fmt.Sprintf("You answered in %ds, much faster than your usual %ds (times are reported by your device).", *f.Seconds, *f.MedianSeconds))
	}
	if len(ev) == 0 {
		return nil
	}
	return &Hypothesis{Category: CatSlip, Strength: s, Evidence: ev}
}

var explanations = map[string]string{
	CatCalculation: "The method may have been right but the arithmetic, rounding or units slipped. Redo the working step by step and check signs, powers of ten and units.",
	CatPrereq:      "An idea this topic builds on looks shaky. Practise the prerequisite first, then come back.",
	CatConceptual:  "You may hold an idea that is not quite right. Re-read the explanation or your notes for this topic, then explain it in your own words before trying again.",
	CatSlip:        "This looks like something you can do but missed this time. Slow down, re-read the question, and check your answer before submitting.",
	CatUnclear:     "Nothing in your history points to a specific cause. That is a real result, not a failure to look: check the model answer or explanation and note what differed.",
}

// Explain is fixed guidance for a category, not an explanation of the underlying subject matter.
func Explain(cat string) string { return explanations[cat] }
