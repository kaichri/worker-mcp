// Contract tests of the configuration apply path: durable attempt identity,
// revision adoption, audit truth and foreign-override hygiene. The tests in
// this file deliberately speak only through the management API, the override
// file and the ledger events, so that they can also be run against the parent
// commit as counter-probes.
package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worker-mcp/internal/config"
)

// contractEvents returns every ledger event of the harness, newest first.
func contractEvents(t *testing.T, h *harness) []contractEvent {
	t.Helper()
	events, err := h.db.Events(context.Background(), "", nil, nil, 200)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]contractEvent, 0, len(events))
	for _, e := range events {
		out = append(out, contractEvent{Kind: e.Kind, Detail: e.Detail})
	}
	return out
}

type contractEvent struct {
	Kind   string
	Detail string
}

func contractEventsOfKind(events []contractEvent, kind string) []contractEvent {
	var out []contractEvent
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// contractDetail is the JSON document of a configuration attempt event.
type contractDetail struct {
	AttemptID      string            `json:"attempt_id"`
	State          string            `json:"state"`
	Committed      bool              `json:"committed"`
	Completed      bool              `json:"completed"`
	Stage          string            `json:"stage"`
	Error          string            `json:"error"`
	BaseRevision   int64             `json:"base_revision"`
	TargetRevision int64             `json:"target_revision"`
	FileRevision   int64             `json:"file_revision"`
	Revision       int64             `json:"revision"`
	Persisted      bool              `json:"persisted"`
	Recovered      bool              `json:"recovered"`
	Changes        map[string]string `json:"changes"`
	RejectedFields int               `json:"rejected_field_count"`
}

func contractDecode(t *testing.T, e contractEvent) contractDetail {
	t.Helper()
	var d contractDetail
	if err := json.Unmarshal([]byte(e.Detail), &d); err != nil {
		t.Fatalf("%s detail is not JSON: %v (%q)", e.Kind, err, e.Detail)
	}
	return d
}

// contractRawDB opens a second connection to the ledger database so a test can
// install SQLite triggers that make an audit write fail exactly like a broken
// ledger would.
func contractRawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// contractBlockEventKind makes every insert of the given audit event kind fail.
func contractBlockEventKind(t *testing.T, dbPath, kind string) {
	t.Helper()
	db := contractRawDB(t, dbPath)
	stmt := fmt.Sprintf("CREATE TRIGGER block_%s BEFORE INSERT ON events WHEN NEW.kind = '%s' BEGIN SELECT RAISE(ABORT, 'injected audit failure'); END", kind, kind)
	if _, err := db.Exec(stmt); err != nil {
		t.Fatalf("could not install audit trigger for %s: %v", kind, err)
	}
}

// TestFailedPersistenceNeverRecordsConfigApplied is the W-P1-1 counter-probe:
// a persistence failure must never leave a config_applied event behind. The
// failed attempt is documented by one config_apply_failed event that names the
// attempt, the stage, the refused changes and committed=false.
func TestFailedPersistenceNeverRecordsConfigApplied(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "2048"})
	before := h.service.ConfigGet().Limits.MaxOutputTokens
	h.service.file = newFileStore(filepath.Join(t.TempDir(), "missing", "overrides.json"))
	_, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err == nil {
		t.Fatal("an apply whose persistence failed was accepted")
	}
	if got := h.service.ConfigGet().Limits.MaxOutputTokens; got != before {
		t.Fatalf("the limit changed despite the persistence failure: %d", got)
	}
	events := contractEvents(t, h)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("a failed apply was recorded as config_applied: %q", applied[0].Detail)
	}
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(failed) != 1 {
		t.Fatalf("config_apply_failed events = %d, want 1", len(failed))
	}
	doc := contractDecode(t, failed[0])
	if doc.AttemptID == "" {
		t.Fatal("config_apply_failed carries no attempt_id")
	}
	if doc.Committed || doc.Stage != "persistence" || doc.Completed != true || doc.Persisted {
		t.Fatalf("failed attempt document = %+v", doc)
	}
	if doc.Changes["WORKER_MAX_OUTPUT_TOKENS"] == "" {
		t.Fatalf("config_apply_failed carries no change set: %+v", doc)
	}
	if doc.Revision != 0 || doc.TargetRevision != 1 {
		t.Fatalf("failed attempt revisions: revision=%d target=%d, want 0 and 1", doc.Revision, doc.TargetRevision)
	}
}

