// Package pool holds the registry of configured inference routes and selects
// the route for an order. Selection is a deterministic function of the order
// and a snapshot of the pool state: route metadata, last availability probes
// and the active ledger route blocks. Selection runs once, before inference:
// after a dispatched or unclear order the pool never selects again and never
// sends a second attempt. Local, OpenRouter and Qoder routes are candidates in
// one list, ordered by priority (lower wins), cost rank, quality and name. A
// cloud route is considered only for an order that carries cloud_allowed and
// an explicit data class, whatever its priority; that is an allowed
// pre-dispatch decision and not a fallback.
package pool

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sort"
	"sync"
	"time"

	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
)

// ErrNoRoute reports that no route of the pool matches the order. The caller
// maps it to NO_ELIGIBLE_MODEL; nothing was sent and nothing was reserved.
var ErrNoRoute = errors.New("pool: no eligible route")

// BlockKey identifies one blocked provider and model combination.
type BlockKey struct {
	Provider string
	Model    string
}

// BlockSource returns the currently active route blocks. The pool refreshes it
// in the background and skips blocked routes in dynamic selection.
type BlockSource func(ctx context.Context) (map[BlockKey]string, error)

// Route is one configured inference route.
type Route struct {
	// Name is the unique pool name, also used in logs and statuses.
	Name string
	// Profile is the profile name that pins an order to this route. Empty
	// means the route is only reachable through dynamic selection.
	Profile string
	// Pool marks the route as a member of the dynamic default pool. A cloud
	// pool route is considered only for orders with cloud_allowed and an
	// explicit data class; without that authorization the selection stays
	// cloud-free, whatever the route's priority is.
	Pool bool
	// Model is the configured primary model, used for ledger booking and for
	// route blocks. An allowlist route may answer with another allowed model.
	Model string
	// Quality is the route's quality level, low, standard or high.
	Quality string
	// Priority orders the candidates; lower wins.
	Priority int
	// CostRank orders equally prioritized candidates by cost; lower wins.
	CostRank int
	// Provider is the adapter of the route.
	Provider provider.Provider
}

// Config wires the pool.
type Config struct {
	Routes []Route
	// DefaultProfile is the profile name that triggers dynamic selection.
	DefaultProfile string
	// Blocks delivers the active ledger route blocks. Nil disables the check.
	Blocks BlockSource
	// ProbeTimeout bounds one availability probe. The adapter's own dial and
	// call timeouts bind earlier when shorter.
	ProbeTimeout time.Duration
	// RefreshInterval is the period of the background health loop.
	RefreshInterval time.Duration
	// StaleAfter is the age after which an available route is probed again.
	StaleAfter time.Duration
	// Probe replaces the availability probe. It reports the free quota state
	// of the route together with the outcome; tests inject fixed outcomes and
	// a production configuration leaves it empty. The probe must never
	// transmit anything billable.
	Probe func(ctx context.Context, r Route) (provider.QuotaState, error)
	Now   func() time.Time
	Log   *slog.Logger
}

// Status is one route's state in a pool snapshot.
type Status struct {
	Route     string `json:"route"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	Pool      bool   `json:"pool"`
	Quality   string `json:"quality"`
	Priority  int    `json:"priority"`
	Known     bool   `json:"known"`
	Available bool   `json:"available"`
	Stale     bool   `json:"stale"`
	Blocked   bool   `json:"blocked"`
	Detail    string `json:"detail,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	// Quota reports the last probe's quota reading. Nil means the probe never
	// returned a state, which is the normal case for routes without any
	// quota interface.
	Quota *QuotaOut `json:"quota,omitempty"`
	// ProviderRef is the live provider instance of the route. It is not part
	// of the serialized status.
	ProviderRef provider.Provider `json:"-"`
}

// QuotaOut is the stored quota reading of the last probe. Nil pointers are
// unknown, never zero.
type QuotaOut struct {
	Verified             bool   `json:"verified"`
	RemainingNanoUSD     *int64 `json:"remaining_nano_usd,omitempty"`
	RemainingNanoCredits *int64 `json:"remaining_nano_credits,omitempty"`
	NoMetering           bool   `json:"no_metering,omitempty"`
	At                   string `json:"at,omitempty"`
}

