// Package planner is the Smart Study Planner: topics, a transparent priority score,
// weekly availability and a deterministic greedy scheduler.
//
// The scoring weights are product assumptions, not validated educational science.
// They are explicit, returned with every score and kept in one place so they can be tuned.
package planner

import (
	"math"
	"time"
)

// Weights of the priority formula P = wD*D + wE*E + wC*C + wI*I + wR*R, each input on 0-100.
type Weights struct{ D, E, C, I, R float64 }

// DefaultWeights are the initial assumptions from the product specification.
var DefaultWeights = Weights{D: 0.30, E: 0.25, C: 0.20, I: 0.15, R: 0.10}

// Sum of the weights; the score stays on 0-100 only while this is 1.
func (w Weights) Sum() float64 { return w.D + w.E + w.C + w.I + w.R }

const (
	DeadlineHorizonDays = 14 // an open assignment further away than this adds no urgency
	ExamHorizonDays     = 30 // an exam further away than this adds no urgency
	RevisionHorizonDays = 14 // an in-progress topic untouched this long has maximum revision need
)

// ScoreInput is everything the score depends on. Hours are measured from "now";
// nil means there is no such assignment or exam.
type ScoreInput struct {
	Difficulty    int // 1-5
	Status        string
	LastStudiedOn *time.Time // date only
	NextDueHours  *float64   // nearest unfinished assignment of the subject (negative if overdue)
	NextExamHours *float64   // nearest upcoming exam of the subject
}

// Priority is a score with its components, so students can see why a topic ranks where it does.
type Priority struct {
	Score        float64 `json:"score"`
	Deadline     float64 `json:"deadline"`     // D
	Exam         float64 `json:"exam"`         // E
	Difficulty   float64 `json:"difficulty"`   // C
	Incompletion float64 `json:"incompletion"` // I
	Revision     float64 `json:"revision"`     // R
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// urgency maps "hours until" onto 0-100: 100 at 24h or less (including overdue), 0 at the horizon, linear between.
func urgency(hours float64, horizonDays int) float64 {
	h := float64(horizonDays) * 24
	return clamp(100*(h-hours)/(h-24), 0, 100)
}

// Score computes the priority of one topic at time now.
func Score(in ScoreInput, now time.Time, w Weights) Priority {
	var p Priority
	if in.NextDueHours != nil {
		p.Deadline = urgency(*in.NextDueHours, DeadlineHorizonDays)
	}
	if in.NextExamHours != nil {
		p.Exam = urgency(*in.NextExamHours, ExamHorizonDays)
	}
	p.Difficulty = clamp(float64(in.Difficulty-1)*25, 0, 100)
	switch in.Status {
	case "not_started":
		p.Incompletion = 100
	case "in_progress":
		p.Incompletion = 50
		if in.LastStudiedOn != nil {
			days := now.UTC().Truncate(24*time.Hour).Sub(in.LastStudiedOn.UTC().Truncate(24*time.Hour)).Hours() / 24
			p.Revision = clamp(100*days/RevisionHorizonDays, 0, 100)
		}
	}
	p.Score = round1(w.D*p.Deadline + w.E*p.Exam + w.C*p.Difficulty + w.I*p.Incompletion + w.R*p.Revision)
	return p
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
