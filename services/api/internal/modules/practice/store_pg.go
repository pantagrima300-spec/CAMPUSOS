package practice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore filters every statement by user_id; ids alone never address a row.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			return ErrBadReference
		case "23505":
			return ErrAlreadyAnswer
		}
	}
	return err
}

const questionCols = `q.id::text, q.subject_id::text, sub.name, sub.colour, q.topic_id::text, q.unit, q.kind, q.prompt, q.difficulty,
       q.source_kind, q.source_year, q.source_label, q.explanation, q.model_answer, q.numeric_answer, q.numeric_tolerance, q.tags, q.created_at,
       q.marks, q.estimated_minutes, q.hints,
       EXISTS (SELECT 1 FROM question_bookmarks b WHERE b.question_id = q.id AND b.user_id = q.user_id),
       (SELECT count(*) FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id)::int,
       (SELECT count(*) FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id AND a.is_correct)::int,
       (SELECT a.is_correct FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1)`

const questionFrom = ` FROM questions q JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id `

type scanner interface{ Scan(dest ...any) error }

func scanQuestion(row scanner) (Question, error) {
	var q Question
	var diff int16
	var year, marks, minutes *int16
	err := row.Scan(&q.ID, &q.SubjectID, &q.SubjectName, &q.SubjectColour, &q.TopicID, &q.Unit, &q.Kind, &q.Prompt, &diff,
		&q.SourceKind, &year, &q.SourceLabel, &q.Explanation, &q.ModelAnswer, &q.NumericAnswer, &q.NumericTolerance, &q.Tags, &q.CreatedAt,
		&marks, &minutes, &q.Hints,
		&q.Bookmarked, &q.Attempts, &q.Correct, &q.LastCorrect)
	q.Difficulty = int(diff)
	q.finish(year, marks, minutes)
	return q, err
}

// attachOptions loads options for the given questions in one query.
func (s *PGStore) attachOptions(ctx context.Context, uid string, qs []Question) error {
	if len(qs) == 0 {
		return nil
	}
	ids := make([]string, len(qs))
	idx := map[string]int{}
	for i, q := range qs {
		ids[i] = q.ID
		idx[q.ID] = i
	}
	rows, err := s.pool.Query(ctx, `SELECT question_id::text, id::text, body, is_correct FROM question_options
	 WHERE user_id = $1::uuid AND question_id = ANY($2::uuid[]) ORDER BY question_id, position`, uid, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var qid string
		var o Option
		if err := rows.Scan(&qid, &o.ID, &o.Body, &o.IsCorrect); err != nil {
			return err
		}
		qs[idx[qid]].Options = append(qs[idx[qid]].Options, o)
	}
	return rows.Err()
}

// questionWhere builds the WHERE clause for a filter. $1 is always the student's id.
func questionWhere(f QuestionFilter) (string, []any) {
	cl := []string{"q.user_id = $1::uuid"}
	var args []any
	add := func(sql string, v any) {
		args = append(args, v)
		cl = append(cl, strings.ReplaceAll(sql, "?", fmt.Sprintf("$%d", len(args)+1)))
	}
	if f.SubjectID != "" {
		add("q.subject_id = ?::uuid", f.SubjectID)
	}
	if f.TopicID != "" {
		add("q.topic_id = ?::uuid", f.TopicID)
	}
	if f.Unit != "" {
		add("lower(q.unit) = lower(?)", f.Unit)
	}
	if f.Kind != "" {
		add("q.kind = ?", f.Kind)
	}
	if f.Difficulty != 0 {
		add("q.difficulty = ?", f.Difficulty)
	}
	if f.SourceKind != "" {
		add("q.source_kind = ?", f.SourceKind)
	}
	if f.SourceYear != 0 {
		add("q.source_year = ?", f.SourceYear)
	}
	if f.Tag != "" {
		add("? = ANY (q.tags)", f.Tag)
	}
	if f.Bookmarked {
		cl = append(cl, "EXISTS (SELECT 1 FROM question_bookmarks b WHERE b.question_id = q.id AND b.user_id = q.user_id)")
	}
	if f.Collection != "" {
		add("EXISTS (SELECT 1 FROM question_collection_items ci WHERE ci.question_id = q.id AND ci.user_id = q.user_id AND ci.collection_id = ?::uuid)", f.Collection)
	}
	if f.NeedsRevision {
		cl = append(cl, "(SELECT a.is_correct FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1) = false")
	}
	if f.Query != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Query)
		add(`q.prompt ILIKE ? ESCAPE '\'`, "%"+esc+"%")
	}
	return strings.Join(cl, " AND "), args
}

