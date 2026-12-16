// Package config reads and validates the server configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/money"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider/local"
	"worker-mcp/internal/provider/openrouter"
	"worker-mcp/internal/provider/qoderclient"
	"worker-mcp/internal/qoderapi"
)

// DefaultDBPath is the ledger location inside the container.
const DefaultDBPath = "/data/worker.sqlite3"

// Config is the fully validated runtime configuration.
type Config struct {
	ListenAddr string
	HealthAddr string
	DBPath     string
	LogLevel   string
	// ConfigFile is the optional JSON file that holds the runtime
	// configuration overrides of the management API. Empty means the
	// management updates stay runtime-only and a restart loses them.
	ConfigFile            string
	ShutdownGrace         time.Duration
	SessionTimeout        time.Duration
	MaxRequestBodyBytes   int64
	AllowedHosts          []string
	AllowedOrigins        []string
	RateLimit             int
	OrderRateLimit        int
	RateWindow            time.Duration
	Tokens                []auth.Entry
	Limits                policy.Limits
	MonthLimitNano        int64
	MonthLimitNanoCredits int64
	Profile               policy.Profile
	Provider              Provider
	// RoutesMode is true when WORKER_ROUTES configures several routes. The
	// single Provider configuration is then ignored.
	RoutesMode bool
	Routes     []Route
}

// Route is one configured inference route of the multi-route mode. Every
// enabled route gets a pinned profile with its own name; the default profile
// dynamically selects among the routes that are pool members. Local,
// OpenRouter and Qoder routes compete in one list; the standard priorities are
// local 10, OpenRouter 20 and Qoder 30, and every explicit PRIORITY overrides
// them. A cloud route participates in that selection only for orders with
// cloud_allowed and an explicit data class; priority never bypasses that gate.
type Route struct {
	Name     string
	Kind     string
	Enabled  bool
	Pool     bool
	Quality  string
	Priority int
	CostRank int
	Model    string
	Local    local.Config
	// OpenRouter and Qoder are the cloud configurations of the route. They
	// are only filled for the matching kind.
	OpenRouter openrouter.Config
	Qoder      qoderclient.Config
}

// RouteKind values of the multi-route mode.
const (
	RouteKindLocal = "local"
	// RouteKindOpenRouter and RouteKindQoder are the cloud kinds. A cloud
	// route stays disabled by default: enabling it is the explicit operator
	// release, and every order additionally needs cloud_allowed and a
	// permitted data class.
	RouteKindOpenRouter = "openrouter"
	RouteKindQoder      = "qoder"
)

// ProfileQualityRoutesDetail explains why the global profile quality is not a
// usable setting in routes mode: there the dynamic profile quality follows the
// best pool route, so an explicit value would be overwritten without effect.
const ProfileQualityRoutesDetail = "WORKER_PROFILE_QUALITY is not used in routes mode; configure the route quality with WORKER_ROUTE_<NAME>_QUALITY"

// Provider selects and configures the single inference route.
type Provider struct {
	Kind        string
	MockContent string
	Mock        Mock
	// Local is one static OpenAI-compatible endpoint on the local network.
	Local      local.Config
	OpenRouter openrouter.Config
	// Qoder is the control channel to the isolated adapter container. It
	// carries no runtime path and no access token.
	Qoder qoderclient.Config
}

// Mock is the deterministic local provider configuration.
type Mock struct {
	DelayMS        int
	InputTokens    int64
	OutputTokens   int64
	CostNano       int64
	BoundNano      int64
	QuotaRemaining int64
	Verified       bool
}

// FromEnv loads the configuration from the process environment.
func FromEnv() (Config, error) { return Load(os.Getenv) }

