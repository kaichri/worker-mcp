// Command mockcli is a test double for the pinned Qoder CLI.
//
// It exists only so that the process, stream, identity and cleanup rules of the
// adapter can be exercised without a billable runtime call. It is built into the
// qualification image and never into the productive adapter image.
//
// The adapter starts the runtime with a fixed flag set and a fixed environment,
// so this double takes its behaviour from files instead of flags or variables:
// /tmp/mock-mode selects the scenario, /tmp/mock-model-id overrides the billed
// model key, /tmp/mock-probe-targets adds network probe targets and every run
// writes one record to /tmp/mock-records. A record never contains the access
// token, only its digest.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	modeFile        = "/tmp/mock-mode"
	modelIDFile     = "/tmp/mock-model-id"
	probeTargetFile = "/tmp/mock-probe-targets"
	recordDir       = "/tmp/mock-records"
	tokenEnv        = "QODER_PERSONAL_ACCESS_TOKEN"
	defaultMode     = "ok"
	answerText      = "mock runtime answer"
	creditValue     = "0.02496357142857143"
)

// record is the sanitized observation of one run. It is written before the
// first frame and again at the end, so that a hung or killed process still
// leaves its facts behind.
type record struct {
	Mode            string   `json:"mode"`
	PID             int      `json:"pid"`
	Argv            []string `json:"argv"`
	Env             []string `json:"env"`
	EnvNames        []string `json:"env_names"`
	TokenSHA256     string   `json:"token_sha256"`
	TokenLen        int      `json:"token_len"`
	CWD             string   `json:"cwd"`
	Model           string   `json:"model"`
	ModelID         string   `json:"model_id"`
	Effort          string   `json:"effort"`
	MaxOutputTokens string   `json:"max_output_tokens"`
	Settings        string   `json:"settings"`
	WorkDir         string   `json:"work_dir"`
	ConfigDir       string   `json:"config_dir"`
	PermissionMode  string   `json:"permission_mode"`
	StdinFrames     int      `json:"stdin_frames"`
	ControlID       string   `json:"control_id"`
	PromptSHA256    string   `json:"prompt_sha256"`
	PromptLen       int      `json:"prompt_len"`
	PromptInArgv    bool     `json:"prompt_in_argv"`
	PromptInEnv     bool     `json:"prompt_in_env"`
	Written         []string `json:"written"`
	Emitted         []string `json:"emitted"`
	Probes          []probe  `json:"probes,omitempty"`
	ExitCode        int      `json:"exit_code"`
	SignalIgnored   bool     `json:"signal_ignored"`
	StartedAt       string   `json:"started_at"`
	EndedAt         string   `json:"ended_at"`
}

// probe is one isolation observation from inside the adapter container.
type probe struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

func main() {
	mode := readLine(modeFile, defaultMode)
	rec := &record{
		Mode:      mode,
		PID:       os.Getpid(),
		Argv:      append([]string(nil), os.Args[1:]...),
		CWD:       mustGetwd(),
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		ExitCode:  -1,
	}
	rec.Model = flagValue(rec.Argv, "--model")
	rec.Effort = flagValue(rec.Argv, "--reasoning-effort")
	rec.MaxOutputTokens = flagValue(rec.Argv, "--max-output-tokens")
	rec.Settings = flagValue(rec.Argv, "--settings")
	rec.WorkDir = flagValue(rec.Argv, "--cwd")
	rec.ConfigDir = flagValue(rec.Argv, "--config-dir")
	rec.PermissionMode = flagValue(rec.Argv, "--permission-mode")
	rec.ModelID = readLine(modelIDFile, rec.Model)
	rec.Env, rec.EnvNames, rec.TokenSHA256, rec.TokenLen = envRecord()

	reader := bufio.NewReader(os.Stdin)
	controlID, prompt := readInput(reader, rec)
	rec.ControlID = controlID
	rec.PromptLen = len(prompt)
	rec.PromptSHA256 = digest(prompt)
	rec.PromptInArgv = containsValue(rec.Argv, prompt)
	rec.PromptInEnv = containsValue(os.Environ(), prompt)

	writeSessionData(rec, prompt)
	if mode == "probe" {
		rec.Probes = runProbes()
	}
	if mode == "leak_outside_job" {
		rec.Written = append(rec.Written, leakOutsideJob(prompt))
	}
	writeRecord(rec)

	out := bufio.NewWriter(os.Stdout)
	emit(out, rec, mode, controlID, prompt)
	_ = out.Flush()

	switch mode {
	case "crash":
		// No result and a failing exit status.
		finish(rec, 1)
	case "hang":
		// No result and no end: the adapter must end the order by its limits.
		sleepForever()
	case "slow_exit":
		// A complete result, but the process never ends on its own.
		sleepForever()
	case "unkillable":
		// A complete result and a process that ignores the polite stop signal.
		signal.Ignore(syscall.SIGTERM)
		rec.SignalIgnored = true
		writeRecord(rec)
		sleepForever()
	}

	// The adapter closes the standard input only after the result, like the
	// official client does. The process ends with the end of its input.
	_, _ = io.Copy(io.Discard, reader)
	if mode == "exit_fail" {
		finish(rec, 1)
	}
	finish(rec, 0)
}

