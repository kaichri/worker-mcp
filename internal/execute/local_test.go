package execute_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
)

// noMeteringRoute is the contract of a static local endpoint: the answer
// reports its token usage, the route bills nothing, and no provider-side quota
// is retrievable.
type noMeteringRoute struct {
	name    string
	answer  provider.Result
	failure *provider.Error
	calls   atomic.Int64
	probes  atomic.Int64
}

func (r *noMeteringRoute) Name() string { return r.name }
func (r *noMeteringRoute) Cloud() bool  { return false }

// Capabilities declares the contract of this static endpoint: stop is a
// confirmed completion, so these tests exercise the booking path, not the
// ambiguity classification.
func (r *noMeteringRoute) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
	}
}

func (r *noMeteringRoute) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{Verified: true,
		Basis: "the endpoint reports no metering, so no USD and no credits are billed"}, nil
}

func (r *noMeteringRoute) Quota(context.Context) (provider.QuotaState, error) {
	r.probes.Add(1)
	return provider.QuotaState{Verified: true, NoMetering: true}, nil
}

func (r *noMeteringRoute) Infer(context.Context, provider.Request) (provider.Result, error) {
	r.calls.Add(1)
	if r.failure != nil {
		return provider.Result{}, r.failure
	}
	return r.answer, nil
}

func freeAnswer() provider.Result {
	zero := int64(0)
	in, out := int64(21), int64(4)
	return provider.Result{Content: "42", ActualModel: "glm-5.3-flash",
		Subprovider: "llama-cpp", FinishReason: "stop",
		Usage: provider.Usage{InputTokens: &in, OutputTokens: &out, CostNanoUSD: &zero, CostSource: "local"}}
}

func zeroUsage() *provider.Usage {
	zero := int64(0)
	return &provider.Usage{CostNanoUSD: &zero, CostSource: "local"}
}

type localFixture struct {
	svc   *execute.Service
	route *noMeteringRoute
	led   *ledger.Ledger
	path  string
}

func newLocalFixture(t *testing.T, route *noMeteringRoute) *localFixture {
	t.Helper()
	if route.name == "" {
		route.name = "local"
	}
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	svc, err := execute.New(execute.Config{
		Ledger:   led,
		Provider: route,
		Profiles: map[string]policy.Profile{testProfile: {
			Name: testProfile, Quality: policy.QualityStandard, Cloud: false,
			Provider: "local", Model: "glm-5.3-flash", DefaultOutputTokens: 256,
			ReasoningEfforts: []string{"none", "low"},
		}},
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &localFixture{svc: svc, route: route, led: led, path: path}
}

func (f *localFixture) run(t *testing.T, raw json.RawMessage) execute.Response {
	t.Helper()
	return f.svc.Execute(context.Background(), testClient, raw)
}

func (f *localFixture) query(t *testing.T, statement string, dest ...any) {
	t.Helper()
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(f.path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	if err := side.QueryRow(statement).Scan(dest...); err != nil {
		t.Fatal(err)
	}
}

// reservationRows counts billing rows, which a route without metering must never
// create in any unit.
func (f *localFixture) reservationRows(t *testing.T) int {
	t.Helper()
	var count int
	f.query(t, `SELECT COUNT(*) FROM reservations`, &count)
	return count
}

func (f *localFixture) states(t *testing.T) (string, string) {
	t.Helper()
	var attempt, request string
	f.query(t, `SELECT state FROM attempts ORDER BY id DESC LIMIT 1`, &attempt)
	f.query(t, `SELECT status FROM requests ORDER BY id DESC LIMIT 1`, &request)
	return attempt, request
}

func (f *localFixture) monthBooked(t *testing.T) int64 {
	t.Helper()
	booked, err := f.led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	return booked
}

func TestLocalOrderBooksNothingAndReportsTheMissingMetering(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{answer: freeAnswer()})
	resp := f.run(t, order("loc-1", "answer with 42"))
	if resp.Status != "ok" {
		t.Fatalf("local order rejected: %+v", resp.Error)
	}
	if resp.Usage == nil {
		t.Fatalf("a free order must state its declared cost: %+v", resp.Usage)
	}
	if resp.Usage.CostUSD != "0" || resp.Usage.CostSource != "local" {
		t.Errorf("cost = %+v, want a declared zero with the local source", resp.Usage)
	}
	want := "quota: the endpoint reports no metering, the local limits " +
		"and the order rate limit are the only bounds"
	if !contains(resp.Uncertainties, want) {
		t.Errorf("the missing metering must be reported with the order: %v", resp.Uncertainties)
	}
	if got := f.reservationRows(t); got != 0 {
		t.Errorf("a route without metering created %d reservation rows", got)
	}
	if booked := f.monthBooked(t); booked != 0 {
		t.Errorf("month window booked = %d, want 0", booked)
	}
	if state, request := f.states(t); state != ledger.StateBooked || request != ledger.RequestCompleted {
		t.Errorf("attempt = %s, request = %s", state, request)
	}
}

func TestFreeOrdersNeverConsumeTheMonthWindow(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{answer: freeAnswer()})
	for _, id := range []string{"free-a", "free-b", "free-c"} {
		if resp := f.run(t, order(id, "answer with 42")); resp.Status != "ok" {
			t.Fatalf("%s rejected: %+v", id, resp.Error)
		}
	}
	if booked := f.monthBooked(t); booked != 0 {
		t.Errorf("month window booked = %d after free orders", booked)
	}
	if got := f.route.calls.Load(); got != 3 {
		t.Errorf("engine calls = %d, want 3", got)
	}
	if got := f.route.probes.Load(); got != 3 {
		t.Errorf("pre-flight checks = %d, want one per order", got)
	}
}

func TestLocalReplayDoesNotCallTheEngineAgain(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{answer: freeAnswer()})
	first := f.run(t, order("loc-replay", "answer with 42"))
	second := f.run(t, order("loc-replay", "answer with 42"))
	if second.Status != "ok" {
		t.Fatalf("replay rejected: %+v", second.Error)
	}
	if first.Result != second.Result {
		t.Errorf("replay differs: %q vs %q", first.Result, second.Result)
	}
	if !second.Duplicate {
		t.Error("the replay must be marked as a duplicate")
	}
	if got := f.route.calls.Load(); got != 1 {
		t.Errorf("engine called %d times for a replayed order", got)
	}
}