// Load reads the configuration from a getter and validates it.
func Load(get func(string) string) (Config, error) {
	var cfg Config
	var errs []string
	bad := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }

	cfg.ListenAddr = text(get, "WORKER_LISTEN_ADDR", "0.0.0.0:8080")
	cfg.HealthAddr = text(get, "WORKER_HEALTH_ADDR", "127.0.0.1:8081")
	cfg.DBPath = text(get, "WORKER_DB_PATH", DefaultDBPath)
	cfg.ConfigFile = strings.TrimSpace(get("WORKER_CONFIG_FILE"))
	cfg.LogLevel = strings.ToLower(text(get, "WORKER_LOG_LEVEL", "info"))
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		bad("WORKER_LOG_LEVEL must be debug, info, warn or error")
	}
	cfg.ShutdownGrace = duration(get, "WORKER_SHUTDOWN_GRACE_MS", 20_000, &errs)
	cfg.SessionTimeout = duration(get, "WORKER_SESSION_TIMEOUT_MS", 600_000, &errs)
	if v, ok := integer(get, "WORKER_MAX_REQUEST_BODY_BYTES", 131_072, &errs); ok {
		if v < 4096 {
			bad("WORKER_MAX_REQUEST_BODY_BYTES must be at least 4096")
		}
		cfg.MaxRequestBodyBytes = v
	}
	cfg.AllowedHosts = list(get, "WORKER_ALLOWED_HOSTS", []string{"localhost", "127.0.0.1", "[::1]"})
	if len(cfg.AllowedHosts) == 0 {
		bad("WORKER_ALLOWED_HOSTS must not be empty")
	}
	cfg.AllowedOrigins = list(get, "WORKER_ALLOWED_ORIGINS", nil)
	if v, ok := integer(get, "WORKER_RATE_LIMIT", 120, &errs); ok {
		if v < 1 {
			bad("WORKER_RATE_LIMIT must be at least 1")
		}
		cfg.RateLimit = int(v)
	}
	if v, ok := integer(get, "WORKER_ORDER_RATE_LIMIT", 10, &errs); ok {
		if v < 1 {
			bad("WORKER_ORDER_RATE_LIMIT must be at least 1")
		}
		cfg.OrderRateLimit = int(v)
	}
	cfg.RateWindow = duration(get, "WORKER_RATE_WINDOW_MS", 60_000, &errs)

	tokens, err := loadTokens(get)
	if err != nil {
		bad("%v", err)
	}
	cfg.Tokens = tokens

	routeNames := list(get, "WORKER_ROUTES", nil)
	cfg.RoutesMode = len(routeNames) > 0

	kind := strings.ToLower(text(get, "WORKER_PROVIDER", "mock"))
	outputCeiling, standardOutput, timeoutCeiling := int64(4096), int64(2000), int64(180000)
	if kind == "local" || cfg.RoutesMode {
		outputCeiling, standardOutput, timeoutCeiling = policy.MaxOutputTokens, 8192, 210000
	}
	lim := policy.Limits{}
	if v, ok := integer(get, "WORKER_MAX_TASK_BYTES", 8000, &errs); ok {
		lim.MaxTaskBytes = int(v)
	}
	if v, ok := integer(get, "WORKER_MAX_CONTEXT_BYTES", 16000, &errs); ok {
		lim.MaxContextBytes = int(v)
	}
	if v, ok := integer(get, "WORKER_MAX_OUTPUT_TOKENS", outputCeiling, &errs); ok {
		lim.MaxOutputTokens = int(v)
	}
	if v, ok := integer(get, "WORKER_DEFAULT_TIMEOUT_MS", 60_000, &errs); ok {
		lim.DefaultTimeoutMS = int(v)
	}
	if v, ok := integer(get, "WORKER_MAX_TIMEOUT_MS", timeoutCeiling, &errs); ok {
		lim.MaxTimeoutMS = int(v)
	}
	if v, ok := usd(get, "WORKER_REQUEST_LIMIT_USD", "0.05", &errs); ok {
		lim.RequestLimitNano = v
	}
	if lim.MaxTaskBytes < 1 || lim.MaxContextBytes < 1 || lim.MaxOutputTokens < 1 || lim.MaxOutputTokens > policy.MaxOutputTokens {
		bad("task and context limits must be positive and output limit must be between 1 and %d", policy.MaxOutputTokens)
	}
	if lim.DefaultTimeoutMS < 1 || lim.MaxTimeoutMS < lim.DefaultTimeoutMS || lim.MaxTimeoutMS > 580_000 {
		bad("timeout limits are inconsistent")
	}
	if lim.RequestLimitNano < 1 {
		bad("WORKER_REQUEST_LIMIT_USD must be positive")
	}
	cfg.Limits = lim
	if v, ok := usd(get, "WORKER_MONTH_LIMIT_USD", "5", &errs); ok {
		if v < lim.RequestLimitNano {
			bad("WORKER_MONTH_LIMIT_USD must be at least the request limit")
		}
		cfg.MonthLimitNano = v
	}
	// Credits are a separate unit with separate limits. A credit billed route
	// requires both limits; without them no order may be accepted.
	if v, ok := credits(get, "WORKER_REQUEST_LIMIT_CREDITS", "", &errs); ok {
		lim.RequestLimitNanoCredits = v
		cfg.Limits = lim
	}
	if v, ok := credits(get, "WORKER_MONTH_LIMIT_CREDITS", "", &errs); ok {
		cfg.MonthLimitNanoCredits = v
	}

	profile := policy.Profile{
		Name:    text(get, "WORKER_PROFILE_NAME", "default"),
		Quality: strings.ToLower(text(get, "WORKER_PROFILE_QUALITY", policy.QualityStandard)),
	}
	if v, ok := integer(get, "WORKER_DEFAULT_OUTPUT_TOKENS", min(standardOutput, int64(lim.MaxOutputTokens)), &errs); ok {
		profile.DefaultOutputTokens = int(v)
	}
	switch profile.Quality {
	case policy.QualityLow, policy.QualityStandard, policy.QualityHigh:
	default:
		bad("WORKER_PROFILE_QUALITY must be low, standard or high")
	}
	if profile.DefaultOutputTokens < 1 || profile.DefaultOutputTokens > lim.MaxOutputTokens {
		bad("WORKER_DEFAULT_OUTPUT_TOKENS must be between 1 and WORKER_MAX_OUTPUT_TOKENS")
	}

	if cfg.RoutesMode {
		if strings.TrimSpace(get("WORKER_PROFILE_QUALITY")) != "" {
			bad(ProfileQualityRoutesDetail)
		}
		cfg.Routes, profile = loadRoutes(get, routeNames, lim, cfg.MonthLimitNanoCredits, profile, &errs)
		cfg.Limits = lim
	} else {
		cfg.Provider.Kind = kind
		cfg.Provider.MockContent = text(get, "WORKER_MOCK_CONTENT", "mock worker result")
		switch kind {
		case "mock":
			mock := Mock{Verified: true}
			if v, ok := integer(get, "WORKER_MOCK_INPUT_TOKENS", 120, &errs); ok {
				mock.InputTokens = v
			}
			if v, ok := integer(get, "WORKER_MOCK_OUTPUT_TOKENS", 80, &errs); ok {
				mock.OutputTokens = v
			}
			if v, ok := usd(get, "WORKER_MOCK_COST_USD", "0.0002", &errs); ok {
				mock.CostNano = v
			}
			if v, ok := usd(get, "WORKER_MOCK_BOUND_USD", "0.01", &errs); ok {
				mock.BoundNano = v
			}
			if v, ok := usd(get, "WORKER_MOCK_QUOTA_REMAINING_USD", "1", &errs); ok {
				mock.QuotaRemaining = v
			}
			if v, ok := integer(get, "WORKER_MOCK_DELAY_MS", 0, &errs); ok {
				if v < 0 || v > 60_000 {
					bad("WORKER_MOCK_DELAY_MS must be between 0 and 60000")
				} else {
					mock.DelayMS = int(v)
				}
			}
			if mock.BoundNano < mock.CostNano {
				bad("WORKER_MOCK_BOUND_USD must be at least WORKER_MOCK_COST_USD")
			}
			if mock.QuotaRemaining < mock.BoundNano {
				bad("WORKER_MOCK_QUOTA_REMAINING_USD must be at least the mock bound")
			}
			cfg.Provider.Mock = mock
			profile.Provider = "mock"
			profile.Model = text(get, "WORKER_MOCK_MODEL", "mock-model")
		case "local":
			l := local.Config{
				BaseURL:                 strings.TrimSpace(get("WORKER_LOCAL_BASE_URL")),
				Model:                   strings.TrimSpace(get("WORKER_LOCAL_MODEL")),
				ReasoningEffort:         strings.ToLower(strings.TrimSpace(get("WORKER_LOCAL_REASONING_EFFORT"))),
				AllowedNets:             list(get, "WORKER_LOCAL_ALLOWED_NETS", nil),
				AllowedReasoningEfforts: list(get, "WORKER_LOCAL_ALLOWED_REASONING_EFFORTS", nil),
			}
			if v, ok := integer(get, "WORKER_LOCAL_CONTEXT_TOKENS", 0, &errs); ok {
				l.ContextTokens = int(v)
			}
			l.CallTimeout = duration(get, "WORKER_LOCAL_CALL_TIMEOUT_MS", min(210000, int64(lim.MaxTimeoutMS)), &errs)
			l.DialTimeout = duration(get, "WORKER_LOCAL_DIAL_TIMEOUT_MS", 2_000, &errs)
			switch strings.ToLower(strings.TrimSpace(get("WORKER_LOCAL_STOP_SEMANTICS"))) {
			case "":
				l.StopSemantics = local.StopAmbiguous
			case local.StopDistinct:
				l.StopSemantics = local.StopDistinct
			case local.StopAmbiguous:
				l.StopSemantics = local.StopAmbiguous
			default:
				bad("WORKER_LOCAL_STOP_SEMANTICS must be distinct or ambiguous")
			}
			if l.BaseURL == "" {
				bad("WORKER_LOCAL_BASE_URL is required for the local provider")
			}
			if l.Model == "" {
				bad("WORKER_LOCAL_MODEL is required for the local provider")
			}
			if l.ContextTokens < 1 {
				bad("WORKER_LOCAL_CONTEXT_TOKENS is required for the local provider")
			}
			if l.CallTimeout > time.Duration(lim.MaxTimeoutMS)*time.Millisecond {
				bad("WORKER_LOCAL_CALL_TIMEOUT_MS must not exceed WORKER_MAX_TIMEOUT_MS")
			}
			for _, effort := range l.AllowedReasoningEfforts {
				if !local.SupportsReasoningEffort(effort) {
					bad("WORKER_LOCAL_ALLOWED_REASONING_EFFORTS contains an unsupported level")
				}
			}
			profile.ReasoningEfforts = l.AllowedReasoningEfforts
			lim.MaxTimeoutMS = min(lim.MaxTimeoutMS, int(l.CallTimeout.Milliseconds()))
			if strings.TrimSpace(get("WORKER_DEFAULT_TIMEOUT_MS")) == "" {
				lim.DefaultTimeoutMS = lim.MaxTimeoutMS
			}
			cfg.Provider.Local = l
			profile.Provider = "local"
			profile.Model = l.Model
		case "openrouter":
			or := loadOpenRouter("WORKER_OR_", lim, get, &errs)
			lim.MaxTimeoutMS = min(lim.MaxTimeoutMS, int(or.CallTimeout.Milliseconds()))
			cfg.Provider.OpenRouter = or
			profile.Provider = "openrouter"
			profile.Model = or.Model
			profile.ReasoningEfforts = or.AllowedReasoningEfforts
		case "qoder":
			// The route stays disabled by default. A real Qoder route is only
			// enabled by an explicit operator decision.
			if !boolean(get, "WORKER_QODER_ENABLED", false, &errs) {
				bad("WORKER_QODER_ENABLED must be true for the qoder provider")
				break
			}
			q, requestTimeout := loadQoder("WORKER_QODER_", cfg.MonthLimitNanoCredits, lim, get, &errs)
			lim.MaxTimeoutMS = min(lim.MaxTimeoutMS, int(requestTimeout.Milliseconds()))
			if q.Expect.MaxOutputTokens > 0 {
				lim.MaxOutputTokens = min(lim.MaxOutputTokens, q.Expect.MaxOutputTokens)
			}
			cfg.Provider.Qoder = q
			profile.Provider = "qoder"
			profile.Model = q.Expect.Model
		default:
			bad("WORKER_PROVIDER must be mock, local, openrouter or qoder")
		}
	}
	// Defaults follow this route's effective limits. Explicit orders outside
	// those limits are rejected by the policy before reservation or inference.
	lim.DefaultTimeoutMS = min(lim.DefaultTimeoutMS, lim.MaxTimeoutMS)
	profile.DefaultOutputTokens = min(profile.DefaultOutputTokens, lim.MaxOutputTokens)
	cfg.Limits = lim
	cfg.Profile = profile

	if len(errs) > 0 {
		return Config{}, errors.New("config: " + strings.Join(errs, "; "))
	}
	return cfg, nil
}

