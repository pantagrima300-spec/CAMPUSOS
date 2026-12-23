// Package career is the student's own placement workspace: DSA practice tracking, a project portfolio,
// an opportunity and application tracker, and a short readiness checklist.
//
// Nothing here is supplied, discovered or verified by CampusOS. The server never fetches the URLs it
// stores (so there is nothing to scrape and nothing to abuse), and every opportunity must say where the
// student found it.
package career

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrLimit     = errors.New("limit reached")
	MaxDSA       = 1000
	MaxProjects  = 50
	MaxOpps      = 500
	MaxEvents    = 100 // per opportunity
	DSATarget    = 5   // solved problems per topic that the page treats as "covered well"; a rule of thumb, not a standard
	dsaTopics    = []string{"arrays", "strings", "hashing", "two_pointers", "sliding_window", "linked_list", "stack_queue", "recursion", "sorting_searching", "trees", "heaps", "graphs", "dp", "greedy", "bit_manipulation", "math"}
	dsaStatuses  = []string{"todo", "attempted", "solved", "revisit"}
	projStatuses = []string{"idea", "building", "shipped"}
	oppKinds     = []string{"internship", "job", "hackathon", "scholarship", "competition", "other"}
	oppStatuses  = []string{"saved", "applying", "applied", "interview", "offer", "rejected", "withdrawn", "ignored"}
	eventKinds   = []string{"online_assessment", "interview", "note"} // what a client may add; status_change is system-made
	checklist    = []string{"resume", "github", "linkedin", "aptitude", "cs_fundamentals", "mock_interview", "hr_questions"}
)

func in(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// cleanURL accepts only plain http(s) links without embedded credentials. It returns "" for no link.
func cleanURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if len(raw) > 500 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	return u.String(), true
}

