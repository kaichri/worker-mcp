// Package wiring builds the pool routes and profiles from the configuration.
// The server startup and the management API share one builder, so a hot
// configuration update produces exactly the same routes as a restart would.
package wiring

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/local"
	"worker-mcp/internal/provider/mock"
	"worker-mcp/internal/provider/openrouter"
	"worker-mcp/internal/provider/qoderclient"
)

// Build constructs the routes and profiles of one configuration. The legacy
// single-provider configuration becomes one pinned route, so both modes share
// the same selection and health path. Reuse optionally passes existing
// provider instances keyed by route name; a matching route kind with an
// unchanged static identity reuses the instance instead of reconnecting,
// which keeps the verified adapter session of a qoder route alive.
func Build(cfg config.Config, reuse map[string]provider.Provider) ([]pool.Route, map[string]policy.Profile, error) {
	profile := cfg.Profile
	profiles := map[string]policy.Profile{}
	var routes []pool.Route
	if !cfg.RoutesMode {
		p, err := buildProvider(cfg)
		if err != nil {
			return nil, nil, err
		}
		profile.Cloud = p.Cloud()
		profiles[profile.Name] = profile
		routes = append(routes, pool.Route{
			Name: profile.Name, Profile: profile.Name, Pool: true, Quality: profile.Quality,
			Model: profile.Model, Provider: p,
		})
		return routes, profiles, nil
	}
	var qoderPoolEfforts []string
	seenRoute := map[string]bool{}
	for _, r := range cfg.Routes {
		if !r.Enabled {
			continue
		}
		if !seenRoute[r.Name] {
			seenRoute[r.Name] = true
		} else {
			return nil, nil, fmt.Errorf("duplicate route name %q", r.Name)
		}
		if strings.EqualFold(r.Name, profile.Name) {
			return nil, nil, fmt.Errorf("route %q collides with profile name %q", r.Name, profile.Name)
		}
		var prov provider.Provider
		efforts := []string{}
		if reused, ok := reuse[r.Name]; ok && reusable(r, reused) {
			prov = reused
		} else {
			var err error
			prov, err = buildRoute(r)
			if err != nil {
				return nil, nil, fmt.Errorf("route %s: %w", r.Name, err)
			}
		}
		switch r.Kind {
		case config.RouteKindLocal:
			efforts = r.Local.AllowedReasoningEfforts
		case config.RouteKindOpenRouter:
			efforts = r.OpenRouter.AllowedReasoningEfforts
		case config.RouteKindQoder:
			efforts = prov.(*qoderclient.Client).Efforts()
			if r.Pool {
				qoderPoolEfforts = efforts
			}
		}
		profiles[r.Name] = policy.Profile{
			Name: r.Name, Quality: r.Quality, Provider: r.Kind, Model: r.Model,
			Cloud:               prov.Cloud(),
			DefaultOutputTokens: profile.DefaultOutputTokens,
			ReasoningEfforts:    efforts,
		}
		routes = append(routes, pool.Route{
			Name: r.Name, Profile: r.Name, Pool: r.Pool, Quality: r.Quality,
			Priority: r.Priority, CostRank: r.CostRank, Model: r.Model, Provider: prov,
		})
	}
	// The dynamic default profile accepts every effort level that any pool
	// route claims, so a per-order effort reaches the routes that support it.
	// The Qoder route reports its levels in the verified handshake, which the
	// static configuration cannot know.
	poolEfforts := map[string]bool{}
	for _, effort := range profile.ReasoningEfforts {
		poolEfforts[effort] = true
	}
	for _, effort := range qoderPoolEfforts {
		poolEfforts[effort] = true
	}
	profile.ReasoningEfforts = sortedKeys(poolEfforts)
	profiles[profile.Name] = profile
	return routes, profiles, nil
}

// reusable reports whether the existing provider of a route can stay in
// service for the new configuration. Only a qoder client qualifies: it holds
// a verified adapter session whose identity fields the management API never
// changes. Local and OpenRouter adapters are pure values and are rebuilt.
func reusable(r config.Route, p provider.Provider) bool {
	client, ok := p.(*qoderclient.Client)
	if !ok || r.Kind != config.RouteKindQoder {
		return false
	}
	old := client.Snapshot()
	next := r.Qoder
	return old.SocketPath == next.SocketPath && old.SecretFile == next.SecretFile &&
		old.Expect.Model == next.Expect.Model && old.Expect.ModelID == next.Expect.ModelID &&
		old.Expect.CLISHA256 == next.Expect.CLISHA256 &&
		old.Expect.SettingsSHA256 == next.Expect.SettingsSHA256
}

func buildRoute(r config.Route) (provider.Provider, error) {
	switch r.Kind {
	case config.RouteKindLocal:
		return local.New(r.Local)
	case config.RouteKindOpenRouter:
		return openrouter.New(r.OpenRouter)
	case config.RouteKindQoder:
		return qoderclient.New(r.Qoder)
	default:
		return nil, fmt.Errorf("unsupported kind %q", r.Kind)
	}
}

func buildProvider(cfg config.Config) (provider.Provider, error) {
	switch cfg.Provider.Kind {
	case "mock":
		m := cfg.Provider.Mock
		remaining := m.QuotaRemaining
		return mock.New("mock", false, mock.Behavior{
			Content:      cfg.Provider.MockContent,
			Model:        cfg.Profile.Model,
			Subprovider:  "local",
			InputTokens:  m.InputTokens,
			OutputTokens: m.OutputTokens,
			CostNano:     m.CostNano,
			HasUsage:     true,
			BoundNano:    m.BoundNano,
			Verified:     m.Verified,
			Delay:        time.Duration(m.DelayMS) * time.Millisecond,
			Quota: provider.QuotaState{
				Verified:      m.Verified,
				RemainingNano: &remaining,
			},
		}), nil
	case "openrouter":
		return openrouter.New(cfg.Provider.OpenRouter)
	case "local":
		return local.New(cfg.Provider.Local)
	case "qoder":
		return qoderclient.New(cfg.Provider.Qoder)
	default:
		return nil, fmt.Errorf("unsupported provider %q", cfg.Provider.Kind)
	}
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
