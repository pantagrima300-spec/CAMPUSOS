package practice

import (
	"strings"
	"testing"
	"time"
)

const uid1 = "11111111-1111-1111-1111-111111111111"
const uid2 = "22222222-2222-2222-2222-222222222222"

func mcq() QuestionInput {
	return QuestionInput{SubjectID: uid1, Kind: "mcq", Prompt: "  What is 2+2?  ", Options: []OptionInput{{Body: " 3 "}, {Body: "4", IsCorrect: true}}}
}

func TestNormaliseDefaultsAndTags(t *testing.T) {
	in := mcq()
	in.Tags = []string{"  Graphs ", "graphs", "", "DP  Tabulation"}
	in.Normalise()
	if in.Prompt != "What is 2+2?" || in.Difficulty != 2 || in.SourceKind != "own" {
		t.Fatalf("defaults: %+v", in)
	}
	if got := strings.Join(in.Tags, "|"); got != "graphs|dp tabulation" {
		t.Fatalf("tags: %q", got)
	}
	if in.Options[0].Body != "3" {
		t.Fatalf("option not trimmed: %q", in.Options[0].Body)
	}
	if f := in.Validate(); len(f) != 0 {
		t.Fatalf("valid question rejected: %v", f)
	}
}

func TestValidateQuestion(t *testing.T) {
	one, two := 5.0, -1.0
	year := 2021
	cases := map[string]struct {
		mut   func(*QuestionInput)
		field string
	}{
		"no subject":        {func(q *QuestionInput) { q.SubjectID = "" }, "subject_id"},
		"bad kind":          {func(q *QuestionInput) { q.Kind = "essay" }, "kind"},
		"empty prompt":      {func(q *QuestionInput) { q.Prompt = " " }, "prompt"},
		"difficulty":        {func(q *QuestionInput) { q.Difficulty = 4 }, "difficulty"},
		"pyq needs year":    {func(q *QuestionInput) { q.SourceKind = "pyq" }, "source_year"},
		"year only for pyq": {func(q *QuestionInput) { q.SourceYear = &year }, "source_year"},
		"one option":        {func(q *QuestionInput) { q.Options = q.Options[:1] }, "options"},
		"no correct":        {func(q *QuestionInput) { q.Options[1].IsCorrect = false }, "options"},
		"two correct":       {func(q *QuestionInput) { q.Options[0].IsCorrect = true }, "options"},
		"duplicate options": {func(q *QuestionInput) { q.Options[0].Body = "4" }, "options"},
		"seven options": {func(q *QuestionInput) {
			for i := 0; i < 5; i++ {
				q.Options = append(q.Options, OptionInput{Body: strings.Repeat("x", i+1)})
			}
		}, "options"},
		"mcq with number":  {func(q *QuestionInput) { q.NumericAnswer = &one }, "kind"},
		"numerical no ans": {func(q *QuestionInput) { q.Kind = "numerical"; q.Options = nil }, "numeric_answer"},
		"negative tol": {func(q *QuestionInput) {
			q.Kind, q.Options, q.NumericAnswer, q.NumericTolerance = "numerical", nil, &one, &two
		}, "numeric_tolerance"},
		"short no answer": {func(q *QuestionInput) { q.Kind = "short"; q.Options = nil }, "model_answer"},
		"too many tags": {func(q *QuestionInput) {
			q.Tags = []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
		}, "tags"},
	}
	for name, c := range cases {
		q := mcq()
		c.mut(&q)
		q.Normalise()
		if _, bad := q.Validate()[c.field]; !bad {
			t.Errorf("%s: expected an error on %q, got %v", name, c.field, q.Validate())
		}
	}
	// a pyq with a year is fine
	q := mcq()
	q.SourceKind, q.SourceYear = "pyq", &year
	q.Normalise()
	if f := q.Validate(); len(f) != 0 {
		t.Errorf("pyq with year: %v", f)
	}
}

