package execute_test

import (
	"testing"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
)

// The provider order scenarios exercise the free order end to end through the
// execute service and the real pool: local, OpenRouter and Qoder compete in
// one candidate list, the configured priority decides, cloud authorisation
// stays mandatory, and after a dispatched or unclear order no second route is
// tried and nothing is booked twice.

// TestScenarioStandardOrderLocalOpenRouterQoder is the standard 10/20/30
// order: local serves while available, OpenRouter takes over only after local
// is down, Qoder only after both are down.
func TestScenarioStandardOrderLocalOpenRouterQoder(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		localRoute("local", policy.QualityStandard, 10, 0, localBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 20, 0, openRouterBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 30, 0, qoderBehavior()),
	}).probeAll()

	resp := f.run(t, cloudOrder("r-order-std-1", "draft"))
	if resp.IsError() || resp.Provider != "local" {
		t.Fatalf("standard order did not select local first: %s", resp.JSON())
	}
	f.setDown("local")
	resp = f.run(t, cloudOrder("r-order-std-2", "draft"))
	if resp.IsError() || resp.Provider != "openrouter" {
		t.Fatalf("standard order did not select openrouter second: %s", resp.JSON())
	}
	f.setDown("openrouter")
	resp = f.run(t, cloudOrder("r-order-std-3", "draft"))
	if resp.IsError() || resp.Provider != "qoder" {
		t.Fatalf("standard order did not select qoder third: %s", resp.JSON())
	}
	if f.byName["local"].Calls() != 1 || f.byName["openrouter"].Calls() != 1 || f.byName["qoder"].Calls() != 1 {
		t.Fatalf("unexpected call counts: local=%d openrouter=%d qoder=%d",
			f.byName["local"].Calls(), f.byName["openrouter"].Calls(), f.byName["qoder"].Calls())
	}
	if f.attempts(t) != 3 {
		t.Fatalf("attempts = %d, want 3 (one per successful order)", f.attempts(t))
	}
}

// TestScenarioOpenRouterLocalQoderOrder proves a cloud-first configuration:
// OpenRouter 10 serves an authorised cloud order while the local route is
// healthy (30), and an order without cloud_allowed still stays local.
func TestScenarioOpenRouterLocalQoderOrder(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 40, 0, qoderBehavior()),
	}).probeAll()

	resp := f.run(t, cloudOrder("r-order-or-1", "draft"))
	if resp.IsError() || resp.Provider != "openrouter" {
		t.Fatalf("openrouter-first cloud order: %s", resp.JSON())
	}
	if f.byName["local"].Calls() != 0 || f.byName["qoder"].Calls() != 0 {
		t.Fatalf("order fell through to another route: local=%d qoder=%d",
			f.byName["local"].Calls(), f.byName["qoder"].Calls())
	}
	resp = f.run(t, localOrder("r-order-or-2", "draft"))
	if resp.IsError() || resp.Provider != "local" {
		t.Fatalf("local order without cloud_allowed: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 1 {
		t.Fatalf("openrouter was called for a local order: %d", f.byName["openrouter"].Calls())
	}
}

// TestScenarioQoderOpenRouterLocalOrder covers the third arrangement: Qoder
// 10 wins an authorised cloud order, OpenRouter 20 and local 30 stay unused.
func TestScenarioQoderOpenRouterLocalOrder(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("qoder", policy.QualityHigh, 10, 0, qoderBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 20, 0, openRouterBehavior()),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
	}).probeAll()

	resp := f.run(t, cloudOrder("r-order-q-1", "draft"))
	if resp.IsError() || resp.Provider != "qoder" {
		t.Fatalf("qoder-first cloud order: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.Credits == nil || resp.Usage.Credits.Amount == "" {
		t.Fatalf("the credit usage was not reported: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 || f.byName["local"].Calls() != 0 {
		t.Fatalf("qoder-first order reached another route: openrouter=%d local=%d",
			f.byName["openrouter"].Calls(), f.byName["local"].Calls())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("attempts = %d, want 1", f.attempts(t))
	}
}

// TestScenarioCloudFirstWithoutCloudAllowedRefusesWhenLocalIsDown keeps the
// decisive gate: cloud-first never turns cloud_allowed=false into a cloud
// dispatch. Without a local route the order is refused before reservation and
// dispatch; with cloud_allowed the same pool serves OpenRouter.
func TestScenarioCloudFirstWithoutCloudAllowedRefusesWhenLocalIsDown(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
	}).setDown("local")

	resp := f.run(t, localOrder("r-order-gate-1", "draft"))
	if !resp.IsError() || resp.Error.Code != policy.CodeNoModel {
		t.Fatalf("order without cloud_allowed was not refused: %s", resp.JSON())
	}
	if f.attempts(t) != 0 {
		t.Fatalf("a refused order reserved %d attempts", f.attempts(t))
	}
	if f.byName["openrouter"].Calls() != 0 || f.byName["local"].Calls() != 0 {
		t.Fatalf("a refused order reached a provider")
	}
	resp = f.run(t, cloudOrder("r-order-gate-2", "draft"))
	if resp.IsError() || resp.Provider != "openrouter" {
		t.Fatalf("authorised cloud-first order: %s", resp.JSON())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("attempts = %d, want 1", f.attempts(t))
	}
}

