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
	testBound   = int64(1_000_000)
	testCost    = int64(200_000)
	testMonth   = int64(10_000_000)
	testClient  = "codex"
	testProfile = "default"
)

func testLimits() policy.Limits {
	return policy.Limits{
		MaxTaskBytes:     2000,
		MaxContextBytes:  4000,
		MaxOutputTokens:  2048,
		DefaultTimeoutMS: 2000,
		MaxTimeoutMS:     10_000,
		RequestLimitNano: 5_000_000,
	}
}

func testProfiles() map[string]policy.Profile {
	return map[string]policy.Profile{
		testProfile: {
			Name: testProfile, Quality: policy.QualityStandard, Cloud: true,
			Provider: "mock", Model: "mock-model", DefaultOutputTokens: 256,
		},
	}
}

func defaultBehavior() mock.Behavior {
	remaining := int64(5_000_000)
	return mock.Behavior{
		Content:      "draft result",
		Model:        "mock-model",
		Subprovider:  "local",
		InputTokens:  120,
		OutputTokens: 80,
		CostNano:     testCost,
		HasUsage:     true,
		BoundNano:    testBound,
		Verified:     true,
		Quota:        provider.QuotaState{Verified: true, RemainingNano: &remaining},
	}
}

type fixture struct {
	svc  *execute.Service
	prov *mock.Provider
	led  *ledger.Ledger
	path string
}

func newFixture(t *testing.T, b mock.Behavior) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	return newService(t, led, path, b, testMonth)
}

func newService(t *testing.T, led *ledger.Ledger, path string, b mock.Behavior, monthLimit int64) *fixture {
	t.Helper()
	prov := mock.New("mock", true, b)
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       prov,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: monthLimit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{svc: svc, prov: prov, led: led, path: path}
}

func order(requestID, task string) json.RawMessage {
	return json.RawMessage(`{"request_id":"` + requestID + `","task":"` + task + `","cloud_allowed":true}`)
}

func (f *fixture) run(t *testing.T, raw json.RawMessage) execute.Response {
	t.Helper()
	return f.svc.Execute(context.Background(), testClient, raw)
}

func (f *fixture) monthBooked(t *testing.T) int64 {
	t.Helper()
	booked, err := f.led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	return booked
}

func TestExecuteBooksReportedCostOnce(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	resp := f.run(t, order("r-1", "draft a unit test"))

	if resp.Status != "ok" || resp.IsError() {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Result != "draft result" || resp.Provider != "mock" || resp.Model != "mock-model" {
		t.Errorf("unexpected payload: %s", resp.JSON())
	}
	if resp.Attempts != 1 || resp.Usage == nil {
		t.Fatalf("unexpected attempts or usage: %s", resp.JSON())
	}
	if resp.Usage.CostUSD != "0.0002" || resp.Usage.ReservedUSD != "0.001" || resp.Usage.CostSource != "reported" {
		t.Errorf("unexpected usage: %s", resp.JSON())
	}
	if resp.Usage.InputTokens == nil || *resp.Usage.InputTokens != 120 {
		t.Errorf("input tokens not reported: %s", resp.JSON())
	}
	if len(resp.Uncertainties) != 0 {
		t.Errorf("unexpected uncertainties: %v", resp.Uncertainties)
	}
	if f.prov.Calls() != 1 || f.prov.QuotaCalls() != 1 {
		t.Errorf("provider calls = %d, key checks = %d", f.prov.Calls(), f.prov.QuotaCalls())
	}
	if booked := f.monthBooked(t); booked != testCost {
		t.Errorf("month booked = %d, want the reported cost %d", booked, testCost)
	}
	if strings.Contains(resp.JSON(), "draft a unit test") {
		t.Error("response repeats the prompt")
	}
}

func TestExecuteRejectionsNeverReachTheProvider(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		code string
	}{
		{"missing task", `{"request_id":"r-1","cloud_allowed":true}`, policy.CodeValidation},
		{"bad request id", `{"request_id":"r 1","task":"t","cloud_allowed":true}`, policy.CodeValidation},
		{"unknown field", `{"request_id":"r-1","task":"t","cloud_allowed":true,"x":1}`, policy.CodeValidation},
		{"blocked data", `{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"business"}`, policy.CodeDataClass},
		{"cloud not approved", `{"request_id":"r-1","task":"t"}`, policy.CodeCloud},
		{"quality too high", `{"request_id":"r-1","task":"t","cloud_allowed":true,"min_quality":"high"}`, policy.CodeNoModel},
		{"unknown profile", `{"request_id":"r-1","task":"t","cloud_allowed":true,"profile":"other"}`, policy.CodeValidation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, defaultBehavior())
			resp := f.run(t, json.RawMessage(tc.raw))
			if !resp.IsError() || resp.Error.Code != tc.code {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			if resp.Attempts != 0 {
				t.Errorf("attempts = %d, want 0", resp.Attempts)
			}
			if f.prov.Calls() != 0 || f.prov.QuotaCalls() != 0 {
				t.Errorf("provider was contacted: calls %d, key checks %d", f.prov.Calls(), f.prov.QuotaCalls())
			}
			if n, err := f.led.CountRequests(context.Background()); err != nil || n != 0 {
				t.Errorf("rejected order was persisted: %d, err %v", n, err)
			}
		})
	}
}

