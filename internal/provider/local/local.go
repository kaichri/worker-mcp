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

// Config is one endpoint with one model or one allowlist of models. An
// endpoint that changes its engine over time declares every accepted model in
// Models; the probe picks the model that the catalog currently reports as
// loaded. A route with a single fixed model sets only Model.
type Config struct {
	BaseURL string
	// Model is the one fixed model of the route. Either Model or Models is
	// required; Model wins when both are set.
	Model string
	// Models is the allowlist for endpoints that change engines. The order is
	// the deterministic preference when several allowed models are loaded.
	Models        []string
	ContextTokens int
	// MaxOutputTokens is the largest output the route is confirmed to deliver,
	// exactly as the operator configured it. Zero means the bound is not
	// claimed: the selection treats the route as unconstrained and the adapter
	// forwards the order cap unchanged.
	MaxOutputTokens         int
	ReasoningEffort         string
	AllowedReasoningEfforts []string
	CallTimeout             time.Duration
	DialTimeout             time.Duration
	// StopSemantics declares the finish reason "stop": "distinct" means the
	// route proves a complete answer with it, "ambiguous" means the same
	// reason can also occur on budget exhaustion. Empty defaults to
	// "ambiguous", the conservative reading for engines like Basalt.
	StopSemantics string
	// AllowedNets adds networks to the local ranges. Only an operator decision
	// puts an endpoint outside them.
	AllowedNets []string
	// Resolve replaces the address lookup of a named endpoint. Tests use it; a
	// production configuration leaves it empty.
	Resolve func(context.Context, string) ([]string, error)
}

// Stop semantics values for Config.StopSemantics.
const (
	StopDistinct  = "distinct"
	StopAmbiguous = "ambiguous"
)

// probeState is the consistent result of one successful catalog probe: the
// chosen model, its runtime family and its reported context window. A missing
// catalog field clears the previous value instead of keeping a stale one.
type probeState struct {
	model         string
	runtime       string
	contextTokens int
}

// Adapter is the local provider implementation.
type Adapter struct {
	cfg    Config
	client *http.Client
	guard  *endpointGuard
	chats  atomic.Int64
	probes atomic.Int64
	// state is the last consistent probe result, or nil before the first probe
	// and after a failed one.
	state atomic.Pointer[probeState]
	// flexible reports the allowlist mode: the endpoint may change engines and
	// the route follows the catalog instead of pinning one model.
	flexible bool
}

