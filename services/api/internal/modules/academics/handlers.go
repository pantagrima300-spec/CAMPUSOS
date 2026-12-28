package academics

import (
	"context"
	"net/http"
	"strconv"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

type Ctx = context.Context

func (h *Handler) listSubjects(w http.ResponseWriter, r *http.Request, uid string) {
	sem := 0
	if v := r.URL.Query().Get("semester"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 24 {
			httpx.WriteError(w, httpx.BadRequest("semester must be between 1 and 24"))
			return
		}
		sem = n
	}
	items, err := h.store.ListSubjects(r.Context(), uid, sem)
	list(w, items, err)
}

func (h *Handler) createSubject(w http.ResponseWriter, r *http.Request, uid string) {
	var in SubjectInput
	if !decode(w, r, &in, (*SubjectInput).Normalise, SubjectInput.Validate) {
		return
	}
	v, err := h.store.CreateSubject(r.Context(), uid, in)
	one(w, http.StatusCreated, v, err)
}

func (h *Handler) updateSubject(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in SubjectInput
	if !decode(w, r, &in, (*SubjectInput).Normalise, SubjectInput.Validate) {
		return
	}
	v, err := h.store.UpdateSubject(r.Context(), uid, id, in)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) deleteSubject(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteSubject(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listSlots(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.ListSlots(r.Context(), uid)
	list(w, items, err)
}

func (h *Handler) createSlot(w http.ResponseWriter, r *http.Request, uid string) {
	var in SlotInput
	if !decode(w, r, &in, (*SlotInput).Normalise, SlotInput.Validate) {
		return
	}
	if !h.noClash(w, r, uid, "", in) {
		return
	}
	v, err := h.store.CreateSlot(r.Context(), uid, in)
	one(w, http.StatusCreated, v, err)
}

func (h *Handler) noClash(w http.ResponseWriter, r *http.Request, uid, skipID string, in SlotInput) bool {
	existing, err := h.store.ListSlots(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return false
	}
	if c, ok := Clash(existing, in, skipID); ok {
		httpx.WriteError(w, httpx.Validation(map[string]string{"start_time": "clashes with another class that day (" + c.StartTime + "–" + c.EndTime + ")"}))
		return false
	}
	return true
}

func (h *Handler) updateSlot(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in SlotInput
	if !decode(w, r, &in, (*SlotInput).Normalise, SlotInput.Validate) {
		return
	}
	if !h.noClash(w, r, uid, id, in) {
		return
	}
	v, err := h.store.UpdateSlot(r.Context(), uid, id, in)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) deleteSlot(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteSlot(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func optionalUUID(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	v := r.URL.Query().Get(key)
	if v != "" && !catalog.IsUUID(v) {
		httpx.WriteError(w, httpx.BadRequest(key+" must be an id"))
		return "", false
	}
	return v, true
}

func (h *Handler) listAssignments(w http.ResponseWriter, r *http.Request, uid string) {
	status := r.URL.Query().Get("status")
	if status != "" && !assignmentStatus[status] {
		httpx.WriteError(w, httpx.BadRequest("status must be todo, in_progress or done"))
		return
	}
	sub, ok := optionalUUID(w, r, "subject_id")
	if !ok {
		return
	}
	items, err := h.store.ListAssignments(r.Context(), uid, status, sub)
	list(w, items, err)
}

func (h *Handler) createAssignment(w http.ResponseWriter, r *http.Request, uid string) {
	var in AssignmentInput
	if !decode(w, r, &in, (*AssignmentInput).Normalise, AssignmentInput.Validate) {
		return
	}
	v, err := h.store.CreateAssignment(r.Context(), uid, in)
	one(w, http.StatusCreated, v, err)
}

func (h *Handler) updateAssignment(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in AssignmentInput
	if !decode(w, r, &in, (*AssignmentInput).Normalise, AssignmentInput.Validate) {
		return
	}
	v, err := h.store.UpdateAssignment(r.Context(), uid, id, in)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) setAssignmentStatus(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !assignmentStatus[in.Status] {
		httpx.WriteError(w, httpx.Validation(map[string]string{"status": "must be todo, in_progress or done"}))
		return
	}
	v, err := h.store.SetAssignmentStatus(r.Context(), uid, id, in.Status)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) deleteAssignment(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteAssignment(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listExams(w http.ResponseWriter, r *http.Request, uid string) {
	sub, ok := optionalUUID(w, r, "subject_id")
	if !ok {
		return
	}
	items, err := h.store.ListExams(r.Context(), uid, sub)
	list(w, items, err)
}

func (h *Handler) createExam(w http.ResponseWriter, r *http.Request, uid string) {
	var in ExamInput
	if !decode(w, r, &in, (*ExamInput).Normalise, ExamInput.Validate) {
		return
	}
	v, err := h.store.CreateExam(r.Context(), uid, in)
	one(w, http.StatusCreated, v, err)
}

func (h *Handler) updateExam(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in ExamInput
	if !decode(w, r, &in, (*ExamInput).Normalise, ExamInput.Validate) {
		return
	}
	v, err := h.store.UpdateExam(r.Context(), uid, id, in)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) deleteExam(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteExam(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listAttendance(w http.ResponseWriter, r *http.Request, uid string) {
	sub, ok := optionalUUID(w, r, "subject_id")
	if !ok {
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	for _, d := range []string{from, to} {
		if d != "" {
			if _, ok := ParseDate(d); !ok {
				httpx.WriteError(w, httpx.BadRequest("from and to must be YYYY-MM-DD"))
				return
			}
		}
	}
	items, err := h.store.ListAttendance(r.Context(), uid, sub, from, to)
	list(w, items, err)
}

func (h *Handler) upsertAttendance(w http.ResponseWriter, r *http.Request, uid string) {
	var in AttendanceInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if f := in.Validate(h.now().UTC()); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	v, err := h.store.UpsertAttendance(r.Context(), uid, in)
	one(w, http.StatusOK, v, err)
}

func (h *Handler) deleteAttendance(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteAttendance(r.Context(), uid, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func finishSummaries(rows []AttendanceSummary) []AttendanceSummary {
	out := make([]AttendanceSummary, 0, len(rows))
	for _, c := range rows {
		s := Summarise(c.Present, c.Absent, c.Cancelled, c.Target)
		s.SubjectID, s.Name, s.Colour = c.SubjectID, c.Name, c.Colour
		out = append(out, s)
	}
	return out
}

func (h *Handler) attendanceSummary(w http.ResponseWriter, r *http.Request, uid string) {
	rows, err := h.store.AttendanceCounts(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	list(w, finishSummaries(rows), nil)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request, uid string) {
	now := h.now().UTC()
	day := now
	if v := r.URL.Query().Get("date"); v != "" {
		d, ok := ParseDate(v)
		if !ok {
			httpx.WriteError(w, httpx.BadRequest("date must be YYYY-MM-DD"))
			return
		}
		day = d
	}
	o, err := h.store.Overview(r.Context(), uid, day, now)
	if err != nil {
		fail(w, err)
		return
	}
	o.Attendance = finishSummaries(o.Attendance)
	if o.Assignments == nil {
		o.Assignments = []Assignment{}
	}
	if o.Exams == nil {
		o.Exams = []Exam{}
	}
	if o.TodayClasses == nil {
		o.TodayClasses = []TodayClass{}
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}
