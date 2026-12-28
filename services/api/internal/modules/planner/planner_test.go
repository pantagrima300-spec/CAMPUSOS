package planner

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

var now = time.Date(2026, 3, 9, 10, 0, 0, 0, time.UTC)

func TestWeightsSumToOne(t *testing.T) {
	if math.Abs(DefaultWeights.Sum()-1) > 1e-9 {
		t.Fatalf("default weights sum to %v, scores would leave the 0-100 range", DefaultWeights.Sum())
	}
}

func TestUrgencyShape(t *testing.T) {
	cases := []struct {
		hours, want float64
		horizon     int
	}{
		{-100, 100, 14},
		{0, 100, 14},
		{24, 100, 14},
		{14 * 24, 0, 14},
		{20 * 24, 0, 14},
		{30 * 24, 0, 30},
	}
	for _, c := range cases {
		if got := urgency(c.hours, c.horizon); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("urgency(%v, %d) = %v, want %v", c.hours, c.horizon, got, c.want)
		}
	}

	prev := 101.0
	for h := 0.0; h < 800; h += 7 {
		u := urgency(h, 14)
		if u > prev+1e-9 {
			t.Fatalf("urgency rose from %v to %v at %vh", prev, u, h)
		}
		prev = u
	}
}

func TestScoreComponents(t *testing.T) {
	studied := time.Date(2026, 2, 23, 0, 0, 0, 0, time.UTC)

	max := Score(ScoreInput{Difficulty: 5, Status: "in_progress", LastStudiedOn: &studied, NextDueHours: f64(5), NextExamHours: f64(20)}, now, DefaultWeights)
	if max.Deadline != 100 || max.Exam != 100 || max.Difficulty != 100 || max.Incompletion != 50 || max.Revision != 100 {
		t.Fatalf("components: %+v", max)
	}

	if max.Score != 92.5 {
		t.Fatalf("score = %v, want 92.5", max.Score)
	}

	calm := Score(ScoreInput{Difficulty: 1, Status: "not_started"}, now, DefaultWeights)
	if calm.Score != 15 {
		t.Fatalf("calm score = %v, want 15 (0.15 * 100)", calm.Score)
	}

	done := Score(ScoreInput{Difficulty: 3, Status: "done"}, now, DefaultWeights)
	if done.Incompletion != 0 || done.Revision != 0 {
		t.Fatalf("done topic: %+v", done)
	}
}

func TestScoreOrdersSensibly(t *testing.T) {
	base := ScoreInput{Difficulty: 3, Status: "not_started"}
	soonExam, noExam := base, base
	soonExam.NextExamHours = f64(48)
	if Score(soonExam, now, DefaultWeights).Score <= Score(noExam, now, DefaultWeights).Score {
		t.Error("a topic with a nearby exam must outrank the same topic with none")
	}
	hard, easy := base, base
	hard.Difficulty, easy.Difficulty = 5, 1
	if Score(hard, now, DefaultWeights).Score <= Score(easy, now, DefaultWeights).Score {
		t.Error("harder topics must outrank easier ones, all else equal")
	}
	overdue := base
	overdue.NextDueHours = f64(-72)
	if Score(overdue, now, DefaultWeights).Deadline != 100 {
		t.Error("overdue work is maximally urgent")
	}

	long := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	r := Score(ScoreInput{Difficulty: 3, Status: "in_progress", LastStudiedOn: &long}, now, DefaultWeights)
	if r.Revision != 100 || r.Score > 100 {
		t.Errorf("revision clamp: %+v", r)
	}
}

func TestScoreStaysInRange(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 2000; i++ {
		d := time.Date(2025, 1, 1+rng.Intn(600), 0, 0, 0, 0, time.UTC)
		in := ScoreInput{Difficulty: 1 + rng.Intn(5), Status: []string{"not_started", "in_progress", "done"}[rng.Intn(3)], LastStudiedOn: &d}
		if rng.Intn(2) == 0 {
			in.NextDueHours = f64(rng.Float64()*1000 - 200)
		}
		if rng.Intn(2) == 0 {
			in.NextExamHours = f64(rng.Float64() * 2000)
		}
		if s := Score(in, now, DefaultWeights).Score; s < 0 || s > 100 {
			t.Fatalf("score %v out of range for %+v", s, in)
		}
	}
}