func (s *PGStore) ListQuestions(ctx context.Context, uid string, f QuestionFilter, limit, offset int) ([]Question, int, error) {
	where, args := questionWhere(f)
	all := append([]any{uid}, args...)
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)`+questionFrom+`WHERE `+where, all...).Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(all)
	rows, err := s.pool.Query(ctx, `SELECT `+questionCols+questionFrom+`WHERE `+where+
		fmt.Sprintf(` ORDER BY q.created_at DESC, q.id LIMIT $%d OFFSET $%d`, n+1, n+2), append(all, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Question{}
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	return out, total, s.attachOptions(ctx, uid, out)
}

func (s *PGStore) GetQuestion(ctx context.Context, uid, id string) (Question, error) {
	q, err := scanQuestion(s.pool.QueryRow(ctx, `SELECT `+questionCols+questionFrom+`WHERE q.user_id = $1::uuid AND q.id = $2::uuid`, uid, id))
	if err != nil {
		return q, mapErr(err)
	}
	qs := []Question{q}
	if err := s.attachOptions(ctx, uid, qs); err != nil {
		return q, err
	}
	return qs[0], nil
}

func insertOptions(ctx context.Context, tx pgx.Tx, uid, qid string, opts []OptionInput) error {
	for i, o := range opts {
		if _, err := tx.Exec(ctx, `INSERT INTO question_options (question_id, user_id, position, body, is_correct) VALUES ($1::uuid,$2::uuid,$3,$4,$5)`,
			qid, uid, i+1, o.Body, o.IsCorrect); err != nil {
			return err
		}
	}
	return nil
}

func (s *PGStore) CreateQuestion(ctx context.Context, uid string, in QuestionInput) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Serialise bank-size checks per student so two concurrent creates cannot both pass the cap.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('practice_bank:' || $1))`, uid); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM questions WHERE user_id = $1::uuid`, uid).Scan(&n); err != nil {
		return "", err
	}
	if n >= MaxQuestions {
		return "", ErrBankFull
	}
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO questions (user_id, subject_id, topic_id, department_id, unit, kind, prompt, difficulty, source_kind, source_year, source_label,
                       explanation, model_answer, numeric_answer, numeric_tolerance, tags, marks, estimated_minutes, hints)
VALUES ($1::uuid, $2::uuid, $3::uuid, (SELECT department_id FROM workspaces WHERE user_id = $1::uuid), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
RETURNING id::text`, uid, in.SubjectID, in.TopicID, ptrIfSet(in.Unit), in.Kind, in.Prompt, in.Difficulty, in.SourceKind, in.SourceYear, ptrIfSet(in.SourceLabel),
		ptrIfSet(in.Explanation), ptrIfSet(in.ModelAnswer), in.NumericAnswer, in.NumericTolerance, in.Tags, in.Marks, in.EstimatedMinutes, hintsOrEmpty(in.Hints)).Scan(&id)
	if err != nil {
		return "", mapErr(err)
	}
	if err := insertOptions(ctx, tx, uid, id, in.Options); err != nil {
		return "", mapErr(err)
	}
	return id, tx.Commit(ctx)
}

