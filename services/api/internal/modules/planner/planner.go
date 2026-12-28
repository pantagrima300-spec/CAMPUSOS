package planner

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrBadSubject    = errors.New("subject does not belong to this student")
	ErrDuplicate     = errors.New("duplicate")
	ErrFutureSession = errors.New("a session on a later day cannot be marked done")

	topicStatuses   = map[string]bool{"not_started": true, "in_progress": true, "done": true}
	sessionStatuses = map[string]bool{"planned": true, "done": true, "skipped": true}
)

type Topic struct {
	ID               string    `json:"id"`
	SubjectID        string    `json:"subject_id"`
	Title            string    `json:"title"`
	Difficulty       int       `json:"difficulty"`
	EstimatedMinutes int       `json:"estimated_minutes"`
	Status           string    `json:"status"`
	StudiedMinutes   int       `json:"studied_minutes"`
	LastStudiedOn    *string   `json:"last_studied_on"`
	Priority         *Priority `json:"priority"`
}

type TopicInput struct {
	SubjectID        string `json:"subject_id"`
	Title            string `json:"title"`
	Difficulty       int    `json:"difficulty"`
	EstimatedMinutes int    `json:"estimated_minutes"`
}

type TopicUpdate struct {
	Title            string `json:"title"`
	Difficulty       int    `json:"difficulty"`
	EstimatedMinutes int    `json:"estimated_minutes"`
}

type TopicState struct {
	Topic
	SubjectName    string
	SubjectColour  string
	LastStudied    *time.Time
	NextDue        *time.Time
	NextExam       *time.Time
	PlannedInRange int
	PlannedOutside int
}

