package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func TestUniversityBrowse(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := auth.NewService(auth.NewPGStore(pool, log), auth.NewTokenIssuer([]byte("integration-test-secret-0123456789"), time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "ub-a-"+suffix+"@example.com", "ub-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	var uid string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	call := func(want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return id
	}

	_ = uid
	_ = one
	_ = tokB
	tag := strings.ToUpper(suffix[len(suffix)-6:])
	country, state := "Testland "+tag, "Northshire "+tag
	// Q ids unique to this run: 9 + the digits of the timestamp.
	q1, q2, q3 := "Q9"+suffix[len(suffix)-9:]+"1", "Q9"+suffix[len(suffix)-9:]+"2", "Q9"+suffix[len(suffix)-9:]+"3"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM universities WHERE external_id IN ($1, $2, $3)`, q1, q2, q3)
	})
	data := fmt.Sprintf(`{"kind":"open_data","source":"test","license":"MIT","retrieved":"2026-12-23","items":[
	  {"id":%q,"name":"Alpha University %s","country":%q,"state":%q},
	  {"id":%q,"name":"Beta Institute %s","country":%q},
	  {"id":%q,"name":"Q12345","country":%q}]}`, q1, tag, country, state, q2, tag, country, q3, country)
	ins, upd, skip, err := catalog.LoadUniversities(ctx, pool, strings.NewReader(data))
	if err != nil || ins != 2 || upd != 0 || skip != 1 {
		t.Fatalf("load: %d %d %d %v", ins, upd, skip, err)
	}
	// Re-running updates rather than duplicating.
	if ins, upd, _, err = catalog.LoadUniversities(ctx, pool, strings.NewReader(data)); err != nil || ins != 0 || upd != 2 {
		t.Fatalf("reload: %d %d %v", ins, upd, err)
	}
	if _, _, _, err := catalog.LoadUniversities(ctx, pool, strings.NewReader(`{"kind":"open_data","items":[]}`)); err == nil {
		t.Fatal("a dataset without provenance must be refused")
	}

	call(401, "GET", "/countries", "", nil)
	found := false
	for _, c := range objs(call(200, "GET", "/countries", tokA, nil), "items") {
		if str(c, "name") == country && c["count"].(float64) == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("country not listed with its count")
	}
	call(422, "GET", "/states", tokA, nil)
	st := objs(call(200, "GET", "/states?country="+strings.ReplaceAll(country, " ", "%20"), tokA, nil), "items")
	if len(st) != 1 || str(st[0], "name") != state || st[0]["count"].(float64) != 1 {
		t.Fatalf("states: %v", st)
	}
	enc := func(s string) string { return strings.ReplaceAll(s, " ", "%20") }
	byCountry := objs(call(200, "GET", "/universities?country="+enc(country), tokA, nil), "items")
	if len(byCountry) != 2 {
		t.Fatalf("by country: %v", byCountry)
	}
	byState := objs(call(200, "GET", "/universities?country="+enc(country)+"&state="+enc(state), tokA, nil), "items")
	// A state filter still lists same-country rows whose state is unknown (after the exact matches), so
	// universities missing a state in the open data are never hidden.
	if len(byState) != 2 || str(byState[0], "state") != state || str(byState[0], "source") != "open_data" || str(byState[1], "state") != "" {
		t.Fatalf("by state: %v", byState)
	}
	// A student-typed university with a state is stored and found under that state.
	typed := "Typed Private University " + tag
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM universities WHERE name = $1`, typed) })
	mk := call(201, "POST", "/universities", tokA, map[string]any{"name": typed, "country": country, "state": state})
	if str(mk, "state") != state || str(mk, "source") != "student" {
		t.Fatalf("typed university: %v", mk)
	}
	if got := objs(call(200, "GET", "/universities?country="+enc(country)+"&state="+enc(state), tokA, nil), "items"); len(got) != 3 {
		t.Fatalf("typed university not listed under its state: %v", got)
	}
	call(422, "POST", "/universities", tokA, map[string]any{"name": typed, "state": strings.Repeat("x", 121)})
	named := objs(call(200, "GET", "/universities?country="+enc(country)+"&q=beta", tokA, nil), "items")
	if len(named) != 1 {
		t.Fatalf("by name: %v", named)
	}
	if other := objs(call(200, "GET", "/universities?country=Nowhere", tokA, nil), "items"); len(other) != 0 {
		t.Fatalf("unknown country matched: %v", other)
	}
}
