package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

var langs = Languages(nil)

func job(lang, src string) Job {
	return Job{Language: lang, Source: src, TimeoutMS: 1000, MemoryMB: 64}
}

func TestDockerArgsKeepEveryIsolationFlag(t *testing.T) {
	all := dockerArgs("n", langs["python"], job("python", "print(1)"))
	flags := strings.Join(all[:len(all)-3], " ") // everything before the image, "sh", "-c" and the script
	args := flags
	for _, want := range []string{
		"--network none", "--memory 64m", "--memory-swap 64m", "--pids-limit 64", "--cap-drop ALL", "--security-opt no-new-privileges",
		"--read-only", "--tmpfs /tmp:rw,nosuid,nodev,noexec,size=16m", "--user 65534:65534", "--cpus 1", "nofile=64:64", "-e CODE",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %s", want, args)
		}
	}
	for _, bad := range []string{"--privileged", "-v ", "--volume", "--mount", "--network host", "docker.sock", "--pid host", "--net host"} {
		if strings.Contains(args, bad) {
			t.Errorf("unexpected %q in %s", bad, args)
		}
	}
	if strings.Contains(strings.Join(all, " "), "print(1)") {
		t.Error("source code must travel in the environment, not the command line")
	}
}

func TestValidate(t *testing.T) {
	ok := job("python", "print(1)")
	if err := ok.Validate(langs); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Job){
		"unknown language": func(j *Job) { j.Language = "bash" },
		"empty source":     func(j *Job) { j.Source = "  " },
		"big source":       func(j *Job) { j.Source = strings.Repeat("x", MaxSourceBytes+1) },
		"nul":              func(j *Job) { j.Source = "a\x00b" },
		"big stdin":        func(j *Job) { j.Stdin = strings.Repeat("x", MaxStdinBytes+1) },
		"time low":         func(j *Job) { j.TimeoutMS = 1 },
		"time high":        func(j *Job) { j.TimeoutMS = MaxTimeMS + 1 },
		"mem low":          func(j *Job) { j.MemoryMB = 1 },
		"mem high":         func(j *Job) { j.MemoryMB = MaxMemMB + 1 },
	}
	for name, mut := range cases {
		j := ok
		mut(&j)
		if j.Validate(langs) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSplitMarkerTakesTheLastOne(t *testing.T) {
	forged := "hi\n" + marker + "1\nreal error\n\n" + marker + "1234\n"
	text, ms, ok := splitMarker(forged)
	if !ok || ms != 1234 || !strings.Contains(text, "real error") {
		t.Fatalf("%q %d %v", text, ms, ok)
	}
	if _, _, ok := splitMarker("no marker"); ok {
		t.Fatal("marker invented")
	}
	if _, _, ok := splitMarker(marker + "abc"); ok {
		t.Fatal("garbage marker accepted")
	}
}

func TestCapWriterStopsAtTheLimitAndSignalsOnce(t *testing.T) {
	n := make(chan struct{}, 4)
	w := &capWriter{max: 10, over: func() { n <- struct{}{} }}
	for i := 0; i < 5; i++ {
		if _, err := w.Write([]byte("0123456789")); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.String()) != 10 {
		t.Fatalf("kept %d bytes", len(w.String()))
	}
	<-n
	if len(n) != 0 {
		t.Fatal("over() called more than once")
	}
}

func TestServerRequiresTheToken(t *testing.T) {
	s := &server{token: strings.Repeat("t", 32), sb: &Sandbox{Langs: langs}, slots: make(chan struct{}, 1)}
	h := s.authed(s.languages)
	for _, auth := range []string{"", "Bearer wrong", "Bearer " + strings.Repeat("t", 31), strings.Repeat("t", 32)} {
		r := httptest.NewRequest("GET", "/v1/languages", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h(w, r)
		want := http.StatusUnauthorized
		if auth == strings.Repeat("t", 32) { // the helper trims the Bearer prefix, a bare token also matches
			want = http.StatusOK
		}
		if w.Code != want {
			t.Errorf("auth %q: %d, want %d", auth, w.Code, want)
		}
	}
	r := httptest.NewRequest("GET", "/v1/languages", nil)
	r.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "python") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestScriptPreservesTheExitCodeAndTimes(t *testing.T) {
	s := script(langs["python"], job("python", "x"))
	for _, want := range []string{"timeout -s KILL 1 python3 -I -B /tmp/main.py", "exit $rc", marker, `printf %s "$CODE" > /tmp/main.py`} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %q:\n%s", want, s)
		}
	}
}

// ---- real sandbox tests: need Docker and the language images (RUNNER_TEST_DOCKER=1) ----

