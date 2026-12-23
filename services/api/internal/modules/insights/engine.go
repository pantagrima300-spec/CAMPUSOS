// Package insights turns what a student has already entered (practice attempts, planner, exams, coding
// submissions) into explainable analytics, recommendations and learning paths.
//
// Everything here is deterministic and rule based. There is no trained model: every number can be traced
// to rows the student created, and every recommendation carries the evidence that triggered it. Small
// samples are reported as "not enough data" instead of guessed at.
package insights

import (
	"math"
	"sort"
	"strconv"
	"time"
)

// Tunables. They are heuristics chosen for explainability, not fitted to data; see docs/implementation-status.md.
const (
	MinAttempts   = 5  // attempts needed before a skill is graded
	RecentDays    = 14 // "recent" window for trends
	TrendMinEach  = 4  // attempts needed in both windows to call a trend
	TrendDelta    = 0.10
	StrongAt      = 0.80
	DevelopingAt  = 0.60
	ExamSoonDays  = 14
	ExamWatchDays = 60
	MaxRecs       = 8
	MaxRecsPerSub = 3
	MaxPathSteps  = 12
)

// Levels and trends are plain strings so they travel unchanged through JSON.
const (
	LevelUnknown    = "not_enough_data"
	LevelWeak       = "weak"
	LevelDeveloping = "developing"
	LevelStrong     = "strong"

	TrendUnknown   = "unknown"
	TrendImproving = "improving"
	TrendSteady    = "steady"
	TrendDeclining = "declining"
)

// ---- inputs (what the store loads) ----

// SkillRow is one skill: a planner topic if the questions are linked to one, otherwise a unit label.
type SkillRow struct {
	SubjectID, SubjectName, SubjectColour string
	TopicID                               string // empty for unit skills
	Name                                  string // topic title, unit, or "General"
	Questions                             int    // questions in the bank for this skill
	Attempts, Correct                     int
	RecentAttempts, RecentCorrect         int
	PriorAttempts, PriorCorrect           int
	LastAt                                *time.Time
	MedianSeconds                         *float64
}

type TopicRow struct {
	ID, SubjectID, Title, Status string
	Difficulty, EstMinutes       int
	SortOrder                    int
}

type ExamRow struct {
	ID, SubjectID, SubjectName, Title, Kind string
	StartsAt                                time.Time
	MaxMarks, MarksObtained                 *float64
}

// StudyRow counts planned study sessions of the last RecentDays that are already in the past.
type StudyRow struct{ Done, Skipped, Missed int }

type CodingRow struct {
	ProblemID, Title string
	Attempts         int // judged submissions
	Solved           bool
	LastVerdict      string
	LastAt           *time.Time
}

type Snapshot struct {
	Skills []SkillRow
	Topics []TopicRow
	Exams  []ExamRow
	Study  StudyRow
	Coding []CodingRow
	// FailedVerdicts counts judged, non-accepted submissions by verdict (judge errors excluded: not the
	// student's fault). AcceptedSubmissions counts accepted ones.
	FailedVerdicts      map[string]int
	AcceptedSubmissions int
}

// ---- outputs ----

type Skill struct {
	TopicID        string     `json:"topic_id"`
	Name           string     `json:"name"`
	Kind           string     `json:"kind"` // topic | unit
	Questions      int        `json:"questions"`
	Attempts       int        `json:"attempts"`
	Correct        int        `json:"correct"`
	Accuracy       *float64   `json:"accuracy"`
	Low            *float64   `json:"low"`  // Wilson 95% interval
	High           *float64   `json:"high"` // Wilson 95% interval
	Level          string     `json:"level"`
	Trend          string     `json:"trend"`
	RecentAccuracy *float64   `json:"recent_accuracy"`
	PriorAccuracy  *float64   `json:"prior_accuracy"`
	LastPracticed  *time.Time `json:"last_practiced"`
	DaysSince      *int       `json:"days_since"`
	ReviewDue      bool       `json:"review_due"`
	MedianSeconds  *float64   `json:"median_seconds"` // reported by the client, unverified
}

