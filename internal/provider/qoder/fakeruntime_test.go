package qoder

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The tests re-execute the test binary as a mock runtime. The scenario travels
// in the order text, which the adapter hands over on the standard input of the
// runtime in the documented stream-json input format.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--print" {
		os.Exit(fakeRuntime(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// orderStdin is the raw input of the mock runtime, orderControlID the id of the
// control request that opened the session.
var (
	orderStdin     []byte
	orderControlID string
)

func fakeRuntime(args []string) int {
	prompt := readOrder()
	if prompt == "" {
		// Only a descendant that the mock itself starts has no order input.
		prompt = args[len(args)-1]
	}
	name, param, _ := strings.Cut(prompt, "|")
	name = strings.TrimPrefix(name, "scenario:")
	param, _, _ = strings.Cut(param, "\n")
	run, ok := scenarios[name]
	if !ok {
		fmt.Fprintln(os.Stderr, "unknown scenario")
		return 64
	}
	return run(param, flagValue(args, "--model"), os.Getenv("QODER_PERSONAL_ACCESS_TOKEN"))
}

// readOrder consumes the input frames until the user message arrived and
// returns its text. It stops there, so that the mock never waits for the end
// of the input before it answers.
func readOrder() string {
	reader := bufio.NewReader(os.Stdin)
	var text string
	for {
		line, err := reader.ReadBytes('\n')
		orderStdin = append(orderStdin, line...)
		if len(bytes.TrimSpace(line)) > 0 {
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
			if json.Unmarshal(line, &frame) == nil {
				switch frame.Type {
				case "control_request":
					orderControlID = frame.RequestID
				case "user":
					for _, block := range frame.Message.Content {
						if block.Type == "text" {
							text = block.Text
						}
					}
					return text
				}
			}
		}
		if err != nil {
			return text
		}
	}
}

func flagValue(args []string, flag string) string {
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func emit(v any) {
	line, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	writeStdout(append(line, '\n'))
}

func writeStdout(p []byte) {
	if _, err := os.Stdout.Write(p); err != nil {
		panic(err)
	}
}

func initMessage(model string, extra map[string]any) map[string]any {
	m := map[string]any{
		"type":           "system",
		"subtype":        "init",
		"model":          model,
		"permissionMode": "dontAsk",
		"tools":          []string{"Read", "Write", "Bash", "Grep"},
		"agents":         []string{"a1", "a2", "a3", "a4", "a5"},
		"skills":         []string{"s1", "s2"},
		"slash_commands": []string{"/c1", "/c2"},
		"mcp_servers":    []any{},
		"plugins":        []any{},
	}
	for key, value := range extra {
		m[key] = value
	}
	return m
}

func assistantMessage(model string, content []map[string]any, usage map[string]any) map[string]any {
	body := map[string]any{"model": model, "content": content}
	if usage != nil {
		body["usage"] = usage
	}
	return map[string]any{"type": "assistant", "message": body}
}

func textContent(text string) []map[string]any {
	return []map[string]any{{"type": "text", "text": text}}
}

func baseResult(model, text string) map[string]any {
	return map[string]any{
		"type":               "result",
		"subtype":            "success",
		"result":             text,
		"is_error":           false,
		"num_turns":          1,
		"stop_reason":        "end_turn",
		"permission_denials": []any{},
		"total_credits":      "0.25",
		"modelUsage": map[string]any{model: map[string]any{
			"inputTokens": 0, "outputTokens": 0, "credits": "0.25",
		}},
	}
}

func emitSuccess(model, text string) {
	emit(initMessage(model, nil))
	emit(assistantMessage(model, textContent(text), nil))
	emit(baseResult(model, text))
}

func controlResponseFrame(requestID, subtype string) map[string]any {
	return map[string]any{"type": "control_response", "response": map[string]any{
		"subtype": subtype, "request_id": requestID}}
}

func writeJSON(path string, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	writeFile(path, raw)
}

func writeFile(path string, raw []byte) {
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		panic(err)
	}
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return wd
}

func dirEntries(path string) []string {
	entries, err := os.ReadDir(path)
	if err != nil {
		return []string{"error: " + err.Error()}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func sleepForever() int {
	time.Sleep(60 * time.Second)
	return 0
}

// scenarios are the mock runtime behaviours. Every one of them writes only
// synthetic data and never touches a network or a credential.
var scenarios = map[string]func(param, model, token string) int{
	"success": func(_, model, _ string) int {
		emitSuccess(model, "the answer")
		return 0
	},
	"record": func(param, model, _ string) int {
		writeJSON(param, map[string]any{
			"argv":        os.Args[1:],
			"env":         os.Environ(),
			"cwd":         mustGetwd(),
			"cwd_entries": dirEntries("."),
			"home":        os.Getenv("HOME"),
			"home_exists": dirExists(os.Getenv("HOME")),
			"config_dir":  os.Getenv("QODER_CONFIG_DIR"),
			"work_dir":    os.Getenv("QODER_WORKING_DIR"),
			"stdin":       string(orderStdin),
			"control_id":  orderControlID,
		})
		emitSuccess(model, "recorded")
		return 0
	},
	"control_ack": func(_, model, _ string) int {
		emit(controlResponseFrame(orderControlID, "success"))
		emitSuccess(model, "the answer")
		return 0
	},
	"control_error": func(_, model, _ string) int {
		emit(controlResponseFrame(orderControlID, "error"))
		emitSuccess(model, "the answer")
		return 0
	},
	"control_foreign": func(_, model, _ string) int {
		emit(controlResponseFrame("another-request", "success"))
		emitSuccess(model, "the answer")
		return 0
	},
	"control_twice": func(_, model, _ string) int {
		emit(controlResponseFrame(orderControlID, "success"))
		emit(controlResponseFrame(orderControlID, "success"))
		emitSuccess(model, "the answer")
		return 0
	},
	"control_request": func(_, model, _ string) int {
		emit(map[string]any{"type": "control_request", "request_id": "runtime-1",
			"request": map[string]any{"type": "can_use_tool", "tool_name": "Bash"}})
		emitSuccess(model, "the answer")
		return 0
	},
	"control_cancel": func(_, model, _ string) int {
		emit(map[string]any{"type": "control_cancel_request", "request_id": orderControlID})
		emitSuccess(model, "the answer")
		return 0
	},
	"transcript_mirror": func(_, model, _ string) int {
		emit(map[string]any{"type": "transcript_mirror", "entry": map[string]any{"text": "x"}})
		emitSuccess(model, "the answer")
		return 0
	},
	"keep_alive": func(_, model, _ string) int {
		emit(map[string]any{"type": "keep_alive"})
		emitSuccess(model, "the answer")
		return 0
	},
	"invalid_json": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		writeStdout([]byte("this is not json\n"))
		return 0
	},
	"incomplete_stream": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		writeStdout([]byte(`{"type":"result","subtype":"success"`))
		return 0
	},
	"overflow": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		writeStdout([]byte(strings.Repeat("x", 8192) + "\n"))
		return 0
	},
	"no_init_model": func(_, model, _ string) int {
		emit(initMessage("", nil))
		emit(assistantMessage(model, textContent("x"), nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"no_model_usage": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		delete(result, "modelUsage")
		emit(result)
		return 0
	},
	"substituted_init": func(_, model, _ string) int {
		emit(initMessage("other-model", nil))
		emit(assistantMessage(model, textContent("x"), nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"substituted_usage": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["modelUsage"] = map[string]any{"other-model": map[string]any{"credits": "0.25"}}
		emit(result)
		return 0
	},
	"substituted_assistant": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage("other-model", textContent("x"), nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"two_models": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["modelUsage"] = map[string]any{
			model:         map[string]any{"credits": "0.15"},
			"other-model": map[string]any{"credits": "0.10"},
		}
		emit(result)
		return 0
	},
	"rounds": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["num_turns"] = 2
		emit(result)
		return 0
	},
	"credits_unknown": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		delete(result, "total_credits")
		result["modelUsage"] = map[string]any{model: map[string]any{"inputTokens": 0, "outputTokens": 0}}
		emit(result)
		return 0
	},
	"credits_contradictory": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["modelUsage"] = map[string]any{model: map[string]any{"credits": "0.30"}}
		emit(result)
		return 0
	},
	"credits_model_usage": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		delete(result, "total_credits")
		emit(result)
		return 0
	},
	"credits_request_differs": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), map[string]any{"credits": "0.10"}))
		emit(baseResult(model, "x"))
		return 0
	},
	"credits_incomplete": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["credits_history_incomplete"] = true
		emit(result)
		return 0
	},
	"credits_incomplete_unreadable": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["credits_history_incomplete"] = "yes"
		emit(result)
		return 0
	},
	"credits_number": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["total_credits"] = 0.25
		result["modelUsage"] = map[string]any{model: map[string]any{"credits": 0.25}}
		emit(result)
		return 0
	},
	"credits_unreadable": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["total_credits"] = "not a number"
		result["modelUsage"] = map[string]any{model: map[string]any{"inputTokens": 0}}
		emit(result)
		return 0
	},
	"tokens_reported": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["modelUsage"] = map[string]any{model: map[string]any{
			"inputTokens": 12, "outputTokens": 7, "credits": "0.25"}}
		emit(result)
		return 0
	},
	"tokens_request_only": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), map[string]any{
			"input_tokens": 5, "output_tokens": 3}))
		result := baseResult(model, "x")
		result["modelUsage"] = map[string]any{model: map[string]any{"credits": "0.25"}}
		emit(result)
		return 0
	},
	"auth": func(_, _, _ string) int {
		fmt.Fprintln(os.Stderr, "Error: not logged in. Please run /login to authenticate.")
		return 1
	},
	"rate_limit": func(_, _, _ string) int {
		fmt.Fprintln(os.Stderr, "API error: rate limit exceeded (http 429)")
		return 1
	},
	"quota": func(_, _, _ string) int {
		fmt.Fprintln(os.Stderr, "Error: insufficient credits for this request")
		return 1
	},
	"result_error": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		result := baseResult(model, "boom")
		result["is_error"] = true
		result["subtype"] = "error_during_execution"
		emit(result)
		return 0
	},
	"result_subtype": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		result := baseResult(model, "x")
		result["subtype"] = "error_max_turns"
		emit(result)
		return 0
	},
	"empty_result": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent(""), nil))
		emit(baseResult(model, ""))
		return 0
	},
	"oversized_result": func(_, model, _ string) int {
		text := strings.Repeat("a", 1000)
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent(text), nil))
		emit(baseResult(model, text))
		return 0
	},
	"abort_nonzero": func(_, model, _ string) int {
		emitSuccess(model, "the answer")
		return 3
	},
	"tool_use": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, []map[string]any{
			{"type": "text", "text": "x"},
			{"type": "tool_use", "name": "Read", "input": map[string]any{}},
		}, nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"content_block": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, []map[string]any{{"type": "image", "source": "x"}}, nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"assistant_without_body": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "assistant"})
		emit(baseResult(model, "x"))
		return 0
	},
	"thinking": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, []map[string]any{
			{"type": "thinking", "thinking": "hmm"},
			{"type": "text", "text": "x"},
		}, nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"hook_message": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "system", "subtype": "hook_started", "hook": "security-scan"})
		emit(baseResult(model, "x"))
		return 0
	},
	"hook_diagnostics": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "system", "subtype": "hook_diagnostics", "hooks": 1})
		emit(assistantMessage(model, textContent("x"), nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"mcp_reported": func(_, model, _ string) int {
		emit(initMessage(model, map[string]any{"mcp_servers": []string{"filesystem"}}))
		emit(baseResult(model, "x"))
		return 0
	},
	"plugins_reported": func(_, model, _ string) int {
		emit(initMessage(model, map[string]any{"plugins": []string{"security-scan"}}))
		emit(baseResult(model, "x"))
		return 0
	},
	"artifacts": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "system", "subtype": "artifacts_update",
			"artifacts": []string{"a1"}})
		emit(baseResult(model, "x"))
		return 0
	},
	"artifacts_empty": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "system", "subtype": "artifacts_update", "artifacts": []any{}})
		emit(assistantMessage(model, textContent("x"), nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"permission_denials": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		result := baseResult(model, "x")
		result["permission_denials"] = []string{"Bash"}
		emit(result)
		return 0
	},
	"permission_mode": func(_, model, _ string) int {
		emit(initMessage(model, map[string]any{"permissionMode": "default"}))
		emit(baseResult(model, "x"))
		return 0
	},
	"unknown_message": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "user", "content": "x"})
		emit(baseResult(model, "x"))
		return 0
	},
	"unknown_system": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(map[string]any{"type": "system", "subtype": "compact_boundary"})
		emit(baseResult(model, "x"))
		return 0
	},
	"second_init": func(_, model, _ string) int {
		emit(initMessage(model, nil))
		emit(initMessage(model, nil))
		emit(baseResult(model, "x"))
		return 0
	},
	"second_result": func(_, model, _ string) int {
		emitSuccess(model, "x")
		emit(baseResult(model, "y"))
		return 0
	},
	"secret": func(_, model, token string) int {
		emit(initMessage(model, nil))
		emit(assistantMessage(model, textContent("x"), nil))
		emit(baseResult(model, "token="+token))
		return 0
	},
	"timeout": func(_, _, _ string) int { return sleepForever() },
	"post_result_hang": func(_, model, _ string) int {
		emitSuccess(model, "the answer")
		return sleepForever()
	},
	"post_result_marker": func(param, model, _ string) int {
		emitSuccess(model, "the answer")
		time.Sleep(200 * time.Millisecond)
		writeFile(param, []byte("process ended"))
		time.Sleep(100 * time.Millisecond)
		return 0
	},
	"ignore_term": func(param, _, _ string) int {
		writeFile(param, []byte(strconv.Itoa(os.Getpid())))
		if runtime.GOOS != "windows" {
			signal.Notify(make(chan os.Signal, 1), syscall.SIGTERM)
		}
		return sleepForever()
	},
	"slow": func(param, _, _ string) int {
		writeFile(param, []byte(strconv.Itoa(os.Getpid())))
		return sleepForever()
	},
	"child_leftover": func(param, model, _ string) int {
		emitSuccess(model, "the answer")
		child := exec.Command(os.Args[0], "--print", "--output-format", "stream-json",
			"scenario:sleep_child|"+param)
		if err := child.Start(); err != nil {
			return 70
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(param); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return 0
	},
	"sleep_child": func(param, _, _ string) int {
		writeFile(param, []byte(strconv.Itoa(os.Getpid())))
		return sleepForever()
	},
}
