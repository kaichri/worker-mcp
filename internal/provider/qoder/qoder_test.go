package qoder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

const testToken = "test-token-3f9a1c"

func newTestAdapter(t *testing.T, mutate func(*Config)) *Adapter {
	t.Helper()
	cfg := validConfig(t)
	if mutate != nil {
		mutate(&cfg)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("new adapter: %v", err)
	}
	t.Cleanup(a.Close)
	return a
}

func validConfig(t *testing.T) Config {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"permissionMode":"dontAsk"}`), 0o600); err != nil {
		t.Fatalf("settings: %v", err)
	}
	return Config{
		CLIPath:         exe,
		CLISHA256:       digest(t, exe),
		SettingsPath:    settings,
		SettingsSHA256:  digest(t, settings),
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		Effort:          "medium",
		Efforts:         []string{"low", "medium", "high"},
		MaxOutputTokens: 4096,
		CreditBoundNano: 500_000_000,
		ResultTimeout:   20 * time.Second,
		CleanupTimeout:  20 * time.Second,
		KillGrace:       500 * time.Millisecond,
		MaxStdoutBytes:  1 << 20,
		MaxResultBytes:  64 << 10,
		JobRoot:         filepath.Join(dir, "jobs"),
		Token:           testToken,
	}
}

func digest(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatalf("hash %s: %v", path, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func request(scenario, param string) provider.Request {
	task := "scenario:" + scenario
	if param != "" {
		task += "|" + param
	}
	return provider.Request{Task: task, ModelID: "qoder-model-id", MaxOutputTokens: 256}
}

func assertNoJobs(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatalf("read job root: %v", err)
	}
	if len(entries) > 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("job directories survived the order: %v", names)
	}
}

func assertProcessGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d survived the order", pid)
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s was never written", path)
}

func readPid(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("parse pid: %v", err)
	}
	return pid
}

func providerError(t *testing.T, err error) *provider.Error {
	t.Helper()
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("want a provider error, got %v", err)
	}
	return perr
}

func nano(v int64) *int64 { return &v }

type obsRecorder struct {
	mu   sync.Mutex
	last Observation
	seen bool
}

func (r *obsRecorder) record(o Observation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last, r.seen = o, true
}

func (r *obsRecorder) get() Observation {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

func TestSuccessResultAndObservation(t *testing.T) {
	rec := &obsRecorder{}
	a := newTestAdapter(t, func(c *Config) { c.Observer = rec.record })

	res, err := a.Infer(context.Background(), request("success", ""))
	if err != nil {
		t.Fatalf("infer: %v", err)
	}
	if res.Content != "the answer" {
		t.Fatalf("content = %q", res.Content)
	}
	if res.ActualModel != a.cfg.Model {
		t.Fatalf("actual model = %q, want %q", res.ActualModel, a.cfg.Model)
	}
	if res.FinishReason != "stop" {
		t.Fatalf("finish reason = %q", res.FinishReason)
	}
	if res.Usage.CostNanoUSD != nil || res.Usage.CostSource != "unknown" {
		t.Fatalf("the qoder route must never report USD: %+v", res.Usage)
	}
	cu := res.Usage.Credits
	if cu == nil || cu.Amount == nil || *cu.Amount != 250_000_000 || cu.Source != "reported" || cu.Rounds != 1 {
		t.Fatalf("credits = %+v", cu)
	}
	for _, want := range []string{
		"credit bound: local reservation, not enforced by the provider",
		"quota: not retrievable",
		"runtime surface: tools, agents, skills and slash commands are provided; suppression is not proven",
	} {
		if !slices.Contains(res.Uncertainties, want) {
			t.Fatalf("missing uncertainty %q in %v", want, res.Uncertainties)
		}
	}

	obs := rec.get()
	if !obs.InitSeen || obs.ReportedModel != a.cfg.Model || obs.ModelUsageKeys != 1 || obs.Rounds != 1 {
		t.Fatalf("observation = %+v", obs)
	}
	if obs.ToolsProvided != 4 || obs.AgentsProvided != 5 || obs.SkillsProvided != 2 || obs.SlashCommandsProvided != 2 {
		t.Fatalf("provided capabilities = %+v", obs)
	}
	if obs.ToolUseBlocks != 0 || obs.MCPServersReported != 0 || obs.PluginsReported != 0 ||
		obs.PermissionDenials != 0 || obs.ExitCode != 0 {
		t.Fatalf("unexpected action in observation = %+v", obs)
	}
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestEmptyQoderResultRetainsCompletionMetadata(t *testing.T) {
	a := newTestAdapter(t, nil)
	res, err := a.Infer(context.Background(), request("empty_result", ""))
	if err != nil || res.FinishReason != "stop" || res.Content != "" {
		t.Fatalf("empty answer must reach the common result classifier: %+v, %v", res, err)
	}
}

func TestInferRejectsUnqualifiedRuns(t *testing.T) {
	cases := []struct {
		name     string
		scenario string
		code     string
		scope    string
		sent     bool
		mutate   func(*Config)
	}{
		{"invalid json message", "invalid_json", provider.CodeInvalidResponse, "stream", true, nil},
		{"incomplete stream", "incomplete_stream", provider.CodeInvalidResponse, "stream", true, nil},
		{"output limit exceeded", "overflow", provider.CodeInvalidResponse, "stream", true,
			func(c *Config) { c.MaxStdoutBytes = 4096 }},
		{"missing init model", "no_init_model", provider.CodeInvalidResponse, "model", true, nil},
		{"missing billed model", "no_model_usage", provider.CodeModelMismatch, "model_usage", true, nil},
		{"substituted init model", "substituted_init", provider.CodeModelMismatch, "model", true, nil},
		{"substituted billed model", "substituted_usage", provider.CodeModelMismatch, "model_usage", true, nil},
		{"substituted assistant model", "substituted_assistant", provider.CodeModelMismatch, "assistant_model", true, nil},
		{"two billed models", "two_models", provider.CodeModelMismatch, "model_usage", true, nil},
		{"multiple model rounds", "rounds", provider.CodeUnexpectedAction, "rounds", true, nil},
		{"tool call", "tool_use", provider.CodeUnexpectedAction, "tools", true, nil},
		{"hook message", "hook_message", provider.CodeUnexpectedAction, "hooks", true, nil},
		{"mcp server", "mcp_reported", provider.CodeUnexpectedAction, "mcp", true, nil},
		{"plugin", "plugins_reported", provider.CodeUnexpectedAction, "plugins", true, nil},
		{"artifact", "artifacts", provider.CodeUnexpectedAction, "artifacts", true, nil},
		{"permission denial", "permission_denials", provider.CodeUnexpectedAction, "permissions", true, nil},
		{"permission mode", "permission_mode", provider.CodeUnexpectedAction, "permission_mode", true, nil},
		{"unknown message", "unknown_message", provider.CodeUnexpectedAction, "message", true, nil},
		{"unknown system message", "unknown_system", provider.CodeUnexpectedAction, "system", true, nil},
		{"second init", "second_init", provider.CodeUnexpectedAction, "init", true, nil},
		{"second result", "second_result", provider.CodeUnexpectedAction, "result", true, nil},
		{"unknown content block", "content_block", provider.CodeUnexpectedAction, "content", true, nil},
		{"assistant without body", "assistant_without_body", provider.CodeUnexpectedAction, "assistant", true, nil},
		{"token in output", "secret", provider.CodeUnexpectedAction, "secret", true, nil},
		{"oversized result", "oversized_result", provider.CodeInvalidResponse, "result", true,
			func(c *Config) { c.MaxResultBytes = 256 }},
		{"error result", "result_error", provider.CodeInvalidResponse, "result", true, nil},
		{"unexpected result subtype", "result_subtype", provider.CodeInvalidResponse, "result", true, nil},
		{"failure status after result", "abort_nonzero", provider.CodeInvalidResponse, "exit", true, nil},
		{"authentication", "auth", provider.CodeAuthFailed, "auth", false, nil},
		{"rate limit", "rate_limit", provider.CodeRateLimited, "provider", true, nil},
		{"credit exhaustion", "quota", provider.CodeBudgetBlocked, "credits", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAdapter(t, tc.mutate)
			_, err := a.Infer(context.Background(), request(tc.scenario, ""))
			perr := providerError(t, err)
			if perr.Code != tc.code || perr.Scope != tc.scope {
				t.Fatalf("got %s/%s, want %s/%s", perr.Code, perr.Scope, tc.code, tc.scope)
			}
			if perr.Sent != tc.sent {
				t.Fatalf("sent = %v, want %v", perr.Sent, tc.sent)
			}
			assertNoJobs(t, a.cfg.JobRoot)
		})
	}
}

func TestInferCredits(t *testing.T) {
	cases := []struct {
		name       string
		scenario   string
		amount     *int64
		source     string
		incomplete bool
		reported   string
	}{
		{"reported", "success", nano(250_000_000), "reported", false, "0.25"},
		{"unknown", "credits_unknown", nil, "unknown", false, ""},
		{"contradictory", "credits_contradictory", nil, "contradictory", false, ""},
		{"model usage only", "credits_model_usage", nano(250_000_000), "reported_model_usage", false, ""},
		{"request level differs", "credits_request_differs", nano(250_000_000), "reported,request_level_differs", false, "0.25"},
		{"incomplete history", "credits_incomplete", nil, "incomplete", true, ""},
		{"unreadable history flag", "credits_incomplete_unreadable", nil, "incomplete", true, ""},
		{"number form", "credits_number", nano(250_000_000), "reported", false, "0.25"},
		{"unreadable amount", "credits_unreadable", nil, "unknown", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestAdapter(t, nil)
			res, err := a.Infer(context.Background(), request(tc.scenario, ""))
			if err != nil {
				t.Fatalf("infer: %v", err)
			}
			cu := res.Usage.Credits
			if cu == nil {
				t.Fatal("credit usage is missing")
			}
			switch {
			case tc.amount == nil && cu.Amount != nil:
				t.Fatalf("amount = %d, want unknown", *cu.Amount)
			case tc.amount != nil && (cu.Amount == nil || *cu.Amount != *tc.amount):
				t.Fatalf("amount = %v, want %d", cu.Amount, *tc.amount)
			}
			if cu.Source != tc.source || cu.Incomplete != tc.incomplete || cu.Reported != tc.reported {
				t.Fatalf("credits = %+v", cu)
			}
			if res.Usage.CostNanoUSD != nil || res.Usage.CostSource != "unknown" {
				t.Fatalf("USD must stay unknown: %+v", res.Usage)
			}
			if tc.amount == nil && !slices.Contains(res.Uncertainties, "credits: "+tc.source) {
				t.Fatalf("missing credit uncertainty in %v", res.Uncertainties)
			}
		})
	}
}

func TestInferTokens(t *testing.T) {
	t.Run("zeros are not a statement about usage", func(t *testing.T) {
		a := newTestAdapter(t, nil)
		res, err := a.Infer(context.Background(), request("success", ""))
		if err != nil {
			t.Fatalf("infer: %v", err)
		}
		if res.Usage.InputTokens != nil || res.Usage.OutputTokens != nil {
			t.Fatalf("tokens = %v/%v, want unknown", res.Usage.InputTokens, res.Usage.OutputTokens)
		}
	})
	t.Run("reported tokens", func(t *testing.T) {
		a := newTestAdapter(t, nil)
		res, err := a.Infer(context.Background(), request("tokens_reported", ""))
		if err != nil {
			t.Fatalf("infer: %v", err)
		}
		if res.Usage.InputTokens == nil || *res.Usage.InputTokens != 12 ||
			res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != 7 {
			t.Fatalf("tokens = %v/%v", res.Usage.InputTokens, res.Usage.OutputTokens)
		}
	})
	t.Run("request level tokens without a session total", func(t *testing.T) {
		a := newTestAdapter(t, nil)
		res, err := a.Infer(context.Background(), request("tokens_request_only", ""))
		if err != nil {
			t.Fatalf("infer: %v", err)
		}
		if res.Usage.InputTokens != nil || res.Usage.OutputTokens != nil {
			t.Fatalf("tokens = %v/%v, want unknown", res.Usage.InputTokens, res.Usage.OutputTokens)
		}
		if !slices.Contains(res.Uncertainties, "request level tokens reported without a session total") {
			t.Fatalf("uncertainties = %v", res.Uncertainties)
		}
	})
}

func TestAllowedRuntimeMessages(t *testing.T) {
	cases := []struct {
		name     string
		scenario string
		note     string
		check    func(Observation) bool
	}{
		{"hook diagnostics", "hook_diagnostics", "hook diagnostics message observed",
			func(o Observation) bool { return o.HookMessages == 1 }},
		{"thinking block", "thinking", "thinking blocks observed",
			func(o Observation) bool { return o.ThinkingBlocks == 1 }},
		{"empty artifact update", "artifacts_empty", "",
			func(o Observation) bool { return o.ArtifactsReported == 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &obsRecorder{}
			a := newTestAdapter(t, func(c *Config) { c.Observer = rec.record })
			res, err := a.Infer(context.Background(), request(tc.scenario, ""))
			if err != nil {
				t.Fatalf("infer: %v", err)
			}
			if res.Content != "x" {
				t.Fatalf("content = %q", res.Content)
			}
			if tc.note != "" && !slices.Contains(res.Uncertainties, tc.note) {
				t.Fatalf("uncertainties = %v", res.Uncertainties)
			}
			if !tc.check(rec.get()) {
				t.Fatalf("observation = %+v", rec.get())
			}
		})
	}
}

func TestInferWaitsForTheRegularProcessEnd(t *testing.T) {
	a := newTestAdapter(t, nil)
	marker := filepath.Join(t.TempDir(), "marker")

	start := time.Now()
	res, err := a.Infer(context.Background(), request("post_result_marker", marker))
	if err != nil {
		t.Fatalf("infer: %v", err)
	}
	if res.Content != "the answer" {
		t.Fatalf("content = %q", res.Content)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the order returned before the process ended: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("returned after %s, before the post result phase", elapsed)
	}
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestInferTerminatesAfterTheCleanupLimit(t *testing.T) {
	rec := &obsRecorder{}
	a := newTestAdapter(t, func(c *Config) {
		c.CleanupTimeout = 300 * time.Millisecond
		c.Observer = rec.record
	})

	_, err := a.Infer(context.Background(), request("post_result_hang", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeTimeout || perr.Scope != "cleanup" {
		t.Fatalf("got %s/%s", perr.Code, perr.Scope)
	}
	if perr.Usage == nil || perr.Usage.Credits == nil || perr.Usage.Credits.Amount == nil {
		t.Fatalf("the reported credits must survive the abort: %+v", perr.Usage)
	}
	if !rec.get().PostResultTerminated {
		t.Fatalf("observation = %+v", rec.get())
	}
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestInferTimesOutWithoutResult(t *testing.T) {
	a := newTestAdapter(t, func(c *Config) { c.ResultTimeout = 300 * time.Millisecond })

	_, err := a.Infer(context.Background(), request("timeout", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeTimeout || perr.Scope != "result" || !perr.Sent {
		t.Fatalf("got %s/%s sent=%v", perr.Code, perr.Scope, perr.Sent)
	}
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestInferCancellation(t *testing.T) {
	a := newTestAdapter(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()

	_, err := a.Infer(ctx, request("timeout", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeCancelled || perr.Scope != "request" || !perr.Sent {
		t.Fatalf("got %s/%s sent=%v", perr.Code, perr.Scope, perr.Sent)
	}
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestInferTerminatesAnUnresponsiveProcess(t *testing.T) {
	if !groupKillTestable {
		t.Skip("process group semantics are only testable on the unix target")
	}
	a := newTestAdapter(t, func(c *Config) {
		c.ResultTimeout = 300 * time.Millisecond
		c.KillGrace = 300 * time.Millisecond
	})
	pidFile := filepath.Join(t.TempDir(), "pid")

	_, err := a.Infer(context.Background(), request("ignore_term", pidFile))
	perr := providerError(t, err)
	if perr.Code != provider.CodeTimeout {
		t.Fatalf("got %s/%s", perr.Code, perr.Scope)
	}
	assertProcessGone(t, readPid(t, pidFile))
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestInferEndsLeftoverDescendants(t *testing.T) {
	if !groupKillTestable {
		t.Skip("process group semantics are only testable on the unix target")
	}
	a := newTestAdapter(t, func(c *Config) { c.KillGrace = 300 * time.Millisecond })
	pidFile := filepath.Join(t.TempDir(), "pid")

	if _, err := a.Infer(context.Background(), request("child_leftover", pidFile)); err != nil {
		t.Fatalf("infer: %v", err)
	}
	assertProcessGone(t, readPid(t, pidFile))
	assertNoJobs(t, a.cfg.JobRoot)
}

func TestCloseTerminatesLiveProcesses(t *testing.T) {
	if !groupKillTestable {
		t.Skip("process group semantics are only testable on the unix target")
	}
	a := newTestAdapter(t, nil)
	pidFile := filepath.Join(t.TempDir(), "pid")
	done := make(chan error, 1)
	go func() {
		_, err := a.Infer(context.Background(), request("slow", pidFile))
		done <- err
	}()
	waitForFile(t, pidFile)
	pid := readPid(t, pidFile)

	a.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the order must not succeed after the adapter was closed")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the order did not end after the adapter was closed")
	}
	assertProcessGone(t, pid)
}

// Regression: a shutdown that races with the process start must neither leave a
// process behind nor let the order succeed.
func TestCloseDuringProcessStartLeavesNoProcess(t *testing.T) {
	if !groupKillTestable {
		t.Skip("process group semantics are only testable on the unix target")
	}
	for i := 0; i < 20; i++ {
		a := newTestAdapter(t, nil)
		pidFile := filepath.Join(t.TempDir(), "pid")
		done := make(chan error, 1)
		go func() {
			_, err := a.Infer(context.Background(), request("slow", pidFile))
			done <- err
		}()
		time.Sleep(time.Duration(i) * 200 * time.Microsecond)
		a.Close()
		select {
		case err := <-done:
			if err == nil {
				t.Fatalf("iteration %d: the order succeeded after the adapter was closed", i)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("iteration %d: the order did not end after the adapter was closed", i)
		}
		if _, err := os.Stat(pidFile); err == nil {
			assertProcessGone(t, readPid(t, pidFile))
		}
		assertNoJobs(t, a.cfg.JobRoot)
	}
}

func TestInferAfterClose(t *testing.T) {
	a := newTestAdapter(t, nil)
	a.Close()

	_, err := a.Infer(context.Background(), request("success", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeUnavailable || perr.Scope != "process" || perr.Sent {
		t.Fatalf("got %s/%s sent=%v", perr.Code, perr.Scope, perr.Sent)
	}
}

func TestInferRejectsUnqualifiedRequests(t *testing.T) {
	a := newTestAdapter(t, nil)
	cases := []struct {
		name  string
		req   provider.Request
		code  string
		scope string
	}{
		{"empty task", provider.Request{Task: "  ", MaxOutputTokens: 256},
			provider.CodeInvalidResponse, "request"},
		{"output limit above the configured cap",
			provider.Request{Task: "scenario:success", MaxOutputTokens: 100_000},
			provider.CodeInvalidResponse, "request"},
		{"reasoning level that is not configured",
			provider.Request{Task: "scenario:success", MaxOutputTokens: 256, ReasoningEffort: "high"},
			provider.CodeDenied, "reasoning"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := a.Infer(context.Background(), tc.req)
			perr := providerError(t, err)
			if perr.Code != tc.code || perr.Scope != tc.scope || perr.Sent {
				t.Fatalf("got %s/%s sent=%v", perr.Code, perr.Scope, perr.Sent)
			}
		})
	}
}

func TestNewRejectsUnpinnedConfigurations(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"missing cli path", func(c *Config) { c.CLIPath = "" }},
		{"missing settings path", func(c *Config) { c.SettingsPath = "" }},
		{"short cli digest", func(c *Config) { c.CLISHA256 = "abc" }},
		{"short settings digest", func(c *Config) { c.SettingsSHA256 = "abc" }},
		{"cli digest mismatch", func(c *Config) { c.CLISHA256 = strings.Repeat("0", 64) }},
		{"settings digest mismatch", func(c *Config) { c.SettingsSHA256 = strings.Repeat("0", 64) }},
		{"missing model", func(c *Config) { c.Model = "" }},
		{"effort outside the supported levels", func(c *Config) { c.Effort = "extreme" }},
		{"missing effort", func(c *Config) { c.Effort = "" }},
		{"output limit", func(c *Config) { c.MaxOutputTokens = 0 }},
		{"credit bound", func(c *Config) { c.CreditBoundNano = 0 }},
		{"result timeout", func(c *Config) { c.ResultTimeout = 0 }},
		{"cleanup timeout", func(c *Config) { c.CleanupTimeout = 0 }},
		{"kill grace", func(c *Config) { c.KillGrace = 0 }},
		{"stdout limit", func(c *Config) { c.MaxStdoutBytes = 1024 }},
		{"result limit", func(c *Config) { c.MaxResultBytes = 128 }},
		{"job root", func(c *Config) { c.JobRoot = "" }},
		{"token", func(c *Config) { c.Token = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig(t)
			tc.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("want an error for an unpinned configuration")
			}
		})
	}
}

func TestEstimateReservesTheCreditBound(t *testing.T) {
	a := newTestAdapter(t, nil)

	est, err := a.Estimate(request("success", ""))
	if err != nil {
		t.Fatalf("estimate: %v", err)
	}
	if est.Credits == nil || est.Credits.Bound != a.cfg.CreditBoundNano {
		t.Fatalf("credit estimate = %+v", est.Credits)
	}
	if est.Credits.Enforced {
		t.Fatal("the runtime enforces no cost cap, so the bound must not claim to be enforced")
	}
	if est.Verified || est.ExpectedNanoUSD != 0 || est.BoundNanoUSD != 0 {
		t.Fatalf("credits must not appear as USD: %+v", est)
	}
	if a.Name() != Name || !a.Cloud() {
		t.Fatalf("name = %q cloud = %v", a.Name(), a.Cloud())
	}
}

func TestQuotaIsNotRetrievable(t *testing.T) {
	a := newTestAdapter(t, nil)

	state, err := a.Quota(context.Background())
	perr := providerError(t, err)
	if perr.Code != provider.CodeQuotaUnverified || perr.Scope != "credits" {
		t.Fatalf("got %s/%s", perr.Code, perr.Scope)
	}
	if state.Verified || state.RemainingNanoCredits != nil {
		t.Fatalf("an unretrievable quota must not look like a known one: %+v", state)
	}
}

func TestBuildPrompt(t *testing.T) {
	if got := buildPrompt(provider.Request{Task: "T"}); got != "T" {
		t.Fatalf("prompt = %q", got)
	}
	want := "T\n\nContext:\nC" + jsonSuffix
	if got := buildPrompt(provider.Request{Task: "T", Context: "C", Format: provider.FormatJSON}); got != want {
		t.Fatalf("prompt = %q, want %q", got, want)
	}
}

func TestArgvAndChildEnvironment(t *testing.T) {
	a := newTestAdapter(t, nil)
	record := filepath.Join(t.TempDir(), "record.json")

	if _, err := a.Infer(context.Background(), request("record", record)); err != nil {
		t.Fatalf("infer: %v", err)
	}
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	var rec struct {
		Argv       []string `json:"argv"`
		Env        []string `json:"env"`
		Cwd        string   `json:"cwd"`
		CwdEntries []string `json:"cwd_entries"`
		Home       string   `json:"home"`
		HomeExists bool     `json:"home_exists"`
		ConfigDir  string   `json:"config_dir"`
		WorkDir    string   `json:"work_dir"`
		Stdin      string   `json:"stdin"`
		ControlID  string   `json:"control_id"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("decode record: %v", err)
	}

	wantArgv := []string{
		"--print", "--output-format", "stream-json",
		"--input-format", "stream-json",
		"--model", a.cfg.Model,
		"--reasoning-effort", a.cfg.Effort,
		"--max-turns", "1",
		"--max-output-tokens", "256",
		"--max-model-request-retries", "0",
		"--permission-mode", "dont_ask",
		"--tools", "",
		"--disallowed-tools", "*",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
		"--setting-sources", "",
		"--settings", a.cfg.SettingsPath,
		"--no-session-persistence",
		"--cwd", rec.Cwd,
		"--config-dir", rec.ConfigDir,
	}
	if !slices.Equal(rec.Argv, wantArgv) {
		t.Fatalf("argv =\n%v\nwant\n%v", rec.Argv, wantArgv)
	}
	if strings.Contains(strings.Join(rec.Argv, " "), a.cfg.Token) {
		t.Fatal("the access token must not appear in argv")
	}
	if !strings.Contains(rec.Stdin, `"type":"control_request"`) || rec.ControlID == "" {
		t.Fatalf("the session control request is missing: %q", rec.Stdin)
	}
	if got := userText(t, rec.Stdin); got != "scenario:record|"+record {
		t.Fatalf("the order on the standard input = %q", got)
	}

	wantEnv := []string{
		"HOME=" + rec.Home,
		"LANG=C.UTF-8",
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"QODER_CONFIG_DIR=" + rec.ConfigDir,
		"QODER_FEATURE_WORKFLOWS_DISABLE=1",
		"QODER_MODEL=" + a.cfg.Model,
		"QODER_PERMISSION_MODE=dont_ask",
		"QODER_PERSONAL_ACCESS_TOKEN=" + a.cfg.Token,
		"QODER_PROGRAM_STATUS=0",
		"QODER_SUBAGENT_MODEL=" + a.cfg.Model,
		"QODER_WORKING_DIR=" + rec.WorkDir,
		"XDG_CACHE_HOME=" + filepath.Join(rec.Home, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(rec.Home, "config"),
		"XDG_STATE_HOME=" + filepath.Join(rec.Home, "state"),
	}
	gotEnv := append([]string(nil), rec.Env...)
	if runtime.GOOS == "windows" {
		// The Go runtime adds SYSTEMROOT on Windows; it is not inherited data.
		filtered := gotEnv[:0]
		for _, entry := range gotEnv {
			if !strings.HasPrefix(entry, "SYSTEMROOT=") {
				filtered = append(filtered, entry)
			}
		}
		gotEnv = filtered
	}
	sort.Strings(gotEnv)
	sort.Strings(wantEnv)
	if !slices.Equal(gotEnv, wantEnv) {
		t.Fatalf("env =\n%v\nwant\n%v", gotEnv, wantEnv)
	}

	if len(rec.CwdEntries) != 0 {
		t.Fatalf("the work directory was not empty: %v", rec.CwdEntries)
	}
	if filepath.Base(rec.Cwd) != "work" || filepath.Base(rec.ConfigDir) != "config" {
		t.Fatalf("cwd = %q config = %q", rec.Cwd, rec.ConfigDir)
	}
	jobRoot := filepath.Dir(rec.Cwd)
	if !under(jobRoot, a.cfg.JobRoot) {
		t.Fatalf("job root %q is outside %q", jobRoot, a.cfg.JobRoot)
	}
	if !rec.HomeExists || !under(rec.Home, jobRoot) {
		t.Fatalf("home %q is not inside the job directory %q", rec.Home, jobRoot)
	}
	if rec.WorkDir != rec.Cwd {
		t.Fatalf("working dir %q does not match the cwd %q", rec.WorkDir, rec.Cwd)
	}
}