func day(date string, windows, blocked []Interval) Day {
	return Day{Date: date, Windows: windows, Blocked: blocked}
}

func TestScheduleRespectsPriorityClassesAndBreaks(t *testing.T) {
	days := []Day{day("2026-03-09", []Interval{{9 * 60, 12 * 60}}, []Interval{{10 * 60, 11 * 60}})}
	res := Schedule(days, []Job{
		{TopicID: "low", Priority: 10, RemainingMinutes: 30},
		{TopicID: "high", Priority: 90, RemainingMinutes: 50},
	}, Settings{MaxMinutesPerDay: 240, SessionMinutes: 50, BreakMinutes: 10})
	if len(res.Unplaced) != 0 {
		t.Fatalf("unplaced: %+v", res.Unplaced)
	}
	if len(res.Placed) != 2 || res.Placed[0].TopicID != "high" {
		t.Fatalf("higher priority must be placed first: %+v", res.Placed)
	}

	if res.Placed[0].Start != 540 || res.Placed[0].End != 590 || res.Placed[1].Start != 660 {
		t.Fatalf("placement: %+v", res.Placed)
	}
}

func TestScheduleReportsWhatDoesNotFit(t *testing.T) {
	days := []Day{day("2026-03-09", []Interval{{9 * 60, 10 * 60}}, nil)}
	res := Schedule(days, []Job{{TopicID: "a", Priority: 50, RemainingMinutes: 50}, {TopicID: "b", Priority: 40, RemainingMinutes: 120}}, DefaultSettings)
	var placed = map[string]int{}
	for _, p := range res.Placed {
		placed[p.TopicID] += p.Minutes()
	}
	un := map[string]int{}
	for _, u := range res.Unplaced {
		un[u.TopicID] += u.RemainingMinutes
		if u.Reason == "" {
			t.Error("every unplaced item needs a reason")
		}
	}
	if placed["a"] != 50 || placed["b"]+un["b"] != 120 || un["b"] == 0 {
		t.Fatalf("placed=%v unplaced=%v", placed, un)
	}
}

func TestScheduleHonoursDailyLimitAndSpreadsLoad(t *testing.T) {
	w := []Interval{{8 * 60, 20 * 60}}
	days := []Day{day("2026-03-09", w, nil), day("2026-03-10", w, nil), day("2026-03-11", w, nil)}
	res := Schedule(days, []Job{{TopicID: "t", Priority: 80, RemainingMinutes: 300}}, Settings{MaxMinutesPerDay: 100, SessionMinutes: 50, BreakMinutes: 0})
	perDay := map[string]int{}
	for _, p := range res.Placed {
		perDay[p.Date] += p.Minutes()
	}
	for d, m := range perDay {
		if m > 100 {
			t.Fatalf("%s has %d minutes, limit is 100", d, m)
		}
	}
	if len(perDay) != 3 || len(res.Unplaced) != 0 {
		t.Fatalf("300 minutes at 100/day over 3 days must fit and spread: perDay=%v unplaced=%v", perDay, res.Unplaced)
	}
}

func TestScheduleCountsCompletedSessionsAgainstTheDailyLimit(t *testing.T) {
	d := day("2026-03-09", []Interval{{8 * 60, 20 * 60}}, []Interval{{8 * 60, 9 * 60}})
	d.Used = 90
	res := Schedule([]Day{d}, []Job{{TopicID: "t", Priority: 1, RemainingMinutes: 100}}, Settings{MaxMinutesPerDay: 120, SessionMinutes: 50, BreakMinutes: 0})
	total := 0
	for _, p := range res.Placed {
		total += p.Minutes()
	}
	if total > 30 {
		t.Fatalf("only 30 minutes of the limit remain, placed %d", total)
	}
	if len(res.Unplaced) != 1 {
		t.Fatalf("the rest must be reported: %+v", res.Unplaced)
	}
}

func TestScheduleSkipsThePastAndClipsToNow(t *testing.T) {
	today := day("2026-03-09", []Interval{{8 * 60, 12 * 60}}, nil)
	today.From = 10*60 + 30
	past := day("2026-03-08", []Interval{{8 * 60, 12 * 60}}, nil)
	past.Skip = true
	res := Schedule([]Day{past, today}, []Job{{TopicID: "t", Priority: 1, RemainingMinutes: 50}}, DefaultSettings)
	if len(res.Placed) != 1 || res.Placed[0].Date != "2026-03-09" || res.Placed[0].Start < 10*60+30 {
		t.Fatalf("placement must be today after 10:30: %+v", res.Placed)
	}
}

