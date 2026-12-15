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
	"strings"
	"sync"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/money"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
)

// retireGrace is how long a replaced provider stays alive before the apply
// closes it. An order that already selected the route keeps using the old
// instance; the grace keeps its settlement window intact.
const retireGrace = 2 * time.Minute

// version is the server version reported in the status.
var version = "unknown"

// Service owns the effective configuration and applies updates atomically.
type Service struct {
	mu              sync.Mutex
	base            func(string) string
	file            *fileStore
	startup         *Startup
	overrides       map[string]string
	revision        int64
	effective       config.Config
	execute         *execute.Service
	pool            *pool.Pool
	ledger          *ledger.Ledger
	logger          *slog.Logger
	now             func() time.Time
	blockSrc        func(ctx context.Context) (map[pool.BlockKey]string, error)
	poolCtx         context.Context
	cancelRun       context.CancelFunc
	reuse           map[string]provider.Provider
	retireAfter     time.Duration
	schemaSync      func(OrderBounds)
	httpTimeoutSync func(time.Duration)
	// hooks are nil in production; tests inject failures or process exits at
	// the transaction boundaries of Apply.
	hooks applyHooks
}

// applyHooks are test-only injection points at the transaction boundaries of
// one configuration apply. Production leaves every hook nil.
type applyHooks struct {
	beforePersist      func()
	afterPersist       func()
	beforeRuntimeSwap  func()
	afterRuntimeSwap   func()
	beforeAuditApplied func()
	afterAuditApplied  func()
	applyRuntime       func(execute.Runtime) error
}

// Config builds the service. The caller passes the running pool, the
// execution service and a cancelable context per pool run; New starts the run
// loop of the first pool itself.
type Config struct {
	BaseEnv   func(string) string
	Effective config.Config
	// Startup carries the stored overrides that LoadStartup already applied to
	// Effective before the pool was built. Without it the service starts
	// without persisted configuration.
	Startup *Startup
	Execute *execute.Service
	Ledger  *ledger.Ledger
	Logger  *slog.Logger
	Now     func() time.Time
	Blocks  func(ctx context.Context) (map[pool.BlockKey]string, error)
	RootCtx context.Context
	Version string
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
		startup:   cfg.Startup,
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
	// A replaced provider serves orders that already selected it; the grace
	// must outlast the longest allowed order plus its settlement window.
	s.retireAfter = retireGrace
	if ms := cfg.Effective.Limits.MaxTimeoutMS; ms > 0 {
		if orderBased := time.Duration(ms)*time.Millisecond + 30*time.Second; orderBased > s.retireAfter {
			s.retireAfter = orderBased
		}
	}
	if cfg.Startup != nil {
		s.overrides = cfg.Startup.Overrides
		s.revision = cfg.Startup.Revision
		if cfg.Effective.ConfigFile != "" {
			s.file = newFileStore(cfg.Effective.ConfigFile)
		}
		if cfg.Startup.DroppedFields > 0 && cfg.Logger != nil {
			cfg.Logger.Warn("ignored stale route overrides of removed routes",
				"count", cfg.Startup.DroppedFields, "config_file", cfg.Effective.ConfigFile)
		}
		if cfg.Startup.DroppedProfileQuality > 0 && cfg.Logger != nil {
			cfg.Logger.Warn("ignored WORKER_PROFILE_QUALITY override in routes mode; route quality is configured per route",
				"count", cfg.Startup.DroppedProfileQuality, "config_file", cfg.Effective.ConfigFile)
		}
	} else {
		s.overrides = map[string]string{}
	}
	for _, st := range s.pool.Snapshot() {
		s.reuse[st.Route] = st.ProviderRef
	}
	// Close the audit trail of configuration attempts that a previous process
	// started but never completed. The effective configuration itself comes
	// from the override file, which is validated by LoadStartup before the
	// pool is built; reconciliation only resolves the durable attempt record.
	if err := s.reconcileStartupAttempts(); err != nil {
		return nil, err
	}
	return s, nil
}

// SetSchemaSync registers the callback that re-registers the advertised order
// schema after a committed configuration change. The transport server owns
// the registration; the admin service only calls it. The callback receives
// the sizing bounds of the committed configuration: it runs while the admin
// mutex is still held, so it must not query the service itself.
func (s *Service) SetSchemaSync(fn func(OrderBounds)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.schemaSync = fn
}

