package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/docintel"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// scanPDF builds a PDF of n pages whose content streams are empty: a "scan" with no text layer.
func scanPDF(n int) []byte {
	var b strings.Builder
	var offs []int
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	b.WriteString("%PDF-1.4\n")
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	kids := make([]string, n)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i)
	}
	obj(fmt.Sprintf("2 0 obj\n<< /Type /Pages /Kids [%s] /Count %d >>\nendobj\n", strings.Join(kids, " "), n))
	for i := 0; i < n; i++ {
		obj(fmt.Sprintf("%d 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents %d 0 R >>\nendobj\n", 3+i, 3+n+i))
	}
	for i := 0; i < n; i++ {
		obj(fmt.Sprintf("%d 0 obj\n<< /Length 0 >>\nstream\n\nendstream\nendobj\n", 3+n+i))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, x)
	return []byte(b.String())
}

type fakeOCR struct {
	calls int
	err   error
	pages []string // reply pages; nil means one canned line per requested page
}

func (f *fakeOCR) Transcribe(_ context.Context, pdf []byte, pages int) ([]string, string, error) {
	f.calls++
	if f.err != nil {
		return nil, "", f.err
	}
	if f.pages != nil {
		return f.pages, "fake-vision", nil
	}
	out := make([]string, pages)
	for i := range out {
		out[i] = fmt.Sprintf("Unit %d: Photosynthesis and respiration are studied in detail on scanned page %d.", i+1, i+1)
	}
	return out, "fake-vision", nil
}

