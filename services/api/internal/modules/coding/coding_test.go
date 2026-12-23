package coding

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestEquivalent(t *testing.T) {
	yes := [][2]string{
		{"1 2\n", "1 2"}, {"a\nb\n\n\n", "a\nb"}, {"a  \nb\t\n", "a\nb"}, {"a\r\nb\r\n", "a\nb\n"}, {"", "\n\n"},
	}
	no := [][2]string{
		{"1 2", "1  2"}, {"a\nb", "b\na"}, {"Yes", "yes"}, {"1", "1 1"}, {"a\n\nb", "a\nb"}, {"  a", "a"},
	}
	for _, c := range yes {
		if !Equivalent(c[0], c[1]) {
			t.Errorf("%q should equal %q", c[0], c[1])
		}
	}
	for _, c := range no {
		if Equivalent(c[0], c[1]) {
			t.Errorf("%q should not equal %q", c[0], c[1])
		}
	}
}

func TestProblemValidation(t *testing.T) {
	good := ProblemInput{Title: "  Sum  two ", Statement: "Add them.", Tests: []TestInput{{Input: "1 2\r\n", ExpectedOutput: "3\r\n"}}}
	good.Normalise()
	if f := good.Validate(); len(f) != 0 {
		t.Fatalf("valid problem rejected: %v", f)
	}
	if good.Title != "Sum two" || good.Difficulty != 2 || good.TimeLimitMS != 2000 || good.MemoryMB != 128 || good.Tests[0].Input != "1 2\n" {
		t.Fatalf("normalise: %+v", good)
	}
	many := make([]TestInput, 31)
	for i := range many {
		many[i] = TestInput{ExpectedOutput: "x"}
	}
	cases := map[string]func(*ProblemInput){
		"no title":        func(p *ProblemInput) { p.Title = "" },
		"no statement":    func(p *ProblemInput) { p.Statement = "" },
		"difficulty":      func(p *ProblemInput) { p.Difficulty = 9 },
		"time too low":    func(p *ProblemInput) { p.TimeLimitMS = 10 },
		"time too high":   func(p *ProblemInput) { p.TimeLimitMS = 60000 },
		"memory":          func(p *ProblemInput) { p.MemoryMB = 4096 },
		"no tests":        func(p *ProblemInput) { p.Tests = nil },
		"too many tests":  func(p *ProblemInput) { p.Tests = many },
		"empty expected":  func(p *ProblemInput) { p.Tests[0].ExpectedOutput = "  \n" },
		"huge input":      func(p *ProblemInput) { p.Tests[0].Input = strings.Repeat("x", MaxStdinChars+1) },
		"nul in expected": func(p *ProblemInput) { p.Tests[0].ExpectedOutput = "a\x00" },
	}
	for name, mut := range cases {
		p := ProblemInput{Title: "t", Statement: "s", Tests: []TestInput{{Input: "i", ExpectedOutput: "o"}}}
		p.Normalise()
		mut(&p)
		if len(p.Validate()) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestCodeValidation(t *testing.T) {
	if f := (SubmitInput{Language: "python", Source: "print(1)"}).Validate(); len(f) != 0 {
		t.Fatal(f)
	}
	for name, in := range map[string]RunInput{
		"language": {Language: "bash", Source: "ls"},
		"empty":    {Language: "python", Source: " \n"},
		"huge":     {Language: "python", Source: strings.Repeat("x", MaxSourceBytes+1)},
		"nul":      {Language: "python", Source: "a\x00"},
		"stdin":    {Language: "python", Source: "x", Stdin: strings.Repeat("x", MaxStdinChars+1)},
	} {
		if len(in.Validate()) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
}

// scripted is a fake runner: the source says what happens, the stdin is echoed upper-cased.
type scripted struct{ calls int }

func (s *scripted) Languages(context.Context) ([]Language, error) { return nil, nil }
func (s *scripted) Run(_ context.Context, r RunRequest) (RunResponse, error) {
	s.calls++
	switch {
	case strings.Contains(r.Source, "INFRA"):
		return RunResponse{}, errors.New("connection refused")
	case strings.Contains(r.Source, "SANDBOXFAIL"):
		return RunResponse{Status: "internal_error", Stderr: "image missing"}, nil
	case strings.Contains(r.Source, "TLE"):
		return RunResponse{Status: "time_limit", TimeMS: r.TimeoutMS}, nil
	case strings.Contains(r.Source, "CRASH"):
		return RunResponse{Status: "runtime_error", ExitCode: 1, Stderr: "Traceback"}, nil
	}
	return RunResponse{Status: "ok", Stdout: strings.ToUpper(r.Stdin) + "\n", TimeMS: 12}, nil
}

func TestJudge(t *testing.T) {
	tests := []Test{{Input: "a", ExpectedOutput: "A"}, {Input: "b", ExpectedOutput: "B"}, {Input: "c", ExpectedOutput: "WRONG"}, {Input: "d", ExpectedOutput: "D"}}
	rn := &scripted{}
	f, err := Judge(context.Background(), rn, &Job{Kind: "submit", Source: "ok", Tests: tests, TimeLimitMS: 1000, MemoryMB: 64}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if f.Verdict != VWrongAnswer || f.Passed != 2 || f.Total != 4 || rn.calls != 3 {
		t.Fatalf("%+v calls=%d", f, rn.calls)
	}
	if f.Results[2].Verdict != VWrongAnswer || f.Results[2].Expected != "WRONG" || f.Results[3].Verdict != VSkipped {
		t.Fatalf("results: %+v", f.Results)
	}

	f, _ = Judge(context.Background(), &scripted{}, &Job{Kind: "submit", Source: "ok", Tests: tests[:2], TimeLimitMS: 1000, MemoryMB: 64}, func() {})
	if f.Verdict != VAccepted || f.Passed != 2 || f.MaxTimeMS != 12 {
		t.Fatalf("accepted: %+v", f)
	}
	for src, want := range map[string]string{"TLE": VTimeLimit, "CRASH": VRuntimeError} {
		f, _ = Judge(context.Background(), &scripted{}, &Job{Kind: "submit", Source: src, Tests: tests[:2], TimeLimitMS: 1000, MemoryMB: 64}, func() {})
		if f.Verdict != want || f.Passed != 0 || f.Results[1].Verdict != VSkipped {
			t.Errorf("%s: %+v", src, f)
		}
	}
	for _, src := range []string{"INFRA", "SANDBOXFAIL"} {
		if _, err := Judge(context.Background(), &scripted{}, &Job{Kind: "submit", Source: src, Tests: tests, TimeLimitMS: 1000, MemoryMB: 64}, func() {}); !errors.Is(err, ErrInfrastructure) {
			t.Errorf("%s should be an infrastructure error, got %v", src, err)
		}
	}
	// a free run grades nothing
	f, _ = Judge(context.Background(), &scripted{}, &Job{Kind: "run", Source: "ok", Stdin: "hi", TimeLimitMS: 5000, MemoryMB: 128}, func() {})
	if f.Verdict != VRan || f.Results[0].Stdout != "HI\n" {
		t.Fatalf("run: %+v", f)
	}
}

func TestClipKeepsValidUTF8(t *testing.T) {
	s := clip(strings.Repeat("é", 100), 51)
	if !strings.HasSuffix(s, "(truncated)") || strings.Contains(s, "\ufffd") {
		t.Fatalf("%q", s)
	}
	if clip("short", 10) != "short" {
		t.Fatal("short text changed")
	}
}
