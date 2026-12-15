package execute_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/mock"
)

const (
	testCreditBound = int64(500_000_000)
	testCreditCost  = int64(120_000_000)
	testCreditLimit = int64(1_000_000_000)
	testCreditMonth = int64(2_000_000_000)
)

// creditBehavior is a route that is billed in the separate credit unit and
// reports no USD amount at all.
func creditBehavior() mock.Behavior {
	return mock.Behavior{
		Content:         "draft result",
		Model:           "mock-model",
		Subprovider:     "local",
		CreditBilled:    true,
		CreditBoundNano: testCreditBound,
		CreditNano:      testCreditCost,
		HasCredits:      true,
		CreditSource:    "reported",
		CreditRounds:    1,
	}
}

func creditLimits() policy.Limits {
	lim := testLimits()
	lim.RequestLimitNanoCredits = testCreditLimit
	return lim
}

func newCreditFixture(t *testing.T, b mock.Behavior, monthCredits int64) *fixture {
	t.Helper()
	return newCreditFixtureWith(t, b, creditLimits(), monthCredits)
}

func newCreditFixtureWith(t *testing.T, b mock.Behavior, lim policy.Limits, monthCredits int64) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	return newCreditService(t, led, path, b, lim, monthCredits)
}

func newCreditService(t *testing.T, led *ledger.Ledger, path string, b mock.Behavior, lim policy.Limits,
	monthCredits int64) *fixture {
	t.Helper()
	base := mock.New("mock", true, b)
	prov := &reportedOutputProvider{Provider: base}
	svc, err := execute.New(execute.Config{
		Ledger:                led,
		Provider:              prov,
		Profiles:              testProfiles(),
		DefaultProfile:        testProfile,
		Limits:                lim,
		MonthLimitNano:        testMonth,
		MonthLimitNanoCredits: monthCredits,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, prov: base, led: led, path: path}
}

// reportedOutputProvider adds the token counts to a credit-route answer. The
// scripted credit route reports no usage at all; since a missing output count
// makes the answer unconfirmed (W-P1-6), the billing tests would no longer
// reach the complete path they are about. The USD cost stays unset so the
// credit route keeps reporting credits only.
type reportedOutputProvider struct {
	*mock.Provider
}

func (p *reportedOutputProvider) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	res, err := p.Provider.Infer(ctx, req)
	if err == nil && res.Usage.OutputTokens == nil {
		in, out := int64(12), int64(8)
		res.Usage.InputTokens, res.Usage.OutputTokens = &in, &out
	}
	return res, err
}

