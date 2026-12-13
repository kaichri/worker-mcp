// Package local implements a generic OpenAI-compatible inference endpoint on
// the local network. One order is one model catalog read plus exactly one chat
// request, without retry, without fallback and without a model substitution.
package local

import (
	"bytes"
	"context"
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

	"worker-mcp/internal/provider"
)

const (
	// CostSource labels consumption on a route without metering. The zero is
	// declared by the configuration of the endpoint, not measured by a meter.
	CostSource = "local"

	maxChatResponseBytes = 1 << 20
	maxModelsBytes       = 256 << 10
	// chatTemplateTokens is the margin for the server-side chat template and
	// tokenizer slack. The input estimate counts one token per payload byte,
	// which every tokenizer stays below, so this margin cannot be undercut.
	chatTemplateTokens = 64

	systemPrompt = "You are a bounded inference worker. Answer the task directly and return only the requested result. " +
		"Do not ask questions, do not call tools and do not describe your reasoning."
	jsonSuffix = " Return one valid JSON value and nothing else."
)

// reasoningEfforts are the effort levels the adapter forwards. Any other value
// is a configuration typo and is refused at startup instead of reaching the
// engine.
func SupportsReasoningEffort(effort string) bool {
	return effort == "none" || effort == "max" || reasoningEfforts[effort]
}

var reasoningEfforts = map[string]bool{"minimal": true, "low": true, "medium": true, "high": true}

// unloadedStatuses are the catalog states that say the model cannot answer right
// now. An unknown state is not treated as a refusal; the chat request decides.
var unloadedStatuses = map[string]bool{
	"asleep": true, "error": true, "failed": true, "loading": true,
	"sleeping": true, "stopped": true, "unloaded": true, "unloading": true,
}

// Config is one static endpoint with one model. Several engines at the same
// time need several instances; a running adapter never switches its model.
type Config struct {
	BaseURL                 string
	Model                   string
	ContextTokens           int
	ReasoningEffort         string
	AllowedReasoningEfforts []string
	CallTimeout             time.Duration
	DialTimeout             time.Duration
	// AllowedNets adds networks to the local ranges. Only an operator decision
	// puts an endpoint outside them.
	AllowedNets []string
	// Resolve replaces the address lookup of a named endpoint. Tests use it; a
	// production configuration leaves it empty.
	Resolve func(context.Context, string) ([]string, error)
}

// Adapter is the local provider implementation.
type Adapter struct {
	cfg     Config
	client  *http.Client
	guard   *endpointGuard
	chats   atomic.Int64
	probes  atomic.Int64
	runtime atomic.Value // string, the runtime family the endpoint reported
}

// New validates the configuration and builds the adapter. No request is made.
func New(cfg Config) (*Adapter, error) {
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, errors.New("local: missing model id")
	}
	if cfg.ContextTokens < 1 {
		return nil, errors.New("local: context tokens must be positive")
	}
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.ReasoningEffort = strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort))
	if cfg.ReasoningEffort != "" && !SupportsReasoningEffort(cfg.ReasoningEffort) {
		return nil, fmt.Errorf("local: unknown reasoning effort %q", cfg.ReasoningEffort)
	}
	if cfg.CallTimeout <= 0 {
		return nil, errors.New("local: call timeout must be positive")
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 2 * time.Second
	}
	endpoint, err := parseEndpoint(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	cfg.BaseURL = strings.TrimRight(endpoint.String(), "/")
	guard, err := newGuard(endpoint, cfg.AllowedNets, cfg.DialTimeout, cfg.Resolve)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Transport: transportFor(guard, cfg.CallTimeout),
		// A redirect is never followed: the new target was never configured.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Adapter{cfg: cfg, client: client, guard: guard}, nil
}

// Name is the provider name used in the ledger.
func (a *Adapter) Name() string { return "local" }

// Cloud is false: this route keeps the order on the networks the operator
// configured and asks no cloud approval for it.
func (a *Adapter) Cloud() bool { return false }

// Chats counts chat requests that were put on the wire. An order refused before
// the request stays at zero, and every refusal says whether the request may
// have reached the endpoint.
func (a *Adapter) Chats() int64 { return a.chats.Load() }

// Probes counts model catalog reads.
func (a *Adapter) Probes() int64 { return a.probes.Load() }

// runtimeName is the runtime family the endpoint reported for the configured
// model, or the empty string when it reported none. The adapter never infers a
// runtime, a quantization or a version from the model id.
func (a *Adapter) runtimeName() string {
	if name, ok := a.runtime.Load().(string); ok {
		return name
	}
	return ""
}

