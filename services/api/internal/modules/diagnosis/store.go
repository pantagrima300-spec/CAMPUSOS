package diagnosis

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Topic struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type Item struct {
	AttemptID  string     `json:"attempt_id"`
	QuestionID string     `json:"question_id"`
	Prompt     string     `json:"prompt"`
	Subject    string     `json:"subject"`
	Kind       string     `json:"kind"`
	At         time.Time  `json:"answered_at"`
	Correct    bool       `json:"is_correct"`
	Topics     []Topic    `json:"topics"`
	Facts      Facts      `json:"-"`
	Diagnosis  *Diagnosis `json:"diagnosis"`
	Feedback   *Feedback  `json:"feedback"`
}

type Feedback struct {
	Verdict           string  `json:"verdict"`
	CorrectedCategory *string `json:"corrected_category"`
	ShownCategory     string  `json:"shown_category"`
}

type Note struct {
	DocumentID string `json:"document_id"`
	Title      string `json:"title"`
	Topic      string `json:"topic"`
}

type Practice struct {
	QuestionID string `json:"question_id"`
	Prompt     string `json:"prompt"`
	Reason     string `json:"reason"`
}

type Store interface {
	// Wrong returns the student's attempts with facts loaded. With attemptID it returns that one attempt
	// (correct or not); otherwise the most recent wrong attempts since the given time, newest first.
	Load(ctx context.Context, uid, attemptID string, since time.Time, limit int) ([]Item, error)
	Notes(ctx context.Context, uid string, topics []Topic) ([]Note, error)
	Practice(ctx context.Context, uid string, it Item, nodeIDs []string) ([]Practice, error)
	SaveFeedback(ctx context.Context, uid, attemptID string, f Feedback, label, engine string) error
	// NextOutcomes maps each attempt id to whether the same question's next attempt, at least a day later, was right (absent when there was none).
	NextOutcomes(ctx context.Context, uid string, attemptIDs []string) (map[string]bool, error)
	LoadCode(ctx context.Context, uid, id string, since time.Time, limit int) ([]CodeItem, error)
	SaveCodeFeedback(ctx context.Context, uid, id string, f Feedback, label, engine string) error
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) Load(ctx context.Context, uid, attemptID string, since time.Time, limit int) ([]Item, error) {
	q := `
SELECT a.id::text, a.question_id::text, q.prompt, COALESCE(sub.name, ''), q.kind, a.created_at, a.is_correct, a.confidence, a.seconds,
       a.numeric_response, q.numeric_answer, q.numeric_tolerance
  FROM question_attempts a
  JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id
  LEFT JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id
 WHERE a.user_id = $1::uuid `
	args := []any{uid}
	if attemptID != "" {
		q += `AND a.id = $2::uuid`
		args = append(args, attemptID)
	} else {
		q += `AND NOT a.is_correct AND a.created_at >= $2 ORDER BY a.created_at DESC LIMIT $3`
		args = append(args, since, limit)
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	var items []Item
	for rows.Next() {
		var it Item
		f := &it.Facts
		if err := rows.Scan(&it.AttemptID, &it.QuestionID, &it.Prompt, &it.Subject, &it.Kind, &it.At, &it.Correct, &f.Confidence, &f.Seconds, &f.NumericResponse, &f.NumericAnswer, &f.Tolerance); err != nil {
			rows.Close()
			return nil, err
		}
		f.Kind, f.Correct = it.Kind, it.Correct
		if r := []rune(it.Prompt); len(r) > 200 {
			it.Prompt = string(r[:200]) + "…"
		}
		it.Topics = []Topic{}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		if attemptID != "" {
			return nil, ErrNotFound
		}
		return items, nil
	}
	qids := make([]string, 0, len(items))
	aids := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		aids = append(aids, it.AttemptID)
		if !seen[it.QuestionID] {
			seen[it.QuestionID] = true
			qids = append(qids, it.QuestionID)
		}
	}

	// The student's median answer time, only when there are enough timed answers to mean something.
	var med *int
	var n int
	var m *float64
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int, percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) FROM question_attempts WHERE user_id = $1::uuid AND seconds > 0`, uid).Scan(&n, &m); err != nil {
		return nil, err
	}
	if n >= 10 && m != nil {
		v := int(*m + 0.5)
		med = &v
	}

	// History per question, evaluated strictly before each attempt.
	type h struct {
		at time.Time
		ok bool
	}
	hist := map[string][]h{}
	hr, err := s.pool.Query(ctx, `SELECT question_id::text, created_at, is_correct FROM question_attempts WHERE user_id = $1::uuid AND question_id = ANY($2::uuid[]) ORDER BY created_at`, uid, qids)
	if err != nil {
		return nil, err
	}
	for hr.Next() {
		var qid string
		var x h
		if err := hr.Scan(&qid, &x.at, &x.ok); err != nil {
			hr.Close()
			return nil, err
		}
		hist[qid] = append(hist[qid], x)
	}
	hr.Close()
	if err := hr.Err(); err != nil {
		return nil, err
	}

	// Topics of each question (non-rejected nodes), then recent accuracy per topic and its prerequisites.
	topicsOf := map[string][]Topic{}
	nodeIDs := map[string]bool{}
	tr, err := s.pool.Query(ctx, `
