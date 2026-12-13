package adapterconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/qoderapi"
)

const testToken = "qoder-test-token"

func adapterEnv(t *testing.T) map[string]string {
	t.Helper()
	tokenPath := filepath.Join(t.TempDir(), "qoder_token")
	if err := os.WriteFile(tokenPath, []byte("  "+testToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"WORKER_ADAPTER_SECRET_FILE":     "/run/worker-qoder/adapter.secret",
		"WORKER_QODER_CLI":               "/opt/qoder/bin/qoder",
		"WORKER_QODER_CLI_SHA256":        strings.Repeat("A", 64),
		"WORKER_QODER_SETTINGS":          "/opt/qoder/settings.json",
		"WORKER_QODER_SETTINGS_SHA256":   strings.Repeat("b", 64),
		"WORKER_QODER_MODEL":             "qoder-model",
		"WORKER_QODER_MODEL_ID":          "qoder-model-id",
		"WORKER_QODER_EFFORT":            "Medium",
		"WORKER_QODER_EFFORTS":           "low, medium ,high",
		"WORKER_QODER_TOKEN_FILE":        tokenPath,
		"WORKER_QODER_CREDIT_BOUND":      "0.5",
		"WORKER_QODER_MAX_OUTPUT_TOKENS": "4096",
	}
}

func env(pairs map[string]string) func(string) string {
	return func(key string) string { return pairs[key] }
}

func TestLoadCompleteConfiguration(t *testing.T) {
	cfg, err := Load(env(adapterEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SocketPath != qoderapi.DefaultSocketPath || cfg.SecretFile != "/run/worker-qoder/adapter.secret" {
		t.Errorf("unexpected control channel: %+v", cfg)
	}
	if cfg.LogLevel != "info" || cfg.ShutdownGrace != 30*time.Second ||
		cfg.MaxRequestBytes != qoderapi.MaxRequestBytes || cfg.MaxTimeoutMS != 180_000 {
		t.Errorf("unexpected adapter defaults: %+v", cfg)
	}
	q := cfg.Qoder
	if q.CLIPath != "/opt/qoder/bin/qoder" || q.SettingsPath != "/opt/qoder/settings.json" {
		t.Errorf("unexpected runtime paths: %+v", q)
	}
	if q.CLISHA256 != strings.Repeat("a", 64) || q.SettingsSHA256 != strings.Repeat("b", 64) {
		t.Errorf("the digests were not normalized: %q %q", q.CLISHA256, q.SettingsSHA256)
	}
	if q.Model != "qoder-model" || q.ModelID != "qoder-model-id" || q.Effort != "medium" {
		t.Errorf("unexpected model configuration: %+v", q)
	}
	if len(q.Efforts) != 3 || q.Efforts[1] != "medium" {
		t.Errorf("unexpected effort list: %+v", q.Efforts)
	}
	if q.Token != testToken {
		t.Errorf("token = %q", q.Token)
	}
	if q.CreditBoundNano != 500_000_000 || q.MaxOutputTokens != 4096 {
		t.Errorf("unexpected order limits: %+v", q)
	}
	if q.JobRoot != "/tmp/worker-qoder" || q.ResultTimeout != time.Minute ||
		q.CleanupTimeout != 30*time.Second || q.KillGrace != 3*time.Second {
		t.Errorf("unexpected process limits: %+v", q)
	}
	if q.MaxStdoutBytes != 1<<20 || q.MaxResultBytes != 256<<10 {
		t.Errorf("unexpected output limits: %+v", q)
	}
}

func TestLoadRefusesAnIncompleteConfiguration(t *testing.T) {
	cases := map[string]func(map[string]string){
		"missing secret file": func(p map[string]string) { delete(p, "WORKER_ADAPTER_SECRET_FILE") },
		"unknown log level":   func(p map[string]string) { p["WORKER_ADAPTER_LOG_LEVEL"] = "trace" },
		"request bytes too small": func(p map[string]string) {
			p["WORKER_ADAPTER_MAX_REQUEST_BYTES"] = "1024"
		},
		"request bytes too large": func(p map[string]string) {
			p["WORKER_ADAPTER_MAX_REQUEST_BYTES"] = "99999999"
		},
		"request bytes not a number": func(p map[string]string) {
			p["WORKER_ADAPTER_MAX_REQUEST_BYTES"] = "many"
		},
		"timeout not positive": func(p map[string]string) { p["WORKER_ADAPTER_MAX_TIMEOUT_MS"] = "0" },
		"shutdown grace not positive": func(p map[string]string) {
			p["WORKER_ADAPTER_SHUTDOWN_GRACE_MS"] = "-1"
		},
		"missing cli":           func(p map[string]string) { delete(p, "WORKER_QODER_CLI") },
		"missing settings":      func(p map[string]string) { delete(p, "WORKER_QODER_SETTINGS") },
		"short cli digest":      func(p map[string]string) { p["WORKER_QODER_CLI_SHA256"] = "abc" },
		"short settings digest": func(p map[string]string) { p["WORKER_QODER_SETTINGS_SHA256"] = "abc" },
		"missing model":         func(p map[string]string) { delete(p, "WORKER_QODER_MODEL") },
		"missing model id":      func(p map[string]string) { delete(p, "WORKER_QODER_MODEL_ID") },
		"missing effort":        func(p map[string]string) { delete(p, "WORKER_QODER_EFFORT") },
		"effort not offered":    func(p map[string]string) { p["WORKER_QODER_EFFORT"] = "extreme" },
		"no offered efforts":    func(p map[string]string) { delete(p, "WORKER_QODER_EFFORTS") },
		"missing token file":    func(p map[string]string) { delete(p, "WORKER_QODER_TOKEN_FILE") },
		"unreadable token file": func(p map[string]string) {
			p["WORKER_QODER_TOKEN_FILE"] = filepath.Join(t.TempDir(), "missing")
		},
		"empty token file": func(p map[string]string) {
			path := filepath.Join(t.TempDir(), "empty")
			if err := os.WriteFile(path, []byte("  \n"), 0o600); err != nil {
				t.Fatal(err)
			}
			p["WORKER_QODER_TOKEN_FILE"] = path
		},
		"missing credit bound": func(p map[string]string) { delete(p, "WORKER_QODER_CREDIT_BOUND") },
		"zero credit bound":    func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0" },
		"invalid credit bound": func(p map[string]string) { p["WORKER_QODER_CREDIT_BOUND"] = "0.5x" },
		"output tokens zero":   func(p map[string]string) { p["WORKER_QODER_MAX_OUTPUT_TOKENS"] = "0" },
		"result bytes too small": func(p map[string]string) {
			p["WORKER_QODER_MAX_RESULT_BYTES"] = "16"
		},
		"result bytes too large": func(p map[string]string) {
			p["WORKER_QODER_MAX_RESULT_BYTES"] = "99999999"
		},
		"result timeout not positive": func(p map[string]string) {
			p["WORKER_QODER_RESULT_TIMEOUT_MS"] = "0"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			pairs := adapterEnv(t)
			mutate(pairs)
			if _, err := Load(env(pairs)); err == nil {
				t.Error("an incomplete configuration was accepted")
			}
		})
	}
}

// An error message never carries the token.
func TestErrorsNeverEchoTheToken(t *testing.T) {
	pairs := adapterEnv(t)
	delete(pairs, "WORKER_QODER_MODEL")
	_, err := Load(env(pairs))
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), testToken) {
		t.Errorf("the error carries the token: %v", err)
	}
}

