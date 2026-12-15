package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/ledger"
)

// TestHistoryServesOpenRecoveredAndBookedOrders covers W-P1-7 through the
// management read service: orders with open or recovered attempts must not
// break the list or the single lookup, in_progress must be usable as a status
// filter, and result text must stay limited to a single include_result lookup.
func TestHistoryServesOpenRecoveredAndBookedOrders(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()
	now := time.Now().UTC()
	reserve := func(client, requestID string) ledger.Outcome {
		t.Helper()
		out, err := h.db.Reserve(ctx, ledger.ReserveInput{
			Client: client, RequestID: requestID, Fingerprint: "fp-" + requestID,
			Profile: "default", DataClass: "synthetic", Provider: "mock", RequestedModel: "mock-model",
			BoundNano: 1000, RequestLimitNano: 5_000_000, MonthWindow: "2099-12",
			MonthLimitNano: 100_000_000, Now: now,
		})
		if err != nil || out.Duplicate {
			t.Fatalf("reserve %s: %+v (%v)", requestID, out, err)
		}
		return out
	}

	// Recovery closes interrupted attempts without recording a duration.
	reserve("codex", "r-rec-released")
	held := reserve("codex", "r-rec-held")
	if err := h.db.MarkSent(ctx, held.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	if report, err := h.db.Recover(ctx, now); err != nil || report.Released != 1 || report.Held != 1 {
		t.Fatalf("recover %+v (%v)", report, err)
	}
	// Live in-flight attempts keep duration_ms NULL as well.
	reserve("codex", "r-open-reserved")
	sent := reserve("codex", "r-open-sent")
	if err := h.db.MarkSent(ctx, sent.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	// A finished order with a measured duration and stored result text.
	booked := reserve("reader", "r-booked")
	reported := int64(400)
	if err := h.db.Settle(ctx, ledger.SettleInput{
		AttemptPK: booked.AttemptPK, State: ledger.StateBooked,
		ReportedNano: &reported, DurationMS: 321,
		Response: `{"status":"ok","result":"admin-secret"}`, Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	// A list query over open, recovered and booked orders never fails and never
	// carries stored result text, even with include_result set.
	list, err := h.service.History(ctx, HistoryRequest{Limit: 10, IncludeResult: true})
	if err != nil {
		t.Fatalf("history with open/recovered bookings: %v", err)
	}
	if len(list) != 5 {
		t.Fatalf("history returned %d orders, want 5: %+v", len(list), list)
	}
	wantOrder := []string{"r-booked", "r-open-sent", "r-open-reserved", "r-rec-held", "r-rec-released"}
	for i, order := range list {
		if order.RequestID != wantOrder[i] {
			t.Fatalf("history[%d] = %s, want %s (newest first)", i, order.RequestID, wantOrder[i])
		}
		if order.Result != "" {
			t.Fatalf("list order %s carried result text %q", order.RequestID, order.Result)
		}
	}
	if raw, err := json.Marshal(list); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(raw), "admin-secret") {
		t.Fatalf("list JSON leaked stored result text: %s", raw)
	}

	// The status filter reaches open bookings and keeps the order statuses apart.
	open, err := h.service.History(ctx, HistoryRequest{Status: "in_progress", Limit: 10})
	if err != nil {
		t.Fatalf("in_progress filter: %v", err)
	}
	if len(open) != 2 || open[0].RequestID != "r-open-sent" || open[1].RequestID != "r-open-reserved" {
		t.Fatalf("in_progress history = %+v", open)
	}
	if len(open[0].Attempts) != 1 || open[0].Attempts[0].State != ledger.StateSent ||
		len(open[1].Attempts) != 1 || open[1].Attempts[0].State != ledger.StateReserved {
		t.Fatalf("in_progress attempts = %+v / %+v", open[0].Attempts, open[1].Attempts)
	}
	for _, tc := range []struct {
		status string
		want   string
	}{
		{"completed", "r-booked"},
		{"failed", "r-rec-released"},
		{"unresolved", "r-rec-held"},
	} {
		got, err := h.service.History(ctx, HistoryRequest{Status: tc.status, Limit: 10})
		if err != nil {
			t.Fatalf("status %s: %v", tc.status, err)
		}
		if len(got) != 1 || got[0].RequestID != tc.want {
			t.Fatalf("status %s history = %+v, want %s", tc.status, got, tc.want)
		}
	}
	byClient, err := h.service.History(ctx, HistoryRequest{Client: "codex", Limit: 10})
	if err != nil || len(byClient) != 4 {
		t.Fatalf("client filter = %d orders (%v), want 4", len(byClient), err)
	}

	// Single lookups of open/recovered orders answer without result text; the
	// booked order reveals its result only when include_result is asked for.
	for _, id := range []string{"r-open-reserved", "r-open-sent", "r-rec-released", "r-rec-held"} {
		single, err := h.service.History(ctx, HistoryRequest{RequestID: id, IncludeResult: true})
		if err != nil {
			t.Fatalf("single lookup %s: %v", id, err)
		}
		if len(single) != 1 || single[0].RequestID != id || single[0].Result != "" {
			t.Fatalf("single lookup %s = %+v, want the order without result text", id, single)
		}
	}
	withResult, err := h.service.History(ctx, HistoryRequest{RequestID: "r-booked", IncludeResult: true})
	if err != nil || len(withResult) != 1 || withResult[0].Result != `{"status":"ok","result":"admin-secret"}` {
		t.Fatalf("single lookup with result = %+v (%v)", withResult, err)
	}
	withoutResult, err := h.service.History(ctx, HistoryRequest{RequestID: "r-booked"})
	if err != nil || len(withoutResult) != 1 || withoutResult[0].Result != "" {
		t.Fatalf("single lookup without include_result = %+v (%v)", withoutResult, err)
	}
}
