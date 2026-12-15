// Package admin is the management surface of the worker: status, provider
// inventory, configuration, usage statistics, order history and configuration
// updates. The read tools never dispatch an order and never send anything
// billable; an update goes through one atomic apply that a failed validation
// leaves the running server untouched.
package admin

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/money"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/wiring"
)

// retireGrace is how long a replaced provider stays alive before the apply
// closes it. An order that already selected the route keeps using the old
// instance; the grace keeps its settlement window intact.
const retireGrace = 2 * time.Minute

// version is the server version reported in the status.
var version = "unknown"

// Service owns the effective configuration and applies updates atomically.
type Service struct {
	mu        sync.Mutex
	base      func(string) string
	file      *fileStore
	overrides map[string]string
	revision  int64
	effective config.Config
	execute   *execute.Service
	pool      *pool.Pool
	ledger    *ledger.Ledger
	logger    *slog.Logger
	now       func() time.Time
	blockSrc  func(ctx context.Context) (map[pool.BlockKey]string, error)
	poolCtx   context.Context
	cancelRun context.CancelFunc
	reuse     map[string]provider.Provider
}

// Config builds the service. The caller passes the running pool, the
// execution service and a cancelable context per pool run; New starts the run
// loop of the first pool itself.
type Config struct {
	BaseEnv   func(string) string
	Effective config.Config
	Execute   *execute.Service
	Ledger    *ledger.Ledger
	Logger    *slog.Logger
	Now       func() time.Time
	Blocks    func(ctx context.Context) (map[pool.BlockKey]string, error)
	RootCtx   context.Context
	Version   string
}

