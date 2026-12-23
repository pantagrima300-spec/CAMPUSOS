package diagnosis

import (
	"context"
	"time"
)

type CodeItem struct {
	SubmissionID string         `json:"submission_id"`
	ProblemID    *string        `json:"problem_id"`
	ProblemTitle string         `json:"problem_title"`
	Language     string         `json:"language"`
	Verdict      string         `json:"verdict"`
	Passed       int            `json:"passed"`
	Total        int            `json:"total"`
	At           time.Time      `json:"submitted_at"`
	Facts        CodeFacts      `json:"-"`
	Diagnosis    *CodeDiagnosis `json:"diagnosis"`
	Feedback     *Feedback      `json:"feedback"`
}

// LoadCode returns judged "submit" submissions. With an id it returns that one (any verdict, once it is
// done); otherwise the most recent non-accepted ones since the given time.
func (s *PGStore) LoadCode(ctx context.Context, uid, id string, since time.Time, limit int) ([]CodeItem, error) {
	q := `
SELECT s.id::text, s.problem_id::text, COALESCE(s.problem_title, ''), s.language, s.verdict, s.passed, s.total, s.created_at, COALESCE(p.time_limit_ms, 0)
  FROM coding_submissions s LEFT JOIN coding_problems p ON p.id = s.problem_id AND p.user_id = s.user_id
 WHERE s.user_id = $1::uuid AND s.kind = 'submit' AND s.status = 'done' `
	args := []any{uid}
	if id != "" {
		q += `AND s.id = $2::uuid`
		args = append(args, id)
	} else {
		q += `AND s.verdict <> 'accepted' AND s.verdict <> 'internal_error' AND s.created_at >= $2 ORDER BY s.created_at DESC LIMIT $3`
		args = append(args, since, limit)
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var items []CodeItem
	for rows.Next() {
		var it CodeItem
		if err := rows.Scan(&it.SubmissionID, &it.ProblemID, &it.ProblemTitle, &it.Language, &it.Verdict, &it.Passed, &it.Total, &it.At, &it.Facts.TimeLimitMS); err != nil {
			rows.Close()
			return nil, err
		}
		it.Facts.Language, it.Facts.Verdict, it.Facts.Passed, it.Facts.Total = it.Language, it.Verdict, it.Passed, it.Total
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		if id != "" {
			return nil, ErrNotFound
		}
		return items, nil
	}
	ids := make([]string, len(items))
	idx := map[string]int{}
	for i, it := range items {
		ids[i] = it.SubmissionID
		idx[it.SubmissionID] = i
	}
	rr, err := s.pool.Query(ctx, `SELECT submission_id::text, position, verdict, time_ms, stdout, stderr, input, expected FROM coding_results
 WHERE user_id = $1::uuid AND submission_id = ANY($2::uuid[]) ORDER BY submission_id, position`, uid, ids)
	if err != nil {
		return nil, err
	}
	for rr.Next() {
		var sid string
		var t TestResult
		if err := rr.Scan(&sid, &t.Position, &t.Verdict, &t.TimeMS, &t.Stdout, &t.Stderr, &t.Input, &t.Expected); err != nil {
			rr.Close()
			return nil, err
		}
		i := idx[sid]
		items[i].Facts.Tests = append(items[i].Facts.Tests, t)
	}
	rr.Close()
	if err := rr.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		it := &items[i]
		if it.ProblemID == nil {
			continue
		}
		pr, err := s.pool.Query(ctx, `SELECT verdict, passed, total FROM coding_submissions
 WHERE user_id = $1::uuid AND problem_id = $2::uuid AND kind = 'submit' AND status = 'done' AND created_at < $3 ORDER BY created_at DESC LIMIT 10`, uid, *it.ProblemID, it.At)
		if err != nil {
			return nil, err
		}
		var prior []Prior
		for pr.Next() {
			var p Prior
			if err := pr.Scan(&p.Verdict, &p.Passed, &p.Total); err != nil {
				pr.Close()
				return nil, err
			}
			prior = append([]Prior{p}, prior...) // oldest first
		}
		pr.Close()
		if err := pr.Err(); err != nil {
			return nil, err
		}
		it.Facts.Prior = prior
	}
	fb := map[string]*Feedback{}
	fr, err := s.pool.Query(ctx, `SELECT submission_id::text, verdict, corrected_category, shown_category FROM coding_diagnosis_feedback WHERE user_id = $1::uuid AND submission_id = ANY($2::uuid[])`, uid, ids)
	if err != nil {
		return nil, err
	}
	for fr.Next() {
		var sid string
		var f Feedback
		if err := fr.Scan(&sid, &f.Verdict, &f.CorrectedCategory, &f.ShownCategory); err != nil {
			fr.Close()
			return nil, err
		}
		fb[sid] = &f
	}
	fr.Close()
	if err := fr.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Feedback = fb[items[i].SubmissionID]
	}
	return items, nil
}

func (s *PGStore) SaveCodeFeedback(ctx context.Context, uid, id string, f Feedback, label, engine string) error {
	tag, err := s.pool.Exec(ctx, `
INSERT INTO coding_diagnosis_feedback (user_id, submission_id, shown_category, shown_label, verdict, corrected_category, engine_version)
SELECT $1::uuid, s.id, $3, $4, $5, $6, $7 FROM coding_submissions s WHERE s.id = $2::uuid AND s.user_id = $1::uuid AND s.kind = 'submit'
ON CONFLICT (submission_id) DO UPDATE SET shown_category = $3, shown_label = $4, verdict = $5, corrected_category = $6, engine_version = $7, updated_at = now()`,
		uid, id, f.ShownCategory, label, f.Verdict, f.CorrectedCategory, engine)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
