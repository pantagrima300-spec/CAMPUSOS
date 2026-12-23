package pyq

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Parsed is one question recognised in a paper's text. The recognition is a set of plain, inspectable
// heuristics (numbering, marks, option lines, a few verbs); every result is shown to the student as a
// suggestion to review, never trusted silently.
type Parsed struct {
	Label  string
	Prompt string
	Marks  *int
	Kind   string
}

var (
	ErrNoQuestions = errors.New("no questions recognised")
	ErrTooMany     = errors.New("too many questions in one paper")

	qStart     = regexp.MustCompile(`(?i)^\s*(?:q(?:uestion)?\.?\s*)?(\d{1,3})\s*[.):]\s*(.*)$`)
	boundary   = regexp.MustCompile(`(?i)^\s*(?:(?:section|part|group)\s+[a-z0-9]+\b|attempt\b|answer\s+(?:any|all|the)\b|note\s*:|instructions?\b)`)
	optionLine = regexp.MustCompile(`(?i)^\s*\(?([a-e])[).]\s+\S`)
	marksTail  = regexp.MustCompile(`(?i)[\[(]\s*(\d{1,3})\s*(?:marks?|m)?\s*[\])]\s*$`)
	marksWord  = regexp.MustCompile(`(?i)\b(\d{1,3})\s*marks?\b`)
	numericCue = regexp.MustCompile(`(?i)^\s*(?:calculate|compute|evaluate|solve|find the (?:value|number|time|height|total|average|area|probability))\b`)
	shortCue   = regexp.MustCompile(`(?i)^\s*(?:define|state|what is|what are|list|name|write (?:a )?short note|give (?:an )?example)\b`)
	longCue    = regexp.MustCompile(`(?i)^\s*(?:explain|discuss|describe|derive|compare|illustrate|elaborate|write (?:an )?(?:algorithm|program))\b`)
	conceptCue = regexp.MustCompile(`(?i)\b(?:why|justify|differentiate|distinguish|how does|how do|what happens)\b`)
)

const (
	MaxPerPaper   = 200
	MaxPromptRune = 4000
)

// ParseQuestions splits the text of a paper into questions. Sub-parts such as (a) and (b) stay inside
// their parent question. A new top-level number is accepted when it follows the previous one or restarts
// at 1 (a new section); anything else is treated as a continuation of the current question.
func ParseQuestions(text string) ([]Parsed, error) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\f", "\n").Replace(text)
	type cur struct {
		label string
		lines []string
	}
	var out []Parsed
	var c *cur
	last := 0
	flush := func() {
		if c == nil {
			return
		}
		p := build(c.label, c.lines)
		if utf8.RuneCountInString(p.Prompt) >= 6 {
			out = append(out, p)
		}
		c = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if boundary.MatchString(line) {
			flush()
			continue
		}
		if m := qStart.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n == last+1 || n == 1 || (last == 0 && c == nil) {
				flush()
				last = n
				c = &cur{label: "Q" + m[1], lines: []string{m[2]}}
				continue
			}
		}
		if c != nil {
			c.lines = append(c.lines, strings.TrimSpace(line))
		}
	}
	flush()
	if len(out) == 0 {
		return nil, ErrNoQuestions
	}
	if len(out) > MaxPerPaper {
		return nil, ErrTooMany
	}
	return out, nil
}

func build(label string, lines []string) Parsed {
	prompt := strings.TrimSpace(strings.Join(lines, "\n"))
	if utf8.RuneCountInString(prompt) > MaxPromptRune {
		prompt = string([]rune(prompt)[:MaxPromptRune])
	}
	p := Parsed{Label: label, Prompt: prompt, Marks: findMarks(prompt)}
	p.Kind = Classify(prompt, p.Marks)
	return p
}

func findMarks(s string) *int {
	pick := func(m []string) *int {
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > 100 {
			return nil
		}
		return &n
	}
	if m := marksTail.FindStringSubmatch(s); m != nil {
		return pick(m)
	}
	if m := marksTail.FindStringSubmatch(firstLine(s)); m != nil { // marks printed after the stem, before sub-parts
		return pick(m)
	}
	all := marksWord.FindAllStringSubmatch(s, -1)
	if len(all) > 0 {
		return pick(all[len(all)-1])
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Classify guesses the question type from its wording and marks. It is a heuristic: the student can
// change the type, and a guess is labelled as one.
func Classify(prompt string, marks *int) string {
	letters := map[string]bool{}
	for _, l := range strings.Split(prompt, "\n") {
		if m := optionLine.FindStringSubmatch(l); m != nil {
			letters[strings.ToLower(m[1])] = true
		}
	}
	if len(letters) >= 3 {
		return "mcq"
	}
	switch {
	case numericCue.MatchString(prompt) && strings.ContainsAny(prompt, "0123456789"):
		return "numerical"
	case conceptCue.MatchString(firstLine(prompt)): // sub-parts such as "(b) why ..." do not decide the type
		return "conceptual"
	case longCue.MatchString(prompt):
		return "long"
	case shortCue.MatchString(prompt):
		return "short"
	}
	if marks != nil {
		if *marks >= 8 {
			return "long"
		}
		return "short"
	}
	if utf8.RuneCountInString(prompt) > 300 {
		return "long"
	}
	return "short"
}

// ---- similarity ----

var stop = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "are": true, "what": true, "which": true, "from": true,
	"its": true, "their": true, "any": true, "all": true, "not": true, "can": true, "has": true, "have": true, "how": true, "marks": true,
	"mark": true, "write": true, "short": true, "note": true, "following": true, "given": true, "using": true, "explain": true, "define": true,
	"state": true, "discuss": true, "describe": true, "briefly": true, "give": true, "differentiate": true, "between": true, "about": true,
}

// Tokens lowercases, drops stop-words and marks, and strips a trailing plural "s". Digits are kept.
func Tokens(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		if len(w) < 3 && !isDigits(w) || stop[w] {
			continue
		}
		out = append(out, w)
	}
	return out
}

func isDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

// Similarity is the Jaccard overlap of the two questions' word sets, 0 to 1. It is a lexical measure:
// it sees shared words, not shared meaning. Questions with fewer than 3 distinct words score 0.
func Similarity(a, b string) float64 {
	return jaccard(set(Tokens(a)), set(Tokens(b)))
}

func set(t []string) map[string]bool {
	m := make(map[string]bool, len(t))
	for _, w := range t {
		m[w] = true
	}
	return m
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) < 3 || len(b) < 3 {
		return 0
	}
	inter := 0
	for w := range a {
		if b[w] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}
