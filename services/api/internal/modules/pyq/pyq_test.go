package pyq

import (
	"strings"
	"testing"
)

const paper = `Graphic University
Time: 3 hours   Max marks: 70

Section A
Attempt all questions
1. Define a stack. [2]
2. Which structure is FIFO?
(a) Stack
(b) Queue
(c) Heap
(d) Tree
3. Calculate the height of a complete binary tree with 15 nodes. (3 marks)

Section B
Attempt any two
1. Explain the working of Dijkstra's shortest path algorithm with an example. [10]
(a) State the time complexity.
(b) Why does it fail with negative edges?
2. Why is quicksort faster than heapsort in practice?   5 marks
7. This line is numbered out of sequence and must stay part of question 2.
`

func TestParseQuestions(t *testing.T) {
	qs, err := ParseQuestions(paper)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 5 {
		for _, q := range qs {
			t.Logf("%s: %q", q.Label, q.Prompt)
		}
		t.Fatalf("want 5 questions, got %d", len(qs))
	}
	want := []struct {
		label, kind string
		marks       int
	}{{"Q1", "short", 2}, {"Q2", "mcq", 0}, {"Q3", "numerical", 3}, {"Q1", "long", 10}, {"Q2", "conceptual", 5}}
	for i, w := range want {
		if qs[i].Label != w.label || qs[i].Kind != w.kind {
			t.Fatalf("q%d: got %s/%s want %s/%s", i, qs[i].Label, qs[i].Kind, w.label, w.kind)
		}
		if (w.marks == 0) != (qs[i].Marks == nil) || (w.marks != 0 && *qs[i].Marks != w.marks) {
			t.Fatalf("q%d marks: %v want %d", i, qs[i].Marks, w.marks)
		}
	}
	if !strings.Contains(qs[3].Prompt, "State the time complexity") || !strings.Contains(qs[3].Prompt, "negative edges") {
		t.Fatalf("sub-parts should stay in the parent: %q", qs[3].Prompt)
	}
	if !strings.Contains(qs[4].Prompt, "numbered out of sequence") {
		t.Fatalf("out-of-sequence number should continue the question: %q", qs[4].Prompt)
	}
	if strings.Contains(qs[2].Prompt, "Section B") || strings.Contains(qs[2].Prompt, "Attempt") {
		t.Fatalf("section headers leaked into a question: %q", qs[2].Prompt)
	}
}

func TestParseQuestionsErrors(t *testing.T) {
	if _, err := ParseQuestions("just some prose with no numbering at all"); err != ErrNoQuestions {
		t.Fatalf("got %v", err)
	}
	var b strings.Builder
	for i := 1; i <= MaxPerPaper+1; i++ {
		b.WriteString("1. Define the term number " + strings.Repeat("x", 3) + "\n")
		b.WriteString("2. Another question that is long enough\n")
		if i*2 > MaxPerPaper+2 {
			break
		}
	}
	if _, err := ParseQuestions(b.String()); err != ErrTooMany {
		t.Fatalf("got %v", err)
	}
}

func TestClassifyAndMarks(t *testing.T) {
	m := func(n int) *int { return &n }
	cases := []struct {
		prompt string
		marks  *int
		want   string
	}{
		{"Define a queue", nil, "short"},
		{"Discuss the process states", m(2), "long"}, // wording beats marks
		{"Some topic with no verb", m(10), "long"},
		{"Some topic with no verb", m(2), "short"},
		{"Differentiate between TCP and UDP", nil, "conceptual"},
		{"Compute 5 + 7", nil, "numerical"},
		{"Compute the value", nil, "short"}, // no digits: not numerical
	}
	for _, c := range cases {
		if got := Classify(c.prompt, c.marks); got != c.want {
			t.Errorf("%q: got %s want %s", c.prompt, got, c.want)
		}
	}
	if findMarks("explain [150]") != nil || findMarks("explain [0]") != nil {
		t.Fatal("out-of-range marks accepted")
	}
	if p := findMarks("Describe paging (8M)"); p == nil || *p != 8 {
		t.Fatalf("(8M): %v", p)
	}
}

func TestSimilarity(t *testing.T) {
	a := "Explain the working of Dijkstra's shortest path algorithm with an example."
	b := "Describe Dijkstra shortest path algorithm working, with an example."
	c := "What is a deadlock in operating systems?"
	if s := Similarity(a, b); s < SimilarThreshold {
		t.Fatalf("near-duplicates scored %.2f", s)
	}
	if s := Similarity(a, c); s > 0.1 {
		t.Fatalf("unrelated scored %.2f", s)
	}
	if Similarity("stack", "stack") != 0 {
		t.Fatal("too-short questions must score 0")
	}
}

func TestMapNode(t *testing.T) {
	nodes := []Node{{"n1", "Graphs"}, {"n2", "Shortest path"}, {"n3", "Dynamic programming"}}
	id, conf, ok := MapNode("Explain Dijkstra's shortest path algorithm", nodes)
	if !ok || id != "n2" || conf <= 0.4 || conf > 0.9 {
		t.Fatalf("%v %v %v", id, conf, ok)
	}
	if _, _, ok := MapNode("What is a deadlock?", nodes); ok {
		t.Fatal("unrelated question mapped")
	}
}

func i(n int) *int       { return &n }
func s(v string) *string { return &v }

