package docintel

import (
	"strings"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
)

// Item is one extracted suggestion with provenance.
type Item struct {
	Kind           string  `json:"kind"` // heading, syllabus_item, metadata
	Level          string  `json:"level"`
	Position       int     `json:"position"`
	ParentPosition *int    `json:"parent_position"`
	Label          string  `json:"label"`
	Value          string  `json:"value"`
	Page           int     `json:"page_number"`
	Confidence     float32 `json:"confidence"`
	Method         string  `json:"method"`
}

type Analysis struct {
	Pages          []PageInfo     `json:"pages"`
	TextConfidence float32        `json:"text_confidence"`
	Class          Classification `json:"classification"`
	Items          []Item         `json:"items"`
	Status         string         `json:"status"`
}

// Analyse runs the whole engine on a document's pages (1-based numbering is assigned here). The syllabus
// outline is only suggested for documents classified as syllabus; a student who overrides the type to
// syllabus triggers it on the next analysis. Status is needs_review when there is anything for the student
// to confirm or any page looks unreliable.
func Analyse(pages []string, method string, typeOverride string) Analysis {
	a := Analysis{Pages: []PageInfo{}, Items: []Item{}}
	for i, t := range pages {
		a.Pages = append(a.Pages, AnalysePage(i+1, t, method))
	}
	a.TextConfidence = TextConfidence(a.Pages)
	all := strings.Join(pages, "\n")
	a.Class = Classify(all)
	if typeOverride != "" {
		a.Class = Classification{Type: typeOverride, Confidence: 1, Evidence: []Evidence{}}
	}
	pos := 0
	for _, m := range ExtractMetadata(pages) {
		a.Items = append(a.Items, Item{Kind: "metadata", Position: pos, Label: m.Label, Value: m.Value, Page: m.Page, Confidence: m.Confidence, Method: m.Method})
		pos++
	}
	for i, h := range DetectHeadings(pages) {
		a.Items = append(a.Items, Item{Kind: "heading", Position: i, Value: clip(h.Text), Page: h.Page, Confidence: h.Confidence, Method: h.Method})
	}
	if a.Class.Type == TypeSyllabus && len(all) <= 120_000 {
		if nodes, _, err := knowledge.ParseHierarchy(all); err == nil {
			for i, n := range nodes {
				lvl := n.Kind
				if lvl != "unit" && lvl != "topic" {
					lvl = "subtopic"
				}
				it := Item{Kind: "syllabus_item", Level: lvl, Position: i, Value: clip(n.Title), Page: pageOf(pages, n.Title), Confidence: n.Confidence, Method: n.Method}
				if n.Parent >= 0 {
					p := n.Parent
					it.ParentPosition = &p
				}
				a.Items = append(a.Items, it)
			}
		}
	}
	a.Status = "ready"
	for _, p := range a.Pages {
		if len(p.Flags) > 0 && p.Chars > 0 {
			a.Status = "needs_review"
		}
	}
	for _, it := range a.Items {
		if it.Kind == "syllabus_item" || it.Kind == "metadata" {
			a.Status = "needs_review"
		}
	}
	if a.TextConfidence < 0.5 {
		a.Status = "needs_review"
	}
	return a
}

func clip(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 300 {
		r = r[:300]
	}
	return string(r)
}

// pageOf returns the first page whose text contains the title (1-based), or 1 when it cannot be located.
func pageOf(pages []string, title string) int {
	t := strings.TrimSpace(title)
	if t == "" {
		return 1
	}
	for i, p := range pages {
		if strings.Contains(p, t) {
			return i + 1
		}
	}
	return 1
}
