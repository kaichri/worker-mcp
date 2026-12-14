// Package qoder runs the pinned Qoder CLI as one controlled process per order.
//
// The adapter uses only documented CLI flags of the qualified runtime, builds
// the child environment from a fixed allowlist, starts the process in an empty
// per-job directory and always waits for the regular process end. It never
// retries, never switches models and never claims that the runtime's tool,
// agent, skill or hook surface is suppressed.
package qoder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"worker-mcp/internal/money"
	"worker-mcp/internal/provider"
)

// Name is the provider name used in profiles and in the ledger.
const Name = "qoder"

const (
	// maxPromptBytes bounds the prompt text of one order.
	maxPromptBytes = 64 << 10
	// stderrKeepBytes bounds the retained diagnostics that are only used to
	// classify a failure. They are never returned and never logged.
	stderrKeepBytes = 8 << 10
	jsonSuffix      = " Return one valid JSON value and nothing else."
)

// Config is the explicitly configured and pinned Qoder route.
type Config struct {
	CLIPath         string
	CLISHA256       string
	SettingsPath    string
	SettingsSHA256  string
	Model           string
	ModelID         string
	Effort          string
	Efforts         []string
	MaxOutputTokens int
	CreditBoundNano int64
	ResultTimeout   time.Duration
	CleanupTimeout  time.Duration
	KillGrace       time.Duration
	MaxStdoutBytes  int64
	MaxResultBytes  int
	JobRoot         string
	Token           string
	Observer        func(Observation)
	// RemoveJob removes a per-order directory. It is nil in every productive
	// configuration and exists so that a test can simulate a directory that
	// cannot be removed.
	RemoveJob func(root string) error
}

// Observation is the sanitized record of one run. It contains counts and
// durations only, never prompt, answer or runtime text.
type Observation struct {
	Messages              int
	InitSeen              bool
	ReportedModel         string
	ModelUsageKeys        int
	Rounds                int
	ToolsProvided         int
	AgentsProvided        int
	SkillsProvided        int
	SlashCommandsProvided int
	MCPServersReported    int
	PluginsReported       int
	ArtifactsReported     int
	ToolUseBlocks         int
	PermissionDenials     int
	HookMessages          int
	SystemMessages        int
	ThinkingBlocks        int
	ControlAcknowledged   bool
	KeepAliveMessages     int
	ResultMS              int64
	ProcessMS             int64
	PostResultTerminated  bool
	CleanupFailed         bool
	ExitCode              int
	StdoutBytes           int64
	StderrBytes           int64
}

// Adapter is the Qoder provider. It owns at most one process per order and
// terminates every live process on Close.
type Adapter struct {
	cfg    Config
	mu     sync.Mutex
	live   map[*exec.Cmd]struct{}
	closed bool
}

// New validates the configuration and verifies the pinned runtime once, so that
// every later order runs against the artifact that was qualified.
func New(cfg Config) (*Adapter, error) {
	if cfg.CLIPath == "" || cfg.SettingsPath == "" {
		return nil, errors.New("qoder: cli path and settings path are required")
	}
	if !isDigest(cfg.CLISHA256) || !isDigest(cfg.SettingsSHA256) {
		return nil, errors.New("qoder: cli and settings digests must be 64 hex characters")
	}
	if cfg.Model == "" {
		return nil, errors.New("qoder: model is required")
	}
	if cfg.Effort == "" || !contains(cfg.Efforts, cfg.Effort) {
		return nil, errors.New("qoder: effort must be one of the configured supported levels")
	}
	if cfg.MaxOutputTokens < 1 {
		return nil, errors.New("qoder: max output tokens must be positive")
	}
	if cfg.CreditBoundNano < 1 {
		return nil, errors.New("qoder: a positive credit bound is required")
	}
	if cfg.ResultTimeout <= 0 || cfg.CleanupTimeout <= 0 || cfg.KillGrace <= 0 {
		return nil, errors.New("qoder: result, cleanup and kill grace timeouts must be positive")
	}
	if cfg.MaxStdoutBytes < 4096 || cfg.MaxResultBytes < 256 {
		return nil, errors.New("qoder: output limits are too small")
	}
	if cfg.JobRoot == "" {
		return nil, errors.New("qoder: job root is required")
	}
	if cfg.Token == "" {
		return nil, errors.New("qoder: an access token is required")
	}
	if err := verifyDigest(cfg.CLIPath, cfg.CLISHA256); err != nil {
		return nil, err
	}
	if err := verifyDigest(cfg.SettingsPath, cfg.SettingsSHA256); err != nil {
		return nil, err
	}
	return &Adapter{cfg: cfg, live: map[*exec.Cmd]struct{}{}}, nil
}

