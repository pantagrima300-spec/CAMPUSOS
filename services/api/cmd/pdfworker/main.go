// Command pdfworker parses one untrusted PDF for the API in a separate process: PDF on stdin, one JSON reply on
// stdout, operation ("extract" or "count") as the only argument. It is started per request with an empty
// environment and is killed by the API after a timeout. Do not run it by hand on files you do not trust, on a
// machine you care about, without the same limits.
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
	debug.SetMemoryLimit(768 << 20) // soft: makes the collector work harder before the hard limit below bites
	applyLimits()
	if err := assistant.RunPDFWorker(os.Args[1], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pdfworker:", err)
		os.Exit(1)
	}
}