type routeState struct {
	available bool
	checkedAt time.Time
	detail    string
	quota     provider.QuotaState
	quotaSet  bool
}

// Pool is the route registry with availability states and route blocks.
type Pool struct {
	cfg       Config
	mu        sync.RWMutex
	byName    map[string]Route
	byProfile map[string]string
	states    map[string]*routeState
	blocks    map[BlockKey]string
}

// New validates the routes and builds the pool. No probe is made.
func New(cfg Config) (*Pool, error) {
	if cfg.DefaultProfile == "" {
		return nil, errors.New("pool: default profile is required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.ProbeTimeout <= 0 {
		cfg.ProbeTimeout = 10 * time.Second
	}
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = 30 * time.Second
	}
	if cfg.StaleAfter <= 0 {
		cfg.StaleAfter = 60 * time.Second
	}
	if cfg.Probe == nil {
		cfg.Probe = defaultProbe
	}
	p := &Pool{
		cfg:       cfg,
		byName:    make(map[string]Route, len(cfg.Routes)),
		byProfile: make(map[string]string, len(cfg.Routes)),
		states:    make(map[string]*routeState, len(cfg.Routes)),
		blocks:    map[BlockKey]string{},
	}
	for _, r := range cfg.Routes {
		if !routeNamePattern.MatchString(r.Name) {
			return nil, fmt.Errorf("pool: invalid route name %q", r.Name)
		}
		if _, dup := p.byName[r.Name]; dup {
			return nil, fmt.Errorf("pool: duplicate route name %q", r.Name)
		}
		if r.Provider == nil {
			return nil, fmt.Errorf("pool: route %q has no provider", r.Name)
		}
		switch r.Quality {
		case policy.QualityLow, policy.QualityStandard, policy.QualityHigh:
		default:
			return nil, fmt.Errorf("pool: route %q has an invalid quality %q", r.Name, r.Quality)
		}
		if r.Profile != "" {
			if _, dup := p.byProfile[r.Profile]; dup {
				return nil, fmt.Errorf("pool: duplicate profile %q", r.Profile)
			}
			p.byProfile[r.Profile] = r.Name
		}
		p.byName[r.Name] = r
	}
	p.refreshBlocks(context.Background())
	return p, nil
}

var routeNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// defaultProbe reads the route's pre-flight state. For a local route this is
// the model catalog read, which transmits nothing billable.
func defaultProbe(ctx context.Context, r Route) (provider.QuotaState, error) {
	return r.Provider.Quota(ctx)
}

