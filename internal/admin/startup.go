// The startup path of the management API: the stored overrides are applied to
// the base configuration BEFORE the server builds its pool, so the pool starts
// with the effective configuration and no base route can flash active behind
// a disabling override.
package admin

import (
	"fmt"
	"strings"

	"worker-mcp/internal/config"
)

// Startup is the persisted configuration state at server start.
type Startup struct {
	// Config is the effective configuration: base environment overlaid with
	// the stored overrides.
	Config config.Config
	// Overrides are the stored overrides as loaded from the config file.
	Overrides map[string]string
	// Revision is the file revision the overrides were loaded from.
	Revision int64
	// AttemptID is the apply attempt that committed the loaded file revision,
	// or empty for a legacy or externally written file. Startup reconciliation
	// uses it to tell an interrupted apply that reached the durable file from
	// one that did not.
	AttemptID string
	// DroppedFields counts stale route overrides that were ignored because
	// their route is no longer configured. They are never effective; the next
	// apply rewrites the sanitized override state.
	DroppedFields int
	// DroppedProfileQuality counts inherited WORKER_PROFILE_QUALITY overrides
	// that are ignored in routes mode, where the dynamic profile quality is
	// derived from the pool routes and the global value has no effect.
	DroppedProfileQuality int
}

// LoadStartup applies the stored overrides to the base configuration. Every
// stored key is re-checked against the configuration: a key that this server
// no longer knows is a startup failure instead of a silently ignored value.
// A patch that only changes restart-required fields can never be stored by
// Apply, so classification against the base configuration is sound.
func LoadStartup(cfg config.Config, getenv func(string) string) (*Startup, error) {
	st := &Startup{Config: cfg, Overrides: map[string]string{}}
	if cfg.ConfigFile == "" {
		return st, nil
	}
	file, err := newFileStore(cfg.ConfigFile).load()
	if err != nil {
		return nil, err
	}
	st.Revision = file.Revision
	st.AttemptID = file.AttemptID
	if len(file.Overrides) == 0 {
		return st, nil
	}
	kept := make(map[string]string, len(file.Overrides))
	for _, key := range sortedKeys(file.Overrides) {
		if key == "WORKER_PROFILE_QUALITY" && cfg.RoutesMode {
			// A single-provider override carried into routes mode must not
			// brick the start and must not pretend to be effective. It is
			// ignored, counted and removed by the next apply.
			st.DroppedProfileQuality++
			continue
		}
		_, _, dynamic, ok := classifyKey(key, cfg)
		if !ok {
			// A route override for a route that is no longer configured (for
			// example after removing the route from WORKER_ROUTES) is a stale
			// change: ignoring it keeps the next start possible until the
			// sanitized state is written by the next apply. Any other unknown
			// key, and a wrong-form field of a configured route, still fails
			// loudly.
			if isOrphanRouteKey(key, cfg) {
				st.DroppedFields++
				continue
			}
			return nil, fmt.Errorf("persisted configuration: %s is not a configuration field of this server", key)
		}
		// Apply stores only runtime-applyable keys; a restart-required key in
		// the file means the file was written by something else — provider
		// identity, network path or a credential key. The startup refuses it
		// instead of silently carrying a secret or an identity change.
		if !dynamic {
			return nil, fmt.Errorf("persisted configuration: %s is not a runtime-applyable field; the file was not written by this server", key)
		}
		kept[key] = file.Overrides[key]
	}
	merged := overlayGet(kept, getenv)
	overlaid, err := config.Load(merged)
	if err != nil {
		return nil, fmt.Errorf("persisted configuration is invalid: %w", err)
	}
	st.Config = overlaid
	st.Overrides = kept
	return st, nil
}

// isOrphanRouteKey reports whether key is a route override whose route name is
// not configured at all. A wrong-form field of a configured route is not
// orphan; it stays a loud startup failure.
func isOrphanRouteKey(key string, cfg config.Config) bool {
	if !strings.HasPrefix(key, "WORKER_ROUTE_") {
		return false
	}
	rest := strings.TrimPrefix(key, "WORKER_ROUTE_")
	for _, r := range cfg.Routes {
		prefix := routePrefix(r.Name)
		if strings.HasPrefix(rest, prefix[len("WORKER_ROUTE_"):]) {
			return false
		}
	}
	return true
}
