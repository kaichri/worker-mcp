// Qualification of the durable change contract: failed runtime swaps,
// concurrent external override writers, foreign files with invalid values and
// process aborts at every transaction boundary of Apply. The crash cases run
// the real test binary as a child process that calls os.Exit(42) at the chosen
// boundary and then restart the admin service over the same override file and
// ledger, exactly as the worker does after a crash.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/wiring"
)

// newHarnessAt builds one admin service over explicit configuration-file and
// ledger paths. Calling it again with the same paths after the previous
// service stopped models a process restart.
func newHarnessAt(t *testing.T, env map[string]string, filePath, dbPath string) *harness {
	t.Helper()
	merged := map[string]string{}
	for k, v := range env {
		merged[k] = v
	}
	merged["WORKER_TOKENS"] = testTokens
	merged["WORKER_CONFIG_FILE"] = filePath
	merged["WORKER_DB_PATH"] = dbPath
	get := testEnv(merged)
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatal(err)
	}
	cfg = startup.Config
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name})
	if err != nil {
		t.Fatal(err)
	}
	db, err := ledger.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Recover(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	svc, err := execute.New(execute.Config{
		Ledger: db, Selector: pl, Profiles: profiles, DefaultProfile: cfg.Profile.Name,
		Limits: cfg.Limits, MonthLimitNano: cfg.MonthLimitNano,
	})
	if err != nil {
		t.Fatal(err)
	}
	poolCtx, poolCancel := context.WithCancel(context.Background())
	t.Cleanup(poolCancel)
	go pl.Run(poolCtx)
	adminSvc, err := New(Config{
		BaseEnv: get, Effective: cfg, Startup: startup, Execute: svc, Ledger: db,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		RootCtx: context.Background(), Version: "test",
	}, pl, poolCancel)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, service: adminSvc, file: filePath, env: merged, db: db, exec: svc, pl: pl}
}

// TestRuntimeSwapFailureRollsBackFileAndAttempt injects a failure of the
// runtime swap after the file was persisted. The persisted revision must be
// rolled back, no config_applied may exist, the failed attempt carries its
// change set and the next start serves the old configuration.
func TestRuntimeSwapFailureRollsBackFileAndAttempt(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	h := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	h.service.hooks.applyRuntime = func(execute.Runtime) error {
		return errors.New("injected runtime swap failure")
	}
	_, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, "")
	if err == nil {
		t.Fatal("an apply whose runtime swap failed was accepted")
	}
	if uerr, ok := err.(*UpdateError); !ok || uerr.Code != CodeInvalidConfig {
		t.Fatalf("err = %v, want %s", err, CodeInvalidConfig)
	}
	if got := h.service.effective.Profile.Quality; got != "standard" {
		t.Fatalf("runtime changed despite the swap failure: %q", got)
	}
	if h.service.revision != 0 {
		t.Fatalf("revision moved despite the swap failure: %d", h.service.revision)
	}
	if _, err := os.Stat(filePath); err == nil {
		t.Fatalf("the override file was not rolled back after the swap failure")
	}
	events := contractEvents(t, h)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("swap failure produced config_applied: %s", applied[0].Detail)
	}
	started := contractEventsOfKind(events, "config_apply_started")
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(started) != 1 || len(failed) != 1 {
		t.Fatalf("started=%d failed=%d, want 1 and 1", len(started), len(failed))
	}
	doc := contractDecode(t, failed[0])
	if doc.Stage != "runtime_swap" || doc.Committed || !doc.Completed || doc.Persisted || doc.AttemptID == "" || doc.Changes["WORKER_PROFILE_QUALITY"] == "" {
		t.Fatalf("failed document = %+v", doc)
	}
	// Restart: the old configuration is served and the failed attempt stays
	// closed (no second recovery event).
	_ = h.db.Close()
	fresh := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	if got := fresh.service.effective.Profile.Quality; got != "standard" {
		t.Fatalf("restart served uncommitted quality %q", got)
	}
	if fresh.service.revision != 0 || fresh.service.ConfigGet().Revision != 0 {
		t.Fatalf("restart revision = %d, ConfigGet = %d", fresh.service.revision, fresh.service.ConfigGet().Revision)
	}
	events = contractEvents(t, fresh)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("restart produced config_applied for a failed attempt: %s", applied[0].Detail)
	}
	if failed := contractEventsOfKind(events, "config_apply_failed"); len(failed) != 1 {
		t.Fatalf("restart appended failure events: %d", len(failed))
	}
}

