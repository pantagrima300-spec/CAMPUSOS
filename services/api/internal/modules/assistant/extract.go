package assistant

import (
	"bytes"
	"errors"
	"fmt"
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
		return nil, ErrNoText
	}
	if total > MaxTextBytes {
		return nil, ErrTextTooBig
	}
	return pages, nil
}

// extractPDF reads text page by page. The parser is third-party code fed untrusted input, so a
// panic on a malformed file is converted into an error instead of crashing the API.
func extractPDF(data []byte) (pages []Page, err error) {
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