// routeNamePattern is the allowed shape of a route and profile name.
var routeNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// loadOpenRouter builds the OpenRouter configuration of one route slot. The
// prefix is the key prefix: "WORKER_OR_" for the single provider and
// "<WORKER_ROUTE_X_>OR_" for a route of the multi-route mode.
func loadOpenRouter(prefix string, lim policy.Limits, get func(string) string, errs *[]string) openrouter.Config {
	bad := func(format string, args ...any) { *errs = append(*errs, fmt.Sprintf(format, args...)) }
	apiKey := strings.TrimSpace(get(prefix + "API_KEY"))
	if apiKey == "" {
		if path := strings.TrimSpace(get(prefix + "API_KEY_FILE")); path != "" {
			raw, err := os.ReadFile(path)
			if err != nil {
				bad("%sAPI_KEY_FILE is not readable", prefix)
			} else {
				apiKey = strings.TrimSpace(string(raw))
			}
		}
	}
	or := openrouter.Config{
		BaseURL:                 text(get, prefix+"BASE_URL", ""),
		APIKey:                  apiKey,
		Model:                   strings.TrimSpace(get(prefix + "MODEL")),
		Subprovider:             strings.TrimSpace(get(prefix + "SUBPROVIDER")),
		ReasoningEffort:         strings.ToLower(strings.TrimSpace(get(prefix + "REASONING_EFFORT"))),
		AllowedReasoningEfforts: list(get, prefix+"ALLOWED_REASONING_EFFORTS", nil),
		AllowInsecure:           boolean(get, prefix+"ALLOW_INSECURE", false, errs),
	}
	if v, ok := integer(get, prefix+"PRICE_INPUT_NANO_PER_MTOK", 0, errs); ok {
		or.PriceInputNanoPerMTok = v
	}
	if v, ok := integer(get, prefix+"PRICE_OUTPUT_NANO_PER_MTOK", 0, errs); ok {
		or.PriceOutputNanoPerMTok = v
	}
	if v, ok := integer(get, prefix+"PRICE_REQUEST_NANO", 0, errs); ok {
		or.PriceRequestNano = v
	}
	if v, ok := integer(get, prefix+"INPUT_OVERHEAD_TOKENS", 64, errs); ok {
		or.InputOverheadTokens = int(v)
	}
	if v, ok := integer(get, prefix+"REASONING_OUTPUT_BOUND", 0, errs); ok {
		or.ReasoningOutputBound = int(v)
	}
	if v, ok := integer(get, prefix+"CONTEXT_TOKENS", 0, errs); ok {
		or.ContextTokens = int(v)
	}
	if v, ok := integer(get, prefix+"MAX_OUTPUT_TOKENS", 0, errs); ok {
		or.MaxOutputTokens = int(v)
	}
	if v := strings.TrimSpace(get(prefix + "VERIFY_SUBPROVIDER")); v != "" {
		or.DisableSubproviderVerification = !boolean(get, prefix+"VERIFY_SUBPROVIDER", true, errs)
	}
	or.CallTimeout = duration(get, prefix+"CALL_TIMEOUT_MS", 30_000, errs)
	if or.CallTimeout > time.Duration(lim.MaxTimeoutMS)*time.Millisecond {
		bad("%sCALL_TIMEOUT_MS must not exceed WORKER_MAX_TIMEOUT_MS", prefix)
	}
	if or.APIKey == "" {
		bad("%sAPI_KEY or %sAPI_KEY_FILE is required", prefix, prefix)
	}
	if or.Model == "" {
		bad("%sMODEL is required", prefix)
	}
	if or.Subprovider == "" {
		bad("%sSUBPROVIDER is required", prefix)
	}
	if or.PriceInputNanoPerMTok <= 0 || or.PriceOutputNanoPerMTok <= 0 {
		bad("%s prices must be positive so that a cost bound is enforceable", strings.TrimSuffix(prefix, "_"))
	}
	if or.InputOverheadTokens < 0 || or.ReasoningOutputBound < 0 {
		bad("%s overhead values must not be negative", strings.TrimSuffix(prefix, "_"))
	}
	if or.InputOverheadTokens < openrouter.MinInputOverheadTokens {
		bad("%sINPUT_OVERHEAD_TOKENS must be at least %d so that a cost bound is enforceable",
			prefix, openrouter.MinInputOverheadTokens)
	}
	if or.ReasoningEffort != "" && or.ReasoningOutputBound <= 0 {
		bad("%sREASONING_EFFORT needs a positive %sREASONING_OUTPUT_BOUND", prefix, prefix)
	}
	for _, effort := range or.AllowedReasoningEfforts {
		if !validEffort(effort) {
			bad("%sALLOWED_REASONING_EFFORTS contains an unsupported level", prefix)
		}
	}
	if len(or.AllowedReasoningEfforts) > 0 && or.ReasoningOutputBound <= 0 {
		bad("%sALLOWED_REASONING_EFFORTS needs a positive %sREASONING_OUTPUT_BOUND", prefix, prefix)
	}
	return or
}

