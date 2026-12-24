package assistant

import (
	"context"
	"errors"
	"fmt"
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

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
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
	Generator Generator
	Embedder  Embedder
	// OCR reads scanned PDFs through an external vision model. Nil means scanned PDFs cannot be read.
	OCR        OCR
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
	ocr    OCR
	daily  int
	minSim float64
	now    func() time.Time
	log    *slog.Logger
	audit  audit.Func

	dispatch http.Handler // the full API router, set by the server so confirmed actions can run (nil: actions off)

	upLim, askLim, searchLim *limiters

	ocrMu     sync.Mutex
	ocrActive map[string]bool // students with an OCR run in progress (one at a time, so the daily quota cannot be raced)
}

func NewHandler(s Store, log *slog.Logger, o Options) *Handler {
	h := &Handler{audit: audit.Noop, store: s, gen: o.Generator, emb: o.Embedder, ocr: o.OCR, daily: o.DailyLimit, minSim: o.MinSimilarity, now: o.Now, log: log,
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

// WithAudit records document and consent events (ids only, never content).
func (h *Handler) WithAudit(f audit.Func) *Handler { h.audit = f; return h }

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
	r.Post("/conversations/{id}/messages/stream", h.user(h.askStream))
	r.Post("/actions/{id}/confirm", h.user(h.confirmAction))
	r.Post("/actions/{id}/cancel", h.user(h.cancelAction))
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
	OCR            bool   `json:"ocr"` // scanned PDFs can be read, by an external vision model, after confirmation
	OCRMaxPages    int    `json:"ocr_max_pages"`
	OCRPagesLeft   int    `json:"ocr_pages_left"` // of today's quota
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
		DailyRemaining: max(0, h.daily-used), MaxUploadBytes: MaxUploadBytes, MaxDocuments: MaxDocuments, OCR: h.ocr != nil, OCRMaxPages: MaxOCRPages}
	if h.ocr != nil {
		ocrUsed, err := h.store.OCRPagesSince(r.Context(), uid, h.now().Add(-24*time.Hour))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		s.OCRPagesLeft = max(0, OCRDailyPages-ocrUsed)
	}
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
	h.audit(r.Context(), uid, "ai.consent_granted")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeConsent(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.store.SetConsent(r.Context(), uid, false); err != nil {
		h.fail(w, r, err)
		return
	}
	h.audit(r.Context(), uid, "ai.consent_revoked")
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
	scanned := errors.Is(err, ErrNoText) && kind.Mime == "application/pdf" && len(pages) > 0
	if errors.Is(err, ErrPDFBusy) {
		httpx.WriteError(w, &httpx.Error{Status: 503, Code: "busy", Message: err.Error()})
		return
	}
	if err != nil && !scanned {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	if scanned {
		// A PDF with no text layer is a scan. Keep it (with its original) so it can be read with OCR later, but
		// nothing is searchable or analysable until then.
		doc, err := h.store.CreateDocument(r.Context(), uid, NewDocument{
			Title: title, Filename: filename, Mime: kind.Mime, SubjectID: subjectID, SizeBytes: len(data),
			PageCount: len(pages), Original: data, NeedsOCR: true,
		})
		if err != nil {
			h.fail(w, r, err)
			return
		}
		h.audit(r.Context(), uid, "doc.uploaded:"+doc.ID)
		httpx.WriteJSON(w, http.StatusCreated, docResponse{Document: doc, Warning: "This PDF has no text layer, so it looks like a scan. It is saved but not searchable yet. Use \"Read with OCR\" to extract its text; that sends the file to an external AI service and asks for your confirmation first."})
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
		PageCount: pageCount(kind, pages), Text: joinPages(pages), EmbeddingModel: model, Chunks: nc, Original: data,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.audit(r.Context(), uid, "doc.uploaded:"+doc.ID)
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
	h.audit(r.Context(), uid, "doc.deleted:"+id)
	w.WriteHeader(http.StatusNoContent)
}

type reprocessIn struct {
	// Method: "stored_text" (default) re-chunks the text already stored; "original" extracts again from the kept
	// file; "ocr" reads a scanned PDF with the external vision model.
	Method string `json:"method"`
	// ConfirmExternal must be true for "ocr": the file leaves this server for a third party.
	ConfirmExternal bool `json:"confirm_external"`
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
	var in reprocessIn
	if r.ContentLength != 0 { // older clients send no body
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if in.Method == "" {
		in.Method = "stored_text"
	}
	if in.Method != "stored_text" && in.Method != "original" && in.Method != "ocr" {
		httpx.WriteError(w, httpx.Validation(map[string]string{"method": "must be stored_text, original or ocr"}))
		return
	}
	if h.emb != nil || in.Method == "ocr" {
		if err := h.needConsent(r.Context(), uid); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	doc, err := h.store.GetDocument(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	var (
		text   string
		pages  []Page
		source = doc.TextSource
		ocrN   int
		ocrMod string
	)
	switch in.Method {
	case "stored_text":
		if doc.NeedsOCR {
			httpx.WriteError(w, httpx.Validation(map[string]string{"method": "this scan has no text yet; use the ocr method"}))
			return
		}
		t, mime, err := h.store.DocumentText(r.Context(), uid, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		text, pages = t, splitPages(t, mime)
		ch, err := ChunkPages(pages)
		if err != nil {
			httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
			return
		}
		nc, model, warning := h.embedChunks(r.Context(), ch)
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
		return
	case "original":
		data, mime, err := h.store.Original(r.Context(), uid, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		ps, err := Extract(Kind{mime}, data)
		if err != nil {
			msg := err.Error()
			if errors.Is(err, ErrNoText) {
				msg = "the file still has no text layer; use the ocr method"
			}
			httpx.WriteError(w, httpx.Validation(map[string]string{"method": msg}))
			return
		}
		pages, text, source = ps, joinPages(ps), "extracted"
	case "ocr":
		if h.ocr == nil {
			httpx.WriteError(w, &httpx.Error{Status: 503, Code: "ocr_unavailable", Message: "no OCR provider is configured on this server, so nothing was sent anywhere"})
			return
		}
		if !in.ConfirmExternal {
			httpx.WriteError(w, httpx.Validation(map[string]string{"confirm_external": "confirm that this file will be sent to an external AI service to read it"}))
			return
		}
		data, mime, err := h.store.Original(r.Context(), uid, id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if mime != "application/pdf" {
			httpx.WriteError(w, httpx.Validation(map[string]string{"method": "OCR is only for PDF files"}))
			return
		}
		n, err := PDFPageCount(data)
		if err != nil {
			httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
			return
		}
		if n < 1 || n > MaxOCRPages {
			httpx.WriteError(w, httpx.Validation(map[string]string{"method": fmt.Sprintf("OCR reads up to %d pages at a time; this file has %d. Split it and upload the parts.", MaxOCRPages, n)}))
			return
		}
		used, err := h.store.OCRPagesSince(r.Context(), uid, h.now().Add(-24*time.Hour))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if used+n > OCRDailyPages {
			httpx.WriteError(w, &httpx.Error{Status: 429, Code: "ocr_daily_limit", Message: fmt.Sprintf("this would pass today's limit of %d OCR pages (%d used); try again tomorrow", OCRDailyPages, used)})
			return
		}
		if !h.ocrStart(uid) {
			httpx.WriteError(w, &httpx.Error{Status: 429, Code: "ocr_in_progress", Message: "an OCR run is already in progress for your account; wait for it to finish"})
			return
		}
		defer h.ocrDone(uid)
		// The server's write timeout (60 s) is shorter than an OCR run; extend it for this response only.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Minute))
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		texts, model, err := h.ocr.Transcribe(ctx, data, n)
		if err != nil {
			h.ocrFail(w, r, err)
			return
		}
		ps := make([]Page, len(texts))
		total := 0
		for i, t := range texts {
			ps[i] = Page{Number: i + 1, Text: normalise(t)}
			total += len(ps[i].Text)
		}
		if total == 0 {
			httpx.WriteError(w, &httpx.Error{Status: 422, Code: "ocr_no_text", Message: "the OCR service found no readable text in this file"})
			return
		}
		if total > MaxTextBytes {
			httpx.WriteError(w, httpx.Validation(map[string]string{"file": ErrTextTooBig.Error()}))
			return
		}
		pages, text, source, ocrN, ocrMod = ps, joinPages(ps), "ocr_vision", n, model
		h.audit(r.Context(), uid, "doc.ocr:"+id)
	}
	chunks, err := ChunkPages(pages)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"file": err.Error()}))
		return
	}
	nc, model, warning := h.embedChunks(r.Context(), chunks)
	d, err := h.store.ReplaceText(r.Context(), uid, id, TextReplace{
		Text: text, Source: source, EmbeddingModel: model, Chunks: nc, PageCount: len(pages), OCRPages: ocrN, OCRModel: ocrMod,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if source == "ocr_vision" {
		warning = strings.TrimSpace("This text was transcribed by an AI vision model from your scan. It is not checked: compare it with the original before relying on it. " + warning)
	}
	httpx.WriteJSON(w, http.StatusOK, docResponse{Document: d, Warning: warning})
}

func (h *Handler) ocrStart(uid string) bool {
	h.ocrMu.Lock()
	defer h.ocrMu.Unlock()
	if h.ocrActive == nil {
		h.ocrActive = map[string]bool{}
	}
	if h.ocrActive[uid] {
		return false
	}
	h.ocrActive[uid] = true
	return true
}

func (h *Handler) ocrDone(uid string) {
	h.ocrMu.Lock()
	delete(h.ocrActive, uid)
	h.ocrMu.Unlock()
}

func (h *Handler) ocrFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrOCRBadReply):
		h.log.Warn("ocr reply rejected", "err", err.Error())
		httpx.WriteError(w, &httpx.Error{Status: 502, Code: "ocr_bad_reply", Message: "the OCR service did not return the pages in the expected form, so nothing was saved; try again or use fewer pages"})
	case errors.Is(err, ErrProviderBusy):
		httpx.WriteError(w, &httpx.Error{Status: 503, Code: "ai_busy", Message: "the AI provider is busy; try again in a minute"})
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		httpx.WriteError(w, &httpx.Error{Status: 504, Code: "ocr_timeout", Message: "reading the file took too long; try fewer pages"})
	default:
		h.log.Warn("ocr failed", "err", err.Error())
		httpx.WriteError(w, &httpx.Error{Status: 502, Code: "ocr_failed", Message: "the OCR service could not read this file; try again"})
	}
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
