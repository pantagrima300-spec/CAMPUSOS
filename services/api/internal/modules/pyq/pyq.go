// Package pyq is previous-year-paper intelligence over papers the STUDENT supplies. It extracts
// questions with simple heuristics, lets the student review them, maps them to their own knowledge
// graph, and reports what was OBSERVED in those papers. It never ships papers, never claims a result is
// official and never predicts what a future exam will ask.
package pyq

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrBadReference  = errors.New("subject, document or topic does not belong to this student")
	ErrLimit         = errors.New("limit reached")
	ErrAlreadyMade   = errors.New("already added to the bank")
	MaxPapers        = 60
	MaxQuestions     = 3000
	MaxTextBytes     = 120 * 1024
	SimilarThreshold = 0.6
	maxClusters      = 20
	maxPracticeSet   = 12
)

const Notice = "These counts describe only the papers you uploaded and confirmed. They are not official, they are not a forecast, and they say nothing about what a future exam will ask."

// ---- types ----

type Paper struct {
	ID         string    `json:"id"`
	SubjectID  string    `json:"subject_id"`
	DocumentID *string   `json:"document_id"`
	Title      string    `json:"title"`
	ExamYear   int       `json:"exam_year"`
	ExamLabel  *string   `json:"exam_label"`
	Questions  int       `json:"questions"`
	Confirmed  int       `json:"confirmed"`
	CreatedAt  time.Time `json:"created_at"`
}

type PaperInput struct {
	SubjectID  string  `json:"subject_id"`
	DocumentID *string `json:"document_id"`
	Title      string  `json:"title"`
	ExamYear   int     `json:"exam_year"`
	ExamLabel  string  `json:"exam_label"`
	Text       string  `json:"text"`
}

type Question struct {
	ID             string   `json:"id"`
	PaperID        string   `json:"paper_id"`
	SubjectID      string   `json:"subject_id"`
	Position       int      `json:"position"`
	Label          *string  `json:"label"`
	Prompt         string   `json:"prompt"`
	Marks          *int     `json:"marks"`
	Kind           string   `json:"kind"`
	KindMethod     string   `json:"kind_method"`
	Status         string   `json:"status"`
	NodeID         *string  `json:"node_id"`
	NodeTitle      *string  `json:"node_title"`
	NodeMethod     *string  `json:"node_method"`
	NodeConfidence *float64 `json:"node_confidence"`
	QuestionID     *string  `json:"question_id"`
	ExamYear       int      `json:"exam_year"`
}

// NewQuestion is a parsed question plus its suggested topic mapping, ready to store.
type NewQuestion struct {
	Parsed
	NodeID     *string
	Confidence *float64
}

type QuestionEdit struct {
	Prompt *string `json:"prompt"`
	Marks  *int    `json:"marks"`
	Kind   *string `json:"kind"`
	Status *string `json:"status"`
	// NodeID: omitted keeps the mapping; "" clears it; an id sets it (a student decision).
	NodeID *string `json:"node_id"`
	// ClearMarks removes the marks value (a JSON null cannot be told apart from "omitted").
	ClearMarks bool `json:"clear_marks"`
}

type Node struct{ ID, Title string }

// Mapping is the single best graph node for a question, or none.
func MapNode(prompt string, nodes []Node) (id string, confidence float64, ok bool) {
	best := 0
	for _, n := range nodes {
		matched, hit := knowledge.MatchTitle(n.Title, prompt)
		if !hit {
			continue
		}
		score := len(matched)*10 + utf8.RuneCountInString(n.Title)/10
		if score > best {
			best, id, ok = score, n.ID, true
			confidence = float64(len(matched))*0.1 + 0.4
			if confidence > 0.9 {
				confidence = 0.9
			}
		}
	}
	return id, confidence, ok
}

// ---- validation ----

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func (in *PaperInput) Normalise() {
	in.Title = collapse(in.Title)
	in.ExamLabel = collapse(in.ExamLabel)
	if in.DocumentID != nil && *in.DocumentID == "" {
		in.DocumentID = nil
	}
}

func (in PaperInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 160 {
		f["title"] = "enter a title up to 160 characters"
	}
	if in.ExamYear < 1990 || in.ExamYear > 2100 {
		f["exam_year"] = "enter the exam year (1990-2100)"
	}
	if utf8.RuneCountInString(in.ExamLabel) > 80 {
		f["exam_label"] = "at most 80 characters"
	}
	if in.DocumentID != nil && !catalog.IsUUID(*in.DocumentID) {
		f["document_id"] = "choose one of your documents"
	}
	switch {
	case in.DocumentID == nil && strings.TrimSpace(in.Text) == "":
		f["text"] = "paste the paper's text or choose an uploaded document"
	case in.DocumentID != nil && strings.TrimSpace(in.Text) != "":
		f["text"] = "give either pasted text or a document, not both"
	case len(in.Text) > MaxTextBytes:
		f["text"] = "at most 120 KB of text"
	}
	return f
}

