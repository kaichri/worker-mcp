package ledger_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/ledger"
)

// Regression tests for W-P1-7: history must read attempts whose duration_ms
// is NULL (in-flight reserved/sent attempts and attempts closed by startup
// recovery) without failing, must keep "unknown" distinct from a measured
// zero, and must not change any ledger row while reading.

func historyNow() time.Time { return time.Unix(1_700_000_000, 0).UTC() }

func reserveHistoryOrder(t *testing.T, db *ledger.Ledger, client, requestID string) ledger.Outcome {
	t.Helper()
	out, err := db.Reserve(context.Background(), ledger.ReserveInput{
		Client: client, RequestID: requestID, Fingerprint: "fp-" + requestID,
		Profile: "default", DataClass: "synthetic", CloudAllowed: false,
		Provider: "mock", RequestedModel: "mock-model",
		BoundNano: 1000, RequestLimitNano: 5_000_000, MonthWindow: "2099-12",
		MonthLimitNano: 100_000_000, Now: historyNow(),
	})
	if err != nil {
		t.Fatalf("reserve %s: %v", requestID, err)
	}
	if out.Duplicate || out.RequestPK == 0 || out.AttemptPK == 0 {
		t.Fatalf("reserve %s: unexpected outcome %+v", requestID, out)
	}
	return out
}

func markHistorySent(t *testing.T, db *ledger.Ledger, attemptPK int64) {
	t.Helper()
	if err := db.MarkSent(context.Background(), attemptPK, historyNow()); err != nil {
		t.Fatalf("mark sent %d: %v", attemptPK, err)
	}
}

func bookHistoryOrder(t *testing.T, db *ledger.Ledger, attemptPK, reported, duration int64, response string) {
	t.Helper()
	if err := db.Settle(context.Background(), ledger.SettleInput{
		AttemptPK: attemptPK, State: ledger.StateBooked,
		ReportedNano: &reported, DurationMS: duration, Response: response,
		Now: historyNow(),
	}); err != nil {
		t.Fatalf("settle booked %d: %v", attemptPK, err)
	}
}

// attemptDurationWire returns the serialized duration_ms field of one attempt,
// or fails when the field is missing. Checking the JSON representation covers
// the documented wire contract (unknown is null, a measured zero is 0) and
// detects an int64 field whose unknown value would be silently omitted or
// turned into zero.
func attemptDurationWire(t *testing.T, label string, a ledger.HistoryAttempt) string {
	t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("%s: marshal attempt: %v", label, err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("%s: unmarshal attempt: %v", label, err)
	}
	duration, ok := fields["duration_ms"]
	if !ok {
		t.Fatalf("%s: attempt JSON lacks duration_ms; unknown must stay explicit as null: %s", label, raw)
	}
	return string(duration)
}

func TestHistoryAttemptDurationFieldIsNullablePointer(t *testing.T) {
	field, ok := reflect.TypeOf(ledger.HistoryAttempt{}).FieldByName("DurationMS")
	if !ok {
		t.Fatal("HistoryAttempt.DurationMS missing")
	}
	if field.Type != reflect.TypeOf((*int64)(nil)) {
		t.Fatalf("HistoryAttempt.DurationMS type = %s, want *int64 so an unknown duration stays distinct from zero", field.Type)
	}
}

