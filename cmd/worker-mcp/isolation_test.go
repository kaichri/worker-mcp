package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The core must never link the Qoder runtime adapter. Only the control channel
// contract and its client may appear in the core binary.
func TestCoreBinaryDoesNotLinkTheQoderRuntime(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list failed: %v", err)
	}
	for _, dep := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		switch dep {
		case "worker-mcp/internal/provider/qoder", "worker-mcp/internal/adapter",
			"worker-mcp/internal/adapterconfig":
			t.Errorf("the core links %s", dep)
		}
	}
}