func (s *PGStore) UpdateQuestion(ctx context.Context, uid, id string, in QuestionInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `
UPDATE questions SET subject_id=$3::uuid, topic_id=$4::uuid, unit=$5, kind=$6, prompt=$7, difficulty=$8, source_kind=$9, source_year=$10, source_label=$11,
       explanation=$12, model_answer=$13, numeric_answer=$14, numeric_tolerance=$15, tags=$16, marks=$17, estimated_minutes=$18, hints=$19
 WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id, in.SubjectID, in.TopicID, ptrIfSet(in.Unit), in.Kind, in.Prompt, in.Difficulty, in.SourceKind, in.SourceYear,
		ptrIfSet(in.SourceLabel), ptrIfSet(in.Explanation), ptrIfSet(in.ModelAnswer), in.NumericAnswer, in.NumericTolerance, in.Tags, in.Marks, in.EstimatedMinutes, hintsOrEmpty(in.Hints))
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM question_options WHERE question_id = $1::uuid AND user_id = $2::uuid`, id, uid); err != nil {
		return err
	}
	if err := insertOptions(ctx, tx, uid, id, in.Options); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *PGStore) DeleteQuestion(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM questions WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) SetBookmark(ctx context.Context, uid, id string, on bool) error {
	if on {
		tag, err := s.pool.Exec(ctx, `INSERT INTO question_bookmarks (user_id, question_id) SELECT $1::uuid, id FROM questions WHERE user_id = $1::uuid AND id = $2::uuid
		 ON CONFLICT DO NOTHING`, uid, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // missing question, or already bookmarked
			var ok bool
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE user_id = $1::uuid AND id = $2::uuid)`, uid, id).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrNotFound
			}
		}
		return nil
	}
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE user_id = $1::uuid AND id = $2::uuid)`, uid, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM question_bookmarks WHERE user_id = $1::uuid AND question_id = $2::uuid`, uid, id)
	return err
}

func (s *PGStore) Facets(ctx context.Context, uid string) (Facets, error) {
	f := Facets{Subjects: []SubjectFacet{}, Years: []int{}, Tags: []TagFacet{}}
	rows, err := s.pool.Query(ctx, `
SELECT sub.id::text, sub.name, sub.colour, COALESCE(q.unit, ''), count(*)::int
  FROM questions q JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id
 WHERE q.user_id = $1::uuid GROUP BY sub.id, sub.name, sub.colour, COALESCE(q.unit, '')
 ORDER BY lower(sub.name), COALESCE(q.unit, '')`, uid)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	at := map[string]int{}
	for rows.Next() {
		var id, name, colour, unit string
		var n int
		if err := rows.Scan(&id, &name, &colour, &unit, &n); err != nil {
			return f, err
		}
		i, ok := at[id]
		if !ok {
			f.Subjects = append(f.Subjects, SubjectFacet{SubjectID: id, Name: name, Colour: colour, Units: []UnitFacet{}})
			i = len(f.Subjects) - 1
			at[id] = i
		}
		f.Subjects[i].Total += n
		f.Total += n
		if unit != "" {
			f.Subjects[i].Units = append(f.Subjects[i].Units, UnitFacet{Name: unit, Count: n})
		}
	}
	if err := rows.Err(); err != nil {
		return f, err
	}
	rows.Close()
	yr, err := s.pool.Query(ctx, `SELECT DISTINCT source_year::int FROM questions WHERE user_id = $1::uuid AND source_year IS NOT NULL ORDER BY 1 DESC`, uid)
	if err != nil {
		return f, err
	}
	defer yr.Close()
	for yr.Next() {
		var y int
		if err := yr.Scan(&y); err != nil {
			return f, err
		}
		f.Years = append(f.Years, y)
	}
	if err := yr.Err(); err != nil {
		return f, err
	}
	yr.Close()
	tg, err := s.pool.Query(ctx, `SELECT t, count(*)::int FROM questions q, unnest(q.tags) t WHERE q.user_id = $1::uuid GROUP BY t ORDER BY count(*) DESC, t LIMIT 100`, uid)
	if err != nil {
		return f, err
	}
	defer tg.Close()
	for tg.Next() {
		var t TagFacet
		if err := tg.Scan(&t.Tag, &t.Count); err != nil {
			return f, err
		}
		f.Tags = append(f.Tags, t)
	}
	if err := tg.Err(); err != nil {
		return f, err
	}
	tg.Close()
	err = s.pool.QueryRow(ctx, `SELECT count(*)::int FROM questions q WHERE q.user_id = $1::uuid AND `+latestWrong, uid).Scan(&f.NeedsRevision)
	return f, err
}

// ---- sessions ----

func (s *PGStore) CreateSession(ctx context.Context, uid string, in SessionInput) (string, error) {
	where, args := questionWhere(in.filter())
	all := append([]any{uid}, args...)
	order := `random()`
	if in.Order == "needs_work" {
		// Questions you last got wrong first, then ones never tried, then ones you last got right.
		order = `(CASE WHEN EXISTS (SELECT 1 FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id) THEN
		            (CASE WHEN (SELECT a.is_correct FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1) THEN 2 ELSE 0 END)
		          ELSE 1 END), random()`
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	rows, err := tx.Query(ctx, `SELECT q.id::text`+questionFrom+`WHERE `+where+` ORDER BY `+order+fmt.Sprintf(` LIMIT $%d`, len(all)+1), append(all, in.Count)...)
	if err != nil {
		return "", err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", ErrNoMatch
	}
	fj, _ := json.Marshal(in)
	var sid string
	if err := tx.QueryRow(ctx, `INSERT INTO practice_sessions (user_id, filters, time_limit_seconds) VALUES ($1::uuid, $2::jsonb, $3) RETURNING id::text`, uid, string(fj), in.timeLimitSeconds()).Scan(&sid); err != nil {
		return "", err
	}
	for i, qid := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO practice_session_questions (session_id, user_id, position, question_id) VALUES ($1::uuid,$2::uuid,$3,$4::uuid)`, sid, uid, i+1, qid); err != nil {
			return "", mapErr(err)
		}
	}
	return sid, tx.Commit(ctx)
}

