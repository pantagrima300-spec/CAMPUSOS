package adaptive

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
)

// Sessions starts a practice session on a fixed list of questions (implemented by the practice store).
type Sessions interface {
	CreateSessionFromQuestions(ctx context.Context, uid string, ids []string, label string) (string, error)
}

type Handler struct {
	store    Store
	sessions Sessions
	now      func() time.Time
}

func NewHandler(s Store, sessions Sessions) *Handler {
	return &Handler{store: s, sessions: sessions, now: time.Now}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/next", h.user(h.next))
	r.Get("/topics", h.user(h.topics))
	r.Get("/evaluation", h.user(h.evaluation))
	r.Post("/session", h.user(h.session))
	return r
}

func (h *Handler) user(fn func(w http.ResponseWriter, r *http.Request, uid string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := auth.UserID(r.Context())
		if !ok {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		fn(w, r, uid)
	}
}

const defaultLimit, maxLimit = 5, 20

func parse(subject, limit string) (string, int, map[string]string) {
	f := map[string]string{}
	if subject != "" && !catalog.IsUUID(subject) {
		f["subject_id"] = "must be one of your subjects"
	}
	n := defaultLimit
	if limit != "" {
		v, err := strconv.Atoi(limit)
		if err != nil || v < 1 || v > maxLimit {
			f["limit"] = "must be between 1 and 20"
		} else {
			n = v
		}
	}
	return subject, n, f
}

func (h *Handler) rank(w http.ResponseWriter, r *http.Request, uid, subject string, limit int) (Result, bool) {
	snap, err := h.store.Snapshot(r.Context(), uid, subject)
	if err != nil {
		httpx.WriteError(w, err)
		return Result{}, false
	}
	return Rank(snap, h.now(), limit), true
}

func (h *Handler) next(w http.ResponseWriter, r *http.Request, uid string) {
	subject, limit, f := parse(r.URL.Query().Get("subject_id"), r.URL.Query().Get("limit"))
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if res, ok := h.rank(w, r, uid, subject, limit); ok {
		httpx.WriteJSON(w, http.StatusOK, res)
	}
}

type sessionInput struct {
	SubjectID string `json:"subject_id"`
	Limit     int    `json:"limit"`
}

// session starts a practice session from the current recommendations, in recommended order.
func (h *Handler) session(w http.ResponseWriter, r *http.Request, uid string) {
	var in sessionInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	lim := ""
	if in.Limit != 0 {
		lim = strconv.Itoa(in.Limit)
	}
	subject, limit, f := parse(in.SubjectID, lim)
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	res, ok := h.rank(w, r, uid, subject, limit)
	if !ok {
		return
	}
	if len(res.Items) == 0 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "nothing to recommend yet; add questions or answer some first"}))
		return
	}
	ids := make([]string, len(res.Items))
	for i, it := range res.Items {
		ids[i] = it.QuestionID
	}
	sid, err := h.sessions.CreateSessionFromQuestions(r.Context(), uid, ids, "adaptive")
	if err != nil {
		if errors.Is(err, practice.ErrNoMatch) {
			httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "nothing to recommend yet"}))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"session_id": sid, "recommendations": res})
}

// EstimateStatement is shown with every topic estimate.
const EstimateStatement = "Estimated from your own recent answers to the questions you linked to each topic, with older answers counting for less. " +
	"The range shows how uncertain that is. It is not a measure of what you know and says nothing about an exam."

func (h *Handler) topics(w http.ResponseWriter, r *http.Request, uid string) {
	subject, _, f := parse(r.URL.Query().Get("subject_id"), "")
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	snap, err := h.store.Snapshot(r.Context(), uid, subject)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": Estimates(snap, h.now()), "statement": EstimateStatement, "half_life_days": HalfLifeDays, "min_evidence": MinEvidence})
}

func (h *Handler) evaluation(w http.ResponseWriter, r *http.Request, uid string) {
	subject, _, f := parse(r.URL.Query().Get("subject_id"), "")
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	snap, err := h.store.Snapshot(r.Context(), uid, subject)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Evaluate(snap, h.now()))
}
