package knowledge

import (
	"sort"
	"strings"
	"unicode"
)

var MaxLinksPerNode = 100

// Link kinds shown to the client. The relation is derived, not stored: see migration 0013.
const (
	RelExplainedBy = "EXPLAINED_BY"
	RelPractisedBy = "PRACTISED_BY"
	RelAssessedBy  = "ASSESSED_BY"
)

type LinkInput struct {
	DocumentID *string `json:"document_id"`
	QuestionID *string `json:"question_id"`
}

func (v LinkInput) Validate() map[string]string {
	f := map[string]string{}
	if (v.DocumentID == nil) == (v.QuestionID == nil) {
		f["target"] = "give either a document_id or a question_id"
		return f
	}
	optUUID(v.DocumentID, "document_id", f)
	optUUID(v.QuestionID, "question_id", f)
	return f
}

type LinkedDoc struct {
	LinkID string `json:"link_id"`
	ID     string `json:"id"`
	Title  string `json:"title"`
}

type LinkedQuestion struct {
	LinkID     string `json:"link_id"`
	ID         string `json:"id"`
	Prompt     string `json:"prompt"`
	Kind       string `json:"kind"`
	SourceKind string `json:"source_kind"`
	Relation   string `json:"relation"`
}

type Links struct {
	Documents []LinkedDoc      `json:"documents"`
	Questions []LinkedQuestion `json:"questions"`
}

// Suggestion is a lexical match the student may attach. It is computed on request and never stored.
type Suggestion struct {
	Kind    string   `json:"kind"` // document | question
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Matched []string `json:"matched"` // the words of the node's title found in the item
}

var stopwords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true, "into": true, "using": true, "its": true, "are": true, "that": true, "this": true, "introduction": true, "basics": true, "overview": true}

func tokens(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) < 3 || stopwords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// MatchTitle reports which significant words of title appear as whole words in text. It is a plain word
// match, not a semantic one: it finds "stack" in "implement a stack with two queues" and nothing cleverer.
// An item matches when it has the whole title as a phrase, or at least half of the title's words (and at
// least one).
func MatchTitle(title, text string) (matched []string, ok bool) {
	want := tokens(title)
	if len(want) == 0 {
		return nil, false
	}
	have := map[string]bool{}
	for _, w := range tokens(text) {
		have[w] = true
	}
	for _, w := range want {
		if have[w] {
			matched = append(matched, w)
		}
	}
	phrase := strings.Contains(" "+strings.Join(strings.Fields(strings.ToLower(text)), " ")+" ", " "+strings.Join(strings.Fields(strings.ToLower(title)), " ")+" ")
	return matched, phrase || (len(matched) >= 1 && len(matched)*2 >= len(want))
}

// ---- recommendations ----

type NodeCoverage struct {
	Node        Node    `json:"node"`
	Documents   int     `json:"documents"`
	Questions   int     `json:"questions"`
	TopicStatus *string `json:"topic_status"`
}

type Rec struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"` // prerequisite_gap | no_practice | no_material
	NodeID string  `json:"node_id"`
	Score  float64 `json:"score"`
	Title  string  `json:"title"`
	Reason string  `json:"reason"`
}

type RecReport struct {
	Recommendations []Rec    `json:"recommendations"`
	Notes           []string `json:"notes"`
}

const maxRecs = 8

// Recommend turns the gap report and per-node coverage into a short, ordered list. It is deterministic
// and every item carries its reason. Only confirmed nodes appear in coverage, so nothing here rests on an
// unreviewed machine suggestion.
func Recommend(gaps []Gap, cov []NodeCoverage) RecReport {
	best := map[string]Rec{}
	put := func(r Rec) {
		if old, ok := best[r.ID]; !ok || r.Score > old.Score {
			best[r.ID] = r
		}
	}
	for _, g := range gaps {
		put(Rec{ID: "gap:" + g.Prerequisite.ID, Kind: "prerequisite_gap", NodeID: g.Prerequisite.ID, Score: 100 - float64(g.Depth)*5,
			Title: "Start \"" + g.Prerequisite.Title + "\" before continuing \"" + g.Node.Title + "\"", Reason: g.Reason})
	}
	for _, c := range cov {
		started := c.TopicStatus != nil && *c.TopicStatus != "not_started"
		if c.Questions == 0 {
			score := 40.0
			if started {
				score += 10
			}
			put(Rec{ID: "practice:" + c.Node.ID, Kind: "no_practice", NodeID: c.Node.ID, Score: score, Title: "Add practice questions for \"" + c.Node.Title + "\"",
				Reason: "No question in your bank is linked to this item, so PracticeLab cannot test it."})
		}
		if c.Documents == 0 {
			put(Rec{ID: "material:" + c.Node.ID, Kind: "no_material", NodeID: c.Node.ID, Score: 20, Title: "Link notes for \"" + c.Node.Title + "\"",
				Reason: "No uploaded document is linked to this item, so the assistant has nothing of yours to cite for it."})
		}
	}
	out := make([]Rec, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > maxRecs {
		out = out[:maxRecs]
	}
	return RecReport{Recommendations: out, Notes: []string{
		"These come from the structure you confirmed and what you linked, not from how well you know a topic. Whether a topic is understood is measured by your practice results in Insights.",
		"Linked questions and notes are your own; CampusOS does not check that they cover the topic.",
	}}
}