// TestConcurrentExternalOverrideIsNotLost lets an external writer advance the
// override file between the load and the save of an apply. The save must
// refuse, the external change must survive, and the next apply must adopt both
// changes with a consistent revision.
func TestConcurrentExternalOverrideIsNotLost(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	h := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	var externalErr error
	h.service.hooks.beforePersist = func() {
		// The external writer starts from the same state the apply loaded.
		ext := overrideFile{Version: fileVersion, Revision: 0, Overrides: map[string]string{"WORKER_PROFILE_QUALITY": "high"}}
		externalErr = newFileStore(filePath).save(ext, "external-writer", time.Now())
	}
	_, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if externalErr != nil {
		t.Fatalf("external writer failed: %v", externalErr)
	}
	if err == nil {
		t.Fatal("an apply clobbered a concurrent external override change")
	}
	if uerr, ok := err.(*UpdateError); !ok || uerr.Code != CodeUnavailable {
		t.Fatalf("err = %v, want %s", err, CodeUnavailable)
	}
	if got := h.service.effective.Profile.Quality; got != "standard" {
		t.Fatalf("runtime changed despite the refused save: %q", got)
	}
	if h.service.revision != 0 {
		t.Fatalf("revision moved despite the refused save: %d", h.service.revision)
	}
	onDisk, err := newFileStore(filePath).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Revision != 1 || onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" {
		t.Fatalf("external override lost: %+v", onDisk)
	}
	if _, present := onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"]; present {
		t.Fatalf("refused apply leaked into the file: %v", onDisk.Overrides)
	}
	// Retry without interference: both the external change and the patch land,
	// and the revision adopts the file revision.
	h.service.hooks.beforePersist = nil
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err != nil {
		t.Fatalf("retry after concurrent change failed: %v", err)
	}
	if resp.Revision != 2 {
		t.Fatalf("retry revision = %d, want 2", resp.Revision)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("adopted quality = %q, want high", got)
	}
	if got := h.service.effective.Limits.MaxOutputTokens; got != 1024 {
		t.Fatalf("applied max output tokens = %d, want 1024", got)
	}
	onDisk, err = newFileStore(filePath).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Revision != 2 || onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" ||
		onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" {
		t.Fatalf("final file state = %+v", onDisk)
	}
	// The first, refused attempt is closed as failed; the retry is the only
	// committed attempt.
	events := contractEvents(t, h)
	applied := contractEventsOfKind(events, "config_applied")
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(applied) != 1 || len(failed) != 1 {
		t.Fatalf("config_applied=%d config_apply_failed=%d, want 1 and 1", len(applied), len(failed))
	}
	if doc := contractDecode(t, applied[0]); !doc.Committed || !doc.Persisted || doc.Revision != 2 {
		t.Fatalf("applied document = %+v", doc)
	}
	if doc := contractDecode(t, failed[0]); doc.Committed || doc.Persisted || doc.Stage != "persistence" {
		t.Fatalf("failed document = %+v", doc)
	}
}

