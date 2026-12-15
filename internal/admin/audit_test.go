// The atomicity and audit contract of the update engine: a configuration
// change is either fully applied with exactly one audit event, or refused
// without any state change. The persisted file never loses a foreign
// override, never carries a restart-required key and never carries a foreign
// file version.
package admin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"worker-mcp/internal/config"
)

// eventCount returns the number of config_applied events in the ledger.
func eventCount(t *testing.T, h *harness) int {
	t.Helper()
	events, err := h.db.Events(context.Background(), "", nil, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range events {
		if e.Kind == "config_applied" {
			n++
		}
	}
	return n
}

// TestCancelledContextChangesNothing keeps the audit contract: an apply whose
// request context is already cancelled is refused before any state change,
// and the ledger carries no config_applied event.
func TestCancelledContextChangesNothing(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MONTH_LIMIT_USD": "5"})
	before := h.service.ConfigGet().Limits.MonthLimitUSD
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := h.service.Apply(ctx, "tester", UpdateRequest{
		Kind: "config_update", Patch: map[string]string{"WORKER_MONTH_LIMIT_USD": "6"},
		Release: "operator release 2026-12-15",
	})
	if err == nil {
		t.Fatal("an apply with a cancelled context was accepted")
	}
	if ue, ok := err.(*UpdateError); !ok || ue.Code != CodeCancelled {
		t.Fatalf("err = %v, want %s", err, CodeCancelled)
	}
	if got := h.service.ConfigGet().Limits.MonthLimitUSD; got != before {
		t.Fatalf("the limit changed despite the cancelled context: %s", got)
	}
	if n := eventCount(t, h); n != 0 {
		t.Fatalf("the ledger carries %d config events, want 0", n)
	}
}

// TestAuditFailureAbortsTheApply keeps the atomicity contract: a
// configuration change without its audit record is not applied at all
// instead of applied silently.
func TestAuditFailureAbortsTheApply(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MONTH_LIMIT_USD": "5"})
	// A closed ledger refuses every event write, so the audit path of the
	// update engine fails while the rest of the state stays intact.
	h.db.Close()
	before := h.service.ConfigGet().Limits.MonthLimitUSD
	_, err := h.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "6"}, "operator release 2026-12-15")
	if err == nil {
		t.Fatal("an apply whose audit event could not be written was accepted")
	}
	if ue, ok := err.(*UpdateError); !ok || ue.Code != CodeAuditFailed {
		t.Fatalf("err = %v, want %s", err, CodeAuditFailed)
	}
	if got := h.service.ConfigGet().Limits.MonthLimitUSD; got != before {
		t.Fatalf("the limit changed despite the audit failure: %s", got)
	}
	if _, err := os.Stat(h.file); err == nil {
		raw, rerr := os.ReadFile(h.file)
		if rerr == nil && len(raw) > 0 {
			var file overrideFile
			if json.Unmarshal(raw, &file) == nil && file.Overrides["WORKER_MONTH_LIMIT_USD"] == "6" {
				t.Fatal("the override file carries the refused change")
			}
		}
	}
}

// TestForeignOverrideSurvivesTheApply keeps the file atomicity: an override
// written by another process between two applies survives the next apply,
// and the runtime adopts it instead of silently overwriting it.
func TestForeignOverrideSurvivesTheApply(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	// A foreign writer adds one override and stores the file. The store bumps
	// the revision itself; the writer only hands over its state.
	file, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	file.Overrides["WORKER_PROFILE_QUALITY"] = "high"
	if err := newFileStore(h.file).save(file, "foreign-writer", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, ""); err != nil {
		t.Fatal(err)
	}
	onDisk, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" {
		t.Fatalf("the foreign override was lost: %v", onDisk.Overrides)
	}
	if onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" {
		t.Fatalf("the applied override is missing: %v", onDisk.Overrides)
	}
}

// TestRetireGraceFollowsTheTimeoutChange keeps the replacement contract: the
// retire grace of replaced providers follows a committed timeout change, so
// an order that outlives the old grace still finds its provider alive.
func TestRetireGraceFollowsTheTimeoutChange(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_TIMEOUT_MS": "60000"})
	before := h.service.retireAfter
	if _, err := h.apply(map[string]string{"WORKER_MAX_TIMEOUT_MS": "180000"}, ""); err != nil {
		t.Fatal(err)
	}
	want := 180*time.Second + 30*time.Second
	if h.service.retireAfter != want {
		t.Fatalf("retire grace after the change = %v, want %v (before %v)",
			h.service.retireAfter, want, before)
	}
}

