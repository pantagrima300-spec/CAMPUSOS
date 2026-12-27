package optlab

import (
	"errors"
	"fmt"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

type Task struct {
	ID         string
	Subject    string
	Minutes    int
	Priority   float64
	Difficulty int
	DueDay     int
	RevisionOf string
}

type Weights struct {
	Coverage   float64 `json:"coverage"`
	Deadline   float64 `json:"deadline"`
	Balance    float64 `json:"balance"`
	Switching  float64 `json:"switching"`
	Preference float64 `json:"preference"`
	Revision   float64 `json:"revision"`
}

var DefaultWeights = Weights{Coverage: 0.35, Deadline: 0.25, Balance: 0.15, Switching: 0.10, Preference: 0.10, Revision: 0.05}

func (w Weights) sum() float64 {
	return w.Coverage + w.Deadline + w.Balance + w.Switching + w.Preference + w.Revision
}

var WeightPresets = map[string]Weights{
	"default":        DefaultWeights,
	"coverage_first": {Coverage: 0.6, Deadline: 0.15, Balance: 0.1, Switching: 0.05, Preference: 0.05, Revision: 0.05},
	"deadline_first": {Coverage: 0.2, Deadline: 0.5, Balance: 0.1, Switching: 0.05, Preference: 0.1, Revision: 0.05},
	"equal":          {Coverage: 1, Deadline: 1, Balance: 1, Switching: 1, Preference: 1, Revision: 1},
}

type Problem struct {
	Days      []planner.Day
	Tasks     []Task
	Settings  planner.Settings
	Preferred []planner.Interval
	W         Weights

	units []unit
	free  [][]planner.Interval
	idx   map[string]int
}

type unit struct{ task, minutes int }

func (p *Problem) Check() error {
	if len(p.Days) == 0 || len(p.Tasks) == 0 {
		return errors.New("a problem needs at least one day and one task")
	}
	if p.Settings.SessionMinutes < planner.MinChunk || p.Settings.MaxMinutesPerDay < planner.MinChunk || p.Settings.BreakMinutes < 0 {
		return errors.New("invalid settings")
	}
	if p.W.sum() <= 0 {
		return errors.New("objective weights must sum to more than zero")
	}
	seen := map[string]bool{}
	for _, t := range p.Tasks {
		switch {
		case t.ID == "" || seen[t.ID]:
			return fmt.Errorf("task id %q is empty or repeated", t.ID)
		case t.Minutes < planner.MinChunk:
			return fmt.Errorf("task %s: minutes must be at least %d", t.ID, planner.MinChunk)
		case t.Priority <= 0:
			return fmt.Errorf("task %s: priority must be positive", t.ID)
		case t.DueDay >= len(p.Days):
			return fmt.Errorf("task %s: due day outside the horizon", t.ID)
		}
		seen[t.ID] = true
	}
	for _, t := range p.Tasks {
		if t.RevisionOf != "" && !seen[t.RevisionOf] {
			return fmt.Errorf("task %s revises an unknown task", t.ID)
		}
	}
	return nil
}

func (p *Problem) prepare() {
	if p.units != nil {
		return
	}
	p.idx = map[string]int{}
	for i, t := range p.Tasks {
		p.idx[t.ID] = i
		for rem := t.Minutes; rem > 0; {
			m := min(p.Settings.SessionMinutes, rem)
			p.units = append(p.units, unit{i, m})
			rem -= m
		}
	}
	p.free = make([][]planner.Interval, len(p.Days))
	for i, d := range p.Days {
		p.free[i] = d.Free()
	}
}

func (p *Problem) Dim() int {
	p.prepare()
	return 2 * len(p.units)
}

type Session struct{ Task, Day, Start, End int }

func (s Session) Minutes() int { return s.End - s.Start }

type Schedule struct{ Sessions []Session }
