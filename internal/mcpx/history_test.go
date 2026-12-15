package mcpx_test

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"worker-mcp/internal/ledger"
	"worker-mcp/internal/mcpx"
)

// W-P1-7: worker_history must survive attempts whose duration is unknown
// (in-flight reserved/sent and recovered released/held attempts), must offer
// the in_progress status filter for open bookings, and must keep result text
// behind a single request_id lookup with include_result.

type toolAttempt struct {
	State      string          `json:"state"`
	DurationMS json.RawMessage `json:"duration_ms"`
}

type toolOrder struct {
	Client    string        `json:"client"`
	RequestID string        `json:"request_id"`
	Status    string        `json:"status"`
	Result    string        `json:"result"`
	Attempts  []toolAttempt `json:"attempts"`
}

type toolBody struct {
	Status string      `json:"status"`
	Orders []toolOrder `json:"orders"`
}

func seedMCPHistory(t *testing.T, db *ledger.Ledger) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	reserve := func(client, requestID string) ledger.Outcome {
		t.Helper()
		out, err := db.Reserve(ctx, ledger.ReserveInput{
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
	book := func(attemptPK, reported, duration int64, response string) {
		t.Helper()
		if err := db.Settle(ctx, ledger.SettleInput{
			AttemptPK: attemptPK, State: ledger.StateBooked,
			ReportedNano: &reported, DurationMS: duration, Response: response, Now: now,
		}); err != nil {
			t.Fatalf("settle booked %d: %v", attemptPK, err)
		}
	}

	// Startup recovery closes interrupted attempts without a duration.
	reserve("codex", "r-rec-released")
	held := reserve("codex", "r-rec-held")
	if err := db.MarkSent(ctx, held.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	if report, err := db.Recover(ctx, now); err != nil || report.Released != 1 || report.Held != 1 {
		t.Fatalf("recover %+v (%v)", report, err)
	}
	// Live in-flight attempts keep NULL duration as well.
	reserve("codex", "r-open-reserved")
	sent := reserve("codex", "r-open-sent")
	if err := db.MarkSent(ctx, sent.AttemptPK, now); err != nil {
		t.Fatal(err)
	}
	// Booked orders carry a measured duration; zero stays a measurement.
	booked := reserve("reader", "r-booked")
	book(booked.AttemptPK, 400, 321, `{"status":"ok","result":"mcp-secret"}`)
	zero := reserve("reader", "r-booked-zero")
	book(zero.AttemptPK, 0, 0, `{"status":"ok","result":"mcp-zero-secret"}`)
}

func callHistoryTool(t *testing.T, session *mcp.ClientSession, args map[string]any) (toolBody, string) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolHistory, Arguments: args})
	if err != nil {
		t.Fatalf("worker_history %v: %v", args, err)
	}
	text := textOf(t, res)
	if res.IsError {
		t.Fatalf("worker_history %v errored: %s", args, text)
	}
	var body toolBody
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		t.Fatalf("worker_history %v: decode %q: %v", args, text, err)
	}
	if body.Status != "ok" {
		t.Fatalf("worker_history %v: status %q (body %s)", args, body.Status, text)
	}
	return body, text
}

func historyOrderIDs(orders []toolOrder) []string {
	out := make([]string, 0, len(orders))
	for _, order := range orders {
		out = append(out, order.RequestID)
	}
	return out
}

func historyDurations(t *testing.T, orders []toolOrder) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, order := range orders {
		if len(order.Attempts) != 1 {
			t.Fatalf("%s: %d attempts, want 1", order.RequestID, len(order.Attempts))
		}
		raw := order.Attempts[0].DurationMS
		if len(raw) == 0 {
			t.Fatalf("%s: attempt JSON lacks duration_ms", order.RequestID)
		}
		out[order.RequestID] = string(raw)
	}
	return out
}

