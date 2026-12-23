package career

import (
	"math"
	"sort"
	"strconv"
	"time"
)

// Thresholds are rules of thumb chosen to be explainable, not tuned against placement outcomes.
const (
	deadlineSoonDays = 7
	deadlineListDays = 30
	followUpDays     = 14
	staleAttemptDays = 7
	eventSoonDays    = 3
	maxRecs          = 8
)

// ---- inputs ----

type DSARow struct {
	Topic, Status   string
	LastPracticedAt *time.Time
}

type OppRow struct {
	ID, Title, Organisation, Kind, Status string
	Deadline, AppliedAt, LastEventAt      *time.Time
}

type EventRow struct {
	OpportunityID, Title, Organisation, Kind string
	At                                       time.Time
	Note                                     string
}

type Snapshot struct {
	DSA       []DSARow
	Projects  []Project
	Opps      []OppRow
	Events    []EventRow // future online assessments and interviews
	Checklist map[string]bool
}

// ---- outputs ----

type TopicStat struct {
	Topic     string `json:"topic"`
	Total     int    `json:"total"`
	Todo      int    `json:"todo"`
	Attempted int    `json:"attempted"`
	Solved    int    `json:"solved"`
	Revisit   int    `json:"revisit"`
}

type DSAReport struct {
	Total         int         `json:"total"`
	Solved        int         `json:"solved"`
	CoveredTopics int         `json:"covered_topics"` // topics with at least one solved problem
	Target        int         `json:"target_per_topic"`
	Topics        []TopicStat `json:"topics"`
}

type ProjectReport struct {
	Total    int `json:"total"`
	Shipped  int `json:"shipped"`
	Featured int `json:"featured"`
	WithGaps int `json:"with_gaps"`
}

type Due struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Organisation string    `json:"organisation"`
	Kind         string    `json:"kind"`
	Status       string    `json:"status"`
	Deadline     time.Time `json:"deadline"`
	DaysLeft     int       `json:"days_left"` // negative when overdue
}

type FollowUp struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Organisation string `json:"organisation"`
	DaysSince    int    `json:"days_since"`
}

type UpcomingEvent struct {
	OpportunityID string    `json:"opportunity_id"`
	Title         string    `json:"title"`
	Organisation  string    `json:"organisation"`
	Kind          string    `json:"kind"`
	At            time.Time `json:"at"`
	Note          string    `json:"note"`
	DaysLeft      int       `json:"days_left"`
}

type OppReport struct {
	Total     int             `json:"total"`
	ByStatus  map[string]int  `json:"by_status"`
	Open      int             `json:"open"` // saved, applying, applied or interview
	Deadlines []Due           `json:"deadlines"`
	Overdue   []Due           `json:"overdue"`
	FollowUps []FollowUp      `json:"follow_ups"`
	Events    []UpcomingEvent `json:"events"`
}

type CheckItem struct {
	Key  string `json:"key"`
	Done bool   `json:"done"`
}

type Action struct {
	Type  string `json:"type"` // dsa | project | opportunity | opportunities | checklist
	Topic string `json:"topic"`
	ID    string `json:"id"`
	Key   string `json:"key"`
}

type Rec struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Score  float64 `json:"score"`
	Title  string  `json:"title"`
	Reason string  `json:"reason"`
	Action Action  `json:"action"`
}

type Report struct {
	GeneratedAt     time.Time     `json:"generated_at"`
	DSA             DSAReport     `json:"dsa"`
	Projects        ProjectReport `json:"projects"`
	Opportunities   OppReport     `json:"opportunities"`
	Checklist       []CheckItem   `json:"checklist"`
	Recommendations []Rec         `json:"recommendations"`
	Notes           []string      `json:"notes"`
}

func daysUntil(t, now time.Time) int { return int(math.Ceil(t.Sub(now).Hours() / 24)) }
func daysSince(t, now time.Time) int { return int(now.Sub(t).Hours() / 24) }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func isOpen(s string) bool {
	return s == "saved" || s == "applying" || s == "applied" || s == "interview"
}

