//go:build unix

package qoder

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// processAlive reports whether a pid still names a running process. A zombie
// has already been terminated and only waits to be reaped.
func processAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	stat := string(data)
	if idx := strings.LastIndex(stat, ")"); idx >= 0 && idx+2 < len(stat) {
		return stat[idx+2] != 'Z'
	}
	return true
}

// groupKillTestable marks that a process group can be signalled and inspected.
const groupKillTestable = true
