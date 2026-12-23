// Package optlab is the Optimisation Research Lab: one study-scheduling problem, one set of hard
// constraints and one objective, shared by every algorithm so that comparisons are like for like.
//
// Nothing here touches the database or any real student's data. Problems are either generated (generate.go,
// seeded and reproducible) or built by a caller. Hard constraints are enforced by construction in the
// decoder AND re-checked by an independent validator, so "feasible" is measured, not assumed.
package optlab

import (
	"errors"
	"fmt"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

// Task is one block of study work.
type Task struct {
	ID         string
	Subject    string  // used for context switching
	Minutes    int     // total work, at least planner.MinChunk
	Priority   float64 // relative importance, > 0
	Difficulty int     // 1-5; enters the problem through Priority (see generate.go), not the objective
	DueDay     int     // index into Days; -1 = no deadline
	RevisionOf string  // ID of the task this revises; "" otherwise
}

// Weights set the soft objectives. They are normalised to sum to 1 when used.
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

// WeightPresets are alternative objective weightings used to check how much a conclusion depends on the
// default, which is our own judgement.
var WeightPresets = map[string]Weights{
	"default":        DefaultWeights,
	"coverage_first": {Coverage: 0.6, Deadline: 0.15, Balance: 0.1, Switching: 0.05, Preference: 0.05, Revision: 0.05},
	"deadline_first": {Coverage: 0.2, Deadline: 0.5, Balance: 0.1, Switching: 0.05, Preference: 0.1, Revision: 0.05},
	"equal":          {Coverage: 1, Deadline: 1, Balance: 1, Switching: 1, Preference: 1, Revision: 1},
}

// Problem is a complete scheduling instance.
type Problem struct {
	Days      []planner.Day
	Tasks     []Task
	Settings  planner.Settings
	Preferred []planner.Interval // preferred study periods (minutes since midnight), applied to every day
	W         Weights

	units []unit // derived, see prepare
	free  [][]planner.Interval
	idx   map[string]int
}

type unit struct{ task, minutes int }

// Check validates the instance itself, before any algorithm sees it.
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

// prepare derives the session units and free intervals once.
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

// Dim is the length of a search vector: one ordering key and one day-preference key per session unit.
func (p *Problem) Dim() int {
	p.prepare()
	return 2 * len(p.units)
}

// Session is one placed block of study.
type Session struct{ Task, Day, Start, End int }

func (s Session) Minutes() int { return s.End - s.Start }

// Schedule is a set of sessions; minutes of a task that are not placed are simply absent.
type Schedule struct{ Sessions []Session }