func TestHistoryListHandlesNullableDurationAcrossAttemptStates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-null.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	// Startup recovery closes interrupted attempts without a duration: the
	// reserved one becomes released, the sent one becomes held.
	reserveHistoryOrder(t, db, "codex", "r-rec-released")
	held := reserveHistoryOrder(t, db, "codex", "r-rec-held")
	markHistorySent(t, db, held.AttemptPK)
	report, err := db.Recover(ctx, historyNow())
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if report.Released != 1 || report.Held != 1 {
		t.Fatalf("recover report %+v, want one released and one held", report)
	}

	// Live in-flight attempts also carry no duration.
	reserveHistoryOrder(t, db, "codex", "r-reserved")
	sent := reserveHistoryOrder(t, db, "codex", "r-sent")
	markHistorySent(t, db, sent.AttemptPK)

	// Booked attempts always carry a measured duration; zero is a measurement,
	// not an unknown value.
	zero := reserveHistoryOrder(t, db, "codex", "r-booked-zero")
	bookHistoryOrder(t, db, zero.AttemptPK, 0, 0, `{"status":"ok","result":"zero-result"}`)
	measured := reserveHistoryOrder(t, db, "codex", "r-booked-measured")
	bookHistoryOrder(t, db, measured.AttemptPK, 400, 1234, `{"status":"ok","result":"measured-result"}`)

	orders, err := db.History(ctx, ledger.HistoryOptions{Limit: 100})
	if err != nil {
		t.Fatalf("History with NULL duration_ms attempts: %v", err)
	}
	if len(orders) != 6 {
		t.Fatalf("history returned %d orders, want 6", len(orders))
	}
	want := map[string]struct {
		state   string
		dur     string
		errCode string
	}{
		"r-reserved":        {ledger.StateReserved, "null", ""},
		"r-sent":            {ledger.StateSent, "null", ""},
		"r-rec-released":    {ledger.StateReleased, "null", "RECOVERED_UNSENT"},
		"r-rec-held":        {ledger.StateHeld, "null", "RECOVERED_UNRESOLVED"},
		"r-booked-zero":     {ledger.StateBooked, "0", ""},
		"r-booked-measured": {ledger.StateBooked, "1234", ""},
	}
	seen := map[string]bool{}
	for _, order := range orders {
		exp, ok := want[order.RequestID]
		if !ok {
			t.Fatalf("unexpected order %q in history", order.RequestID)
		}
		seen[order.RequestID] = true
		if len(order.Attempts) != 1 {
			t.Fatalf("%s: %d attempts, want 1", order.RequestID, len(order.Attempts))
		}
		a := order.Attempts[0]
		if a.State != exp.state {
			t.Fatalf("%s: state %q, want %q", order.RequestID, a.State, exp.state)
		}
		if a.ErrorCode != exp.errCode {
			t.Fatalf("%s: error_code %q, want %q", order.RequestID, a.ErrorCode, exp.errCode)
		}
		if got := attemptDurationWire(t, order.RequestID, a); got != exp.dur {
			t.Fatalf("%s: duration_ms JSON = %s, want %s", order.RequestID, got, exp.dur)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Fatalf("order %s missing from history", id)
		}
	}
}

func TestHistorySingleLookupAndResultWall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-lookup.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	reserveHistoryOrder(t, db, "codex", "r-open-reserved")
	openSent := reserveHistoryOrder(t, db, "codex", "r-open-sent")
	markHistorySent(t, db, openSent.AttemptPK)
	booked := reserveHistoryOrder(t, db, "codex", "r-booked")
	bookHistoryOrder(t, db, booked.AttemptPK, 400, 77, `{"status":"ok","result":"stored-result"}`)

	// A single lookup of an in-flight order succeeds, keeps the unknown
	// duration explicit and carries no result text.
	single, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-open-reserved", IncludeResult: true})
	if err != nil {
		t.Fatalf("single lookup of reserved order: %v", err)
	}
	if len(single) != 1 || len(single[0].Attempts) != 1 {
		t.Fatalf("single lookup of reserved order = %+v", single)
	}
	if single[0].Result != "" {
		t.Fatalf("reserved order carried result text %q", single[0].Result)
	}
	if got := attemptDurationWire(t, "r-open-reserved", single[0].Attempts[0]); got != "null" {
		t.Fatalf("reserved order duration_ms JSON = %s, want null", got)
	}

	sent, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-open-sent"})
	if err != nil {
		t.Fatalf("single lookup of sent order: %v", err)
	}
	if len(sent) != 1 || len(sent[0].Attempts) != 1 || sent[0].Result != "" {
		t.Fatalf("single lookup of sent order = %+v", sent)
	}
	if got := attemptDurationWire(t, "r-open-sent", sent[0].Attempts[0]); got != "null" {
		t.Fatalf("sent order duration_ms JSON = %s, want null", got)
	}

	// The stored result appears only for a single request_id lookup that asked
	// for it.
	withResult, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-booked", IncludeResult: true})
	if err != nil {
		t.Fatalf("single lookup with include_result: %v", err)
	}
	if len(withResult) != 1 || withResult[0].Result != `{"status":"ok","result":"stored-result"}` {
		t.Fatalf("single lookup with include_result = %+v", withResult)
	}
	withoutResult, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-booked"})
	if err != nil || len(withoutResult) != 1 || withoutResult[0].Result != "" {
		t.Fatalf("single lookup without include_result = %+v (%v)", withoutResult, err)
	}

	// A list query never returns result text, even when include_result is set.
	list, err := db.History(ctx, ledger.HistoryOptions{Limit: 100, IncludeResult: true})
	if err != nil {
		t.Fatalf("list with include_result: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list returned %d orders, want 3", len(list))
	}
	for _, order := range list {
		if order.Result != "" {
			t.Fatalf("list order %s carried result text %q", order.RequestID, order.Result)
		}
	}
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "stored-result") {
		t.Fatalf("list JSON leaked stored result text: %s", raw)
	}
}

