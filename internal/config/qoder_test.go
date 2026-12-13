package config

import (
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/qoderapi"
)

func qoderEnv() map[string]string {
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "qoder"
	pairs["WORKER_QODER_ENABLED"] = "true"
	pairs["WORKER_QODER_SECRET_FILE"] = "/run/worker-qoder/adapter.secret"
	pairs["WORKER_QODER_CLI_SHA256"] = strings.Repeat("a", 64)
	pairs["WORKER_QODER_SETTINGS_SHA256"] = strings.Repeat("b", 64)
	pairs["WORKER_QODER_MODEL"] = "qoder-model"
	pairs["WORKER_QODER_MODEL_ID"] = "qoder-model-id"
	pairs["WORKER_QODER_EFFORT"] = "medium"
	pairs["WORKER_QODER_CREDIT_BOUND"] = "0.5"
	pairs["WORKER_REQUEST_LIMIT_CREDITS"] = "1"
	pairs["WORKER_MONTH_LIMIT_CREDITS"] = "20"
	return pairs
}

func TestLoadQoderQualifiedRoute(t *testing.T) {
	cfg, err := Load(env(qoderEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.Kind != "qoder" || cfg.Profile.Provider != "qoder" || cfg.Profile.Model != "qoder-model" {
		t.Errorf("unexpected provider or profile: %+v", cfg.Profile)
	}
	q := cfg.Provider.Qoder
	if q.SocketPath != qoderapi.DefaultSocketPath || q.SecretFile != "/run/worker-qoder/adapter.secret" {
		t.Errorf("unexpected control channel: %+v", q)
	}
	e := q.Expect
	if e.CLISHA256 != strings.Repeat("a", 64) || e.SettingsSHA256 != strings.Repeat("b", 64) {
		t.Errorf("unexpected digests: %+v", e)
	}
	if e.Model != "qoder-model" || e.ModelID != "qoder-model-id" || e.Effort != "medium" {
		t.Errorf("unexpected model configuration: %+v", e)
	}
	if e.CreditBoundNano != 500_000_000 {
		t.Errorf("credit bound = %d", e.CreditBoundNano)
	}
	if e.MaxOutputTokens != 4096 || q.DialTimeout != 2*time.Second || q.RequestTimeout != 180*time.Second {
		t.Errorf("unexpected order limits: %+v", q)
	}
	if cfg.Limits.RequestLimitNanoCredits != 1_000_000_000 || cfg.MonthLimitNanoCredits != 20_000_000_000 {
		t.Errorf("unexpected credit limits: %d %d", cfg.Limits.RequestLimitNanoCredits, cfg.MonthLimitNanoCredits)
	}
	if cfg.Limits.RequestLimitNano != 50_000_000 || cfg.MonthLimitNano != 5_000_000_000 {
		t.Errorf("the USD limits changed: %d %d", cfg.Limits.RequestLimitNano, cfg.MonthLimitNano)
	}
}

func TestLoadQoderRejectsUnqualifiedRoutes(t *testing.T) {
	cases := map[string]func(map[string]string){
		"route not enabled":     func(p map[string]string) { p["WORKER_QODER_ENABLED"] = "false" },
		"enabled flag missing":  func(p map[string]string) { delete(p, "WORKER_QODER_ENABLED") },
		"missing secret file":   func(p map[string]string) { delete(p, "WORKER_QODER_SECRET_FILE") },
		"short cli digest":      func(p map[string]string) { p["WORKER_QODER_CLI_SHA256"] = "abc" },
		"short settings digest": func(p map[string]string) { p["WORKER_QODER_SETTINGS_SHA256"] = "abc" },
		"missing model":         func(p map[string]string) { delete(p, "WORKER_QODER_MODEL") },
		"missing model id":      func(p map[string]string) { delete(p, "WORKER_QODER_MODEL_ID") },
		"missing effort":        func(p map[string]string) { delete(p, "WORKER_QODER_EFFORT") },
		"missing credit bound":  func(p map[string]string) { delete(p, "WORKER_QODER_CREDIT_BOUND") },
		"zero credit bound":     func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0" },
		"invalid credit bound":  func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0.5x" },
		"no credit request limit": func(p map[string]string) {
			delete(p, "WORKER_REQUEST_LIMIT_CREDITS")
		},
		"no credit month limit":      func(p map[string]string) { delete(p, "WORKER_MONTH_LIMIT_CREDITS") },
		"credit month below request": func(p map[string]string) { p["WORKER_MONTH_LIMIT_CREDITS"] = "0.5" },
		"credit bound above request limit": func(p map[string]string) {
			p["WORKER_QODER_CREDIT_BOUND"] = "2"
		},
		"invalid credit request limit": func(p map[string]string) {
			p["WORKER_REQUEST_LIMIT_CREDITS"] = "-1"
		},
		"output tokens above the server limit": func(p map[string]string) {
			p["WORKER_QODER_MAX_OUTPUT_TOKENS"] = "99999"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			pairs := qoderEnv()
			mutate(pairs)
			if _, err := Load(env(pairs)); err == nil {
				t.Error("an unqualified qoder route was accepted")
			}
		})
	}
}

// The core must not carry the runtime or its access token. A core environment
// that names them is refused instead of silently ignoring the value.
func TestLoadQoderRefusesRuntimeValuesInTheCore(t *testing.T) {
	for _, key := range []string{"WORKER_QODER_TOKEN_FILE", "WORKER_QODER_CLI", "WORKER_QODER_SETTINGS"} {
		t.Run(key, func(t *testing.T) {
			pairs := qoderEnv()
			pairs[key] = "/somewhere/secret"
			_, err := Load(env(pairs))
			if err == nil {
				t.Fatal("a core environment with a runtime value was accepted")
			}
			if !strings.Contains(err.Error(), key) {
				t.Errorf("the error does not name %s: %v", key, err)
			}
		})
	}
}

func TestCreditLimitsStaySeparateFromUSD(t *testing.T) {
	cfg, err := Load(env(baseEnv()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.RequestLimitNanoCredits != 0 || cfg.MonthLimitNanoCredits != 0 {
		t.Errorf("a USD route received credit limits: %d %d",
			cfg.Limits.RequestLimitNanoCredits, cfg.MonthLimitNanoCredits)
	}

	pairs := baseEnv()
	pairs["WORKER_REQUEST_LIMIT_CREDITS"] = "0.25"
	pairs["WORKER_MONTH_LIMIT_CREDITS"] = "3"
	cfg, err = Load(env(pairs))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limits.RequestLimitNanoCredits != 250_000_000 || cfg.MonthLimitNanoCredits != 3_000_000_000 {
		t.Errorf("unexpected credit limits: %d %d",
			cfg.Limits.RequestLimitNanoCredits, cfg.MonthLimitNanoCredits)
	}
	if cfg.Limits.RequestLimitNano != 50_000_000 || cfg.MonthLimitNano != 5_000_000_000 {
		t.Errorf("credit limits changed the USD limits: %d %d",
			cfg.Limits.RequestLimitNano, cfg.MonthLimitNano)
	}

	for _, key := range []string{"WORKER_REQUEST_LIMIT_CREDITS", "WORKER_MONTH_LIMIT_CREDITS"} {
		invalid := baseEnv()
		invalid[key] = "abc"
		if _, err := Load(env(invalid)); err == nil {
			t.Errorf("%s accepted an invalid decimal", key)
		}
	}
}
