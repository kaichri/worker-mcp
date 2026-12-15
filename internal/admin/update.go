// The update engine applies configuration changes to a running server. It
// validates the patch, refuses restart-required fields, enforces the operator
// release for gated changes and only then swaps routes, pool and runtime.
package admin

import (
	"fmt"
	"sort"
	"strings"

	"worker-mcp/internal/config"
	"worker-mcp/internal/money"
)

// Error codes of the management API.
const (
	CodeInvalidField    = "INVALID_FIELD"
	CodeRestartRequired = "RESTART_REQUIRED_FIELD"
	CodeReleaseRequired = "OPERATOR_RELEASE_REQUIRED"
	CodeInvalidConfig   = "INVALID_CONFIG"
	CodeUnknownRoute    = "UNKNOWN_ROUTE"
	CodeUnavailable     = "ADMIN_UNAVAILABLE"
)

// gated kinds of a change that needs the explicit operator release.
const (
	gateCloudEnable   = "cloud_route_enabled"
	gateCloudPool     = "cloud_route_pool"
	gateCostLimitUp   = "cost_limit_raised"
	gateCreditBoundUp = "credit_bound_raised"
)

// dynamicGlobalFields are the configuration fields of the worker that the
// management API may change without a restart. Every other field, in
// particular addresses, secrets, model identities and the token list, stays
// restart-required.
var dynamicGlobalFields = map[string]bool{
	"WORKER_MAX_OUTPUT_TOKENS":     true,
	"WORKER_MAX_TIMEOUT_MS":        true,
	"WORKER_DEFAULT_TIMEOUT_MS":    true,
	"WORKER_DEFAULT_OUTPUT_TOKENS": true,
	"WORKER_PROFILE_QUALITY":       true,
	"WORKER_REQUEST_LIMIT_USD":     true,
	"WORKER_MONTH_LIMIT_USD":       true,
	"WORKER_REQUEST_LIMIT_CREDITS": true,
	"WORKER_MONTH_LIMIT_CREDITS":   true,
}

// dynamicRouteFields maps a route field to its dynamic status. A qoder route
// pins its effort, output bound and credit bound in the verified adapter
// handshake, so only its timeouts stay dynamic. A local route refines its
// model allowlist at runtime; an openrouter route adjusts its prices and
// reasoning bounds. Everything else is identity or network configuration and
// stays restart-required.
var dynamicRouteFields = map[string]map[string]bool{
	"local": {
		"MODELS": true, "REASONING_EFFORT": true, "ALLOWED_REASONING_EFFORTS": true,
		"CONTEXT_TOKENS": true, "MAX_OUTPUT_TOKENS": true, "CALL_TIMEOUT_MS": true,
		"DIAL_TIMEOUT_MS": true, "STOP_SEMANTICS": true, "QUALITY": true,
		"PRIORITY": true, "COST_RANK": true, "POOL": true, "ENABLED": true,
	},
	"openrouter": {
		"REASONING_EFFORT": true, "ALLOWED_REASONING_EFFORTS": true,
		"PRICE_INPUT_NANO_PER_MTOK": true, "PRICE_OUTPUT_NANO_PER_MTOK": true,
		"PRICE_REQUEST_NANO": true, "INPUT_OVERHEAD_TOKENS": true,
		"REASONING_OUTPUT_BOUND": true, "CONTEXT_TOKENS": true, "MAX_OUTPUT_TOKENS": true,
		"CALL_TIMEOUT_MS": true, "QUALITY": true, "PRIORITY": true, "COST_RANK": true,
		"POOL": true, "ENABLED": true,
	},
	"qoder": {
		"DIAL_TIMEOUT_MS": true, "REQUEST_TIMEOUT_MS": true,
		"QUALITY": true, "PRIORITY": true, "COST_RANK": true,
		"POOL": true, "ENABLED": true,
	},
}

// routePrefix builds the environment prefix of one route name exactly as the
// configuration loader does.
func routePrefix(name string) string {
	return "WORKER_ROUTE_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name)) + "_"
}

// restartRequiredGlobalFields are known configuration fields that a restart
// re-reads. The update engine names them RESTART_REQUIRED instead of unknown,
// so the operator sees the field rather than a refusal.
var restartRequiredGlobalFields = map[string]bool{
	"WORKER_PROVIDER": true, "WORKER_ROUTES": true, "WORKER_PROFILE_NAME": true,
	"WORKER_LISTEN_ADDR": true, "WORKER_HEALTH_ADDR": true, "WORKER_DB_PATH": true,
	"WORKER_LOG_LEVEL": true, "WORKER_TOKEN_FILE": true, "WORKER_TOKENS": true,
	"WORKER_ALLOWED_HOSTS": true, "WORKER_ALLOWED_ORIGINS": true,
	"WORKER_RATE_LIMIT": true, "WORKER_ORDER_RATE_LIMIT": true,
	"WORKER_SESSION_TIMEOUT_MS": true, "WORKER_SHUTDOWN_GRACE_MS": true,
	"WORKER_MAX_TASK_BYTES": true, "WORKER_MAX_CONTEXT_BYTES": true,
	"WORKER_CONFIG_FILE": true,
}

// restartRequiredPrefixes are the single-provider route prefixes and the
// mock provider. A key under one of them configures the provider identity,
// the network path or a secret and stays restart-required.
var restartRequiredPrefixes = []string{
	"WORKER_OR_", "WORKER_LOCAL_", "WORKER_QODER_", "WORKER_MOCK_",
}

