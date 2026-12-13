//go:build windows

package qoder

import (
	"os/exec"
	"syscall"
)

// processAttr keeps the default process attributes. Windows has no process
// group that a stop signal can address, so termination is a hard kill. The
// productive target is Linux; Windows only runs the local mock qualification.
func processAttr() *syscall.SysProcAttr { return nil }

func signalTree(cmd *exec.Cmd, _ syscall.Signal) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// killGroup has no equivalent on Windows: without a job object a descendant
// that outlived the direct child cannot be addressed. The productive target is
// Linux, where the process group covers the descendants.
func killGroup(*exec.Cmd) {}