// SetHTTPTimeoutSync registers the callback that mirrors a committed maximum
// timeout change into the listener's write deadline. The callback runs while
// the admin mutex is still held; it must not block. Connections that are
// already in flight keep their deadline; connections accepted afterwards
// adopt the new bound.
func (s *Service) SetHTTPTimeoutSync(fn func(maxTimeout time.Duration)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.httpTimeoutSync = fn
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
	DataClass       string `json:"data_class,omitempty"`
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

// suitabilityInput derives the policy input of a hypothetical order exactly
// as the execution path would: the profile default output bound, the standard
// quality and the synthetic data class apply whenever the caller omitted the
// field. The hypothetical task and context bytes become text of the same
// length so that the sizing filter sees the same volume; the lengths are
// clamped to the global limits, because a value beyond them is refused by
// orderViolations before any route is evaluated and no text of that size is
// ever synthesized. Status and precheck share this derivation; a divergence
// from the execution path is a defect.
func suitabilityInput(order *StatusOrder, cfg config.Config) policy.Input {
	input := policy.Input{
		Profile:           order.Profile,
		MinQuality:        order.MinQuality,
		ReasoningEffort:   order.ReasoningEffort,
		MaxOutputTokens:   order.MaxOutputTokens,
		CloudAllowed:      order.CloudAllowed,
		DataClass:         order.DataClass,
		DataClassExplicit: order.DataClass != "",
	}
	if input.Profile == "" {
		input.Profile = cfg.Profile.Name
	}
	if input.MinQuality == "" {
		input.MinQuality = policy.QualityStandard
	}
	if input.MaxOutputTokens == 0 {
		input.MaxOutputTokens = cfg.Profile.DefaultOutputTokens
	}
	if input.DataClass == "" {
		input.DataClass = policy.DataSynthetic
	}
	taskLen, ctxLen := order.TaskLength, order.ContextLength
	if taskLen > cfg.Limits.MaxTaskBytes {
		taskLen = cfg.Limits.MaxTaskBytes
	}
	if ctxLen > cfg.Limits.MaxContextBytes {
		ctxLen = cfg.Limits.MaxContextBytes
	}
	if taskLen > 0 {
		input.Task = strings.Repeat("x", taskLen)
	}
	if ctxLen > 0 {
		input.Context = strings.Repeat("x", ctxLen)
	}
	return input
}

// orderViolations validates a hypothetical order against the global limits
// exactly as the execution path refuses the real order before any selection:
// an output bound beyond the global maximum and a task or context size beyond
// the global body limits make the order unevaluatable. The reason names match
// the route reasons of the suitability answer.
func orderViolations(order *StatusOrder, cfg config.Config) []string {
	var out []string
	if order.MaxOutputTokens < 0 || order.MaxOutputTokens > cfg.Limits.MaxOutputTokens {
		out = append(out, "max_output_tokens")
	}
	if order.TaskLength < 0 || order.TaskLength > cfg.Limits.MaxTaskBytes {
		out = append(out, "task_length")
	}
	if order.ContextLength < 0 || order.ContextLength > cfg.Limits.MaxContextBytes {
		out = append(out, "context_length")
	}
	if order.MinQuality != "" && order.MinQuality != policy.QualityLow &&
		order.MinQuality != policy.QualityStandard && order.MinQuality != policy.QualityHigh {
		out = append(out, "min_quality")
	}
	if order.DataClass != "" && order.DataClass != policy.DataSynthetic && order.DataClass != policy.DataApproved {
		out = append(out, "data_class")
	}
	return out
}

// applyOrderViolations marks every route ineligible when the hypothetical
// order would be refused by the global limits before any selection, the same
// refusal the execution path issues. The selection would never see the order,
// so no route is selected.
func applyOrderViolations(suitability []pool.Suitability, violations []string) {
	if len(violations) == 0 {
		return
	}
	for i := range suitability {
		suitability[i].Reasons = append(suitability[i].Reasons, violations...)
		suitability[i].Eligible = false
		suitability[i].Selected = false
	}
}

// evaluateOrder is the one derivation Status and Precheck share: validate the
// hypothetical order against the global limits, then evaluate the pool with
// the same input the execution path would build. The violations are appended
// to every route so that a refused order is never reported as selectable.
func evaluateOrder(order *StatusOrder, cfg config.Config, pl *pool.Pool) []pool.Suitability {
	violations := orderViolations(order, cfg)
	suitable := pl.Suitability(suitabilityInput(order, cfg))
	applyOrderViolations(suitable, violations)
	return suitable
}

// OrderBounds carries the sizing bounds of the public order contract: the
// order cap and the task and context sizes that the server enforces.
type OrderBounds struct {
	TaskBytes       int
	ContextBytes    int
	MaxOutputTokens int
}

// OrderBounds reports the sizing bounds of the effective configuration, so
// that the tool schemas can carry the enforced maximums and follow a
// committed limit change.
func (s *Service) OrderBounds() OrderBounds {
	s.mu.Lock()
	defer s.mu.Unlock()
	return OrderBounds{
		TaskBytes:       s.effective.Limits.MaxTaskBytes,
		ContextBytes:    s.effective.Limits.MaxContextBytes,
		MaxOutputTokens: s.effective.Limits.MaxOutputTokens,
	}
}

// CurrentPool returns the route pool the runtime currently serves orders
// from: the start pool, or the pool a committed apply installed. The
// shutdown closes exactly this pool, not a superseded one.
func (s *Service) CurrentPool() *pool.Pool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pool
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
	blocks := map[pool.BlockKey]string{}
	if s.blockSrc != nil {
		if fetched, err := s.blockSrc(ctx); err == nil {
			blocks = fetched
		}
	}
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
			CostRank:  routeCostRank(cfg, st.Route),
			Available: st.Available, Known: st.Known, Blocked: st.Blocked, Detail: st.Detail,
			CheckedAt: st.CheckedAt, Quota: st.Quota,
		}
		if st.Provider == "qoder" {
			rs.Cloud = true
		} else {
			rs.Cloud = routeCloud(cfg, st.Route)
		}
		// A blocked route shows its block reason, not the probe detail: the
		// reason is the operator-visible answer to "why is this route dark".
		if rs.Blocked {
			if reason, blocked := blocks[pool.BlockKey{Provider: st.Provider, Model: st.Model}]; blocked {
				rs.Detail = reason
			}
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
		input := *req.Order
		out.Order = &OrderSuitability{
			Input:  input,
			Routes: evaluateOrder(&input, cfg, pl),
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
