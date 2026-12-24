package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/app"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// publicRoutes is the complete, reviewed list of routes that answer without a bearer token. Adding a route
// here is a security decision: say why next to it. Everything else must answer 401 with no credentials.
var publicRoutes = map[string]string{
	"GET /healthz":                  "liveness probe, no data",
	"GET /readyz":                   "readiness probe, reports only ok/not ok",
	"GET /api/v1/health":            "same readiness check for clients",
	"POST /api/v1/auth/register":    "creating an account needs no account",
	"POST /api/v1/auth/login":       "credentials are the authentication",
	"POST /api/v1/auth/refresh":     "authenticates with the refresh token (body or cookie)",
	"POST /api/v1/auth/logout":      "revokes the presented refresh token; harmless without one",
	"GET /api/v1/rooms/{id}/events": "WebSocket; authenticates with a one-time ticket, checked below",
}

// TestEveryRouteRequiresAuthentication walks the real production wiring (app.Build, the same code the binary
// runs) and calls every registered route with no credentials. A route someone adds later that forgets the
// auth middleware fails here until it is fixed or deliberately listed in publicRoutes.
func TestEveryRouteRequiresAuthentication(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithCancel(context.Background())
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); pool.Close() })
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		Env: "test", JWTSecret: []byte("route-inventory-secret-0123456789abcdef"), AccessTTL: 60e9, RefreshTTL: 3600e9,
		RateLimitRPS: 100000, RateLimitBurst: 100000, AuthRateLimitRPS: 100000, AuthRateLimitBurst: 100000,
		AuditRetention: 365 * 24 * 3600e9,
	}
	mods, err := app.Build(ctx, cfg, log, pool, "route-test")
	if err != nil {
		t.Fatal(err)
	}
	router := server.NewRouter(cfg, log, mods)
	routes, ok := router.(chi.Routes)
	if !ok {
		t.Fatal("router does not expose its routes")
	}
	srv := httptest.NewServer(router)
	defer srv.Close()

	const id = "11111111-1111-4111-8111-111111111111"
	seen := map[string]bool{}
	var checked int
	err = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.ReplaceAll(route, "/*", "") // a mounted subrouter's catch-all
		key := method + " " + route
		if seen[key] || method == "OPTIONS" || method == "HEAD" {
			return nil
		}
		seen[key] = true
		if _, public := publicRoutes[key]; public {
			return nil
		}
		path := route
		for strings.Contains(path, "{") {
			i, j := strings.Index(path, "{"), strings.Index(path, "}")
			path = path[:i] + id + path[j+1:]
		}
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		checked++
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s answered %d without credentials, want 401", key, res.StatusCode)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The allow-list must not rot: every entry has to be a real route.
	for k := range publicRoutes {
		found := false
		_ = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if method+" "+strings.ReplaceAll(route, "/*", "") == k {
				found = true
			}
			return nil
		})
		if !found {
			t.Errorf("publicRoutes lists %q but no such route is registered", k)
		}
	}
	// A guard against the walk silently finding nothing.
	if checked < 100 {
		keys := make([]string, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("only %d protected routes were checked; the walk is probably broken: %v", checked, keys)
	}
	t.Logf("checked %d protected routes; %d public by allow-list", checked, len(publicRoutes))

	// The one public route that carries data access: the WebSocket must refuse a missing or bogus ticket.
	for _, q := range []string{"", "?ticket=nope"} {
		res, err := http.Get(srv.URL + "/api/v1/rooms/" + id + "/events" + q)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized && res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusBadRequest {
			t.Errorf("room events with ticket %q answered %d", q, res.StatusCode)
		}
	}
}