// loadQoder builds the core-side control channel configuration of one Qoder
// route slot. The prefix is the key prefix: "WORKER_QODER_" for the single
// provider and "<WORKER_ROUTE_X_>QODER_" for a route of the multi-route mode.
// It returns the request timeout so that the caller can apply it to the shared
// limits.
func loadQoder(prefix string, monthCredits int64, lim policy.Limits,
	get func(string) string, errs *[]string) (qoderclient.Config, time.Duration) {
	bad := func(format string, args ...any) { *errs = append(*errs, fmt.Sprintf(format, args...)) }
	// The core neither knows the runtime nor holds its access token. A core
	// environment that carries these values is a deployment mistake.
	for _, key := range []string{"TOKEN_FILE", "CLI", "SETTINGS"} {
		if strings.TrimSpace(get(prefix+key)) != "" {
			bad("%s%s belongs into the adapter container, not into the core", prefix, key)
		}
	}
	q := qoderclient.Config{
		SocketPath: text(get, prefix+"SOCKET", qoderapi.DefaultSocketPath),
		SecretFile: strings.TrimSpace(get(prefix + "SECRET_FILE")),
		Expect: qoderclient.Expect{
			Model:          strings.TrimSpace(get(prefix + "MODEL")),
			ModelID:        strings.TrimSpace(get(prefix + "MODEL_ID")),
			Effort:         strings.ToLower(strings.TrimSpace(get(prefix + "EFFORT"))),
			CLISHA256:      strings.ToLower(strings.TrimSpace(get(prefix + "CLI_SHA256"))),
			SettingsSHA256: strings.ToLower(strings.TrimSpace(get(prefix + "SETTINGS_SHA256"))),
		},
	}
	if v, ok := integer(get, prefix+"MAX_OUTPUT_TOKENS", int64(lim.MaxOutputTokens), errs); ok {
		if v < 1 || int(v) > lim.MaxOutputTokens {
			bad("%sMAX_OUTPUT_TOKENS must be between 1 and WORKER_MAX_OUTPUT_TOKENS", prefix)
		} else {
			q.Expect.MaxOutputTokens = int(v)
		}
	}
	if v, ok := credits(get, prefix+"CREDIT_BOUND", "", errs); ok {
		q.Expect.CreditBoundNano = v
	}
	q.DialTimeout = duration(get, prefix+"DIAL_TIMEOUT_MS", 2_000, errs)
	q.RequestTimeout = duration(get, prefix+"REQUEST_TIMEOUT_MS", 180_000, errs)
	if q.RequestTimeout > time.Duration(lim.MaxTimeoutMS)*time.Millisecond {
		bad("%sREQUEST_TIMEOUT_MS must not exceed WORKER_MAX_TIMEOUT_MS", prefix)
	}
	if q.SecretFile == "" {
		bad("%sSECRET_FILE is required", prefix)
	}
	if len(q.Expect.CLISHA256) != 64 || len(q.Expect.SettingsSHA256) != 64 {
		bad("%sCLI_SHA256 and %sSETTINGS_SHA256 must be 64 hex characters", prefix, prefix)
	}
	if q.Expect.Model == "" || q.Expect.ModelID == "" {
		bad("%sMODEL and %sMODEL_ID are required", prefix, prefix)
	}
	if q.Expect.Effort == "" {
		bad("%sEFFORT is required", prefix)
	}
	if q.Expect.CreditBoundNano <= 0 {
		bad("%sCREDIT_BOUND must be positive", prefix)
	}
	if lim.RequestLimitNanoCredits <= 0 {
		bad("%sREQUEST_LIMIT_CREDITS must be positive for the qoder kind", strings.TrimSuffix(prefix, "_"))
	}
	if monthCredits < lim.RequestLimitNanoCredits {
		bad("WORKER_MONTH_LIMIT_CREDITS must be at least the credit request limit")
	}
	if q.Expect.CreditBoundNano > lim.RequestLimitNanoCredits {
		bad("%sCREDIT_BOUND must not exceed WORKER_REQUEST_LIMIT_CREDITS", prefix)
	}
	return q, q.RequestTimeout
}

