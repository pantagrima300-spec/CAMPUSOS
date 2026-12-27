package learning

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
)

type MasteryFunc func(ctx context.Context, uid string, now time.Time) ([]Mastery, error)
type MistakesFunc func(ctx context.Context, uid string, now time.Time) (Mistakes, error)

type Handler struct {
	store    Store
	sharing  SharingStore
	mastery  MasteryFunc
	mistakes MistakesFunc
	goals    GoalStore
	audit    audit.Func
	now      func() time.Time
}

func NewHandler(s Store, sh SharingStore, m MasteryFunc, x MistakesFunc) *Handler {
	return &Handler{store: s, sharing: sh, mastery: m, mistakes: x, now: time.Now, audit: audit.Noop}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/profile", h.profile)
	r.Get("/revision-suggestions", h.revision)
	h.mountSharing(r)
	h.mountGoals(r)
	return r
}

func (h *Handler) revision(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	now := h.now()
	m, err := h.mastery(r.Context(), uid, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	links, planned, err := h.store.RevisionContext(r.Context(), uid, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, BuildRevision(RevisionInputs{Mastery: m, Links: links, Planned: planned}))
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	now := h.now()
	in, err := h.store.Load(r.Context(), uid, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.Mastery, err = h.mastery(r.Context(), uid, now); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.Mistakes, err = h.mistakes(r.Context(), uid, now); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Build(in))
}
