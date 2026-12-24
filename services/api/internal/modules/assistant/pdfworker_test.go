package assistant

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func goBuild(t *testing.T, dir, pkg string) string {
	t.Helper()
	out := filepath.Join(dir, "w")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, pkg)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", pkg, err, b)
	}
	return out
}

func useWorker(t *testing.T, path string) {
	t.Helper()
	old := pdfWorkerPath
	SetPDFWorker(path)
	t.Cleanup(func() { SetPDFWorker(old) })
}

func TestIsolatedPDFWorker(t *testing.T) {
	useWorker(t, goBuild(t, t.TempDir(), "../../../cmd/pdfworker"))

	// A normal file gives the same answer as in-process parsing.
	data := tinyPDF("Photosynthesis converts light to chemical energy")
	pages, err := Extract(Kind{"application/pdf"}, data)
	if err != nil || len(pages) != 1 || !strings.Contains(pages[0].Text, "Photosynthesis") || pages[0].Number != 1 {
		t.Fatalf("isolated extract: %v %+v", err, pages)
	}
	if n, err := PDFPageCount(data); err != nil || n != 1 {
		t.Fatalf("isolated count: %d %v", n, err)
	}
	// Garbage and a text-less PDF behave as before.
	if _, err := Extract(Kind{"application/pdf"}, []byte("%PDF-1.4 not really a pdf")); err == nil {
		t.Fatal("garbage accepted")
	}
	if pages, err := Extract(Kind{"application/pdf"}, tinyPDF("")); !errors.Is(err, ErrNoText) || len(pages) != 1 {
		t.Fatalf("blank PDF: %v %v", err, pages)
	}
	// The bomb is refused inside the worker.
	if _, err := Extract(Kind{"application/pdf"}, bombPDF(80<<20)); !errors.Is(err, ErrPDFTooComplex) {
		t.Fatalf("bomb: %v", err)
	}
	if len(pdfSlots) != 0 {
		t.Fatal("a worker slot leaked")
	}
}

// A tiny stand-in worker lets us test what the API does when the worker misbehaves.
func fakeWorker(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module fake\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "fake")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, ".")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake: %v\n%s", err, b)
	}
	return out
}

func TestWorkerIsKilledOnTimeout(t *testing.T) {
	useWorker(t, fakeWorker(t, `import "time"; func main() { time.Sleep(time.Hour) }`))
	old := pdfParseTimeout
	pdfParseTimeout = 1 * time.Second
	defer func() { pdfParseTimeout = old }()
	start := time.Now()
	_, err := Extract(Kind{"application/pdf"}, tinyPDF("x"))
	if !errors.Is(err, ErrPDFSlow) {
		t.Fatalf("want ErrPDFSlow, got %v", err)
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Fatalf("not killed promptly: %s", d)
	}
	if len(pdfSlots) != 0 {
		t.Fatal("slot not released after kill")
	}
}

func TestWorkerCrashAndGarbageOutputAreErrorsNotPanics(t *testing.T) {
	useWorker(t, fakeWorker(t, `import "os"; func main() { os.Exit(3) }`))
	if _, err := Extract(Kind{"application/pdf"}, tinyPDF("x")); err == nil {
		t.Fatal("crashed worker must be an error")
	}
	useWorker(t, fakeWorker(t, `import "fmt"; func main() { fmt.Print("not json") }`))
	if _, err := Extract(Kind{"application/pdf"}, tinyPDF("x")); err == nil {
		t.Fatal("garbage output must be an error")
	}
	useWorker(t, fakeWorker(t, `import ("os"; "strings"); func main() { os.Stdout.WriteString(strings.Repeat("a", 9<<20)) }`))
	if _, err := Extract(Kind{"application/pdf"}, tinyPDF("x")); err == nil {
		t.Fatal("oversized output must be an error")
	}
}

func TestWorkerGetsNoSecretsFromTheEnvironment(t *testing.T) {
	t.Setenv("JWT_SECRET", "super-secret-value-12345")
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db")
	useWorker(t, fakeWorker(t, `import ("encoding/json"; "os"; "strings")
func main() {
	json.NewEncoder(os.Stdout).Encode(map[string]string{"kind": "error", "msg": "ENV:" + strings.Join(os.Environ(), "|")})
}`))
	_, err := Extract(Kind{"application/pdf"}, tinyPDF("x"))
	if err == nil || !strings.HasPrefix(err.Error(), "ENV:") {
		t.Fatalf("fake worker did not report: %v", err)
	}
	if strings.Contains(err.Error(), "super-secret") || strings.Contains(err.Error(), "postgres://") || strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("worker received API secrets: %s", err)
	}
}