func realSandbox(t *testing.T) *Sandbox {
	t.Helper()
	if os.Getenv("RUNNER_TEST_DOCKER") != "1" {
		t.Skip("RUNNER_TEST_DOCKER=1 not set; skipping tests that run real containers")
	}
	bin := os.Getenv("RUNNER_DOCKER_BIN")
	if bin == "" {
		bin = "docker"
	}
	if _, err := exec.LookPath(bin); err != nil {
		t.Skip("docker not found")
	}
	return &Sandbox{Docker: bin, Langs: langs}
}

func TestRealSandbox(t *testing.T) {
	sb := realSandbox(t)
	run := func(lang, src, stdin string, ms, mb int) Result {
		t.Helper()
		return sb.Run(context.Background(), Job{Language: lang, Source: src, Stdin: stdin, TimeoutMS: ms, MemoryMB: mb})
	}
	expect := func(name string, r Result, status string) {
		t.Helper()
		if r.Status != status {
			t.Errorf("%s: status %q (exit %d, %dms, stderr %q), want %q", name, r.Status, r.ExitCode, r.TimeMS, r.Stderr, status)
		}
	}

	r := run("python", "n=int(input())\nprint(n*2)\n", "21\n", 2000, 64)
	expect("python echo", r, StatusOK)
	if strings.TrimSpace(r.Stdout) != "42" {
		t.Errorf("stdout %q", r.Stdout)
	}
	r = run("javascript", "const l=require('fs').readFileSync(0,'utf8').trim();console.log(Number(l)+1)", "41", 2000, 64)
	expect("node echo", r, StatusOK)
	if strings.TrimSpace(r.Stdout) != "42" {
		t.Errorf("node stdout %q", r.Stdout)
	}

	r = run("python", "import sys\nsys.stderr.write('boom')\nraise SystemExit(3)", "", 2000, 64)
	expect("runtime error", r, StatusRuntimeError)
	if r.ExitCode != 3 || !strings.Contains(r.Stderr, "boom") || strings.Contains(r.Stderr, marker) {
		t.Errorf("exit %d stderr %q", r.ExitCode, r.Stderr)
	}
	expect("syntax error", run("python", "def (:", "", 2000, 64), StatusRuntimeError)

	expect("infinite loop", run("python", "while True: pass", "", 1000, 64), StatusTimeLimit)
	expect("sleep", run("python", "import time\ntime.sleep(30)", "", 1000, 64), StatusTimeLimit)
	expect("memory bomb", run("python", "x=[]\nwhile True: x.append(bytearray(10_000_000))", "", 3000, 64), StatusMemoryLimit)
	expect("output flood", run("python", "while True: print('x'*1000)", "", 5000, 64), StatusOutputLimit)

	// fork bomb: the pids limit contains it; the job must end, not hang the host
	r = run("python", "import os\nwhile True:\n    try: os.fork()\n    except OSError: pass", "", 2000, 64)
	if r.Status == StatusOK || r.Status == StatusInternalError {
		t.Errorf("fork bomb: %q", r.Status)
	}

	// no network
	r = run("python", "import socket\ntry:\n    socket.create_connection(('1.1.1.1',53),timeout=2)\n    print('CONNECTED')\nexcept Exception as e:\n    print('blocked')", "", 5000, 64)
	if strings.Contains(r.Stdout, "CONNECTED") || !strings.Contains(r.Stdout, "blocked") {
		t.Errorf("network reachable: %q %q", r.Stdout, r.Stderr)
	}

	// read-only root and no host files
	r = run("python", `import os
for p in ('/etc/campusos_x','/usr/campusos_x','/campusos_x'):
    try:
        open(p,'w').write('x'); print('WROTE',p)
    except Exception: pass
print('host' if os.path.exists('/mnt/c') or os.path.exists('/var/run/docker.sock') else 'clean')
print('uid',os.getuid())`, "", 3000, 64)
	if strings.Contains(r.Stdout, "WROTE") || !strings.Contains(r.Stdout, "clean") || !strings.Contains(r.Stdout, "uid 65534") {
		t.Errorf("filesystem/user: %q %q", r.Stdout, r.Stderr)
	}
	// exec from scratch is refused (noexec)
	r = run("python", "import subprocess\nopen('/tmp/x','w').write('#!/bin/sh\\necho RAN')\nimport os\nos.chmod('/tmp/x',0o755)\ntry:\n    print(subprocess.run(['/tmp/x'],capture_output=True,text=True).stdout)\nexcept Exception as e:\n    print('refused')", "", 3000, 64)
	if strings.Contains(r.Stdout, "RAN") {
		t.Errorf("scratch is executable: %q", r.Stdout)
	}

	// no containers left behind
	out, _ := exec.Command(sb.Docker, "ps", "-aq", "--filter", "label=campusos-runner=1").Output()
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("leftover containers: %s", out)
	}
}
