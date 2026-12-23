package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Language describes how to run one language inside a throwaway container.
type Language struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Image    string `json:"-"`
	File     string `json:"-"` // file name written under /tmp
	Command  string `json:"-"` // run command; {file} is replaced, {mem} is the memory limit in MB
	MemExtra string `json:"-"`
}

// Languages is the fixed allow-list. Anything else is rejected before docker is involved.
func Languages(images map[string]string) map[string]Language {
	img := func(id, def string) string {
		if v := images[id]; v != "" {
			return v
		}
		return def
	}
	return map[string]Language{
		"python":     {ID: "python", Label: "Python 3", Image: img("python", "python:3.12-alpine"), File: "main.py", Command: "python3 -I -B /tmp/{file}"},
		"javascript": {ID: "javascript", Label: "JavaScript (Node.js)", Image: img("javascript", "node:22-alpine"), File: "main.js", Command: "node --max-old-space-size={heap} /tmp/{file}"},
	}
}

// Limits are the per-job caps. The server clamps requests into these bounds.
const (
	MaxSourceBytes = 16 * 1024
	MaxStdinBytes  = 64 * 1024
	MaxStdoutBytes = 64 * 1024
	MaxStderrBytes = 16 * 1024
	MinTimeMS      = 100
	MaxTimeMS      = 10000
	MinMemMB       = 32
	MaxMemMB       = 256
	startupGrace   = 4 * time.Second // container create + start on a cold machine
)

type Job struct {
	Language  string `json:"language"`
	Source    string `json:"source"`
	Stdin     string `json:"stdin"`
	TimeoutMS int    `json:"time_limit_ms"`
	MemoryMB  int    `json:"memory_mb"`
}

// Result statuses. "ok" means the program exited 0 within its limits; grading is the caller's job.
const (
	StatusOK            = "ok"
	StatusRuntimeError  = "runtime_error"
	StatusTimeLimit     = "time_limit"
	StatusMemoryLimit   = "memory_limit"
	StatusOutputLimit   = "output_limit"
	StatusInternalError = "internal_error"
)

type Result struct {
	Status   string `json:"status"`
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	TimeMS   int    `json:"time_ms"`
}

// Validate rejects a job before any process is started.
func (j Job) Validate(langs map[string]Language) error {
	if _, ok := langs[j.Language]; !ok {
		return errors.New("unsupported language")
	}
	switch {
	case strings.TrimSpace(j.Source) == "":
		return errors.New("source is empty")
	case len(j.Source) > MaxSourceBytes:
		return errors.New("source is too large")
	case strings.ContainsRune(j.Source, 0):
		return errors.New("source contains a NUL byte")
	case len(j.Stdin) > MaxStdinBytes:
		return errors.New("input is too large")
	case j.TimeoutMS < MinTimeMS || j.TimeoutMS > MaxTimeMS:
		return fmt.Errorf("time_limit_ms must be between %d and %d", MinTimeMS, MaxTimeMS)
	case j.MemoryMB < MinMemMB || j.MemoryMB > MaxMemMB:
		return fmt.Errorf("memory_mb must be between %d and %d", MinMemMB, MaxMemMB)
	}
	return nil
}

const marker = "@@CAMPUSOS_MS@@="

// script is what runs inside the container. It writes the source to a scratch file, runs it under a hard
// timeout and appends the measured run time as the last line of stderr. The program cannot forge it: the
// last occurrence wins and the program has exited before the wrapper prints its own.
func script(l Language, j Job) string {
	secs := (j.TimeoutMS + 999) / 1000
	cmd := strings.NewReplacer("{file}", l.File, "{heap}", strconv.Itoa(j.MemoryMB*3/4)).Replace(l.Command)
	return strings.NewReplacer("{file}", l.File, "{secs}", strconv.Itoa(secs), "{cmd}", cmd, "{marker}", marker).Replace(`printf %s "$CODE" > /tmp/{file}
s=$(cut -d" " -f1 /proc/uptime)
timeout -s KILL {secs} {cmd}
rc=$?
e=$(cut -d" " -f1 /proc/uptime)
echo >&2
echo "{marker}$(awk -v a=$e -v b=$s 'BEGIN{printf "%d", (a-b)*1000}')" >&2
exit $rc`)
}

// dockerArgs builds the isolation flags. They are the security boundary, so they are tested directly.
func dockerArgs(name string, l Language, j Job) []string {
	mem := strconv.Itoa(j.MemoryMB) + "m"
	return []string{
		"run", "-i", "--name", name, "--label", "campusos-runner=1",
		"--network", "none",
		"--memory", mem, "--memory-swap", mem,
		"--cpus", "1", "--pids-limit", "64",
		"--ulimit", "nofile=64:64", "--ulimit", "fsize=16777216:16777216", "--ulimit", "core=0",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,noexec,size=16m",
		"--user", "65534:65534",
		"--stop-timeout", "0",
		"-e", "CODE",
		l.Image, "sh", "-c", script(l, j),
	}
}

