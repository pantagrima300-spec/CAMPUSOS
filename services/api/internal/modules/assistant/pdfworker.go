package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

// ---- PDF parsing in an isolated process ----
//
// The PDF library is third-party code that parses untrusted uploads in memory with no limits. A hostile file can
// panic (recovered), loop, or inflate to gigabytes. Inside the API process none of that can be stopped, so the
// parse runs in a separate `pdfworker` process that the API starts per request and kills on timeout:
//
//   - input: the PDF on stdin; the operation ("extract" or "count") as the only argument;
//   - output: one JSON object on stdout (pages or a count, or an error kind), capped in size;
//   - the child gets an empty environment (no secrets, no database URL), no stdin beyond the file, no network use;
//   - the worker sets its own CPU and memory rlimits where the OS supports it (Linux), and is killed after
//     pdfParseTimeout wherever it runs;
//   - at most pdfParallel workers run at once.
//
// What this is not: it is not a sandbox. The worker runs as the same OS user, with the same filesystem and
// network access as the API. It contains CPU, memory and crashes, not a compromise of the parser. A container
// with no network and a read-only filesystem (or seccomp) would be needed for that; see docs/document-intelligence.md.
//
// When no worker path is configured the parse runs in the API process behind the same limits as far as they can
// be applied (inflate budget, concurrency cap, timeout), which cannot stop a runaway parse.

const (
	pdfInflateBudget = 64 << 20
	pdfParallel      = 2
	workerMaxOutput  = 8 << 20
)

var (
	pdfParseTimeout = 30 * time.Second // a variable so tests can shorten it

	ErrPDFTooComplex = errors.New("this PDF expands to too much data to read safely; export it again with lower image quality or split it")
	ErrPDFBusy       = errors.New("the server is busy reading other documents; try again in a minute")
	ErrPDFSlow       = errors.New("reading this PDF took too long; try a simpler or smaller file")
	errPDFUnreadable = errors.New("could not read this PDF (it may be corrupt or encrypted)")

	pdfSlots      = make(chan struct{}, pdfParallel)
	pdfWorkerPath string
)

// SetPDFWorker sets the path of the pdfworker executable. Empty means "parse inside this process".
func SetPDFWorker(path string) { pdfWorkerPath = path }

// PDFWorkerConfigured reports whether parsing is isolated.
func PDFWorkerConfigured() bool { return pdfWorkerPath != "" }

type workerPage struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

// workerReply is the whole protocol between the API and the worker.
type workerReply struct {
	Pages []workerPage `json:"pages,omitempty"`
	Count int          `json:"count,omitempty"`
	Kind  string       `json:"kind,omitempty"` // "", "too_complex", "too_big" or "error"
	Msg   string       `json:"msg,omitempty"`
}

func (r workerReply) err() error {
	switch r.Kind {
	case "":
		return nil
	case "too_complex":
		return ErrPDFTooComplex
	case "too_big":
		return ErrTextTooBig
	default:
		if r.Msg == "" {
			return errPDFUnreadable
		}
		return errors.New(r.Msg)
	}
}

// computePDF does the actual parsing. It is what the worker process runs, and what runs in-process when no worker
// is configured, so both paths behave the same.
func computePDF(op string, data []byte) workerReply {
	if err := checkInflateBudget(data, pdfInflateBudget); err != nil {
		return workerReply{Kind: "too_complex"}
	}
	switch op {
	case "count":
		n, err := pdfPageCount(data)
		if err != nil {
			return workerReply{Kind: "error", Msg: err.Error()}
		}
		return workerReply{Count: n}
	case "extract":
		pages, err := extractPDFUnguarded(data)
		if err != nil {
			return workerReply{Kind: "error", Msg: err.Error()}
		}
		out := workerReply{Pages: make([]workerPage, len(pages))}
		total := 0
		for i, p := range pages {
			t := normalise(p.Text)
			total += len(t)
			if total > MaxTextBytes {
				return workerReply{Kind: "too_big"}
			}
			out.Pages[i] = workerPage{N: p.Number, Text: t}
		}
		return out
	}
	return workerReply{Kind: "error", Msg: "unknown operation"}
}

// RunPDFWorker is the entry point of the pdfworker program.
func RunPDFWorker(op string, in io.Reader, out io.Writer) error {
	data, err := io.ReadAll(io.LimitReader(in, MaxUploadBytes+1))
	if err != nil {
		return err
	}
	if len(data) > MaxUploadBytes {
		return json.NewEncoder(out).Encode(workerReply{Kind: "error", Msg: "file too large"})
	}
	return json.NewEncoder(out).Encode(computePDF(op, data))
}

func runPDF(op string, data []byte) (workerReply, error) {
	select {
	case pdfSlots <- struct{}{}:
	case <-time.After(5 * time.Second):
		return workerReply{}, ErrPDFBusy
	}
	if pdfWorkerPath == "" {
		return runInProcess(op, data)
	}
	defer func() { <-pdfSlots }()
	return runWorker(pdfWorkerPath, op, data)
}

// runInProcess keeps the slot until the parse really ends, even when the caller gave up waiting.
func runInProcess(op string, data []byte) (workerReply, error) {
	res := make(chan workerReply, 1)
	go func() {
		defer func() { <-pdfSlots }()
		defer func() {
			if recover() != nil {
				res <- workerReply{Kind: "error"}
			}
		}()
		res <- computePDF(op, data)
	}()
	select {
	case r := <-res:
		return r, nil
	case <-time.After(pdfParseTimeout):
		return workerReply{}, ErrPDFSlow
	}
}

type capWriter struct {
	buf bytes.Buffer
	max int
}

func (w *capWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		return 0, errors.New("worker output too large")
	}
	return w.buf.Write(p)
}

func runWorker(path, op string, data []byte) (workerReply, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pdfParseTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, op)
	cmd.Env = minimalEnv()
	cmd.Stdin = bytes.NewReader(data)
	out := &capWriter{max: workerMaxOutput}
	cmd.Stdout = out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return workerReply{}, ErrPDFSlow // the process was killed
		}
		return workerReply{}, errPDFUnreadable // crashed, ran out of CPU or memory, or produced bad output
	}
	var r workerReply
	if err := json.Unmarshal(out.buf.Bytes(), &r); err != nil {
		return workerReply{}, errPDFUnreadable
	}
	return r, nil
}

// minimalEnv gives the child nothing from the API's environment (JWT secret, database URL, API keys). Windows
// needs SystemRoot to start a process at all.
func minimalEnv() []string {
	if v := os.Getenv("SystemRoot"); v != "" {
		return []string{"SystemRoot=" + v}
	}
	return []string{}
}
