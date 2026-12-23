package pyq

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
)

// BankCreator is the practice module's create-question operation, so a promoted question passes through
// exactly the same constraints as one typed in by hand.
type BankCreator interface {
	CreateQuestion(ctx context.Context, uid string, in practice.QuestionInput) (string, error)
}

// PGStore filters every statement by user_id; ids alone never address a row.
type PGStore struct {
	pool *pgxpool.Pool
	bank BankCreator
}

func NewPGStore(pool *pgxpool.Pool, bank BankCreator) *PGStore {
	return &PGStore{pool: pool, bank: bank}
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrBadReference
	}
	return err
}

func (s *PGStore) ListPapers(ctx context.Context, uid, subjectID string) ([]Paper, error) {
	rows, err := s.pool.Query(ctx, `
SELECT p.id::text, p.subject_id::text, p.document_id::text, p.title, p.exam_year, p.exam_label, p.created_at,
       (SELECT count(*) FROM pyq_questions q WHERE q.paper_id = p.id AND q.user_id = p.user_id)::int,
       (SELECT count(*) FROM pyq_questions q WHERE q.paper_id = p.id AND q.user_id = p.user_id AND q.status = 'confirmed')::int
  FROM pyq_papers p WHERE p.user_id = $1::uuid AND ($2 = '' OR p.subject_id = NULLIF($2, '')::uuid)
 ORDER BY p.exam_year DESC, p.created_at DESC`, uid, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Paper{}
	for rows.Next() {
		var p Paper
		var y int16
		if err := rows.Scan(&p.ID, &p.SubjectID, &p.DocumentID, &p.Title, &y, &p.ExamLabel, &p.CreatedAt, &p.Questions, &p.Confirmed); err != nil {
			return nil, err
		}
		p.ExamYear = int(y)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) DocumentText(ctx context.Context, uid, documentID, subjectID string) (string, error) {
	var text string
	err := s.pool.QueryRow(ctx, `SELECT extracted_text FROM documents WHERE user_id = $1::uuid AND id = $2::uuid`, uid, documentID).Scan(&text)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrBadReference
	}
	return text, err
}

func (s *PGStore) MappingNodes(ctx context.Context, uid, subjectID string) ([]Node, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, title FROM knowledge_nodes
	 WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'confirmed' AND kind IN ('topic','subtopic','concept') ORDER BY title`, uid, subjectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Node{}
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Title); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *PGStore) CreatePaper(ctx context.Context, uid string, in PaperInput, qs []NewQuestion) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('pyq:' || $1))`, uid); err != nil {
		return "", err
	}
	var papers, questions int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM pyq_papers WHERE user_id = $1::uuid), (SELECT count(*) FROM pyq_questions WHERE user_id = $1::uuid)`, uid).Scan(&papers, &questions); err != nil {
		return "", err
	}
	if papers >= MaxPapers || questions+len(qs) > MaxQuestions {
		return "", ErrLimit
	}
	var pid string
	if err := tx.QueryRow(ctx, `INSERT INTO pyq_papers (user_id, subject_id, document_id, title, exam_year, exam_label)
	 VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, NULLIF($6, '')) RETURNING id::text`, uid, in.SubjectID, in.DocumentID, in.Title, in.ExamYear, in.ExamLabel).Scan(&pid); err != nil {
		return "", mapErr(err)
	}
	for i, q := range qs {
		var method *string
		if q.NodeID != nil {
			m := "title_match"
			method = &m
		}
		if _, err := tx.Exec(ctx, `INSERT INTO pyq_questions (user_id, paper_id, subject_id, position, label, prompt, marks, kind, node_id, node_method, node_confidence)
		 VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9::uuid, $10, $11)`,
			uid, pid, in.SubjectID, i+1, q.Label, q.Prompt, q.Marks, q.Kind, q.NodeID, method, q.Confidence); err != nil {
			return "", mapErr(err)
		}
	}
	return pid, tx.Commit(ctx)
}

const qCols = `q.id::text, q.paper_id::text, q.subject_id::text, q.position, q.label, q.prompt, q.marks, q.kind, q.kind_method, q.status,
       q.node_id::text, n.title, CASE WHEN q.node_id IS NULL THEN NULL ELSE q.node_method END, CASE WHEN q.node_id IS NULL THEN NULL ELSE q.node_confidence::float8 END, q.question_id::text, p.exam_year`
const qFrom = ` FROM pyq_questions q JOIN pyq_papers p ON p.id = q.paper_id AND p.user_id = q.user_id
  LEFT JOIN knowledge_nodes n ON n.id = q.node_id AND n.user_id = q.user_id `

type scanner interface{ Scan(dest ...any) error }

func scanQ(r scanner) (Question, error) {
	var q Question
	var pos, year int16
	var marks *int16
	err := r.Scan(&q.ID, &q.PaperID, &q.SubjectID, &pos, &q.Label, &q.Prompt, &marks, &q.Kind, &q.KindMethod, &q.Status,
		&q.NodeID, &q.NodeTitle, &q.NodeMethod, &q.NodeConfidence, &q.QuestionID, &year)
	q.Position, q.ExamYear = int(pos), int(year)
	if marks != nil {
		m := int(*marks)
		q.Marks = &m
	}
	return q, err
}

func (s *PGStore) GetPaper(ctx context.Context, uid, id string) (Paper, []Question, error) {
	var p Paper
	var y int16
	err := s.pool.QueryRow(ctx, `
