package assistant

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

const (
	MaxDocuments    = 50
	MaxQuestion     = 4000
	maxSelectedDocs = 10
	contextChunks   = 6 // excerpts shown to the model for ask / explain / hint
	readChunks      = 8 // excerpts for quiz / summarise
	candidatePool   = 20
	historyTurns    = 6
	defaultTitle    = "New conversation"
)

// Options configures the handler. Generator and Embedder may be nil: the feature then degrades
// honestly (see Status) instead of returning invented output.
type Options struct {
	Generator  Generator
	Embedder   Embedder
	DailyLimit int // questions per student per rolling 24 hours
	Now        func() time.Time
	// Rate-limit bursts (zero = production defaults). Tests raise them; limits stay on.
	AskBurst, UploadBurst int
	// MinSimilarity drops vector matches below this cosine similarity (0 = keep all).
	MinSimilarity float64
}

type Handler struct {
	store  Store
	gen    Generator
	emb    Embedder
	daily  int
	minSim float64
	now    func() time.Time
	log    *slog.Logger

	upLim, askLim, searchLim *limiters
}

func NewHandler(s Store, log *slog.Logger, o Options) *Handler {
	h := &Handler{store: s, gen: o.Generator, emb: o.Embedder, daily: o.DailyLimit, minSim: o.MinSimilarity, now: o.Now, log: log,
		upLim: newLimiters(0.1, orDefault(o.UploadBurst, 6)), askLim: newLimiters(0.5, orDefault(o.AskBurst, 5)), searchLim: newLimiters(2, 10)}
	if h.now == nil {
		h.now = time.Now
	}
	if h.daily <= 0 {
		h.daily = 60
	}
	return h
}

func orDefault(v, d int) int {
	if v > 0 {
		return v
	}
	return d
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/status", h.user(h.status))
	r.Put("/consent", h.user(h.grantConsent))
	r.Delete("/consent", h.user(h.revokeConsent))

	r.Get("/documents", h.user(h.listDocuments))
	r.Post("/documents", h.user(h.upload))
	r.Get("/documents/{id}", h.user(h.getDocument))
	r.Patch("/documents/{id}", h.user(h.updateDocument))
	r.Delete("/documents/{id}", h.user(h.deleteDocument))
	r.Post("/documents/{id}/reprocess", h.user(h.reprocess))
	r.Get("/documents/{id}/chunks", h.user(h.documentChunks))
	r.Post("/search", h.user(h.search))

	r.Get("/conversations", h.user(h.listConversations))
	r.Post("/conversations", h.user(h.createConversation))
	r.Get("/conversations/{id}", h.user(h.getConversation))
	r.Patch("/conversations/{id}", h.user(h.renameConversation))
	r.Delete("/conversations/{id}", h.user(h.deleteConversation))
	r.Post("/conversations/{id}/messages", h.user(h.ask))
	return r
}

// ---- plumbing ----

type userFunc func(w http.ResponseWriter, r *http.Request, uid string)

func (h *Handler) user(fn userFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Uploads and model calls can outlast the server-wide 60 s write timeout.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(150 * time.Second))
		uid, ok := auth.UserID(r.Context())
		if !ok {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		fn(w, r, uid)
	}
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrBadRef):
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects"}))
	case errors.Is(err, ErrProviderBusy):
		httpx.WriteError(w, &httpx.Error{Status: 503, Code: "ai_busy", Message: "the AI provider is busy; try again in a minute"})
	case errors.Is(err, ErrProvider), errors.Is(err, context.DeadlineExceeded):
		h.log.Warn("ai provider failure", "err", err.Error()) // never logs request or response bodies
		httpx.WriteError(w, &httpx.Error{Status: 502, Code: "ai_failed", Message: "the AI provider could not complete this request; try again"})
	default:
		httpx.WriteError(w, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !catalog.IsUUID(id) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return id, true
}

type limiters struct {
	mu  sync.Mutex
	m   map[string]*rate.Limiter
	rps rate.Limit
	b   int
}

func newLimiters(rps float64, burst int) *limiters {
	return &limiters{m: map[string]*rate.Limiter{}, rps: rate.Limit(rps), b: burst}
}

func (l *limiters) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.m) > 5000 { // bound memory: forget idle limiters (they refill to full anyway)
		for k, v := range l.m {
			if v.Tokens() >= float64(l.b) {
				delete(l.m, k)
			}
		}
	}
	lim, ok := l.m[key]
	if !ok {
		lim = rate.NewLimiter(l.rps, l.b)
		l.m[key] = lim
	}
	return lim.Allow()
}

