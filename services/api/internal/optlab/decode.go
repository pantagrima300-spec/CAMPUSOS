package optlab

import (
	"sort"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

func (p *Problem) Decode(keys []float64) Schedule {
	p.prepare()
	u := len(p.units)
	order := make([]int, u)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return keys[order[a]] < keys[order[b]] })

	free := make([][]planner.Interval, len(p.free))
	load := make([]int, len(p.Days))
	for i := range p.free {
		free[i] = append([]planner.Interval(nil), p.free[i]...)
		load[i] = p.Days[i].Used
	}
	var out Schedule
	n := len(p.Days)
	for _, ui := range order {
		un := p.units[ui]
		pref := int(keys[u+ui] * float64(n))
		if pref >= n {
			pref = n - 1
		}
		if pref < 0 {
			pref = 0
		}
		for off := 0; off < n; off++ {
			d := (pref + off) % n
			if p.Settings.MaxMinutesPerDay-load[d] < un.minutes {
				continue
			}
			fi, start := p.bestSlot(free[d], un.minutes)
			if fi < 0 {
				continue
			}
			f := free[d][fi]
			out.Sessions = append(out.Sessions, Session{Task: un.task, Day: d, Start: start, End: start + un.minutes})
			load[d] += un.minutes

			var rest []planner.Interval
			if l := (planner.Interval{Start: f.Start, End: start - p.Settings.BreakMinutes}); l.Len() > 0 {
				rest = append(rest, l)
			}
			if r := (planner.Interval{Start: start + un.minutes + p.Settings.BreakMinutes, End: f.End}); r.Len() > 0 {
				rest = append(rest, r)
			}
			free[d] = append(append(append([]planner.Interval(nil), free[d][:fi]...), rest...), free[d][fi+1:]...)
			break
		}
	}
	return out
}

func overlap(a, b planner.Interval) int {
	lo, hi := max(a.Start, b.Start), min(a.End, b.End)
	if hi > lo {
		return hi - lo
	}
	return 0
}

func (p *Problem) bestSlot(free []planner.Interval, m int) (int, int) {
	bi, bs, bo := -1, 0, -1
	for fi, f := range free {
		if f.Len() < m {
			continue
		}
		cands := []int{f.Start}
		for _, pr := range p.Preferred {
			if s := max(f.Start, pr.Start); s+m <= f.End {
				cands = append(cands, s)
			}
		}
		for _, s := range cands {
			o := 0
			for _, pr := range p.Preferred {
				o += overlap(planner.Interval{Start: s, End: s + m}, pr)
			}
			if o > bo || (o == bo && bi >= 0 && fi == bi && s < bs) {
				bi, bs, bo = fi, s, o
			}
		}
		if len(p.Preferred) == 0 {
			return fi, f.Start
		}
	}
	return bi, bs
}
