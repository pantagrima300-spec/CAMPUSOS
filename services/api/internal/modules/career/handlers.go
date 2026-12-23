package career

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

type Handler struct {
	store Store
	now   func() time.Time
}

func NewHandler(s Store) *Handler { return &Handler{store: s, now: time.Now} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/overview", h.user(h.overview))

	r.Get("/dsa", h.user(h.listDSA))
	r.Post("/dsa", h.user(h.createDSA))
	r.Put("/dsa/{id}", h.user(h.updateDSA))
	r.Delete("/dsa/{id}", h.user(h.deleteDSA))

	r.Get("/projects", h.user(h.listProjects))
	r.Post("/projects", h.user(h.createProject))
	r.Put("/projects/{id}", h.user(h.updateProject))
	r.Delete("/projects/{id}", h.user(h.deleteProject))

	r.Get("/opportunities", h.user(h.listOpps))
	r.Post("/opportunities", h.user(h.createOpp))
	r.Get("/opportunities/{id}", h.user(h.getOpp))
	r.Put("/opportunities/{id}", h.user(h.updateOpp))
	r.Delete("/opportunities/{id}", h.user(h.deleteOpp))
	r.Put("/opportunities/{id}/status", h.user(h.setStatus))
	r.Post("/opportunities/{id}/events", h.user(h.addEvent))
	r.Delete("/opportunities/{id}/events/{eid}", h.user(h.deleteEvent))

	r.Put("/checklist/{key}", h.user(h.setChecklist))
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
	case errors.Is(err, ErrLimit):
		httpx.WriteError(w, httpx.Conflict("limit_reached", "you have reached the limit for this list; delete something first"))
	default:
		httpx.WriteError(w, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	id := chi.URLParam(r, name)
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return id, true
}

// read decodes a body into v, then normalises and validates it.
func read[T any](w http.ResponseWriter, r *http.Request, v *T, prep func() map[string]string) bool {
	if err := httpx.DecodeJSON(w, r, v); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	if f := prep(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return false
	}
	return true
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request, uid string) {
	now := h.now().UTC()
	snap, err := h.store.Snapshot(r.Context(), uid, now)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Analyse(snap, now))
}

// ---- DSA ----

func (h *Handler) listDSA(w http.ResponseWriter, r *http.Request, uid string) {
	q := r.URL.Query()
	topic, status := q.Get("topic"), q.Get("status")
	if topic != "" && !in(dsaTopics, topic) || status != "" && !in(dsaStatuses, status) {
		httpx.WriteError(w, httpx.BadRequest("unknown topic or status"))
		return
	}
	items, err := h.store.ListDSA(r.Context(), uid, topic, status, collapse(q.Get("q")))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createDSA(w http.ResponseWriter, r *http.Request, uid string) {
	var in DSAInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	d, err := h.store.CreateDSA(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, d)
}

func (h *Handler) updateDSA(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in DSAInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	d, err := h.store.UpdateDSA(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) deleteDSA(w http.ResponseWriter, r *http.Request, uid string) {
	h.del(w, r, func(ctx context.Context, id string) error { return h.store.DeleteDSA(ctx, uid, id) })
}

func (h *Handler) del(w http.ResponseWriter, r *http.Request, f func(context.Context, string) error) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := f(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- projects ----

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.ListProjects(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request, uid string) {
	var in ProjectInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	p, err := h.store.CreateProject(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *Handler) updateProject(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in ProjectInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	p, err := h.store.UpdateProject(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) deleteProject(w http.ResponseWriter, r *http.Request, uid string) {
	h.del(w, r, func(ctx context.Context, id string) error { return h.store.DeleteProject(ctx, uid, id) })
}

// ---- opportunities ----

func (h *Handler) listOpps(w http.ResponseWriter, r *http.Request, uid string) {
	q := r.URL.Query()
	status, kind := q.Get("status"), q.Get("kind")
	if status != "" && !in(oppStatuses, status) || kind != "" && !in(oppKinds, kind) {
		httpx.WriteError(w, httpx.BadRequest("unknown status or kind"))
		return
	}
	items, err := h.store.ListOpps(r.Context(), uid, status, kind, collapse(q.Get("q")))
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createOpp(w http.ResponseWriter, r *http.Request, uid string) {
	var in OppInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	o, err := h.store.CreateOpp(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, o)
}

func (h *Handler) getOpp(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	o, err := h.store.GetOpp(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

func (h *Handler) updateOpp(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in OppInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	o, err := h.store.UpdateOpp(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

func (h *Handler) deleteOpp(w http.ResponseWriter, r *http.Request, uid string) {
	h.del(w, r, func(ctx context.Context, id string) error { return h.store.DeleteOpp(ctx, uid, id) })
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in StatusInput
	if !read(w, r, &in, in.Validate) {
		return
	}
	o, err := h.store.SetOppStatus(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

func (h *Handler) addEvent(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in EventInput
	if !read(w, r, &in, in.Validate) {
		return
	}
	o, err := h.store.AddEvent(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, o)
}

func (h *Handler) deleteEvent(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	eid, ok := pathID(w, r, "eid")
	if !ok {
		return
	}
	o, err := h.store.DeleteEvent(r.Context(), uid, id, eid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

// ---- checklist ----

func (h *Handler) setChecklist(w http.ResponseWriter, r *http.Request, uid string) {
	key := chi.URLParam(r, "key")
	if !in(checklist, key) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return
	}
	var body struct {
		Done bool `json:"done"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.SetChecklist(r.Context(), uid, key, body.Done); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
