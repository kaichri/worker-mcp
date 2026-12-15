// Package provider defines the provider-independent inference contract.
package provider

import (
	"context"
	"encoding/json"
	"time"
)

const (
	FormatText = "text"
	FormatJSON = "json"
)

const (
	CodeAuthFailed       = "PROVIDER_AUTH_FAILED"
	CodeDenied           = "PROVIDER_DENIED"
	CodeBudgetBlocked    = "PROVIDER_BUDGET_BLOCKED"
	CodeRateLimited      = "PROVIDER_RATE_LIMITED"
	CodeUnavailable      = "PROVIDER_UNAVAILABLE"
	CodeInvalidResponse  = "PROVIDER_INVALID_RESPONSE"
	CodeInvalidRequest   = "PROVIDER_INVALID_REQUEST"
	CodeDuplicateRequest = "PROVIDER_DUPLICATE_REQUEST"
	CodeProtocolMismatch = "PROVIDER_PROTOCOL_MISMATCH"
	CodeModelMismatch    = "PROVIDER_MODEL_MISMATCH"
	CodeQuotaUnverified  = "PROVIDER_QUOTA_UNVERIFIED"
	CodeTimeout          = "PROVIDER_TIMEOUT"
	CodeCancelled        = "PROVIDER_CANCELLED"
	CodeUnexpectedAction = "PROVIDER_UNEXPECTED_ACTION"
	CodeInternal         = "PROVIDER_INTERNAL"
)

// Error is the normalized provider failure. Sent reports whether the request may
// have reached the provider, which decides whether a reservation stays bound.
// Usage carries consumption that the provider reported despite the failure, so
// that a substituted model or a blocked action is still booked.
type Error struct {
	Code  string
	Scope string
	Sent  bool
	// ResponseReceived separates transport evidence from Sent, which also
	// controls whether an uncharged provider refusal releases the reservation.
	ResponseReceived bool
	FinishReason     string
	RetryAfter       time.Duration
	Detail           string
	Usage            *Usage
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// Request is one inference order for a fixed model candidate.
type Request struct {
	// RequestID is the caller's unique id for this order. A provider that keeps
	// its own duplicate barrier uses it to refuse a second attempt.
	RequestID       string
	Task            string
	Context         string
	ModelID         string
	MaxOutputTokens int
	ReasoningEffort string
	Format          string
}

// CreditUsage reports consumption in the separate credit unit. USD and credits
// are never converted into each other. A nil Amount means unknown, never zero.
type CreditUsage struct {
	Amount     *int64
	Source     string
	Rounds     int
	Incomplete bool
	Reported   string
}

// Usage carries reported consumption. A nil field means unknown, never zero.
type Usage struct {
	InputTokens     *int64
	OutputTokens    *int64
	ReasoningTokens *int64
	CostNanoUSD     *int64
	CostSource      string
	Credits         *CreditUsage
}

// NegativeTokenField names the first token field that carries a negative
// count, or the empty string. A negative count is never a valid consumption
// and must not be presented as one.
func (u Usage) NegativeTokenField() string {
	switch {
	case u.InputTokens != nil && *u.InputTokens < 0:
		return "input_tokens"
	case u.OutputTokens != nil && *u.OutputTokens < 0:
		return "output_tokens"
	case u.ReasoningTokens != nil && *u.ReasoningTokens < 0:
		return "reasoning_tokens"
	}
	return ""
}

// ReportedReasoning accepts only a subset of a known total completion count.
func ReportedReasoning(total *int64, details json.RawMessage) *int64 {
	var breakdown struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	}
	if total == nil || len(details) == 0 || json.Unmarshal(details, &breakdown) != nil ||
		breakdown.Reasoning == nil || *breakdown.Reasoning < 0 || *breakdown.Reasoning > *total {
		return nil
	}
	return breakdown.Reasoning
}

// Result is the normalized provider answer, whose content may be incomplete or unusable.
type Result struct {
	Content      string
	ActualModel  string
	Subprovider  string
	Usage        Usage
	FinishReason string
	// ModelSwitched reports that the endpoint answered with another allowed
	// model than the probed and requested one. The route's capability bounds
	// and finish reason semantics were confirmed for the requested model
	// only, so the answering model's completion state stays unconfirmed.
	ModelSwitched bool
	// Uncertainties are fixed adapter statements about what stayed unknown or
	// unproven in this run. They never contain provider text.
	Uncertainties []string
}

// CreditEstimate is the reservation in the credit unit. Enforced is false when
// the provider cannot stop the order at the bound, so the bound is a local
// stop and not a guaranteed cost cap.
type CreditEstimate struct {
	Expected *int64
	Bound    int64
	Enforced bool
	Basis    string
}

// Estimate separates the expected value from the enforceable upper bound.
type Estimate struct {
	ExpectedNanoUSD int64
	BoundNanoUSD    int64
	Verified        bool
	Basis           string
	// Credits is set only by providers that bill in the credit unit. Such a
	// provider reports no USD bound and Verified is false.
	Credits *CreditEstimate
}

// QuotaState is the provider-side key state before a billable send.
type QuotaState struct {
	Verified      bool
	RemainingNano *int64
	BudgetNano    *int64
	ExpiresAt     time.Time
	ExpiryKnown   bool
	// NoMetering states that the route has no provider-side metering at all, so
	// no remaining amount is retrievable in any unit. The finite local limits
	// stay the only bound, and the gap is reported with every order. A route
	// that sets it must not bill: the reservation is zero by construction.
	NoMetering bool
	// RemainingNanoCredits is the remaining amount in the separate credit unit.
	// A nil value means that no quota information is retrievable.
	RemainingNanoCredits *int64
}

// Provider is the minimal adapter contract. Implementations must not retry,
// switch models or perform hidden model calls.
type Provider interface {
	Name() string
	Cloud() bool
	Estimate(req Request) (Estimate, error)
	Quota(ctx context.Context) (QuotaState, error)
	Infer(ctx context.Context, req Request) (Result, error)
}

// ContextSizer is implemented by providers whose context guard depends on the
// serialized request. ContextRequirement reports the token need of one order
// and whether the route enforces a bounded context at all, so that selection,
// precheck and status can use the same context bound the adapter enforces.
type ContextSizer interface {
	ContextRequirement(req Request) (tokens int, bounded bool)
}

// RouteInfo identifies the route an order was dispatched to. The model is the
// route's configured model, which an allowlist route may refine at probe time.
type RouteInfo struct {
	Route string
	Model string
}
