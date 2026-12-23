// Package practice is the PracticeLab foundation: a student's own question bank, practice
// sessions and graded attempts. The platform ships no questions and never presents anything here
// as official; PYQ labels are whatever the student typed.
package practice

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrBadReference   = errors.New("subject or topic does not belong to this student")
	ErrNoMatch        = errors.New("no questions match")
	ErrAlreadyAnswer  = errors.New("already answered")
	ErrSessionClosed  = errors.New("session is completed")
	ErrBankFull       = errors.New("question bank is full")
	kinds             = map[string]bool{"mcq": true, "numerical": true, "short": true, "long": true, "conceptual": true, "interview": true}
	ErrCollectionFull = errors.New("too many collections")
	ErrNameTaken      = errors.New("a collection with that name already exists")
	MaxCollections    = 50
	maxHints          = 3
	maxHintRunes      = 500
	sourceKinds       = map[string]bool{"own": true, "pyq": true, "textbook": true, "other": true}
	MaxQuestions      = 2000
	MaxSessionCount   = 50
	maxOptions        = 6
	maxTags           = 8
	maxTagRunes       = 32
	maxSecondsPerItem = 7200
)

// SelfGraded reports whether the student, not the server, judges the answer. The model answer is
// shown and they say whether they got it right: an honour-system judgement, not a grade.
func SelfGraded(kind string) bool {
	return kind == "short" || kind == "long" || kind == "conceptual" || kind == "interview"
}

// ---- types ----

type Option struct {
	ID        string `json:"id"`
	Body      string `json:"body"`
	IsCorrect bool   `json:"is_correct"`
}

type OptionInput struct {
	Body      string `json:"body"`
	IsCorrect bool   `json:"is_correct"`
}

type Question struct {
	ID               string    `json:"id"`
	SubjectID        string    `json:"subject_id"`
	SubjectName      string    `json:"subject_name"`
	SubjectColour    string    `json:"subject_colour"`
	TopicID          *string   `json:"topic_id"`
	Unit             *string   `json:"unit"`
	Kind             string    `json:"kind"`
	Prompt           string    `json:"prompt"`
	Difficulty       int       `json:"difficulty"`
	SourceKind       string    `json:"source_kind"`
	SourceYear       *int      `json:"source_year"`
	SourceLabel      *string   `json:"source_label"`
	Explanation      *string   `json:"explanation"`
	ModelAnswer      *string   `json:"model_answer"`
	NumericAnswer    *float64  `json:"numeric_answer"`
	NumericTolerance *float64  `json:"numeric_tolerance"`
	Tags             []string  `json:"tags"`
	Marks            *int      `json:"marks"`
	EstimatedMinutes *int      `json:"estimated_minutes"`
	Hints            []string  `json:"hints"`
	Options          []Option  `json:"options"`
	Bookmarked       bool      `json:"bookmarked"`
	Attempts         int       `json:"attempts"`
	Correct          int       `json:"correct"`
	LastCorrect      *bool     `json:"last_correct"`
	CreatedAt        time.Time `json:"created_at"`
}

type QuestionInput struct {
	SubjectID        string        `json:"subject_id"`
	TopicID          *string       `json:"topic_id"`
	Unit             string        `json:"unit"`
	Kind             string        `json:"kind"`
	Prompt           string        `json:"prompt"`
	Difficulty       int           `json:"difficulty"`
	SourceKind       string        `json:"source_kind"`
	SourceYear       *int          `json:"source_year"`
	SourceLabel      string        `json:"source_label"`
	Explanation      string        `json:"explanation"`
	ModelAnswer      string        `json:"model_answer"`
	NumericAnswer    *float64      `json:"numeric_answer"`
	NumericTolerance *float64      `json:"numeric_tolerance"`
	Tags             []string      `json:"tags"`
	Marks            *int          `json:"marks"`
	EstimatedMinutes *int          `json:"estimated_minutes"`
	Hints            []string      `json:"hints"`
	Options          []OptionInput `json:"options"`
}

// QuestionFilter narrows the bank (list) or the pool a session draws from.
type QuestionFilter struct {
	SubjectID  string
	TopicID    string // planner topic the question is linked to
	Unit       string
	Kind       string
	Difficulty int
	SourceKind string
	SourceYear int
	Tag        string
	Bookmarked bool
	Query      string
	Collection string // a personal collection id
	// NeedsRevision keeps only questions whose most recent attempt was wrong.
	NeedsRevision bool
}

