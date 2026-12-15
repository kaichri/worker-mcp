// Package openrouter implements the qualified direct HTTP adapter.
package openrouter

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"worker-mcp/internal/money"
	"worker-mcp/internal/provider"
)

const (
	defaultBaseURL  = "https://openrouter.ai/api/v1"
	maxResponseByte = 1 << 20
	// MinInputOverheadTokens covers the provider chat template and tokenizer
	// slack beyond the serialized request. Below it no bound is claimed.
	MinInputOverheadTokens = 32
	systemPrompt           = "You are a bounded inference worker. Answer the task directly and return only the requested result. " +
		"Do not ask questions, do not call tools and do not describe your reasoning."
	jsonSuffix = " Return one valid JSON value and nothing else."
)

// Config is the fixed, qualified route of the adapter.
type Config struct {
	BaseURL                string
	APIKey                 string
	Model                  string
	Subprovider            string
	PriceInputNanoPerMTok  int64
	PriceOutputNanoPerMTok int64
	PriceRequestNano       int64
	InputOverheadTokens    int
	ReasoningEffort        string
	ReasoningOutputBound   int
	// AllowedReasoningEfforts lists the effort levels an order may request.
	// An empty list keeps the route pinned to ReasoningEffort.
	AllowedReasoningEfforts []string
	// ContextTokens and MaxOutputTokens are operator-configured limits of the
	// route. Zero means unknown and is declared as an unclaimed capability,
	// never as an unlimited value.
	ContextTokens   int
	MaxOutputTokens int
	// DisableSubproviderVerification turns off the response check against the
	// configured subprovider. Verification is on by default: the response must
	// report the pinned subprovider, compared case-insensitively, because
	// OpenRouter reports a display name while the routing is pinned by slug.
	DisableSubproviderVerification bool
	CallTimeout                    time.Duration
	AllowInsecure                  bool
	Client                         *http.Client
}

// Adapter is the OpenRouter provider implementation.
type Adapter struct {
	cfg       Config
	client    *http.Client
	posts     atomic.Int64
	keyChecks atomic.Int64
}

// New validates the configuration and builds the adapter.
func New(cfg Config) (*Adapter, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("openrouter: missing api key")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, errors.New("openrouter: missing model id")
	}
	if strings.TrimSpace(cfg.Subprovider) == "" {
		return nil, errors.New("openrouter: a single subprovider is required")
	}
	if cfg.PriceInputNanoPerMTok < 0 || cfg.PriceOutputNanoPerMTok < 0 || cfg.PriceRequestNano < 0 {
		return nil, errors.New("openrouter: negative price")
	}
	if cfg.InputOverheadTokens < 0 {
		return nil, errors.New("openrouter: negative input overhead")
	}
	if cfg.ReasoningEffort != "" && cfg.ReasoningOutputBound <= 0 {
		return nil, errors.New("openrouter: reasoning needs an output bound")
	}
	for _, effort := range cfg.AllowedReasoningEfforts {
		if !validReasoningEffort(effort) {
			return nil, fmt.Errorf("openrouter: unknown reasoning effort %q", effort)
		}
	}
	if len(cfg.AllowedReasoningEfforts) > 0 && cfg.ReasoningOutputBound <= 0 {
		// The bound covers the reasoning tokens of every allowed level, so a
		// per-order effort without a bound would be an unenforceable cost cap.
		return nil, errors.New("openrouter: allowed reasoning efforts need an output bound")
	}
	if cfg.ContextTokens < 0 || cfg.MaxOutputTokens < 0 {
		return nil, errors.New("openrouter: negative capability claim")
	}
	if cfg.CallTimeout <= 0 {
		cfg.CallTimeout = 15 * time.Second
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("openrouter: invalid base url")
	}
	if parsed.Scheme != "https" && !(cfg.AllowInsecure && parsed.Scheme == "http") {
		return nil, errors.New("openrouter: base url must use https")
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	client := cfg.Client
	if client == nil {
		client = &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport: &http.Transport{
				Proxy:                 nil,
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: cfg.CallTimeout,
				MaxIdleConns:          2,
				IdleConnTimeout:       30 * time.Second,
				ForceAttemptHTTP2:     true,
			},
		}
	}
	return &Adapter{cfg: cfg, client: client}, nil
}

func (a *Adapter) Name() string { return "openrouter" }
func (a *Adapter) Cloud() bool  { return true }

