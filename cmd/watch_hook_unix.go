//go:build !windows

package cmd

import (
	"os/exec"
	"syscall"
)

// isolateHook starts the hook in its own process group and, on timeout, kills
// the whole group. Killing only the shell would leave a child such as "sleep"
// running, still holding stderr open, after the timeout.
func isolateHook(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
}
