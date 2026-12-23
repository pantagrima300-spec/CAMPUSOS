package planner

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore filters every statement by user_id; ids alone never address a row.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

const maxRows = 1000

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			return ErrBadSubject
		case "23505":
			return ErrDuplicate
		}
	}
	return err
}

// ---- topics ----

func (s *PGStore) TopicStates(ctx context.Context, uid, subjectID, rangeStart, rangeEnd string) ([]TopicState, error) {
	rows, err := s.pool.Query(ctx, `
SELECT t.id::text, t.subject_id::text, t.title, t.difficulty, t.estimated_minutes, t.status,
       to_char(t.last_studied_on,'YYYY-MM-DD'), (t.last_studied_on::timestamp AT TIME ZONE 'UTC'),
       sub.name, sub.colour,
       COALESCE((SELECT SUM(x.minutes) FROM study_sessions x WHERE x.topic_id = t.id AND x.user_id = t.user_id AND x.status = 'done'), 0)::int,
       COALESCE((SELECT SUM(x.minutes) FROM study_sessions x WHERE x.topic_id = t.id AND x.user_id = t.user_id AND x.status = 'planned'
                  AND x.on_date >= $3::date AND x.on_date < $4::date), 0)::int,
       COALESCE((SELECT SUM(x.minutes) FROM study_sessions x WHERE x.topic_id = t.id AND x.user_id = t.user_id AND x.status = 'planned'
                  AND NOT (x.on_date >= $3::date AND x.on_date < $4::date)), 0)::int,
       (SELECT MIN(a.due_at) FROM assignments a WHERE a.subject_id = t.subject_id AND a.user_id = t.user_id AND a.status <> 'done'),
       (SELECT MIN(e.starts_at) FROM exams e WHERE e.subject_id = t.subject_id AND e.user_id = t.user_id AND e.starts_at >= now())
  FROM topics t JOIN subjects sub ON sub.id = t.subject_id AND sub.user_id = t.user_id
 WHERE t.user_id = $1::uuid AND ($2 = '' OR t.subject_id = NULLIF($2,'')::uuid)
 ORDER BY lower(sub.name), t.sort_order, lower(t.title) LIMIT $5`, uid, subjectID, rangeStart, rangeEnd, maxRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopicState
	for rows.Next() {
		var t TopicState
		var diff int16
		var lastStr *string
		if err := rows.Scan(&t.ID, &t.SubjectID, &t.Title, &diff, &t.EstimatedMinutes, &t.Status, &lastStr, &t.LastStudied,
			&t.SubjectName, &t.SubjectColour, &t.StudiedMinutes, &t.PlannedInRange, &t.PlannedOutside, &t.NextDue, &t.NextExam); err != nil {
			return nil, err
		}
		t.Difficulty, t.LastStudiedOn = int(diff), lastStr
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateTopic(ctx context.Context, uid string, in TopicInput) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO topics (user_id, subject_id, title, difficulty, estimated_minutes, sort_order)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5,
		         COALESCE((SELECT MAX(sort_order) + 1 FROM topics WHERE user_id = $1::uuid AND subject_id = $2::uuid), 0))
		 RETURNING id::text`, uid, in.SubjectID, in.Title, in.Difficulty, in.EstimatedMinutes).Scan(&id)
	return id, mapErr(err)
}

func (s *PGStore) UpdateTopic(ctx context.Context, uid, id string, in TopicUpdate) error {
	tag, err := s.pool.Exec(ctx, `UPDATE topics SET title=$3, difficulty=$4, estimated_minutes=$5 WHERE id=$2::uuid AND user_id=$1::uuid`,
		uid, id, in.Title, in.Difficulty, in.EstimatedMinutes)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) SetTopicStatus(ctx context.Context, uid, id, status string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE topics SET status=$3 WHERE id=$2::uuid AND user_id=$1::uuid`, uid, id, status)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) DeleteTopic(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM topics WHERE id=$2::uuid AND user_id=$1::uuid`, uid, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ImportTopics inserts titles in one transaction; titles that already exist for the subject are skipped.
func (s *PGStore) ImportTopics(ctx context.Context, uid, subjectID string, titles []string) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var owned bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subjects WHERE id=$2::uuid AND user_id=$1::uuid)`, uid, subjectID).Scan(&owned); err != nil {
		return 0, err
	}
	if !owned {
		return 0, ErrNotFound
	}
	var next int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order) + 1, 0) FROM topics WHERE user_id=$1::uuid AND subject_id=$2::uuid`, uid, subjectID).Scan(&next); err != nil {
		return 0, err
	}
	created := 0
	for _, t := range titles {
		tag, err := tx.Exec(ctx,
			`INSERT INTO topics (user_id, subject_id, title, sort_order) VALUES ($1::uuid, $2::uuid, $3, $4) ON CONFLICT DO NOTHING`,
			uid, subjectID, t, next)
		if err != nil {
			return 0, mapErr(err)
		}
		if tag.RowsAffected() == 1 {
			created++
			next++
		}
	}
	return created, tx.Commit(ctx)
}

// ---- settings ----

func (s *PGStore) GetSettings(ctx context.Context, uid string) (SettingsDTO, bool, error) {
	out := SettingsDTO{MaxMinutesPerDay: DefaultSettings.MaxMinutesPerDay, SessionMinutes: DefaultSettings.SessionMinutes, BreakMinutes: DefaultSettings.BreakMinutes, Windows: []Window{}}
	configured := false
	err := s.pool.QueryRow(ctx, `SELECT max_minutes_per_day, session_minutes, break_minutes FROM planner_settings WHERE user_id=$1::uuid`, uid).
		Scan(&out.MaxMinutesPerDay, &out.SessionMinutes, &out.BreakMinutes)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, false, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT day_of_week, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI') FROM availability_windows WHERE user_id=$1::uuid ORDER BY day_of_week, start_time`, uid)
	if err != nil {
		return out, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var w Window
		var d int16
		if err := rows.Scan(&d, &w.StartTime, &w.EndTime); err != nil {
			return out, false, err
		}
		w.DayOfWeek = int(d)
		out.Windows = append(out.Windows, w)
		configured = true
	}
	return out, configured, rows.Err()
}

