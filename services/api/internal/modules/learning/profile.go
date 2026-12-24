// Package learning composes a student's learning profile from data other modules already hold. It measures
// nothing new: each figure is a documented function of stored rows, withheld (nil, with a reason) when the
// evidence is too thin, and never merged into a single score or turned into a prediction.
package learning

import (
	"math"
	"sort"
	"time"
)

const (
	WindowDays         = 90
	Weeks              = 8
	MinSubjectAttempts = 10 // answers in a subject before an accuracy is shown
	MinPlannedSessions = 5  // finished sessions before a completion rate is shown
	MinActiveDays      = 3  // active days before the consistency figures are called sufficient
	StaleDays          = 14 // an in-progress topic not studied for this long counts as stale
)

type SubjectRow struct {
	ID, Name                     string
	Done, InProgress, NotStarted int
	Attempts, Correct            int // practice answers inside the window
}

type SessionRow struct {
	Date    time.Time
	Status  string // planned | done | skipped
	Minutes int
}

type Mastery struct {
	NodeID          string `json:"node_id"`
	Title           string `json:"title"`
	Attempts        int    `json:"attempts"`
	Enough          bool   `json:"enough_evidence"`
	Estimate        *int   `json:"estimate"`
	Low             *int   `json:"low"`
	High            *int   `json:"high"`
	ConfidentErrors int    `json:"confident_errors"`
	GuessedRight    int    `json:"guessed_right"`
	DueNow          int    `json:"due_now"`
}

type CategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type Repeated struct {
	QuestionID string `json:"question_id"`
	Prompt     string `json:"prompt"`
	Subject    string `json:"subject"`
	Misses     int    `json:"misses"`
}

type Mistakes struct {
	WrongAnswers int             `json:"wrong_answers"`
	Categories   []CategoryCount `json:"categories"`
	Repeated     []Repeated      `json:"repeated_questions"`
	Note         string          `json:"note"`
}

type Inputs struct {
	Now      time.Time
	Subjects []SubjectRow
	Answers  map[string]int // UTC date (2006-01-02) -> answers that day
	Sessions []SessionRow
	Stale    int // in-progress topics not studied for StaleDays
	Mastery  []Mastery
	Mistakes Mistakes
}

type SubjectProgress struct {
	SubjectID       string `json:"subject_id"`
	Name            string `json:"name"`
	TopicsTotal     int    `json:"topics_total"`
	TopicsDone      int    `json:"topics_done"`
	TopicsInProg    int    `json:"topics_in_progress"`
	TopicsNotStart  int    `json:"topics_not_started"`
	PlannerDonePct  *int   `json:"planner_done_percent"` // nil when the subject has no topics
	PracticeAnswers int    `json:"practice_answers"`
	AccuracyPct     *int   `json:"practice_accuracy_percent"` // nil below MinSubjectAttempts
	AccuracyLow     *int   `json:"accuracy_low"`
	AccuracyHigh    *int   `json:"accuracy_high"`
	AccuracyReason  string `json:"accuracy_withheld_reason,omitempty"`
}

type Week struct {
	Start      string `json:"week_start"` // Monday, UTC
	ActiveDays int    `json:"active_days"`
	Answers    int    `json:"answers"`
}

type Consistency struct {
	Weeks        []Week `json:"weeks"`
	ActiveDays   int    `json:"active_days"`
	LongestGap   *int   `json:"longest_gap_days"` // nil with fewer than 2 active days
	Sufficient   bool   `json:"sufficient"`
	WithheldNote string `json:"note,omitempty"`
}

type WorkWeek struct {
	Start   string `json:"week_start"`
	Planned int    `json:"planned_minutes"`
	Done    int    `json:"done_minutes"`
	Skipped int    `json:"skipped_minutes"`
}

type Workload struct {
	Weeks         []WorkWeek `json:"weeks"`
	FinishedCount int        `json:"finished_sessions"`
	CompletionPct *int       `json:"completion_percent"` // done / (done + skipped), nil below MinPlannedSessions
	WithheldNote  string     `json:"note,omitempty"`
}

type Revision struct {
	TopicsWithDueQuestions int `json:"topics_with_due_questions"`
	StaleInProgressTopics  int `json:"stale_in_progress_topics"`
}

