package mcpx_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"worker-mcp/internal/admin"
	"worker-mcp/internal/auth"
	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/httpx"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/mcpx"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/wiring"
)

// mcpEndpoint is one served MCP endpoint with the ledger behind it, so tests
// can seed open or recovered attempts before reading them through a tool.
type mcpEndpoint struct {
	url    string
	ledger *ledger.Ledger
}

func httpMux(guard *httpx.Guard, svc *execute.Service, adminSvc *admin.Service) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/mcp", guard.Wrap(mcpx.Handler(mcpx.Config{
		Service: svc, Admin: adminSvc, Version: "test",
		SessionTimeout: time.Minute, MaxRequestBodyByte: 131_072,
	})))
	return mux
}

func newTestServer(t *testing.T, mux *http.ServeMux) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// connectAdmin opens one authenticated session for the admin endpoint.
func connectAdmin(t *testing.T, h *mcpEndpoint, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             h.url,
		HTTPClient:           &http.Client{Transport: authTransport{base: http.DefaultTransport, token: token}},
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// textOf extracts the single text item of a tool result.
func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("expected one content item, got %d", len(res.Content))
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", res.Content[0])
	}
	return text.Text
}

const (
	adminExecToken     = "exec-token"
	adminReadToken     = "read-token"
	adminWriteToken    = "write-token"
	adminPrecheckToken = "precheck-token"
)

// newAdminHarness serves the execute tool and the seven management tools over
// one endpoint with three differently scoped tokens.
func newAdminHarness(t *testing.T) *mcpEndpoint {
	t.Helper()
	led, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })

	env := map[string]string{
		"WORKER_PROVIDER":          "mock",
		"WORKER_MOCK_CONTENT":      "ok",
		"WORKER_PROFILE_NAME":      "default",
		"WORKER_PROFILE_QUALITY":   "standard",
		"WORKER_MAX_OUTPUT_TOKENS": "2048",
		"WORKER_REQUEST_LIMIT_USD": "0.05",
		"WORKER_MONTH_LIMIT_USD":   "5",
		"WORKER_TOKENS":            "x|" + auth.HashToken("t") + "|worker:execute|2099-01-01T00:00:00Z",
	}
	get := func(key string) string { return env[key] }
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := execute.New(execute.Config{
		Ledger: led, Selector: pl, Profiles: profiles, DefaultProfile: cfg.Profile.Name,
		Limits: cfg.Limits, MonthLimitNano: cfg.MonthLimitNano,
	})
	if err != nil {
		t.Fatal(err)
	}
	adminSvc, err := admin.New(admin.Config{
		BaseEnv: get, Effective: cfg, Execute: svc, Ledger: led,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		RootCtx: context.Background(), Version: "test",
	}, pl, func() {})
	if err != nil {
		t.Fatal(err)
	}

	expires := time.Now().UTC().Add(time.Hour)
	store, err := auth.NewStore([]auth.Entry{
		{Client: "codex", Hash: auth.HashToken(adminExecToken), Scopes: []string{auth.ScopeExecute}, ExpiresAt: expires},
		{Client: "prechecker", Hash: auth.HashToken(adminPrecheckToken), Scopes: []string{auth.ScopeRead}, ExpiresAt: expires},
		{Client: "reader", Hash: auth.HashToken(adminReadToken), Scopes: []string{auth.ScopeAdminRead}, ExpiresAt: expires},
		{Client: "writer", Hash: auth.HashToken(adminWriteToken), Scopes: []string{auth.ScopeAdminWrite}, ExpiresAt: expires},
	})
	if err != nil {
		t.Fatal(err)
	}
	guard := &httpx.Guard{
		AllowedHosts:   map[string]bool{"127.0.0.1": true, "localhost": true},
		AllowedOrigins: map[string]bool{},
		Store:          store,
		Scopes:         []string{auth.ScopeExecute, auth.ScopeRead, auth.ScopeAdminRead, auth.ScopeAdminWrite},
		Limiter:        httpx.NewLimiter(1000, time.Minute),
	}
	mux := httpMux(guard, svc, adminSvc)
	srv := newTestServer(t, mux)
	return &mcpEndpoint{url: srv.URL + "/mcp", ledger: led}
}

