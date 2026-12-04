//go:build !unix

package docker

import "os/exec"

// detachFromTerminal does nothing: ssh endpoints are not supported here.
func detachFromTerminal(*exec.Cmd) {}