// cleanList trims, collapses and de-duplicates (case-insensitively), dropping blanks.
func cleanList(in []string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, s := range in {
		s = collapse(s)
		k := strings.ToLower(s)
		if s == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}

// ---- DSA ----

type DSAItem struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Topic           string     `json:"topic"`
	Difficulty      int        `json:"difficulty"`
	Platform        *string    `json:"platform"`
	URL             *string    `json:"url"`
	Status          string     `json:"status"`
	Notes           *string    `json:"notes"`
	SolvedAt        *time.Time `json:"solved_at"`
	LastPracticedAt *time.Time `json:"last_practiced_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

type DSAInput struct {
	Title      string `json:"title"`
	Topic      string `json:"topic"`
	Difficulty int    `json:"difficulty"`
	Platform   string `json:"platform"`
	URL        string `json:"url"`
	Status     string `json:"status"`
	Notes      string `json:"notes"`
}

func (v *DSAInput) Normalise() {
	v.Title, v.Platform = collapse(v.Title), collapse(v.Platform)
	v.Notes = strings.TrimSpace(v.Notes)
	if v.Difficulty == 0 {
		v.Difficulty = 2
	}
	if v.Status == "" {
		v.Status = "todo"
	}
}

func (v *DSAInput) Validate() map[string]string {
	f := map[string]string{}
	if v.Title == "" || tooLong(v.Title, 160) {
		f["title"] = "enter a title of up to 160 characters"
	}
	if !in(dsaTopics, v.Topic) {
		f["topic"] = "choose a topic"
	}
	if v.Difficulty < 1 || v.Difficulty > 3 {
		f["difficulty"] = "must be 1, 2 or 3"
	}
	if tooLong(v.Platform, 40) {
		f["platform"] = "at most 40 characters"
	}
	if u, ok := cleanURL(v.URL); !ok {
		f["url"] = "enter a full http or https link"
	} else {
		v.URL = u
	}
	if !in(dsaStatuses, v.Status) {
		f["status"] = "choose a status"
	}
	if tooLong(v.Notes, 2000) {
		f["notes"] = "at most 2000 characters"
	}
	return f
}

// ---- projects ----

type Project struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	Role       *string   `json:"role"`
	Tech       []string  `json:"tech"`
	RepoURL    *string   `json:"repo_url"`
	DemoURL    *string   `json:"demo_url"`
	Status     string    `json:"status"`
	Highlights []string  `json:"highlights"`
	Featured   bool      `json:"featured"`
	StartedOn  *string   `json:"started_on"`
	Gaps       []string  `json:"gaps"` // what would make this entry stronger, from ProjectGaps
	CreatedAt  time.Time `json:"created_at"`
}

type ProjectInput struct {
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Role       string   `json:"role"`
	Tech       []string `json:"tech"`
	RepoURL    string   `json:"repo_url"`
	DemoURL    string   `json:"demo_url"`
	Status     string   `json:"status"`
	Highlights []string `json:"highlights"`
	Featured   bool     `json:"featured"`
	StartedOn  string   `json:"started_on"`
}

func (v *ProjectInput) Normalise() {
	v.Title, v.Role = collapse(v.Title), collapse(v.Role)
	v.Summary = strings.TrimSpace(v.Summary)
	v.Tech, v.Highlights = cleanList(v.Tech), cleanList(v.Highlights)
	if v.Status == "" {
		v.Status = "building"
	}
}

func (v *ProjectInput) Validate() map[string]string {
	f := map[string]string{}
	if v.Title == "" || tooLong(v.Title, 120) {
		f["title"] = "enter a title of up to 120 characters"
	}
	if tooLong(v.Summary, 1000) {
		f["summary"] = "at most 1000 characters"
	}
	if tooLong(v.Role, 80) {
		f["role"] = "at most 80 characters"
	}
	if len(v.Tech) > 10 {
		f["tech"] = "at most 10 items"
	}
	for _, t := range v.Tech {
		if tooLong(t, 30) {
			f["tech"] = "each item at most 30 characters"
		}
	}
	if len(v.Highlights) > 5 {
		f["highlights"] = "at most 5 highlights"
	}
	for _, h := range v.Highlights {
		if tooLong(h, 200) {
			f["highlights"] = "each highlight at most 200 characters"
		}
	}
	if u, ok := cleanURL(v.RepoURL); !ok {
		f["repo_url"] = "enter a full http or https link"
	} else {
		v.RepoURL = u
	}
	if u, ok := cleanURL(v.DemoURL); !ok {
		f["demo_url"] = "enter a full http or https link"
	} else {
		v.DemoURL = u
	}
	if !in(projStatuses, v.Status) {
		f["status"] = "choose idea, building or shipped"
	}
	if v.StartedOn != "" {
		if _, err := time.Parse("2006-01-02", v.StartedOn); err != nil {
			f["started_on"] = "use the form YYYY-MM-DD"
		}
	}
	return f
}

// ProjectGaps lists, in plain words, what is missing from a portfolio entry. Ideas are exempt: they have
// nothing to link yet.
func ProjectGaps(p Project) []string {
	g := []string{}
	if p.Status != "idea" && (p.RepoURL == nil || *p.RepoURL == "") {
		g = append(g, "Add a repository link so others can see the work")
	}
	if len(p.Summary) < 40 {
		g = append(g, "Describe what it does and why in a sentence or two")
	}
	if len(p.Tech) == 0 {
		g = append(g, "List the technologies used")
	}
	if p.Status != "idea" && len(p.Highlights) == 0 {
		g = append(g, "Add a highlight: something you built, measured or decided")
	}
	return g
}

// ---- opportunities ----

type Event struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	Note     *string   `json:"note"`
	StatusTo *string   `json:"status_to"`
}

type Opportunity struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Organisation string     `json:"organisation"`
	URL          *string    `json:"url"`
	SourceLabel  string     `json:"source_label"`
	Location     *string    `json:"location"`
	Deadline     *time.Time `json:"deadline"`
	Status       string     `json:"status"`
	AppliedAt    *time.Time `json:"applied_at"`
	Notes        *string    `json:"notes"`
	Events       []Event    `json:"events"` // empty in list views
	CreatedAt    time.Time  `json:"created_at"`
}

type OppInput struct {
	Kind         string     `json:"kind"`
	Title        string     `json:"title"`
	Organisation string     `json:"organisation"`
	URL          string     `json:"url"`
	SourceLabel  string     `json:"source_label"`
	Location     string     `json:"location"`
	Deadline     *time.Time `json:"deadline"`
	Status       string     `json:"status"` // on create only; use the status endpoint afterwards
	Notes        string     `json:"notes"`
}

func (v *OppInput) Normalise() {
	v.Title, v.Organisation = collapse(v.Title), collapse(v.Organisation)
	v.SourceLabel, v.Location = collapse(v.SourceLabel), collapse(v.Location)
	v.Notes = strings.TrimSpace(v.Notes)
	if v.Status == "" {
		v.Status = "saved"
	}
}

func (v *OppInput) Validate() map[string]string {
	f := map[string]string{}
	if !in(oppKinds, v.Kind) {
		f["kind"] = "choose a type"
	}
	if v.Title == "" || tooLong(v.Title, 160) {
		f["title"] = "enter a title of up to 160 characters"
	}
	if tooLong(v.Organisation, 120) {
		f["organisation"] = "at most 120 characters"
	}
	if v.SourceLabel == "" || tooLong(v.SourceLabel, 120) {
		f["source_label"] = "say where you found this, in up to 120 characters"
	}
	if tooLong(v.Location, 80) {
		f["location"] = "at most 80 characters"
	}
	if u, ok := cleanURL(v.URL); !ok {
		f["url"] = "enter a full http or https link"
	} else {
		v.URL = u
	}
	if !in(oppStatuses, v.Status) {
		f["status"] = "choose a status"
	}
	if tooLong(v.Notes, 2000) {
		f["notes"] = "at most 2000 characters"
	}
	return f
}

type StatusInput struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (v *StatusInput) Validate() map[string]string {
	f := map[string]string{}
	v.Note = strings.TrimSpace(v.Note)
	if !in(oppStatuses, v.Status) {
		f["status"] = "choose a status"
	}
	if tooLong(v.Note, 500) {
		f["note"] = "at most 500 characters"
	}
	return f
}

type EventInput struct {
	Kind string     `json:"kind"`
	At   *time.Time `json:"at"`
	Note string     `json:"note"`
}

func (v *EventInput) Validate() map[string]string {
	f := map[string]string{}
	v.Note = strings.TrimSpace(v.Note)
	if !in(eventKinds, v.Kind) {
		f["kind"] = "choose online assessment, interview or note"
	}
	if v.At == nil {
		f["at"] = "choose when"
	}
	if tooLong(v.Note, 500) {
		f["note"] = "at most 500 characters"
	}
	return f
}