func (f *fixture) monthBookedCredits(t *testing.T) int64 {
	t.Helper()
	booked, err := f.led.MonthBookedCredits(context.Background(), time.Now().UTC().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	return booked
}

func TestCreditOrderBooksReportedCredits(t *testing.T) {
	f := newCreditFixture(t, creditBehavior(), testCreditMonth)
	resp := f.run(t, order("r-1", "draft a unit test"))

	if resp.Status != "ok" || resp.IsError() {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.Credits == nil {
		t.Fatalf("missing credit report: %s", resp.JSON())
	}
	c := resp.Usage.Credits
	if c.Amount != "0.12" || c.Source != "reported" || c.Rounds != 1 || c.Reserved != "0.5" || c.Incomplete {
		t.Errorf("unexpected credit report: %s", resp.JSON())
	}
	if resp.Usage.CostUSD != "" || resp.Usage.ReservedUSD != "" {
		t.Errorf("a credit order must not report USD: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "quota: not retrievable, the local credit limit is the only bound") {
		t.Errorf("the missing quota information was not reported: %v", resp.Uncertainties)
	}
	if f.monthBooked(t) != 0 {
		t.Errorf("a credit order consumed the USD budget: %d", f.monthBooked(t))
	}
	if f.monthBookedCredits(t) != testCreditCost {
		t.Errorf("credits booked = %d, want the reported amount %d", f.monthBookedCredits(t), testCreditCost)
	}
	if state := readState(t, f.path); state.attempt != ledger.StateBooked ||
		state.reservation != "booked" || state.request != ledger.RequestCompleted {
		t.Fatalf("unexpected ledger state: %+v", state)
	}
	if f.prov.Calls() != 1 || f.prov.QuotaCalls() != 1 {
		t.Errorf("provider calls = %d, key checks = %d", f.prov.Calls(), f.prov.QuotaCalls())
	}
	if strings.Contains(resp.JSON(), "draft a unit test") {
		t.Error("response repeats the prompt")
	}
}

func TestCreditOrderWithoutReportedCreditsKeepsTheReservation(t *testing.T) {
	cases := []struct {
		name       string
		source     string
		incomplete bool
	}{
		{"unknown", "unknown", false},
		{"contradictory", "contradictory", false},
		{"incomplete", "incomplete", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := creditBehavior()
			b.HasCredits = false
			b.CreditSource = tc.source
			b.CreditIncomplete = tc.incomplete
			f := newCreditFixture(t, b, testCreditMonth)
			resp := f.run(t, order("r-1", "t"))

			if resp.Status != "ok" {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			c := resp.Usage.Credits
			if c == nil || c.Amount != "" || c.Source != tc.source || c.Incomplete != tc.incomplete {
				t.Fatalf("an unknown amount must not be shown as a value: %s", resp.JSON())
			}
			if !contains(resp.Uncertainties, "credits: "+tc.source+", reservation stays bound") {
				t.Errorf("missing uncertainty: %v", resp.Uncertainties)
			}
			if f.monthBookedCredits(t) != testCreditBound {
				t.Errorf("credits booked = %d, want the bound %d", f.monthBookedCredits(t), testCreditBound)
			}
			if f.monthBooked(t) != 0 {
				t.Errorf("an unknown credit amount touched the USD budget: %d", f.monthBooked(t))
			}
			if state := readState(t, f.path); state.attempt != ledger.StateHeld ||
				state.reservation != "held" || state.request != ledger.RequestUnresolved {
				t.Fatalf("unexpected ledger state: %+v", state)
			}

			dup := f.run(t, order("r-1", "t"))
			if !dup.Duplicate {
				t.Fatalf("the order was not replayed: %s", dup.JSON())
			}
			if f.prov.Calls() != 1 {
				t.Errorf("provider calls = %d, want 1", f.prov.Calls())
			}
			if f.monthBookedCredits(t) != testCreditBound {
				t.Errorf("the replay changed the reservation: %d", f.monthBookedCredits(t))
			}
		})
	}
}

func TestCreditOverrunBlocksTheRoute(t *testing.T) {
	b := creditBehavior()
	b.CreditNano = 2 * testCreditBound
	f := newCreditFixture(t, b, testCreditMonth)
	resp := f.run(t, order("r-1", "t"))

	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Usage.Credits.Amount != "1" {
		t.Errorf("the reported overrun was not booked: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "reported credits exceeded the reserved bound") {
		t.Errorf("overrun not reported: %v", resp.Uncertainties)
	}
	if f.monthBookedCredits(t) != 2*testCreditBound {
		t.Errorf("credits booked = %d, want the reported overrun", f.monthBookedCredits(t))
	}
	blocked := f.run(t, order("r-2", "t"))
	if !blocked.IsError() || blocked.Error.Code != execute.CodeRouteBlocked {
		t.Fatalf("route was not blocked: %s", blocked.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

func TestFailedCreditOrderBooksReportedCredits(t *testing.T) {
	b := creditBehavior()
	b.Err = &provider.Error{Code: provider.CodeModelMismatch, Scope: "model", Sent: true}
	reported := testCreditCost
	b.ErrUsage = &provider.Usage{Credits: &provider.CreditUsage{
		Amount: &reported, Source: "reported", Rounds: 1,
	}}
	f := newCreditFixture(t, b, testCreditMonth)
	resp := f.run(t, order("r-1", "t"))

	if !resp.IsError() || resp.Error.Code != provider.CodeModelMismatch {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.Credits == nil || resp.Usage.Credits.Amount != "0.12" {
		t.Fatalf("the reported credits of a failed order were lost: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "credits booked although the order failed") {
		t.Errorf("missing uncertainty: %v", resp.Uncertainties)
	}
	if state := readState(t, f.path); state.attempt != ledger.StateBooked ||
		state.reservation != "booked" || state.request != ledger.RequestFailed {
		t.Fatalf("a failed order with booked credits must stay failed: %+v", state)
	}
	if f.monthBookedCredits(t) != testCreditCost || f.monthBooked(t) != 0 {
		t.Errorf("credits booked = %d, usd booked = %d", f.monthBookedCredits(t), f.monthBooked(t))
	}

	dup := f.run(t, order("r-1", "t"))
	if !dup.Duplicate || dup.Error == nil || dup.Error.Code != provider.CodeModelMismatch {
		t.Fatalf("the booked failure was not replayed: %s", dup.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
	if f.monthBookedCredits(t) != testCreditCost {
		t.Errorf("the replay booked twice: %d", f.monthBookedCredits(t))
	}
}

func TestFailedCreditOrderWithoutCreditsKeepsTheReservation(t *testing.T) {
	cases := []struct {
		name  string
		usage *provider.Usage
	}{
		{"no usage at all", nil},
		{"usage without a credit amount", &provider.Usage{Credits: &provider.CreditUsage{Source: "unknown"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := creditBehavior()
			b.Err = &provider.Error{Code: provider.CodeInvalidResponse, Scope: "stream", Sent: true}
			b.ErrUsage = tc.usage
			f := newCreditFixture(t, b, testCreditMonth)
			resp := f.run(t, order("r-1", "t"))

			if !resp.IsError() || resp.Error.Code != provider.CodeInvalidResponse {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			if resp.Usage != nil {
				t.Errorf("an unknown credit amount must not be reported as a value: %s", resp.JSON())
			}
			if !contains(resp.Uncertainties, "credits: unknown, reservation stays bound") {
				t.Errorf("missing uncertainty: %v", resp.Uncertainties)
			}
			if state := readState(t, f.path); state.attempt != ledger.StateHeld ||
				state.reservation != "held" || state.request != ledger.RequestUnresolved {
				t.Fatalf("unexpected ledger state: %+v", state)
			}
			if f.monthBookedCredits(t) != testCreditBound {
				t.Errorf("credits booked = %d, want the bound %d", f.monthBookedCredits(t), testCreditBound)
			}

			dup := f.run(t, order("r-1", "t"))
			if !dup.IsError() || dup.Error.Code != execute.CodeUnresolved || !dup.Duplicate {
				t.Fatalf("the unresolved order was not reported as such: %s", dup.JSON())
			}
			if f.prov.Calls() != 1 {
				t.Errorf("provider calls = %d, want 1", f.prov.Calls())
			}
		})
	}
}

func TestCreditTimeoutKeepsTheReservation(t *testing.T) {
	b := creditBehavior()
	b.Delay = 400 * time.Millisecond
	f := newCreditFixture(t, b, testCreditMonth)
	raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"synthetic","timeout_ms":60}`)
	resp := f.run(t, raw)

	if !resp.IsError() || resp.Error.Code != provider.CodeTimeout {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.monthBookedCredits(t) != testCreditBound {
		t.Errorf("credits booked = %d, want the bound %d", f.monthBookedCredits(t), testCreditBound)
	}
	if f.monthBooked(t) != 0 {
		t.Errorf("a timed out credit order touched the USD budget: %d", f.monthBooked(t))
	}
}

func TestCreditLimitsAreEnforcedPerUnit(t *testing.T) {
	t.Run("order credit budget below the bound", func(t *testing.T) {
		f := newCreditFixture(t, creditBehavior(), testCreditMonth)
		raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"credits":"0.1"}}`)
		resp := f.run(t, raw)
		if !resp.IsError() || resp.Error.Code != execute.CodeBudgetExceeded || resp.Error.Scope != "request" {
			t.Fatalf("unexpected response: %s", resp.JSON())
		}
		if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
			t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
		}
		if f.monthBookedCredits(t) != 0 {
			t.Errorf("a rejected order bound credits: %d", f.monthBookedCredits(t))
		}
	})

	t.Run("monthly credit limit", func(t *testing.T) {
		f := newCreditFixture(t, creditBehavior(), testCreditBound)
		if resp := f.run(t, order("r-1", "t")); resp.Status != "ok" {
			t.Fatalf("first order failed: %s", resp.JSON())
		}
		resp := f.run(t, order("r-2", "t"))
		if !resp.IsError() || resp.Error.Code != execute.CodeBudgetExceeded || resp.Error.Scope != "month" {
			t.Fatalf("unexpected response: %s", resp.JSON())
		}
		if f.prov.Calls() != 1 {
			t.Errorf("provider calls = %d, want 1", f.prov.Calls())
		}
	})

	t.Run("a usd budget is refused on a credit route", func(t *testing.T) {
		f := newCreditFixture(t, creditBehavior(), testCreditMonth)
		raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"0.0001"}}`)
		resp := f.run(t, raw)
		if !resp.IsError() || resp.Error.Code != policy.CodeValidation || resp.Error.Scope != "budget.usd" {
			t.Fatalf("a USD cap on a credit route must be refused: %s", resp.JSON())
		}
		if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
			t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
		}
		if f.monthBooked(t) != 0 || f.monthBookedCredits(t) != 0 {
			t.Errorf("usd booked = %d, credits booked = %d", f.monthBooked(t), f.monthBookedCredits(t))
		}
	})
}

func TestCreditRouteWithoutConfiguredLimitsIsRejected(t *testing.T) {
	cases := []struct {
		name  string
		lim   policy.Limits
		month int64
	}{
		{"no credit limit at all", testLimits(), 0},
		{"no order credit limit", testLimits(), testCreditMonth},
		{"no month credit limit", creditLimits(), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCreditFixtureWith(t, creditBehavior(), tc.lim, tc.month)
			resp := f.run(t, order("r-1", "t"))
			if !resp.IsError() || resp.Error.Code != execute.CodeBudgetUnverified || resp.Error.Scope != "credits" {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
				t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
			}
			if n, err := f.led.CountRequests(context.Background()); err != nil || n != 0 {
				t.Errorf("a rejected order was persisted: %d, err %v", n, err)
			}
		})
	}
}

func TestCreditQuotaBelowBoundReleases(t *testing.T) {
	b := creditBehavior()
	remaining := int64(100_000_000)
	b.Quota = provider.QuotaState{Verified: true, RemainingNanoCredits: &remaining}
	f := newCreditFixture(t, b, testCreditMonth)
	resp := f.run(t, order("r-1", "t"))

	if !resp.IsError() || resp.Error.Code != execute.CodeBudgetExceeded || resp.Error.Scope != "credits" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("inference was sent although the quota was below the bound: %d", f.prov.Calls())
	}
	if f.monthBookedCredits(t) != 0 {
		t.Errorf("a released attempt kept credits bound: %d", f.monthBookedCredits(t))
	}
	if state := readState(t, f.path); state.attempt != ledger.StateReleased ||
		state.reservation != "released" || state.request != ledger.RequestFailed {
		t.Fatalf("unexpected ledger state: %+v", state)
	}
}

func TestCreditQuotaErrorIsTolerated(t *testing.T) {
	b := creditBehavior()
	b.QuotaErr = &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "credits"}
	f := newCreditFixture(t, b, testCreditMonth)
	resp := f.run(t, order("r-1", "t"))

	if resp.Status != "ok" {
		t.Fatalf("a missing quota interface must not block a bounded credit order: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "quota: not retrievable, the local credit limit is the only bound") {
		t.Errorf("missing uncertainty: %v", resp.Uncertainties)
	}
	if f.monthBookedCredits(t) != testCreditCost {
		t.Errorf("credits booked = %d, want %d", f.monthBookedCredits(t), testCreditCost)
	}
}

func TestCreditDuplicateReplaysWithoutSecondSend(t *testing.T) {
	f := newCreditFixture(t, creditBehavior(), testCreditMonth)
	first := f.run(t, order("r-1", "draft a unit test"))
	second := f.run(t, order("r-1", "draft a unit test"))

	if first.Result != second.Result || !second.Duplicate {
		t.Fatalf("duplicate was not replayed: %s", second.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
	if f.monthBookedCredits(t) != testCreditCost {
		t.Errorf("credits booked = %d, want a single booking", f.monthBookedCredits(t))
	}
}

func TestUSDRouteNeverReportsCredits(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	resp := f.run(t, order("r-1", "t"))

	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.Credits != nil {
		t.Fatalf("a USD route must not report credits: %s", resp.JSON())
	}
	if strings.Contains(resp.JSON(), "credits") {
		t.Errorf("the USD response mentions credits: %s", resp.JSON())
	}
	if f.monthBooked(t) != testCost {
		t.Errorf("month booked = %d, want the reported cost %d", f.monthBooked(t), testCost)
	}
}

// estimateProvider replaces the estimate of the scripted provider, so that
// impossible combinations of the two units can be offered.
type estimateProvider struct {
	*mock.Provider
	estimate provider.Estimate
}

func (p estimateProvider) Estimate(provider.Request) (provider.Estimate, error) {
	return p.estimate, nil
}

func newEstimateFixture(t *testing.T, est provider.Estimate) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	prov := estimateProvider{
		Provider: mock.New("mock", true, creditBehavior()),
		estimate: est,
	}
	svc, err := execute.New(execute.Config{
		Ledger:                led,
		Provider:              prov,
		Profiles:              testProfiles(),
		DefaultProfile:        testProfile,
		Limits:                creditLimits(),
		MonthLimitNano:        testMonth,
		MonthLimitNanoCredits: testCreditMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, prov: prov.Provider, led: led, path: path}
}

func TestCreditEstimateMustBeEnforceableAndSeparate(t *testing.T) {
	cases := []struct {
		name   string
		est    provider.Estimate
		scope  string
		detail string
	}{
		{
			name: "usd and credits mixed",
			est: provider.Estimate{ExpectedNanoUSD: testBound, BoundNanoUSD: testBound, Verified: true,
				Basis: "mixed", Credits: &provider.CreditEstimate{Bound: testCreditBound, Basis: "mixed"}},
			scope:  "budget",
			detail: "usd and credits must not be mixed",
		},
		{
			name:   "credit bound without an amount",
			est:    provider.Estimate{Basis: "credits", Credits: &provider.CreditEstimate{Basis: "no bound"}},
			scope:  "credits",
			detail: "no enforceable credit bound",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newEstimateFixture(t, tc.est)
			resp := f.run(t, order("r-1", "t"))
			if !resp.IsError() || resp.Error.Code != execute.CodeBudgetUnverified ||
				resp.Error.Scope != tc.scope || resp.Error.Detail != tc.detail {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
				t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
			}
		})
	}
}

// Regression for L-2: a USD cap named on a credit route cannot be honoured, so
// the order is refused instead of being billed in a different unit.
func TestCreditRouteRejectsAnExplicitUSDBudget(t *testing.T) {
	f := newCreditFixture(t, creditBehavior(), testCreditMonth)
	raw := json.RawMessage(`{"request_id":"r-usd","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"0.01"}}`)
	resp := f.run(t, raw)

	if !resp.IsError() || resp.Error.Code != policy.CodeValidation ||
		resp.Error.Scope != "budget.usd" || resp.Error.Detail != "not used on a credit route" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
		t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
	}
	if f.monthBooked(t) != 0 || f.monthBookedCredits(t) != 0 {
		t.Errorf("the refused order was booked: usd %d, credits %d", f.monthBooked(t), f.monthBookedCredits(t))
	}

	ok := f.run(t, json.RawMessage(`{"request_id":"r-credit","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"credits":"1.00"}}`))
	if ok.Status != "ok" {
		t.Fatalf("a credit cap on the credit route was refused: %s", ok.JSON())
	}
}
func TestInvalidJSONBooksCreditsOnlyOnce(t *testing.T) {
	f := newCreditFixture(t, creditBehavior(), testCreditMonth)
	raw := json.RawMessage(`{"request_id":"credit-json","task":"t","cloud_allowed":true,"data_class":"synthetic","format":"json"}`)
	first, duplicate := f.run(t, raw), f.run(t, raw)
	if first.ResultStatus != "invalid" || !first.IsError() || first.Usage == nil ||
		first.Usage.Credits == nil || first.Usage.Credits.Amount != "0.12" {
		t.Fatalf("unexpected result: %s", first.JSON())
	}
	if !duplicate.Duplicate || duplicate.ResultStatus != "invalid" ||
		f.monthBookedCredits(t) != testCreditCost || f.monthBooked(t) != 0 || f.prov.Calls() != 1 {
		t.Fatalf("invalid result was not settled exactly once: %s", duplicate.JSON())
	}
}
