package admin

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestContextEligibilityMatchesAdapterGuard closes the near-boundary context
// gap: the pool must use the same serialized payload and overhead the adapter
// enforces before the wire. A task whose raw length fits the old byte estimate
// but whose serialized request does not fit the route window must be reported
// ineligible by status and precheck and refused by execute without a dispatch.
func TestContextEligibilityMatchesAdapterGuard(t *testing.T) {
	t.Run("local route pinned and dynamic", func(t *testing.T) {
		env := withoutQoder(classificationEnv())
		env["WORKER_ROUTE_UNIT_CONTEXT_TOKENS"] = "1024"
		h := newRoutesHarness(t, env)
		task := strings.Repeat("x", 700)
		rawOrder := func(id, profile string) []byte {
			raw := `{"request_id":"` + id + `","task":"` + task + `","max_output_tokens":64,` +
				`"cloud_allowed":false,"data_class":"synthetic"`
			if profile != "" {
				raw += `,"profile":"` + profile + `"`
			}
			return []byte(raw + "}")
		}
		for _, tc := range []struct {
			name    string
			profile string
			order   *StatusOrder
			id      string
		}{
			{"pinned", "unit", &StatusOrder{Profile: "unit", TaskLength: 700, MaxOutputTokens: 64}, "ctx-local-pinned"},
			{"dynamic", "", &StatusOrder{TaskLength: 700, MaxOutputTokens: 64}, "ctx-local-dynamic"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				status, err := h.service.Status(context.Background(), StatusRequest{Order: tc.order})
				if err != nil {
					t.Fatal(err)
				}
				unit := routeSuitability(t, status.Order.Routes, "unit")
				if unit.Eligible || unit.Selected || !reasonHas(unit.Reasons, "context") {
					t.Fatalf("status must report the context exclusion: %+v", unit)
				}
				pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: tc.order})
				if err != nil {
					t.Fatal(err)
				}
				unitPre := precheckRouteSuitability(t, pre.Order.Routes, "unit")
				if unitPre.Eligible || unitPre.Selected || !reasonHas(unitPre.Reasons, "context") {
					t.Fatalf("precheck must report the context exclusion: %+v", unitPre)
				}
				resp := h.exec.Execute(context.Background(), "tester", rawOrder(tc.id, tc.profile))
				if resp.Error == nil || resp.Error.Code != "NO_ELIGIBLE_MODEL" {
					t.Fatalf("execute must refuse the order before selection: %+v", resp.Error)
				}
				if resp.ProviderDispatch != "not_sent" || resp.Attempts != 0 {
					t.Fatalf("the refused order was dispatched: %+v", resp)
				}
				if chats := h.engine.chatCount(); chats != 0 {
					t.Fatalf("the endpoint received %d chat requests", chats)
				}
			})
		}
	})

	t.Run("openrouter route", func(t *testing.T) {
		stub := &openrouterStub{}
		server := httptest.NewServer(stub.handler())
		t.Cleanup(server.Close)
		env := withoutQoder(classificationEnv())
		env["WORKER_REQUEST_LIMIT_USD"] = "5"
		env["WORKER_MONTH_LIMIT_USD"] = "50"
		env["WORKER_ROUTE_PRICE_OR_BASE_URL"] = server.URL
		env["WORKER_ROUTE_PRICE_OR_CONTEXT_TOKENS"] = "2048"
		env["WORKER_ROUTE_PRICE_OR_INPUT_OVERHEAD_TOKENS"] = "64"
		env["WORKER_ROUTE_PRICE_OR_REASONING_OUTPUT_BOUND"] = "512"
		h := newRoutesHarness(t, env)
		order := &StatusOrder{
			Profile: "price", CloudAllowed: true, DataClass: "synthetic",
			TaskLength: 1300, MaxOutputTokens: 64,
		}
		status, err := h.service.Status(context.Background(), StatusRequest{Order: order})
		if err != nil {
			t.Fatal(err)
		}
		price := routeSuitability(t, status.Order.Routes, "price")
		if price.Eligible || price.Selected || !reasonHas(price.Reasons, "context") {
			t.Fatalf("status must report the context exclusion: %+v", price)
		}
		pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: order})
		if err != nil {
			t.Fatal(err)
		}
		pricePre := precheckRouteSuitability(t, pre.Order.Routes, "price")
		if pricePre.Eligible || pricePre.Selected || !reasonHas(pricePre.Reasons, "context") {
			t.Fatalf("precheck must report the context exclusion: %+v", pricePre)
		}
		raw := `{"request_id":"ctx-or","task":"` + strings.Repeat("x", 1300) + `","profile":"price",` +
			`"cloud_allowed":true,"data_class":"synthetic","max_output_tokens":64}`
		resp := h.exec.Execute(context.Background(), "tester", []byte(raw))
		if resp.Error == nil || resp.Error.Code != "NO_ELIGIBLE_MODEL" {
			t.Fatalf("execute must refuse the order before selection: %+v", resp.Error)
		}
		if resp.ProviderDispatch != "not_sent" || resp.Attempts != 0 {
			t.Fatalf("the refused order was dispatched: %+v", resp)
		}
		if chats := stub.chatCount(); chats != 0 {
			t.Fatalf("the cloud endpoint received %d chat requests", chats)
		}
	})
}
