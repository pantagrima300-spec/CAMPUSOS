package career

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func at(days int) *time.Time { t := now.AddDate(0, 0, days); return &t }

func TestCleanURLAcceptsOnlyPlainWebLinks(t *testing.T) {
	good := map[string]string{"": "", "  ": "", "https://github.com/a/b": "https://github.com/a/b", "http://example.com/x?y=1": "http://example.com/x?y=1"}
	for in, want := range good {
		if got, ok := cleanURL(in); !ok || got != want {
			t.Errorf("%q: got %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "ftp://x.org/a", "//evil.com", "https://user:pw@host.com/", "https://", "not a url", "https://" + strings.Repeat("a", 500) + ".com"} {
		if _, ok := cleanURL(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestCleanListDedupesAndTrims(t *testing.T) {
	got := cleanList([]string{" Go ", "go", "", "  React   Native", "react native", "SQL"})
	if !reflect.DeepEqual(got, []string{"Go", "React Native", "SQL"}) {
		t.Fatalf("%v", got)
	}
}

func TestDSAValidation(t *testing.T) {
	ok := DSAInput{Title: "  Two   Sum ", Topic: "hashing"}
	ok.Normalise()
	if f := ok.Validate(); len(f) != 0 || ok.Title != "Two Sum" || ok.Difficulty != 2 || ok.Status != "todo" {
		t.Fatalf("defaults: %v %+v", f, ok)
	}
	for name, mut := range map[string]func(*DSAInput){
		"title":      func(v *DSAInput) { v.Title = " " },
		"topic":      func(v *DSAInput) { v.Topic = "astrology" },
		"difficulty": func(v *DSAInput) { v.Difficulty = 4 },
		"url":        func(v *DSAInput) { v.URL = "javascript:alert(1)" },
		"status":     func(v *DSAInput) { v.Status = "mastered" },
		"notes":      func(v *DSAInput) { v.Notes = strings.Repeat("n", 2001) },
	} {
		v := DSAInput{Title: "x", Topic: "arrays"}
		mut(&v)
		v.Normalise()
		if _, bad := v.Validate()[name]; !bad {
			t.Errorf("%s not rejected", name)
		}
	}
}

func TestProjectValidationAndGaps(t *testing.T) {
	v := ProjectInput{Title: "CampusOS", Tech: []string{"Go", "go", "React"}, Highlights: []string{"a", "b", "c", "d", "e", "f"}}
	v.Normalise()
	if f := v.Validate(); f["highlights"] == "" || len(v.Tech) != 2 {
		t.Fatalf("%v %v", f, v.Tech)
	}
	v2 := ProjectInput{Title: "x", StartedOn: "10-03-2026", RepoURL: "ftp://x.com/y"}
	v2.Normalise()
	if f := v2.Validate(); f["started_on"] == "" || f["repo_url"] == "" {
		t.Fatalf("%v", f)
	}

	repo := "https://github.com/a/b"
	p := Project{Status: "shipped", Summary: strings.Repeat("s", 50), Tech: []string{"Go"}, RepoURL: &repo, Highlights: []string{"Cut latency 40%"}}
	if g := ProjectGaps(p); len(g) != 0 {
		t.Fatalf("complete project has gaps: %v", g)
	}
	if g := ProjectGaps(Project{Status: "building"}); len(g) != 4 {
		t.Fatalf("empty building project: %v", g)
	}
	if g := ProjectGaps(Project{Status: "idea", Summary: strings.Repeat("s", 50), Tech: []string{"Go"}}); len(g) != 0 {
		t.Fatalf("an idea needs no repo or highlights: %v", g)
	}
}

func TestOpportunityValidationRequiresASource(t *testing.T) {
	v := OppInput{Kind: "internship", Title: "SDE intern", SourceLabel: ""}
	v.Normalise()
	f := v.Validate()
	if f["source_label"] == "" {
		t.Fatal("an opportunity without a source was accepted")
	}
	if v.Status != "saved" {
		t.Fatalf("default status %q", v.Status)
	}
	v.SourceLabel = "Placement cell notice"
	v.Status = "hired"
	if f := v.Validate(); f["status"] == "" || len(f) != 1 {
		t.Fatalf("%v", f)
	}
	e := EventInput{Kind: "status_change"}
	if f := e.Validate(); f["kind"] == "" || f["at"] == "" {
		t.Fatalf("clients must not forge status history: %v", f)
	}
}

func kinds(r Report) []string {
	var k []string
	for _, x := range r.Recommendations {
		k = append(k, x.Kind)
	}
	return k
}

func TestEmptyStudentIsWelcomedNotScored(t *testing.T) {
	r := Analyse(Snapshot{}, now)
	if r.DSA.Total != 0 || r.Projects.Total != 0 || len(r.Opportunities.Deadlines) != 0 || len(r.Checklist) != len(checklist) {
		t.Fatalf("%+v", r)
	}
	want := map[string]bool{"dsa_start": true, "no_projects": true, "no_opportunities": true, "checklist": true}
	for _, k := range kinds(r) {
		delete(want, k)
	}
	if len(want) != 0 {
		t.Fatalf("missing %v in %v", want, kinds(r))
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "not added anything") || !strings.Contains(strings.Join(r.Notes, " "), "does not list, verify or recommend") {
		t.Fatalf("notes: %v", r.Notes)
	}
}

func TestDSACoverageAndNudges(t *testing.T) {
	old := now.AddDate(0, 0, -9)
	s := Snapshot{DSA: []DSARow{
		{Topic: "arrays", Status: "solved"}, {Topic: "arrays", Status: "solved"}, {Topic: "arrays", Status: "todo"},
		{Topic: "trees", Status: "attempted", LastPracticedAt: &old}, {Topic: "graphs", Status: "revisit"}, {Topic: "bogus", Status: "solved"},
	}}
	r := Analyse(s, now)
	if r.DSA.Total != 5 || r.DSA.Solved != 2 || r.DSA.CoveredTopics != 1 || len(r.DSA.Topics) != len(dsaTopics) || r.DSA.Target != DSATarget {
		t.Fatalf("dsa: %+v", r.DSA)
	}
	if a := r.DSA.Topics[0]; a.Topic != "arrays" || a.Total != 3 || a.Solved != 2 || a.Todo != 1 {
		t.Fatalf("arrays: %+v", a)
	}
	got := kinds(r)
	for _, want := range []string{"dsa_uncovered", "dsa_revisit", "dsa_stale"} {
		found := false
		for _, k := range got {
			found = found || k == want
		}
		if !found {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	for _, rec := range r.Recommendations {
		if rec.Kind == "dsa_uncovered" && rec.Action.Topic == "arrays" {
			t.Fatal("recommended a topic that is already covered")
		}
	}
	uncovered := 0
	for _, rec := range r.Recommendations {
		if rec.Kind == "dsa_uncovered" {
			uncovered++
		}
	}
	if uncovered != 2 {
		t.Fatalf("at most two uncovered topics at a time, got %d", uncovered)
	}
}

func TestDeadlinesFollowUpsAndEvents(t *testing.T) {
	d3, d20, dPast := at(3), at(20), at(-4)
	applied, recent := at(-20), at(-2)
	s := Snapshot{
		Opps: []OppRow{
			{ID: "soon", Title: "Intern A", Organisation: "Acme", Kind: "internship", Status: "applying", Deadline: d3},
			{ID: "later", Title: "Hack B", Kind: "hackathon", Status: "saved", Deadline: d20},
			{ID: "past", Title: "Scholarship C", Kind: "scholarship", Status: "saved", Deadline: dPast},
			{ID: "quiet", Title: "Job D", Organisation: "Initech", Kind: "job", Status: "applied", AppliedAt: applied},
			{ID: "active", Title: "Job E", Kind: "job", Status: "applied", AppliedAt: applied, LastEventAt: recent},
			{ID: "done", Title: "Old F", Kind: "job", Status: "rejected", Deadline: dPast},
			{ID: "far", Title: "Far G", Kind: "job", Status: "saved", Deadline: at(90)},
		},
		Events: []EventRow{{OpportunityID: "quiet", Title: "Job D", Organisation: "Initech", Kind: "interview", At: now.Add(30 * time.Hour)}, {OpportunityID: "past", Title: "x", Kind: "interview", At: now.Add(-time.Hour)}},
	}
	r := Analyse(s, now)
	o := r.Opportunities
	if o.Total != 7 || o.Open != 6 || o.ByStatus["applied"] != 2 {
		t.Fatalf("counts: %+v", o)
	}
	if len(o.Deadlines) != 2 || o.Deadlines[0].ID != "soon" || o.Deadlines[0].DaysLeft != 3 {
		t.Fatalf("deadlines (30 days, soonest first, open only): %+v", o.Deadlines)
	}
	if len(o.Overdue) != 1 || o.Overdue[0].ID != "past" || o.Overdue[0].DaysLeft >= 0 {
		t.Fatalf("overdue (a rejected application's old deadline is not overdue): %+v", o.Overdue)
	}
	if len(o.FollowUps) != 1 || o.FollowUps[0].ID != "quiet" || o.FollowUps[0].DaysSince != 20 {
		t.Fatalf("follow-ups (a recent update resets the clock): %+v", o.FollowUps)
	}
	if len(o.Events) != 1 || o.Events[0].DaysLeft != 2 {
		t.Fatalf("events (past ones dropped): %+v", o.Events)
	}
	top := r.Recommendations[0]
	if top.Kind != "event_soon" || !strings.Contains(top.Title, "Initech") || top.Action.ID != "quiet" {
		t.Fatalf("an interview in two days must lead: %+v", top)
	}
	got := strings.Join(kinds(r), ",")
	for _, want := range []string{"deadline_soon", "deadline_missed", "follow_up"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestChecklistRecommendsOneItemAtATime(t *testing.T) {
	r := Analyse(Snapshot{Checklist: map[string]bool{"resume": true, "github": true}}, now)
	n := 0
	for _, rec := range r.Recommendations {
		if rec.Kind == "checklist" {
			n++
			if rec.Action.Key != "linkedin" {
				t.Fatalf("next item should be linkedin, got %s", rec.Action.Key)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d checklist recommendations", n)
	}
	all := map[string]bool{}
	for _, k := range checklist {
		all[k] = true
	}
	for _, rec := range Analyse(Snapshot{Checklist: all}, now).Recommendations {
		if rec.Kind == "checklist" {
			t.Fatal("a finished checklist still recommends")
		}
	}
}

func TestRecommendationsAreCappedAndDeterministic(t *testing.T) {
	var opps []OppRow
	for i := 0; i < 12; i++ {
		opps = append(opps, OppRow{ID: string(rune('a' + i)), Title: "T", Kind: "job", Status: "saved", Deadline: at(1 + i%5)})
	}
	s := Snapshot{Opps: opps, DSA: []DSARow{{Topic: "arrays", Status: "solved"}}}
	first := Analyse(s, now)
	if len(first.Recommendations) != maxRecs {
		t.Fatalf("got %d", len(first.Recommendations))
	}
	for i := 0; i < 20; i++ {
		if !reflect.DeepEqual(Analyse(s, now), first) {
			t.Fatal("report changed between runs")
		}
	}
}

func TestProjectGapRecommendationPrefersFeatured(t *testing.T) {
	s := Snapshot{Projects: []Project{{ID: "p1", Title: "Plain", Status: "building"}, {ID: "p2", Title: "Star", Status: "building", Featured: true}}}
	r := Analyse(s, now)
	if r.Projects.Total != 2 || r.Projects.WithGaps != 2 || r.Projects.Featured != 1 {
		t.Fatalf("%+v", r.Projects)
	}
	for _, rec := range r.Recommendations {
		if rec.Kind == "project_gaps" && rec.Action.ID != "p2" {
			t.Fatalf("should point at the featured project: %+v", rec)
		}
	}
}