type TopicCounts struct {
	Total      int `json:"total"`
	NotStarted int `json:"not_started"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
}

type ExamInfo struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Kind     string     `json:"kind"`
	StartsAt time.Time  `json:"starts_at"`
	DaysLeft int        `json:"days_left"`
	Percent  *float64   `json:"percent"` // for past exams with marks entered
	Date     *time.Time `json:"-"`
}

type SubjectReport struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Colour    string      `json:"colour"`
	Questions int         `json:"questions"`
	Attempts  int         `json:"attempts"`
	Correct   int         `json:"correct"`
	Accuracy  *float64    `json:"accuracy"`
	Level     string      `json:"level"`
	Skills    []Skill     `json:"skills"`
	Topics    TopicCounts `json:"topics"`
	NextExam  *ExamInfo   `json:"next_exam"`
}

type Totals struct {
	Questions int      `json:"questions"`
	Attempts  int      `json:"attempts"`
	Correct   int      `json:"correct"`
	Accuracy  *float64 `json:"accuracy"`
}

type CodingReport struct {
	Problems    int            `json:"problems"`
	Solved      int            `json:"solved"`
	Submissions int            `json:"submissions"`
	Accepted    int            `json:"accepted"`
	Failures    map[string]int `json:"failures"`
	TopFailure  string         `json:"top_failure"`
}

type StudyReport struct {
	Done        int      `json:"done"`
	Skipped     int      `json:"skipped"`
	Missed      int      `json:"missed"`
	Consistency *float64 `json:"consistency"` // done / (done+skipped+missed), nil below 3 sessions
}

type Action struct {
	Type      string `json:"type"` // practice | topic | coding | planner | question_bank | exam
	SubjectID string `json:"subject_id"`
	Unit      string `json:"unit"`
	TopicID   string `json:"topic_id"`
	ProblemID string `json:"problem_id"`
}

type Rec struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Score  float64 `json:"score"`
	Title  string  `json:"title"`
	Reason string  `json:"reason"` // the evidence, in words
	Action Action  `json:"action"`
}

type Report struct {
	GeneratedAt     time.Time       `json:"generated_at"`
	Totals          Totals          `json:"totals"`
	Subjects        []SubjectReport `json:"subjects"`
	Exams           []ExamInfo      `json:"exams"`
	PastExams       []PastExam      `json:"past_exams"`
	Coding          CodingReport    `json:"coding"`
	Study           StudyReport     `json:"study"`
	Recommendations []Rec           `json:"recommendations"`
	Notes           []string        `json:"notes"`
}

type PastExam struct {
	SubjectID string    `json:"subject_id"`
	Subject   string    `json:"subject"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	Date      time.Time `json:"date"`
	Percent   float64   `json:"percent"`
}

type PathStep struct {
	Kind    string `json:"kind"` // study_topic | practise | review
	Title   string `json:"title"`
	Reason  string `json:"reason"`
	Minutes int    `json:"minutes"` // a suggestion, not a measurement
	Action  Action `json:"action"`
}

type Path struct {
	SubjectID    string     `json:"subject_id"`
	Subject      string     `json:"subject"`
	NextExam     *ExamInfo  `json:"next_exam"`
	Steps        []PathStep `json:"steps"`
	TotalMinutes int        `json:"total_minutes"`
	Note         string     `json:"note"`
}

// ---- statistics ----

func ratio(c, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := float64(c) / float64(n)
	return &v
}

// Wilson returns the 95% Wilson score interval for c successes in n trials.
func Wilson(c, n int) (low, high float64) {
	if n == 0 {
		return 0, 1
	}
	const z = 1.96
	p := float64(c) / float64(n)
	nf := float64(n)
	d := 1 + z*z/nf
	centre := (p + z*z/(2*nf)) / d
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / d
	return math.Max(0, centre-half), math.Min(1, centre+half)
}

func levelFor(c, n int) string {
	if n < MinAttempts {
		return LevelUnknown
	}
	a := float64(c) / float64(n)
	switch {
	case a >= StrongAt:
		return LevelStrong
	case a >= DevelopingAt:
		return LevelDeveloping
	}
	return LevelWeak
}

func trendFor(r SkillRow) (string, *float64, *float64) {
	rec, pri := ratio(r.RecentCorrect, r.RecentAttempts), ratio(r.PriorCorrect, r.PriorAttempts)
	if r.RecentAttempts < TrendMinEach || r.PriorAttempts < TrendMinEach {
		return TrendUnknown, rec, pri
	}
	switch d := *rec - *pri; {
	case d >= TrendDelta-1e-9: // tolerance: 0.6-0.5 is 0.0999... in floating point

		return TrendImproving, rec, pri
	case d <= -TrendDelta+1e-9:
		return TrendDeclining, rec, pri
	}
	return TrendSteady, rec, pri
}