func TestAdminToolsAdvertiseAndAnswer(t *testing.T) {
	h := newAdminHarness(t)
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             h.url,
		HTTPClient:           &http.Client{Transport: authTransport{base: http.DefaultTransport, token: adminReadToken}},
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{mcpx.ToolName, mcpx.ToolStatus, mcpx.ToolProvidersList, mcpx.ToolConfigGet, mcpx.ToolProviderUpdate,
		mcpx.ToolUsageGet, mcpx.ToolHistory, mcpx.ToolConfigUpdate} {
		if !names[want] {
			t.Fatalf("tool %s missing", want)
		}
	}

	// Status answers from stored state.
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolStatus})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("status errored: %v", res.Content)
	}
	var status map[string]any
	if err := json.Unmarshal([]byte(textOf(t, res)), &status); err != nil {
		t.Fatal(err)
	}
	if status["profile"] != "default" {
		t.Fatalf("status %v", status)
	}

	// The write session applies the config-update calls.
	writeSession := connectAdmin(t, h, adminWriteToken)
	defer writeSession.Close()

	// A restart-required key is refused as a structured tool error.
	res, err = writeSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolConfigUpdate,
		Arguments: map[string]any{
			"kind":  "provider_update",
			"patch": map[string]any{"WORKER_LOCAL_BASE_URL": "http://10.0.0.9:8000/v1"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("restart-required patch must be a tool error")
	}
	var uerr admin.UpdateError
	if err := json.Unmarshal([]byte(textOf(t, res)), &uerr); err != nil {
		t.Fatal(err)
	}
	if uerr.Code != admin.CodeRestartRequired {
		t.Fatalf("code %s", uerr.Code)
	}

	// A cost raise without the release names the gate.
	res, err = writeSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolConfigUpdate,
		Arguments: map[string]any{
			"kind":  "config_update",
			"patch": map[string]any{"WORKER_MONTH_LIMIT_USD": "10"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("gated raise must be a tool error")
	}
	_ = json.Unmarshal([]byte(textOf(t, res)), &uerr)
	if uerr.Code != admin.CodeReleaseRequired || len(uerr.Gated) == 0 {
		t.Fatalf("gated error %+v", uerr)
	}

	// With the release and the write scope the raise applies.
	res, err = writeSession.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolConfigUpdate,
		Arguments: map[string]any{
			"kind":             "config_update",
			"patch":            map[string]any{"WORKER_MONTH_LIMIT_USD": "10"},
			"operator_release": "Freigabe Betreiber 2026-12-14",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("released raise failed: %v", textOf(t, res))
	}
	var applied admin.UpdateResponse
	if err := json.Unmarshal([]byte(textOf(t, res)), &applied); err != nil {
		t.Fatal(err)
	}
	if applied.Status != "ok" || applied.Revision != 1 {
		t.Fatalf("applied %+v", applied)
	}

	// The status reflects the new limit.
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolConfigGet})
	if err != nil {
		t.Fatal(err)
	}
	var view admin.ConfigView
	if err := json.Unmarshal([]byte(textOf(t, res)), &view); err != nil {
		t.Fatal(err)
	}
	if view.Limits.MonthLimitUSD != "10" {
		t.Fatalf("month limit %q", view.Limits.MonthLimitUSD)
	}
}

