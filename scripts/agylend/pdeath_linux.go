//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

const prSetPdeathsig = 1

// armParentDeathSignal asks the Linux kernel to send SIGTERM to this process if its parent dies,
// then rechecks getppid to close the fork/exec race where the parent already exited.
func armParentDeathSignal(expectedParent int) error {
	_, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetPdeathsig, uintptr(syscall.SIGTERM), 0)
	if errno != 0 {
		return fmt.Errorf("prctl(PR_SET_PDEATHSIG, SIGTERM): %w", errno)
	}
	ppid := os.Getppid()
	if expectedParent > 0 {
		if ppid != expectedParent {
			return fmt.Errorf("parent %d exited before agylend armed death signal (ppid=%d)", expectedParent, ppid)
		}
		return nil
	}
	if ppid == 1 {
		return errors.New("parent exited before agylend armed death signal (reparented to pid 1)")
	}
	return nil
}
