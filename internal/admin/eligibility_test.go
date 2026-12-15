// Qualification of the W-P1-5 remediation: the pinned profile, the bounded
// precheck and the execution path agree on the eligibility of one order.
// Known exclusion reasons (quality floor, unsupported effort, route context
// and output bounds, invalid order fields) are reported as ineligible without
// dispatch, so the status answer never promises a route that execute refuses.
package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"worker-mcp/internal/pool"
)

// TestPinnedPrecheckAndExecuteAgree walks the pinned filters against the real
// execute path: for every order that the pinned route cannot serve, Status and
// Precheck mark the route ineligible with the same reason and Execute refuses
// the order without a chat request. The control order is selected by both and
// dispatches exactly once.
func TestPinnedPrecheckAndExecuteAgree(t *testing.T) {
	rawOf := func(t *testing.T, fields map[string]any) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	longTask := strings.Repeat("x", 300)
	cases := []struct {
		name       string
		env        map[string]string
		order      *StatusOrder
		raw        map[string]any
		wantReason string
		wantCode   string
	}{
		{
			name: "minimum quality above the pinned route quality",
			env:  map[string]string{"WORKER_ROUTE_UNIT_QUALITY": "low"},
			order: &StatusOrder{
				Profile: "unit", MinQuality: "high", MaxOutputTokens: 64,
			},
			raw: map[string]any{
				"request_id": "pinned-quality", "task": "answer with 42", "profile": "unit",
				"min_quality": "high", "max_output_tokens": 64,
				"cloud_allowed": false, "data_class": "synthetic",
			},
			wantReason: "quality",
			wantCode:   "NO_ELIGIBLE_MODEL",
		},
		{
			name: "reasoning effort not enabled for the pinned route",
			env:  map[string]string{"WORKER_ROUTE_UNIT_ALLOWED_REASONING_EFFORTS": "low"},
			order: &StatusOrder{
				Profile: "unit", ReasoningEffort: "high", MaxOutputTokens: 64,
			},
			raw: map[string]any{
				"request_id": "pinned-effort", "task": "answer with 42", "profile": "unit",
				"reasoning_effort": "high", "max_output_tokens": 64,
				"cloud_allowed": false, "data_class": "synthetic",
			},
			wantReason: "reasoning_effort",
			wantCode:   "VALIDATION_FAILED",
		},
		{
			name: "task beyond the pinned route context window",
			env:  map[string]string{"WORKER_ROUTE_UNIT_CONTEXT_TOKENS": "256"},
			order: &StatusOrder{
				Profile: "unit", TaskLength: 300, MaxOutputTokens: 64,
			},
			raw: map[string]any{
				"request_id": "pinned-context", "task": longTask, "profile": "unit",
				"max_output_tokens": 64, "cloud_allowed": false, "data_class": "synthetic",
			},
			wantReason: "context",
			wantCode:   "NO_ELIGIBLE_MODEL",
		},
		{
			name: "order beyond the pinned route output limit",
			env:  map[string]string{"WORKER_ROUTE_UNIT_MAX_OUTPUT_TOKENS": "5"},
			order: &StatusOrder{
				Profile: "unit", MaxOutputTokens: 12,
			},
			raw: map[string]any{
				"request_id": "pinned-output", "task": "answer with 42", "profile": "unit",
				"max_output_tokens": 12, "cloud_allowed": false, "data_class": "synthetic",
			},
			wantReason: "max_output_tokens",
			wantCode:   "NO_ELIGIBLE_MODEL",
		},
		{
			name: "control order within every pinned filter",
			env:  map[string]string{"WORKER_ROUTE_UNIT_ALLOWED_REASONING_EFFORTS": "low"},
			order: &StatusOrder{
				Profile: "unit", ReasoningEffort: "low", MaxOutputTokens: 64,
				TaskLength: len("answer with 42"),
			},
			raw: map[string]any{
				"request_id": "pinned-control", "task": "answer with 42", "profile": "unit",
				"reasoning_effort": "low", "max_output_tokens": 64,
				"cloud_allowed": false, "data_class": "synthetic",
			},
			wantReason: "",
			wantCode:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := withoutQoder(classificationEnv())
			for key, value := range tc.env {
				env[key] = value
			}
			h := newRoutesHarness(t, env)

			status, err := h.service.Status(context.Background(), StatusRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			if status.Order == nil {
				t.Fatal("status order evaluation missing")
			}
			unit := routeSuitability(t, status.Order.Routes, "unit")

			pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			if pre.Order == nil {
				t.Fatal("precheck order evaluation missing")
			}
			unitPre := precheckRouteSuitability(t, pre.Order.Routes, "unit")

			if unit.Eligible != unitPre.Eligible || unit.Selected != unitPre.Selected ||
				len(unit.Reasons) != len(unitPre.Reasons) {
				t.Fatalf("status and precheck diverged: status=%+v precheck=%+v", unit, unitPre)
			}
			for i := range unit.Reasons {
				if unit.Reasons[i] != unitPre.Reasons[i] {
					t.Fatalf("status reasons %v, precheck reasons %v", unit.Reasons, unitPre.Reasons)
				}
			}

			resp := h.exec.Execute(context.Background(), "tester", rawOf(t, tc.raw))
			if tc.wantCode == "" {
				if unit.Eligible != true || unit.Selected != true || len(unit.Reasons) != 0 {
					t.Fatalf("control order must be eligible and selected: %+v", unit)
				}
				if resp.Error != nil {
					t.Fatalf("control order refused: %+v", resp.Error)
				}
				if chats := h.engine.chatCount(); chats != 1 {
					t.Fatalf("control order chat requests = %d, want 1", chats)
				}
				return
			}
			if unit.Eligible || unit.Selected {
				t.Fatalf("pinned route with %q must be ineligible: %+v", tc.wantReason, unit)
			}
			if !reasonHas(unit.Reasons, tc.wantReason) {
				t.Fatalf("status reasons = %v, want %q", unit.Reasons, tc.wantReason)
			}
			if !reasonHas(unitPre.Reasons, tc.wantReason) {
				t.Fatalf("precheck reasons = %v, want %q", unitPre.Reasons, tc.wantReason)
			}
			if resp.Error == nil || resp.Error.Code != tc.wantCode {
				t.Fatalf("execute response = %+v, want %s", resp.Error, tc.wantCode)
			}
			if resp.ProviderDispatch != "not_sent" {
				t.Fatalf("dispatch = %q, want not_sent", resp.ProviderDispatch)
			}
			if resp.Attempts != 0 {
				t.Fatalf("attempts = %d, want 0", resp.Attempts)
			}
			if chats := h.engine.chatCount(); chats != 0 {
				t.Fatalf("the endpoint received %d chat requests", chats)
			}
		})
	}
}

