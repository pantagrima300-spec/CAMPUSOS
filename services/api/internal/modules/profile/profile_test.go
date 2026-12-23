package profile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	uni  = "11111111-1111-1111-1111-111111111111"
	dept = "22222222-2222-2222-2222-222222222222"
)

type fake struct {
	saved    *WorkspaceInput
	saveErr  error
	notFound bool
}

func (f *fake) Get(context.Context, string) (Profile, error) {
	if f.notFound {
		return Profile{}, ErrNotFound
	}
	return Profile{User: User{ID: "u", Email: "a@b.co", DisplayName: "A"}}, nil
}
func (f *fake) UpdateDisplayName(context.Context, string, string) error { return nil }
func (f *fake) UpsertWorkspace(_ context.Context, _ string, in WorkspaceInput) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = &in
	return nil
}

func call(f *fake, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	NewHandler(f).Routes().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestValidAcademicYear(t *testing.T) {
	for in, want := range map[string]bool{
		"2025-26": true, "2099-00": true, "2025-27": false, "2025-2026": false,
		"25-26": false, "": false, "abcd-ef": false, "1999-00": false, "2025/26": false,
	} {
		if got := ValidAcademicYear(in); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

func TestWorkspaceValidation(t *testing.T) {
	d := dept
	bad := "nope"
	cases := map[string]struct {
		in    WorkspaceInput
		field string
	}{
		"bad university":     {WorkspaceInput{UniversityID: "x", Semester: 4, AcademicYear: "2025-26"}, "university_id"},
		"semester 0":         {WorkspaceInput{UniversityID: uni, Semester: 0, AcademicYear: "2025-26"}, "semester"},
		"semester 25":        {WorkspaceInput{UniversityID: uni, Semester: 25, AcademicYear: "2025-26"}, "semester"},
		"bad year":           {WorkspaceInput{UniversityID: uni, Semester: 4, AcademicYear: "2025"}, "academic_year"},
		"bad department":     {WorkspaceInput{UniversityID: uni, DepartmentID: &bad, Semester: 4, AcademicYear: "2025-26"}, "department_id"},
		"programme no dept":  {WorkspaceInput{UniversityID: uni, ProgrammeID: &d, Semester: 4, AcademicYear: "2025-26"}, "programme_id"},
		"bad programme uuid": {WorkspaceInput{UniversityID: uni, DepartmentID: &d, ProgrammeID: &bad, Semester: 4, AcademicYear: "2025-26"}, "programme_id"},
	}
	for name, c := range cases {
		if f := ValidateWorkspace(c.in); f[c.field] == "" {
			t.Errorf("%s: expected error on %s, got %v", name, c.field, f)
		}
	}
	if f := ValidateWorkspace(WorkspaceInput{UniversityID: uni, Semester: 4, AcademicYear: "2025-26"}); len(f) != 0 {
		t.Errorf("valid input rejected: %v", f)
	}
}

func TestPutWorkspaceSavesAndReturnsProfile(t *testing.T) {
	f := &fake{}
	rec := call(f, http.MethodPut, "/workspace", `{"university_id":"`+uni+`","semester":4,"academic_year":"2025-26"}`)
	if rec.Code != 200 || f.saved == nil || f.saved.Semester != 4 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestPutWorkspaceMismatchedReferencesIs422(t *testing.T) {
	f := &fake{saveErr: ErrInvalidReference}
	rec := call(f, http.MethodPut, "/workspace", `{"university_id":"`+uni+`","department_id":"`+dept+`","semester":4,"academic_year":"2025-26"}`)
	if rec.Code != 422 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPutWorkspaceRejectsUnknownFields(t *testing.T) {
	// A client must not be able to smuggle a user_id to write another user's workspace.
	rec := call(&fake{}, http.MethodPut, "/workspace", `{"user_id":"someone-else","university_id":"`+uni+`","semester":4,"academic_year":"2025-26"}`)
	if rec.Code != 400 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPatchDisplayName(t *testing.T) {
	if rec := call(&fake{}, http.MethodPatch, "/", `{"display_name":"  "}`); rec.Code != 422 {
		t.Fatalf("blank name: %d", rec.Code)
	}
	if rec := call(&fake{}, http.MethodPatch, "/", `{"display_name":"New Name"}`); rec.Code != 200 {
		t.Fatalf("valid: %d", rec.Code)
	}
}

func TestGetForDeletedAccountIs401(t *testing.T) {
	if rec := call(&fake{notFound: true}, http.MethodGet, "/", ""); rec.Code != 401 {
		t.Fatalf("got %d", rec.Code)
	}
}
