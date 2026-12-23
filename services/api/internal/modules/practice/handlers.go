package practice

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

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
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects and topics"}))
	case errors.Is(err, ErrNoMatch):
		httpx.WriteError(w, httpx.Validation(map[string]string{"filters": "no questions match these filters; add questions or loosen the filters"}))
	case errors.Is(err, ErrAlreadyAnswer):
		httpx.WriteError(w, httpx.Conflict("already_answered", "this question was already answered in this session"))
	case errors.Is(err, ErrSessionClosed):
		httpx.WriteError(w, httpx.Conflict("session_completed", "this session is completed"))
	case errors.Is(err, ErrCollectionFull):
		httpx.WriteError(w, httpx.Conflict("collections_full", "you have 50 collections; delete one first"))
	case errors.Is(err, ErrNameTaken):
		httpx.WriteError(w, httpx.Conflict("name_taken", "you already have a collection with that name"))
	case errors.Is(err, ErrBankFull):
		httpx.WriteError(w, httpx.Conflict("bank_full", "your question bank is full (2000 questions); delete some first"))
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

func (h *Handler) progress(w http.ResponseWriter, r *http.Request, uid string) {
	subject := r.URL.Query().Get("subject_id")
	if subject != "" && !catalog.IsUUID(subject) {
		httpx.WriteError(w, httpx.BadRequest("subject_id must be an id"))
		return
	}
	p, err := h.store.Progress(r.Context(), uid, subject, time.Now().UTC())
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) facets(w http.ResponseWriter, r *http.Request, uid string) {
	f, err := h.store.Facets(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, f)
}

func intParam(w http.ResponseWriter, r *http.Request, name string, def, lo, hi int) (int, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		httpx.WriteError(w, httpx.BadRequest(name+" must be a whole number between "+strconv.Itoa(lo)+" and "+strconv.Itoa(hi)))
		return 0, false
	}
	return n, true
}

func (h *Handler) listQuestions(w http.ResponseWriter, r *http.Request, uid string) {
	q := r.URL.Query()
	f := QuestionFilter{SubjectID: q.Get("subject_id"), Unit: collapse(q.Get("unit")), Kind: q.Get("kind"), SourceKind: q.Get("source_kind"),
		Tag: strings.ToLower(collapse(q.Get("tag"))), Bookmarked: q.Get("bookmarked") == "true", Query: collapse(q.Get("q")), Collection: q.Get("collection_id")}
	if f.SubjectID != "" && !catalog.IsUUID(f.SubjectID) {
		httpx.WriteError(w, httpx.BadRequest("subject_id must be an id"))
		return
	}
	if f.Collection != "" && !catalog.IsUUID(f.Collection) {
		httpx.WriteError(w, httpx.BadRequest("collection_id must be an id"))
		return
	}
	if f.Kind != "" && !kinds[f.Kind] || f.SourceKind != "" && !sourceKinds[f.SourceKind] {
		httpx.WriteError(w, httpx.BadRequest("unknown kind or source_kind"))
		return
	}
	var ok bool
	if f.Difficulty, ok = intParam(w, r, "difficulty", 0, 0, 3); !ok {
		return
	}
	if f.SourceYear, ok = intParam(w, r, "source_year", 0, 0, 2100); !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 50, 1, 100)
	if !ok {
		return
	}
	offset, ok := intParam(w, r, "offset", 0, 0, 1000000)
	if !ok {
		return
	}
	items, total, err := h.store.ListQuestions(r.Context(), uid, f, limit, offset)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *Handler) readQuestion(w http.ResponseWriter, r *http.Request) (QuestionInput, bool) {
	var in QuestionInput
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

func (h *Handler) createQuestion(w http.ResponseWriter, r *http.Request, uid string) {
	in, ok := h.readQuestion(w, r)
	if !ok {
		return
	}
	id, err := h.store.CreateQuestion(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	q, err := h.store.GetQuestion(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, q)
}

func (h *Handler) getQuestion(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	q, err := h.store.GetQuestion(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, q)
}

func (h *Handler) updateQuestion(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	in, ok := h.readQuestion(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateQuestion(r.Context(), uid, id, in); err != nil {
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
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.store.DeleteQuestion(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) bookmark(on bool) userFunc {
	return func(w http.ResponseWriter, r *http.Request, uid string) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		if err := h.store.SetBookmark(r.Context(), uid, id, on); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request, uid string) {
	var in SessionInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	id, err := h.store.CreateSession(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	h.writeSession(w, r, uid, id, http.StatusCreated)
}

func (h *Handler) writeSession(w http.ResponseWriter, r *http.Request, uid, id string, status int) {
	d, err := h.store.GetSession(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, status, toView(d, time.Now().UTC()))
}

func (h *Handler) getSession(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	h.writeSession(w, r, uid, id, http.StatusOK)
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request, uid string) {
	limit, ok := intParam(w, r, "limit", 20, 1, 100)
	if !ok {
		return
	}
	items, err := h.store.ListSessions(r.Context(), uid, limit)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) deleteSession(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.store.DeleteSession(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func findItem(d SessionData, qid string) (SessionItem, bool) {
	for _, it := range d.Items {
		if it.Question.ID == qid {
			return it, true
		}
	}
	return SessionItem{}, false
}

func (h *Handler) answer(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in AnswerInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !catalog.IsUUID(in.QuestionID) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"question_id": "choose a question"}))
		return
	}
	if in.Seconds != nil && (*in.Seconds < 0 || *in.Seconds > maxSecondsPerItem) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"seconds": "must be between 0 and 7200"}))
		return
	}
	d, err := h.store.GetSession(r.Context(), uid, sid)
	if err != nil {
		fail(w, err)
		return
	}
	it, found := findItem(d, in.QuestionID)
	if !found {
		httpx.WriteError(w, httpx.NotFound("that question is not part of this session"))
		return
	}
	if d.Status != "active" {
		fail(w, ErrSessionClosed)
		return
	}
	if d.Expired(time.Now()) {
		httpx.WriteError(w, httpx.Conflict("time_up", "the time limit for this session has passed; finish the session to see your results"))
		return
	}
	if it.Attempt != nil {
		fail(w, ErrAlreadyAnswer)
		return
	}
	correct, fields := Grade(it.Question, in)
	if len(fields) > 0 {
		httpx.WriteError(w, httpx.Validation(fields))
		return
	}
	a := Attempt{IsCorrect: correct, Seconds: in.Seconds, Confidence: in.Confidence}
	switch it.Question.Kind {
	case "mcq":
		a.SelectedOptionID = in.SelectedOptionID
	case "numerical":
		a.NumericResponse = in.NumericResponse
	default: // short, long, conceptual, interview
		a.SelfCorrect = in.SelfCorrect
	}
	if err := h.store.RecordAttempt(r.Context(), uid, sid, in.QuestionID, a); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, resultFor(it.Question, a))
}

// reveal shows a short question's model answer so the student can judge their own answer. It is
// allowed only for short questions: for the other kinds the server grades the answer, so showing it
// first would defeat the practice.
func (h *Handler) reveal(w http.ResponseWriter, r *http.Request, uid string) {
	sid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	qid, ok := pathID(w, r, "qid")
	if !ok {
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
	if !SelfGraded(it.Question.Kind) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"question_id": "only written-answer questions can be revealed before answering"}))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"model_answer": it.Question.ModelAnswer, "explanation": it.Question.Explanation})
}

func (h *Handler) complete(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := h.store.CompleteSession(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	h.writeSession(w, r, uid, id, http.StatusOK)
}