func TestScheduleIsDeterministic(t *testing.T) {
	days := func() []Day {
		return []Day{day("2026-03-09", []Interval{{540, 900}}, nil), day("2026-03-10", []Interval{{540, 900}}, nil)}
	}
	jobs := []Job{{TopicID: "b", Priority: 50, RemainingMinutes: 120}, {TopicID: "a", Priority: 50, RemainingMinutes: 120}, {TopicID: "c", Priority: 70, RemainingMinutes: 60}}
	first := Schedule(days(), jobs, DefaultSettings)
	for i := 0; i < 20; i++ {
		rev := []Job{jobs[2], jobs[1], jobs[0]}
		if got := Schedule(days(), rev, DefaultSettings); !reflect.DeepEqual(first, got) {
			t.Fatalf("output depends on input order:\n%+v\n%+v", first, got)
		}
	}
}

func TestScheduleKeepsSyllabusOrderOnTies(t *testing.T) {
	days := []Day{day("2026-03-09", []Interval{{540, 600}}, nil)}
	jobs := []Job{{TopicID: "z-intro", Priority: 25, RemainingMinutes: 50, Order: 0}, {TopicID: "a-graphs", Priority: 25, RemainingMinutes: 50, Order: 1}}
	res := Schedule(days, jobs, DefaultSettings)
	if len(res.Placed) != 1 || res.Placed[0].TopicID != "z-intro" {
		t.Fatalf("the earlier syllabus topic must go first on equal priority: %+v", res.Placed)
	}
}