// TestOrderViolationsMarkInvalidQualityAndDataClass keeps the hypothetical
// order evaluation from reporting an order as eligible that execute refuses in
// input validation: an unknown minimum quality and a data class outside
// synthetic/approved mark every route ineligible with the reason of the
// refusal.
func TestOrderViolationsMarkInvalidQualityAndDataClass(t *testing.T) {
	rawOf := func(t *testing.T, fields map[string]any) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	cases := []struct {
		name       string
		order      *StatusOrder
		raw        map[string]any
		wantReason string
		wantCode   string
	}{
		{
			name:       "unknown minimum quality",
			order:      &StatusOrder{MinQuality: "ultra"},
			raw:        map[string]any{"request_id": "bad-quality", "task": "answer with 42", "min_quality": "ultra"},
			wantReason: "min_quality",
			wantCode:   "VALIDATION_FAILED",
		},
		{
			name:       "data class outside the permitted classes",
			order:      &StatusOrder{DataClass: "business"},
			raw:        map[string]any{"request_id": "bad-class", "task": "answer with 42", "data_class": "business"},
			wantReason: "data_class",
			wantCode:   "DATA_CLASS_BLOCKED",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, map[string]string{})
			status, err := h.service.Status(context.Background(), StatusRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			if status.Order == nil || len(status.Order.Routes) == 0 {
				t.Fatalf("status order missing: %+v", status.Order)
			}
			if pre.Order == nil || len(pre.Order.Routes) == 0 {
				t.Fatalf("precheck order missing: %+v", pre.Order)
			}
			for _, s := range status.Order.Routes {
				if s.Eligible || s.Selected {
					t.Fatalf("status marked %s eligible/selected: %+v", s.Route, s)
				}
				if !reasonHas(s.Reasons, tc.wantReason) {
					t.Fatalf("status reasons = %v, want %q", s.Reasons, tc.wantReason)
				}
			}
			for _, s := range pre.Order.Routes {
				if s.Eligible || s.Selected {
					t.Fatalf("precheck marked %s eligible/selected: %+v", s.Route, s)
				}
				if !reasonHas(s.Reasons, tc.wantReason) {
					t.Fatalf("precheck reasons = %v, want %q", s.Reasons, tc.wantReason)
				}
			}
			resp := h.exec.Execute(context.Background(), "tester", rawOf(t, tc.raw))
			if resp.Error == nil || resp.Error.Code != tc.wantCode {
				t.Fatalf("execute error = %+v, want %s", resp.Error, tc.wantCode)
			}
			if resp.ProviderDispatch != "not_sent" || resp.Attempts != 0 {
				t.Fatalf("refused order attempted dispatch: %+v", resp)
			}
		})
	}

	// A valid order with an explicit permitted data class stays eligible and
	// dispatches, so the new violations do not over-block. The output cap is
	// above the mock's reported 80 output tokens, so the W-P1-6 post-dispatch
	// guard does not reject the answer here.
	h := newHarness(t, map[string]string{})
	credits := &StatusOrder{MinQuality: "standard", DataClass: "approved", MaxOutputTokens: 128}
	status, err := h.service.Status(context.Background(), StatusRequest{Order: credits})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range status.Order.Routes {
		if !s.Eligible || !s.Selected || len(s.Reasons) != 0 {
			t.Fatalf("valid order refused: %+v", s)
		}
	}
	resp := h.exec.Execute(context.Background(), "tester", rawOf(t, map[string]any{
		"request_id": "valid-order", "task": "answer with 42",
		"min_quality": "standard", "data_class": "approved", "max_output_tokens": 128,
	}))
	if resp.Error != nil {
		t.Fatalf("valid order refused by execute: %+v", resp.Error)
	}
}

// routeSuitability returns the status suitability entry of one route.
func routeSuitability(t *testing.T, suit []pool.Suitability, name string) pool.Suitability {
	t.Helper()
	for _, s := range suit {
		if s.Route == name {
			return s
		}
	}
	t.Fatalf("route %q missing from suitability %+v", name, suit)
	return pool.Suitability{}
}

// precheckRouteSuitability returns the precheck suitability entry of one route.
func precheckRouteSuitability(t *testing.T, suit []PrecheckSuitability, name string) PrecheckSuitability {
	t.Helper()
	for _, s := range suit {
		if s.Route == name {
			return s
		}
	}
	t.Fatalf("route %q missing from precheck suitability %+v", name, suit)
	return PrecheckSuitability{}
}
