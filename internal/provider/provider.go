// Package provider defines the provider-independent inference contract.
package provider

import (
	"context"
	"time"
)

const (
	FormatText = "text"
	FormatJSON = "json"
)

const (
	CodeAuthFailed      = "PROVIDER_AUTH_FAILED"
	CodeDenied          = "PROVIDER_DENIED"
	CodeBudgetBlocked   = "PROVIDER_BUDGET_BLOCKED"
	CodeRateLimited     = "PROVIDER_RATE_LIMITED"
	CodeUnavailable     = "PROVIDER_UNAVAILABLE"
	CodeInvalidResponse = "PROVIDER_INVALID_RESPONSE"
	CodeModelMismatch   = "PROVIDER_MODEL_MISMATCH"
	CodeQuotaUnverified = "PROVIDER_QUOTA_UNVERIFIED"
	CodeTimeout         = "PROVIDER_TIMEOUT"
	CodeCancelled       = "PROVIDER_CANCELLED"
	CodeInternal        = "PROVIDER_INTERNAL"
)

// Error is the normalized provider failure. Sent reports whether the request may
// have reached the provider, which decides whether a reservation stays bound.
type Error struct {
	Code       string
	Scope      string
	Sent       bool
	RetryAfter time.Duration
	Detail     string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// Request is one inference order for a fixed model candidate.
type Request struct {
	Task            string
	Context         string
	ModelID         string
	MaxOutputTokens int
	ReasoningEffort string
	Format          string
}

// Usage carries reported consumption. A nil field means unknown, never zero.
type Usage struct {
	InputTokens  *int64
	OutputTokens *int64
	CostNanoUSD  *int64
	CostSource   string
}

// Result is the normalized successful answer.
type Result struct {
	Content      string
	ActualModel  string
	Subprovider  string
	Usage        Usage
	FinishReason string
}

// Estimate separates the expected value from the enforceable upper bound.
type Estimate struct {
	ExpectedNanoUSD int64
	BoundNanoUSD    int64
	Verified        bool
	Basis           string
}

// QuotaState is the provider-side key state before a billable send.
type QuotaState struct {
	Verified      bool
	RemainingNano *int64
	BudgetNano    *int64
	ExpiresAt     time.Time
	ExpiryKnown   bool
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
