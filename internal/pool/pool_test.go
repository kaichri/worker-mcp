package pool_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
)

// stub is a scripted route provider with mutable availability and an optional
// capability contract. Every Infer call is a test failure: selection must
// never send anything.
type stub struct {
	name  string
	cloud bool
	fail  bool
	calls int
	caps  provider.Capabilities
}

func (s *stub) Name() string    { return s.name }
func (s *stub) Cloud() bool     { return s.cloud }
func (s *stub) Close()          {}
func (s *stub) InferCalls() int { return s.calls }

func (s *stub) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{BoundNanoUSD: 1000, Verified: true, Basis: "test"}, nil
}

func (s *stub) Quota(context.Context) (provider.QuotaState, error) {
	if s.fail {
		return provider.QuotaState{}, errors.New("dial refused")
	}
	return provider.QuotaState{}, nil
}

func (s *stub) Infer(context.Context, provider.Request) (provider.Result, error) {
	s.calls++
	return provider.Result{}, errors.New("selection must never call Infer")
}

func (s *stub) Capabilities() provider.Capabilities { return s.caps }

func route(name, profile string, member bool, quality string, p provider.Provider) pool.Route {
	return pool.Route{
		Name: name, Profile: profile, Pool: member, Quality: quality,
		Model: name + "-model", Priority: 100, Provider: p,
	}
}

// routePriority builds a route with an explicit priority. The free provider
// order tests use it to arrange the same three provider kinds in different
// orders without changing anything else.
func routePriority(name, profile string, member bool, quality string, priority int, p provider.Provider) pool.Route {
	r := route(name, profile, member, quality, p)
	r.Priority = priority
	return r
}

// freeOrderRoutes builds one local, one OpenRouter and one Qoder route with
// full capability contracts. The map carries the stubs by route name so that
// every test can check that selection never called Infer.
func freeOrderRoutes(priorities map[string]int) ([]pool.Route, map[string]*stub) {
	caps := provider.Capabilities{
		FinishReasons:    map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
		ContextTokens:    262144,
		MaxOutputTokens:  4096,
		ReasoningEfforts: []string{"low", "medium", "high"},
	}
	stubs := map[string]*stub{
		"local":      {name: "local", caps: caps},
		"openrouter": {name: "openrouter", cloud: true, caps: caps},
		"qoder":      {name: "qoder", cloud: true, caps: caps},
	}
	routes := []pool.Route{
		routePriority("local", "local", true, policy.QualityStandard, priorities["local"], stubs["local"]),
		routePriority("openrouter", "openrouter", true, policy.QualityHigh, priorities["openrouter"], stubs["openrouter"]),
		routePriority("qoder", "qoder", true, policy.QualityHigh, priorities["qoder"], stubs["qoder"]),
	}
	return routes, stubs
}

func order(minQuality, effort string) policy.Input {
	in := policy.Input{
		RequestID: "r-1", Profile: "default", MinQuality: minQuality,
		MaxOutputTokens: 512, CloudAllowed: false, DataClassExplicit: true,
	}
	in.Task = "do something"
	in.ReasoningEffort = effort
	return in
}

// TestSelectIsDeterministicForTheSameSnapshot covers the pool contract: the
// same order against the same snapshot selects the same route, one hundred
// times, regardless of map iteration order.
func TestSelectIsDeterministicForTheSameSnapshot(t *testing.T) {
	live := &stub{name: "basalt"}
	backup := &stub{name: "maya"}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, live),
			route("maya", "maya", true, policy.QualityHigh, backup),
		},
		DefaultProfile: "default",
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		Probe: func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	first, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, ""))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		prov, info2, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, ""))
		if err != nil {
			t.Fatal(err)
		}
		if prov != first || info2 != info {
			t.Fatalf("iteration %d selected %v, want %v", i, info2, info)
		}
	}
	if info.Route != "maya" {
		t.Fatalf("selected %q, want the higher quality route", info.Route)
	}
}

// TestSelectSkipsUnavailableRoutes covers the fail-fast rule: a route whose
// last probe failed is not selected while another route is available, and a
// pool without any available route refuses the order without sending.
func TestSelectSkipsUnavailableRoutes(t *testing.T) {
	down := &stub{name: "basalt", fail: true}
	live := &stub{name: "maya"}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, down),
			route("maya", "maya", true, policy.QualityStandard, live),
		},
		DefaultProfile: "default",
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if r.Provider == down {
				return provider.QuotaState{}, errors.New("dial refused")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	_, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, ""))
	if err != nil {
		t.Fatal(err)
	}
	if info.Route != "maya" {
		t.Fatalf("selected %q, want the available route", info.Route)
	}

	alone, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("basalt", "basalt", true, policy.QualityStandard, down)},
		DefaultProfile: "default",
		Probe: func(context.Context, pool.Route) (provider.QuotaState, error) {
			return provider.QuotaState{}, errors.New("down")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	alone.ProbeAll(context.Background())
	if _, _, err := alone.SelectOrder(context.Background(), order(policy.QualityStandard, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("err = %v, want ErrNoRoute", err)
	}
}

// TestSelectSkipsBlockedRoutes covers the pool lock: a route blocked in the
// ledger is not selected, dynamically or pinned.
func TestSelectSkipsBlockedRoutes(t *testing.T) {
	blocked := &stub{name: "basalt"}
	other := &stub{name: "maya"}
	blocks := map[pool.BlockKey]string{{Provider: "basalt", Model: "basalt-model"}: "overrun"}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, blocked),
			route("maya", "maya", true, policy.QualityStandard, other),
		},
		DefaultProfile: "default",
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return blocks, nil
		},
		Probe: func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	_, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, ""))
	if err != nil {
		t.Fatal(err)
	}
	if info.Route != "maya" {
		t.Fatalf("selected %q, want the unblocked route", info.Route)
	}
	pinned := order(policy.QualityStandard, "")
	pinned.Profile = "basalt"
	if _, _, err := pl.SelectOrder(context.Background(), pinned); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("pinned blocked selection must be refused: err = %v", err)
	}
	// The suitability view reports the same refusal with its reason. A pinned
	// profile lists every route; only the pinned route is evaluated, the rest
	// carry unknown_profile.
	suit := pl.Suitability(pinned)
	var basalt *pool.Suitability
	for i := range suit {
		if suit[i].Route == "basalt" {
			basalt = &suit[i]
		}
	}
	if basalt == nil || basalt.Eligible {
		t.Fatalf("pinned blocked suitability for basalt = %+v", suit)
	}
	if !reasonHas(basalt.Reasons, "blocked") {
		t.Fatalf("reasons = %v, want blocked", basalt.Reasons)
	}
}

