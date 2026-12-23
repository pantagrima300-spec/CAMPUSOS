package optimisation

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

// PGStore filters every statement by user_id (except the runner's own bookkeeping by id, which only ever
// receives ids this process created).
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) Create(ctx context.Context, uid, name string, cfg optlab.Config) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('optlab:' || $1))`, uid); err != nil {
		return "", err
	}
	var total, active int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int, (count(*) FILTER (WHERE status IN ('queued','running')))::int FROM optlab_experiments WHERE user_id = $1::uuid`, uid).Scan(&total, &active); err != nil {
		return "", err
	}
	if active > 0 {
		return "", ErrBusy
	}
	if total >= MaxStored {
		return "", ErrFull
	}
	b, _ := json.Marshal(cfg)
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO optlab_experiments (user_id, name, config, status) VALUES ($1::uuid, $2, $3::jsonb, 'queued') RETURNING id::text`, uid, name, string(b)).Scan(&id); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (s *PGStore) Get(ctx context.Context, uid, id string) (Experiment, error) {
	var e Experiment
	var cfg, rep, meta []byte
	err := s.pool.QueryRow(ctx, `
SELECT id::text, name, status, error, config, report, meta, created_at, started_at, finished_at
  FROM optlab_experiments WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id).
		Scan(&e.ID, &e.Name, &e.Status, &e.Error, &cfg, &rep, &meta, &e.CreatedAt, &e.StartedAt, &e.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	_ = json.Unmarshal(cfg, &e.Config)
	if rep != nil {
		e.Report = new(optlab.Report)
		if err := json.Unmarshal(rep, e.Report); err != nil {
			return e, err
		}
	}
	if meta != nil {
		e.Meta = new(Meta)
		_ = json.Unmarshal(meta, e.Meta)
	}
	return e, nil
}

func (s *PGStore) List(ctx context.Context, uid string) ([]Summary, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id::text, name, status, config, created_at, finished_at, meta->>'best_algorithm'
  FROM optlab_experiments WHERE user_id = $1::uuid ORDER BY created_at DESC LIMIT $2`, uid, MaxStored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		var cfg []byte
		if err := rows.Scan(&x.ID, &x.Name, &x.Status, &cfg, &x.CreatedAt, &x.FinishedAt, &x.BestAlgorithm); err != nil {
			return nil, err
		}
		var c optlab.Config
		_ = json.Unmarshal(cfg, &c)
		x.Workload, x.Algorithms, x.Instances, x.Repeats, x.Evaluations = c.Workload, c.Algorithms, c.Instances, c.Repeats, c.Evaluation
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *PGStore) Delete(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM optlab_experiments WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) MarkRunning(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE optlab_experiments SET status = 'running', started_at = now() WHERE id = $1::uuid AND status = 'queued'`, id)
	return err
}

func (s *PGStore) Finish(ctx context.Context, id string, r optlab.Report, m Meta) error {
	rb, _ := json.Marshal(r)
	mb, _ := json.Marshal(m)
	_, err := s.pool.Exec(ctx, `UPDATE optlab_experiments SET status = 'done', report = $2::jsonb, meta = $3::jsonb, finished_at = now() WHERE id = $1::uuid AND status = 'running'`, id, string(rb), string(mb))
	return err
}

func (s *PGStore) Fail(ctx context.Context, id, msg string) error {
	_, err := s.pool.Exec(ctx, `UPDATE optlab_experiments SET status = 'failed', error = $2, finished_at = now() WHERE id = $1::uuid AND status IN ('queued','running')`, id, msg)
	return err
}

// FailStale marks experiments left queued or running by a previous process as failed.
func (s *PGStore) FailStale(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE optlab_experiments SET status = 'failed', error = 'The server restarted before this experiment finished. Run it again.', finished_at = now() WHERE status IN ('queued','running')`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
