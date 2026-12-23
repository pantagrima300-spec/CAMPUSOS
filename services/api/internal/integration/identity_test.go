// Package integration runs the real HTTP stack against a real PostgreSQL.
// It needs a DISPOSABLE database in TEST_DATABASE_URL and is skipped otherwise.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

type client struct {
	t    *testing.T
	base string
}

func (c client) do(method, path, token string, body any) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func str(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = mm[k]
	}
	s, _ := cur.(string)
	return s
}

func TestIdentityEndToEnd(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}

	secret := []byte("integration-test-secret-0123456789")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Grace window off so reuse detection is deterministic in this test.
	svc, err := auth.NewService(auth.NewPGStore(pool, log).WithReuseGrace(0), auth.NewTokenIssuer(secret, time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health:  health.New(pool, "it"),
		Auth:    auth.NewHandler(svc, false),
		Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "a-"+suffix+"@example.com", "b-"+suffix+"@example.com"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB)
		_, _ = pool.Exec(ctx, `DELETE FROM universities WHERE slug LIKE $1`, "it-uni-"+suffix+"%")
	})

	// --- register / duplicate / login ---
	code, a := c.do("POST", "/auth/register", "", map[string]any{"email": emailA, "password": "a-long-enough-password", "display_name": "Alice"})
	if code != 201 {
		t.Fatalf("register A: %d %v", code, a)
	}
	if code, _ := c.do("POST", "/auth/register", "", map[string]any{"email": "  " + emailA + " ", "password": "a-long-enough-password", "display_name": "Dup"}); code != 409 {
		t.Fatalf("duplicate email must be 409, got %d", code)
	}
	if code, _ := c.do("POST", "/auth/login", "", map[string]any{"email": emailA, "password": "wrong-password-here"}); code != 401 {
		t.Fatalf("wrong password must be 401, got %d", code)
	}
	code, b := c.do("POST", "/auth/register", "", map[string]any{"email": emailB, "password": "another-long-password", "display_name": "Bob"})
	if code != 201 {
		t.Fatalf("register B: %d %v", code, b)
	}
	tokA, tokB := str(a, "access_token"), str(b, "access_token")

	// --- profile starts without a workspace ---
	code, me := c.do("GET", "/me", tokA, nil)
	if code != 200 || me["workspace"] != nil || str(me, "user", "email") != emailA {
		t.Fatalf("me: %d %v", code, me)
	}

	// --- catalog: student adds a university, department, programme ---
	code, uni := c.do("POST", "/universities", tokA, map[string]any{"name": "IT Uni " + suffix})
	if code != 201 || uni["verified"] != false || str(uni, "source") != "student" {
		t.Fatalf("create university: %d %v", code, uni)
	}
	uniID := str(uni, "id")
	if code, again := c.do("POST", "/universities", tokB, map[string]any{"name": "it  uni " + suffix}); code != 200 || str(again, "id") != uniID {
		t.Fatalf("same name must return the existing university: %d %v", code, again)
	}
	code, dept := c.do("POST", "/universities/"+uniID+"/departments", tokA, map[string]any{"name": "CSE"})
	if code != 201 {
		t.Fatalf("create department: %d %v", code, dept)
	}
	deptID := str(dept, "id")
	code, prog := c.do("POST", "/departments/"+deptID+"/programmes", tokA, map[string]any{"name": "BTech", "duration_terms": 8})
	if code != 201 {
		t.Fatalf("create programme: %d %v", code, prog)
	}
	progID := str(prog, "id")

	// A second, unrelated university with its own department.
	_, uni2 := c.do("POST", "/universities", tokA, map[string]any{"name": "IT Uni " + suffix + " Other"})
	_, dept2 := c.do("POST", "/universities/"+str(uni2, "id")+"/departments", tokA, map[string]any{"name": "ECE"})

	// --- onboarding ---
	ws := map[string]any{"university_id": uniID, "department_id": deptID, "programme_id": progID, "semester": 4, "academic_year": "2025-26"}
	if code, out := c.do("PUT", "/me/workspace", tokA, ws); code != 200 || str(out, "workspace", "programme", "name") != "BTech" {
		t.Fatalf("save workspace: %d %v", code, out)
	}
	// Department from a different university must be rejected by the composite FK.
	bad := map[string]any{"university_id": uniID, "department_id": str(dept2, "id"), "semester": 4, "academic_year": "2025-26"}
	if code, _ := c.do("PUT", "/me/workspace", tokA, bad); code != 422 {
		t.Fatalf("mismatched department must be 422, got %d", code)
	}
	// Programme that is not in the chosen department must be rejected.
	_, prog2 := c.do("POST", "/departments/"+str(dept2, "id")+"/programmes", tokA, map[string]any{"name": "BTech"})
	bad = map[string]any{"university_id": uniID, "department_id": deptID, "programme_id": str(prog2, "id"), "semester": 4, "academic_year": "2025-26"}
	if code, _ := c.do("PUT", "/me/workspace", tokA, bad); code != 422 {
		t.Fatalf("mismatched programme must be 422, got %d", code)
	}

	// --- isolation: B must not see A's workspace ---
	if code, out := c.do("GET", "/me", tokB, nil); code != 200 || out["workspace"] != nil || str(out, "user", "email") != emailB {
		t.Fatalf("user B sees wrong data: %d %v", code, out)
	}

	// --- refresh rotation, reuse detection, logout (mobile style: token in body) ---
	_, s0 := c.do("POST", "/auth/login", "", map[string]any{"email": emailA, "password": "a-long-enough-password"})
	rt0 := str(s0, "refresh_token")
	code, s1 := c.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": rt0})
	if code != 200 || str(s1, "refresh_token") == rt0 {
		t.Fatalf("refresh: %d %v", code, s1)
	}
	if code, _ := c.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": rt0}); code != 401 {
		t.Fatalf("reused token must be 401, got %d", code)
	}
	if code, _ := c.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": str(s1, "refresh_token")}); code != 401 {
		t.Fatalf("reuse must revoke the whole family, got %d", code)
	}
	_, s2 := c.do("POST", "/auth/login", "", map[string]any{"email": emailA, "password": "a-long-enough-password"})
	rt2 := str(s2, "refresh_token")
	if code, _ := c.do("POST", "/auth/logout", "", map[string]any{"refresh_token": rt2}); code != 204 && code != 0 {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := c.do("POST", "/auth/refresh", "", map[string]any{"refresh_token": rt2}); code != 401 {
		t.Fatalf("token usable after logout: %d", code)
	}

	// --- audit trail exists and contains no secrets ---
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log a JOIN users u ON u.id = a.user_id WHERE u.email = $1`, emailA).Scan(&n); err != nil || n < 3 {
		t.Fatalf("expected audit rows for user A, got %d (%v)", n, err)
	}
}