func (s *PGStore) PutSettings(ctx context.Context, uid string, in SettingsDTO) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO planner_settings (user_id, max_minutes_per_day, session_minutes, break_minutes) VALUES ($1::uuid, $2, $3, $4)
		 ON CONFLICT (user_id) DO UPDATE SET max_minutes_per_day=EXCLUDED.max_minutes_per_day, session_minutes=EXCLUDED.session_minutes, break_minutes=EXCLUDED.break_minutes`,
		uid, in.MaxMinutesPerDay, in.SessionMinutes, in.BreakMinutes); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM availability_windows WHERE user_id=$1::uuid`, uid); err != nil {
		return err
	}
	for _, w := range in.Windows {
		if _, err := tx.Exec(ctx, `INSERT INTO availability_windows (user_id, day_of_week, start_time, end_time) VALUES ($1::uuid, $2, $3::time, $4::time)`,
			uid, w.DayOfWeek, w.StartTime, w.EndTime); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit(ctx)
}

// ---- schedule inputs and sessions ----

func (s *PGStore) ClassIntervals(ctx context.Context, uid string) (map[int][]Interval, error) {
	rows, err := s.pool.Query(ctx, `SELECT day_of_week, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI') FROM timetable_slots WHERE user_id=$1::uuid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]Interval{}
	for rows.Next() {
		var d int16
		var a, b string
		if err := rows.Scan(&d, &a, &b); err != nil {
			return nil, err
		}
		st, _ := ParseHHMM(a)
		en, _ := ParseHHMM(b)
		out[int(d)] = append(out[int(d)], Interval{st, en})
	}
	return out, rows.Err()
}

const sessionCols = `x.id::text, x.topic_id::text, t.title, t.subject_id::text, sub.name, sub.colour,
       to_char(x.on_date,'YYYY-MM-DD'), to_char(x.start_time,'HH24:MI'), to_char(x.end_time,'HH24:MI'), x.minutes, x.status`

const sessionFrom = ` FROM study_sessions x
  JOIN topics t ON t.id = x.topic_id AND t.user_id = x.user_id
  JOIN subjects sub ON sub.id = t.subject_id AND sub.user_id = t.user_id`

func scanSession(r pgx.Row) (Session, error) {
	var s Session
	err := r.Scan(&s.ID, &s.TopicID, &s.TopicTitle, &s.SubjectID, &s.SubjectName, &s.SubjectColour, &s.OnDate, &s.StartTime, &s.EndTime, &s.Minutes, &s.Status)
	return s, err
}

func (s *PGStore) SessionsInRange(ctx context.Context, uid, start, end string) ([]Session, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+sessionCols+sessionFrom+` WHERE x.user_id=$1::uuid AND x.on_date >= $2::date AND x.on_date < $3::date ORDER BY x.on_date, x.start_time LIMIT $4`,
		uid, start, end, maxRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		v, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ReplacePlanned atomically swaps the planned (not done, not skipped) sessions of a date range.
func (s *PGStore) ReplacePlanned(ctx context.Context, uid, start, end string, placed []Placed) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM study_sessions WHERE user_id=$1::uuid AND status='planned' AND on_date >= $2::date AND on_date < $3::date`, uid, start, end); err != nil {
		return err
	}
	for _, p := range placed {
		if _, err := tx.Exec(ctx,
			`INSERT INTO study_sessions (user_id, topic_id, on_date, start_time, end_time, minutes) VALUES ($1::uuid, $2::uuid, $3::date, $4::time, $5::time, $6)`,
			uid, p.TopicID, p.Date, HHMM(p.Start), HHMM(p.End), p.Minutes()); err != nil {
			return mapErr(err)
		}
	}
	return tx.Commit(ctx)
}

// SetSessionStatus updates a session. Completing one also records that the topic was studied.
func (s *PGStore) SetSessionStatus(ctx context.Context, uid, id, status string) (Session, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var topicID, onDate string
	err = tx.QueryRow(ctx, `UPDATE study_sessions SET status=$3 WHERE id=$2::uuid AND user_id=$1::uuid RETURNING topic_id::text, to_char(on_date,'YYYY-MM-DD')`, uid, id, status).Scan(&topicID, &onDate)
	if err != nil {
		return Session{}, mapErr(err)
	}
	if status == "done" {
		if _, err := tx.Exec(ctx,
			`UPDATE topics SET last_studied_on = GREATEST(COALESCE(last_studied_on, $3::date), $3::date),
			        status = CASE WHEN status = 'not_started' THEN 'in_progress' ELSE status END
			  WHERE id=$2::uuid AND user_id=$1::uuid`, uid, topicID, onDate); err != nil {
			return Session{}, err
		}
	}
	out, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+sessionFrom+` WHERE x.id=$2::uuid AND x.user_id=$1::uuid`, uid, id))
	if err != nil {
		return Session{}, mapErr(err)
	}
	return out, tx.Commit(ctx)
}