// Estimate reports a verified zero. The endpoint has no metering, so neither
// USD nor credits are billed and nothing is reserved. The claim covers exactly
// the configured endpoint, which the guard keeps inside the local ranges unless
// the operator widened them.
func (a *Adapter) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{
		ExpectedNanoUSD: 0,
		BoundNanoUSD:    0,
		Verified:        true,
		Basis: "one model catalog read and one chat request per order, no retry, no fallback, no model " +
			"substitution; the endpoint reports no metering, so no USD and no credits are billed and " +
			"nothing is reserved",
	}, nil
}

// Quota is the pre-flight of the route: it reads the model catalog, which is the
// availability and identity signal where no quota interface exists. A failure
// here ends the order before anything is transmitted.
func (a *Adapter) Quota(ctx context.Context) (provider.QuotaState, error) {
	info, perr := a.probe(ctx)
	if perr != nil {
		return provider.QuotaState{}, perr
	}
	if info.contextTokens > 0 && a.cfg.ContextTokens > info.contextTokens {
		return provider.QuotaState{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "config",
			Detail: "configured context exceeds the context the endpoint reports"}
	}
	return provider.QuotaState{Verified: true, NoMetering: true}, nil
}

type catalogEntry struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
	Asleep  *bool  `json:"asleep"`
	Status  *struct {
		Value string `json:"value"`
	} `json:"status"`
	Meta *struct {
		NCTX                  *int64 `json:"n_ctx"`
		MaxContextSequence    *int64 `json:"max_context_sequence"`
		MaxPositionEmbeddings *int64 `json:"max_position_embeddings"`
	} `json:"meta"`
}

type catalogResponse struct {
	Data   []catalogEntry `json:"data"`
	Models []catalogEntry `json:"models"`
}

type catalogInfo struct {
	runtime       string
	contextTokens int
}

// smallestContext is the reported upper bound of the entry. Endpoints name the
// field differently, so the smallest positive value wins.
func (e catalogEntry) smallestContext() int {
	out := 0
	if e.Meta == nil {
		return 0
	}
	for _, value := range []*int64{e.Meta.NCTX, e.Meta.MaxContextSequence, e.Meta.MaxPositionEmbeddings} {
		if value == nil || *value < 1 {
			continue
		}
		if out == 0 || int(*value) < out {
			out = int(*value)
		}
	}
	return out
}

