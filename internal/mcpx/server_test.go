package mcpx_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/httpx"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/mcpx"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/mock"
)

const (
	execToken = "exec-token"
	readToken = "read-token"
)

type harness struct {
	url  string
	prov *mock.Provider
	led  *ledger.Ledger
}

func newHarness(t *testing.T) *harness { return newHarnessWith(t, 100, 10) }

func newHarnessWith(t *testing.T, transportLimit, orderLimit int) *harness {
	t.Helper()
	led, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })

	remaining := int64(5_000_000)
	prov := mock.New("mock", true, mock.Behavior{
		Content: "draft result", Model: "mock-model", Subprovider: "local",
		InputTokens: 120, OutputTokens: 80, CostNano: 200_000, HasUsage: true,
		BoundNano: 1_000_000, Verified: true,
		Quota: provider.QuotaState{Verified: true, RemainingNano: &remaining},
	})
	svc, err := execute.New(execute.Config{
		Ledger:   led,
		Provider: prov,
		Profiles: map[string]policy.Profile{
			"default": {Name: "default", Quality: policy.QualityStandard, Cloud: true,
				Provider: "mock", Model: "mock-model", DefaultOutputTokens: 256},
		},
		DefaultProfile: "default",
		Limits: policy.Limits{
			MaxTaskBytes: 2000, MaxContextBytes: 4000, MaxOutputTokens: 2048,
			DefaultTimeoutMS: 2000, MaxTimeoutMS: 10_000, RequestLimitNano: 5_000_000,
		},
		MonthLimitNano: 10_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(time.Hour)
	store, err := auth.NewStore([]auth.Entry{
		{Client: "codex", Hash: auth.HashToken(execToken), Scopes: []string{auth.ScopeExecute}, ExpiresAt: expires},
		{Client: "reader", Hash: auth.HashToken(readToken), Scopes: []string{auth.ScopeRead}, ExpiresAt: expires},
	})
	if err != nil {
		t.Fatal(err)
	}
	guard := &httpx.Guard{
		AllowedHosts:   map[string]bool{"127.0.0.1": true, "localhost": true},
		AllowedOrigins: map[string]bool{"https://app.example": true},
		Store:          store,
		Scopes:         []string{auth.ScopeExecute},
		Limiter:        httpx.NewLimiter(transportLimit, time.Minute),
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", guard.Wrap(mcpx.Handler(mcpx.Config{
		Service:            svc,
		Version:            "test",
		SessionTimeout:     time.Minute,
		MaxRequestBodyByte: 131_072,
		OrderLimiter:       httpx.NewLimiter(orderLimit, time.Minute),
	})))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &harness{url: srv.URL + "/mcp", prov: prov, led: led}
}

type authTransport struct {
	base  http.RoundTripper
	token string
}

func (a authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	if a.token != "" {
		clone.Header.Set("Authorization", "Bearer "+a.token)
	}
	return a.base.RoundTrip(clone)
}

func connect(t *testing.T, h *harness, token string) *mcp.ClientSession {
	t.Helper()
	session := openSession(t, h, token)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func openSession(t *testing.T, h *harness, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             h.url,
		HTTPClient:           &http.Client{Transport: authTransport{base: http.DefaultTransport, token: token}, Timeout: 10 * time.Second},
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	return session
}

func decodeResponse(t *testing.T, res *mcp.CallToolResult) execute.Response {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("expected one content item, got %d", len(res.Content))
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", res.Content[0])
	}
	var resp execute.Response
	if err := json.Unmarshal([]byte(text.Text), &resp); err != nil {
		t.Fatalf("tool answer is not JSON: %v (%q)", err, text.Text)
	}
	return resp
}

func TestToolsListAdvertisesOneCompactTool(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(tools.Tools))
	}
	tool := tools.Tools[0]
	if tool.Name != mcpx.ToolName {
		t.Errorf("tool name = %q", tool.Name)
	}
	if tool.Description == "" || len(tool.Description) > 900 {
		t.Errorf("description length = %d", len(tool.Description))
	}
	if tool.OutputSchema != nil {
		t.Error("an output schema would duplicate the answer and waste tokens")
	}
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("unexpected input schema type %T", tool.InputSchema)
	}
	if schema["type"] != "object" || schema["additionalProperties"] != false {
		t.Errorf("unexpected schema: %v", schema)
	}
	required, ok := schema["required"].([]any)
	if !ok || len(required) != 2 {
		t.Errorf("required = %v", schema["required"])
	}
}

