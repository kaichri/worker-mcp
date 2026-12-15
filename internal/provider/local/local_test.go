package local

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

const testModel = "Qwen3.8-Flash-Next NVIDIA-NVFP4"

// stubEngine is a minimal OpenAI-compatible endpoint. It records every request
// so that a test can prove that one order means one catalog read and one chat.
type stubEngine struct {
	catalog    string
	chatStatus int
	chatBody   string
	chatDelay  time.Duration
	location   string

	mu       sync.Mutex
	probes   int
	chats    int
	lastBody []byte
	lastHead http.Header
}

func (s *stubEngine) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.probes++
		s.mu.Unlock()
		if s.catalog == "" {
			s.catalog = catalogJSON(testModel, "basalt", 262144)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, s.catalog)
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.chats++
		s.lastBody = body
		s.lastHead = r.Header.Clone()
		status, answer, delay := s.chatStatus, s.chatBody, s.chatDelay
		location := s.location
		s.mu.Unlock()
		if delay > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(delay):
			}
		}
		if location != "" {
			w.Header().Set("Location", location)
			w.WriteHeader(http.StatusFound)
			return
		}
		if status == 0 {
			status = http.StatusOK
		}
		if answer == "" {
			answer = answerJSON(testModel, "42")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	})
	return mux
}

func (s *stubEngine) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probes, s.chats
}

func (s *stubEngine) chatRequest() ([]byte, http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.lastBody...), s.lastHead.Clone()
}

func newStub(t *testing.T) (*stubEngine, string) {
	t.Helper()
	stub := &stubEngine{}
	server := httptest.NewServer(stub.handler())
	t.Cleanup(server.Close)
	return stub, server.URL + "/v1"
}

func catalogJSON(model, ownedBy string, contextTokens int) string {
	meta := ""
	if contextTokens > 0 {
		meta = `,"meta":{"n_ctx":` + itoa(contextTokens) + `}`
	}
	owned := ""
	if ownedBy != "" {
		owned = `,"owned_by":"` + ownedBy + `"`
	}
	return `{"object":"list","data":[{"id":"` + model + `","object":"model"` + owned + meta + `}]}`
}

func catalogJSONStatus(model, status string, asleep bool) string {
	return `{"data":[{"id":"` + model + `","object":"model","owned_by":"maya",` +
		`"status":{"value":"` + status + `"},"asleep":` + boolString(asleep) + `}]}`
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func itoa(v int) string {
	out, _ := json.Marshal(v)
	return string(out)
}

func answerJSON(model, content string) string {
	return `{"model":"` + model + `","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"` + content + `"}}],` +
		`"usage":{"prompt_tokens":31,"completion_tokens":4}}`
}

func newTestAdapter(t *testing.T, endpoint string, tweak func(*Config)) *Adapter {
	t.Helper()
	cfg := Config{
		BaseURL:       endpoint,
		Model:         testModel,
		ContextTokens: 262144,
		CallTimeout:   5 * time.Second,
		DialTimeout:   time.Second,
	}
	if tweak != nil {
		tweak(&cfg)
	}
	adapter, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return adapter
}

func request() provider.Request {
	return provider.Request{
		RequestID:       "local-1",
		Task:            "Add the numbers 2 and 3 and return only the sum.",
		ModelID:         testModel,
		MaxOutputTokens: 64,
		Format:          provider.FormatText,
	}
}

func TestRouteIsLocalAndBillsNothing(t *testing.T) {
	_, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	if adapter.Name() != "local" || adapter.Cloud() {
		t.Fatalf("route classification: name=%s cloud=%v", adapter.Name(), adapter.Cloud())
	}
	estimate, err := adapter.Estimate(request())
	if err != nil {
		t.Fatal(err)
	}
	if estimate.Credits != nil {
		t.Errorf("a local route must never reserve credits: %+v", estimate.Credits)
	}
	if estimate.BoundNanoUSD != 0 || estimate.ExpectedNanoUSD != 0 || !estimate.Verified {
		t.Errorf("a local route must reserve nothing and still be verified: %+v", estimate)
	}
	if !strings.Contains(estimate.Basis, "no metering") {
		t.Errorf("basis must say where the zero comes from: %s", estimate.Basis)
	}
}

func TestPreFlightConfirmsModelAndReportsNoMetering(t *testing.T) {
	stub, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	quota, err := adapter.Quota(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !quota.NoMetering || !quota.Verified {
		t.Errorf("expected an unverified-free route without metering: %+v", quota)
	}
	if quota.RemainingNano != nil || quota.RemainingNanoCredits != nil {
		t.Errorf("no amount is retrievable on this route: %+v", quota)
	}
	if probes, chats := stub.counts(); probes != 1 || chats != 0 {
		t.Errorf("pre-flight must only read the catalog: probes=%d chats=%d", probes, chats)
	}
}

func TestPreFlightRefusesModelThatIsNotServed(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON("glm-5.3-flash", "maya", 132096)
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Quota(context.Background())
	assertProviderError(t, err, provider.CodeModelMismatch, "model")
	if _, chats := stub.counts(); chats != 0 {
		t.Errorf("a refused pre-flight must not reach the engine: chats=%d", chats)
	}
}

func TestPreFlightRefusesEngineStatesThatCannotAnswer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		catalog string
	}{
		{"loading", catalogJSONStatus(testModel, "loading", false)},
		{"unloaded", catalogJSONStatus(testModel, "unloaded", false)},
		{"asleep", catalogJSONStatus(testModel, "loaded", true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub, endpoint := newStub(t)
			stub.catalog = tc.catalog
			adapter := newTestAdapter(t, endpoint, nil)
			_, err := adapter.Quota(context.Background())
			assertProviderError(t, err, provider.CodeUnavailable, "engine")
			if _, chats := stub.counts(); chats != 0 {
				t.Errorf("chats = %d, want 0", chats)
			}
		})
	}
}