func under(path, root string) bool {
	if runtime.GOOS == "windows" {
		path, root = strings.ToLower(path), strings.ToLower(root)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// userText returns the text of the user message in a recorded stdin payload.
func userText(t *testing.T, stdin string) string {
	t.Helper()
	var text string
	for _, line := range strings.Split(stdin, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var frame struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatalf("stdin frame: %v", err)
		}
		if frame.Type != "user" {
			continue
		}
		for _, block := range frame.Message.Content {
			if block.Type == "text" {
				text = block.Text
			}
		}
	}
	return text
}

// Regression: the order text must not be visible in the process argument list
// or in the child environment of the runtime.
func TestPromptIsNotVisibleInTheProcess(t *testing.T) {
	a := newTestAdapter(t, nil)
	record := filepath.Join(t.TempDir(), "record.json")
	marker := "PROMPT-MARKER-8f2c1d"
	req := provider.Request{Task: "scenario:record|" + record + "\n" + marker,
		ModelID: "qoder-model-id", MaxOutputTokens: 256}

	if _, err := a.Infer(context.Background(), req); err != nil {
		t.Fatalf("infer: %v", err)
	}
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	var rec struct {
		Argv  []string `json:"argv"`
		Env   []string `json:"env"`
		Stdin string   `json:"stdin"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("decode record: %v", err)
	}
	for _, arg := range rec.Argv {
		if strings.Contains(arg, marker) || strings.Contains(arg, "scenario:") {
			t.Fatalf("the order text appeared in argv: %q", arg)
		}
	}
	for _, entry := range rec.Env {
		if strings.Contains(entry, marker) {
			t.Fatalf("the order text appeared in the environment: %q", entry)
		}
	}
	if !strings.Contains(rec.Stdin, marker) {
		t.Fatalf("the order text did not arrive on the standard input: %q", rec.Stdin)
	}
}

// The input frames of one order are the documented stream-json format: one
// control request that opens the session and one user message.
func TestBuildInputFrames(t *testing.T) {
	payload, controlID, err := buildInput("the order")
	if err != nil {
		t.Fatalf("build input: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(payload), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("frames = %d, want 2: %q", len(lines), string(payload))
	}
	var control struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Type string `json:"type"`
		} `json:"request"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &control); err != nil {
		t.Fatalf("control frame: %v", err)
	}
	if control.Type != "control_request" || control.Request.Type != "initialize" ||
		control.RequestID != controlID || controlID == "" {
		t.Fatalf("control frame = %+v, want the initialize request %q", control, controlID)
	}
	var user struct {
		Type    string `json:"type"`
		UUID    string `json:"uuid"`
		Message struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &user); err != nil {
		t.Fatalf("user frame: %v", err)
	}
	if user.Type != "user" || user.UUID == "" || user.Message.Role != "user" ||
		len(user.Message.Content) != 1 || user.Message.Content[0].Text != "the order" {
		t.Fatalf("user frame = %+v", user)
	}
}

func TestBuildInputRejectsOversizedFrames(t *testing.T) {
	if _, _, err := buildInput(strings.Repeat("a", maxInputBytes)); !errors.Is(err, errInputTooLarge) {
		t.Fatalf("err = %v, want the frame limit", err)
	}
}

// An answer is only accepted for an order that was completely handed over.
func TestInputDeliveryGuard(t *testing.T) {
	unconfirmed := newInputDelivery()
	if err := unconfirmed.confirm(20 * time.Millisecond); !errors.Is(err, errInputUnconfirmed) {
		t.Fatalf("err = %v, want an unconfirmed delivery", err)
	}
	delivered := newInputDelivery()
	delivered.finish(nil)
	if err := delivered.confirm(time.Second); err != nil {
		t.Fatalf("a complete delivery was not confirmed: %v", err)
	}
	failed := newInputDelivery()
	failed.finish(errors.New("broken pipe"))
	if err := failed.confirm(time.Second); err == nil {
		t.Fatal("a failed delivery was confirmed")
	}
}

func TestControlFrames(t *testing.T) {
	cases := []struct {
		name     string
		scenario string
		code     string
		scope    string
		ok       bool
	}{
		{"acknowledged session request", "control_ack", "", "", true},
		{"rejected session request", "control_error", provider.CodeUnexpectedAction, "control", false},
		{"answer to a foreign request", "control_foreign", provider.CodeUnexpectedAction,
			"control_response", false},
		{"second answer", "control_twice", provider.CodeUnexpectedAction, "control_response", false},
		{"request from the runtime", "control_request", provider.CodeUnexpectedAction, "control", false},
		{"cancelled request", "control_cancel", provider.CodeUnexpectedAction, "control", false},
		{"mirrored transcript", "transcript_mirror", provider.CodeUnexpectedAction, "control", false},
		{"keep alive", "keep_alive", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &obsRecorder{}
			a := newTestAdapter(t, func(c *Config) { c.Observer = rec.record })
			res, err := a.Infer(context.Background(), request(tc.scenario, ""))
			if tc.ok {
				if err != nil {
					t.Fatalf("infer: %v", err)
				}
				if res.Content != "the answer" {
					t.Fatalf("content = %q", res.Content)
				}
				obs := rec.get()
				if tc.scenario == "control_ack" && !obs.ControlAcknowledged {
					t.Fatalf("observation = %+v", obs)
				}
				if tc.scenario == "keep_alive" && obs.KeepAliveMessages != 1 {
					t.Fatalf("observation = %+v", obs)
				}
				return
			}
			perr := providerError(t, err)
			if perr.Code != tc.code || perr.Scope != tc.scope || !perr.Sent {
				t.Fatalf("got %s/%s sent=%v, want %s/%s", perr.Code, perr.Scope, perr.Sent,
					tc.code, tc.scope)
			}
			assertNoJobs(t, a.cfg.JobRoot)
		})
	}
}

