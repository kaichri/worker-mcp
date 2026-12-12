package ledger

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

const testWindow = "2026-12"

func open(t *testing.T) *Ledger {
	t.Helper()
	l, err := Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func reserveInput(requestID, fingerprint string) ReserveInput {
	return ReserveInput{
		Client:           "codex",
		RequestID:        requestID,
		Fingerprint:      fingerprint,
		Profile:          "default",
		DataClass:        "synthetic",
		CloudAllowed:     true,
		Provider:         "mock",
		RequestedModel:   "mock-model",
		BoundNano:        1_000_000,
		RequestLimitNano: 5_000_000,
		MonthWindow:      testWindow,
		MonthLimitNano:   10_000_000,
		Now:              time.Unix(1_700_000_000, 0).UTC(),
	}
}

func TestOpenAppliesSchemaAndDurability(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	version, err := l.SchemaVersion(ctx)
	if err != nil || version != SchemaVersion {
		t.Fatalf("schema version = %d, err %v", version, err)
	}
	mode, err := l.JournalMode(ctx)
	if err != nil || mode != "wal" {
		t.Fatalf("journal mode = %q, err %v", mode, err)
	}
	sync, err := l.Synchronous(ctx)
	if err != nil || sync != 2 {
		t.Fatalf("synchronous = %d, want 2 (FULL), err %v", sync, err)
	}
	if result, err := l.IntegrityCheck(ctx); err != nil || result != "ok" {
		t.Fatalf("integrity = %q, err %v", result, err)
	}
	if err := l.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOpenIsIdempotentAndRejectsNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	ctx := context.Background()
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer second.Close()
	version, err := second.SchemaVersion(ctx)
	if err != nil || version != SchemaVersion {
		t.Fatalf("schema version after reopen = %d, err %v", version, err)
	}
	if _, err := second.db.ExecContext(ctx, `INSERT INTO schema_version(version, applied_at) VALUES (?, ?)`,
		SchemaVersion+1, "later"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, path); err == nil {
		t.Error("a newer schema was accepted")
	}
}

func TestReserveCreatesOneAttemptAndBindsTheCost(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.Duplicate || out.Mismatch || out.RequestLimit || out.MonthExceeded || out.BlockedReason != "" {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if out.AttemptNo != 1 || out.AttemptPK == 0 {
		t.Fatalf("unexpected attempt: %+v", out)
	}
	state, err := l.AttemptState(ctx, out.AttemptPK)
	if err != nil || state != StateReserved {
		t.Fatalf("state = %q, err %v", state, err)
	}
	booked, err := l.MonthBooked(ctx, testWindow)
	if err != nil || booked != 1_000_000 {
		t.Fatalf("month booked = %d, err %v", booked, err)
	}
	if n, err := l.CountRequests(ctx); err != nil || n != 1 {
		t.Fatalf("requests = %d, err %v", n, err)
	}
}

func TestReserveDetectsDuplicateAndMismatch(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	if _, err := l.Reserve(ctx, reserveInput("r-1", "fp-1")); err != nil {
		t.Fatal(err)
	}
	dup, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate || dup.Stored == nil || dup.Stored.State != StateReserved {
		t.Fatalf("duplicate not reported: %+v", dup)
	}
	if dup.Stored.Response != "" {
		t.Errorf("stored response must be empty while in flight, got %q", dup.Stored.Response)
	}
	mismatch, err := l.Reserve(ctx, reserveInput("r-1", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if !mismatch.Mismatch || mismatch.Duplicate {
		t.Fatalf("mismatch not reported: %+v", mismatch)
	}
}

func TestReserveEnforcesRequestAndMonthLimits(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	in := reserveInput("r-1", "fp-1")
	in.BoundNano = 6_000_000
	out, err := l.Reserve(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !out.RequestLimit || out.AttemptPK != 0 {
		t.Fatalf("request limit not enforced: %+v", out)
	}

	first := reserveInput("r-2", "fp-2")
	first.BoundNano = 4_000_000
	if _, err := l.Reserve(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := reserveInput("r-3", "fp-3")
	second.BoundNano = 5_000_000
	second.MonthLimitNano = 8_000_000
	out, err = l.Reserve(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if !out.MonthExceeded || out.AttemptPK != 0 {
		t.Fatalf("month limit not enforced: %+v", out)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 4_000_000 {
		t.Fatalf("rejected reservation must not bind cost: %d, err %v", booked, err)
	}
}

func TestReserveRespectsRouteBlocks(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0).UTC()
	if err := l.Block(ctx, "mock", "mock-model", "cost overrun", now); err != nil {
		t.Fatal(err)
	}
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.BlockedReason != "cost overrun" || out.AttemptPK != 0 {
		t.Fatalf("route block not enforced: %+v", out)
	}
	cleared, err := l.Unblock(ctx, "mock", "mock-model", "prices verified", now)
	if err != nil {
		t.Fatal(err)
	}
	if cleared != 1 {
		t.Fatalf("cleared blocks = %d, want 1", cleared)
	}
	out, err = l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if out.BlockedReason != "" || out.AttemptPK == 0 {
		t.Fatalf("cleared block still active: %+v", out)
	}
}

func TestUnblockKeepsAttemptsAndRecordsTheReason(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0).UTC()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateHeld,
		ErrorCode: "PROVIDER_TIMEOUT", Now: now}); err != nil {
		t.Fatal(err)
	}
	if err := l.Block(ctx, "mock", "mock-model", "cost overrun", now); err != nil {
		t.Fatal(err)
	}
	unresolved, err := l.UnresolvedCount(ctx, "mock", "mock-model")
	if err != nil {
		t.Fatal(err)
	}
	if unresolved != 1 {
		t.Fatalf("unresolved attempts = %d, want 1", unresolved)
	}
	blocks, err := l.ActiveBlocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 || blocks[0].Reason != "cost overrun" {
		t.Fatalf("unexpected active blocks: %+v", blocks)
	}
	if _, err := l.Unblock(ctx, "mock", "mock-model", "billing clarified", now); err != nil {
		t.Fatal(err)
	}
	if state, _ := l.AttemptState(ctx, out.AttemptPK); state != StateHeld {
		t.Errorf("unblock changed the attempt state to %q", state)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Errorf("unblock changed the bound amount to %d, err %v", booked, err)
	}
	blocks, err = l.ActiveBlocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 0 {
		t.Fatalf("block still active: %+v", blocks)
	}
	var audit string
	if err := l.db.QueryRowContext(ctx,
		`SELECT reason FROM route_blocks WHERE active = 0 ORDER BY id DESC LIMIT 1`).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if audit != "unblocked: billing clarified" {
		t.Errorf("audit reason = %q", audit)
	}
}

func TestBackupWritesAConsistentCopy(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, time.Unix(1_700_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	reported := int64(300_000)
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateBooked, ReportedNano: &reported,
		CostSource: "reported", Response: `{"status":"ok"}`, Now: time.Unix(1_700_000_002, 0)}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "backup.sqlite3")
	if err := l.Backup(ctx, dest); err != nil {
		t.Fatal(err)
	}
	if err := l.Backup(ctx, dest); err == nil {
		t.Error("backup over an existing file was accepted")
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
		t.Fatalf("unexpected restored summary: %+v", summary)
	}
	if summary.Requests != 1 || summary.Attempts[StateBooked] != 1 || summary.Reservations["booked"] != 2 {
		t.Fatalf("restored counts are wrong: %+v", summary)
	}
	if summary.BoundByWindow[testWindow] != reported {
		t.Fatalf("restored booking = %d, want %d", summary.BoundByWindow[testWindow], reported)
	}
	dup, err := restored.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate || dup.Stored == nil || dup.Stored.Response != `{"status":"ok"}` {
		t.Fatalf("duplicate protection was lost by the restore: %+v", dup)
	}
}

func TestSettleBookedUsesReportedAmount(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, time.Unix(1_700_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	reported := int64(250_000)
	if err := l.Settle(ctx, SettleInput{
		AttemptPK: out.AttemptPK, State: StateBooked, ReportedNano: &reported, CostSource: "reported",
		InputTokens: int64Ptr(24), OutputTokens: int64Ptr(6), ActualModel: "mock-model",
		DurationMS: 12, Response: `{"status":"ok"}`, Now: time.Unix(1_700_000_002, 0),
	}); err != nil {
		t.Fatal(err)
	}
	if state, _ := l.AttemptState(ctx, out.AttemptPK); state != StateBooked {
		t.Fatalf("state = %q", state)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != reported {
		t.Fatalf("month booked = %d, want %d, err %v", booked, reported, err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateReleased,
		Now: time.Unix(1_700_000_003, 0)}); err == nil {
		t.Error("second settlement was accepted")
	}
	if err := l.MarkSent(ctx, out.AttemptPK, time.Unix(1_700_000_004, 0)); err == nil {
		t.Error("marking a settled attempt as sent was accepted")
	}
}

func TestSettleReleasedFreesTheBound(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateReleased,
		ErrorCode: "PROVIDER_UNAVAILABLE", Response: `{"status":"error"}`, Now: time.Unix(1_700_000_001, 0)}); err != nil {
		t.Fatal(err)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 0 {
		t.Fatalf("month booked = %d, want 0, err %v", booked, err)
	}
}

func TestSettleHeldKeepsTheBound(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, out.AttemptPK, time.Unix(1_700_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateHeld,
		ErrorCode: "PROVIDER_TIMEOUT", Response: `{"status":"error"}`, Now: time.Unix(1_700_000_002, 0)}); err != nil {
		t.Fatal(err)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Fatalf("month booked = %d, want the bound, err %v", booked, err)
	}
}

func TestSettleRejectsInvalidInput(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateBooked,
		Now: time.Unix(1, 0)}); err == nil {
		t.Error("booked settlement without a reported amount was accepted")
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: "sent",
		Now: time.Unix(1, 0)}); err == nil {
		t.Error("invalid settle state was accepted")
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: 9999, State: StateReleased, Now: time.Unix(1, 0)}); err == nil {
		t.Error("settlement of an unknown attempt was accepted")
	}
}

