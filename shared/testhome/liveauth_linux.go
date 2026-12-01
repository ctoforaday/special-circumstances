//go:build linux

package testhome

import (
	"os/exec"
	"syscall"
	"time"
)

// configureHostAgyCmd keeps the host `agy` turn in the tool's process group (no Setpgid), arms
// Pdeathsig = SIGKILL so an uncatchable kill of the tool kills the turn, and cancels via SIGTERM
// followed by SIGKILL after killGrace while cmd.Run waits for the child to be reaped.
func configureHostAgyCmd(cmd *exec.Cmd, killGrace time.Duration) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Pdeathsig: syscall.SIGKILL,
	}
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = killGrace
}