// validEffort lists the reasoning effort levels the adapters accept.
func validEffort(effort string) bool {
	switch effort {
	case "minimal", "low", "medium", "high":
		return true
	}
	return false
}

// loadRoutes parses the multi-route configuration. Every enabled route gets a
// pinned profile named after the route; the default profile becomes the
// dynamic pool profile. Local, OpenRouter and Qoder routes all join one
// candidate list; without an explicit PRIORITY the standard order is local 10,
// OpenRouter 20 and Qoder 30. Cloud routes are disabled by default: enabling
// one is the explicit operator release. The dynamic selection stays cloud-free
// unless the order itself carries cloud_allowed and an explicit data class.
func loadRoutes(get func(string) string, names []string, lim policy.Limits, monthCredits int64,
	profile policy.Profile, errs *[]string) ([]Route, policy.Profile) {
	bad := func(format string, args ...any) { *errs = append(*errs, fmt.Sprintf(format, args...)) }
	replace := strings.NewReplacer("-", "_", ".", "_")
	var routes []Route
	seen := map[string]bool{}
	seenPrefix := map[string]string{}
	qualityRank := map[string]int{policy.QualityLow: 1, policy.QualityStandard: 2, policy.QualityHigh: 3}
	poolQuality := 0
	poolEfforts := map[string]bool{}
	for _, raw := range names {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if !routeNamePattern.MatchString(name) {
			bad("WORKER_ROUTES contains an invalid route name %q", raw)
			continue
		}
		if seen[name] {
			bad("WORKER_ROUTES names route %q twice", name)
			continue
		}
		if strings.EqualFold(name, profile.Name) {
			bad("route %q collides with WORKER_PROFILE_NAME %q", name, profile.Name)
			continue
		}
		prefixKey := strings.ToUpper(replace.Replace(name))
		if other, dup := seenPrefix[prefixKey]; dup {
			bad("route %q shares its environment prefix with route %q", name, other)
			continue
		}
		seen[name] = true
		seenPrefix[prefixKey] = name
		prefix := "WORKER_ROUTE_" + prefixKey + "_"
		val := func(key string) string { return strings.TrimSpace(get(prefix + key)) }

		r := Route{Name: name}
		r.Kind = strings.ToLower(val("KIND"))
		if r.Kind == "" {
			r.Kind = RouteKindLocal
		}
		switch r.Kind {
		case RouteKindLocal, RouteKindOpenRouter, RouteKindQoder:
		default:
			bad("%sKIND must be local, openrouter or qoder", prefix)
		}
		r.Quality = strings.ToLower(val("QUALITY"))
		if r.Quality == "" {
			r.Quality = policy.QualityStandard
		}
		switch r.Quality {
		case policy.QualityLow, policy.QualityStandard, policy.QualityHigh:
		default:
			bad("%sQUALITY must be low, standard or high", prefix)
			r.Quality = policy.QualityStandard
		}
		if v, ok := integer(get, prefix+"PRIORITY", defaultRoutePriority(r.Kind), errs); ok {
			r.Priority = int(v)
		}
		if v, ok := integer(get, prefix+"COST_RANK", 0, errs); ok {
			r.CostRank = int(v)
		}
		r.Enabled = boolean(get, prefix+"ENABLED", r.Kind == RouteKindLocal, errs)
		r.Pool = boolean(get, prefix+"POOL", r.Enabled && r.Kind == RouteKindLocal, errs)
		switch {
		case r.Enabled && r.Kind == RouteKindLocal:
			l := local.Config{
				BaseURL:                 val("BASE_URL"),
				Model:                   val("MODEL"),
				Models:                  list(get, prefix+"MODELS", nil),
				ReasoningEffort:         strings.ToLower(val("REASONING_EFFORT")),
				AllowedNets:             list(get, prefix+"ALLOWED_NETS", nil),
				AllowedReasoningEfforts: list(get, prefix+"ALLOWED_REASONING_EFFORTS", nil),
			}
			if v, ok := integer(get, prefix+"CONTEXT_TOKENS", 0, errs); ok {
				l.ContextTokens = int(v)
			}
			if v, ok := integer(get, prefix+"MAX_OUTPUT_TOKENS", 0, errs); ok {
				l.MaxOutputTokens = int(v)
			}
			l.CallTimeout = duration(get, prefix+"CALL_TIMEOUT_MS", min(210000, int64(lim.MaxTimeoutMS)), errs)
			l.DialTimeout = duration(get, prefix+"DIAL_TIMEOUT_MS", 2_000, errs)
			switch strings.ToLower(val("STOP_SEMANTICS")) {
			case "":
				l.StopSemantics = local.StopAmbiguous
			case local.StopDistinct:
				l.StopSemantics = local.StopDistinct
			case local.StopAmbiguous:
				l.StopSemantics = local.StopAmbiguous
			default:
				bad("%sSTOP_SEMANTICS must be distinct or ambiguous", prefix)
			}
			if l.BaseURL == "" {
				bad("%sBASE_URL is required for route %s", prefix, name)
			}
			if l.Model == "" && len(l.Models) == 0 {
				bad("%sMODEL or %sMODELS is required for route %s", prefix, prefix, name)
			}
			if l.ContextTokens < 1 {
				bad("%sCONTEXT_TOKENS is required for route %s", prefix, name)
			}
			if l.MaxOutputTokens < 0 {
				bad("%sMAX_OUTPUT_TOKENS must not be negative", prefix)
			}
			if l.MaxOutputTokens > lim.MaxOutputTokens {
				bad("%sMAX_OUTPUT_TOKENS must not exceed WORKER_MAX_OUTPUT_TOKENS", prefix)
			}
			if l.CallTimeout > time.Duration(lim.MaxTimeoutMS)*time.Millisecond {
				bad("%sCALL_TIMEOUT_MS must not exceed WORKER_MAX_TIMEOUT_MS", prefix)
			}
			for _, effort := range l.AllowedReasoningEfforts {
				if !local.SupportsReasoningEffort(effort) {
					bad("%sALLOWED_REASONING_EFFORTS contains an unsupported level", prefix)
				}
			}
			r.Model = l.Model
			if r.Model == "" && len(l.Models) > 0 {
				r.Model = l.Models[0]
			}
			r.Local = l
		case r.Enabled && r.Kind == RouteKindOpenRouter:
			// Enabling a cloud route is the operator release of that route.
			// The order level additionally needs cloud_allowed.
			r.OpenRouter = loadOpenRouter(prefix+"OR_", lim, get, errs)
			r.Model = r.OpenRouter.Model
		case r.Enabled && r.Kind == RouteKindQoder:
			r.Qoder, _ = loadQoder(prefix+"QODER_", monthCredits, lim, get, errs)
			r.Model = r.Qoder.Expect.Model
		case r.Enabled:
			bad("route %s has an unknown kind %s", name, r.Kind)
		}
		// A disabled route stays in the route list so that the management API
		// can see and re-enable it; it is never wired or pooled.
		routes = append(routes, r)
		if r.Enabled && r.Pool {
			if rank := qualityRank[r.Quality]; rank > poolQuality {
				poolQuality = rank
			}
			for _, effort := range r.Local.AllowedReasoningEfforts {
				poolEfforts[effort] = true
			}
			for _, effort := range r.OpenRouter.AllowedReasoningEfforts {
				poolEfforts[effort] = true
			}
		}
	}
	// The default profile becomes the dynamic pool profile. Its quality is the
	// best pool route so that a min_quality order is never refused by the
	// profile check before the selection sees the individual routes.
	profile.Provider = ""
	profile.Model = ""
	for _, r := range routes {
		if r.Enabled && r.Pool && qualityRank[r.Quality] >= poolQuality {
			profile.Quality = r.Quality
		}
	}
	efforts := make([]string, 0, len(poolEfforts))
	for effort := range poolEfforts {
		efforts = append(efforts, effort)
	}
	sort.Strings(efforts)
	profile.ReasoningEfforts = efforts
	return routes, profile
}

