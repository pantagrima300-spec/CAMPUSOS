package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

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
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrBadRef
	}
	return err
}

// vectorLiteral renders a vector in pgvector's text format, so no extra driver package is needed.
func vectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ---- consent ----

func (s *PGStore) Consent(ctx context.Context, uid string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assistant_consent WHERE user_id = $1)`, uid).Scan(&ok)
	return ok, err
}

func (s *PGStore) SetConsent(ctx context.Context, uid string, on bool) error {
	if on {
		_, err := s.pool.Exec(ctx, `INSERT INTO assistant_consent (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, uid)
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM assistant_consent WHERE user_id = $1`, uid)
	return err
}

// ---- documents ----

const docCols = `d.id::text, d.title, d.filename, d.mime_type, d.size_bytes, d.subject_id::text, d.page_count,
 d.chunk_count, d.embedding_model, d.created_at, d.text_source, d.needs_ocr,
 EXISTS (SELECT 1 FROM document_originals o WHERE o.document_id = d.id AND o.user_id = d.user_id)`

func scanDoc(row pgx.Row) (Document, error) {
	var d Document
	err := row.Scan(&d.ID, &d.Title, &d.Filename, &d.MimeType, &d.SizeBytes, &d.SubjectID, &d.PageCount, &d.ChunkCount, &d.EmbeddingModel, &d.CreatedAt, &d.TextSource, &d.NeedsOCR, &d.HasOriginal)
	return d, mapErr(err)
}

func (s *PGStore) CountDocuments(ctx context.Context, uid string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM documents WHERE user_id = $1`, uid).Scan(&n)
	return n, err
}

func insertChunks(ctx context.Context, tx pgx.Tx, uid, docID string, chunks []NewChunk) error {
	b := &pgx.Batch{}
	for _, c := range chunks {
		var page *int
		if c.Page > 0 {
			p := c.Page
			page = &p
		}
		var vec *string
		if len(c.Vector) > 0 {
			v := vectorLiteral(c.Vector)
			vec = &v
		}
		b.Queue(`INSERT INTO document_chunks (document_id, user_id, chunk_index, page_number, content, embedding)
VALUES ($1, $2, $3, $4, $5, $6::vector)`, docID, uid, c.Index, page, c.Content, vec)
	}
	br := tx.SendBatch(ctx, b)
	defer br.Close()
	for range chunks {
		if _, err := br.Exec(); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func (s *PGStore) CreateDocument(ctx context.Context, uid string, d NewDocument) (Document, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO documents (user_id, subject_id, title, filename, mime_type, size_bytes, page_count, chunk_count, extracted_text, embedding_model, needs_ocr)
VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id::text`,
		uid, nullStr(d.SubjectID), d.Title, d.Filename, d.Mime, d.SizeBytes, d.PageCount, len(d.Chunks), d.Text, nullStr(d.EmbeddingModel), d.NeedsOCR).Scan(&id)
	if err != nil {
		return Document{}, mapErr(err)
	}
	if len(d.Original) > 0 {
		sum := sha256.Sum256(d.Original)
		if _, err := tx.Exec(ctx, `INSERT INTO document_originals (document_id, user_id, content, sha256) VALUES ($1::uuid, $2::uuid, $3, $4)`,
			id, uid, d.Original, hex.EncodeToString(sum[:])); err != nil {
			return Document{}, err
		}
	}
	if err := insertChunks(ctx, tx, uid, id, d.Chunks); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return s.GetDocument(ctx, uid, id)
}

func (s *PGStore) ListDocuments(ctx context.Context, uid string) ([]Document, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+docCols+` FROM documents d WHERE d.user_id = $1 ORDER BY d.created_at DESC LIMIT 200`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) GetDocument(ctx context.Context, uid, id string) (Document, error) {
	return scanDoc(s.pool.QueryRow(ctx, `SELECT `+docCols+` FROM documents d WHERE d.user_id = $1 AND d.id = $2`, uid, id))
}

func (s *PGStore) DocumentText(ctx context.Context, uid, id string) (string, string, error) {
	var text, mime string
	err := s.pool.QueryRow(ctx, `SELECT extracted_text, mime_type FROM documents WHERE user_id = $1 AND id = $2`, uid, id).Scan(&text, &mime)
	return text, mime, mapErr(err)
}

func (s *PGStore) UpdateDocument(ctx context.Context, uid, id, title string, subjectID *string) (Document, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE documents SET title = $3, subject_id = $4::uuid, updated_at = now() WHERE user_id = $1 AND id = $2`, uid, id, title, subjectID)
	if err != nil {
		return Document{}, mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return Document{}, ErrNotFound
	}
	return s.GetDocument(ctx, uid, id)
}

func (s *PGStore) ReplaceChunks(ctx context.Context, uid, id, model string, chunks []NewChunk, pageCount int) (Document, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM documents WHERE user_id = $1 AND id = $2 FOR UPDATE`, uid, id).Scan(&locked); err != nil {
		return Document{}, mapErr(err)
	}
	// Deleting the old chunks also deletes message sources that cited them: a source can only point
	// at text that still exists, never at a chunk that has since changed.
	if _, err := tx.Exec(ctx, `DELETE FROM document_chunks WHERE user_id = $1 AND document_id = $2`, uid, id); err != nil {
		return Document{}, err
	}
	if err := insertChunks(ctx, tx, uid, id, chunks); err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET chunk_count = $3, page_count = $4, embedding_model = $5, updated_at = now() WHERE user_id = $1 AND id = $2`,
		uid, id, len(chunks), pageCount, nullStr(model)); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return s.GetDocument(ctx, uid, id)
}

