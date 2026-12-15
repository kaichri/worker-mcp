package openrouter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

const (
	testModel       = "vendor/model"
	testSubprovider = "Azure"
	testInPrice     = int64(100_000_000) // 0.10 USD per million tokens
	testOutPrice    = int64(400_000_000) // 0.40 USD per million tokens
)

func newAdapter(t *testing.T, baseURL string, mutate func(*Config)) *Adapter {
	t.Helper()
	cfg := Config{
		BaseURL:                baseURL,
		APIKey:                 "test-key",
		Model:                  testModel,
		Subprovider:            testSubprovider,
		PriceInputNanoPerMTok:  testInPrice,
		PriceOutputNanoPerMTok: testOutPrice,
		InputOverheadTokens:    32,
		CallTimeout:            2 * time.Second,
		AllowInsecure:          true,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func testRequest() provider.Request {
	return provider.Request{
		Task:            "write a unit test",
		Context:         "package money",
		ModelID:         testModel,
		MaxOutputTokens: 100,
		Format:          provider.FormatText,
	}
}

func okBody() string {
	return `{"model":"vendor/model","provider":"Azure","choices":[{"finish_reason":"stop",
	 "message":{"content":"result text","tool_calls":null}}],
	 "usage":{"cost":0.0000048,"prompt_tokens":24,"completion_tokens":6}}`
}

func bodyWithCompletion(completion string) string {
	return `{"model":"vendor/model","provider":"Azure","choices":[{"finish_reason":"stop",` +
		`"message":{"content":"result text","tool_calls":null}}],` +
		`"usage":{"cost":0.000001,"prompt_tokens":24,"completion_tokens":` + completion + `}}`
}

func TestInferSendsOneQualifiedRequest(t *testing.T) {
	var posts, keyGets atomic.Int64
	var body map[string]any
	var auth, accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chat/completions":
			posts.Add(1)
			auth = r.Header.Get("Authorization")
			accept = r.Header.Get("Accept")
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, okBody())
		case "/key":
			keyGets.Add(1)
			_, _ = io.WriteString(w, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":1}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	a := newAdapter(t, srv.URL, nil)
	res, err := a.Infer(context.Background(), testRequest())
	if err != nil {
		t.Fatalf("infer failed: %v", err)
	}
	if posts.Load() != 1 {
		t.Errorf("posts = %d, want exactly 1", posts.Load())
	}
	if auth != "Bearer test-key" || accept != "application/json" {
		t.Errorf("unexpected headers: %q %q", auth, accept)
	}

	if body["model"] != testModel || body["stream"] != false {
		t.Errorf("unexpected model or stream: %v", body)
	}
	if body["max_completion_tokens"] != float64(100) {
		t.Errorf("unexpected max_completion_tokens: %v", body["max_completion_tokens"])
	}
	if _, ok := body["reasoning"]; ok {
		t.Error("reasoning must be omitted when it is not configured")
	}
	messages, ok := body["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("unexpected messages: %v", body["messages"])
	}
	system := messages[0].(map[string]any)
	user := messages[1].(map[string]any)
	if system["role"] != "system" || !strings.Contains(system["content"].(string), "bounded inference worker") {
		t.Errorf("unexpected system message: %v", system)
	}
	if user["role"] != "user" || !strings.Contains(user["content"].(string), "write a unit test") {
		t.Errorf("unexpected user message: %v", user)
	}

	routing, ok := body["provider"].(map[string]any)
	if !ok {
		t.Fatalf("missing provider routing: %v", body)
	}
	only, ok := routing["only"].([]any)
	if !ok || len(only) != 1 || only[0] != testSubprovider {
		t.Errorf("unexpected provider.only: %v", routing["only"])
	}
	if routing["allow_fallbacks"] != false {
		t.Errorf("allow_fallbacks = %v", routing["allow_fallbacks"])
	}
	if routing["require_parameters"] != true {
		t.Errorf("require_parameters = %v", routing["require_parameters"])
	}
	if routing["data_collection"] != "deny" {
		t.Errorf("data_collection = %v", routing["data_collection"])
	}
	if routing["zdr"] != true {
		t.Errorf("zdr = %v", routing["zdr"])
	}
	maxPrice, ok := routing["max_price"].(map[string]any)
	if !ok {
		t.Fatalf("missing max_price: %v", routing)
	}
	if maxPrice["prompt"] != 0.1 || maxPrice["completion"] != 0.4 || maxPrice["request"] != float64(0) {
		t.Errorf("unexpected max_price: %v", maxPrice)
	}

	if res.Content != "result text" || res.ActualModel != testModel || res.Subprovider != testSubprovider {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.FinishReason != "stop" {
		t.Errorf("finish reason = %q", res.FinishReason)
	}
	if res.Usage.CostNanoUSD == nil || *res.Usage.CostNanoUSD != 4800 || res.Usage.CostSource != "reported" {
		t.Errorf("unexpected cost: %+v", res.Usage)
	}
	if res.Usage.InputTokens == nil || *res.Usage.InputTokens != 24 {
		t.Errorf("unexpected input tokens: %+v", res.Usage)
	}
	if res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != 6 {
		t.Errorf("unexpected output tokens: %+v", res.Usage)
	}
	if a.Posts() != 1 || a.KeyChecks() != 0 {
		t.Errorf("counters: posts %d, key checks %d", a.Posts(), a.KeyChecks())
	}
}

func TestInferSendsReasoningWhenConfigured(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = io.WriteString(w, okBody())
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, func(c *Config) {
		c.ReasoningEffort = "low"
		c.ReasoningOutputBound = 256
	})
	if _, err := a.Infer(context.Background(), testRequest()); err != nil {
		t.Fatal(err)
	}
	reasoning, ok := body["reasoning"].(map[string]any)
	if !ok || reasoning["effort"] != "low" {
		t.Fatalf("unexpected reasoning payload: %v", body["reasoning"])
	}
}

func TestInferAddsJSONHintForJSONFormat(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = io.WriteString(w, okBody())
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	req := testRequest()
	req.Format = provider.FormatJSON
	if _, err := a.Infer(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	system := body["messages"].([]any)[0].(map[string]any)
	if !strings.Contains(system["content"].(string), "one valid JSON value") {
		t.Errorf("missing JSON hint: %v", system["content"])
	}
}

func TestInferReportsUnknownUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"model":"vendor/model","provider":"Azure",
		 "choices":[{"finish_reason":"length","message":{"content":"x"}}]}`)
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	res, err := a.Infer(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.CostNanoUSD != nil || res.Usage.InputTokens != nil || res.Usage.OutputTokens != nil {
		t.Errorf("absent usage must stay unknown: %+v", res.Usage)
	}
	if res.Usage.CostSource != "unknown" || res.FinishReason != "length" {
		t.Errorf("unexpected usage metadata: %+v", res)
	}
}

func TestInferMapsStatusCodes(t *testing.T) {
	cases := []struct {
		status int
		code   string
		sent   bool
	}{
		{http.StatusUnauthorized, provider.CodeAuthFailed, true},
		{http.StatusPaymentRequired, provider.CodeBudgetBlocked, true},
		{http.StatusForbidden, provider.CodeDenied, true},
		{http.StatusTooManyRequests, provider.CodeRateLimited, true},
		{http.StatusRequestTimeout, provider.CodeInvalidResponse, true},
		{http.StatusInternalServerError, provider.CodeUnavailable, true},
		{http.StatusBadGateway, provider.CodeUnavailable, true},
		{http.StatusTeapot, provider.CodeInvalidResponse, true},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()
			a := newAdapter(t, srv.URL, nil)
			_, err := a.Infer(context.Background(), testRequest())
			var perr *provider.Error
			if !asProviderError(err, &perr) {
				t.Fatalf("expected a provider error, got %v", err)
			}
			if perr.Code != tc.code || perr.Sent != tc.sent {
				t.Errorf("got %s sent=%t, want %s sent=%t", perr.Code, perr.Sent, tc.code, tc.sent)
			}
			if tc.status == http.StatusTooManyRequests && perr.RetryAfter != 7*time.Second {
				t.Errorf("Retry-After = %v", perr.RetryAfter)
			}
		})
	}
}

func TestInferRejectsUnusableResponses(t *testing.T) {
	cases := map[string]string{
		"invalid json":    `not json`,
		"error object":    `{"error":{"message":"upstream failed"}}`,
		"no choices":      `{"model":"vendor/model","choices":[]}`,
		"tool call":       `{"model":"vendor/model","choices":[{"finish_reason":"stop","message":{"content":"x","tool_calls":[{"id":"1"}]}}]}`,
		"other model":     `{"model":"vendor/other","choices":[{"finish_reason":"stop","message":{"content":"x"}}]}`,
		"unreadable cost": `{"model":"vendor/model","choices":[{"finish_reason":"stop","message":{"content":"x"}}],"usage":{"cost":"abc"}}`,
		"negative cost":   `{"model":"vendor/model","choices":[{"finish_reason":"stop","message":{"content":"x"}}],"usage":{"cost":-1}}`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, payload)
			}))
			defer srv.Close()
			a := newAdapter(t, srv.URL, nil)
			_, err := a.Infer(context.Background(), testRequest())
			var perr *provider.Error
			if !asProviderError(err, &perr) {
				t.Fatalf("expected a provider error, got %v", err)
			}
			if perr.Code != provider.CodeInvalidResponse && perr.Code != provider.CodeModelMismatch {
				t.Errorf("unexpected code %s", perr.Code)
			}
			if !perr.Sent {
				t.Error("a received response must count as sent")
			}
		})
	}
}

func TestInferDoesNotFollowRedirectsOrRetry(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Location", "https://elsewhere.example/chat/completions")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	if _, err := a.Infer(context.Background(), testRequest()); err == nil {
		t.Fatal("redirect was accepted")
	}
	if hits.Load() != 1 {
		t.Errorf("requests = %d, want 1", hits.Load())
	}
}

func TestInferTimesOutAfterSend(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer func() { close(release); srv.Close() }()
	a := newAdapter(t, srv.URL, func(c *Config) { c.CallTimeout = 60 * time.Millisecond })
	_, err := a.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !asProviderError(err, &perr) {
		t.Fatalf("expected a provider error, got %v", err)
	}
	if perr.Code != provider.CodeTimeout || !perr.Sent {
		t.Errorf("got %s sent=%t", perr.Code, perr.Sent)
	}
}

func TestInferReportsUnreachableProviderAsNotSent(t *testing.T) {
	a := newAdapter(t, "http://127.0.0.1:1", nil)
	_, err := a.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !asProviderError(err, &perr) {
		t.Fatalf("expected a provider error, got %v", err)
	}
	if perr.Sent {
		t.Error("a dial failure must not count as sent")
	}
}

func TestInferRespectsCancellation(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, okBody())
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := a.Infer(ctx, testRequest())
	var perr *provider.Error
	if !asProviderError(err, &perr) || perr.Code != provider.CodeCancelled {
		t.Fatalf("unexpected error: %v", err)
	}
	if hits.Load() != 0 {
		t.Errorf("cancelled request still reached the provider: %d", hits.Load())
	}
}

func TestInferRejectsOversizedResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"vendor/model","choices":[{"finish_reason":"stop","message":{"content":"`)
		chunk := strings.Repeat("a", 64*1024)
		for i := 0; i < 20; i++ {
			_, _ = io.WriteString(w, chunk)
		}
		_, _ = io.WriteString(w, `"}}]}`)
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	_, err := a.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !asProviderError(err, &perr) || perr.Code != provider.CodeInvalidResponse {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestQuotaVerifiesInferenceKey(t *testing.T) {
	expiry := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_, _ = io.WriteString(w, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":"1.2345678919",
		 "expires_at":"`+expiry+`","effective_budget":{"remaining_usd":"0.5"}}}`)
	}))
	defer srv.Close()
	a := newAdapter(t, srv.URL, nil)
	state, err := a.Quota(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || path != "/key" {
		t.Errorf("unexpected request: %s %s", method, path)
	}
	if !state.Verified || state.RemainingNano == nil || *state.RemainingNano != 1_234_567_891 {
		t.Errorf("unexpected remaining: %+v", state)
	}
	if state.BudgetNano == nil || *state.BudgetNano != 500_000_000 {
		t.Errorf("unexpected budget: %+v", state)
	}
	if !state.ExpiryKnown || state.ExpiresAt.IsZero() {
		t.Errorf("expiry not parsed: %+v", state)
	}
	if a.KeyChecks() != 1 {
		t.Errorf("key checks = %d", a.KeyChecks())
	}
}

func TestQuotaRejectsUnusableKeyStates(t *testing.T) {
	expired := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	cases := map[string]struct {
		status int
		body   string
		code   string
	}{
		"management key": {http.StatusOK, `{"data":{"is_management_key":true,"limit":5,"limit_remaining":1}}`, provider.CodeQuotaUnverified},
		"missing limits": {http.StatusOK, `{"data":{"is_management_key":false}}`, provider.CodeQuotaUnverified},
		"null limit":     {http.StatusOK, `{"data":{"is_management_key":false,"limit":null,"limit_remaining":null}}`, provider.CodeQuotaUnverified},
		"unreadable":     {http.StatusOK, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":1e9999999}}`, provider.CodeQuotaUnverified},
		"negative limit": {http.StatusOK, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":-1}}`, provider.CodeQuotaUnverified},
		"wrong type":     {http.StatusOK, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":"abc"}}`, provider.CodeInvalidResponse},
		"expired key":    {http.StatusOK, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":1,"expires_at":"` + expired + `"}}`, provider.CodeQuotaUnverified},
		"bad body":       {http.StatusOK, `nope`, provider.CodeInvalidResponse},
		"unauthorized":   {http.StatusUnauthorized, `{}`, provider.CodeAuthFailed},
		"forbidden":      {http.StatusForbidden, `{}`, provider.CodeDenied},
		"throttled":      {http.StatusTooManyRequests, `{}`, provider.CodeRateLimited},
		"server error":   {http.StatusInternalServerError, `{}`, provider.CodeUnavailable},
		"other status":   {http.StatusTeapot, `{}`, provider.CodeInvalidResponse},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			a := newAdapter(t, srv.URL, nil)
			state, err := a.Quota(context.Background())
			var perr *provider.Error
			if !asProviderError(err, &perr) {
				t.Fatalf("expected a provider error, got %v", err)
			}
			if perr.Code != tc.code {
				t.Errorf("code = %s, want %s", perr.Code, tc.code)
			}
			if state.Verified {
				t.Error("state must not be verified")
			}
		})
	}
}

