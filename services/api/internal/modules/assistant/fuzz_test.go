package assistant

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Fuzz targets for code that parses untrusted student uploads or untrusted model output.
// `go test` runs only the seed corpus (fast, deterministic); to explore, run for example:
//   go test ./internal/modules/assistant -run '^$' -fuzz FuzzExtractPDF -fuzztime 60s
// Invariants are checked, not just "does not crash": bounded output, valid text, bounded time.

func within(t *testing.T, limit time.Duration, f func()) {
	t.Helper()
	start := time.Now()
	f()
	if d := time.Since(start); d > limit {
		t.Fatalf("took %s (limit %s): possible algorithmic blow-up", d, limit)
	}
}

func FuzzExtractPDF(f *testing.F) {
	f.Add(tinyPDF("Photosynthesis converts light to chemical energy"))
	f.Add(tinyPDF(""))
	f.Add([]byte("%PDF-1.4\n"))
	f.Add([]byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 1 0 R >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF"))
	f.Add([]byte("%PDF-1.4\n/Encrypt << /Filter /Standard >>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		within(t, 10*time.Second, func() {
			pages, err := Extract(Kind{"application/pdf"}, data)
			if err != nil && err != ErrNoText && err != ErrTextTooBig && pages != nil {
				t.Fatalf("pages returned with unexpected error %v", err)
			}
			if len(pages) > maxPDFPages {
				t.Fatalf("%d pages exceeds the limit", len(pages))
			}
			total := 0
			for i, p := range pages {
				if !utf8.ValidString(p.Text) || strings.ContainsRune(p.Text, 0) {
					t.Fatalf("page %d text is not clean", i)
				}
				if p.Number != i+1 {
					t.Fatalf("page numbering broken: %d at index %d", p.Number, i)
				}
				total += len(p.Text)
			}
			if err == nil && total > MaxTextBytes {
				t.Fatal("text over the limit was accepted")
			}
			n, perr := PDFPageCount(data)
			if perr == nil && n < 0 {
				t.Fatal("negative page count")
			}
		})
	})
}

func FuzzDetectAndExtractText(f *testing.F) {
	f.Add("notes.txt", []byte("hello\n\nworld"))
	f.Add("a.md", []byte("# Title\r\n\r\ntext"))
	f.Add("x", []byte{0xff, 0xfe, 0})
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		k, err := DetectKind(name, data)
		if err != nil {
			return
		}
		if k.Mime == "application/pdf" {
			return // covered by FuzzExtractPDF
		}
		pages, err := Extract(k, data)
		if err != nil {
			return
		}
		for _, p := range pages {
			if !utf8.ValidString(p.Text) || strings.ContainsRune(p.Text, 0) {
				t.Fatal("extracted text is not clean")
			}
		}
	})
}

func FuzzChunkPages(f *testing.F) {
	f.Add("Mitochondria produce ATP.\n\nSecond paragraph here.", 1)
	f.Add(strings.Repeat("word ", 1000), 2)
	f.Add(strings.Repeat("a", 5000), 3)
	f.Add(strings.Repeat("日本語。", 800), 0)
	f.Fuzz(func(t *testing.T, text string, page int) {
		if len(text) > 1<<20 {
			t.Skip()
		}
		pages := []Page{{Number: page, Text: text}}
		within(t, 5*time.Second, func() {
			a, err := ChunkPages(pages)
			if err != nil {
				return
			}
			b, _ := ChunkPages(pages)
			if len(a) != len(b) {
				t.Fatal("chunking is not deterministic")
			}
			if len(a) > MaxChunks+1 {
				t.Fatalf("%d chunks", len(a))
			}
			for i, c := range a {
				if c.Index != i || c.Page != page {
					t.Fatalf("bad chunk metadata %+v", c)
				}
				if c.Content == "" || !utf8.ValidString(c.Content) {
					t.Fatalf("empty or invalid chunk %d", i)
				}
				if n := utf8.RuneCountInString(c.Content); n > chunkMax {
					t.Fatalf("chunk %d has %d characters (max %d)", i, n, chunkMax)
				}
			}
		})
	})
}

func FuzzSplitOCRPages(f *testing.F) {
	f.Add("=== PAGE 1 ===\nhello\n=== PAGE 2 ===\nworld", 2)
	f.Add("=== PAGE 2 ===\nx\n=== PAGE 1 ===\ny", 2)
	f.Add("", 1)
	f.Add("=== PAGE 1 ===\n=== PAGE 1 ===", 1)
	f.Fuzz(func(t *testing.T, reply string, pages int) {
		if pages < 0 || pages > 1000 || len(reply) > 1<<20 {
			t.Skip()
		}
		out, err := SplitOCRPages(reply, pages)
		if err == nil && len(out) != pages {
			t.Fatalf("accepted a reply with %d pages when %d were expected", len(out), pages)
		}
		if err != nil && out != nil {
			t.Fatal("pages returned with an error")
		}
	})
}