func TestPreFlightRefusesCatalogWithoutAnswering(t *testing.T) {
	_, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) { cfg.BaseURL = endpoint + "/missing" })
	if _, err := adapter.Quota(context.Background()); err == nil {
		t.Fatal("a missing catalog route must refuse the order")
	}
}

func TestPreFlightRefusesConfiguredContextAboveTheReportedOne(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 4096)
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Quota(context.Background())
	assertProviderError(t, err, provider.CodeInvalidRequest, "config")
}

func TestPreFlightToleratesEngineWithoutStatusFields(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = `{"data":[{"id":"` + testModel + `"}]}`
	adapter := newTestAdapter(t, endpoint, nil)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatalf("a sparse catalog must not refuse the order: %v", err)
	}
	if name := adapter.runtimeName(); name != "" {
		t.Errorf("an unreported runtime must stay unknown, got %q", name)
	}
}

func TestInferSendsOneChatWithTheConfiguredIdentity(t *testing.T) {
	stub, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if result.Content != "42" || result.ActualModel != testModel {
		t.Errorf("unexpected answer: %+v", result)
	}
	if result.Subprovider != "basalt" {
		t.Errorf("runtime must come from the catalog, got %q", result.Subprovider)
	}
	if result.FinishReason != "stop" {
		t.Errorf("finish reason = %q", result.FinishReason)
	}
	if result.Usage.CostNanoUSD == nil || *result.Usage.CostNanoUSD != 0 {
		t.Errorf("a local answer must report a declared zero: %+v", result.Usage)
	}
	if result.Usage.CostSource != CostSource {
		t.Errorf("cost source = %q, want %q", result.Usage.CostSource, CostSource)
	}
	if result.Usage.InputTokens == nil || *result.Usage.InputTokens != 31 {
		t.Errorf("input tokens not taken from the answer: %+v", result.Usage)
	}
	if result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 4 {
		t.Errorf("output tokens not taken from the answer: %+v", result.Usage)
	}
	if probes, chats := stub.counts(); probes != 1 || chats != 1 {
		t.Errorf("one order means one catalog read and one chat: probes=%d chats=%d", probes, chats)
	}
	body, header := stub.chatRequest()
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("chat body is not json: %s", body)
	}
	if payload["model"] != testModel {
		t.Errorf("payload model = %v", payload["model"])
	}
	if payload["stream"] != false {
		t.Errorf("payload must not stream: %v", payload["stream"])
	}
	if payload["max_tokens"].(float64) != 64 {
		t.Errorf("payload max_tokens = %v", payload["max_tokens"])
	}
	if _, ok := payload["reasoning_effort"]; ok {
		t.Errorf("reasoning effort must stay absent when unconfigured: %v", payload["reasoning_effort"])
	}
	if header.Get("Authorization") != "" {
		t.Error("no credential is configured, so none may be sent")
	}
	if !strings.Contains(string(body), "Add the numbers 2 and 3") {
		t.Errorf("task missing from the request body: %s", body)
	}
}

func TestInferSendsReasoningEffortOnlyWhenConfigured(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON("glm-5.3-flash", "maya", 132096)
	stub.chatBody = answerJSON("glm-5.3-flash", "42")
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = "glm-5.3-flash"
		cfg.ContextTokens = 132096
		cfg.ReasoningEffort = "high"
	})
	_, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := stub.chatRequest()
	if !strings.Contains(string(body), `"reasoning_effort":"high"`) {
		t.Errorf("reasoning effort missing: %s", body)
	}
}

