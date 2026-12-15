// The read tools of the management API: provider inventory, configuration
// view, usage statistics and order history. None of them dispatches an order
// and none of them sends anything billable.
package admin

import (
	"context"
	"sort"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/money"
	"worker-mcp/internal/provider"
)

// ProviderView is one provider in the inventory. The capability contract and
// its Unknown list make the gaps explicit instead of implying a default.
type ProviderView struct {
	Route       string   `json:"route"`
	Provider    string   `json:"provider"`
	Cloud       bool     `json:"cloud"`
	Model       string   `json:"model"`
	Models      []string `json:"models,omitempty"`
	Pool        bool     `json:"pool"`
	Quality     string   `json:"quality"`
	Priority    int      `json:"priority"`
	CostRank    int      `json:"cost_rank"`
	LoadedModel string   `json:"loaded_model,omitempty"`
	Runtime     string   `json:"runtime,omitempty"`
	// Capabilities is the adapter's claim; Unknown names every unclaimed
	// capability of the contract.
	Capabilities *CapabilityView `json:"capabilities,omitempty"`
}

// CapabilityView renders the capability contract of one provider.
type CapabilityView struct {
	FinishReasons    map[string]string `json:"finish_reasons,omitempty"`
	ContextTokens    int               `json:"context_tokens,omitempty"`
	MaxOutputTokens  int               `json:"max_output_tokens,omitempty"`
	ReasoningEfforts []string          `json:"reasoning_efforts,omitempty"`
	ReportsInputTok  bool              `json:"reports_input_tokens"`
	ReportsOutputTok bool              `json:"reports_output_tokens"`
	Unknown          []string          `json:"unknown"`
}

// Providers inventories every configured route with its capability contract.
// The read goes to the live provider instances only.
func (s *Service) Providers() []ProviderView {
	s.mu.Lock()
	cfg := s.effective
	pl := s.pool
	reuse := make(map[string]provider.Provider, len(s.reuse))
	for k, v := range s.reuse {
		reuse[k] = v
	}
	s.mu.Unlock()

	snapshot := pl.Snapshot()
	out := make([]ProviderView, 0, len(snapshot))
	for _, st := range snapshot {
		view := ProviderView{
			Route: st.Route, Provider: st.Provider, Model: st.Model,
			Pool: st.Pool, Quality: st.Quality, Priority: st.Priority,
			CostRank: routeCostRank(cfg, st.Route),
		}
		view.Cloud = routeCloud(cfg, st.Route)
		for _, r := range cfg.Routes {
			if r.Name == st.Route && r.Kind == config.RouteKindLocal {
				view.Models = r.Local.Models
			}
		}
		if p := reuse[st.Route]; p != nil {
			if o, ok := p.(interface {
				ChosenModel() string
				Runtime() string
			}); ok && st.Provider == "local" {
				view.LoadedModel = o.ChosenModel()
				view.Runtime = o.Runtime()
			}
			caps := provider.CapabilitiesOf(p)
			view.Capabilities = &CapabilityView{
				FinishReasons:    map[string]string{},
				ContextTokens:    caps.ContextTokens,
				MaxOutputTokens:  caps.MaxOutputTokens,
				ReasoningEfforts: caps.ReasoningEfforts,
				ReportsInputTok:  caps.ReportsInputTokens,
				ReportsOutputTok: caps.ReportsOutputTokens,
				Unknown:          caps.Unknown,
			}
			for reason, semantics := range caps.FinishReasons {
				view.Capabilities.FinishReasons[reason] = string(semantics)
			}
			if len(view.Capabilities.FinishReasons) == 0 {
				view.Capabilities.FinishReasons = nil
			}
		}
		out = append(out, view)
	}
	return out
}

func routeCostRank(cfg config.Config, name string) int {
	for _, r := range cfg.Routes {
		if r.Name == name {
			return r.CostRank
		}
	}
	return 0
}

// ConfigView is the effective configuration as the management API reports it.
// It contains no secret: token lists, API keys and secret paths of credentials
// are not part of the configuration view.
type ConfigView struct {
	Version    string            `json:"version"`
	Revision   int64             `json:"config_revision"`
	ConfigFile string            `json:"config_file,omitempty"`
	UpdatedAt  string            `json:"config_updated_at,omitempty"`
	UpdatedBy  string            `json:"config_updated_by,omitempty"`
	Profile    ProfileView       `json:"profile"`
	Limits     LimitsView        `json:"limits"`
	Routes     []RouteConfigView `json:"routes"`
	Overrides  map[string]string `json:"overrides,omitempty"`
	ListenAddr string            `json:"listen_addr"`
	HealthAddr string            `json:"health_addr"`
	DBPath     string            `json:"db_path"`
}