// TestForeignInvalidValueIsDiscardedNotPersisted covers a foreign file whose
// keys are valid runtime fields but whose value cannot be loaded. The invalid
// foreign content must not be adopted or persisted, while a valid patch still
// applies and the file left behind is startable.
func TestForeignInvalidValueIsDiscardedNotPersisted(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	foreign := `{"version":1,"revision":7,"updated_at":"2026-12-15T10:00:00Z","updated_by":"foreign-writer","overrides":{` +
		`"WORKER_PROFILE_QUALITY":"high","WORKER_MAX_OUTPUT_TOKENS":"not-a-number"}}` + "\n"
	if err := os.WriteFile(h.file, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "low"}, "")
	if err != nil {
		t.Fatalf("a valid patch over an invalid foreign value failed: %v", err)
	}
	if resp.Revision != 8 {
		t.Fatalf("response revision = %d, want 8", resp.Revision)
	}
	if got := h.service.effective.Profile.Quality; got != "low" {
		t.Fatalf("quality = %q, want the patched low", got)
	}
	if got := h.service.effective.Limits.MaxOutputTokens; got != 2048 {
		t.Fatalf("invalid foreign value was adopted: max output tokens = %d", got)
	}
	onDisk, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	if len(onDisk.Overrides) != 1 || onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "low" {
		t.Fatalf("unexpected persisted overrides: %v", onDisk.Overrides)
	}
	applied := contractEventsOfKind(contractEvents(t, h), "config_applied")
	if len(applied) != 1 {
		t.Fatalf("config_applied events = %d, want 1", len(applied))
	}
	if doc := contractDecode(t, applied[0]); doc.RejectedFields == 0 {
		t.Fatalf("invalid foreign fields were silently discarded: %+v", doc)
	}
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = h.file
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("the rewritten override file is not startable: %v", err)
	}
	if startup.Revision != 8 || startup.Config.Profile.Quality != "low" || startup.Config.Limits.MaxOutputTokens != 2048 {
		t.Fatalf("startup revision=%d quality=%q max=%d", startup.Revision, startup.Config.Profile.Quality, startup.Config.Limits.MaxOutputTokens)
	}
}

// TestCrashAtApplyTransactionBoundaries reproduces process aborts at the
// relevant transaction boundaries: after the intent before the file is
// written, after the file was written before the runtime swap, after the swap
// before the completion audit and after the completion audit. Each child
// process exits hard; a fresh service over the same file and ledger then
// reconciles the attempt and serves the configuration the file commits.
func TestCrashAtApplyTransactionBoundaries(t *testing.T) {
	cases := []struct {
		crashAt       string
		wantApplied   bool
		wantRecovered bool
		wantQuality   string
		wantRevision  int64
		wantStage     string
	}{
		// Crash after the intent before the durable file write: no commit.
		{"beforePersist", false, false, "standard", 0, "interrupted"},
		// Crash after the file write before the runtime swap: durable commit
		// happened, restart confirms it as recovered.
		{"afterPersist", true, true, "high", 1, ""},
		// Crash after the runtime swap before the completion audit: same
		// durable commit, recovered on restart.
		{"beforeAuditApplied", true, true, "high", 1, ""},
		// Crash after the completion audit: complete trail, nothing pending.
		{"afterAuditApplied", true, false, "high", 1, ""},
	}
	for _, tc := range cases {
		t.Run(tc.crashAt, func(t *testing.T) {
			dir := t.TempDir()
			filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
			cmd := exec.Command(os.Args[0], "-test.run=^TestApplyCrashHelper$")
			cmd.Env = append(os.Environ(),
				"WORKER_TEST_CRASH_AT="+tc.crashAt,
				"WORKER_TEST_CONFIG_FILE="+filePath,
				"WORKER_TEST_DB_PATH="+dbPath,
				"WORKER_TEST_PATCH_KEY=WORKER_PROFILE_QUALITY",
				"WORKER_TEST_PATCH_VALUE=high",
			)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("crash helper did not exit: %s", out)
			}
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
				t.Fatalf("crash helper exit = %v, output:\n%s", err, out)
			}

			// Restart over the same paths. New runs LoadStartup and the
			// startup reconciliation.
			fresh := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
			got := fresh.service.effective.Profile.Quality
			if got != tc.wantQuality {
				t.Fatalf("restart quality = %q, want %q", got, tc.wantQuality)
			}
			if fresh.service.revision != tc.wantRevision || fresh.service.ConfigGet().Revision != tc.wantRevision {
				t.Fatalf("restart revision = %d, ConfigGet = %d, want %d",
					fresh.service.revision, fresh.service.ConfigGet().Revision, tc.wantRevision)
			}
			onDisk, err := newFileStore(filePath).load()
			if err != nil {
				t.Fatal(err)
			}
			if onDisk.Revision != tc.wantRevision {
				t.Fatalf("restart file revision = %d, want %d", onDisk.Revision, tc.wantRevision)
			}
			events := contractEvents(t, fresh)
			started := contractEventsOfKind(events, "config_apply_started")
			applied := contractEventsOfKind(events, "config_applied")
			failed := contractEventsOfKind(events, "config_apply_failed")
			if len(started) != 1 {
				t.Fatalf("config_apply_started events = %d, want 1", len(started))
			}
			startDoc := contractDecode(t, started[0])
			if startDoc.AttemptID == "" {
				t.Fatal("started attempt carries no attempt_id")
			}
			if tc.wantApplied {
				if len(applied) != 1 || len(failed) != 0 {
					t.Fatalf("config_applied=%d config_apply_failed=%d, want 1 and 0", len(applied), len(failed))
				}
				doc := contractDecode(t, applied[0])
				if !doc.Committed || !doc.Completed || doc.AttemptID != startDoc.AttemptID ||
					doc.Revision != tc.wantRevision || doc.Recovered != tc.wantRecovered || !doc.Persisted {
					t.Fatalf("applied document = %+v (started attempt %s)", doc, startDoc.AttemptID)
				}
			} else {
				if len(applied) != 0 || len(failed) != 1 {
					t.Fatalf("config_applied=%d config_apply_failed=%d, want 0 and 1", len(applied), len(failed))
				}
				doc := contractDecode(t, failed[0])
				if doc.Committed || !doc.Completed || doc.AttemptID != startDoc.AttemptID ||
					doc.Revision != tc.wantRevision || doc.Persisted || doc.Stage != tc.wantStage {
					t.Fatalf("failed document = %+v (started attempt %s)", doc, startDoc.AttemptID)
				}
			}
			// A second restart must not append another recovery event: the
			// reconciled attempt is durable and closed.
			_ = fresh.db.Close()
			again := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
			events = contractEvents(t, again)
			if n := len(contractEventsOfKind(events, "config_applied")); n != len(applied) {
				t.Fatalf("second restart appended config_applied events: %d -> %d", len(applied), n)
			}
			if n := len(contractEventsOfKind(events, "config_apply_failed")); n != len(failed) {
				t.Fatalf("second restart appended config_apply_failed events: %d -> %d", len(failed), n)
			}
		})
	}
}

