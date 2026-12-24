package docintel

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/documents", h.user(h.list))
	r.Get("/documents/{id}", h.user(h.get))
	r.Post("/documents/{id}/analyse", h.user(h.analyse))
	r.Put("/documents/{id}/type", h.user(h.setType))
	r.Post("/documents/{id}/review", h.user(h.review))
	r.Patch("/items/{id}", h.user(h.patchItem))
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

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	v := chi.URLParam(r, "id")
	if !catalog.IsUUID(v) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return v, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.List(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "statement": statement})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.store.Get(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

// run analyses the stored text of the document and saves the result. The text is already extracted
// (pages are separated by form feeds), so nothing is parsed from a file here.
func (h *Handler) run(r *http.Request, uid, id string) error {
	src, err := h.store.Source(r.Context(), uid, id)
	if err != nil {
		return err
	}
	override, err := h.store.TypeOverride(r.Context(), uid, id)
	if err != nil {
		return err
	}
	pages := strings.Split(src.Text, "\f")
	method := extractionMethod(src)
	a := Analyse(pages, method, override)
	tm := "rules"
	if override != "" {
		tm = "student"
	}
	return h.store.Save(r.Context(), uid, id, a, tm)
}

func (h *Handler) analyse(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.run(r, uid, id); err != nil {
		fail(w, err)
		return
	}
	h.get(w, r, uid)
}

func (h *Handler) setType(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		DocType string `json:"doc_type"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	valid := false
	for _, t := range DocTypes {
		valid = valid || t == in.DocType
	}
	if !valid {
		httpx.WriteError(w, httpx.Validation(map[string]string{"doc_type": "must be one of " + strings.Join(DocTypes, ", ")}))
		return
	}
	src, err := h.store.Source(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	pages := strings.Split(src.Text, "\f")
	method := extractionMethod(src)
	if err := h.store.Save(r.Context(), uid, id, Analyse(pages, method, in.DocType), "student"); err != nil {
		fail(w, err)
		return
	}
	h.get(w, r, uid)
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.MarkReviewed(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	h.get(w, r, uid)
}

func (h *Handler) patchItem(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status *string `json:"status"`
		Value  *string `json:"value"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := map[string]string{}
	var value *string
	status := ""
	switch {
	case in.Value != nil && in.Status != nil:
		f["value"] = "send either a status or a corrected value, not both"
	case in.Value != nil:
		v := strings.Join(strings.Fields(*in.Value), " ")
		if n := utf8.RuneCountInString(v); n < 1 || n > 300 {
			f["value"] = "must be 1 to 300 characters"
		}
		value = &v
	case in.Status != nil:
		status = *in.Status
		if status != "confirmed" && status != "rejected" && status != "suggested" {
			f["status"] = "must be confirmed, rejected or suggested"
		}
	default:
		f["status"] = "send a status or a corrected value"
	}
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	it, err := h.store.UpdateItem(r.Context(), uid, id, status, value)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, it)
}

// extractionMethod says how the text was obtained, so a page can be labelled honestly in the review.
func extractionMethod(src Source) string {
	switch {
	case src.TextSource == "ocr_vision":
		return MethodOCRVision
	case src.Mime != "application/pdf":
		return "plain_text"
	}
	return "text_layer"
}
