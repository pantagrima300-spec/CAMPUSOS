// Package academics is the Academic Command Center: a student's own subjects,
// timetable, assignments, exams and self-tracked attendance.
//
// Everything here is entered by the student. It is a personal tool and is never
// an official record: attendance percentages are the student's own tally, not the
// university's. Every query is scoped to the authenticated user_id, and child rows
// reference subjects through (subject_id, user_id) so the database also refuses
// cross-user references.
package academics

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

const (
	DefaultColour = "#4f46e5"
	DefaultTarget = 75
	maxListRows   = 500
)

var (
	ErrNotFound        = errors.New("not found")
	ErrBadSubject      = errors.New("subject does not belong to this student")
	ErrDuplicate       = errors.New("duplicate")
	colourRe           = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	timeRe             = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	slotKinds          = set("lecture", "lab", "tutorial", "other")
	examKinds          = set("quiz", "midterm", "endterm", "practical", "other")
	assignmentStatus   = set("todo", "in_progress", "done")
	attendanceStatuses = set("present", "absent", "cancelled")
)

func set(v ...string) map[string]bool {
	m := make(map[string]bool, len(v))
	for _, s := range v {
		m[s] = true
	}
	return m
}

// ---- types ----

type Subject struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Code             *string  `json:"code"`
	Semester         int      `json:"semester"`
	Credits          *float64 `json:"credits"`
	Colour           string   `json:"colour"`
	AttendanceTarget int      `json:"attendance_target"`
}

type SubjectInput struct {
	Name             string   `json:"name"`
	Code             *string  `json:"code"`
	Semester         int      `json:"semester"`
	Credits          *float64 `json:"credits"`
	Colour           string   `json:"colour"`
	AttendanceTarget int      `json:"attendance_target"`
}

type Slot struct {
	ID        string  `json:"id"`
	SubjectID string  `json:"subject_id"`
	DayOfWeek int     `json:"day_of_week"`
	StartTime string  `json:"start_time"`
	EndTime   string  `json:"end_time"`
	Room      *string `json:"room"`
	Kind      string  `json:"kind"`
}

type SlotInput struct {
	SubjectID string  `json:"subject_id"`
	DayOfWeek int     `json:"day_of_week"`
	StartTime string  `json:"start_time"`
	EndTime   string  `json:"end_time"`
	Room      *string `json:"room"`
	Kind      string  `json:"kind"`
}

type Assignment struct {
	ID          string     `json:"id"`
	SubjectID   string     `json:"subject_id"`
	Title       string     `json:"title"`
	Notes       *string    `json:"notes"`
	DueAt       time.Time  `json:"due_at"`
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completed_at"`
}

type AssignmentInput struct {
	SubjectID string    `json:"subject_id"`
	Title     string    `json:"title"`
	Notes     *string   `json:"notes"`
	DueAt     time.Time `json:"due_at"`
	Status    string    `json:"status"`
}

type Exam struct {
	ID              string    `json:"id"`
	SubjectID       string    `json:"subject_id"`
	Title           string    `json:"title"`
	Kind            string    `json:"kind"`
	StartsAt        time.Time `json:"starts_at"`
	DurationMinutes *int      `json:"duration_minutes"`
	Location        *string   `json:"location"`
	SyllabusNotes   *string   `json:"syllabus_notes"`
	MaxMarks        *float64  `json:"max_marks"`
	MarksObtained   *float64  `json:"marks_obtained"`
}

type ExamInput struct {
	SubjectID       string    `json:"subject_id"`
	Title           string    `json:"title"`
	Kind            string    `json:"kind"`
	StartsAt        time.Time `json:"starts_at"`
	DurationMinutes *int      `json:"duration_minutes"`
	Location        *string   `json:"location"`
	SyllabusNotes   *string   `json:"syllabus_notes"`
	MaxMarks        *float64  `json:"max_marks"`
	MarksObtained   *float64  `json:"marks_obtained"`
}

type AttendanceRecord struct {
	ID        string `json:"id"`
	SubjectID string `json:"subject_id"`
	OnDate    string `json:"on_date"`
	Status    string `json:"status"`
}