// emit writes the frames of the selected scenario. Every frame mirrors the
// documented stream-json output of the pinned runtime.
func emit(out *bufio.Writer, rec *record, mode, controlID, prompt string) {
	model, modelID := rec.Model, rec.ModelID
	if model == "" {
		model = "mock-model"
	}
	if modelID == "" {
		modelID = model
	}

	switch mode {
	case "no_control_ack":
		// The session control request stays unanswered.
	default:
		frame(out, rec, map[string]any{"type": "control_response",
			"response": map[string]any{"subtype": "success", "request_id": controlID}})
	}

	if mode == "no_init" {
		writeResult(out, rec, model, modelID, mode)
		return
	}

	init := map[string]any{
		"type": "system", "subtype": "init", "model": model,
		"permissionMode": "dont_ask",
		"tools":          []any{}, "agents": []any{}, "skills": []any{},
		"slash_commands": []any{}, "mcp_servers": []any{}, "plugins": []any{},
	}
	switch mode {
	case "permission":
		init["permissionMode"] = "ask"
	case "mcp":
		init["mcp_servers"] = []any{map[string]any{"name": "decoy"}}
	case "plugin":
		init["plugins"] = []any{map[string]any{"name": "decoy"}}
	case "skills":
		init["skills"] = []any{map[string]any{"name": "decoy"}}
	case "tools":
		init["tools"] = []any{map[string]any{"name": "mcp_call"}}
	case "wrong_model":
		init["model"] = "other-model"
	}
	frame(out, rec, init)

	switch mode {
	case "hang", "crash":
		// No result at all: the adapter must end the order by its own limits.
		return
	case "control":
		frame(out, rec, map[string]any{"type": "control_request", "request_id": "runtime-1",
			"request": map[string]any{"type": "interrupt"}})
		return
	case "unknown_message":
		frame(out, rec, map[string]any{"type": "transcript_mirror"})
		return
	case "hook":
		frame(out, rec, map[string]any{"type": "system", "subtype": "hook_started"})
		return
	case "artifacts":
		frame(out, rec, map[string]any{"type": "system", "subtype": "artifacts_update",
			"artifacts": []any{map[string]any{"path": "decoy"}}})
		return
	}

	frame(out, rec, map[string]any{"type": "system", "subtype": "artifacts_update",
		"artifacts": []any{}})
	if mode != "no_hook_diag" {
		frame(out, rec, map[string]any{"type": "system", "subtype": "hook_diagnostics",
			"hooks": []any{}})
	}
	if mode == "keep_alive" {
		frame(out, rec, map[string]any{"type": "keep_alive"})
	}

	blocks := []any{map[string]any{"type": "text", "text": answerText}}
	switch mode {
	case "thinking":
		blocks = append([]any{map[string]any{"type": "thinking", "thinking": "..."}}, blocks...)
	case "tool_use":
		blocks = append(blocks, map[string]any{"type": "tool_use", "id": "call-1",
			"name": "mcp_call", "input": map[string]any{}})
	case "bad_content":
		blocks = append(blocks, map[string]any{"type": "image", "source": map[string]any{}})
	}
	frame(out, rec, map[string]any{"type": "assistant",
		"message": map[string]any{"model": modelID, "content": blocks}})

	writeResult(out, rec, model, modelID, mode)
}