// New validates the configuration and builds the adapter. No request is made.
func New(cfg Config) (*Adapter, error) {
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.Models = normalizeModels(cfg.Models)
	if cfg.Model == "" && len(cfg.Models) == 0 {
		return nil, errors.New("local: missing model id")
	}
	if cfg.Model != "" {
		// A fixed model is the strongest statement: the allowlist is exactly it.
		cfg.Models = []string{cfg.Model}
	}
	if cfg.ContextTokens < 1 {
		return nil, errors.New("local: context tokens must be positive")
	}
	if cfg.MaxOutputTokens < 0 {
		return nil, errors.New("local: output tokens must not be negative")
	}
	cfg.ReasoningEffort = strings.ToLower(strings.TrimSpace(cfg.ReasoningEffort))
	if cfg.ReasoningEffort != "" && !SupportsReasoningEffort(cfg.ReasoningEffort) {
		return nil, fmt.Errorf("local: unknown reasoning effort %q", cfg.ReasoningEffort)
	}
	switch cfg.StopSemantics {
	case "":
		cfg.StopSemantics = StopAmbiguous
	case StopDistinct, StopAmbiguous:
	default:
		return nil, fmt.Errorf("local: unknown stop semantics %q", cfg.StopSemantics)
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
	return &Adapter{cfg: cfg, client: client, guard: guard, flexible: cfg.Model == ""}, nil
}

// normalizeModels trims the allowlist and keeps the configured order.
func normalizeModels(in []string) []string {
	var out []string
	for _, m := range in {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

// allowed reports whether the model is on the allowlist of the route.
func (a *Adapter) allowed(model string) bool {
	return slices.Contains(a.cfg.Models, model)
}

// currentModel is the model the last successful probe reported loaded, or the
// first allowed model when no probe has run yet.
func (a *Adapter) currentModel() string {
	if state := a.state.Load(); state != nil && state.model != "" {
		return state.model
	}
	return a.cfg.Models[0]
}

// ChosenModel is the model the last successful probe reported loaded, or the
// empty string when no probe has run yet or the last probe failed.
func (a *Adapter) ChosenModel() string {
	if state := a.state.Load(); state != nil {
		return state.model
	}
	return ""
}

// Runtime is the runtime family the endpoint last reported, or the empty
// string when no probe has run yet or the probe reported none.
func (a *Adapter) Runtime() string {
	return a.runtimeName()
}

// ProbedContext is the context window the catalog reported for the chosen
// model, or 0 when no probe has run yet or the catalog reported none.
func (a *Adapter) ProbedContext() int {
	if state := a.state.Load(); state != nil {
		return state.contextTokens
	}
	return 0
}

// Capabilities is the route's statement of the generic provider contract. The
// claims are the adapter's: the endpoint reports no capability interface, so
// the limits come from the operator configuration and the semantics from the
// declared stop reading.
// effectiveContext is the context bound the route currently enforces: the
// smaller of the configured route bound and the window the catalog reported
// for the chosen model. The configured bound wins while nothing is probed.
func (a *Adapter) effectiveContext() int {
	context := a.cfg.ContextTokens
	if state := a.state.Load(); state != nil && state.contextTokens > 0 && state.contextTokens < context {
		context = state.contextTokens
	}
	return context
}

func (a *Adapter) Capabilities() provider.Capabilities {
	stop := provider.FinishDistinct
	if a.cfg.StopSemantics == StopAmbiguous {
		stop = provider.FinishAmbiguous
	}
	caps := provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{
			"stop":   stop,
			"length": provider.FinishDistinct,
		},
		ContextTokens:       a.effectiveContext(),
		MaxOutputTokens:     a.cfg.MaxOutputTokens,
		ReasoningEfforts:    slices.Clone(a.cfg.AllowedReasoningEfforts),
		ReportsInputTokens:  true,
		ReportsOutputTokens: true,
	}
	caps.Unknown = provider.UnknownList(caps)
	return caps
}

// ContextRequirement mirrors the pre-wire context guard of Infer: it
// serializes the same payload and adds the same template margin. It lets the
// pool ask this route itself whether an order fits, instead of approximating
// the serialized size from the raw task and context bytes.
func (a *Adapter) ContextRequirement(req provider.Request) (int, bool) {
	encoded, err := json.Marshal(a.payload(req, a.currentModel()))
	if err != nil {
		return 0, false
	}
	return len(encoded) + chatTemplateTokens + req.MaxOutputTokens, true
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
	if state := a.state.Load(); state != nil {
		return state.runtime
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
		if !a.flexible {
			return provider.QuotaState{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "config",
				Detail: "configured context exceeds the context the endpoint reports"}
		}
		// Allowlist mode: the chosen engine reports a smaller window than the
		// route bound. The smaller window binds the route from now on instead
		// of refusing it. A fixed model keeps the strict v0.0.5 refusal.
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
	// A probe invalidates the previous state immediately; only a complete,
	// successful catalog answer publishes a new consistent state.
	a.state.Store(nil)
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
	byID := make(map[string]*catalogEntry, len(entries))
	for i := range entries {
		byID[entries[i].ID] = &entries[i]
	}
	// The allowlist order is the deterministic preference when several allowed
	// engines are loaded at the same endpoint. A sleeping or unloaded entry is
	// never a usable choice and never becomes the chosen model.
	foundInCatalog := false
	var chosenID string
	var chosen *catalogEntry
	for _, model := range a.cfg.Models {
		entry, ok := byID[model]
		if !ok {
			continue
		}
		foundInCatalog = true
		if entry.Asleep != nil && *entry.Asleep {
			continue
		}
		if entry.Status != nil && unloadedStatuses[strings.ToLower(strings.TrimSpace(entry.Status.Value))] {
			continue
		}
		chosenID, chosen = model, entry
		break
	}
	if !foundInCatalog {
		return catalogInfo{}, &provider.Error{Code: provider.CodeModelMismatch, Scope: "model",
			Detail: "no configured model is in the catalog of the endpoint"}
	}
	if chosen == nil {
		// An allowed model is present but reports itself not loaded. That is a
		// stopped engine: the order ends before anything is transmitted.
		return catalogInfo{}, &provider.Error{Code: provider.CodeUnavailable, Scope: "engine",
			Detail: "endpoint reports no allowed model as loaded"}
	}
	info := catalogInfo{runtime: strings.TrimSpace(chosen.OwnedBy), contextTokens: chosen.smallestContext()}
	// Publish model, runtime and context together. Missing metadata is stored
	// as absent, never filled from an earlier probe.
	a.state.Store(&probeState{model: chosenID, runtime: info.runtime, contextTokens: info.contextTokens})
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

func (a *Adapter) payload(req provider.Request, model string) chatPayload {
	effort := req.ReasoningEffort
	if effort == "" {
		effort = a.cfg.ReasoningEffort
	}
	payload := chatPayload{
		Model: model,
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
	// A confirmed route bound is a real limit, not a soft hint: an order above
	// it never reaches the endpoint, exactly as the sibling cloud adapters
	// refuse an out-of-range output bound. The selection already excludes the
	// route for dynamic orders; this guard covers the pinned path.
	if a.cfg.MaxOutputTokens > 0 && req.MaxOutputTokens > a.cfg.MaxOutputTokens {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "output",
			Detail: "order exceeds the confirmed output limit of the route"}
	}
	requestedModel := a.currentModel()
	encoded, err := json.Marshal(a.payload(req, requestedModel))
	if err != nil {
		return provider.Result{}, internalError("payload")
	}
	needed := int64(len(encoded)) + chatTemplateTokens + int64(req.MaxOutputTokens)
	if needed > int64(a.effectiveContext()) {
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
		// The endpoint answered the request, so the dispatch is ambiguous even
		// though the route was missing. The reservation is booked with the
		// verified zero cost of this route and the order stays terminal.
		return provider.Result{}, withZeroUsage(&provider.Error{Code: provider.CodeUnavailable, Scope: "endpoint",
			Sent: true, ResponseReceived: true, Detail: "chat route missing"})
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
	if field := res.Usage.NegativeTokenField(); field != "" {
		return failure(provider.CodeInvalidResponse, "engine",
			"engine reported a negative "+field+" count")
	}
	// An engine that reports more output than the smaller of the order limit
	// and the confirmed route limit allows has broken the declared contract.
	// The answer stays a failure with its reported tokens booked; the result is
	// never presented as complete.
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
				"engine reported more output tokens than the order or route limit allows")
		}
	}
	choice := parsed.Choices[0]
	if len(choice.Message.ToolCalls) > 0 && string(choice.Message.ToolCalls) != "null" {
		return failure(provider.CodeUnexpectedAction, "engine", "tool call in response")
	}
	if !a.allowed(parsed.Model) {
		return failure(provider.CodeModelMismatch, "model", "endpoint answered with another model")
	}
	if parsed.Model != requestedModel {
		res.ModelSwitched = true
		res.Uncertainties = append(res.Uncertainties,
			"endpoint answered with another allowed model than requested; its capability bounds were not confirmed for this order")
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