func TestExecuteRequiresVerifiedEstimate(t *testing.T) {
	b := defaultBehavior()
	b.Verified = false
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != execute.CodeBudgetUnverified {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("provider was called %d times", f.prov.Calls())
	}
}

func TestExecuteKeyCheckFailureReleasesTheReservation(t *testing.T) {
	b := defaultBehavior()
	b.QuotaErr = &provider.Error{Code: provider.CodeAuthFailed, Scope: "key", Detail: "key rejected"}
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != provider.CodeAuthFailed {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("inference was sent after a failed key check: %d", f.prov.Calls())
	}
	if booked := f.monthBooked(t); booked != 0 {
		t.Errorf("month booked = %d, want 0", booked)
	}
}

func TestExecuteUnverifiedKeyLimitReleases(t *testing.T) {
	b := defaultBehavior()
	b.Quota = provider.QuotaState{Verified: false}
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != execute.CodeBudgetUnverified || resp.Error.Scope != "key" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 || f.monthBooked(t) != 0 {
		t.Errorf("calls = %d, booked = %d", f.prov.Calls(), f.monthBooked(t))
	}
}

func TestExecuteKeyBudgetBelowBoundReleases(t *testing.T) {
	b := defaultBehavior()
	remaining := int64(100_000)
	b.Quota = provider.QuotaState{Verified: true, RemainingNano: &remaining}
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != execute.CodeBudgetExceeded || resp.Error.Scope != "key" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 || f.monthBooked(t) != 0 {
		t.Errorf("calls = %d, booked = %d", f.prov.Calls(), f.monthBooked(t))
	}
}

func TestExecuteProviderErrorBeforeSendReleases(t *testing.T) {
	b := defaultBehavior()
	b.Err = &provider.Error{Code: provider.CodeUnavailable, Scope: "provider", Sent: false}
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != provider.CodeUnavailable {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if booked := f.monthBooked(t); booked != 0 {
		t.Errorf("month booked = %d, want 0", booked)
	}
	if len(resp.Uncertainties) != 0 {
		t.Errorf("an unsent order must not claim unknown cost: %v", resp.Uncertainties)
	}
}

func TestExecuteProviderErrorAfterSendKeepsTheBound(t *testing.T) {
	b := defaultBehavior()
	b.Err = &provider.Error{Code: provider.CodeInvalidResponse, Scope: "provider", Sent: true}
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != provider.CodeInvalidResponse {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if booked := f.monthBooked(t); booked != testBound {
		t.Errorf("month booked = %d, want the bound %d", booked, testBound)
	}
	if len(resp.Uncertainties) == 0 {
		t.Error("unknown billing after a send must be reported as uncertainty")
	}
}

func TestExecuteUnknownUsageKeepsTheBoundAndFlagsIt(t *testing.T) {
	b := defaultBehavior()
	b.UnknownUsage = true
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if resp.Status != "ok" || resp.Result != "draft result" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.CostUSD != "" || resp.Usage.CostSource != "unknown" {
		t.Fatalf("unknown cost must not be shown as a value: %s", resp.JSON())
	}
	if len(resp.Uncertainties) == 0 {
		t.Error("missing uncertainty for unknown cost")
	}
	if booked := f.monthBooked(t); booked != testBound {
		t.Errorf("month booked = %d, want the bound %d", booked, testBound)
	}
}

func TestExecuteTimeoutKeepsTheBound(t *testing.T) {
	b := defaultBehavior()
	b.Delay = 400 * time.Millisecond
	f := newFixture(t, b)
	raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"timeout_ms":60}`)
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != provider.CodeTimeout {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if booked := f.monthBooked(t); booked != testBound {
		t.Errorf("month booked = %d, want the bound %d", booked, testBound)
	}
}

func TestExecuteCancellationKeepsTheBound(t *testing.T) {
	b := defaultBehavior()
	b.Delay = 400 * time.Millisecond
	f := newFixture(t, b)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()
	resp := f.svc.Execute(ctx, testClient, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != provider.CodeCancelled {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if booked := f.monthBooked(t); booked != testBound {
		t.Errorf("month booked = %d, want the bound %d", booked, testBound)
	}
}

func TestExecuteDuplicateReplaysWithoutSecondSend(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	first := f.run(t, order("r-1", "draft a unit test"))
	second := f.run(t, order("r-1", "draft a unit test"))
	if first.Result != second.Result || !second.Duplicate {
		t.Fatalf("duplicate was not replayed: %s", second.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
	if booked := f.monthBooked(t); booked != testCost {
		t.Errorf("month booked = %d, want a single booking", booked)
	}
}

func TestExecuteReusedRequestIDWithOtherInputIsRejected(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	f.run(t, order("r-1", "task one"))
	resp := f.run(t, order("r-1", "task two"))
	if !resp.IsError() || resp.Error.Code != execute.CodeDuplicateMismatch {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

func TestExecuteEnforcesOrderBudget(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"budget":{"usd":"0.0001"}}`)
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != execute.CodeBudgetExceeded || resp.Error.Scope != "request" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("provider calls = %d", f.prov.Calls())
	}
}

