package coding

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore filters every student-facing statement by user_id; ids alone never address a row.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

const lease = 2 * time.Minute

// ---- problems ----

func (s *PGStore) ListProblems(ctx context.Context, uid string) ([]Problem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT p.id::text, p.title, p.statement, p.difficulty, p.time_limit_ms, p.memory_mb, p.created_at,
       (SELECT count(*) FROM coding_tests t WHERE t.problem_id = p.id AND t.user_id = p.user_id)::int,
       (SELECT count(*) FROM coding_submissions x WHERE x.problem_id = p.id AND x.user_id = p.user_id AND x.kind = 'submit')::int,
       EXISTS (SELECT 1 FROM coding_submissions x WHERE x.problem_id = p.id AND x.user_id = p.user_id AND x.verdict = 'accepted')
  FROM coding_problems p WHERE p.user_id = $1::uuid ORDER BY p.created_at DESC LIMIT 200`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Problem{}
	for rows.Next() {
		var p Problem
		var d int16
		if err := rows.Scan(&p.ID, &p.Title, &p.Statement, &d, &p.TimeLimitMS, &p.MemoryMB, &p.CreatedAt, &p.TestCount, &p.Attempts, &p.Solved); err != nil {
			return nil, err
		}
		p.Difficulty, p.Tests = int(d), []Test{}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) GetProblem(ctx context.Context, uid, id string) (Problem, error) {
	var p Problem
	var d int16
	err := s.pool.QueryRow(ctx, `
SELECT p.id::text, p.title, p.statement, p.difficulty, p.time_limit_ms, p.memory_mb, p.created_at,
       (SELECT count(*) FROM coding_submissions x WHERE x.problem_id = p.id AND x.user_id = p.user_id AND x.kind = 'submit')::int,
       EXISTS (SELECT 1 FROM coding_submissions x WHERE x.problem_id = p.id AND x.user_id = p.user_id AND x.verdict = 'accepted')
  FROM coding_problems p WHERE p.user_id = $1::uuid AND p.id = $2::uuid`, uid, id).
		Scan(&p.ID, &p.Title, &p.Statement, &d, &p.TimeLimitMS, &p.MemoryMB, &p.CreatedAt, &p.Attempts, &p.Solved)
	if err != nil {
		return p, mapErr(err)
	}
	p.Difficulty = int(d)
	rows, err := s.pool.Query(ctx, `SELECT id::text, position, input, expected_output FROM coding_tests WHERE problem_id = $1::uuid AND user_id = $2::uuid ORDER BY position`, id, uid)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	p.Tests = []Test{}
	for rows.Next() {
		var t Test
		var pos int16
		if err := rows.Scan(&t.ID, &pos, &t.Input, &t.ExpectedOutput); err != nil {
			return p, err
		}
		t.Position = int(pos)
		p.Tests = append(p.Tests, t)
	}
	p.TestCount = len(p.Tests)
	return p, rows.Err()
}

func insertTests(ctx context.Context, tx pgx.Tx, uid, pid string, tests []TestInput) error {
	for i, t := range tests {
		if _, err := tx.Exec(ctx, `INSERT INTO coding_tests (problem_id, user_id, position, input, expected_output) VALUES ($1::uuid,$2::uuid,$3,$4,$5)`, pid, uid, i+1, t.Input, t.ExpectedOutput); err != nil {
			return err
		}
	}
	return nil
}

func (s *PGStore) CreateProblem(ctx context.Context, uid string, in ProblemInput) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('coding_problems:' || $1))`, uid); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM coding_problems WHERE user_id = $1::uuid`, uid).Scan(&n); err != nil {
		return "", err
	}
	if n >= MaxProblems {
		return "", ErrProblemLimit
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO coding_problems (user_id, title, statement, difficulty, time_limit_ms, memory_mb) VALUES ($1::uuid,$2,$3,$4,$5,$6) RETURNING id::text`,
		uid, in.Title, in.Statement, in.Difficulty, in.TimeLimitMS, in.MemoryMB).Scan(&id); err != nil {
		return "", err
	}
	if err := insertTests(ctx, tx, uid, id, in.Tests); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (s *PGStore) UpdateProblem(ctx context.Context, uid, id string, in ProblemInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE coding_problems SET title=$3, statement=$4, difficulty=$5, time_limit_ms=$6, memory_mb=$7 WHERE user_id=$1::uuid AND id=$2::uuid`,
		uid, id, in.Title, in.Statement, in.Difficulty, in.TimeLimitMS, in.MemoryMB)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM coding_tests WHERE problem_id = $1::uuid AND user_id = $2::uuid`, id, uid); err != nil {
		return err
	}
	if err := insertTests(ctx, tx, uid, id, in.Tests); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) DeleteProblem(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM coding_problems WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- submissions ----

func (s *PGStore) Enqueue(ctx context.Context, uid string, n NewSubmission, maxQueued, dailyLimit int) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// One writer per student at a time, so the limits below cannot be raced past.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('coding_submit:' || $1))`, uid); err != nil {
		return "", err
	}
	var waiting, today int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status <> 'done')::int, count(*) FILTER (WHERE created_at > now() - interval '24 hours')::int
	  FROM coding_submissions WHERE user_id = $1::uuid`, uid).Scan(&waiting, &today); err != nil {
		return "", err
	}
	if waiting >= maxQueued {
		return "", ErrTooManyQueued
	}
	if today >= dailyLimit {
		return "", ErrDailyLimit
	}
	var id string
	if n.Kind == "submit" {
		err = tx.QueryRow(ctx, `
