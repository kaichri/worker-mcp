package qoderapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

func validOrder() Order {
	return Order{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "req-1",
		Task:            "Summarize the three sentences.",
		Context:         "Only this text is allowed.",
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		ReasoningEffort: "medium",
		MaxOutputTokens: 512,
		Format:          provider.FormatText,
		TimeoutMS:       30_000,
	}
}

func TestDecodeOrderAcceptsTheContract(t *testing.T) {
	raw, err := json.Marshal(validOrder())
	if err != nil {
		t.Fatal(err)
	}
	order, err := DecodeOrder(bytes.NewReader(raw), MaxRequestBytes)
	if err != nil {
		t.Fatal(err)
	}
	if order != validOrder() {
		t.Errorf("decoded order differs: %+v", order)
	}
}

func TestDecodeOrderRefusesMalformedInput(t *testing.T) {
	raw, err := json.Marshal(validOrder())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"empty":            "   ",
		"not json":         "task=hello",
		"unknown field":    `{"protocol_version":1,"request_id":"r","task":"t","model":"m","model_id":"i","max_output_tokens":1,"format":"text","timeout_ms":1,"argv":["/bin/sh"]}`,
		"trailing content": string(raw) + `{"task":"second"}`,
		"wrong type":       `{"protocol_version":"one"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeOrder(strings.NewReader(body), MaxRequestBytes); err == nil {
				t.Error("a malformed order was accepted")
			}
		})
	}
}

func TestDecodeOrderEnforcesTheSizeLimit(t *testing.T) {
	order := validOrder()
	order.Task = strings.Repeat("x", 4096)
	raw, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeOrder(bytes.NewReader(raw), 1024); !errors.Is(err, ErrTooLarge) {
		t.Errorf("expected ErrTooLarge, got %v", err)
	}
	if _, err := DecodeOrder(bytes.NewReader(raw), len(raw)); err != nil {
		t.Errorf("an order exactly at the limit was refused: %v", err)
	}
}

func TestDecodeAnswerRefusesMalformedInput(t *testing.T) {
	cases := map[string]string{
		"empty":     "  ",
		"not json":  "<html>502</html>",
		"truncated": `{"protocol_version":1,"request_id":"r"`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeAnswer(strings.NewReader(body), MaxResponseBytes); err == nil {
				t.Error("a malformed answer was accepted")
			}
		})
	}
}

func TestDecodeAnswerEnforcesTheSizeLimit(t *testing.T) {
	answer := Answer{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "req-1",
		Status:          StatusOK,
		Content:         strings.Repeat("y", 4096),
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeAnswer(bytes.NewReader(raw), 512); !errors.Is(err, ErrTooLarge) {
		t.Errorf("expected ErrTooLarge, got %v", err)
	}
}

func TestEncodeAnswerEnforcesTheSizeLimit(t *testing.T) {
	answer := Answer{
		ProtocolVersion: ProtocolVersion,
		RequestID:       "req-1",
		Status:          StatusOK,
		Content:         strings.Repeat("y", 4096),
	}
	if _, err := EncodeAnswer(answer, 512); !errors.Is(err, ErrTooLarge) {
		t.Errorf("expected ErrTooLarge, got %v", err)
	}
	raw, err := EncodeAnswer(answer, MaxResponseBytes)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeAnswer(bytes.NewReader(raw), MaxResponseBytes)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Content != answer.Content || decoded.Status != StatusOK {
		t.Errorf("round trip lost data: %+v", decoded)
	}
}

// An unknown amount stays unknown. A nil pointer must never become zero.
func TestUsageRoundTripKeepsUnknownValuesUnknown(t *testing.T) {
	in := &provider.Usage{
		InputTokens:  nil,
		OutputTokens: nil,
		CostNanoUSD:  nil,
		Credits: &provider.CreditUsage{
			Amount:     nil,
			Source:     "adapter",
			Rounds:     2,
			Incomplete: true,
		},
	}
	wire := UsageFrom(in)
	if wire == nil || wire.InputTokens != nil || wire.OutputTokens != nil || wire.CostNanoUSD != nil {
		t.Fatalf("unknown token counts became values: %+v", wire)
	}
	if wire.Credits == nil || wire.Credits.AmountNano != nil {
		t.Fatalf("unknown credit amount became a value: %+v", wire.Credits)
	}
	back := UsageTo(wire)
	if back.InputTokens != nil || back.OutputTokens != nil || back.CostNanoUSD != nil {
		t.Errorf("unknown token counts became values: %+v", back)
	}
	if back.Credits == nil || back.Credits.Amount != nil || back.Credits.Rounds != 2 || !back.Credits.Incomplete {
		t.Errorf("credit usage changed: %+v", back.Credits)
	}
	if UsageFrom(nil) != nil || UsageTo(nil) != nil {
		t.Error("a nil usage became a value")
	}
}

func TestUsageRoundTripKeepsReportedAmounts(t *testing.T) {
	inTokens, outTokens, cost, credits := int64(120), int64(64), int64(900_000), int64(250_000_000)
	in := &provider.Usage{
		InputTokens:  &inTokens,
		OutputTokens: &outTokens,
		CostNanoUSD:  &cost,
		CostSource:   "adapter",
		Credits:      &provider.CreditUsage{Amount: &credits, Source: "adapter", Rounds: 1},
	}
	back := UsageTo(UsageFrom(in))
	if back.InputTokens == nil || *back.InputTokens != inTokens ||
		back.OutputTokens == nil || *back.OutputTokens != outTokens ||
		back.CostNanoUSD == nil || *back.CostNanoUSD != cost {
		t.Errorf("reported amounts changed: %+v", back)
	}
	if back.Credits == nil || back.Credits.Amount == nil || *back.Credits.Amount != credits {
		t.Errorf("reported credit amount changed: %+v", back.Credits)
	}
}

func TestFailureRoundTrip(t *testing.T) {
	in := &provider.Error{
		Code:       provider.CodeTimeout,
		Scope:      "order",
		Sent:       true,
		RetryAfter: 1500 * time.Millisecond,
		Detail:     "adapter did not answer in time",
	}
	back := FailureTo(FailureFrom(in))
	if back.Code != in.Code || back.Scope != in.Scope || !back.Sent ||
		back.RetryAfter != in.RetryAfter || back.Detail != in.Detail {
		t.Errorf("failure changed: %+v", back)
	}
	if FailureFrom(nil) != nil || FailureTo(nil) != nil {
		t.Error("a nil failure became a value")
	}
}

// The wire form carries no executable path, no flag and no secret.
func TestOrderCarriesNoExecutableSelection(t *testing.T) {
	raw, err := json.Marshal(validOrder())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"protocol_version": true, "request_id": true, "task": true, "context": true,
		"model": true, "model_id": true, "reasoning_effort": true,
		"max_output_tokens": true, "format": true, "timeout_ms": true,
	}
	for name := range fields {
		if !allowed[name] {
			t.Errorf("unexpected order field %q", name)
		}
	}
}
