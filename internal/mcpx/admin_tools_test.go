package mcpx_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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

// mcpEndpoint is one served MCP endpoint.
type mcpEndpoint struct{ url string }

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
	adminExecToken  = "exec-token"
	adminReadToken  = "read-token"
	adminWriteToken = "write-token"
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
		Scopes:         []string{auth.ScopeExecute, auth.ScopeAdminRead, auth.ScopeAdminWrite},
		Limiter:        httpx.NewLimiter(1000, time.Minute),
	}
	mux := httpMux(guard, svc, adminSvc)
	srv := newTestServer(t, mux)
	return &mcpEndpoint{url: srv.URL + "/mcp"}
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
		{adminExecToken, mcpx.ToolProviderUpdate, "FORBIDDEN",
			map[string]any{"patch": map[string]any{"WORKER_PROFILE_QUALITY": "high"}}},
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