type SessionInput struct {
	SubjectID  string `json:"subject_id"`
	TopicID    string `json:"topic_id"`
	Unit       string `json:"unit"`
	Kind       string `json:"kind"`
	Difficulty int    `json:"difficulty"`
	SourceKind string `json:"source_kind"`
	SourceYear int    `json:"source_year"`
	Tag        string `json:"tag"`
	Bookmarked bool   `json:"bookmarked"`
	Collection string `json:"collection_id"`
	// NeedsRevision draws only from questions you last got wrong.
	NeedsRevision bool `json:"needs_revision"`
	// TimeLimitMinutes makes a timed session (0 = untimed). The server clock decides the deadline.
	TimeLimitMinutes int    `json:"time_limit_minutes"`
	Count            int    `json:"count"`
	Order            string `json:"order"` // "random" (default) or "needs_work"
}

type AnswerInput struct {
	QuestionID       string   `json:"question_id"`
	SelectedOptionID *string  `json:"selected_option_id"`
	NumericResponse  *float64 `json:"numeric_response"`
	SelfCorrect      *bool    `json:"self_correct"`
	Seconds          *int     `json:"seconds"`
	// Confidence is the student's own rating before seeing the result: 1 guessing, 2 fairly sure, 3 very sure.
	Confidence *int `json:"confidence"`
}

// Attempt is a graded answer as stored.
type Attempt struct {
	SelectedOptionID *string  `json:"selected_option_id"`
	NumericResponse  *float64 `json:"numeric_response"`
	SelfCorrect      *bool    `json:"self_correct"`
	IsCorrect        bool     `json:"is_correct"`
	Seconds          *int     `json:"seconds"`
	Confidence       *int     `json:"confidence"`
}

// Result is what a student sees after answering: their attempt plus the answer and explanation.
type Result struct {
	Attempt
	CorrectOptionID  *string  `json:"correct_option_id"`
	NumericAnswer    *float64 `json:"numeric_answer"`
	NumericTolerance *float64 `json:"numeric_tolerance"`
	ModelAnswer      *string  `json:"model_answer"`
	Explanation      *string  `json:"explanation"`
}

type PublicOption struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// SessionQuestion hides every answer field until the question has been answered.
type SessionQuestion struct {
	ID               string         `json:"id"`
	Position         int            `json:"position"`
	Kind             string         `json:"kind"`
	Prompt           string         `json:"prompt"`
	Difficulty       int            `json:"difficulty"`
	SubjectName      string         `json:"subject_name"`
	SubjectColour    string         `json:"subject_colour"`
	Unit             *string        `json:"unit"`
	SourceKind       string         `json:"source_kind"`
	SourceYear       *int           `json:"source_year"`
	SourceLabel      *string        `json:"source_label"`
	Tags             []string       `json:"tags"`
	Marks            *int           `json:"marks"`
	EstimatedMinutes *int           `json:"estimated_minutes"`
	HintCount        int            `json:"hint_count"` // the hints themselves are fetched one at a time
	Options          []PublicOption `json:"options"`
	Bookmarked       bool           `json:"bookmarked"`
	Result           *Result        `json:"result"` // null until answered
}

type Summary struct {
	Total    int `json:"total"`
	Answered int `json:"answered"`
	Correct  int `json:"correct"`
	Seconds  int `json:"seconds"` // sum of the client-reported times
}