SELECT p.id::text, p.subject_id::text, p.document_id::text, p.title, p.exam_year, p.exam_label, p.created_at,
       (SELECT count(*) FROM pyq_questions q WHERE q.paper_id = p.id AND q.user_id = p.user_id)::int,
       (SELECT count(*) FROM pyq_questions q WHERE q.paper_id = p.id AND q.user_id = p.user_id AND q.status = 'confirmed')::int
  FROM pyq_papers p WHERE p.user_id = $1::uuid AND p.id = $2::uuid`, uid, id).
		Scan(&p.ID, &p.SubjectID, &p.DocumentID, &p.Title, &y, &p.ExamLabel, &p.CreatedAt, &p.Questions, &p.Confirmed)
	if err != nil {
		return p, nil, mapErr(err)
	}
	p.ExamYear = int(y)
	rows, err := s.pool.Query(ctx, `SELECT `+qCols+qFrom+`WHERE q.user_id = $1::uuid AND q.paper_id = $2::uuid ORDER BY q.position`, uid, id)
	if err != nil {
		return p, nil, err
	}
	defer rows.Close()
	qs := []Question{}
	for rows.Next() {
		q, err := scanQ(rows)
		if err != nil {
			return p, nil, err
		}
		qs = append(qs, q)
	}
	return p, qs, rows.Err()
}

func (s *PGStore) DeletePaper(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM pyq_papers WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Remap re-runs the title matcher for questions whose mapping came from the matcher (or is empty).
// A mapping the student chose is never touched. It returns how many questions now have a mapping.
func (s *PGStore) Remap(ctx context.Context, uid, paperID string, nodes []Node) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pyq_papers WHERE user_id = $1::uuid AND id = $2::uuid)`, uid, paperID).Scan(&ok); err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrNotFound
	}
	rows, err := tx.Query(ctx, `SELECT id::text, prompt FROM pyq_questions WHERE user_id = $1::uuid AND paper_id = $2::uuid AND (node_id IS NULL OR node_method = 'title_match')`, uid, paperID)
	if err != nil {
		return 0, err
	}
	type item struct{ id, prompt string }
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.prompt); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	mapped := 0
	for _, it := range items {
		if id, conf, hit := MapNode(it.prompt, nodes); hit {
			mapped++
			if _, err := tx.Exec(ctx, `UPDATE pyq_questions SET node_id = $3::uuid, node_method = 'title_match', node_confidence = $4 WHERE user_id = $1::uuid AND id = $2::uuid`, uid, it.id, id, conf); err != nil {
				return 0, mapErr(err)
			}
		} else if _, err := tx.Exec(ctx, `UPDATE pyq_questions SET node_id = NULL, node_method = NULL, node_confidence = NULL WHERE user_id = $1::uuid AND id = $2::uuid`, uid, it.id); err != nil {
			return 0, err
		}
	}
	return mapped, tx.Commit(ctx)
}

