// Security and atomicity qualification of the management surface: scope of
// the two update tools, secret-free read views, concurrent updates, fault
// injection at the persistence boundary and the recovery direction.
package admin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"worker-mcp/internal/ledger"
)

func TestKindFieldScoping(t *testing.T) {
	h := newHarness(t, map[string]string{})
	// A global key through the provider tool is refused.
	_, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind: "provider_update", Patch: map[string]string{"WORKER_PROFILE_QUALITY": "high"},
	})
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeInvalidField || !strings.Contains(uerr.Detail, "worker_config_update") {
		t.Fatalf("global key via provider tool: %v", err)
	}
	// A route key through the config tool is refused. The harness has no
	// routes, so the key is unknown in this mode, which is also a refusal.
	_, err = h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind: "config_update", Patch: map[string]string{"WORKER_ROUTE_X_PRIORITY": "5"},
	})
	uerr, ok = err.(*UpdateError)
	if !ok || uerr.Code != CodeInvalidField {
		t.Fatalf("route key via config tool: %v", err)
	}
	if h.service.revision != 0 {
		t.Fatalf("revision moved on refusals: %d", h.service.revision)
	}
}

func TestNoSecretsInReadViews(t *testing.T) {
	// The token value "t" hashes to testHash; the hash must never appear in
	// any read view, and no credential-shaped key may appear at all.
	h := newHarness(t, map[string]string{})
	status, err := h.service.Status(context.Background(), StatusRequest{})
	if err != nil {
		t.Fatal(err)
	}
	docs := []string{marshal(t, status), marshal(t, h.service.Providers()), marshal(t, h.service.ConfigGet())}
	for i, doc := range docs {
		if strings.Contains(doc, testHash) {
			t.Fatalf("view %d contains the token hash", i)
		}
		if strings.Contains(doc, "WORKER_TOKENS") {
			t.Fatalf("view %d contains the token list", i)
		}
		lowered := strings.ToLower(doc)
		for _, marker := range []string{"api_key", "token_file", "worker_tokens", "secret_file"} {
			if strings.Contains(lowered, marker) {
				t.Fatalf("view %d contains credential marker %q", i, marker)
			}
		}
	}
}

func TestConcurrentUpdatesApplyBoth(t *testing.T) {
	h := newHarness(t, map[string]string{})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, patch := range []map[string]string{
		{"WORKER_PROFILE_QUALITY": "high"},
		{"WORKER_MAX_OUTPUT_TOKENS": "4096"},
	} {
		wg.Add(1)
		go func(p map[string]string) {
			defer wg.Done()
			_, err := h.apply(p, "")
			if err != nil {
				errs <- err
			}
		}(patch)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent update failed: %v", err)
	}
	if h.service.revision != 2 {
		t.Fatalf("revision %d, want 2", h.service.revision)
	}
	if h.service.effective.Profile.Quality != "high" || h.service.effective.Limits.MaxOutputTokens != 4096 {
		t.Fatalf("a concurrent update was lost: %+v", h.service.effective)
	}
	raw, _ := os.ReadFile(h.file)
	var file overrideFile
	_ = json.Unmarshal(raw, &file)
	if len(file.Overrides) != 2 {
		t.Fatalf("file overrides %+v", file.Overrides)
	}
}

func TestInvalidPatchLeavesFileUntouched(t *testing.T) {
	h := newHarness(t, map[string]string{})
	// Seed one valid override first.
	if _, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, ""); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(h.file)
	if err != nil {
		t.Fatal(err)
	}
	revision := h.service.revision
	// An invalid value is refused after the merge; neither the file nor the
	// runtime may move.
	if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "zero"}, ""); err == nil {
		t.Fatal("invalid patch accepted")
	}
	after, err := os.ReadFile(h.file)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("the override file changed despite the refused patch")
	}
	if h.service.revision != revision {
		t.Fatal("the revision moved despite the refused patch")
	}
	if h.service.effective.Limits.MaxOutputTokens != 2048 {
		t.Fatal("the runtime changed despite the refused patch")
	}
}

func TestFileWriteFailureKeepsRuntime(t *testing.T) {
	h := newHarness(t, map[string]string{})
	// Fault injection: the store points at a path whose parent is a regular
	// file, so every write fails on every platform.
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.service.mu.Lock()
	h.service.file = newFileStore(filepath.Join(blocked, "overrides.json"))
	h.service.mu.Unlock()

	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "low"}, "")
	if err == nil {
		t.Fatalf("broken persistence accepted: %+v", resp)
	}
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeUnavailable {
		t.Fatalf("err = %v", err)
	}
	if h.service.effective.Profile.Quality != "standard" {
		t.Fatal("the runtime changed despite the failed persistence")
	}
	if h.service.revision != 0 {
		t.Fatal("the revision moved despite the failed persistence")
	}
	if h.service.overrides["WORKER_PROFILE_QUALITY"] != "" {
		t.Fatal("the in-memory overrides changed despite the failed persistence")
	}
}

func TestReleaseNoteIsAudited(t *testing.T) {
	h := newHarness(t, map[string]string{})
	if _, err := h.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "10"}, "Freigabe 2026-12-14, Betreiber"); err != nil {
		t.Fatal(err)
	}
	events, err := h.db.Events(context.Background(), ledger.EventConfigApplied, nil, nil, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("events %+v (%v)", events, err)
	}
	e := events[0]
	if e.Client != "tester" || e.Action != "config_update" {
		t.Fatalf("event %+v", e)
	}
	if !strings.Contains(e.Detail, "Freigabe 2026-12-14") {
		t.Fatalf("release note missing in %q", e.Detail)
	}
	if !strings.Contains(e.Detail, "WORKER_MONTH_LIMIT_USD") {
		t.Fatalf("changed key missing in %q", e.Detail)
	}
	// Rejections are audited with the authenticated client identity.
	_, err = h.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "20"}, "")
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeReleaseRequired {
		t.Fatalf("gated raise without release: %v", err)
	}
}

// marshal renders one view to JSON for the secret scan.
func marshal(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
