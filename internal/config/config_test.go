package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/policy"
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