func TestAnalyseCountsOnlyWhatWasGivenAndSeparatesObservedFromRecommended(t *testing.T) {
	nodes := []ANode{{"n1", "Graphs", "topic"}, {"n2", "Trees", "topic"}, {"n3", "Hashing", "topic"}}
	qs := []AQ{
		{ID: "a", PaperID: "p1", Year: 2021, Label: "Q1", Prompt: "Explain Dijkstra shortest path algorithm with an example", Marks: i(10), Kind: "long", NodeID: s("n1")},
		{ID: "b", PaperID: "p2", Year: 2022, Label: "Q4", Prompt: "Describe Dijkstra shortest path algorithm working with example", Marks: i(8), Kind: "long", NodeID: s("n1")},
		{ID: "c", PaperID: "p2", Year: 2022, Label: "Q5", Prompt: "Define a binary search tree", Marks: i(2), Kind: "short", NodeID: s("n2")},
		{ID: "d", PaperID: "p2", Year: 2022, Label: "Q6", Prompt: "Something not mapped anywhere in the graph", Kind: "short"},
	}
	a := Analyse("sub", 2, 3, qs, nodes)
	o := a.Observed
	if o.Papers != 2 || o.Confirmed != 4 || o.Pending != 3 || o.Mapped != 3 || o.Unmapped != 1 {
		t.Fatalf("totals: %+v", o)
	}
	if len(o.Years) != 2 || o.Years[0] != 2021 {
		t.Fatalf("years: %v", o.Years)
	}
	if len(o.Topics) != 2 || o.Topics[0].Title != "Graphs" || o.Topics[0].Count != 2 || o.Topics[0].Marks != 18 || o.Topics[0].YearsSeen != 2 {
		t.Fatalf("topics: %+v", o.Topics)
	}
	if len(o.Recurring) != 1 || len(o.Recurring[0].Items) != 2 || len(o.Recurring[0].Years) != 2 {
		t.Fatalf("recurring: %+v", o.Recurring)
	}
	r := a.Recommendations
	if len(r.NotObserved) != 1 || r.NotObserved[0].Title != "Hashing" {
		t.Fatalf("gaps: %+v", r.NotObserved)
	}
	if len(r.PracticeSet) == 0 || !strings.Contains(r.PracticeSet[0].Reason, "different years") {
		t.Fatalf("practice set: %+v", r.PracticeSet)
	}
	for _, p := range r.PracticeSet {
		low := strings.ToLower(p.Reason)
		for _, banned := range []string{"likely", "will be asked", "expected", "predict", "important"} {
			if strings.Contains(low, banned) {
				t.Fatalf("forecast wording %q in %q", banned, p.Reason)
			}
		}
	}
	if !strings.Contains(a.Notice, "not a forecast") {
		t.Fatal("notice missing")
	}
	// questions already in the bank are not suggested again
	qs[1].Promoted, qs[0].Promoted = true, true
	for _, p := range Analyse("sub", 2, 0, qs, nodes).Recommendations.PracticeSet {
		if p.ID == "a" || p.ID == "b" {
			t.Fatal("promoted question suggested again")
		}
	}
}

func TestAnalyseSameYearIsNotRecurring(t *testing.T) {
	qs := []AQ{
		{ID: "a", PaperID: "p1", Year: 2022, Prompt: "Explain Dijkstra shortest path algorithm with example"},
		{ID: "b", PaperID: "p2", Year: 2022, Prompt: "Explain Dijkstra shortest path algorithm with example"},
	}
	if got := Analyse("s", 2, 0, qs, nil).Observed.Recurring; len(got) != 0 {
		t.Fatalf("two papers of one year are not a cross-year pattern: %+v", got)
	}
	empty := Analyse("s", 0, 0, nil, nil)
	if empty.Observed.Topics == nil || empty.Observed.Recurring == nil || empty.Recommendations.PracticeSet == nil || empty.Observed.Years == nil {
		t.Fatal("empty analysis must serialise empty lists, not null")
	}
}

func TestSimilarToExcludesOwnPaper(t *testing.T) {
	pool := []AQ{
		{ID: "x", PaperID: "p1", Year: 2020, Prompt: "Explain Dijkstra shortest path algorithm with an example"},
		{ID: "y", PaperID: "p2", Year: 2021, Prompt: "Describe Dijkstra shortest path algorithm with example"},
	}
	got := SimilarTo("x", "p1", pool[0].Prompt, pool, 5)
	if len(got) != 1 || got[0].ID != "y" || got[0].Similarity <= 0.5 {
		t.Fatalf("%+v", got)
	}
}

func TestPaperInputAndEditValidation(t *testing.T) {
	ok := PaperInput{SubjectID: "11111111-1111-4111-8111-111111111111", Title: " End   sem ", ExamYear: 2022, Text: "1. Define x"}
	ok.Normalise()
	if ok.Title != "End sem" || len(ok.Validate()) != 0 {
		t.Fatalf("%+v %v", ok, ok.Validate())
	}
	bad := ok
	bad.Text = ""
	if bad.Validate()["text"] == "" {
		t.Fatal("empty text accepted")
	}
	both := ok
	both.DocumentID = s("11111111-1111-4111-8111-111111111111")
	if both.Validate()["text"] == "" {
		t.Fatal("text and document accepted together")
	}
	yr := ok
	yr.ExamYear = 1980
	if yr.Validate()["exam_year"] == "" {
		t.Fatal("old year accepted")
	}
	if (QuestionEdit{}).Validate()["prompt"] == "" {
		t.Fatal("empty edit accepted")
	}
	if (QuestionEdit{Kind: s("programming")}).Validate()["kind"] == "" {
		t.Fatal("bad kind accepted")
	}
	if (QuestionEdit{Marks: i(5), ClearMarks: true}).Validate()["marks"] == "" {
		t.Fatal("marks and clear together accepted")
	}
}