type Metric struct {
	Key         string `json:"key"`
	Definition  string `json:"definition"`
	Source      string `json:"source"`
	MinEvidence string `json:"min_evidence"`
}

type Profile struct {
	WindowDays  int               `json:"window_days"`
	GeneratedAt time.Time         `json:"generated_at"`
	Subjects    []SubjectProgress `json:"subjects"`
	Mastery     []Mastery         `json:"mastery"`
	Consistency Consistency       `json:"consistency"`
	Workload    Workload          `json:"workload"`
	Revision    Revision          `json:"revision"`
	Mistakes    Mistakes          `json:"mistakes"`
	Metrics     []Metric          `json:"metrics"`
	Statement   string            `json:"statement"`
}

const Statement = "This profile is computed from what you entered and answered in CampusOS. It describes recent activity and your performance on your own questions. It is not an official record, a measure of ability, or a prediction of any exam result."

// wilson is the 95% Wilson score interval for c successes in n trials, in whole percent.
func wilson(c, n int) (lo, hi int) {
	const z = 1.96
	p := float64(c) / float64(n)
	d := 1 + z*z/float64(n)
	centre := (p + z*z/(2*float64(n))) / d
	half := z * math.Sqrt(p*(1-p)/float64(n)+z*z/(4*float64(n)*float64(n))) / d
	return int(math.Round(100 * math.Max(0, centre-half))), int(math.Round(100 * math.Min(1, centre+half)))
}

func pct(a, b int) int { return int(math.Round(100 * float64(a) / float64(b))) }