// reviewInterval is a simple expanding-interval rule (Leitner-style): weaker skills come back sooner.
// It is a heuristic, not a fitted memory model.
func reviewInterval(level string) int {
	switch level {
	case LevelWeak:
		return 2
	case LevelDeveloping:
		return 5
	case LevelStrong:
		return 14
	}
	return 3
}

func daysBetween(from, to time.Time) int {
	if to.Before(from) {
		return 0
	}
	return int(to.Sub(from).Hours() / 24)
}

func makeSkill(r SkillRow, now time.Time) Skill {
	s := Skill{TopicID: r.TopicID, Name: r.Name, Kind: "unit", Questions: r.Questions, Attempts: r.Attempts, Correct: r.Correct, LastPracticed: r.LastAt, MedianSeconds: r.MedianSeconds}
	if r.TopicID != "" {
		s.Kind = "topic"
	}
	s.Accuracy = ratio(r.Correct, r.Attempts)
	if r.Attempts > 0 {
		lo, hi := Wilson(r.Correct, r.Attempts)
		s.Low, s.High = &lo, &hi
	}
	s.Level = levelFor(r.Correct, r.Attempts)
	s.Trend, s.RecentAccuracy, s.PriorAccuracy = trendFor(r)
	if r.LastAt != nil {
		d := daysBetween(*r.LastAt, now)
		s.DaysSince = &d
		s.ReviewDue = d >= reviewInterval(s.Level)
	}
	return s
}

func examInfo(e ExamRow, now time.Time) ExamInfo {
	return ExamInfo{ID: e.ID, Title: e.Title, Kind: e.Kind, StartsAt: e.StartsAt, DaysLeft: int(math.Ceil(e.StartsAt.Sub(now).Hours() / 24))}
}

// Analyse builds the report for a student. now is injected so results are reproducible in tests.
func Analyse(s Snapshot, now time.Time) Report {
	rep := Report{GeneratedAt: now, Subjects: []SubjectReport{}, Exams: []ExamInfo{}, PastExams: []PastExam{}, Notes: []string{}, Recommendations: []Rec{}}
	idx := map[string]int{}
	sub := func(id, name, colour string) *SubjectReport {
		i, ok := idx[id]
		if !ok {
			rep.Subjects = append(rep.Subjects, SubjectReport{ID: id, Name: name, Colour: colour, Skills: []Skill{}, Level: LevelUnknown})
			i = len(rep.Subjects) - 1
			idx[id] = i
		}
		return &rep.Subjects[i]
	}

	for _, r := range s.Skills {
		sr := sub(r.SubjectID, r.SubjectName, r.SubjectColour)
		sr.Skills = append(sr.Skills, makeSkill(r, now))
		sr.Questions += r.Questions
		sr.Attempts += r.Attempts
		sr.Correct += r.Correct
	}
	for _, t := range s.Topics {
		if i, ok := idx[t.SubjectID]; ok {
			c := &rep.Subjects[i].Topics
			c.Total++
			switch t.Status {
			case "done":
				c.Done++
			case "in_progress":
				c.InProgress++
			default:
				c.NotStarted++
			}
		}
	}
	for _, e := range s.Exams {
		if e.StartsAt.After(now) {
			if e.StartsAt.Sub(now) > ExamWatchDays*24*time.Hour {
				continue
			}
			rep.Exams = append(rep.Exams, examInfo(e, now))
			if i, ok := idx[e.SubjectID]; ok {
				if sr := &rep.Subjects[i]; sr.NextExam == nil || e.StartsAt.Before(sr.NextExam.StartsAt) {
					x := examInfo(e, now)
					sr.NextExam = &x
				}
			}
		} else if e.MaxMarks != nil && e.MarksObtained != nil && *e.MaxMarks > 0 {
			rep.PastExams = append(rep.PastExams, PastExam{SubjectID: e.SubjectID, Subject: e.SubjectName, Title: e.Title, Kind: e.Kind, Date: e.StartsAt, Percent: math.Round(*e.MarksObtained / *e.MaxMarks * 1000) / 10})
		}
	}
	sort.SliceStable(rep.Exams, func(i, j int) bool { return rep.Exams[i].StartsAt.Before(rep.Exams[j].StartsAt) })
	sort.SliceStable(rep.PastExams, func(i, j int) bool { return rep.PastExams[i].Date.After(rep.PastExams[j].Date) })
	if len(rep.PastExams) > 8 {
		rep.PastExams = rep.PastExams[:8]
	}

	for i := range rep.Subjects {
		sr := &rep.Subjects[i]
		sr.Accuracy = ratio(sr.Correct, sr.Attempts)
		sr.Level = levelFor(sr.Correct, sr.Attempts)
		sort.SliceStable(sr.Skills, func(a, b int) bool { return skillOrder(sr.Skills[a], sr.Skills[b]) })
		rep.Totals.Questions += sr.Questions
		rep.Totals.Attempts += sr.Attempts
		rep.Totals.Correct += sr.Correct
	}
	sort.SliceStable(rep.Subjects, func(a, b int) bool { return rep.Subjects[a].Name < rep.Subjects[b].Name })
	rep.Totals.Accuracy = ratio(rep.Totals.Correct, rep.Totals.Attempts)

	rep.Coding = codingReport(s)
	total := s.Study.Done + s.Study.Skipped + s.Study.Missed
	rep.Study = StudyReport{Done: s.Study.Done, Skipped: s.Study.Skipped, Missed: s.Study.Missed}
	if total >= 3 {
		rep.Study.Consistency = ratio(s.Study.Done, total)
	}

	if rep.Totals.Questions == 0 {
		rep.Notes = append(rep.Notes, "Your question bank is empty, so there is nothing to analyse yet. Add questions in PracticeLab and practise them.")
	} else if rep.Totals.Attempts < MinAttempts {
		rep.Notes = append(rep.Notes, "You have answered fewer than 5 questions, so no skill is graded yet. Levels appear after 5 attempts in a skill.")
	}
	rep.Notes = append(rep.Notes, "All figures come from questions and results you entered yourself. They show your own practice, not official marks or a prediction of exam results.")
	rep.Recommendations = recommend(rep, s)
	return rep
}