func TestInferCarriesTheContextAndTheJSONInstruction(t *testing.T) {
	stub, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	req := request()
	req.Context = "Only whole numbers are in scope."
	req.Format = provider.FormatJSON
	if _, err := adapter.Infer(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	body, _ := stub.chatRequest()
	text := string(body)
	if !strings.Contains(text, "Only whole numbers are in scope.") {
		t.Errorf("context missing from the body: %s", text)
	}
	if !strings.Contains(text, "Return one valid JSON value") {
		t.Errorf("json instruction missing from the body: %s", text)
	}
}

func TestInferRefusesAnOrderThatDoesNotFitTheContext(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = `{"data":[{"id":"` + testModel + `","object":"model"}]}`
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) { cfg.ContextTokens = 120 })
	_, err := adapter.Infer(context.Background(), request())
	assertProviderError(t, err, provider.CodeInvalidRequest, "context")
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Sent {
		t.Errorf("a refused order must be provably unsent: %v", err)
	}
	if _, chats := stub.counts(); chats != 0 {
		t.Errorf("the engine must not be reached: chats=%d", chats)
	}
	if adapter.Chats() != 0 {
		t.Errorf("chat counter = %d, want 0", adapter.Chats())
	}
}

func TestInferRefusesAnAnswerOfAnotherModel(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = answerJSON("some-other-model", "42")
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Infer(context.Background(), request())
	assertProviderError(t, err, provider.CodeModelMismatch, "model")
	assertZeroUsageAfterSend(t, err)
}

func TestInferRefusesAToolCallInTheAnswer(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"finish_reason":"tool_calls",` +
		`"message":{"content":null,"tool_calls":[{"id":"1","type":"function"}]}}]}`
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Infer(context.Background(), request())
	assertProviderError(t, err, provider.CodeUnexpectedAction, "engine")
	assertZeroUsageAfterSend(t, err)
}

func TestInferRefusesUnusableAnswers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		body   string
		code   string
		status int
	}{
		{"unreadable body", `{"model":`, provider.CodeInvalidResponse, http.StatusOK},
		{"error object", `{"model":"` + testModel + `","error":{"message":"bad"}}`,
			provider.CodeInvalidResponse, http.StatusOK},
		{"no choice", `{"model":"` + testModel + `","choices":[]}`, provider.CodeInvalidResponse, http.StatusOK},
		{"server error", `{}`, provider.CodeUnavailable, http.StatusInternalServerError},
		{"payload refused", `{}`, provider.CodeInvalidRequest, http.StatusBadRequest},
		{"redirect", ``, provider.CodeInvalidResponse, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub, endpoint := newStub(t)
			stub.chatBody = tc.body
			stub.chatStatus = tc.status
			if tc.name == "redirect" {
				stub.location = "http://127.0.0.1:9/v1/chat/completions"
			}
			adapter := newTestAdapter(t, endpoint, nil)
			_, err := adapter.Infer(context.Background(), request())
			assertProviderError(t, err, tc.code, "engine")
			assertZeroUsageAfterSend(t, err)
		})
	}
}

func TestInferDoesNotFollowARedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a redirect target was contacted")
	}))
	t.Cleanup(target.Close)
	stub, endpoint := newStub(t)
	stub.location = target.URL + "/v1/chat/completions"
	adapter := newTestAdapter(t, endpoint, nil)
	if _, err := adapter.Infer(context.Background(), request()); err == nil {
		t.Fatal("a redirect answer must be refused")
	}
}

func TestInferMapsEngineRefusalsToSentFailures(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatStatus = http.StatusTooManyRequests
	stub.chatBody = `{}`
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Infer(context.Background(), request())
	perr := mustProviderError(t, err)
	if perr.Code != provider.CodeRateLimited || !perr.Sent {
		t.Errorf("unexpected classification: %+v", perr)
	}
	assertZeroUsageAfterSend(t, err)
}

func TestInferReadsRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)
	adapter := newTestAdapter(t, server.URL+"/v1", nil)
	_, err := adapter.Infer(context.Background(), request())
	perr := mustProviderError(t, err)
	if perr.RetryAfter != 7*time.Second {
		t.Errorf("retry after = %v", perr.RetryAfter)
	}
}

func TestInferReportsAMissingChatRouteAsAmbiguousNotRetryable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	adapter := newTestAdapter(t, server.URL+"/v1", nil)
	_, err := adapter.Infer(context.Background(), request())
	perr := mustProviderError(t, err)
	if perr.Code != provider.CodeUnavailable || !perr.Sent || !perr.ResponseReceived {
		t.Errorf("an answered request is ambiguous, not unsent: %+v", perr)
	}
	if perr.Usage == nil || perr.Usage.CostNanoUSD == nil || *perr.Usage.CostNanoUSD != 0 {
		t.Errorf("the verified zero cost must be booked: %+v", perr.Usage)
	}
}

func TestInfer408IsReportedAsSentWithZeroCost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestTimeout)
	}))
	t.Cleanup(server.Close)
	adapter := newTestAdapter(t, server.URL+"/v1", nil)
	_, err := adapter.Infer(context.Background(), request())
	perr := mustProviderError(t, err)
	if !perr.Sent || !perr.ResponseReceived {
		t.Errorf("408 must be classified as sent: %+v", perr)
	}
	if perr.Usage == nil || perr.Usage.CostNanoUSD == nil || *perr.Usage.CostNanoUSD != 0 {
		t.Errorf("local 408 must carry the verified zero cost: %+v", perr.Usage)
	}
}

func TestInferStopsWithTheCallerAndReportsTheConsumedWork(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatDelay = 3 * time.Second
	adapter := newTestAdapter(t, endpoint, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := adapter.Infer(ctx, request())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("the order outlived its caller: %v", elapsed)
	}
	perr := mustProviderError(t, err)
	if perr.Code != provider.CodeCancelled && perr.Code != provider.CodeTimeout {
		t.Errorf("unexpected code: %+v", perr)
	}
	assertZeroUsageAfterSend(t, err)
}

func TestInferReportsATimeoutOfASlowEngine(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatDelay = 2 * time.Second
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) { cfg.CallTimeout = 200 * time.Millisecond })
	_, err := adapter.Infer(context.Background(), request())
	perr := mustProviderError(t, err)
	if perr.Code != provider.CodeTimeout {
		t.Errorf("unexpected code: %+v", perr)
	}
}

func TestInferRefusesAnOversizedAnswer(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = answerJSON(testModel, strings.Repeat("x", maxChatResponseBytes+10))
	adapter := newTestAdapter(t, endpoint, nil)
	_, err := adapter.Infer(context.Background(), request())
	assertProviderError(t, err, provider.CodeInvalidResponse, "engine")
}

func TestInferKeepsUnknownUsageUnknown(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"finish_reason":"length",` +
		`"message":{"content":"42"}}]}`
	adapter := newTestAdapter(t, endpoint, nil)
	result, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if result.Usage.InputTokens != nil || result.Usage.OutputTokens != nil {
		t.Errorf("an unreported amount must stay unknown: %+v", result.Usage)
	}
	if result.Usage.CostNanoUSD == nil {
		t.Error("the declared zero is not an unknown amount")
	}
	if result.FinishReason != "length" {
		t.Errorf("finish reason = %q", result.FinishReason)
	}
}

