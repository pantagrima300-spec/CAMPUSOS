package docintel

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("not found")
)

type Stored struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Level      string    `json:"level"`
	Position   int       `json:"position"`
	Parent     *int      `json:"parent_position"`
	Label      string    `json:"label"`
	Value      string    `json:"value"`
	Original   *string   `json:"original_value"`
	Page       *int      `json:"page_number"`
	Confidence float32   `json:"confidence"`
	Method     string    `json:"method"`
	Status     string    `json:"status"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Detail struct {
	DocumentID     string     `json:"document_id"`
	Title          string     `json:"title"`
	Filename       string     `json:"filename"`
	PageCount      int        `json:"page_count"`
	Analysed       bool       `json:"analysed"`
	EngineVersion  string     `json:"engine_version"`
	Status         string     `json:"status"`
	DocType        string     `json:"doc_type"`
	TypeMethod     string     `json:"doc_type_method"`
	TypeConfidence float32    `json:"doc_type_confidence"`
	TypeEvidence   []Evidence `json:"doc_type_evidence"`
	TextConfidence float32    `json:"text_confidence"`
	AnalysedAt     *time.Time `json:"analysed_at"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	Pages          []PageInfo `json:"pages"`
	Items          []Stored   `json:"items"`
	Statement      string     `json:"statement"`
}

type Summary struct {
	DocumentID     string   `json:"document_id"`
	Title          string   `json:"title"`
	Filename       string   `json:"filename"`
	PageCount      int      `json:"page_count"`
	Status         string   `json:"status"` // not_analysed, ready, needs_review
	DocType        *string  `json:"doc_type"`
	TypeConfidence *float32 `json:"doc_type_confidence"`
	TextConfidence *float32 `json:"text_confidence"`
	Pending        int      `json:"pending_items"`
}

type Source struct {
	Title, Mime, Text string
	TextSource        string // extracted | ocr_vision
}

type Store interface {
	Source(ctx context.Context, uid, docID string) (Source, error)
	TypeOverride(ctx context.Context, uid, docID string) (string, error)
	Save(ctx context.Context, uid, docID string, a Analysis, typeMethod string) error
	Get(ctx context.Context, uid, docID string) (Detail, error)
	List(ctx context.Context, uid string) ([]Summary, error)
	UpdateItem(ctx context.Context, uid, itemID, status string, value *string) (Stored, error)
	MarkReviewed(ctx context.Context, uid, docID string) error
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) Source(ctx context.Context, uid, docID string) (Source, error) {
	var src Source
	err := s.pool.QueryRow(ctx, `SELECT title, mime_type, extracted_text, text_source FROM documents WHERE user_id = $1::uuid AND id = $2::uuid`, uid, docID).Scan(&src.Title, &src.Mime, &src.Text, &src.TextSource)
	if errors.Is(err, pgx.ErrNoRows) {
		return src, ErrNotFound
	}
	return src, err
}

func (s *PGStore) TypeOverride(ctx context.Context, uid, docID string) (string, error) {
	var t string
	err := s.pool.QueryRow(ctx, `SELECT doc_type FROM document_analyses WHERE user_id = $1::uuid AND document_id = $2::uuid AND doc_type_method = 'student'`, uid, docID).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return t, err
}