// SelectOrder picks the route for one order. It implements the execute
// selector contract. A pinned profile resolves to its route only when that
// route passes the same eligibility filters as a dynamic candidate; otherwise
// the order is refused with ErrNoRoute, exactly as the execute path would
// refuse it. The default profile dynamically selects among the available pool
// members. Local, OpenRouter and Qoder routes compete in one candidate list
// ordered by priority (lower wins), cost rank, quality and name; the standard
// priorities are local 10, OpenRouter 20 and Qoder 30. Priority never bypasses
// the cloud gate: a cloud pool route is a candidate only for an order that
// carries cloud_allowed and an explicit data class. There is no selection
// after a dispatch: execute runs exactly one attempt, so a failed or unclear
// inference never falls back to another route.
func (p *Pool) SelectOrder(ctx context.Context, in policy.Input) (provider.Provider, provider.RouteInfo, error) {
	p.mu.RLock()
	routeName, pinned := p.byProfile[in.Profile]
	dynamic := !pinned && in.Profile == p.cfg.DefaultProfile
	blocks := p.blocks
	// The states map is mutated in place by the probes, so the selection
	// works on a value copy taken under the lock. The route entries themselves
	// are immutable once stored.
	states := make(map[string]routeState, len(p.states))
	for name, s := range p.states {
		states[name] = *s
	}
	p.mu.RUnlock()
	now := p.cfg.Now()

	if pinned {
		r := p.byName[routeName]
		// A pinned profile applies the same eligibility filter as a dynamic
		// candidate. Refusing here keeps the selection, the status answer and
		// the execute path in agreement: a route that execute would refuse for
		// quality, effort, context, output, availability, a block or the cloud
		// authorization is never promised as selected.
		if len(p.routeReasons(r, in, states, blocks, now)) > 0 {
			return nil, provider.RouteInfo{}, ErrNoRoute
		}
		return r.Provider, provider.RouteInfo{Route: r.Name, Model: r.Model}, nil
	}
	if !dynamic {
		return nil, provider.RouteInfo{}, ErrNoRoute
	}

	type candidate struct {
		route   Route
		quality int
	}
	// matches applies the shared eligibility filter to one pool route. A
	// negative state excludes the route only while it is fresh; a stale
	// negative state counts as unknown and is verified by a probe before a
	// cloud fallback.
	matches := func(r Route) bool {
		return len(p.routeReasons(r, in, states, blocks, now)) == 0
	}
	collect := func() (local, cloud []candidate) {
		for _, r := range p.byName {
			if !r.Pool || !matches(r) {
				continue
			}
			c := candidate{route: r, quality: qualityRank[r.Quality]}
			if r.Provider.Cloud() {
				// The order must explicitly authorize cloud before a cloud route
				// becomes a candidate at all. A higher priority never unlocks
				// an order without cloud_allowed and an explicit data class.
				if in.CloudAllowed && in.DataClassExplicit {
					cloud = append(cloud, c)
				}
				continue
			}
			local = append(local, c)
		}
		return local, cloud
	}
	local, cloud := collect()
	// A stale negative state must not decide the order: when every local
	// candidate rests on a stale-negative state and cloud candidates exist,
	// verify the stale exclusions once before the decision. The probes are
	// bounded pre-flight reads; they never override the configured priority,
	// because the refreshed candidates are sorted by the same criteria as any
	// other candidate.
	localRouteNames := make([]Route, 0, len(local))
	for _, c := range local {
		localRouteNames = append(localRouteNames, c.route)
	}
	if len(cloud) > 0 && allStaleNegative(localRouteNames, states, now, p.cfg.StaleAfter) {
		refreshed := false
		for _, c := range local {
			p.probe(ctx, c.route)
			refreshed = true
		}
		if refreshed {
			p.mu.RLock()
			for name, s := range p.states {
				states[name] = *s
			}
			p.mu.RUnlock()
			local, cloud = collect()
		}
	}
	// Local and cloud candidates compete in one list. The cloud gate already
	// ran in collect(); priority, cost rank, quality and name alone decide the
	// order here.
	tier := append(local, cloud...)
	if len(tier) == 0 {
		return nil, provider.RouteInfo{}, ErrNoRoute
	}
	sort.SliceStable(tier, func(i, j int) bool {
		a, b := tier[i], tier[j]
		switch {
		case a.route.Priority != b.route.Priority:
			return a.route.Priority < b.route.Priority
		case a.route.CostRank != b.route.CostRank:
			return a.route.CostRank < b.route.CostRank
		case a.quality != b.quality:
			return a.quality > b.quality
		default:
			return a.route.Name < b.route.Name
		}
	})
	best := tier[0].route
	return best.Provider, provider.RouteInfo{Route: best.Name, Model: best.Model}, nil
}

// routeReasons is the one eligibility filter of the pool. It names every
// reason a route cannot serve the order: an unclaimed quality floor, an
// unsupported reasoning effort, a context or output bound the route cannot
// hold, an active block, a fresh report of unavailability, and the cloud
// authorization the order must carry. The pinned selection, the dynamic
// selection and the suitability view all derive their answer here, so the
// three paths cannot drift apart. A stale negative state counts as unknown and
// stays eligible; the per-order pre-flight verifies it, exactly as before.
// Pool membership and the unknown-profile answer are not route filters and
// stay in Suitability.
func (p *Pool) routeReasons(r Route, in policy.Input, states map[string]routeState,
	blocks map[BlockKey]string, now time.Time) []string {
	var reasons []string
	if qualityRank[r.Quality] < qualityRank[in.MinQuality] {
		reasons = append(reasons, "quality")
	}
	capabilities := provider.CapabilitiesOf(r.Provider)
	if in.ReasoningEffort != "" &&
		!capabilities.SupportsEffort(in.ReasoningEffort) {
		reasons = append(reasons, "reasoning_effort")
	}
	if !contextFits(r, in, capabilities) {
		reasons = append(reasons, "context")
	}
	if capabilities.MaxOutputTokens > 0 && in.MaxOutputTokens > capabilities.MaxOutputTokens {
		reasons = append(reasons, "max_output_tokens")
	}
	if state, ok := states[r.Name]; ok && !state.available &&
		now.Sub(state.checkedAt) < p.cfg.StaleAfter {
		reasons = append(reasons, "unavailable")
	}
	if _, blocked := blocks[BlockKey{Provider: r.Provider.Name(), Model: r.Model}]; blocked {
		reasons = append(reasons, "blocked")
	}
	if r.Provider.Cloud() && !in.CloudAllowed {
		reasons = append(reasons, "cloud_not_allowed")
	}
	if r.Provider.Cloud() && !in.DataClassExplicit {
		reasons = append(reasons, "data_class_not_explicit")
	}
	return reasons
}

