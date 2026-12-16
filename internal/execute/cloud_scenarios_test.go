package execute_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/mock"
)

// The cloud scenarios cover the dynamic selection of phase 2 end to end: the
// configured priority and cost rank decide across local and cloud routes (the
// standard order is local 10, OpenRouter 20, Qoder 30), a released cloud route
// serves only orders that authorize cloud and carry a permitted data class,
// and after one dispatched order there is no second attempt, no fallback and
// no double booking. Every provider call that a scenario does not expect
// fails the test through the call counters.

const (
	cloudBound  = int64(5_000_000)
	cloudCredit = int64(300_000)
)

// cloudProfiles builds the profile table of a routes-mode fixture: the default
// profile stays provider-less and every route gets its pinned profile.
func cloudProfiles(routes []pool.Route) map[string]policy.Profile {
	profiles := map[string]policy.Profile{
		testProfile: {
			Name: testProfile, Quality: policy.QualityStandard, Cloud: false,
			DefaultOutputTokens: 256,
		},
	}
	for _, r := range routes {
		profiles[r.Name] = policy.Profile{
			Name: r.Name, Quality: r.Quality, Cloud: r.Provider.Cloud(),
			Provider:            r.Provider.Name(),
			Model:               r.Model,
			DefaultOutputTokens: 256,
		}
	}
	return profiles
}

// scenarioFixture wires a real pool as the selector of the execute service.
type scenarioFixture struct {
	svc       *execute.Service
	pl        *pool.Pool
	led       *ledger.Ledger
	path      string
	byName    map[string]*mock.Provider
	probeDown map[string]bool
}

