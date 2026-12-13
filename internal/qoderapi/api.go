// Package qoderapi defines the control channel between the core and the
// isolated Qoder adapter container.
//
// The contract is deliberately small: a handshake, one structured inference
// order and one normalized answer. It carries no executable paths, no command
// line flags, no secrets and no file references, so a client cannot influence
// what the adapter runs.
package qoderapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"worker-mcp/internal/provider"
)

const (
	// ProtocolVersion is the only version both sides speak. A different
	// version is refused before anything is transmitted.
	ProtocolVersion = 1

	// HelloPath is the handshake endpoint.
	HelloPath = "/v1/hello"
	// InferPath is the single order endpoint.
	InferPath = "/v1/infer"

	// DefaultSocketPath is the control channel location both containers use.
	DefaultSocketPath = "/run/worker-qoder/adapter.sock"

	// MaxRequestBytes bounds one order including its envelope.
	MaxRequestBytes = 68 << 10
	// MaxResponseBytes bounds one answer including its envelope.
	MaxResponseBytes = 256 << 10

	// MaxRequestIDLength bounds the request id.
	MaxRequestIDLength = 64

	// StatusOK and StatusError are the two answer states.
	StatusOK    = "ok"
	StatusError = "error"
)

// ErrTooLarge reports a payload above the contract limit.
var ErrTooLarge = errors.New("qoderapi: payload exceeds the contract limit")

// Hello is the adapter identity. The core compares it with its own configured
// expectation and disables the route on any difference.
type Hello struct {
	ProtocolVersion int      `json:"protocol_version"`
	Build           string   `json:"build"`
	Provider        string   `json:"provider"`
	Model           string   `json:"model"`
	ModelID         string   `json:"model_id"`
	Effort          string   `json:"effort"`
	Efforts         []string `json:"efforts"`
	MaxOutputTokens int      `json:"max_output_tokens"`
	CreditBoundNano int64    `json:"credit_bound_nano"`
	MaxRequestBytes int      `json:"max_request_bytes"`
	MaxResultBytes  int      `json:"max_result_bytes"`
	CLISHA256       string   `json:"cli_sha256"`
	SettingsSHA256  string   `json:"settings_sha256"`
}

// Order is one inference order. Every field is data; none of them selects a
// program, a path or a flag.
type Order struct {
	ProtocolVersion int    `json:"protocol_version"`
	RequestID       string `json:"request_id"`
	Task            string `json:"task"`
	Context         string `json:"context,omitempty"`
	Model           string `json:"model"`
	ModelID         string `json:"model_id"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens"`
	Format          string `json:"format"`
	TimeoutMS       int    `json:"timeout_ms"`
}

// Credits is the consumption in the separate credit unit. A nil AmountNano
// means unknown, never zero.
type Credits struct {
	AmountNano *int64 `json:"amount_nano"`
	Source     string `json:"source"`
	Rounds     int    `json:"rounds"`
	Incomplete bool   `json:"incomplete"`
	Reported   string `json:"reported,omitempty"`
}

// Usage is the reported consumption. A nil field means unknown, never zero.
type Usage struct {
	InputTokens  *int64   `json:"input_tokens"`
	OutputTokens *int64   `json:"output_tokens"`
	CostNanoUSD  *int64   `json:"cost_nano_usd"`
	CostSource   string   `json:"cost_source,omitempty"`
	Credits      *Credits `json:"credits,omitempty"`
}

// Failure is a normalized error without provider raw text.
type Failure struct {
	Code             string `json:"code"`
	Scope            string `json:"scope,omitempty"`
	Sent             bool   `json:"sent"`
	ResponseReceived bool   `json:"response_received,omitempty"`
	RetryAfterMS     int64  `json:"retry_after_ms,omitempty"`
	Detail           string `json:"detail,omitempty"`
	Usage            *Usage `json:"usage,omitempty"`
}

