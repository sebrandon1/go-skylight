//go:build windows

package cmd

import "os/exec"

// isolateHook is a no-op on Windows; exec.CommandContext kills the shell.
func isolateHook(*exec.Cmd) {}
