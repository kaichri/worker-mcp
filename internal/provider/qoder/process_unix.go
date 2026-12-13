//go:build unix

package qoder

import (
	"os/exec"
	"syscall"
)

// processAttr starts the runtime in its own process group, so that a stop
// signal reaches every descendant of the order.
func processAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// signalTree signals the whole process group of the order.
func signalTree(cmd *exec.Cmd, sig syscall.Signal) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil {
		return syscall.Kill(cmd.Process.Pid, sig)
	}
	return nil
}

// killGroup ends every member of the order's process group that outlived the
// direct child. Only the group is signalled, never the reaped pid itself.
func killGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
