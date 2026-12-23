package coding

import (
	"context"
	"os"
	"testing"
)

// Runs the real judge against a running code-runner (and therefore real Docker containers).
// Set RUNNER_URL and RUNNER_TOKEN to enable it; see docs/testing.md.
func TestJudgeAgainstRealRunner(t *testing.T) {
	url, token := os.Getenv("RUNNER_URL"), os.Getenv("RUNNER_TOKEN")
	if url == "" || token == "" {
		t.Skip("RUNNER_URL and RUNNER_TOKEN not set; skipping the real sandbox test")
	}
	rn := NewHTTPRunner(url, token)
	ctx := context.Background()
	langs, err := rn.Languages(ctx)
	if err != nil || len(langs) < 2 {
		t.Fatalf("languages: %v %v", langs, err)
	}
	if _, err := NewHTTPRunner(url, "wrong-token-wrong-token-wrong-token-0000").Languages(ctx); err == nil {
		t.Fatal("the runner accepted a wrong token")
	}
	tests := []Test{{Input: "3\n1 2 3\n", ExpectedOutput: "6"}, {Input: "2\n10 -4\n", ExpectedOutput: "6\n"}}
	judge := func(lang, src string, limit int) Final {
		t.Helper()
		f, err := Judge(ctx, rn, &Job{Kind: "submit", Language: lang, Source: src, Tests: tests, TimeLimitMS: limit, MemoryMB: 64}, func() {})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	py := "n=int(input())\nprint(sum(map(int,input().split())))\n"
	if f := judge("python", py, 2000); f.Verdict != VAccepted || f.Passed != 2 {
		t.Fatalf("python accepted: %+v", f)
	}
	js := "const l=require('fs').readFileSync(0,'utf8').split('\\n');console.log(l[1].split(' ').map(Number).reduce((a,b)=>a+b,0))"
	if f := judge("javascript", js, 2000); f.Verdict != VAccepted || f.Passed != 2 {
		t.Fatalf("js accepted: %+v", f)
	}
	if f := judge("python", "print(7)", 2000); f.Verdict != VWrongAnswer || f.Results[1].Verdict != VSkipped {
		t.Fatalf("wrong answer: %+v", f)
	}
	if f := judge("python", "while True: pass", 1000); f.Verdict != VTimeLimit {
		t.Fatalf("infinite loop: %+v", f)
	}
	if f := judge("python", "raise ValueError('x')", 2000); f.Verdict != VRuntimeError || f.Results[0].Stderr == "" {
		t.Fatalf("crash: %+v", f)
	}
	if f := judge("python", "x=[]\nwhile True: x.append(bytearray(10_000_000))", 3000); f.Verdict != VMemoryLimit {
		t.Fatalf("memory: %+v", f)
	}
}