// Capabilities is the route's statement of the generic provider contract. The
// finish reasons are OpenRouter's normalized values, which with
// require_parameters are reported as documented: "stop" means the model ended,
// "length" means the output limit was reached, and both are distinct. Every
// unclaimed capability is named in Unknown instead of implying a default.
func (a *Adapter) Capabilities() provider.Capabilities {
	caps := provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{
			"stop":   provider.FinishDistinct,
			"length": provider.FinishDistinct,
		},
		ContextTokens:    a.cfg.ContextTokens,
		MaxOutputTokens:  a.cfg.MaxOutputTokens,
		ReasoningEfforts: slices.Clone(a.cfg.AllowedReasoningEfforts),
	}
	caps.Unknown = provider.UnknownList(caps)
	return caps
}

// ContextRequirement mirrors the pre-wire context guard of Infer: serialized
// payload plus the configured input overhead, output bound and reasoning
// output bound. It lets the pool use the bound the adapter actually enforces.
func (a *Adapter) ContextRequirement(req provider.Request) (int, bool) {
	if a.cfg.ContextTokens <= 0 {
		return 0, false
	}
	encoded, err := json.Marshal(a.payload(req))
	if err != nil {
		return 0, false
	}
	return len(encoded) + a.cfg.InputOverheadTokens + req.MaxOutputTokens + a.cfg.ReasoningOutputBound, true
}

// validReasoningEffort lists the effort levels OpenRouter accepts on the
// reasoning parameter.
func validReasoningEffort(effort string) bool {
	switch effort {
	case "minimal", "low", "medium", "high":
		return true
	}
	return false
}

// effortFor resolves the effective effort of an order. A per-order effort must
// be on the configured allowlist; otherwise the pinned default applies.
func (a *Adapter) effortFor(req provider.Request) (string, *provider.Error) {
	if req.ReasoningEffort == "" {
		return a.cfg.ReasoningEffort, nil
	}
	if !slices.Contains(a.cfg.AllowedReasoningEfforts, req.ReasoningEffort) {
		return "", &provider.Error{Code: provider.CodeInvalidRequest, Scope: "reasoning_effort",
			Detail: "effort is not enabled for this route"}
	}
	return req.ReasoningEffort, nil
}

// Posts counts billable inference requests.
func (a *Adapter) Posts() int64 { return a.posts.Load() }

// KeyChecks counts key checks.
func (a *Adapter) KeyChecks() int64 { return a.keyChecks.Load() }

// Estimate returns the rough expectation and the enforced upper bound.
func (a *Adapter) Estimate(req provider.Request) (provider.Estimate, error) {
	encoded, err := json.Marshal(a.payload(req))
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "bound"}
	}
	boundInput := int64(len(encoded)) + int64(a.cfg.InputOverheadTokens)
	boundOutput := int64(req.MaxOutputTokens) + int64(a.cfg.ReasoningOutputBound)
	in, err := money.TokenCost(boundInput, a.cfg.PriceInputNanoPerMTok)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "bound"}
	}
	out, err := money.TokenCost(boundOutput, a.cfg.PriceOutputNanoPerMTok)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "bound"}
	}
	bound, err := money.Sum(in, out, a.cfg.PriceRequestNano)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "bound"}
	}
	expectedIn, err := money.TokenCost(boundInput/4+1, a.cfg.PriceInputNanoPerMTok)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "estimate"}
	}
	expectedOut, err := money.TokenCost(int64(req.MaxOutputTokens), a.cfg.PriceOutputNanoPerMTok)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "estimate"}
	}
	expected, err := money.Sum(expectedIn, expectedOut, a.cfg.PriceRequestNano)
	if err != nil {
		return provider.Estimate{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "estimate"}
	}
	verified := a.cfg.InputOverheadTokens >= MinInputOverheadTokens
	basis := "one POST, no retry, no fallback, max_completion_tokens and max_price enforce the configured prices; " +
		"input tokens are bounded by the serialized request bytes plus the configured overhead, which is a " +
		"reservation and not a guaranteed cost cap"
	if !verified {
		basis = "input overhead below the required minimum: no enforceable cost bound"
	}
	return provider.Estimate{
		ExpectedNanoUSD: expected,
		BoundNanoUSD:    bound,
		Verified:        verified,
		Basis:           basis,
	}, nil
}

type keyResponse struct {
	Data struct {
		Limit           *json.Number `json:"limit"`
		LimitRemaining  *json.Number `json:"limit_remaining"`
		IsManagementKey *bool        `json:"is_management_key"`
		ExpiresAt       *string      `json:"expires_at"`
		EffectiveBudget *struct {
			RemainingUSD *json.Number `json:"remaining_usd"`
		} `json:"effective_budget"`
	} `json:"data"`
}