// TestApplyCrashHelper is the child process of the crash-boundary tests. It is
// inert in a normal test run; the parent sets WORKER_TEST_CRASH_AT so the
// chosen hook terminates the process with exit code 42.
func TestApplyCrashHelper(t *testing.T) {
	crashAt := os.Getenv("WORKER_TEST_CRASH_AT")
	if crashAt == "" {
		return
	}
	filePath := os.Getenv("WORKER_TEST_CONFIG_FILE")
	dbPath := os.Getenv("WORKER_TEST_DB_PATH")
	key := os.Getenv("WORKER_TEST_PATCH_KEY")
	value := os.Getenv("WORKER_TEST_PATCH_VALUE")
	if filePath == "" || dbPath == "" || key == "" {
		os.Exit(43)
	}
	base := map[string]string{}
	if strings.HasPrefix(key, "WORKER_ROUTE_") {
		base["WORKER_ROUTES"] = "unit"
		base["WORKER_ROUTE_UNIT_KIND"] = "local"
		base["WORKER_ROUTE_UNIT_BASE_URL"] = "http://127.0.0.1:1/v1"
		base["WORKER_ROUTE_UNIT_MODEL"] = "unit-1"
		base["WORKER_ROUTE_UNIT_CONTEXT_TOKENS"] = "4096"
	}
	h := newHarnessAt(t, base, filePath, dbPath)
	crash := func() { os.Exit(42) }
	switch crashAt {
	case "beforePersist":
		h.service.hooks.beforePersist = crash
	case "afterPersist":
		h.service.hooks.afterPersist = crash
	case "beforeAuditApplied":
		h.service.hooks.beforeAuditApplied = crash
	case "afterAuditApplied":
		h.service.hooks.afterAuditApplied = crash
	default:
		os.Exit(43)
	}
	kind := "config_update"
	if strings.HasPrefix(key, "WORKER_ROUTE_") {
		kind = "provider_update"
	}
	if _, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind: kind, Patch: map[string]string{key: value},
	}); err != nil {
		os.Exit(44)
	}
	os.Exit(45)
}

