// Package knowledge is the personal academic knowledge graph: units, topics, subtopics and concepts a student
// has (or has asked the parser to suggest) for each subject, and the relationships between them.
//
// Nothing here is authoritative. Every node and edge records its origin (student or extracted), a heuristic
// confidence and a review status. Extracted items start as "suggested" and only count towards prerequisite
// gaps once the student confirms them. Everything is private to the student.
package knowledge

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

var (
	ErrNotFound = errors.New("not found")
	ErrLimit    = errors.New("limit reached")
	ErrCycle    = errors.New("this relationship would create a cycle")
)

// ConflictError carries a message that is safe to show to the student.
type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

// Limits per student. Enforced under an advisory lock.
var (
	MaxNodes       = 2000
	MaxEdges       = 6000
	MaxImportNodes = 300
	MaxImportBytes = 64 << 10
	MaxDepth       = 10
)

const (
	KindUnit, KindTopic, KindSubtopic, KindConcept = "unit", "topic", "subtopic", "concept"

	EdgeContains, EdgeRequires, EdgeRelated, EdgeFollows = "CONTAINS", "REQUIRES", "RELATED_TO", "FOLLOWS"

	StatusSuggested, StatusConfirmed, StatusRejected = "suggested", "confirmed", "rejected"
	OriginStudent, OriginExtracted                   = "student", "extracted"
)

var nodeRank = map[string]int{KindUnit: 0, KindTopic: 1, KindSubtopic: 2, KindConcept: 3}

func validNodeKind(k string) bool { _, ok := nodeRank[k]; return ok }
func validEdgeKind(k string) bool {
	return k == EdgeContains || k == EdgeRequires || k == EdgeRelated || k == EdgeFollows
}