// ErrNoOriginal means the document was uploaded before originals were kept.
var ErrNoOriginal = errors.New("original file not stored")

func (s *PGStore) Original(ctx context.Context, uid, id string) ([]byte, string, error) {
	var data []byte
	var mime string
	err := s.pool.QueryRow(ctx, `SELECT d.mime_type, o.content FROM documents d LEFT JOIN document_originals o ON o.document_id = d.id AND o.user_id = d.user_id
		WHERE d.user_id = $1::uuid AND d.id = $2::uuid`, uid, id).Scan(&mime, &data)
	if err != nil {
		return nil, "", mapErr(err)
	}
	if len(data) == 0 {
		return nil, mime, ErrNoOriginal
	}
	return data, mime, nil
}

func (s *PGStore) ReplaceText(ctx context.Context, uid, id string, t TextReplace) (Document, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM documents WHERE user_id = $1 AND id = $2 FOR UPDATE`, uid, id).Scan(&locked); err != nil {
		return Document{}, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_chunks WHERE user_id = $1 AND document_id = $2`, uid, id); err != nil {
		return Document{}, err
	}
	if err := insertChunks(ctx, tx, uid, id, t.Chunks); err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET extracted_text = $3, text_source = $4, needs_ocr = false, chunk_count = $5, page_count = $6,
		embedding_model = $7, updated_at = now() WHERE user_id = $1 AND id = $2`,
		uid, id, t.Text, t.Source, len(t.Chunks), t.PageCount, nullStr(t.EmbeddingModel)); err != nil {
		return Document{}, err
	}
	// Earlier analysis was of different text: drop it so the student re-runs it rather than review stale items.
	for _, q := range []string{`DELETE FROM document_extractions WHERE user_id = $1 AND document_id = $2`, `DELETE FROM document_pages WHERE user_id = $1 AND document_id = $2`, `DELETE FROM document_analyses WHERE user_id = $1 AND document_id = $2`} {
		if _, err := tx.Exec(ctx, q, uid, id); err != nil {
			return Document{}, err
		}
	}
	if t.OCRPages > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO document_ocr_runs (user_id, document_id, pages, model) VALUES ($1::uuid, $2::uuid, $3, $4)`, uid, id, t.OCRPages, t.OCRModel); err != nil {
			return Document{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return s.GetDocument(ctx, uid, id)
}

func (s *PGStore) OCRPagesSince(ctx context.Context, uid string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(sum(pages), 0)::int FROM document_ocr_runs WHERE user_id = $1::uuid AND created_at >= $2`, uid, since).Scan(&n)
	return n, err
}

func (s *PGStore) DeleteDocument(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM documents WHERE user_id = $1 AND id = $2`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) DocumentChunks(ctx context.Context, uid, id string, after, limit int) ([]ChunkView, error) {
	rows, err := s.pool.Query(ctx, `
SELECT c.id::text, c.document_id::text, d.title, c.chunk_index, COALESCE(c.page_number, 0), c.content
FROM document_chunks c JOIN documents d ON d.id = c.document_id AND d.user_id = c.user_id
WHERE c.user_id = $1 AND c.document_id = $2 AND c.chunk_index > $3
ORDER BY c.chunk_index LIMIT $4`, uid, id, after, limit)
	if err != nil {
		return nil, err
	}
	return collectChunks(rows)
}

func collectChunks(rows pgx.Rows) ([]ChunkView, error) {
	defer rows.Close()
	out := []ChunkView{}
	for rows.Next() {
		var c ChunkView
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.DocumentTitle, &c.Index, &c.Page, &c.Content); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) OwnedDocuments(ctx context.Context, uid string, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM documents WHERE user_id = $1 AND id = ANY($2::uuid[])`, uid, ids).Scan(&n)
	return n, err
}

// ---- retrieval ----

// VectorSearch returns chunks by cosine similarity. Nearest-neighbour search always returns
// something, so minSim (cosine similarity, 0 = off) is the only way to say "nothing is close enough".
// Useful values depend on the embedding model: calibrate it on your own documents.

func (s *PGStore) idList(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// KeywordSearch ranks chunks by full-text match using OR semantics: a natural-language question
// rarely has every word in one chunk, so requiring all of them (the default AND) would find nothing.
func (s *PGStore) KeywordSearch(ctx context.Context, uid string, docIDs []string, query string, limit int) ([]string, error) {
	return s.idList(ctx, `
WITH q AS (
  SELECT NULLIF(replace(plainto_tsquery('english', $3)::text, '&', '|'), '')::tsquery AS tq
)
SELECT c.id::text
FROM document_chunks c, q
WHERE c.user_id = $1 AND ($2::uuid[] IS NULL OR c.document_id = ANY($2)) AND q.tq IS NOT NULL AND c.tsv @@ q.tq
ORDER BY ts_rank_cd(c.tsv, q.tq) DESC, c.id
LIMIT $4`, uid, nilIfEmpty(docIDs), query, limit)
}

func (s *PGStore) VectorSearch(ctx context.Context, uid string, docIDs []string, model string, vec []float32, minSim float64, limit int) ([]string, error) {
	return s.idList(ctx, `
SELECT c.id::text
FROM document_chunks c JOIN documents d ON d.id = c.document_id AND d.user_id = c.user_id
WHERE c.user_id = $1 AND ($2::uuid[] IS NULL OR c.document_id = ANY($2))
  AND d.embedding_model = $3 AND c.embedding IS NOT NULL AND vector_dims(c.embedding) = $4
  AND 1 - (c.embedding <=> $5::vector) >= $6
ORDER BY c.embedding <=> $5::vector, c.id
LIMIT $7`, uid, nilIfEmpty(docIDs), model, len(vec), vectorLiteral(vec), minSim, limit)
}

// OrderedChunkIDs lists chunks in reading order (document, then position), for modes that read
// material instead of searching it.
func (s *PGStore) OrderedChunkIDs(ctx context.Context, uid string, docIDs []string, limit int) ([]string, error) {
	return s.idList(ctx, `
SELECT c.id::text
FROM document_chunks c JOIN documents d ON d.id = c.document_id AND d.user_id = c.user_id
WHERE c.user_id = $1 AND ($2::uuid[] IS NULL OR c.document_id = ANY($2))
ORDER BY d.created_at, d.id, c.chunk_index
LIMIT $3`, uid, nilIfEmpty(docIDs), limit)
}

func (s *PGStore) Chunks(ctx context.Context, uid string, ids []string) (map[string]ChunkView, error) {
	out := map[string]ChunkView{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT c.id::text, c.document_id::text, d.title, c.chunk_index, COALESCE(c.page_number, 0), c.content
FROM document_chunks c JOIN documents d ON d.id = c.document_id AND d.user_id = c.user_id
WHERE c.user_id = $1 AND c.id = ANY($2::uuid[])`, uid, ids)
	if err != nil {
		return nil, err
	}
	cs, err := collectChunks(rows)
	for _, c := range cs {
		out[c.ID] = c
	}
	return out, err
}

