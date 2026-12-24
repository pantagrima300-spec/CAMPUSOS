// Package audit records security-relevant events. An event is an action name plus ids, never content:
// no document text, message body, answer or code is ever written here. Failure to record is not fatal to
// the request (the same rule the auth module already follows).
package audit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Func records one event for a user. uid may be empty for events with no user left (for example a deletion).
type Func func(ctx context.Context, uid, action string)

// Noop is the default for handlers that were not given a recorder (unit tests, optional wiring).
func Noop(context.Context, string, string) {}

// PG stores events in audit_log.
func PG(pool *pgxpool.Pool) Func {
	return func(ctx context.Context, uid, action string) {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `INSERT INTO audit_log (user_id, action) VALUES (NULLIF($1, '')::uuid, $2)`, uid, action)
	}
}

// Purge deletes audit rows older than keep and refresh tokens that expired more than tokenGrace ago. Tokens are
// kept briefly past expiry so reuse of a just-expired token is still recognised for what it is.
func Purge(ctx context.Context, pool *pgxpool.Pool, now time.Time, keep, tokenGrace time.Duration) (auditRows, tokenRows int64, err error) {
	a, err := pool.Exec(ctx, `DELETE FROM audit_log WHERE created_at < $1`, now.Add(-keep))
	if err != nil {
		return 0, 0, err
	}
	t, err := pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, now.Add(-tokenGrace))
	if err != nil {
		return a.RowsAffected(), 0, err
	}
	return a.RowsAffected(), t.RowsAffected(), nil
}