SELECT l.question_id::text, n.id::text, n.title FROM knowledge_links l JOIN knowledge_nodes n ON n.id = l.node_id AND n.user_id = l.user_id
 WHERE l.user_id = $1::uuid AND l.question_id = ANY($2::uuid[]) AND n.status <> 'rejected'`, uid, qids)
	if err != nil {
		return nil, err
	}
	for tr.Next() {
		var qid string
		var t Topic
		if err := tr.Scan(&qid, &t.ID, &t.Title); err != nil {
			tr.Close()
			return nil, err
		}
		topicsOf[qid] = append(topicsOf[qid], t)
		nodeIDs[t.ID] = true
	}
	tr.Close()
	if err := tr.Err(); err != nil {
		return nil, err
	}
	prereqsOf := map[string][]Topic{} // node -> its confirmed prerequisites
	if len(nodeIDs) > 0 {
		ids := keys(nodeIDs)
		pr, err := s.pool.Query(ctx, `
SELECT e.from_id::text, p.id::text, p.title FROM knowledge_edges e JOIN knowledge_nodes p ON p.id = e.to_id AND p.user_id = e.user_id
 WHERE e.user_id = $1::uuid AND e.kind = 'REQUIRES' AND e.status = 'confirmed' AND p.status = 'confirmed' AND e.from_id = ANY($2::uuid[])`, uid, ids)
		if err != nil {
			return nil, err
		}
		for pr.Next() {
			var from string
			var t Topic
			if err := pr.Scan(&from, &t.ID, &t.Title); err != nil {
				pr.Close()
				return nil, err
			}
			prereqsOf[from] = append(prereqsOf[from], t)
			nodeIDs[t.ID] = true
		}
		pr.Close()
		if err := pr.Err(); err != nil {
			return nil, err
		}
	}
	stats := map[string][2]int{} // node -> attempts, correct (90 days, as of now)
	if len(nodeIDs) > 0 {
		sr, err := s.pool.Query(ctx, `
SELECT l.node_id::text, count(*)::int, (count(*) FILTER (WHERE a.is_correct))::int
  FROM knowledge_links l JOIN question_attempts a ON a.question_id = l.question_id AND a.user_id = l.user_id
 WHERE l.user_id = $1::uuid AND l.node_id = ANY($2::uuid[]) AND a.created_at > now() - interval '90 days' GROUP BY l.node_id`, uid, keys(nodeIDs))
		if err != nil {
			return nil, err
		}
		for sr.Next() {
			var id string
			var at, ok int
			if err := sr.Scan(&id, &at, &ok); err != nil {
				sr.Close()
				return nil, err
			}
			stats[id] = [2]int{at, ok}
		}
		sr.Close()
		if err := sr.Err(); err != nil {
			return nil, err
		}
	}

	fb := map[string]*Feedback{}
	fr, err := s.pool.Query(ctx, `SELECT attempt_id::text, verdict, corrected_category, shown_category FROM diagnosis_feedback WHERE user_id = $1::uuid AND attempt_id = ANY($2::uuid[])`, uid, aids)
	if err != nil {
		return nil, err
	}
	for fr.Next() {
		var id string
		var f Feedback
		if err := fr.Scan(&id, &f.Verdict, &f.CorrectedCategory, &f.ShownCategory); err != nil {
			fr.Close()
			return nil, err
		}
		fb[id] = &f
	}
	fr.Close()
	if err := fr.Err(); err != nil {
		return nil, err
	}

	for i := range items {
		it := &items[i]
		f := &it.Facts
		f.MedianSeconds = med
		for _, x := range hist[it.QuestionID] {
			if !x.at.Before(it.At) {
				continue
			}
			if x.ok {
				f.PriorRight++
				t := x.at
				f.LastPriorRight = &t
			} else {
				f.PriorWrong++
			}
			f.LastPriorWrong = !x.ok
		}
		it.Topics = topicsOf[it.QuestionID]
		if it.Topics == nil {
			it.Topics = []Topic{}
		}
		for _, t := range it.Topics {
			st := stats[t.ID]
			f.TopicAttempts += st[0]
			f.TopicCorrect += st[1]
			for _, p := range prereqsOf[t.ID] {
				ps := stats[p.ID]
				if ps[0] >= MinPrereqAttempts && float64(ps[1])/float64(ps[0]) < WeakPrereqBelow {
					f.WeakPrereqs = append(f.WeakPrereqs, Prereq{ID: p.ID, Title: p.Title, Attempts: ps[0], Correct: ps[1]})
				}
			}
		}
		it.Feedback = fb[it.AttemptID]
	}
	return items, nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *PGStore) Notes(ctx context.Context, uid string, topics []Topic) ([]Note, error) {
	out := []Note{}
	if len(topics) == 0 {
		return out, nil
	}
	ids := make([]string, len(topics))
	for i, t := range topics {
		ids[i] = t.ID
	}
	rows, err := s.pool.Query(ctx, `
