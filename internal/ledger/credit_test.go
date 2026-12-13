package ledger

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func creditInput(requestID, fingerprint string, credits int64) ReserveInput {
	in := reserveInput(requestID, fingerprint)
	in.Provider = "qoder"
	in.RequestedModel = "qoder-model"
	in.BoundNano = 0
	in.BoundNanoCredits = credits
	in.RequestLimitNanoCredits = 2_000_000_000
	in.MonthLimitNanoCredits = 2_000_000_000
	return in
}

func TestReserveBindsBothUnitsIndependently(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	in := reserveInput("r-1", "fp-1")
	in.BoundNanoCredits = 500_000_000
	in.RequestLimitNanoCredits = 1_000_000_000
	in.MonthLimitNanoCredits = 2_000_000_000

	out, err := l.Reserve(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.AttemptPK == 0 || out.RequestLimitCredits || out.MonthExceededCredits {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	usd, err := l.MonthBooked(ctx, testWindow)
	if err != nil || usd != in.BoundNano {
		t.Fatalf("usd bound = %d, want %d, err %v", usd, in.BoundNano, err)
	}
	credits, err := l.MonthBookedCredits(ctx, testWindow)
	if err != nil || credits != in.BoundNanoCredits {
		t.Fatalf("credit bound = %d, want %d, err %v", credits, in.BoundNanoCredits, err)
	}
	summary, err := l.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.BoundByWindow[testWindow] != in.BoundNano ||
		summary.BoundCreditsByWindow[testWindow] != in.BoundNanoCredits {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestReserveEnforcesCreditLimits(t *testing.T) {
	l := open(t)
	ctx := context.Background()

	overRequest := creditInput("r-1", "fp-1", 3_000_000_000)
	out, err := l.Reserve(ctx, overRequest)
	if err != nil {
		t.Fatal(err)
	}
	if !out.RequestLimitCredits || out.AttemptPK != 0 {
		t.Fatalf("credit request limit not enforced: %+v", out)
	}

	if _, err := l.Reserve(ctx, creditInput("r-2", "fp-2", 1_500_000_000)); err != nil {
		t.Fatal(err)
	}
	overMonth := creditInput("r-3", "fp-3", 600_000_000)
	out, err = l.Reserve(ctx, overMonth)
	if err != nil {
		t.Fatal(err)
	}
	if !out.MonthExceededCredits || out.AttemptPK != 0 {
		t.Fatalf("credit month limit not enforced: %+v", out)
	}
	credits, err := l.MonthBookedCredits(ctx, testWindow)
	if err != nil || credits != 1_500_000_000 {
		t.Fatalf("rejected credit reservation must not bind: %d, err %v", credits, err)
	}
	if usd, err := l.MonthBooked(ctx, testWindow); err != nil || usd != 0 {
		t.Fatalf("credits must not consume the USD budget: %d, err %v", usd, err)
	}
}

func TestUnitsAreNeverConverted(t *testing.T) {
	l := open(t)
	ctx := context.Background()

	credit, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 1_900_000_000))
	if err != nil || credit.AttemptPK == 0 {
		t.Fatalf("credit order rejected: %+v, err %v", credit, err)
	}
	usd, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil || usd.AttemptPK == 0 {
		t.Fatalf("a USD order must not be blocked by credit consumption: %+v, err %v", usd, err)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Fatalf("usd booked = %d, err %v", booked, err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != 1_900_000_000 {
		t.Fatalf("credits booked = %d, err %v", booked, err)
	}
}

func TestSettleBookedNeedsAReportedAmountPerBoundUnit(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_001, 0)

	creditOnly, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	usd := int64(10)
	if err := l.Settle(ctx, SettleInput{AttemptPK: creditOnly.AttemptPK, State: StateBooked,
		ReportedNano: &usd, CostSource: "reported", Now: now}); err == nil {
		t.Error("a booked credit attempt without a reported credit amount was accepted")
	}

	both, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: both.AttemptPK, State: StateBooked,
		ReportedNanoCredits: int64Ptr(1), CreditsSource: "reported", Now: now}); err == nil {
		t.Error("a booked USD attempt without a reported USD amount was accepted")
	}

	reportedCredits := int64(120_000_000)
	if err := l.Settle(ctx, SettleInput{AttemptPK: creditOnly.AttemptPK, State: StateBooked,
		ReportedNanoCredits: &reportedCredits, CreditsSource: "reported", Now: now}); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != reportedCredits {
		t.Fatalf("credits booked = %d, want %d, err %v", booked, reportedCredits, err)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Fatalf("a credit order must not change the USD window: %d, err %v", booked, err)
	}

	reportedUSD := int64(250_000)
	if err := l.Settle(ctx, SettleInput{AttemptPK: both.AttemptPK, State: StateBooked,
		ReportedNano: &reportedUSD, CostSource: "reported", Now: now}); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != reportedUSD {
		t.Fatalf("usd booked = %d, want %d, err %v", booked, reportedUSD, err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != reportedCredits {
		t.Fatalf("a USD order must not change the credit booking: %d, err %v", booked, err)
	}
}

func TestSettleHeldKeepsAndReleasedFreesBothUnits(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_001, 0)

	held, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, held.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: held.AttemptPK, State: StateHeld,
		ErrorCode: "PROVIDER_TIMEOUT", Now: now}); err != nil {
		t.Fatal(err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != 500_000_000 {
		t.Fatalf("an unknown consumption must keep the reservation: %d, err %v", booked, err)
	}

	released, err := l.Reserve(ctx, creditInput("r-2", "fp-2", 400_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: released.AttemptPK, State: StateReleased,
		ErrorCode: "PROVIDER_UNAVAILABLE", Now: now}); err != nil {
		t.Fatal(err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != 500_000_000 {
		t.Fatalf("a released attempt must free its credit reservation: %d, err %v", booked, err)
	}
}

func TestSettleKeepsTheRequestFailedWhenCreditsWereBooked(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_001, 0)
	out, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	reported := int64(120_000_000)
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateBooked,
		ReportedNanoCredits: &reported, CreditsSource: "reported", ErrorCode: "PROVIDER_MODEL_MISMATCH",
		RequestStatus: RequestFailed, Now: now}); err != nil {
		t.Fatal(err)
	}
	if state, err := l.AttemptState(ctx, out.AttemptPK); err != nil || state != StateBooked {
		t.Fatalf("attempt state = %q, err %v", state, err)
	}
	var status string
	if err := l.db.QueryRowContext(ctx, `SELECT status FROM requests WHERE id = ?`,
		out.RequestPK).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != RequestFailed {
		t.Fatalf("request status = %q, want %q", status, RequestFailed)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != reported {
		t.Fatalf("credits booked = %d, want %d, err %v", booked, reported, err)
	}
}

func TestRecoverKeepsCreditReservationsOfSentAttempts(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_001, 0)

	unsent, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 300_000_000))
	if err != nil {
		t.Fatal(err)
	}
	sent, err := l.Reserve(ctx, creditInput("r-2", "fp-2", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, sent.AttemptPK, now); err != nil {
		t.Fatal(err)
	}

	report, err := l.Recover(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Released != 1 || report.Held != 1 {
		t.Fatalf("unexpected recovery report: %+v", report)
	}
	if state, _ := l.AttemptState(ctx, unsent.AttemptPK); state != StateReleased {
		t.Errorf("unsent attempt state = %q", state)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != 500_000_000 {
		t.Fatalf("only the sent credit reservation may stay bound: %d, err %v", booked, err)
	}
}

func TestBackupRestoreKeepsTheCreditUnit(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_002, 0)
	out, err := l.Reserve(ctx, creditInput("r-1", "fp-1", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	reported := int64(120_000_000)
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateBooked,
		ReportedNanoCredits: &reported, CreditsSource: "reported", Response: `{"status":"ok"}`,
		Now: now}); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "backup.sqlite3")
	if err := l.Backup(ctx, dest); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()

	summary, err := restored.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Integrity != "ok" || summary.SchemaVersion != SchemaVersion {
		t.Fatalf("restored summary = %+v", summary)
	}
	if summary.BoundCreditsByWindow[testWindow] != reported {
		t.Fatalf("restored credit booking = %d, want %d", summary.BoundCreditsByWindow[testWindow], reported)
	}
	if summary.BoundByWindow[testWindow] != 0 {
		t.Fatalf("a credit booking must not appear as USD: %+v", summary.BoundByWindow)
	}
	dup, err := restored.Reserve(ctx, creditInput("r-1", "fp-1", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate || dup.Stored == nil || dup.Stored.Response != `{"status":"ok"}` {
		t.Fatalf("duplicate protection was lost by the restore: %+v", dup)
	}
}

func TestMigrationFromSchemaV1KeepsExistingBookings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	ctx := context.Background()
	stamp := time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano)
	legacyAttempt := createSchemaV1(t, path, stamp)

	l, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	defer l.Close()

	version, err := l.SchemaVersion(ctx)
	if err != nil || version != SchemaVersion {
		t.Fatalf("schema version = %d, want %d, err %v", version, SchemaVersion, err)
	}
	var applied int
	if err := l.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_version`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != SchemaVersion {
		t.Fatalf("applied schema steps = %d, want %d", applied, SchemaVersion)
	}
	if result, err := l.IntegrityCheck(ctx); err != nil || result != "ok" {
		t.Fatalf("integrity = %q, err %v", result, err)
	}

	var bound, reported, boundCredits int64
	var reportedCredits sql.NullInt64
	var source, creditsSource sql.NullString
	if err := l.db.QueryRowContext(ctx,
		`SELECT bound_nano, reported_nano, cost_source, bound_credits, reported_credits, credits_source
		 FROM attempts WHERE id = ?`, legacyAttempt).
		Scan(&bound, &reported, &source, &boundCredits, &reportedCredits, &creditsSource); err != nil {
		t.Fatalf("legacy attempt lost: %v", err)
	}
	if bound != 1_000_000 || reported != 400_000 || !source.Valid || source.String != "reported" {
		t.Fatalf("legacy booking changed: bound=%d reported=%d source=%v", bound, reported, source)
	}
	if boundCredits != 0 || reportedCredits.Valid || creditsSource.Valid {
		t.Fatalf("the credit columns must start empty: bound=%d reported=%v source=%v",
			boundCredits, reportedCredits, creditsSource)
	}

	var rows int
	if err := l.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reservations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("legacy reservations = %d, want 2", rows)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 400_000 {
		t.Fatalf("legacy usd booking = %d, err %v", booked, err)
	}
	if booked, err := l.MonthBookedCredits(ctx, testWindow); err != nil || booked != 0 {
		t.Fatalf("legacy credit booking = %d, err %v", booked, err)
	}

	// The rebuilt table allows one reservation per attempt, window and unit.
	out, err := l.Reserve(ctx, creditInput("r-new", "fp-new", 500_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if out.AttemptPK == 0 {
		t.Fatalf("a credit order after the upgrade was rejected: %+v", out)
	}
	if err := l.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM reservations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 4 {
		t.Fatalf("reservations after a credit order = %d, want 4", rows)
	}

	legacy := reserveInput("legacy-1", "fp-legacy")
	dup, err := l.Reserve(ctx, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate || dup.Stored == nil || dup.Stored.State != StateBooked {
		t.Fatalf("duplicate protection of the legacy order was lost: %+v", dup)
	}
}

func TestMigrationIsNotRepeatedOnReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	ctx := context.Background()
	createSchemaV1(t, path, time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano))

	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen after the upgrade failed: %v", err)
	}
	defer second.Close()

	var applied int
	if err := second.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_version`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != SchemaVersion {
		t.Fatalf("applied schema steps = %d, want %d", applied, SchemaVersion)
	}
	if result, err := second.IntegrityCheck(ctx); err != nil || result != "ok" {
		t.Fatalf("integrity = %q, err %v", result, err)
	}
}