// TestSelectFiltersByContract covers the capability based filters: quality
// level, reasoning effort, context size and output limit.
func TestSelectFiltersByContract(t *testing.T) {
	low := &stub{name: "low", caps: provider.Capabilities{ContextTokens: 1000, MaxOutputTokens: 256,
		ReasoningEfforts: []string{"low"}}}
	high := &stub{name: "high", caps: provider.Capabilities{ContextTokens: 8000, MaxOutputTokens: 4096,
		ReasoningEfforts: []string{"low", "high"}}}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("low", "low", true, policy.QualityLow, low),
			route("high", "high", true, policy.QualityHigh, high),
		},
		DefaultProfile: "default",
		Probe:          func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, info, err := pl.SelectOrder(context.Background(), order(policy.QualityHigh, "")); err != nil || info.Route != "high" {
		t.Fatalf("min quality met by the high route: %v, %v, %v", info, err, info.Route)
	}
	onlyLow, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("low", "low", true, policy.QualityLow, low)},
		DefaultProfile: "default",
		Probe:          func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := onlyLow.SelectOrder(context.Background(), order(policy.QualityStandard, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("min quality above the only route: err = %v, want ErrNoRoute", err)
	}
	big := order(policy.QualityLow, "")
	big.Context = string(make([]byte, 900))
	big.MaxOutputTokens = 256
	// 900 bytes of context plus the task plus the margin exceed 1000 tokens.
	if _, info, err := pl.SelectOrder(context.Background(), big); err != nil || info.Route != "high" {
		t.Fatalf("context filter: %v, %v, %v", info, err, info.Route)
	}
	wide := order(policy.QualityLow, "")
	wide.MaxOutputTokens = 1024
	if _, info, err := pl.SelectOrder(context.Background(), wide); err != nil || info.Route != "high" {
		t.Fatalf("output filter: %v, %v, %v", info, err, info.Route)
	}
	effort := order(policy.QualityLow, "high")
	if _, info, err := pl.SelectOrder(context.Background(), effort); err != nil || info.Route != "high" {
		t.Fatalf("effort filter: %v, %v, %v", info, err, info.Route)
	}
}

// TestSelectNeverUsesUnreleasedCloudRoutes keeps the activation rule: a cloud
// route that is not a pool member stays pinned-only, and cloud_allowed never
// unlocks a route that the operator did not release into the pool.
func TestSelectNeverUsesUnreleasedCloudRoutes(t *testing.T) {
	cloud := &stub{name: "openrouter", cloud: true}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("openrouter", "openrouter", false, policy.QualityHigh, cloud),
		},
		DefaultProfile: "default",
		Probe:          func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := pl.SelectOrder(context.Background(), order(policy.QualityLow, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("dynamic selection over a cloud-only pool: err = %v, want ErrNoRoute", err)
	}
	allowed := order(policy.QualityLow, "")
	allowed.CloudAllowed = true
	if _, _, err := pl.SelectOrder(context.Background(), allowed); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("cloud_allowed must not unlock the dynamic pool: err = %v", err)
	}
	pinned := order(policy.QualityLow, "")
	pinned.Profile = "openrouter"
	if _, _, err := pl.SelectOrder(context.Background(), pinned); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("pinned cloud selection without cloud_allowed must be refused: err = %v", err)
	}
	pinned.CloudAllowed = true
	pinned.DataClassExplicit = false
	if _, _, err := pl.SelectOrder(context.Background(), pinned); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("pinned cloud selection without explicit data_class must be refused: err = %v", err)
	}
	pinned.DataClassExplicit = true
	prov, info, err := pl.SelectOrder(context.Background(), pinned)
	if err != nil || prov != cloud || info.Route != "openrouter" {
		t.Fatalf("pinned cloud selection = %v, %v, %v", prov, info, err)
	}
}