// New takes over the running pool of the startup and starts its run loop.
func New(cfg Config, existing *pool.Pool, existingCancel context.CancelFunc) (*Service, error) {
	if cfg.BaseEnv == nil || cfg.Execute == nil || cfg.Ledger == nil || cfg.RootCtx == nil {
		return nil, fmt.Errorf("admin: base environment, execution service, ledger and root context are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	version = cfg.Version
	s := &Service{
		base:      cfg.BaseEnv,
		effective: cfg.Effective,
		execute:   cfg.Execute,
		pool:      existing,
		ledger:    cfg.Ledger,
		logger:    cfg.Logger,
		now:       cfg.Now,
		blockSrc:  cfg.Blocks,
		poolCtx:   cfg.RootCtx,
		cancelRun: existingCancel,
		reuse:     map[string]provider.Provider{},
	}
	if cfg.Effective.ConfigFile != "" {
		s.file = newFileStore(cfg.Effective.ConfigFile)
		file, err := s.file.load()
		if err != nil {
			return nil, err
		}
		s.overrides = file.Overrides
		s.revision = file.Revision
		if len(s.overrides) > 0 {
			if err := s.applyAtStartup(); err != nil {
				return nil, err
			}
		}
	} else {
		s.overrides = map[string]string{}
	}
	for _, st := range s.pool.Snapshot() {
		s.reuse[st.Route] = st.ProviderRef
	}
	return s, nil
}

// applyAtStartup re-runs the effective configuration with the stored
// overrides and swaps the fresh pool in, so a restart resumes the persisted
// state. The startup pool is replaced before any order ran.
func (s *Service) applyAtStartup() error {
	merged := overlayGet(s.overrides, s.base)
	newCfg, err := config.Load(merged)
	if err != nil {
		return fmt.Errorf("persisted configuration is invalid: %w", err)
	}
	routes, profiles, err := wiring.Build(newCfg, nil)
	if err != nil {
		return fmt.Errorf("persisted configuration cannot build routes: %w", err)
	}
	newPool, err := pool.New(pool.Config{
		Routes:         routes,
		DefaultProfile: newCfg.Profile.Name,
		Blocks:         s.blockSrc,
		Log:            s.logger,
		Now:            s.now,
	})
	if err != nil {
		return fmt.Errorf("persisted configuration cannot build the pool: %w", err)
	}
	runCtx, cancel := context.WithCancel(s.poolCtx)
	go newPool.Run(runCtx)
	s.pool = newPool
	s.effective = newCfg
	if s.cancelRun != nil {
		s.cancelRun()
	}
	s.cancelRun = cancel
	s.reuse = map[string]provider.Provider{}
	for _, st := range s.pool.Snapshot() {
		s.reuse[st.Route] = st.ProviderRef
	}
	if err := s.execute.ApplyRuntime(execute.Runtime{
		Selector: newPool, Profiles: profiles, DefaultProfile: newCfg.Profile.Name,
		Limits:                newCfg.Limits,
		MonthLimitNano:        newCfg.MonthLimitNano,
		MonthLimitNanoCredits: newCfg.MonthLimitNanoCredits,
	}); err != nil {
		return err
	}
	if s.logger != nil {
		s.logger.Info("persisted configuration applied", "revision", s.revision, "overrides", len(s.overrides))
	}
	return nil
}

// StatusRequest selects the view of one status call.
type StatusRequest struct {
	// Order optionally evaluates the pool against these order parameters.
	// The evaluation never dispatches anything.
	Order *StatusOrder `json:"order,omitempty"`
}

// StatusOrder carries the order parameters of a suitability evaluation.
type StatusOrder struct {
	Profile         string `json:"profile,omitempty"`
	MinQuality      string `json:"min_quality,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
	CloudAllowed    bool   `json:"cloud_allowed"`
	TaskLength      int    `json:"task_length_bytes,omitempty"`
	ContextLength   int    `json:"context_length_bytes,omitempty"`
}

// StatusResponse is the full management view without any stored task or
// result text.
type StatusResponse struct {
	Version     string            `json:"version"`
	Accepting   bool              `json:"accepting"`
	ConfigFile  string            `json:"config_file,omitempty"`
	Revision    int64             `json:"config_revision"`
	Profile     string            `json:"profile"`
	Routes      []RouteStatus     `json:"routes"`
	Limits      LimitsView        `json:"limits"`
	Month       *UsageSummary     `json:"month,omitempty"`
	Order       *OrderSuitability `json:"order,omitempty"`
	GeneratedAt string            `json:"generated_at"`
}

// RouteStatus is one route in the status view.
type RouteStatus struct {
	Name          string         `json:"name"`
	Provider      string         `json:"provider"`
	Cloud         bool           `json:"cloud"`
	Model         string         `json:"model"`
	Pool          bool           `json:"pool"`
	Quality       string         `json:"quality"`
	Priority      int            `json:"priority"`
	CostRank      int            `json:"cost_rank"`
	Available     bool           `json:"available"`
	Known         bool           `json:"known"`
	Blocked       bool           `json:"blocked"`
	Detail        string         `json:"detail,omitempty"`
	CheckedAt     string         `json:"checked_at,omitempty"`
	LoadedModel   string         `json:"loaded_model,omitempty"`
	Runtime       string         `json:"runtime,omitempty"`
	ProbedContext int            `json:"probed_context_tokens,omitempty"`
	Quota         *pool.QuotaOut `json:"quota,omitempty"`
}

// LimitsView reports the active limits.
type LimitsView struct {
	MaxOutputTokens     int    `json:"max_output_tokens"`
	MaxTimeoutMS        int    `json:"max_timeout_ms"`
	DefaultTimeoutMS    int    `json:"default_timeout_ms"`
	RequestLimitUSD     string `json:"request_limit_usd"`
	MonthLimitUSD       string `json:"month_limit_usd"`
	RequestLimitCredits string `json:"request_limit_credits,omitempty"`
	MonthLimitCredits   string `json:"month_limit_credits,omitempty"`
}

// UsageSummary is the formatted month aggregate for the status view.
type UsageSummary struct {
	Orders     int    `json:"orders"`
	Completed  int    `json:"completed"`
	Failed     int    `json:"failed"`
	Unresolved int    `json:"unresolved"`
	CostUSD    string `json:"cost_usd"`
	CostCredit string `json:"cost_credits,omitempty"`
	From       string `json:"from"`
	To         string `json:"to"`
}

// OrderSuitability reports which route an order would take and why.
type OrderSuitability struct {
	Input  StatusOrder        `json:"input"`
	Routes []pool.Suitability `json:"routes"`
}

// Status builds the management status. It reads the pool snapshot, the
// stored probe readings, the ledger and the month aggregate. No provider
// call happens.
func (s *Service) Status(ctx context.Context, req StatusRequest) (*StatusResponse, error) {
	s.mu.Lock()
	cfg := s.effective
	pl := s.pool
	revision := s.revision
	s.mu.Unlock()

	snapshot := pl.Snapshot()
	out := &StatusResponse{
		Version:     version,
		Accepting:   s.execute.Accepting(),
		ConfigFile:  cfg.ConfigFile,
		Revision:    revision,
		Profile:     cfg.Profile.Name,
		GeneratedAt: s.now().UTC().Format(time.RFC3339),
	}
	out.Limits = LimitsView{
		MaxOutputTokens:  cfg.Limits.MaxOutputTokens,
		MaxTimeoutMS:     cfg.Limits.MaxTimeoutMS,
		DefaultTimeoutMS: cfg.Limits.DefaultTimeoutMS,
		RequestLimitUSD:  money.FormatUSD(cfg.Limits.RequestLimitNano),
		MonthLimitUSD:    money.FormatUSD(cfg.MonthLimitNano),
	}
	if cfg.Limits.RequestLimitNanoCredits > 0 {
		out.Limits.RequestLimitCredits = money.FormatCredits(cfg.Limits.RequestLimitNanoCredits)
		out.Limits.MonthLimitCredits = money.FormatCredits(cfg.MonthLimitNanoCredits)
	}
	for _, st := range snapshot {
		rs := RouteStatus{
			Name: st.Route, Provider: st.Provider, Model: st.Model,
			Pool: st.Pool, Quality: st.Quality, Priority: st.Priority,
			Available: st.Available, Known: st.Known, Detail: st.Detail,
			CheckedAt: st.CheckedAt, Quota: st.Quota,
		}
		if st.Provider == "qoder" {
			rs.Cloud = true
		} else {
			rs.Cloud = routeCloud(cfg, st.Route)
		}
		if loaded, runtime, probed := s.localState(st.Route, st.Provider); loaded != "" || runtime != "" {
			rs.LoadedModel, rs.Runtime, rs.ProbedContext = loaded, runtime, probed
		}
		out.Routes = append(out.Routes, rs)
	}
	now := s.now()
	monthStart := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	stats, err := s.ledger.UsageStats(ctx, &monthStart, &now)
	if err == nil {
		out.Month = &UsageSummary{
			Orders: stats.Orders, Completed: stats.Completed, Failed: stats.Failed,
			Unresolved: stats.Unresolved, From: stats.From, To: stats.To,
		}
		cost, credits := monthCost(stats)
		out.Month.CostUSD = money.FormatUSD(cost)
		if credits > 0 {
			out.Month.CostCredit = money.FormatCredits(credits)
		}
	} else if s.logger != nil {
		s.logger.Warn("month aggregate failed", "error", err)
	}
	if req.Order != nil {
		input := policy.Input{
			Profile:         req.Order.Profile,
			MinQuality:      req.Order.MinQuality,
			ReasoningEffort: req.Order.ReasoningEffort,
			MaxOutputTokens: req.Order.MaxOutputTokens,
			CloudAllowed:    req.Order.CloudAllowed,
		}
		if input.Profile == "" {
			input.Profile = cfg.Profile.Name
		}
		if input.MaxOutputTokens == 0 {
			input.MaxOutputTokens = cfg.Limits.MaxOutputTokens
		}
		out.Order = &OrderSuitability{
			Input:  *req.Order,
			Routes: pl.Suitability(input),
		}
	}
	return out, nil
}

// routeCloud reports whether a route name is a cloud kind in the effective
// configuration. The snapshot of a single-provider setup has no route entry,
// so the provider name decides there.
func routeCloud(cfg config.Config, name string) bool {
	for _, r := range cfg.Routes {
		if r.Name == name {
			return r.Kind == config.RouteKindOpenRouter || r.Kind == config.RouteKindQoder
		}
	}
	return false
}

// localState reports the loaded model, the runtime family and the probed
// context of a local adapter, or empty values for other providers. The read
// goes to the live provider instance, never to the endpoint.
func (s *Service) localState(route, providerName string) (model, runtime string, probed int) {
	s.mu.Lock()
	p := s.reuse[route]
	s.mu.Unlock()
	if p == nil || providerName != "local" {
		return "", "", 0
	}
	type observer interface {
		ChosenModel() string
		Runtime() string
		ProbedContext() int
	}
	if o, ok := p.(observer); ok {
		return o.ChosenModel(), o.Runtime(), o.ProbedContext()
	}
	return "", "", 0
}

// monthCost sums the reported cost of all provider aggregates.
func monthCost(stats ledger.UsageStats) (int64, int64) {
	var cost, credits int64
	for _, p := range stats.Providers {
		cost += p.ReportedNano
		credits += p.ReportedCredits
	}
	return cost, credits
}