// TestRuntimeOnlyApplyIsMarkedNotPersisted documents the boundary without a
// configured override file: the runtime change completes, but both the
// response and the audit trail state explicitly that it was not persisted.
func TestRuntimeOnlyApplyIsMarkedNotPersisted(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	h.service.file = nil
	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, "")
	if err != nil {
		t.Fatalf("runtime-only apply failed: %v", err)
	}
	if resp.Persisted {
		t.Fatal("the response claims persistence without a configured override file")
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("runtime quality = %q, want high", got)
	}
	applied := contractEventsOfKind(contractEvents(t, h), "config_applied")
	if len(applied) != 1 {
		t.Fatalf("config_applied events = %d, want 1", len(applied))
	}
	doc := contractDecode(t, applied[0])
	if doc.Persisted || !doc.Committed || !doc.Completed || doc.AttemptID == "" {
		t.Fatalf("runtime-only applied document = %+v", doc)
	}
	if _, err := os.Stat(h.file); err == nil {
		t.Fatal("a file was written although no file store was configured")
	}
}

// TestConfigGetFiltersNonDynamicOverrides keeps the read view secret-free even
// if an in-memory override map were to carry a foreign key: only
// runtime-applyable keys are rendered.
func TestConfigGetFiltersNonDynamicOverrides(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	h.service.mu.Lock()
	h.service.overrides["WORKER_PROFILE_QUALITY"] = "high"
	h.service.overrides["WORKER_OR_API_KEY"] = "sk-lead-secret"
	h.service.overrides["WORKER_TOKENS"] = "evil|token"
	h.service.overrides["WORKER_NOT_A_FIELD"] = "x"
	h.service.mu.Unlock()
	view := h.service.ConfigGet()
	doc := marshal(t, view)
	for _, banned := range []string{"sk-lead-secret", "WORKER_OR_API_KEY", "WORKER_TOKENS", "WORKER_NOT_A_FIELD"} {
		if strings.Contains(doc, banned) {
			t.Fatalf("ConfigGet exposes %q: %s", banned, doc)
		}
	}
	if view.Overrides["WORKER_PROFILE_QUALITY"] != "high" {
		t.Fatalf("the valid dynamic override is missing: %v", view.Overrides)
	}
}

