package config

import (
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider/openrouter"
	"worker-mcp/internal/provider/qoderclient"
)

func localEnv(pairs map[string]string) map[string]string {
	base := baseEnv()
	base["WORKER_PROVIDER"] = "local"
	base["WORKER_LOCAL_BASE_URL"] = "http://127.0.0.1:8080/v1"
	base["WORKER_LOCAL_MODEL"] = "Qwen3.8-Flash-Next NVIDIA-NVFP4"
	base["WORKER_LOCAL_CONTEXT_TOKENS"] = "262144"
	for key, value := range pairs {
		base[key] = value
	}
	return base
}

func TestLoadLocalProvider(t *testing.T) {
	cfg, err := Load(env(localEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.Kind != "local" || cfg.Profile.Provider != "local" {
		t.Errorf("unexpected provider: %s / %+v", cfg.Provider.Kind, cfg.Profile)
	}
	if cfg.Profile.Model != "Qwen3.8-Flash-Next NVIDIA-NVFP4" {
		t.Errorf("profile model = %q", cfg.Profile.Model)
	}
	local := cfg.Provider.Local
	if local.BaseURL != "http://127.0.0.1:8080/v1" || local.ContextTokens != 262144 {
		t.Errorf("unexpected endpoint: %+v", local)
	}
	if local.CallTimeout != 210*time.Second || local.DialTimeout != 2*time.Second ||
		cfg.Limits.DefaultTimeoutMS != 210000 || cfg.Limits.MaxTimeoutMS != 210000 {
		t.Errorf("unexpected timeouts: %+v", local)
	}
	if cfg.Profile.DefaultOutputTokens != 8192 || cfg.Limits.MaxOutputTokens != 16384 {
		t.Errorf("unexpected local output settings: %+v / %+v", cfg.Profile, cfg.Limits)
	}
	if local.ReasoningEffort != "" || len(local.AllowedNets) != 0 {
		t.Errorf("unexpected optional settings: %+v", local)
	}
	// A local route bills nothing, so it must not depend on the credit limits.
	if cfg.Limits.RequestLimitNanoCredits != 0 || cfg.MonthLimitNanoCredits != 0 {
		t.Errorf("unexpected credit limits for a local route: %+v %d",
			cfg.Limits, cfg.MonthLimitNanoCredits)
	}
}

func TestLoadLocalProviderReadsOperatorSettings(t *testing.T) {
	cfg, err := Load(env(localEnv(map[string]string{
		"WORKER_LOCAL_BASE_URL":         "https://inference.lan.internal:8080/v1",
		"WORKER_LOCAL_MODEL":            "glm-5.3-flash",
		"WORKER_LOCAL_REASONING_EFFORT": "  HIGH ",
		"WORKER_LOCAL_ALLOWED_NETS":     "192.168.178.0/24, 100.64.0.0/10,",
		"WORKER_LOCAL_CALL_TIMEOUT_MS":  "60000",
		"WORKER_LOCAL_DIAL_TIMEOUT_MS":  "1500",
		"WORKER_MAX_TIMEOUT_MS":         "120000",
	})))
	if err != nil {
		t.Fatal(err)
	}
	local := cfg.Provider.Local
	if local.ReasoningEffort != "high" {
		t.Errorf("reasoning effort = %q, want the normalized value", local.ReasoningEffort)
	}
	if strings.Join(local.AllowedNets, ",") != "192.168.178.0/24,100.64.0.0/10" {
		t.Errorf("allowed nets = %v", local.AllowedNets)
	}
	if local.CallTimeout != time.Minute || local.DialTimeout != 1500*time.Millisecond {
		t.Errorf("unexpected timeouts: %+v", local)
	}
	if cfg.Profile.Model != "glm-5.3-flash" || cfg.Profile.Quality != policy.QualityStandard {
		t.Errorf("unexpected profile: %+v", cfg.Profile)
	}
}

func TestLoadLocalProviderRefusesUnusableRoutes(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  map[string]string
		want string
	}{
		{"missing url", map[string]string{"WORKER_LOCAL_BASE_URL": ""}, "WORKER_LOCAL_BASE_URL"},
		{"missing model", map[string]string{"WORKER_LOCAL_MODEL": ""}, "WORKER_LOCAL_MODEL"},
		{"missing context", map[string]string{"WORKER_LOCAL_CONTEXT_TOKENS": ""},
			"WORKER_LOCAL_CONTEXT_TOKENS"},
		{"zero context", map[string]string{"WORKER_LOCAL_CONTEXT_TOKENS": "0"},
			"WORKER_LOCAL_CONTEXT_TOKENS"},
		{"call timeout above the order limit",
			map[string]string{"WORKER_LOCAL_CALL_TIMEOUT_MS": "600000", "WORKER_MAX_TIMEOUT_MS": "180000"},
			"WORKER_LOCAL_CALL_TIMEOUT_MS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(env(localEnv(tc.set)))
			if err == nil {
				t.Fatal("an unusable local route was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q must name %s", err, tc.want)
			}
		})
	}
}

// TestLocalProviderNeedsNoCloudCredentials keeps the separation: the local route
// is configured without any cloud key or credit bound.
func TestLocalProviderNeedsNoCloudCredentials(t *testing.T) {
	cloud := localEnv(map[string]string{
		"WORKER_OR_API_KEY":            "",
		"WORKER_QODER_ENABLED":         "true",
		"WORKER_QODER_SECRET_FILE":     "/run/secrets/qoder",
		"WORKER_QODER_CREDIT_BOUND":    "1",
		"WORKER_REQUEST_LIMIT_CREDITS": "0.5",
	})
	cfg, err := Load(env(cloud))
	if err != nil {
		t.Fatalf("a local route must ignore the cloud settings: %v", err)
	}
	if cfg.Provider.Kind != "local" || cfg.Provider.Local.BaseURL == "" {
		t.Fatalf("unexpected provider state: %s", cfg.Provider.Kind)
	}
	if cfg.Provider.Qoder != (qoderclient.Config{}) {
		t.Errorf("the qoder control channel must stay unread for a local route: %+v", cfg.Provider.Qoder)
	}
	if cfg.Provider.OpenRouter != (openrouter.Config{}) {
		t.Errorf("the cloud route must stay unread for a local route: %+v", cfg.Provider.OpenRouter)
	}
	if cfg.Provider.Local.ReasoningEffort != "" {
		t.Errorf("unexpected reasoning effort: %+v", cfg.Provider.Local)
	}
}
func TestLocalConfiguredPhase2Limits(t *testing.T) {
	cfg, err := Load(func(key string) string {
		return localEnv(map[string]string{
			"WORKER_MAX_OUTPUT_TOKENS": "16384", "WORKER_MAX_TIMEOUT_MS": "240000",
			"WORKER_LOCAL_CALL_TIMEOUT_MS": "210000", "WORKER_LOCAL_ALLOWED_REASONING_EFFORTS": "none,low,max",
		})[key]
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.MaxOutputTokens != 16384 || cfg.Limits.MaxTimeoutMS != 210000 ||
		cfg.Profile.DefaultOutputTokens != 8192 || len(cfg.Profile.ReasoningEfforts) != 3 {
		t.Fatalf("unexpected limits or profile: %+v / %+v", cfg.Limits, cfg.Profile)
	}
}
