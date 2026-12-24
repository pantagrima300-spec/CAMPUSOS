// Package docintel analyses a student's already-uploaded documents: per-page text quality with flags,
// headings, a rule-based document type, metadata and (for syllabi) a suggested topic outline. Every item
// carries a page, a method and a confidence, and stays a suggestion until the student confirms it.
// The engine is deterministic and has no external dependencies; its confidences are heuristic scores, not
// probabilities, and the document-type rules are measured only on a small self-written set (see docs).
package docintel

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// EngineVersion changes whenever any rule, threshold or formula below changes.
const EngineVersion = "1.0"

const (
	FlagLowText = "low_text"
	FlagGarbled = "garbled"
	FlagTable   = "table_suspected"
	FlagMath    = "math_suspected"
	FlagFigure  = "figure_suspected"
	// FlagOCR marks a page whose text was transcribed by an AI vision model. The readability score cannot say
	// whether the transcription is right, so every such page is flagged for the student to check.
	FlagOCR = "ocr_unverified"

	MethodOCRVision = "ocr_vision"
	maxHeadings     = 200
	maxHeadingLen   = 80
)

type PageInfo struct {
	Number     int      `json:"page_number"`
	Chars      int      `json:"chars"`
	Confidence float32  `json:"confidence"`
	Method     string   `json:"method"`
	Flags      []string `json:"flags"`
}

var (
	tableGapRe = regexp.MustCompile(`\S( {2,}|\t)\S`)
	figureRe   = regexp.MustCompile(`(?im)^\s*(figure|fig\.)\s*\d+`)
	mathLineRe = regexp.MustCompile(`[=<>≤≥≠≈]\s*[^ ]*[\^_/√∑∫∂π]|[\^_]\{|\\(frac|sum|int|sqrt)`)
	mathSyms   = "∑∫√≤≥≠≈±∂π∞∈∀∃λθ"
)

// AnalysePage scores how trustworthy the page's text looks and flags content a text layer cannot give us
// faithfully. Confidence = wordlike x (1 - min(1, 10 x garble)) x min(1, chars/150) where wordlike is the
// share of tokens that are plain 2 to 20 letter words (digits, punctuation and symbol runs lower it) and
// garble is the share of characters that are neither letters, digits, punctuation, symbols nor spaces
// (this includes U+FFFD). It measures "does this look like readable text", not whether the text is correct.
func AnalysePage(number int, text, method string) PageInfo {
	p := analysePage(number, text, method)
	if method == MethodOCRVision {
		p.Flags = append(p.Flags, FlagOCR)
	}
	return p
}

func analysePage(number int, text, method string) PageInfo {
	p := PageInfo{Number: number, Method: method, Flags: []string{}}
	total, garble := 0, 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if r == utf8.RuneError || !(unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)) {
			garble++
		}
	}
	p.Chars = total
	words, wordlike := 0, 0
	for _, tok := range strings.Fields(text) {
		words++
		t := strings.TrimFunc(tok, unicode.IsPunct)
		n := utf8.RuneCountInString(t)
		ok := n >= 2 && n <= 20
		for _, r := range t {
			if !unicode.IsLetter(r) {
				ok = false
				break
			}
		}
		if ok {
			wordlike++
		}
	}
	if total == 0 || words == 0 {
		p.Flags = append(p.Flags, FlagLowText)
		return p
	}
	g := float64(garble) / float64(total)
	conf := float64(wordlike) / float64(words)
	if f := 10 * g; f < 1 {
		conf *= 1 - f
	} else {
		conf = 0
	}
	if f := float64(total) / 150; f < 1 {
		conf *= f
	}
	p.Confidence = float32(conf)
	if total < 150 {
		p.Flags = append(p.Flags, FlagLowText)
	}
	if g > 0.05 {
		p.Flags = append(p.Flags, FlagGarbled)
	}
	if tableSuspected(text) {
		p.Flags = append(p.Flags, FlagTable)
	}
	if mathSuspected(text) {
		p.Flags = append(p.Flags, FlagMath)
	}
	if figureRe.MatchString(text) {
		p.Flags = append(p.Flags, FlagFigure)
	}
	return p
}