// TestStartupReconciliationIgnoresLegacyEvents keeps an upgrade with an old
// audit trail quiet: configuration events without an attempt id are legacy
// records, never pending attempts, so startup appends no recovery event.
func TestStartupReconciliationIgnoresLegacyEvents(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	raw := `{"version":1,"revision":3,"updated_at":"2026-12-14T10:00:00Z","updated_by":"old-server",` +
		`"overrides":{"WORKER_PROFILE_QUALITY":"high"}}` + "\n"
	if err := os.WriteFile(filePath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	led, err := ledger.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, in := range []ledger.EventInput{
		{Kind: ledger.EventConfigApplied, Client: "old", Action: "config_update", Target: "configuration",
			Detail: `{"changes":{"WORKER_PROFILE_QUALITY":"WORKER_PROFILE_QUALITY: standard -> high"},"kind":"config_update","revision":3}`},
		{Kind: ledger.EventConfigApplyFailed, Client: "old", Action: "config_update", Target: "configuration",
			Detail: `{"committed":false,"revision":3,"stage":"persistence","error":"legacy"}`},
	} {
		if err := led.RecordEvent(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := led.Close(); err != nil {
		t.Fatal(err)
	}
	fresh := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	if fresh.service.revision != 3 || fresh.service.effective.Profile.Quality != "high" {
		t.Fatalf("legacy file not loaded: revision=%d quality=%q", fresh.service.revision, fresh.service.effective.Profile.Quality)
	}
	events := contractEvents(t, fresh)
	if len(events) != 2 {
		t.Fatalf("startup reconciliation appended events to a legacy trail: %+v", events)
	}
}

// TestOrphanRouteOverrideIsCleanedByNextApply covers the stale-route cleanup
// path: startup ignores an override of a route that is no longer configured,
// so the server starts; the next apply drops the stale field from the file so
// the persisted state is clean again.
func TestOrphanRouteOverrideIsCleanedByNextApply(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	raw := `{"version":1,"revision":4,"updated_at":"2026-12-15T11:00:00Z","updated_by":"old-server","overrides":{` +
		`"WORKER_ROUTE_GONE_ENABLED":"true","WORKER_PROFILE_QUALITY":"high"}}` + "\n"
	if err := os.WriteFile(filePath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	if got := h.service.revision; got != 4 {
		t.Fatalf("startup revision = %d, want 4", got)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("valid override not effective: %q", got)
	}
	if doc := marshal(t, h.service.ConfigGet()); strings.Contains(doc, "GONE") {
		t.Fatalf("ConfigGet exposes the orphan override: %s", doc)
	}
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err != nil {
		t.Fatalf("apply after orphan startup failed: %v", err)
	}
	if resp.Revision != 5 {
		t.Fatalf("apply revision = %d, want 5", resp.Revision)
	}
	onDisk, err := newFileStore(filePath).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Revision != 5 || len(onDisk.Overrides) != 2 ||
		onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" ||
		onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" {
		t.Fatalf("cleaned file state = %+v", onDisk)
	}
	for key := range onDisk.Overrides {
		if strings.HasPrefix(key, "WORKER_ROUTE_GONE_") {
			t.Fatalf("orphan override survived the apply: %s", key)
		}
	}
	// The cleaned file starts without dropping anything.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = filePath
	st, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("cleaned file is not startable: %v", err)
	}
	if st.Revision != 5 || st.DroppedFields != 0 {
		t.Fatalf("cleaned startup revision=%d dropped=%d", st.Revision, st.DroppedFields)
	}
}

// TestRollbackSanitizesInvalidForeignFile covers a failed apply whose previous
// file was foreign and contained invalid/secret keys. The rollback target is
// sanitized: the valid dynamic override is kept, the secret is not written
// back, and the next start accepts the file.
func TestRollbackSanitizesInvalidForeignFile(t *testing.T) {
	for _, mode := range []string{"runtime_swap", "audit"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
			foreign := `{"version":1,"revision":7,"updated_at":"2026-12-15T10:00:00Z","updated_by":"foreign-writer","overrides":{` +
				`"WORKER_PROFILE_QUALITY":"high","WORKER_OR_API_KEY":"sk-lead-secret"}}` + "\n"
			if err := os.WriteFile(h.file, []byte(foreign), 0o600); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "audit":
				contractBlockEventKind(t, h.db.Path(), "config_applied")
			case "runtime_swap":
				h.service.hooks.applyRuntime = func(execute.Runtime) error {
					return errors.New("injected runtime swap failure")
				}
			}
			if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, ""); err == nil {
				t.Fatal("the apply over an invalid foreign file was accepted despite the injected failure")
			}
			if got := h.service.effective.Profile.Quality; got != "standard" {
				t.Fatalf("runtime changed despite the rollback: %q", got)
			}
			if h.service.revision != 0 {
				t.Fatalf("revision moved despite the rollback: %d", h.service.revision)
			}
			raw, err := os.ReadFile(h.file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "sk-lead-secret") || strings.Contains(string(raw), "WORKER_OR_API_KEY") {
				t.Fatalf("rollback restored the foreign secret: %s", raw)
			}
			onDisk, err := newFileStore(h.file).load()
			if err != nil {
				t.Fatal(err)
			}
			if onDisk.Revision != 7 || len(onDisk.Overrides) != 1 || onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" {
				t.Fatalf("sanitized rollback state = %+v", onDisk)
			}
			get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
			cfg, err := config.Load(get)
			if err != nil {
				t.Fatal(err)
			}
			cfg.ConfigFile = h.file
			startup, err := LoadStartup(cfg, get)
			if err != nil {
				t.Fatalf("the rollback left an unstartable file: %v", err)
			}
			if startup.Revision != 7 || startup.Config.Profile.Quality != "high" || startup.Config.Limits.MaxOutputTokens != 2048 {
				t.Fatalf("startup revision=%d quality=%q max=%d", startup.Revision, startup.Config.Profile.Quality, startup.Config.Limits.MaxOutputTokens)
			}
			events := contractEvents(t, h)
			if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
				t.Fatalf("rollback left config_applied: %s", applied[0].Detail)
			}
			failed := contractEventsOfKind(events, "config_apply_failed")
			if len(failed) != 1 {
				t.Fatalf("config_apply_failed events = %d, want 1", len(failed))
			}
			doc := contractDecode(t, failed[0])
			if doc.Stage != mode || doc.Committed || doc.Persisted || doc.Completed != true {
				t.Fatalf("failed document = %+v", doc)
			}
		})
	}
}

