package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider/local"
)

func env(pairs map[string]string) func(string) string {
	return func(key string) string { return pairs[key] }
}

func baseEnv() map[string]string {
	return map[string]string{
		"WORKER_TOKENS": "codex|" + auth.HashToken("t") + "|worker:execute|2030-01-01T00:00:00Z",
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(baseEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != "0.0.0.0:8080" || cfg.HealthAddr != "127.0.0.1:8081" || cfg.DBPath != "/data/worker.sqlite3" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.Provider.Kind != "mock" || cfg.Profile.Provider != "mock" || cfg.Profile.Quality != policy.QualityStandard {
		t.Errorf("unexpected provider or profile: %+v", cfg.Profile)
	}
	if cfg.Limits.RequestLimitNano != 50_000_000 || cfg.MonthLimitNano != 5_000_000_000 {
		t.Errorf("unexpected limits: %+v %d", cfg.Limits, cfg.MonthLimitNano)
	}
	if len(cfg.Tokens) != 1 || cfg.Tokens[0].Client != "codex" {
		t.Errorf("unexpected tokens: %+v", cfg.Tokens)
	}
	if len(cfg.AllowedHosts) == 0 || cfg.MaxRequestBodyBytes < 4096 || cfg.RateLimit < 1 {
		t.Errorf("unexpected guard settings: %+v", cfg)
	}
	if cfg.RateLimit != 120 || cfg.OrderRateLimit != 10 || cfg.RateWindow != time.Minute {
		t.Errorf("unexpected rate limits: transport %d, order %d, window %v",
			cfg.RateLimit, cfg.OrderRateLimit, cfg.RateWindow)
	}
}

func TestLoadRequiresTokens(t *testing.T) {
	if _, err := Load(env(map[string]string{})); err == nil {
		t.Error("configuration without tokens was accepted")
	}
	if _, err := Load(env(map[string]string{"WORKER_TOKENS": "broken"})); err == nil {
		t.Error("malformed inline token was accepted")
	}
}

func TestLoadReadsTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens")
	content := "# comment\ncodex|" + auth.HashToken("a") + "|worker:execute|2030-01-01T00:00:00Z\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(env(map[string]string{"WORKER_TOKEN_FILE": path}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Tokens) != 1 {
		t.Fatalf("tokens = %+v", cfg.Tokens)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"bad integer":          {"WORKER_MAX_TASK_BYTES": "abc"},
		"bad log level":        {"WORKER_LOG_LEVEL": "verbose"},
		"bad quality":          {"WORKER_PROFILE_QUALITY": "ultra"},
		"bad provider":         {"WORKER_PROVIDER": "azure"},
		"bad decimal":          {"WORKER_REQUEST_LIMIT_USD": "-1"},
		"month below request":  {"WORKER_MONTH_LIMIT_USD": "0.001", "WORKER_REQUEST_LIMIT_USD": "0.05"},
		"empty hosts":          {"WORKER_ALLOWED_HOSTS": " , "},
		"zero rate limit":      {"WORKER_RATE_LIMIT": "0"},
		"zero order limit":     {"WORKER_ORDER_RATE_LIMIT": "0"},
		"token without expiry": {"WORKER_TOKENS": "codex|" + auth.HashToken("t") + "|worker:execute|"},
		"timeout inverted":     {"WORKER_DEFAULT_TIMEOUT_MS": "10000", "WORKER_MAX_TIMEOUT_MS": "1000"},
		"output too large":     {"WORKER_DEFAULT_OUTPUT_TOKENS": "99999"},
		"tiny body limit":      {"WORKER_MAX_REQUEST_BODY_BYTES": "10"},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			pairs := baseEnv()
			for k, v := range extra {
				pairs[k] = v
			}
			if _, err := Load(env(pairs)); err == nil {
				t.Error("invalid configuration was accepted")
			}
		})
	}
}

