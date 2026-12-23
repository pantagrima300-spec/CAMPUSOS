package knowledge

import (
	"reflect"
	"testing"
)

func TestMatchTitle(t *testing.T) {
	cases := []struct {
		title, text string
		ok          bool
		matched     []string
	}{
		{"Binary search", "Explain binary search with an example", true, []string{"binary", "search"}},
		{"Binary search", "Linear search is slower", true, []string{"search"}},                // 1 of 2 words is enough
		{"Binary search tree", "Linear search is slower", false, []string{"search"}},          // 1 of 3 is not
		{"Stacks and queues", "Implement a queue using two stacks", true, []string{"stacks"}}, // whole words: "queue" is not "queues"
		{"Graphs", "Dijkstra on a weighted graph", false, nil},
		{"The Basics", "anything at all", false, nil}, // only stopwords: nothing to match
		{"Dynamic programming", "dynamic programming: knapsack", true, []string{"dynamic", "programming"}},
	}
	for _, c := range cases {
		m, ok := MatchTitle(c.title, c.text)
		if ok != c.ok || !reflect.DeepEqual(m, c.matched) {
			t.Fatalf("%q in %q: got %v %v, want %v %v", c.title, c.text, m, ok, c.matched, c.ok)
		}
	}
}

func n(id, title string) Node { return Node{ID: id, Title: title, Kind: "topic", Status: "confirmed"} }

func TestRecommend(t *testing.T) {
	started, notStarted := "in_progress", "not_started"
	gaps := []Gap{
		{Node: n("a", "Arrays"), Prerequisite: n("p", "Pointers"), Depth: 1, Reason: "r1"},
		{Node: n("b", "Trees"), Prerequisite: n("p", "Pointers"), Depth: 2, Reason: "r2"}, // same prerequisite: kept once, at the higher score
	}
	cov := []NodeCoverage{
		{Node: n("a", "Arrays"), Documents: 0, Questions: 0, TopicStatus: &started},
		{Node: n("c", "Graphs"), Documents: 1, Questions: 0, TopicStatus: &notStarted},
		{Node: n("d", "Heaps"), Documents: 1, Questions: 3},
	}
	rep := Recommend(gaps, cov)
	ids := []string{}
	for _, r := range rep.Recommendations {
		ids = append(ids, r.ID)
	}
	want := []string{"gap:p", "practice:a", "practice:c", "material:a"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("order: %v", ids)
	}
	if rep.Recommendations[0].Reason != "r1" || len(rep.Notes) == 0 {
		t.Fatalf("%+v", rep.Recommendations[0])
	}
	// Nothing to say when everything is linked and no gaps exist.
	if r := Recommend(nil, []NodeCoverage{{Node: n("d", "Heaps"), Documents: 1, Questions: 1}}); len(r.Recommendations) != 0 {
		t.Fatalf("%v", r.Recommendations)
	}
	// Capped, deterministic.
	var many []NodeCoverage
	for i := 0; i < 20; i++ {
		many = append(many, NodeCoverage{Node: n(string(rune('a'+i)), "T")})
	}
	a, b := Recommend(nil, many), Recommend(nil, many)
	if len(a.Recommendations) != 8 || !reflect.DeepEqual(a, b) {
		t.Fatalf("cap/determinism: %d", len(a.Recommendations))
	}
}

func TestLinkInput(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	if len((LinkInput{DocumentID: &id}).Validate()) != 0 || len((LinkInput{QuestionID: &id}).Validate()) != 0 {
		t.Fatal("one target is valid")
	}
	if len((LinkInput{}).Validate()) == 0 || len((LinkInput{DocumentID: &id, QuestionID: &id}).Validate()) == 0 {
		t.Fatal("exactly one target is required")
	}
	bad := "x"
	if len((LinkInput{QuestionID: &bad}).Validate()) == 0 {
		t.Fatal("malformed id")
	}
}