// Every problem is reported at once, so that a container start does not fail
// one setting at a time.
func TestLoadReportsEveryProblem(t *testing.T) {
	pairs := adapterEnv(t)
	delete(pairs, "WORKER_QODER_MODEL")
	delete(pairs, "WORKER_QODER_MODEL_ID")
	delete(pairs, "WORKER_ADAPTER_SECRET_FILE")
	_, err := Load(env(pairs))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, key := range []string{"WORKER_QODER_MODEL", "WORKER_QODER_MODEL_ID", "WORKER_ADAPTER_SECRET_FILE"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("the error does not name %s: %v", key, err)
		}
	}
}

func TestLoadAcceptsAnExplicitSocketAndLimits(t *testing.T) {
	pairs := adapterEnv(t)
	pairs["WORKER_ADAPTER_SOCKET"] = "/run/other/adapter.sock"
	pairs["WORKER_ADAPTER_LOG_LEVEL"] = "DEBUG"
	pairs["WORKER_ADAPTER_MAX_REQUEST_BYTES"] = "8192"
	pairs["WORKER_ADAPTER_MAX_TIMEOUT_MS"] = "30000"
	pairs["WORKER_QODER_JOB_ROOT"] = "/tmp/other"
	cfg, err := Load(env(pairs))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SocketPath != "/run/other/adapter.sock" || cfg.LogLevel != "debug" ||
		cfg.MaxRequestBytes != 8192 || cfg.MaxTimeoutMS != 30_000 ||
		cfg.Qoder.JobRoot != "/tmp/other" {
		t.Errorf("unexpected configuration: %+v", cfg)
	}
}