func TestLoadOpenRouterRequiresQualifiedRoute(t *testing.T) {
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "openrouter"
	if _, err := Load(env(pairs)); err == nil {
		t.Error("openrouter without key, model, subprovider and prices was accepted")
	}

	pairs["WORKER_OR_API_KEY"] = "secret"
	pairs["WORKER_OR_MODEL"] = "vendor/model"
	pairs["WORKER_OR_SUBPROVIDER"] = "Azure"
	pairs["WORKER_OR_PRICE_INPUT_NANO_PER_MTOK"] = "100000000"
	pairs["WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK"] = "400000000"
	cfg, err := Load(env(pairs))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.OpenRouter.APIKey != "secret" || cfg.Profile.Model != "vendor/model" {
		t.Errorf("unexpected openrouter configuration: %+v", cfg.Profile)
	}
	if cfg.Profile.Provider != "openrouter" {
		t.Errorf("profile provider = %q", cfg.Profile.Provider)
	}

	pairs["WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK"] = "0"
	if _, err := Load(env(pairs)); err == nil {
		t.Error("a zero output price was accepted")
	}
}

func TestLoadOpenRouterEnforcesOverheadAndReasoningBound(t *testing.T) {
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "openrouter"
	pairs["WORKER_OR_API_KEY"] = "secret"
	pairs["WORKER_OR_MODEL"] = "vendor/model"
	pairs["WORKER_OR_SUBPROVIDER"] = "azure"
	pairs["WORKER_OR_PRICE_INPUT_NANO_PER_MTOK"] = "100000000"
	pairs["WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK"] = "400000000"

	cfg, err := Load(env(pairs))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.OpenRouter.InputOverheadTokens != 64 {
		t.Errorf("default input overhead = %d, want 64", cfg.Provider.OpenRouter.InputOverheadTokens)
	}

	pairs["WORKER_OR_INPUT_OVERHEAD_TOKENS"] = "0"
	if _, err := Load(env(pairs)); err == nil {
		t.Error("a zero input overhead was accepted")
	}
	pairs["WORKER_OR_INPUT_OVERHEAD_TOKENS"] = "31"
	if _, err := Load(env(pairs)); err == nil {
		t.Error("an input overhead below the minimum was accepted")
	}
	pairs["WORKER_OR_INPUT_OVERHEAD_TOKENS"] = "32"
	if _, err := Load(env(pairs)); err != nil {
		t.Errorf("the minimum input overhead was rejected: %v", err)
	}

	pairs["WORKER_OR_REASONING_EFFORT"] = "low"
	if _, err := Load(env(pairs)); err == nil {
		t.Error("reasoning without an output bound was accepted")
	}
	pairs["WORKER_OR_REASONING_OUTPUT_BOUND"] = "256"
	if _, err := Load(env(pairs)); err != nil {
		t.Errorf("reasoning with an output bound was rejected: %v", err)
	}
}

func TestLoadNeverEchoesSecretsInErrors(t *testing.T) {
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "openrouter"
	pairs["WORKER_OR_API_KEY"] = "super-secret-key"
	_, err := Load(env(pairs))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "super-secret-key") {
		t.Error("error message leaked the api key")
	}
}

func TestLoadReadsAPIKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "openrouter_api_key")
	if err := os.WriteFile(path, []byte("  file-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "openrouter"
	pairs["WORKER_OR_API_KEY_FILE"] = path
	pairs["WORKER_OR_MODEL"] = "vendor/model"
	pairs["WORKER_OR_SUBPROVIDER"] = "Azure"
	pairs["WORKER_OR_PRICE_INPUT_NANO_PER_MTOK"] = "100000000"
	pairs["WORKER_OR_PRICE_OUTPUT_NANO_PER_MTOK"] = "400000000"
	cfg, err := Load(env(pairs))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.OpenRouter.APIKey != "file-secret" {
		t.Errorf("api key = %q", cfg.Provider.OpenRouter.APIKey)
	}

	pairs["WORKER_OR_API_KEY_FILE"] = filepath.Join(t.TempDir(), "missing")
	if _, err := Load(env(pairs)); err == nil {
		t.Error("an unreadable key file was accepted")
	}
}

func localRouteEnv() map[string]string {
	e := baseEnv()
	e["WORKER_PROVIDER"] = "local"
	e["WORKER_LOCAL_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_LOCAL_MODEL"] = "basalt-1"
	e["WORKER_LOCAL_CONTEXT_TOKENS"] = "262144"
	return e
}

// TestRoutesModeParsesRoutes covers the multi-route configuration: two local
// routes with their own endpoints and one disabled cloud slot, the dynamic
// default profile with the best pool quality and the union of the efforts.
func TestRoutesModeParsesRoutes(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "basalt, maya, cloud-slot"
	e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
	e["WORKER_ROUTE_BASALT_QUALITY"] = "standard"
	e["WORKER_ROUTE_MAYA_BASE_URL"] = "http://127.0.0.1:8081/v1"
	e["WORKER_ROUTE_MAYA_MODELS"] = "maya-12b, maya-9b"
	e["WORKER_ROUTE_MAYA_CONTEXT_TOKENS"] = "132096"
	e["WORKER_ROUTE_MAYA_QUALITY"] = "high"
	e["WORKER_ROUTE_MAYA_ALLOWED_REASONING_EFFORTS"] = "low, high"
	e["WORKER_ROUTE_MAYA_PRIORITY"] = "10"
	e["WORKER_ROUTE_CLOUD_SLOT_KIND"] = "openrouter"
	e["WORKER_ROUTE_CLOUD_SLOT_ENABLED"] = "false"
	cfg, err := Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.RoutesMode || len(cfg.Routes) != 3 {
		t.Fatalf("routes = %+v (mode %v)", cfg.Routes, cfg.RoutesMode)
	}
	basalt, maya := cfg.Routes[0], cfg.Routes[1]
	if basalt.Name != "basalt" || !basalt.Enabled || !basalt.Pool ||
		basalt.Local.Model != "basalt-1" || basalt.Local.ContextTokens != 262144 {
		t.Errorf("basalt route is wrong: %+v", basalt)
	}
	// The disabled cloud slot stays in the table as a reserved, visible slot.
	cloudSlot := cfg.Routes[2]
	if cloudSlot.Name != "cloud-slot" || cloudSlot.Enabled || cloudSlot.Pool {
		t.Errorf("cloud slot must stay disabled in the table: %+v", cloudSlot)
	}
	if basalt.Local.StopSemantics != local.StopAmbiguous {
		t.Errorf("stop semantics = %q, want the ambiguous default", basalt.Local.StopSemantics)
	}
	if maya.Local.Models[0] != "maya-12b" || maya.Model != "maya-12b" ||
		maya.Quality != policy.QualityHigh || maya.Priority != 10 {
		t.Errorf("maya route is wrong: %+v", maya)
	}
	if maya.Local.AllowedReasoningEfforts[0] != "low" || maya.Local.AllowedReasoningEfforts[1] != "high" {
		t.Errorf("efforts are wrong: %+v", maya.Local.AllowedReasoningEfforts)
	}
	if cfg.Profile.Provider != "" || cfg.Profile.Quality != policy.QualityHigh {
		t.Errorf("the dynamic profile did not adopt the best pool quality: %+v", cfg.Profile)
	}
	if len(cfg.Profile.ReasoningEfforts) != 2 {
		t.Errorf("the dynamic profile did not adopt the efforts: %+v", cfg.Profile.ReasoningEfforts)
	}
	if cfg.Profile.DefaultOutputTokens != 8192 {
		t.Errorf("the routed default output tokens changed: %d", cfg.Profile.DefaultOutputTokens)
	}
}

// TestRoutesModeDefaultsCloudRoutesToDisabled keeps the activation rule: a
// cloud route is recognized but disabled by default, and an enabled one needs
// its full route configuration.
func TestRoutesModeDefaultsCloudRoutesToDisabled(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "basalt"
	e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
	cfg, err := Load(env(e))
	if err != nil || len(cfg.Routes) != 1 {
		t.Fatalf("a single local route failed: %v, %v", cfg, err)
	}

	e["WORKER_ROUTES"] = "basalt, cloud"
	e["WORKER_ROUTE_CLOUD_KIND"] = "qoder"
	cfg, err = Load(env(e))
	if err != nil {
		t.Fatalf("a disabled cloud route is a reserved slot, not an error: %v", err)
	}
	if len(cfg.Routes) != 2 {
		t.Errorf("the disabled cloud route must stay a visible slot: %+v", cfg.Routes)
	}
	for _, r := range cfg.Routes {
		if r.Name == "cloud" && (r.Enabled || r.Pool) {
			t.Errorf("the reserved cloud route must stay disabled: %+v", r)
		}
	}

	e["WORKER_ROUTE_CLOUD_ENABLED"] = "true"
	if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), "SECRET_FILE") {
		t.Fatalf("an enabled but unconfigured cloud route was accepted: %v", err)
	}
}