// Answer is the normalized response to one order.
type Answer struct {
	ProtocolVersion int      `json:"protocol_version"`
	RequestID       string   `json:"request_id"`
	Status          string   `json:"status"`
	Content         string   `json:"content,omitempty"`
	ActualModel     string   `json:"actual_model,omitempty"`
	Subprovider     string   `json:"subprovider,omitempty"`
	FinishReason    string   `json:"finish_reason,omitempty"`
	Usage           *Usage   `json:"usage,omitempty"`
	Uncertainties   []string `json:"uncertainties,omitempty"`
	Error           *Failure `json:"error,omitempty"`
}

// DecodeOrder reads one order from a bounded reader. Unknown fields and
// trailing content are refused.
func DecodeOrder(r io.Reader, limit int) (Order, error) {
	var order Order
	if limit < 1 {
		limit = MaxRequestBytes
	}
	raw, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return order, err
	}
	if len(raw) > limit {
		return order, ErrTooLarge
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return order, errors.New("qoderapi: empty order")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&order); err != nil {
		return order, fmt.Errorf("qoderapi: invalid order: %w", err)
	}
	if dec.More() {
		return order, errors.New("qoderapi: trailing content")
	}
	return order, nil
}

// DecodeAnswer reads one answer from a bounded reader.
func DecodeAnswer(r io.Reader, limit int) (Answer, error) {
	var answer Answer
	if limit < 1 {
		limit = MaxResponseBytes
	}
	raw, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return answer, err
	}
	if len(raw) > limit {
		return answer, ErrTooLarge
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return answer, errors.New("qoderapi: empty answer")
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return answer, fmt.Errorf("qoderapi: invalid answer: %w", err)
	}
	return answer, nil
}

// EncodeAnswer renders one answer and reports whether it fits the limit.
func EncodeAnswer(answer Answer, limit int) ([]byte, error) {
	if limit < 1 {
		limit = MaxResponseBytes
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, ErrTooLarge
	}
	return raw, nil
}

// UsageFrom converts a provider usage into the wire form.
func UsageFrom(u *provider.Usage) *Usage {
	if u == nil {
		return nil
	}
	out := &Usage{
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		CostNanoUSD:  u.CostNanoUSD,
		CostSource:   u.CostSource,
	}
	if u.Credits != nil {
		out.Credits = &Credits{
			AmountNano: u.Credits.Amount,
			Source:     u.Credits.Source,
			Rounds:     u.Credits.Rounds,
			Incomplete: u.Credits.Incomplete,
			Reported:   u.Credits.Reported,
		}
	}
	return out
}

// UsageTo converts a wire usage into the provider form.
func UsageTo(u *Usage) *provider.Usage {
	if u == nil {
		return nil
	}
	out := &provider.Usage{
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		CostNanoUSD:  u.CostNanoUSD,
		CostSource:   u.CostSource,
	}
	if u.Credits != nil {
		out.Credits = &provider.CreditUsage{
			Amount:     u.Credits.AmountNano,
			Source:     u.Credits.Source,
			Rounds:     u.Credits.Rounds,
			Incomplete: u.Credits.Incomplete,
			Reported:   u.Credits.Reported,
		}
	}
	return out
}

// FailureFrom converts a provider error into the wire form.
func FailureFrom(err *provider.Error) *Failure {
	if err == nil {
		return nil
	}
	return &Failure{
		Code:             err.Code,
		Scope:            err.Scope,
		Sent:             err.Sent,
		ResponseReceived: err.ResponseReceived,
		RetryAfterMS:     err.RetryAfter.Milliseconds(),
		Detail:           err.Detail,
		Usage:            UsageFrom(err.Usage),
	}
}

// FailureTo converts a wire failure into a provider error.
func FailureTo(f *Failure) *provider.Error {
	if f == nil {
		return nil
	}
	return &provider.Error{
		Code:             f.Code,
		Scope:            f.Scope,
		Sent:             f.Sent,
		ResponseReceived: f.ResponseReceived,
		RetryAfter:       time.Duration(f.RetryAfterMS) * time.Millisecond,
		Detail:           f.Detail,
		Usage:            UsageTo(f.Usage),
	}
}
