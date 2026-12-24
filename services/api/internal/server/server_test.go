package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
)

const authBurst = 10

type okDB struct{}

func (okDB) Ping(context.Context) error { return nil }

// Unused store methods panic via the nil embedded interface; the routes under
// test must never reach storage.
type noStore struct{ auth.Store }
type noCatalog struct{ catalog.Store }
type noProfile struct{ profile.Store }

func newTestRouter(t *testing.T) (http.Handler, *auth.TokenIssuer) {
	t.Helper()
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := auth.NewTokenIssuer(secret, time.Minute)
	svc, err := auth.NewService(noStore{}, tokens, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{CORSOrigins: []string{"http://localhost:5173"}, RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 0.001, AuthRateLimitBurst: authBurst}
	return NewRouter(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), Modules{
		Health:  health.New(okDB{}, "test"),
		Auth:    auth.NewHandler(svc, false),
		Catalog: catalog.NewHandler(noCatalog{}),
		Profile: profile.NewHandler(noProfile{}),
	}), tokens
}

func TestPublicRoutes(t *testing.T) {
	r, _ := newTestRouter(t)
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/api/v1/health": 200, "/nope": 404} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: got %d want %d", path, rec.Code, want)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: security headers missing", path)
		}
	}
}

// Every non-auth data route must reject anonymous and forged requests.
func TestProtectedRoutesRequireAuthentication(t *testing.T) {
	r, _ := newTestRouter(t)
	const id = "11111111-1111-1111-1111-111111111111"
	routes := []struct{ method, path string }{
		{"GET", "/api/v1/me"}, {"PATCH", "/api/v1/me"}, {"PUT", "/api/v1/me/workspace"},
		{"GET", "/api/v1/universities"}, {"POST", "/api/v1/universities"},
		{"GET", "/api/v1/universities/" + id + "/departments"}, {"POST", "/api/v1/universities/" + id + "/departments"},
		{"GET", "/api/v1/departments/" + id + "/programmes"}, {"POST", "/api/v1/departments/" + id + "/programmes"},
	}
	for _, rt := range routes {
		for name, hdr := range map[string]string{"anonymous": "", "forged": "Bearer eyJhbGciOiJIUzI1NiJ9.e30.bad"} {
			req := httptest.NewRequest(rt.method, rt.path, strings.NewReader("{}"))
			if hdr != "" {
				req.Header.Set("Authorization", hdr)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != 401 {
				t.Errorf("%s %s (%s): got %d, want 401", rt.method, rt.path, name, rec.Code)
			}
		}
	}
}

func TestMethodNotAllowedUsesErrorEnvelope(t *testing.T) {
	r, _ := newTestRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != 405 || !strings.Contains(rec.Body.String(), `"method_not_allowed"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAuthEndpointsAreRateLimitedMoreTightly(t *testing.T) {
	r, _ := newTestRouter(t)
	var last int
	for i := 0; i < authBurst+3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"bad","password":"x"}`))
		req.RemoteAddr = "198.51.100.7:4000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != 429 {
		t.Fatalf("expected 429 after burst, got %d", last)
	}
}

func TestHSTSOnlyInProduction(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})
	for env, want := range map[string]bool{"production": true, "development": false, "test": false} {
		rec := httptest.NewRecorder()
		hstsIf(env == "production")(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if got := rec.Header().Get("Strict-Transport-Security") != ""; got != want {
			t.Errorf("%s: HSTS present = %v, want %v", env, got, want)
		}
	}
}