// Quota reads the key state before a billable send.
func (a *Adapter) Quota(ctx context.Context) (provider.QuotaState, error) {
	a.keyChecks.Add(1)
	if err := ctx.Err(); err != nil {
		return provider.QuotaState{}, contextError(err)
	}
	status, header, body, perr := a.call(ctx, http.MethodGet, "key", nil)
	if perr != nil {
		return provider.QuotaState{}, perr
	}
	switch {
	case status == http.StatusUnauthorized:
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeAuthFailed, Scope: "key", Detail: "key rejected"}
	case status == http.StatusForbidden:
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeDenied, Scope: "key", Detail: "key denied"}
	case status == http.StatusTooManyRequests:
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeRateLimited, Scope: "key",
			RetryAfter: retryAfter(header), Detail: "key check throttled"}
	case status >= 500:
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "key", Detail: "key check failed"}
	case status != http.StatusOK:
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "key", Detail: "key check status"}
	}
	var parsed keyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "key", Detail: "key check body"}
	}
	state := provider.QuotaState{}
	if parsed.Data.IsManagementKey == nil || *parsed.Data.IsManagementKey {
		return state, &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "key", Detail: "not an inference key"}
	}
	if parsed.Data.Limit == nil || parsed.Data.LimitRemaining == nil {
		return state, &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "key", Detail: "no finite key limit"}
	}
	remaining, err := money.ParseUSDFloor(parsed.Data.LimitRemaining.String())
	if err != nil {
		return state, &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "key", Detail: "unreadable key limit"}
	}
	state.RemainingNano = &remaining
	if parsed.Data.EffectiveBudget != nil && parsed.Data.EffectiveBudget.RemainingUSD != nil {
		budget, err := money.ParseUSDFloor(parsed.Data.EffectiveBudget.RemainingUSD.String())
		if err != nil {
			return state, &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "key", Detail: "unreadable budget"}
		}
		state.BudgetNano = &budget
	}
	if parsed.Data.ExpiresAt != nil && *parsed.Data.ExpiresAt != "" {
		if t, err := time.Parse(time.RFC3339, *parsed.Data.ExpiresAt); err == nil {
			state.ExpiresAt = t.UTC()
			state.ExpiryKnown = true
			if !t.After(time.Now().Add(time.Minute)) {
				return state, &provider.Error{Code: provider.CodeQuotaUnverified, Scope: "key", Detail: "key expires too soon"}
			}
		}
	}
	state.Verified = true
	return state, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type reasoningPayload struct {
	Effort string `json:"effort"`
}

type maxPricePayload struct {
	Prompt     json.Number `json:"prompt"`
	Completion json.Number `json:"completion"`
	Request    json.Number `json:"request"`
}

type routingPayload struct {
	Only              []string        `json:"only"`
	AllowFallbacks    bool            `json:"allow_fallbacks"`
	RequireParameters bool            `json:"require_parameters"`
	DataCollection    string          `json:"data_collection"`
	ZDR               bool            `json:"zdr"`
	MaxPrice          maxPricePayload `json:"max_price"`
}

type chatPayload struct {
	Model               string            `json:"model"`
	Messages            []chatMessage     `json:"messages"`
	MaxCompletionTokens int               `json:"max_completion_tokens"`
	Stream              bool              `json:"stream"`
	Reasoning           *reasoningPayload `json:"reasoning,omitempty"`
	Provider            routingPayload    `json:"provider"`
}

type chatResponse struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Choices  []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content   *string         `json:"content"`
			ToolCalls json.RawMessage `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		Cost              *json.Number    `json:"cost"`
		PromptTokens      *int64          `json:"prompt_tokens"`
		CompletionTokens  *int64          `json:"completion_tokens"`
		CompletionDetails json.RawMessage `json:"completion_tokens_details"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

// payload builds the exact request body, so that the cost bound can be derived
// from the bytes that are actually transmitted.
func (a *Adapter) payload(req provider.Request) chatPayload {
	effort, _ := a.effortFor(req)
	payload := chatPayload{
		Model: a.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt + jsonHint(req.Format)},
			{Role: "user", Content: userContent(req)},
		},
		MaxCompletionTokens: req.MaxOutputTokens,
		Stream:              false,
		Provider: routingPayload{
			Only:              []string{a.cfg.Subprovider},
			AllowFallbacks:    false,
			RequireParameters: true,
			DataCollection:    "deny",
			ZDR:               true,
			MaxPrice: maxPricePayload{
				Prompt:     json.Number(money.FormatUSD(a.cfg.PriceInputNanoPerMTok)),
				Completion: json.Number(money.FormatUSD(a.cfg.PriceOutputNanoPerMTok)),
				Request:    json.Number(money.FormatUSD(a.cfg.PriceRequestNano)),
			},
		},
	}
	if effort != "" {
		payload.Reasoning = &reasoningPayload{Effort: effort}
	}
	return payload
}

