package learning

import "testing"

func mastery(node, title string, attempts int, enough bool, est, low, high *int, due int) Mastery {
	return Mastery{NodeID: node, Title: title, Attempts: attempts, Enough: enough, Estimate: est, Low: low, High: high, DueNow: due}
}

func TestBuildRevision(t *testing.T) {
	links := map[string]TopicLink{
		"n1": {NodeID: "n1", TopicID: "t1", Topic: "Cell biology", Subject: "Biology"},
		"n2": {NodeID: "n2", TopicID: "t2", Topic: "Genetics", Subject: "Biology"},
		"n3": {NodeID: "n3", TopicID: "t3", Topic: "Ecology", Subject: "Biology"},
		"n5": {NodeID: "n5", TopicID: "t5", Topic: "Evolution", Subject: "Biology"},
		"n6": {NodeID: "n6", TopicID: "t6", Topic: "Enzymes", Subject: "Biology"},
	}
	in := RevisionInputs{
		Mastery: []Mastery{
			mastery("n1", "Cells", 10, true, ip(35), ip(20), ip(50), 0),     // weak: High 50 < 60
			mastery("n2", "Genes", 12, true, ip(20), ip(8), ip(40), 0),      // weak and lower than n1 -> first
			mastery("n3", "Ecosystems", 9, true, ip(55), ip(40), ip(70), 0), // High 70 >= 60: not weak
			mastery("n4", "Orphan", 9, true, ip(10), ip(2), ip(30), 0),      // weak but no planner topic
			mastery("n5", "Evo", 4, false, nil, nil, nil, 3),                // not enough evidence, 3 due
			mastery("n6", "Enz", 8, true, ip(30), ip(15), ip(45), 0),        // weak but already planned
			mastery("n7", "Nothing", 0, false, nil, nil, nil, 0),            // no evidence at all
		},
		Links:   links,
		Planned: map[string]string{"t6": "2026-01-05"},
	}
	rep := BuildRevision(in)

	if len(rep.Items) != 3 {
		t.Fatalf("want 3 suggestions, got %d: %+v", len(rep.Items), rep.Items)
	}
	// Weak topics first, lowest estimate first; then the due one.
	if rep.Items[0].TopicID != "t2" || rep.Items[1].TopicID != "t1" || rep.Items[2].TopicID != "t5" {
		t.Errorf("order = %s, %s, %s; want t2, t1, t5", rep.Items[0].TopicID, rep.Items[1].TopicID, rep.Items[2].TopicID)
	}
	if rep.Items[0].Reason != "weak" || rep.Items[2].Reason != "due" {
		t.Errorf("reasons = %s .. %s", rep.Items[0].Reason, rep.Items[2].Reason)
	}
	if rep.NotLinked != 1 || rep.AlreadyPlanned != 1 {
		t.Errorf("not_linked=%d already_planned=%d; want 1 and 1", rep.NotLinked, rep.AlreadyPlanned)
	}
	// n1..n6 have answers or due questions; n7 has neither.
	if rep.Considered != 6 {
		t.Errorf("considered = %d, want 6", rep.Considered)
	}
	if rep.Items[0].Text == "" || rep.Statement == "" {
		t.Error("every suggestion needs its reason text and the response a statement")
	}
}

func TestBuildRevisionNeverSuggestsBelowEvidence(t *testing.T) {
	// A bad run on too few answers is not "weak": Enough is false, so nothing is suggested.
	rep := BuildRevision(RevisionInputs{
		Mastery: []Mastery{mastery("n1", "Cells", 2, false, nil, nil, nil, 0)},
		Links:   map[string]TopicLink{"n1": {NodeID: "n1", TopicID: "t1", Topic: "Cells", Subject: "Biology"}},
	})
	if len(rep.Items) != 0 || rep.NotLinked != 0 {
		t.Fatalf("expected an empty report, got %+v", rep)
	}
	if rep.Items == nil {
		t.Error("items must be an empty list, not null")
	}
}

func TestBuildRevisionCapsTheList(t *testing.T) {
	in := RevisionInputs{Links: map[string]TopicLink{}}
	for i := 0; i < 15; i++ {
		id := string(rune('a' + i))
		in.Mastery = append(in.Mastery, mastery(id, id, 10, true, ip(10+i), ip(1), ip(30), 0))
		in.Links[id] = TopicLink{NodeID: id, TopicID: "t" + id, Topic: id, Subject: "S"}
	}
	rep := BuildRevision(in)
	if len(rep.Items) != MaxSuggestions {
		t.Fatalf("got %d suggestions, want the cap %d", len(rep.Items), MaxSuggestions)
	}
	if *rep.Items[0].Estimate != 10 {
		t.Errorf("lowest estimate should lead, got %d", *rep.Items[0].Estimate)
	}
}