func TestHistoryRequestIDLookupIgnoresClientFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-lookup-client.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	reserveHistoryOrder(t, db, "codex", "r-owned-by-codex")
	// RequestID selects across all clients; the documented contract says Client
	// is ignored when RequestID is set.
	orders, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-owned-by-codex", Client: "reader"})
	if err != nil {
		t.Fatalf("request_id lookup: %v", err)
	}
	if len(orders) != 1 || orders[0].RequestID != "r-owned-by-codex" || orders[0].Client != "codex" {
		t.Fatalf("request_id lookup with a different client filter = %+v, want the codex order", orders)
	}
}

func TestHistoryAllNullableAttemptColumnsScanAsUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-all-null.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	// Every nullable attempts column stays NULL here: no actual_model,
	// subprovider, error_code, error_scope, finish_reason, cost/credit source,
	// token counts, reported amounts, sent_at, finished_at, duration_ms or
	// result_json. The history read must represent all of them as unknown.
	for _, stmt := range []string{
		`INSERT INTO requests(id, client, request_id, fingerprint, profile, data_class, cloud_allowed, status, created_at, updated_at)
		 VALUES (9001, 'codex', 'r-all-null-reserved', 'fp-9001', 'default', 'synthetic', 0, 'in_progress', '2026-12-15T10:00:00Z', '2026-12-15T10:00:00Z')`,
		`INSERT INTO attempts(id, request_pk, attempt_no, provider, requested_model, state, bound_nano, bound_credits)
		 VALUES (9001, 9001, 1, 'mock', 'mock-model', 'reserved', 1000, 0)`,
		`INSERT INTO requests(id, client, request_id, fingerprint, profile, data_class, cloud_allowed, status, created_at, updated_at)
		 VALUES (9002, 'reader', 'r-all-null-booked', 'fp-9002', 'default', 'synthetic', 0, 'completed', '2026-12-15T10:00:00Z', '2026-12-15T10:00:05Z')`,
		`INSERT INTO attempts(id, request_pk, attempt_no, provider, requested_model, state, bound_nano, bound_credits)
		 VALUES (9002, 9002, 1, 'mock', 'mock-model', 'booked', 1000, 0)`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed all-NULL attempt: %v", err)
		}
	}

	orders, err := db.History(ctx, ledger.HistoryOptions{Limit: 100})
	if err != nil {
		t.Fatalf("History with all nullable attempt columns NULL: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("history returned %d orders, want 2", len(orders))
	}
	byID := map[string]ledger.HistoryOrder{}
	for _, order := range orders {
		byID[order.RequestID] = order
	}
	for _, id := range []string{"r-all-null-reserved", "r-all-null-booked"} {
		order, ok := byID[id]
		if !ok {
			t.Fatalf("order %s missing from history", id)
		}
		if len(order.Attempts) != 1 {
			t.Fatalf("%s: %d attempts, want 1", id, len(order.Attempts))
		}
		a := order.Attempts[0]
		if a.AttemptNo != 1 || a.Provider != "mock" || a.RequestedModel != "mock-model" {
			t.Fatalf("%s: required attempt fields = %+v", id, a)
		}
		if a.BoundNano != 1000 || a.BoundCredits != 0 || a.Overrun {
			t.Fatalf("%s: bound/overrun fields = %+v", id, a)
		}
		if a.ActualModel != "" || a.Subprovider != "" || a.ErrorCode != "" || a.ErrorScope != "" ||
			a.FinishReason != "" || a.CostSource != "" || a.CreditsSource != "" ||
			a.SentAt != "" || a.FinishedAt != "" {
			t.Fatalf("%s: nullable text columns scanned as non-empty: %+v", id, a)
		}
		if a.InputTokens != nil || a.OutputTokens != nil || a.ReasoningTokens != nil ||
			a.ReportedNano != nil || a.ReportedCredits != nil {
			t.Fatalf("%s: nullable numeric columns scanned as non-nil: %+v", id, a)
		}
		if got := attemptDurationWire(t, id, a); got != "null" {
			t.Fatalf("%s: duration_ms JSON = %s, want null", id, got)
		}
	}
	single, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-all-null-booked", IncludeResult: true})
	if err != nil {
		t.Fatalf("single lookup of all-NULL order: %v", err)
	}
	if len(single) != 1 || single[0].Result != "" {
		t.Fatalf("single lookup of all-NULL order = %+v", single)
	}
}