func TestAdminToolsEnforceScopes(t *testing.T) {
	h := newAdminHarness(t)
	// The execute-only token may not read; the read token may not write.
	for _, tc := range []struct {
		token, tool, want string
		args              map[string]any
	}{
		{adminExecToken, mcpx.ToolStatus, "FORBIDDEN", nil},
		{adminExecToken, mcpx.ToolPrecheck, "FORBIDDEN", nil},
		{adminExecToken, mcpx.ToolProviderUpdate, "FORBIDDEN",
			map[string]any{"patch": map[string]any{"WORKER_PROFILE_QUALITY": "high"}}},
		{adminPrecheckToken, mcpx.ToolStatus, "FORBIDDEN", nil},
		{adminPrecheckToken, mcpx.ToolHistory, "FORBIDDEN", nil},
		{adminPrecheckToken, mcpx.ToolConfigGet, "FORBIDDEN", nil},
		{adminPrecheckToken, mcpx.ToolConfigUpdate, "FORBIDDEN",
			map[string]any{"patch": map[string]any{"WORKER_PROFILE_QUALITY": "high"}}},
		{adminReadToken, mcpx.ToolPrecheck, "FORBIDDEN", nil},
		{adminReadToken, mcpx.ToolConfigUpdate, "FORBIDDEN",
			map[string]any{"patch": map[string]any{"WORKER_PROFILE_QUALITY": "high"}}},
		// The write scope never implies the read scope.
		{adminWriteToken, mcpx.ToolStatus, "FORBIDDEN", nil},
		{adminWriteToken, mcpx.ToolProvidersList, "FORBIDDEN", nil},
		{adminWriteToken, mcpx.ToolConfigGet, "FORBIDDEN", nil},
		{adminWriteToken, mcpx.ToolUsageGet, "FORBIDDEN", nil},
		{adminWriteToken, mcpx.ToolHistory, "FORBIDDEN", nil},
	} {
		client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
		transport := &mcp.StreamableClientTransport{
			Endpoint:             h.url,
			HTTPClient:           &http.Client{Transport: authTransport{base: http.DefaultTransport, token: tc.token}},
			DisableStandaloneSSE: true,
		}
		session, err := client.Connect(context.Background(), transport, nil)
		if err != nil {
			t.Fatal(err)
		}
		args := tc.args
		if args == nil {
			args = map[string]any{}
		}
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Fatalf("%s with %s must be refused", tc.tool, tc.token)
		}
		var uerr admin.UpdateError
		if err := json.Unmarshal([]byte(textOf(t, res)), &uerr); err != nil {
			t.Fatal(err)
		}
		if uerr.Code != tc.want {
			t.Fatalf("%s: code %s, want %s", tc.tool, uerr.Code, tc.want)
		}
		session.Close()
	}
}

// TestPrecheckIsBoundedAndSeparatelyScoped covers the P0-4 boundary: ordinary
// master clients get a bounded availability view through their own read scope
// without quota readings, month usage, configuration, history or secrets, and
// the admin scopes neither substitute for it nor inherit it.
func TestPrecheckIsBoundedAndSeparatelyScoped(t *testing.T) {
	h := newAdminHarness(t)
	session := connectAdmin(t, h, adminPrecheckToken)
	defer session.Close()

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolPrecheck,
		Arguments: map[string]any{
			"order": map[string]any{
				"max_output_tokens": 128, "cloud_allowed": false,
				"data_class": "synthetic", "task_length_bytes": 32,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("precheck errored: %v", textOf(t, res))
	}
	text := textOf(t, res)
	var body map[string]any
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"status": true, "version": true, "accepting": true, "generated_at": true,
		"routes": true, "limits": true, "order": true,
	}
	for key := range body {
		if !allowed[key] {
			t.Fatalf("precheck leaked unexpected top-level field %q: %s", key, text)
		}
	}
	for _, forbidden := range []string{
		"quota", "usage", "month", "config", "history", "override",
		"/data", "sqlite", "provider_ref", "base_url", "probe", "error",
		adminExecToken, adminReadToken, adminWriteToken, adminPrecheckToken,
	} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(forbidden)) {
			t.Fatalf("precheck leaked %q: %s", forbidden, text)
		}
	}
	limits, ok := body["limits"].(map[string]any)
	if !ok {
		t.Fatalf("precheck limits missing: %s", text)
	}
	for key := range limits {
		if key != "max_output_tokens" && key != "max_timeout_ms" && key != "default_timeout_ms" &&
			key != "max_task_bytes" && key != "max_context_bytes" {
			t.Fatalf("precheck limits leaked %q: %s", key, text)
		}
	}
	if body["status"] != "ok" || body["accepting"] != true {
		t.Fatalf("unexpected precheck status: %s", text)
	}
	routes, ok := body["routes"].([]any)
	if !ok || len(routes) == 0 {
		t.Fatalf("precheck lacks routes: %s", text)
	}
	order, ok := body["order"].(map[string]any)
	if !ok {
		t.Fatalf("precheck lacked suitability answer: %s", text)
	}
	selected, _ := order["routes"].([]any)
	if len(selected) == 0 {
		t.Fatalf("precheck suitability answer is empty: %s", text)
	}
}