// contextFits reports whether the order fits the context bound the route
// declares. A provider whose context guard depends on the serialized payload
// implements ContextSizer and is asked directly, so selection, precheck and
// status use the same bound the adapter enforces before the wire. Providers
// without a context guard keep the conservative byte estimate; that estimate
// cannot be smaller than the raw text, but it is only a fallback.
func contextFits(r Route, in policy.Input, capabilities provider.Capabilities) bool {
	if capabilities.ContextTokens <= 0 {
		return true
	}
	if sizer, ok := r.Provider.(provider.ContextSizer); ok {
		need, bounded := sizer.ContextRequirement(provider.Request{
			Task: in.Task, Context: in.Context, ModelID: r.Model,
			MaxOutputTokens: in.MaxOutputTokens, Format: in.Format,
			ReasoningEffort: in.ReasoningEffort,
		})
		if bounded {
			return need <= capabilities.ContextTokens
		}
	}
	needed := len(in.Task) + len(in.Context) + contextMarginTokens + in.MaxOutputTokens
	return needed <= capabilities.ContextTokens
}

// contextMarginTokens is the fallback margin for the system prompt and the
// chat template when a provider has no ContextSizer. It matches the margin the
// local adapter adds to its own input estimate.
const contextMarginTokens = 64

// allStaleNegative reports whether every candidate's only state basis is a
// stale negative probe result.
func allStaleNegative(routes []Route, states map[string]routeState, now time.Time,
	staleAfter time.Duration) bool {
	if len(routes) == 0 {
		return false
	}
	for _, r := range routes {
		state, ok := states[r.Name]
		if !ok || state.available || now.Sub(state.checkedAt) < staleAfter {
			return false
		}
	}
	return true
}

// Suitability is the per-route answer of a status query for one hypothetical
// order. Eligible says whether the selection would consider the route at all;
// Reasons names every filter that failed. A status query that asks for
// suitability never dispatches an order and never sends anything billable.
type Suitability struct {
	Route     string   `json:"route"`
	Provider  string   `json:"provider"`
	Cloud     bool     `json:"cloud"`
	Eligible  bool     `json:"eligible"`
	Pool      bool     `json:"pool"`
	Selected  bool     `json:"selected"`
	Quality   string   `json:"quality"`
	Model     string   `json:"model"`
	Loaded    string   `json:"loaded_model,omitempty"`
	Reasons   []string `json:"reasons,omitempty"`
	Available bool     `json:"available"`
	Stale     bool     `json:"stale"`
	Blocked   bool     `json:"blocked"`
	Detail    string   `json:"detail,omitempty"`
	CheckedAt string   `json:"checked_at,omitempty"`
}

