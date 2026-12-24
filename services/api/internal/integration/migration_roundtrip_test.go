package integration

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// scratchDB creates an empty database next to the test database and returns a pool on it. Running the
// round trip on a scratch database keeps it from disturbing the data other tests use.
func scratchDB(t *testing.T, ctx context.Context, baseURL string) *pgxpool.Pool {
	t.Helper()
	admin, err := database.Connect(ctx, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "campusos_rt_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close()
		t.Skipf("cannot create a scratch database (needs CREATEDB): %v", err)
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := database.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		admin.Close()
	})
	return pool
}

// upTo returns the embedded migrations with version <= max.
func upTo(t *testing.T, max string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name()[:4] <= max {
			b, _ := fs.ReadFile(migrations.FS, e.Name())
			out[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	return out
}

// schemaSnapshot describes the public schema as sorted text lines: columns, constraints, indexes, functions.
func schemaSnapshot(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	var lines []string
	collect := func(label, q string) {
		rows, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var a, b, c string
			if err := rows.Scan(&a, &b, &c); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, fmt.Sprintf("%s %s | %s | %s", label, a, b, c))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	collect("column", `SELECT table_name, column_name,
		udt_name || ' null=' || is_nullable || ' default=' || coalesce(column_default, '-')
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'schema_migrations'`)
	collect("constraint", `SELECT conrelid::regclass::text, conname, pg_get_constraintdef(oid)
		FROM pg_constraint WHERE connamespace = 'public'::regnamespace`)
	collect("index", `SELECT tablename, indexname, indexdef FROM pg_indexes WHERE schemaname = 'public'`)
	collect("function", `SELECT proname, pg_get_function_identity_arguments(oid), '' FROM pg_proc WHERE pronamespace = 'public'::regnamespace`)
	collect("trigger", `SELECT c.relname, t.tgname, pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid
		WHERE NOT t.tgisinternal AND c.relnamespace = 'public'::regnamespace`)
	sort.Strings(lines)
	return lines
}

func diffLines(a, b []string) (onlyA, onlyB []string) {
	in := func(s []string) map[string]bool {
		m := map[string]bool{}
		for _, x := range s {
			m[x] = true
		}
		return m
	}
	ma, mb := in(a), in(b)
	for _, x := range a {
		if !mb[x] {
			onlyA = append(onlyA, x)
		}
	}
	for _, x := range b {
		if !ma[x] {
			onlyB = append(onlyB, x)
		}
	}
	return
}

// TestMigrationRoundTrip proves the manual down scripts really undo their migrations: migrate to the latest,
// apply every down script newest-first, and require the schema to equal one built from migrations 0001-0011
// only (0001-0011 are forward-only by design). Then re-apply every migration and require the schema to equal
// the original. It compares structure, not data: a down script that drops a column loses that column's data.
func TestMigrationRoundTrip(t *testing.T) {
	baseURL := os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()

	// Reference: the schema forward-only migrations produce on their own.
	refPool := scratchDB(t, ctx, baseURL)
	if _, err := database.Migrate(ctx, refPool, upTo(t, "0011")); err != nil {
		t.Fatal(err)
	}
	reference := schemaSnapshot(t, ctx, refPool)

	pool := scratchDB(t, ctx, baseURL)
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	full := schemaSnapshot(t, ctx, pool)
	if len(full) <= len(reference) {
		t.Fatalf("latest schema (%d lines) is not larger than 0011's (%d): the test is not seeing the later migrations", len(full), len(reference))
	}

	downs, err := filepath.Glob("../../migrations/down/*.down.sql")
	if err != nil || len(downs) == 0 {
		t.Fatalf("no down scripts found: %v", err)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(downs)))
	// Every migration after 0011 must have a down script, so a new migration cannot ship without one.
	ups, _ := fs.Glob(migrations.FS, "*.up.sql")
	have := map[string]bool{}
	for _, d := range downs {
		have[filepath.Base(d)[:4]] = true
	}
	for _, u := range ups {
		if u[:4] > "0011" && !have[u[:4]] {
			t.Errorf("migration %s has no script in migrations/down", u)
		}
	}
	for _, d := range downs {
		body, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("%s failed: %v", filepath.Base(d), err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, filepath.Base(d)[:4]); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	afterDown := schemaSnapshot(t, ctx, pool)
	if extra, missing := diffLines(afterDown, reference); len(extra)+len(missing) > 0 {
		t.Errorf("after all down scripts the schema differs from migrations 0001-0011.\nleft behind:\n  %s\nmissing:\n  %s", strings.Join(extra, "\n  "), strings.Join(missing, "\n  "))
	}

	if applied, err := database.Migrate(ctx, pool, migrations.FS); err != nil || len(applied) == 0 {
		t.Fatalf("re-applying migrations: applied=%v err=%v", applied, err)
	}
	again := schemaSnapshot(t, ctx, pool)
	if extra, missing := diffLines(again, full); len(extra)+len(missing) > 0 {
		t.Errorf("after down then up the schema differs from the original.\nnew:\n  %s\nmissing:\n  %s", strings.Join(extra, "\n  "), strings.Join(missing, "\n  "))
	}
}