func (a *Adapter) probe(ctx context.Context) (catalogInfo, *provider.Error) {
	a.probes.Add(1)
	status, _, body, perr := a.do(ctx, http.MethodGet, "/models", nil, maxModelsBytes)
	failed := &provider.Error{Code: provider.CodeUnavailable, Scope: "engine", Detail: "model catalog failed"}
	switch {
	case perr != nil:
		return catalogInfo{}, perr
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		return catalogInfo{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "endpoint",
			Detail: "model catalog route missing"}
	case status == http.StatusUnauthorized:
		return catalogInfo{}, &provider.Error{Code: provider.CodeAuthFailed, Scope: "endpoint",
			Detail: "endpoint asked for a credential"}
	case status != http.StatusOK:
		return catalogInfo{}, failed
	}
	var parsed catalogResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return catalogInfo{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "engine",
			Detail: "model catalog unreadable"}
	}
	entries := parsed.Data
	if len(entries) == 0 {
		entries = parsed.Models
	}
	var found *catalogEntry
	for i := range entries {
		if entries[i].ID == a.cfg.Model {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		return catalogInfo{}, &provider.Error{Code: provider.CodeModelMismatch, Scope: "model",
			Detail: "configured model is not in the catalog of the endpoint"}
	}
	if found.Asleep != nil && *found.Asleep {
		return catalogInfo{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "engine",
			Detail: "endpoint reports the model asleep"}
	}
	if found.Status != nil && unloadedStatuses[strings.ToLower(strings.TrimSpace(found.Status.Value))] {
		return catalogInfo{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "engine",
			Detail: "endpoint reports the model as not loaded"}
	}
	info := catalogInfo{runtime: strings.TrimSpace(found.OwnedBy), contextTokens: found.smallestContext()}
	if info.runtime != "" {
		a.runtime.Store(info.runtime)
	}
	return info, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatPayload struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	MaxTokens       int           `json:"max_tokens"`
	Stream          bool          `json:"stream"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content *string `json:"content"`
			// Reasoning is checked for presence only. The thinking text never
			// enters a result or a statement.
			Reasoning json.RawMessage `json:"reasoning_content"`
			ToolCalls json.RawMessage `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens      *int64          `json:"prompt_tokens"`
		CompletionTokens  *int64          `json:"completion_tokens"`
		CompletionDetails json.RawMessage `json:"completion_tokens_details"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

func (a *Adapter) payload(req provider.Request) chatPayload {
	effort := req.ReasoningEffort
	if effort == "" {
		effort = a.cfg.ReasoningEffort
	}
	payload := chatPayload{
		Model: a.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt + jsonHint(req.Format)},
			{Role: "user", Content: userContent(req)},
		},
		MaxTokens:       req.MaxOutputTokens,
		Stream:          false,
		ReasoningEffort: effort,
	}
	return payload
}

// Infer performs exactly one non-streaming chat request. The input estimate is
// one token per payload byte, which is a strict upper bound for any tokenizer,
// so an order that passes the guard cannot overflow the context window.
func (a *Adapter) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := ctx.Err(); err != nil {
		return provider.Result{}, contextError(err)
	}
	if req.ReasoningEffort != "" && (!SupportsReasoningEffort(req.ReasoningEffort) ||
		!slices.Contains(a.cfg.AllowedReasoningEfforts, req.ReasoningEffort)) {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "reasoning_effort",
			Detail: "effort is not enabled for this route"}
	}
	encoded, err := json.Marshal(a.payload(req))
	if err != nil {
		return provider.Result{}, internalError("payload")
	}
	needed := int64(len(encoded)) + chatTemplateTokens + int64(req.MaxOutputTokens)
	if needed > int64(a.cfg.ContextTokens) {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "context",
			Detail: "order does not fit the context window of the endpoint"}
	}
	a.chats.Add(1)
	status, header, body, perr := a.do(ctx, http.MethodPost, "/chat/completions", encoded, maxChatResponseBytes)
	if perr != nil {
		return provider.Result{}, withZeroUsage(perr)
	}
	switch status {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeAuthFailed, Scope: "endpoint",
			Sent: true, ResponseReceived: true, Detail: "endpoint asked for a credential"})
	case http.StatusForbidden:
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeDenied, Scope: "endpoint",
			Sent: true, ResponseReceived: true, Detail: "endpoint refused the request"})
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		// The inference route is absent, so no inference happened and the order
		// stays retryable after the operator fixes the configuration.
		return provider.Result{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "endpoint",
			ResponseReceived: true, Detail: "chat route missing"}
	case http.StatusTooManyRequests:
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeRateLimited, Scope: "engine",
			Sent: true, ResponseReceived: true, RetryAfter: retryAfter(header), Detail: "endpoint busy"})
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeInvalidRequest, Scope: "engine",
			Sent: true, ResponseReceived: true, Detail: "endpoint refused the payload"})
	default:
		if status >= 500 {
			return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeUnavailable, Scope: "engine",
				Sent: true, ResponseReceived: true, Detail: "endpoint error after send"})
		}
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeInvalidResponse, Scope: "engine",
			Sent: true, ResponseReceived: true, Detail: fmt.Sprintf("unexpected status %d", status)})
	}

	var parsed chatResponse
	invalid := func(detail string) (provider.Result, error) {
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeInvalidResponse,
			Scope: "engine", Sent: true, ResponseReceived: true, Detail: detail})
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return invalid("unreadable body")
	}
	zero := int64(0)
	res := provider.Result{
		ActualModel: parsed.Model,
		Subprovider: a.runtimeName(),
		Usage:       provider.Usage{CostNanoUSD: &zero, CostSource: CostSource},
	}
	if statement := a.leaveStatement(); statement != "" {
		res.Uncertainties = append(res.Uncertainties, statement)
	}
	if parsed.Usage != nil {
		if parsed.Usage.PromptTokens != nil {
			res.Usage.InputTokens = parsed.Usage.PromptTokens
		}
		if parsed.Usage.CompletionTokens != nil {
			res.Usage.OutputTokens = parsed.Usage.CompletionTokens
		}
		res.Usage.ReasoningTokens = provider.ReportedReasoning(res.Usage.OutputTokens, parsed.Usage.CompletionDetails)
	}
	if len(parsed.Choices) == 1 {
		res.FinishReason = parsed.Choices[0].FinishReason
	}
	failure := func(code, scope, detail string) (provider.Result, error) {
		return provider.Result{}, &provider.Error{Code: code, Scope: scope, Sent: true,
			ResponseReceived: true, FinishReason: res.FinishReason, Usage: &res.Usage, Detail: detail}
	}
	if len(parsed.Error) > 0 && string(parsed.Error) != "null" {
		return failure(provider.CodeInvalidResponse, "engine", "error object in body")
	}
	if len(parsed.Choices) != 1 {
		return failure(provider.CodeInvalidResponse, "engine", "expected exactly one choice")
	}
	choice := parsed.Choices[0]
	if len(choice.Message.ToolCalls) > 0 && string(choice.Message.ToolCalls) != "null" {
		return failure(provider.CodeUnexpectedAction, "engine", "tool call in response")
	}
	if parsed.Model != a.cfg.Model {
		return failure(provider.CodeModelMismatch, "model", "endpoint answered with another model")
	}
	if choice.Message.Content != nil {
		res.Content = *choice.Message.Content
	}

	return res, nil
}

// do issues one request on the guarded transport. The body is already encoded,
// so the bytes that the cost and context guards counted are the bytes sent.
func (a *Adapter) do(ctx context.Context, method, path string, body []byte,
	maxBytes int64) (int, http.Header, []byte, *provider.Error) {
	callCtx, cancel := context.WithTimeout(ctx, a.cfg.CallTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(callCtx, method, a.cfg.BaseURL+path, reader)
	if err != nil {
		return 0, nil, nil, internalError("request build")
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(request)
	if err != nil {
		return 0, nil, nil, transportError(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return resp.StatusCode, resp.Header, nil, &provider.Error{Code: provider.CodeUnavailable, Scope: "engine",
			Sent: true, Detail: "response read"}
	}
	if int64(len(data)) > maxBytes {
		return resp.StatusCode, resp.Header, nil, &provider.Error{Code: provider.CodeInvalidResponse,
			Scope: "engine", Sent: true, Detail: "response too large"}
	}
	return resp.StatusCode, resp.Header, data, nil
}

// leaveStatement reports that the address which answered the order lay outside
// the local ranges. It is the only statement the adapter makes about where the
// order went; the operator config decides the ranges.
func (a *Adapter) leaveStatement() string {
	if a.guard.local() {
		return ""
	}
	return "endpoint is outside the local address ranges, the order left this machine"
}

// withZeroUsage states that the failed call consumed no billable unit. Without
// it the order would stay unresolved in the ledger for a route that bills
// nothing at all.
func withZeroUsage(perr *provider.Error) *provider.Error {
	if !perr.Sent {
		return perr
	}
	zero := int64(0)
	perr.Usage = &provider.Usage{CostNanoUSD: &zero, CostSource: CostSource}
	return perr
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
	var netErr net.Error
	if code == provider.CodeUnavailable && errors.As(err, &netErr) && netErr.Timeout() {
		code = provider.CodeTimeout
	}
	var dnsErr *net.DNSError
	var opErr *net.OpError
	switch {
	case errors.Is(err, refused):
		return &provider.Error{Code: provider.CodeDenied, Scope: "endpoint",
			Detail: "refused by the local policy of this route"}
	case errors.Is(err, unknownAddress), errors.As(err, &dnsErr):
		return &provider.Error{Code: provider.CodeUnavailable, Scope: "endpoint",
			Detail: "endpoint address unknown"}
	}
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		sent = false
	}
	return &provider.Error{Code: code, Scope: "engine", Sent: sent, Detail: "transport"}
}

func contextError(err error) *provider.Error {
	code := provider.CodeCancelled
	if errors.Is(err, context.DeadlineExceeded) {
		code = provider.CodeTimeout
	}
	return &provider.Error{Code: code, Scope: "request", Detail: "not sent"}
}

func internalError(detail string) *provider.Error {
	return &provider.Error{Code: provider.CodeInternal, Scope: "request", Detail: detail}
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

// parseEndpoint validates the one origin this adapter may ever talk to.
func parseEndpoint(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("local: missing endpoint url")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("local: endpoint url is unparsable")
	}
	switch parsed.Scheme {
	case "http", "https":
	default:
		return nil, errors.New("local: endpoint url must use http or https")
	}
	if parsed.Host == "" {
		return nil, errors.New("local: endpoint url has no host")
	}
	if parsed.User != nil {
		return nil, errors.New("local: endpoint url must not carry credentials")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "" {
		return nil, errors.New("local: endpoint url must not carry a query, a fragment or opaque data")
	}
	if _, port, err := net.SplitHostPort(parsed.Host); err != nil || port == "" {
		return nil, errors.New("local: endpoint url must carry an explicit port")
	}
	return parsed, nil
}
