package diagnosis

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	CodeSyntax     = "syntax_error"
	CodeRuntime    = "runtime_error"
	CodeComplexity = "complexity_issue"
	CodeFormat     = "output_format"
	CodeEdge       = "edge_case_failure"
	CodeLogic      = "logic_error"
	CodeUnclear    = "unclear"
)

var CodingCategories = []string{CodeSyntax, CodeRuntime, CodeComplexity, CodeFormat, CodeEdge, CodeLogic, CodeUnclear}

// TestResult is one judged test. Tests are the student's own (there is no hidden-test flag in this
// product), which is why level-3 hints may show them. If hidden tests are ever added, level 3 must be
// restricted to tests the student has already seen.
type TestResult struct {
	Position int
	Verdict  string
	TimeMS   int
	Stdout   string
	Stderr   string
	Input    string
	Expected string
}

type Prior struct {
	Verdict string
	Passed  int
	Total   int
}

type CodeFacts struct {
	Language    string
	Verdict     string
	Passed      int
	Total       int
	TimeLimitMS int
	Tests       []TestResult
	Prior       []Prior // earlier judged submissions of the same problem, oldest first
}

type CodeHint struct {
	Level int    `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type TestView struct {
	Position int    `json:"position"`
	Input    string `json:"input"`
	Actual   string `json:"your_output"`
	Expected string `json:"expected_output"`
}

type CodeHypothesis struct {
	Category string   `json:"category"`
	Label    string   `json:"label"`
	Evidence []string `json:"evidence"`
	Strength Strength `json:"-"`
}

type CodeDiagnosis struct {
	Primary    string           `json:"primary"`
	Label      string           `json:"label"`
	Hypotheses []CodeHypothesis `json:"hypotheses"`
	Hints      []CodeHint       `json:"-"`
	Failing    *TestView        `json:"-"`
	Limits     string           `json:"limits"`
	Version    string           `json:"engine_version"`
}

const codeLimits = "These are hypotheses from the judge's verdicts, the error text and the shape of your tests, not a reading of your code. A wrong answer can have many causes, and the tests you wrote may not cover the real problem."

var (
	pyLineRe  = regexp.MustCompile(`File "[^"]*main\.py", line (\d+)`)
	jsLineRe  = regexp.MustCompile(`main\.js:(\d+)`)
	excRe     = regexp.MustCompile(`(?m)^((?:[A-Za-z]+\.)*[A-Za-z]*(?:Error|Exception)): ?(.*)$`)
	syntaxSet = map[string]bool{"SyntaxError": true, "IndentationError": true, "TabError": true}
)

// ErrorInfo is what can be read from a failing program's error text.
type ErrorInfo struct {
	Name    string
	Message string
	Line    int
}

func ParseError(lang, stderr string) ErrorInfo {
	var e ErrorInfo
	ms := excRe.FindAllStringSubmatch(stderr, -1)
	if len(ms) > 0 {
		m := ms[len(ms)-1]
		e.Name, e.Message = m[1], strings.TrimSpace(m[2])
		if i := strings.LastIndex(e.Name, "."); i >= 0 {
			e.Name = e.Name[i+1:]
		}
	}
	var lm [][]string
	if lang == "python" {
		lm = pyLineRe.FindAllStringSubmatch(stderr, -1)
	} else {
		lm = jsLineRe.FindAllStringSubmatch(stderr, -1)
	}
	if len(lm) > 0 {
		// Python lists frames outermost first, so the last is where it failed; Node's header names the failing line first.
		pick := lm[len(lm)-1]
		if lang != "python" {
			pick = lm[0]
		}
		e.Line, _ = strconv.Atoi(pick[1])
	}
	return e
}

var runtimeMeaning = map[string]string{
	"NameError":         "a name is used that was never defined (often a typo or a variable used before it is set)",
	"ReferenceError":    "a name is used that was never defined (often a typo or a variable used before it is set)",
	"TypeError":         "an operation was applied to a value of the wrong type (for example adding text to a number, or reading a property of undefined)",
	"IndexError":        "a list position outside its length was read",
	"RangeError":        "a value was out of range, which in recursion usually means a missing or unreachable base case",
	"KeyError":          "a dictionary key that is not there was read",
	"ZeroDivisionError": "something was divided by zero",
	"ValueError":        "a value had the right type but an unacceptable content (often converting input text to a number)",
	"RecursionError":    "recursion went too deep, which usually means a missing or unreachable base case",
	"AttributeError":    "a method or attribute was used on a value that does not have it",
	"EOFError":          "the program read more input than the test provided",
}