// TestBlockedFailureAuditLeavesNoAppliedEvent is the W-P1-1 compensation
// counter-probe: when the failure audit write itself is blocked, the trail must
// still never present the failed change as applied. The durable intent event
// remains for startup reconciliation.
func TestBlockedFailureAuditLeavesNoAppliedEvent(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "2048"})
	contractBlockEventKind(t, h.db.Path(), "config_apply_failed")
	h.service.file = newFileStore(filepath.Join(t.TempDir(), "missing", "overrides.json"))
	if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, ""); err == nil {
		t.Fatal("an apply whose persistence failed was accepted")
	}
	if got := h.service.ConfigGet().Limits.MaxOutputTokens; got != 2048 {
		t.Fatalf("the limit changed despite the persistence failure: %d", got)
	}
	events := contractEvents(t, h)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("a failed apply was recorded as config_applied: %q", applied[0].Detail)
	}
	if started := contractEventsOfKind(events, "config_apply_started"); len(started) != 1 {
		t.Fatalf("durable intent events = %d, want 1", len(started))
	}
}

// TestFailedAttemptDoesNotConsumeRevisionOrReuseAttemptID covers the W-P1-2
// attempt/revision separation: the failed attempt and the following successful
// attempt have distinct attempt ids, the failed attempt does not consume the
// configuration revision, and the successful attempt writes the committed
// revision reported by the response, the file and ConfigGet.
func TestFailedAttemptDoesNotConsumeRevisionOrReuseAttemptID(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "2048"})
	good := h.service.file
	h.service.file = newFileStore(filepath.Join(t.TempDir(), "missing", "overrides.json"))
	if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, ""); err == nil {
		t.Fatal("the persistence failure was accepted")
	}
	h.service.file = good
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err != nil {
		t.Fatalf("the retry failed: %v", err)
	}
	events := contractEvents(t, h)
	applied := contractEventsOfKind(events, "config_applied")
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(applied) != 1 || len(failed) != 1 {
		t.Fatalf("config_applied=%d config_apply_failed=%d, want 1 and 1", len(applied), len(failed))
	}
	a, f := contractDecode(t, applied[0]), contractDecode(t, failed[0])
	if a.AttemptID == "" || f.AttemptID == "" || a.AttemptID == f.AttemptID {
		t.Fatalf("attempt ids not distinct: applied=%q failed=%q", a.AttemptID, f.AttemptID)
	}
	if !a.Committed || !a.Completed || a.Revision != 1 {
		t.Fatalf("applied document = %+v", a)
	}
	if f.Committed || f.Completed != true || f.Revision != 0 {
		t.Fatalf("failed document = %+v", f)
	}
	if resp.Revision != 1 {
		t.Fatalf("response revision=%d, audit revision=%d", resp.Revision, a.Revision)
	}
	view := h.service.ConfigGet()
	if view.Revision != 1 {
		t.Fatalf("ConfigGet revision = %d, want 1", view.Revision)
	}
	onDisk, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Revision != 1 {
		t.Fatalf("file revision = %d, want 1", onDisk.Revision)
	}
}

