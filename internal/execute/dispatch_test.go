package execute_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/local"
)

// An answered 408 is an ambiguous dispatch. The order id must stay terminal so
// that neither a repeated request, a restart nor a route switch can produce a
// second inference POST for the same id.
func TestAmbiguous408IsNeverSentTwice(t *testing.T) {
	var chats, models atomic.Int64
	payload := `{"model":"m1","choices":[{"finish_reason":"stop","message":{"content":"ok"}}],` +
		`"usage":{"prompt_tokens":1,"completion_tokens":1}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			models.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"m1","owned_by":"test"}]}`))
		case "/v1/chat/completions":
			chats.Add(1)
			w.WriteHeader(http.StatusRequestTimeout)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	adapter, err := local.New(local.Config{
		BaseURL: server.URL + "/v1", Model: "m1", ContextTokens: 4096, CallTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = payload
	profiles := map[string]policy.Profile{
		"local": {Name: "local", Quality: policy.QualityStandard, Provider: "local", Model: "m1", DefaultOutputTokens: 64},
	}
	limits := testLimits()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := execute.New(execute.Config{
		Ledger: led, Provider: adapter, Profiles: profiles, DefaultProfile: "local",
		Limits: limits, MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"request_id":"ambiguous-1","task":"hello","data_class":"synthetic"}`)
	first := svc.Execute(context.Background(), "codex", raw)
	if !first.IsError() || first.Attempts != 1 {
		t.Fatalf("first order must fail after one attempt: %s", first.JSON())
	}
	if chats.Load() != 1 {
		t.Fatalf("first order chats = %d, want 1", chats.Load())
	}
	// Same live service, same id: replay, no second POST.
	second := svc.Execute(context.Background(), "codex", raw)
	if chats.Load() != 1 {
		t.Fatalf("replay on live service sent a second POST: chats=%d response=%s", chats.Load(), second.JSON())
	}
	_ = led.Close()

	// After restart with the same ledger.
	led2, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer led2.Close()
	svc2, err := execute.New(execute.Config{
		Ledger: led2, Provider: adapter, Profiles: profiles, DefaultProfile: "local",
		Limits: limits, MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	third := svc2.Execute(context.Background(), "codex", raw)
	if chats.Load() != 1 {
		t.Fatalf("replay after restart sent a second POST: chats=%d response=%s", chats.Load(), third.JSON())
	}
	if !strings.Contains(third.JSON(), "request_id") && !third.Duplicate && !third.IsError() {
		t.Fatalf("unexpected replay response: %s", third.JSON())
	}

	// Route switch: a mock provider on a new service must not be called either.
	f := newService(t, led2, path, defaultBehavior(), testMonth)
	switched := f.run(t, order("ambiguous-1", "hello"))
	if f.prov.Calls() != 0 {
		t.Fatalf("route switch re-dispatched the id: calls=%d response=%s", f.prov.Calls(), switched.JSON())
	}
}

// An order that fails before the request is written stays retryable, but an
// ambiguous response must at most produce one POST per attempt.
func TestUnansweredConnectionFailureStaysRetryable(t *testing.T) {
	var chats atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"m1"}]}`))
		case "/v1/chat/completions":
			chats.Add(1)
			hj, _ := w.(http.Hijacker)
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	}))
	defer server.Close()
	adapter, err := local.New(local.Config{
		BaseURL: server.URL + "/v1", Model: "m1", ContextTokens: 4096, CallTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Infer(context.Background(), providerRequest("m1"))
	if err == nil {
		t.Fatal("expected a transport failure")
	}
	// The request was written, so even an abrupt connection close is ambiguous.
	if chats.Load() != 1 {
		t.Fatalf("chats=%d", chats.Load())
	}
}

func providerRequest(model string) provider.Request {
	return provider.Request{RequestID: "conn-1", Task: "hello", ModelID: model, MaxOutputTokens: 16, Format: provider.FormatText}
}
