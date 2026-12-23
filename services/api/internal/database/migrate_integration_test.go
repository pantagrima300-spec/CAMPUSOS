package database_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// Requires a DISPOSABLE PostgreSQL (with pgvector) whose URL is in
// TEST_DATABASE_URL. It is skipped otherwise. Never point it at real data.
func TestMigrationsAgainstPostgres(t *testing.T) {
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
		t.Fatalf("first run: %v", err)
	}
	again, err := database.Migrate(ctx, pool, migrations.FS)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run must be a no-op, applied=%v err=%v", again, err)
	}

	// A programme must belong to a department of the SAME university.
	var uniA, uniB, deptA string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO universities (name, slug) VALUES ('A','it-a-'||gen_random_uuid()) RETURNING id`).Scan(&uniA))
	must(pool.QueryRow(ctx, `INSERT INTO universities (name, slug) VALUES ('B','it-b-'||gen_random_uuid()) RETURNING id`).Scan(&uniB))
	must(pool.QueryRow(ctx, `INSERT INTO departments (university_id, name) VALUES ($1,'CSE') RETURNING id`, uniA).Scan(&deptA))
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM universities WHERE id IN ($1,$2)`, uniA, uniB) })

	_, err = pool.Exec(ctx, `INSERT INTO programmes (university_id, department_id, name) VALUES ($1,$2,'BTech')`, uniB, deptA)
	var pgErr *pgconn.PgError
	if err == nil {
		t.Fatal("cross-university programme must be rejected")
	}
	if !asPg(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("expected foreign key violation, got %v", err)
	}
}

func asPg(err error, target **pgconn.PgError) bool {
	for err != nil {
		if e, ok := err.(*pgconn.PgError); ok {
			*target = e
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