INSERT INTO coding_submissions (user_id, problem_id, problem_title, kind, language, source, total)
SELECT $1::uuid, p.id, p.title, 'submit', $3, $4, (SELECT count(*) FROM coding_tests t WHERE t.problem_id = p.id AND t.user_id = p.user_id)
  FROM coding_problems p WHERE p.user_id = $1::uuid AND p.id = $2::uuid
RETURNING id::text`, uid, n.ProblemID, n.Language, n.Source).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO coding_submissions (user_id, kind, language, source, stdin, total) VALUES ($1::uuid, 'run', $2, $3, $4, 1) RETURNING id::text`,
			uid, n.Language, n.Source, n.Stdin).Scan(&id)
	}
	if err != nil {
		return "", mapErr(err)
	}
	return id, tx.Commit(ctx)
}

const submissionCols = `s.id::text, s.kind, s.problem_id::text, s.problem_title, s.language, s.source, s.stdin, s.status, s.verdict, s.passed, s.total, s.max_time_ms, s.error, s.created_at, s.finished_at`

func scanSubmission(row pgx.Row) (Submission, error) {
	var x Submission
	err := row.Scan(&x.ID, &x.Kind, &x.ProblemID, &x.ProblemTitle, &x.Language, &x.Source, &x.Stdin, &x.Status, &x.Verdict, &x.Passed, &x.Total, &x.MaxTimeMS, &x.Error, &x.CreatedAt, &x.FinishedAt)
	x.Results = []Result{}
	return x, err
}

