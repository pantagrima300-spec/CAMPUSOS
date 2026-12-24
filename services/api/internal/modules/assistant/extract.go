package assistant

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

const (
	MaxUploadBytes = 8 << 20 // 8 MiB per file
	MaxTextBytes   = 2 << 20 // 2 MiB of extracted text kept per document
	maxPDFPages    = 300
)

var (
	ErrUnsupported = errors.New("unsupported file type: upload a PDF, .txt or .md file")
	ErrNoText      = errors.New("no extractable text found (scanned or image-only PDFs need OCR, which is not supported)")
	ErrTextTooBig  = errors.New("document has too much text; split it into smaller files")
)

// Kind is the detected document format. The client-supplied Content-Type is never trusted.
type Kind struct{ Mime string }

// DetectKind decides the format from the content first (PDF magic bytes) and the file name second.
func DetectKind(filename string, data []byte) (Kind, error) {
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		return Kind{"application/pdf"}, nil
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return Kind{}, ErrUnsupported
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".md", ".markdown":
		return Kind{"text/markdown"}, nil
	case ".txt", ".text", "":
		return Kind{"text/plain"}, nil
	}
	return Kind{}, ErrUnsupported
}

// Extract returns the document text split into pages (a single page 0 for plain text).
func Extract(kind Kind, data []byte) (pages []Page, err error) {
	switch kind.Mime {
	case "text/plain", "text/markdown":
		pages = []Page{{Number: 0, Text: string(data)}}
	case "application/pdf":
		pages, err = extractPDF(data)
		if err != nil {
			return nil, err
		}
	default:
		return nil, ErrUnsupported
	}
	total := 0
	for i := range pages {
		pages[i].Text = normalise(pages[i].Text)
		total += len(pages[i].Text)
	}
	if total == 0 {
		// The pages are returned with the error so a scanned PDF can still be stored (with its page count) to wait for OCR.
		return pages, ErrNoText
	}
	if total > MaxTextBytes {
		return nil, ErrTextTooBig
	}
	return pages, nil
}

// extractPDF reads text page by page, in an isolated worker process when one is configured (see pdfworker.go).
// The parser is third-party code fed untrusted input.
func extractPDF(data []byte) ([]Page, error) {
	r, err := runPDF("extract", data)
	if err != nil {
		return nil, err
	}
	if err := r.err(); err != nil {
		return nil, err
	}
	pages := make([]Page, len(r.Pages))
	for i, p := range r.Pages {
		pages[i] = Page{Number: p.N, Text: p.Text}
	}
	return pages, nil
}

func extractPDFUnguarded(data []byte) (pages []Page, err error) {
	defer func() {
		if r := recover(); r != nil {
			pages, err = nil, fmt.Errorf("could not read this PDF (it may be corrupt or encrypted)")
		}
	}()
	rd, e := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, fmt.Errorf("could not read this PDF (it may be corrupt or encrypted)")
	}
	n := rd.NumPage()
	if n > maxPDFPages {
		return nil, fmt.Errorf("PDF has %d pages; the limit is %d", n, maxPDFPages)
	}
	for i := 1; i <= n; i++ {
		pg := rd.Page(i)
		txt := ""
		if !pg.V.IsNull() {
			if t, e := pg.GetPlainText(nil); e == nil { // one unreadable page should not discard the rest
				txt = t
			}
		}
		pages = append(pages, Page{Number: i, Text: txt}) // keep empty pages so numbering stays true
	}
	return pages, nil
}

// PDFPageCount returns the number of pages without extracting text, with the same isolation as extractPDF.
func PDFPageCount(data []byte) (int, error) {
	r, err := runPDF("count", data)
	if err != nil {
		return 0, err
	}
	if err := r.err(); err != nil {
		return 0, err
	}
	return r.Count, nil
}

func pdfPageCount(data []byte) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = 0, fmt.Errorf("could not read this PDF (it may be corrupt or encrypted)")
		}
	}()
	rd, e := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return 0, fmt.Errorf("could not read this PDF (it may be corrupt or encrypted)")
	}
	return rd.NumPage(), nil
}

// checkInflateBudget inflates every zlib stream in the file into a counter and fails once the total passes budget.
func checkInflateBudget(data []byte, budget int64) error {
	remaining := budget
	pos := 0
	for {
		i := bytes.Index(data[pos:], []byte("stream"))
		if i < 0 {
			return nil
		}
		start := pos + i + len("stream")
		pos = start
		if start >= 3 && bytes.HasSuffix(data[:start], []byte("endstream")) {
			continue
		}
		// the data begins after a CRLF or LF
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		} else {
			continue
		}
		zr, err := zlib.NewReader(bytes.NewReader(data[start:]))
		if err != nil {
			continue // not a zlib stream
		}
		n, _ := io.Copy(io.Discard, io.LimitReader(zr, remaining+1))
		zr.Close()
		remaining -= n
		if remaining < 0 {
			return ErrPDFTooComplex
		}
	}
}