// TestFreeProviderOrdering covers the free provider order: local, OpenRouter
// and Qoder are candidates in one list, sorted only by priority, cost rank,
// quality and name. The standard 10/20/30 order is local -> openrouter ->
// qoder; the same routes can be arranged in any other order, including
// cloud-first, and the next route takes over only before the dispatch when the
// preferred route is not available.
func TestFreeProviderOrdering(t *testing.T) {
	cases := []struct {
		name       string
		priorities map[string]int
		want       []string
	}{
		{
			name:       "standard local openrouter qoder",
			priorities: map[string]int{"local": 10, "openrouter": 20, "qoder": 30},
			want:       []string{"local", "openrouter", "qoder"},
		},
		{
			name:       "openrouter local qoder",
			priorities: map[string]int{"openrouter": 10, "local": 20, "qoder": 30},
			want:       []string{"openrouter", "local", "qoder"},
		},
		{
			name:       "qoder openrouter local",
			priorities: map[string]int{"qoder": 10, "openrouter": 20, "local": 30},
			want:       []string{"qoder", "openrouter", "local"},
		},
		{
			name:       "cloud-first openrouter before local",
			priorities: map[string]int{"openrouter": 5, "local": 30, "qoder": 40},
			want:       []string{"openrouter", "local", "qoder"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed := order(policy.QualityStandard, "")
			allowed.CloudAllowed = true
			allowed.DataClassExplicit = true
			for step, want := range tc.want {
				down := map[string]bool{}
				for _, name := range tc.want[:step] {
					down[name] = true
				}
				routes, stubs := freeOrderRoutes(tc.priorities)
				pl, err := pool.New(pool.Config{
					Routes:         routes,
					DefaultProfile: "default",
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
				pl.ProbeAll(context.Background())
				prov, info, err := pl.SelectOrder(context.Background(), allowed)
				if err != nil || info.Route != want {
					t.Fatalf("step %d: selected %q (%v), want %q (err %v)", step, info.Route, prov, want, err)
				}
				if prov != stubs[want] {
					t.Fatalf("step %d: provider mismatch for route %q", step, want)
				}
				for name, s := range stubs {
					if s.InferCalls() != 0 {
						t.Fatalf("step %d: selection called Infer on %s", step, name)
					}
				}
			}
			// With every route down the order is refused before any dispatch.
			routes, stubs := freeOrderRoutes(tc.priorities)
			pl, err := pool.New(pool.Config{
				Routes:         routes,
				DefaultProfile: "default",
				Probe: func(context.Context, pool.Route) (provider.QuotaState, error) {
					return provider.QuotaState{}, errors.New("down")
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			pl.ProbeAll(context.Background())
			if _, _, err := pl.SelectOrder(context.Background(), allowed); !errors.Is(err, pool.ErrNoRoute) {
				t.Fatalf("all routes down: err = %v, want ErrNoRoute", err)
			}
			for name, s := range stubs {
				if s.InferCalls() != 0 {
					t.Fatalf("all routes down: Infer called on %s", name)
				}
			}
		})
	}
}

// TestCloudFirstNeverBypassesCloudGate covers the decisive safety rule for a
// higher cloud priority: a cloud route is still a candidate only when the
// order carries cloud_allowed and an explicit data class. Without both the
// selection stays local or refuses; priority numbers never unlock cloud.
func TestCloudFirstNeverBypassesCloudGate(t *testing.T) {
	priorities := map[string]int{"openrouter": 10, "qoder": 20, "local": 30}
	routes, stubs := freeOrderRoutes(priorities)
	pl, err := pool.New(pool.Config{
		Routes:         routes,
		DefaultProfile: "default",
		Probe:          func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())

	// Without cloud_allowed the local route wins although both cloud routes
	// have a higher priority.
	noCloud := order(policy.QualityStandard, "")
	prov, info, err := pl.SelectOrder(context.Background(), noCloud)
	if err != nil || info.Route != "local" || prov != stubs["local"] {
		t.Fatalf("cloud-first without cloud_allowed selected %q (%v, err %v)", info.Route, prov, err)
	}
	// cloud_allowed without an explicit data class also stays local.
	implicit := order(policy.QualityStandard, "")
	implicit.CloudAllowed = true
	implicit.DataClassExplicit = false
	if _, info, err := pl.SelectOrder(context.Background(), implicit); err != nil || info.Route != "local" {
		t.Fatalf("cloud-first without explicit data class selected %q (err %v)", info.Route, err)
	}
	// Suitability reports every cloud route as ineligible for that order.
	for _, s := range pl.Suitability(noCloud) {
		if s.Cloud && (s.Eligible || s.Selected) {
			t.Fatalf("cloud route %q eligible without cloud_allowed: %+v", s.Route, s)
		}
	}
	// The local route is down: without cloud_allowed the order is refused
	// instead of falling into the higher-priority cloud tier.
	downLocal, _ := freeOrderRoutes(priorities)
	plDown, err := pool.New(pool.Config{
		Routes:         downLocal,
		DefaultProfile: "default",
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if r.Name == "local" {
				return provider.QuotaState{}, errors.New("host is off")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	plDown.ProbeAll(context.Background())
	if _, _, err := plDown.SelectOrder(context.Background(), noCloud); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("local down, no cloud_allowed: err = %v, want ErrNoRoute", err)
	}
	// With cloud_allowed and an explicit data class the cloud-first order is
	// real: openrouter (10) beats qoder (20) and local (30).
	allowed := noCloud
	allowed.CloudAllowed = true
	allowed.DataClassExplicit = true
	if prov, info, err := plDown.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("cloud-first allowed selected %q (%v, err %v)", info.Route, prov, err)
	}
}

// TestFreeOrderPreservesSecondarySortCriteria keeps the tie-breakers behind
// the priority: cost rank first, then quality, then the deterministic name.
func TestFreeOrderPreservesSecondarySortCriteria(t *testing.T) {
	healthy := func(context.Context, pool.Route) (provider.QuotaState, error) {
		return provider.QuotaState{}, nil
	}
	build := func(t *testing.T, routes []pool.Route) *pool.Pool {
		t.Helper()
		pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: "default", Probe: healthy})
		if err != nil {
			t.Fatal(err)
		}
		pl.ProbeAll(context.Background())
		return pl
	}
	pick := func(t *testing.T, pl *pool.Pool) string {
		t.Helper()
		_, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, ""))
		if err != nil {
			t.Fatal(err)
		}
		return info.Route
	}

	// Same priority: the lower cost rank wins even over a higher quality.
	pl := build(t, []pool.Route{
		func() pool.Route {
			r := routePriority("expensive", "expensive", true, policy.QualityHigh, 10, &stub{name: "expensive"})
			r.CostRank = 2
			return r
		}(),
		func() pool.Route {
			r := routePriority("cheap", "cheap", true, policy.QualityStandard, 10, &stub{name: "cheap"})
			r.CostRank = 1
			return r
		}(),
	})
	if got := pick(t, pl); got != "cheap" {
		t.Fatalf("cost rank tie-break selected %q, want cheap", got)
	}

	// Same priority and cost rank: the higher quality wins.
	pl = build(t, []pool.Route{
		routePriority("standard", "standard", true, policy.QualityStandard, 10, &stub{name: "standard"}),
		routePriority("high", "high", true, policy.QualityHigh, 10, &stub{name: "high"}),
	})
	if got := pick(t, pl); got != "high" {
		t.Fatalf("quality tie-break selected %q, want high", got)
	}

	// Same priority, cost rank and quality: the name is the deterministic
	// final tie-breaker.
	pl = build(t, []pool.Route{
		routePriority("beta", "beta", true, policy.QualityStandard, 10, &stub{name: "beta"}),
		routePriority("alpha", "alpha", true, policy.QualityStandard, 10, &stub{name: "alpha"}),
	})
	if got := pick(t, pl); got != "alpha" {
		t.Fatalf("name tie-break selected %q, want alpha", got)
	}
}

// TestNoPoolMemberRefusesWithoutSending covers a fully disabled pool: routes
// that are configured but not pool members never become candidates, and the
// order is refused before any dispatch.
func TestNoPoolMemberRefusesWithoutSending(t *testing.T) {
	local := &stub{name: "local", caps: provider.Capabilities{ContextTokens: 262144}}
	cloud := &stub{name: "openrouter", cloud: true, caps: provider.Capabilities{ContextTokens: 262144}}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			routePriority("local", "local", false, policy.QualityStandard, 10, local),
			routePriority("openrouter", "openrouter", false, policy.QualityHigh, 20, cloud),
		},
		DefaultProfile: "default",
		Probe:          func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	allowed := order(policy.QualityStandard, "")
	allowed.CloudAllowed = true
	if _, _, err := pl.SelectOrder(context.Background(), allowed); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("fully disabled pool: err = %v, want ErrNoRoute", err)
	}
	for _, s := range pl.Suitability(allowed) {
		if s.Eligible || s.Selected {
			t.Fatalf("route %q eligible although it is not a pool member: %+v", s.Route, s)
		}
	}
	if local.InferCalls() != 0 || cloud.InferCalls() != 0 {
		t.Fatalf("a fully disabled pool sent an inference call")
	}
}

// TestSuitabilitySelectionAgreementAcrossFreeOrders keeps the precheck/status
// view and the actual selection in agreement under every configured order:
// whatever Suitability marks as selected is the route SelectOrder returns,
// including cloud-first and cloud_allowed=false.
func TestSuitabilitySelectionAgreementAcrossFreeOrders(t *testing.T) {
	standard := map[string]int{"local": 10, "openrouter": 20, "qoder": 30}
	cloudFirst := map[string]int{"openrouter": 10, "qoder": 20, "local": 30}
	qoderFirst := map[string]int{"qoder": 10, "openrouter": 20, "local": 30}
	cases := []struct {
		name       string
		priorities map[string]int
		down       []string
		cloud      bool
		want       string
	}{
		{"standard local first", standard, nil, true, "local"},
		{"standard local down openrouter", standard, []string{"local"}, true, "openrouter"},
		{"standard two down qoder", standard, []string{"local", "openrouter"}, true, "qoder"},
		{"openrouter first", cloudFirst, nil, true, "openrouter"},
		{"openrouter first openrouter down qoder", cloudFirst, []string{"openrouter"}, true, "qoder"},
		{"openrouter first cloud down local", cloudFirst, []string{"openrouter", "qoder"}, true, "local"},
		{"qoder first", qoderFirst, nil, true, "qoder"},
		{"cloud-first without cloud_allowed stays local", cloudFirst, nil, false, "local"},
		{"cloud-first without cloud_allowed local down refuses", cloudFirst, []string{"local"}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			down := map[string]bool{}
			for _, name := range tc.down {
				down[name] = true
			}
			routes, _ := freeOrderRoutes(tc.priorities)
			pl, err := pool.New(pool.Config{
				Routes:         routes,
				DefaultProfile: "default",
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
			pl.ProbeAll(context.Background())
			in := order(policy.QualityStandard, "")
			in.CloudAllowed = tc.cloud
			in.DataClassExplicit = true

			var claimed []string
			for _, s := range pl.Suitability(in) {
				if s.Selected {
					claimed = append(claimed, s.Route)
				}
			}
			_, info, err := pl.SelectOrder(context.Background(), in)
			if tc.want == "" {
				if !errors.Is(err, pool.ErrNoRoute) {
					t.Fatalf("selection = %q (err %v), want ErrNoRoute", info.Route, err)
				}
				if len(claimed) != 0 {
					t.Fatalf("selection found nothing but suitability claimed %v", claimed)
				}
				return
			}
			if err != nil || info.Route != tc.want {
				t.Fatalf("selection = %q (err %v), want %q", info.Route, err, tc.want)
			}
			if len(claimed) != 1 || claimed[0] != tc.want {
				t.Fatalf("suitability claimed %v, selection chose %q", claimed, tc.want)
			}
		})
	}
}

// TestStaleNegativeStateIsVerifiedBeforeCloudFallback covers the freshness of
// local exclusions: a stale negative state does not hand the order to a cloud
// route unchecked. The pool probes the stale local route once; a recovered
// local route wins, a still-down local route falls through to cloud, and a
// fresh negative state falls through without a probe.
func TestStaleNegativeStateIsVerifiedBeforeCloudFallback(t *testing.T) {
	basalt := &stub{name: "basalt", caps: provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
		ContextTokens: 262144,
	}}
	openrouter := &stub{name: "openrouter", cloud: true, caps: provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
		ContextTokens: 262144,
	}}
	base := time.Now()
	offset := time.Duration(0)
	now := func() time.Time { return base.Add(offset) }
	probeCalls := 0
	localDown := true
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			routePriority("basalt", "basalt", true, policy.QualityStandard, 10, basalt),
			routePriority("openrouter", "openrouter", true, policy.QualityHigh, 20, openrouter),
		},
		DefaultProfile: "default",
		StaleAfter:     50 * time.Millisecond,
		Now:            now,
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if r.Provider.Cloud() {
				return provider.QuotaState{}, nil
			}
			probeCalls++
			if localDown {
				return provider.QuotaState{}, errors.New("host is off")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	allowed := order(policy.QualityStandard, "")
	allowed.CloudAllowed = true

	// Fresh negative state: cloud wins without touching the local route again.
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("a fresh negative state must fall through to cloud: %v, %v", info, err)
	}
	if probeCalls != 1 {
		t.Fatalf("a fresh negative state was probed again: %d calls", probeCalls)
	}

	// Stale negative state, still down: the pool verifies the exclusion once,
	// then falls through to cloud.
	offset = 100 * time.Millisecond
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("a stale negative exclusion must be verified and fall through: %v, %v", info, err)
	}
	if probeCalls != 2 {
		t.Fatalf("the stale exclusion was not verified: %d calls", probeCalls)
	}

	// Stale negative state, recovered local route: the probe flips the state
	// and the local route wins over cloud.
	localDown = false
	offset = 200 * time.Millisecond
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "basalt" {
		t.Fatalf("a recovered local route must win over cloud: %v, %v", info, err)
	}
	if probeCalls != 3 {
		t.Fatalf("the recovered route was not probed: %d calls", probeCalls)
	}

	// Stale positive state: no exclusion exists, no tier probe runs.
	offset = 300 * time.Millisecond
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "basalt" {
		t.Fatalf("a stale positive state must keep selecting the local route: %v, %v", info, err)
	}
	if probeCalls != 3 {
		t.Fatalf("a stale positive state triggered a selection probe: %d calls", probeCalls)
	}

	// The suitability view marks the staleness separately from availability.
	offset = 400 * time.Millisecond
	suitable := pl.Suitability(allowed)
	for _, item := range suitable {
		if item.Route == "basalt" && (!item.Stale || !item.Available) {
			t.Fatalf("stale available route not marked: %+v", item)
		}
	}
}

