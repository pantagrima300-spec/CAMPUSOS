//go:build linux

package main

import "syscall"

// applyLimits sets hard CPU and data-segment limits on this process. Exceeding the CPU limit kills it with
// SIGXCPU; exceeding the data limit makes allocation fail, which crashes the Go runtime. Either way the API sees
// a failed worker, never a stalled server. Errors setting a limit are ignored on purpose: the API still kills the
// worker on timeout.
func applyLimits() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: 20, Max: 25})
	_ = syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: 1536 << 20, Max: 1536 << 20})
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 0, Max: 0})
}
