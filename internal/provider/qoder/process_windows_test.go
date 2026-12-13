//go:build windows

package qoder

// processAlive cannot inspect a foreign process without a job object. Every
// test that needs it is skipped through groupKillTestable.
func processAlive(int) bool { return false }

// groupKillTestable is false: Windows has no process group that a stop signal
// can address, so descendant cleanup is only qualified on the Linux target.
const groupKillTestable = false