func TestNewRejectsUnusableEndpoints(t *testing.T) {
	for _, tc := range []struct{ name, endpoint string }{
		{"empty", ""},
		{"no scheme", "127.0.0.1:8080/v1"},
		{"other scheme", "ftp://127.0.0.1:8080/v1"},
		{"no port", "http://127.0.0.1/v1"},
		{"credentials", "http://user:pass@127.0.0.1:8080/v1"},
		{"query", "http://127.0.0.1:8080/v1?key=1"},
		{"fragment", "http://127.0.0.1:8080/v1#x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{BaseURL: tc.endpoint, Model: testModel, ContextTokens: 1024,
				CallTimeout: time.Second}
			if _, err := New(cfg); err == nil {
				t.Errorf("endpoint accepted: %q", tc.endpoint)
			}
		})
	}
}

func TestNewRejectsUnusableModelConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tweak func(*Config)
	}{
		{"no model", func(cfg *Config) { cfg.Model = "" }},
		{"no context", func(cfg *Config) { cfg.ContextTokens = 0 }},
		{"no call timeout", func(cfg *Config) { cfg.CallTimeout = 0 }},
		{"unknown effort", func(cfg *Config) { cfg.ReasoningEffort = "extreme" }},
		{"bad allowed network", func(cfg *Config) { cfg.AllowedNets = []string{"not-a-network"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{BaseURL: "http://127.0.0.1:8080/v1", Model: testModel, ContextTokens: 1024,
				CallTimeout: time.Second}
			tc.tweak(&cfg)
			if _, err := New(cfg); err == nil {
				t.Error("configuration accepted")
			}
		})
	}
}

func assertProviderError(t *testing.T, err error, code, scope string) {
	t.Helper()
	perr := mustProviderError(t, err)
	if perr.Code != code || perr.Scope != scope {
		t.Fatalf("got %s/%s, want %s/%s", perr.Code, perr.Scope, code, scope)
	}
}

func mustProviderError(t *testing.T, err error) *provider.Error {
	t.Helper()
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("error is not a provider error: %v", err)
	}
	return perr
}