func TestHistoryFiltersStatusAndLimitOrdering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-filters.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	// Creation order defines the newest-first ordering (id DESC):
	//   1 completed-codex-1, 2 completed-codex-2, 3 completed-reader,
	//   4 failed-codex (recovered released), 5 unresolved-codex (recovered held),
	//   then live 6 open-codex (reserved), 7 open-reader (sent).
	// Expected newest first: open-reader, open-codex, unresolved-codex,
	// failed-codex, completed-reader, completed-codex-2, completed-codex-1.
	c1 := reserveHistoryOrder(t, db, "codex", "r-completed-codex-1")
	bookHistoryOrder(t, db, c1.AttemptPK, 400, 10, `{"status":"ok","result":"c1-secret"}`)
	c2 := reserveHistoryOrder(t, db, "codex", "r-completed-codex-2")
	bookHistoryOrder(t, db, c2.AttemptPK, 400, 11, `{"status":"ok","result":"c2-secret"}`)
	reader := reserveHistoryOrder(t, db, "reader", "r-completed-reader")
	bookHistoryOrder(t, db, reader.AttemptPK, 400, 12, `{"status":"ok","result":"reader-secret"}`)

	reserveHistoryOrder(t, db, "codex", "r-failed-codex")
	held := reserveHistoryOrder(t, db, "codex", "r-unresolved-codex")
	markHistorySent(t, db, held.AttemptPK)
	report, err := db.Recover(ctx, historyNow())
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if report.Released != 1 || report.Held != 1 {
		t.Fatalf("recover report %+v, want one released and one held", report)
	}

	reserveHistoryOrder(t, db, "codex", "r-open-codex")
	openReader := reserveHistoryOrder(t, db, "reader", "r-open-reader")
	markHistorySent(t, db, openReader.AttemptPK)

	orderIDs := func(orders []ledger.HistoryOrder) []string {
		out := make([]string, 0, len(orders))
		for _, order := range orders {
			out = append(out, order.RequestID)
		}
		return out
	}
	for _, tc := range []struct {
		name string
		opts ledger.HistoryOptions
		want []string
	}{
		{"default limit newest first", ledger.HistoryOptions{}, []string{
			"r-open-reader", "r-open-codex", "r-unresolved-codex", "r-failed-codex",
			"r-completed-reader", "r-completed-codex-2", "r-completed-codex-1",
		}},
		{"limit 3 newest first", ledger.HistoryOptions{Limit: 3}, []string{
			"r-open-reader", "r-open-codex", "r-unresolved-codex",
		}},
		{"client codex", ledger.HistoryOptions{Client: "codex", Limit: 100}, []string{
			"r-open-codex", "r-unresolved-codex", "r-failed-codex",
			"r-completed-codex-2", "r-completed-codex-1",
		}},
		{"client reader", ledger.HistoryOptions{Client: "reader", Limit: 100}, []string{
			"r-open-reader", "r-completed-reader",
		}},
		{"status in_progress", ledger.HistoryOptions{Status: "in_progress", Limit: 100}, []string{
			"r-open-reader", "r-open-codex",
		}},
		{"status completed", ledger.HistoryOptions{Status: "completed", Limit: 100}, []string{
			"r-completed-reader", "r-completed-codex-2", "r-completed-codex-1",
		}},
		{"status failed", ledger.HistoryOptions{Status: "failed", Limit: 100}, []string{
			"r-failed-codex",
		}},
		{"status unresolved", ledger.HistoryOptions{Status: "unresolved", Limit: 100}, []string{
			"r-unresolved-codex",
		}},
		{"client + status", ledger.HistoryOptions{Client: "codex", Status: "in_progress", Limit: 100}, []string{
			"r-open-codex",
		}},
		{"reader + completed", ledger.HistoryOptions{Client: "reader", Status: "completed", Limit: 100}, []string{
			"r-completed-reader",
		}},
	} {
		orders, err := db.History(ctx, tc.opts)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := orderIDs(orders)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: order ids = %v, want %v", tc.name, got, tc.want)
		}
		for _, order := range orders {
			if order.Result != "" {
				t.Fatalf("%s: order %s carried result text %q", tc.name, order.RequestID, order.Result)
			}
		}
	}

	// The stored result stays behind the single lookup with include_result.
	result, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-completed-codex-1", IncludeResult: true})
	if err != nil || len(result) != 1 || result[0].Result != `{"status":"ok","result":"c1-secret"}` {
		t.Fatalf("single lookup with result = %+v (%v)", result, err)
	}
	hidden, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-completed-codex-2"})
	if err != nil || len(hidden) != 1 || hidden[0].Result != "" {
		t.Fatalf("single lookup without result = %+v (%v)", hidden, err)
	}
	open, err := db.History(ctx, ledger.HistoryOptions{RequestID: "r-open-reader", IncludeResult: true})
	if err != nil {
		t.Fatalf("single lookup of open order: %v", err)
	}
	if len(open) != 1 || open[0].Result != "" {
		t.Fatalf("single lookup of open order = %+v", open)
	}
	if got := attemptDurationWire(t, "r-open-reader", open[0].Attempts[0]); got != "null" {
		t.Fatalf("open order duration_ms JSON = %s, want null", got)
	}
}