// DiagnoseCode explains a judged submission. It returns nil for accepted, plain "run" and internal-error
// outcomes (the last is not the student's code).
func DiagnoseCode(f CodeFacts) *CodeDiagnosis {
	switch f.Verdict {
	case "accepted", "ran", "internal_error", "":
		return nil
	}
	var hs []CodeHypothesis
	add := func(cat string, s Strength, ev ...string) {
		hs = append(hs, CodeHypothesis{Category: cat, Strength: s, Label: s.Label(), Evidence: ev})
	}
	var failing *TestResult
	for i := range f.Tests {
		if f.Tests[i].Verdict != "accepted" && f.Tests[i].Verdict != "skipped" && f.Tests[i].Verdict != "ran" {
			failing = &f.Tests[i]
			break
		}
	}
	var info ErrorInfo
	if failing != nil {
		info = ParseError(f.Language, failing.Stderr)
	}
	switch f.Verdict {
	case "runtime_error":
		if syntaxSet[info.Name] {
			add(CodeSyntax, Medium, fmt.Sprintf("The program did not start: %s%s.", info.Name, at(info.Line)))
		} else if info.Name != "" {
			ev := fmt.Sprintf("The program crashed with %s%s.", info.Name, at(info.Line))
			if m, ok := runtimeMeaning[info.Name]; ok {
				ev += " That means " + m + "."
			}
			add(CodeRuntime, Medium, ev)
			if info.Name == "EOFError" && failing != nil && strings.TrimSpace(failing.Input) == "" {
				add(CodeEdge, Weak, "The failing test has no input at all.")
			}
		} else {
			add(CodeRuntime, Weak, "The program crashed but no error message could be read from its output.")
		}
	case "time_limit":
		ev := "The program ran out of time"
		if f.TimeLimitMS > 0 {
			ev += fmt.Sprintf(" (limit %d ms)", f.TimeLimitMS)
		}
		ev += "."
		if f.Passed > 0 {
			ev += fmt.Sprintf(" It passed %d of %d tests, so it works on some inputs.", f.Passed, f.Total)
		}
		s := Medium
		if grows(f.Tests) {
			ev += " Larger inputs took longer."
		}
		add(CodeComplexity, s, ev, "A loop that never ends is also possible; check the loop conditions first.")
	case "memory_limit":
		add(CodeComplexity, Medium, "The program used more memory than allowed (for example by storing far more than it needs).")
	case "output_limit":
		add(CodeRuntime, Medium, "The program printed more than the allowed amount, which usually means a loop that never ends.")
	case "wrong_answer":
		hs = wrongAnswer(f, failing)
	}
	d := &CodeDiagnosis{Hypotheses: []CodeHypothesis{}, Limits: codeLimits, Version: EngineVersion, Failing: viewOf(failing, f.Verdict)}
	// Strength first, then the order in which the rules were added.
	for _, h := range hs {
		d.Hypotheses = append(d.Hypotheses, h)
	}
	stableByStrength(d.Hypotheses)
	if len(d.Hypotheses) == 0 {
		d.Primary, d.Label = CodeUnclear, "unclear"
	} else {
		d.Primary, d.Label = d.Hypotheses[0].Category, d.Hypotheses[0].Label
	}
	// Repeated identical outcomes and progress, for context only.
	if n := repeats(f); n >= 1 {
		if len(d.Hypotheses) > 0 {
			d.Hypotheses[0].Evidence = append(d.Hypotheses[0].Evidence, fmt.Sprintf("This is the %s attempt in a row with the same outcome.", ordinal(n+1)))
		}
	}
	d.Hints = hintsFor(d.Primary, f, info, failing)
	return d
}

func at(line int) string {
	if line > 0 {
		return fmt.Sprintf(" on line %d", line)
	}
	return ""
}

func stableByStrength(hs []CodeHypothesis) {
	for i := 1; i < len(hs); i++ {
		for j := i; j > 0 && hs[j].Strength > hs[j-1].Strength; j-- {
			hs[j], hs[j-1] = hs[j-1], hs[j]
		}
	}
}

func ordinal(n int) string {
	switch n {
	case 2:
		return "second"
	case 3:
		return "third"
	}
	return strconv.Itoa(n) + "th"
}

// repeats counts the most recent earlier submissions with the same verdict, consecutively.
func repeats(f CodeFacts) int {
	n := 0
	for i := len(f.Prior) - 1; i >= 0 && f.Prior[i].Verdict == f.Verdict; i-- {
		n++
	}
	return n
}

