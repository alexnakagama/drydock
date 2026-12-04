//go:build linux

package docker

import (
	"os/exec"
	"syscall"
)

// detachFromTerminal starts the ssh child in its own session, so it has no
// controlling terminal and a /dev/tty open fails instead of drawing on the
// screen. Pdeathsig is a backstop: if drydock dies without closing its
// connections, the kernel kills the clients. Pdeathsig fires when the
// thread that started the child exits, which is why sshConn starts and
// waits for the process on one locked thread.
func detachFromTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Pdeathsig: syscall.SIGKILL}
}