func TestRecoverReleasesOnlyProvenUnsentAttempts(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	unsent, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	sent, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.MarkSent(ctx, sent.AttemptPK, time.Unix(1_700_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	report, err := l.Recover(ctx, time.Unix(1_700_000_002, 0))
	if err != nil {
		t.Fatal(err)
	}
	if report.Released != 1 || report.Held != 1 {
		t.Fatalf("unexpected recovery report: %+v", report)
	}
	if state, _ := l.AttemptState(ctx, unsent.AttemptPK); state != StateReleased {
		t.Errorf("unsent attempt state = %q", state)
	}
	if state, _ := l.AttemptState(ctx, sent.AttemptPK); state != StateHeld {
		t.Errorf("sent attempt state = %q", state)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Fatalf("month booked = %d, want only the held bound, err %v", booked, err)
	}
	retry, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if retry.Duplicate || retry.AttemptNo != 2 {
		t.Fatalf("retry after a proven unsent attempt must create attempt 2: %+v", retry)
	}
	again, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if !again.Duplicate || again.Stored.State != StateHeld {
		t.Fatalf("unresolved order must not be resent: %+v", again)
	}
}

func TestReserveAfterReleasedAttemptAllowsRetry(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateReleased,
		ErrorCode: "INTERNAL", Now: time.Unix(1_700_000_001, 0)}); err != nil {
		t.Fatal(err)
	}
	retry, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if retry.Duplicate || retry.AttemptNo != 2 {
		t.Fatalf("retry not allowed: %+v", retry)
	}

	withResponse, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(ctx, SettleInput{AttemptPK: withResponse.AttemptPK, State: StateReleased,
		ErrorCode: "PROVIDER_AUTH_FAILED", Response: `{"status":"error"}`, Now: time.Unix(1_700_000_002, 0)}); err != nil {
		t.Fatal(err)
	}
	again, err := l.Reserve(ctx, reserveInput("r-2", "fp-2"))
	if err != nil {
		t.Fatal(err)
	}
	if again.Duplicate || again.AttemptNo != 2 {
		t.Fatalf("a released attempt with a stored answer must stay retryable: %+v", again)
	}
}