// TestStaleProbeDoesNotOverridePriority proves the boundary of the stale
// pre-probe: it may verify a stale negative route before the decision, but it
// never changes the configured order. A cloud-first order keeps selecting the
// cloud route even when the probe recovers the lower-priority local route.
func TestStaleProbeDoesNotOverridePriority(t *testing.T) {
	local := &stub{name: "local", caps: provider.Capabilities{ContextTokens: 262144}}
	cloud := &stub{name: "openrouter", cloud: true, caps: provider.Capabilities{ContextTokens: 262144}}
	base := time.Now()
	offset := time.Duration(0)
	now := func() time.Time { return base.Add(offset) }
	probeCalls := 0
	localDown := true
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			routePriority("openrouter", "openrouter", true, policy.QualityHigh, 10, cloud),
			routePriority("local", "local", true, policy.QualityStandard, 30, local),
		},
		DefaultProfile: "default",
		StaleAfter:     50 * time.Millisecond,
		Now:            now,
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if r.Provider.Cloud() {
				return provider.QuotaState{}, nil
			}
			probeCalls++
			if localDown {
				return provider.QuotaState{}, errors.New("host is off")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	allowed := order(policy.QualityStandard, "")
	allowed.CloudAllowed = true

	// Fresh negative local state: the cloud-first route wins and the local
	// route is not probed again.
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("fresh negative local state selected %q (err %v), want openrouter", info.Route, err)
	}
	if probeCalls != 1 {
		t.Fatalf("fresh negative local state was probed again: %d calls", probeCalls)
	}

	// Stale negative local state, still down: the pre-probe runs once and the
	// cloud-first route remains the selection.
	offset = 100 * time.Millisecond
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("stale negative local state selected %q (err %v), want openrouter", info.Route, err)
	}
	if probeCalls != 2 {
		t.Fatalf("stale negative local state was not verified: %d calls", probeCalls)
	}

	// The probe recovers the local route, but the configured priority still
	// decides: openrouter (10) stays ahead of local (30).
	localDown = false
	offset = 200 * time.Millisecond
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("a recovered lower-priority local route overrode the priority: %q (err %v)", info.Route, err)
	}
	if probeCalls != 3 {
		t.Fatalf("stale negative local state was not verified: %d calls", probeCalls)
	}
}

