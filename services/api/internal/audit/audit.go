package audit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Func func(ctx context.Context, uid, action string)

func Noop(context.Context, string, string) {}

func PG(pool *pgxpool.Pool) Func {
	return func(ctx context.Context, uid, action string) {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `INSERT INTO audit_log (user_id, action) VALUES (NULLIF($1, '')::uuid, $2)`, uid, action)
	}
}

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
