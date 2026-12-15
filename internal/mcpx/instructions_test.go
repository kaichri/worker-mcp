package mcpx_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestServerInstructionsCarryNoDelegationRule pins the cleaned MCP surface: the
// worker server sends no delegation rule as server instructions. Delegation
// guidance lives in the personal settings of the active master clients, not in
// the repository or the MCP server.
func TestServerInstructionsCarryNoDelegationRule(t *testing.T) {
	h := newHarness(t)
	resp := rawPost(t, h, execToken, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, unwanted := range []string{
		`"instructions"`, "Delegation rule", "delegate at least", "Delegate at least",
		"whenever meaningful delegation is possible", "bedingte Pflichtdelegation",
	} {
		if strings.Contains(text, unwanted) {
			t.Errorf("server instructions still carry %q: %s", unwanted, text)
		}
	}
}