type Window struct {
	DayOfWeek int    `json:"day_of_week"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

type SettingsDTO struct {
	MaxMinutesPerDay int      `json:"max_minutes_per_day"`
	SessionMinutes   int      `json:"session_minutes"`
	BreakMinutes     int      `json:"break_minutes"`
	Windows          []Window `json:"windows"`
}

type Session struct {
	ID            string `json:"id"`
	TopicID       string `json:"topic_id"`
	TopicTitle    string `json:"topic_title"`
	SubjectID     string `json:"subject_id"`
	SubjectName   string `json:"subject_name"`
	SubjectColour string `json:"subject_colour"`
	OnDate        string `json:"on_date"`
	StartTime     string `json:"start_time"`
	EndTime       string `json:"end_time"`
	Minutes       int    `json:"minutes"`
	Status        string `json:"status"`
}

type UnscheduledTopic struct {
	TopicID          string `json:"topic_id"`
	Title            string `json:"title"`
	SubjectName      string `json:"subject_name"`
	RemainingMinutes int    `json:"remaining_minutes"`
	Reason           string `json:"reason"`
}

type PlanView struct {
	WeekStart         string             `json:"week_start"`
	Sessions          []Session          `json:"sessions"`
	Unscheduled       []UnscheduledTopic `json:"unscheduled"`
	NeedsAvailability bool               `json:"needs_availability"`
	Weights           map[string]float64 `json:"weights"`
}

type ImportResult struct {
	Created int `json:"created"`
	Skipped int `json:"skipped"`
}

type Store interface {
	TopicStates(ctx context.Context, uid, subjectID, rangeStart, rangeEnd string) ([]TopicState, error)
	CreateTopic(ctx context.Context, uid string, in TopicInput) (string, error)
	UpdateTopic(ctx context.Context, uid, id string, in TopicUpdate) error
	SetTopicStatus(ctx context.Context, uid, id, status string) error
	DeleteTopic(ctx context.Context, uid, id string) error
	ImportTopics(ctx context.Context, uid, subjectID string, titles []string) (created int, err error)

	GetSettings(ctx context.Context, uid string) (SettingsDTO, bool, error)
	PutSettings(ctx context.Context, uid string, s SettingsDTO) error
	ClassIntervals(ctx context.Context, uid string) (map[int][]Interval, error)
	SessionsInRange(ctx context.Context, uid, start, end string) ([]Session, error)
	ReplacePlanned(ctx context.Context, uid, start, end string, placed []Placed) error
	SetSessionStatus(ctx context.Context, uid, id, status, today string) (Session, error)
}

func (in *TopicInput) Normalise() {
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	if in.Difficulty == 0 {
		in.Difficulty = 3
	}
	if in.EstimatedMinutes == 0 {
		in.EstimatedMinutes = 60
	}
}

func (in *TopicUpdate) Normalise() {
	in.Title = strings.Join(strings.Fields(in.Title), " ")
}

func validateTopicFields(title string, difficulty, minutes int, f map[string]string) {
	if title == "" || utf8.RuneCountInString(title) > MaxTitleRunes {
		f["title"] = "enter a title up to 200 characters"
	}
	if difficulty < 1 || difficulty > 5 {
		f["difficulty"] = "must be between 1 (easy) and 5 (hard)"
	}
	if minutes < 15 || minutes > 960 {
		f["estimated_minutes"] = "must be between 15 and 960"
	}
}

func (in TopicInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	validateTopicFields(in.Title, in.Difficulty, in.EstimatedMinutes, f)
	return f
}

func (in TopicUpdate) Validate() map[string]string {
	f := map[string]string{}
	validateTopicFields(in.Title, in.Difficulty, in.EstimatedMinutes, f)
	return f
}

func (s SettingsDTO) Validate() map[string]string {
	f := map[string]string{}
	if s.MaxMinutesPerDay < 30 || s.MaxMinutesPerDay > 720 {
		f["max_minutes_per_day"] = "must be between 30 and 720"
	}
	if s.SessionMinutes < 15 || s.SessionMinutes > 180 {
		f["session_minutes"] = "must be between 15 and 180"
	}
	if s.BreakMinutes < 0 || s.BreakMinutes > 60 {
		f["break_minutes"] = "must be between 0 and 60"
	}
	if len(f) == 0 && s.SessionMinutes > s.MaxMinutesPerDay {
		f["session_minutes"] = "cannot be longer than your daily limit"
	}
	if len(s.Windows) > 50 {
		f["windows"] = "at most 50 windows"
		return f
	}
	byDay := map[int][]Interval{}
	for _, w := range s.Windows {
		st, ok1 := ParseHHMM(w.StartTime)
		en, ok2 := ParseHHMM(w.EndTime)
		switch {
		case w.DayOfWeek < 1 || w.DayOfWeek > 7:
			f["windows"] = "each window needs a day from 1 (Monday) to 7 (Sunday)"
		case !ok1 || !ok2:
			f["windows"] = "use HH:MM, 24-hour, for window times"
		case en <= st:
			f["windows"] = "a window must end after it starts"
		default:
			byDay[w.DayOfWeek] = append(byDay[w.DayOfWeek], Interval{st, en})
		}
	}
	if f["windows"] == "" {
		for _, iv := range byDay {
			m := merge(iv)
			total := 0
			for _, x := range iv {
				total += x.Len()
			}
			sum := 0
			for _, x := range m {
				sum += x.Len()
			}
			if sum != total {
				f["windows"] = "windows on the same day must not overlap"
			}
		}
	}
	return f
}

type Handler struct {
	store   Store
	weights Weights
	now     func() time.Time
}

func NewHandler(s Store) *Handler { return &Handler{store: s, weights: DefaultWeights, now: time.Now} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/topics", h.user(h.listTopics))
	r.Post("/topics", h.user(h.createTopic))
	r.Put("/topics/{id}", h.user(h.updateTopic))
	r.Patch("/topics/{id}/status", h.user(h.setTopicStatus))
	r.Delete("/topics/{id}", h.user(h.deleteTopic))
	r.Post("/subjects/{id}/import", h.user(h.importTopics))
	r.Get("/settings", h.user(h.getSettings))
	r.Put("/settings", h.user(h.putSettings))
	r.Get("/plan", h.user(h.getPlan))
	r.Post("/plan/generate", h.user(h.generate))
	r.Patch("/sessions/{id}/status", h.user(h.setSessionStatus))
	return r
}

type userFunc func(w http.ResponseWriter, r *http.Request, uid string)

func (h *Handler) user(fn userFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := auth.UserID(r.Context())
		if !ok {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		fn(w, r, uid)
	}
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrBadSubject):
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects"}))
	case errors.Is(err, ErrFutureSession):
		httpx.WriteError(w, httpx.Validation(map[string]string{"status": "a session on a later day cannot be marked done yet"}))
	case errors.Is(err, ErrDuplicate):
		httpx.WriteError(w, httpx.Conflict("duplicate", "this subject already has a topic with that title"))
	default:
		httpx.WriteError(w, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return id, true
}

func (h *Handler) scoreInput(t TopicState, now time.Time) ScoreInput {
	in := ScoreInput{Difficulty: t.Difficulty, Status: t.Status, LastStudiedOn: t.LastStudied}
	if t.NextDue != nil {
		v := t.NextDue.Sub(now).Hours()
		in.NextDueHours = &v
	}
	if t.NextExam != nil {
		v := t.NextExam.Sub(now).Hours()
		in.NextExamHours = &v
	}
	return in
}

func (h *Handler) toTopic(t TopicState, now time.Time) Topic {
	out := t.Topic
	if t.Status != "done" {
		p := Score(h.scoreInput(t, now), now, h.weights)
		out.Priority = &p
	}
	return out
}

func (h *Handler) listTopics(w http.ResponseWriter, r *http.Request, uid string) {
	sub := r.URL.Query().Get("subject_id")
	if sub != "" && !catalog.IsUUID(sub) {
		httpx.WriteError(w, httpx.BadRequest("subject_id must be an id"))
		return
	}
	states, err := h.store.TopicStates(r.Context(), uid, sub, "1970-01-01", "1970-01-01")
	if err != nil {
		fail(w, err)
		return
	}
	now := h.now().UTC()
	items := make([]Topic, 0, len(states))
	for _, s := range states {
		items = append(items, h.toTopic(s, now))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "weights": h.weightsMap()})
}

func (h *Handler) weightsMap() map[string]float64 {
	return map[string]float64{"deadline": h.weights.D, "exam": h.weights.E, "difficulty": h.weights.C, "incompletion": h.weights.I, "revision": h.weights.R}
}

func (h *Handler) topicByID(w http.ResponseWriter, r *http.Request, uid, id string) {
	states, err := h.store.TopicStates(r.Context(), uid, "", "1970-01-01", "1970-01-01")
	if err != nil {
		fail(w, err)
		return
	}
	for _, s := range states {
		if s.ID == id {
			httpx.WriteJSON(w, http.StatusOK, h.toTopic(s, h.now().UTC()))
			return
		}
	}
	fail(w, ErrNotFound)
}

func (h *Handler) createTopic(w http.ResponseWriter, r *http.Request, uid string) {
	var in TopicInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	id, err := h.store.CreateTopic(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	h.topicByID(w, r, uid, id)
}

func (h *Handler) updateTopic(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in TopicUpdate
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if err := h.store.UpdateTopic(r.Context(), uid, id, in); err != nil {
		fail(w, err)
		return
	}
	h.topicByID(w, r, uid, id)
}

func (h *Handler) setTopicStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !topicStatuses[in.Status] {
		httpx.WriteError(w, httpx.Validation(map[string]string{"status": "must be not_started, in_progress or done"}))
		return
	}
	if err := h.store.SetTopicStatus(r.Context(), uid, id, in.Status); err != nil {
		fail(w, err)
		return
	}
	h.topicByID(w, r, uid, id)
}

func (h *Handler) deleteTopic(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteTopic(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) importTopics(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxImportBytes+1024)
	var in struct {
		Text string `json:"text"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(in.Text) > MaxImportBytes {
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "too long (64 KB maximum)"}))
		return
	}
	titles, skipped := ParseSyllabus(in.Text)
	if len(titles) == 0 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "no topics found; put one topic on each line"}))
		return
	}
	created, err := h.store.ImportTopics(r.Context(), uid, id, titles)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ImportResult{Created: created, Skipped: skipped + (len(titles) - created)})
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request, uid string) {
	s, _, err := h.store.GetSettings(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

func (h *Handler) putSettings(w http.ResponseWriter, r *http.Request, uid string) {
	var in SettingsDTO
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.Windows == nil {
		in.Windows = []Window{}
	}
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if err := h.store.PutSettings(r.Context(), uid, in); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, in)
}

func (h *Handler) setSessionStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status   string `json:"status"`
		NowLocal string `json:"now_local"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !sessionStatuses[in.Status] {
		httpx.WriteError(w, httpx.Validation(map[string]string{"status": "must be planned, done or skipped"}))
		return
	}
	today := h.now().UTC().AddDate(0, 0, 1).Format(fmtDate)
	if in.NowLocal != "" {
		nl, err := time.Parse("2006-01-02T15:04", in.NowLocal)
		if err != nil {
			httpx.WriteError(w, httpx.Validation(map[string]string{"now_local": "use the format YYYY-MM-DDTHH:MM"}))
			return
		}
		today = nl.Format(fmtDate)
	}
	s, err := h.store.SetSessionStatus(r.Context(), uid, id, in.Status, today)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}
