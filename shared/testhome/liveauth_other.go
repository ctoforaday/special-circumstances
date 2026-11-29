//go:build !linux

package testhome

import (
	"os/exec"
	"time"
)

func configureHostAgyCmd(cmd *exec.Cmd, killGrace time.Duration) {
	cmd.WaitDelay = killGrace
}