// Infer performs exactly one non-streaming request without retry or fallback.
func (a *Adapter) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := ctx.Err(); err != nil {
		return provider.Result{}, contextError(err)
	}
	if _, perr := a.effortFor(req); perr != nil {
		return provider.Result{}, perr
	}
	if a.cfg.MaxOutputTokens > 0 && req.MaxOutputTokens > a.cfg.MaxOutputTokens {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "output",
			Detail: "order exceeds the configured output limit of the route"}
	}
	// The context bound is operator-configured. The input estimate is the
	// serialized request plus the overhead, which every tokenizer stays below,
	// so an order that passes here cannot overflow the window.
	if a.cfg.ContextTokens > 0 {
		encoded, err := json.Marshal(a.payload(req))
		if err != nil {
			return provider.Result{}, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "payload"}
		}
		needed := int64(len(encoded)) + int64(a.cfg.InputOverheadTokens) +
			int64(req.MaxOutputTokens) + int64(a.cfg.ReasoningOutputBound)
		if needed > int64(a.cfg.ContextTokens) {
			return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "context",
				Detail: "order does not fit the context window of the route"}
		}
	}
	a.posts.Add(1)
	payload := a.payload(req)

	status, header, body, perr := a.call(ctx, http.MethodPost, "chat/completions", payload)
	if perr != nil {
		return provider.Result{}, perr
	}
	// Any HTTP response proves the request reached the provider. The dispatch
	// is therefore always reported as sent; an error status with unknown
	// consumption keeps the reservation bound instead of releasing it for a
	// second attempt.
	switch {
	case status == http.StatusUnauthorized:
		return provider.Result{}, &provider.Error{Code: provider.CodeAuthFailed, Scope: "key", Sent: true, ResponseReceived: true, Detail: "key rejected"}
	case status == http.StatusPaymentRequired:
		return provider.Result{}, &provider.Error{Code: provider.CodeBudgetBlocked, Scope: "key", Sent: true, ResponseReceived: true, Detail: "key budget exhausted"}
	case status == http.StatusForbidden:
		return provider.Result{}, &provider.Error{Code: provider.CodeDenied, Scope: "model", Sent: true, ResponseReceived: true, Detail: "request denied"}
	case status == http.StatusTooManyRequests:
		return provider.Result{}, &provider.Error{Code: provider.CodeRateLimited, Scope: "model",
			Sent: true, ResponseReceived: true, RetryAfter: retryAfter(header), Detail: "rate limited"}
	case status >= 500:
		return provider.Result{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "provider", Sent: true,
			ResponseReceived: true, Detail: "server error after send"}
	case status != http.StatusOK:
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "provider", Sent: true, ResponseReceived: true,
			Detail: fmt.Sprintf("unexpected status %d", status)}
	}

	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "provider", Sent: true,
			ResponseReceived: true, Detail: "unreadable body"}
	}

	res := provider.Result{
		ActualModel: parsed.Model,
		Subprovider: parsed.Provider,
		Usage:       provider.Usage{CostSource: "unknown"},
	}
	if len(parsed.Choices) == 1 {
		choice := parsed.Choices[0]
		res.FinishReason = choice.FinishReason
		if choice.Message.Content != nil {
			res.Content = *choice.Message.Content
		}
	}
	failure := func(code, scope, detail string) (provider.Result, error) {
		return provider.Result{}, &provider.Error{Code: code, Scope: scope, Sent: true,
			ResponseReceived: true, FinishReason: res.FinishReason, Usage: &res.Usage, Detail: detail}
	}
	if parsed.Usage != nil {
		if parsed.Usage.PromptTokens != nil {
			res.Usage.InputTokens = parsed.Usage.PromptTokens
		}
		if parsed.Usage.CompletionTokens != nil {
			res.Usage.OutputTokens = parsed.Usage.CompletionTokens
		}
		res.Usage.ReasoningTokens = provider.ReportedReasoning(res.Usage.OutputTokens, parsed.Usage.CompletionDetails)
		if parsed.Usage.Cost != nil && parsed.Usage.Cost.String() != "" {
			cost, err := money.ParseUSD(parsed.Usage.Cost.String())
			if err != nil {
				return failure(provider.CodeInvalidResponse, "provider", "unreadable cost")
			}
			res.Usage.CostNanoUSD = &cost
			res.Usage.CostSource = "reported"
		}
	}
	if len(parsed.Error) > 0 && string(parsed.Error) != "null" {
		return failure(provider.CodeInvalidResponse, "provider", "error object in body")
	}
	if len(parsed.Choices) != 1 {
		return failure(provider.CodeInvalidResponse, "provider", "expected exactly one choice")
	}
	if field := res.Usage.NegativeTokenField(); field != "" {
		return failure(provider.CodeInvalidResponse, "engine",
			"provider reported a negative "+field+" count")
	}
	// The reported output count must fit the smaller of the order limit and the
	// confirmed route limit. A count over either bound is a contract violation:
	// the answer fails with its reported usage booked and is never presented as
	// complete.
	if res.Usage.OutputTokens != nil {
		limit := 0
		if req.MaxOutputTokens > 0 {
			limit = req.MaxOutputTokens
		}
		if a.cfg.MaxOutputTokens > 0 && (limit == 0 || a.cfg.MaxOutputTokens < limit) {
			limit = a.cfg.MaxOutputTokens
		}
		if limit > 0 && *res.Usage.OutputTokens > int64(limit) {
			return failure(provider.CodeInvalidResponse, "engine",
				"provider reported more output tokens than the order or route limit allows")
		}
	}
	if calls := parsed.Choices[0].Message.ToolCalls; len(calls) > 0 && string(calls) != "null" {
		return failure(provider.CodeInvalidResponse, "provider", "tool call in response")
	}
	if parsed.Model != a.cfg.Model {
		return failure(provider.CodeModelMismatch, "model", "provider returned another model")
	}
	// The routing pinned one subprovider by slug. The response reports the
	// same origin as a display name, so the comparison is case-insensitive; a
	// reported origin outside the pin means the requirements of the order were
	// not enforced, and the answer is refused.
	if !a.cfg.DisableSubproviderVerification {
		reported := strings.TrimSpace(parsed.Provider)
		if reported == "" {
			return failure(provider.CodeInvalidResponse, "subprovider", "response names no subprovider")
		}
		if normalizeOrigin(reported) != normalizeOrigin(a.cfg.Subprovider) {
			return failure(provider.CodeModelMismatch, "subprovider",
				"response was served by another subprovider than the configured one")
		}
	}
	return res, nil
}