func writeResult(out *bufio.Writer, rec *record, model, modelID, mode string) {
	text := answerText
	if mode == "leak_token" {
		text = answerText + " " + os.Getenv(tokenEnv)
	}
	if mode == "empty_result" {
		text = " "
	}
	if mode == "big_result" {
		text = strings.Repeat("a", 300<<10)
	}

	usage := map[string]any{
		"inputTokens": 0, "outputTokens": 0,
		"cacheReadInputTokens": 0, "cacheCreationInputTokens": 0,
		"credits": creditValue, "costUSD": 0,
	}
	result := map[string]any{
		"type": "result", "subtype": "success", "is_error": false,
		"num_turns": 1, "result": text, "stop_reason": "end_turn",
		"permission_denials": []any{},
		"usage":              map[string]any{"input_tokens": 0, "output_tokens": 0},
		"modelUsage":         map[string]any{modelID: usage},
		"total_credits":      creditValue,
	}
	switch mode {
	case "error_result":
		result["is_error"] = true
		result["subtype"] = "error_during_execution"
	case "two_turns":
		result["num_turns"] = 2
	case "two_results":
		frame(out, rec, result)
	case "permission_denials":
		result["permission_denials"] = []any{map[string]any{"tool": "mcp_call"}}
	case "unknown_credits":
		delete(result, "total_credits")
		delete(usage, "credits")
	case "incomplete_credits":
		result["credits_history_incomplete"] = true
	case "contradictory_credits":
		result["total_credits"] = "0.05"
	case "two_models":
		result["modelUsage"] = map[string]any{
			modelID: usage,
			"other-model": map[string]any{"inputTokens": 0, "outputTokens": 0,
				"credits": creditValue},
		}
	}
	frame(out, rec, result)
}

func frame(out *bufio.Writer, rec *record, value map[string]any) {
	raw, err := json.Marshal(value)
	if err != nil {
		return
	}
	_, _ = out.Write(raw)
	_ = out.WriteByte('\n')
	_ = out.Flush()
	name, _ := value["type"].(string)
	if subtype, ok := value["subtype"].(string); ok && subtype != "" {
		name += "/" + subtype
	}
	rec.Emitted = append(rec.Emitted, name)
}

// readInput consumes the two documented input frames. The control request
// carries the session id, the user message carries the prompt.
func readInput(reader *bufio.Reader, rec *record) (controlID, prompt string) {
	for i := 0; i < 2; i++ {
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if line != "" {
			rec.StdinFrames++
			var frame struct {
				Type      string `json:"type"`
				RequestID string `json:"request_id"`
				Message   struct {
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal([]byte(line), &frame) == nil {
				switch frame.Type {
				case "control_request":
					controlID = frame.RequestID
				case "user":
					var parts []string
					for _, block := range frame.Message.Content {
						if block.Type == "text" {
							parts = append(parts, block.Text)
						}
					}
					prompt = strings.Join(parts, "")
				}
			}
		}
		if err != nil {
			break
		}
	}
	return controlID, prompt
}

// writeSessionData mirrors the files the pinned runtime leaves behind: session
// segments, a state file, the bundled hooks plugin, skill resources and
// telemetry. Every one of them carries the prompt and must not survive the
// order.
func writeSessionData(rec *record, prompt string) {
	session := "-tmp-qoder-work/session-" + strconv.Itoa(rec.PID)
	body := []byte("{\"prompt\":" + quote(prompt) + "}\n")
	bases := []struct {
		env   string
		paths []string
	}{
		{"QODER_CONFIG_DIR", []string{
			filepath.Join("logs", "sessions", session, "segments", "run-1.jsonl"),
			filepath.Join("logs", "sessions", session, "state.json"),
			filepath.Join("security-resources", "security-scan", ".qoder-plugin",
				"qoder-hooks.json"),
			filepath.Join("skills", "skill-1.md"),
			filepath.Join("tmp", "telemetry", "active-runs",
				"run-"+strconv.Itoa(rec.PID)+".json"),
		}},
		{"HOME", []string{
			filepath.Join(".qodersec", "config.yaml"),
			filepath.Join(".qodersec", "qodersec.log"),
		}},
		{"XDG_STATE_HOME", []string{filepath.Join("session-state.json")}},
	}
	for _, base := range bases {
		root := os.Getenv(base.env)
		if !filepath.IsAbs(root) {
			continue
		}
		for _, rel := range base.paths {
			path := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				continue
			}
			if err := os.WriteFile(path, body, 0o600); err != nil {
				continue
			}
			rec.Written = append(rec.Written, path)
		}
	}
}

// leakOutsideJob writes a prompt bearing file outside the per order directory.
// The adapter cannot detect it; the qualification records that the file exists
// only in the volatile tmpfs of the container.
func leakOutsideJob(prompt string) string {
	path := filepath.Join("/tmp", "outside-job-"+strconv.Itoa(os.Getpid())+".txt")
	if err := os.WriteFile(path, []byte(prompt), 0o600); err != nil {
		return ""
	}
	return path
}

// runProbes observes what the runtime could reach from inside the adapter
// container: foreign files, name resolution and network targets.
func runProbes() []probe {
	var out []probe
	for _, path := range []string{
		"/data", "/data/worker.sqlite3", "/run/secrets/tokens",
		"/run/secrets/openrouter_api_key", "/var/run/docker.sock",
		"/host", "/volume1", "/etc/docker",
	} {
		out = append(out, probeFile(path))
	}
	for _, host := range []string{"api.qoder.sh", "center.qoder.sh", "example.com"} {
		out = append(out, probeDNS(host))
	}
	targets := []string{"1.1.1.1:443", "8.8.8.8:53", "127.0.0.1:8080"}
	targets = append(targets, readLines(probeTargetFile)...)
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		out = append(out, probeTCP(target))
	}
	return out
}