// TestFailedLocalOrderWithoutReportedCostStaysHeld keeps the accounting rule for
// a failure that reports no consumption: after a send the attempt stays held even
// though nothing was reserved, so a resend stays an operator decision.
func TestFailedLocalOrderWithoutReportedCostStaysHeld(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{failure: &provider.Error{
		Code: provider.CodeTimeout, Scope: "engine", Sent: true, Detail: "slow engine"}})
	resp := f.run(t, order("loc-held", "answer with 42"))
	if !resp.IsError() {
		t.Fatal("the failure was reported as success")
	}
	if !contains(resp.Uncertainties, "cost: unknown, reservation stays bound") {
		t.Errorf("the unknown cost must be reported: %v", resp.Uncertainties)
	}
	if state, request := f.states(t); state != ledger.StateHeld || request != ledger.RequestUnresolved {
		t.Errorf("attempt = %s, request = %s", state, request)
	}
	replay := f.run(t, order("loc-held", "answer with 42"))
	if !replay.IsError() {
		t.Fatal("a held order must not be reported as a success")
	}
	if got := f.route.calls.Load(); got != 1 {
		t.Errorf("a held order was sent again: %d engine calls", got)
	}
}

// TestFailedLocalOrderWithReportedZeroBecomesBooked covers what the local adapter
// guarantees: after a send it always attaches the declared zero, so the attempt
// closes as a failed order instead of staying unresolved.
func TestFailedLocalOrderWithReportedZeroBecomesBooked(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{failure: &provider.Error{
		Code: provider.CodeInvalidResponse, Scope: "answer", Sent: true,
		Detail: "answer of another model", Usage: zeroUsage()}})
	resp := f.run(t, order("loc-zero", "answer with 42"))
	if !resp.IsError() {
		t.Fatal("the failure was reported as success")
	}
	if resp.Usage == nil || resp.Usage.CostSource != "local" || resp.Usage.CostUSD != "0" {
		t.Errorf("the reported zero must survive the failure: %+v", resp.Usage)
	}
	if state, request := f.states(t); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Errorf("attempt = %s, request = %s", state, request)
	}
	if got := f.reservationRows(t); got != 0 {
		t.Errorf("a route without metering created %d reservation rows", got)
	}
}

// TestRefusedEndpointLeavesTheOrderRetryable keeps the SSRF refusal on the side
// of an order that provably never reached an engine.
func TestRefusedEndpointLeavesTheOrderRetryable(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{failure: &provider.Error{
		Code: provider.CodeDenied, Scope: "endpoint", Sent: false,
		Detail: "refused by the local policy of this route"}})
	resp := f.run(t, order("loc-refused", "answer with 42"))
	if !resp.IsError() {
		t.Fatal("the refusal was reported as success")
	}
	if state, _ := f.states(t); state != ledger.StateReleased {
		t.Errorf("attempt = %s, want released", state)
	}
	if got := f.route.calls.Load(); got != 1 {
		t.Fatalf("engine calls = %d, want 1", got)
	}
	f.route.failure = nil
	f.route.answer = freeAnswer()
	if resp := f.run(t, order("loc-refused", "answer with 42")); resp.Status != "ok" {
		t.Fatalf("a released order must stay retryable: %+v", resp.Error)
	}
	if got := f.route.calls.Load(); got != 2 {
		t.Errorf("engine calls = %d, want the retry to be attempted", got)
	}
}