// newScenario builds the service. Every route provider is a scripted mock; the
// qoder route is credit billed and has no quota interface, like the real
// control channel.
func newScenario(t *testing.T, monthCredits int64, routes []pool.Route) *scenarioFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	byName := map[string]*mock.Provider{}
	down := map[string]bool{}
	for _, r := range routes {
		if m, ok := r.Provider.(*mock.Provider); ok {
			byName[r.Name] = m
		}
	}
	pl, err := pool.New(pool.Config{
		Routes:         routes,
		DefaultProfile: testProfile,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if down[r.Name] {
				return provider.QuotaState{}, errors.New("host is off")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := execute.New(execute.Config{
		Ledger:                led,
		Selector:              pl,
		Profiles:              cloudProfiles(routes),
		DefaultProfile:        testProfile,
		Limits:                testLimitsWithCredits(),
		MonthLimitNano:        testMonth,
		MonthLimitNanoCredits: monthCredits,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &scenarioFixture{svc: svc, pl: pl, led: led, path: path, byName: byName, probeDown: down}
}

func (f *scenarioFixture) setDown(names ...string) *scenarioFixture {
	for _, name := range names {
		f.probeDown[name] = true
	}
	f.pl.ProbeAll(context.Background())
	return f
}

func (f *scenarioFixture) probeAll() *scenarioFixture {
	f.pl.ProbeAll(context.Background())
	return f
}

func (f *scenarioFixture) run(t *testing.T, raw json.RawMessage) execute.Response {
	t.Helper()
	return f.svc.Execute(context.Background(), testClient, raw)
}

func localOrder(requestID, task string) json.RawMessage {
	return json.RawMessage(`{"request_id":"` + requestID + `","task":"` + task + `"}`)
}

func cloudOrder(requestID, task string) json.RawMessage {
	return json.RawMessage(`{"request_id":"` + requestID + `","task":"` + task + `","cloud_allowed":true,"data_class":"synthetic"}`)
}

func (f *scenarioFixture) attempts(t *testing.T) int {
	t.Helper()
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(f.path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	var n int
	if err := side.QueryRow(`SELECT COUNT(*) FROM attempts`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func localRoute(name, quality string, priority, costRank int, b mock.Behavior) pool.Route {
	return pool.Route{
		Name: name, Profile: name, Pool: true, Quality: quality,
		Priority: priority, CostRank: costRank, Model: name + "-model",
		Provider: mock.New(name, false, b),
	}
}

func cloudRoute(name, quality string, priority, costRank int, b mock.Behavior) pool.Route {
	return pool.Route{
		Name: name, Profile: name, Pool: true, Quality: quality,
		Priority: priority, CostRank: costRank, Model: name + "-model",
		Provider: mock.New(name, true, b),
	}
}

func localBehavior() mock.Behavior {
	b := defaultBehavior()
	b.Subprovider = "local"
	return b
}

func testLimitsWithCredits() policy.Limits {
	lim := testLimits()
	lim.RequestLimitNanoCredits = cloudBound
	return lim
}

func openRouterBehavior() mock.Behavior {
	b := defaultBehavior()
	b.Model = "openrouter-model"
	b.Subprovider = "azure"
	return b
}

func qoderBehavior() mock.Behavior {
	return mock.Behavior{
		Content:         "qoder result",
		Model:           "qoder-model",
		InputTokens:     100,
		OutputTokens:    60,
		HasUsage:        true,
		CostNano:        0,
		CreditBilled:    true,
		CreditBoundNano: cloudBound,
		CreditNano:      cloudCredit,
		HasCredits:      true,
		CreditSource:    "reported",
		QuotaErr:        errors.New("no headless quota interface"),
	}
}

func qoderExhaustedBehavior() mock.Behavior {
	b := qoderBehavior()
	b.Content = ""
	b.Err = &provider.Error{Code: provider.CodeBudgetBlocked, Scope: "credits", Sent: true,
		Detail: "insufficient credits"}
	return b
}

// TestScenarioBasaltAvailableServesLocally is the first qualification case: in
// the standard order (local 10, OpenRouter 20) an available local engine
// serves every order, with and without cloud_allowed.
func TestScenarioBasaltAvailableServesLocally(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 10, 0, localBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 20, 0, openRouterBehavior()),
	}).probeAll()

	resp := f.run(t, localOrder("r-basalt-1", "draft"))
	if resp.IsError() || resp.Provider != "basalt" {
		t.Fatalf("basalt did not serve the order: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("an available local route let the cloud route infer: %d calls", f.byName["openrouter"].Calls())
	}

	resp = f.run(t, cloudOrder("r-basalt-2", "draft"))
	if resp.IsError() || resp.Provider != "basalt" {
		t.Fatalf("cloud_allowed must not override a suitable local route: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the cloud route inferred despite an available local route: %d calls", f.byName["openrouter"].Calls())
	}
}

// TestScenarioMayaAvailableByPriority is the second qualification case: among
// available local engines the configured priority and cost rank decide.
func TestScenarioMayaAvailableByPriority(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 200, 0, localBehavior()),
		localRoute("maya", policy.QualityStandard, 10, 5, localBehavior()),
	}).probeAll()

	resp := f.run(t, localOrder("r-maya-1", "draft"))
	if resp.IsError() || resp.Provider != "maya" {
		t.Fatalf("maya was not selected by priority: %s", resp.JSON())
	}
	if f.byName["basalt"].Calls() != 0 {
		t.Fatalf("the lower priority engine inferred: %d calls", f.byName["basalt"].Calls())
	}
}

// TestScenarioLocalPCOffAuthorizesCloud is the third qualification case: with
// the local PC off a released cloud route serves a cloud_allowed order; the
// same order without cloud_allowed is refused before anything is reserved.
func TestScenarioLocalPCOffAuthorizesCloud(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 100, 0, localBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
	}).setDown("basalt")

	resp := f.run(t, cloudOrder("r-off-1", "draft"))
	if resp.IsError() || resp.Provider != "qoder" {
		t.Fatalf("the released cloud route did not serve the order: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the second cloud route inferred: %d calls", f.byName["openrouter"].Calls())
	}

	resp = f.run(t, localOrder("r-off-2", "draft"))
	if !resp.IsError() || resp.Error.Code != policy.CodeNoModel {
		t.Fatalf("an order without cloud_allowed reached a cloud route: %s", resp.JSON())
	}
	if f.byName["qoder"].Calls() != 1 {
		t.Fatalf("unexpected qoder call count: %d", f.byName["qoder"].Calls())
	}
}