// TestReconciliationDoesNotConfirmRevisionMismatch keeps the recovery rule
// exact: a pending attempt is confirmed only when the committed file carries
// both its attempt id and its target revision. A file advanced to another
// revision (even with the same attempt id) is not confirmed; the attempt
// closes as interrupted while the file's configuration stays effective.
func TestReconciliationDoesNotConfirmRevisionMismatch(t *testing.T) {
	dir := t.TempDir()
	filePath, dbPath := filepath.Join(dir, "overrides.json"), filepath.Join(dir, "worker.db")
	raw := `{"version":1,"revision":2,"attempt_id":"att-mismatch","updated_at":"2026-12-15T12:00:00Z","updated_by":"foreign-writer","overrides":{` +
		`"WORKER_PROFILE_QUALITY":"high","WORKER_MAX_OUTPUT_TOKENS":"1024"}}` + "\n"
	if err := os.WriteFile(filePath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	led, err := ledger.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	started := applyAudit{
		AttemptID: "att-mismatch", State: attemptStateStarted, Kind: "config_update",
		BaseRevision: 0, FileRevision: 0, TargetRevision: 1, Revision: 0,
		Changes: map[string]string{"WORKER_PROFILE_QUALITY": "WORKER_PROFILE_QUALITY: standard -> high"},
	}
	detail, err := json.Marshal(started)
	if err != nil {
		t.Fatal(err)
	}
	if err := led.RecordEvent(context.Background(), ledger.EventInput{
		Kind: ledger.EventConfigApplyStarted, Client: "tester", Action: "config_update",
		Target: "configuration", Detail: string(detail),
	}); err != nil {
		t.Fatal(err)
	}
	if err := led.Close(); err != nil {
		t.Fatal(err)
	}
	fresh := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	if fresh.service.revision != 2 || fresh.service.effective.Profile.Quality != "high" ||
		fresh.service.effective.Limits.MaxOutputTokens != 1024 {
		t.Fatalf("file state not effective: revision=%d quality=%q max=%d",
			fresh.service.revision, fresh.service.effective.Profile.Quality, fresh.service.effective.Limits.MaxOutputTokens)
	}
	events := contractEvents(t, fresh)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("mismatched revision was confirmed as applied: %s", applied[0].Detail)
	}
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(failed) != 1 {
		t.Fatalf("config_apply_failed events = %d, want 1", len(failed))
	}
	doc := contractDecode(t, failed[0])
	if doc.AttemptID != "att-mismatch" || doc.Committed || !doc.Completed || doc.Persisted ||
		doc.Stage != "interrupted" || doc.Revision != 2 || doc.FileRevision != 2 || doc.TargetRevision != 1 ||
		!strings.Contains(doc.Error, "does not match") {
		t.Fatalf("failed document = %+v", doc)
	}
	// Idempotent: a second restart appends nothing.
	_ = fresh.db.Close()
	again := newHarnessAt(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"}, filePath, dbPath)
	events = contractEvents(t, again)
	if len(contractEventsOfKind(events, "config_applied")) != 0 ||
		len(contractEventsOfKind(events, "config_apply_failed")) != 1 {
		t.Fatalf("second restart changed the trail: %+v", events)
	}
}