type AttendanceInput struct {
	SubjectID string `json:"subject_id"`
	OnDate    string `json:"on_date"`
	Status    string `json:"status"`
}

// ---- validation (pure, unit-tested) ----

func trimmed(s string) string { return strings.TrimSpace(s) }

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// NormaliseOptional trims an optional string and turns blank into nil.
func NormaliseOptional(s *string) *string {
	if s == nil {
		return nil
	}
	t := trimmed(*s)
	if t == "" {
		return nil
	}
	return &t
}

func (in *SubjectInput) Normalise() {
	in.Name = trimmed(in.Name)
	in.Code = NormaliseOptional(in.Code)
	if in.Colour == "" {
		in.Colour = DefaultColour
	}
	if in.AttendanceTarget == 0 {
		in.AttendanceTarget = DefaultTarget
	}
}

func (in SubjectInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Name == "" || tooLong(in.Name, 120) {
		f["name"] = "enter a name up to 120 characters"
	}
	if in.Code != nil && tooLong(*in.Code, 24) {
		f["code"] = "use at most 24 characters"
	}
	if in.Semester < 1 || in.Semester > 24 {
		f["semester"] = "must be between 1 and 24"
	}
	if in.Credits != nil && (*in.Credits < 0 || *in.Credits > 40) {
		f["credits"] = "must be between 0 and 40"
	}
	if !colourRe.MatchString(in.Colour) {
		f["colour"] = "use a hex colour such as #4f46e5"
	}
	if in.AttendanceTarget < 1 || in.AttendanceTarget > 100 {
		f["attendance_target"] = "must be between 1 and 100"
	}
	return f
}

func (in *SlotInput) Normalise() {
	in.Room = NormaliseOptional(in.Room)
	if in.Kind == "" {
		in.Kind = "lecture"
	}
}

func (in SlotInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if in.DayOfWeek < 1 || in.DayOfWeek > 7 {
		f["day_of_week"] = "must be 1 (Monday) to 7 (Sunday)"
	}
	okStart, okEnd := timeRe.MatchString(in.StartTime), timeRe.MatchString(in.EndTime)
	if !okStart {
		f["start_time"] = "use HH:MM, 24-hour"
	}
	if !okEnd {
		f["end_time"] = "use HH:MM, 24-hour"
	}
	if okStart && okEnd && in.EndTime <= in.StartTime { // zero-padded HH:MM compares lexically
		f["end_time"] = "must be after the start time"
	}
	if in.Room != nil && tooLong(*in.Room, 60) {
		f["room"] = "use at most 60 characters"
	}
	if !slotKinds[in.Kind] {
		f["kind"] = "must be lecture, lab, tutorial or other"
	}
	return f
}

func (in *AssignmentInput) Normalise() {
	in.Title = trimmed(in.Title)
	in.Notes = NormaliseOptional(in.Notes)
	if in.Status == "" {
		in.Status = "todo"
	}
}

func (in AssignmentInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if in.Title == "" || tooLong(in.Title, 200) {
		f["title"] = "enter a title up to 200 characters"
	}
	if in.Notes != nil && tooLong(*in.Notes, 4000) {
		f["notes"] = "use at most 4000 characters"
	}
	if in.DueAt.IsZero() {
		f["due_at"] = "enter a due date and time"
	}
	if !assignmentStatus[in.Status] {
		f["status"] = "must be todo, in_progress or done"
	}
	return f
}

func (in *ExamInput) Normalise() {
	in.Title = trimmed(in.Title)
	in.Location = NormaliseOptional(in.Location)
	in.SyllabusNotes = NormaliseOptional(in.SyllabusNotes)
	if in.Kind == "" {
		in.Kind = "other"
	}
}