func TestSelectAppliesCloudFilters(t *testing.T) {
	openrouter := &stub{name: "openrouter", cloud: true, caps: provider.Capabilities{
		FinishReasons:   map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
		ContextTokens:   128000,
		MaxOutputTokens: 8192,
	}}
	blocks := &blockMap{mu: &sync.Mutex{}, m: map[pool.BlockKey]string{
		{Provider: "openrouter", Model: "openrouter-model"}: "overrun",
	}}
	pl, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("openrouter", "openrouter", true, policy.QualityHigh, openrouter)},
		DefaultProfile: "default",
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return blocks.snapshot(), nil
		},
		Probe:           func(context.Context, pool.Route) (provider.QuotaState, error) { return provider.QuotaState{}, nil },
		RefreshInterval: 2 * time.Millisecond,
		Now:             time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go pl.Run(ctx)
	allowed := order(policy.QualityStandard, "")
	allowed.CloudAllowed = true
	if _, _, err := pl.SelectOrder(context.Background(), allowed); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("a blocked cloud route was selected: err = %v", err)
	}
	blocks.clear()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, info, err := pl.SelectOrder(context.Background(), allowed)
		if err == nil && info.Route == "openrouter" {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if _, info, err := pl.SelectOrder(context.Background(), allowed); err != nil || info.Route != "openrouter" {
		t.Fatalf("the unblocked cloud route was not selected: %v, %v", info, err)
	}
	big := allowed
	big.Context = string(make([]byte, 130000))
	if _, _, err := pl.SelectOrder(context.Background(), big); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("a cloud route with a too small context window was selected: err = %v", err)
	}
	wide := allowed
	wide.MaxOutputTokens = 16384
	if _, _, err := pl.SelectOrder(context.Background(), wide); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("a cloud route with a too small output limit was selected: err = %v", err)
	}
}

// downStub is a local provider whose probes fail, so the route leaves the
// dynamic tier.
type downStub struct{ *stub }

func (s *downStub) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, errors.New("host is off")
}

// TestPinnedSelectionAppliesTierFiltersAndFreshHealth keeps the pinned path
// consistent with the dynamic path and the execute path: a pinned route is
// held to the same tier filters (quality, effort, context, output) and the
// same fresh-negative rule. The pinned path used to skip those filters, so the
// status answer promised what the execute path refused.
func TestPinnedSelectionAppliesTierFiltersAndFreshHealth(t *testing.T) {
	down := &stub{name: "basalt", fail: true}
	pl, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("basalt", "basalt", true, policy.QualityHigh, down)},
		DefaultProfile: "default",
		Probe: func(context.Context, pool.Route) (provider.QuotaState, error) {
			return provider.QuotaState{}, errors.New("down")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	pinned := order(policy.QualityLow, "high")
	pinned.Profile = "basalt"
	pinned.MaxOutputTokens = 4096
	if _, _, err := pl.SelectOrder(context.Background(), pinned); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("a pinned route with a fresh negative probe was selected: err = %v", err)
	}
	suit := pl.Suitability(pinned)
	if len(suit) != 1 || suit[0].Eligible || suit[0].Selected {
		t.Fatalf("suitability must mirror the selection: %+v", suit)
	}
	if !reasonHas(suit[0].Reasons, "unavailable") || !reasonHas(suit[0].Reasons, "reasoning_effort") {
		t.Fatalf("reasons = %v, want unavailable and reasoning_effort", suit[0].Reasons)
	}
}

