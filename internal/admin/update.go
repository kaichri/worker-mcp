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
	CodeCancelled       = "CANCELLED"
	CodeAuditFailed     = "AUDIT_FAILED"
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

// routeFieldSet is the exact field inventory of one route kind, taken from
// the configuration loader. `plain` holds the dynamic fields the loader reads
// directly under the route prefix; `sub` holds the base names of the dynamic
// fields it reads under the kind sub-prefix, so the exact read form of a sub
// field is subPrefix + base. `identity` holds the further spellings the
// loader reads at startup — provider identity, network path, credentials and
// the verified qoder handshake — which are restart-required. A spelling that
// is in none of the three sets is never read, not at runtime and not after a
// restart; it is refused as INVALID_FIELD.
type routeFieldSet struct {
	subPrefix string
	plain     map[string]bool
	sub       map[string]bool
	identity  map[string]bool
}

// dynamicRouteFields carries the field inventory per kind. It must stay in
// step with the configuration loader: every key the loader reads under a
// route prefix belongs to exactly one of the three sets.
var dynamicRouteFields = map[string]routeFieldSet{
	"local": {
		plain: boolSet("MODELS", "REASONING_EFFORT", "ALLOWED_REASONING_EFFORTS",
			"CONTEXT_TOKENS", "MAX_OUTPUT_TOKENS", "CALL_TIMEOUT_MS", "DIAL_TIMEOUT_MS",
			"STOP_SEMANTICS", "QUALITY", "PRIORITY", "COST_RANK", "POOL", "ENABLED"),
		identity: boolSet("KIND", "BASE_URL", "MODEL", "ALLOWED_NETS"),
	},
	"openrouter": {
		subPrefix: "OR_",
		plain:     boolSet("QUALITY", "PRIORITY", "COST_RANK", "POOL", "ENABLED"),
		sub: boolSet("REASONING_EFFORT", "ALLOWED_REASONING_EFFORTS",
			"PRICE_INPUT_NANO_PER_MTOK", "PRICE_OUTPUT_NANO_PER_MTOK", "PRICE_REQUEST_NANO",
			"INPUT_OVERHEAD_TOKENS", "REASONING_OUTPUT_BOUND", "CONTEXT_TOKENS",
			"MAX_OUTPUT_TOKENS", "CALL_TIMEOUT_MS"),
		identity: boolSet("KIND", "OR_API_KEY", "OR_API_KEY_FILE", "OR_BASE_URL",
			"OR_MODEL", "OR_SUBPROVIDER", "OR_ALLOW_INSECURE", "OR_VERIFY_SUBPROVIDER"),
	},
	"qoder": {
		subPrefix: "QODER_",
		plain:     boolSet("QUALITY", "PRIORITY", "COST_RANK", "POOL", "ENABLED"),
		sub:       boolSet("DIAL_TIMEOUT_MS", "REQUEST_TIMEOUT_MS"),
		identity: boolSet("KIND", "QODER_SOCKET", "QODER_SECRET_FILE", "QODER_MODEL",
			"QODER_MODEL_ID", "QODER_EFFORT", "QODER_CLI_SHA256", "QODER_SETTINGS_SHA256",
			"QODER_MAX_OUTPUT_TOKENS", "QODER_CREDIT_BOUND", "QODER_TOKEN_FILE",
			"QODER_CLI", "QODER_SETTINGS"),
	},
}

// allRouteSubPrefixes are the kind-specific key sub-prefixes across kinds, so
// that a misspelled form ("OR_MODELS" on a local route) can name its
// effective spelling in the refusal.
var allRouteSubPrefixes = []string{"OR_", "QODER_"}

func boolSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// canonicalRouteForm reports whether the field form is exactly the spelling
// the loader reads for a dynamic field of this kind.
func canonicalRouteForm(field string, fields routeFieldSet) bool {
	if fields.plain[field] {
		return true
	}
	return fields.subPrefix != "" && strings.HasPrefix(field, fields.subPrefix) &&
		fields.sub[strings.TrimPrefix(field, fields.subPrefix)]
}