// TestScenarioQoderAvailableOpenRouterDisabled is the fourth qualification
// case: only the routes the operator enabled exist for the selection.
func TestScenarioQoderAvailableOpenRouterDisabled(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderBehavior()),
	}).setDown("basalt", "maya")

	resp := f.run(t, cloudOrder("r-qoder-1", "draft"))
	if resp.IsError() || resp.Provider != "qoder" {
		t.Fatalf("the qoder route did not serve the order: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.Credits == nil || resp.Usage.Credits.Amount == "" {
		t.Fatalf("the credit usage was not reported: %s", resp.JSON())
	}
}

// TestScenarioQoderQuotaExhausted is the fifth qualification case: a credit
// route that fails after dispatch ends the order once. No second attempt, no
// fallback, and the same request id replays the unresolved state.
func TestScenarioQoderQuotaExhausted(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderExhaustedBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
	}).probeAll()

	raw := cloudOrder("r-exhausted-1", "draft")
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != provider.CodeBudgetBlocked {
		t.Fatalf("the exhausted route was not reported: %s", resp.JSON())
	}
	if resp.ProviderDispatch == "sent" {
		t.Errorf("an unanswered credit failure must not claim a confirmed send: %s", resp.JSON())
	}
	if resp.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1", resp.Attempts)
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the failed order fell back to the next cloud route: %d calls", f.byName["openrouter"].Calls())
	}
	if f.byName["qoder"].Calls() != 1 {
		t.Fatalf("the provider was called %d times, want 1", f.byName["qoder"].Calls())
	}
	if n := f.attempts(t); n != 1 {
		t.Fatalf("the ledger holds %d attempts, want 1", n)
	}
	replay := f.run(t, raw)
	if !replay.IsError() || replay.Error.Code != execute.CodeUnresolved || !replay.Duplicate {
		t.Fatalf("the replay did not protect the reservation: %s", replay.JSON())
	}
	if f.byName["qoder"].Calls() != 1 || f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the replay sent again: %d/%d", f.byName["qoder"].Calls(), f.byName["openrouter"].Calls())
	}
}

// TestScenarioOpenRouterExplicitlyAllowed is the sixth qualification case: the
// USD route books the reported cost once and replays without a second send.
func TestScenarioOpenRouterExplicitlyAllowed(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 5, 0, openRouterBehavior()),
	}).setDown("basalt", "maya")

	raw := cloudOrder("r-or-1", "draft")
	resp := f.run(t, raw)
	if resp.IsError() || resp.Provider != "openrouter" {
		t.Fatalf("the openrouter route did not serve the order: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.CostUSD == "" || resp.Usage.CostSource != "reported" {
		t.Fatalf("the reported cost was not booked: %s", resp.JSON())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("the ledger holds %d attempts, want 1", f.attempts(t))
	}
	replay := f.run(t, raw)
	if replay.IsError() || !replay.Duplicate || replay.Result != resp.Result {
		t.Fatalf("the replay did not return the stored outcome: %s", replay.JSON())
	}
	if f.byName["openrouter"].Calls() != 1 {
		t.Fatalf("the replay sent again: %d calls", f.byName["openrouter"].Calls())
	}
}

// TestScenarioCloudNotAllowedNeverSelected is the seventh qualification case:
// without cloud_allowed a cloud route is never a candidate, even when it is
// the only available route.
func TestScenarioCloudNotAllowedNeverSelected(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 5, 0, openRouterBehavior()),
	}).probeAll()

	resp := f.run(t, localOrder("r-no-cloud-1", "draft"))
	if !resp.IsError() || resp.Error.Code != policy.CodeNoModel {
		t.Fatalf("an unauthorized order reached the cloud route: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the cloud route inferred: %d calls", f.byName["openrouter"].Calls())
	}
	if n := f.attempts(t); n != 0 {
		t.Fatalf("a refused order reserved %d attempts", n)
	}
}