func (s *PGStore) GetSession(ctx context.Context, uid, id string) (SessionData, error) {
	var d SessionData
	var fj []byte
	err := s.pool.QueryRow(ctx, `SELECT id::text, status, created_at, completed_at, filters, time_limit_seconds FROM practice_sessions WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id).
		Scan(&d.ID, &d.Status, &d.CreatedAt, &d.CompletedAt, &fj, &d.TimeLimitSeconds)
	if err != nil {
		return d, mapErr(err)
	}
	_ = json.Unmarshal(fj, &d.Filters)

	rows, err := s.pool.Query(ctx, `
SELECT psq.position, `+questionCols+`,
       a.id IS NOT NULL, a.selected_option_id::text, a.numeric_response, a.self_correct, COALESCE(a.is_correct, false), a.seconds, a.confidence
  FROM practice_session_questions psq
  JOIN questions q ON q.id = psq.question_id AND q.user_id = psq.user_id
  JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id
  LEFT JOIN question_attempts a ON a.session_id = psq.session_id AND a.question_id = psq.question_id AND a.user_id = psq.user_id
 WHERE psq.session_id = $2::uuid AND psq.user_id = $1::uuid ORDER BY psq.position`, uid, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var it SessionItem
		var q Question
		var diff int16
		var year, marks, minutes *int16
		var pos int16
		var answered bool
		var at Attempt
		if err := rows.Scan(&pos, &q.ID, &q.SubjectID, &q.SubjectName, &q.SubjectColour, &q.TopicID, &q.Unit, &q.Kind, &q.Prompt, &diff,
			&q.SourceKind, &year, &q.SourceLabel, &q.Explanation, &q.ModelAnswer, &q.NumericAnswer, &q.NumericTolerance, &q.Tags, &q.CreatedAt,
			&marks, &minutes, &q.Hints,
			&q.Bookmarked, &q.Attempts, &q.Correct, &q.LastCorrect,
			&answered, &at.SelectedOptionID, &at.NumericResponse, &at.SelfCorrect, &at.IsCorrect, &at.Seconds, &at.Confidence); err != nil {
			return d, err
		}
		q.Difficulty = int(diff)
		q.finish(year, marks, minutes)
		it.Position, it.Question = int(pos), q
		if answered {
			it.Attempt = &at
		}
		d.Items = append(d.Items, it)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	rows.Close()
	qs := make([]Question, len(d.Items))
	for i := range d.Items {
		qs[i] = d.Items[i].Question
	}
	if err := s.attachOptions(ctx, uid, qs); err != nil {
		return d, err
	}
	for i := range d.Items {
		d.Items[i].Question.Options = qs[i].Options
	}
	return d, nil
}

func (s *PGStore) ListSessions(ctx context.Context, uid string, limit int) ([]SessionListItem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT p.id::text, p.status, p.created_at, p.completed_at, p.filters, p.time_limit_seconds,
       (SELECT count(*) FROM practice_session_questions x WHERE x.session_id = p.id AND x.user_id = p.user_id)::int,
       (SELECT count(*) FROM question_attempts a WHERE a.session_id = p.id AND a.user_id = p.user_id)::int,
       (SELECT count(*) FROM question_attempts a WHERE a.session_id = p.id AND a.user_id = p.user_id AND a.is_correct)::int,
       (SELECT COALESCE(sum(a.seconds), 0) FROM question_attempts a WHERE a.session_id = p.id AND a.user_id = p.user_id)::int
  FROM practice_sessions p WHERE p.user_id = $1::uuid ORDER BY p.created_at DESC LIMIT $2`, uid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SessionListItem{}
	for rows.Next() {
		var it SessionListItem
		var fj []byte
		if err := rows.Scan(&it.ID, &it.Status, &it.CreatedAt, &it.CompletedAt, &fj, &it.TimeLimitSeconds, &it.Summary.Total, &it.Summary.Answered, &it.Summary.Correct, &it.Summary.Seconds); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(fj, &it.Filters)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *PGStore) RecordAttempt(ctx context.Context, uid, sessionID, questionID string, a Attempt) error {
	// The session must be active and contain the question; the unique key rejects a second answer.
	tag, err := s.pool.Exec(ctx, `
INSERT INTO question_attempts (user_id, session_id, question_id, selected_option_id, numeric_response, self_correct, is_correct, seconds, confidence)
SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9
 WHERE EXISTS (SELECT 1 FROM practice_sessions p WHERE p.id = $2::uuid AND p.user_id = $1::uuid AND p.status = 'active'
	      AND (p.time_limit_seconds IS NULL OR now() <= p.created_at + make_interval(secs => p.time_limit_seconds + 5)))
   AND EXISTS (SELECT 1 FROM practice_session_questions x WHERE x.session_id = $2::uuid AND x.user_id = $1::uuid AND x.question_id = $3::uuid)`,
		uid, sessionID, questionID, a.SelectedOptionID, a.NumericResponse, a.SelfCorrect, a.IsCorrect, a.Seconds, a.Confidence)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSessionClosed
	}
	return nil
}

func (s *PGStore) CreateSessionFromQuestions(ctx context.Context, uid string, ids []string, label string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Keep only this user's questions, preserving the requested order.
	rows, err := tx.Query(ctx, `
SELECT q.id::text FROM unnest($2::uuid[]) WITH ORDINALITY AS w(id, n)
  JOIN questions q ON q.id = w.id AND q.user_id = $1::uuid ORDER BY w.n`, uid, ids)
	if err != nil {
		return "", err
	}
	var keep []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		keep = append(keep, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(keep) == 0 {
		return "", ErrNoMatch
	}
	fj, _ := json.Marshal(map[string]any{"count": len(keep), "order": label})
	var sid string
	if err := tx.QueryRow(ctx, `INSERT INTO practice_sessions (user_id, filters) VALUES ($1::uuid, $2::jsonb) RETURNING id::text`, uid, string(fj)).Scan(&sid); err != nil {
		return "", err
	}
	for i, qid := range keep {
		if _, err := tx.Exec(ctx, `INSERT INTO practice_session_questions (session_id, user_id, position, question_id) VALUES ($1::uuid,$2::uuid,$3,$4::uuid)`, sid, uid, i+1, qid); err != nil {
			return "", mapErr(err)
		}
	}
	return sid, tx.Commit(ctx)
}

func (s *PGStore) CompleteSession(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE practice_sessions SET status = 'completed', completed_at = COALESCE(completed_at, now()) WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) DeleteSession(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM practice_sessions WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func hintsOrEmpty(h []string) []string {
	if h == nil {
		return []string{}
	}
	return h
}

// finish fills the fields every question scan needs after the raw columns are read.
func (q *Question) finish(year, marks, minutes *int16) {
	if year != nil {
		y := int(*year)
		q.SourceYear = &y
	}
	if marks != nil {
		m := int(*marks)
		q.Marks = &m
	}
	if minutes != nil {
		m := int(*minutes)
		q.EstimatedMinutes = &m
	}
	if q.Tags == nil {
		q.Tags = []string{}
	}
	if q.Hints == nil {
		q.Hints = []string{}
	}
	q.Options = []Option{}
}