func snapshotTableRows(t *testing.T, raw *sql.DB, table string) []string {
	t.Helper()
	rows, err := raw.Query(`SELECT * FROM ` + table + ` ORDER BY id`)
	if err != nil {
		t.Fatalf("snapshot %s: %v", table, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatalf("snapshot %s columns: %v", table, err)
	}
	var out []string
	for rows.Next() {
		values := make([]any, len(cols))
		targets := make([]any, len(cols))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			t.Fatalf("snapshot %s scan: %v", table, err)
		}
		var b strings.Builder
		for i, col := range cols {
			fmt.Fprintf(&b, "%s=%#v;", col, values[i])
		}
		out = append(out, b.String())
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("snapshot %s rows: %v", table, err)
	}
	return out
}

func TestHistoryDoesNotMutateBillingRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history-readonly.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	// Mix open, recovered and settled attempts so that every branch of the
	// history read is exercised.
	reserveHistoryOrder(t, db, "codex", "r-rec-released")
	held := reserveHistoryOrder(t, db, "codex", "r-rec-held")
	markHistorySent(t, db, held.AttemptPK)
	if _, err := db.Recover(ctx, historyNow()); err != nil {
		t.Fatalf("recover: %v", err)
	}
	reserveHistoryOrder(t, db, "codex", "r-reserved")
	sent := reserveHistoryOrder(t, db, "codex", "r-sent")
	markHistorySent(t, db, sent.AttemptPK)
	booked := reserveHistoryOrder(t, db, "codex", "r-booked")
	bookHistoryOrder(t, db, booked.AttemptPK, 400, 55, `{"status":"ok","result":"mutation-secret"}`)

	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	tables := []string{"attempts", "requests", "reservations"}
	before := map[string][]string{}
	for _, table := range tables {
		before[table] = snapshotTableRows(t, raw, table)
	}

	for _, opts := range []ledger.HistoryOptions{
		{Limit: 100},
		{Client: "codex", Limit: 100},
		{Status: "in_progress", Limit: 100},
		{Status: "unresolved", Limit: 100},
		{RequestID: "r-booked", IncludeResult: true},
		{RequestID: "r-reserved"},
	} {
		if _, err := db.History(ctx, opts); err != nil {
			t.Fatalf("History %+v: %v", opts, err)
		}
	}

	for _, table := range tables {
		after := snapshotTableRows(t, raw, table)
		if !reflect.DeepEqual(before[table], after) {
			t.Fatalf("History mutated %s rows:\nbefore: %v\nafter:  %v", table, before[table], after)
		}
	}
}