func tooMany() *httpx.Error {
	return &httpx.Error{Status: 429, Code: "rate_limited", Message: "too many requests; wait a moment and try again"}
}

// needConsent returns an error unless the student agreed to send text to the AI provider.
func (h *Handler) needConsent(ctx context.Context, uid string) error {
	ok, err := h.store.Consent(ctx, uid)
	if err != nil {
		return err
	}
	if !ok {
		return &httpx.Error{Status: 403, Code: "consent_required", Message: "agree to send your document text to the AI provider before using this feature"}
	}
	return nil
}

// ---- status and consent ----

type statusDTO struct {
	Generation     bool   `json:"generation"`      // questions can be answered
	Embeddings     bool   `json:"embeddings"`      // semantic retrieval is on (otherwise keyword only)
	Model          string `json:"model,omitempty"` // generation model name
	EmbedModel     string `json:"embed_model,omitempty"`
	Consent        bool   `json:"consent"`
	DailyLimit     int    `json:"daily_limit"`
	DailyRemaining int    `json:"daily_remaining"`
	MaxUploadBytes int    `json:"max_upload_bytes"`
	MaxDocuments   int    `json:"max_documents"`
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request, uid string) {
	consent, err := h.store.Consent(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	used, err := h.store.CountUserMessagesSince(r.Context(), uid, h.now().Add(-24*time.Hour))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	s := statusDTO{Generation: h.gen != nil, Embeddings: h.emb != nil, Consent: consent, DailyLimit: h.daily,
		DailyRemaining: max(0, h.daily-used), MaxUploadBytes: MaxUploadBytes, MaxDocuments: MaxDocuments}
	if h.gen != nil {
		s.Model = h.gen.Name()
	}
	if h.emb != nil {
		s.EmbedModel = h.emb.Model()
	}
	httpx.WriteJSON(w, http.StatusOK, s)
}

func (h *Handler) grantConsent(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.store.SetConsent(r.Context(), uid, true); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeConsent(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.store.SetConsent(r.Context(), uid, false); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- documents ----

func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request, uid string) {
	ds, err := h.store.ListDocuments(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": ds})
}

func (h *Handler) getDocument(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.store.GetDocument(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

type docResponse struct {
	Document
	Warning string `json:"warning,omitempty"` // e.g. embeddings unavailable: keyword search only
}

func cleanFilename(s string) string {
	s = filepath.Base(strings.ReplaceAll(s, "\\", "/"))
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = strings.ToValidUTF8(s, "")
	if s == "." || s == "/" || s == "" {
		s = "document"
	}
	if len(s) > 255 {
		s = s[:255]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

func cleanTitle(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	for utf8.RuneCountInString(s) > 200 {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request, uid string) {
	if !h.upLim.allow(uid) {
		httpx.WriteError(w, tooMany())
		return
	}
	if h.emb != nil {
		if err := h.needConsent(r.Context(), uid); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	n, err := h.store.CountDocuments(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if n >= MaxDocuments {
		httpx.WriteError(w, httpx.Conflict("document_limit", "you have reached the limit of 50 documents; delete one first"))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil { // file parts beyond 1 MiB spill to disk, not memory
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteError(w, &httpx.Error{Status: 413, Code: "too_large", Message: "file is larger than 8 MiB"})
			return
		}
		httpx.WriteError(w, httpx.BadRequest("send the file as multipart/form-data with a field named \"file\""))
		return
	}
	defer r.MultipartForm.RemoveAll() //nolint:errcheck
	f, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": "choose a file to upload"}))
		return
	}
	defer f.Close()
	data, err := readAll(f, MaxUploadBytes)
	if err != nil {
		httpx.WriteError(w, &httpx.Error{Status: 413, Code: "too_large", Message: "file is larger than 8 MiB"})
		return
	}
	if len(data) == 0 {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": "the file is empty"}))
		return
	}

	filename := cleanFilename(hdr.Filename)
	kind, err := DetectKind(filename, data)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	title := cleanTitle(r.FormValue("title"))
	if title == "" {
		title = cleanTitle(strings.TrimSuffix(filename, filepath.Ext(filename)))
	}
	if title == "" {
		title = "Untitled document"
	}
	var subjectID string
	if sid := r.FormValue("subject_id"); sid != "" {
		if !catalog.IsUUID(sid) {
			httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects"}))
			return
		}
		subjectID = sid
	}

	pages, err := Extract(kind, data)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	chunks, err := ChunkPages(pages)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	nc, model, warning := h.embedChunks(r.Context(), chunks)
	doc, err := h.store.CreateDocument(r.Context(), uid, NewDocument{
		Title: title, Filename: filename, Mime: kind.Mime, SubjectID: subjectID, SizeBytes: len(data),
		PageCount: pageCount(kind, pages), Text: joinPages(pages), EmbeddingModel: model, Chunks: nc,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, docResponse{Document: doc, Warning: warning})
}

func readAll(r io.Reader, limit int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("too large")
	}
	return b, nil
}

func pageCount(k Kind, pages []Page) int {
	if k.Mime != "application/pdf" {
		return 0
	}
	return len(pages)
}

// joinPages stores pages separated by form feed, so reprocessing keeps true page numbers.
func joinPages(pages []Page) string {
	parts := make([]string, len(pages))
	for i, p := range pages {
		parts[i] = p.Text
	}
	return strings.Join(parts, "\f")
}

func splitPages(text, mime string) []Page {
	if mime != "application/pdf" {
		return []Page{{Number: 0, Text: text}}
	}
	parts := strings.Split(text, "\f")
	pages := make([]Page, len(parts))
	for i, p := range parts {
		pages[i] = Page{Number: i + 1, Text: p}
	}
	return pages
}

// embedChunks adds vectors when an embedder is configured. A provider failure is not fatal: the
// document is still saved and searchable by keyword, and the warning says so.
func (h *Handler) embedChunks(ctx context.Context, chunks []Chunk) (out []NewChunk, model, warning string) {
	out = make([]NewChunk, len(chunks))
	for i, c := range chunks {
		out[i] = NewChunk{Chunk: c}
	}
	if h.emb == nil {
		return out, "", "Semantic search is not configured on this server; this document is searched by keyword."
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Content
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	vecs, err := h.emb.Embed(ctx, texts)
	if err != nil {
		h.log.Warn("embedding failed", "err", err.Error())
		return out, "", "The embedding provider failed, so this document is searched by keyword only. Use Reprocess to retry."
	}
	for i := range out {
		out[i].Vector = vecs[i]
	}
	return out, h.emb.Model(), ""
}

type docPatch struct {
	Title     string  `json:"title"`
	SubjectID *string `json:"subject_id"`
}

func (h *Handler) updateDocument(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in docPatch
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Title = cleanTitle(in.Title)
	if in.Title == "" {
		httpx.WriteError(w, httpx.Validation(map[string]string{"title": "enter a title (up to 200 characters)"}))
		return
	}
	if in.SubjectID != nil && !catalog.IsUUID(*in.SubjectID) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"subject_id": "choose one of your subjects"}))
		return
	}
	d, err := h.store.UpdateDocument(r.Context(), uid, id, in.Title, in.SubjectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) deleteDocument(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.store.DeleteDocument(r.Context(), uid, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) reprocess(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if !h.upLim.allow(uid) {
		httpx.WriteError(w, tooMany())
		return
	}
	if h.emb != nil {
		if err := h.needConsent(r.Context(), uid); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	text, mime, err := h.store.DocumentText(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	pages := splitPages(text, mime)
	chunks, err := ChunkPages(pages)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	nc, model, warning := h.embedChunks(r.Context(), chunks)
	pc := 0
	if mime == "application/pdf" {
		pc = len(pages)
	}
	d, err := h.store.ReplaceChunks(r.Context(), uid, id, model, nc, pc)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, docResponse{Document: d, Warning: warning})
}

func (h *Handler) documentChunks(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.store.GetDocument(r.Context(), uid, id); err != nil {
		h.fail(w, r, err)
		return
	}
	after, limit := -1, 50
	if v := r.URL.Query().Get("after"); v != "" {
		if n, ok := atoi(v); ok && n >= -1 {
			after = n
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, ok := atoi(v); ok && n >= 1 && n <= 100 {
			limit = n
		}
	}
	cs, err := h.store.DocumentChunks(r.Context(), uid, id, after, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": cs})
}

func atoi(s string) (int, bool) {
	n := 0
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	if s == "" || len(s) > 9 {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}