func TestEstimateProducesEnforceableBound(t *testing.T) {
	a := newAdapter(t, "https://openrouter.ai/api/v1", func(c *Config) {
		c.ReasoningEffort = "low"
		c.ReasoningOutputBound = 200
		c.PriceRequestNano = 500
	})
	req := testRequest()
	est, err := a.Estimate(req)
	if err != nil {
		t.Fatal(err)
	}
	if !est.Verified {
		t.Fatal("estimate must be verified")
	}
	encoded, err := json.Marshal(a.payload(req))
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(encoded)) <= int64(len(req.Task)+len(req.Context)) {
		t.Error("the bound must cover the system prompt and the message framing as well")
	}
	inputTokens := int64(len(encoded)) + 32
	if est.BoundNanoUSD <= est.ExpectedNanoUSD {
		t.Errorf("bound %d must exceed the expectation %d", est.BoundNanoUSD, est.ExpectedNanoUSD)
	}
	// 0.10 USD per million input tokens and 0.40 USD per million output tokens.
	wantIn := ceilDiv(inputTokens*testInPrice, 1_000_000)
	wantOut := ceilDiv(int64(req.MaxOutputTokens+200)*testOutPrice, 1_000_000)
	if est.BoundNanoUSD != wantIn+wantOut+500 {
		t.Errorf("bound = %d, want %d", est.BoundNanoUSD, wantIn+wantOut+500)
	}
	if !strings.Contains(est.Basis, "not a guaranteed cost cap") {
		t.Errorf("the basis must not present the bound as a cost cap: %q", est.Basis)
	}
}