func TestValidateSession(t *testing.T) {
	in := SessionInput{}
	in.Normalise()
	if in.Count != 10 || in.Order != "random" || len(in.Validate()) != 0 {
		t.Fatalf("defaults: %+v %v", in, in.Validate())
	}
	for name, s := range map[string]SessionInput{
		"count too big": {Count: 51, Order: "random"},
		"bad order":     {Count: 5, Order: "worst"},
		"bad subject":   {Count: 5, Order: "random", SubjectID: "nope"},
		"bad kind":      {Count: 5, Order: "random", Kind: "x"},
	} {
		if len(s.Validate()) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
}

func f64(v float64) *float64 { return &v }
func b(v bool) *bool         { return &v }
func sp(s string) *string    { return &s }

func TestGrade(t *testing.T) {
	right, wrong := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	m := Question{Kind: "mcq", Options: []Option{{ID: right, IsCorrect: true}, {ID: wrong}}}
	if ok, f := Grade(m, AnswerInput{SelectedOptionID: sp(right)}); !ok || f != nil {
		t.Errorf("right option: %v %v", ok, f)
	}
	if ok, f := Grade(m, AnswerInput{SelectedOptionID: sp(wrong)}); ok || f != nil {
		t.Errorf("wrong option: %v %v", ok, f)
	}
	if _, f := Grade(m, AnswerInput{SelectedOptionID: sp("cccccccc-cccc-cccc-cccc-cccccccccccc")}); f["selected_option_id"] == "" {
		t.Error("an option of another question must be rejected")
	}
	if _, f := Grade(m, AnswerInput{}); f["selected_option_id"] == "" {
		t.Error("missing option must be rejected")
	}

	n := Question{Kind: "numerical", NumericAnswer: f64(9.81), NumericTolerance: f64(0.05)}
	for resp, want := range map[float64]bool{9.81: true, 9.85: true, 9.77: true, 9.9: false, 0: false} {
		if got, _ := Grade(n, AnswerInput{NumericResponse: f64(resp)}); got != want {
			t.Errorf("numeric %v: got %v want %v", resp, got, want)
		}
	}
	if _, f := Grade(n, AnswerInput{}); f["numeric_response"] == "" {
		t.Error("missing number must be rejected")
	}
	exact := Question{Kind: "numerical", NumericAnswer: f64(0.3), NumericTolerance: f64(0)}
	if ok, _ := Grade(exact, AnswerInput{NumericResponse: f64(0.1 + 0.2)}); !ok {
		t.Error("floating-point noise must not fail an exact answer")
	}

	s := Question{Kind: "short"}
	if ok, _ := Grade(s, AnswerInput{SelfCorrect: b(true)}); !ok {
		t.Error("self-assessed correct")
	}
	if _, f := Grade(s, AnswerInput{}); f["self_correct"] == "" {
		t.Error("self assessment required")
	}
}

func TestToViewHidesAnswersUntilAnswered(t *testing.T) {
	q := Question{ID: "q1", Kind: "mcq", Prompt: "p", Explanation: sp("because"), Options: []Option{{ID: "o1", Body: "x", IsCorrect: true}, {ID: "o2", Body: "y"}}}
	n := Question{ID: "q2", Kind: "numerical", NumericAnswer: f64(3), NumericTolerance: f64(0)}
	d := SessionData{ID: "s", Status: "active", Items: []SessionItem{
		{Position: 1, Question: q},
		{Position: 2, Question: n, Attempt: &Attempt{IsCorrect: true, NumericResponse: f64(3)}},
	}}
	v := toView(d, time.Now())
	if v.Questions[0].Result != nil {
		t.Fatal("unanswered question exposes a result")
	}
	for _, o := range v.Questions[0].Options {
		if o.ID == "" || o.Body == "" {
			t.Fatal("options missing")
		}
	}
	r := v.Questions[1].Result
	if r == nil || r.NumericAnswer == nil || *r.NumericAnswer != 3 {
		t.Fatalf("answered question should reveal the answer: %+v", r)
	}
	if v.Summary.Total != 2 || v.Summary.Answered != 1 || v.Summary.Correct != 1 {
		t.Fatalf("summary: %+v", v.Summary)
	}
}

func TestQuestionWhereIsParameterised(t *testing.T) {
	where, args := questionWhere(QuestionFilter{SubjectID: uid1, Query: "100%_x'; DROP TABLE questions;--", Tag: "dp", Difficulty: 2})
	if strings.Contains(where, "DROP") || strings.Contains(where, "'; ") {
		t.Fatalf("user text leaked into SQL: %s", where)
	}
	if len(args) != 4 {
		t.Fatalf("args: %v", args)
	}
	if got := args[3].(string); !strings.HasPrefix(got, `%100\%\_x`) {
		t.Fatalf("LIKE wildcards not escaped: %q", got)
	}
}

func TestSelfGradedKindsValidateAndGrade(t *testing.T) {
	for _, k := range []string{"short", "long", "conceptual", "interview"} {
		in := QuestionInput{SubjectID: uid1, Kind: k, Prompt: "Explain", ModelAnswer: "because", Difficulty: 2, SourceKind: "own"}
		if f := in.Validate(); len(f) != 0 {
			t.Fatalf("%s should validate: %v", k, f)
		}
		in.ModelAnswer = ""
		if f := in.Validate(); f["model_answer"] == "" {
			t.Fatalf("%s needs a model answer", k)
		}
		if !SelfGraded(k) {
			t.Fatalf("%s must be self-graded", k)
		}
		if _, f := Grade(Question{Kind: k}, AnswerInput{}); f["self_correct"] == "" {
			t.Fatalf("%s must require self_correct", k)
		}
		if ok, f := Grade(Question{Kind: k}, AnswerInput{SelfCorrect: b(true)}); !ok || len(f) != 0 {
			t.Fatalf("%s self-correct not honoured", k)
		}
	}
	if SelfGraded("mcq") || SelfGraded("numerical") || SelfGraded("programming") {
		t.Fatal("server-graded kinds must not be self-graded")
	}
}

func TestMarksMinutesHintsValidation(t *testing.T) {
	base := func() QuestionInput { in := mcq(); in.Normalise(); return in }
	n := func(v int) *int { return &v }
	cases := map[string]func(*QuestionInput){
		"marks":             func(in *QuestionInput) { in.Marks = n(0) },
		"estimated_minutes": func(in *QuestionInput) { in.EstimatedMinutes = n(241) },
		"hints":             func(in *QuestionInput) { in.Hints = []string{"a", "b", "c", "d"} },
	}
	for field, mut := range cases {
		in := base()
		mut(&in)
		if f := in.Validate(); f[field] == "" {
			t.Fatalf("%s should be rejected: %v", field, f)
		}
	}
	in := base()
	in.Marks, in.EstimatedMinutes, in.Hints = n(5), n(10), []string{" think about FIFO ", "", "   "}
	in.Normalise()
	if len(in.Hints) != 1 || in.Hints[0] != "think about FIFO" {
		t.Fatalf("hints not trimmed: %q", in.Hints)
	}
	if f := in.Validate(); len(f) != 0 {
		t.Fatalf("valid: %v", f)
	}
	in.Hints = []string{strings.Repeat("x", 501)}
	if f := in.Validate(); f["hints"] == "" {
		t.Fatal("long hint accepted")
	}
}

func TestCollectionInput(t *testing.T) {
	in := CollectionInput{Name: "  Exam   week "}
	in.Normalise()
	if in.Name != "Exam week" || len(in.Validate()) != 0 {
		t.Fatalf("%+v", in)
	}
	if (CollectionInput{Name: ""}).Validate()["name"] == "" || (CollectionInput{Name: strings.Repeat("a", 81)}).Validate()["name"] == "" {
		t.Fatal("name bounds")
	}
	f := questionWhereForTest(QuestionFilter{Collection: uid2})
	if !strings.Contains(f, "question_collection_items") || strings.Contains(f, uid2) {
		t.Fatalf("collection filter must be parameterised: %s", f)
	}
	if (SessionInput{Collection: "nope", Count: 5, Order: "random"}).Validate()["collection_id"] == "" {
		t.Fatal("bad collection id accepted")
	}
}

func questionWhereForTest(f QuestionFilter) string { s, _ := questionWhere(f); return s }

func TestTimedSessionInputAndDeadline(t *testing.T) {
	in := SessionInput{Count: 5, Order: "random", TimeLimitMinutes: 20}
	if f := in.Validate(); len(f) != 0 {
		t.Fatalf("valid: %v", f)
	}
	if got := in.timeLimitSeconds(); got == nil || *got != 1200 {
		t.Fatalf("seconds: %v", got)
	}
	if (SessionInput{Count: 5, Order: "random"}).timeLimitSeconds() != nil {
		t.Fatal("untimed session got a limit")
	}
	for _, bad := range []int{-1, 181} {
		in.TimeLimitMinutes = bad
		if in.Validate()["time_limit_minutes"] == "" {
			t.Fatalf("%d accepted", bad)
		}
	}
	start := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	lim := 600
	d := SessionData{CreatedAt: start, TimeLimitSeconds: &lim}
	if dl := d.Deadline(); dl == nil || !dl.Equal(start.Add(10*time.Minute)) {
		t.Fatalf("deadline: %v", dl)
	}
	if d.Expired(start.Add(10*time.Minute + 2*time.Second)) {
		t.Fatal("grace period not applied")
	}
	if !d.Expired(start.Add(10*time.Minute + TimeGrace + time.Second)) {
		t.Fatal("expired session still open")
	}
	if (SessionData{CreatedAt: start}).Expired(start.AddDate(1, 0, 0)) {
		t.Fatal("untimed session can never expire")
	}
	v := toView(d, start.Add(time.Minute))
	if v.TimeLimitSeconds == nil || v.Deadline == nil || v.Expired || !v.ServerTime.Equal(start.Add(time.Minute)) {
		t.Fatalf("view: %+v", v)
	}
}

func TestProgressHelpers(t *testing.T) {
	if Percent(0, 0) != nil || *Percent(1, 3) != 33 || *Percent(2, 3) != 67 {
		t.Fatal("percent")
	}
	now := time.Date(2026, 3, 30, 15, 0, 0, 0, time.UTC)
	days := FillDays(map[string]DayStat{"2026-03-30": {Date: "2026-03-30", Attempts: 4, Correct: 3}, "2026-02-28": {Date: "2026-02-28", Attempts: 1}}, now)
	if len(days) != ProgressDays || days[len(days)-1].Date != "2026-03-30" || days[len(days)-1].Attempts != 4 || days[0].Date != "2026-03-01" {
		t.Fatalf("days: first %v last %v", days[0], days[len(days)-1])
	}
	for _, d := range days {
		if d.Date == "2026-02-28" {
			t.Fatal("day outside the window kept")
		}
	}
	weak := WeakestUnits([]UnitStat{
		{Unit: "A", SubjectName: "S", Attempts: 2, Correct: 0}, // too few attempts to judge
		{Unit: "B", SubjectName: "S", Attempts: 4, Correct: 1},
		{Unit: "C", SubjectName: "S", Attempts: 5, Correct: 5},
		{Unit: "D", SubjectName: "S", Attempts: 3, Correct: 1},
	})
	if len(weak) != 3 || weak[0].Unit != "B" || weak[0].Accuracy != 25 || weak[1].Unit != "D" {
		t.Fatalf("weak: %+v", weak)
	}
	if !strings.Contains(ProgressStatment, "not a measure of verified knowledge") {
		t.Fatal("statement")
	}
}

func TestRevisionFilterIsParameterisedSQL(t *testing.T) {
	w, args := questionWhere(QuestionFilter{NeedsRevision: true})
	if !strings.Contains(w, "= false") || len(args) != 0 {
		t.Fatalf("%s %v", w, args)
	}
}