// skillOrder: weakest first, then least data, then by name, so the page leads with what needs attention.
func skillOrder(a, b Skill) bool {
	rank := map[string]int{LevelWeak: 0, LevelDeveloping: 1, LevelUnknown: 2, LevelStrong: 3}
	if rank[a.Level] != rank[b.Level] {
		return rank[a.Level] < rank[b.Level]
	}
	if a.Level != LevelUnknown && a.Accuracy != nil && b.Accuracy != nil && *a.Accuracy != *b.Accuracy {
		return *a.Accuracy < *b.Accuracy
	}
	return a.Name < b.Name
}

func codingReport(s Snapshot) CodingReport {
	c := CodingReport{Problems: len(s.Coding), Failures: map[string]int{}}
	for _, p := range s.Coding {
		if p.Solved {
			c.Solved++
		}
	}
	top, topN := "", 0
	for v, n := range s.FailedVerdicts {
		c.Failures[v] = n
		if n > topN || (n == topN && v < top) {
			top, topN = v, n
		}
	}
	c.TopFailure = top
	failed := 0
	for _, n := range s.FailedVerdicts {
		failed += n
	}
	c.Accepted = s.AcceptedSubmissions
	c.Submissions = failed + s.AcceptedSubmissions
	return c
}

// urgency multiplies a recommendation's score when the subject has an exam soon.
func urgency(e *ExamInfo) float64 {
	if e == nil || e.DaysLeft > ExamSoonDays {
		return 1
	}
	return 1 + 2*float64(ExamSoonDays-max(e.DaysLeft, 0))/ExamSoonDays
}

func pct(f *float64) string {
	if f == nil {
		return "n/a"
	}
	return strconv.Itoa(int(math.Round(*f*100))) + "%"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return strconv.Itoa(n) + " " + one
	}
	return strconv.Itoa(n) + " " + many
}

func examPhrase(e *ExamInfo) string {
	if e == nil || e.DaysLeft > ExamSoonDays {
		return ""
	}
	return "; " + e.Title + " is in " + plural(max(e.DaysLeft, 0), "day", "days")
}