// capWriter keeps at most max bytes and calls over() once when more arrives.
type capWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	max  int
	over func()
	hit  bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if room := w.max - w.buf.Len(); room > 0 {
		if len(p) <= room {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:room])
		}
	}
	if w.buf.Len() >= w.max && !w.hit && len(p) > 0 {
		w.hit = true
		go w.over()
	}
	return len(p), nil
}

func (w *capWriter) String() string { w.mu.Lock(); defer w.mu.Unlock(); return w.buf.String() }

// Sandbox runs jobs through the docker CLI.
type Sandbox struct {
	Docker string
	Langs  map[string]Language
}

func randName() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "campusos-run-" + hex.EncodeToString(b)
}

func (s *Sandbox) docker(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, s.Docker, args...).Output()
}

// Run executes one job and always removes its container.
func (s *Sandbox) Run(ctx context.Context, j Job) Result {
	l := s.Langs[j.Language]
	name := randName()
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = s.docker(c, "rm", "-f", name)
	}()

	hard := time.Duration(j.TimeoutMS)*time.Millisecond + startupGrace + time.Second
	runCtx, cancel := context.WithTimeout(ctx, hard)
	defer cancel()

	var killedFor string
	var once sync.Once
	kill := func(why string) {
		once.Do(func() {
			killedFor = why
			c, cn := context.WithTimeout(context.Background(), 10*time.Second)
			defer cn()
			_, _ = s.docker(c, "kill", name)
		})
	}
	stdout := &capWriter{max: MaxStdoutBytes, over: func() { kill(StatusOutputLimit) }}
	stderr := &capWriter{max: MaxStderrBytes + 64, over: func() { kill(StatusOutputLimit) }}

	cmd := exec.CommandContext(runCtx, s.Docker, dockerArgs(name, l, j)...)
	cmd.Env = append(os.Environ(), "CODE="+j.Source)
	cmd.Stdin = strings.NewReader(j.Stdin)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()

	exit := 0
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		exit = ee.ExitCode()
	case runCtx.Err() != nil:
		exit = -1
	default:
		return Result{Status: StatusInternalError, ExitCode: -1, Stderr: "could not start the sandbox: " + firstLine(err.Error())}
	}
	timedOutHard := runCtx.Err() == context.DeadlineExceeded

	errText, ms, haveMS := splitMarker(stderr.String())
	if len(errText) > MaxStderrBytes {
		errText = errText[:MaxStderrBytes]
	}
	res := Result{ExitCode: exit, Stdout: stdout.String(), Stderr: errText, TimeMS: ms}

	oom := false
	if exit == 137 || exit == -1 {
		c, cn := context.WithTimeout(context.Background(), 10*time.Second)
		out, ierr := s.docker(c, "inspect", "-f", "{{.State.OOMKilled}}", name)
		cn()
		oom = ierr == nil && strings.TrimSpace(string(out)) == "true"
	}
	switch {
	case killedFor == StatusOutputLimit:
		res.Status = StatusOutputLimit
	case oom:
		res.Status = StatusMemoryLimit
	case timedOutHard || (exit == 137 && (!haveMS || ms >= j.TimeoutMS)) || (haveMS && ms > j.TimeoutMS):
		res.Status = StatusTimeLimit
		if res.TimeMS < j.TimeoutMS {
			res.TimeMS = j.TimeoutMS
		}
	case exit == 0:
		res.Status = StatusOK
	case exit == 125 || exit == 126 || exit == 127 && !haveMS:
		// docker itself failed (e.g. the image is missing); this is our problem, not the student's.
		res.Status = StatusInternalError
		if res.Stderr == "" {
			res.Stderr = "the sandbox could not run this language (is its image installed?)"
		}
	default:
		res.Status = StatusRuntimeError
	}
	return res
}

func splitMarker(stderr string) (text string, ms int, ok bool) {
	i := strings.LastIndex(stderr, marker)
	if i < 0 {
		return stderr, 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(stderr[i+len(marker):]))
	if err != nil {
		return stderr, 0, false
	}
	return strings.TrimSuffix(stderr[:i], "\n"), n, true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// Cleanup removes containers left behind by a crashed runner.
func (s *Sandbox) Cleanup(ctx context.Context) error {
	out, err := s.docker(ctx, "ps", "-aq", "--filter", "label=campusos-runner=1")
	if err != nil {
		return err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return nil
	}
	_, err = s.docker(ctx, append([]string{"rm", "-f"}, ids...)...)
	return err
}
