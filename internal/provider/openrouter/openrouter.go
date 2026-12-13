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
	CallTimeout            time.Duration
	AllowInsecure          bool
	Client                 *http.Client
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
	if a.cfg.ReasoningEffort != "" {
		payload.Reasoning = &reasoningPayload{Effort: a.cfg.ReasoningEffort}
	}
	return payload
}

// Infer performs exactly one non-streaming request without retry or fallback.
func (a *Adapter) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := ctx.Err(); err != nil {
		return provider.Result{}, contextError(err)
	}
	a.posts.Add(1)
	payload := a.payload(req)

	status, header, body, perr := a.call(ctx, http.MethodPost, "chat/completions", payload)
	if perr != nil {
		return provider.Result{}, perr
	}
	switch {
	case status == http.StatusUnauthorized:
		return provider.Result{}, &provider.Error{Code: provider.CodeAuthFailed, Scope: "key", ResponseReceived: true, Detail: "key rejected"}
	case status == http.StatusPaymentRequired:
		return provider.Result{}, &provider.Error{Code: provider.CodeBudgetBlocked, Scope: "key", ResponseReceived: true, Detail: "key budget exhausted"}
	case status == http.StatusForbidden:
		return provider.Result{}, &provider.Error{Code: provider.CodeDenied, Scope: "model", ResponseReceived: true, Detail: "request denied"}
	case status == http.StatusTooManyRequests:
		return provider.Result{}, &provider.Error{Code: provider.CodeRateLimited, Scope: "model",
			ResponseReceived: true, RetryAfter: retryAfter(header), Detail: "rate limited"}
	case status >= 500:
		return provider.Result{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "provider", Sent: true,
			ResponseReceived: true, Detail: "server error after send"}
	case status != http.StatusOK:
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "provider", ResponseReceived: true,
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
	if calls := parsed.Choices[0].Message.ToolCalls; len(calls) > 0 && string(calls) != "null" {
		return failure(provider.CodeInvalidResponse, "provider", "tool call in response")
	}
	if parsed.Model != a.cfg.Model {
		return failure(provider.CodeModelMismatch, "model", "provider returned another model")
	}
	return res, nil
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