func recommend(rep Report, s Snapshot) []Rec {
	var recs []Rec
	add := func(r Rec) { recs = append(recs, r) }

	if rep.Totals.Questions == 0 {
		add(Rec{ID: "empty:bank", Kind: "empty_bank", Score: 100, Title: "Add your first practice questions",
			Reason: "Your question bank is empty, so there is no practice data to learn from.", Action: Action{Type: "question_bank"}})
	}
	for _, sr := range rep.Subjects {
		u := urgency(sr.NextExam)
		ex := examPhrase(sr.NextExam)
		for _, k := range sr.Skills {
			act := Action{Type: "practice", SubjectID: sr.ID, TopicID: k.TopicID}
			if k.Kind == "unit" && k.Name != "General" {
				act.Unit = k.Name
			}
			key := sr.ID + ":" + k.Name
			switch {
			case k.Level == LevelWeak:
				add(Rec{ID: "weak:" + key, Kind: "weak_skill", Score: (60 + 40*(1-*k.Accuracy)) * u, Title: "Practise " + k.Name + " (" + sr.Name + ")",
					Reason: "You got " + strconv.Itoa(k.Correct) + " of " + plural(k.Attempts, "attempt", "attempts") + " right (" + pct(k.Accuracy) + ")" + ex + ".", Action: act})
			case k.Trend == TrendDeclining:
				add(Rec{ID: "declining:" + key, Kind: "declining", Score: 55 * u, Title: "Revisit " + k.Name + " (" + sr.Name + ")",
					Reason: "Recent accuracy is " + pct(k.RecentAccuracy) + ", down from " + pct(k.PriorAccuracy) + " before that" + ex + ".", Action: act})
			case k.ReviewDue && k.DaysSince != nil:
				add(Rec{ID: "review:" + key, Kind: "review_due", Score: (35 + math.Min(float64(*k.DaysSince-reviewInterval(k.Level)), 30)) * u, Title: "Review " + k.Name + " (" + sr.Name + ")",
					Reason: "Last practised " + plural(*k.DaysSince, "day", "days") + " ago; for a " + k.Level + " skill the suggested gap is " + plural(reviewInterval(k.Level), "day", "days") + ex + ".", Action: act})
			case k.Level == LevelUnknown && k.Questions > 0:
				add(Rec{ID: "data:" + key, Kind: "needs_data", Score: 30 * u, Title: "Practise " + k.Name + " (" + sr.Name + ") to find out where you stand",
					Reason: "Only " + plural(k.Attempts, "attempt", "attempts") + " so far; " + strconv.Itoa(MinAttempts) + " are needed before a skill can be graded" + ex + ".", Action: act})
			}
		}
		if sr.NextExam != nil && sr.NextExam.DaysLeft <= ExamSoonDays && sr.Attempts == 0 {
			title, reason, act := "Start practising "+sr.Name, sr.NextExam.Title+" is in "+plural(max(sr.NextExam.DaysLeft, 0), "day", "days")+" and you have no practice attempts for this subject.", Action{Type: "practice", SubjectID: sr.ID}
			if sr.Questions == 0 {
				title, act = "Add practice questions for "+sr.Name, Action{Type: "question_bank", SubjectID: sr.ID}
				reason = sr.NextExam.Title + " is in " + plural(max(sr.NextExam.DaysLeft, 0), "day", "days") + " and this subject has no practice questions."
			}
			add(Rec{ID: "examgap:" + sr.ID, Kind: "exam_gap", Score: 90, Title: title, Reason: reason, Action: act})
		}
		if sr.NextExam != nil && sr.NextExam.DaysLeft <= 21 && sr.Topics.NotStarted > 0 {
			add(Rec{ID: "topics:" + sr.ID, Kind: "unstudied_topics", Score: 50 * u, Title: "Start the " + plural(sr.Topics.NotStarted, "topic", "topics") + " you have not begun in " + sr.Name,
				Reason: sr.NextExam.Title + " is in " + plural(max(sr.NextExam.DaysLeft, 0), "day", "days") + " and " + strconv.Itoa(sr.Topics.NotStarted) + " of " + plural(sr.Topics.Total, "planner topic is", "planner topics are") + " not started.", Action: Action{Type: "planner", SubjectID: sr.ID}})
		}
	}
	for _, p := range s.Coding {
		if !p.Solved && p.Attempts >= 3 {
			add(Rec{ID: "coding:" + p.ProblemID, Kind: "coding_stuck", Score: 45, Title: "Revisit the coding problem \"" + p.Title + "\"",
				Reason: plural(p.Attempts, "submission", "submissions") + " so far, none accepted; the latest verdict was " + p.LastVerdict + ".", Action: Action{Type: "coding", ProblemID: p.ProblemID}})
		}
	}
	if rep.Study.Consistency != nil && *rep.Study.Consistency < 0.5 {
		add(Rec{ID: "study:consistency", Kind: "consistency", Score: 35, Title: "Make your study plan more realistic",
			Reason: "You completed " + strconv.Itoa(rep.Study.Done) + " of " + plural(rep.Study.Done+rep.Study.Skipped+rep.Study.Missed, "planned session", "planned sessions") + " in the last 14 days. Fewer or shorter sessions may be easier to keep.", Action: Action{Type: "planner"}})
	}

	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].Score != recs[j].Score {
			return recs[i].Score > recs[j].Score
		}
		return recs[i].ID < recs[j].ID
	})
	// Keep the list varied: at most MaxRecsPerSub per subject.
	out, per := []Rec{}, map[string]int{}
	for _, r := range recs {
		if r.Action.SubjectID != "" {
			if per[r.Action.SubjectID] >= MaxRecsPerSub {
				continue
			}
			per[r.Action.SubjectID]++
		}
		out = append(out, r)
		if len(out) == MaxRecs {
			break
		}
	}
	return out
}