SELECT d.id::text, d.title, n.title FROM knowledge_links l
  JOIN documents d ON d.id = l.document_id AND d.user_id = l.user_id
  JOIN knowledge_nodes n ON n.id = l.node_id AND n.user_id = l.user_id
 WHERE l.user_id = $1::uuid AND l.node_id = ANY($2::uuid[]) AND l.document_id IS NOT NULL ORDER BY d.title LIMIT 10`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.DocumentID, &n.Title, &n.Topic); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Practice suggests up to five of the student's own other questions: on the weak prerequisite when one was
// found, otherwise on the same topics, otherwise in the same subject. Questions answered wrongly most
// recently come first, then never-attempted ones.
func (s *PGStore) Practice(ctx context.Context, uid string, it Item, nodeIDs []string) ([]Practice, error) {
	out := []Practice{}
	reason := "On the same topic"
	var rows pgx.Rows
	var err error
	const order = ` ORDER BY (la.last_ok IS NOT DISTINCT FROM false) DESC, (la.last_ok IS NULL) DESC, la.last_at DESC NULLS LAST, q.created_at LIMIT 5`
	const lateral = ` LEFT JOIN LATERAL (SELECT a.is_correct AS last_ok, a.created_at AS last_at FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1) la ON true`
	if len(nodeIDs) > 0 {
		if len(it.Facts.WeakPrereqs) > 0 {
			reason = "On a prerequisite that looks shaky"
		}
		rows, err = s.pool.Query(ctx, `SELECT DISTINCT ON (q.id) q.id::text, q.prompt, la.last_ok, la.last_at FROM knowledge_links l JOIN questions q ON q.id = l.question_id AND q.user_id = l.user_id`+lateral+`
 WHERE l.user_id = $1::uuid AND l.node_id = ANY($2::uuid[]) AND q.id <> $3::uuid LIMIT 200`, uid, nodeIDs, it.QuestionID)
	} else {
		reason = "In the same subject"
		rows, err = s.pool.Query(ctx, `SELECT q.id::text, q.prompt, la.last_ok, la.last_at FROM questions q`+lateral+`
 WHERE q.user_id = $1::uuid AND q.id <> $2::uuid AND q.subject_id = (SELECT subject_id FROM questions WHERE id = $2::uuid AND user_id = $1::uuid)`+order, uid, it.QuestionID)
	}
	if err != nil {
		return nil, err
	}
	type cand struct {
		p      Practice
		ok     *bool
		lastAt *time.Time
	}
	var cs []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.p.QuestionID, &c.p.Prompt, &c.ok, &c.lastAt); err != nil {
			rows.Close()
			return nil, err
		}
		if r := []rune(c.p.Prompt); len(r) > 120 {
			c.p.Prompt = string(r[:120]) + "…"
		}
		c.p.Reason = reason
		cs = append(cs, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rank := func(c cand) int {
		switch {
		case c.ok != nil && !*c.ok:
			return 0
		case c.ok == nil:
			return 1
		}
		return 2
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if rank(cs[i]) != rank(cs[j]) {
			return rank(cs[i]) < rank(cs[j])
		}
		if cs[i].lastAt != nil && cs[j].lastAt != nil {
			return cs[i].lastAt.After(*cs[j].lastAt)
		}
		return cs[i].p.QuestionID < cs[j].p.QuestionID
	})
	for i, c := range cs {
		if i == 5 {
			break
		}
		out = append(out, c.p)
	}
	return out, nil
}

func (s *PGStore) SaveFeedback(ctx context.Context, uid, attemptID string, f Feedback, label, engine string) error {
	tag, err := s.pool.Exec(ctx, `
INSERT INTO diagnosis_feedback (user_id, attempt_id, shown_category, shown_label, verdict, corrected_category, engine_version)
SELECT $1::uuid, a.id, $3, $4, $5, $6, $7 FROM question_attempts a WHERE a.id = $2::uuid AND a.user_id = $1::uuid
ON CONFLICT (attempt_id) DO UPDATE SET shown_category = $3, shown_label = $4, verdict = $5, corrected_category = $6, engine_version = $7, updated_at = now()`,
		uid, attemptID, f.ShownCategory, label, f.Verdict, f.CorrectedCategory, engine)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) NextOutcomes(ctx context.Context, uid string, attemptIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(attemptIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT a.id::text, n.is_correct
  FROM question_attempts a
  JOIN LATERAL (SELECT b.is_correct FROM question_attempts b
                 WHERE b.user_id = a.user_id AND b.question_id = a.question_id AND b.created_at >= a.created_at + interval '1 day'
                 ORDER BY b.created_at LIMIT 1) n ON true
 WHERE a.user_id = $1::uuid AND a.id = ANY($2::uuid[])`, uid, attemptIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ok bool
		if err := rows.Scan(&id, &ok); err != nil {
			return nil, err
		}
		out[id] = ok
	}
	return out, rows.Err()
}