// defaultRoutePriority is the standard provider order of a route kind: local
// 10, OpenRouter 20, Qoder 30. Every explicit WORKER_ROUTE_<NAME>_PRIORITY
// overrides it, so the complete provider order is a configuration decision;
// the priority never changes the cloud authorization gate. Unknown kinds use
// 100 and are rejected by the loader below.
func defaultRoutePriority(kind string) int64 {
	switch kind {
	case RouteKindLocal:
		return 10
	case RouteKindOpenRouter:
		return 20
	case RouteKindQoder:
		return 30
	}
	return 100
}

func loadTokens(get func(string) string) ([]auth.Entry, error) {
	if path := strings.TrimSpace(get("WORKER_TOKEN_FILE")); path != "" {
		return auth.LoadFile(path)
	}
	inline := strings.TrimSpace(get("WORKER_TOKENS"))
	if inline == "" {
		return nil, errors.New("WORKER_TOKEN_FILE or WORKER_TOKENS is required")
	}
	var entries []auth.Entry
	for _, line := range strings.Split(inline, ";") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		e, err := auth.ParseEntry(line)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return nil, errors.New("no token entries found")
	}
	return entries, nil
}

func text(get func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(get(key)); v != "" {
		return v
	}
	return fallback
}

func list(get func(string) string, key string, fallback []string) []string {
	raw := strings.TrimSpace(get(key))
	if raw == "" {
		return fallback
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func integer(get func(string) string, key string, fallback int64, errs *[]string) (int64, bool) {
	raw := strings.TrimSpace(get(key))
	if raw == "" {
		return fallback, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s must be an integer", key))
		return 0, false
	}
	return v, true
}

func duration(get func(string) string, key string, fallback int64, errs *[]string) time.Duration {
	v, ok := integer(get, key, fallback, errs)
	if !ok {
		return 0
	}
	if v < 1 {
		*errs = append(*errs, fmt.Sprintf("%s must be at least 1", key))
		return 0
	}
	return time.Duration(v) * time.Millisecond
}

func usd(get func(string) string, key, fallback string, errs *[]string) (int64, bool) {
	raw := strings.TrimSpace(get(key))
	if raw == "" {
		raw = fallback
	}
	v, err := money.ParseUSD(raw)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s must be a non-negative decimal", key))
		return 0, false
	}
	return v, true
}

func credits(get func(string) string, key, fallback string, errs *[]string) (int64, bool) {
	raw := strings.TrimSpace(get(key))
	if raw == "" {
		raw = fallback
	}
	if raw == "" {
		return 0, true
	}
	v, err := money.ParseCredits(raw)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("%s must be a non-negative decimal", key))
		return 0, false
	}
	return v, true
}

// boolean reads a boolean configuration value. Anything that is not a known
// spelling is a configuration error instead of a silent fallback: an invalid
// value must never hide the operator's intent.
func boolean(get func(string) string, key string, fallback bool, errs *[]string) bool {
	raw := strings.ToLower(strings.TrimSpace(get(key)))
	switch raw {
	case "":
		return fallback
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		*errs = append(*errs, fmt.Sprintf("%s must be a boolean (1/true/yes/on or 0/false/no/off)", key))
		return fallback
	}
}