func grows(ts []TestResult) bool {
	var okIn, badIn int
	okSeen, badSeen := false, false
	for _, t := range ts {
		n := utf8.RuneCountInString(t.Input)
		if t.Verdict == "accepted" && (!okSeen || n > okIn) {
			okIn, okSeen = n, true
		}
		if t.Verdict == "time_limit" && (!badSeen || n < badIn) {
			badIn, badSeen = n, true
		}
	}
	return okSeen && badSeen && badIn > okIn
}

func viewOf(t *TestResult, verdict string) *TestView {
	if t == nil || verdict != "wrong_answer" {
		return nil
	}
	return &TestView{Position: t.Position, Input: t.Input, Actual: t.Stdout, Expected: t.Expected}
}

func wrongAnswer(f CodeFacts, failing *TestResult) []CodeHypothesis {
	var hs []CodeHypothesis
	add := func(cat string, s Strength, ev ...string) {
		hs = append(hs, CodeHypothesis{Category: cat, Strength: s, Label: s.Label(), Evidence: ev})
	}
	if failing == nil {
		return hs
	}
	if formatOnly(failing.Stdout, failing.Expected) {
		add(CodeFormat, Medium, fmt.Sprintf("On test %d your output and the expected output are the same except for formatting (spacing, letter case or number format).", failing.Position))
	}
	edge, why := edgeShaped(f.Tests, failing)
	switch {
	case f.Passed > 0 && edge:
		add(CodeEdge, Medium, fmt.Sprintf("It passed %d of %d tests, and failing test %d is %s.", f.Passed, f.Total, failing.Position, why))
	case edge:
		add(CodeEdge, Weak, fmt.Sprintf("Failing test %d is %s.", failing.Position, why))
	}
	switch {
	case f.Passed == 0 && f.Total >= 2:
		add(CodeLogic, Weak, fmt.Sprintf("It failed all %d tests, which more often means the problem was understood differently than intended, or the core step is wrong.", f.Total))
	case f.Passed > 0 && !edge:
		add(CodeLogic, Weak, fmt.Sprintf("It passed %d of %d tests, so the main idea works but some cases are handled wrongly.", f.Passed, f.Total))
	}
	return hs
}

// formatOnly: equal after collapsing whitespace, equal ignoring letter case, or equal as numbers token by token.
func formatOnly(actual, expected string) bool {
	if strings.TrimSpace(actual) == "" {
		return false
	}
	a, e := strings.Fields(actual), strings.Fields(expected)
	if strings.Join(a, " ") == strings.Join(e, " ") {
		return true
	}
	if strings.EqualFold(strings.Join(a, " "), strings.Join(e, " ")) {
		return true
	}
	if len(a) != len(e) || len(a) == 0 {
		return false
	}
	for i := range a {
		x, err1 := strconv.ParseFloat(a[i], 64)
		y, err2 := strconv.ParseFloat(e[i], 64)
		if err1 == nil && err2 == nil {
			if math.Abs(x-y) > 1e-9*math.Max(1, math.Abs(y)) {
				return false
			}
		} else if a[i] != e[i] {
			return false
		}
	}
	return true
}

// edgeShaped: the failing test has an empty input, a single value, a zero or negative number the passing
// tests do not have, or is smaller than every passing test.
func edgeShaped(tests []TestResult, failing *TestResult) (bool, string) {
	toks := strings.Fields(failing.Input)
	if len(toks) == 0 {
		return true, "an empty input"
	}
	var passing []TestResult
	for _, t := range tests {
		if t.Verdict == "accepted" {
			passing = append(passing, t)
		}
	}
	hasZero, hasNeg := false, false
	for _, t := range toks {
		if v, err := strconv.ParseFloat(t, 64); err == nil {
			hasZero = hasZero || v == 0
			hasNeg = hasNeg || v < 0
		}
	}
	seen := func(pred func(string) bool) bool {
		for _, p := range passing {
			for _, t := range strings.Fields(p.Input) {
				if pred(t) {
					return true
				}
			}
		}
		return false
	}
	if hasZero && len(passing) > 0 && !seen(func(t string) bool { v, err := strconv.ParseFloat(t, 64); return err == nil && v == 0 }) {
		return true, "the only one using a zero"
	}
	if hasNeg && len(passing) > 0 && !seen(func(t string) bool { v, err := strconv.ParseFloat(t, 64); return err == nil && v < 0 }) {
		return true, "the only one using a negative number"
	}
	if len(toks) == 1 && len(passing) > 0 {
		multi := false
		for _, p := range passing {
			multi = multi || len(strings.Fields(p.Input)) > 1
		}
		if multi {
			return true, "a single-value input, smaller than the tests that passed"
		}
	}
	if len(passing) > 0 {
		smaller := true
		for _, p := range passing {
			if len(strings.Fields(p.Input)) <= len(toks) {
				smaller = false
			}
		}
		if smaller {
			return true, "smaller than every test that passed"
		}
	}
	return false, ""
}