type Node struct {
	ID         string   `json:"id"`
	SubjectID  string   `json:"subject_id"`
	TopicID    *string  `json:"topic_id"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Origin     string   `json:"origin"`
	Method     *string  `json:"method"`
	Confidence *float32 `json:"confidence"`
	Status     string   `json:"status"`
}

type Edge struct {
	ID         string   `json:"id"`
	FromID     string   `json:"from_id"`
	ToID       string   `json:"to_id"`
	Kind       string   `json:"kind"`
	Origin     string   `json:"origin"`
	Method     *string  `json:"method"`
	Confidence *float32 `json:"confidence"`
	Status     string   `json:"status"`
}

// Graph is one subject's nodes and every edge touching them. External holds the nodes at the far end of
// cross-subject edges so the client can label them.
type Graph struct {
	Nodes    []Node               `json:"nodes"`
	Edges    []Edge               `json:"edges"`
	External []Node               `json:"external"`
	Links    map[string]LinkCount `json:"links"` // node id -> how many documents and questions the student attached
}

type LinkCount struct {
	Documents int `json:"documents"`
	Questions int `json:"questions"`
}

type NodeInput struct {
	SubjectID string  `json:"subject_id"`
	Kind      string  `json:"kind"`
	Title     string  `json:"title"`
	TopicID   *string `json:"topic_id"`
	ParentID  *string `json:"parent_id"`
}

type NodeUpdate struct {
	Title   string  `json:"title"`
	TopicID *string `json:"topic_id"`
}

type EdgeInput struct {
	FromID string `json:"from_id"`
	ToID   string `json:"to_id"`
	Kind   string `json:"kind"`
}

type StatusInput struct {
	Status string `json:"status"`
}

type ImportInput struct {
	SubjectID string `json:"subject_id"`
	Text      string `json:"text"`
}

type BulkInput struct {
	SubjectID string `json:"subject_id"`
	Action    string `json:"action"` // confirm_suggested | discard_suggested
}

type ImportResult struct {
	CreatedNodes int `json:"created_nodes"`
	CreatedEdges int `json:"created_edges"`
	Skipped      int `json:"skipped"`
	LinkedTopics int `json:"linked_topics"`
}

type BulkResult struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
}

// Prereq is a node reached by following confirmed (or, if asked, suggested) REQUIRES edges.
type Prereq struct {
	Node         Node    `json:"node"`
	Depth        int     `json:"depth"`
	AllConfirmed bool    `json:"all_confirmed"` // every edge on the way here is student-confirmed
	TopicStatus  *string `json:"topic_status"`  // status of the linked planner topic, if any
}

// Gap is a possible prerequisite gap: a node whose linked topic is under way while a confirmed prerequisite's
// linked topic has not been started. It is a prompt to check, not a finding about the student's knowledge.
type Gap struct {
	Node         Node   `json:"node"`
	Prerequisite Node   `json:"prerequisite"`
	Depth        int    `json:"depth"`
	Reason       string `json:"reason"`
}

type GapReport struct {
	Gaps []Gap `json:"gaps"`
	// UnlinkedPrerequisites counts confirmed prerequisites that are not linked to a planner topic. Nothing
	// is known about them, so they are not reported as gaps.
	UnlinkedPrerequisites int      `json:"unlinked_prerequisites"`
	Notes                 []string `json:"notes"`
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

func cleanTitle(s string) string { return strings.Join(strings.Fields(s), " ") }

func optUUID(p *string, field string, f map[string]string) {
	if p != nil && !catalog.IsUUID(*p) {
		f[field] = "must be a valid id"
	}
}

func (v *NodeInput) Normalise() { v.Title = cleanTitle(v.Title); v.Kind = strings.TrimSpace(v.Kind) }
func (v NodeInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(v.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if !validNodeKind(v.Kind) {
		f["kind"] = "must be unit, topic, subtopic or concept"
	}
	if v.Title == "" || tooLong(v.Title, 200) {
		f["title"] = "must be 1 to 200 characters"
	}
	optUUID(v.TopicID, "topic_id", f)
	optUUID(v.ParentID, "parent_id", f)
	return f
}

func (v *NodeUpdate) Normalise() { v.Title = cleanTitle(v.Title) }
func (v NodeUpdate) Validate() map[string]string {
	f := map[string]string{}
	if v.Title == "" || tooLong(v.Title, 200) {
		f["title"] = "must be 1 to 200 characters"
	}
	optUUID(v.TopicID, "topic_id", f)
	return f
}

func (v EdgeInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(v.FromID) {
		f["from_id"] = "must be a valid id"
	}
	if !catalog.IsUUID(v.ToID) {
		f["to_id"] = "must be a valid id"
	}
	if catalog.IsUUID(v.FromID) && v.FromID == v.ToID {
		f["to_id"] = "a node cannot relate to itself"
	}
	if !validEdgeKind(v.Kind) {
		f["kind"] = "must be CONTAINS, REQUIRES, RELATED_TO or FOLLOWS"
	}
	return f
}

// reviewable: a student can only confirm or reject.
func (v StatusInput) Validate() map[string]string {
	if v.Status != StatusConfirmed && v.Status != StatusRejected {
		return map[string]string{"status": "must be confirmed or rejected"}
	}
	return nil
}

func (v ImportInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(v.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if strings.TrimSpace(v.Text) == "" {
		f["text"] = "paste your syllabus text"
	} else if len(v.Text) > MaxImportBytes {
		f["text"] = "is too long (64 KB at most)"
	}
	return f
}

func (v BulkInput) Validate() map[string]string {
	f := map[string]string{}
	if !catalog.IsUUID(v.SubjectID) {
		f["subject_id"] = "choose a subject"
	}
	if v.Action != "confirm_suggested" && v.Action != "discard_suggested" {
		f["action"] = "must be confirm_suggested or discard_suggested"
	}
	return f
}

// checkEdgeShape applies the rules that need only the two nodes: same-subject and hierarchy rules.
func checkEdgeShape(kind string, from, to Node) error {
	switch kind {
	case EdgeContains:
		if from.SubjectID != to.SubjectID {
			return &ConflictError{"a unit or topic can only contain items from the same subject"}
		}
		if nodeRank[from.Kind] >= nodeRank[to.Kind] {
			return &ConflictError{"a " + from.Kind + " cannot contain a " + to.Kind}
		}
	case EdgeFollows:
		if from.SubjectID != to.SubjectID || from.Kind != to.Kind {
			return &ConflictError{"FOLLOWS links items of the same kind in the same subject"}
		}
	}
	return nil
}
