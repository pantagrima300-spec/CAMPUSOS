package diagnosis

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type fixture struct {
	Language  string `json:"language"`
	Category  string `json:"category"`
	Exception string `json:"exception"`
	Source    string `json:"source"`
	Stderr    string `json:"stderr"`
}

// The fixtures are real error output from running small broken programs with Python 3.14 and Node 24 on the
// development machine (the sandbox uses Python 3.12 and Node 22, whose messages differ slightly).
func TestRealErrorOutput(t *testing.T) {
	b, err := os.ReadFile("testdata/stderr.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx []fixture
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	if len(fx) < 15 {
		t.Fatalf("fixtures: %d", len(fx))
	}
	for _, f := range fx {
		info := ParseError(f.Language, f.Stderr)
		if info.Name != f.Exception {
			t.Errorf("%s %s: parsed name %q", f.Language, f.Exception, info.Name)
		}
		verdict := "runtime_error"
		d := DiagnoseCode(CodeFacts{Language: f.Language, Verdict: verdict, Passed: 0, Total: 1,
			Tests: []TestResult{{Position: 1, Verdict: "runtime_error", Stderr: f.Stderr, Input: "0\n"}}})
		if d == nil || d.Primary != f.Category {
			t.Errorf("%s %s: got %+v want %s", f.Language, f.Exception, d, f.Category)
			continue
		}
		if d.Label != "likely" {
			t.Errorf("%s %s: label %s", f.Language, f.Exception, d.Label)
		}
		if len(d.Hints) != 3 {
			t.Errorf("hints: %d", len(d.Hints))
		}
	}
}

func TestParseErrorLines(t *testing.T) {
	b, _ := os.ReadFile("testdata/stderr.json")
	var fx []fixture
	_ = json.Unmarshal(b, &fx)
	want := map[string]int{"NameError": 1, "IndexError": 2, "KeyError": 2, "RecursionError": 2, "ReferenceError": 1, "TypeError": 0}
	for _, f := range fx {
		w, ok := want[f.Exception]
		if !ok || w == 0 {
			continue
		}
		if got := ParseError(f.Language, f.Stderr).Line; got != w {
			t.Errorf("%s %s: line %d want %d", f.Language, f.Exception, got, w)
		}
	}
}

func tests(ts ...TestResult) []TestResult { return ts }

func TestNothingToDiagnose(t *testing.T) {
	for _, v := range []string{"accepted", "ran", "internal_error", ""} {
		if DiagnoseCode(CodeFacts{Verdict: v}) != nil {
			t.Errorf("verdict %q diagnosed", v)
		}
	}
}

func TestComplexity(t *testing.T) {
	d := DiagnoseCode(CodeFacts{Language: "python", Verdict: "time_limit", Passed: 2, Total: 3, TimeLimitMS: 2000, Tests: tests(
		TestResult{Position: 1, Verdict: "accepted", Input: "5", TimeMS: 10},
		TestResult{Position: 2, Verdict: "accepted", Input: "50", TimeMS: 40},
		TestResult{Position: 3, Verdict: "time_limit", Input: strings.Repeat("9 ", 5000), TimeMS: 2000},
	)})
	if d.Primary != CodeComplexity || d.Label != "likely" || !strings.Contains(strings.Join(d.Hypotheses[0].Evidence, " "), "Larger inputs took longer") {
		t.Fatalf("%+v", d)
	}
	if !strings.Contains(d.Hints[2].Text, "Test 3") {
		t.Fatalf("level 3: %s", d.Hints[2].Text)
	}
}

func TestWrongAnswerCategories(t *testing.T) {
	pass := func(n int, in string) TestResult { return TestResult{Position: n, Verdict: "accepted", Input: in} }
	cases := []struct {
		name string
		f    CodeFacts
		want string
		lbl  string
	}{
		{"formatting only", CodeFacts{Verdict: "wrong_answer", Passed: 0, Total: 1, Tests: tests(TestResult{Position: 1, Verdict: "wrong_answer", Input: "3", Stdout: "3.0", Expected: "3"})}, CodeFormat, "likely"},
		{"case only", CodeFacts{Verdict: "wrong_answer", Passed: 0, Total: 1, Tests: tests(TestResult{Position: 1, Verdict: "wrong_answer", Input: "3", Stdout: "YES", Expected: "Yes"})}, CodeFormat, "likely"},
		{"empty input after passes", CodeFacts{Verdict: "wrong_answer", Passed: 2, Total: 3, Tests: tests(pass(1, "1 2 3"), pass(2, "4 5"), TestResult{Position: 3, Verdict: "wrong_answer", Input: "", Stdout: "0", Expected: "none"})}, CodeEdge, "likely"},
		{"only zero", CodeFacts{Verdict: "wrong_answer", Passed: 2, Total: 3, Tests: tests(pass(1, "1 2 3"), pass(2, "4 5 6"), TestResult{Position: 3, Verdict: "wrong_answer", Input: "0 5 6", Stdout: "1", Expected: "2"})}, CodeEdge, "likely"},
		{"only negative", CodeFacts{Verdict: "wrong_answer", Passed: 1, Total: 2, Tests: tests(pass(1, "1 2 3"), TestResult{Position: 2, Verdict: "wrong_answer", Input: "-1 2 3", Stdout: "1", Expected: "2"})}, CodeEdge, "likely"},
		{"all fail, plain mismatch", CodeFacts{Verdict: "wrong_answer", Passed: 0, Total: 3, Tests: tests(
			TestResult{Position: 1, Verdict: "wrong_answer", Input: "1 2 3", Stdout: "5", Expected: "6"},
			TestResult{Position: 2, Verdict: "wrong_answer", Input: "4 5 6", Stdout: "1", Expected: "15"})}, CodeLogic, "possible"},
		{"some pass, ordinary failure", CodeFacts{Verdict: "wrong_answer", Passed: 1, Total: 2, Tests: tests(pass(1, "1 2 3"), TestResult{Position: 2, Verdict: "wrong_answer", Input: "4 5 6 7", Stdout: "1", Expected: "22"})}, CodeLogic, "possible"},
	}
	for _, c := range cases {
		d := DiagnoseCode(c.f)
		if d == nil || d.Primary != c.want || d.Label != c.lbl {
			t.Errorf("%s: got %+v want %s/%s", c.name, d, c.want, c.lbl)
		}
	}
}

func TestFormatOnlyDoesNotMatchRealDifferences(t *testing.T) {
	for _, c := range [][2]string{{"4", "5"}, {"1 2 3", "1 2"}, {"", "5"}, {"3.1", "3"}} {
		if formatOnly(c[0], c[1]) {
			t.Errorf("%q vs %q treated as formatting", c[0], c[1])
		}
	}
	if !formatOnly("1  2\n3", "1 2 3") || !formatOnly("2.50", "2.5") {
		t.Error("formatting differences missed")
	}
}

func TestHintsAreProgressiveAndLevel3IsTheOnlyOneShowingTests(t *testing.T) {
	d := DiagnoseCode(CodeFacts{Verdict: "wrong_answer", Passed: 2, Total: 3, Tests: tests(
		TestResult{Position: 1, Verdict: "accepted", Input: "1 2 3"}, TestResult{Position: 2, Verdict: "accepted", Input: "4 5"},
		TestResult{Position: 3, Verdict: "wrong_answer", Input: "", Stdout: "0", Expected: "SECRET-EXPECTED"})})
	if len(d.Hints) != 3 {
		t.Fatal("three levels expected")
	}
	for i := 0; i < 2; i++ {
		if strings.Contains(d.Hints[i].Text, "SECRET-EXPECTED") || strings.Contains(d.Hints[i].Text, "Expected:") {
			t.Errorf("level %d reveals the expected output", i+1)
		}
		if d.Hints[i].Level != i+1 {
			t.Error("levels out of order")
		}
	}
	if !strings.Contains(d.Hints[2].Text, "SECRET-EXPECTED") {
		t.Error("level 3 should show the student's own test")
	}
	if d.Failing == nil || d.Failing.Expected != "SECRET-EXPECTED" {
		t.Errorf("failing view: %+v", d.Failing)
	}
}

func TestRepeatedOutcomeIsNoted(t *testing.T) {
	d := DiagnoseCode(CodeFacts{Language: "python", Verdict: "runtime_error", Total: 1, Prior: []Prior{{Verdict: "wrong_answer"}, {Verdict: "runtime_error"}, {Verdict: "runtime_error"}},
		Tests: tests(TestResult{Position: 1, Verdict: "runtime_error", Stderr: "Traceback (most recent call last):\n  File \"/tmp/main.py\", line 4, in <module>\nNameError: name 'x' is not defined\n"})})
	ev := strings.Join(d.Hypotheses[0].Evidence, " ")
	if !strings.Contains(ev, "third attempt in a row") || !strings.Contains(ev, "line 4") {
		t.Fatalf("%s", ev)
	}
}

func TestCodePatternsMinimum(t *testing.T) {
	pid := "p1"
	mk := func(facts CodeFacts) CodeItem { return CodeItem{ProblemID: &pid, ProblemTitle: "Sum", Facts: facts} }
	crash := CodeFacts{Language: "python", Verdict: "runtime_error", Tests: tests(TestResult{Position: 1, Verdict: "runtime_error", Stderr: "NameError: name 'x' is not defined\n"})}
	if r := BuildCodePatterns([]CodeItem{mk(crash), mk(crash)}); len(r.Categories) != 0 || len(r.RepeatedOn) != 0 {
		t.Fatalf("two failures reported: %+v", r)
	}
	r := BuildCodePatterns([]CodeItem{mk(crash), mk(crash), mk(crash)})
	if len(r.Categories) != 1 || r.Categories[0].Category != CodeRuntime || len(r.RepeatedOn) != 1 || r.RepeatedOn[0].Failures != 3 {
		t.Fatalf("%+v", r)
	}
}
