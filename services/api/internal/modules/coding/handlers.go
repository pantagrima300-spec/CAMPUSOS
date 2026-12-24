package coding

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// Options configure the handler. Runner may be nil: problems still work, but running code is refused.
type Options struct {
	Runner     Runner
	Notify     func()
	MaxQueued  int
	DailyLimit int
}

type Handler struct {
	store Store
	opt   Options
	audit audit.Func
}

// WithAudit records each code execution (kind and language only, never the source).
func (h *Handler) WithAudit(f audit.Func) *Handler { h.audit = f; return h }

func NewHandler(s Store, o Options) *Handler {
	if o.Notify == nil {
		o.Notify = func() {}
	}
	if o.MaxQueued == 0 {
		o.MaxQueued = 3
	}
	if o.DailyLimit == 0 {
		o.DailyLimit = 300
	}
	return &Handler{store: s, opt: o, audit: audit.Noop}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/status", h.user(h.status))
	r.Get("/problems", h.user(h.listProblems))
	r.Post("/problems", h.user(h.createProblem))
	r.Get("/problems/{id}", h.user(h.getProblem))
	r.Put("/problems/{id}", h.user(h.updateProblem))
	r.Delete("/problems/{id}", h.user(h.deleteProblem))
	r.Post("/problems/{id}/submissions", h.user(h.submit))
	r.Post("/runs", h.user(h.run))
	r.Get("/submissions", h.user(h.listSubmissions))
	r.Get("/submissions/{id}", h.user(h.getSubmission))
	r.Delete("/submissions/{id}", h.user(h.deleteSubmission))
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
	case errors.Is(err, ErrTooManyQueued):
		httpx.WriteError(w, &httpx.Error{Status: http.StatusTooManyRequests, Code: "too_many_queued", Message: "wait for your earlier submissions to finish"})
	case errors.Is(err, ErrDailyLimit):
		httpx.WriteError(w, &httpx.Error{Status: http.StatusTooManyRequests, Code: "daily_limit", Message: "you have reached today's limit of submissions and runs"})
	case errors.Is(err, ErrProblemLimit):
		httpx.WriteError(w, httpx.Conflict("problem_limit", "you have reached the limit of 100 problems; delete some first"))
	case errors.Is(err, ErrNotFinished):
		httpx.WriteError(w, httpx.Conflict("not_finished", "this submission is still queued or running"))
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

func (h *Handler) languages(ctx context.Context) ([]Language, string) {
	if h.opt.Runner == nil {
		return []Language{}, "Code execution is not configured on this server, so nothing can be run or judged."
	}
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	l, err := h.opt.Runner.Languages(c)
	if err != nil {
		return []Language{}, "The code runner is not reachable right now. Try again in a moment."
	}
	return l, ""
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request, _ string) {
	langs, reason := h.languages(r.Context())
	httpx.WriteJSON(w, http.StatusOK, Status{Enabled: reason == "" && len(langs) > 0, Reason: reason, Languages: langs})
}

func (h *Handler) listProblems(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.ListProblems(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) readProblem(w http.ResponseWriter, r *http.Request) (ProblemInput, bool) {
	var in ProblemInput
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

func (h *Handler) createProblem(w http.ResponseWriter, r *http.Request, uid string) {
	in, ok := h.readProblem(w, r)
	if !ok {
		return
	}
	id, err := h.store.CreateProblem(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	p, err := h.store.GetProblem(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *Handler) getProblem(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.store.GetProblem(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) updateProblem(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	in, ok := h.readProblem(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateProblem(r.Context(), uid, id, in); err != nil {
		fail(w, err)
		return
	}
	p, err := h.store.GetProblem(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) deleteProblem(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteProblem(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requireRunner refuses to queue work that nothing can execute, rather than leaving it waiting forever.
func (h *Handler) requireRunner(w http.ResponseWriter) bool {
	if h.opt.Runner == nil {
		httpx.WriteError(w, &httpx.Error{Status: http.StatusServiceUnavailable, Code: "runner_unavailable", Message: "code execution is not configured on this server"})
		return false
	}
	return true
}

func (h *Handler) enqueue(w http.ResponseWriter, r *http.Request, uid string, n NewSubmission) {
	id, err := h.store.Enqueue(r.Context(), uid, n, h.opt.MaxQueued, h.opt.DailyLimit)
	if err != nil {
		fail(w, err)
		return
	}
	h.opt.Notify()
	h.audit(r.Context(), uid, "code."+n.Kind+":"+n.Language)
	s, err := h.store.GetSubmission(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, s)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in SubmitInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if !h.requireRunner(w) {
		return
	}
	h.enqueue(w, r, uid, NewSubmission{Kind: "submit", ProblemID: id, Language: in.Language, Source: in.Source})
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request, uid string) {
	var in RunInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Stdin = unixLines(in.Stdin)
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if !h.requireRunner(w) {
		return
	}
	h.enqueue(w, r, uid, NewSubmission{Kind: "run", Language: in.Language, Source: in.Source, Stdin: in.Stdin})
}

func (h *Handler) listSubmissions(w http.ResponseWriter, r *http.Request, uid string) {
	problem := r.URL.Query().Get("problem_id")
	if problem != "" && !catalog.IsUUID(problem) {
		httpx.WriteError(w, httpx.BadRequest("problem_id must be an id"))
		return
	}
	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			httpx.WriteError(w, httpx.BadRequest("limit must be between 1 and 100"))
			return
		}
		limit = n
	}
	items, err := h.store.ListSubmissions(r.Context(), uid, problem, limit)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSubmission(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s, err := h.store.GetSubmission(r.Context(), uid, id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

func (h *Handler) deleteSubmission(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteSubmission(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