// TestStartupRefusesForeignOverrideFile keeps the persisted state trusted:
// a file of a foreign schema version or with restart-required keys fails the
// startup instead of silently carrying secrets or identity changes.
func TestStartupRefusesForeignOverrideFile(t *testing.T) {
	env := routeEnv("http://127.0.0.1:8080/v1")
	get := testEnv(env)
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "overrides.json")

	// A foreign schema version.
	writeFile := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(`{"version":99,"revision":1,"overrides":{"WORKER_PROFILE_QUALITY":"high"}}`)
	cfg.ConfigFile = path
	if _, err := LoadStartup(cfg, get); err == nil {
		t.Fatal("a foreign file version was accepted at startup")
	}

	// A restart-required key that Apply could never have stored.
	writeFile(`{"version":1,"revision":1,"overrides":{"WORKER_OR_API_KEY":"sk-foreign"}}`)
	if _, err := LoadStartup(cfg, get); err == nil {
		t.Fatal("a restart-required override key was accepted at startup")
	}

	// A dynamic key stays loadable.
	writeFile(`{"version":1,"revision":1,"overrides":{"WORKER_PROFILE_QUALITY":"high"}}`)
	if _, err := LoadStartup(cfg, get); err != nil {
		t.Fatalf("a dynamic override was refused at startup: %v", err)
	}
}

// TestFailedApplyIsNotRecordedAsApplied keeps the audit trail honest: a
// failed apply writes a durable intent and one closing config_apply_failed
// event with the attempt id, the refused change set and committed=false; it
// never writes config_applied, and the running state stays untouched.
func TestFailedApplyIsNotRecordedAsApplied(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "2048"})
	before := h.service.ConfigGet().Limits.MaxOutputTokens
	// Persistence fails because the override file points into a missing
	// directory; only the intent audit event precedes that step.
	h.service.file = newFileStore(filepath.Join(t.TempDir(), "missing", "overrides.json"))
	_, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err == nil {
		t.Fatal("an apply whose persistence failed was accepted")
	}
	if ue, ok := err.(*UpdateError); !ok || ue.Code != CodeUnavailable {
		t.Fatalf("err = %v, want %s", err, CodeUnavailable)
	}
	if got := h.service.ConfigGet().Limits.MaxOutputTokens; got != before {
		t.Fatalf("the limit changed despite the persistence failure: %d", got)
	}
	events, err := h.db.Events(context.Background(), "", nil, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	var applied, failed, started int
	var failedDetail string
	for _, e := range events {
		switch e.Kind {
		case "config_apply_started":
			started++
		case "config_applied":
			applied++
		case "config_apply_failed":
			failed++
			failedDetail = e.Detail
		}
	}
	if started != 1 || applied != 0 || failed != 1 {
		t.Fatalf("events: config_apply_started=%d config_applied=%d config_apply_failed=%d, want 1, 0 and 1",
			started, applied, failed)
	}
	var doc struct {
		AttemptID      string            `json:"attempt_id"`
		Committed      bool              `json:"committed"`
		Completed      bool              `json:"completed"`
		Persisted      bool              `json:"persisted"`
		Revision       int64             `json:"revision"`
		TargetRevision int64             `json:"target_revision"`
		Stage          string            `json:"stage"`
		Changes        map[string]string `json:"changes"`
	}
	if err := json.Unmarshal([]byte(failedDetail), &doc); err != nil {
		t.Fatalf("failed apply event detail unreadable: %v", err)
	}
	if doc.AttemptID == "" || doc.Committed || !doc.Completed || doc.Persisted || doc.Stage != "persistence" ||
		doc.Revision != 0 || doc.TargetRevision != 1 {
		t.Fatalf("failed apply event: attempt=%q committed=%v completed=%v stage=%q revision=%d target=%d",
			doc.AttemptID, doc.Committed, doc.Completed, doc.Stage, doc.Revision, doc.TargetRevision)
	}
	if doc.Changes["WORKER_MAX_OUTPUT_TOKENS"] == "" {
		t.Fatalf("failed apply event carries no change set: %s", failedDetail)
	}
}

// TestListenerTimeoutFollowsTheTimeoutChange completes the timeout finding:
// a committed maximum timeout change is mirrored into the listener write
// deadline, so a longer order limit is not cut short by the old deadline.
func TestListenerTimeoutFollowsTheTimeoutChange(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_TIMEOUT_MS": "60000"})
	got := make(chan time.Duration, 1)
	h.service.SetHTTPTimeoutSync(func(d time.Duration) { got <- d })
	if _, err := h.apply(map[string]string{"WORKER_MAX_TIMEOUT_MS": "180000"}, ""); err != nil {
		t.Fatal(err)
	}
	select {
	case d := <-got:
		if d != 180*time.Second {
			t.Fatalf("listener timeout = %v, want 180s", d)
		}
	default:
		t.Fatal("the timeout sync did not run after the apply")
	}
}