func (e *QuestionEdit) Normalise() {
	if e.Prompt != nil {
		p := strings.TrimSpace(*e.Prompt)
		e.Prompt = &p
	}
}

func (e QuestionEdit) Validate() map[string]string {
	f := map[string]string{}
	if e.Prompt != nil && (*e.Prompt == "" || utf8.RuneCountInString(*e.Prompt) > MaxPromptRune) {
		f["prompt"] = "enter the question, up to 4000 characters"
	}
	if e.Marks != nil && (*e.Marks < 1 || *e.Marks > 100) {
		f["marks"] = "must be between 1 and 100"
	}
	if e.Marks != nil && e.ClearMarks {
		f["marks"] = "give marks or clear them, not both"
	}
	if e.Kind != nil && !validKind(*e.Kind) {
		f["kind"] = "must be mcq, numerical, short, long, conceptual or interview"
	}
	if e.Status != nil && *e.Status != "confirmed" && *e.Status != "suggested" {
		f["status"] = "must be confirmed or suggested"
	}
	if e.NodeID != nil && *e.NodeID != "" && !catalog.IsUUID(*e.NodeID) {
		f["node_id"] = "choose one of your graph nodes"
	}
	if e.Prompt == nil && e.Marks == nil && !e.ClearMarks && e.Kind == nil && e.Status == nil && e.NodeID == nil {
		f["prompt"] = "nothing to change"
	}
	return f
}

func validKind(k string) bool {
	switch k {
	case "mcq", "numerical", "short", "long", "conceptual", "interview":
		return true
	}
	return false
}

// PromoteInput is what the student adds to turn an observed question into a bank question: the answer
// side, which a paper does not contain.
type PromoteInput struct {
	Kind             string                 `json:"kind"`
	Difficulty       int                    `json:"difficulty"`
	ModelAnswer      string                 `json:"model_answer"`
	Explanation      string                 `json:"explanation"`
	NumericAnswer    *float64               `json:"numeric_answer"`
	NumericTolerance *float64               `json:"numeric_tolerance"`
	Options          []practice.OptionInput `json:"options"`
	Hints            []string               `json:"hints"`
	Tags             []string               `json:"tags"`
	Unit             string                 `json:"unit"`
}

// ---- analysis ----

// AQ is a confirmed question as the analysis sees it.
type AQ struct {
	ID       string
	PaperID  string
	Year     int
	Label    string
	Prompt   string
	Marks    *int
	Kind     string
	NodeID   *string
	Promoted bool
}

type ANode struct{ ID, Title, Kind string }

type KindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
	Marks int    `json:"marks"`
}

type YearCount struct {
	Year  int `json:"year"`
	Count int `json:"count"`
}

type TopicStat struct {
	NodeID    string      `json:"node_id"`
	Title     string      `json:"title"`
	Count     int         `json:"count"`
	Marks     int         `json:"marks"`
	Years     []YearCount `json:"years"`
	YearsSeen int         `json:"years_seen"`
}

