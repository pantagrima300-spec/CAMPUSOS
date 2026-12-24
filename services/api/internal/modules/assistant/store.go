package assistant

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrBadRef   = errors.New("subject or document does not belong to this student")
)

// ---- DTOs (JSON shapes are mirrored by packages/api-contracts) ----

type Document struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Filename       string    `json:"filename"`
	MimeType       string    `json:"mime_type"`
	SizeBytes      int       `json:"size_bytes"`
	SubjectID      *string   `json:"subject_id"`
	PageCount      int       `json:"page_count"`
	ChunkCount     int       `json:"chunk_count"`
	EmbeddingModel *string   `json:"embedding_model"` // null: keyword search only
	CreatedAt      time.Time `json:"created_at"`
	// TextSource says where the stored text came from: "extracted" (the file's own text layer or plain text) or
	// "ocr_vision" (transcribed by an external vision model; unverified until the student checks it).
	TextSource string `json:"text_source"`
	// NeedsOCR is true for a scanned PDF that has no text yet.
	NeedsOCR bool `json:"needs_ocr"`
	// HasOriginal is true when the uploaded file is kept, so the document can be reprocessed.
	HasOriginal bool `json:"has_original"`
}

type ChunkView struct {
	ID            string `json:"id"`
	DocumentID    string `json:"document_id"`
	DocumentTitle string `json:"document_title"`
	Index         int    `json:"index"`
	Page          int    `json:"page"` // 0 = none
	Content       string `json:"content"`
}

type SourceView struct {
	Ref   int       `json:"ref"`
	Score float64   `json:"score"`
	Chunk ChunkView `json:"chunk"`
}

type Conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MessageView struct {
	ID        string       `json:"id"`
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	Mode      string       `json:"mode"`
	Basis     *string      `json:"basis"` // assistant messages: grounded | general | insufficient
	Model     *string      `json:"model"`
	CreatedAt time.Time    `json:"created_at"`
	Sources   []SourceView `json:"sources"`
	Actions   []ActionView `json:"actions"` // proposals the student can confirm; empty for most messages
}

// NewChunk is a chunk plus its optional vector, as written by CreateDocument / Reprocess.
type NewChunk struct {
	Chunk
	Vector []float32
}

type NewDocument struct {
	Title, Filename, Mime string
	SubjectID             string
	SizeBytes, PageCount  int
	Text                  string
	EmbeddingModel        string
	Chunks                []NewChunk
	Original              []byte // the uploaded file, kept for reprocessing
	NeedsOCR              bool   // a scanned PDF stored without text
}

// TextReplace is a new text for an existing document: re-extracted from the original, or transcribed by OCR.
type TextReplace struct {
	Text           string
	Source         string // extracted | ocr_vision
	EmbeddingModel string
	Chunks         []NewChunk
	PageCount      int
	OCRPages       int    // when > 0 an OCR run is logged for the daily quota
	OCRModel       string // model that did the OCR
}

type NewMessage struct {
	ConversationID, Role, Content string
	Mode                          Mode
	Basis, Model                  string
	InputTokens, OutputTokens     int
}

type CitedSource struct {
	Ref     int
	ChunkID string
	Score   float64
}

// Store is implemented by PGStore. Every method takes the student's id and filters by it.
type Store interface {
	Consent(ctx context.Context, uid string) (bool, error)
	SetConsent(ctx context.Context, uid string, on bool) error

	CountDocuments(ctx context.Context, uid string) (int, error)
	CreateDocument(ctx context.Context, uid string, d NewDocument) (Document, error)
	ListDocuments(ctx context.Context, uid string) ([]Document, error)
	GetDocument(ctx context.Context, uid, id string) (Document, error)
	DocumentText(ctx context.Context, uid, id string) (text, mime string, err error)
	UpdateDocument(ctx context.Context, uid, id, title string, subjectID *string) (Document, error)
	ReplaceChunks(ctx context.Context, uid, id string, embeddingModel string, chunks []NewChunk, pageCount int) (Document, error)
	// Original returns the stored upload and its MIME type; ErrNotFound when the student has no such document,
	// ErrNoOriginal when the document predates originals being kept.
	Original(ctx context.Context, uid, id string) (data []byte, mime string, err error)
	ReplaceText(ctx context.Context, uid, id string, t TextReplace) (Document, error)
	// OCRPagesSince counts the pages sent to OCR by the student since the given time.
	OCRPagesSince(ctx context.Context, uid string, since time.Time) (int, error)
	DeleteDocument(ctx context.Context, uid, id string) error
	DocumentChunks(ctx context.Context, uid, id string, after, limit int) ([]ChunkView, error)
	// OwnedDocuments returns how many of ids belong to the student.
	OwnedDocuments(ctx context.Context, uid string, ids []string) (int, error)

	KeywordSearch(ctx context.Context, uid string, docIDs []string, query string, limit int) ([]string, error)
	VectorSearch(ctx context.Context, uid string, docIDs []string, model string, vec []float32, minSim float64, limit int) ([]string, error)
	OrderedChunkIDs(ctx context.Context, uid string, docIDs []string, limit int) ([]string, error)
	Chunks(ctx context.Context, uid string, ids []string) (map[string]ChunkView, error)

	CreateConversation(ctx context.Context, uid, title string) (Conversation, error)
	ListConversations(ctx context.Context, uid string) ([]Conversation, error)
	GetConversation(ctx context.Context, uid, id string) (Conversation, error)
	RenameConversation(ctx context.Context, uid, id, title string) error
	DeleteConversation(ctx context.Context, uid, id string) error
	Messages(ctx context.Context, uid, conversationID string) ([]MessageView, error)

	// Actions (see actions.go). Every method is scoped to the student.
	ListSubjectRefs(ctx context.Context, uid string) ([]SubjectRef, error)
	CountActionsSince(ctx context.Context, uid string, since time.Time) (int, error)
	CreateActions(ctx context.Context, uid, conversationID, messageID string, actions []NewAction, expires time.Time) ([]ActionView, error)
	ActionsForMessages(ctx context.Context, uid string, messageIDs []string) (map[string][]ActionView, error)
	// ClaimAction atomically moves a waiting, unexpired proposal to "confirmed" so it can run only once.
	ClaimAction(ctx context.Context, uid, id string) (storedAction, int, error)
	FinishAction(ctx context.Context, uid, id, status, errText string) error
	CancelAction(ctx context.Context, uid, id string) (bool, error)
	GetActionView(ctx context.Context, uid, id string) (ActionView, error)

	RecentTurns(ctx context.Context, uid, conversationID string, n int) ([]Msg, error)
	CountUserMessagesSince(ctx context.Context, uid string, since time.Time) (int, error)
	AddMessage(ctx context.Context, uid string, m NewMessage, sources []CitedSource) (string, error)
	DeleteMessage(ctx context.Context, uid, id string) error
}