func (a *Adapter) Name() string { return Name }
func (a *Adapter) Cloud() bool  { return true }

// Close terminates every live process. It is called at server shutdown.
func (a *Adapter) Close() {
	a.mu.Lock()
	a.closed = true
	live := make([]*exec.Cmd, 0, len(a.live))
	for cmd := range a.live {
		live = append(live, cmd)
	}
	a.mu.Unlock()
	for _, cmd := range live {
		_ = signalTree(cmd, syscall.SIGKILL)
	}
}

// Estimate reserves the configured credit bound. The runtime enforces no cost
// cap, so the bound is a local stop and not a guaranteed ceiling.
func (a *Adapter) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{
		Basis: "credit reservation; the runtime enforces no cost cap",
		Credits: &provider.CreditEstimate{
			Bound:    a.cfg.CreditBoundNano,
			Enforced: false,
			Basis:    "operator-configured reservation per order, not a provider guarantee",
		},
	}, nil
}

// Quota reports that no headless quota interface exists. The caller must not
// treat the missing information as an unlimited quota.
func (a *Adapter) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, &provider.Error{
		Code:   provider.CodeQuotaUnverified,
		Scope:  "credits",
		Detail: "no headless quota interface",
	}
}

// Infer runs one order in one process and waits for the regular process end.
// The prompt travels over the standard input of the runtime in the documented
// stream-json input format, so that it is not visible in the process argument
// list.
func (a *Adapter) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := a.checkRequest(req); err != nil {
		return provider.Result{}, err
	}
	prompt := buildPrompt(req)
	if len(prompt) > maxPromptBytes {
		return provider.Result{}, &provider.Error{
			Code: provider.CodeInvalidResponse, Scope: "request", Detail: "prompt too large"}
	}
	payload, controlID, err := buildInput(prompt)
	if err != nil {
		code := provider.CodeInternal
		if errors.Is(err, errInputTooLarge) {
			code = provider.CodeInvalidResponse
		}
		return provider.Result{}, &provider.Error{Code: code, Scope: "request",
			Detail: "input frames not usable"}
	}
	job, err := a.newJob()
	if err != nil {
		return provider.Result{}, &provider.Error{
			Code: provider.CodeInternal, Scope: "job", Detail: "job directory not usable"}
	}
	defer func() { _ = a.removeJob(job) }()

	effort := req.ReasoningEffort
	if effort == "" {
		effort = a.cfg.Effort
	}
	out, runErr := a.run(ctx, job, payload, controlID, effort, req.MaxOutputTokens)
	cleanupErr := a.removeJob(job)
	if cleanupErr != nil {
		out.cleanupFailed = true
		out.obs.CleanupFailed = true
	}
	a.observe(out)

	if runErr != nil {
		return provider.Result{}, withCleanupNote(runErr, cleanupErr != nil)
	}
	if cleanupErr != nil {
		// Prompt bearing runtime files would survive the order, so the order
		// fails even when the answer itself was usable.
		return provider.Result{}, &provider.Error{
			Code: provider.CodeInternal, Scope: "cleanup", Sent: true,
			Detail: "job directory not removable", Usage: out.usage(),
		}
	}
	return out.result(), nil
}

// withCleanupNote keeps the classification of a failed order and adds the
// cleanup failure, so that a timeout or an abort is not reported as an
// internal cleanup error.
func withCleanupNote(err *provider.Error, cleanupFailed bool) *provider.Error {
	if err == nil || !cleanupFailed {
		return err
	}
	noted := *err
	noted.Detail = strings.TrimSpace(noted.Detail) + "; job directory not removable"
	return &noted
}

func (a *Adapter) removeJob(j *job) error {
	if a.cfg.RemoveJob != nil {
		return a.cfg.RemoveJob(j.root)
	}
	return j.remove()
}

type job struct {
	root   string
	home   string
	config string
	work   string
	diag   string
}