// TestScenarioCloudFirstNoFallbackAfterUnclearDispatch covers the no-fallback
// contract under cloud-first: OpenRouter 10 is dispatched once and ends
// unclear; the healthy local route 30 and Qoder 40 stay untouched, the replay
// returns the stored unresolved state, and nothing is booked twice.
func TestScenarioCloudFirstNoFallbackAfterUnclearDispatch(t *testing.T) {
	timeout := openRouterBehavior()
	timeout.Err = &provider.Error{Code: provider.CodeTimeout, Scope: "request", Sent: true}
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, timeout),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
		cloudRoute("qoder", policy.QualityHigh, 40, 0, qoderBehavior()),
	}).probeAll()

	raw := cloudOrder("r-order-nofallback-1", "draft")
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error.Code != provider.CodeTimeout {
		t.Fatalf("the timeout was not reported: %s", resp.JSON())
	}
	if resp.ProviderDispatch != "possibly_sent" {
		t.Fatalf("an unclear dispatch must be reported as possibly sent: %s", resp.JSON())
	}
	if f.byName["local"].Calls() != 0 || f.byName["qoder"].Calls() != 0 {
		t.Fatalf("the unclear order fell back: local=%d qoder=%d",
			f.byName["local"].Calls(), f.byName["qoder"].Calls())
	}
	if f.byName["openrouter"].Calls() != 1 || f.attempts(t) != 1 {
		t.Fatalf("calls=%d attempts=%d, want 1/1", f.byName["openrouter"].Calls(), f.attempts(t))
	}
	replay := f.run(t, raw)
	if !replay.IsError() || replay.Error.Code != execute.CodeUnresolved || !replay.Duplicate {
		t.Fatalf("the replay did not protect the unclear order: %s", replay.JSON())
	}
	if f.byName["openrouter"].Calls() != 1 || f.byName["local"].Calls() != 0 || f.byName["qoder"].Calls() != 0 {
		t.Fatalf("the replay sent again: openrouter=%d local=%d qoder=%d",
			f.byName["openrouter"].Calls(), f.byName["local"].Calls(), f.byName["qoder"].Calls())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("the replay booked again: attempts = %d", f.attempts(t))
	}
}

// TestScenarioCloudFirstNoDoubleBooking keeps the once-only booking under
// cloud-first: the same request id replays the stored outcome and the cloud
// provider is called exactly once.
func TestScenarioCloudFirstNoDoubleBooking(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("openrouter", policy.QualityHigh, 10, 0, openRouterBehavior()),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
	}).probeAll()

	raw := cloudOrder("r-order-book-1", "draft")
	first := f.run(t, raw)
	if first.IsError() || first.Provider != "openrouter" {
		t.Fatalf("first cloud-first order failed: %s", first.JSON())
	}
	second := f.run(t, raw)
	if !second.Duplicate || second.Result != first.Result {
		t.Fatalf("the replay did not return the stored outcome: %s", second.JSON())
	}
	if f.byName["openrouter"].Calls() != 1 || f.attempts(t) != 1 {
		t.Fatalf("the replay sent or booked again: calls=%d attempts=%d",
			f.byName["openrouter"].Calls(), f.attempts(t))
	}
}

// TestScenarioQoderFirstNoFallbackAfterFailure is the cloud-first failure
// case: Qoder 10 fails after dispatch, OpenRouter 20 stays healthy and
// untouched, and the ledger holds exactly one attempt.
func TestScenarioQoderFirstNoFallbackAfterFailure(t *testing.T) {
	f := newScenario(t, testMonth, []pool.Route{
		cloudRoute("qoder", policy.QualityHigh, 10, 0, qoderExhaustedBehavior()),
		cloudRoute("openrouter", policy.QualityHigh, 20, 0, openRouterBehavior()),
		localRoute("local", policy.QualityStandard, 30, 0, localBehavior()),
	}).probeAll()

	resp := f.run(t, cloudOrder("r-order-qfail-1", "draft"))
	if !resp.IsError() || resp.Error.Code != provider.CodeBudgetBlocked {
		t.Fatalf("the failed route was not reported: %s", resp.JSON())
	}
	if f.byName["openrouter"].Calls() != 0 || f.byName["local"].Calls() != 0 {
		t.Fatalf("a failed cloud-first order fell back: openrouter=%d local=%d",
			f.byName["openrouter"].Calls(), f.byName["local"].Calls())
	}
	if f.attempts(t) != 1 {
		t.Fatalf("attempts = %d, want 1", f.attempts(t))
	}
}