// Suitability evaluates every configured route against the order parameters.
// The evaluation uses the same shared eligibility filter as the selection,
// plus the pool membership for dynamic candidates, so that a disabled or
// non-member route is visible with its reason instead of disappearing.
// Selected marks the route the selection would pick: all eligible pool routes,
// local and cloud, compete in one list with the same priority, cost rank,
// quality and name ordering as SelectOrder. A cloud route is eligible only
// with cloud_allowed and an explicit data class; priority never unlocks it. A
// pinned route is selected only when it passes every filter, because the
// selection refuses it otherwise. A stale negative state stays eligible: the
// per-order pre-flight verifies it, exactly as the selection does.
func (p *Pool) Suitability(in policy.Input) []Suitability {
	p.mu.RLock()
	states := make(map[string]routeState, len(p.states))
	for name, s := range p.states {
		states[name] = *s
	}
	blocks := p.blocks
	routes := p.sortedRoutes()
	pinnedName, pinned := p.byProfile[in.Profile]
	p.mu.RUnlock()

	type cand struct {
		idx int
		r   Route
	}
	suitable := make([]Suitability, 0, len(routes))
	var tier []cand
	now := p.cfg.Now()
	for _, r := range routes {
		s := Suitability{
			Route: r.Name, Provider: r.Provider.Name(), Cloud: r.Provider.Cloud(),
			Pool: r.Pool, Quality: r.Quality, Model: r.Model,
		}
		if state, ok := states[r.Name]; ok {
			s.Available = state.available
			s.Detail = state.detail
			s.CheckedAt = state.checkedAt.UTC().Format(time.RFC3339)
			s.Stale = now.Sub(state.checkedAt) >= p.cfg.StaleAfter
			if state.available {
				if model, ok := loadedModelOf(r.Provider); ok {
					s.Loaded = model
				}
			}
		}
		if _, blocked := blocks[BlockKey{Provider: r.Provider.Name(), Model: r.Model}]; blocked {
			s.Blocked = true
		}
		s.Reasons = append(s.Reasons, p.routeReasons(r, in, states, blocks, now)...)
		isPinned := pinned && r.Name == pinnedName
		dynamic := !pinned && in.Profile == p.cfg.DefaultProfile
		if isPinned {
			// Only the pinned route is evaluated. It carries the same filter
			// answer as the selection, so Eligible and Selected agree with
			// SelectOrder and with the execute path.
			s.Eligible = len(s.Reasons) == 0
			s.Selected = s.Eligible
			suitable = append(suitable, s)
			continue
		}
		switch {
		case in.Profile != p.cfg.DefaultProfile && !isPinned:
			s.Reasons = append(s.Reasons, "unknown_profile")
		case !r.Pool:
			s.Reasons = append(s.Reasons, "not_in_pool")
		}
		s.Eligible = len(s.Reasons) == 0
		suitable = append(suitable, s)
		if dynamic && s.Eligible {
			tier = append(tier, cand{idx: len(suitable) - 1, r: r})
		}
	}
	if pinned {
		return suitable
	}
	// All eligible pool routes are in one tier, exactly as in the dynamic
	// selection. The cloud gate already ran through routeReasons; priority,
	// cost rank, quality and name decide which route is selected.
	if len(tier) > 0 {
		sort.SliceStable(tier, func(i, j int) bool {
			a, b := tier[i].r, tier[j].r
			switch {
			case a.Priority != b.Priority:
				return a.Priority < b.Priority
			case a.CostRank != b.CostRank:
				return a.CostRank < b.CostRank
			case qualityRank[a.Quality] != qualityRank[b.Quality]:
				return qualityRank[a.Quality] > qualityRank[b.Quality]
			default:
				return a.Name < b.Name
			}
		})
		suitable[tier[0].idx].Selected = true
	}
	return suitable
}

// loadedModelOf reports the model that an allowlist adapter last saw loaded.
// Only the local adapter offers that view; every other provider reports no
// separate loaded model.
func loadedModelOf(p provider.Provider) (string, bool) {
	if l, ok := p.(interface{ ChosenModel() string }); ok {
		if model := l.ChosenModel(); model != "" {
			return model, true
		}
	}
	return "", false
}

var qualityRank = map[string]int{
	policy.QualityLow:      1,
	policy.QualityStandard: 2,
	policy.QualityHigh:     3,
}

// Run serves the background health loop until the context ends. It probes
// every route once, then keeps unavailable routes under retry and refreshes
// available routes and the route blocks periodically.
func (p *Pool) Run(ctx context.Context) {
	p.refreshBlocks(ctx)
	p.probeAll(ctx)
	ticker := time.NewTicker(p.cfg.RefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		p.refreshBlocks(ctx)
		p.probeDue(ctx)
	}
}

// ProbeAll probes every route once and stores the outcomes.
func (p *Pool) ProbeAll(ctx context.Context) { p.probeAll(ctx) }