// TestForeignFileRevisionAndDynamicDiffAreAdopted covers the W-P1-2/W-P1-3
// foreign-file counter-probe: a valid foreign override is carried forward, its
// revision becomes the concurrency base, the committed revision is reported
// consistently by response, audit, ConfigGet and the file, and the foreign
// dynamic change appears in the audit diff.
func TestForeignFileRevisionAndDynamicDiffAreAdopted(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	foreign := `{"version":1,"revision":7,"updated_at":"2026-12-15T10:00:00Z","updated_by":"foreign-writer",` +
		`"overrides":{"WORKER_PROFILE_QUALITY":"high"}}` + "\n"
	if err := os.WriteFile(h.file, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	if view := h.service.ConfigGet(); view.UpdatedBy != "" {
		t.Fatalf("ConfigGet mixed the running revision with foreign file metadata: updated_by=%q", view.UpdatedBy)
	}
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err != nil {
		t.Fatalf("apply over a foreign file failed: %v", err)
	}
	if resp.Revision != 8 {
		t.Fatalf("response revision = %d, want 8", resp.Revision)
	}
	onDisk, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Revision != 8 {
		t.Fatalf("file revision = %d, want 8", onDisk.Revision)
	}
	if onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" || onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" {
		t.Fatalf("file overrides = %v", onDisk.Overrides)
	}
	if got := h.service.ConfigGet().Revision; got != 8 {
		t.Fatalf("ConfigGet revision = %d, want 8", got)
	}
	if view := h.service.ConfigGet(); view.UpdatedBy != "tester" || view.UpdatedAt == "" {
		t.Fatalf("ConfigGet metadata after the apply: updated_by=%q updated_at=%q", view.UpdatedBy, view.UpdatedAt)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("foreign dynamic override not adopted: quality=%q", got)
	}
	applied := contractEventsOfKind(contractEvents(t, h), "config_applied")
	if len(applied) != 1 {
		t.Fatalf("config_applied events = %d, want 1", len(applied))
	}
	doc := contractDecode(t, applied[0])
	if doc.Revision != 8 || !doc.Committed || !doc.Completed || doc.AttemptID == "" || !doc.Persisted {
		t.Fatalf("applied document = %+v", doc)
	}
	if doc.Changes["WORKER_PROFILE_QUALITY"] == "" {
		t.Fatalf("foreign dynamic change missing from the audit diff: %+v", doc.Changes)
	}
	if doc.Changes["WORKER_MAX_OUTPUT_TOKENS"] == "" {
		t.Fatalf("patched change missing from the audit diff: %+v", doc.Changes)
	}
	// The same configuration must be loadable at the next start.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = h.file
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("the file written by the apply is not startable: %v", err)
	}
	if startup.Revision != 8 || startup.Config.Profile.Quality != "high" {
		t.Fatalf("startup revision=%d quality=%q", startup.Revision, startup.Config.Profile.Quality)
	}
}

// TestForeignInvalidAndConfidentialFieldsAreFiltered covers the W-P1-3
// counter-probe: unknown, restart-required and secret foreign keys are neither
// adopted, persisted nor exposed by ConfigGet or the audit trail, and the file
// left behind remains startable. A valid foreign dynamic override is kept.
func TestForeignInvalidAndConfidentialFieldsAreFiltered(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	const secret = "sk-lead-secret"
	foreign := `{"version":1,"revision":7,"updated_at":"2026-12-15T10:00:00Z","updated_by":"foreign-writer","overrides":{` +
		`"WORKER_PROFILE_QUALITY":"high",` +
		`"WORKER_OR_API_KEY":"sk-lead-secret",` +
		`"WORKER_TOKENS":"evil|token",` +
		`"WORKER_NOT_A_FIELD":"x"}}` + "\n"
	if err := os.WriteFile(h.file, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err != nil {
		t.Fatalf("apply over a foreign file with invalid keys failed: %v", err)
	}
	if resp.Revision != 8 {
		t.Fatalf("response revision = %d, want 8", resp.Revision)
	}
	// The secret must not be visible in any management view.
	viewJSON := marshal(t, h.service.ConfigGet())
	if strings.Contains(viewJSON, secret) {
		t.Fatalf("ConfigGet exposes the foreign secret: %s", viewJSON)
	}
	if strings.Contains(viewJSON, "WORKER_OR_API_KEY") || strings.Contains(viewJSON, "WORKER_TOKENS") {
		t.Fatalf("ConfigGet exposes a restart/secret field: %s", viewJSON)
	}
	// The secret and invalid keys must not survive in the persisted file.
	raw, err := os.ReadFile(h.file)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{secret, "WORKER_OR_API_KEY", "WORKER_TOKENS", "WORKER_NOT_A_FIELD"} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("persisted file still contains %q: %s", banned, raw)
		}
	}
	// The valid foreign dynamic override survived, the patch was applied.
	onDisk, err := newFileStore(h.file).load()
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Overrides["WORKER_PROFILE_QUALITY"] != "high" || onDisk.Overrides["WORKER_MAX_OUTPUT_TOKENS"] != "1024" {
		t.Fatalf("file overrides = %v", onDisk.Overrides)
	}
	if len(onDisk.Overrides) != 2 {
		t.Fatalf("unexpected leftover overrides: %v", onDisk.Overrides)
	}
	// The audit trail names rejected fields but never carries the secret value.
	applied := contractEventsOfKind(contractEvents(t, h), "config_applied")
	if len(applied) != 1 {
		t.Fatalf("config_applied events = %d, want 1", len(applied))
	}
	doc := contractDecode(t, applied[0])
	if strings.Contains(applied[0].Detail, secret) {
		t.Fatalf("audit detail carries the secret: %s", applied[0].Detail)
	}
	if doc.Changes["WORKER_PROFILE_QUALITY"] == "" {
		t.Fatalf("adopted foreign change missing from the audit diff: %+v", doc.Changes)
	}
	if doc.RejectedFields != 3 {
		t.Fatalf("rejected_field_count = %d, want 3", doc.RejectedFields)
	}
	// Neither the secret value nor an invalid key name may be echoed in the
	// tool response or the audit trail.
	respJSON := marshal(t, resp)
	for _, banned := range []string{secret, "WORKER_OR_API_KEY", "WORKER_TOKENS", "WORKER_NOT_A_FIELD"} {
		if strings.Contains(strings.ToLower(applied[0].Detail), strings.ToLower(banned)) {
			t.Fatalf("audit detail echoes %q: %s", banned, applied[0].Detail)
		}
		if strings.Contains(strings.ToLower(respJSON), strings.ToLower(banned)) {
			t.Fatalf("update response echoes %q: %s", banned, respJSON)
		}
	}
	// The next start must accept the cleaned file.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = h.file
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("the cleaned override file is not startable: %v", err)
	}
	if startup.Revision != 8 || startup.Config.Profile.Quality != "high" || startup.Config.Limits.MaxOutputTokens != 1024 {
		t.Fatalf("startup revision=%d quality=%q max=%d", startup.Revision, startup.Config.Profile.Quality, startup.Config.Limits.MaxOutputTokens)
	}
}

