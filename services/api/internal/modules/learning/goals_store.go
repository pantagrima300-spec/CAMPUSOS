package learning

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GoalStore persists goals and measures their progress. Every statement filters by user_id.
type GoalStore interface {
	List(ctx context.Context, uid string) ([]Goal, error)
	// SubjectTopics returns how many topics the subject has; found is false when it is not the user's subject.
	SubjectTopics(ctx context.Context, uid, subjectID string) (n int, found bool, err error)
	// Create stores the goal unless the user already has MaxGoals; ok is false in that case.
	Create(ctx context.Context, uid string, g Goal) (out Goal, ok bool, err error)
	Get(ctx context.Context, uid, id string) (Goal, bool, error)
	Update(ctx context.Context, uid, id, title string, target int, due string) (Goal, bool, error)
	Delete(ctx context.Context, uid, id string) (bool, error)
	// Progress measures one goal from the student's own rows, as defined in GoalKinds.
	Progress(ctx context.Context, uid string, g Goal) (int, error)
}

type PGGoals struct{ pool *pgxpool.Pool }

func NewPGGoals(pool *pgxpool.Pool) *PGGoals { return &PGGoals{pool: pool} }

const goalCols = `g.id::text, g.kind, g.subject_id::text, COALESCE(s.name, ''), g.title, g.target,
       to_char(g.start_date, 'YYYY-MM-DD'), to_char(g.due_date, 'YYYY-MM-DD')`
const goalFrom = ` FROM learning_goals g LEFT JOIN subjects s ON s.id = g.subject_id AND s.user_id = g.user_id`

func scanGoal(row pgx.Row) (Goal, error) {
	var g Goal
	err := row.Scan(&g.ID, &g.Kind, &g.SubjectID, &g.SubjectName, &g.Title, &g.Target, &g.StartDate, &g.DueDate)
	return g, err
}

func (s *PGGoals) List(ctx context.Context, uid string) ([]Goal, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+goalCols+goalFrom+` WHERE g.user_id = $1::uuid ORDER BY g.due_date, g.created_at, g.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *PGGoals) SubjectTopics(ctx context.Context, uid, subjectID string) (int, bool, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM topics t WHERE t.user_id = s.user_id AND t.subject_id = s.id)
  FROM subjects s WHERE s.id = $2::uuid AND s.user_id = $1::uuid`, uid, subjectID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return n, err == nil, err
}

func (s *PGGoals) Create(ctx context.Context, uid string, g Goal) (Goal, bool, error) {
	var id string
	// The count check and the insert are one statement, so two quick requests cannot slip past the limit.
	err := s.pool.QueryRow(ctx, `
INSERT INTO learning_goals (user_id, kind, subject_id, title, target, start_date, due_date)
SELECT $1::uuid, $2, $3::uuid, $4, $5, $6::date, $7::date
 WHERE (SELECT count(*) FROM learning_goals WHERE user_id = $1::uuid) < $8
RETURNING id::text`, uid, g.Kind, g.SubjectID, g.Title, g.Target, g.StartDate, g.DueDate, MaxGoals).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Goal{}, false, nil
	}
	if err != nil {
		return Goal{}, false, err
	}
	out, _, err := s.Get(ctx, uid, id)
	return out, true, err
}

func (s *PGGoals) Get(ctx context.Context, uid, id string) (Goal, bool, error) {
	g, err := scanGoal(s.pool.QueryRow(ctx, `SELECT `+goalCols+goalFrom+` WHERE g.id = $2::uuid AND g.user_id = $1::uuid`, uid, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Goal{}, false, nil
	}
	return g, err == nil, err
}

func (s *PGGoals) Update(ctx context.Context, uid, id, title string, target int, due string) (Goal, bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE learning_goals SET title = $3, target = $4, due_date = $5::date WHERE id = $2::uuid AND user_id = $1::uuid`, uid, id, title, target, due)
	if err != nil || tag.RowsAffected() == 0 {
		return Goal{}, false, err
	}
	return s.Get(ctx, uid, id)
}

func (s *PGGoals) Delete(ctx context.Context, uid, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM learning_goals WHERE id = $2::uuid AND user_id = $1::uuid`, uid, id)
	return err == nil && tag.RowsAffected() > 0, err
}

func (s *PGGoals) Progress(ctx context.Context, uid string, g Goal) (int, error) {
	var n int
	var err error
	switch g.Kind {
	case KindTopicsDone:
		err = s.pool.QueryRow(ctx, `SELECT count(*) FROM topics WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'done'`, uid, *g.SubjectID).Scan(&n)
	case KindPracticeDays:
		err = s.pool.QueryRow(ctx, `
SELECT count(DISTINCT (created_at AT TIME ZONE 'UTC')::date) FROM question_attempts
 WHERE user_id = $1::uuid AND (created_at AT TIME ZONE 'UTC')::date BETWEEN $2::date AND $3::date`, uid, g.StartDate, g.DueDate).Scan(&n)
	case KindStudyMinutes:
		err = s.pool.QueryRow(ctx, `
SELECT COALESCE(sum(minutes), 0)::int FROM study_sessions
 WHERE user_id = $1::uuid AND status = 'done' AND on_date BETWEEN $2::date AND $3::date`, uid, g.StartDate, g.DueDate).Scan(&n)
	}
	return n, err
}