// canonicalFields lists the exact spellings a kind reads dynamically: the
// plain forms and the sub-prefix forms, sorted. The configuration view
// advertises exactly these forms, never a base name without its sub-prefix.
func (f routeFieldSet) canonicalFields() []string {
	out := make([]string, 0, len(f.plain)+len(f.sub))
	for name := range f.plain {
		out = append(out, name)
	}
	for base := range f.sub {
		out = append(out, f.subPrefix+base)
	}
	sort.Strings(out)
	return out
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
	// In routes mode the dynamic profile quality is derived from the pool
	// routes. The global profile quality would be accepted and then overwritten
	// without effect, so it is not a configuration field of this server there.
	if key == "WORKER_PROFILE_QUALITY" && cfg.RoutesMode {
		return "", "", false, false
	}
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
		// The form decides. An exact dynamic spelling is runtime-applyable.
		// An exact identity spelling is restart-required. Any other spelling
		// — a missing kind sub-prefix ("PRICE_INPUT_NANO_PER_MTOK" on an
		// openrouter route), an extra one ("OR_QUALITY"), a foreign one — is
		// never read, not at runtime and not after a restart; the honest
		// answer is INVALID_FIELD with the effective form named, not a
		// restart promise.
		switch {
		case canonicalRouteForm(field, fields):
			return r.Name, r.Kind, true, true
		case fields.identity[field]:
			return r.Name, r.Kind, false, true
		default:
			return r.Name, r.Kind, false, false
		}
	}
	return "", "", false, false
}

// effectiveRouteKey reports the form of a route field that the configuration
// loader actually reads, so that a refusal can name the effective key. It
// rebuilds the canonical form of a misspelled dynamic field: a missing kind
// sub-prefix, an extra or a foreign one, when the trimmed form is a dynamic
// field of this kind. A key that is simply unknown reports nothing.
func effectiveRouteKey(key string, cfg config.Config) (string, bool) {
	if !strings.HasPrefix(key, "WORKER_ROUTE_") {
		return "", false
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
			return "", false
		}
		// A missing kind sub-prefix: the base form names a sub field.
		if fields.subPrefix != "" && !strings.HasPrefix(field, fields.subPrefix) && fields.sub[field] {
			return prefix + fields.subPrefix + field, true
		}
		// An extra or foreign sub-prefix: the trimmed form is a dynamic field
		// of this kind; rebuild it in this kind's spelling.
		for _, sub := range allRouteSubPrefixes {
			trimmed := strings.TrimPrefix(field, sub)
			if trimmed == field {
				continue
			}
			if fields.plain[trimmed] {
				return prefix + trimmed, true
			}
			if fields.subPrefix != "" && strings.HasPrefix(trimmed, fields.subPrefix) &&
				fields.sub[strings.TrimPrefix(trimmed, fields.subPrefix)] {
				return prefix + trimmed, true
			}
		}
		return "", false
	}
	return "", false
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

// invalidOverrideKeys reports the sorted keys of an override set that cannot
// be adopted at runtime: unknown fields, restart-required fields and
// credentials. Only the count of dropped fields is reported; their names and
// values never leave the server.
func invalidOverrideKeys(overrides map[string]string, cfg config.Config) []string {
	var out []string
	for _, key := range sortedKeys(overrides) {
		_, _, dynamic, ok := classifyKey(key, cfg)
		if !ok || !dynamic {
			out = append(out, key)
		}
	}
	return out
}

// validOverrideKeys copies only the runtime-applyable fields of an override
// set. Unknown, restart-required and credential fields are dropped.
func validOverrideKeys(overrides map[string]string, cfg config.Config) map[string]string {
	out := make(map[string]string, len(overrides))
	for key, value := range overrides {
		if _, _, dynamic, ok := classifyKey(key, cfg); ok && dynamic {
			out[key] = value
		}
	}
	return out
}

// diffEffectiveOverrides renders the audit diff between the configuration the
// server currently serves and the configuration an attempt would commit. The
// patched keys are always listed; changed foreign overrides are listed too, so
// the trail names every effective change of the committed revision.
func diffEffectiveOverrides(before, after map[string]string, base func(string) string, patch map[string]string) map[string]string {
	keys := map[string]struct{}{}
	for key := range before {
		keys[key] = struct{}{}
	}
	for key := range after {
		keys[key] = struct{}{}
	}
	for key := range patch {
		keys[key] = struct{}{}
	}
	out := map[string]string{}
	for _, key := range sortedKeys(keys) {
		b, ok := before[key]
		if !ok {
			b = base(key)
		}
		a, ok := after[key]
		if !ok {
			a = base(key)
		}
		if _, patched := patch[key]; !patched && b == a {
			continue
		}
		out[key] = formatChange(key, b, a)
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