func (in ExamInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if in.Title == "" || tooLong(in.Title, 200) {
		f["title"] = "enter a title up to 200 characters"
	}
	if !examKinds[in.Kind] {
		f["kind"] = "must be quiz, midterm, endterm, practical or other"
	}
	if in.StartsAt.IsZero() {
		f["starts_at"] = "enter a date and time"
	}
	if in.DurationMinutes != nil && (*in.DurationMinutes < 1 || *in.DurationMinutes > 1440) {
		f["duration_minutes"] = "must be between 1 and 1440"
	}
	if in.Location != nil && tooLong(*in.Location, 120) {
		f["location"] = "use at most 120 characters"
	}
	if in.SyllabusNotes != nil && tooLong(*in.SyllabusNotes, 4000) {
		f["syllabus_notes"] = "use at most 4000 characters"
	}
	if in.MaxMarks != nil && *in.MaxMarks <= 0 {
		f["max_marks"] = "must be greater than 0"
	}
	if in.MarksObtained != nil {
		switch {
		case *in.MarksObtained < 0:
			f["marks_obtained"] = "cannot be negative"
		case in.MaxMarks == nil:
			f["marks_obtained"] = "enter the maximum marks first"
		case *in.MarksObtained > *in.MaxMarks:
			f["marks_obtained"] = "cannot exceed the maximum marks"
		}
	}
	return f
}

// ParseDate accepts YYYY-MM-DD only.
func ParseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func (in AttendanceInput) Validate(now time.Time) map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	d, ok := ParseDate(in.OnDate)
	switch {
	case !ok:
		f["on_date"] = "use the format YYYY-MM-DD"
	case d.After(now.AddDate(0, 0, 2)): // 2 days of slack for time zones ahead of UTC
		f["on_date"] = "cannot be in the future"
	case d.Before(now.AddDate(-2, 0, 0)):
		f["on_date"] = "is too far in the past"
	}
	if !attendanceStatuses[in.Status] {
		f["status"] = "must be present, absent or cancelled"
	}
	return f
}

// ---- attendance maths ----

type AttendanceSummary struct {
	SubjectID  string   `json:"subject_id"`
	Name       string   `json:"name"`
	Colour     string   `json:"colour"`
	Target     int      `json:"target"`
	Present    int      `json:"present"`
	Absent     int      `json:"absent"`
	Cancelled  int      `json:"cancelled"`
	Percent    *float64 `json:"percent"`     // null until a class has been held
	Status     string   `json:"status"`      // no_data | safe | at_edge | below
	CanMiss    int      `json:"can_miss"`    // further absences that keep the target
	MustAttend *int     `json:"must_attend"` // consecutive classes needed to reach the target; null if unreachable or not needed
}

// Summarise computes a student's self-tracked standing. Cancelled classes do not count.
// target is a whole percentage (1-100). All arithmetic is integer to avoid rounding errors.
func Summarise(present, absent, cancelled, target int) AttendanceSummary {
	s := AttendanceSummary{Target: target, Present: present, Absent: absent, Cancelled: cancelled, Status: "no_data"}
	held := present + absent
	if held == 0 || target < 1 || target > 100 {
		return s
	}
	pct := float64(present) * 100 / float64(held)
	s.Percent = &pct
	if present*100 >= target*held {
		s.CanMiss = (present*100 - target*held) / target
		if s.CanMiss == 0 {
			s.Status = "at_edge"
		} else {
			s.Status = "safe"
		}
		return s
	}
	s.Status = "below"
	if target < 100 {
		deficit := target*held - 100*present
		n := (deficit + (100 - target) - 1) / (100 - target) // ceil
		s.MustAttend = &n
	}
	return s
}

// ---- store contract ----

