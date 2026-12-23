package insights

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store loads the raw aggregates. Every statement filters by user_id.
type Store interface {
	Snapshot(ctx context.Context, uid string, now time.Time) (Snapshot, error)
	CountAIUses(ctx context.Context, uid string, since time.Time) (int, error)
	RecordAIUse(ctx context.Context, uid string) error
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

const lookback = 180 * 24 * time.Hour

func (s *PGStore) Snapshot(ctx context.Context, uid string, now time.Time) (Snapshot, error) {
	snap := Snapshot{FailedVerdicts: map[string]int{}}
	recentFrom := now.AddDate(0, 0, -RecentDays)
	from := now.Add(-lookback)

	rows, err := s.pool.Query(ctx, `
WITH q AS (
  SELECT id, subject_id, topic_id, CASE WHEN topic_id IS NULL THEN coalesce(unit, '') ELSE '' END AS unit_key
    FROM questions WHERE user_id = $1::uuid)
SELECT s.id::text, s.name, s.colour, coalesce(q.topic_id::text, ''), coalesce(t.title, nullif(q.unit_key, ''), 'General'),
       count(DISTINCT q.id)::int,
       count(a.id)::int, (count(a.id) FILTER (WHERE a.is_correct))::int,
       (count(a.id) FILTER (WHERE a.created_at >= $2))::int, (count(a.id) FILTER (WHERE a.created_at >= $2 AND a.is_correct))::int,
       (count(a.id) FILTER (WHERE a.created_at < $2))::int, (count(a.id) FILTER (WHERE a.created_at < $2 AND a.is_correct))::int,
       max(a.created_at),
       (percentile_cont(0.5) WITHIN GROUP (ORDER BY a.seconds) FILTER (WHERE a.seconds IS NOT NULL))::float8
  FROM q
  JOIN subjects s ON s.id = q.subject_id AND s.user_id = $1::uuid
  LEFT JOIN topics t ON t.id = q.topic_id AND t.user_id = $1::uuid
  LEFT JOIN question_attempts a ON a.question_id = q.id AND a.user_id = $1::uuid AND a.created_at >= $3
 GROUP BY s.id, s.name, s.colour, q.topic_id, t.title, q.unit_key`, uid, recentFrom, from)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var r SkillRow
		if err := rows.Scan(&r.SubjectID, &r.SubjectName, &r.SubjectColour, &r.TopicID, &r.Name, &r.Questions,
			&r.Attempts, &r.Correct, &r.RecentAttempts, &r.RecentCorrect, &r.PriorAttempts, &r.PriorCorrect, &r.LastAt, &r.MedianSeconds); err != nil {
			rows.Close()
			return snap, err
		}
		snap.Skills = append(snap.Skills, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return snap, err
	}

	trows, err := s.pool.Query(ctx, `SELECT id::text, subject_id::text, title, status, difficulty, estimated_minutes, sort_order FROM topics WHERE user_id = $1::uuid`, uid)
	if err != nil {
		return snap, err
	}
	for trows.Next() {
		var t TopicRow
		if err := trows.Scan(&t.ID, &t.SubjectID, &t.Title, &t.Status, &t.Difficulty, &t.EstMinutes, &t.SortOrder); err != nil {
			trows.Close()
			return snap, err
		}
		snap.Topics = append(snap.Topics, t)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return snap, err
	}

	erows, err := s.pool.Query(ctx, `
SELECT e.id::text, e.subject_id::text, s.name, e.title, e.kind, e.starts_at, e.max_marks::float8, e.marks_obtained::float8
  FROM exams e JOIN subjects s ON s.id = e.subject_id AND s.user_id = e.user_id
 WHERE e.user_id = $1::uuid AND e.starts_at > $2 ORDER BY e.starts_at`, uid, now.AddDate(-1, 0, 0))
	if err != nil {
		return snap, err
	}
	for erows.Next() {
		var e ExamRow
		if err := erows.Scan(&e.ID, &e.SubjectID, &e.SubjectName, &e.Title, &e.Kind, &e.StartsAt, &e.MaxMarks, &e.MarksObtained); err != nil {
			erows.Close()
			return snap, err
		}
		snap.Exams = append(snap.Exams, e)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return snap, err
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if err := s.pool.QueryRow(ctx, `
SELECT (count(*) FILTER (WHERE status = 'done'))::int, (count(*) FILTER (WHERE status = 'skipped'))::int, (count(*) FILTER (WHERE status = 'planned'))::int
  FROM study_sessions WHERE user_id = $1::uuid AND on_date >= $2::date AND on_date < $3::date`, uid, today.AddDate(0, 0, -RecentDays), today).
		Scan(&snap.Study.Done, &snap.Study.Skipped, &snap.Study.Missed); err != nil {
		return snap, err
	}

	crows, err := s.pool.Query(ctx, `
SELECT p.id::text, p.title, count(s.id)::int, coalesce(bool_or(s.verdict = 'accepted'), false),
       coalesce((array_agg(s.verdict ORDER BY s.created_at DESC))[1], ''), max(s.created_at)
  FROM coding_problems p
  LEFT JOIN coding_submissions s ON s.problem_id = p.id AND s.user_id = p.user_id AND s.kind = 'submit' AND s.status = 'done' AND s.verdict <> 'internal_error'
 WHERE p.user_id = $1::uuid GROUP BY p.id, p.title`, uid)
	if err != nil {
		return snap, err
	}
	for crows.Next() {
		var c CodingRow
		if err := crows.Scan(&c.ProblemID, &c.Title, &c.Attempts, &c.Solved, &c.LastVerdict, &c.LastAt); err != nil {
			crows.Close()
			return snap, err
		}
		snap.Coding = append(snap.Coding, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return snap, err
	}

	vrows, err := s.pool.Query(ctx, `
SELECT verdict, count(*)::int FROM coding_submissions
 WHERE user_id = $1::uuid AND kind = 'submit' AND status = 'done' AND verdict <> 'internal_error' GROUP BY verdict`, uid)
	if err != nil {
		return snap, err
	}
	defer vrows.Close()
	for vrows.Next() {
		var v string
		var n int
		if err := vrows.Scan(&v, &n); err != nil {
			return snap, err
		}
		if v == "accepted" {
			snap.AcceptedSubmissions = n
		} else {
			snap.FailedVerdicts[v] = n
		}
	}
	return snap, vrows.Err()
}

func (s *PGStore) CountAIUses(ctx context.Context, uid string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM insights_ai_uses WHERE user_id = $1::uuid AND created_at >= $2`, uid, since).Scan(&n)
	return n, err
}

func (s *PGStore) RecordAIUse(ctx context.Context, uid string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO insights_ai_uses (user_id) VALUES ($1::uuid)`, uid)
	return err
}
