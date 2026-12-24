package learning

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// Goals are private targets the student sets for themselves. Only the target is stored; progress is computed
// on read from the planner, study sessions and practice answers, so it can never be typed in or inflated.

const (
	KindTopicsDone   = "topics_done"
	KindPracticeDays = "practice_days"
	KindStudyMinutes = "study_minutes"
	MaxGoals         = 20
	MaxSpanDays      = 366
	MaxTitleRunes    = 80
	maxTarget        = 100000
	dateLayout       = "2006-01-02"
	statusMet        = "met"
	statusActive     = "active"
	statusMissed     = "missed"
	statusUpcoming   = "upcoming"
)

// GoalKind describes what each kind measures, so the UI and the docs never disagree with the formula.
type GoalKind struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Unit       string `json:"unit"`
	Definition string `json:"definition"`
	NeedsTopic bool   `json:"needs_subject"`
}

var GoalKinds = []GoalKind{
	{KindTopicsDone, "Topics done in a subject", "topics", "Topics in the chosen subject whose planner status you set to done, counted today (not only since the goal started). Your own status, not a test of knowledge.", true},
	{KindPracticeDays, "Days with practice", "days", "Distinct days (UTC) from the start date to the due date on which you answered at least one practice question.", false},
	{KindStudyMinutes, "Study minutes done", "minutes", "Minutes of study sessions you marked done with a date from the start date to the due date. The status is set by you.", false},
}

func kindOf(k string) (GoalKind, bool) {
	for _, g := range GoalKinds {
		if g.Key == k {
			return g, true
		}
	}
	return GoalKind{}, false
}

// Goal is the stored row (dates as YYYY-MM-DD).
type Goal struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	SubjectID   *string `json:"subject_id"`
	SubjectName string  `json:"subject_name,omitempty"`
	Title       string  `json:"title"`
	Target      int     `json:"target"`
	StartDate   string  `json:"start_date"`
	DueDate     string  `json:"due_date"`
}

// GoalView is a goal with its computed progress.
type GoalView struct {
	Goal
	Progress  int    `json:"progress"`
	Percent   int    `json:"percent"` // capped at 100
	Remaining int    `json:"remaining"`
	DaysLeft  int    `json:"days_left"` // including the due date; 0 once it has passed
	Status    string `json:"status"`    // upcoming | active | met | missed
}

// GoalInput is what the student sends. StartDate is optional on create (default today) and ignored on update.
type GoalInput struct {
	Kind      string  `json:"kind"`
	SubjectID *string `json:"subject_id"`
	Title     string  `json:"title"`
	Target    int     `json:"target"`
	StartDate string  `json:"start_date"`
	DueDate   string  `json:"due_date"`
}

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	return t, err == nil
}

func dayOf(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

// ValidateGoal checks a new or changed goal. topics is the number of topics in the chosen subject (only read
// for topics_done). allowPastDue lets an update keep a due date that has already passed.
func ValidateGoal(in GoalInput, today time.Time, topics int, allowPastDue bool) map[string]string {
	f := map[string]string{}
	today = dayOf(today)
	k, ok := kindOf(in.Kind)
	if !ok {
		f["kind"] = "choose one of topics_done, practice_days or study_minutes"
		return f
	}
	if utf8.RuneCountInString(strings.TrimSpace(in.Title)) > MaxTitleRunes {
		f["title"] = "at most " + strconv.Itoa(MaxTitleRunes) + " characters"
	}
	if k.NeedsTopic {
		if in.SubjectID == nil || !catalog.IsUUID(*in.SubjectID) {
			f["subject_id"] = "choose the subject this goal is about"
		}
	} else if in.SubjectID != nil {
		f["subject_id"] = "this kind of goal is not tied to a subject"
	}
	start := today
	if in.StartDate != "" {
		s, ok := parseDay(in.StartDate)
		if !ok {
			f["start_date"] = "use YYYY-MM-DD"
		} else {
			start = s
		}
	}
	due, okDue := parseDay(in.DueDate)
	switch {
	case !okDue:
		f["due_date"] = "use YYYY-MM-DD"
	case due.Before(start):
		f["due_date"] = "must not be before the start date"
	case !allowPastDue && due.Before(today):
		f["due_date"] = "must be today or later"
	case daysBetween(start, due) >= MaxSpanDays:
		f["due_date"] = "a goal can span at most " + strconv.Itoa(MaxSpanDays) + " days"
	}
	if in.Target < 1 || in.Target > maxTarget {
		f["target"] = "must be between 1 and " + strconv.Itoa(maxTarget)
		return f
	}
	if _, bad := f["due_date"]; bad || f["start_date"] != "" {
		return f
	}
	switch in.Kind {
	case KindTopicsDone:
		if _, bad := f["subject_id"]; !bad {
			if topics == 0 {
				f["target"] = "this subject has no topics yet; add topics in the planner first"
			} else if in.Target > topics {
				f["target"] = "this subject has only " + strconv.Itoa(topics) + " topics"
			}
		}
	case KindPracticeDays:
		if span := daysBetween(start, due) + 1; in.Target > span {
			f["target"] = "cannot be more than the " + strconv.Itoa(span) + " days in the range"
		}
	}
	return f
}

// Evaluate attaches progress to a goal. It is pure: progress is measured elsewhere, from the student's own data.
func Evaluate(g Goal, progress int, now time.Time) GoalView {
	today := dayOf(now)
	start, _ := parseDay(g.StartDate)
	due, _ := parseDay(g.DueDate)
	v := GoalView{Goal: g, Progress: progress}
	if g.Target > 0 {
		v.Percent = progress * 100 / g.Target
		if v.Percent > 100 {
			v.Percent = 100
		}
	}
	if v.Remaining = g.Target - progress; v.Remaining < 0 {
		v.Remaining = 0
	}
	if !today.After(due) {
		v.DaysLeft = daysBetween(today, due) + 1
	}
	switch {
	case progress >= g.Target:
		v.Status = statusMet
	case today.After(due):
		v.Status = statusMissed
	case today.Before(start):
		v.Status = statusUpcoming
	default:
		v.Status = statusActive
	}
	return v
}