func (s *PGStore) BulkReview(ctx context.Context, uid, paperID, action string) (int, error) {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pyq_papers WHERE user_id = $1::uuid AND id = $2::uuid)`, uid, paperID).Scan(&ok); err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrNotFound
	}
	q := `UPDATE pyq_questions SET status = 'confirmed' WHERE user_id = $1::uuid AND paper_id = $2::uuid AND status = 'suggested'`
	if action == "discard" {
		q = `DELETE FROM pyq_questions WHERE user_id = $1::uuid AND paper_id = $2::uuid AND status = 'suggested'`
	}
	tag, err := s.pool.Exec(ctx, q, uid, paperID)
	return int(tag.RowsAffected()), err
}

func (s *PGStore) GetQuestion(ctx context.Context, uid, id string) (Question, error) {
	q, err := scanQ(s.pool.QueryRow(ctx, `SELECT `+qCols+qFrom+`WHERE q.user_id = $1::uuid AND q.id = $2::uuid`, uid, id))
	return q, mapErr(err)
}

func (s *PGStore) UpdateQuestion(ctx context.Context, uid, id string, e QuestionEdit) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var subject string
	if err := tx.QueryRow(ctx, `SELECT subject_id::text FROM pyq_questions WHERE user_id = $1::uuid AND id = $2::uuid FOR UPDATE`, uid, id).Scan(&subject); err != nil {
		return mapErr(err)
	}
	set := func(sql string, args ...any) error {
		_, err := tx.Exec(ctx, `UPDATE pyq_questions SET `+sql+` WHERE user_id = $1::uuid AND id = $2::uuid`, append([]any{uid, id}, args...)...)
		return mapErr(err)
	}
	if e.Prompt != nil {
		if err := set(`prompt = $3`, *e.Prompt); err != nil {
			return err
		}
	}
	if e.Marks != nil {
		if err := set(`marks = $3`, *e.Marks); err != nil {
			return err
		}
	}
	if e.ClearMarks {
		if err := set(`marks = NULL`); err != nil {
			return err
		}
	}
	if e.Kind != nil {
		if err := set(`kind = $3, kind_method = 'student'`, *e.Kind); err != nil {
			return err
		}
	}
	if e.Status != nil {
		if err := set(`status = $3`, *e.Status); err != nil {
			return err
		}
	}
	if e.NodeID != nil {
		if *e.NodeID == "" {
			if err := set(`node_id = NULL, node_method = NULL, node_confidence = NULL`); err != nil {
				return err
			}
		} else {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM knowledge_nodes WHERE user_id = $1::uuid AND id = $2::uuid AND subject_id = $3::uuid AND status <> 'rejected')`, uid, *e.NodeID, subject).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrBadReference
			}
			if err := set(`node_id = $3::uuid, node_method = 'student', node_confidence = NULL`, *e.NodeID); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func (s *PGStore) DeleteQuestion(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM pyq_questions WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const maxAnalysisQuestions = 1500

func (s *PGStore) AnalysisInput(ctx context.Context, uid, subjectID string) (int, int, []AQ, []ANode, error) {
	var papers, pending int
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM pyq_papers WHERE user_id = $1::uuid AND subject_id = $2::uuid),
	  (SELECT count(*) FROM pyq_questions WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'suggested')`, uid, subjectID).Scan(&papers, &pending); err != nil {
		return 0, 0, nil, nil, err
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`SELECT q.id::text, q.paper_id::text, p.exam_year, COALESCE(q.label, ''), q.prompt, q.marks, q.kind, q.node_id::text, q.question_id IS NOT NULL
	  FROM pyq_questions q JOIN pyq_papers p ON p.id = q.paper_id AND p.user_id = q.user_id
	 WHERE q.user_id = $1::uuid AND q.subject_id = $2::uuid AND q.status = 'confirmed' ORDER BY p.exam_year, q.paper_id, q.position LIMIT %d`, maxAnalysisQuestions), uid, subjectID)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	defer rows.Close()
	var qs []AQ
	for rows.Next() {
		var q AQ
		var y int16
		var marks *int16
		if err := rows.Scan(&q.ID, &q.PaperID, &y, &q.Label, &q.Prompt, &marks, &q.Kind, &q.NodeID, &q.Promoted); err != nil {
			return 0, 0, nil, nil, err
		}
		q.Year = int(y)
		if marks != nil {
			m := int(*marks)
			q.Marks = &m
		}
		qs = append(qs, q)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, nil, nil, err
	}
	rows.Close()
	nr, err := s.pool.Query(ctx, `SELECT id::text, title, kind FROM knowledge_nodes WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'confirmed' AND kind IN ('topic','subtopic','concept') ORDER BY title`, uid, subjectID)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	defer nr.Close()
	var nodes []ANode
	for nr.Next() {
		var n ANode
		if err := nr.Scan(&n.ID, &n.Title, &n.Kind); err != nil {
			return 0, 0, nil, nil, err
		}
		nodes = append(nodes, n)
	}
	return papers, pending, qs, nodes, nr.Err()
}

// Promote adds a confirmed observed question to the student's bank (the student supplies the answer
// side) and, when it is mapped to a graph node, links the new bank question to that node.
func (s *PGStore) Promote(ctx context.Context, uid, id string, qi practice.QuestionInput) (string, error) {
	var nodeTopic *string
	var nodeID *string
	var made *string
	var status string
	err := s.pool.QueryRow(ctx, `SELECT q.status, q.node_id::text, n.topic_id::text, q.question_id::text
	  FROM pyq_questions q LEFT JOIN knowledge_nodes n ON n.id = q.node_id AND n.user_id = q.user_id
	 WHERE q.user_id = $1::uuid AND q.id = $2::uuid`, uid, id).Scan(&status, &nodeID, &nodeTopic, &made)
	if err != nil {
		return "", mapErr(err)
	}
	if made != nil {
		return "", ErrAlreadyMade
	}
	if qi.TopicID == nil {
		qi.TopicID = nodeTopic
	}
	bankID, err := s.bank.CreateQuestion(ctx, uid, qi)
	if err != nil {
		return "", err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE pyq_questions SET question_id = $3::uuid WHERE user_id = $1::uuid AND id = $2::uuid AND question_id IS NULL`, uid, id, bankID)
	if err != nil {
		return bankID, err
	}
	if tag.RowsAffected() == 0 {
		return bankID, ErrAlreadyMade
	}
	if nodeID != nil {
		// Best effort: the link cap is 100 per node, so a full node simply gets no new link.
		_, _ = s.pool.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id, question_id)
		 SELECT $1::uuid, $2::uuid, $3::uuid WHERE (SELECT count(*) FROM knowledge_links WHERE user_id = $1::uuid AND node_id = $2::uuid) < 100 ON CONFLICT DO NOTHING`, uid, *nodeID, bankID)
	}
	return bankID, nil
}