// TestPinnedAndDynamicEligibilityAgree is the W-P1-5 regression matrix: every
// known exclusion reason is derived by one shared filter and produces the same
// Suitability answer and the same SelectOrder refusal on the pinned and on the
// dynamic path. A pinned profile therefore never promises a route that the
// execute path refuses; a route that passes every filter is selected on both
// paths.
func TestPinnedAndDynamicEligibilityAgree(t *testing.T) {
	healthyProbe := func(context.Context, pool.Route) (provider.QuotaState, error) {
		return provider.QuotaState{}, nil
	}
	configFor := func(routes []pool.Route, blocks map[pool.BlockKey]string,
		probe func(context.Context, pool.Route) (provider.QuotaState, error)) pool.Config {
		cfg := pool.Config{Routes: routes, DefaultProfile: "default", Probe: probe}
		if blocks != nil {
			cfg.Blocks = func(context.Context) (map[pool.BlockKey]string, error) { return blocks, nil }
		}
		return cfg
	}
	build := func(t *testing.T, cfg pool.Config, probeAll bool) *pool.Pool {
		t.Helper()
		pl, err := pool.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if probeAll {
			pl.ProbeAll(context.Background())
		}
		return pl
	}

	cases := []struct {
		name       string
		build      func(t *testing.T) *pool.Pool
		order      policy.Input
		wantReason string
	}{
		{
			name: "quality floor above route quality",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityLow, &stub{name: "route"}),
				}, nil, healthyProbe), false)
			},
			order:      order(policy.QualityHigh, ""),
			wantReason: "quality",
		},
		{
			name: "reasoning effort not claimed by the route",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard,
						&stub{name: "route", caps: provider.Capabilities{ReasoningEfforts: []string{"low"}}}),
				}, nil, healthyProbe), false)
			},
			order:      order(policy.QualityStandard, "high"),
			wantReason: "reasoning_effort",
		},
		{
			name: "task and context beyond the context window",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard,
						&stub{name: "route", caps: provider.Capabilities{ContextTokens: 1000, MaxOutputTokens: 4096}}),
				}, nil, healthyProbe), false)
			},
			order: func() policy.Input {
				in := order(policy.QualityStandard, "")
				in.Context = strings.Repeat("x", 900)
				in.MaxOutputTokens = 128
				return in
			}(),
			wantReason: "context",
		},
		{
			name: "order beyond the route output limit",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard,
						&stub{name: "route", caps: provider.Capabilities{MaxOutputTokens: 256}}),
				}, nil, healthyProbe), false)
			},
			order:      order(policy.QualityStandard, ""),
			wantReason: "max_output_tokens",
		},
		{
			name: "fresh negative probe",
			build: func(t *testing.T) *pool.Pool {
				down := &stub{name: "route", fail: true}
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard, down),
				}, nil, func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
					return r.Provider.Quota(ctx)
				}), true)
			},
			order:      order(policy.QualityStandard, ""),
			wantReason: "unavailable",
		},
		{
			name: "active route block",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard, &stub{name: "route"}),
				}, map[pool.BlockKey]string{{Provider: "route", Model: "route-model"}: "overrun"}, healthyProbe), false)
			},
			order:      order(policy.QualityStandard, ""),
			wantReason: "blocked",
		},
		{
			name: "cloud route without cloud_allowed",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityHigh, &stub{name: "route", cloud: true}),
				}, nil, healthyProbe), false)
			},
			order:      order(policy.QualityStandard, ""),
			wantReason: "cloud_not_allowed",
		},
		{
			name: "cloud route without explicit data class",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityHigh, &stub{name: "route", cloud: true}),
				}, nil, healthyProbe), false)
			},
			order: func() policy.Input {
				in := order(policy.QualityStandard, "")
				in.CloudAllowed = true
				in.DataClassExplicit = false
				return in
			}(),
			wantReason: "data_class_not_explicit",
		},
		{
			name: "eligible control",
			build: func(t *testing.T) *pool.Pool {
				return build(t, configFor([]pool.Route{
					route("route", "route", true, policy.QualityStandard,
						&stub{name: "route", caps: provider.Capabilities{
							ContextTokens: 4096, MaxOutputTokens: 1024,
							ReasoningEfforts: []string{"low", "high"},
						}}),
				}, nil, healthyProbe), false)
			},
			order:      order(policy.QualityStandard, "high"),
			wantReason: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pl := tc.build(t)
			pinned := tc.order
			pinned.Profile = "route"
			dynamic := tc.order
			dynamic.Profile = "default"

			pinnedSuit := routeSuitability(t, pl.Suitability(pinned), "route")
			dynamicSuit := routeSuitability(t, pl.Suitability(dynamic), "route")
			if !slices.Equal(pinnedSuit.Reasons, dynamicSuit.Reasons) {
				t.Fatalf("pinned reasons %v, dynamic reasons %v", pinnedSuit.Reasons, dynamicSuit.Reasons)
			}
			for _, mode := range []struct {
				name  string
				order policy.Input
			}{{"pinned", pinned}, {"dynamic", dynamic}} {
				suit := routeSuitability(t, pl.Suitability(mode.order), "route")
				_, info, err := pl.SelectOrder(context.Background(), mode.order)
				if tc.wantReason == "" {
					if !suit.Eligible || !suit.Selected || len(suit.Reasons) != 0 {
						t.Fatalf("%s: eligible route: %+v", mode.name, suit)
					}
					if err != nil || info.Route != "route" {
						t.Fatalf("%s: selection = %q, %v", mode.name, info.Route, err)
					}
					continue
				}
				if suit.Eligible || suit.Selected {
					t.Fatalf("%s: route with %q must be ineligible: %+v", mode.name, tc.wantReason, suit)
				}
				if !reasonHas(suit.Reasons, tc.wantReason) {
					t.Fatalf("%s: reasons = %v, want %q", mode.name, suit.Reasons, tc.wantReason)
				}
				if !errors.Is(err, pool.ErrNoRoute) {
					t.Fatalf("%s: selection err = %v, want ErrNoRoute", mode.name, err)
				}
			}
		})
	}
}

// TestBackgroundLoopRefreshesStatesAndBlocks covers the health loop: a route
// that recovers is re-released, and refreshed blocks are applied.
func TestBackgroundLoopRefreshesStatesAndBlocks(t *testing.T) {
	flap := &stub{name: "basalt", fail: true}
	live := &stub{name: "maya"}
	blocks := &blockMap{mu: &sync.Mutex{}, m: map[pool.BlockKey]string{}}
	var probesBasalt, probesMaya atomic.Int64
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, flap),
			route("maya", "maya", true, policy.QualityStandard, live),
		},
		DefaultProfile: "default",
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if r.Name == "basalt" {
				probesBasalt.Add(1)
				return provider.QuotaState{}, errors.New("down")
			}
			probesMaya.Add(1)
			return provider.QuotaState{}, nil
		},
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return blocks.snapshot(), nil
		},
		RefreshInterval: 5 * time.Millisecond,
		StaleAfter:      10 * time.Millisecond,
		Now:             time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go pl.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && probesBasalt.Load() < 3 {
		time.Sleep(2 * time.Millisecond)
	}
	if probesBasalt.Load() < 3 {
		t.Fatalf("the loop stopped probing the unavailable route: %d", probesBasalt.Load())
	}
	if _, info, err := pl.SelectOrder(ctx, order(policy.QualityStandard, "")); err != nil || info.Route != "maya" {
		t.Fatalf("selection under the loop: %v, %v", info, err)
	}

	blocks.set(pool.BlockKey{Provider: "maya", Model: "maya-model"}, "overrun")
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, _, err := pl.SelectOrder(ctx, order(policy.QualityStandard, ""))
		if errors.Is(err, pool.ErrNoRoute) {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if _, _, err := pl.SelectOrder(ctx, order(policy.QualityStandard, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("refreshed block not applied: err = %v", err)
	}
}

// blockMap is a mutex-guarded stand-in for the ledger block source.
type blockMap struct {
	mu *sync.Mutex
	m  map[pool.BlockKey]string
}

func (b *blockMap) set(k pool.BlockKey, reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m[k] = reason
}

func (b *blockMap) clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m = map[pool.BlockKey]string{}
}

