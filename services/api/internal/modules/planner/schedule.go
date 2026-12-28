package planner

import (
	"fmt"
	"sort"
	"time"
)

type Interval struct{ Start, End int }

func (i Interval) Len() int { return i.End - i.Start }

const MinChunk = 15

type Settings struct {
	MaxMinutesPerDay int
	SessionMinutes   int
	BreakMinutes     int
}

var DefaultSettings = Settings{MaxMinutesPerDay: 240, SessionMinutes: 50, BreakMinutes: 10}

type Job struct {
	TopicID          string
	Priority         float64
	RemainingMinutes int
	Order            int
}

type Day struct {
	Date    string
	Windows []Interval
	Blocked []Interval
	Used    int
	From    int
	Skip    bool
}

type Placed struct {
	TopicID string
	Date    string
	Start   int
	End     int
}

func (p Placed) Minutes() int { return p.End - p.Start }

type Unplaced struct {
	TopicID          string
	RemainingMinutes int
	Reason           string
}

type Result struct {
	Placed   []Placed
	Unplaced []Unplaced
}

func subtract(free []Interval, blocked []Interval) []Interval {
	out := append([]Interval(nil), free...)
	for _, b := range blocked {
		var next []Interval
		for _, f := range out {
			if b.End <= f.Start || b.Start >= f.End {
				next = append(next, f)
				continue
			}
			if b.Start > f.Start {
				next = append(next, Interval{f.Start, b.Start})
			}
			if b.End < f.End {
				next = append(next, Interval{b.End, f.End})
			}
		}
		out = next
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func merge(in []Interval) []Interval {
	if len(in) == 0 {
		return nil
	}
	v := append([]Interval(nil), in...)
	sort.Slice(v, func(i, j int) bool { return v[i].Start < v[j].Start })
	out := []Interval{v[0]}
	for _, x := range v[1:] {
		if last := &out[len(out)-1]; x.Start <= last.End {
			last.End = max(last.End, x.End)
		} else {
			out = append(out, x)
		}
	}
	return out
}

func (d Day) Free() []Interval {
	if d.Skip {
		return nil
	}
	var w []Interval
	for _, x := range d.Windows {
		if x.End > d.From {
			w = append(w, Interval{max(x.Start, d.From), x.End})
		}
	}
	free := subtract(merge(w), d.Blocked)
	out := free[:0]
	for _, f := range free {
		if f.Len() > 0 {
			out = append(out, f)
		}
	}
	return out
}

func Schedule(days []Day, jobs []Job, s Settings) Result {
	if s.SessionMinutes < MinChunk {
		s.SessionMinutes = MinChunk
	}
	free := make([][]Interval, len(days))
	load := make([]int, len(days))
	totalFree := 0
	for i, d := range days {
		free[i] = d.Free()
		load[i] = d.Used
		for _, f := range free[i] {
			totalFree += f.Len()
		}
	}

	ordered := append([]Job(nil), jobs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Priority != ordered[j].Priority {
			return ordered[i].Priority > ordered[j].Priority
		}
		if ordered[i].Order != ordered[j].Order {
			return ordered[i].Order < ordered[j].Order
		}
		return ordered[i].TopicID < ordered[j].TopicID
	})

	var res Result
	for _, job := range ordered {
		remaining := job.RemainingMinutes
		for remaining > 0 {
			want := min(s.SessionMinutes, remaining)
			di, fi, got := pick(days, free, load, want, s)
			if di < 0 {
				res.Unplaced = append(res.Unplaced, Unplaced{TopicID: job.TopicID, RemainingMinutes: remaining, Reason: reason(totalFree, load, days, s)})
				break
			}
			f := free[di][fi]
			res.Placed = append(res.Placed, Placed{TopicID: job.TopicID, Date: days[di].Date, Start: f.Start, End: f.Start + got})
			load[di] += got
			remaining -= got

			used := min(got+s.BreakMinutes, f.Len())
			if rest := f.Len() - used; rest > 0 {
				free[di][fi] = Interval{f.Start + used, f.End}
			} else {
				free[di] = append(free[di][:fi:fi], free[di][fi+1:]...)
			}
		}
	}
	return res
}

func pick(days []Day, free [][]Interval, load []int, want int, s Settings) (day, interval, minutes int) {
	best, bestF, bestLen := -1, -1, 0
	for i := range days {
		room := s.MaxMinutesPerDay - load[i]
		if room < MinChunk {
			continue
		}
		for fi, f := range free[i] {
			if f.Len() >= want && room >= want {
				if best < 0 || load[i] < load[best] {
					best, bestF, bestLen = i, fi, want
				}
				break
			}
		}
	}
	if best >= 0 {
		return best, bestF, bestLen
	}

	for i := range days {
		room := s.MaxMinutesPerDay - load[i]
		for fi, f := range free[i] {
			n := min(f.Len(), room, want)
			if n >= MinChunk && n > bestLen {
				best, bestF, bestLen = i, fi, n
			}
		}
	}
	if best >= 0 {
		return best, bestF, bestLen
	}
	return -1, -1, 0
}

func reason(totalFree int, load []int, days []Day, s Settings) string {
	if totalFree < MinChunk {
		return "no free time in your availability this week (after classes and your other sessions)"
	}
	for i, d := range days {
		if !d.Skip && s.MaxMinutesPerDay-load[i] < MinChunk {
			return "your daily study limit is reached on the days that have free time"
		}
	}
	return "the remaining free slots are shorter than the minimum session"
}

func HHMM(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func ParseHHMM(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func IsoWeekday(t time.Time) int {
	if w := int(t.Weekday()); w != 0 {
		return w
	}
	return 7
}