// Regression: a job directory that cannot be removed must not replace the
// classification of the original failure.
func TestCleanupFailureKeepsTheOriginalClassification(t *testing.T) {
	rec := &obsRecorder{}
	a := newTestAdapter(t, func(c *Config) {
		c.ResultTimeout = 300 * time.Millisecond
		c.RemoveJob = func(string) error { return errors.New("directory is in use") }
		c.Observer = rec.record
	})

	_, err := a.Infer(context.Background(), request("timeout", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeTimeout || perr.Scope != "result" || !perr.Sent {
		t.Fatalf("got %s/%s sent=%v, want a result timeout", perr.Code, perr.Scope, perr.Sent)
	}
	if !strings.Contains(perr.Detail, "job directory not removable") {
		t.Fatalf("detail = %q, want the cleanup note", perr.Detail)
	}
	if !rec.get().CleanupFailed {
		t.Fatalf("observation = %+v", rec.get())
	}
}

func TestCleanupFailureStillFailsAUsableAnswer(t *testing.T) {
	a := newTestAdapter(t, func(c *Config) {
		c.RemoveJob = func(string) error { return errors.New("directory is in use") }
	})

	_, err := a.Infer(context.Background(), request("success", ""))
	perr := providerError(t, err)
	if perr.Code != provider.CodeInternal || perr.Scope != "cleanup" || !perr.Sent {
		t.Fatalf("got %s/%s sent=%v", perr.Code, perr.Scope, perr.Sent)
	}
}
