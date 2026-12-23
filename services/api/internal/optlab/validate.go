package optlab

import (
	"fmt"
	"sort"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

func interval(a, b int) planner.Interval { return planner.Interval{Start: a, End: b} }

// Violations checks the hard constraints independently of how the schedule was produced:
//  1. every session lies inside the day's availability and outside classes and earlier sessions;
//  2. no two sessions overlap, and two sessions in the same stretch of free time keep a break between them;
//  3. a day's minutes (including already completed ones) never exceed the daily limit;
//  4. no task gets more minutes than it asked for.
//
// It returns every violation found, not just the first.
func (p *Problem) Violations(s Schedule) []string {
	p.prepare()
	var v []string
	byDay := make([][]Session, len(p.Days))
	got := make([]int, len(p.Tasks))
	for _, ss := range s.Sessions {
		if ss.Task < 0 || ss.Task >= len(p.Tasks) || ss.Day < 0 || ss.Day >= len(p.Days) || ss.End <= ss.Start {
			v = append(v, fmt.Sprintf("malformed session %+v", ss))
			continue
		}
		byDay[ss.Day] = append(byDay[ss.Day], ss)
		got[ss.Task] += ss.Minutes()
	}
	for d, ds := range byDay {
		sort.Slice(ds, func(i, j int) bool { return ds[i].Start < ds[j].Start })
		load := p.Days[d].Used
		for k, ss := range ds {
			load += ss.Minutes()
			home := -1
			for fi, f := range p.free[d] {
				if ss.Start >= f.Start && ss.End <= f.End {
					home = fi
				}
			}
			if home < 0 {
				v = append(v, fmt.Sprintf("day %d: session %d-%d is outside free time (availability minus classes)", d, ss.Start, ss.End))
			}
			if k > 0 {
				prev := ds[k-1]
				switch {
				case ss.Start < prev.End:
					v = append(v, fmt.Sprintf("day %d: sessions overlap (%d-%d and %d-%d)", d, prev.Start, prev.End, ss.Start, ss.End))
				case home >= 0 && prev.Start >= p.free[d][home].Start && prev.End <= p.free[d][home].End && ss.Start-prev.End < p.Settings.BreakMinutes:
					v = append(v, fmt.Sprintf("day %d: less than %d minutes between sessions", d, p.Settings.BreakMinutes))
				}
			}
		}
		if load > p.Settings.MaxMinutesPerDay {
			v = append(v, fmt.Sprintf("day %d: %d minutes exceeds the daily limit of %d", d, load, p.Settings.MaxMinutesPerDay))
		}
	}
	for i, t := range p.Tasks {
		if got[i] > t.Minutes {
			v = append(v, fmt.Sprintf("task %s: %d minutes placed, only %d requested", t.ID, got[i], t.Minutes))
		}
	}
	return v
}

// Unscheduled counts tasks that did not get all their minutes.
func (p *Problem) Unscheduled(s Schedule) int {
	got := make([]int, len(p.Tasks))
	for _, ss := range s.Sessions {
		got[ss.Task] += ss.Minutes()
	}
	n := 0
	for i, t := range p.Tasks {
		if got[i] < t.Minutes {
			n++
		}
	}
	return n
}