// TestScenarioAllProvidersUnavailable is the eighth qualification case: an
// empty pool refuses the order without calls and without reservations.
func TestScenarioAllProvidersUnavailable(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 100, 0, localBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderBehavior()),
	}).setDown("basalt", "qoder")

	resp := f.run(t, cloudOrder("r-none-1", "draft"))
	if !resp.IsError() || resp.Error.Code != policy.CodeNoModel {
		t.Fatalf("an order against a dead pool was not refused: %s", resp.JSON())
	}
	if f.byName["basalt"].Calls() != 0 || f.byName["qoder"].Calls() != 0 {
		t.Fatalf("a refused order reached a provider")
	}
	if n := f.attempts(t); n != 0 {
		t.Fatalf("a refused order reserved %d attempts", n)
	}
}

// TestScenarioTimeoutAndUnclearDispatch is the ninth qualification case: a
// timeout after dispatch holds the reservation, reports an unclear dispatch
// and never retries — not on the same route and not on any other route.
func TestScenarioTimeoutAndUnclearDispatch(t *testing.T) {
	timeoutBehavior := func() mock.Behavior {
		b := localBehavior()
		b.Err = &provider.Error{Code: provider.CodeTimeout, Scope: "request", Sent: true}
		return b
	}
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 10, 0, timeoutBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 20, 0, openRouterBehavior()),
	}).probeAll()

	raw := cloudOrder("r-timeout-1", "draft")
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != provider.CodeTimeout {
		t.Fatalf("the timeout was not reported: %s", resp.JSON())
	}
	if resp.ProviderDispatch != "possibly_sent" {
		t.Fatalf("an unclear dispatch must be reported as possibly sent: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the timeout fell back to the cloud route: %d calls", f.byName["openrouter"].Calls())
	}
	replay := f.run(t, raw)
	if !replay.IsError() || replay.Error.Code != execute.CodeUnresolved || !replay.Duplicate {
		t.Fatalf("the replay did not protect the unclear order: %s", replay.JSON())
	}
	if f.byName["basalt"].Calls() != 1 || f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the replay sent again: %d/%d", f.byName["basalt"].Calls(), f.byName["openrouter"].Calls())
	}
}

// TestScenarioNoDoubleBookingAfterFailure is the tenth qualification case: a
// failed dispatch with unknown consumption stays held in the credit unit, the
// month total does not book a second time and the route is not blocked.
func TestScenarioNoDoubleBookingAfterFailure(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderExhaustedBehavior()),
	}).probeAll()

	raw := cloudOrder("r-double-1", "draft")
	first := f.run(t, raw)
	second := f.run(t, raw)
	if !first.IsError() || !second.IsError() || !second.Duplicate {
		t.Fatalf("unexpected outcomes: %s / %s", first.JSON(), second.JSON())
	}
	booked, err := f.led.MonthBookedCredits(context.Background(), "2006-01")
	if err != nil {
		t.Fatal(err)
	}
	if booked != 0 {
		t.Fatalf("unknown consumption was booked: %d", booked)
	}
	if n := f.attempts(t); n != 1 {
		t.Fatalf("the ledger holds %d attempts, want 1", n)
	}
}

// TestScenarioNoFallbackAfterDispatchAfterLocalFailure is the explicit
// distinction the work order demands: a selection that considered a failed
// cloud route once never re-selects after the dispatch, so a healthy second
// cloud route stays untouched.
func TestScenarioNoFallbackAfterDispatchAfterLocalFailure(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("basalt", policy.QualityStandard, 100, 0, localBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 5, 0, qoderExhaustedBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
	}).setDown("basalt")

	resp := f.run(t, cloudOrder("r-nofallback-1", "draft"))
	if !resp.IsError() || resp.Error.Code != provider.CodeBudgetBlocked {
		t.Fatalf("the failed route was not reported: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 {
		t.Fatalf("the healthy cloud route inferred after a failed dispatch: %d calls", f.byName["openrouter"].Calls())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("the ledger holds %d attempts, want 1", f.attempts(t))
	}
}
