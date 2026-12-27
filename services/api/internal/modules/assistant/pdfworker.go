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

const (
	pdfInflateBudget = 64 << 20
	pdfParallel      = 2
	workerMaxOutput  = 8 << 20
)

var (
	pdfParseTimeout = 30 * time.Second

	ErrPDFTooComplex = errors.New("this PDF expands to too much data to read safely; export it again with lower image quality or split it")
	ErrPDFBusy       = errors.New("the server is busy reading other documents; try again in a minute")
	ErrPDFSlow       = errors.New("reading this PDF took too long; try a simpler or smaller file")
	errPDFUnreadable = errors.New("could not read this PDF (it may be corrupt or encrypted)")

	pdfSlots      = make(chan struct{}, pdfParallel)
	pdfWorkerPath string
)

func SetPDFWorker(path string) { pdfWorkerPath = path }

func PDFWorkerConfigured() bool { return pdfWorkerPath != "" }

type workerPage struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

type workerReply struct {
	Pages []workerPage `json:"pages,omitempty"`
	Count int          `json:"count,omitempty"`
	Kind  string       `json:"kind,omitempty"`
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
			return workerReply{}, ErrPDFSlow
		}
		return workerReply{}, errPDFUnreadable
	}
	var r workerReply
	if err := json.Unmarshal(out.buf.Bytes(), &r); err != nil {
		return workerReply{}, errPDFUnreadable
	}
	return r, nil
}

func minimalEnv() []string {
	if v := os.Getenv("SystemRoot"); v != "" {
		return []string{"SystemRoot=" + v}
	}
	return []string{}
}