type Store interface {
	ListSubjects(ctx Ctx, userID string, semester int) ([]Subject, error)
	CreateSubject(ctx Ctx, userID string, in SubjectInput) (Subject, error)
	UpdateSubject(ctx Ctx, userID, id string, in SubjectInput) (Subject, error)
	DeleteSubject(ctx Ctx, userID, id string) error

	ListSlots(ctx Ctx, userID string) ([]Slot, error)
	CreateSlot(ctx Ctx, userID string, in SlotInput) (Slot, error)
	UpdateSlot(ctx Ctx, userID, id string, in SlotInput) (Slot, error)
	DeleteSlot(ctx Ctx, userID, id string) error

	ListAssignments(ctx Ctx, userID, status, subjectID string) ([]Assignment, error)
	CreateAssignment(ctx Ctx, userID string, in AssignmentInput) (Assignment, error)
	UpdateAssignment(ctx Ctx, userID, id string, in AssignmentInput) (Assignment, error)
	SetAssignmentStatus(ctx Ctx, userID, id, status string) (Assignment, error)
	DeleteAssignment(ctx Ctx, userID, id string) error

	ListExams(ctx Ctx, userID, subjectID string) ([]Exam, error)
	CreateExam(ctx Ctx, userID string, in ExamInput) (Exam, error)
	UpdateExam(ctx Ctx, userID, id string, in ExamInput) (Exam, error)
	DeleteExam(ctx Ctx, userID, id string) error

	ListAttendance(ctx Ctx, userID, subjectID, from, to string) ([]AttendanceRecord, error)
	UpsertAttendance(ctx Ctx, userID string, in AttendanceInput) (AttendanceRecord, error)
	DeleteAttendance(ctx Ctx, userID, id string) error
	AttendanceCounts(ctx Ctx, userID string) ([]AttendanceSummary, error) // per subject, counts and names only

	Overview(ctx Ctx, userID string, day time.Time, now time.Time) (Overview, error)
}

type Overview struct {
	Date         string              `json:"date"`
	TodayClasses []TodayClass        `json:"today_classes"`
	Assignments  []Assignment        `json:"assignments"` // overdue and due within 14 days, not done
	Exams        []Exam              `json:"exams"`       // starting within 30 days
	Attendance   []AttendanceSummary `json:"attendance"`
	Subjects     int                 `json:"subject_count"`
}

type TodayClass struct {
	Slot
	SubjectName   string  `json:"subject_name"`
	SubjectColour string  `json:"subject_colour"`
	Marked        *string `json:"marked"` // today's attendance status if already recorded
}

// ---- HTTP ----

type Handler struct {
	store Store
	now   func() time.Time
}

func NewHandler(s Store) *Handler { return &Handler{store: s, now: time.Now} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/overview", h.user(h.overview))

	r.Get("/subjects", h.user(h.listSubjects))
	r.Post("/subjects", h.user(h.createSubject))
	r.Put("/subjects/{id}", h.user(h.updateSubject))
	r.Delete("/subjects/{id}", h.user(h.deleteSubject))

	r.Get("/timetable", h.user(h.listSlots))
	r.Post("/timetable", h.user(h.createSlot))
	r.Put("/timetable/{id}", h.user(h.updateSlot))
	r.Delete("/timetable/{id}", h.user(h.deleteSlot))

	r.Get("/assignments", h.user(h.listAssignments))
	r.Post("/assignments", h.user(h.createAssignment))
	r.Put("/assignments/{id}", h.user(h.updateAssignment))
	r.Patch("/assignments/{id}/status", h.user(h.setAssignmentStatus))
	r.Delete("/assignments/{id}", h.user(h.deleteAssignment))

	r.Get("/exams", h.user(h.listExams))
	r.Post("/exams", h.user(h.createExam))
	r.Put("/exams/{id}", h.user(h.updateExam))
	r.Delete("/exams/{id}", h.user(h.deleteExam))

	r.Get("/attendance", h.user(h.listAttendance))
	r.Put("/attendance", h.user(h.upsertAttendance))
	r.Get("/attendance/summary", h.user(h.attendanceSummary))
	r.Delete("/attendance/{id}", h.user(h.deleteAttendance))
	return r
}

type userFunc func(w http.ResponseWriter, r *http.Request, uid string)

// user resolves the authenticated student; handlers never accept a user id from the client.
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

// fail maps store errors to API errors; anything unexpected becomes a generic 500.
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrBadSubject):
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects"}))
	case errors.Is(err, ErrDuplicate):
		httpx.WriteError(w, httpx.Conflict("duplicate", "you already have this subject in that semester"))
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

// decode reads and normalises a body, and writes the error response when invalid.
func decode[T any](w http.ResponseWriter, r *http.Request, dst *T, norm func(*T), validate func(T) map[string]string) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	norm(dst)
	if f := validate(*dst); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return false
	}
	return true
}

func list[T any](w http.ResponseWriter, items []T, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if items == nil {
		items = []T{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func one[T any](w http.ResponseWriter, status int, v T, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, status, v)
}
