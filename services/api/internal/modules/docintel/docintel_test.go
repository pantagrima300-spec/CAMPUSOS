package docintel

import (
	"strings"
	"testing"
)

const prose = "The scheduler places each study session inside a free interval and keeps a break between sessions so that the day never exceeds the configured limit for studying. "

func TestPageConfidenceAndFlags(t *testing.T) {
	good := AnalysePage(1, strings.Repeat(prose, 3), "text_layer")
	if good.Confidence < 0.8 || len(good.Flags) != 0 {
		t.Fatalf("clean page: %+v", good)
	}
	empty := AnalysePage(2, "   \n ", "text_layer")
	if empty.Confidence != 0 || !has(empty.Flags, FlagLowText) {
		t.Fatalf("empty page: %+v", empty)
	}
	short := AnalysePage(3, "Page intentionally left blank", "text_layer")
	if !has(short.Flags, FlagLowText) || short.Confidence >= good.Confidence {
		t.Fatalf("short page: %+v", short)
	}
	garbled := AnalysePage(4, strings.Repeat("\ufffd\ufffd x\x01\x02 ", 80), "text_layer")
	if !has(garbled.Flags, FlagGarbled) || garbled.Confidence > 0.2 {
		t.Fatalf("garbled page: %+v", garbled)
	}
	symbols := AnalysePage(5, strings.Repeat("12 34 5.6 | 7 8 9 ## ", 30), "text_layer")
	if symbols.Confidence > 0.3 {
		t.Fatalf("numeric noise should score low: %+v", symbols)
	}
}

func TestTableMathFigureFlags(t *testing.T) {
	table := "Name    Marks    Grade\nAsha    82       A\nRavi    74       B\nMeena   91       A+\n" + prose + prose
	if p := AnalysePage(1, table, "t"); !has(p.Flags, FlagTable) {
		t.Fatalf("table not flagged: %v", p.Flags)
	}
	if p := AnalysePage(1, prose+prose+"\nSome text here\nwith two  gaps in one line only\n", "t"); has(p.Flags, FlagTable) {
		t.Fatal("single gapped line flagged as a table")
	}
	maths := "The energy is E = mc^2 and the sum is ∑ x_i with ∫ f(x) dx ≤ √2 π.\n" + prose + prose
	if p := AnalysePage(1, maths, "t"); !has(p.Flags, FlagMath) {
		t.Fatalf("math not flagged: %v", p.Flags)
	}
	fig := prose + prose + "\nFigure 3 shows the pipeline.\n"
	if p := AnalysePage(1, fig, "t"); !has(p.Flags, FlagFigure) {
		t.Fatalf("figure not flagged: %v", p.Flags)
	}
}

func TestTextConfidenceWeighting(t *testing.T) {
	if TextConfidence(nil) != 0 {
		t.Fatal("empty document confidence")
	}
	c := TextConfidence([]PageInfo{{Chars: 900, Confidence: 0.9}, {Chars: 100, Confidence: 0.1}})
	if c < 0.80 || c > 0.83 {
		t.Fatalf("weighted mean: %v", c)
	}
}

func TestHeadings(t *testing.T) {
	pages := []string{
		"UNIT 1: Arrays and Pointers\n\nThis unit introduces how arrays are laid out in memory and how pointers refer to them.\n\n1.2 Pointer arithmetic\nAdding an integer moves the pointer by whole elements.\n\nSORTING ALGORITHMS\n\nBubble sort is simple. It is slow.",
		"Chapter 3 Graphs\nWe now define a graph formally, as a pair of sets.",
	}
	hs := DetectHeadings(pages)
	got := map[string]Heading{}
	for _, h := range hs {
		got[h.Text] = h
	}
	for _, want := range []string{"UNIT 1: Arrays and Pointers", "1.2 Pointer arithmetic", "SORTING ALGORITHMS", "Chapter 3 Graphs"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing heading %q in %v", want, hs)
		}
	}
	if got["Chapter 3 Graphs"].Page != 2 {
		t.Error("page number wrong")
	}
	if _, ok := got["Bubble sort is simple. It is slow."]; ok {
		t.Error("sentence taken as heading")
	}
	if got["UNIT 1: Arrays and Pointers"].Confidence <= got["SORTING ALGORITHMS"].Confidence {
		t.Error("keyword cue should outrank caps")
	}
}