type ClusterItem struct {
	ID     string `json:"id"`
	Year   int    `json:"year"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
}

type Cluster struct {
	Items  []ClusterItem `json:"items"`
	Years  []int         `json:"years"`
	NodeID *string       `json:"node_id"`
}

type Observed struct {
	Papers    int         `json:"papers"`
	Years     []int       `json:"years"`
	Confirmed int         `json:"confirmed"`
	Pending   int         `json:"pending"` // extracted but not yet confirmed: not counted anywhere below
	Mapped    int         `json:"mapped"`
	Unmapped  int         `json:"unmapped"`
	ByKind    []KindCount `json:"by_kind"`
	Topics    []TopicStat `json:"topics"`
	Recurring []Cluster   `json:"recurring"`
	Statement string      `json:"statement"`
}

type NodeRef struct {
	NodeID string `json:"node_id"`
	Title  string `json:"title"`
}

type PracticeItem struct {
	ID     string  `json:"id"`
	Year   int     `json:"year"`
	Label  string  `json:"label"`
	Prompt string  `json:"prompt"`
	Reason string  `json:"reason"` // worded as observed history
	NodeID *string `json:"node_id"`
}

type Recommendations struct {
	Statement   string         `json:"statement"`
	NotObserved []NodeRef      `json:"not_observed"`
	PracticeSet []PracticeItem `json:"practice_set"`
}

type Analysis struct {
	SubjectID       string          `json:"subject_id"`
	Observed        Observed        `json:"observed"`
	Recommendations Recommendations `json:"recommendations"`
	Notice          string          `json:"notice"`
}

// Analyse is pure and deterministic. Only confirmed questions arrive here.
func Analyse(subjectID string, papers int, pending int, qs []AQ, nodes []ANode) Analysis {
	a := Analysis{SubjectID: subjectID, Notice: Notice}
	o := &a.Observed
	o.Papers, o.Pending, o.Confirmed = papers, pending, len(qs)
	o.ByKind, o.Topics, o.Recurring = []KindCount{}, []TopicStat{}, []Cluster{}
	years := map[int]bool{}
	kinds := map[string]*KindCount{}
	title := map[string]string{}
	for _, n := range nodes {
		title[n.ID] = n.Title
	}
	type acc struct {
		count, marks int
		years        map[int]int
	}
	topics := map[string]*acc{}
	for _, q := range qs {
		years[q.Year] = true
		k := kinds[q.Kind]
		if k == nil {
			k = &KindCount{Kind: q.Kind}
			kinds[q.Kind] = k
		}
		k.Count++
		if q.Marks != nil {
			k.Marks += *q.Marks
		}
		if q.NodeID == nil || title[*q.NodeID] == "" {
			o.Unmapped++
			continue
		}
		o.Mapped++
		t := topics[*q.NodeID]
		if t == nil {
			t = &acc{years: map[int]int{}}
			topics[*q.NodeID] = t
		}
		t.count++
		t.years[q.Year]++
		if q.Marks != nil {
			t.marks += *q.Marks
		}
	}
	for y := range years {
		o.Years = append(o.Years, y)
	}
	sort.Ints(o.Years)
	if o.Years == nil {
		o.Years = []int{}
	}
	for _, k := range kinds {
		o.ByKind = append(o.ByKind, *k)
	}
	sort.Slice(o.ByKind, func(i, j int) bool {
		if o.ByKind[i].Count != o.ByKind[j].Count {
			return o.ByKind[i].Count > o.ByKind[j].Count
		}
		return o.ByKind[i].Kind < o.ByKind[j].Kind
	})
	for id, t := range topics {
		ts := TopicStat{NodeID: id, Title: title[id], Count: t.count, Marks: t.marks, YearsSeen: len(t.years)}
		for y, c := range t.years {
			ts.Years = append(ts.Years, YearCount{Year: y, Count: c})
		}
		sort.Slice(ts.Years, func(i, j int) bool { return ts.Years[i].Year < ts.Years[j].Year })
		o.Topics = append(o.Topics, ts)
	}
	sort.Slice(o.Topics, func(i, j int) bool {
		if o.Topics[i].Count != o.Topics[j].Count {
			return o.Topics[i].Count > o.Topics[j].Count
		}
		return o.Topics[i].Title < o.Topics[j].Title
	})
	o.Recurring = recurring(qs)
	o.Statement = "Observed in your uploaded papers."

	r := &a.Recommendations
	r.Statement = "Suggestions for you to judge, not findings: they follow from what was and was not observed in your papers."
	r.NotObserved, r.PracticeSet = []NodeRef{}, []PracticeItem{}
	for _, n := range nodes {
		if _, seen := topics[n.ID]; !seen {
			r.NotObserved = append(r.NotObserved, NodeRef{NodeID: n.ID, Title: n.Title})
		}
	}
	sort.Slice(r.NotObserved, func(i, j int) bool { return r.NotObserved[i].Title < r.NotObserved[j].Title })
	r.PracticeSet = practiceSet(qs, o.Recurring, topics2counts(o.Topics))
	return a
}

func topics2counts(ts []TopicStat) map[string]TopicStat {
	m := map[string]TopicStat{}
	for _, t := range ts {
		m[t.NodeID] = t
	}
	return m
}

// recurring groups similar questions (single-link, lexical) and keeps groups seen in two or more years.
func recurring(qs []AQ) []Cluster {
	n := len(qs)
	sets := make([]map[string]bool, n)
	for i, q := range qs {
		sets[i] = set(Tokens(q.Prompt))
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if qs[i].PaperID != qs[j].PaperID && jaccard(sets[i], sets[j]) >= SimilarThreshold {
				parent[find(i)] = find(j)
			}
		}
	}
	groups := map[int][]int{}
	for i := range qs {
		groups[find(i)] = append(groups[find(i)], i)
	}
	out := []Cluster{}
	for _, g := range groups {
		ys := map[int]bool{}
		for _, i := range g {
			ys[qs[i].Year] = true
		}
		if len(g) < 2 || len(ys) < 2 {
			continue
		}
		c := Cluster{Items: []ClusterItem{}, Years: []int{}}
		for y := range ys {
			c.Years = append(c.Years, y)
		}
		sort.Ints(c.Years)
		sort.Slice(g, func(a, b int) bool {
			if qs[g[a]].Year != qs[g[b]].Year {
				return qs[g[a]].Year < qs[g[b]].Year
			}
			return qs[g[a]].ID < qs[g[b]].ID
		})
		for _, i := range g {
			c.Items = append(c.Items, ClusterItem{ID: qs[i].ID, Year: qs[i].Year, Label: qs[i].Label, Prompt: qs[i].Prompt})
			if c.NodeID == nil {
				c.NodeID = qs[i].NodeID
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Years) != len(out[j].Years) {
			return len(out[i].Years) > len(out[j].Years)
		}
		if len(out[i].Items) != len(out[j].Items) {
			return len(out[i].Items) > len(out[j].Items)
		}
		return out[i].Items[0].ID < out[j].Items[0].ID
	})
	if len(out) > maxClusters {
		out = out[:maxClusters]
	}
	return out
}

// practiceSet picks bank-ready questions that have not been added yet: first one question from each
// recurring group, then the most recent question of each most-frequent topic. The reasons only state
// what was observed.
func practiceSet(qs []AQ, clusters []Cluster, topics map[string]TopicStat) []PracticeItem {
	byID := map[string]AQ{}
	for _, q := range qs {
		byID[q.ID] = q
	}
	out := []PracticeItem{}
	used := map[string]bool{}
	add := func(q AQ, reason string) {
		if q.Promoted || used[q.ID] || len(out) >= maxPracticeSet {
			return
		}
		used[q.ID] = true
		out = append(out, PracticeItem{ID: q.ID, Year: q.Year, Label: q.Label, Prompt: q.Prompt, Reason: reason, NodeID: q.NodeID})
	}
	for _, c := range clusters {
		last := byID[c.Items[len(c.Items)-1].ID]
		add(last, "A similar question appears in "+itoa(len(c.Years))+" different years of your papers.")
	}
	ordered := make([]TopicStat, 0, len(topics))
	for _, t := range topics {
		ordered = append(ordered, t)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Count != ordered[j].Count {
			return ordered[i].Count > ordered[j].Count
		}
		return ordered[i].Title < ordered[j].Title
	})
	for _, t := range ordered {
		var best *AQ
		for i := range qs {
			q := qs[i]
			if q.NodeID != nil && *q.NodeID == t.NodeID && !q.Promoted && (best == nil || q.Year > best.Year) {
				best = &qs[i]
			}
		}
		if best != nil {
			add(*best, "Topic \""+t.Title+"\" has "+itoa(t.Count)+" question"+plural(t.Count)+" across "+itoa(t.YearsSeen)+" year"+plural(t.YearsSeen)+" in your papers.")
		}
	}
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// SimilarTo returns up to limit confirmed questions most similar to the prompt (excluding itself and
// questions from the same paper), highest first.
type SimilarItem struct {
	ID         string  `json:"id"`
	Year       int     `json:"year"`
	Label      string  `json:"label"`
	Prompt     string  `json:"prompt"`
	Similarity float64 `json:"similarity"`
}

func SimilarTo(selfID, paperID, prompt string, pool []AQ, limit int) []SimilarItem {
	base := set(Tokens(prompt))
	out := []SimilarItem{}
	for _, q := range pool {
		if q.ID == selfID || q.PaperID == paperID {
			continue
		}
		if s := jaccard(base, set(Tokens(q.Prompt))); s >= 0.3 {
			out = append(out, SimilarItem{ID: q.ID, Year: q.Year, Label: q.Label, Prompt: q.Prompt, Similarity: float64(int(s*100+0.5)) / 100})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Similarity != out[j].Similarity {
			return out[i].Similarity > out[j].Similarity
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// ---- store ----

type Store interface {
	ListPapers(ctx context.Context, uid, subjectID string) ([]Paper, error)
	DocumentText(ctx context.Context, uid, documentID, subjectID string) (string, error)
	MappingNodes(ctx context.Context, uid, subjectID string) ([]Node, error)
	CreatePaper(ctx context.Context, uid string, in PaperInput, qs []NewQuestion) (string, error)
	GetPaper(ctx context.Context, uid, id string) (Paper, []Question, error)
	DeletePaper(ctx context.Context, uid, id string) error
	Remap(ctx context.Context, uid, paperID string, nodes []Node) (int, error)
	BulkReview(ctx context.Context, uid, paperID, action string) (int, error)
	GetQuestion(ctx context.Context, uid, id string) (Question, error)
	UpdateQuestion(ctx context.Context, uid, id string, e QuestionEdit) error
	DeleteQuestion(ctx context.Context, uid, id string) error
	AnalysisInput(ctx context.Context, uid, subjectID string) (papers, pending int, qs []AQ, nodes []ANode, err error)
	Promote(ctx context.Context, uid, id string, qi practice.QuestionInput) (string, error)
}