func nilIfEmpty(ids []string) any {
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// ---- conversations and messages ----

func (s *PGStore) CreateConversation(ctx context.Context, uid, title string) (Conversation, error) {
	var c Conversation
	err := s.pool.QueryRow(ctx, `INSERT INTO assistant_conversations (user_id, title) VALUES ($1, $2) RETURNING id::text, title, updated_at`, uid, title).
		Scan(&c.ID, &c.Title, &c.UpdatedAt)
	return c, err
}

func (s *PGStore) ListConversations(ctx context.Context, uid string) ([]Conversation, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, title, updated_at FROM assistant_conversations WHERE user_id = $1 ORDER BY updated_at DESC LIMIT 100`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conversation{}
	for rows.Next() {
		var c Conversation
		if err := rows.Scan(&c.ID, &c.Title, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) GetConversation(ctx context.Context, uid, id string) (Conversation, error) {
	var c Conversation
	err := s.pool.QueryRow(ctx, `SELECT id::text, title, updated_at FROM assistant_conversations WHERE user_id = $1 AND id = $2`, uid, id).Scan(&c.ID, &c.Title, &c.UpdatedAt)
	return c, mapErr(err)
}

func (s *PGStore) RenameConversation(ctx context.Context, uid, id, title string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE assistant_conversations SET title = $3 WHERE user_id = $1 AND id = $2`, uid, id, title)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *PGStore) DeleteConversation(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM assistant_conversations WHERE user_id = $1 AND id = $2`, uid, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (s *PGStore) Messages(ctx context.Context, uid, conversationID string) ([]MessageView, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id::text, role, content, mode, basis, model, created_at FROM assistant_messages
WHERE user_id = $1 AND conversation_id = $2 ORDER BY created_at, id LIMIT 500`, uid, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MessageView{}
	idx := map[string]int{}
	for rows.Next() {
		var m MessageView
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &m.Mode, &m.Basis, &m.Model, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Sources = []SourceView{}
		idx[m.ID] = len(out)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	src, err := s.pool.Query(ctx, `
SELECT ms.message_id::text, ms.ref, ms.score, c.id::text, c.document_id::text, d.title, c.chunk_index, COALESCE(c.page_number, 0), c.content
FROM assistant_message_sources ms
JOIN assistant_messages m ON m.id = ms.message_id AND m.user_id = ms.user_id
JOIN document_chunks c ON c.id = ms.chunk_id AND c.user_id = ms.user_id
JOIN documents d ON d.id = c.document_id AND d.user_id = c.user_id
WHERE ms.user_id = $1 AND m.conversation_id = $2 ORDER BY ms.message_id, ms.ref`, uid, conversationID)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	for src.Next() {
		var mid string
		var sv SourceView
		var score float32
		if err := src.Scan(&mid, &sv.Ref, &score, &sv.Chunk.ID, &sv.Chunk.DocumentID, &sv.Chunk.DocumentTitle, &sv.Chunk.Index, &sv.Chunk.Page, &sv.Chunk.Content); err != nil {
			return nil, err
		}
		sv.Score = float64(score)
		if i, ok := idx[mid]; ok {
			out[i].Sources = append(out[i].Sources, sv)
		}
	}
	return out, src.Err()
}

func (s *PGStore) RecentTurns(ctx context.Context, uid, conversationID string, n int) ([]Msg, error) {
	rows, err := s.pool.Query(ctx, `
SELECT role, content FROM (
  SELECT role, content, created_at, id FROM assistant_messages
  WHERE user_id = $1 AND conversation_id = $2 ORDER BY created_at DESC, id DESC LIMIT $3
) t ORDER BY created_at, id`, uid, conversationID, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Msg
	for rows.Next() {
		var m Msg
		if err := rows.Scan(&m.Role, &m.Content); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) CountUserMessagesSince(ctx context.Context, uid string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM assistant_messages WHERE user_id = $1 AND role = 'user' AND created_at >= $2`, uid, since).Scan(&n)
	return n, err
}

func (s *PGStore) AddMessage(ctx context.Context, uid string, m NewMessage, sources []CitedSource) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	var in, out *int
	if m.Role == "assistant" {
		in, out = &m.InputTokens, &m.OutputTokens
	}
	err = tx.QueryRow(ctx, `
INSERT INTO assistant_messages (conversation_id, user_id, role, content, mode, basis, model, input_tokens, output_tokens)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
		m.ConversationID, uid, m.Role, m.Content, string(m.Mode), nullStr(m.Basis), nullStr(m.Model), in, out).Scan(&id)
	if err != nil {
		return "", mapErr(err)
	}
	for _, c := range sources {
		if _, err := tx.Exec(ctx, `INSERT INTO assistant_message_sources (message_id, user_id, chunk_id, ref, score) VALUES ($1, $2, $3, $4, $5)`,
			id, uid, c.ChunkID, c.Ref, float32(c.Score)); err != nil {
			return "", mapErr(err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE assistant_conversations SET updated_at = now() WHERE user_id = $1 AND id = $2`, uid, m.ConversationID); err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (s *PGStore) DeleteMessage(ctx context.Context, uid, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM assistant_messages WHERE user_id = $1 AND id = $2`, uid, id)
	return err
}