func TestMetadata(t *testing.T) {
	ms := ExtractMetadata([]string{"Course Code: CS 2101\nCredits: 4\nAcademic year 2025-26\n", "BIO 1001 appears again"})
	got := map[string]string{}
	for _, m := range ms {
		got[m.Label] = m.Value
	}
	if got["course_code"] != "CS 2101" || got["credits"] != "4" || got["year"] != "2025-26" {
		t.Fatalf("metadata: %v", got)
	}
	if len(ExtractMetadata([]string{"", "", "CS 2101"})) != 0 {
		t.Fatal("metadata read beyond the first two pages")
	}
}

func TestClassifyOtherWhenWeak(t *testing.T) {
	c := Classify("A short note about my weekend. Nothing academic here at all.")
	if c.Type != TypeOther || c.Confidence > 0.3 {
		t.Fatalf("%+v", c)
	}
}

func TestClassifyCapsRepeats(t *testing.T) {
	c := Classify(strings.Repeat("assignment ", 50))
	if c.Evidence[0].Count != 3 {
		t.Fatalf("repeat cap: %+v", c.Evidence)
	}
}

func TestAnalyseSyllabusStatusAndOverride(t *testing.T) {
	text := "Syllabus\nCourse Code: CS 2101 Credits: 4\nPrerequisites: Programming\nUnit 1: Arrays\n1.1 Pointers\n1.2 Strings\nUnit 2: Trees\n2.1 Binary trees\nText Books\nReference Books\n" + strings.Repeat(prose, 2)
	a := Analyse([]string{text}, "text_layer", "")
	if a.Class.Type != TypeSyllabus || a.Status != "needs_review" {
		t.Fatalf("%+v %s", a.Class, a.Status)
	}
	var topics int
	for _, it := range a.Items {
		if it.Kind == "syllabus_item" {
			topics++
			if it.Page != 1 || it.Method == "" || it.Confidence <= 0 {
				t.Fatalf("item without provenance: %+v", it)
			}
		}
	}
	if topics < 4 {
		t.Fatalf("expected an outline, got %d items", topics)
	}
	// A student override to "other" suppresses the outline and keeps confidence 1.
	b := Analyse([]string{text}, "text_layer", TypeOther)
	if b.Class.Type != TypeOther || b.Class.Confidence != 1 {
		t.Fatalf("%+v", b.Class)
	}
	for _, it := range b.Items {
		if it.Kind == "syllabus_item" {
			t.Fatal("outline produced for a non-syllabus override")
		}
	}
}

func has(fs []string, f string) bool {
	for _, x := range fs {
		if x == f {
			return true
		}
	}
	return false
}

func TestOCRPagesAreFlaggedUnverified(t *testing.T) {
	text := strings.Repeat("The course introduces data structures and how they are implemented and analysed in practice. ", 4)
	ocr := AnalysePage(1, text, MethodOCRVision)
	plain := AnalysePage(1, text, "text_layer")
	has := func(p PageInfo) bool {
		for _, f := range p.Flags {
			if f == FlagOCR {
				return true
			}
		}
		return false
	}
	if !has(ocr) || has(plain) {
		t.Fatalf("only OCR pages carry %s: ocr=%v plain=%v", FlagOCR, ocr.Flags, plain.Flags)
	}
	if ocr.Confidence != plain.Confidence {
		t.Fatal("the readability score must not be adjusted: it never claimed to measure OCR accuracy")
	}
	if a := Analyse([]string{text}, MethodOCRVision, ""); a.Status != "needs_review" {
		t.Fatalf("a document read by OCR always needs the student's review, got %q", a.Status)
	}
	if a := Analyse([]string{text}, "text_layer", ""); a.Status == "needs_review" && len(a.Items) == 0 {
		t.Fatalf("control: ordinary prose should not need review: %+v", a.Status)
	}
	if extractionMethod(Source{Mime: "application/pdf", TextSource: "ocr_vision"}) != MethodOCRVision || extractionMethod(Source{Mime: "text/plain"}) != "plain_text" {
		t.Fatal("extractionMethod")
	}
}