func day(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func monday(t time.Time) time.Time {
	d := day(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// Build computes the profile. It is pure so every formula can be tested against hand-computed values.
func Build(in Inputs) Profile {
	p := Profile{WindowDays: WindowDays, GeneratedAt: in.Now.UTC(), Mastery: in.Mastery, Mistakes: in.Mistakes, Metrics: metrics(), Statement: Statement}
	if p.Mastery == nil {
		p.Mastery = []Mastery{}
	}
	if p.Mistakes.Categories == nil {
		p.Mistakes.Categories = []CategoryCount{}
	}
	if p.Mistakes.Repeated == nil {
		p.Mistakes.Repeated = []Repeated{}
	}

	p.Subjects = []SubjectProgress{}
	for _, s := range in.Subjects {
		sp := SubjectProgress{SubjectID: s.ID, Name: s.Name, TopicsDone: s.Done, TopicsInProg: s.InProgress, TopicsNotStart: s.NotStarted,
			TopicsTotal: s.Done + s.InProgress + s.NotStarted, PracticeAnswers: s.Attempts}
		if sp.TopicsTotal > 0 {
			v := pct(s.Done, sp.TopicsTotal)
			sp.PlannerDonePct = &v
		}
		if s.Attempts >= MinSubjectAttempts {
			v := pct(s.Correct, s.Attempts)
			lo, hi := wilson(s.Correct, s.Attempts)
			sp.AccuracyPct, sp.AccuracyLow, sp.AccuracyHigh = &v, &lo, &hi
		} else {
			sp.AccuracyReason = "Fewer than 10 practice answers in this subject in the last 90 days."
		}
		p.Subjects = append(p.Subjects, sp)
	}

	// Consistency: the current ISO week (Monday start, UTC) and the seven before it.
	thisWeek := monday(in.Now)
	first := thisWeek.AddDate(0, 0, -7*(Weeks-1))
	p.Consistency.Weeks = make([]Week, Weeks)
	for i := range p.Consistency.Weeks {
		p.Consistency.Weeks[i].Start = first.AddDate(0, 0, 7*i).Format("2006-01-02")
	}
	var active []time.Time
	for ds, n := range in.Answers {
		d, err := time.Parse("2006-01-02", ds)
		if err != nil || n <= 0 || d.Before(first) || d.After(day(in.Now)) {
			continue
		}
		w := int(d.Sub(first).Hours() / 24 / 7)
		p.Consistency.Weeks[w].ActiveDays++
		p.Consistency.Weeks[w].Answers += n
		active = append(active, d)
	}
	p.Consistency.ActiveDays = len(active)
	p.Consistency.Sufficient = len(active) >= MinActiveDays
	if len(active) >= 2 {
		sort.Slice(active, func(i, j int) bool { return active[i].Before(active[j]) })
		gap := 0
		for i := 1; i < len(active); i++ {
			if g := int(active[i].Sub(active[i-1]).Hours()/24) - 1; g > gap {
				gap = g
			}
		}
		p.Consistency.LongestGap = &gap
	}
	if !p.Consistency.Sufficient {
		p.Consistency.WithheldNote = "Fewer than 3 days with practice answers in the last 8 weeks; nothing is inferred about consistency."
	}

	// Workload per week, from planned study sessions (planned, done and skipped minutes by session date).
	p.Workload.Weeks = make([]WorkWeek, Weeks)
	for i := range p.Workload.Weeks {
		p.Workload.Weeks[i].Start = first.AddDate(0, 0, 7*i).Format("2006-01-02")
	}
	done, skipped := 0, 0
	for _, s := range in.Sessions {
		d := day(s.Date)
		if d.Before(first) || d.After(thisWeek.AddDate(0, 0, 6)) {
			continue
		}
		w := &p.Workload.Weeks[int(d.Sub(first).Hours()/24/7)]
		switch s.Status {
		case "done":
			w.Done += s.Minutes
			done++
		case "skipped":
			w.Skipped += s.Minutes
			skipped++
		default:
			w.Planned += s.Minutes
		}
	}
	p.Workload.FinishedCount = done + skipped
	if done+skipped >= MinPlannedSessions {
		v := pct(done, done+skipped)
		p.Workload.CompletionPct = &v
	} else {
		p.Workload.WithheldNote = "Fewer than 5 finished study sessions (done or skipped) in the last 8 weeks; no completion rate is shown."
	}

	for _, m := range in.Mastery {
		if m.DueNow > 0 {
			p.Revision.TopicsWithDueQuestions++
		}
	}
	p.Revision.StaleInProgressTopics = in.Stale
	return p
}

func metrics() []Metric {
	return []Metric{
		{"planner_done_percent", "Topics marked done divided by all topics in the subject.", "topics.status (student-set)", "Shown whenever the subject has at least one topic."},
		{"practice_accuracy_percent", "Correct answers divided by all practice answers in the subject over the last 90 days, with a 95% Wilson interval.", "question_attempts joined to questions", "At least 10 answers in the subject."},
		{"mastery.estimate", "Recency-weighted Beta(1+right, 1+wrong) mean for a confirmed topic, each answer weighted 0.5^(age/half-life); an estimate of recent performance on your own questions, not of knowledge.", "Adaptive engine over question_attempts and confirmed knowledge-graph links", "Effective evidence of at least 3 answers (otherwise null)."},
		{"consistency.active_days", "Distinct UTC dates with at least one practice answer, per week, for the current and previous 7 weeks. No streak is computed.", "question_attempts.created_at", "At least 3 active days."},
		{"consistency.longest_gap_days", "Largest number of whole days with no answers between two consecutive active days in the 8 weeks.", "question_attempts.created_at", "At least 2 active days."},
		{"workload.minutes", "Study-session minutes per week by session date and status (planned, done, skipped).", "study_sessions", "Always shown; zeros are real zeros."},
		{"workload.completion_percent", "Done sessions divided by done plus skipped sessions (sessions still planned are excluded).", "study_sessions", "At least 5 finished sessions."},
		{"revision.topics_with_due_questions", "Confirmed topics with at least one linked question whose review date has passed.", "Adaptive engine review dates", "Always shown."},
		{"revision.stale_in_progress_topics", "Topics marked in progress that were last studied 14 or more days ago, or never.", "topics.last_studied_on", "Always shown."},
		{"revision.suggestions", "A confirmed topic is suggested when its estimate is weak (the whole 95% interval is under 60%, from at least 3 effective answers) or it has linked questions past their review date, it is linked to a planner topic, and that topic has no planned session today or later. At most 10, weakest first. Suggestions never change the plan.", "knowledge_nodes.topic_id, estimates, study_sessions (planned)", "3 effective answers for weak; a review date for due"},
		{"mistakes", "Counts of likely causes of wrong answers, and questions missed 3 or more times, over the last 90 days. Causes are hypotheses, listed only with 3 or more observations.", "Error diagnosis rules over question_attempts", "At least 3 observations per cause."},
	}
}
