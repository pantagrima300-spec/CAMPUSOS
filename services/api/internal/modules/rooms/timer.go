package rooms

import (
	"errors"
	"time"
)

// Timer is the shared focus/break timer. The server is the only clock: it stores either
// ends_at (running) or remaining_seconds (paused) and clients render from those values.
// Nothing ticks on the server; "finished" is derived when a running timer's end has passed.
type Timer struct {
	Phase            string     `json:"phase"`  // focus | break
	Status           string     `json:"status"` // idle | running | paused | finished
	DurationSeconds  int        `json:"duration_seconds"`
	RemainingSeconds int        `json:"remaining_seconds"`
	EndsAt           *time.Time `json:"ends_at"`
	ServerTime       time.Time  `json:"server_time"` // lets a client correct for its own clock skew
}

// TimerRow is the persisted state.
type TimerRow struct {
	Phase            string
	Status           string // idle | running | paused
	DurationSeconds  int
	EndsAt           *time.Time
	RemainingSeconds *int
}

const (
	MinTimerMinutes = 1
	MaxTimerMinutes = 180
)

var ErrTimerState = errors.New("that is not possible in the timer's current state")

// View derives what clients should see at `now`.
func (r TimerRow) View(now time.Time) Timer {
	t := Timer{Phase: r.Phase, Status: r.Status, DurationSeconds: r.DurationSeconds, ServerTime: now.UTC()}
	switch r.Status {
	case "running":
		left := int(r.EndsAt.Sub(now).Seconds() + 0.999) // round up so 0 means truly over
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

// TimerAction is a request to change the timer.
type TimerAction struct {
	Action  string `json:"action"` // start | pause | resume | reset
	Phase   string `json:"phase"`  // for start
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

// Apply returns the next persisted state. Pause and resume preserve the remaining time exactly
// (to the second); resume on a finished timer is refused rather than silently restarting it.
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