// Save replaces the page records and every still-suggested item; items the student already confirmed,
// rejected or corrected are kept, and a new suggestion that repeats one of them is not added again.
func (s *PGStore) Save(ctx context.Context, uid, docID string, a Analysis, typeMethod string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT true FROM documents WHERE user_id = $1::uuid AND id = $2::uuid FOR UPDATE`, uid, docID).Scan(&ok); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	ev, _ := json.Marshal(a.Class.Evidence)
	meta := map[string]string{}
	for _, it := range a.Items {
		if it.Kind == "metadata" {
			meta[it.Label] = it.Value
		}
	}
	mb, _ := json.Marshal(meta)
	if _, err := tx.Exec(ctx, `
INSERT INTO document_analyses (document_id, user_id, engine_version, status, doc_type, doc_type_method, doc_type_confidence, doc_type_evidence, text_confidence, metadata, analysed_at, reviewed_at)
VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, $9, $10::jsonb, now(), NULL)
ON CONFLICT (document_id) DO UPDATE SET engine_version = $3, status = $4, doc_type = $5, doc_type_method = $6, doc_type_confidence = $7,
  doc_type_evidence = $8::jsonb, text_confidence = $9, metadata = $10::jsonb, analysed_at = now(), reviewed_at = NULL`,
		docID, uid, EngineVersion, a.Status, a.Class.Type, typeMethod, a.Class.Confidence, string(ev), a.TextConfidence, string(mb)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_pages WHERE user_id = $1::uuid AND document_id = $2::uuid`, uid, docID); err != nil {
		return err
	}
	for _, p := range a.Pages {
		if _, err := tx.Exec(ctx, `INSERT INTO document_pages (document_id, user_id, page_number, chars, confidence, method, flags) VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,$7)`,
			docID, uid, p.Number, p.Chars, p.Confidence, p.Method, p.Flags); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_extractions WHERE user_id = $1::uuid AND document_id = $2::uuid AND status = 'suggested'`, uid, docID); err != nil {
		return err
	}
	reviewed := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT kind, label, value, original_value FROM document_extractions WHERE user_id = $1::uuid AND document_id = $2::uuid`, uid, docID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k, l, v string
		var o *string
		if err := rows.Scan(&k, &l, &v, &o); err != nil {
			rows.Close()
			return err
		}
		reviewed[key(k, l, v)] = true
		if o != nil {
			reviewed[key(k, l, *o)] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range a.Items {
		if reviewed[key(it.Kind, it.Label, it.Value)] {
			continue
		}
		var page any
		if it.Page > 0 {
			page = it.Page
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO document_extractions (document_id, user_id, kind, level, position, parent_position, label, value, page_number, confidence, method)
VALUES ($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			docID, uid, it.Kind, it.Level, it.Position, it.ParentPosition, it.Label, it.Value, page, it.Confidence, it.Method); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func key(kind, label, value string) string {
	return kind + "\x00" + label + "\x00" + strings.ToLower(strings.TrimSpace(value))
}

func (s *PGStore) Get(ctx context.Context, uid, docID string) (Detail, error) {
	d := Detail{Pages: []PageInfo{}, Items: []Stored{}, TypeEvidence: []Evidence{}}
	err := s.pool.QueryRow(ctx, `SELECT id::text, title, filename, page_count FROM documents WHERE user_id = $1::uuid AND id = $2::uuid`, uid, docID).
		Scan(&d.DocumentID, &d.Title, &d.Filename, &d.PageCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	var ev []byte
	err = s.pool.QueryRow(ctx, `SELECT engine_version, status, doc_type, doc_type_method, doc_type_confidence, doc_type_evidence, text_confidence, analysed_at, reviewed_at
  FROM document_analyses WHERE user_id = $1::uuid AND document_id = $2::uuid`, uid, docID).
		Scan(&d.EngineVersion, &d.Status, &d.DocType, &d.TypeMethod, &d.TypeConfidence, &ev, &d.TextConfidence, &d.AnalysedAt, &d.ReviewedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		d.Status = "not_analysed"
		d.Statement = statement
		return d, nil
	}
	if err != nil {
		return d, err
	}
	d.Analysed = true
	_ = json.Unmarshal(ev, &d.TypeEvidence)
	if d.TypeEvidence == nil {
		d.TypeEvidence = []Evidence{}
	}
	prow, err := s.pool.Query(ctx, `SELECT page_number, chars, confidence, method, flags FROM document_pages WHERE user_id = $1::uuid AND document_id = $2::uuid ORDER BY page_number`, uid, docID)
	if err != nil {
		return d, err
	}
	for prow.Next() {
		var p PageInfo
		if err := prow.Scan(&p.Number, &p.Chars, &p.Confidence, &p.Method, &p.Flags); err != nil {
			prow.Close()
			return d, err
		}
		if p.Flags == nil {
			p.Flags = []string{}
		}
		d.Pages = append(d.Pages, p)
	}
	prow.Close()
	irows, err := s.pool.Query(ctx, itemSelect+` WHERE user_id = $1::uuid AND document_id = $2::uuid ORDER BY kind, position`, uid, docID)
	if err != nil {
		return d, err
	}
	defer irows.Close()
	for irows.Next() {
		it, err := scanItem(irows)
		if err != nil {
			return d, err
		}
		d.Items = append(d.Items, it)
	}
	d.Statement = statement
	return d, irows.Err()
}

const statement = "Suggestions come from simple, visible rules applied to the text layer of your document. Confidences rank how clear the evidence was; they are not probabilities, and nothing here is verified. Nothing is used elsewhere until you confirm it."

const itemSelect = `SELECT id::text, kind, level, position, parent_position, label, value, original_value, page_number, confidence, method, status, updated_at FROM document_extractions`

func scanItem(r pgx.Row) (Stored, error) {
	var it Stored
	err := r.Scan(&it.ID, &it.Kind, &it.Level, &it.Position, &it.Parent, &it.Label, &it.Value, &it.Original, &it.Page, &it.Confidence, &it.Method, &it.Status, &it.UpdatedAt)
	return it, err
}

func (s *PGStore) List(ctx context.Context, uid string) ([]Summary, error) {
	rows, err := s.pool.Query(ctx, `
SELECT d.id::text, d.title, d.filename, d.page_count, COALESCE(a.status, 'not_analysed'), a.doc_type, a.doc_type_confidence, a.text_confidence,
       (SELECT count(*)::int FROM document_extractions e WHERE e.document_id = d.id AND e.user_id = d.user_id AND e.status = 'suggested' AND e.kind <> 'heading')
  FROM documents d LEFT JOIN document_analyses a ON a.document_id = d.id AND a.user_id = d.user_id
 WHERE d.user_id = $1::uuid ORDER BY d.created_at DESC LIMIT 200`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		if err := rows.Scan(&x.DocumentID, &x.Title, &x.Filename, &x.PageCount, &x.Status, &x.DocType, &x.TypeConfidence, &x.TextConfidence, &x.Pending); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// UpdateItem sets confirmed, rejected or suggested (undo); with a value the item becomes corrected and the
// first original value is kept.
func (s *PGStore) UpdateItem(ctx context.Context, uid, itemID, status string, value *string) (Stored, error) {
	var row pgx.Row
	if value != nil {
		row = s.pool.QueryRow(ctx, `UPDATE document_extractions SET original_value = COALESCE(original_value, value), value = $3, status = 'corrected', updated_at = now()
 WHERE user_id = $1::uuid AND id = $2::uuid RETURNING id::text, kind, level, position, parent_position, label, value, original_value, page_number, confidence, method, status, updated_at`, uid, itemID, *value)
	} else {
		row = s.pool.QueryRow(ctx, `UPDATE document_extractions SET status = $3, updated_at = now()
 WHERE user_id = $1::uuid AND id = $2::uuid RETURNING id::text, kind, level, position, parent_position, label, value, original_value, page_number, confidence, method, status, updated_at`, uid, itemID, status)
	}
	it, err := scanItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, ErrNotFound
	}
	return it, err
}

func (s *PGStore) MarkReviewed(ctx context.Context, uid, docID string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE document_analyses SET reviewed_at = now(), status = 'ready' WHERE user_id = $1::uuid AND document_id = $2::uuid`, uid, docID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
