package learning

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

const goalsStatement = "Goals are private to you. Only the target is saved; progress is counted from the topics, study sessions and practice answers you already have, so it cannot be typed in. It is not a prediction: nothing here says whether you will reach a goal."

// WithAudit records changes to what is shared with a room.
func (h *Handler) WithAudit(f audit.Func) *Handler { h.audit = f; return h }

// WithGoals enables the goal routes. Without it the routes are not mounted.
func (h *Handler) WithGoals(g GoalStore) *Handler { h.goals = g; return h }

func (h *Handler) mountGoals(r chi.Router) {
	if h.goals == nil {
		return
	}
	r.Get("/goals", h.goalsList)
	r.Post("/goals", h.goalsCreate)
	r.Put("/goals/{id}", h.goalsUpdate)
	r.Delete("/goals/{id}", h.goalsDelete)
}

func (h *Handler) view(r *http.Request, uid string, g Goal) (GoalView, error) {
	p, err := h.goals.Progress(r.Context(), uid, g)
	if err != nil {
		return GoalView{}, err
	}
	return Evaluate(g, p, h.now()), nil
}

func (h *Handler) goalsList(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	gs, err := h.goals.List(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]GoalView, 0, len(gs))
	for _, g := range gs {
		v, err := h.view(r, uid, g)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		items = append(items, v)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "kinds": GoalKinds, "limit": MaxGoals, "statement": goalsStatement})
}

func (h *Handler) goalsCreate(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	var in GoalInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	topics := 0
	if in.Kind == KindTopicsDone && in.SubjectID != nil && catalog.IsUUID(*in.SubjectID) {
		n, found, err := h.goals.SubjectTopics(r.Context(), uid, *in.SubjectID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !found { // another student's subject looks the same as a missing one
			httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose the subject this goal is about"}))
			return
		}
		topics = n
	}
	if f := ValidateGoal(in, h.now(), topics, false); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	start := in.StartDate
	if start == "" {
		start = dayOf(h.now()).Format(dateLayout)
	}
	g, created, err := h.goals.Create(r.Context(), uid, Goal{Kind: in.Kind, SubjectID: in.SubjectID, Title: strings.TrimSpace(in.Title), Target: in.Target, StartDate: start, DueDate: in.DueDate})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !created {
		httpx.WriteError(w, httpx.Validation(map[string]string{"goals": "you can keep at most 20 goals; delete one first"}))
		return
	}
	v, err := h.view(r, uid, g)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, v)
}

// goalsUpdate changes only the title, target and due date; the kind, subject and start date are fixed.
func (h *Handler) goalsUpdate(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.NotFound("goal not found"))
		return
	}
	var in struct {
		Title   string `json:"title"`
		Target  int    `json:"target"`
		DueDate string `json:"due_date"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur, found, err := h.goals.Get(r.Context(), uid, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !found {
		httpx.WriteError(w, httpx.NotFound("goal not found"))
		return
	}
	topics := 0
	if cur.Kind == KindTopicsDone {
		if topics, _, err = h.goals.SubjectTopics(r.Context(), uid, *cur.SubjectID); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	chk := GoalInput{Kind: cur.Kind, SubjectID: cur.SubjectID, Title: in.Title, Target: in.Target, StartDate: cur.StartDate, DueDate: in.DueDate}
	if f := ValidateGoal(chk, h.now(), topics, in.DueDate == cur.DueDate); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	g, found, err := h.goals.Update(r.Context(), uid, id, strings.TrimSpace(in.Title), in.Target, in.DueDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !found {
		httpx.WriteError(w, httpx.NotFound("goal not found"))
		return
	}
	v, err := h.view(r, uid, g)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) goalsDelete(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.NotFound("goal not found"))
		return
	}
	found, err := h.goals.Delete(r.Context(), uid, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !found {
		httpx.WriteError(w, httpx.NotFound("goal not found"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
