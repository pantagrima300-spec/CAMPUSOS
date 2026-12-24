package integration

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// The throttle counts "login_failed" audit rows in the real table; this checks the SQL and the end-to-end refusal.
func TestLoginThrottleOnPostgres(t *testing.T) {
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
	st := auth.NewPGStore(pool, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	svc, err := auth.NewService(st, auth.NewTokenIssuer([]byte("0123456789abcdef0123456789abcdef-test"), 15*time.Minute), 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	email := fmt.Sprintf("throttle-%d@example.com", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email) })
	if _, err := svc.Register(ctx, email, "a-long-enough-password", "T"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		_, _ = svc.Login(ctx, email, "wrong-password-xx")
	}
	_, err = svc.Login(ctx, email, "a-long-enough-password")
	if err == nil || err.Error() == "" {
		t.Fatal("the right password must be refused while throttled")
	}
	// Failures older than the window no longer count: age them and sign in again.
	if _, err := pool.Exec(ctx, `UPDATE audit_log SET created_at = now() - interval '1 hour' WHERE action = 'login_failed' AND user_id = (SELECT id FROM users WHERE email = $1)`, email); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, email, "a-long-enough-password"); err != nil {
		t.Fatalf("throttle must lift once failures age out: %v", err)
	}
}