func TestHistoryToolSchemaAdvertisesInProgressStatus(t *testing.T) {
	h := newAdminHarness(t)
	session := connectAdmin(t, h, adminReadToken)
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var historyTool *mcp.Tool
	for _, tool := range tools.Tools {
		if tool.Name == mcpx.ToolHistory {
			historyTool = tool
			break
		}
	}
	if historyTool == nil {
		t.Fatal("worker_history missing from the tool list")
	}
	raw, err := json.Marshal(historyTool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Enum []string `json:"enum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	status, ok := schema.Properties["status"]
	if !ok {
		t.Fatalf("worker_history schema lacks the status property: %s", raw)
	}
	got := append([]string(nil), status.Enum...)
	sort.Strings(got)
	want := []string{"completed", "failed", "in_progress", "unresolved"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("worker_history status enum = %v, want %v", status.Enum, want)
	}
}

func TestHistoryToolServesOpenRecoveredAndBookedOrders(t *testing.T) {
	h := newAdminHarness(t)
	session := connectAdmin(t, h, adminReadToken)
	defer session.Close()
	seedMCPHistory(t, h.ledger)

	// The list over open, recovered and booked orders answers newest first and
	// never carries stored result text.
	body, text := callHistoryTool(t, session, map[string]any{"limit": 10})
	wantOrder := []string{
		"r-booked-zero", "r-booked", "r-open-sent", "r-open-reserved",
		"r-rec-held", "r-rec-released",
	}
	if got := historyOrderIDs(body.Orders); !reflect.DeepEqual(got, wantOrder) {
		t.Fatalf("history order ids = %v, want %v (newest first)", got, wantOrder)
	}
	for _, order := range body.Orders {
		if order.Result != "" {
			t.Fatalf("list order %s carried result text %q", order.RequestID, order.Result)
		}
	}
	if strings.Contains(text, "mcp-secret") || strings.Contains(text, "mcp-zero-secret") {
		t.Fatalf("list response leaked stored result text: %s", text)
	}
	wantDur := map[string]string{
		"r-booked-zero":   "0",
		"r-booked":        "321",
		"r-open-sent":     "null",
		"r-open-reserved": "null",
		"r-rec-held":      "null",
		"r-rec-released":  "null",
	}
	if got := historyDurations(t, body.Orders); !reflect.DeepEqual(got, wantDur) {
		t.Fatalf("duration_ms JSON = %v, want %v", got, wantDur)
	}

	// The in_progress filter reaches open bookings and keeps reserved, sent,
	// failed and unresolved orders apart.
	open, openText := callHistoryTool(t, session, map[string]any{"status": "in_progress", "limit": 10})
	if got := historyOrderIDs(open.Orders); !reflect.DeepEqual(got, []string{"r-open-sent", "r-open-reserved"}) {
		t.Fatalf("in_progress order ids = %v", got)
	}
	if strings.Contains(openText, "mcp-secret") {
		t.Fatalf("in_progress response leaked result text: %s", openText)
	}
	if got := historyDurations(t, open.Orders); got["r-open-sent"] != "null" || got["r-open-reserved"] != "null" {
		t.Fatalf("in_progress durations = %v, want null for open attempts", got)
	}
	if open.Orders[0].Attempts[0].State != ledger.StateSent || open.Orders[1].Attempts[0].State != ledger.StateReserved {
		t.Fatalf("in_progress attempt states = %+v / %+v", open.Orders[0].Attempts, open.Orders[1].Attempts)
	}
	for _, tc := range []struct {
		args map[string]any
		want []string
	}{
		{map[string]any{"client": "reader", "status": "completed", "limit": 10}, []string{"r-booked-zero", "r-booked"}},
		{map[string]any{"client": "codex", "limit": 10}, []string{"r-open-sent", "r-open-reserved", "r-rec-held", "r-rec-released"}},
		{map[string]any{"status": "failed", "limit": 10}, []string{"r-rec-released"}},
		{map[string]any{"status": "unresolved", "limit": 10}, []string{"r-rec-held"}},
		{map[string]any{"limit": 2}, []string{"r-booked-zero", "r-booked"}},
	} {
		got, gotText := callHistoryTool(t, session, tc.args)
		if ids := historyOrderIDs(got.Orders); !reflect.DeepEqual(ids, tc.want) {
			t.Fatalf("worker_history %v: order ids = %v, want %v", tc.args, ids, tc.want)
		}
		if strings.Contains(gotText, "mcp-secret") {
			t.Fatalf("worker_history %v leaked result text: %s", tc.args, gotText)
		}
	}

	// include_result only reveals stored text for a single request_id lookup.
	listWithResult, listText := callHistoryTool(t, session, map[string]any{"limit": 10, "include_result": true})
	for _, order := range listWithResult.Orders {
		if order.Result != "" {
			t.Fatalf("list with include_result returned result text for %s", order.RequestID)
		}
	}
	if strings.Contains(listText, "mcp-secret") || strings.Contains(listText, "mcp-zero-secret") {
		t.Fatalf("list with include_result leaked result text: %s", listText)
	}

	booked, _ := callHistoryTool(t, session, map[string]any{"request_id": "r-booked", "include_result": true})
	if len(booked.Orders) != 1 || booked.Orders[0].Result != `{"status":"ok","result":"mcp-secret"}` {
		t.Fatalf("single booked lookup with include_result = %+v", booked.Orders)
	}
	for _, id := range []string{"r-open-reserved", "r-open-sent", "r-rec-held", "r-rec-released"} {
		single, _ := callHistoryTool(t, session, map[string]any{"request_id": id, "include_result": true})
		if len(single.Orders) != 1 || single.Orders[0].RequestID != id || single.Orders[0].Result != "" {
			t.Fatalf("single lookup %s = %+v, want the order without result text", id, single.Orders)
		}
		if got := historyDurations(t, single.Orders); got[id] != "null" {
			t.Fatalf("single lookup %s duration_ms = %s, want null", id, got[id])
		}
	}
}