// TestRoutesModeStandardPriorities pins the standard provider order in the
// loader: local 10, OpenRouter 20, Qoder 30 when no explicit priority is set.
// Explicit PRIORITY values remain free and override the per-kind default, so
// any provider order can be configured without touching code.
func TestRoutesModeStandardPriorities(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "local, openrouter, qoder"
	e["WORKER_ROUTE_LOCAL_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_LOCAL_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_LOCAL_CONTEXT_TOKENS"] = "262144"
	e["WORKER_ROUTE_OPENROUTER_KIND"] = "openrouter"
	e["WORKER_ROUTE_OPENROUTER_ENABLED"] = "false"
	e["WORKER_ROUTE_QODER_KIND"] = "qoder"
	e["WORKER_ROUTE_QODER_ENABLED"] = "false"

	cfg, err := Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Route{}
	for _, r := range cfg.Routes {
		byName[r.Name] = r
	}
	want := map[string]int{"local": 10, "openrouter": 20, "qoder": 30}
	for name, priority := range want {
		r, ok := byName[name]
		if !ok {
			t.Fatalf("route %q missing from %+v", name, cfg.Routes)
		}
		if r.Priority != priority {
			t.Errorf("route %q default priority = %d, want %d", name, r.Priority, priority)
		}
	}

	// Cloud-first and any other order are pure configuration: explicit
	// priorities override the defaults in both directions.
	e["WORKER_ROUTE_LOCAL_PRIORITY"] = "30"
	e["WORKER_ROUTE_OPENROUTER_PRIORITY"] = "10"
	e["WORKER_ROUTE_QODER_PRIORITY"] = "20"
	cfg, err = Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, r := range cfg.Routes {
		got[r.Name] = r.Priority
	}
	if got["local"] != 30 || got["openrouter"] != 10 || got["qoder"] != 20 {
		t.Fatalf("explicit priorities = %v, want local 30, openrouter 10, qoder 20", got)
	}
}

// TestRoutesModeRejectsBadRouteNamesAndDuplicateEndpoints covers the route
// table hygiene.
func TestRoutesModeRejectsBadRouteNames(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "Bad Route"
	e["WORKER_ROUTE_BAD_ROUTE_BASE_URL"] = "http://127.0.0.1:8080/v1"
	if _, err := Load(env(e)); err == nil {
		t.Fatal("an invalid route name was accepted")
	}
	e["WORKER_ROUTES"] = "basalt,basalt"
	e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
	if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatalf("a duplicate route name was accepted: %v", err)
	}
}

