package policy

import (
	"encoding/json"
	"strings"
	"testing"
)

func creditLimits() Limits {
	lim := testLimits()
	lim.RequestLimitNanoCredits = 1_000_000_000
	return lim
}

func parseWith(t *testing.T, lim Limits, raw string) (Input, *Violation) {
	t.Helper()
	return Parse(json.RawMessage(raw), lim, testProfiles(), "default")
}

func TestCreditBudgetDefaultsToTheServerLimit(t *testing.T) {
	in, v := parseWith(t, creditLimits(), `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic"}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.BudgetNanoCredits != 1_000_000_000 {
		t.Errorf("credit budget default = %d", in.BudgetNanoCredits)
	}
	if in.BudgetNano != testLimits().RequestLimitNano {
		t.Errorf("the USD budget changed: %d", in.BudgetNano)
	}
}

func TestCreditBudgetCanOnlyLowerTheServerLimit(t *testing.T) {
	cases := map[string]int64{
		`{"credits":"0.25"}`: 250_000_000,
		`{"credits":"0"}`:    0,
		`{"credits":"100"}`:  1_000_000_000,
	}
	for budget, want := range cases {
		raw := `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":` + budget + `}`
		in, v := parseWith(t, creditLimits(), raw)
		if v != nil {
			t.Fatalf("unexpected violation for %s: %+v", budget, v)
		}
		if in.BudgetNanoCredits != want {
			t.Errorf("credit budget for %s = %d, want %d", budget, in.BudgetNanoCredits, want)
		}
	}
}

func TestCreditBudgetCannotRaiseAMissingServerLimit(t *testing.T) {
	in, v := parseWith(t, testLimits(), `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"credits":"0.5"}}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.BudgetNanoCredits != 0 {
		t.Errorf("a caller budget raised the credit ceiling to %d", in.BudgetNanoCredits)
	}
}

func TestCreditAndUSDBudgetsAreIndependent(t *testing.T) {
	in, v := parseWith(t, creditLimits(),
		`{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"0.001","credits":"0.25"}}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.BudgetNano != 1_000_000 || in.BudgetNanoCredits != 250_000_000 {
		t.Errorf("usd budget = %d, credit budget = %d", in.BudgetNano, in.BudgetNanoCredits)
	}
}

func TestParseRejectsInvalidCreditBudget(t *testing.T) {
	for _, budget := range []string{`{"credits":"-1"}`, `{"credits":"abc"}`, `{"credits":""}`, `{"credits":"1e"}`} {
		raw := `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":` + budget + `}`
		_, v := parseWith(t, creditLimits(), raw)
		if v == nil {
			t.Fatalf("credit budget %s was accepted", budget)
		}
		if v.Code != CodeValidation || v.Field != "budget.credits" {
			t.Errorf("got %s/%s, want %s/budget.credits", v.Code, v.Field, CodeValidation)
		}
	}
}

func TestFingerprintIncludesTheCreditBudget(t *testing.T) {
	base, _ := parseWith(t, creditLimits(), `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic"}`)
	lower, _ := parseWith(t, creditLimits(),
		`{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"credits":"0.25"}}`)
	other, _ := parseWith(t, creditLimits(),
		`{"request_id":"other","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"credits":"0.25"}}`)
	if base.Fingerprint == lower.Fingerprint {
		t.Error("a different credit budget must change the fingerprint")
	}
	if lower.Fingerprint != other.Fingerprint {
		t.Error("the request id must not change the fingerprint")
	}
}

func TestSchemaAdvertisesTheSeparateCreditBudget(t *testing.T) {
	schema := string(Schema())
	if !strings.Contains(schema, `"credits"`) {
		t.Error("the schema does not advertise the credit budget")
	}
	if !strings.Contains(schema, "never converted into USD") {
		t.Error("the schema does not state that credits are a separate unit")
	}
}