func TestCallToolReturnsCompactResult(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: mcpx.ToolName,
		Arguments: map[string]any{
			"request_id":    "r-1",
			"task":          "draft a table driven test for money.TokenCost",
			"cloud_allowed": true,
			"data_class":    "synthetic",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool reported an error: %+v", res.Content)
	}
	resp := decodeResponse(t, res)
	if resp.Status != "ok" || resp.Result != "draft result" || resp.Model != "mock-model" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Usage == nil || resp.Usage.CostUSD != "0.0002" {
		t.Errorf("unexpected usage: %+v", resp.Usage)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if strings.Contains(text, "money.TokenCost") {
		t.Error("answer repeats the prompt")
	}
	if len(text) > 600 {
		t.Errorf("answer is %d bytes and therefore not compact", len(text))
	}
	if h.prov.Calls() != 1 {
		t.Errorf("provider calls = %d", h.prov.Calls())
	}
}

func TestCallToolReportsValidationAsToolError(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      mcpx.ToolName,
		Arguments: map[string]any{"request_id": "r-1", "cloud_allowed": true, "data_class": "synthetic"},
	})
	if err != nil {
		t.Fatalf("validation must be a tool error, not a protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError")
	}
	resp := decodeResponse(t, res)
	if resp.Error == nil || resp.Error.Code != policy.CodeValidation || resp.Error.Scope != "task" {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if h.prov.Calls() != 0 {
		t.Errorf("provider was contacted: %d", h.prov.Calls())
	}
}

func TestCallToolReplaysDuplicateWithoutSecondSend(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	args := map[string]any{"request_id": "r-1", "task": "t", "cloud_allowed": true, "data_class": "synthetic"}
	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolName, Arguments: args}); err != nil {
		t.Fatal(err)
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolName, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	resp := decodeResponse(t, res)
	if !resp.Duplicate || resp.Result != "draft result" {
		t.Fatalf("duplicate was not replayed: %+v", resp)
	}
	if h.prov.Calls() != 1 {
		t.Errorf("provider calls = %d, want 1", h.prov.Calls())
	}
}

func TestUnknownToolIsRejected(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "worker_spawn", Arguments: map[string]any{},
	}); err == nil {
		t.Fatal("unknown tool was accepted")
	}
}

func rawPost(t *testing.T, h *harness, token, host, origin string) *http.Response {
	t.Helper()
	body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
		`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`)
	req, err := http.NewRequest(http.MethodPost, h.url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestEndpointRejectsUnauthenticatedAndUnauthorisedCallers(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name   string
		token  string
		host   string
		origin string
		status int
	}{
		{"no token", "", "", "", http.StatusUnauthorized},
		{"wrong token", "nope", "", "", http.StatusUnauthorized},
		{"read scope only", readToken, "", "", http.StatusForbidden},
		{"foreign host", execToken, "evil.example", "", http.StatusForbidden},
		{"foreign origin", execToken, "", "https://evil.example", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := rawPost(t, h, tc.token, tc.host, tc.origin)
			if resp.StatusCode != tc.status {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.status)
			}
		})
	}
	if h.prov.Calls() != 0 {
		t.Errorf("provider was contacted: %d", h.prov.Calls())
	}
}

func TestEndpointRejectsNonPostMethods(t *testing.T) {
	h := newHarness(t)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req, err := http.NewRequest(method, h.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+execToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d", method, resp.StatusCode)
		}
		if resp.Header.Get("Allow") != http.MethodPost {
			t.Errorf("%s Allow = %q", method, resp.Header.Get("Allow"))
		}
	}
}

