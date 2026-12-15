package admin

import (
	"context"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/provider"
)

// PrecheckRequest selects the bounded availability precheck of an order.
type PrecheckRequest struct {
	Order *StatusOrder `json:"order,omitempty"`
}

// PrecheckResponse is the safe bounded availability view for ordinary master
// clients: route suitability and capability contracts, without quota amounts,
// month usage, configuration, history or runtime details.
type PrecheckResponse struct {
	Status      string          `json:"status"`
	Version     string          `json:"version,omitempty"`
	Accepting   bool            `json:"accepting"`
	GeneratedAt string          `json:"generated_at"`
	Routes      []PrecheckRoute `json:"routes"`
	Limits      PrecheckLimits  `json:"limits"`
	Order       *PrecheckOrder  `json:"order,omitempty"`
}

// PrecheckRoute is one route in the bounded precheck view.
type PrecheckRoute struct {
	Name         string          `json:"name"`
	Provider     string          `json:"provider"`
	Cloud        bool            `json:"cloud"`
	Model        string          `json:"model"`
	Models       []string        `json:"models,omitempty"`
	Pool         bool            `json:"pool"`
	Quality      string          `json:"quality"`
	Known        bool            `json:"known"`
	Available    bool            `json:"available"`
	Stale        bool            `json:"stale"`
	Blocked      bool            `json:"blocked"`
	CheckedAt    string          `json:"checked_at,omitempty"`
	Capabilities *CapabilityView `json:"capabilities,omitempty"`
}

// PrecheckLimits carries the sizing bounds of the public order contract: the
// order cap and the task and context sizes that the server enforces, so that
// a caller can size its order without a rejected attempt.
type PrecheckLimits struct {
	MaxOutputTokens  int `json:"max_output_tokens"`
	MaxTaskBytes     int `json:"max_task_bytes"`
	MaxContextBytes  int `json:"max_context_bytes"`
	MaxTimeoutMS     int `json:"max_timeout_ms"`
	DefaultTimeoutMS int `json:"default_timeout_ms"`
}

// PrecheckOrder is the bounded suitability answer for one hypothetical order.
type PrecheckOrder struct {
	Routes []PrecheckSuitability `json:"routes"`
}

// PrecheckSuitability is one route's suitability without internal probe detail.
type PrecheckSuitability struct {
	Route     string   `json:"route"`
	Provider  string   `json:"provider"`
	Cloud     bool     `json:"cloud"`
	Eligible  bool     `json:"eligible"`
	Pool      bool     `json:"pool"`
	Selected  bool     `json:"selected"`
	Quality   string   `json:"quality"`
	Model     string   `json:"model"`
	Reasons   []string `json:"reasons,omitempty"`
	Available bool     `json:"available"`
	Stale     bool     `json:"stale"`
	Blocked   bool     `json:"blocked"`
}

// Precheck answers the bounded availability precheck. It reads stored pool
// state only and never dispatches anything.
func (s *Service) Precheck(ctx context.Context, req PrecheckRequest) (*PrecheckResponse, error) {
	s.mu.Lock()
	cfg := s.effective
	pl := s.pool
	reuse := make(map[string]provider.Provider, len(s.reuse))
	for k, v := range s.reuse {
		reuse[k] = v
	}
	s.mu.Unlock()

	snapshot := pl.Snapshot()
	models := map[string][]string{}
	for _, r := range cfg.Routes {
		if r.Kind == config.RouteKindLocal {
			models[r.Name] = r.Local.Models
		}
	}
	out := &PrecheckResponse{
		Status:      "ok",
		Version:     version,
		Accepting:   s.execute.Accepting(),
		GeneratedAt: s.now().UTC().Format(time.RFC3339),
		Routes:      make([]PrecheckRoute, 0, len(snapshot)),
		Limits: PrecheckLimits{
			MaxOutputTokens:  cfg.Limits.MaxOutputTokens,
			MaxTaskBytes:     cfg.Limits.MaxTaskBytes,
			MaxContextBytes:  cfg.Limits.MaxContextBytes,
			MaxTimeoutMS:     cfg.Limits.MaxTimeoutMS,
			DefaultTimeoutMS: cfg.Limits.DefaultTimeoutMS,
		},
	}
	for _, st := range snapshot {
		route := PrecheckRoute{
			Name: st.Route, Provider: st.Provider, Cloud: st.Provider == "qoder" || routeCloud(cfg, st.Route),
			Model: st.Model, Models: models[st.Route], Pool: st.Pool, Quality: st.Quality,
			Known: st.Known, Available: st.Available, Stale: st.Stale, Blocked: st.Blocked, CheckedAt: st.CheckedAt,
		}
		if p := reuse[st.Route]; p != nil {
			route.Cloud = p.Cloud()
			route.Capabilities = capabilityViewOf(p)
		} else if st.ProviderRef != nil {
			route.Cloud = st.ProviderRef.Cloud()
			route.Capabilities = capabilityViewOf(st.ProviderRef)
		}
		out.Routes = append(out.Routes, route)
	}
	if req.Order != nil {
		order := *req.Order
		suitability := evaluateOrder(&order, cfg, pl)
		projected := make([]PrecheckSuitability, 0, len(suitability))
		for _, item := range suitability {
			projected = append(projected, PrecheckSuitability{
				Route: item.Route, Provider: item.Provider, Cloud: item.Cloud, Eligible: item.Eligible,
				Pool: item.Pool, Selected: item.Selected, Quality: item.Quality, Model: item.Model,
				Reasons: item.Reasons, Available: item.Available, Stale: item.Stale, Blocked: item.Blocked,
			})
		}
		out.Order = &PrecheckOrder{Routes: projected}
	}
	_ = ctx
	return out, nil
}

func capabilityViewOf(p provider.Provider) *CapabilityView {
	caps := provider.CapabilitiesOf(p)
	view := &CapabilityView{
		ContextTokens:    caps.ContextTokens,
		MaxOutputTokens:  caps.MaxOutputTokens,
		ReasoningEfforts: caps.ReasoningEfforts,
		ReportsInputTok:  caps.ReportsInputTokens,
		ReportsOutputTok: caps.ReportsOutputTokens,
		Unknown:          caps.Unknown,
	}
	if len(caps.FinishReasons) > 0 {
		view.FinishReasons = map[string]string{}
		for reason, semantics := range caps.FinishReasons {
			view.FinishReasons[reason] = string(semantics)
		}
	}
	return view
}
