package docintel

import (
	"strings"
	"testing"
	"time"
)

// Fuzz targets for the analysis engine, which runs on text from untrusted uploads and OCR output.
//   go test ./internal/modules/docintel -run '^$' -fuzz FuzzAnalyse -fuzztime 60s

func FuzzAnalyse(f *testing.F) {
	f.Add("Unit 1: Introduction\n1.1 Basics\nFigure 1 shows x = y^2\n\nTable  a   b   c", "text_layer", "")
	f.Add("SYLLABUS\nCourse code CS101\nUnit I\nUnit II", "ocr_vision", "syllabus")
	f.Add(strings.Repeat("\x00\xff", 100), "", "")
	f.Add(strings.Repeat("Chapter 1\n", 5000), "plain_text", "notes")
	f.Fuzz(func(t *testing.T, text, method, override string) {
		if len(text) > 1<<19 {
			t.Skip()
		}
		pages := strings.Split(text, "\f")
		start := time.Now()
		a := Analyse(pages, method, override)
		if d := time.Since(start); d > 10*time.Second {
			t.Fatalf("took %s", d)
		}
		if len(a.Pages) != len(pages) {
			t.Fatalf("%d analyses for %d pages", len(a.Pages), len(pages))
		}
		if a.TextConfidence < 0 || a.TextConfidence > 1 {
			t.Fatalf("document confidence %v out of range", a.TextConfidence)
		}
		for _, p := range a.Pages {
			if p.Confidence < 0 || p.Confidence > 1 {
				t.Fatalf("page confidence %v out of range", p.Confidence)
			}
		}
		if len(a.Items) > 2000 {
			t.Fatalf("%d suggested items: unbounded output", len(a.Items))
		}
		for _, it := range a.Items {
			if it.Confidence < 0 || it.Confidence > 1 {
				t.Fatalf("item confidence %v out of range", it.Confidence)
			}
		}
		switch a.Status {
		case "ready", "needs_review":
		default:
			t.Fatalf("unknown status %q", a.Status)
		}
	})
}
