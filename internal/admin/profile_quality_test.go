package admin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worker-mcp/internal/config"
)

// TestRoutesModeRefusesProfileQualityPatch keeps WORKER_PROFILE_QUALITY from
// being silently accepted in routes mode, where the dynamic profile quality is
// derived from the pool routes and the patched value would have no effect. The
// refusal must leave revision, override state and the audit trail untouched.
func TestRoutesModeRefusesProfileQualityPatch(t *testing.T) {
	env := withoutQoder(classificationEnv())
	env["WORKER_ROUTE_UNIT_QUALITY"] = "high"
	h := newRoutesHarness(t, env)
	before := h.service.ConfigGet()
	if before.Profile.Quality != "high" {
		t.Fatalf("dynamic profile quality = %q, want the best pool quality high", before.Profile.Quality)
	}
	eventsBefore, err := h.service.ledger.Events(context.Background(), "", nil, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind:  "config_update",
		Patch: map[string]string{"WORKER_PROFILE_QUALITY": "low"},
	})
	if err == nil {
		t.Fatalf("routes mode silently accepted WORKER_PROFILE_QUALITY: %+v", resp)
	}
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeInvalidField {
		t.Fatalf("err = %v, want %s", err, CodeInvalidField)
	}
	if !strings.Contains(uerr.Detail, "WORKER_PROFILE_QUALITY") || !strings.Contains(uerr.Detail, "routes mode") {
		t.Fatalf("refusal must name the field and the mode: %q", uerr.Detail)
	}
	after := h.service.ConfigGet()
	if after.Revision != before.Revision || after.Profile.Quality != "high" {
		t.Fatalf("refused patch changed the configuration: before=%+v after=%+v", before, after)
	}
	if _, present := after.Overrides["WORKER_PROFILE_QUALITY"]; present {
		t.Fatalf("refused patch was stored as an override: %v", after.Overrides)
	}
	if raw, err := os.ReadFile(h.file); err == nil {
		var file overrideFile
		if err := json.Unmarshal(raw, &file); err == nil {
			if _, present := file.Overrides["WORKER_PROFILE_QUALITY"]; present {
				t.Fatalf("refused patch reached the override file: %v", file.Overrides)
			}
		}
	}
	eventsAfter, err := h.service.ledger.Events(context.Background(), "", nil, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(eventsAfter) != len(eventsBefore) {
		t.Fatalf("refused patch wrote %d audit events", len(eventsAfter)-len(eventsBefore))
	}
}

// TestLoadStartupDropsProfileQualityInRoutesMode keeps a legacy single-provider
// override from blocking the start after switching to routes mode: the stored
// WORKER_PROFILE_QUALITY is ignored and counted, while the other stored values
// stay effective. No start trap and no silent no-op.
func TestLoadStartupDropsProfileQualityInRoutesMode(t *testing.T) {
	env := withoutQoder(classificationEnv())
	env["WORKER_ROUTE_UNIT_QUALITY"] = "high"
	get := func(key string) string { return env[key] }
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "overrides.json")
	cfg.ConfigFile = path
	if err := os.WriteFile(path, []byte(
		`{"version":1,"revision":5,"overrides":{"WORKER_PROFILE_QUALITY":"low","WORKER_MAX_OUTPUT_TOKENS":"1024"}}`+"\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("an inherited profile quality override blocked startup: %v", err)
	}
	if st.DroppedProfileQuality != 1 {
		t.Fatalf("dropped profile quality overrides = %d, want 1", st.DroppedProfileQuality)
	}
	if _, present := st.Overrides["WORKER_PROFILE_QUALITY"]; present {
		t.Fatalf("the inherited profile quality stayed in the effective overrides: %v", st.Overrides)
	}
	if st.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" || st.Config.Limits.MaxOutputTokens != 1024 {
		t.Fatalf("a valid stored override was lost: overrides=%v max=%d", st.Overrides, st.Config.Limits.MaxOutputTokens)
	}
	if st.Config.Profile.Quality != "high" {
		t.Fatalf("effective profile quality = %q, want the best pool quality high", st.Config.Profile.Quality)
	}
	if st.Revision != 5 {
		t.Fatalf("startup revision = %d, want 5", st.Revision)
	}
}

// TestNextApplyCleansInheritedProfileQuality keeps the inherited override from
// becoming a trap: the first apply drops it from the persisted file and reports
// the rejected field count, while a valid foreign value survives.
func TestNextApplyCleansInheritedProfileQuality(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	env := withoutQoder(classificationEnv())
	env["WORKER_ROUTE_UNIT_QUALITY"] = "high"
	if err := os.WriteFile(filePath, []byte(
		`{"version":1,"revision":5,"overrides":{"WORKER_PROFILE_QUALITY":"low","WORKER_MAX_OUTPUT_TOKENS":"1024"}}`+"\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarnessAt(t, env, filePath, dbPath)
	if got := h.service.effective.Limits.MaxOutputTokens; got != 1024 {
		t.Fatalf("valid stored override not effective: max=%d", got)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("profile quality = %q, want the best pool quality high", got)
	}
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "2048"}, "")
	if err != nil {
		t.Fatalf("the first apply failed: %v", err)
	}
	if resp.Rejected == 0 {
		t.Fatalf("the inherited profile quality was not reported as rejected: %+v", resp)
	}
	if resp.Revision != 6 {
		t.Fatalf("revision = %d, want 6", resp.Revision)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	var file overrideFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if _, present := file.Overrides["WORKER_PROFILE_QUALITY"]; present {
		t.Fatalf("the first apply did not clean the inherited profile quality: %v", file.Overrides)
	}
	if file.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "2048" {
		t.Fatalf("valid override lost: %v", file.Overrides)
	}
	if got := h.service.ConfigGet(); got.Profile.Quality != "high" {
		t.Fatalf("profile quality after the apply = %q, want high", got.Profile.Quality)
	}
}

// TestProfileQualityStaysDynamicWithoutRoutes keeps the single-provider mode
// unchanged: WORKER_PROFILE_QUALITY is still an applied dynamic field there.
func TestProfileQualityStaysDynamicWithoutRoutes(t *testing.T) {
	h := newHarness(t, map[string]string{})
	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, "")
	if err != nil {
		t.Fatalf("single-provider profile quality was refused: %v", err)
	}
	if len(resp.Applied) != 1 || resp.Applied[0] != "WORKER_PROFILE_QUALITY" {
		t.Fatalf("applied = %v, want WORKER_PROFILE_QUALITY", resp.Applied)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("effective profile quality = %q, want high", got)
	}
}
