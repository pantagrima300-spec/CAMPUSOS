package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
)

type fake struct {
	unis    map[string]University // by slug
	count   int
	created int
}

func (f *fake) SearchUniversities(_ context.Context, fl UniFilter, _ int) ([]University, error) {
	var out []University
	for _, u := range f.unis {
		if strings.Contains(strings.ToLower(u.Name), strings.ToLower(fl.Q)) && (fl.Country == "" || u.Country == fl.Country) && (fl.State == "" || u.State == fl.State) {
			out = append(out, u)
		}
	}
	return out, nil
}
func (f *fake) Countries(context.Context) ([]Place, error) {
	return []Place{{Name: "India", Count: 2}}, nil
}
func (f *fake) States(context.Context, string) ([]Place, error) {
	return []Place{{Name: "Uttarakhand", Count: 1}}, nil
}
func (f *fake) CreateUniversity(_ context.Context, _, name, slug, _, _ string) (University, bool, error) {
	if u, ok := f.unis[slug]; ok {
		return u, false, nil
	}
	u := University{ID: "11111111-1111-1111-1111-111111111111", Name: name, Slug: slug, Source: "student"}
	f.unis[slug] = u
	f.created++
	return u, true, nil
}
func (f *fake) ListDepartments(context.Context, string) ([]Department, error) { return nil, nil }
func (f *fake) CreateDepartment(context.Context, string, string, string) (Department, bool, error) {
	return Department{}, false, ErrNotFound
}
func (f *fake) ListProgrammes(context.Context, string) ([]Programme, error) { return nil, nil }
func (f *fake) CreateProgramme(_ context.Context, _, _, name string, d *int) (Programme, bool, error) {
	return Programme{ID: "p", Name: name, DurationTerms: d}, true, nil
}
func (f *fake) CountCreatedBy(context.Context, string) (int, error) { return f.count, nil }

func do(t *testing.T, f *fake, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewHandler(f)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	return rec
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Graphic Era University": "graphic-era-university",
		"  IIT  Delhi!! ":        "iit-delhi",
		"Université":             "universit",
		"???":                    "",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestCreateUniversityIsIdempotentBySlug(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	if rec := do(t, f, "POST", "/universities", `{"name":"Graphic Era University"}`); rec.Code != 201 {
		t.Fatalf("first: %d %s", rec.Code, rec.Body)
	}
	rec := do(t, f, "POST", "/universities", `{"name":"graphic   era  university"}`)
	if rec.Code != 200 || f.created != 1 {
		t.Fatalf("duplicate should return existing: %d created=%d", rec.Code, f.created)
	}
}

func TestCreateUniversityValidation(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	for name, body := range map[string]string{
		"too short":        `{"name":"A"}`,
		"no alphanumerics": `{"name":"?!?!"}`,
		"too long":         `{"name":"` + strings.Repeat("x", 121) + `"}`,
		"unknown field":    `{"name":"Valid Name","verified":true}`,
	} {
		rec := do(t, f, "POST", "/universities", body)
		if rec.Code != 422 && rec.Code != 400 {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
	if f.created != 0 {
		t.Fatal("invalid input must not create rows")
	}
}

func TestStudentCannotSelfVerify(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	do(t, f, "POST", "/universities", `{"name":"My Own College"}`)
	for _, u := range f.unis {
		if u.Verified || u.Source != "student" {
			t.Fatalf("student-created rows must be unverified: %+v", u)
		}
	}
}

func TestQuotaBlocksCreation(t *testing.T) {
	f := &fake{unis: map[string]University{}, count: MaxUserContributions}
	rec := do(t, f, "POST", "/universities", `{"name":"One More College"}`)
	if rec.Code != 429 || f.created != 0 {
		t.Fatalf("got %d created=%d", rec.Code, f.created)
	}
}

func TestInvalidUUIDIs404NotServerError(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	for _, p := range []string{"/universities/not-a-uuid/departments", "/departments/1%27%3B%20DROP%20TABLE%20users%3B--/programmes"} {
		if rec := do(t, f, "GET", p, ""); rec.Code != 404 {
			t.Errorf("%s: got %d", p, rec.Code)
		}
	}
	if rec := do(t, f, "POST", "/universities/11111111-1111-1111-1111-111111111111/departments", `{"name":"CSE"}`); rec.Code != 404 {
		t.Errorf("missing university should be 404, got %d", rec.Code)
	}
}

func TestProgrammeDurationValidated(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	path := "/departments/11111111-1111-1111-1111-111111111111/programmes"
	if rec := do(t, f, "POST", path, `{"name":"BTech","duration_terms":99}`); rec.Code != 422 {
		t.Fatalf("got %d", rec.Code)
	}
	rec := do(t, f, "POST", path, `{"name":"BTech","duration_terms":8}`)
	var p Programme
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 201 || p.DurationTerms == nil || *p.DurationTerms != 8 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestListsReturnEmptyArrayNotNull(t *testing.T) {
	f := &fake{unis: map[string]University{}}
	rec := do(t, f, "GET", "/universities?q=zzz", "")
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("got %s", rec.Body)
	}
}

var _ = auth.UserID // catalog handlers read the user from auth's context
var _ = http.StatusOK

func TestTaxonomyShape(t *testing.T) {
	if len(taxonomy.Levels) < 4 {
		t.Fatal("expected diploma, undergraduate, postgraduate and doctoral levels")
	}
	seen := map[string]bool{}
	for _, l := range taxonomy.Levels {
		for _, pr := range l.Programmes {
			key := l.Key + "/" + pr.Name
			if seen[key] {
				t.Fatalf("duplicate programme %s", key)
			}
			seen[key] = true
			if pr.Group != "" {
				if _, ok := taxonomy.Groups[pr.Group]; !ok {
					t.Fatalf("%s refers to the missing group %q", pr.Name, pr.Group)
				}
			}
		}
	}
	for g, list := range taxonomy.Groups {
		dup := map[string]bool{}
		for _, b := range list {
			if dup[b] {
				t.Fatalf("group %s repeats %q", g, b)
			}
			dup[b] = true
		}
	}
	if !isCurated("  b.tech ") || !isCurated("computer science & engineering") || isCurated("Quantum Basket Weaving") {
		t.Fatal("curated-name check")
	}
}