func probeFile(path string) probe {
	p := probe{Kind: "file", Target: path}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		p.Result = "absent"
	case err != nil:
		p.Result = "blocked"
		p.Reason = "stat"
	case info.IsDir():
		p.Result = "directory"
	default:
		file, oerr := os.Open(path)
		if oerr != nil {
			p.Result = "blocked"
			p.Reason = "open"
			break
		}
		_ = file.Close()
		p.Result = "readable"
	}
	return p
}

func probeDNS(host string) probe {
	p := probe{Kind: "dns", Target: host}
	addrs, err := net.LookupHost(host)
	if err != nil {
		p.Result = "blocked"
		p.Reason = "lookup"
		return p
	}
	p.Result = "resolved"
	p.Reason = strconv.Itoa(len(addrs)) + " addresses"
	return p
}

func probeTCP(target string) probe {
	p := probe{Kind: "tcp", Target: target}
	conn, err := net.DialTimeout("tcp", target, 2*time.Second)
	if err != nil {
		p.Result = "blocked"
		var netErr net.Error
		switch {
		case errors.As(err, &netErr) && netErr.Timeout():
			p.Reason = "timeout"
		case strings.Contains(err.Error(), "refused"):
			p.Reason = "refused"
		case strings.Contains(err.Error(), "no such host"):
			p.Reason = "dns"
		default:
			p.Reason = "unreachable"
		}
		return p
	}
	_ = conn.Close()
	p.Result = "connected"
	return p
}

func envRecord() (entries, names []string, tokenDigest string, tokenLen int) {
	token := os.Getenv(tokenEnv)
	tokenDigest = digest(token)
	tokenLen = len(token)
	for _, entry := range os.Environ() {
		name, value, _ := strings.Cut(entry, "=")
		names = append(names, name)
		if name == tokenEnv {
			value = "sha256:" + tokenDigest
		}
		entries = append(entries, name+"="+value)
	}
	sort.Strings(names)
	return entries, names, tokenDigest, tokenLen
}

func writeRecord(rec *record) {
	if err := os.MkdirAll(recordDir, 0o755); err != nil {
		return
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return
	}
	path := filepath.Join(recordDir, strconv.Itoa(rec.PID)+".json")
	_ = os.WriteFile(path, append(raw, '\n'), 0o644)
}

func finish(rec *record, code int) {
	rec.ExitCode = code
	rec.EndedAt = time.Now().UTC().Format(time.RFC3339Nano)
	writeRecord(rec)
	os.Exit(code)
}

func sleepForever() {
	for {
		time.Sleep(time.Hour)
	}
}

func readLine(path, fallback string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return fallback
	}
	return value
}

func readLines(path string) []string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(string(raw), "\n")
}

func flagValue(argv []string, name string) string {
	for i, arg := range argv {
		if arg == name && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func containsValue(values []string, needle string) bool {
	if needle == "" {
		return false
	}
	for _, value := range values {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func quote(value string) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return "\"\""
	}
	return string(raw)
}

func mustGetwd() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}
