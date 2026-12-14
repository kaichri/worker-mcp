// Package pool holds the registry of configured inference routes and selects
// the route for an order. Selection is a deterministic function of the order
// and a snapshot of the pool state: route metadata, last availability probes
// and the active ledger route blocks. Selection runs once, before inference:
// after a dispatched or unclear order the pool never selects again and never
// sends a second attempt. Suitable local routes always win; a cloud route is
// considered only for an order that carries cloud_allowed and only when no
// local route matches, which is an allowed pre-dispatch decision and not a
// fallback.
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
	// pool route is considered only for orders with cloud_allowed and only
	// when no local route matches; without that flag the selection stays
	// cloud-free.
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
	// Probe replaces the availability probe. Tests inject fixed outcomes; a
	// production configuration leaves it empty.
	Probe func(ctx context.Context, r Route) error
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
	Blocked   bool   `json:"blocked"`
	Detail    string `json:"detail,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
}

type routeState struct {
	available bool
	checkedAt time.Time
	detail    string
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
func defaultProbe(ctx context.Context, r Route) error {
	_, err := r.Provider.Quota(ctx)
	return err
}

// SelectOrder picks the route for one order. It implements the execute
// selector contract. A pinned profile always resolves to its route; the
// default profile dynamically selects among the available pool members.
// Local routes are preferred: a cloud pool route is a candidate only for an
// order that carries cloud_allowed, and only when no local route matches the
// order. There is no selection after a dispatch: execute runs exactly one
// attempt, so a failed or unclear inference never falls back to another route.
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

	if pinned {
		r := p.byName[routeName]
		return r.Provider, provider.RouteInfo{Route: r.Name, Model: r.Model}, nil
	}
	if !dynamic {
		return nil, provider.RouteInfo{}, ErrNoRoute
	}

	type candidate struct {
		route   Route
		quality int
	}
	// matches applies the order filters to one pool route.
	matches := func(r Route) bool {
		if qualityRank[r.Quality] < qualityRank[in.MinQuality] {
			return false
		}
		if in.ReasoningEffort != "" &&
			!provider.CapabilitiesOf(r.Provider).SupportsEffort(in.ReasoningEffort) {
			return false
		}
		capabilities := provider.CapabilitiesOf(r.Provider)
		if needed := len(in.Task) + len(in.Context) + contextMarginTokens + in.MaxOutputTokens; capabilities.ContextTokens > 0 &&
			needed > capabilities.ContextTokens {
			return false
		}
		if capabilities.MaxOutputTokens > 0 && in.MaxOutputTokens > capabilities.MaxOutputTokens {
			return false
		}
		if state, ok := states[r.Name]; ok && !state.available {
			return false
		}
		if _, blocked := blocks[BlockKey{Provider: r.Provider.Name(), Model: r.Model}]; blocked {
			return false
		}
		return true
	}
	var local, cloud []candidate
	for _, r := range p.byName {
		if !r.Pool {
			continue
		}
		if !matches(r) {
			continue
		}
		c := candidate{route: r, quality: qualityRank[r.Quality]}
		if r.Provider.Cloud() {
			// The order must explicitly authorize cloud before a cloud route
			// becomes a candidate at all.
			if in.CloudAllowed {
				cloud = append(cloud, c)
			}
			continue
		}
		local = append(local, c)
	}
	tier := local
	if len(tier) == 0 {
		// A cloud route is only an alternative when no suitable local route is
		// available. That decision happens here, once, before any dispatch;
		// there is no second selection after a failed order.
		tier = cloud
	}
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

// contextMarginTokens is the margin for the system prompt and the chat
// template that the selection context estimate must cover. It matches the
// margin the local adapter adds to its own input estimate.
const contextMarginTokens = 64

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
	err := p.cfg.Probe(probeCtx, r)
	p.mu.Lock()
	previous, had := p.states[r.Name]
	state := &routeState{available: err == nil, checkedAt: p.cfg.Now()}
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
			Route:    r.Name,
			Provider: r.Provider.Name(),
			Model:    r.Model,
			Pool:     r.Pool,
			Quality:  r.Quality,
			Priority: r.Priority,
			Blocked:  false,
		}
		if _, blocked := p.blocks[BlockKey{Provider: r.Provider.Name(), Model: r.Model}]; blocked {
			s.Blocked = true
		}
		if state, ok := p.states[r.Name]; ok {
			s.Known, s.Available, s.Detail = true, state.available, state.detail
			s.CheckedAt = state.checkedAt.UTC().Format(time.RFC3339)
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