// Analyse builds the placement overview. now is injected so tests are reproducible.
func Analyse(s Snapshot, now time.Time) Report {
	r := Report{GeneratedAt: now, Recommendations: []Rec{}, Checklist: []CheckItem{}}

	stats := map[string]*TopicStat{}
	for _, t := range dsaTopics {
		stats[t] = &TopicStat{Topic: t}
	}
	r.DSA.Target = DSATarget
	var stale, revisit int
	for _, d := range s.DSA {
		st, ok := stats[d.Topic]
		if !ok {
			continue
		}
		st.Total++
		r.DSA.Total++
		switch d.Status {
		case "todo":
			st.Todo++
		case "attempted":
			st.Attempted++
			if d.LastPracticedAt != nil && daysSince(*d.LastPracticedAt, now) >= staleAttemptDays {
				stale++
			}
		case "solved":
			st.Solved++
			r.DSA.Solved++
		case "revisit":
			st.Revisit++
			revisit++
		}
	}
	for _, t := range dsaTopics {
		r.DSA.Topics = append(r.DSA.Topics, *stats[t])
		if stats[t].Solved > 0 {
			r.DSA.CoveredTopics++
		}
	}

	r.Projects.Total = len(s.Projects)
	var gapProject *Project
	for i, p := range s.Projects {
		if p.Status == "shipped" {
			r.Projects.Shipped++
		}
		if p.Featured {
			r.Projects.Featured++
		}
		if len(ProjectGaps(p)) > 0 {
			r.Projects.WithGaps++
			if gapProject == nil || (p.Featured && !gapProject.Featured) {
				gapProject = &s.Projects[i]
			}
		}
	}

	o := &r.Opportunities
	o.ByStatus, o.Deadlines, o.Overdue, o.FollowUps, o.Events = map[string]int{}, []Due{}, []Due{}, []FollowUp{}, []UpcomingEvent{}
	for _, op := range s.Opps {
		o.Total++
		o.ByStatus[op.Status]++
		if isOpen(op.Status) {
			o.Open++
		}
		if op.Deadline != nil && (op.Status == "saved" || op.Status == "applying") {
			d := Due{ID: op.ID, Title: op.Title, Organisation: op.Organisation, Kind: op.Kind, Status: op.Status, Deadline: *op.Deadline, DaysLeft: daysUntil(*op.Deadline, now)}
			switch {
			case op.Deadline.Before(now):
				o.Overdue = append(o.Overdue, d)
			case d.DaysLeft <= deadlineListDays:
				o.Deadlines = append(o.Deadlines, d)
			}
		}
		if op.Status == "applied" && op.AppliedAt != nil {
			last := *op.AppliedAt
			if op.LastEventAt != nil && op.LastEventAt.After(last) {
				last = *op.LastEventAt
			}
			if n := daysSince(last, now); n >= followUpDays {
				o.FollowUps = append(o.FollowUps, FollowUp{ID: op.ID, Title: op.Title, Organisation: op.Organisation, DaysSince: n})
			}
		}
	}
	sort.SliceStable(o.Deadlines, func(i, j int) bool { return o.Deadlines[i].Deadline.Before(o.Deadlines[j].Deadline) })
	sort.SliceStable(o.Overdue, func(i, j int) bool { return o.Overdue[i].Deadline.After(o.Overdue[j].Deadline) })
	sort.SliceStable(o.FollowUps, func(i, j int) bool { return o.FollowUps[i].DaysSince > o.FollowUps[j].DaysSince })
	for _, e := range s.Events {
		if e.At.Before(now) {
			continue
		}
		o.Events = append(o.Events, UpcomingEvent{OpportunityID: e.OpportunityID, Title: e.Title, Organisation: e.Organisation, Kind: e.Kind, At: e.At, Note: e.Note, DaysLeft: daysUntil(e.At, now)})
	}
	sort.SliceStable(o.Events, func(i, j int) bool { return o.Events[i].At.Before(o.Events[j].At) })

	for _, k := range checklist {
		r.Checklist = append(r.Checklist, CheckItem{Key: k, Done: s.Checklist[k]})
	}

	r.Recommendations = recommend(r, s, stale, revisit, gapProject)
	r.Notes = []string{"Everything here is what you entered. CampusOS does not list, verify or recommend jobs, internships, hackathons or scholarships: check every posting at its own source before you apply."}
	if r.DSA.Total == 0 && r.Projects.Total == 0 && o.Total == 0 {
		r.Notes = append([]string{"You have not added anything yet. Start with a few DSA problems you have solved, one project and the opportunities you are considering."}, r.Notes...)
	}
	return r
}

