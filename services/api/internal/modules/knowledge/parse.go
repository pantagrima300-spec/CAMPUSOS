package knowledge

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ParsedNode is one suggestion from ParseHierarchy. Parent is an index into the same slice, or -1.
type ParsedNode struct {
	Kind       string
	Title      string
	Parent     int
	Confidence float32
	Method     string
}

var (
	unitRe     = regexp.MustCompile(`(?i)^(unit|module|chapter)\s+([ivxlc]+|\d+)\b\s*[:.\-–—]?\s*(.*)$`)
	numberRe   = regexp.MustCompile(`^\(?(\d+(?:\.\d+)*)[.)]?\s+(.*)$`)
	bulletRe   = regexp.MustCompile(`^(?:[-*•–·]|[a-zA-Z][.)])\s+(.*)$`)
	errTooMany = errors.New("too many items in one import")
)

// Heuristic confidences. They rank how much structure the text itself showed; they are not probabilities
// and have not been calibrated against anything.
const (
	confHeading  = 0.9
	confNumbered = 0.7
	confPlain    = 0.5
)

// ParseHierarchy turns pasted syllabus text into a unit > topic > subtopic outline using only visible cues:
// "Unit 3: ..." headings, numbering ("1.", "1.1") and indentation. It guesses nothing else: lines without
// those cues become topics under the current unit, and everything it returns is a suggestion for the student
// to review. It returns how many lines it skipped (too long, empty after cleaning, or duplicates).
func ParseHierarchy(text string) (nodes []ParsedNode, skipped int, err error) {
	type line struct {
		indent int
		text   string
	}
	var lines []line
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		indent := 0
		for _, r := range raw {
			if r == ' ' {
				indent++
			} else if r == '\t' {
				indent += 4
			} else {
				break
			}
		}
		lines = append(lines, line{indent, strings.TrimSpace(raw)})
	}
	// The shallowest indent among non-heading lines is the topic level.
	minIndent := -1
	for _, l := range lines {
		if unitRe.MatchString(l.text) {
			continue
		}
		if minIndent < 0 || l.indent < minIndent {
			minIndent = l.indent
		}
	}

	seen := map[string]bool{}
	unit, topic := -1, -1
	add := func(kind, title string, parent int, conf float32, method string) int {
		title = cleanTitle(strings.Trim(title, " \t.:;,-–—"))
		key := kind + "\x00" + strings.ToLower(title)
		if title == "" || utf8.RuneCountInString(title) > 200 || seen[key] {
			skipped++
			return -1
		}
		seen[key] = true
		nodes = append(nodes, ParsedNode{Kind: kind, Title: title, Parent: parent, Confidence: conf, Method: method})
		return len(nodes) - 1
	}

	for _, l := range lines {
		if m := unitRe.FindStringSubmatch(l.text); m != nil {
			title := strings.TrimSpace(m[1] + " " + m[2])
			if rest := strings.TrimSpace(m[3]); rest != "" {
				title += ": " + rest
			}
			unit = add(KindUnit, title, -1, confHeading, "syllabus_import:heading")
			topic = -1
			if unit < 0 { // a repeated heading: keep adding under the earlier one
				for i := range nodes {
					if nodes[i].Kind == KindUnit && strings.EqualFold(nodes[i].Title, title) {
						unit = i
					}
				}
			}
			if len(nodes) > MaxImportNodes {
				return nil, 0, errTooMany
			}
			continue
		}
		body, conf, method, deep := l.text, float32(confPlain), "syllabus_import:plain", l.indent > minIndent
		if m := numberRe.FindStringSubmatch(body); m != nil {
			body, conf, method = m[2], confNumbered, "syllabus_import:numbered"
			if strings.Contains(m[1], ".") {
				deep = true
			}
		} else if m := bulletRe.FindStringSubmatch(body); m != nil {
			body = m[1]
		}
		if deep && l.indent > minIndent && conf == confPlain {
			conf, method = confNumbered, "syllabus_import:indented"
		}
		// Items on one line separated by semicolons are siblings.
		for _, part := range strings.Split(body, ";") {
			if deep && topic >= 0 {
				add(KindSubtopic, part, topic, conf, method)
			} else {
				topic = add(KindTopic, part, unit, conf, method)
			}
		}
		if len(nodes) > MaxImportNodes {
			return nil, 0, errTooMany
		}
	}
	return nodes, skipped, nil
}