func TestEstimateRefusesUnenforceableBound(t *testing.T) {
	a := newAdapter(t, "https://openrouter.ai/api/v1", func(c *Config) { c.InputOverheadTokens = 0 })
	est, err := a.Estimate(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if est.Verified {
		t.Error("an estimate below the minimum input overhead must not be verified")
	}
	if !strings.Contains(est.Basis, "no enforceable cost bound") {
		t.Errorf("unexpected basis: %q", est.Basis)
	}
}

func TestNewValidatesConfiguration(t *testing.T) {
	base := Config{
		APIKey:                 "k",
		Model:                  "m",
		Subprovider:            "s",
		PriceInputNanoPerMTok:  1,
		PriceOutputNanoPerMTok: 1,
	}
	cases := map[string]func(*Config){
		"missing key":         func(c *Config) { c.APIKey = "" },
		"missing model":       func(c *Config) { c.Model = "" },
		"missing subprovider": func(c *Config) { c.Subprovider = "" },
		"negative price":      func(c *Config) { c.PriceInputNanoPerMTok = -1 },
		"negative overhead":   func(c *Config) { c.InputOverheadTokens = -1 },
		"reasoning unbound":   func(c *Config) { c.ReasoningEffort = "low" },
		"http base url":       func(c *Config) { c.BaseURL = "http://example.test" },
		"query in base url":   func(c *Config) { c.BaseURL = "https://example.test?x=1" },
		"invalid base url":    func(c *Config) { c.BaseURL = "://bad" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := base
			mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Error("invalid configuration was accepted")
			}
		})
	}
	if _, err := New(base); err != nil {
		t.Errorf("valid configuration rejected: %v", err)
	}
}