// createSchemaV1 writes a database in the previous revision with one booked USD
// order and returns the attempt id.
func createSchemaV1(t *testing.T, path, stamp string) int64 {
	t.Helper()
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, schemaV1); err != nil {
		t.Fatalf("schema v1: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_version(version, applied_at) VALUES (1, ?)`,
		stamp); err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx,
		`INSERT INTO requests(client, request_id, fingerprint, profile, data_class, cloud_allowed,
		 status, created_at, updated_at) VALUES ('codex', 'legacy-1', 'fp-legacy', 'default',
		 'synthetic', 1, 'completed', ?, ?)`, stamp, stamp)
	if err != nil {
		t.Fatal(err)
	}
	requestPK, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	res, err = db.ExecContext(ctx,
		`INSERT INTO attempts(request_pk, attempt_no, provider, requested_model, state, bound_nano,
		 reported_nano, cost_source, finished_at)
		 VALUES (?, 1, 'openrouter', 'or-model', 'booked', 1000000, 400000, 'reported', ?)`,
		requestPK, stamp)
	if err != nil {
		t.Fatal(err)
	}
	attemptPK, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range []string{testWindow, "request"} {
		if _, err := db.ExecContext(ctx,
			`INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
			 VALUES (?, ?, ?, 400000, 'booked', ?, ?)`, attemptPK, window, unitNanoUSD, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	return attemptPK
}
