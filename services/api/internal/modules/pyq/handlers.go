package pyq

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
)

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/papers", h.user(h.listPapers))
	r.Post("/papers", h.user(h.createPaper))
	r.Get("/papers/{id}", h.user(h.getPaper))
	r.Delete("/papers/{id}", h.user(h.deletePaper))
	r.Post("/papers/{id}/remap", h.user(h.remap))
	r.Post("/papers/{id}/review", h.user(h.review))
	r.Put("/questions/{id}", h.user(h.updateQuestion))
	r.Delete("/questions/{id}", h.user(h.deleteQuestion))
	r.Get("/questions/{id}/similar", h.user(h.similar))
	r.Post("/questions/{id}/promote", h.user(h.promote))
	r.Get("/analysis", h.user(h.analysis))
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
	case errors.Is(err, ErrBadReference):
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose your own subject, document and graph node"}))
	case errors.Is(err, ErrNoQuestions):
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "no questions were recognised; questions should start with a number such as 1. or Q1."}))
	case errors.Is(err, ErrTooMany):
		httpx.WriteError(w, httpx.Validation(map[string]string{"text": "more than 200 questions in one paper; split it into parts"}))
	case errors.Is(err, ErrLimit):
		httpx.WriteError(w, httpx.Conflict("limit_reached", "you have reached the limit of 60 papers or 3000 extracted questions; delete some first"))
	case errors.Is(err, ErrAlreadyMade):
		httpx.WriteError(w, httpx.Conflict("already_added", "this question is already in your bank"))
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

func subjectParam(w http.ResponseWriter, r *http.Request, required bool) (string, bool) {
	s := r.URL.Query().Get("subject_id")
	if s == "" && !required {
		return "", true
	}
	if !catalog.IsUUID(s) {
		httpx.WriteError(w, httpx.BadRequest("subject_id must be an id"))
		return "", false
	}
	return s, true
}

func (h *Handler) listPapers(w http.ResponseWriter, r *http.Request, uid string) {
	subject, ok := subjectParam(w, r, false)
	if !ok {
		return
	}
	items, err := h.store.ListPapers(r.Context(), uid, subject)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) writePaper(w http.ResponseWriter, r *http.Request, uid, id string, status int) {
	p, qs, err := h.store.GetPaper(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, status, map[string]any{"paper": p, "questions": qs})
}

func (h *Handler) createPaper(w http.ResponseWriter, r *http.Request, uid string) {
	var in PaperInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	text := in.Text
	if in.DocumentID != nil {
		t, err := h.store.DocumentText(r.Context(), uid, *in.DocumentID, in.SubjectID)
		if err != nil {
			fail(w, err)
			return
		}
		text = t
	}
	parsed, err := ParseQuestions(text)
	if err != nil {
		fail(w, err)
		return
	}
	nodes, err := h.store.MappingNodes(r.Context(), uid, in.SubjectID)
	if err != nil {
		fail(w, err)
		return
	}
	qs := make([]NewQuestion, len(parsed))
	for i, p := range parsed {
		qs[i] = NewQuestion{Parsed: p}
		if id, conf, ok := MapNode(p.Prompt, nodes); ok {
			qs[i].NodeID, qs[i].Confidence = &id, &conf
		}
	}
	id, err := h.store.CreatePaper(r.Context(), uid, in, qs)
	if err != nil {
		fail(w, err)
		return
	}
	h.writePaper(w, r, uid, id, http.StatusCreated)
}

func (h *Handler) getPaper(w http.ResponseWriter, r *http.Request, uid string) {
	if id, ok := pathID(w, r); ok {
		h.writePaper(w, r, uid, id, http.StatusOK)
	}
}

func (h *Handler) deletePaper(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeletePaper(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) remap(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, _, err := h.store.GetPaper(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	nodes, err := h.store.MappingNodes(r.Context(), uid, p.SubjectID)
	if err != nil {
		fail(w, err)
		return
	}
	if _, err := h.store.Remap(r.Context(), uid, id, nodes); err != nil {
		fail(w, err)
		return
	}
	h.writePaper(w, r, uid, id, http.StatusOK)
}

func (h *Handler) review(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.Action != "confirm" && in.Action != "discard" {
		httpx.WriteError(w, httpx.Validation(map[string]string{"action": "must be confirm or discard"}))
		return
	}
	if _, err := h.store.BulkReview(r.Context(), uid, id, in.Action); err != nil {
		fail(w, err)
		return
	}
	h.writePaper(w, r, uid, id, http.StatusOK)
}

func (h *Handler) updateQuestion(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var e QuestionEdit
	if err := httpx.DecodeJSON(w, r, &e); err != nil {
		httpx.WriteError(w, err)
		return
	}
	e.Normalise()
	if f := e.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if err := h.store.UpdateQuestion(r.Context(), uid, id, e); err != nil {
		fail(w, err)
		return
	}
	q, err := h.store.GetQuestion(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, q)
}

func (h *Handler) deleteQuestion(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteQuestion(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) similar(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	q, err := h.store.GetQuestion(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	_, _, pool, _, err := h.store.AnalysisInput(r.Context(), uid, q.SubjectID)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items":     SimilarTo(q.ID, q.PaperID, q.Prompt, pool, 10),
		"statement": "Lexical similarity (shared words) among your confirmed questions from other papers. It does not understand meaning.",
	})
}

func (h *Handler) analysis(w http.ResponseWriter, r *http.Request, uid string) {
	subject, ok := subjectParam(w, r, true)
	if !ok {
		return
	}
	papers, pending, qs, nodes, err := h.store.AnalysisInput(r.Context(), uid, subject)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Analyse(subject, papers, pending, qs, nodes))
}

func (h *Handler) promote(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in PromoteInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	q, err := h.store.GetQuestion(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	if q.Status != "confirmed" {
		httpx.WriteError(w, httpx.Conflict("not_confirmed", "confirm this question before adding it to your bank"))
		return
	}
	if q.QuestionID != nil {
		fail(w, ErrAlreadyMade)
		return
	}
	p, _, err := h.store.GetPaper(r.Context(), uid, q.PaperID)
	if err != nil {
		fail(w, err)
		return
	}
	kind := in.Kind
	if kind == "" {
		kind = q.Kind
	}
	year := p.ExamYear
	qi := practice.QuestionInput{
		SubjectID: q.SubjectID, Unit: in.Unit, Kind: kind, Prompt: q.Prompt, Difficulty: in.Difficulty, SourceKind: "pyq", SourceYear: &year,
		SourceLabel: p.Title, Explanation: in.Explanation, ModelAnswer: in.ModelAnswer, NumericAnswer: in.NumericAnswer, NumericTolerance: in.NumericTolerance,
		Tags: in.Tags, Hints: in.Hints, Options: in.Options, Marks: q.Marks,
	}
	qi.Normalise()
	if f := qi.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	bankID, err := h.store.Promote(r.Context(), uid, id, qi)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"question_id": bankID})
}
