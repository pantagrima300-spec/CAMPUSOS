package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "extract" && os.Args[1] != "count") {
		fmt.Fprintln(os.Stderr, "usage: pdfworker extract|count < file.pdf")
		os.Exit(2)
	}
	debug.SetMemoryLimit(768 << 20)
	applyLimits()
	if err := assistant.RunPDFWorker(os.Args[1], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pdfworker:", err)
		os.Exit(1)
	}
}