func TestTenConsecutiveSessionsEachRunAnOrder(t *testing.T) {
	h := newHarnessWith(t, 100, 10)
	for i := 0; i < 10; i++ {
		session := openSession(t, h, execToken)
		if _, err := session.ListTools(context.Background(), nil); err != nil {
			t.Fatalf("session %d: tools/list failed: %v", i, err)
		}
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name: mcpx.ToolName,
			Arguments: map[string]any{
				"request_id":    fmt.Sprintf("r-%d", i),
				"task":          "draft a table driven test",
				"cloud_allowed": true,
				"data_class":    "synthetic",
			},
		})
		if err != nil {
			t.Fatalf("session %d: tools/call failed: %v", i, err)
		}
		if res.IsError {
			t.Fatalf("session %d: tool error: %+v", i, res.Content)
		}
		if err := session.Close(); err != nil {
			t.Fatalf("session %d: close failed: %v", i, err)
		}
	}
	if h.prov.Calls() != 10 {
		t.Errorf("provider calls = %d, want 10", h.prov.Calls())
	}
	if n, err := h.led.CountRequests(context.Background()); err != nil || n != 10 {
		t.Errorf("requests = %d, err %v, want 10", n, err)
	}
}

func TestOrderLimitRejectsFurtherOrdersWithoutBilling(t *testing.T) {
	h := newHarnessWith(t, 100, 2)
	session := connect(t, h, execToken)
	for i := 0; i < 2; i++ {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name: mcpx.ToolName,
			Arguments: map[string]any{
				"request_id":    fmt.Sprintf("r-%d", i),
				"task":          "t",
				"cloud_allowed": true,
				"data_class":    "synthetic",
			},
		})
		if err != nil {
			t.Fatalf("order %d failed: %v", i, err)
		}
		if res.IsError {
			t.Fatalf("order %d was rejected: %+v", i, res.Content)
		}
	}
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      mcpx.ToolName,
		Arguments: map[string]any{"request_id": "r-3", "task": "t", "cloud_allowed": true, "data_class": "synthetic"},
	})
	if err != nil {
		t.Fatalf("the order limit must be a tool error, not a protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError")
	}
	resp := decodeResponse(t, res)
	if resp.Error == nil || resp.Error.Code != execute.CodeRateLimited {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	if resp.RetryAfterMS <= 0 {
		t.Error("missing retry_after_ms")
	}
	if h.prov.Calls() != 2 {
		t.Errorf("provider calls = %d, want 2", h.prov.Calls())
	}
	if n, err := h.led.CountRequests(context.Background()); err != nil || n != 2 {
		t.Errorf("a rejected order must not reserve: requests = %d, err %v, want 2", n, err)
	}
}

func TestTransportLimitReturns429WithRetryAfter(t *testing.T) {
	h := newHarnessWith(t, 2, 10)
	for i := 0; i < 2; i++ {
		if resp := rawPost(t, h, execToken, "", ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: status %d", i, resp.StatusCode)
		}
	}
	resp := rawPost(t, h, execToken, "", "")
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("missing Retry-After header")
	}
	if h.prov.Calls() != 0 {
		t.Errorf("provider was contacted: %d", h.prov.Calls())
	}
}

func TestEndpointRejectsOversizedBody(t *testing.T) {
	h := newHarness(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"raw","version":"1"},"padding":"` +
		strings.Repeat("a", 131_073) + `"}}`
	if len(body) <= 131_072 {
		t.Fatalf("test body is only %d bytes", len(body))
	}
	req, err := http.NewRequest(http.MethodPost, h.url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+execToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
	if h.prov.Calls() != 0 {
		t.Errorf("provider was contacted: %d", h.prov.Calls())
	}
}

func TestCallToolInvalidJSONIsAnMCPErrorWithUsage(t *testing.T) {
	h := newHarness(t)
	session := connect(t, h, execToken)
	args := map[string]any{"request_id": "bad-json", "task": "t", "cloud_allowed": true, "data_class": "synthetic", "format": "json"}
	for i := 0; i < 2; i++ {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: mcpx.ToolName, Arguments: args})
		if err != nil || !res.IsError {
			t.Fatalf("expected MCP tool error, got %v / %v", res, err)
		}
		resp := decodeResponse(t, res)
		if resp.FinishReason != "stop" || resp.ResultStatus != "invalid" || resp.Result != "" ||
			resp.Usage == nil || resp.Usage.CostUSD != "0.0002" || resp.Duplicate != (i == 1) {
			t.Fatalf("unexpected MCP response: %s", resp.JSON())
		}
	}
	if h.prov.Calls() != 1 {
		t.Fatal("duplicate called provider")
	}
}
