// The startup path of the management API: the stored overrides are applied to
// the base configuration BEFORE the server builds its pool, so the pool starts
// with the effective configuration and no base route can flash active behind
// a disabling override.
package admin

import (
	"fmt"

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
	if len(file.Overrides) == 0 {
		return st, nil
	}
	for _, key := range sortedKeys(file.Overrides) {
		_, _, dynamic, ok := classifyKey(key, cfg)
		if !ok {
			return nil, fmt.Errorf("persisted configuration: %s is not a configuration field of this server", key)
		}
		// Apply stores only runtime-applyable keys; a restart-required key in
		// the file means the file was written by something else — provider
		// identity, network path or a credential key. The startup refuses it
		// instead of silently carrying a secret or an identity change.
		if !dynamic {
			return nil, fmt.Errorf("persisted configuration: %s is not a runtime-applyable field; the file was not written by this server", key)
		}
	}
	merged := overlayGet(file.Overrides, getenv)
	overlaid, err := config.Load(merged)
	if err != nil {
		return nil, fmt.Errorf("persisted configuration is invalid: %w", err)
	}
	st.Config = overlaid
	st.Overrides = file.Overrides
	return st, nil
}
