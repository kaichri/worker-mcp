package execute_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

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
	return json.RawMessage(`{"request_id":"` + requestID + `","task":"` + task + `","cloud_allowed":true,"data_class":"synthetic"}`)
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
	// The engine reported no output token count, so the answer length cannot
	// be verified against the order limit: the answer is only an unconfirmed
	// draft and the order stays an error, never complete.
	if resp.Status != "error" || !resp.IsError() || resp.ResultStatus != "unconfirmed" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "draft result" {
		t.Fatalf("the unconfirmed answer was not kept as a draft: %s", resp.JSON())
	}
	if resp.Error == nil || resp.Error.Code != execute.CodeOutputUnconfirmed || resp.Error.Scope != "result" {
		t.Fatalf("missing output confirmation error: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.CostUSD != "" || resp.Usage.CostSource != "unknown" {
		t.Fatalf("unknown cost must not be shown as a value: %s", resp.JSON())
	}
	if resp.Usage.OutputTokens != nil {
		t.Fatalf("the missing output count must stay unknown: %s", resp.JSON())
	}
	if !contains(resp.Uncertainties, "output_tokens: unknown") {
		t.Errorf("missing uncertainty for the unknown output count: %v", resp.Uncertainties)
	}
	if !contains(resp.Uncertainties, "cost: unknown, reservation stays bound") {
		t.Errorf("missing uncertainty for the unknown cost: %v", resp.Uncertainties)
	}
	if booked := f.monthBooked(t); booked != testBound {
		t.Errorf("month booked = %d, want the bound %d", booked, testBound)
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

func TestExecuteTimeoutKeepsTheBound(t *testing.T) {
	b := defaultBehavior()
	b.Delay = 400 * time.Millisecond
	f := newFixture(t, b)
	raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"synthetic","timeout_ms":60}`)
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
	raw := json.RawMessage(`{"request_id":"r-1","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"0.0001"}}`)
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

// hookProvider wraps the scripted provider so that tests can cancel a client
// context at a defined point of an order.
type hookProvider struct {
	base         *mock.Provider
	quota        func(ctx context.Context, base *mock.Provider) (provider.QuotaState, error)
	estimateHook func()
	inferHook    func(ctx context.Context)
	afterInfer   func()
}

func (h *hookProvider) Name() string { return h.base.Name() }
func (h *hookProvider) Cloud() bool  { return h.base.Cloud() }

func (h *hookProvider) Capabilities() provider.Capabilities {
	return h.base.Capabilities()
}

func (h *hookProvider) Estimate(req provider.Request) (provider.Estimate, error) {
	if h.estimateHook != nil {
		h.estimateHook()
	}
	return h.base.Estimate(req)
}

func (h *hookProvider) Quota(ctx context.Context) (provider.QuotaState, error) {
	if h.quota != nil {
		return h.quota(ctx, h.base)
	}
	return h.base.Quota(ctx)
}

func (h *hookProvider) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if h.inferHook != nil {
		h.inferHook(ctx)
	}
	res, err := h.base.Infer(ctx, req)
	if h.afterInfer != nil {
		h.afterInfer()
	}
	return res, err
}

func (h *hookProvider) Calls() int64 { return h.base.Calls() }

func newHookService(t *testing.T, prov *hookProvider) (*execute.Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       prov,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, path
}

type dbState struct {
	attempt     string
	reservation string
	request     string
}

func readState(t *testing.T, path string) dbState {
	t.Helper()
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	var s dbState
	if err := side.QueryRow(`SELECT state FROM attempts ORDER BY id DESC LIMIT 1`).Scan(&s.attempt); err != nil {
		t.Fatal(err)
	}
	if err := side.QueryRow(
		`SELECT state FROM reservations WHERE window = 'request' ORDER BY id DESC LIMIT 1`).Scan(&s.reservation); err != nil {
		t.Fatal(err)
	}
	if err := side.QueryRow(`SELECT status FROM requests ORDER BY id DESC LIMIT 1`).Scan(&s.request); err != nil {
		t.Fatal(err)
	}
	return s
}

// Regression for H-1: a client that cancels after the send must still close the
// attempt, without waiting for a restart.
func TestExecuteCancelAfterSendSettlesWithoutRestart(t *testing.T) {
	b := defaultBehavior()
	b.Delay = 200 * time.Millisecond
	started := make(chan struct{})
	prov := &hookProvider{base: mock.New("mock", true, b), inferHook: func(context.Context) { close(started) }}
	svc, path := newHookService(t, prov)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan execute.Response, 1)
	go func() { done <- svc.Execute(ctx, testClient, order("cancel-1", "t")) }()
	<-started
	cancel()
	resp := <-done

	if !resp.IsError() || resp.Error.Code != provider.CodeCancelled {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	state := readState(t, path)
	if state.attempt != ledger.StateHeld || state.reservation != "held" || state.request != ledger.RequestUnresolved {
		t.Fatalf("attempt stayed open after the client cancelled: %+v", state)
	}
	dup := svc.Execute(context.Background(), testClient, order("cancel-1", "t"))
	if !dup.IsError() || dup.Error.Code != execute.CodeUnresolved || !dup.Duplicate {
		t.Fatalf("duplicate did not report unresolved billing: %s", dup.JSON())
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

func TestExecuteCancelBeforeSendReleasesAndAllowsRetry(t *testing.T) {
	b := defaultBehavior()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prov := &hookProvider{base: mock.New("mock", true, b), quota: func(ctx context.Context,
		base *mock.Provider) (provider.QuotaState, error) {
		cancel()
		return base.Quota(ctx)
	}}
	svc, path := newHookService(t, prov)

	resp := svc.Execute(ctx, testClient, order("cancel-2", "t"))
	if !resp.IsError() || resp.Error.Code != provider.CodeCancelled {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	state := readState(t, path)
	if state.attempt != ledger.StateReleased || state.reservation != "released" || state.request != ledger.RequestFailed {
		t.Fatalf("unsent attempt was not released: %+v", state)
	}
	if prov.Calls() != 0 {
		t.Errorf("provider was called although the client cancelled first: %d", prov.Calls())
	}

	retry := svc.Execute(context.Background(), testClient, order("cancel-2", "t"))
	if retry.Status != "ok" || retry.Duplicate {
		t.Fatalf("retry after an unsent attempt failed: %s", retry.JSON())
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

func TestExecuteCancelAfterResultStillBooks(t *testing.T) {
	b := defaultBehavior()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prov := &hookProvider{base: mock.New("mock", true, b), afterInfer: cancel}
	svc, path := newHookService(t, prov)

	resp := svc.Execute(ctx, testClient, order("cancel-3", "t"))
	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	state := readState(t, path)
	if state.attempt != ledger.StateBooked || state.reservation != "booked" || state.request != ledger.RequestCompleted {
		t.Fatalf("a delivered result was not booked: %+v", state)
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

// Regression for H-1: a client that cancels while the closing ledger write is
// waiting for the database lock must not lose the settlement.
func TestExecuteCancelDuringSettlementStillClosesTheAttempt(t *testing.T) {
	b := defaultBehavior()
	prov := &hookProvider{base: mock.New("mock", true, b)}
	svc, path := newHookService(t, prov)

	blocker, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()

	held := make(chan *sql.Tx, 1)
	prov.afterInfer = func() {
		tx, err := blocker.BeginTx(context.Background(), nil)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := tx.ExecContext(context.Background(), `UPDATE requests SET status = status`); err != nil {
			t.Error(err)
			_ = tx.Rollback()
			return
		}
		held <- tx
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan execute.Response, 1)
	go func() { done <- svc.Execute(ctx, testClient, order("settle-1", "t")) }()

	tx := <-held
	select {
	case resp := <-done:
		t.Fatalf("the order finished before the settlement could be blocked: %s", resp.JSON())
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case resp := <-done:
		t.Fatalf("the settlement ended with the client context: %s", resp.JSON())
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	resp := <-done
	if resp.Status != "ok" {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	state := readState(t, path)
	if state.attempt != ledger.StateBooked || state.reservation != "booked" || state.request != ledger.RequestCompleted {
		t.Fatalf("settlement was lost: %+v", state)
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

func TestExecuteShutdownWithOrderInFlightSettles(t *testing.T) {
	b := defaultBehavior()
	b.Delay = 200 * time.Millisecond
	started := make(chan struct{})
	prov := &hookProvider{base: mock.New("mock", true, b), inferHook: func(context.Context) { close(started) }}
	svc, path := newHookService(t, prov)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan execute.Response, 1)
	go func() { done <- svc.Execute(ctx, testClient, order("shutdown-1", "t")) }()
	<-started
	svc.BeginShutdown()
	cancel()
	<-done

	state := readState(t, path)
	if state.attempt != ledger.StateHeld || state.reservation != "held" || state.request != ledger.RequestUnresolved {
		t.Fatalf("order in flight at shutdown stayed open: %+v", state)
	}
	if !svc.WaitIdle(context.Background()) {
		t.Error("order still in flight after shutdown")
	}
	next := svc.Execute(context.Background(), testClient, order("shutdown-2", "t"))
	if !next.IsError() || next.Error.Code != execute.CodeShuttingDown {
		t.Fatalf("new order accepted during shutdown: %s", next.JSON())
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

// Regression for L-4: an order that already passed the entry check must not
// start once the shutdown began while it waited for the execution slot.
func TestOrderWaitingForTheSlotDoesNotStartAfterShutdown(t *testing.T) {
	b := defaultBehavior()
	entered := make(chan struct{}, 2)
	holding := make(chan struct{}, 1)
	release := make(chan struct{})
	prov := &hookProvider{
		base:         mock.New("mock", true, b),
		estimateHook: func() { entered <- struct{}{} },
		inferHook: func(context.Context) {
			holding <- struct{}{}
			<-release
		},
	}
	svc, path := newHookService(t, prov)

	first := make(chan execute.Response, 1)
	go func() { first <- svc.Execute(context.Background(), testClient, order("slot-1", "t")) }()
	<-entered
	<-holding

	second := make(chan execute.Response, 1)
	go func() { second <- svc.Execute(context.Background(), testClient, order("slot-2", "t")) }()
	<-entered

	svc.BeginShutdown()
	close(release)

	if resp := <-first; resp.Status != "ok" {
		t.Fatalf("the first order failed: %s", resp.JSON())
	}
	resp := <-second
	if !resp.IsError() || resp.Error.Code != execute.CodeShuttingDown {
		t.Fatalf("an order started after the shutdown began: %s", resp.JSON())
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	var requests int
	if err := side.QueryRow(`SELECT COUNT(*) FROM requests`).Scan(&requests); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Errorf("requests in the ledger = %d, want 1", requests)
	}
}

func TestExecuteRetryAfterReleasedRejection(t *testing.T) {
	b := defaultBehavior()
	failed := false
	prov := &hookProvider{base: mock.New("mock", true, b), quota: func(ctx context.Context,
		base *mock.Provider) (provider.QuotaState, error) {
		if !failed {
			failed = true
			return provider.QuotaState{}, &provider.Error{Code: provider.CodeAuthFailed, Scope: "key"}
		}
		return base.Quota(ctx)
	}}
	svc, path := newHookService(t, prov)

	first := svc.Execute(context.Background(), testClient, order("retry-1", "t"))
	if !first.IsError() || first.Error.Code != provider.CodeAuthFailed {
		t.Fatalf("unexpected first response: %s", first.JSON())
	}
	if state := readState(t, path); state.attempt != ledger.StateReleased {
		t.Fatalf("rejected attempt was not released: %+v", state)
	}

	second := svc.Execute(context.Background(), testClient, order("retry-1", "t"))
	if second.Status != "ok" || second.Duplicate {
		t.Fatalf("retry after a released rejection failed: %s", second.JSON())
	}
	if prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", prov.Calls())
	}
}

func TestExecuteBooksInvalidJSONAtReportedCost(t *testing.T) {
	b := defaultBehavior()
	b.Content = "not valid JSON"
	f := newFixture(t, b)
	raw := json.RawMessage(`{"request_id":"json-1","task":"t","cloud_allowed":true,"data_class":"synthetic","format":"json"}`)
	resp := f.run(t, raw)
	if resp.ResultStatus != "invalid" || !resp.IsError() || resp.Error.Code != execute.CodeOutputInvalid {
		t.Fatalf("unexpected response: %s", resp.JSON())
	}
	if replay := f.run(t, raw); !replay.Duplicate || replay.ResultStatus != "invalid" {
		t.Fatalf("unexpected replay: %s", replay.JSON())
	}
	if f.monthBooked(t) != testCost || f.prov.Calls() != 1 {
		t.Fatal("invalid answer must book the reported cost exactly once")
	}
}

// cappedProvider wraps a mock provider with a capability contract.
type cappedProvider struct {
	*mock.Provider
	caps provider.Capabilities
}

func (c *cappedProvider) Capabilities() provider.Capabilities { return c.caps }

// routeSelector is a scripted selector.
type routeSelector struct {
	prov  provider.Provider
	info  provider.RouteInfo
	err   error
	calls int
}

func (s *routeSelector) SelectOrder(context.Context, policy.Input) (provider.Provider,
	provider.RouteInfo, error) {
	s.calls++
	return s.prov, s.info, s.err
}

// TestSelectorRoutesTheOrder covers the multi-route execution: the selected
// route names the provider and model that the ledger books and the response
// reports.
func TestSelectorRoutesTheOrder(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	sel := &routeSelector{prov: f.prov, info: provider.RouteInfo{Route: "basalt", Model: "basalt-1"}}
	svc, err := execute.New(execute.Config{
		Ledger:         f.led,
		Selector:       sel,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := svc.Execute(context.Background(), testClient, order("r-sel-1", "draft"))
	if resp.IsError() {
		t.Fatalf("the order failed: %s", resp.JSON())
	}
	if resp.Provider != "mock" || resp.Model != "mock-model" {
		t.Fatalf("the response lost the engine identity: %s", resp.JSON())
	}
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(f.path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	var bookedProvider, bookedModel string
	if err := side.QueryRow(`SELECT provider, requested_model FROM attempts ORDER BY id DESC LIMIT 1`).
		Scan(&bookedProvider, &bookedModel); err != nil {
		t.Fatal(err)
	}
	if bookedProvider != "mock" || bookedModel != "basalt-1" {
		t.Fatalf("the ledger booked %s/%s, want mock/basalt-1", bookedProvider, bookedModel)
	}
	if sel.calls != 1 {
		t.Errorf("selection calls = %d, want 1", sel.calls)
	}
}

// TestSelectorFailureRefusesWithoutReserving is the negative test: a failed
// selection reserves nothing, so the same request id can be sent again.
func TestSelectorFailureRefusesWithoutReserving(t *testing.T) {
	f := newFixture(t, defaultBehavior())
	sel := &routeSelector{err: errors.New("no route")}
	svc, err := execute.New(execute.Config{
		Ledger:         f.led,
		Selector:       sel,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := order("r-sel-2", "draft")
	if resp := svc.Execute(context.Background(), testClient, raw); !resp.IsError() ||
		resp.Error.Code != policy.CodeNoModel {
		t.Fatalf("selection error not mapped: %s", resp.JSON())
	}
	if f.prov.Calls() != 0 {
		t.Fatalf("a refused order reached the provider: %d calls", f.prov.Calls())
	}
	sel.err, sel.prov, sel.info = nil, f.prov, provider.RouteInfo{Route: "basalt", Model: "basalt-1"}
	if resp := svc.Execute(context.Background(), testClient, raw); resp.IsError() {
		t.Fatalf("the retry after a failed selection was treated as a duplicate: %s", resp.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", f.prov.Calls())
	}
}

// TestAmbiguousStopOnEmptyAnswerIsTruncated covers the capability contract at
// the classification boundary: an empty answer with finish reason stop is
// truncated on a route that declares stop ambiguous, and stays invalid on a
// route without a contract.
func TestAmbiguousStopOnEmptyAnswerIsTruncated(t *testing.T) {
	b := defaultBehavior()
	b.Content = " "
	capped := &cappedProvider{Provider: mock.New("mock", true, b), caps: provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishAmbiguous},
	}}
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer led.Close()
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       capped,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := svc.Execute(context.Background(), testClient, order("r-stop-1", "draft"))
	if !resp.IsError() || resp.Error.Code != execute.CodeOutputTruncated {
		t.Fatalf("ambiguous stop not treated as truncated: %s", resp.JSON())
	}

	plain := mock.New("mock", true, b)
	led2, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer led2.Close()
	svc2, err := execute.New(execute.Config{
		Ledger:         led2,
		Provider:       plain,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp2 := svc2.Execute(context.Background(), testClient, order("r-stop-2", "draft"))
	if !resp2.IsError() || resp2.Error.Code != execute.CodeOutputInvalid {
		t.Fatalf("no contract must keep the v0.0.5 reading: %s", resp2.JSON())
	}
}

// TestAmbiguousStopWithUsableAnswerIsUnconfirmedDraft covers the non-empty case
// on an ambiguous route: only a confirmed finish reason yields complete, so the
// answer is kept separately as a draft and the order reports OUTPUT_UNCONFIRMED.
func TestAmbiguousStopWithUsableAnswerIsUnconfirmedDraft(t *testing.T) {
	b := defaultBehavior()
	capped := &cappedProvider{Provider: mock.New("mock", true, b), caps: provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishAmbiguous},
	}}
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer led.Close()
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       capped,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := svc.Execute(context.Background(), testClient, order("r-stop-3", "draft"))
	if !resp.IsError() || resp.Error.Code != execute.CodeOutputUnconfirmed || resp.ResultStatus != "unconfirmed" {
		t.Fatalf("an ambiguous stop was reported as complete: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != b.Content {
		t.Fatalf("the unconfirmed text was not kept separately as a draft: %s", resp.JSON())
	}
	found := false
	for _, note := range resp.Uncertainties {
		if strings.Contains(note, `finish_reason "stop" is not confirmed`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("the ambiguous stop was not declared: %v", resp.Uncertainties)
	}

	// A route without a capability contract also never claims complete: an
	// unknown finish semantics is treated as ambiguous.
	led2, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer led2.Close()
	unknown := &cappedProvider{Provider: mock.New("mock", true, defaultBehavior()), caps: provider.Capabilities{}}
	svc2, err := execute.New(execute.Config{
		Ledger:         led2,
		Provider:       unknown,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp2 := svc2.Execute(context.Background(), testClient, order("r-stop-4", "draft"))
	if !resp2.IsError() || resp2.Error.Code != execute.CodeOutputUnconfirmed ||
		resp2.ResultStatus != "unconfirmed" || resp2.Draft == "" {
		t.Fatalf("an undeclared finish semantics was reported as complete: %s", resp2.JSON())
	}
}

// switchedProvider wraps the mock and marks every answer as coming from
// another allowed model than the probed one.
type switchedProvider struct{ base *mock.Provider }

func (s *switchedProvider) Name() string                        { return s.base.Name() }
func (s *switchedProvider) Cloud() bool                         { return s.base.Cloud() }
func (s *switchedProvider) Capabilities() provider.Capabilities { return s.base.Capabilities() }
func (s *switchedProvider) Estimate(req provider.Request) (provider.Estimate, error) {
	return s.base.Estimate(req)
}
func (s *switchedProvider) Quota(ctx context.Context) (provider.QuotaState, error) {
	return s.base.Quota(ctx)
}
func (s *switchedProvider) Calls() int64 { return s.base.Calls() }
func (s *switchedProvider) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	res, err := s.base.Infer(ctx, req)
	res.ModelSwitched = true
	return res, err
}

// TestSwitchedModelAnswerStaysUnconfirmed keeps the completion state bound to
// the probed model: an answer from another allowed model carries stop, but the
// route's finish semantics were confirmed for the requested model only, so the
// answer is presented as an unconfirmed draft, never as complete (review P1-1).
func TestSwitchedModelAnswerStaysUnconfirmed(t *testing.T) {
	prov := &switchedProvider{base: mock.New("mock", true, defaultBehavior())}
	led, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       prov,
		Profiles:       testProfiles(),
		DefaultProfile: testProfile,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := svc.Execute(context.Background(), testClient, order("switch-1", "draft a unit test"))
	if resp.Status == "ok" {
		t.Fatalf("a switched-model answer was presented as ok: %s", resp.JSON())
	}
	if resp.ResultStatus != "unconfirmed" {
		t.Fatalf("result status = %q, want unconfirmed", resp.ResultStatus)
	}
	if resp.Draft != "draft result" {
		t.Fatalf("the answer text was lost: %s", resp.JSON())
	}
	found := false
	for _, note := range resp.Uncertainties {
		if strings.Contains(note, "another model") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the completion uncertainty is missing: %s", resp.JSON())
	}
}
