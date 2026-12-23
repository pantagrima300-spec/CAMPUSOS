package diagnosis

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

const (
	windowDays      = 90
	maxPatternRows  = 300
	MinPatternCount = 3 // fewer observations than this are never reported as a pattern
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/recent", h.user(h.recent))
	r.Get("/patterns", h.user(h.patterns))
	r.Get("/followup", h.user(h.followup))
	r.Get("/attempts/{id}", h.user(h.attempt))
	r.Put("/attempts/{id}/feedback", h.user(h.feedback))
	r.Get("/coding/recent", h.user(h.codeRecent))
	r.Get("/coding/patterns", h.user(h.codePatterns))
	r.Get("/coding/{id}", h.user(h.codeOne))
	r.Put("/coding/{id}/feedback", h.user(h.codeFeedback))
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
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return
	}
	httpx.WriteError(w, err)
}

func attemptID(w http.ResponseWriter, r *http.Request) (string, bool) {
	v := chi.URLParam(r, "id")
	if !catalog.IsUUID(v) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return v, true
}

func diagnoseAll(items []Item) {
	for i := range items {
		items[i].Diagnosis = Diagnose(items[i].Facts)
	}
}

func (h *Handler) recent(w http.ResponseWriter, r *http.Request, uid string) {
	limit := 20
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v >= 1 && v <= 50 {
		limit = v
	}
	items, err := h.store.Load(r.Context(), uid, "", time.Now().AddDate(0, 0, -windowDays), limit)
	if err != nil {
		fail(w, err)
		return
	}
	diagnoseAll(items)
	if items == nil {
		items = []Item{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "engine_version": EngineVersion, "limits": limits})
}

func (h *Handler) attempt(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := attemptID(w, r)
	if !ok {
		return
	}
	items, err := h.store.Load(r.Context(), uid, id, time.Time{}, 1)
	if err != nil {
		fail(w, err)
		return
	}
	it := items[0]
	it.Diagnosis = Diagnose(it.Facts)
	out := map[string]any{"attempt": it, "notes": []Note{}, "practice": []Practice{}}
	if it.Diagnosis != nil {
		nodeIDs := []string{}
		noteTopics := append([]Topic{}, it.Topics...)
		if len(it.Facts.WeakPrereqs) > 0 {
			for _, p := range it.Facts.WeakPrereqs {
				nodeIDs = append(nodeIDs, p.ID)
				noteTopics = append(noteTopics, Topic{ID: p.ID, Title: p.Title})
			}
		} else {
			for _, t := range it.Topics {
				nodeIDs = append(nodeIDs, t.ID)
			}
		}
		notes, err := h.store.Notes(r.Context(), uid, noteTopics)
		if err != nil {
			fail(w, err)
			return
		}
		prac, err := h.store.Practice(r.Context(), uid, it, nodeIDs)
		if err != nil {
			fail(w, err)
			return
		}
		out["notes"], out["practice"] = notes, prac
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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

type PatternReport struct {
	WindowDays   int             `json:"window_days"`
	WrongAnswers int             `json:"wrong_answers"`
	Categories   []CategoryCount `json:"categories"`
	Repeated     []Repeated      `json:"repeated_questions"`
	Note         string          `json:"note"`
	MinCount     int             `json:"min_observations"`
}

// BuildPatterns counts primary categories over the diagnosed wrong answers. A category is only listed when
// it has at least MinPatternCount observations, and "unclear" is always listed so that the share of answers
// we could not explain is visible. Repeated questions are those missed MinPatternCount times or more.
func BuildPatterns(items []Item) PatternReport {
	rep := PatternReport{WindowDays: windowDays, WrongAnswers: len(items), Categories: []CategoryCount{}, Repeated: []Repeated{}, MinCount: MinPatternCount}
	counts := map[string]int{}
	misses := map[string]*Repeated{}
	for _, it := range items {
		d := Diagnose(it.Facts)
		if d != nil {
			counts[d.Primary]++
		}
		m := misses[it.QuestionID]
		if m == nil {
			m = &Repeated{QuestionID: it.QuestionID, Prompt: it.Prompt, Subject: it.Subject}
			misses[it.QuestionID] = m
		}
		m.Misses++
	}
	for _, c := range Categories {
		if counts[c] >= MinPatternCount || c == CatUnclear && counts[c] > 0 {
			rep.Categories = append(rep.Categories, CategoryCount{c, counts[c]})
		}
	}
	sort.SliceStable(rep.Categories, func(i, j int) bool { return rep.Categories[i].Count > rep.Categories[j].Count })
	for _, m := range misses {
		if m.Misses >= MinPatternCount {
			rep.Repeated = append(rep.Repeated, *m)
		}
	}
	sort.Slice(rep.Repeated, func(i, j int) bool {
		if rep.Repeated[i].Misses != rep.Repeated[j].Misses {
			return rep.Repeated[i].Misses > rep.Repeated[j].Misses
		}
		return rep.Repeated[i].QuestionID < rep.Repeated[j].QuestionID
	})
	switch {
	case rep.WrongAnswers < MinPatternCount:
		rep.Note = "Not enough wrong answers yet to say anything about patterns (at least 3 are needed)."
	case len(rep.Categories) == 0 || (len(rep.Categories) == 1 && rep.Categories[0].Category == CatUnclear):
		rep.Note = "No cause appears often enough to call it a pattern. Categories with fewer than 3 observations are not shown."
	default:
		rep.Note = "Counts of the most likely cause per wrong answer. These are hypotheses, and several causes can be present at once."
	}
	return rep
}

func (h *Handler) patterns(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.Load(r.Context(), uid, "", time.Now().AddDate(0, 0, -windowDays), maxPatternRows)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, BuildPatterns(items))
}

func (h *Handler) feedback(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := attemptID(w, r)
	if !ok {
		return
	}
	var in struct {
		Verdict           string  `json:"verdict"`
		CorrectedCategory *string `json:"corrected_category"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := map[string]string{}
	if in.Verdict != "agree" && in.Verdict != "disagree" && in.Verdict != "unsure" {
		f["verdict"] = "must be agree, disagree or unsure"
	}
	if in.CorrectedCategory != nil {
		if in.Verdict != "disagree" {
			f["corrected_category"] = "only allowed when you disagree"
		} else if !validCat(*in.CorrectedCategory) {
			f["corrected_category"] = "unknown category"
		}
	}
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	items, err := h.store.Load(r.Context(), uid, id, time.Time{}, 1)
	if err != nil {
		fail(w, err)
		return
	}
	d := Diagnose(items[0].Facts)
	if d == nil {
		httpx.WriteError(w, httpx.Conflict("not_diagnosed", "a correct answer has no diagnosis to comment on"))
		return
	}
	fb := Feedback{Verdict: in.Verdict, CorrectedCategory: in.CorrectedCategory, ShownCategory: d.Primary}
	if err := h.store.SaveFeedback(r.Context(), uid, id, fb, d.Label, EngineVersion); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, fb)
}

func validCat(c string) bool {
	for _, x := range Categories {
		if x == c {
			return true
		}
	}
	return false
}
