package planner

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxImportTopics = 200
	MaxTitleRunes   = 200
	MaxImportBytes  = 64 << 10
)

// Leading list markers: "1.", "2)", "-", "*", bullets, "a)", and headings like "Unit 3:" or "Module IV -".
var markerRe = regexp.MustCompile(`(?i)^\s*(?:(?:unit|module|chapter|topic|week|lecture)\s+(?:[ivxlc]+|\d+)\s*[:.\-–—]\s*|\(?\d+(?:\.\d+)*[.)]\s+|[-*•–—]\s+|\(?[a-z][.)]\s+)`)

// ParseSyllabus turns pasted syllabus text into a list of topic titles: one per line or semicolon-separated
// item, with list markers removed. Blank lines and bare headings ("Unit 1") are skipped; duplicates
// (ignoring case) are dropped; very long lines are skipped rather than truncated, and counted.
// It never guesses at structure beyond that, so students review the result and edit it.
func ParseSyllabus(text string) (titles []string, skipped int) {
	seen := map[string]bool{}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' || r == ';' }) {
		t := strings.TrimSpace(markerRe.ReplaceAllString(line, ""))
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || bareHeading.MatchString(t) {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTitleRunes {
			skipped++
			continue
		}
		k := strings.ToLower(t)
		if seen[k] {
			skipped++
			continue
		}
		seen[k] = true
		if len(titles) == MaxImportTopics {
			skipped++
			continue
		}
		titles = append(titles, t)
	}
	return titles, skipped
}

var bareHeading = regexp.MustCompile(`(?i)^(?:unit|module|chapter|week|lecture)\s+(?:[ivxlc]+|\d+)$`)