func TestOCRAndOriginals(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := auth.NewService(auth.NewPGStore(pool, log), auth.NewTokenIssuer([]byte("integration-test-secret-0123456789"), time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	build := func(ocr assistant.OCR) *httptest.Server {
		return httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
			Health: health.New(pool, "it"), Auth: auth.NewHandler(svc, false), DocIntel: docintel.NewHandler(docintel.NewPGStore(pool)),
			Assistant: assistant.NewHandler(assistant.NewPGStore(pool), log, assistant.Options{OCR: ocr, UploadBurst: 100, AskBurst: 100}).WithAudit(audit.PG(pool)),
		}))
	}
	fake := &fakeOCR{}
	ts, tsOff := build(fake), build(nil) // the second server has no OCR provider configured
	defer ts.Close()
	defer tsOff.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}
	cOff := client{t: t, base: tsOff.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emailA, emailB := "ocr-a-"+suffix+"@example.com", "ocr-b-"+suffix+"@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE email IN ($1, $2)`, emailA, emailB) })
	register := func(email string) string {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": email, "password": "a-long-enough-password", "display_name": "T"})
		if code != 201 {
			t.Fatalf("register: %d %v", code, r)
		}
		return str(r, "access_token")
	}
	tokA, tokB := register(emailA), register(emailB)
	var uidA string
	_ = pool.QueryRow(ctx, `SELECT id::text FROM users WHERE email = $1`, emailA).Scan(&uidA)
	call := func(cl client, want int, method, path, tok string, body any) map[string]any {
		t.Helper()
		code, out := cl.do(method, path, tok, body)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	upload := func(tok, filename string, data []byte) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
		part, _ := mw.CreatePart(h)
		_, _ = part.Write(data)
		_ = mw.Close()
		req, _ := http.NewRequest("POST", c.base+"/assistant/documents", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	doc := func(out map[string]any) map[string]any { return out } // the document fields sit at the top level next to "warning"

	// ---- originals are kept ----
	code, out := upload(tokA, "notes.txt", []byte("Mitochondria produce ATP through respiration. Chloroplasts run photosynthesis."))
	if code != 201 || doc(out)["has_original"] != true || doc(out)["text_source"] != "extracted" || doc(out)["needs_ocr"] != false {
		t.Fatalf("text upload: %d %v", code, out)
	}
	textID := str(doc(out), "id")
	code, out = upload(tokA, "digital.pdf", minimalPDF("Digital PDF about thermodynamics and entropy in closed systems."))
	if code != 201 || doc(out)["has_original"] != true {
		t.Fatalf("pdf upload: %d %v", code, out)
	}

	// ---- a scan is stored, not rejected, and says what it needs ----
	code, out = upload(tokA, "scan.pdf", scanPDF(3))
	d := doc(out)
	if code != 201 || d["needs_ocr"] != true || d["chunk_count"] != 0.0 || d["page_count"] != 3.0 || d["has_original"] != true || !strings.Contains(str(out, "warning"), "OCR") {
		t.Fatalf("scan upload: %d %v", code, out)
	}
	scanID := str(d, "id")
	// an empty text file is still refused: only PDFs can wait for OCR
	if code, _ = upload(tokA, "blank.txt", []byte("  \n ")); code != 422 {
		t.Fatalf("blank text: %d", code)
	}

	// ---- OCR refusals send nothing anywhere ----
	R := "/assistant/documents/" + scanID + "/reprocess"
	body := map[string]any{"method": "ocr", "confirm_external": true}
	call(c, 403, "POST", R, tokA, body) // no consent yet
	call(c, 204, "PUT", "/assistant/consent", tokA, nil)
	call(c, 422, "POST", R, tokA, map[string]any{"method": "ocr"}) // no explicit confirmation
	call(c, 204, "PUT", "/assistant/consent", tokB, nil)
	call(c, 404, "POST", R, tokB, body)                                           // someone else's document looks missing
	call(cOff, 503, "POST", R, tokA, body)                                        // no provider configured
	call(c, 422, "POST", R, tokA, map[string]any{"method": "nonsense"})           // unknown method
	call(c, 422, "POST", R, tokA, map[string]any{"method": "stored_text"})        // a scan has no text to re-chunk
	call(c, 422, "POST", R, tokA, map[string]any{"method": "original"})           // still no text layer
	call(c, 422, "POST", "/assistant/documents/"+textID+"/reprocess", tokA, body) // OCR is for PDFs only
	if fake.calls != 0 {
		t.Fatalf("the provider was called %d times by requests that must be refused", fake.calls)
	}

	// ---- a page limit ----
	_, big := upload(tokA, "big.pdf", scanPDF(assistant.MaxOCRPages+1))
	call(c, 422, "POST", "/assistant/documents/"+str(doc(big), "id")+"/reprocess", tokA, body)
	if fake.calls != 0 {
		t.Fatal("an over-long file must be refused before anything is sent")
	}

	// ---- a bad provider reply saves nothing ----
	fake.err = assistant.ErrOCRBadReply
	call(c, 502, "POST", R, tokA, body)
	fake.err = nil
	if d := call(c, 200, "GET", "/assistant/documents/"+scanID, tokA, nil); d["needs_ocr"] != true || d["chunk_count"] != 0.0 {
		t.Fatalf("a failed OCR must leave the document as it was: %v", d)
	}
	var runs int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM document_ocr_runs WHERE user_id = $1::uuid`, uidA).Scan(&runs)
	if runs != 0 {
		t.Fatalf("a failed run must not use quota: %d", runs)
	}

	// ---- success ----
	res := call(c, 200, "POST", R, tokA, body)
	d = doc(res)
	if fake.calls != 2 /* the failed attempt above and this one */ || d["text_source"] != "ocr_vision" || d["needs_ocr"] != false || d["chunk_count"].(float64) < 1 || !strings.Contains(str(res, "warning"), "not checked") {
		t.Fatalf("ocr result: calls=%d %v", fake.calls, res)
	}
	chunks := call(c, 200, "GET", "/assistant/documents/"+scanID+"/chunks", tokA, nil)
	if b, _ := json.Marshal(chunks); !strings.Contains(string(b), "Photosynthesis and respiration") {
		t.Fatalf("OCR text not stored as chunks: %s", b)
	}
	_ = pool.QueryRow(ctx, `SELECT sum(pages) FROM document_ocr_runs WHERE user_id = $1::uuid`, uidA).Scan(&runs)
	if runs != 3 {
		t.Fatalf("the run should be logged with 3 pages, got %d", runs)
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE user_id = $1::uuid AND action = $2`, uidA, "doc.ocr:"+scanID).Scan(&audits)
	if audits != 1 {
		t.Fatalf("OCR must be audited once, got %d", audits)
	}

	// ---- document analysis labels the pages as unverified OCR ----
	an := call(c, 200, "POST", "/docintel/documents/"+scanID+"/analyse", tokA, nil)
	b, _ := json.Marshal(an)
	if !strings.Contains(string(b), `"ocr_vision"`) || !strings.Contains(string(b), "ocr_unverified") || !strings.Contains(string(b), `"needs_review"`) {
		t.Fatalf("analysis of OCR text must say so and need review: %s", b)
	}

	// ---- reprocess from the original ----
	if res = call(c, 200, "POST", "/assistant/documents/"+textID+"/reprocess", tokA, map[string]any{"method": "original"}); doc(res)["text_source"] != "extracted" {
		t.Fatalf("reprocess from original: %v", res)
	}
	call(c, 200, "POST", "/assistant/documents/"+textID+"/reprocess", tokA, nil) // old clients: no body

	// ---- the daily page limit ----
	if _, err := pool.Exec(ctx, `INSERT INTO document_ocr_runs (user_id, document_id, pages, model) VALUES ($1::uuid, $2::uuid, $3, 'x')`, uidA, scanID, assistant.OCRDailyPages-4); err != nil {
		t.Fatal(err)
	}
	_, s2 := upload(tokA, "scan2.pdf", scanPDF(5))
	before := fake.calls
	call(c, 429, "POST", "/assistant/documents/"+str(doc(s2), "id")+"/reprocess", tokA, body)
	if fake.calls != before {
		t.Fatal("the daily limit must stop the request before anything is sent")
	}
	if st := call(c, 200, "GET", "/assistant/status", tokA, nil); st["ocr"] != true || st["ocr_pages_left"] != 1.0 {
		t.Fatalf("status: %v", st)
	}
	if st := call(cOff, 200, "GET", "/assistant/status", tokA, nil); st["ocr"] != false {
		t.Fatalf("status without a provider: %v", st)
	}

	// ---- deleting the document deletes the original and the log ----
	call(c, 204, "DELETE", "/assistant/documents/"+scanID, tokA, nil)
	var left int
	_ = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM document_originals WHERE document_id = $1::uuid) + (SELECT count(*) FROM document_ocr_runs WHERE document_id = $1::uuid)`, scanID).Scan(&left)
	if left != 0 {
		t.Fatalf("original or OCR log survived the document: %d", left)
	}
	call(c, 404, "GET", "/assistant/documents/"+scanID, tokB, nil)
}