func (b *blockMap) snapshot() map[pool.BlockKey]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[pool.BlockKey]string, len(b.m))
	for k, v := range b.m {
		out[k] = v
	}
	return out
}

// TestSelectionNeverSends is the negative test of the delegation rule: a
// selection failure must not produce a single provider call.
func TestSelectionNeverSends(t *testing.T) {
	down := &stub{name: "basalt", fail: true}
	pl, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("basalt", "basalt", true, policy.QualityStandard, down)},
		DefaultProfile: "default",
		Probe: func(context.Context, pool.Route) (provider.QuotaState, error) {
			return provider.QuotaState{}, errors.New("down")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	if _, _, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatal(err)
	}
	if down.InferCalls() != 0 {
		t.Fatalf("selection sent an inference call: %d", down.InferCalls())
	}
}

// TestStaleAvailabilityStillSelectsButPreflightCatches covers the stale state
// rule: a route whose last successful probe lies behind it stays selectable
// until the next probe result arrives — the fail-fast is two levels deep. The
// pool skips only routes that are known unavailable; the per-order preflight
// (provider quota probe) re-checks the endpoint before anything is sent and
// breaks the order there.
func TestStaleAvailabilityStillSelectsButPreflightCatches(t *testing.T) {
	var failing atomic.Bool
	flaky := &flakyStub{check: func() bool { return failing.Load() }, name: "basalt"}
	pl, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("basalt", "basalt", true, policy.QualityStandard, flaky)},
		DefaultProfile: "default",
		Probe: func(_ context.Context, r pool.Route) (provider.QuotaState, error) {
			if failing.Load() {
				return provider.QuotaState{}, errors.New("host is off")
			}
			return provider.QuotaState{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())
	if _, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, "")); err != nil || info.Route != "basalt" {
		t.Fatalf("selection with a fresh available state failed: %v, %v", info, err)
	}
	// The host goes down without a new probe: the stale state keeps the route
	// selectable. The preflight of the order, not the pool, ends it.
	failing.Store(true)
	if _, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, "")); err != nil || info.Route != "basalt" {
		t.Fatalf("a stale available state must not block selection: %v, %v", info, err)
	}
	// After the next probe the route leaves the pool until it recovers.
	pl.ProbeAll(context.Background())
	if _, _, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, "")); !errors.Is(err, pool.ErrNoRoute) {
		t.Fatalf("a known unavailable route stayed selectable: err = %v", err)
	}
	// The host comes back: the next probe re-releases the route.
	failing.Store(false)
	pl.ProbeAll(context.Background())
	if _, info, err := pl.SelectOrder(context.Background(), order(policy.QualityStandard, "")); err != nil || info.Route != "basalt" {
		t.Fatalf("the recovered route was not re-released: %v, %v", info, err)
	}
}

// flakyStub is a stub whose availability changes at runtime.
type flakyStub struct {
	check func() bool
	name  string
	calls int
}

func (s *flakyStub) Name() string { return s.name }
func (s *flakyStub) Cloud() bool  { return false }
func (s *flakyStub) Close()       {}

func (s *flakyStub) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{BoundNanoUSD: 1000, Verified: true, Basis: "test"}, nil
}

func (s *flakyStub) Quota(context.Context) (provider.QuotaState, error) {
	if s.check() {
		return provider.QuotaState{}, errors.New("host is off")
	}
	return provider.QuotaState{}, nil
}

func (s *flakyStub) Infer(context.Context, provider.Request) (provider.Result, error) {
	s.calls++
	return provider.Result{}, nil
}

// TestSuitabilityMirrorsTheSelection verifies the per-route answer of a
// status query against the dynamic selection: the same filters, the same
// tier decision, one selected route and reasons for every other route.
func TestSuitabilityMirrorsTheSelection(t *testing.T) {
	live := &stub{name: "basalt"}
	high := &stub{name: "maya", caps: provider.Capabilities{ReasoningEfforts: []string{"low", "high"}}}
	down := &stub{name: "basalt2", fail: true}
	cloud := &stub{name: "openrouter", cloud: true}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, live),
			route("maya", "maya", true, policy.QualityHigh, high),
			route("basalt2", "basalt2", true, policy.QualityStandard, down),
			route("openrouter", "openrouter", true, policy.QualityHigh, cloud),
		},
		DefaultProfile: "default",
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		Probe: func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
			return r.Provider.Quota(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())

	// A standard local order selects maya: it passes the quality floor and
	// wins the tie-break with its higher quality. basalt is eligible but not
	// selected, basalt2 is unavailable and the cloud route needs
	// cloud_allowed.
	in := order(policy.QualityStandard, "")
	suit := pl.Suitability(in)
	byRoute := map[string]pool.Suitability{}
	for _, s := range suit {
		byRoute[s.Route] = s
	}
	if len(suit) != 4 {
		t.Fatalf("suitability covers %d routes, want 4", len(suit))
	}
	if !byRoute["maya"].Selected || !byRoute["maya"].Eligible {
		t.Fatalf("maya must win: %+v", byRoute["maya"])
	}
	if !byRoute["basalt"].Eligible || byRoute["basalt"].Selected {
		t.Fatalf("basalt must be eligible without selection: %+v", byRoute["basalt"])
	}
	if byRoute["basalt2"].Eligible || byRoute["basalt2"].Reasons[0] != "unavailable" {
		t.Fatalf("basalt2 reasons: %+v", byRoute["basalt2"])
	}
	if byRoute["openrouter"].Eligible {
		t.Fatalf("cloud route without cloud_allowed must not be eligible: %+v", byRoute["openrouter"])
	}
	if byRoute["openrouter"].Reasons[0] != "cloud_not_allowed" {
		t.Fatalf("openrouter reasons: %+v", byRoute["openrouter"])
	}

	// With cloud allowed and every local route down, the cloud route wins.
	cloudFail := &stub{name: "basalt", fail: true}
	pl2, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("basalt", "basalt", true, policy.QualityStandard, cloudFail),
			route("openrouter", "openrouter", true, policy.QualityStandard, cloud),
		},
		DefaultProfile: "default",
		Probe: func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
			return r.Provider.Quota(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl2.ProbeAll(context.Background())
	in = order(policy.QualityStandard, "")
	in.CloudAllowed = true
	suit = pl2.Suitability(in)
	selected := 0
	for _, s := range suit {
		if s.Selected {
			selected++
			if s.Route != "openrouter" {
				t.Fatalf("cloud route must win when the local route is down: %+v", s)
			}
		}
	}
	if selected != 1 {
		t.Fatalf("exactly one route must be selected, got %d", selected)
	}

	// A pinned profile evaluates its route with the same eligibility filters.
	// maya meets the high floor; basalt (standard) does not and is reported
	// ineligible. Only the pinned route is ever selected.
	in = order(policy.QualityHigh, "")
	in.Profile = "maya"
	suit = pl.Suitability(in)
	for _, s := range suit {
		if s.Route == "maya" {
			if !s.Selected || !s.Eligible || len(s.Reasons) != 0 {
				t.Fatalf("pinned route meeting the filters must be eligible: %+v", s)
			}
		} else if s.Selected {
			t.Fatalf("only the pinned route may be selected: %+v", s)
		}
	}
	in.Profile = "basalt"
	suit = pl.Suitability(in)
	for _, s := range suit {
		if s.Route == "basalt" {
			if s.Eligible || s.Selected || !reasonHas(s.Reasons, "quality") {
				t.Fatalf("pinned route below the quality floor must be ineligible: %+v", s)
			}
		} else if s.Selected {
			t.Fatalf("only the pinned route may be selected: %+v", s)
		}
	}
}

