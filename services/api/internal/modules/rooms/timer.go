package rooms

import (
	"errors"
	"time"
)

type Timer struct {
	Phase            string     `json:"phase"`
	Status           string     `json:"status"`
	DurationSeconds  int        `json:"duration_seconds"`
	RemainingSeconds int        `json:"remaining_seconds"`
	EndsAt           *time.Time `json:"ends_at"`
	ServerTime       time.Time  `json:"server_time"`
}

type TimerRow struct {
	Phase            string
	Status           string
	DurationSeconds  int
	EndsAt           *time.Time
	RemainingSeconds *int
}

const (
	MinTimerMinutes = 1
	MaxTimerMinutes = 180
)

var ErrTimerState = errors.New("that is not possible in the timer's current state")

func (r TimerRow) View(now time.Time) Timer {
	t := Timer{Phase: r.Phase, Status: r.Status, DurationSeconds: r.DurationSeconds, ServerTime: now.UTC()}
	switch r.Status {
	case "running":
		left := int(r.EndsAt.Sub(now).Seconds() + 0.999)
		if left <= 0 {
			t.Status, t.RemainingSeconds = "finished", 0
		} else {
			t.RemainingSeconds = left
		}
		e := r.EndsAt.UTC()
		t.EndsAt = &e
	case "paused":
		t.RemainingSeconds = *r.RemainingSeconds
	}
	return t
}

type TimerAction struct {
	Action  string `json:"action"`
	Phase   string `json:"phase"`
	Minutes int    `json:"minutes"`
}

func (a TimerAction) Validate() map[string]string {
	f := map[string]string{}
	switch a.Action {
	case "start":
		if a.Phase != "focus" && a.Phase != "break" {
			f["phase"] = "must be focus or break"
		}
		if a.Minutes < MinTimerMinutes || a.Minutes > MaxTimerMinutes {
			f["minutes"] = "must be between 1 and 180"
		}
	case "pause", "resume", "reset":
	default:
		f["action"] = "must be start, pause, resume or reset"
	}
	return f
}

func Apply(cur TimerRow, a TimerAction, now time.Time) (TimerRow, error) {
	switch a.Action {
	case "start":
		end := now.Add(time.Duration(a.Minutes) * time.Minute).UTC()
		return TimerRow{Phase: a.Phase, Status: "running", DurationSeconds: a.Minutes * 60, EndsAt: &end}, nil
	case "pause":
		v := cur.View(now)
		if v.Status != "running" {
			return cur, ErrTimerState
		}
		rem := v.RemainingSeconds
		return TimerRow{Phase: cur.Phase, Status: "paused", DurationSeconds: cur.DurationSeconds, RemainingSeconds: &rem}, nil
	case "resume":
		if cur.Status != "paused" {
			return cur, ErrTimerState
		}
		end := now.Add(time.Duration(*cur.RemainingSeconds) * time.Second).UTC()
		return TimerRow{Phase: cur.Phase, Status: "running", DurationSeconds: cur.DurationSeconds, EndsAt: &end}, nil
	case "reset":
		return TimerRow{Phase: cur.Phase, Status: "idle"}, nil
	}
	return cur, ErrTimerState
}