func (a *Adapter) newJob() (*job, error) {
	if err := os.MkdirAll(a.cfg.JobRoot, 0o700); err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp(a.cfg.JobRoot, "job-")
	if err != nil {
		return nil, err
	}
	j := &job{
		root:   root,
		home:   filepath.Join(root, "home"),
		config: filepath.Join(root, "config"),
		work:   filepath.Join(root, "work"),
		diag:   filepath.Join(root, "diag"),
	}
	for _, dir := range []string{
		filepath.Join(j.home, "config"), filepath.Join(j.home, "cache"), filepath.Join(j.home, "state"),
		j.config, j.work, j.diag,
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			_ = j.remove()
			return nil, err
		}
	}
	return j, nil
}

// remove deletes every prompt bearing runtime file of the job.
func (j *job) remove() error { return os.RemoveAll(j.root) }

// argv builds the documented flag set of the qualified path. The order text is
// not part of it: it travels over the standard input of the runtime.
func (a *Adapter) argv(j *job, effort string, maxOutputTokens int) []string {
	return []string{
		"--print",
		"--output-format", "stream-json",
		"--input-format", "stream-json",
		"--model", a.cfg.Model,
		"--reasoning-effort", effort,
		"--max-turns", "1",
		"--max-output-tokens", strconv.Itoa(maxOutputTokens),
		"--max-model-request-retries", "0",
		"--permission-mode", "dont_ask",
		"--tools", "",
		"--disallowed-tools", "*",
		"--strict-mcp-config",
		"--mcp-config", `{"mcpServers":{}}`,
		"--setting-sources", "",
		"--settings", a.cfg.SettingsPath,
		"--no-session-persistence",
		"--cwd", j.work,
		"--config-dir", j.config,
	}
}

// env is the complete child environment. It is an allowlist and never inherits
// from the server process.
func (a *Adapter) env(j *job) []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"HOME=" + j.home,
		"XDG_CONFIG_HOME=" + filepath.Join(j.home, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(j.home, "cache"),
		"XDG_STATE_HOME=" + filepath.Join(j.home, "state"),
		"LANG=C.UTF-8",
		"QODER_CONFIG_DIR=" + j.config,
		"QODER_WORKING_DIR=" + j.work,
		"QODER_MODEL=" + a.cfg.Model,
		"QODER_SUBAGENT_MODEL=" + a.cfg.Model,
		"QODER_PERMISSION_MODE=dont_ask",
		"QODER_PROGRAM_STATUS=0",
		"QODER_FEATURE_WORKFLOWS_DISABLE=1",
		"QODER_PERSONAL_ACCESS_TOKEN=" + a.cfg.Token,
	}
}

func (a *Adapter) checkRequest(req provider.Request) *provider.Error {
	if strings.TrimSpace(req.Task) == "" {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "request", Detail: "empty task"}
	}
	if req.MaxOutputTokens < 1 || req.MaxOutputTokens > a.cfg.MaxOutputTokens {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "request",
			Detail: "output limit out of range"}
	}
	if req.ReasoningEffort != "" && !contains(a.cfg.Efforts, req.ReasoningEffort) {
		return &provider.Error{Code: provider.CodeDenied, Scope: "reasoning",
			Detail: "requested reasoning level is not configured"}
	}
	a.mu.Lock()
	closed := a.closed
	a.mu.Unlock()
	if closed {
		return &provider.Error{Code: provider.CodeUnavailable, Scope: "process", Detail: "adapter closed"}
	}
	return nil
}

func buildPrompt(req provider.Request) string {
	var b strings.Builder
	b.WriteString(req.Task)
	if req.Context != "" {
		b.WriteString("\n\nContext:\n")
		b.WriteString(req.Context)
	}
	if req.Format == provider.FormatJSON {
		b.WriteString(jsonSuffix)
	}
	return b.String()
}

func (a *Adapter) observe(o *runOutcome) {
	if a.cfg.Observer == nil {
		return
	}
	a.cfg.Observer(o.observation())
}

func isDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func verifyDigest(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("qoder: %s is not readable", filepath.Base(path))
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("qoder: %s is not readable", filepath.Base(path))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("qoder: pinned digest mismatch for %s", filepath.Base(path))
	}
	return nil
}

// creditAmount converts a reported decimal into nano-credits. It returns nil
// when the value is missing or not a plain non-negative decimal.
func creditAmount(raw string) (*int64, string) {
	nano, err := money.ParseCredits(raw)
	if err != nil {
		return nil, ""
	}
	return &nano, raw
}