// TestRoutesModeRejectsProfileCollisionAndPrefixAliases covers the P0-2
// counter-probe: a route named like the default profile overrode its cloud
// flag, and route names that normalize to the same environment prefix silently
// shared configuration.
func TestRoutesModeRejectsProfileCollisionAndPrefixAliases(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_PROFILE_NAME"] = "Default-Name"
	e["WORKER_ROUTES"] = "default-name"
	e["WORKER_ROUTE_DEFAULT_NAME_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_DEFAULT_NAME_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_DEFAULT_NAME_CONTEXT_TOKENS"] = "262144"
	if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("a case-insensitive profile collision was accepted: %v", err)
	}

	e = localRouteEnv()
	e["WORKER_ROUTES"] = "my-route, my.route"
	for _, prefix := range []string{"MY_ROUTE", "MY_ROUTE"} {
		e["WORKER_ROUTE_"+prefix+"_BASE_URL"] = "http://127.0.0.1:8080/v1"
		e["WORKER_ROUTE_"+prefix+"_MODEL"] = "basalt-1"
		e["WORKER_ROUTE_"+prefix+"_CONTEXT_TOKENS"] = "262144"
	}
	if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), "environment prefix") {
		t.Fatalf("route names sharing a normalized environment prefix were accepted: %v", err)
	}
}

// TestLegacyLocalStopSemantics covers the legacy provider mode: the stop
// reading is configurable and defaults to the conservative ambiguous value.
func TestLegacyLocalStopSemantics(t *testing.T) {
	e := localRouteEnv()
	cfg, err := Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.Local.StopSemantics != local.StopAmbiguous {
		t.Fatalf("legacy stop semantics = %q, want ambiguous by default", cfg.Provider.Local.StopSemantics)
	}
	e["WORKER_LOCAL_STOP_SEMANTICS"] = "distinct"
	cfg, err = Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.Local.StopSemantics != local.StopDistinct {
		t.Fatalf("legacy stop semantics = %q, want distinct", cfg.Provider.Local.StopSemantics)
	}
	e["WORKER_LOCAL_STOP_SEMANTICS"] = "maybe"
	if _, err := Load(env(e)); err == nil {
		t.Fatal("an unknown stop semantics was accepted")
	}
}

// TestInvalidBooleanIsRefused keeps invalid boolean values a configuration
// error: a typo must never silently fall back to the default and hide the
// operator's intent.
func TestInvalidBooleanIsRefused(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "basalt"
	e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
	e["WORKER_ROUTE_BASALT_POOL"] = "maybe"
	_, err := Load(env(e))
	if err == nil || !strings.Contains(err.Error(), "must be a boolean") {
		t.Fatalf("an invalid boolean was accepted: %v", err)
	}
}

// TestRoutesModeParsesLocalRouteOutputLimit keeps the route output bound a
// real configuration field: the loader reads it into the route, an unset
// bound stays unclaimed and a value above the global output maximum is
// refused like any other limit breach.
func TestRoutesModeParsesLocalRouteOutputLimit(t *testing.T) {
	e := localRouteEnv()
	e["WORKER_ROUTES"] = "basalt"
	e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
	e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
	e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
	e["WORKER_MAX_OUTPUT_TOKENS"] = "4096"
	e["WORKER_ROUTE_BASALT_MAX_OUTPUT_TOKENS"] = "4096"
	cfg, err := Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Routes[0].Local.MaxOutputTokens; got != 4096 {
		t.Fatalf("route output limit = %d, want 4096", got)
	}
	for _, bad := range []string{"4097", "-1"} {
		e["WORKER_ROUTE_BASALT_MAX_OUTPUT_TOKENS"] = bad
		if _, err := Load(env(e)); err == nil {
			t.Fatalf("a route output limit of %q was accepted", bad)
		}
	}
	e["WORKER_ROUTE_BASALT_MAX_OUTPUT_TOKENS"] = ""
	cfg, err = Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Routes[0].Local.MaxOutputTokens; got != 0 {
		t.Fatalf("unset route output limit = %d, want 0", got)
	}
}