// ProfileView is the default profile.
type ProfileView struct {
	Name                string   `json:"name"`
	Quality             string   `json:"quality"`
	DefaultOutputTokens int      `json:"default_output_tokens"`
	ReasoningEfforts    []string `json:"reasoning_efforts,omitempty"`
}

// RouteConfigView is one route's effective configuration without secrets.
type RouteConfigView struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Enabled  bool     `json:"enabled"`
	Pool     bool     `json:"pool"`
	Quality  string   `json:"quality"`
	Priority int      `json:"priority"`
	CostRank int      `json:"cost_rank"`
	Model    string   `json:"model,omitempty"`
	Models   []string `json:"models,omitempty"`
	// Dynamic summarizes the fields the management API may change.
	Dynamic []string `json:"dynamic_fields"`
}

// ConfigGet reports the effective configuration and the stored overrides.
// The override output is limited to runtime-applyable keys of the effective
// configuration: unknown, restart-required and credential keys never leave
// the server.
func (s *Service) ConfigGet() *ConfigView {
	s.mu.Lock()
	cfg := s.effective
	overrides := make(map[string]string, len(s.overrides))
	for k, v := range s.overrides {
		if _, _, dynamic, ok := classifyKey(k, cfg); ok && dynamic {
			overrides[k] = v
		}
	}
	revision := s.revision
	s.mu.Unlock()

	out := &ConfigView{
		Version:    version,
		Revision:   revision,
		ConfigFile: cfg.ConfigFile,
		Overrides:  overrides,
		ListenAddr: cfg.ListenAddr,
		HealthAddr: cfg.HealthAddr,
		DBPath:     cfg.DBPath,
	}
	out.Profile = ProfileView{
		Name: cfg.Profile.Name, Quality: cfg.Profile.Quality,
		DefaultOutputTokens: cfg.Profile.DefaultOutputTokens,
		ReasoningEfforts:    cfg.Profile.ReasoningEfforts,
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
	if s.file != nil {
		// The file metadata describes the committed revision. If an external
		// writer has advanced the file since the runtime was loaded, the file
		// metadata must not be mixed with the still-running revision: both
		// stay hidden until the next apply adopts the new state.
		if file, err := s.file.load(); err == nil && file.Revision == revision {
			out.UpdatedAt, out.UpdatedBy = file.UpdatedAt, file.UpdatedBy
		}
	}
	if cfg.RoutesMode {
		for _, r := range cfg.Routes {
			view := RouteConfigView{
				Name: r.Name, Kind: r.Kind, Enabled: r.Enabled, Pool: r.Pool,
				Quality: r.Quality, Priority: r.Priority, CostRank: r.CostRank,
				Model: r.Model,
			}
			if r.Kind == config.RouteKindLocal {
				view.Models = r.Local.Models
			}
			if fields, ok := dynamicRouteFields[r.Kind]; ok {
				view.Dynamic = append(view.Dynamic, fields.canonicalFields()...)
			}
			sort.Strings(view.Dynamic)
			out.Routes = append(out.Routes, view)
		}
	}
	return out
}

// UsageRequest selects the window of one usage aggregate.
type UsageRequest struct {
	// From and To bound the window on order creation time. Zero values open
	// the side. To defaults to now when only From is set? No: an open side
	// stays open, the caller decides.
	From *time.Time `json:"from,omitempty"`
	To   *time.Time `json:"to,omitempty"`
}

// Usage returns the aggregate of the window. Sums cover only reported values;
// the unknown counts name the rest.
func (s *Service) Usage(ctx context.Context, req UsageRequest) (ledger.UsageStats, error) {
	return s.ledger.UsageStats(ctx, req.From, req.To)
}

// HistoryRequest selects the orders of one history query.
type HistoryRequest struct {
	Limit         int    `json:"limit,omitempty"`
	RequestID     string `json:"request_id,omitempty"`
	Client        string `json:"client,omitempty"`
	Status        string `json:"status,omitempty"`
	IncludeResult bool   `json:"include_result,omitempty"`
}

// History returns the stored order history. A list query never carries
// result text; a single order lookup carries it only when asked for.
func (s *Service) History(ctx context.Context, req HistoryRequest) ([]ledger.HistoryOrder, error) {
	if req.RequestID == "" && req.IncludeResult {
		req.IncludeResult = false
	}
	return s.ledger.History(ctx, ledger.HistoryOptions{
		Limit: req.Limit, RequestID: req.RequestID, Client: req.Client,
		Status: req.Status, IncludeResult: req.IncludeResult,
	})
}
