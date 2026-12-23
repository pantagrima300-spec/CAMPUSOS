package insights

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// Options configure the optional AI explanation. With no Generator the analytics, recommendations and paths
// still work in full; only /explain is unavailable.
type Options struct {
	Generator  assistant.Generator
	Consent    func(ctx context.Context, uid string) (bool, error) // the assistant's consent to send data to the AI provider
	DailyLimit int
	Now        func() time.Time
}

type Handler struct {
	store Store
	opt   Options
	mu    sync.Mutex // serialises check-then-record of the AI quota per process
}

func NewHandler(s Store, o Options) *Handler {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.DailyLimit <= 0 {
		o.DailyLimit = 10
	}
	return &Handler{store: s, opt: o}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/overview", h.user(h.overview))
	r.Get("/path", h.user(h.path))
	r.Get("/status", h.user(h.status))
	r.Post("/explain", h.user(h.explain))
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

func (h *Handler) report(ctx context.Context, uid string) (Report, Snapshot, error) {
	now := h.opt.Now().UTC()
	snap, err := h.store.Snapshot(ctx, uid, now)
	if err != nil {
		return Report{}, snap, err
	}
	return Analyse(snap, now), snap, nil
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request, uid string) {
	rep, _, err := h.report(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func (h *Handler) path(w http.ResponseWriter, r *http.Request, uid string) {
	id := r.URL.Query().Get("subject_id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose a subject"}))
		return
	}
	rep, snap, err := h.report(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := BuildPath(rep, snap, id)
	if !ok {
		httpx.WriteError(w, httpx.NotFound("not found")) // also the answer for another student's subject
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

type Status struct {
	AI             bool   `json:"ai"`
	Consent        bool   `json:"consent"`
	DailyLimit     int    `json:"daily_limit"`
	DailyRemaining int    `json:"daily_remaining"`
	Model          string `json:"model"`
}

func (h *Handler) consent(ctx context.Context, uid string) (bool, error) {
	if h.opt.Consent == nil {
		return false, nil
	}
	return h.opt.Consent(ctx, uid)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request, uid string) {
	ok, err := h.consent(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	used, err := h.store.CountAIUses(r.Context(), uid, h.opt.Now().Add(-24*time.Hour))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	s := Status{AI: h.opt.Generator != nil, Consent: ok, DailyLimit: h.opt.DailyLimit, DailyRemaining: max(0, h.opt.DailyLimit-used)}
	if h.opt.Generator != nil {
		s.Model = h.opt.Generator.Name()
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

// Explanation is plain text written by a model from the numbers in the report. It is labelled as such.
type Explanation struct {
	Text        string    `json:"text"`
	Model       string    `json:"model"`
	GeneratedAt time.Time `json:"generated_at"`
	Notice      string    `json:"notice"`
}

const explainSystem = `You help a university student read their own study analytics. You are given JSON facts computed from the student's own practice. Rules:
- Use ONLY the numbers and names in the JSON. Never invent figures, subjects, dates or scores.
- Never predict exam marks or grades. Say plainly when data is thin ("not_enough_data").
- Write at most 150 words in a calm, practical tone: what looks strong, what needs attention first and why, and one concrete next step from the recommendations.
- Do not give medical, mental-health or personal advice.`

// factsFor reduces the report to what the model needs: names, counts and levels. It contains no question text,
// answers, notes, source code or contact details.
func factsFor(rep Report) ([]byte, error) {
	type skill struct {
		Name     string   `json:"name"`
		Level    string   `json:"level"`
		Attempts int      `json:"attempts"`
		Accuracy *float64 `json:"accuracy"`
		Trend    string   `json:"trend"`
	}
	type subject struct {
		Name       string   `json:"name"`
		Level      string   `json:"level"`
		Attempts   int      `json:"attempts"`
		Accuracy   *float64 `json:"accuracy"`
		NextExamIn *int     `json:"next_exam_in_days"`
		Skills     []skill  `json:"skills"`
	}
	f := struct {
		Totals          Totals       `json:"totals"`
		Subjects        []subject    `json:"subjects"`
		Coding          CodingReport `json:"coding"`
		Study           StudyReport  `json:"study_last_14_days"`
		Recommendations []string     `json:"recommendations"`
	}{Totals: rep.Totals, Coding: rep.Coding, Study: rep.Study}
	for _, s := range rep.Subjects {
		x := subject{Name: s.Name, Level: s.Level, Attempts: s.Attempts, Accuracy: s.Accuracy}
		if s.NextExam != nil {
			d := s.NextExam.DaysLeft
			x.NextExamIn = &d
		}
		for i, k := range s.Skills {
			if i == 6 {
				break
			}
			x.Skills = append(x.Skills, skill{Name: k.Name, Level: k.Level, Attempts: k.Attempts, Accuracy: k.Accuracy, Trend: k.Trend})
		}
		f.Subjects = append(f.Subjects, x)
	}
	for _, r := range rep.Recommendations {
		if r.Kind == "coding_stuck" { // its text holds the student's own problem title: send only the fact
			f.Recommendations = append(f.Recommendations, "A coding problem has several failed submissions and none accepted.")
			continue
		}
		f.Recommendations = append(f.Recommendations, r.Title+": "+r.Reason)
	}
	return json.Marshal(f)
}

func (h *Handler) explain(w http.ResponseWriter, r *http.Request, uid string) {
	if h.opt.Generator == nil {
		httpx.WriteError(w, &httpx.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable", Message: "no AI provider is configured on this server; the analytics above work without it"})
		return
	}
	ok, err := h.consent(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, &httpx.Error{Status: http.StatusForbidden, Code: "consent_required", Message: "agree to send your analytics summary to the AI provider (in the AI Study Assistant) before using this"})
		return
	}
	rep, _, err := h.report(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if rep.Totals.Attempts == 0 {
		httpx.WriteError(w, httpx.Conflict("no_data", "answer some practice questions first: there is nothing to explain yet"))
		return
	}
	facts, err := factsFor(rep)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	h.mu.Lock()
	used, err := h.store.CountAIUses(r.Context(), uid, h.opt.Now().Add(-24*time.Hour))
	if err == nil && used >= h.opt.DailyLimit {
		h.mu.Unlock()
		httpx.WriteError(w, &httpx.Error{Status: http.StatusTooManyRequests, Code: "daily_limit", Message: "you have used today's AI explanations; the analytics above are still available"})
		return
	}
	if err == nil {
		err = h.store.RecordAIUse(r.Context(), uid) // counted before the call so a slow provider cannot be hammered
	}
	h.mu.Unlock()
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	res, err := h.opt.Generator.Generate(r.Context(), assistant.GenRequest{System: explainSystem, MaxTokens: 400,
		Messages: []assistant.Msg{{Role: "user", Content: "Facts:\n" + string(facts)}}})
	switch {
	case errors.Is(err, assistant.ErrProviderBusy):
		httpx.WriteError(w, &httpx.Error{Status: http.StatusServiceUnavailable, Code: "ai_busy", Message: "the AI provider is busy; try again in a moment"})
		return
	case err != nil:
		httpx.WriteError(w, &httpx.Error{Status: http.StatusBadGateway, Code: "ai_failed", Message: "the AI provider could not answer; try again later"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Explanation{Text: strings.TrimSpace(res.Text), Model: res.Model, GeneratedAt: h.opt.Now().UTC(),
		Notice: "Written by an AI model from the numbers above. It can be wrong: check it against the figures."})
}
