// Package coding is the Coding Arena: a student's own problems and test cases, a queue of submissions, and
// the judge worker. Student code is never executed here; the worker sends it to the isolated code-runner.
package coding

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrTooManyQueued = errors.New("too many submissions waiting")
	ErrDailyLimit    = errors.New("daily submission limit reached")
	ErrProblemLimit  = errors.New("problem limit reached")
	ErrNotFinished   = errors.New("submission is still running")

	MaxProblems     = 100
	MaxTests        = 30
	MaxSourceBytes  = 16000
	MaxStdinChars   = 20000
	languages       = map[string]string{"python": "Python 3", "javascript": "JavaScript (Node.js)"}
	DefaultRunLimit = 5000 // ms for a free run
	DefaultRunMem   = 128
)

// Verdicts.
const (
	VAccepted      = "accepted"
	VWrongAnswer   = "wrong_answer"
	VTimeLimit     = "time_limit"
	VMemoryLimit   = "memory_limit"
	VOutputLimit   = "output_limit"
	VRuntimeError  = "runtime_error"
	VInternalError = "internal_error"
	VRan           = "ran"
	VSkipped       = "skipped"
)

// ---- types ----

type Test struct {
	ID             string `json:"id"`
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
}

type TestInput struct {
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
}

type Problem struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Statement   string    `json:"statement"`
	Difficulty  int       `json:"difficulty"`
	TimeLimitMS int       `json:"time_limit_ms"`
	MemoryMB    int       `json:"memory_mb"`
	TestCount   int       `json:"test_count"`
	Attempts    int       `json:"attempts"`
	Solved      bool      `json:"solved"`
	Tests       []Test    `json:"tests"` // empty in the list view
	CreatedAt   time.Time `json:"created_at"`
}

type ProblemInput struct {
	Title       string      `json:"title"`
	Statement   string      `json:"statement"`
	Difficulty  int         `json:"difficulty"`
	TimeLimitMS int         `json:"time_limit_ms"`
	MemoryMB    int         `json:"memory_mb"`
	Tests       []TestInput `json:"tests"`
}

type SubmitInput struct {
	Language string `json:"language"`
	Source   string `json:"source"`
}

type RunInput struct {
	Language string `json:"language"`
	Source   string `json:"source"`
	Stdin    string `json:"stdin"`
}

type Result struct {
	Position int    `json:"position"`
	Verdict  string `json:"verdict"`
	TimeMS   int    `json:"time_ms"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

type Submission struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	ProblemID    *string    `json:"problem_id"`
	ProblemTitle *string    `json:"problem_title"`
	Language     string     `json:"language"`
	Source       string     `json:"source"` // empty in list views
	Stdin        string     `json:"stdin"`
	Status       string     `json:"status"`
	Verdict      *string    `json:"verdict"`
	Passed       int        `json:"passed"`
	Total        int        `json:"total"`
	MaxTimeMS    int        `json:"max_time_ms"`
	Error        *string    `json:"error"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Results      []Result   `json:"results"`
}

type Language struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Status struct {
	Enabled   bool       `json:"enabled"`
	Reason    string     `json:"reason"`
	Languages []Language `json:"languages"`
}

// NewSubmission is what a handler hands the store.
type NewSubmission struct {
	Kind      string
	ProblemID string
	Language  string
	Source    string
	Stdin     string
}

// Job is a claimed submission with everything the worker needs.
type Job struct {
	ID          string
	UserID      string
	Kind        string
	Language    string
	Source      string
	Stdin       string
	TimeLimitMS int
	MemoryMB    int
	Tests       []Test
}

// Final is a finished judgement.
type Final struct {
	Verdict   string
	Passed    int
	Total     int
	MaxTimeMS int
	Error     string
	Results   []Result
}

