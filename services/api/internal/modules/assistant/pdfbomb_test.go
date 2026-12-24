package assistant

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func bombPDF(decompressed int) []byte {
	var z bytes.Buffer
	w, _ := zlib.NewWriterLevel(&z, 9)
	chunk := bytes.Repeat([]byte("BT (a) Tj ET\n"), 4096)
	for n := 0; n < decompressed; n += len(chunk) {
		w.Write(chunk)
	}
	w.Close()
	var b strings.Builder
	var offs []int
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	b.WriteString("%PDF-1.4\n")
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	obj(fmt.Sprintf("4 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", z.Len()))
	b.Write(z.Bytes())
	b.WriteString("\nendstream\nendobj\n")
	obj("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return []byte(b.String())
}

func TestPDFDecompressionBombIsRefusedBeforeParsing(t *testing.T) {
	data := bombPDF(80 << 20) // ~160 KiB file that inflates to 80 MiB (budget is 64 MiB)
	if len(data) > 1<<20 {
		t.Fatalf("test file unexpectedly large: %d", len(data))
	}
	start := time.Now()
	_, err := Extract(Kind{"application/pdf"}, data)
	if !errors.Is(err, ErrPDFTooComplex) {
		t.Fatalf("want ErrPDFTooComplex, got %v", err)
	}
	if _, err := PDFPageCount(data); !errors.Is(err, ErrPDFTooComplex) {
		t.Fatalf("page count must refuse the bomb too, got %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("refusal took %s; the point is to refuse cheaply", d)
	}
}

func TestInflateBudgetCountsAllStreamsAndSparesNormalFiles(t *testing.T) {
	if err := checkInflateBudget(tinyPDF("hello"), 1<<20); err != nil {
		t.Fatalf("normal PDF refused: %v", err)
	}
	one := bombPDF(1 << 20)
	if err := checkInflateBudget(one, 2<<20); err != nil {
		t.Fatalf("1 MiB stream refused under a 2 MiB budget: %v", err)
	}
	if err := checkInflateBudget(one, 512<<10); !errors.Is(err, ErrPDFTooComplex) {
		t.Fatalf("1 MiB stream must exceed a 512 KiB budget, got %v", err)
	}
	// Two streams share one budget.
	two := append(append([]byte{}, one...), one...)
	if err := checkInflateBudget(two, 1500<<10); !errors.Is(err, ErrPDFTooComplex) {
		t.Fatalf("budget must be shared across streams, got %v", err)
	}
	if err := checkInflateBudget([]byte("%PDF-1.4 stream\r\n garbage endstream stream"), 1<<20); err != nil {
		t.Fatalf("non-zlib stream data must be ignored: %v", err)
	}
}
