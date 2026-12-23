package optlab

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
)

// Workloads vary how much work there is relative to the time available. Demand is the ratio of total task
// minutes to the usable capacity (free time capped by the daily limit).
var Workloads = []string{"light", "medium", "heavy", "overloaded"}

var demand = map[string]float64{"light": 0.35, "medium": 0.7, "heavy": 1.0, "overloaded": 1.4}
var taskCount = map[string]int{"light": 6, "medium": 10, "heavy": 14, "overloaded": 18}

// Generate builds a reproducible synthetic week: the same workload and seed always give the same problem.
// The week is invented (evening availability on weekdays, longer windows at weekends, some evening classes);
// it is a test bed, not a model of any real student.
func Generate(workload string, seed int64) (*Problem, error) {
	dem, ok := demand[workload]
	if !ok {
		return nil, fmt.Errorf("unknown workload %q", workload)
	}
	r := rand.New(rand.NewSource(seed))
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC) // a Monday
	p := &Problem{Settings: planner.DefaultSettings, W: DefaultWeights, Preferred: []planner.Interval{{Start: 18 * 60, End: 21 * 60}}}
	for i := 0; i < 7; i++ {
		d := planner.Day{Date: start.AddDate(0, 0, i).Format("2006-01-02")}
		if i < 5 {
			d.Windows = []planner.Interval{{Start: 17 * 60, End: 22 * 60}}
			if r.Float64() < 0.5 {
				s := 18*60 + 30*r.Intn(3)
				d.Blocked = []planner.Interval{{Start: s, End: s + 90}}
			}
		} else {
			d.Windows = []planner.Interval{{Start: 9 * 60, End: 13 * 60}, {Start: 15 * 60, End: 19 * 60}}
		}
		p.Days = append(p.Days, d)
	}
	capacity := 0
	for _, d := range p.Days {
		f := 0
		for _, iv := range d.Free() {
			f += iv.Len()
		}
		capacity += min(f, p.Settings.MaxMinutesPerDay)
	}
	n := taskCount[workload]
	raw := make([]float64, n)
	sum := 0.0
	for i := range raw {
		raw[i] = 60 + 240*r.Float64()
		sum += raw[i]
	}
	subjects := []string{"Maths", "Physics", "Programming", "Electronics"}
	for i := 0; i < n; i++ {
		importance, diff := 0.2+0.8*r.Float64(), 1+r.Intn(5)
		t := Task{
			ID:         fmt.Sprintf("t%02d", i),
			Subject:    subjects[r.Intn(len(subjects))],
			Minutes:    max(planner.MinChunk, int(raw[i]/sum*dem*float64(capacity))/5*5),
			Priority:   0.6*importance + 0.4*float64(diff)/5, // difficulty enters through priority
			Difficulty: diff,
			DueDay:     -1,
		}
		if r.Float64() < 0.5 {
			t.DueDay = 1 + r.Intn(len(p.Days)-1)
		}
		p.Tasks = append(p.Tasks, t)
	}
	for i := 0; i < n; i++ { // revision tasks for about a quarter of the tasks
		if r.Float64() < 0.25 {
			b := p.Tasks[i]
			p.Tasks = append(p.Tasks, Task{ID: b.ID + "r", Subject: b.Subject, Minutes: 30 + 10*r.Intn(4), Priority: b.Priority * 0.8, Difficulty: b.Difficulty, DueDay: -1, RevisionOf: b.ID})
		}
	}
	if err := p.Check(); err != nil {
		return nil, err
	}
	return p, nil
}
