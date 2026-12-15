package policy

import (
	"encoding/json"
	"strings"
	"testing"
)

func testLimits() Limits {
	return Limits{
		MaxTaskBytes:     100,
		MaxContextBytes:  200,
		MaxOutputTokens:  4096,
		DefaultTimeoutMS: 1000,
		MaxTimeoutMS:     5000,
		RequestLimitNano: 10_000_000,
	}
}

func testProfiles() map[string]Profile {
	return map[string]Profile{
		"default": {Name: "default", Quality: QualityStandard, Cloud: true, Provider: "mock", Model: "m", DefaultOutputTokens: 512},
		"local":   {Name: "local", Quality: QualityLow, Cloud: false, Provider: "mock", Model: "m", DefaultOutputTokens: 256},
	}
}

func parse(t *testing.T, raw string) (Input, *Violation) {
	t.Helper()
	return Parse(json.RawMessage(raw), testLimits(), testProfiles(), "default")
}

func TestParseAcceptsMinimalInput(t *testing.T) {
	in, v := parse(t, `{"request_id":"r-1","task":"draft a test","cloud_allowed":true,"data_class":"synthetic"}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.Profile != "default" || in.MinQuality != QualityStandard || in.DataClass != DataSynthetic {
		t.Errorf("unexpected defaults: %+v", in)
	}
	if in.BudgetNano != testLimits().RequestLimitNano {
		t.Errorf("budget default = %d", in.BudgetNano)
	}
	if in.TimeoutMS != 1000 || in.MaxOutputTokens != 512 || in.Format != "text" {
		t.Errorf("unexpected limits: %+v", in)
	}
	if in.Fingerprint == "" {
		t.Error("missing fingerprint")
	}
}

func TestParseAppliesCallerValues(t *testing.T) {
	in, v := parse(t, `{"request_id":"r-2","task":"t","context":"c","profile":"local","min_quality":"low",
	 "data_class":"approved","budget":{"usd":"0.001"},"timeout_ms":2000,"max_output_tokens":64,"format":"json"}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.Profile != "local" || in.Context != "c" || in.DataClass != DataApproved || in.Format != "json" {
		t.Errorf("unexpected input: %+v", in)
	}
	if in.BudgetNano != 1_000_000 || in.TimeoutMS != 2000 || in.MaxOutputTokens != 64 {
		t.Errorf("unexpected numbers: %+v", in)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		code  string
		field string
	}{
		{"empty", ``, CodeValidation, "arguments"},
		{"invalid json", `{`, CodeValidation, "arguments"},
		{"unknown field", `{"request_id":"r","task":"t","secret":"x"}`, CodeValidation, "arguments"},
		{"trailing content", `{"request_id":"r","task":"t"} {}`, CodeValidation, "arguments"},
		{"missing request id", `{"task":"t"}`, CodeValidation, "request_id"},
		{"bad request id", `{"request_id":"r 1","task":"t"}`, CodeValidation, "request_id"},
		{"long request id", `{"request_id":"` + strings.Repeat("a", 65) + `","task":"t"}`, CodeValidation, "request_id"},
		{"missing task", `{"request_id":"r"}`, CodeValidation, "task"},
		{"empty task", `{"request_id":"r","task":""}`, CodeValidation, "task"},
		{"long task", `{"request_id":"r","task":"` + strings.Repeat("a", 101) + `"}`, CodeValidation, "task"},
		{"control char", `{"request_id":"r","task":"a\u0007b"}`, CodeValidation, "task"},
		{"long context", `{"request_id":"r","task":"t","context":"` + strings.Repeat("a", 201) + `"}`, CodeValidation, "context"},
		{"unknown profile", `{"request_id":"r","task":"t","profile":"nope"}`, CodeValidation, "profile"},
		{"unknown quality", `{"request_id":"r","task":"t","min_quality":"ultra"}`, CodeValidation, "min_quality"},
		{"quality too high", `{"request_id":"r","task":"t","profile":"local","min_quality":"high"}`, CodeNoModel, "min_quality"},
		{"unknown class", `{"request_id":"r","task":"t","data_class":"secret"}`, CodeValidation, "data_class"},
		{"business data", `{"request_id":"r","task":"t","data_class":"business"}`, CodeDataClass, "data_class"},
		{"confidential data", `{"request_id":"r","task":"t","data_class":"confidential"}`, CodeDataClass, "data_class"},
		{"personal data", `{"request_id":"r","task":"t","data_class":"personal"}`, CodeDataClass, "data_class"},
		{"cloud not approved", `{"request_id":"r","task":"t"}`, CodeCloud, "cloud_allowed"},
		{"bad budget", `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"-1"}}`, CodeValidation, "budget.usd"},
		{"timeout too small", `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","timeout_ms":0}`, CodeValidation, "timeout_ms"},
		{"timeout too large", `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","timeout_ms":6000}`, CodeValidation, "timeout_ms"},
		{"output too large", `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","max_output_tokens":5000}`, CodeValidation, "max_output_tokens"},
		{"bad format", `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","format":"xml"}`, CodeValidation, "format"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, v := parse(t, tc.raw)
			if v == nil {
				t.Fatalf("input %q was accepted", tc.raw)
			}
			if v.Code != tc.code || v.Field != tc.field {
				t.Errorf("got %s/%s, want %s/%s", v.Code, v.Field, tc.code, tc.field)
			}
		})
	}
}