func hintsFor(cat string, f CodeFacts, info ErrorInfo, failing *TestResult) []CodeHint {
	h := func(l int, title, text string) CodeHint { return CodeHint{Level: l, Title: title, Text: text} }
	switch cat {
	case CodeSyntax:
		return []CodeHint{
			h(1, "Think", "Python or Node refused to run the program because it is not valid code. Read the program slowly, line by line, as the interpreter would."),
			h(2, "Where to look", fmt.Sprintf("The problem is reported%s. Check that line and the one just before it: missing brackets, colons, quotes or indentation are the usual causes.", at(info.Line))),
			h(3, "The message", fmt.Sprintf("The interpreter said: %s: %s", info.Name, info.Message)),
		}
	case CodeRuntime:
		return []CodeHint{
			h(1, "Think", "The program started but crashed partway. Which value could be missing, empty or out of range when it runs?"),
			h(2, "Where to look", fmt.Sprintf("It crashed with %s%s. Check what each value on that line can be for the failing test.", orWord(info.Name, "an error"), at(info.Line))),
			h(3, "The message", fmt.Sprintf("The error said: %s: %s", orWord(info.Name, "error"), info.Message)),
		}
	case CodeComplexity:
		return []CodeHint{
			h(1, "Think", "The program is correct on small inputs but too slow or too large on a bigger one. How many times does your innermost loop run when the input has n items?"),
			h(2, "Where to look", "Look for a loop inside a loop, or a search through a list that you repeat many times. Could a dictionary, set or sorted order avoid repeating work? Also check that every loop can end."),
			h(3, "Your tests", timingText(f)),
		}
	case CodeFormat:
		hh := []CodeHint{
			h(1, "Think", "The program may be computing the right thing but printing it differently from what is expected. Compare how the answer is printed, not what it is."),
			h(2, "Where to look", "Check spaces between values, line breaks, letter case, and how many decimals are printed."),
		}
		return append(hh, h(3, "Your test", testText(failing)))
	case CodeEdge:
		return []CodeHint{
			h(1, "Think", "The main idea works on some inputs but fails on another. What is the smallest, emptiest or most unusual input you can imagine for this problem?"),
			h(2, "Where to look", "Trace your program by hand on an input with a single value, with zero, with a negative number, or with nothing at all, and see where it first goes wrong."),
			h(3, "Your test", testText(failing)),
		}
	case CodeLogic:
		return []CodeHint{
			h(1, "Think", "Re-read the problem statement. In your own words, what should the output be for the simplest test? Does your program do that?"),
			h(2, "Where to look", "Work through the first failing test by hand, step by step, and write down the value of each variable. The first step where your hand result differs from the program's is where to look."),
			h(3, "Your test", testText(failing)),
		}
	}
	return []CodeHint{
		h(1, "Think", "Nothing specific stands out. Re-read the problem and run the program on a tiny input you can solve by hand."),
		h(2, "Where to look", "Print intermediate values and compare them with your hand calculation."),
		h(3, "Your test", testText(failing)),
	}
}

func orWord(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func testText(t *TestResult) string {
	if t == nil {
		return "No failing test is available to show."
	}
	return fmt.Sprintf("Test %d (one of your own tests). Input: %s. Your program printed: %s. Expected: %s.", t.Position, quote(t.Input), quote(t.Stdout), quote(t.Expected))
}

func timingText(f CodeFacts) string {
	var slow, fast *TestResult
	for i := range f.Tests {
		t := &f.Tests[i]
		if t.Verdict == "time_limit" && slow == nil {
			slow = t
		}
		if t.Verdict == "accepted" && (fast == nil || t.TimeMS > fast.TimeMS) {
			fast = t
		}
	}
	if slow == nil {
		return "No timing information is available."
	}
	s := fmt.Sprintf("Test %d was the one that timed out (input of %d characters).", slow.Position, utf8.RuneCountInString(slow.Input))
	if fast != nil {
		s += fmt.Sprintf(" The slowest passing test, number %d, took %d ms with an input of %d characters.", fast.Position, fast.TimeMS, utf8.RuneCountInString(fast.Input))
	}
	return s
}

func quote(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "(nothing)"
	}
	r := []rune(s)
	if len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return strconv.Quote(s)
}
