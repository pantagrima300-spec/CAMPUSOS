// Package profile manages the signed-in student's profile and their personal
// academic workspace. Workspace values are self-reported labels used to organise
// the student's own data; they are not official institutional records.
package profile

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Workspace struct {
	University   Ref    `json:"university"`
	Department   *Ref   `json:"department"`
	Programme    *Ref   `json:"programme"`
	Semester     int    `json:"semester"`
	AcademicYear string `json:"academic_year"`
}

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type Profile struct {
	User      User       `json:"user"`
	Workspace *Workspace `json:"workspace"` // null until onboarding is completed
}

type WorkspaceInput struct {
	UniversityID string  `json:"university_id"`
	DepartmentID *string `json:"department_id"`
	ProgrammeID  *string `json:"programme_id"`
	Semester     int     `json:"semester"`
	AcademicYear string  `json:"academic_year"`
}

var (
	ErrNotFound         = errors.New("not found")
	ErrInvalidReference = errors.New("university, department and programme do not match")
)

type Store interface {
	Get(ctx context.Context, userID string) (Profile, error)
	UpdateDisplayName(ctx context.Context, userID, name string) error
	UpsertWorkspace(ctx context.Context, userID string, in WorkspaceInput) error
}

type Handler struct {
	store Store
	extra func(chi.Router)
}

// WithRoutes lets another module add routes under /me (account deletion and export) without a second mount.
func (h *Handler) WithRoutes(fn func(chi.Router)) *Handler { h.extra = fn; return h }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

// Routes returns /me routes; mount them behind authentication.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.get)
	r.Patch("/", h.patch)
	r.Put("/workspace", h.putWorkspace)
	if h != nil && h.extra != nil { // h is nil in tests that mount no profile
		h.extra(r)
	}
	return r
}

// ValidAcademicYear accepts "2025-26": four digits, hyphen, the next year's last two digits.
func ValidAcademicYear(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	start, err1 := strconv.Atoi(s[:4])
	end, err2 := strconv.Atoi(s[5:])
	if err1 != nil || err2 != nil || start < 2000 || start > 2100 {
		return false
	}
	return end == (start+1)%100
}

// ValidateWorkspace returns per-field messages for invalid input.
func ValidateWorkspace(in WorkspaceInput) map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(in.UniversityID) {
		f["university_id"] = "choose a university"
	}
	if in.DepartmentID != nil && !catalog.IsUUID(*in.DepartmentID) {
		f["department_id"] = "invalid department"
	}
	if in.ProgrammeID != nil {
		switch {
		case !catalog.IsUUID(*in.ProgrammeID):
			f["programme_id"] = "invalid programme"
		case in.DepartmentID == nil:
			f["programme_id"] = "choose a department before a programme"
		}
	}
	if in.Semester < 1 || in.Semester > 24 {
		f["semester"] = "must be between 1 and 24"
	}
	if !ValidAcademicYear(in.AcademicYear) {
		f["academic_year"] = "use the format 2025-26"
	}
	return f
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	p, err := h.store.Get(r.Context(), uid)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, httpx.Unauthorized("authentication required")) // account no longer exists
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	var in struct {
		DisplayName string `json:"display_name"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	name := strings.TrimSpace(in.DisplayName)
	if n := utf8.RuneCountInString(name); n < 1 || n > 80 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"display_name": "must be 1 to 80 characters"}))
		return
	}
	if err := h.store.UpdateDisplayName(r.Context(), uid, name); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.get(w, r)
}

func (h *Handler) putWorkspace(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	var in WorkspaceInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.AcademicYear = strings.TrimSpace(in.AcademicYear)
	if f := ValidateWorkspace(in); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	err := h.store.UpsertWorkspace(r.Context(), uid, in)
	if errors.Is(err, ErrInvalidReference) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"university_id": ErrInvalidReference.Error()}))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.get(w, r)
}