func TestDefaultsUseHTTPSAndSingleSubprovider(t *testing.T) {
	a, err := New(Config{
		APIKey:                 "k",
		Model:                  "m",
		Subprovider:            "s",
		PriceInputNanoPerMTok:  1,
		PriceOutputNanoPerMTok: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.cfg.BaseURL != defaultBaseURL || a.cfg.CallTimeout != 15*time.Second {
		t.Errorf("unexpected defaults: %q %v", a.cfg.BaseURL, a.cfg.CallTimeout)
	}
	if !a.Cloud() || a.Name() != "openrouter" {
		t.Errorf("unexpected identity: %s cloud=%t", a.Name(), a.Cloud())
	}
}

func asProviderError(err error, target **provider.Error) bool {
	if err == nil {
		return false
	}
	perr, ok := err.(*provider.Error)
	if !ok {
		return false
	}
	*target = perr
	return true
}

func ceilDiv(a, b int64) int64 {
	return (a + b - 1) / b
}

func TestInferPreservesTruncationAndUsageWithoutContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"model":"vendor/model","provider":"Azure","choices":[{"finish_reason":"length","message":{"content":null}}],"usage":{"completion_tokens":12,"cost":0.001}}`)
	}))
	defer srv.Close()
	res, err := newAdapter(t, srv.URL, nil).Infer(context.Background(), testRequest())
	if err != nil || res.FinishReason != "length" || res.Content != "" ||
		res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != 12 ||
		res.Usage.CostNanoUSD == nil || *res.Usage.CostNanoUSD != 1_000_000 {
		t.Fatalf("lost completion or billing evidence: %+v, %v", res, err)
	}
}

// TestEngineAnswerBeyondTheRouteOrOrderLimitFails covers W-P2-14(i): after the
// dispatch, the reported output tokens must fit both the order limit and the
// confirmed route limit. A reported count over either bound, or a negative
// count, is a contract violation: the answer fails with its reported tokens and
// finish reason attached and exactly one POST was sent.
func TestEngineAnswerBeyondTheRouteOrOrderLimitFails(t *testing.T) {
	cases := []struct {
		name       string
		routeLimit int
		orderLimit int
		completion string
		wantOutput int64
	}{
		{"route limit", 5, 5, "12", 12},
		{"order limit", 2048, 5, "12", 12},
		{"negative count", 64, 64, "-1", -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var posts atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				_, _ = io.WriteString(w, bodyWithCompletion(tc.completion))
			}))
			defer srv.Close()
			a := newAdapter(t, srv.URL, func(c *Config) { c.MaxOutputTokens = tc.routeLimit })
			req := testRequest()
			req.MaxOutputTokens = tc.orderLimit
			res, err := a.Infer(context.Background(), req)
			if err == nil {
				t.Fatalf("an engine answer beyond the output limit completed: %+v", res)
			}
			var perr *provider.Error
			if !asProviderError(err, &perr) || perr.Code != provider.CodeInvalidResponse || perr.Scope != "engine" {
				t.Fatalf("err = %v, want an invalid response contract failure", err)
			}
			if !perr.Sent || !perr.ResponseReceived {
				t.Fatalf("a received response must count as sent and received: %+v", perr)
			}
			if perr.Usage == nil || perr.Usage.OutputTokens == nil || *perr.Usage.OutputTokens != tc.wantOutput {
				t.Fatalf("the reported tokens must be booked with the failure: %+v", perr.Usage)
			}
			if perr.FinishReason != "stop" {
				t.Errorf("finish reason = %q, want stop", perr.FinishReason)
			}
			if posts.Load() != 1 || a.Posts() != 1 {
				t.Fatalf("posts = %d/%d, want exactly one dispatch", posts.Load(), a.Posts())
			}
		})
	}
}
