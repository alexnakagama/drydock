//go:build unix && !linux

package docker

import (
	"os/exec"
	"syscall"
)

// detachFromTerminal starts the ssh child in its own session, so it has no
// controlling terminal. There is no parent-death signal on this platform;
// the connection registry closes the clients when the service closes.
func detachFromTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