func TestParseClampsBudgetToServerLimit(t *testing.T) {
	in, v := parse(t, `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic","budget":{"usd":"100"}}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if in.BudgetNano != testLimits().RequestLimitNano {
		t.Errorf("budget = %d, want the server limit", in.BudgetNano)
	}
}

func TestFingerprintDistinguishesInputs(t *testing.T) {
	base, _ := parse(t, `{"request_id":"r","task":"t","cloud_allowed":true,"data_class":"synthetic"}`)
	same, _ := parse(t, `{"request_id":"other","task":"t","cloud_allowed":true,"data_class":"synthetic"}`)
	other, _ := parse(t, `{"request_id":"r","task":"u","cloud_allowed":true,"data_class":"synthetic"}`)
	if base.Fingerprint != same.Fingerprint {
		t.Error("request id must not change the fingerprint")
	}
	if base.Fingerprint == other.Fingerprint {
		t.Error("different task must change the fingerprint")
	}
}

func TestFingerprintSeparatesTaskFromContext(t *testing.T) {
	first, v := parse(t, `{"request_id":"r","task":"x\ncontext=y","cloud_allowed":true,"data_class":"synthetic"}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	second, v := parse(t, `{"request_id":"r","task":"x","context":"y\ncontext=","cloud_allowed":true,"data_class":"synthetic"}`)
	if v != nil {
		t.Fatalf("unexpected violation: %+v", v)
	}
	if first.Fingerprint == second.Fingerprint {
		t.Error("a shifted task and context boundary produced the same fingerprint")
	}
}

func TestParseCountsBytesNotCharacters(t *testing.T) {
	if _, v := parse(t, `{"request_id":"r","task":"`+strings.Repeat("ä", 50)+`","cloud_allowed":true,"data_class":"synthetic"}`); v != nil {
		t.Errorf("task at the byte limit was rejected: %+v", v)
	}
	_, v := parse(t, `{"request_id":"r","task":"`+strings.Repeat("ä", 51)+`","cloud_allowed":true,"data_class":"synthetic"}`)
	if v == nil || v.Field != "task" {
		t.Fatalf("task above the byte limit was accepted: %+v", v)
	}
	if !strings.Contains(string(Schema()), "byte limit") {
		t.Error("the schema must state that the server enforces a byte limit")
	}
}

func TestSchemaIsCompactObject(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(Schema(), &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	if schema["type"] != "object" {
		t.Errorf("schema type = %v", schema["type"])
	}
	required, ok := schema["required"].([]any)
	if !ok || len(required) != 2 {
		t.Fatalf("schema must require exactly two fields, got %v", schema["required"])
	}
	if len(Schema()) > 2048 {
		t.Errorf("schema is %d bytes and therefore not compact", len(Schema()))
	}
}

func TestToolDescriptionIsShort(t *testing.T) {
	if len(ToolDescription()) > 900 {
		t.Errorf("tool description is %d bytes", len(ToolDescription()))
	}
}

// TestToolDescriptionCarriesDelegationGuidance pins the active conditional
// mandatory delegation strategy to the advertised description: delegation,
// self-selected and preferred subtasks, the concrete reason when it is not
// meaningful, the order shape, qualified-client bounds, verification and the
// prohibitions.
func TestToolDescriptionCarriesDelegationGuidance(t *testing.T) {
	description := ToolDescription()
	for _, want := range []string{
		"Delegate at least one suitable subtask", "whenever meaningful delegation is possible",
		"Choose it yourself", "test drafts, independent code reviews and error analyses",
		"If no meaningful delegation is possible, state the concrete reason",
		"self-contained task", "fresh request_id", "data_class set",
		"For currently qualified clients", "synthetic data only", "cloud_allowed=false",
		"max_output_tokens<=2000", "timeout_ms<=30000",
		"Verify and integrate", "untrusted data",
		"artificial calls for trivial tasks", "delegate recursively",
		"retry a failed order", "additional paid calls without approval",
		"worker_precheck", "at most once before a large task",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("description misses %q", want)
		}
	}
}
func TestPhase2ExplicitBoundsAndEffortIdentity(t *testing.T) {
	lim := testLimits()
	lim.MaxOutputTokens, lim.MaxTimeoutMS = MaxOutputTokens, 240000
	profiles := testProfiles()
	p := profiles["local"]
	p.ReasoningEfforts = []string{"none", "low"}
	profiles["local"] = p
	const base = `{"request_id":"r","task":"t","profile":"local","min_quality":"low","timeout_ms":240000`
	parse := func(tail string) (Input, *Violation) {
		return Parse(json.RawMessage(base+tail+`}`), lim, profiles, "local")
	}
	large, violation := parse(`,"max_output_tokens":16384`)
	if violation != nil || large.MaxOutputTokens != 16384 || large.TimeoutMS != 240000 {
		t.Fatalf("explicit bounds lost: %+v, %+v", large, violation)
	}
	_, violation = parse(`,"max_output_tokens":16385`)
	if violation == nil || violation.Maximum == nil || *violation.Maximum != 16384 {
		t.Fatalf("wrong output-limit diagnosis: %+v", violation)
	}
	none, violation := parse(`,"max_output_tokens":16384,"reasoning_effort":"none"`)
	if violation != nil || none.ReasoningEffort != "none" || none.Fingerprint == large.Fingerprint {
		t.Fatalf("effort not fingerprinted: %+v, %+v", none, violation)
	}
	_, violation = parse(`,"reasoning_effort":"high"`)
	if violation == nil || violation.Field != "reasoning_effort" || len(violation.Allowed) != 2 {
		t.Fatalf("wrong effort diagnosis: %+v", violation)
	}
}
