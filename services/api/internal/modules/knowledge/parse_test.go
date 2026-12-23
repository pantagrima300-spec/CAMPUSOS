package knowledge

import (
	"fmt"
	"strings"
	"testing"
)

func outline(ns []ParsedNode) []string {
	var out []string
	for i, n := range ns {
		p := "-"
		if n.Parent >= 0 {
			p = ns[n.Parent].Title
		}
		out = append(out, fmt.Sprintf("%d %s %q <- %s", i, n.Kind, n.Title, p))
	}
	return out
}

func TestParseHierarchyHeadingsAndNumbering(t *testing.T) {
	text := "Unit 1: Arrays and Strings\n1. Arrays\n1.1 Two pointers\n1.2 Sliding window\n2. Strings\nUnit 2 - Trees\n- Binary trees; BSTs\n"
	ns, skipped, err := ParseHierarchy(text)
	if err != nil || skipped != 0 {
		t.Fatalf("err=%v skipped=%d", err, skipped)
	}
	want := []string{
		`0 unit "Unit 1: Arrays and Strings" <- -`,
		`1 topic "Arrays" <- Unit 1: Arrays and Strings`,
		`2 subtopic "Two pointers" <- Arrays`,
		`3 subtopic "Sliding window" <- Arrays`,
		`4 topic "Strings" <- Unit 1: Arrays and Strings`,
		`5 unit "Unit 2: Trees" <- -`,
		`6 topic "Binary trees" <- Unit 2: Trees`,
		`7 topic "BSTs" <- Unit 2: Trees`,
	}
	got := outline(ns)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
	if ns[0].Confidence != 0.9 || ns[1].Confidence != 0.7 || ns[6].Confidence != 0.5 {
		t.Fatalf("heuristic confidences: %v %v %v", ns[0].Confidence, ns[1].Confidence, ns[6].Confidence)
	}
}

func TestParseHierarchyIndentationAndSkips(t *testing.T) {
	text := "Graphs\n  BFS\n  DFS\n\ngraphs\n" + strings.Repeat("x", 201) + "\nStacks\n"
	ns, skipped, err := ParseHierarchy(text)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(outline(ns), "|")
	want := `0 topic "Graphs" <- -|1 subtopic "BFS" <- Graphs|2 subtopic "DFS" <- Graphs|3 topic "Stacks" <- -`
	if got != want {
		t.Fatalf("got %s", got)
	}
	if skipped != 2 { // the duplicate "graphs" and the 201-character line
		t.Fatalf("skipped = %d", skipped)
	}
	if ns[1].Method != "syllabus_import:indented" {
		t.Fatalf("method %q", ns[1].Method)
	}
}

func TestParseHierarchyEdgeCases(t *testing.T) {
	if ns, _, err := ParseHierarchy("   \n\n"); err != nil || len(ns) != 0 {
		t.Fatalf("blank input: %v %v", ns, err)
	}
	// A subtopic cue before any topic exists becomes a topic rather than an orphan.
	ns, _, _ := ParseHierarchy("1.1 Orphan")
	if len(ns) != 1 || ns[0].Kind != KindTopic || ns[0].Parent != -1 {
		t.Fatalf("orphan: %v", outline(ns))
	}
	// A repeated unit heading keeps adding under the first one.
	ns, _, _ = ParseHierarchy("Unit 1\nA\nUnit 1\nB")
	if len(ns) != 3 || ns[2].Parent != 0 {
		t.Fatalf("repeat heading: %v", outline(ns))
	}
	// Limit.
	var b strings.Builder
	for i := 0; i < MaxImportNodes+1; i++ {
		fmt.Fprintf(&b, "Topic %d\n", i)
	}
	if _, _, err := ParseHierarchy(b.String()); err == nil {
		t.Fatal("over the import limit must fail rather than truncate silently")
	}
	// Deterministic.
	a, _, _ := ParseHierarchy("Unit 1\n1. A\n1.1 B")
	c, _, _ := ParseHierarchy("Unit 1\n1. A\n1.1 B")
	if strings.Join(outline(a), "|") != strings.Join(outline(c), "|") {
		t.Fatal("not deterministic")
	}
}

func TestValidation(t *testing.T) {
	in := NodeInput{SubjectID: "11111111-1111-4111-8111-111111111111", Kind: "topic", Title: "  Binary   search "}
	in.Normalise()
	if in.Title != "Binary search" || len(in.Validate()) != 0 {
		t.Fatalf("%+v %v", in, in.Validate())
	}
	for _, bad := range []NodeInput{{SubjectID: "x", Kind: "topic", Title: "a"}, {SubjectID: in.SubjectID, Kind: "chapter", Title: "a"}, {SubjectID: in.SubjectID, Kind: "topic", Title: ""}} {
		if len(bad.Validate()) == 0 {
			t.Fatalf("should fail: %+v", bad)
		}
	}
	if (EdgeInput{FromID: in.SubjectID, ToID: in.SubjectID, Kind: "REQUIRES"}).Validate()["to_id"] == "" {
		t.Fatal("self edge")
	}
	if (StatusInput{Status: "suggested"}).Validate() == nil {
		t.Fatal("students cannot set suggested")
	}
	if checkEdgeShape(EdgeContains, Node{Kind: "topic", SubjectID: "a"}, Node{Kind: "unit", SubjectID: "a"}) == nil {
		t.Fatal("a topic cannot contain a unit")
	}
	if checkEdgeShape(EdgeContains, Node{Kind: "unit", SubjectID: "a"}, Node{Kind: "topic", SubjectID: "b"}) == nil {
		t.Fatal("containment stays within a subject")
	}
	if checkEdgeShape(EdgeRequires, Node{Kind: "topic", SubjectID: "a"}, Node{Kind: "topic", SubjectID: "b"}) != nil {
		t.Fatal("prerequisites may cross subjects")
	}
}
