//go:build !linux

package main

// applyLimits does nothing off Linux: only the API's timeout (kill after 30 s) applies, with no memory cap.
func applyLimits() {}