// assertZeroUsageAfterSend checks the ledger claim of a failed local order: the
// call reached the endpoint and consumed no billable unit.
func assertZeroUsageAfterSend(t *testing.T, err error) {
	t.Helper()
	perr := mustProviderError(t, err)
	if !perr.Sent {
		t.Fatalf("failure must be marked as sent: %+v", perr)
	}
	if perr.Usage == nil || perr.Usage.CostNanoUSD == nil || *perr.Usage.CostNanoUSD != 0 {
		t.Fatalf("failed local call must report a declared zero: %+v", perr.Usage)
	}
	if perr.Usage.CostSource != CostSource {
		t.Errorf("cost source = %q, want %q", perr.Usage.CostSource, CostSource)
	}
}

// TestInferKeepsUsageWhenOnlyReasoningFits covers the real behaviour
// of a reasoning engine: it can spend the whole output budget on thinking tokens
// and answer with a null content. That is a truncation, not an answer.
func TestInferKeepsUsageWhenOnlyReasoningFits(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"index":0,"finish_reason":"length",` +
		`"message":{"role":"assistant","content":null,"reasoning_content":"We need"}}],` +
		`"usage":{"prompt_tokens":58,"completion_tokens":2}}`
	adapter := newTestAdapter(t, endpoint, nil)
	res, err := adapter.Infer(context.Background(), request())
	if err != nil || res.FinishReason != "length" || res.Content != "" ||
		res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != 2 {
		t.Fatalf("lost truncation or usage: %+v, %v", res, err)
	}
	if adapter.Chats() != 1 {
		t.Errorf("chats = %d, want exactly one attempt", adapter.Chats())
	}
}

// TestInferReturnsOnlyTheAnswerOfAReasoningEngine keeps the thinking text out of
// the result while the answer stays intact.
func TestInferReturnsOnlyTheAnswerOfAReasoningEngine(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"bereit","reasoning_content":"secret thinking"}}],` +
		`"usage":{"prompt_tokens":58,"completion_tokens":120}}`
	adapter := newTestAdapter(t, endpoint, nil)
	req := request()
	// The order allows the 120 reported tokens; only the reasoning text must
	// stay out of the answer.
	req.MaxOutputTokens = 128
	result, err := adapter.Infer(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Content != "bereit" {
		t.Errorf("content = %q, want only the answer", result.Content)
	}
	for _, statement := range result.Uncertainties {
		if strings.Contains(statement, "thinking") {
			t.Errorf("provider text leaked into a statement: %q", statement)
		}
	}
	if result.Usage.InputTokens == nil || *result.Usage.InputTokens != 58 ||
		result.Usage.OutputTokens == nil || *result.Usage.OutputTokens != 120 {
		t.Errorf("reported tokens must be carried: %+v", result.Usage)
	}
	if result.Usage.CostNanoUSD == nil || *result.Usage.CostNanoUSD != 0 {
		t.Errorf("a local order stays free even with reported tokens: %+v", result.Usage)
	}
}
func TestInferPhase2EffortOverrideAndReportedReasoning(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"finish_reason":"stop","message":{"content":"ok"}}],"usage":{"completion_tokens":9,"completion_tokens_details":{"reasoning_tokens":4}}}`
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.ReasoningEffort = "high"
		cfg.AllowedReasoningEfforts = []string{"none"}
	})
	req := request()
	req.MaxOutputTokens, req.ReasoningEffort = 16384, "none"
	res, err := adapter.Infer(context.Background(), req)
	if err != nil || res.Usage.ReasoningTokens == nil || *res.Usage.ReasoningTokens != 4 {
		t.Fatalf("provider usage was lost: %+v, %v", res.Usage, err)
	}
	body, _ := stub.chatRequest()
	if !strings.Contains(string(body), `"reasoning_effort":"none"`) || !strings.Contains(string(body), `"max_tokens":16384`) {
		t.Fatalf("incorrect provider payload: %s", body)
	}
	req.ReasoningEffort = "low"
	_, err = adapter.Infer(context.Background(), req)
	if perr := mustProviderError(t, err); perr.Sent || adapter.Chats() != 1 {
		t.Fatalf("unapproved override reached the engine: %+v", perr)
	}
}

// TestProbePicksTheLoadedAllowedModel covers the allowlist for endpoints that
// change engines: the probe picks the allowed model that the catalog reports
// as loaded, in the configured order, and the inference uses it.
func TestProbePicksTheLoadedAllowedModel(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = `{"data":[{"id":"basalt-8b","status":{"value":"unloaded"}},` +
		`{"id":"maya-12b","status":{"value":"loaded"}}]}`
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = ""
		cfg.Models = []string{"basalt-8b", "maya-12b"}
	})
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub.chatBody = answerJSON("maya-12b", "42")
	res, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	body, head := stub.chatRequest()
	_ = head
	if !strings.Contains(string(body), `"model":"maya-12b"`) {
		t.Fatalf("the inference did not use the loaded allowed model: %s", body)
	}
	if res.ActualModel != "maya-12b" {
		t.Fatalf("actual model = %q", res.ActualModel)
	}
}

// TestProbeFollowsAnEngineChange covers the engine swap on the same endpoint:
// after the catalog changes, the next probe chooses the new engine and the
// inference follows it without a new adapter.
func TestProbeFollowsAnEngineChange(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = ""
		cfg.Models = []string{testModel, "maya-12b"}
	})
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub.catalog = catalogJSON("maya-12b", "maya", 262144)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub.chatBody = answerJSON("maya-12b", "42")
	res, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if res.ActualModel != "maya-12b" {
		t.Fatalf("the adapter did not follow the engine change: %q", res.ActualModel)
	}
}

// TestInferRejectsAModelOutsideTheAllowlist is the negative engine-change
// test: an endpoint that answers with an unconfigured model is refused even
// though the allowlist contains other models.
func TestInferRejectsAModelOutsideTheAllowlist(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	stub.chatBody = answerJSON("intruder-9b", "42")
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Models = []string{testModel, "maya-12b"}
	})
	if _, err := adapter.Infer(context.Background(), request()); err == nil {
		t.Fatal("an unconfigured answer model was accepted")
	}
}

// TestCapabilitiesDeclareTheStopSemantics checks the capability contract of the
// local route: ambiguous stop by default, distinct on operator decision, and
// the limits from the configuration.
func TestCapabilitiesDeclareTheStopSemantics(t *testing.T) {
	_, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	caps := adapter.Capabilities()
	if caps.ReasonSemantics("stop") != provider.FinishAmbiguous {
		t.Fatalf("stop semantics = %q, want ambiguous by default", caps.ReasonSemantics("stop"))
	}
	if caps.ReasonSemantics("length") != provider.FinishDistinct {
		t.Fatalf("length semantics = %q", caps.ReasonSemantics("length"))
	}
	if caps.ContextTokens != 262144 || !caps.ReportsInputTokens || !caps.ReportsOutputTokens {
		t.Fatalf("limits and usage claims are wrong: %+v", caps)
	}
	if caps.SupportsEffort("high") || len(caps.ReasoningEfforts) != 0 {
		t.Fatalf("an unconfigured route must not claim efforts: %+v", caps.ReasoningEfforts)
	}

	distinct := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.StopSemantics = StopDistinct
		cfg.AllowedReasoningEfforts = []string{"low"}
	})
	if distinct.Capabilities().ReasonSemantics("stop") != provider.FinishDistinct {
		t.Fatal("declared distinct stop was not carried")
	}
	if !distinct.Capabilities().SupportsEffort("low") {
		t.Fatal("declared effort was not carried")
	}
}

// TestAllowlistRouteAdoptsTheSmallerReportedContext covers the model specific
// context bound: the chosen engine reports a smaller window than the route
// bound, the route adopts it instead of refusing, and an order that only fits
// the larger window is refused before anything is sent.
func TestAllowlistRouteAdoptsTheSmallerReportedContext(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = `{"data":[{"id":"maya-12b","object":"model","meta":{"n_ctx":132096}}]}`
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = ""
		cfg.Models = []string{"maya-12b"}
		cfg.ContextTokens = 262144
	})
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := adapter.Capabilities().ContextTokens; got != 132096 {
		t.Fatalf("capabilities context = %d, want the reported 132096", got)
	}
	req := request()
	req.MaxOutputTokens = 200000
	if _, err := adapter.Infer(context.Background(), req); err == nil {
		t.Fatal("an order beyond the reported window was accepted")
	}
	if adapter.Chats() != 0 {
		t.Fatalf("the refused order reached the endpoint: %d chats", adapter.Chats())
	}
	// The fixed model keeps the strict v0.0.5 refusal for a misconfigured bound.
	stub2, endpoint2 := newStub(t)
	stub2.catalog = catalogJSON(testModel, "basalt", 4096)
	fixed := newTestAdapter(t, endpoint2, func(cfg *Config) {
		cfg.ContextTokens = 262144
	})
	if _, err := fixed.Quota(context.Background()); err == nil {
		t.Fatal("a fixed model with an oversized bound was accepted")
	}
}

// TestEngineSwapBetweenProbeAndInfer covers the model change between the
// availability probe and the inference without a new probe: the request goes
// to the last chosen engine, and an answer from another allowed engine is
// accepted with its reported identity while a foreign model is refused.
func TestEngineSwapBetweenProbeAndInfer(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = ""
		cfg.Models = []string{testModel, "maya-12b"}
	})
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The engine swaps without a new probe.
	stub.catalog = catalogJSON("maya-12b", "maya", 262144)
	stub.chatBody = answerJSON("maya-12b", "42")
	res, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if res.ActualModel != "maya-12b" {
		t.Fatalf("actual model = %q, want the answering engine", res.ActualModel)
	}
	substituted := false
	for _, note := range res.Uncertainties {
		if strings.Contains(note, "another allowed model than requested") {
			substituted = true
		}
	}
	if !substituted {
		t.Fatalf("an engine substitution without new capability confirmation was not reported: %v", res.Uncertainties)
	}
	if !res.ModelSwitched {
		t.Fatal("the engine substitution did not mark the result as switched")
	}
	stub.chatBody = answerJSON("intruder-9b", "42")
	if _, err := adapter.Infer(context.Background(), request()); err == nil {
		t.Fatal("a foreign engine answer was accepted")
	}
}

// TestProbeSleepingEngineInvalidatesPreviousState covers the T6 state bug: a
// model that was loaded during an earlier probe must not survive a later probe
// that reports every allowed model asleep or unloaded.
func TestProbeSleepingEngineInvalidatesPreviousState(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	adapter := newTestAdapter(t, endpoint, nil)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if adapter.ChosenModel() != testModel || adapter.Runtime() != "basalt" || adapter.ProbedContext() != 262144 {
		t.Fatalf("probe state not published: model=%q runtime=%q context=%d",
			adapter.ChosenModel(), adapter.Runtime(), adapter.ProbedContext())
	}

	stub.catalog = catalogJSONStatus(testModel, "loaded", true)
	_, err := adapter.Quota(context.Background())
	assertProviderError(t, err, provider.CodeUnavailable, "engine")
	if adapter.ChosenModel() != "" || adapter.Runtime() != "" || adapter.ProbedContext() != 0 {
		t.Fatalf("sleeping engine kept a stale state: model=%q runtime=%q context=%d",
			adapter.ChosenModel(), adapter.Runtime(), adapter.ProbedContext())
	}
	if adapter.Capabilities().ContextTokens != adapter.cfg.ContextTokens {
		t.Fatalf("capabilities kept the stale probed context: %d", adapter.Capabilities().ContextTokens)
	}
}

// TestProbeClearsMissingMetadata covers the metadata half of T6: a later probe
// without runtime or context metadata clears the earlier values instead of
// combining metadata from different probes.
func TestProbeClearsMissingMetadata(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	adapter := newTestAdapter(t, endpoint, nil)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub.catalog = `{"data":[{"id":"` + testModel + `","object":"model"}]}`
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if adapter.ChosenModel() != testModel {
		t.Fatalf("chosen model = %q", adapter.ChosenModel())
	}
	if adapter.Runtime() != "" || adapter.ProbedContext() != 0 {
		t.Fatalf("missing metadata kept stale values: runtime=%q context=%d",
			adapter.Runtime(), adapter.ProbedContext())
	}
}

// TestProbeAllowlistReappliesModelContext covers A to B switching with a smaller
// window: the new model and its smaller bound are published together, and an
// order that only fits the old model is refused before sending.
func TestProbeAllowlistReappliesModelContext(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.catalog = catalogJSON(testModel, "basalt", 262144)
	adapter := newTestAdapter(t, endpoint, func(cfg *Config) {
		cfg.Model = ""
		cfg.Models = []string{testModel, "maya-12b"}
	})
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	stub.catalog = catalogJSON("maya-12b", "maya", 4096)
	if _, err := adapter.Quota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if adapter.ChosenModel() != "maya-12b" || adapter.Runtime() != "maya" ||
		adapter.ProbedContext() != 4096 || adapter.Capabilities().ContextTokens != 4096 {
		t.Fatalf("switched state is inconsistent: model=%q runtime=%q context=%d caps=%d",
			adapter.ChosenModel(), adapter.Runtime(), adapter.ProbedContext(), adapter.Capabilities().ContextTokens)
	}
	req := request()
	req.MaxOutputTokens = 4000
	if _, err := adapter.Infer(context.Background(), req); err == nil {
		t.Fatal("an order beyond the new model window was accepted")
	}
	if adapter.Chats() != 0 {
		t.Fatalf("refused order reached the endpoint: %d chats", adapter.Chats())
	}
}

// TestRouteConfirmsItsOutputBound keeps the route output bound a real
// capability: the adapter reports it, an order above it is refused before the
// wire and an order within it dispatches with its own cap.
func TestRouteConfirmsItsOutputBound(t *testing.T) {
	stub, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, func(c *Config) { c.MaxOutputTokens = 5 })
	caps := adapter.Capabilities()
	if caps.MaxOutputTokens != 5 {
		t.Fatalf("capabilities = %+v, want the configured output bound 5", caps)
	}
	for _, unknown := range caps.Unknown {
		if unknown == "max_output_tokens" {
			t.Fatalf("the output bound is claimed, the unknown list must not name it: %v", caps.Unknown)
		}
	}
	big := request()
	big.MaxOutputTokens = 12
	_, err := adapter.Infer(context.Background(), big)
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidRequest {
		t.Fatalf("err = %v, want an invalid request", err)
	}
	if perr.Sent {
		t.Fatalf("the refusal must be before the wire: %+v", perr)
	}
	if probes, chats := stub.counts(); chats != 0 {
		t.Fatalf("the endpoint received %d chat requests (probes %d)", chats, probes)
	}
	// A request that a route without a confirmed bound would accept stays
	// acceptible: the bound only exists when the configuration states it.
	plain := newTestAdapter(t, endpoint, nil)
	if caps := plain.Capabilities(); caps.MaxOutputTokens != 0 {
		t.Fatalf("unbounded route reports %d, want 0", caps.MaxOutputTokens)
	}
}

// TestEngineAnswerBeyondTheConfirmedLimitFails keeps the adapter from
// silently completing an engine answer that reports more output than the
// confirmed route limit allows. The reported tokens are booked with the
// failure instead of being presented as a complete answer.
func TestEngineAnswerBeyondTheConfirmedLimitFails(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"a very long answer"}}],` +
		`"usage":{"prompt_tokens":31,"completion_tokens":12}}`
	adapter := newTestAdapter(t, endpoint, func(c *Config) { c.MaxOutputTokens = 5 })
	small := request()
	small.MaxOutputTokens = 5
	res, err := adapter.Infer(context.Background(), small)
	if err == nil {
		t.Fatalf("an engine answer beyond the confirmed limit completed: %+v", res)
	}
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidResponse {
		t.Fatalf("err = %v, want an invalid response contract failure", err)
	}
	if perr.Usage == nil || perr.Usage.OutputTokens == nil || *perr.Usage.OutputTokens != 12 {
		t.Fatalf("the reported tokens must be booked with the failure: %+v", perr.Usage)
	}
	// The same engine answer is fine for a route without a confirmed bound.
	plain := newTestAdapter(t, endpoint, nil)
	if _, err := plain.Infer(context.Background(), request()); err != nil {
		t.Fatalf("an unbounded route must accept the answer: %v", err)
	}
}

