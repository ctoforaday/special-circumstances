//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// cancelSignals always handles SIGTERM (including Linux PR_SET_PDEATHSIG) and SIGINT (bash 5.3
// process substitution sets SIGINT to SIG_IGN for the child in non-interactive shells, and
// signal.Notify overrides an inherited SIG_IGN), and adds SIGHUP only when not inherited as
// ignored so a nohup'd run keeps ignoring SIGHUP.
func cancelSignals() []os.Signal {
	sigs := []os.Signal{syscall.SIGTERM, syscall.SIGINT}
	if !signal.Ignored(syscall.SIGHUP) {
		sigs = append(sigs, syscall.SIGHUP)
	}
	return sigs
}