func TestLocalOrderReportsNoCredits(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{answer: freeAnswer()})
	resp := f.run(t, order("loc-credits", "answer with 42"))
	if resp.Status != "ok" {
		t.Fatalf("local order rejected: %+v", resp.Error)
	}
	if resp.Usage != nil && resp.Usage.Credits != nil {
		t.Errorf("a local order must not report credits: %+v", resp.Usage)
	}
	var count int
	f.query(t, `SELECT COUNT(*) FROM reservations WHERE unit != 'nano_usd'`, &count)
	if count != 0 {
		t.Errorf("%d credit rows for a local order", count)
	}
}

func TestResultQualityAndLedgerReplay(t *testing.T) {
	for _, tc := range []struct{ name, format, finish, content, status, code string }{
		{"complete JSON", "json", "stop", "{\"a\":1}", "complete", ""},
		{"truncated JSON prefix", "json", "length", "{\"a\":", "truncated", execute.CodeOutputTruncated},
		{"truncated valid JSON", "json", "length", "{}", "truncated", execute.CodeOutputTruncated},
		{"truncated empty text", "text", "length", "", "truncated", execute.CodeOutputTruncated},
		{"truncated text", "text", "length", "partial", "truncated", execute.CodeOutputTruncated},
		{"invalid JSON", "json", "stop", "{} {}", "invalid", execute.CodeOutputInvalid},
		{"empty answer", "text", "stop", "", "invalid", execute.CodeOutputInvalid},
		{"missing reason", "json", "", "{}", "unconfirmed", execute.CodeOutputUnconfirmed},
		{"unknown reason", "text", "error", "partial", "unconfirmed", execute.CodeOutputUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := freeAnswer()
			answer.Content, answer.FinishReason = tc.content, tc.finish
			in, out := int64(21), int64(34)
			answer.Usage.InputTokens, answer.Usage.OutputTokens = &in, &out
			f := newLocalFixture(t, &noMeteringRoute{answer: answer})
			raw := json.RawMessage(`{"request_id":"quality","task":"t","format":"` + tc.format + `"}`)
			first := f.run(t, raw)
			duplicate := f.run(t, raw)
			for _, resp := range []execute.Response{first, duplicate} {
				if resp.ResultStatus != tc.status || resp.FinishReason != tc.finish || resp.ProviderDispatch != "sent" {
					t.Fatalf("unexpected result: %s", resp.JSON())
				}
				if tc.code == "" {
					if resp.Status != "ok" || resp.Result != tc.content {
						t.Fatalf("complete answer lost: %s", resp.JSON())
					}
				} else if !resp.IsError() || resp.Error == nil || resp.Error.Code != tc.code || resp.Result != "" {
					t.Fatalf("unsafe result: %s", resp.JSON())
				}
			}
			if first.Duplicate || !duplicate.Duplicate || f.route.calls.Load() != 1 {
				t.Fatal("duplicate did not replay the single provider attempt")
			}
			wantRequest := ledger.RequestCompleted
			if tc.code != "" {
				wantRequest = ledger.RequestFailed
			}
			if attempt, request := f.states(t); attempt != ledger.StateBooked || request != wantRequest {
				t.Fatalf("attempt=%s request=%s", attempt, request)
			}
			var bookedIn, bookedOut int64
			f.query(t, `SELECT input_tokens, output_tokens FROM attempts`, &bookedIn, &bookedOut)
			if bookedIn != in || bookedOut != out {
				t.Fatalf("booked tokens: %d / %d", bookedIn, bookedOut)
			}
		})
	}
}
func TestReasoningEffortIsBoundToTheLedgerIdentity(t *testing.T) {
	f := newLocalFixture(t, &noMeteringRoute{answer: freeAnswer()})
	raw := json.RawMessage(`{"request_id":"effort","task":"t","reasoning_effort":"none"}`)
	first, replay := f.run(t, raw), f.run(t, raw)
	if first.IsError() || first.ReasoningEffort != "none" || !replay.Duplicate || replay.ReasoningEffort != "none" {
		t.Fatalf("effort missing in stored outcome: %s / %s", first.JSON(), replay.JSON())
	}
	changed := f.run(t, json.RawMessage(`{"request_id":"effort","task":"t","reasoning_effort":"low"}`))
	if changed.Error == nil || changed.Error.Code != execute.CodeDuplicateMismatch ||
		changed.ProviderDispatch != "not_sent" || f.route.calls.Load() != 1 {
		t.Fatalf("effort changed on a previously sent order: %s", changed.JSON())
	}
}