// normalizeOrigin reduces a subprovider name to its letters and digits, so
// that the configured slug and the reported display name compare stably.
func normalizeOrigin(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (a *Adapter) call(ctx context.Context, method, path string, payload any) (int, http.Header, []byte, *provider.Error) {
	callCtx, cancel := context.WithTimeout(ctx, a.cfg.CallTimeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "payload"}
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(callCtx, method, a.cfg.BaseURL+"/"+path, body)
	if err != nil {
		return 0, nil, nil, &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: "request build"}
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, nil, transportError(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseByte+1))
	if err != nil {
		return resp.StatusCode, resp.Header, nil, &provider.Error{Code: provider.CodeUnavailable, Scope: "provider",
			Sent: true, Detail: "response read"}
	}
	if len(data) > maxResponseByte {
		return resp.StatusCode, resp.Header, nil, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "provider",
			Sent: true, Detail: "response too large"}
	}
	return resp.StatusCode, resp.Header, data, nil
}

func transportError(err error) *provider.Error {
	code := provider.CodeUnavailable
	sent := true
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code = provider.CodeTimeout
	case errors.Is(err, context.Canceled):
		code = provider.CodeCancelled
	}
	var dnsErr *net.DNSError
	var opErr *net.OpError
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &dnsErr) || errors.As(err, &certErr) || (errors.As(err, &opErr) && opErr.Op == "dial") {
		sent = false
	}
	return &provider.Error{Code: code, Scope: "provider", Sent: sent, Detail: "transport"}
}

func contextError(err error) *provider.Error {
	code := provider.CodeCancelled
	if errors.Is(err, context.DeadlineExceeded) {
		code = provider.CodeTimeout
	}
	return &provider.Error{Code: code, Scope: "request", Detail: "not sent"}
}

func retryAfter(header http.Header) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	var seconds int
	if _, err := fmt.Sscanf(value, "%d", &seconds); err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func jsonHint(format string) string {
	if format == provider.FormatJSON {
		return jsonSuffix
	}
	return ""
}

func userContent(req provider.Request) string {
	if req.Context == "" {
		return req.Task
	}
	return req.Task + "\n\nContext:\n" + req.Context
}