type SessionView struct {
	ID          string            `json:"id"`
	Status      string            `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	CompletedAt *time.Time        `json:"completed_at"`
	Filters     SessionInput      `json:"filters"`
	Questions   []SessionQuestion `json:"questions"`
	Summary     Summary           `json:"summary"`
	// Timed sessions: the limit, the server-decided deadline and the server clock now, so a client can
	// show a countdown without trusting its own clock.
	TimeLimitSeconds *int       `json:"time_limit_seconds"`
	Deadline         *time.Time `json:"deadline"`
	ServerTime       time.Time  `json:"server_time"`
	Expired          bool       `json:"expired"`
}

type SessionListItem struct {
	ID               string       `json:"id"`
	Status           string       `json:"status"`
	CreatedAt        time.Time    `json:"created_at"`
	CompletedAt      *time.Time   `json:"completed_at"`
	Filters          SessionInput `json:"filters"`
	Summary          Summary      `json:"summary"`
	TimeLimitSeconds *int         `json:"time_limit_seconds"`
}

// SessionItem is the store's full view of one session question: the question with its answers,
// plus the attempt if there is one. Handlers decide what the client may see.
type SessionItem struct {
	Position int
	Question Question
	Attempt  *Attempt
}

type SessionData struct {
	ID          string
	Status      string
	CreatedAt   time.Time
	CompletedAt *time.Time
	Filters     SessionInput
	Items       []SessionItem
	// TimeLimitSeconds is set for a timed session; the deadline counts from CreatedAt.
	TimeLimitSeconds *int
}

// TimeGrace is extra time after the deadline for an answer sent just before it to arrive.
const TimeGrace = 5 * time.Second

// Deadline is when a timed session stops accepting answers (without the grace), or nil if untimed.
func (d SessionData) Deadline() *time.Time {
	if d.TimeLimitSeconds == nil {
		return nil
	}
	t := d.CreatedAt.Add(time.Duration(*d.TimeLimitSeconds) * time.Second)
	return &t
}

// Expired reports whether a timed session has run out of time at now.
func (d SessionData) Expired(now time.Time) bool {
	dl := d.Deadline()
	return dl != nil && now.After(dl.Add(TimeGrace))
}

type Facets struct {
	Total    int            `json:"total"`
	Subjects []SubjectFacet `json:"subjects"`
	Years    []int          `json:"years"`
	Tags     []TagFacet     `json:"tags"`
	// NeedsRevision counts questions whose most recent attempt was wrong.
	NeedsRevision int `json:"needs_revision"`
}
type SubjectFacet struct {
	SubjectID string      `json:"subject_id"`
	Name      string      `json:"name"`
	Colour    string      `json:"colour"`
	Total     int         `json:"total"`
	Units     []UnitFacet `json:"units"`
}
type UnitFacet struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}
type TagFacet struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Store is implemented by PGStore. Every method is scoped to one student.
type Store interface {
	ListQuestions(ctx context.Context, uid string, f QuestionFilter, limit, offset int) ([]Question, int, error)
	GetQuestion(ctx context.Context, uid, id string) (Question, error)
	CreateQuestion(ctx context.Context, uid string, in QuestionInput) (string, error)
	UpdateQuestion(ctx context.Context, uid, id string, in QuestionInput) error
	DeleteQuestion(ctx context.Context, uid, id string) error
	SetBookmark(ctx context.Context, uid, id string, on bool) error
	Facets(ctx context.Context, uid string) (Facets, error)
	Progress(ctx context.Context, uid, subjectID string, now time.Time) (Progress, error)

	ListCollections(ctx context.Context, uid string) ([]Collection, error)
	CreateCollection(ctx context.Context, uid string, in CollectionInput) (string, error)
	UpdateCollection(ctx context.Context, uid, id string, in CollectionInput) error
	DeleteCollection(ctx context.Context, uid, id string) error
	SetCollectionMember(ctx context.Context, uid, collectionID, questionID string, on bool) error
	QuestionCollections(ctx context.Context, uid, questionID string) ([]string, error)

	CreateSession(ctx context.Context, uid string, in SessionInput) (string, error)
	// CreateSessionFromQuestions starts a session on exactly these questions, in this order. Questions that
	// are not the caller's are ignored; ErrNoMatch if none remain.
	CreateSessionFromQuestions(ctx context.Context, uid string, ids []string, label string) (string, error)
	GetSession(ctx context.Context, uid, id string) (SessionData, error)
	ListSessions(ctx context.Context, uid string, limit int) ([]SessionListItem, error)
	RecordAttempt(ctx context.Context, uid, sessionID, questionID string, a Attempt) error
	CompleteSession(ctx context.Context, uid, id string) error
	DeleteSession(ctx context.Context, uid, id string) error
}

// ---- validation ----

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func ptrIfSet(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// NormaliseTags lowercases, trims, drops empties and duplicates and keeps order.
func NormaliseTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(collapse(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func (in *QuestionInput) Normalise() {
	in.Unit = collapse(in.Unit)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.SourceLabel = collapse(in.SourceLabel)
	in.Explanation = strings.TrimSpace(in.Explanation)
	in.ModelAnswer = strings.TrimSpace(in.ModelAnswer)
	in.Tags = NormaliseTags(in.Tags)
	in.Hints = normaliseHints(in.Hints)
	if in.Difficulty == 0 {
		in.Difficulty = 2
	}
	if in.SourceKind == "" {
		in.SourceKind = "own"
	}
	if in.Kind == "numerical" && in.NumericTolerance == nil {
		zero := 0.0
		in.NumericTolerance = &zero
	}
	for i := range in.Options {
		in.Options[i].Body = collapse(in.Options[i].Body)
	}
	if in.TopicID != nil && *in.TopicID == "" {
		in.TopicID = nil
	}
}

func (in QuestionInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if in.TopicID != nil && !catalog.IsUUID(*in.TopicID) {
		f["topic_id"] = "choose one of your topics"
	}
	if utf8.RuneCountInString(in.Unit) > 120 {
		f["unit"] = "at most 120 characters"
	}
	if !kinds[in.Kind] {
		f["kind"] = "must be mcq, numerical, short, long, conceptual or interview"
	}
	if in.Marks != nil && (*in.Marks < 1 || *in.Marks > 100) {
		f["marks"] = "must be between 1 and 100"
	}
	if in.EstimatedMinutes != nil && (*in.EstimatedMinutes < 1 || *in.EstimatedMinutes > 240) {
		f["estimated_minutes"] = "must be between 1 and 240"
	}
	if len(in.Hints) > maxHints {
		f["hints"] = "at most 3 hints"
	}
	for _, h := range in.Hints {
		if utf8.RuneCountInString(h) > maxHintRunes {
			f["hints"] = "each hint can be up to 500 characters"
		}
	}
	if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > 4000 {
		f["prompt"] = "enter the question, up to 4000 characters"
	}
	if in.Difficulty < 1 || in.Difficulty > 3 {
		f["difficulty"] = "must be 1 (easy), 2 (medium) or 3 (hard)"
	}
	if !sourceKinds[in.SourceKind] {
		f["source_kind"] = "must be own, pyq, textbook or other"
	}
	switch {
	case in.SourceKind == "pyq" && (in.SourceYear == nil || *in.SourceYear < 1990 || *in.SourceYear > 2100):
		f["source_year"] = "enter the exam year (1990-2100) for a previous-year question"
	case in.SourceKind != "pyq" && in.SourceYear != nil:
		f["source_year"] = "only previous-year questions have an exam year"
	}
	if utf8.RuneCountInString(in.SourceLabel) > 120 {
		f["source_label"] = "at most 120 characters"
	}
	if utf8.RuneCountInString(in.Explanation) > 4000 {
		f["explanation"] = "at most 4000 characters"
	}
	if len(in.Tags) > maxTags {
		f["tags"] = "at most 8 tags"
	}
	for _, t := range in.Tags {
		if utf8.RuneCountInString(t) > maxTagRunes {
			f["tags"] = "each tag can be up to 32 characters"
		}
	}
	switch {
	case in.Kind == "mcq":
		validateOptions(in.Options, f)
		if in.ModelAnswer != "" || in.NumericAnswer != nil || in.NumericTolerance != nil {
			f["kind"] = "multiple choice questions use options only"
		}
	case in.Kind == "numerical":
		if in.NumericAnswer == nil || !finite(*in.NumericAnswer) {
			f["numeric_answer"] = "enter the correct number"
		}
		if in.NumericTolerance != nil && (!finite(*in.NumericTolerance) || *in.NumericTolerance < 0) {
			f["numeric_tolerance"] = "must be zero or more"
		}
		if len(in.Options) > 0 || in.ModelAnswer != "" {
			f["kind"] = "numerical questions use a number only"
		}
	case SelfGraded(in.Kind):
		if in.ModelAnswer == "" || utf8.RuneCountInString(in.ModelAnswer) > 4000 {
			f["model_answer"] = "enter the model answer, up to 4000 characters"
		}
		if len(in.Options) > 0 || in.NumericAnswer != nil || in.NumericTolerance != nil {
			f["kind"] = "written-answer questions use a model answer only"
		}
	}
	return f
}

func validateOptions(opts []OptionInput, f map[string]string) {
	if len(opts) < 2 || len(opts) > maxOptions {
		f["options"] = "give between 2 and 6 options"
		return
	}
	correct := 0
	seen := map[string]bool{}
	for _, o := range opts {
		if o.Body == "" || utf8.RuneCountInString(o.Body) > 500 {
			f["options"] = "each option needs text up to 500 characters"
			return
		}
		k := strings.ToLower(o.Body)
		if seen[k] {
			f["options"] = "options must be different from each other"
			return
		}
		seen[k] = true
		if o.IsCorrect {
			correct++
		}
	}
	if correct != 1 {
		f["options"] = "mark exactly one option as correct"
	}
}

func (in *SessionInput) Normalise() {
	in.Unit = collapse(in.Unit)
	in.Tag = strings.ToLower(collapse(in.Tag))
	if in.Count == 0 {
		in.Count = 10
	}
	if in.Order == "" {
		in.Order = "random"
	}
}

// TimeLimitSeconds converts the requested minutes; nil means untimed.
func (in SessionInput) timeLimitSeconds() *int {
	if in.TimeLimitMinutes <= 0 {
		return nil
	}
	s := in.TimeLimitMinutes * 60
	return &s
}

func (in SessionInput) Validate() map[string]string {
	f := map[string]string{}
	if in.SubjectID != "" && !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose one of your subjects"
	}
	if in.TopicID != "" && !catalog.IsUUID(in.TopicID) {
		f["topic_id"] = "choose one of your topics"
	}
	if in.Kind != "" && !kinds[in.Kind] {
		f["kind"] = "must be mcq, numerical, short, long, conceptual or interview"
	}
	if in.Collection != "" && !catalog.IsUUID(in.Collection) {
		f["collection_id"] = "choose one of your collections"
	}
	if in.Difficulty < 0 || in.Difficulty > 3 {
		f["difficulty"] = "must be 1, 2 or 3"
	}
	if in.SourceKind != "" && !sourceKinds[in.SourceKind] {
		f["source_kind"] = "must be own, pyq, textbook or other"
	}
	if in.Count < 1 || in.Count > MaxSessionCount {
		f["count"] = "must be between 1 and 50"
	}
	if in.TimeLimitMinutes < 0 || in.TimeLimitMinutes > 180 {
		f["time_limit_minutes"] = "must be between 1 and 180 (or 0 for no limit)"
	}
	if in.Order != "random" && in.Order != "needs_work" {
		f["order"] = "must be random or needs_work"
	}
	return f
}

func (in SessionInput) filter() QuestionFilter {
	return QuestionFilter{SubjectID: in.SubjectID, TopicID: in.TopicID, Unit: in.Unit, Kind: in.Kind, Difficulty: in.Difficulty, SourceKind: in.SourceKind, SourceYear: in.SourceYear, Tag: in.Tag, Bookmarked: in.Bookmarked, Collection: in.Collection, NeedsRevision: in.NeedsRevision}
}

// ---- grading ----

// Grade decides whether an answer is right. Multiple choice and numerical answers are graded by the
// server; a short answer is self-assessed by the student (an honour-system judgement, not a grade).
func Grade(q Question, in AnswerInput) (bool, map[string]string) {
	f := map[string]string{}
	if in.Confidence != nil && (*in.Confidence < 1 || *in.Confidence > 3) {
		f["confidence"] = "must be 1 (guessing), 2 (fairly sure) or 3 (very sure)"
		return false, f
	}
	switch q.Kind {
	case "mcq":
		if in.SelectedOptionID == nil || !catalog.IsUUID(*in.SelectedOptionID) {
			f["selected_option_id"] = "choose an option"
			return false, f
		}
		for _, o := range q.Options {
			if o.ID == *in.SelectedOptionID {
				return o.IsCorrect, nil
			}
		}
		f["selected_option_id"] = "choose one of this question's options"
	case "numerical":
		if in.NumericResponse == nil || !finite(*in.NumericResponse) || q.NumericAnswer == nil {
			f["numeric_response"] = "enter a number"
			return false, f
		}
		tol := 0.0
		if q.NumericTolerance != nil {
			tol = *q.NumericTolerance
		}
		return math.Abs(*in.NumericResponse-*q.NumericAnswer) <= tol+1e-12, nil
	case "short", "long", "conceptual", "interview":
		if in.SelfCorrect == nil {
			f["self_correct"] = "say whether you got it right"
			return false, f
		}
		return *in.SelfCorrect, nil
	}
	return false, f
}

func resultFor(q Question, a Attempt) Result {
	r := Result{Attempt: a, Explanation: q.Explanation, ModelAnswer: q.ModelAnswer, NumericAnswer: q.NumericAnswer, NumericTolerance: q.NumericTolerance}
	for _, o := range q.Options {
		if o.IsCorrect {
			id := o.ID
			r.CorrectOptionID = &id
		}
	}
	return r
}

func summarise(items []SessionItem) Summary {
	s := Summary{Total: len(items)}
	for _, it := range items {
		if it.Attempt == nil {
			continue
		}
		s.Answered++
		if it.Attempt.IsCorrect {
			s.Correct++
		}
		if it.Attempt.Seconds != nil {
			s.Seconds += *it.Attempt.Seconds
		}
	}
	return s
}

func toView(d SessionData, now time.Time) SessionView {
	v := SessionView{TimeLimitSeconds: d.TimeLimitSeconds, Deadline: d.Deadline(), ServerTime: now, Expired: d.Expired(now), ID: d.ID, Status: d.Status, CreatedAt: d.CreatedAt, CompletedAt: d.CompletedAt, Filters: d.Filters, Questions: make([]SessionQuestion, 0, len(d.Items)), Summary: summarise(d.Items)}
	for _, it := range d.Items {
		q := it.Question
		sq := SessionQuestion{ID: q.ID, Position: it.Position, Kind: q.Kind, Prompt: q.Prompt, Difficulty: q.Difficulty, SubjectName: q.SubjectName, SubjectColour: q.SubjectColour,
			Unit: q.Unit, SourceKind: q.SourceKind, SourceYear: q.SourceYear, SourceLabel: q.SourceLabel, Tags: q.Tags, Marks: q.Marks, EstimatedMinutes: q.EstimatedMinutes, HintCount: len(q.Hints), Bookmarked: q.Bookmarked, Options: make([]PublicOption, 0, len(q.Options))}
		for _, o := range q.Options {
			sq.Options = append(sq.Options, PublicOption{ID: o.ID, Body: o.Body})
		}
		if it.Attempt != nil {
			r := resultFor(q, *it.Attempt)
			sq.Result = &r
		}
		v.Questions = append(v.Questions, sq)
	}
	return v
}

// ---- HTTP ----

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/facets", h.user(h.facets))
	r.Get("/progress", h.user(h.progress))
	r.Get("/collections", h.user(h.listCollections))
	r.Post("/collections", h.user(h.createCollection))
	r.Put("/collections/{id}", h.user(h.updateCollection))
	r.Delete("/collections/{id}", h.user(h.deleteCollection))
	r.Put("/collections/{id}/questions/{qid}", h.user(h.collectionMember(true)))
	r.Delete("/collections/{id}/questions/{qid}", h.user(h.collectionMember(false)))
	r.Get("/questions/{id}/collections", h.user(h.questionCollections))
	r.Get("/questions", h.user(h.listQuestions))
	r.Post("/questions", h.user(h.createQuestion))
	r.Get("/questions/{id}", h.user(h.getQuestion))
	r.Put("/questions/{id}", h.user(h.updateQuestion))
	r.Delete("/questions/{id}", h.user(h.deleteQuestion))
	r.Put("/questions/{id}/bookmark", h.user(h.bookmark(true)))
	r.Delete("/questions/{id}/bookmark", h.user(h.bookmark(false)))
	r.Get("/sessions", h.user(h.listSessions))
	r.Post("/sessions", h.user(h.createSession))
	r.Get("/sessions/{id}", h.user(h.getSession))
	r.Delete("/sessions/{id}", h.user(h.deleteSession))
	r.Post("/sessions/{id}/answers", h.user(h.answer))
	r.Post("/sessions/{id}/questions/{qid}/reveal", h.user(h.reveal))
	r.Get("/sessions/{id}/questions/{qid}/hints/{n}", h.user(h.hint))
	r.Post("/sessions/{id}/complete", h.user(h.complete))
	return r
}

func normaliseHints(in []string) []string {
	out := make([]string, 0, len(in))
	for _, h := range in {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// ---- collections ----

type Collection struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Questions   int       `json:"questions"`
	CreatedAt   time.Time `json:"created_at"`
}

type CollectionInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (in *CollectionInput) Normalise() {
	in.Name = collapse(in.Name)
	in.Description = strings.TrimSpace(in.Description)
}

func (in CollectionInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		f["name"] = "enter a name up to 80 characters"
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		f["description"] = "at most 500 characters"
	}
	return f
}