// RefreshBlocks re-reads the route blocks of the block source and stores
// them, so that a caller outside the background loop sees a new block
// immediately instead of waiting for the next tick.
func (p *Pool) RefreshBlocks(ctx context.Context) { p.refreshBlocks(ctx) }

func (p *Pool) probeAll(ctx context.Context) {
	for _, r := range p.sortedRoutes() {
		p.probe(ctx, r)
	}
}

func (p *Pool) probeDue(ctx context.Context) {
	now := p.cfg.Now()
	for _, r := range p.sortedRoutes() {
		p.mu.RLock()
		state, ok := p.states[r.Name]
		p.mu.RUnlock()
		if ok && state.available && now.Sub(state.checkedAt) < p.cfg.StaleAfter {
			continue
		}
		p.probe(ctx, r)
	}
}

func (p *Pool) probe(ctx context.Context, r Route) {
	probeCtx, cancel := context.WithTimeout(ctx, p.cfg.ProbeTimeout)
	defer cancel()
	quota, err := p.cfg.Probe(probeCtx, r)
	p.mu.Lock()
	previous, had := p.states[r.Name]
	state := &routeState{available: err == nil, checkedAt: p.cfg.Now(), quota: quota, quotaSet: true}
	if err != nil {
		state.detail = errorDetail(err)
	}
	p.states[r.Name] = state
	p.mu.Unlock()
	if p.cfg.Log != nil && (!had || previous.available != state.available) {
		if state.available {
			p.cfg.Log.Info("route available", "route", r.Name, "provider", r.Provider.Name())
		} else {
			p.cfg.Log.Warn("route unavailable", "route", r.Name, "provider", r.Provider.Name(), "detail", state.detail)
		}
	}
}

func (p *Pool) refreshBlocks(ctx context.Context) {
	if p.cfg.Blocks == nil {
		return
	}
	blocks, err := p.cfg.Blocks(ctx)
	if err != nil {
		if p.cfg.Log != nil {
			p.cfg.Log.Warn("route block refresh failed", "error", err)
		}
		return
	}
	p.mu.Lock()
	p.blocks = blocks
	p.mu.Unlock()
}

// Close closes every route provider that owns resources.
func (p *Pool) Close() {
	for _, r := range p.sortedRoutes() {
		if closer, ok := r.Provider.(interface{ Close() }); ok {
			closer.Close()
		}
	}
}

// Snapshot returns the current pool state in a deterministic order.
func (p *Pool) Snapshot() []Status {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]Status, 0, len(p.byName))
	for _, r := range p.sortedRoutes() {
		s := Status{
			Route:       r.Name,
			Provider:    r.Provider.Name(),
			Model:       r.Model,
			Pool:        r.Pool,
			Quality:     r.Quality,
			Priority:    r.Priority,
			Blocked:     false,
			ProviderRef: r.Provider,
		}
		if _, blocked := p.blocks[BlockKey{Provider: r.Provider.Name(), Model: r.Model}]; blocked {
			s.Blocked = true
		}
		if state, ok := p.states[r.Name]; ok {
			s.Known, s.Available, s.Detail = true, state.available, state.detail
			s.CheckedAt = state.checkedAt.UTC().Format(time.RFC3339)
			s.Stale = p.cfg.Now().Sub(state.checkedAt) >= p.cfg.StaleAfter
			if state.quotaSet {
				s.Quota = &QuotaOut{
					Verified:             state.quota.Verified,
					RemainingNanoUSD:     state.quota.RemainingNano,
					RemainingNanoCredits: state.quota.RemainingNanoCredits,
					NoMetering:           state.quota.NoMetering,
					At:                   state.checkedAt.UTC().Format(time.RFC3339),
				}
			}
		}
		out = append(out, s)
	}
	return out
}

func (p *Pool) sortedRoutes() []Route {
	routes := make([]Route, 0, len(p.byName))
	for _, r := range p.byName {
		routes = append(routes, r)
	}
	slices.SortFunc(routes, func(a, b Route) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		default:
			return 0
		}
	})
	return routes
}

func errorDetail(err error) string {
	var perr *provider.Error
	if errors.As(err, &perr) {
		return perr.Code + ": " + perr.Detail
	}
	return err.Error()
}