// TestBlockedAppliedAuditRollsBackTheAttempt covers the failed audit write at
// the commit boundary: persistence and the runtime swap already happened, the
// completion audit write fails, so the apply rolls both back and leaves only
// the intent plus a failed attempt with stage audit.
func TestBlockedAppliedAuditRollsBackTheAttempt(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	contractBlockEventKind(t, h.db.Path(), "config_applied")
	before := h.service.effective.Profile.Quality
	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, "")
	if err == nil {
		t.Fatalf("an apply whose completion audit was blocked was accepted: %+v", resp)
	}
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeAuditFailed {
		t.Fatalf("err = %v, want %s", err, CodeAuditFailed)
	}
	if got := h.service.effective.Profile.Quality; got != before {
		t.Fatalf("runtime changed despite the blocked completion audit: %q", got)
	}
	if h.service.revision != 0 {
		t.Fatalf("revision moved despite the blocked completion audit: %d", h.service.revision)
	}
	if _, err := os.Stat(h.file); err == nil {
		raw, _ := os.ReadFile(h.file)
		if len(strings.TrimSpace(string(raw))) > 0 {
			t.Fatalf("the override file was not rolled back: %s", raw)
		}
	}
	events := contractEvents(t, h)
	if applied := contractEventsOfKind(events, "config_applied"); len(applied) != 0 {
		t.Fatalf("blocked apply produced config_applied: %q", applied[0].Detail)
	}
	started := contractEventsOfKind(events, "config_apply_started")
	failed := contractEventsOfKind(events, "config_apply_failed")
	if len(started) != 1 || len(failed) != 1 {
		t.Fatalf("started=%d failed=%d, want 1 and 1", len(started), len(failed))
	}
	doc := contractDecode(t, failed[0])
	if doc.Stage != "audit" || doc.Committed || !doc.Completed {
		t.Fatalf("failed document = %+v", doc)
	}
	// The cleaned/rolled-back file stays startable.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = h.file
	if _, err := LoadStartup(cfg, get); err != nil {
		t.Fatalf("the rolled-back override file is not startable: %v", err)
	}
}

// TestForeignRevisionRegressionIsRefused keeps the committed revision
// monotonic: a file that went backwards behind the running revision is not
// silently overwritten with a diverging revision.
func TestForeignRevisionRegressionIsRefused(t *testing.T) {
	h := newHarness(t, map[string]string{"WORKER_PROFILE_QUALITY": "standard"})
	if _, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, ""); err != nil {
		t.Fatal(err)
	}
	// An external writer replaces the file with an older revision.
	older := `{"version":1,"revision":0,"updated_at":"2026-12-15T09:00:00Z","updated_by":"foreign-writer",` +
		`"overrides":{"WORKER_PROFILE_QUALITY":"low"}}` + "\n"
	if err := os.WriteFile(h.file, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "1024"}, "")
	if err == nil {
		t.Fatal("an older foreign revision was accepted and overwritten")
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("runtime changed on a refused regression: %q", got)
	}
	if h.service.revision != 1 {
		t.Fatalf("revision moved on a refused regression: %d", h.service.revision)
	}
}