// TestEngineAnswerBeyondTheOrderLimitFails covers the smaller order cap: the
// route declares a larger confirmed bound, the order asks for 5 tokens and the
// engine reports 12. The answer must fail with the reported tokens booked,
// exactly as for the route limit itself.
func TestEngineAnswerBeyondTheOrderLimitFails(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"a very long answer"}}],` +
		`"usage":{"prompt_tokens":31,"completion_tokens":12}}`
	adapter := newTestAdapter(t, endpoint, func(c *Config) { c.MaxOutputTokens = 2048 })
	small := request()
	small.MaxOutputTokens = 5
	res, err := adapter.Infer(context.Background(), small)
	if err == nil {
		t.Fatalf("an engine answer beyond the order limit completed: %+v", res)
	}
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidResponse {
		t.Fatalf("err = %v, want an invalid response contract failure", err)
	}
	if perr.Usage == nil || perr.Usage.OutputTokens == nil || *perr.Usage.OutputTokens != 12 {
		t.Fatalf("the reported tokens must be booked with the failure: %+v", perr.Usage)
	}
	if adapter.Chats() != 1 {
		t.Fatalf("chats = %d, want exactly one dispatch", adapter.Chats())
	}
}

// TestEngineReportedNegativeOutputTokensFail treats a negative token count as a
// contract violation: the answer never completes and the reported value stays
// attached to the failure.
func TestEngineReportedNegativeOutputTokensFail(t *testing.T) {
	stub, endpoint := newStub(t)
	stub.chatBody = `{"model":"` + testModel + `","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"42"}}],` +
		`"usage":{"prompt_tokens":31,"completion_tokens":-1}}`
	adapter := newTestAdapter(t, endpoint, func(c *Config) { c.MaxOutputTokens = 64 })
	res, err := adapter.Infer(context.Background(), request())
	if err == nil {
		t.Fatalf("a negative reported output count completed: %+v", res)
	}
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidResponse {
		t.Fatalf("err = %v, want an invalid response contract failure", err)
	}
	if perr.Usage == nil || perr.Usage.OutputTokens == nil || *perr.Usage.OutputTokens != -1 {
		t.Fatalf("the reported negative count must stay visible on the failure: %+v", perr.Usage)
	}
	if adapter.Chats() != 1 {
		t.Fatalf("chats = %d, want exactly one dispatch", adapter.Chats())
	}
}
