package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testQoderToken = "qoder-test-token"

func qoderEnv(t *testing.T) map[string]string {
	t.Helper()
	tokenPath := filepath.Join(t.TempDir(), "qoder_token")
	if err := os.WriteFile(tokenPath, []byte("  "+testQoderToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pairs := baseEnv()
	pairs["WORKER_PROVIDER"] = "qoder"
	pairs["WORKER_QODER_ENABLED"] = "true"
	pairs["WORKER_QODER_CLI"] = "/opt/qoder/bin/qoder"
	pairs["WORKER_QODER_CLI_SHA256"] = strings.Repeat("a", 64)
	pairs["WORKER_QODER_SETTINGS"] = "/opt/qoder/settings.json"
	pairs["WORKER_QODER_SETTINGS_SHA256"] = strings.Repeat("b", 64)
	pairs["WORKER_QODER_MODEL"] = "qoder-model"
	pairs["WORKER_QODER_MODEL_ID"] = "qoder-model-id"
	pairs["WORKER_QODER_EFFORT"] = "medium"
	pairs["WORKER_QODER_EFFORTS"] = "low,medium,high"
	pairs["WORKER_QODER_TOKEN_FILE"] = tokenPath
	pairs["WORKER_QODER_CREDIT_BOUND"] = "0.5"
	pairs["WORKER_REQUEST_LIMIT_CREDITS"] = "1"
	pairs["WORKER_MONTH_LIMIT_CREDITS"] = "20"
	return pairs
}

func TestLoadQoderQualifiedRoute(t *testing.T) {
	cfg, err := Load(env(qoderEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider.Kind != "qoder" || cfg.Profile.Provider != "qoder" || cfg.Profile.Model != "qoder-model" {
		t.Errorf("unexpected provider or profile: %+v", cfg.Profile)
	}
	q := cfg.Provider.Qoder
	if q.CLIPath != "/opt/qoder/bin/qoder" || q.SettingsPath != "/opt/qoder/settings.json" {
		t.Errorf("unexpected runtime paths: %+v", q)
	}
	if q.CLISHA256 != strings.Repeat("a", 64) || q.SettingsSHA256 != strings.Repeat("b", 64) {
		t.Errorf("unexpected digests: %+v", q)
	}
	if q.Model != "qoder-model" || q.ModelID != "qoder-model-id" || q.Effort != "medium" {
		t.Errorf("unexpected model configuration: %+v", q)
	}
	if q.Token != testQoderToken {
		t.Errorf("token = %q", q.Token)
	}
	if q.CreditBoundNano != 500_000_000 {
		t.Errorf("credit bound = %d", q.CreditBoundNano)
	}
	if q.MaxOutputTokens != 4096 || q.ResultTimeout != time.Minute ||
		q.CleanupTimeout != 30*time.Second || q.KillGrace != 3*time.Second {
		t.Errorf("unexpected process limits: %+v", q)
	}
	if q.MaxStdoutBytes != 1<<20 || q.MaxResultBytes != 256<<10 || q.JobRoot != "/tmp/worker-qoder" {
		t.Errorf("unexpected output limits: %+v", q)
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
		"missing cli":           func(p map[string]string) { delete(p, "WORKER_QODER_CLI") },
		"missing settings":      func(p map[string]string) { delete(p, "WORKER_QODER_SETTINGS") },
		"short cli digest":      func(p map[string]string) { p["WORKER_QODER_CLI_SHA256"] = "abc" },
		"short settings digest": func(p map[string]string) { p["WORKER_QODER_SETTINGS_SHA256"] = "abc" },
		"missing model":         func(p map[string]string) { delete(p, "WORKER_QODER_MODEL") },
		"effort not offered":    func(p map[string]string) { p["WORKER_QODER_EFFORT"] = "extreme" },
		"no offered efforts":    func(p map[string]string) { delete(p, "WORKER_QODER_EFFORTS") },
		"missing token file":    func(p map[string]string) { delete(p, "WORKER_QODER_TOKEN_FILE") },
		"unreadable token file": func(p map[string]string) {
			p["WORKER_QODER_TOKEN_FILE"] = filepath.Join(t.TempDir(), "missing")
		},
		"missing credit bound":             func(p map[string]string) { delete(p, "WORKER_QODER_CREDIT_BOUND") },
		"zero credit bound":                func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0" },
		"invalid credit bound":             func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0.5x" },
		"no credit request limit":          func(p map[string]string) { delete(p, "WORKER_REQUEST_LIMIT_CREDITS") },
		"no credit month limit":            func(p map[string]string) { delete(p, "WORKER_MONTH_LIMIT_CREDITS") },
		"credit month below request":       func(p map[string]string) { p["WORKER_MONTH_LIMIT_CREDITS"] = "0.5" },
		"credit bound above request limit": func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "2" },
		"invalid credit request limit":     func(p map[string]string) { p["WORKER_REQUEST_LIMIT_CREDITS"] = "-1" },
		"output tokens above the server limit": func(p map[string]string) {
			p["WORKER_QODER_MAX_OUTPUT_TOKENS"] = "99999"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			pairs := qoderEnv(t)
			mutate(pairs)
			if _, err := Load(env(pairs)); err == nil {
				t.Error("an unqualified qoder route was accepted")
			}
		})
	}
}

func TestLoadQoderNeverEchoesTheToken(t *testing.T) {
	pairs := qoderEnv(t)
	delete(pairs, "WORKER_QODER_MODEL")
	_, err := Load(env(pairs))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), testQoderToken) {
		t.Error("error message leaked the qoder token")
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
