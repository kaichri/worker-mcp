package ledger_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/ledger"
)

// buildV2Database creates a schema v2 database with one finished order, the
// shape a v0.0.5 or Phase-1 deployment leaves behind.
func buildV2Database(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	statements := []string{
		`CREATE TABLE schema_version (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		`INSERT INTO schema_version VALUES (2, '2026-12-13T00:00:00Z')`,
		ledgerSchemaV1Statements,
		`ALTER TABLE attempts ADD COLUMN bound_credits INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE attempts ADD COLUMN reported_credits INTEGER`,
		`ALTER TABLE attempts ADD COLUMN credits_source TEXT`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("schema setup: %v", err)
		}
	}
	seed := []string{
		`INSERT INTO requests(id, client, request_id, fingerprint, profile, data_class, cloud_allowed,
			status, created_at, updated_at)
		 VALUES (1, 'codex', 'req-v2', 'fp', 'default', 'synthetic', 0, 'completed',
			'2026-12-13T10:00:00Z', '2026-12-13T10:00:05Z')`,
		`INSERT INTO attempts(id, request_pk, attempt_no, provider, requested_model, actual_model,
			state, bound_nano, reported_nano, cost_source, input_tokens, output_tokens,
			error_code, error_scope, overrun, sent_at, finished_at, duration_ms, result_json)
		 VALUES (1, 1, 1, 'mock', 'mock-model', 'mock-model', 'booked', 1000000, 400000,
			'reported', 100, 40, NULL, NULL, 0, '2026-12-13T10:00:01Z', '2026-12-13T10:00:05Z', 4000, '{"status":"ok"}')`,
		`INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
		 VALUES (1, '2026-12', 'nano_usd', 400000, 'booked', '2026-12-13T10:00:00Z', '2026-12-13T10:00:05Z')`,
		`INSERT INTO route_blocks(provider, model, reason, active, created_at)
		 VALUES ('mock', 'blocked-model', 'test block', 1, '2026-12-13T09:00:00Z')`,
	}
	for _, stmt := range seed {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

const ledgerSchemaV1Statements = `
CREATE TABLE requests (
	id INTEGER PRIMARY KEY,
	client TEXT NOT NULL,
	request_id TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	profile TEXT NOT NULL,
	data_class TEXT NOT NULL,
	cloud_allowed INTEGER NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(client, request_id)
);
CREATE TABLE attempts (
	id INTEGER PRIMARY KEY,
	request_pk INTEGER NOT NULL REFERENCES requests(id),
	attempt_no INTEGER NOT NULL,
	provider TEXT NOT NULL,
	requested_model TEXT NOT NULL,
	actual_model TEXT,
	subprovider TEXT,
	state TEXT NOT NULL,
	bound_nano INTEGER NOT NULL,
	reported_nano INTEGER,
	cost_source TEXT,
	input_tokens INTEGER,
	output_tokens INTEGER,
	error_code TEXT,
	error_scope TEXT,
	overrun INTEGER NOT NULL DEFAULT 0,
	sent_at TEXT,
	finished_at TEXT,
	duration_ms INTEGER,
	result_json TEXT,
	UNIQUE(request_pk, attempt_no)
);
CREATE TABLE reservations (
	id INTEGER PRIMARY KEY,
	attempt_pk INTEGER NOT NULL REFERENCES attempts(id),
	window TEXT NOT NULL,
	unit TEXT NOT NULL,
	amount INTEGER NOT NULL,
	state TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(attempt_pk, window)
);
CREATE TABLE route_blocks (
	id INTEGER PRIMARY KEY,
	provider TEXT NOT NULL,
	model TEXT NOT NULL,
	reason TEXT NOT NULL,
	active INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
`

func TestV2ToV3MigrationKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	buildV2Database(t, path)
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("migrating open failed: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	if v, err := db.SchemaVersion(ctx); err != nil || v != 3 {
		t.Fatalf("schema version %d, want 3 (%v)", v, err)
	}
	stats, err := db.UsageStats(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Orders != 1 || stats.Completed != 1 {
		t.Fatalf("orders %+v", stats)
	}
	if len(stats.Providers) != 1 {
		t.Fatalf("providers %+v", stats.Providers)
	}
	p := stats.Providers[0]
	if p.Provider != "mock" || p.Model != "mock-model" || p.Attempts != 1 || p.Completed != 1 {
		t.Fatalf("provider aggregate %+v", p)
	}
	// The historical consumption is unchanged.
	if p.InputTokens != 100 || p.OutputTokens != 40 {
		t.Fatalf("tokens %+v", p)
	}
	if p.ReportedNano != 400000 || p.BoundNano != 1000000 {
		t.Fatalf("cost %+v", p)
	}
	// The new columns are unknown for migrated rows, never zero.
	if p.ReasoningUnknown != 1 {
		t.Fatalf("reasoning unknown %d, want 1", p.ReasoningUnknown)
	}
	if p.FinishedZero != 0 {
		t.Fatalf("migrated rows lost their duration: unknown=%d", p.FinishedZero)
	}
	// The result text of the migrated attempt stays behind the history wall.
	orders, err := db.History(ctx, ledger.HistoryOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 1 || orders[0].RequestID != "req-v2" || orders[0].Result != "" {
		t.Fatalf("history %+v", orders)
	}
	withResult, err := db.History(ctx, ledger.HistoryOptions{RequestID: "req-v2", IncludeResult: true})
	if err != nil {
		t.Fatal(err)
	}
	if withResult[0].Result != `{"status":"ok"}` {
		t.Fatalf("stored result %q", withResult[0].Result)
	}
	// The active block survived the migration.
	blocks, err := db.ActiveBlocks(ctx)
	if err != nil || len(blocks) != 1 || blocks[0].Model != "blocked-model" {
		t.Fatalf("blocks %+v (%v)", blocks, err)
	}
	// The event table exists and accepts records.
	if err := db.RecordEvent(ctx, ledger.EventInput{Kind: ledger.EventAudit, Client: "t",
		Action: "migration", Target: "test", Detail: "{}"}); err != nil {
		t.Fatalf("event table: %v", err)
	}
}

func TestReasoningTokensAndTruncationAreAggregated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	outcome, err := db.Reserve(ctx, ledger.ReserveInput{
		Client: "codex", RequestID: "r-1", Fingerprint: "f", Profile: "default",
		DataClass: "synthetic", Provider: "mock", RequestedModel: "m",
		BoundNano: 1000, RequestLimitNano: 5000, MonthWindow: "2099-01",
		MonthLimitNano: 50000, Now: now,
	})
	if err != nil || outcome.Duplicate {
		t.Fatalf("reserve %+v (%v)", outcome, err)
	}
	reasoning := int64(7)
	if err := db.Settle(ctx, ledger.SettleInput{
		AttemptPK: outcome.AttemptPK, State: ledger.StateBooked,
		ReportedNano: ptr(300), InputTokens: ptr(11), OutputTokens: ptr(20),
		ReasoningTokens: &reasoning, FinishReason: "length",
		DurationMS: 1234, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	stats, err := db.UsageStats(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Providers) != 1 {
		t.Fatalf("providers %+v", stats.Providers)
	}
	p := stats.Providers[0]
	if p.ReasoningTokens != 7 || p.ReasoningUnknown != 0 {
		t.Fatalf("reasoning %+v", p)
	}
	if p.Truncated != 1 {
		t.Fatalf("truncated %+v", p)
	}
	if p.DurationMSAvg != 1234 || p.DurationMSMax != 1234 {
		t.Fatalf("duration %+v", p)
	}
}

func TestHistoryFiltersAndPagination(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	for i, client := range []string{"codex", "codex", "reader"} {
		outcome, err := db.Reserve(ctx, ledger.ReserveInput{
			Client: client, RequestID: string(rune('a' + i)), Fingerprint: "f",
			Profile: "default", DataClass: "synthetic", Provider: "mock", RequestedModel: "m",
			BoundNano: 1000, RequestLimitNano: 5000, MonthWindow: "2099-01",
			MonthLimitNano: 500000, Now: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Settle(ctx, ledger.SettleInput{
			AttemptPK: outcome.AttemptPK, State: ledger.StateBooked,
			ReportedNano: ptr(100), DurationMS: 10, Now: now,
			Response: `{"status":"ok","request_id":"` + string(rune('a'+i)) + `"}`,
		}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := db.History(ctx, ledger.HistoryOptions{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("orders %d", len(all))
	}
	byClient, err := db.History(ctx, ledger.HistoryOptions{Client: "codex", Limit: 100})
	if err != nil || len(byClient) != 2 {
		t.Fatalf("client filter %d (%v)", len(byClient), err)
	}
	firstTwo, err := db.History(ctx, ledger.HistoryOptions{Limit: 2})
	if err != nil || len(firstTwo) != 2 {
		t.Fatalf("pagination %d (%v)", len(firstTwo), err)
	}
	if firstTwo[0].RequestID != "c" || firstTwo[1].RequestID != "b" {
		t.Fatalf("newest first: %v, %v", firstTwo[0].RequestID, firstTwo[1].RequestID)
	}
	// A list query never carries results, a single lookup does when asked.
	for _, o := range firstTwo {
		if o.Result != "" {
			t.Fatal("list query returned result text")
		}
	}
	single, err := db.History(ctx, ledger.HistoryOptions{RequestID: "a", IncludeResult: true})
	if err != nil || len(single) != 1 || single[0].Result == "" {
		t.Fatalf("single lookup %+v (%v)", single, err)
	}
}

func ptr(v int64) *int64 { return &v }

func seedBookedV3(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	db, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	out, err := db.Reserve(ctx, ledger.ReserveInput{
		Client: "codex", RequestID: "r-v3", Fingerprint: "f", Profile: "default",
		DataClass: "synthetic", CloudAllowed: true, Provider: "mock", RequestedModel: "mock-model",
		BoundNano: 1000, RequestLimitNano: 5000, MonthWindow: "2026-12",
		MonthLimitNano: 50000, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Settle(ctx, ledger.SettleInput{
		AttemptPK: out.AttemptPK, State: ledger.StateBooked, ReportedNano: ptr(400),
		InputTokens: ptr(10), OutputTokens: ptr(20), FinishReason: "stop",
		DurationMS: 12, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordEvent(ctx, ledger.EventInput{Kind: ledger.EventAudit, Client: "t",
		Action: "downgrade", Target: "test", Detail: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDowngradeToV2IsVerifiedBackedUpLosslessAndRepeatable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.db")
	seedBookedV3(t, path)
	ctx := context.Background()
	backup := filepath.Join(t.TempDir(), "pre-downgrade.backup")
	report, err := ledger.Downgrade(ctx, path, backup)
	if err != nil {
		t.Fatalf("downgrade: %v", err)
	}
	if !report.Changed || report.SchemaVersion != 2 || report.Blocks != 0 {
		t.Fatalf("report %+v", report)
	}
	if report.Requests != 1 || report.Attempts != 1 || report.Reservations == 0 || report.Events != 1 {
		t.Fatalf("counts lost on downgrade: %+v", report)
	}
	if report.Backup != backup {
		t.Fatalf("backup path %q", report.Backup)
	}
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var storedVersion int
	if err := raw.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&storedVersion); err != nil {
		t.Fatal(err)
	}
	if storedVersion != 2 {
		t.Fatalf("stored version %d, want 2", storedVersion)
	}
	// Every v2 query the old binary runs still sees the booked row.
	var provider string
	if err := raw.QueryRow(`SELECT provider FROM attempts WHERE id = 1`).Scan(&provider); err != nil {
		t.Fatal(err)
	}
	if provider != "mock" {
		t.Fatalf("provider %q", provider)
	}
	var boundUSD, reportedUSD int64
	if err := raw.QueryRow(`SELECT bound_nano, reported_nano FROM attempts WHERE id = 1`).Scan(&boundUSD, &reportedUSD); err != nil {
		t.Fatal(err)
	}
	if boundUSD != 1000 || reportedUSD != 400 {
		t.Fatalf("cost %d/%d", boundUSD, reportedUSD)
	}
	var events int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("events %d (%v)", events, err)
	}
	_ = raw.Close()

	// The backup is a complete schema 3 copy.
	bdb, err := sql.Open("sqlite", "file:"+filepath.ToSlash(backup)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var backupVersion int
	var backupEvents int
	if err := bdb.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&backupVersion); err != nil {
		t.Fatal(err)
	}
	if err := bdb.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&backupEvents); err != nil {
		t.Fatal(err)
	}
	_ = bdb.Close()
	if backupVersion != 3 || backupEvents != 1 {
		t.Fatalf("backup version=%d events=%d", backupVersion, backupEvents)
	}

	// Downgrading an already schema 2 ledger is a no-op.
	again, err := ledger.Downgrade(ctx, path, "")
	if err != nil || again.Changed || again.SchemaVersion != 2 || again.Backup != "" {
		t.Fatalf("second downgrade %+v (%v)", again, err)
	}

	// Reopening with v0.0.6 upgrades again without losing the booked order or
	// the event recorded before the downgrade.
	reopened, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatalf("re-upgrade: %v", err)
	}
	defer reopened.Close()
	if v, err := reopened.SchemaVersion(ctx); err != nil || v != 3 {
		t.Fatalf("version after re-upgrade %d (%v)", v, err)
	}
	orders, err := reopened.History(ctx, ledger.HistoryOptions{Limit: 10})
	if err != nil || len(orders) != 1 || orders[0].RequestID != "r-v3" {
		t.Fatalf("orders after re-upgrade %+v (%v)", orders, err)
	}
	if err := reopened.RecordEvent(ctx, ledger.EventInput{Kind: ledger.EventAudit, Client: "t",
		Action: "re-upgrade", Target: "test", Detail: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	var totalEvents int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&totalEvents); err != nil || totalEvents != 2 {
		t.Fatalf("events after re-upgrade %d (%v)", totalEvents, err)
	}
	_ = db.Close()
}

func TestDowngradeRefusesOpenAttemptsAndUnresolvedBilling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "open.db")
	ctx := context.Background()
	db, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := db.Reserve(ctx, ledger.ReserveInput{
		Client: "codex", RequestID: "r-open", Fingerprint: "f", Profile: "default",
		DataClass: "synthetic", CloudAllowed: true, Provider: "mock", RequestedModel: "m",
		BoundNano: 1000, RequestLimitNano: 5000, MonthWindow: "2026-12",
		MonthLimitNano: 50000, Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "must-not-exist.backup")
	if _, err := ledger.Downgrade(ctx, path, backup); err == nil {
		t.Fatal("downgrade with an open reserved attempt was accepted")
	}
	if _, err := sql.Open("sqlite", "file:"+filepath.ToSlash(backup)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("refused downgrade left a backup behind")
	}
	// After releasing the unsent attempt the downgrade succeeds.
	db, err = ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Settle(ctx, ledger.SettleInput{
		AttemptPK: out.AttemptPK, State: ledger.StateReleased, Now: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	report, err := ledger.Downgrade(ctx, path, backup)
	if err != nil || !report.Changed {
		t.Fatalf("downgrade after release %+v (%v)", report, err)
	}
}

func TestDowngradeRefusesHeldBillingAndBackupCollision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.db")
	ctx := context.Background()
	db, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	out, err := db.Reserve(ctx, ledger.ReserveInput{
		Client: "codex", RequestID: "r-held", Fingerprint: "f", Profile: "default",
		DataClass: "synthetic", CloudAllowed: true, Provider: "mock", RequestedModel: "m",
		BoundNano: 1000, RequestLimitNano: 5000, MonthWindow: "2026-12",
		MonthLimitNano: 50000, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Settle(ctx, ledger.SettleInput{
		AttemptPK: out.AttemptPK, State: ledger.StateHeld, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if _, err := ledger.Downgrade(ctx, path, ""); err == nil {
		t.Fatal("downgrade with held billing was accepted")
	}
	// Resolve the held attempt, then verify a pre-existing backup path is refused
	// before the schema version changes.
	db, err = ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	// Force the held attempt into booked through the raw database.
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE attempts SET state='booked' WHERE id=?`, out.AttemptPK); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE requests SET status='completed'`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE reservations SET state='booked'`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()
	collision := filepath.Join(t.TempDir(), "exists.backup")
	if err := os.WriteFile(collision, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Downgrade(ctx, path, collision); err == nil {
		t.Fatal("downgrade overwrote an existing backup path")
	}
	check, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var version int
	if err := check.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 3 {
		t.Fatalf("schema changed despite refused backup: %d", version)
	}
}