func TestExecuteEnforcesMonthLimit(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	f.monthLimitForTest(t, testBound)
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
}

func TestExecuteOverrunBlocksTheRoute(t *testing.T) {
	b := defaultBehavior()
	b.CostNano = 2 * testBound
	f := newFixture(t, b)
	resp := f.run(t, order("r-1", "t"))
	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "reported cost exceeded the reserved bound") {
		t.Errorf("overrun not reported: %v", resp.Uncertainties)
	}
	if booked := f.monthBooked(t); booked != 2*testBound {
		t.Errorf("month booked = %d, want the reported overrun", booked)
	}
	blocked := f.run(t, order("r-2", "t"))
	if !blocked.IsError() || blocked.Error.Code != execute.CodeRouteBlocked {
		t.Fatalf("route was not blocked: %s", blocked.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

func TestExecuteStopsAcceptingDuringShutdown(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	f.svc.BeginShutdown()
	resp := f.run(t, order("r-1", "t"))
	if !resp.IsError() || resp.Error.Code != execute.CodeShuttingDown {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("provider calls = %d", f.prov.Calls())
	}
	if !f.svc.WaitIdle(context.Background()) {
		t.Error("WaitIdle reported a busy service")
	}
}

func TestExecuteSurvivesRestartAndReplaysStoredOutcome(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	first := newService(t, led, path, defaultBehavior(), testMonth)
	resp := first.run(t, order("r-1", "t"))
	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if err := led.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err := reopened.Recover(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	second := newService(t, reopened, path, defaultBehavior(), testMonth)
	replay := second.run(t, order("r-1", "t"))
	if !replay.Duplicate || replay.Result != resp.Result {
		t.Fatalf("stored outcome was not replayed: %s", replay.JSON())
	}
	if second.prov.Calls() != 0 {
		t.Errorf("provider was called after restart: %d", second.prov.Calls())
	}
}

func TestExecuteRecoversInterruptedOrderWithoutResend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	ctx := context.Background()
	led, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer led.Close()

	raw := order("r-1", "t")
	in, violation := policy.Parse(raw, testLimits(), testProfiles(), testProfile)
	if violation != nil {
		t.Fatalf("test input invalid: %+v", violation)
	}
	window := time.Now().UTC().Format("2006-01")
	sent, err := led.Reserve(ctx, ledger.ReserveInput{
		Client: testClient, RequestID: in.RequestID, Fingerprint: in.Fingerprint, Profile: in.Profile,
		DataClass: in.DataClass, CloudAllowed: in.CloudAllowed, Provider: "mock", RequestedModel: "mock-model",
		BoundNano: testBound, RequestLimitNano: in.BudgetNano, MonthWindow: window, MonthLimitNano: testMonth,
		Now: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := led.MarkSent(ctx, sent.AttemptPK, time.Now()); err != nil {
		t.Fatal(err)
	}
	report, err := led.Recover(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if report.Held != 1 || report.Released != 0 {
		t.Fatalf("unexpected recovery report: %+v", report)
	}

	f := newService(t, led, path, defaultBehavior(), testMonth)
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != execute.CodeUnresolved || !resp.Duplicate {
		t.Fatalf("interrupted order was not reported as unresolved: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Errorf("unresolved order was resent: %d calls", f.prov.Calls())
	}
}

func TestExecuteRetriesAfterProvenUnsentInterruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	ctx := context.Background()
	led, err := ledger.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer led.Close()

	raw := order("r-1", "t")
	in, violation := policy.Parse(raw, testLimits(), testProfiles(), testProfile)
	if violation != nil {
		t.Fatalf("test input invalid: %+v", violation)
	}
	if _, err := led.Reserve(ctx, ledger.ReserveInput{
		Client: testClient, RequestID: in.RequestID, Fingerprint: in.Fingerprint, Profile: in.Profile,
		DataClass: in.DataClass, CloudAllowed: in.CloudAllowed, Provider: "mock", RequestedModel: "mock-model",
		BoundNano: testBound, RequestLimitNano: in.BudgetNano,
		MonthWindow: time.Now().UTC().Format("2006-01"), MonthLimitNano: testMonth, Now: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	report, err := led.Recover(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if report.Released != 1 {
		t.Fatalf("unexpected recovery report: %+v", report)
	}

	f := newService(t, led, path, defaultBehavior(), testMonth)
	resp := f.run(t, raw)
	if resp.Status != "ok" || resp.Duplicate {
		t.Fatalf("retry after a proven unsent attempt failed: %s", resp.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

func (f *fixture) monthLimitForTest(t *testing.T, limit int64) {
	t.Helper()
	svc, err := execute.New(execute.Config{
		Ledger:         f.led,
		Provider:       f.prov,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = svc
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