// TestExecuteSchemaResyncAfterConfigUpdate keeps discovery consistent with
// enforcement: after a committed dynamic limit change the re-registered
// worker_execute schema reports the new maximum to the connected session.
func TestExecuteSchemaResyncAfterConfigUpdate(t *testing.T) {
	h := newAdminHarness(t)
	session := connectAdmin(t, h, adminWriteToken)
	defer session.Close()

	maximumOf := func(t *testing.T) float64 {
		t.Helper()
		tools, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range tools.Tools {
			if tool.Name != mcpx.ToolName {
				continue
			}
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]struct {
					Maximum float64 `json:"maximum"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			out, ok := schema.Properties["max_output_tokens"]
			if !ok {
				t.Fatalf("schema lacks max_output_tokens: %s", raw)
			}
			return out.Maximum
		}
		t.Fatal("worker_execute missing from the tool list")
		return 0
	}

	if got := maximumOf(t); got != 2048 {
		t.Fatalf("initial schema maximum = %v, want 2048", got)
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolConfigUpdate,
		Arguments: map[string]any{
			"kind":  "config_update",
			"patch": map[string]any{"WORKER_MAX_OUTPUT_TOKENS": "100"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("config update failed: %v", res.Content)
	}
	if got := maximumOf(t); got != 100 {
		t.Fatalf("schema maximum after the update = %v, want 100", got)
	}
}

// TestPrecheckSchemaBoundsSizes keeps the order schemas of the status and
// precheck tools self-describing: every size field carries the maximum that
// the server enforces, and a committed limit change re-registers the tools
// with the new bounds.
func TestPrecheckSchemaBoundsSizes(t *testing.T) {
	h := newAdminHarness(t)
	session := connectAdmin(t, h, adminWriteToken)
	defer session.Close()

	boundsOf := func(t *testing.T) map[string]float64 {
		t.Helper()
		tools, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range tools.Tools {
			if tool.Name != mcpx.ToolPrecheck {
				continue
			}
			raw, err := json.Marshal(tool.InputSchema)
			if err != nil {
				t.Fatal(err)
			}
			var schema struct {
				Properties map[string]struct {
					Properties map[string]struct {
						Maximum float64 `json:"maximum"`
					} `json:"properties"`
				} `json:"properties"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatal(err)
			}
			order, ok := schema.Properties["order"]
			if !ok {
				t.Fatalf("precheck schema lacks the order object: %s", raw)
			}
			out := map[string]float64{}
			for _, field := range []string{"max_output_tokens", "task_length_bytes", "context_length_bytes"} {
				prop, ok := order.Properties[field]
				if !ok {
					t.Fatalf("precheck schema lacks %s: %s", field, raw)
				}
				out[field] = prop.Maximum
			}
			return out
		}
		t.Fatal("worker_precheck missing from the tool list")
		return nil
	}

	bounds := boundsOf(t)
	if bounds["max_output_tokens"] != 2048 || bounds["task_length_bytes"] != 8000 ||
		bounds["context_length_bytes"] != 16000 {
		t.Fatalf("initial bounds = %v, want the configuration limits", bounds)
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      mcpx.ToolConfigUpdate,
		Arguments: map[string]any{"kind": "config_update", "patch": map[string]any{"WORKER_MAX_OUTPUT_TOKENS": "100"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("config update failed: %v", res.Content)
	}
	if got := boundsOf(t); got["max_output_tokens"] != 100 {
		t.Fatalf("bounds after the update = %v, want 100", got)
	}
}