// TestSuitabilitySelectionAgreement walks a matrix of pool states and order
// shapes: whatever Suitability marks as selected must be the route that
// SelectOrder actually returns. This keeps the status answer and the real
// selection from drifting apart.
func TestSuitabilitySelectionAgreement(t *testing.T) {
	healthy := &stub{name: "local-a"}
	high := &stub{name: "local-b", caps: provider.Capabilities{ReasoningEfforts: []string{"low", "high"}, ContextTokens: 4096, MaxOutputTokens: 1024}}
	small := &stub{name: "local-small", caps: provider.Capabilities{ContextTokens: 256, MaxOutputTokens: 64}}
	failing := &stub{name: "local-down", fail: true}
	cloud := &stub{name: "cloud", cloud: true}

	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{
			route("local-a", "local-a", true, policy.QualityStandard, healthy),
			route("local-b", "local-b", true, policy.QualityHigh, high),
			route("local-small", "local-small", true, policy.QualityStandard, small),
			route("local-down", "local-down", true, policy.QualityStandard, failing),
			route("cloud", "cloud", true, policy.QualityHigh, cloud),
		},
		DefaultProfile: "default",
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		Probe: func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
			return r.Provider.Quota(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())

	cases := []struct {
		name string
		in   func() policy.Input
	}{
		{"standard local", func() policy.Input { return order(policy.QualityStandard, "") }},
		{"high floor", func() policy.Input { return order(policy.QualityHigh, "") }},
		{"effort low", func() policy.Input { return order(policy.QualityStandard, "low") }},
		{"effort medium unsupported", func() policy.Input { return order(policy.QualityStandard, "medium") }},
		{"huge output", func() policy.Input {
			in := order(policy.QualityStandard, "")
			in.MaxOutputTokens = 4096
			return in
		}},
		{"cloud allowed", func() policy.Input {
			in := order(policy.QualityStandard, "")
			in.CloudAllowed = true
			return in
		}},
		{"huge task", func() policy.Input {
			in := order(policy.QualityStandard, "")
			in.Task = strings.Repeat("x", 8192)
			return in
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in()
			suit := pl.Suitability(in)
			var claimed []string
			for _, s := range suit {
				if s.Selected {
					claimed = append(claimed, s.Route)
				}
			}
			prov, info, err := pl.SelectOrder(context.Background(), in)
			switch {
			case err != nil:
				if len(claimed) != 0 {
					t.Fatalf("selection found nothing but suitability claimed %v", claimed)
				}
			default:
				if len(claimed) != 1 {
					t.Fatalf("selection chose %s but suitability claimed %v", info.Route, claimed)
				}
				if claimed[0] != info.Route {
					t.Fatalf("suitability claimed %s, selection chose %s", claimed[0], info.Route)
				}
				if prov == nil {
					t.Fatal("selection returned no provider")
				}
			}
		})
	}
}

// TestPinnedUnavailableRouteIsRefusedAndReported keeps the pinned resolution
// from promising what the execute path cannot serve: a route whose last probe
// freshly failed is reported ineligible with the unavailable reason, and the
// pinned selection refuses it instead of reserving and failing at the
// pre-flight. A stale negative state stays eligible: the per-order pre-flight
// verifies it, exactly as the dynamic tier does.
func TestPinnedUnavailableRouteIsRefusedAndReported(t *testing.T) {
	down := &stub{name: "basalt", fail: true}
	pl, err := pool.New(pool.Config{
		Routes:         []pool.Route{route("basalt", "basalt", true, policy.QualityStandard, down)},
		DefaultProfile: "default",
		Probe: func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
			return r.Provider.Quota(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pl.ProbeAll(context.Background())

	in := order(policy.QualityStandard, "")
	in.Profile = "basalt"
	suit := pl.Suitability(in)
	if len(suit) != 1 {
		t.Fatalf("suitability covers %d routes, want 1", len(suit))
	}
	s := suit[0]
	if s.Available || s.Stale {
		t.Fatalf("a fresh failing probe must be unavailable and not stale: %+v", s)
	}
	if s.Eligible || s.Selected {
		t.Fatalf("a freshly unavailable pinned route must be ineligible: %+v", s)
	}
	if !reasonHas(s.Reasons, "unavailable") {
		t.Fatalf("reasons = %v, want unavailable", s.Reasons)
	}
	if _, _, err := pl.SelectOrder(context.Background(), in); err == nil {
		t.Fatal("the pinned selection accepted a freshly unavailable route")
	}

	// A recovered route is eligible again.
	down.fail = false
	pl.ProbeAll(context.Background())
	if _, _, err := pl.SelectOrder(context.Background(), in); err != nil {
		t.Fatalf("a recovered pinned route must be selectable again: %v", err)
	}
}

// reasonHas reports whether a suitability reason list carries the reason.
func reasonHas(reasons []string, want string) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}

// routeSuitability returns the suitability entry of one route.
func routeSuitability(t *testing.T, suit []pool.Suitability, name string) pool.Suitability {
	t.Helper()
	for _, s := range suit {
		if s.Route == name {
			return s
		}
	}
	t.Fatalf("route %q missing from suitability %+v", name, suit)
	return pool.Suitability{}
}
