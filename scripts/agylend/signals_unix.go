//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// cancelSignals always handles SIGTERM (including Linux PR_SET_PDEATHSIG) and adds SIGINT/SIGHUP
// only when not inherited as ignored, so a nohup'd run keeps ignoring SIGHUP.
func cancelSignals() []os.Signal {
	sigs := []os.Signal{syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGINT) {
		sigs = append(sigs, syscall.SIGINT)
	}
	if !signal.Ignored(syscall.SIGHUP) {
		sigs = append(sigs, syscall.SIGHUP)
	}
	return sigs
}