func TestScheduleInvariantsOnRandomInputs(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for iter := 0; iter < 400; iter++ {
		s := Settings{MaxMinutesPerDay: 30 + rng.Intn(300), SessionMinutes: 15 + rng.Intn(90), BreakMinutes: rng.Intn(20)}
		var days []Day
		for i := 0; i < 7; i++ {
			d := Day{Date: fmt.Sprintf("2026-03-%02d", 9+i), Used: rng.Intn(60)}
			for w := 0; w < rng.Intn(3); w++ {
				st := rng.Intn(20*60 - 60)
				d.Windows = append(d.Windows, Interval{st, st + 30 + rng.Intn(240)})
			}
			for b := 0; b < rng.Intn(3); b++ {
				st := rng.Intn(20 * 60)
				d.Blocked = append(d.Blocked, Interval{st, st + 30 + rng.Intn(120)})
			}
			if i == 0 {
				d.From = rng.Intn(600)
			}
			days = append(days, d)
		}
		var jobs []Job
		want := map[string]int{}
		for j := 0; j < 1+rng.Intn(8); j++ {
			id := fmt.Sprintf("t%d", j)
			jobs = append(jobs, Job{TopicID: id, Priority: float64(rng.Intn(100)), RemainingMinutes: 15 + rng.Intn(300)})
			want[id] = jobs[j].RemainingMinutes
		}
		res := Schedule(days, jobs, s)

		got := map[string]int{}
		perDay := map[string][]Placed{}
		for _, p := range res.Placed {
			got[p.TopicID] += p.Minutes()
			perDay[p.Date] = append(perDay[p.Date], p)
			if p.Minutes() < MinChunk && p.Minutes() < want[p.TopicID] {

				if p.Minutes() <= 0 {
					t.Fatalf("iter %d: empty session %+v", iter, p)
				}
			}
		}
		for _, u := range res.Unplaced {
			got[u.TopicID] += u.RemainingMinutes
			if u.Reason == "" {
				t.Fatalf("iter %d: unplaced without reason", iter)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("iter %d: minutes lost or invented: placed+unplaced=%v requested=%v", iter, got, want)
		}

		for i, d := range days {
			ps := perDay[d.Date]
			sort.Slice(ps, func(a, b int) bool { return ps[a].Start < ps[b].Start })
			total := d.Used
			for k, p := range ps {
				total += p.Minutes()
				inWindow := false
				for _, w := range merge(d.Windows) {
					if p.Start >= w.Start && p.End <= w.End {
						inWindow = true
					}
				}
				if !inWindow || p.Start < d.From {
					t.Fatalf("iter %d day %d: %+v outside availability or before now (%+v from %d)", iter, i, p, d.Windows, d.From)
				}
				for _, b := range d.Blocked {
					if p.Start < b.End && p.End > b.Start {
						t.Fatalf("iter %d day %d: %+v overlaps blocked %+v", iter, i, p, b)
					}
				}
				if k > 0 && ps[k-1].End > p.Start {
					t.Fatalf("iter %d day %d: overlapping sessions %+v %+v", iter, i, ps[k-1], p)
				}
			}
			if len(ps) > 0 && total > s.MaxMinutesPerDay {
				t.Fatalf("iter %d day %d: %d minutes exceeds limit %d", iter, i, total, s.MaxMinutesPerDay)
			}
		}
	}
}

func TestSubtract(t *testing.T) {
	got := subtract([]Interval{{0, 100}}, []Interval{{20, 30}, {25, 60}, {90, 120}})
	want := []Interval{{0, 20}, {60, 90}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTimeHelpers(t *testing.T) {
	if HHMM(9*60+5) != "09:05" {
		t.Error("HHMM")
	}
	for s, want := range map[string]int{"00:00": 0, "09:30": 570, "23:59": 1439} {
		if m, ok := ParseHHMM(s); !ok || m != want {
			t.Errorf("ParseHHMM(%q) = %d, %v", s, m, ok)
		}
	}
	for _, bad := range []string{"24:00", "9:30", "09:60", "", "ab:cd", "09-30"} {
		if _, ok := ParseHHMM(bad); ok {
			t.Errorf("ParseHHMM(%q) accepted", bad)
		}
	}
	if IsoWeekday(time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)) != 7 || IsoWeekday(time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC)) != 1 {
		t.Error("IsoWeekday: Sunday must be 7, Monday 1")
	}
}

func TestParseSyllabus(t *testing.T) {
	text := `
Unit 1: Arrays and Strings
1. Introduction to arrays
2) Two pointers; Sliding window
- Linked lists
• Stacks and queues
a) Trees
Unit 2
(3) Graphs
linked lists
   Dynamic   programming   
`
	got, skipped := ParseSyllabus(text)
	want := []string{"Arrays and Strings", "Introduction to arrays", "Two pointers", "Sliding window", "Linked lists", "Stacks and queues", "Trees", "Graphs", "Dynamic programming"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if skipped != 1 {
		t.Fatalf("skipped = %d, want 1", skipped)
	}
}

func TestParseSyllabusDecimalNumbering(t *testing.T) {
	got, skipped := ParseSyllabus("2.1 Trees (Binary, AVL)\nTrees (Binary, AVL)\n3.2.1. Heaps\n10 Questions to revise")
	want := []string{"Trees (Binary, AVL)", "Heaps", "10 Questions to revise"}
	if !reflect.DeepEqual(got, want) || skipped != 1 {
		t.Fatalf("got %q skipped=%d, want %q skipped=1", got, skipped, want)
	}
}

func TestParseSyllabusLimits(t *testing.T) {
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'x'
	}
	got, skipped := ParseSyllabus(string(long) + "\nShort topic")
	if len(got) != 1 || got[0] != "Short topic" || skipped != 1 {
		t.Fatalf("overlong lines must be skipped and counted: %q %d", got, skipped)
	}
	var big string
	for i := 0; i < MaxImportTopics+25; i++ {
		big += fmt.Sprintf("Topic number %d\n", i)
	}
	got, skipped = ParseSyllabus(big)
	if len(got) != MaxImportTopics || skipped != 25 {
		t.Fatalf("cap: %d topics, %d skipped", len(got), skipped)
	}
	if got, _ := ParseSyllabus("  \n\n \r\n"); len(got) != 0 {
		t.Fatal("blank input yields no topics")
	}
}

func TestSettingsSessionCannotExceedDailyLimit(t *testing.T) {
	s := SettingsDTO{MaxMinutesPerDay: 30, SessionMinutes: 120, BreakMinutes: 10}
	if s.Validate()["session_minutes"] == "" {
		t.Fatal("a session longer than the daily limit must be rejected")
	}
	s.SessionMinutes = 30
	if f := s.Validate(); len(f) != 0 {
		t.Fatalf("session equal to the daily limit is fine: %v", f)
	}
}
