// Package adapterconfig reads the configuration of the isolated Qoder adapter
// container from the environment.
//
// The adapter owns the pinned runtime, the Qoder access token and the per order
// work directory. None of these values ever reaches the core.
package adapterconfig

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"worker-mcp/internal/money"
	"worker-mcp/internal/provider/qoder"
	"worker-mcp/internal/qoderapi"
)

// DefaultSocketPath is the control channel location inside the adapter
// container.
const DefaultSocketPath = qoderapi.DefaultSocketPath

// Config is the fully validated adapter configuration.
type Config struct {
	SocketPath      string
	SecretFile      string
	ShutdownGrace   time.Duration
	LogLevel        string
	MaxRequestBytes int
	MaxTimeoutMS    int
	Qoder           qoder.Config
}

// FromEnv loads the configuration from the process environment.
func FromEnv() (Config, error) { return Load(os.Getenv) }

// Load reads the configuration from a getter and validates it.
func Load(get func(string) string) (Config, error) {
	var cfg Config
	var errs []string
	bad := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }

	cfg.SocketPath = text(get, "WORKER_ADAPTER_SOCKET", DefaultSocketPath)
	cfg.SecretFile = strings.TrimSpace(get("WORKER_ADAPTER_SECRET_FILE"))
	if cfg.SecretFile == "" {
		bad("WORKER_ADAPTER_SECRET_FILE is required")
	}
	cfg.ShutdownGrace = duration(get, "WORKER_ADAPTER_SHUTDOWN_GRACE_MS", 30_000, &errs)
	cfg.LogLevel = strings.ToLower(text(get, "WORKER_ADAPTER_LOG_LEVEL", "info"))
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		bad("WORKER_ADAPTER_LOG_LEVEL must be debug, info, warn or error")
	}
	if v, ok := integer(get, "WORKER_ADAPTER_MAX_REQUEST_BYTES", qoderapi.MaxRequestBytes, &errs); ok {
		if v < 4096 || v > qoderapi.MaxRequestBytes {
			bad("WORKER_ADAPTER_MAX_REQUEST_BYTES must be between 4096 and %d", qoderapi.MaxRequestBytes)
		} else {
			cfg.MaxRequestBytes = int(v)
		}
	}
	if v, ok := integer(get, "WORKER_ADAPTER_MAX_TIMEOUT_MS", 180_000, &errs); ok {
		if v < 1 {
			bad("WORKER_ADAPTER_MAX_TIMEOUT_MS must be positive")
		} else {
			cfg.MaxTimeoutMS = int(v)
		}
	}

	token := ""
	if path := strings.TrimSpace(get("WORKER_QODER_TOKEN_FILE")); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			bad("WORKER_QODER_TOKEN_FILE is not readable")
		} else {
			token = strings.TrimSpace(string(raw))
		}
	}
	q := qoder.Config{
		CLIPath:        strings.TrimSpace(get("WORKER_QODER_CLI")),
		CLISHA256:      strings.ToLower(strings.TrimSpace(get("WORKER_QODER_CLI_SHA256"))),
		SettingsPath:   strings.TrimSpace(get("WORKER_QODER_SETTINGS")),
		SettingsSHA256: strings.ToLower(strings.TrimSpace(get("WORKER_QODER_SETTINGS_SHA256"))),
		Model:          strings.TrimSpace(get("WORKER_QODER_MODEL")),
		ModelID:        strings.TrimSpace(get("WORKER_QODER_MODEL_ID")),
		Effort:         strings.ToLower(strings.TrimSpace(get("WORKER_QODER_EFFORT"))),
		Efforts:        list(get, "WORKER_QODER_EFFORTS", nil),
		JobRoot:        text(get, "WORKER_QODER_JOB_ROOT", "/tmp/worker-qoder"),
		Token:          token,
	}
	if v, ok := integer(get, "WORKER_QODER_MAX_OUTPUT_TOKENS", 4096, &errs); ok {
		if v < 1 {
			bad("WORKER_QODER_MAX_OUTPUT_TOKENS must be positive")
		} else {
			q.MaxOutputTokens = int(v)
		}
	}
	if v, ok := credits(get, "WORKER_QODER_CREDIT_BOUND", "", &errs); ok {
		q.CreditBoundNano = v
	}
	q.ResultTimeout = duration(get, "WORKER_QODER_RESULT_TIMEOUT_MS", 60_000, &errs)
	q.CleanupTimeout = duration(get, "WORKER_QODER_CLEANUP_TIMEOUT_MS", 30_000, &errs)
	q.KillGrace = duration(get, "WORKER_QODER_KILL_GRACE_MS", 3_000, &errs)
	if v, ok := integer(get, "WORKER_QODER_MAX_STDOUT_BYTES", 1<<20, &errs); ok {
		q.MaxStdoutBytes = v
	}
	if v, ok := integer(get, "WORKER_QODER_MAX_RESULT_BYTES", 256<<10, &errs); ok {
		if v < 256 || v > qoderapi.MaxResponseBytes {
			bad("WORKER_QODER_MAX_RESULT_BYTES must be between 256 and %d", qoderapi.MaxResponseBytes)
		} else {
			q.MaxResultBytes = int(v)
		}
	}

	if q.CLIPath == "" || q.SettingsPath == "" {
		bad("WORKER_QODER_CLI and WORKER_QODER_SETTINGS are required")
	}
	if len(q.CLISHA256) != 64 || len(q.SettingsSHA256) != 64 {
		bad("WORKER_QODER_CLI_SHA256 and WORKER_QODER_SETTINGS_SHA256 must be 64 hex characters")
	}
	if q.Model == "" || q.ModelID == "" {
		bad("WORKER_QODER_MODEL and WORKER_QODER_MODEL_ID are required")
	}
	if q.Effort == "" || !containsString(q.Efforts, q.Effort) {
		bad("WORKER_QODER_EFFORT must be listed in WORKER_QODER_EFFORTS")
	}
	if q.Token == "" {
		bad("WORKER_QODER_TOKEN_FILE is required")
	}
	if q.CreditBoundNano <= 0 {
		bad("WORKER_QODER_CREDIT_BOUND must be positive")
	}
	cfg.Qoder = q

	if len(errs) > 0 {
		return Config{}, errors.New("adapterconfig: " + strings.Join(errs, "; "))
	}
	return cfg, nil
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

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
