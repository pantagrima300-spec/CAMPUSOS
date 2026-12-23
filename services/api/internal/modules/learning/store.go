package learning

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads the raw rows the profile is computed from. Every statement filters by user_id.
type Store interface {
	Load(ctx context.Context, uid string, now time.Time) (Inputs, error)
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) Load(ctx context.Context, uid string, now time.Time) (Inputs, error) {
	in := Inputs{Now: now, Answers: map[string]int{}}
	since := now.AddDate(0, 0, -WindowDays)

	rows, err := s.pool.Query(ctx, `
SELECT s.id::text, s.name,
       count(t.id) FILTER (WHERE t.status = 'done'),
       count(t.id) FILTER (WHERE t.status = 'in_progress'),
       count(t.id) FILTER (WHERE t.status = 'not_started'),
       COALESCE(p.attempts, 0), COALESCE(p.correct, 0)
  FROM subjects s
  LEFT JOIN topics t ON t.subject_id = s.id AND t.user_id = s.user_id
  LEFT JOIN (SELECT q.subject_id, count(*) AS attempts, count(*) FILTER (WHERE a.is_correct) AS correct
               FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id
              WHERE a.user_id = $1::uuid AND a.created_at >= $2
              GROUP BY q.subject_id) p ON p.subject_id = s.id
 WHERE s.user_id = $1::uuid
 GROUP BY s.id, s.name, s.semester, p.attempts, p.correct
 ORDER BY s.semester DESC, s.name`, uid, since)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var r SubjectRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Done, &r.InProgress, &r.NotStarted, &r.Attempts, &r.Correct); err != nil {
			rows.Close()
			return in, err
		}
		in.Subjects = append(in.Subjects, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	rows, err = s.pool.Query(ctx, `
SELECT to_char((created_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD'), count(*)
  FROM question_attempts WHERE user_id = $1::uuid AND created_at >= $2 GROUP BY 1`, uid, since)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var d string
		var n int
		if err := rows.Scan(&d, &n); err != nil {
			rows.Close()
			return in, err
		}
		in.Answers[d] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	rows, err = s.pool.Query(ctx, `SELECT on_date, status, minutes FROM study_sessions WHERE user_id = $1::uuid AND on_date >= $2::date`, uid, since)
	if err != nil {
		return in, err
	}
	for rows.Next() {
		var r SessionRow
		if err := rows.Scan(&r.Date, &r.Status, &r.Minutes); err != nil {
			rows.Close()
			return in, err
		}
		in.Sessions = append(in.Sessions, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return in, err
	}

	err = s.pool.QueryRow(ctx, `
SELECT count(*) FROM topics WHERE user_id = $1::uuid AND status = 'in_progress'
   AND (last_studied_on IS NULL OR last_studied_on <= ($2::timestamptz)::date - $3::int)`, uid, now, StaleDays).Scan(&in.Stale)
	return in, err
}
