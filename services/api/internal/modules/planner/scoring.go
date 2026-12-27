package planner

import (
	"math"
	"time"
)

type Weights struct{ D, E, C, I, R float64 }

var DefaultWeights = Weights{D: 0.30, E: 0.25, C: 0.20, I: 0.15, R: 0.10}

func (w Weights) Sum() float64 { return w.D + w.E + w.C + w.I + w.R }

const (
	DeadlineHorizonDays = 14
	ExamHorizonDays     = 30
	RevisionHorizonDays = 14
)

type ScoreInput struct {
	Difficulty    int
	Status        string
	LastStudiedOn *time.Time
	NextDueHours  *float64
	NextExamHours *float64
}

type Priority struct {
	Score        float64 `json:"score"`
	Deadline     float64 `json:"deadline"`
	Exam         float64 `json:"exam"`
	Difficulty   float64 `json:"difficulty"`
	Incompletion float64 `json:"incompletion"`
	Revision     float64 `json:"revision"`
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func urgency(hours float64, horizonDays int) float64 {
	h := float64(horizonDays) * 24
	return clamp(100*(h-hours)/(h-24), 0, 100)
}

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