func (s *PGStore) ListSubmissions(ctx context.Context, uid, problemID string, limit int) ([]Submission, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+submissionCols+` FROM coding_submissions s
	 WHERE s.user_id = $1::uuid AND ($2 = '' OR s.problem_id = NULLIF($2,'')::uuid) ORDER BY s.created_at DESC LIMIT $3`, uid, problemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Submission{}
	for rows.Next() {
		x, err := scanSubmission(rows)
		if err != nil {
			return nil, err
		}
		x.Source, x.Stdin = "", "" // list views stay small; the detail view has both
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *PGStore) GetSubmission(ctx context.Context, uid, id string) (Submission, error) {
	x, err := scanSubmission(s.pool.QueryRow(ctx, `SELECT `+submissionCols+` FROM coding_submissions s WHERE s.user_id = $1::uuid AND s.id = $2::uuid`, uid, id))
	if err != nil {
		return x, mapErr(err)
	}
	rows, err := s.pool.Query(ctx, `SELECT position, verdict, time_ms, stdout, stderr, input, expected FROM coding_results WHERE submission_id = $1::uuid AND user_id = $2::uuid ORDER BY position`, id, uid)
	if err != nil {
		return x, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Result
		var pos int16
		if err := rows.Scan(&pos, &r.Verdict, &r.TimeMS, &r.Stdout, &r.Stderr, &r.Input, &r.Expected); err != nil {
			return x, err
		}
		r.Position = int(pos)
		x.Results = append(x.Results, r)
	}
	return x, rows.Err()
}

func (s *PGStore) DeleteSubmission(ctx context.Context, uid, id string) error {
	var status string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM coding_submissions WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id).Scan(&status); err != nil {
		return mapErr(err)
	}
	if status != "done" {
		return ErrNotFinished
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM coding_submissions WHERE user_id = $1::uuid AND id = $2::uuid AND status = 'done'`, uid, id)
	return err
}

// ---- worker side ----

const maxAttempts = 3

// Claim takes the oldest queued submission, or one whose worker stopped heartbeating. A submission that has
// already been tried maxAttempts times is closed with an internal error instead of being retried forever.
func (s *PGStore) Claim(ctx context.Context) (*Job, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id, uid string
	var attempts int16
	err = tx.QueryRow(ctx, `
SELECT id::text, user_id::text, attempts FROM coding_submissions
 WHERE status = 'queued' OR (status = 'running' AND locked_until < now())
 ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &uid, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if attempts >= maxAttempts {
		_, err := tx.Exec(ctx, `UPDATE coding_submissions SET status='done', verdict='internal_error', error='The judge could not finish this submission after several tries. Please submit again.', finished_at=now(), locked_until=NULL WHERE id=$1::uuid`, id)
		if err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	j := &Job{ID: id, UserID: uid}
	var problemID *string
	if err := tx.QueryRow(ctx, `
UPDATE coding_submissions SET status='running', attempts = attempts + 1, started_at = COALESCE(started_at, now()), locked_until = now() + $2::interval
 WHERE id = $1::uuid RETURNING kind, problem_id::text, language, source, stdin`, id, fmt.Sprintf("%d seconds", int(lease.Seconds()))).
		Scan(&j.Kind, &problemID, &j.Language, &j.Source, &j.Stdin); err != nil {
		return nil, err
	}
	if j.Kind == "run" {
		j.TimeLimitMS, j.MemoryMB = DefaultRunLimit, DefaultRunMem
	} else {
		// The problem may have been deleted since it was submitted: close the submission rather than guess.
		if problemID == nil {
			if _, err := tx.Exec(ctx, `UPDATE coding_submissions SET status='done', verdict='internal_error', error='The problem was deleted before this submission could be judged.', finished_at=now(), locked_until=NULL WHERE id=$1::uuid`, id); err != nil {
				return nil, err
			}
			return nil, tx.Commit(ctx)
		}
		if err := tx.QueryRow(ctx, `SELECT time_limit_ms, memory_mb FROM coding_problems WHERE id = $1::uuid AND user_id = $2::uuid`, *problemID, uid).Scan(&j.TimeLimitMS, &j.MemoryMB); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `SELECT id::text, position, input, expected_output FROM coding_tests WHERE problem_id = $1::uuid AND user_id = $2::uuid ORDER BY position`, *problemID, uid)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var t Test
			var pos int16
			if err := rows.Scan(&t.ID, &pos, &t.Input, &t.ExpectedOutput); err != nil {
				rows.Close()
				return nil, err
			}
			t.Position = int(pos)
			j.Tests = append(j.Tests, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return j, tx.Commit(ctx)
}

func (s *PGStore) Heartbeat(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE coding_submissions SET locked_until = now() + $2::interval WHERE id = $1::uuid AND status = 'running'`, id, fmt.Sprintf("%d seconds", int(lease.Seconds())))
	return err
}

// Release puts a running submission back in the queue (after an infrastructure failure).
func (s *PGStore) Release(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE coding_submissions SET status='queued', locked_until=NULL WHERE id = $1::uuid AND status = 'running'`, id)
	return err
}

func (s *PGStore) Finish(ctx context.Context, job *Job, f Final) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `
UPDATE coding_submissions SET status='done', verdict=$2, passed=$3, total=$4, max_time_ms=$5, error=NULLIF($6,''), finished_at=now(), locked_until=NULL
 WHERE id = $1::uuid AND status = 'running'`, job.ID, f.Verdict, f.Passed, f.Total, f.MaxTimeMS, f.Error)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil // the submission was deleted or finished by another worker
	}
	for _, r := range f.Results {
		if _, err := tx.Exec(ctx, `INSERT INTO coding_results (submission_id, user_id, position, verdict, time_ms, stdout, stderr, input, expected) VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT DO NOTHING`, job.ID, job.UserID, r.Position, r.Verdict, r.TimeMS, r.Stdout, r.Stderr, r.Input, r.Expected); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
