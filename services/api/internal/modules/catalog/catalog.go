// Package catalog serves shared reference metadata (universities, departments,
// programmes). It is a labelling aid for students' own workspaces: it implies no
// institutional partnership and no verified records. Students may add entries
// that are missing, within a per-user cap.
package catalog

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
)

// MaxUserContributions bounds how many reference rows one student may add.
const MaxUserContributions = 25

type University struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Country  string `json:"country,omitempty"`
	State    string `json:"state,omitempty"`
	Source   string `json:"source"`   // seed | student | wikidata
	Verified bool   `json:"verified"` // name reviewed; NOT an institutional partnership
}

// UniFilter narrows a university search. Empty fields do not filter.
type UniFilter struct{ Q, Country, State string }

// Place is a country or state with the number of universities listed in it.
type Place struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Department struct {
	ID           string `json:"id"`
	UniversityID string `json:"university_id"`
	Name         string `json:"name"`
}

type Programme struct {
	ID            string `json:"id"`
	UniversityID  string `json:"university_id"`
	DepartmentID  string `json:"department_id"`
	Name          string `json:"name"`
	DurationTerms *int   `json:"duration_terms,omitempty"`
}

var ErrNotFound = errors.New("not found")

// Store is the persistence port. Create* return created=false with the existing
// row when an equivalent entry already exists.
type Store interface {
	SearchUniversities(ctx context.Context, f UniFilter, limit int) ([]University, error)
	Countries(ctx context.Context) ([]Place, error)
	States(ctx context.Context, country string) ([]Place, error)
	CreateUniversity(ctx context.Context, userID, name, slug, country, state string) (u University, created bool, err error)
	ListDepartments(ctx context.Context, universityID string) ([]Department, error)
	CreateDepartment(ctx context.Context, userID, universityID, name string) (d Department, created bool, err error)
	ListProgrammes(ctx context.Context, departmentID string) ([]Programme, error)
	CreateProgramme(ctx context.Context, userID, departmentID, name string, durationTerms *int) (p Programme, created bool, err error)
	CountCreatedBy(ctx context.Context, userID string) (int, error)
}

type Handler struct{ store Store }

func NewHandler(s Store) *Handler { return &Handler{store: s} }

// Routes returns the catalog routes; mount them behind authentication.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/taxonomy", h.taxonomy)
	r.Get("/countries", h.countries)
	r.Get("/states", h.states)
	r.Get("/universities", h.searchUniversities)
	r.Post("/universities", h.createUniversity)
	r.Get("/universities/{id}/departments", h.listDepartments)
	r.Post("/universities/{id}/departments", h.createDepartment)
	r.Get("/departments/{id}/programmes", h.listProgrammes)
	r.Post("/departments/{id}/programmes", h.createProgramme)
	return r
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsUUID reports whether s is a canonical UUID.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }

func pathID(r *http.Request) (string, error) {
	id := chi.URLParam(r, "id")
	if !IsUUID(id) {
		return "", httpx.NotFound("resource not found")
	}
	return id, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify lowercases name and joins ASCII alphanumeric runs with hyphens.
func Slugify(name string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func cleanName(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ") // trim + collapse whitespace
	n := utf8.RuneCountInString(s)
	return s, n >= 2 && n <= 120
}

func (h *Handler) searchUniversities(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	f := UniFilter{Q: strings.TrimSpace(qs.Get("q")), Country: strings.TrimSpace(qs.Get("country")), State: strings.TrimSpace(qs.Get("state"))}
	if utf8.RuneCountInString(f.Q) > 100 || utf8.RuneCountInString(f.Country) > 80 || utf8.RuneCountInString(f.State) > 120 {
		httpx.WriteError(w, httpx.BadRequest("search text is too long"))
		return
	}
	// Browsing a country or state returns a longer page than a free-text search.
	limit := 20
	if f.Country != "" || f.State != "" {
		limit = 300
	}
	list, err := h.store.SearchUniversities(r.Context(), f, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": nonNil(list), "truncated": len(list) == limit})
}

func (h *Handler) countries(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.Countries(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": nonNil(list)})
}

func (h *Handler) states(w http.ResponseWriter, r *http.Request) {
	country := strings.TrimSpace(r.URL.Query().Get("country"))
	if country == "" || utf8.RuneCountInString(country) > 80 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"country": "choose a country"}))
		return
	}
	list, err := h.store.States(r.Context(), country)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": nonNil(list)})
}

type nameBody struct {
	Name          string `json:"name"`
	Country       string `json:"country"`
	State         string `json:"state"`
	DurationTerms *int   `json:"duration_terms"`
}

// checkQuota enforces the per-student cap on contributed reference rows.
func (h *Handler) checkQuota(ctx context.Context, userID string) error {
	n, err := h.store.CountCreatedBy(ctx, userID)
	if err != nil {
		return err
	}
	if n >= MaxUserContributions {
		return &httpx.Error{Status: 429, Code: "quota_exceeded", Message: "you have added the maximum number of custom entries"}
	}
	return nil
}

func (h *Handler) createUniversity(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	var in nameBody
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	name, ok := cleanName(in.Name)
	slug := Slugify(name)
	country := strings.TrimSpace(in.Country)
	state := strings.TrimSpace(in.State)
	switch {
	case !ok || slug == "":
		httpx.WriteError(w, httpx.Validation(map[string]string{"name": "enter 2 to 120 characters (letters or digits required)"}))
		return
	case utf8.RuneCountInString(country) > 60:
		httpx.WriteError(w, httpx.Validation(map[string]string{"country": "too long"}))
		return
	case utf8.RuneCountInString(state) > 120:
		httpx.WriteError(w, httpx.Validation(map[string]string{"state": "too long"}))
		return
	}
	if err := h.checkQuota(r.Context(), uid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	u, created, err := h.store.CreateUniversity(r.Context(), uid, name, slug, country, state)
	writeCreated(w, u, created, err)
}

func (h *Handler) listDepartments(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	list, err := h.store.ListDepartments(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": nonNil(list)})
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in nameBody
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	name, ok := cleanName(in.Name)
	if !ok {
		httpx.WriteError(w, httpx.Validation(map[string]string{"name": "enter 2 to 120 characters"}))
		return
	}
	if !isCurated(name) {
		if err := h.checkQuota(r.Context(), uid); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	d, created, err := h.store.CreateDepartment(r.Context(), uid, id, name)
	writeCreated(w, d, created, err)
}

func (h *Handler) listProgrammes(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	list, err := h.store.ListProgrammes(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": nonNil(list)})
}

func (h *Handler) createProgramme(w http.ResponseWriter, r *http.Request) {
	uid, _ := auth.UserID(r.Context())
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in nameBody
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	name, ok := cleanName(in.Name)
	fields := map[string]string{}
	if !ok {
		fields["name"] = "enter 2 to 120 characters"
	}
	if d := in.DurationTerms; d != nil && (*d < 1 || *d > 24) {
		fields["duration_terms"] = "must be between 1 and 24"
	}
	if len(fields) > 0 {
		httpx.WriteError(w, httpx.Validation(fields))
		return
	}
	if !isCurated(name) {
		if err := h.checkQuota(r.Context(), uid); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	p, created, err := h.store.CreateProgramme(r.Context(), uid, id, name, in.DurationTerms)
	writeCreated(w, p, created, err)
}

func writeCreated(w http.ResponseWriter, v any, created bool, err error) {
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, httpx.NotFound("resource not found"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, v)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
