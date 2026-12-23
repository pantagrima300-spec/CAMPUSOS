package optlab

import (
	"math"
	"sort"
)

// Breakdown reports each soft objective on a 0-1 scale (1 is best) and the weighted Score.
type Breakdown struct {
	Coverage   float64 `json:"coverage"`   // priority-weighted share of the work that was placed
	Deadline   float64 `json:"deadline"`   // priority-weighted share of deadline work placed on or before its due day
	Balance    float64 `json:"balance"`    // 1/(1+CV) of daily minutes over the days with free time
	Switching  float64 `json:"switching"`  // 1 - share of consecutive same-day sessions that change subject
	Preference float64 `json:"preference"` // share of placed minutes inside the preferred periods
	Revision   float64 `json:"revision"`   // share of revision minutes placed after the last session of the task they revise
	Score      float64 `json:"score"`
}

// Evaluate scores a schedule. It assumes the schedule is feasible (see Validate); it never changes it.
func (p *Problem) Evaluate(s Schedule) Breakdown {
	p.prepare()
	placed := make([]int, len(p.Tasks))
	byDay := make([][]Session, len(p.Days))
	load := make([]float64, len(p.Days))
	lastDay := make([]int, len(p.Tasks))
	for i := range lastDay {
		lastDay[i] = -1
	}
	var totalMin, prefMin int
	for _, ss := range s.Sessions {
		placed[ss.Task] += ss.Minutes()
		byDay[ss.Day] = append(byDay[ss.Day], ss)
		load[ss.Day] += float64(ss.Minutes())
		lastDay[ss.Task] = max(lastDay[ss.Task], ss.Day)
		totalMin += ss.Minutes()
		for _, pr := range p.Preferred {
			prefMin += overlap(pr, interval(ss.Start, ss.End))
		}
	}
	var b Breakdown

	var wDone, wAll, dueDone, dueAll float64
	for i, t := range p.Tasks {
		got := min(placed[i], t.Minutes)
		wDone += t.Priority * float64(got)
		wAll += t.Priority * float64(t.Minutes)
	}
	b.Coverage = ratio(wDone, wAll, 0)

	for _, ss := range s.Sessions {
		t := p.Tasks[ss.Task]
		if t.DueDay >= 0 && ss.Day <= t.DueDay {
			dueDone += t.Priority * float64(ss.Minutes())
		}
	}
	for _, t := range p.Tasks {
		if t.DueDay >= 0 {
			dueAll += t.Priority * float64(t.Minutes)
		}
	}
	b.Deadline = ratio(dueDone, dueAll, 1)

	var days []float64
	for i := range p.Days {
		if len(p.free[i]) > 0 {
			days = append(days, load[i]+float64(p.Days[i].Used))
		}
	}
	b.Balance = 0
	if len(days) > 0 {
		var mean float64
		for _, v := range days {
			mean += v
		}
		mean /= float64(len(days))
		if mean > 0 {
			var sd float64
			for _, v := range days {
				sd += (v - mean) * (v - mean)
			}
			sd = math.Sqrt(sd / float64(len(days)))
			b.Balance = 1 / (1 + sd/mean)
		}
	}

	var trans, switches int
	for _, ds := range byDay {
		sort.Slice(ds, func(i, j int) bool { return ds[i].Start < ds[j].Start })
		for k := 1; k < len(ds); k++ {
			trans++
			if p.Tasks[ds[k].Task].Subject != p.Tasks[ds[k-1].Task].Subject {
				switches++
			}
		}
	}
	b.Switching = 1 - ratio(float64(switches), float64(trans), 0)

	if len(p.Preferred) == 0 {
		b.Preference = 1
	} else {
		b.Preference = ratio(float64(prefMin), float64(totalMin), 0)
	}

	var revOK, revAll float64
	for i, t := range p.Tasks {
		if t.RevisionOf == "" {
			continue
		}
		revAll += float64(t.Minutes)
		base := p.idx[t.RevisionOf]
		for _, ss := range s.Sessions {
			if ss.Task == i && lastDay[base] >= 0 && ss.Day > lastDay[base] {
				revOK += float64(ss.Minutes())
			}
		}
	}
	b.Revision = ratio(revOK, revAll, 1)

	w := p.W
	b.Score = (w.Coverage*b.Coverage + w.Deadline*b.Deadline + w.Balance*b.Balance + w.Switching*b.Switching + w.Preference*b.Preference + w.Revision*b.Revision) / w.sum()
	return b
}

func ratio(a, b, whenEmpty float64) float64 {
	if b == 0 {
		return whenEmpty
	}
	return a / b
}