type Store interface {
	ListProblems(ctx context.Context, uid string) ([]Problem, error)
	GetProblem(ctx context.Context, uid, id string) (Problem, error)
	CreateProblem(ctx context.Context, uid string, in ProblemInput) (string, error)
	UpdateProblem(ctx context.Context, uid, id string, in ProblemInput) error
	DeleteProblem(ctx context.Context, uid, id string) error

	Enqueue(ctx context.Context, uid string, n NewSubmission, maxQueued, dailyLimit int) (string, error)
	ListSubmissions(ctx context.Context, uid, problemID string, limit int) ([]Submission, error)
	GetSubmission(ctx context.Context, uid, id string) (Submission, error)
	DeleteSubmission(ctx context.Context, uid, id string) error

	// Worker side. These are not scoped to a student: they act on whatever is queued.
	Claim(ctx context.Context) (*Job, error)
	Heartbeat(ctx context.Context, id string) error
	Release(ctx context.Context, id string) error
	Finish(ctx context.Context, job *Job, f Final) error
}

// ---- validation ----

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func unixLines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func (in *ProblemInput) Normalise() {
	in.Title = collapse(in.Title)
	in.Statement = strings.TrimSpace(unixLines(in.Statement))
	if in.Difficulty == 0 {
		in.Difficulty = 2
	}
	if in.TimeLimitMS == 0 {
		in.TimeLimitMS = 2000
	}
	if in.MemoryMB == 0 {
		in.MemoryMB = 128
	}
	for i := range in.Tests {
		in.Tests[i].Input = unixLines(in.Tests[i].Input)
		in.Tests[i].ExpectedOutput = unixLines(in.Tests[i].ExpectedOutput)
	}
}

func (in ProblemInput) Validate() map[string]string {
	f := map[string]string{}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 120 {
		f["title"] = "enter a title up to 120 characters"
	}
	if in.Statement == "" || utf8.RuneCountInString(in.Statement) > 8000 {
		f["statement"] = "describe the problem, up to 8000 characters"
	}
	if in.Difficulty < 1 || in.Difficulty > 3 {
		f["difficulty"] = "must be 1 (easy), 2 (medium) or 3 (hard)"
	}
	if in.TimeLimitMS < 500 || in.TimeLimitMS > 10000 {
		f["time_limit_ms"] = "must be between 500 and 10000"
	}
	if in.MemoryMB < 32 || in.MemoryMB > 256 {
		f["memory_mb"] = "must be between 32 and 256"
	}
	if len(in.Tests) < 1 || len(in.Tests) > MaxTests {
		f["tests"] = "add between 1 and 30 test cases"
		return f
	}
	for _, t := range in.Tests {
		switch {
		case utf8.RuneCountInString(t.Input) > MaxStdinChars:
			f["tests"] = "a test input is longer than 20000 characters"
		case strings.TrimSpace(t.ExpectedOutput) == "":
			f["tests"] = "every test needs an expected output"
		case utf8.RuneCountInString(t.ExpectedOutput) > MaxStdinChars:
			f["tests"] = "an expected output is longer than 20000 characters"
		case strings.ContainsRune(t.Input, 0) || strings.ContainsRune(t.ExpectedOutput, 0):
			f["tests"] = "test text cannot contain NUL characters"
		}
	}
	return f
}

func validateCode(lang, source string, f map[string]string) {
	if _, ok := languages[lang]; !ok {
		f["language"] = "choose Python or JavaScript"
	}
	switch {
	case strings.TrimSpace(source) == "":
		f["source"] = "write some code first"
	case len(source) > MaxSourceBytes:
		f["source"] = "code is too long (16 KB maximum)"
	case strings.ContainsRune(source, 0):
		f["source"] = "code cannot contain NUL characters"
	}
}

func (in SubmitInput) Validate() map[string]string {
	f := map[string]string{}
	validateCode(in.Language, in.Source, f)
	return f
}

func (in RunInput) Validate() map[string]string {
	f := map[string]string{}
	validateCode(in.Language, in.Source, f)
	if utf8.RuneCountInString(in.Stdin) > MaxStdinChars {
		f["stdin"] = "input is too long (20000 characters maximum)"
	}
	if strings.ContainsRune(in.Stdin, 0) {
		f["stdin"] = "input cannot contain NUL characters"
	}
	return f
}

// ---- judging helpers ----

// Equivalent reports whether a program's output matches the expected output. Line endings are normalised and
// trailing spaces on each line and trailing blank lines are ignored; everything else must match exactly.
func Equivalent(expected, got string) bool { return canon(expected) == canon(got) }

func canon(s string) string {
	lines := strings.Split(unixLines(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// clip shortens text for storage and display, on a rune boundary.
func clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s + "\n… (truncated)"
}