func recommend(r Report, s Snapshot, stale, revisit int, gap *Project) []Rec {
	var recs []Rec
	add := func(x Rec) { recs = append(recs, x) }
	o := r.Opportunities

	for _, e := range o.Events {
		if e.DaysLeft <= eventSoonDays {
			label := map[string]string{"interview": "interview", "online_assessment": "online assessment"}[e.Kind]
			add(Rec{ID: "event:" + e.OpportunityID + ":" + e.At.Format(time.RFC3339), Kind: "event_soon", Score: 100 - float64(e.DaysLeft)*10,
				Title:  "Prepare for the " + label + " with " + orName(e.Organisation, e.Title),
				Reason: "It is " + inDays(e.DaysLeft) + ".", Action: Action{Type: "opportunity", ID: e.OpportunityID}})
		}
	}
	for _, d := range o.Deadlines {
		if d.DaysLeft <= deadlineSoonDays {
			add(Rec{ID: "deadline:" + d.ID, Kind: "deadline_soon", Score: 90 - float64(d.DaysLeft)*5,
				Title: "Finish applying: " + d.Title, Reason: "Deadline " + inDays(d.DaysLeft) + "; it is still marked \"" + d.Status + "\".", Action: Action{Type: "opportunity", ID: d.ID}})
		}
	}
	for _, d := range o.Overdue {
		add(Rec{ID: "overdue:" + d.ID, Kind: "deadline_missed", Score: 40, Title: "Update or archive: " + d.Title,
			Reason: "Its deadline passed " + plural(-d.DaysLeft, "day", "days") + " ago and it is still \"" + d.Status + "\".", Action: Action{Type: "opportunity", ID: d.ID}})
	}
	for _, f := range o.FollowUps {
		add(Rec{ID: "followup:" + f.ID, Kind: "follow_up", Score: 35 + math.Min(float64(f.DaysSince-followUpDays), 20), Title: "Follow up or update: " + f.Title,
			Reason: "Applied " + plural(f.DaysSince, "day", "days") + " ago with no later update.", Action: Action{Type: "opportunity", ID: f.ID}})
	}

	switch {
	case r.DSA.Total == 0:
		add(Rec{ID: "dsa:start", Kind: "dsa_start", Score: 60, Title: "Start tracking your DSA practice", Reason: "No problems recorded yet, so there is nothing to build on.", Action: Action{Type: "dsa"}})
	default:
		n := 0
		for _, t := range r.DSA.Topics {
			if t.Solved == 0 && n < 2 {
				n++
				add(Rec{ID: "dsa:uncovered:" + t.Topic, Kind: "dsa_uncovered", Score: 45 - float64(n), Title: "Solve your first problem in " + topicName(t.Topic),
					Reason: "No solved problems in this topic yet; it is part of the standard DSA roadmap. " + plural(r.DSA.CoveredTopics, "topic", "topics") + " of " + strconv.Itoa(len(dsaTopics)) + " covered.", Action: Action{Type: "dsa", Topic: t.Topic}})
			}
		}
		if revisit > 0 {
			add(Rec{ID: "dsa:revisit", Kind: "dsa_revisit", Score: 40, Title: "Revisit the problems you marked for revision",
				Reason: plural(revisit, "problem is", "problems are") + " marked \"revisit\".", Action: Action{Type: "dsa"}})
		}
		if stale > 0 {
			add(Rec{ID: "dsa:stale", Kind: "dsa_stale", Score: 38, Title: "Finish the problems you started",
				Reason: plural(stale, "problem has", "problems have") + " been \"attempted\" for over a week without being solved.", Action: Action{Type: "dsa"}})
		}
	}
	if r.Projects.Total == 0 {
		add(Rec{ID: "project:none", Kind: "no_projects", Score: 55, Title: "Add a project to your portfolio", Reason: "Interviewers often ask about projects, and you have none recorded.", Action: Action{Type: "project"}})
	} else if gap != nil {
		g := ProjectGaps(*gap)
		add(Rec{ID: "project:gap:" + gap.ID, Kind: "project_gaps", Score: 42, Title: "Strengthen \"" + gap.Title + "\"", Reason: g[0] + ".", Action: Action{Type: "project", ID: gap.ID}})
	}
	if o.Total == 0 {
		add(Rec{ID: "opps:none", Kind: "no_opportunities", Score: 25, Title: "Track the opportunities you are considering",
			Reason: "Saving each with its source and deadline keeps applications from slipping.", Action: Action{Type: "opportunities"}})
	}
	for _, c := range r.Checklist {
		if !c.Done {
			add(Rec{ID: "check:" + c.Key, Kind: "checklist", Score: 30, Title: "Next on your readiness checklist: " + checkName(c.Key),
				Reason: "Not ticked yet. The checklist is yours to maintain; nothing verifies it.", Action: Action{Type: "checklist", Key: c.Key}})
			break
		}
	}

	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].Score != recs[j].Score {
			return recs[i].Score > recs[j].Score
		}
		return recs[i].ID < recs[j].ID
	})
	if len(recs) > maxRecs {
		recs = recs[:maxRecs]
	}
	if recs == nil {
		recs = []Rec{}
	}
	return recs
}

func inDays(n int) string {
	switch {
	case n <= 0:
		return "today"
	case n == 1:
		return "tomorrow"
	}
	return "in " + strconv.Itoa(n) + " days"
}

func orName(org, title string) string {
	if org != "" {
		return org
	}
	return title
}

var topicNames = map[string]string{"arrays": "arrays", "strings": "strings", "hashing": "hashing", "two_pointers": "two pointers", "sliding_window": "sliding window", "linked_list": "linked lists", "stack_queue": "stacks and queues", "recursion": "recursion and backtracking", "sorting_searching": "sorting and searching", "trees": "trees", "heaps": "heaps", "graphs": "graphs", "dp": "dynamic programming", "greedy": "greedy algorithms", "bit_manipulation": "bit manipulation", "math": "math"}

func topicName(t string) string { return topicNames[t] }

var checkNames = map[string]string{"resume": "get your resume reviewed", "github": "tidy your GitHub profile", "linkedin": "complete your LinkedIn profile", "aptitude": "practise aptitude questions", "cs_fundamentals": "revise OS, DBMS and networks", "mock_interview": "do a mock interview", "hr_questions": "prepare HR answers"}

func checkName(k string) string { return checkNames[k] }