// BuildPath orders what to do next in one subject: study what you have not begun, fix weak skills,
// grade what has no data yet, then keep developing skills warm. Minutes are suggestions.
func BuildPath(rep Report, s Snapshot, subjectID string) (Path, bool) {
	var sr *SubjectReport
	for i := range rep.Subjects {
		if rep.Subjects[i].ID == subjectID {
			sr = &rep.Subjects[i]
		}
	}
	if sr == nil {
		return Path{}, false
	}
	p := Path{SubjectID: sr.ID, Subject: sr.Name, NextExam: sr.NextExam, Steps: []PathStep{}}
	add := func(st PathStep) {
		if len(p.Steps) < MaxPathSteps {
			p.Steps = append(p.Steps, st)
			p.TotalMinutes += st.Minutes
		}
	}
	topics := []TopicRow{}
	for _, t := range s.Topics {
		if t.SubjectID == subjectID && t.Status != "done" {
			topics = append(topics, t)
		}
	}
	sort.SliceStable(topics, func(i, j int) bool {
		if topics[i].Status != topics[j].Status {
			return topics[i].Status == "in_progress"
		}
		return topics[i].SortOrder < topics[j].SortOrder
	})
	for _, t := range topics {
		why := "Not started yet."
		if t.Status == "in_progress" {
			why = "Marked in progress; finish it before drilling questions."
		}
		add(PathStep{Kind: "study_topic", Title: "Study: " + t.Title, Reason: why, Minutes: t.EstMinutes, Action: Action{Type: "topic", SubjectID: sr.ID, TopicID: t.ID}})
	}
	phase := func(match func(Skill) bool, reason func(Skill) string, kind string, minutes int) {
		for _, k := range sr.Skills {
			if k.Questions == 0 && k.Attempts == 0 || !match(k) {
				continue
			}
			act := Action{Type: "practice", SubjectID: sr.ID, TopicID: k.TopicID}
			if k.Kind == "unit" && k.Name != "General" {
				act.Unit = k.Name
			}
			add(PathStep{Kind: kind, Title: "Practise: " + k.Name, Reason: reason(k), Minutes: minutes, Action: act})
		}
	}
	phase(func(k Skill) bool { return k.Level == LevelWeak },
		func(k Skill) string {
			return "Weak so far: " + pct(k.Accuracy) + " over " + plural(k.Attempts, "attempt", "attempts") + "."
		}, "practise", 20)
	phase(func(k Skill) bool { return k.Level == LevelUnknown && k.Questions > 0 },
		func(k Skill) string {
			return "Only " + plural(k.Attempts, "attempt", "attempts") + " so far, too few to grade. Practise to find out where you stand."
		}, "practise", 15)
	phase(func(k Skill) bool { return k.Level == LevelDeveloping },
		func(k Skill) string {
			return "Developing: " + pct(k.Accuracy) + " over " + plural(k.Attempts, "attempt", "attempts") + "."
		}, "practise", 15)
	phase(func(k Skill) bool { return k.Level == LevelStrong && k.ReviewDue },
		func(k Skill) string {
			return "Strong (" + pct(k.Accuracy) + ") but not practised for " + plural(*k.DaysSince, "day", "days") + "; a short review keeps it fresh."
		}, "review", 10)

	switch {
	case len(p.Steps) == 0 && len(sr.Skills) == 0:
		p.Note = "There is nothing to plan yet for this subject: add planner topics or practice questions."
	case len(p.Steps) == 0:
		p.Note = "Nothing needs attention right now. Keep practising to stay sharp."
	default:
		p.Note = "Minutes are suggestions to size your plan, not measurements. Reorder as you see fit."
	}
	return p, true
}
