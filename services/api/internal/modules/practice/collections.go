package practice

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

func (h *Handler) listCollections(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.ListCollections(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func readCollection(w http.ResponseWriter, r *http.Request) (CollectionInput, bool) {
	var in CollectionInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return in, false
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return in, false
	}
	return in, true
}

func (h *Handler) createCollection(w http.ResponseWriter, r *http.Request, uid string) {
	in, ok := readCollection(w, r)
	if !ok {
		return
	}
	if _, err := h.store.CreateCollection(r.Context(), uid, in); err != nil {
		fail(w, err)
		return
	}
	h.writeCollections(w, r, uid, http.StatusCreated)
}

func (h *Handler) updateCollection(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	in, ok := readCollection(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateCollection(r.Context(), uid, id, in); err != nil {
		fail(w, err)
		return
	}
	h.writeCollections(w, r, uid, http.StatusOK)
}

// writeCollections replies with the refreshed list so a client needs no second request.
func (h *Handler) writeCollections(w http.ResponseWriter, r *http.Request, uid string, status int) {
	items, err := h.store.ListCollections(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, status, map[string]any{"items": items})
}

func (h *Handler) deleteCollection(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.store.DeleteCollection(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) collectionMember(on bool) userFunc {
	return func(w http.ResponseWriter, r *http.Request, uid string) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		qid, ok := pathID(w, r, "qid")
		if !ok {
			return
		}
		if err := h.store.SetCollectionMember(r.Context(), uid, id, qid, on); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) questionCollections(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ids, err := h.store.QuestionCollections(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"collection_ids": ids})
}

// hint returns one hint (1-based) for a question in the student's session. Hints are written to
// nudge, not to give the answer away, so they are allowed before answering. Use is not recorded.
func (h *Handler) hint(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	qid, ok := pathID(w, r, "qid")
	if !ok {
		return
	}
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return
	}
	d, err := h.store.GetSession(r.Context(), uid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	it, found := findItem(d, qid)
	if !found {
		httpx.WriteError(w, httpx.NotFound("that question is not part of this session"))
		return
	}
	if n < 1 || n > len(it.Question.Hints) {
		httpx.WriteError(w, httpx.NotFound("no such hint"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"n": n, "of": len(it.Question.Hints), "hint": it.Question.Hints[n-1]})
}