// classifyKey splits an override key. It reports the route name for route
// keys, the kind of the route from the effective configuration and whether
// the key is dynamic. A key that is neither a global field nor a field of a
// configured route is refused.
func classifyKey(key string, cfg config.Config) (route string, kind string, dynamic bool, ok bool) {
	if dynamicGlobalFields[key] {
		return "", "", true, true
	}
	if restartRequiredGlobalFields[key] {
		return "", "", false, true
	}
	for _, prefix := range restartRequiredPrefixes {
		if strings.HasPrefix(key, prefix) {
			return "", "", false, true
		}
	}
	if !strings.HasPrefix(key, "WORKER_ROUTE_") {
		return "", "", false, false
	}
	rest := strings.TrimPrefix(key, "WORKER_ROUTE_")
	for _, r := range cfg.Routes {
		prefix := routePrefix(r.Name)
		if !strings.HasPrefix(rest, prefix[len("WORKER_ROUTE_"):]) {
			continue
		}
		field := rest[len(prefix)-len("WORKER_ROUTE_"):]
		fields, known := dynamicRouteFields[r.Kind]
		if !known {
			return r.Name, r.Kind, false, true
		}
		// The configuration of the qoder and openrouter kinds lives under a
		// kind-specific sub-prefix ("WORKER_ROUTE_X_QODER_*", "…_OR_*"); the
		// dynamic field names are relative to that sub-prefix.
		candidates := []string{field}
		switch r.Kind {
		case config.RouteKindQoder:
			candidates = append(candidates, strings.TrimPrefix(field, "QODER_"))
		case config.RouteKindOpenRouter:
			candidates = append(candidates, strings.TrimPrefix(field, "OR_"))
		}
		for _, candidate := range candidates {
			if dynamic, claimed := fields[candidate]; claimed {
				return r.Name, r.Kind, dynamic, true
			}
		}
		return r.Name, r.Kind, false, true
	}
	return "", "", false, false
}

// diffGated compares the old and the new configuration and reports every
// change that needs the explicit operator release: enabling a cloud route,
// adding a cloud route to the pool and raising a cost limit in either unit.
func diffGated(old, new config.Config) []string {
	var out []string
	if new.MonthLimitNano > old.MonthLimitNano {
		out = append(out, "WORKER_MONTH_LIMIT_USD: "+money.FormatUSD(old.MonthLimitNano)+" -> "+money.FormatUSD(new.MonthLimitNano))
	}
	if new.MonthLimitNanoCredits > old.MonthLimitNanoCredits {
		out = append(out, "WORKER_MONTH_LIMIT_CREDITS: "+money.FormatCredits(old.MonthLimitNanoCredits)+" -> "+money.FormatCredits(new.MonthLimitNanoCredits))
	}
	oldReq, newReq := old.Limits.RequestLimitNano, new.Limits.RequestLimitNano
	if newReq > oldReq {
		out = append(out, "WORKER_REQUEST_LIMIT_USD: "+money.FormatUSD(oldReq)+" -> "+money.FormatUSD(newReq))
	}
	oldReqC, newReqC := old.Limits.RequestLimitNanoCredits, new.Limits.RequestLimitNanoCredits
	if newReqC > oldReqC {
		out = append(out, "WORKER_REQUEST_LIMIT_CREDITS: "+money.FormatCredits(oldReqC)+" -> "+money.FormatCredits(newReqC))
	}
	oldRoutes := map[string]config.Route{}
	for _, r := range old.Routes {
		oldRoutes[r.Name] = r
	}
	for _, r := range new.Routes {
		prev, existed := oldRoutes[r.Name]
		cloud := r.Kind == config.RouteKindOpenRouter || r.Kind == config.RouteKindQoder
		if !cloud {
			continue
		}
		if !existed || !prev.Enabled {
			if r.Enabled {
				out = append(out, "route "+r.Name+": cloud route enabled")
			}
		}
		if !existed || !prev.Pool {
			if r.Pool {
				out = append(out, "route "+r.Name+": cloud route added to the pool")
			}
		}
	}
	return out
}

// mergeOverrides applies the patch to the stored overrides. An empty patch
// value deletes the override, so the environment value becomes effective
// again. The result is a fresh map; the input maps are not modified.
func mergeOverrides(stored, patch map[string]string) map[string]string {
	out := make(map[string]string, len(stored)+len(patch))
	for k, v := range stored {
		out[k] = v
	}
	for k, v := range patch {
		if strings.TrimSpace(v) == "" {
			delete(out, k)
			continue
		}
		out[k] = v
	}
	return out
}

// overlayGet returns an environment getter that prefers the overrides.
func overlayGet(overrides map[string]string, base func(string) string) func(string) string {
	return func(key string) string {
		if v, ok := overrides[key]; ok {
			return v
		}
		return base(key)
	}
}

// sortedKeys returns the keys of a map in a stable order.
func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// formatChange renders one changed field with its before and after values for
// the audit trail.
func formatChange(key, before, after string) string {
	if before == "" {
		return fmt.Sprintf("%s: unset -> %s", key, after)
	}
	if after == "" {
		return fmt.Sprintf("%s: %s -> unset", key, before)
	}
	return fmt.Sprintf("%s: %s -> %s", key, before, after)
}