func TestReopenKeepsStoredOutcome(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	ctx := context.Background()
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := first.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := first.MarkSent(ctx, out.AttemptPK, time.Unix(1_700_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	reported := int64(400_000)
	if err := first.Settle(ctx, SettleInput{AttemptPK: out.AttemptPK, State: StateBooked, ReportedNano: &reported,
		CostSource: "reported", Response: `{"status":"ok","result":"x"}`, Now: time.Unix(1_700_000_002, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	dup, err := second.Reserve(ctx, reserveInput("r-1", "fp-1"))
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate || dup.Stored == nil || dup.Stored.Response != `{"status":"ok","result":"x"}` {
		t.Fatalf("stored outcome lost: %+v", dup)
	}
	if booked, err := second.MonthBooked(ctx, testWindow); err != nil || booked != reported {
		t.Fatalf("month booked = %d, err %v", booked, err)
	}
}

func TestReserveRejectsNegativeLimits(t *testing.T) {
	l := open(t)
	in := reserveInput("r-1", "fp-1")
	in.BoundNano = -1
	if _, err := l.Reserve(context.Background(), in); err == nil {
		t.Error("negative bound accepted")
	}
	if _, err := Open(context.Background(), ""); err == nil {
		t.Error("empty path accepted")
	}
}

func TestConcurrentReserveBooksEachRequestOnce(t *testing.T) {
	l := open(t)
	ctx := context.Background()
	const workers = 8
	type result struct {
		out Outcome
		err error
	}
	results := make(chan result, workers)
	for i := 0; i < workers; i++ {
		go func() {
			out, err := l.Reserve(ctx, reserveInput("r-1", "fp-1"))
			results <- result{out, err}
		}()
	}
	fresh, duplicates := 0, 0
	for i := 0; i < workers; i++ {
		r := <-results
		if r.err != nil {
			t.Fatalf("reserve failed: %v", r.err)
		}
		switch {
		case r.out.Duplicate:
			duplicates++
		case r.out.AttemptPK != 0:
			fresh++
		default:
			t.Fatalf("unexpected outcome: %+v", r.out)
		}
	}
	if fresh != 1 || duplicates != workers-1 {
		t.Fatalf("fresh = %d, duplicates = %d", fresh, duplicates)
	}
	if booked, err := l.MonthBooked(ctx, testWindow); err != nil || booked != 1_000_000 {
		t.Fatalf("month booked = %d, err %v", booked, err)
	}
}

func int64Ptr(v int64) *int64 { return &v }