// tableSuspected: three or more consecutive lines that each contain a column-like gap (two or more spaces,
// a tab) or a pipe-separated row.
func tableSuspected(text string) bool {
	run := 0
	for _, l := range strings.Split(text, "\n") {
		if tableGapRe.MatchString(l) || strings.Count(l, "|") >= 2 {
			run++
			if run >= 3 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

// mathSuspected: at least three math symbols, or two lines that look like formulas.
func mathSuspected(text string) bool {
	syms := 0
	for _, r := range text {
		if strings.ContainsRune(mathSyms, r) {
			syms++
		}
	}
	if syms >= 3 {
		return true
	}
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if mathLineRe.MatchString(l) {
			n++
		}
	}
	return n >= 2
}

// TextConfidence is the character-weighted mean page confidence (0 for an empty document).
func TextConfidence(pages []PageInfo) float32 {
	var sum, w float64
	for _, p := range pages {
		sum += float64(p.Confidence) * float64(p.Chars)
		w += float64(p.Chars)
	}
	if w == 0 {
		return 0
	}
	return float32(sum / w)
}

type Heading struct {
	Text       string
	Page       int
	Confidence float32
	Method     string
}

var (
	headKeywordRe  = regexp.MustCompile(`(?i)^(unit|module|chapter|section|part)\s+([ivxlc]+|\d+)\b`)
	headNumberedRe = regexp.MustCompile(`^\d+(\.\d+){0,2}[.)]?\s+\p{L}`)
)

// DetectHeadings finds short standalone lines that look like headings, using only visible cues:
// "Unit/Chapter/Module N" (0.85), numbered titles (0.65), ALL CAPS lines (0.55) and short Title Case lines
// without a final full stop (0.35). Confidence orders the cues; it is not a probability.
func DetectHeadings(pages []string) []Heading {
	var out []Heading
	for i, text := range pages {
		lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
		for j, raw := range lines {
			l := strings.TrimSpace(raw)
			if l == "" || utf8.RuneCountInString(l) > maxHeadingLen || utf8.RuneCountInString(l) < 3 {
				continue
			}
			if strings.HasSuffix(l, ".") && !headNumberedRe.MatchString(l) {
				continue
			}
			alone := j == 0 || strings.TrimSpace(lines[j-1]) == ""
			var conf float32
			var method string
			switch {
			case headKeywordRe.MatchString(l):
				conf, method = 0.85, "heading:keyword"
			case headNumberedRe.MatchString(l) && alone && !strings.HasSuffix(l, ","):
				conf, method = 0.65, "heading:numbered"
			case alone && isAllCaps(l):
				conf, method = 0.55, "heading:caps"
			case alone && isTitleCase(l):
				conf, method = 0.35, "heading:titlecase"
			default:
				continue
			}
			out = append(out, Heading{Text: l, Page: i + 1, Confidence: conf, Method: method})
			if len(out) >= maxHeadings {
				return out
			}
		}
	}
	return out
}

func isAllCaps(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if !unicode.IsUpper(r) {
				return false
			}
		}
	}
	return letters >= 3
}

func isTitleCase(s string) bool {
	words := strings.Fields(s)
	if len(words) < 2 || len(words) > 10 {
		return false
	}
	caps := 0
	for _, w := range words {
		r, _ := utf8.DecodeRuneInString(w)
		if unicode.IsUpper(r) {
			caps++
		}
	}
	return caps*2 >= len(words)+1 && !strings.ContainsAny(s, ",;:")
}

type Meta struct {
	Label      string
	Value      string
	Page       int
	Confidence float32
	Method     string
}

var (
	courseCodeRe = regexp.MustCompile(`\b([A-Z]{2,5})[ -]?(\d{3,4}[A-Z]?)\b`)
	creditsRe    = regexp.MustCompile(`(?i)\b(\d{1,2}(?:\.\d)?)\s*credits?\b|\bcredits?\s*[:=]?\s*(\d{1,2}(?:\.\d)?)\b`)
	yearRe       = regexp.MustCompile(`\b(20\d\d(?:\s*[-–/]\s*(?:20)?\d\d)?)\b`)
)

// ExtractMetadata reads a course code, credits and an academic year from the first two pages only (that is
// where they appear in syllabi and papers). It returns the first match of each. These are strings that
// look like such values; they are not verified against any institutional record.
func ExtractMetadata(pages []string) []Meta {
	var out []Meta
	seen := map[string]bool{}
	for i, text := range pages {
		if i >= 2 {
			break
		}
		add := func(label, v, method string, conf float32) {
			if !seen[label] {
				seen[label] = true
				out = append(out, Meta{Label: label, Value: v, Page: i + 1, Confidence: conf, Method: method})
			}
		}
		if m := courseCodeRe.FindStringSubmatch(text); m != nil {
			add("course_code", m[1]+" "+m[2], "metadata:course_code_pattern", 0.6)
		}
		if m := creditsRe.FindStringSubmatch(text); m != nil {
			v := m[1]
			if v == "" {
				v = m[2]
			}
			add("credits", v, "metadata:credits_pattern", 0.7)
		}
		if m := yearRe.FindStringSubmatch(text); m != nil {
			add("year", strings.Join(strings.Fields(m[1]), ""), "metadata:year_pattern", 0.5)
		}
	}
	return out
}
