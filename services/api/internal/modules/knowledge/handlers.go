package knowledge

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/graph", h.user(h.graph))
	r.Get("/gaps", h.user(h.gaps))
	r.Post("/import", h.user(h.importText))
	r.Post("/bulk", h.user(h.bulk))
	r.Post("/nodes", h.user(h.createNode))
	r.Put("/nodes/{id}", h.user(h.updateNode))
	r.Put("/nodes/{id}/status", h.user(h.nodeStatus))
	r.Delete("/nodes/{id}", h.user(h.deleteNode))
	r.Get("/nodes/{id}/prerequisites", h.user(h.prerequisites))
	r.Get("/recommendations", h.user(h.recommendations))
	r.Get("/nodes/{id}/links", h.user(h.links))
	r.Post("/nodes/{id}/links", h.user(h.addLink))
	r.Get("/nodes/{id}/suggestions", h.user(h.suggestions))
	r.Delete("/links/{id}", h.user(h.deleteLink))
	r.Post("/edges", h.user(h.createEdge))
	r.Put("/edges/{id}/status", h.user(h.edgeStatus))
	r.Delete("/edges/{id}", h.user(h.deleteEdge))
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
	var ce *ConflictError
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrLimit):
		httpx.WriteError(w, httpx.Conflict("limit_reached", "you have reached the limit for your knowledge graph; delete something first"))
	case errors.Is(err, ErrCycle):
		httpx.WriteError(w, httpx.Conflict("cycle", err.Error()))
	case errors.As(err, &ce):
		httpx.WriteError(w, httpx.Conflict("conflict", ce.Msg))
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

func subjectParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.URL.Query().Get("subject_id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose a subject"}))
		return "", false
	}
	return id, true
}

func (h *Handler) graph(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := subjectParam(w, r)
	if !ok {
		return
	}
	g, err := h.store.Graph(r.Context(), uid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) gaps(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := subjectParam(w, r)
	if !ok {
		return
	}
	g, err := h.store.Gaps(r.Context(), uid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, g)
}

func (h *Handler) importText(w http.ResponseWriter, r *http.Request, uid string) {
	var in ImportInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	parsed, skipped, err := ParseHierarchy(in.Text)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "has too many items for one import (300 at most); import it in parts"}))
		return
	}
	if len(parsed) == 0 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "no usable lines found"}))
		return
	}
	res, err := h.store.Import(r.Context(), uid, in.SubjectID, parsed, skipped)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) bulk(w http.ResponseWriter, r *http.Request, uid string) {
	var in BulkInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	res, err := h.store.Bulk(r.Context(), uid, in.SubjectID, in.Action)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createNode(w http.ResponseWriter, r *http.Request, uid string) {
	var in NodeInput
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	n, err := h.store.CreateNode(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, n)
}

func (h *Handler) updateNode(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in NodeUpdate
	if !read(w, r, &in, func() map[string]string { in.Normalise(); return in.Validate() }) {
		return
	}
	n, err := h.store.UpdateNode(r.Context(), uid, id, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, n)
}

func (h *Handler) nodeStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in StatusInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	n, err := h.store.SetNodeStatus(r.Context(), uid, id, in.Status)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, n)
}

func (h *Handler) deleteNode(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteNode(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) prerequisites(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	items, err := h.store.Prerequisites(r.Context(), uid, id, r.URL.Query().Get("include_suggested") == "true")
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createEdge(w http.ResponseWriter, r *http.Request, uid string) {
	var in EdgeInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	e, err := h.store.CreateEdge(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, e)
}

func (h *Handler) edgeStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in StatusInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	e, err := h.store.SetEdgeStatus(r.Context(), uid, id, in.Status)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, e)
}

func (h *Handler) deleteEdge(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteEdge(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) recommendations(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := subjectParam(w, r)
	if !ok {
		return
	}
	rep, err := h.store.Recommendations(r.Context(), uid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func (h *Handler) links(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := h.store.Links(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, l)
}

func (h *Handler) addLink(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in LinkInput
	if !read(w, r, &in, func() map[string]string { return in.Validate() }) {
		return
	}
	if err := h.store.AddLink(r.Context(), uid, id, in); err != nil {
		fail(w, err)
		return
	}
	l, err := h.store.Links(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, l)
}

func (h *Handler) deleteLink(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteLink(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) suggestions(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s, err := h.store.Suggestions(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": s, "note": "Matched on whole words of this item's title in the question text, unit and tags, and in document titles and file names. It is a word match, not a check that the item covers the topic."})
}
