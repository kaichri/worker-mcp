package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func jsonMarshal(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}

func mustParse(t *testing.T, lines string) []Record {
	t.Helper()
	records, err := readRecords(strings.NewReader(lines))
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestEvaluateReportsPreRegisteredMetrics(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","task_profile":"test_draft","master_input_tokens":1000,"master_output_tokens":500,"master_duration_s":300,"master_correction_min":20,"quality_score":4,"quality_min":3,"accepted":true}
{"pair_id":"p1","variant":"B","task_profile":"test_draft","delegation_eligible":true,"delegated":true,"master_input_tokens":300,"master_output_tokens":200,"master_duration_s":180,"master_correction_min":10,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"quality_score":4,"quality_min":3,"accepted":true}
{"pair_id":"p2","variant":"A","task_profile":"log_analysis","master_input_tokens":800,"master_output_tokens":400,"master_duration_s":200,"master_correction_min":15,"quality_score":3,"quality_min":3,"accepted":true}
{"pair_id":"p2","variant":"B","task_profile":"log_analysis","delegation_eligible":true,"delegated":false,"master_input_tokens":900,"master_output_tokens":300,"master_duration_s":240,"master_correction_min":15,"quality_score":3,"quality_min":3,"accepted":true,"delegations_aborted":1,"worker_orders":1,"worker_orders_timed_out":1,"worker_results_total":1,"worker_results_accepted":0}
`)
	s := evaluate(records)
	if s.Pairs != 2 || s.Records != 4 {
		t.Fatalf("pairs=%d records=%d", s.Pairs, s.Records)
	}
	if s.Eligible != 2 || s.Delegated != 1 || s.DelegationRate != 0.5 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if s.WorkerResults != 2 || s.WorkerAccepted != 1 || s.AcceptanceRate != 0.5 {
		t.Errorf("acceptance: total=%d accepted=%d rate=%f", s.WorkerResults, s.WorkerAccepted, s.AcceptanceRate)
	}
	if s.WorkerTimeout != 1 || s.DelegationsAbort != 1 || s.WorkerFailed != 0 {
		t.Errorf("errors: failed=%d timeout=%d aborted=%d", s.WorkerFailed, s.WorkerTimeout, s.DelegationsAbort)
	}
	if s.MasterTokensA != 2700 || s.MasterTokensB != 1700 {
		t.Errorf("tokens: A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent < 36.0 || *s.NetSavingsPercent > 37.1 {
		t.Errorf("net savings = %v", s.NetSavingsPercent)
	}
	if s.QualityBelowMinA != 0 || s.QualityBelowMinB != 0 {
		t.Errorf("quality below min: A=%d B=%d", s.QualityBelowMinA, s.QualityBelowMinB)
	}
	if s.DurationA == nil || s.DurationB == nil || *s.DurationA != 250 || *s.DurationB != 210 {
		t.Errorf("duration: A=%v B=%v", s.DurationA, s.DurationB)
	}
	if s.CorrectionA == nil || s.CorrectionB == nil || *s.CorrectionA != 17.5 || *s.CorrectionB != 12.5 {
		t.Errorf("correction: A=%v B=%v", s.CorrectionA, s.CorrectionB)
	}
}

// Unknown master token consumption keeps a pair unmeasurable: it is excluded
// from the savings computation and reported, never imputed.
func TestUnknownMasterTokensStayUnknown(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","master_tokens_unknown":true}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_tokens_unknown":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1}
`)
	s := evaluate(records)
	if s.UnmeasurablePairs != 1 || s.MeasurablePairs != 0 {
		t.Fatalf("unmeasurable=%d measurable=%d", s.UnmeasurablePairs, s.MeasurablePairs)
	}
	if s.NetSavingsPercent != nil {
		t.Errorf("net savings must stay unknown, got %v", *s.NetSavingsPercent)
	}
	if s.MasterTokensA != 0 || s.MasterTokensB != 0 {
		t.Errorf("unknown tokens must not be summed: A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
	}
	if s.DelegationRate != 1.0 {
		t.Errorf("delegation rate %f", s.DelegationRate)
	}
	text := s.Text()
	if !strings.Contains(text, "UNKNOWN") {
		t.Errorf("text report must name the unknown savings: %q", text)
	}
}

// A partial pair (only one variant recorded) enters neither the numerator nor
// the denominator; it is not measurable and not counted as an unknown-token
// exclusion.
func TestPartialPairsAreExcluded(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":100,"master_output_tokens":0}
{"pair_id":"p2","variant":"A","master_input_tokens":100,"master_output_tokens":0}
{"pair_id":"p2","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":60,"master_output_tokens":0}
`)
	s := evaluate(records)
	if s.Pairs != 2 || s.MeasurablePairs != 1 || s.UnmeasurablePairs != 0 || s.IncompletePairs != 1 {
		t.Fatalf("pairs=%d measurable=%d unmeasurable=%d incomplete=%d", s.Pairs, s.MeasurablePairs, s.UnmeasurablePairs, s.IncompletePairs)
	}
	if s.MasterTokensA != 100 || s.MasterTokensB != 60 {
		t.Errorf("only the complete pair may be summed: A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
	}
}

// The control measurement from the review: one complete pair with equal token
// values and a second pair with unknown B side must yield exactly 0 %.
func TestControlPairYieldsExactlyZero(t *testing.T) {
	records := mustParse(t, `{"pair_id":"control","variant":"A","master_input_tokens":80,"master_output_tokens":20}
{"pair_id":"control","variant":"B","master_input_tokens":80,"master_output_tokens":20}
{"pair_id":"incomplete","variant":"A","master_input_tokens":880,"master_output_tokens":20}
{"pair_id":"incomplete","variant":"B","master_tokens_unknown":true}
`)
	s := evaluate(records)
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 0 {
		t.Fatalf("control savings must be exactly 0, got %v", s.NetSavingsPercent)
	}
	if s.MeasurablePairs != 1 || s.UnmeasurablePairs != 1 {
		t.Fatalf("measurable=%d unmeasurable=%d", s.MeasurablePairs, s.UnmeasurablePairs)
	}
	if s.MasterTokensA != 100 || s.MasterTokensB != 100 {
		t.Fatalf("tokens A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
	}
}

// A/A control: identical runs on both sides yield exactly 0 %.
func TestAAControlYieldsExactlyZero(t *testing.T) {
	records := mustParse(t, `{"pair_id":"aa1","variant":"A","master_input_tokens":1234,"master_output_tokens":567}
{"pair_id":"aa1","variant":"B","master_input_tokens":1234,"master_output_tokens":567}
{"pair_id":"aa2","variant":"A","master_input_tokens":42,"master_output_tokens":8}
{"pair_id":"aa2","variant":"B","master_input_tokens":42,"master_output_tokens":8}
`)
	s := evaluate(records)
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 0 {
		t.Fatalf("A/A savings must be exactly 0, got %v", s.NetSavingsPercent)
	}
	if s.MeasurablePairs != 2 || s.MasterTokensA != s.MasterTokensB {
		t.Fatalf("measurable=%d A=%d B=%d", s.MeasurablePairs, s.MasterTokensA, s.MasterTokensB)
	}
}

// Known positive and negative deltas over differently sized tasks.
func TestPositiveAndNegativeSavingsAcrossTaskSizes(t *testing.T) {
	pos := evaluate(mustParse(t, `{"pair_id":"small","variant":"A","master_input_tokens":100,"master_output_tokens":0}
{"pair_id":"small","variant":"B","master_input_tokens":50,"master_output_tokens":0}
{"pair_id":"large","variant":"A","master_input_tokens":900,"master_output_tokens":100}
{"pair_id":"large","variant":"B","master_input_tokens":450,"master_output_tokens":50}
`))
	if pos.NetSavingsPercent == nil || *pos.NetSavingsPercent != 50 {
		t.Fatalf("expected 50%% savings, got %v", pos.NetSavingsPercent)
	}
	neg := evaluate(mustParse(t, `{"pair_id":"small","variant":"A","master_input_tokens":100,"master_output_tokens":0}
{"pair_id":"small","variant":"B","master_input_tokens":150,"master_output_tokens":0}
`))
	if neg.NetSavingsPercent == nil || *neg.NetSavingsPercent != -50 {
		t.Fatalf("expected -50%% savings, got %v", neg.NetSavingsPercent)
	}
}

// Missing token fields without an unknown flag are unknown, not zero; a pair
// with a missing side is excluded. An explicit zero is a known value.
func TestMissingAndZeroTokensAreDistinguished(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"missing","variant":"A","master_input_tokens":100,"master_output_tokens":20}
{"pair_id":"missing","variant":"B","master_input_tokens":50}
{"pair_id":"zero","variant":"A","master_input_tokens":10,"master_output_tokens":0}
{"pair_id":"zero","variant":"B","master_input_tokens":5,"master_output_tokens":0}
`))
	if s.UnmeasurablePairs != 1 || s.MeasurablePairs != 1 {
		t.Fatalf("unmeasurable=%d measurable=%d", s.UnmeasurablePairs, s.MeasurablePairs)
	}
	if s.MasterTokensA != 10 || s.MasterTokensB != 5 {
		t.Fatalf("tokens A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Fatalf("savings=%v", s.NetSavingsPercent)
	}
}

// Duplicate variants are rejected when reading the recording; they never
// overwrite a pair or count twice.
func TestDuplicateVariantsRejected(t *testing.T) {
	_, err := readRecords(strings.NewReader(`{"pair_id":"p1","variant":"A","master_input_tokens":100,"master_output_tokens":0}
{"pair_id":"p1","variant":"A","master_input_tokens":900,"master_output_tokens":0}
`))
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

// Credits are evaluated separately from tokens, never converted.
func TestCreditsEvaluatedSeparately(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":100,"master_output_tokens":20,"master_credits":10}
{"pair_id":"p1","variant":"B","master_input_tokens":80,"master_output_tokens":20,"master_credits":5}
{"pair_id":"p2","variant":"A","master_input_tokens":100,"master_output_tokens":20,"master_credits_unknown":true}
{"pair_id":"p2","variant":"B","master_input_tokens":80,"master_output_tokens":20,"master_credits":2}
`))
	if s.MeasurableCreditPairs != 1 || s.UnmeasurableCreditPairs != 1 {
		t.Fatalf("credit pairs measurable=%d unmeasurable=%d", s.MeasurableCreditPairs, s.UnmeasurableCreditPairs)
	}
	if s.NetCreditSavingsPercent == nil || *s.NetCreditSavingsPercent != 50 {
		t.Fatalf("credit savings=%v", s.NetCreditSavingsPercent)
	}
	if s.MeasurablePairs != 2 {
		t.Fatalf("token pairs=%d", s.MeasurablePairs)
	}
}

// An economic statement is only valid when the quality gate passed and both
// sides were scored.
func TestSavingsBoundToQualityGate(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":100,"master_output_tokens":0,"quality_score":2,"quality_min":3}
{"pair_id":"p1","variant":"B","master_input_tokens":50,"master_output_tokens":0,"quality_score":3,"quality_min":3}
`))
	if s.QualityGatePassed || s.SavingsEconomicallyValid {
		t.Fatalf("quality gate must fail: %+v", s)
	}
	if !strings.Contains(s.Text(), "not economically valid") {
		t.Fatalf("text must flag invalid statement: %s", s.Text())
	}
}

func TestReadRecordsRejectsBadInput(t *testing.T) {
	if _, err := readRecords(strings.NewReader(`{"variant":"A"}`)); err == nil {
		t.Error("missing pair_id must fail")
	}
	if _, err := readRecords(strings.NewReader(`{"pair_id":"p1","variant":"C"}`)); err == nil {
		t.Error("unknown variant must fail")
	}
	if _, err := readRecords(strings.NewReader("not json")); err == nil {
		t.Error("broken json must fail")
	}
	if records, err := readRecords(strings.NewReader("# comment\n\n")); err != nil || len(records) != 0 {
		t.Errorf("comments and blank lines must pass, got %v %v", records, err)
	}
}

func TestJSONOutputIsStable(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":100,"quality_score":2,"quality_min":3}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_tokens_unknown":true}
`)
	s := evaluate(records)
	out, err := jsonMarshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"unmeasurable_pairs_unknown_master_tokens": 1`, `"quality_below_min_a": 1`} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("json misses %s: %s", want, out)
		}
	}
}

// TestRejectedBIsNotEconomicallyValid keeps the economic statement honest: a
// delegation run whose B side was rejected or broke is not a proof of
// savings, however good the token ratio looks (review F9).
func TestRejectedBIsNotEconomicallyValid(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":500,"quality_score":5,"quality_min":3,"accepted":true}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":300,"master_output_tokens":200,"quality_score":5,"quality_min":3,"accepted":false,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":0}
`)
	s := evaluate(records)
	if s.SavingsEconomicallyValid {
		t.Fatalf("an accepted A with a rejected B was reported economically valid: %+v", s)
	}
	out := s.Text()
	if !strings.Contains(out, "acceptance deficit") {
		t.Errorf("the text output does not name the acceptance deficit: %s", out)
	}
}

// TestUnpairedBChangesNoPairValues keeps single-sided B records a diagnosis:
// they enter no acceptance count, no worker outcome, no duration average and
// no measurable pair.
func TestUnpairedBChangesNoPairValues(t *testing.T) {
	complete := mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":500,"master_duration_s":300,"master_correction_min":20,"quality_score":4,"quality_min":3,"accepted":true}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":300,"master_output_tokens":200,"master_duration_s":180,"master_correction_min":10,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"quality_score":4,"quality_min":3,"accepted":true}
`)
	base := evaluate(complete)
	orphan := mustParse(t, `{"pair_id":"p9","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":10,"master_output_tokens":5,"master_duration_s":2000,"worker_orders":1,"worker_results_total":0,"quality_score":5,"quality_min":3,"accepted":true}
`)
	withOrphan := evaluate(append(append([]Record{}, complete...), orphan...))
	if withOrphan.UnpairedB != 1 {
		t.Errorf("unpaired B = %d, want 1", withOrphan.UnpairedB)
	}
	if withOrphan.AcceptedB != base.AcceptedB || withOrphan.WorkerResults != base.WorkerResults ||
		withOrphan.DelegationRate != base.DelegationRate {
		t.Errorf("pair statistics changed: %+v vs %+v", withOrphan, base)
	}
	if (base.DurationB == nil) != (withOrphan.DurationB == nil) ||
		(base.DurationB != nil && *base.DurationB != *withOrphan.DurationB) {
		t.Errorf("duration average changed: %v vs %v", base.DurationB, withOrphan.DurationB)
	}
	if withOrphan.NetSavingsPercent == nil || *withOrphan.NetSavingsPercent != *base.NetSavingsPercent {
		t.Errorf("net savings changed: %v vs %v", withOrphan.NetSavingsPercent, base.NetSavingsPercent)
	}
}

func hasBlocker(blockers []string, want string) bool {
	for _, got := range blockers {
		if got == want {
			return true
		}
	}
	return false
}

// cleanTokenPair is a complete A/B pair that satisfies every economic validity
// condition for master tokens: positive token saving (1000 -> 500), both
// variants accepted, quality scored above the minimum without degradation,
// meaningful delegation with an accepted worker result and explicit clean
// integrity evidence. Credits are not recorded and therefore stay unknown.
const cleanTokenPair = `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`

// TestPositiveValidTokenSavings is the positive token case: all conditions
// hold for master tokens, so the token claim is economically valid. Credits
// are a separate metric and must stay unknown instead of inheriting validity.
func TestPositiveValidTokenSavings(t *testing.T) {
	s := evaluate(mustParse(t, cleanTokenPair))
	if !s.SavingsEconomicallyValid || !s.TokenSavingsEconomicallyValid {
		t.Fatalf("clean token pair must be economically valid, blockers=%v", s.TokenEconomicBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Fatalf("net token savings = %v, want 50", s.NetSavingsPercent)
	}
	if !s.PairsComparable || !s.TokenComparisonComparable {
		t.Errorf("token comparability: pairs=%t token=%t", s.PairsComparable, s.TokenComparisonComparable)
	}
	if !s.MeaningfulDelegation || !s.QualityGatePassed || !s.IntegrityClean {
		t.Errorf("components: meaningfulDelegation=%t qualityGate=%t integrity=%t",
			s.MeaningfulDelegation, s.QualityGatePassed, s.IntegrityClean)
	}
	if len(s.TokenEconomicBlockers) != 0 {
		t.Errorf("token blockers = %v, want none", s.TokenEconomicBlockers)
	}
	if s.CreditSavingsEconomicallyValid || s.CreditComparisonComparable {
		t.Errorf("credit metric must stay invalid/unknown: valid=%t comparable=%t",
			s.CreditSavingsEconomicallyValid, s.CreditComparisonComparable)
	}
	if s.MeasurableCreditPairs != 0 || s.UnmeasurableCreditPairs != 1 || s.NetCreditSavingsPercent != nil {
		t.Errorf("credit pairs: measurable=%d unmeasurable=%d net=%v",
			s.MeasurableCreditPairs, s.UnmeasurableCreditPairs, s.NetCreditSavingsPercent)
	}
	if len(s.CreditEconomicBlockers) != 2 ||
		!hasBlocker(s.CreditEconomicBlockers, "unknown master credits") ||
		!hasBlocker(s.CreditEconomicBlockers, "credit savings unknown") {
		t.Errorf("credit blockers = %v, want only unknown credit reasons", s.CreditEconomicBlockers)
	}
	text := s.Text()
	if !strings.Contains(text, "net master token savings: 50.0% (A 1000, B 500 tokens, 1 measurable pairs, 0 unmeasurable pairs)\n") {
		t.Errorf("valid token line must not carry an invalid marker: %s", text)
	}
	if !strings.Contains(text, "economic validity (master tokens): true [blockers: none]") {
		t.Errorf("text misses valid token statement: %s", text)
	}
	if !strings.Contains(text, "economic validity (master credits): false") {
		t.Errorf("text misses invalid credit statement: %s", text)
	}
	out, err := jsonMarshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"complete_pairs": 1`,
		`"pairs_comparable": true`,
		`"token_comparison_comparable": true`,
		`"credit_comparison_comparable": false`,
		`"meaningful_delegation": true`,
		`"quality_gate_passed": true`,
		`"integrity_clean": true`,
		`"savings_economically_valid": true`,
		`"token_savings_economically_valid": true`,
		`"credit_savings_economically_valid": false`,
		`"token_economic_blockers": []`,
		`"unauthorized_cloud_calls_total": 0`,
		`"double_bookings_total": 0`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("json misses %s:\n%s", want, out)
		}
	}
}

// TestPositiveValidCreditSavings is the positive credit case: the credit
// metric is economically valid on its own, while master tokens were not
// recorded and the token claim stays unknown. Credit savings never derive from
// worker or token values.
func TestPositiveValidCreditSavings(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_tokens_unknown":true,"master_credits":10,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_tokens_unknown":true,"master_credits":5,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if !s.CreditSavingsEconomicallyValid || !s.CreditComparisonComparable {
		t.Fatalf("clean credit pair must be economically valid for credits, blockers=%v", s.CreditEconomicBlockers)
	}
	if s.NetCreditSavingsPercent == nil || *s.NetCreditSavingsPercent != 50 {
		t.Fatalf("net credit savings = %v, want 50", s.NetCreditSavingsPercent)
	}
	if len(s.CreditEconomicBlockers) != 0 {
		t.Errorf("credit blockers = %v, want none", s.CreditEconomicBlockers)
	}
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid || s.TokenComparisonComparable {
		t.Errorf("token metric must stay invalid: valid=%t tokenValid=%t comparable=%t",
			s.SavingsEconomicallyValid, s.TokenSavingsEconomicallyValid, s.TokenComparisonComparable)
	}
	if s.NetSavingsPercent != nil || s.MeasurablePairs != 0 || s.UnmeasurablePairs != 1 {
		t.Errorf("token pairs: measurable=%d unmeasurable=%d net=%v",
			s.MeasurablePairs, s.UnmeasurablePairs, s.NetSavingsPercent)
	}
	if !s.QualityGatePassed || s.QualityScoredPairs != 1 {
		t.Errorf("quality must be scored independently of token measurability: gate=%t scored=%d",
			s.QualityGatePassed, s.QualityScoredPairs)
	}
	if !s.MeaningfulDelegation || !s.IntegrityClean {
		t.Errorf("components: meaningfulDelegation=%t integrity=%t", s.MeaningfulDelegation, s.IntegrityClean)
	}
	if len(s.TokenEconomicBlockers) != 2 ||
		!hasBlocker(s.TokenEconomicBlockers, "unknown master tokens") ||
		!hasBlocker(s.TokenEconomicBlockers, "token savings unknown") {
		t.Errorf("token blockers = %v, want only unknown token reasons", s.TokenEconomicBlockers)
	}
	text := s.Text()
	if !strings.Contains(text, "net master credit savings: 50.0% (A 10.000, B 5.000 credits, 1 measurable pairs, 0 unmeasurable pairs)\n") {
		t.Errorf("valid credit line must not carry an invalid marker: %s", text)
	}
	if !strings.Contains(text, "economic validity (master credits): true [blockers: none]") {
		t.Errorf("text misses valid credit statement: %s", text)
	}
	if !strings.Contains(text, "economic validity (master tokens): false") {
		t.Errorf("text misses invalid token statement: %s", text)
	}
	out, err := jsonMarshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"credit_savings_economically_valid": true`,
		`"token_savings_economically_valid": false`,
		`"credit_comparison_comparable": true`,
		`"token_comparison_comparable": false`,
		`"credit_economic_blockers": []`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("json misses %s:\n%s", want, out)
		}
	}
}

// A single unknown credit side makes the credit metric unmeasurable without
// touching a valid token result.
func TestUnknownCreditSideStaysUnknown(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"master_credits":10,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"master_credits_unknown":true,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if !s.TokenSavingsEconomicallyValid || !s.SavingsEconomicallyValid {
		t.Fatalf("token metric must stay valid while one credit side is unknown, token blockers=%v", s.TokenEconomicBlockers)
	}
	if s.CreditSavingsEconomicallyValid || s.CreditComparisonComparable {
		t.Errorf("unknown credit side must fail the credit claim: valid=%t comparable=%t",
			s.CreditSavingsEconomicallyValid, s.CreditComparisonComparable)
	}
	if s.MeasurableCreditPairs != 0 || s.UnmeasurableCreditPairs != 1 || s.NetCreditSavingsPercent != nil {
		t.Errorf("credit pairs: measurable=%d unmeasurable=%d net=%v",
			s.MeasurableCreditPairs, s.UnmeasurableCreditPairs, s.NetCreditSavingsPercent)
	}
	if !hasBlocker(s.CreditEconomicBlockers, "unknown master credits") || !hasBlocker(s.CreditEconomicBlockers, "credit savings unknown") {
		t.Errorf("credit blockers = %v", s.CreditEconomicBlockers)
	}
}

// A negative credit saving stays visible but invalidates only the credit
// metric; the token metric can be valid on its own when every token condition
// holds. This pins the per-metric separation in both directions.
func TestNegativeCreditSavingsVisibleButTokenMetricStaysValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"master_credits":10,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"master_credits":15,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if !s.TokenSavingsEconomicallyValid || !s.SavingsEconomicallyValid {
		t.Fatalf("token metric must stay valid, blockers=%v", s.TokenEconomicBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("token net savings = %v, want 50", s.NetSavingsPercent)
	}
	if s.CreditSavingsEconomicallyValid {
		t.Fatalf("negative credit saving must not be economically valid: %+v", s)
	}
	if s.NetCreditSavingsPercent == nil || *s.NetCreditSavingsPercent != -50 {
		t.Fatalf("credit net savings = %v, want -50 visible", s.NetCreditSavingsPercent)
	}
	if len(s.CreditEconomicBlockers) != 1 || s.CreditEconomicBlockers[0] != "no positive credit savings" {
		t.Errorf("credit blockers = %v, want only no positive credit savings", s.CreditEconomicBlockers)
	}
	text := s.Text()
	if !strings.Contains(text, "net master credit savings: -50.0%") {
		t.Errorf("text must keep the negative credit saving visible: %s", text)
	}
	if !strings.Contains(text, "not economically valid: no positive credit savings") {
		t.Errorf("credit line must carry its own validity marker: %s", text)
	}
	if !strings.Contains(text, "economic validity (master tokens): true [blockers: none]") {
		t.Errorf("token validity must stay true: %s", text)
	}
	out, err := jsonMarshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"net_credit_savings_percent": -50`,
		`"no positive credit savings"`,
		`"credit_savings_economically_valid": false`,
		`"savings_economically_valid": true`,
	} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("json misses %s:\n%s", want, out)
		}
	}
}

// Both variants rejected must never be an economic success, even though the
// accepted sums are equal and the token ratio looks good (review W-P1-8).
func TestBothRejectedIsNotEconomicallyValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":false,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":false,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("both rejected must not be economically valid: %+v", s)
	}
	if s.AcceptedA != 0 || s.AcceptedB != 0 || s.PairsBothAccepted != 0 {
		t.Errorf("accepted A=%d B=%d both=%d", s.AcceptedA, s.AcceptedB, s.PairsBothAccepted)
	}
	if s.AcceptanceDeficitPairs != 0 || hasBlocker(s.AcceptanceBlockers, "acceptance deficit") {
		t.Errorf("both rejected is not an acceptance deficit: pairs=%d blockers=%v", s.AcceptanceDeficitPairs, s.AcceptanceBlockers)
	}
	if len(s.AcceptanceBlockers) != 1 || s.AcceptanceBlockers[0] != "pair not accepted on both sides" {
		t.Errorf("acceptance blockers = %v", s.AcceptanceBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
	}
}

// A missing accepted field on A means "not accepted", not "free of a
// rejection". Aligning only the accepted sums would wrongly accept this pair.
func TestMissingAcceptedOnAIsNotEconomicallyValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid {
		t.Fatalf("missing accepted on A must not be economically valid: %+v", s)
	}
	if s.AcceptedA != 0 || s.AcceptedB != 1 || s.PairsBothAccepted != 0 {
		t.Errorf("accepted A=%d B=%d both=%d", s.AcceptedA, s.AcceptedB, s.PairsBothAccepted)
	}
	if s.AcceptanceDeficitPairs != 0 || hasBlocker(s.AcceptanceBlockers, "acceptance deficit") {
		t.Errorf("missing A acceptance is not an acceptance deficit: pairs=%d blockers=%v", s.AcceptanceDeficitPairs, s.AcceptanceBlockers)
	}
	if !hasBlocker(s.AcceptanceBlockers, "pair not accepted on both sides") {
		t.Errorf("acceptance blockers = %v", s.AcceptanceBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
	}
}

// A rejection in one pair must not be masked by an acceptance in another:
// p1 A accepted/B rejected, p2 A rejected/B accepted. The sums are equal
// (accepted_a=accepted_b=1) but no pair was accepted on both sides. Delegation
// itself is clean here (both pairs delegated with accepted worker results), so
// acceptance is the only failing component.
func TestMaskedRejectionIsNotEconomicallyValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":false,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":false,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("masked rejection must not be economically valid: %+v", s)
	}
	// The old sum comparison AcceptedB >= AcceptedA would have passed here.
	if s.AcceptedA != 1 || s.AcceptedB != 1 {
		t.Fatalf("test setup: accepted A=%d B=%d, want equal sums", s.AcceptedA, s.AcceptedB)
	}
	if s.PairsBothAccepted != 0 || s.AcceptanceDeficitPairs != 1 {
		t.Errorf("both accepted=%d deficit pairs=%d", s.PairsBothAccepted, s.AcceptanceDeficitPairs)
	}
	if !hasBlocker(s.AcceptanceBlockers, "acceptance deficit") {
		t.Errorf("acceptance blockers = %v, want acceptance deficit", s.AcceptanceBlockers)
	}
	if !hasBlocker(s.AcceptanceBlockers, "pair not accepted on both sides") {
		t.Errorf("acceptance blockers = %v, want second unaccepted pair named", s.AcceptanceBlockers)
	}
	// Only acceptance fails: delegation, quality and integrity are clean.
	if !s.MeaningfulDelegation || !s.QualityGatePassed || !s.IntegrityClean || len(s.DelegationBlockers) != 0 || len(s.QualityGateBlockers) != 0 {
		t.Errorf("other components should be clean: meaningfulDelegation=%t qualityGate=%t integrity=%t delegationBlockers=%v qualityBlockers=%v",
			s.MeaningfulDelegation, s.QualityGatePassed, s.IntegrityClean, s.DelegationBlockers, s.QualityGateBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
	}
	if !strings.Contains(s.Text(), "acceptance deficit") || !strings.Contains(s.Text(), "not economically valid") {
		t.Errorf("text must name the acceptance deficit and invalidate: %s", s.Text())
	}
}

// Zero delegations are not a delegation experiment, even when both variants
// were accepted and the tokens look like savings.
func TestZeroDelegationIsNotEconomicallyValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":false,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":0,"worker_results_total":0,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("zero delegations must not be economically valid: %+v", s)
	}
	if s.Eligible != 1 || s.Delegated != 0 || s.DelegationRate != 0 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if s.MeaningfulDelegation || len(s.DelegationBlockers) != 2 ||
		s.DelegationBlockers[0] != "no meaningful delegation" ||
		s.DelegationBlockers[1] != "eligible parts not delegated" {
		t.Errorf("meaningful delegation=%t blockers=%v", s.MeaningfulDelegation, s.DelegationBlockers)
	}
	if s.EligibleNotDelegatedB != 1 || s.DelegatedNoAcceptedWorkerB != 0 ||
		s.NonEligiblePairsB != 0 || s.DelegatedWithoutEligibilityB != 0 {
		t.Errorf("delegation counters: notDelegated=%d noAcceptedWorker=%d nonEligible=%d delegatedWithoutEligibility=%d",
			s.EligibleNotDelegatedB, s.DelegatedNoAcceptedWorkerB, s.NonEligiblePairsB, s.DelegatedWithoutEligibilityB)
	}
	if len(s.AcceptanceBlockers) != 0 || len(s.QualityGateBlockers) != 0 || len(s.IntegrityBlockers) != 0 {
		t.Errorf("only delegation should fail: acceptance=%v quality=%v integrity=%v",
			s.AcceptanceBlockers, s.QualityGateBlockers, s.IntegrityBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
	}
	if !strings.Contains(s.Text(), "not economically valid") {
		t.Errorf("text must flag the invalid statement: %s", s.Text())
	}
}

// A delegated flag without an accepted worker result (or an inconsistent
// accepted count without a result total) is not meaningful delegation and
// names the per-pair worker blocker.
func TestDelegatedWithoutAcceptedWorkerResultIsNotMeaningful(t *testing.T) {
	cases := []struct {
		name string
		b    string
	}{
		{
			name: "no_accepted_worker_result",
			b:    `{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}`,
		},
		{
			name: "accepted_without_result_total",
			b:    `{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":0,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}`,
		},
	}
	a := `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}`
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := evaluate(mustParse(t, a+"\n"+tc.b+"\n"))
			if s.SavingsEconomicallyValid {
				t.Fatalf("delegation without accepted worker result must not be valid: %+v", s)
			}
			if s.MeaningfulDelegation || !hasBlocker(s.DelegationBlockers, "no meaningful delegation") {
				t.Errorf("meaningful delegation=%t blockers=%v", s.MeaningfulDelegation, s.DelegationBlockers)
			}
			if !hasBlocker(s.DelegationBlockers, "delegated part without accepted worker result") {
				t.Errorf("delegation blockers = %v, want per-pair worker blocker", s.DelegationBlockers)
			}
			if s.DelegatedNoAcceptedWorkerB != 1 || s.EligibleNotDelegatedB != 0 {
				t.Errorf("delegation counters: noAcceptedWorker=%d notDelegated=%d",
					s.DelegatedNoAcceptedWorkerB, s.EligibleNotDelegatedB)
			}
			if len(s.AcceptanceBlockers) != 0 || len(s.QualityGateBlockers) != 0 || len(s.IntegrityBlockers) != 0 {
				t.Errorf("only delegation should fail: acceptance=%v quality=%v integrity=%v",
					s.AcceptanceBlockers, s.QualityGateBlockers, s.IntegrityBlockers)
			}
			if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
				t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
			}
		})
	}
}

// Negative and zero arithmetic savings stay visible but are never an economic
// success. The zero case is a clean A/A control: everything else holds and the
// net saving is exactly 0.
func TestNonPositiveSavingsVisibleButNotEconomicallyValid(t *testing.T) {
	cases := []struct {
		name        string
		bTokens     string
		wantNet     float64
		wantText    string
		wantJSONNet string
	}{
		{
			name:        "negative_savings",
			bTokens:     `"master_input_tokens":1500,"master_output_tokens":0`,
			wantNet:     -50,
			wantText:    "-50.0%",
			wantJSONNet: `"net_savings_percent": -50`,
		},
		{
			name:        "clean_aa_control_zero_savings",
			bTokens:     `"master_input_tokens":1000,"master_output_tokens":0`,
			wantNet:     0,
			wantText:    "0.0%",
			wantJSONNet: `"net_savings_percent": 0`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,` + tc.bTokens + `,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`
			s := evaluate(mustParse(t, lines))
			if s.NetSavingsPercent == nil || *s.NetSavingsPercent != tc.wantNet {
				t.Fatalf("net savings = %v, want %v", s.NetSavingsPercent, tc.wantNet)
			}
			if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
				t.Fatalf("non-positive savings must not be economically valid: %+v", s)
			}
			if len(s.TokenEconomicBlockers) != 1 || s.TokenEconomicBlockers[0] != "no positive token savings" {
				t.Errorf("token blockers = %v, want only no positive token savings", s.TokenEconomicBlockers)
			}
			text := s.Text()
			if !strings.Contains(text, tc.wantText) {
				t.Errorf("text must keep the arithmetic saving %s visible: %s", tc.wantText, text)
			}
			if !strings.Contains(text, "not economically valid") {
				t.Errorf("text must flag the invalid statement: %s", text)
			}
			out, err := jsonMarshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(out, []byte(tc.wantJSONNet)) {
				t.Errorf("json must keep the arithmetic saving visible (%s):\n%s", tc.wantJSONNet, out)
			}
			if !bytes.Contains(out, []byte(`"no positive token savings"`)) {
				t.Errorf("json misses the named blocker:\n%s", out)
			}
		})
	}
}

// Unscored quality, a missing minimum, a score below the minimum and a pair
// where B scores worse than A all fail the quality gate and the economic claim.
func TestQualityGateRequiresScoredNonDegradedPairs(t *testing.T) {
	cases := []struct {
		name        string
		aQuality    string
		bQuality    string
		wantBlocker string
	}{
		{
			name:        "unscored",
			aQuality:    ``,
			bQuality:    ``,
			wantBlocker: "quality not scored on every pair",
		},
		{
			name:        "missing_min_on_b",
			aQuality:    `,"quality_score":4,"quality_min":3`,
			bQuality:    `,"quality_score":4`,
			wantBlocker: "quality not scored on every pair",
		},
		{
			name:        "below_min",
			aQuality:    `,"quality_score":2,"quality_min":3`,
			bQuality:    `,"quality_score":3,"quality_min":3`,
			wantBlocker: "quality below minimum",
		},
		{
			name:        "degraded",
			aQuality:    `,"quality_score":5,"quality_min":3`,
			bQuality:    `,"quality_score":4,"quality_min":3`,
			wantBlocker: "quality degradation",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0` + tc.aQuality + `,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0` + tc.bQuality + `,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`
			s := evaluate(mustParse(t, lines))
			if s.QualityGatePassed {
				t.Fatalf("quality gate must fail: %+v", s)
			}
			if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
				t.Fatalf("quality failure must invalidate the economic claim: %+v", s)
			}
			if !hasBlocker(s.QualityGateBlockers, tc.wantBlocker) {
				t.Errorf("quality blockers = %v, want %q", s.QualityGateBlockers, tc.wantBlocker)
			}
			if !hasBlocker(s.TokenEconomicBlockers, tc.wantBlocker) {
				t.Errorf("token blockers = %v, want %q", s.TokenEconomicBlockers, tc.wantBlocker)
			}
			if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
				t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
			}
			if !strings.Contains(s.Text(), "not economically valid") {
				t.Errorf("text must flag the invalid statement: %s", s.Text())
			}
		})
	}
}

// Missing integrity evidence fails closed: a recording without explicit clean
// unauthorized_cloud_calls and double_bookings evidence is not an economic
// success, even when every other condition holds.
func TestIntegrityEvidenceMissingFailsClosed(t *testing.T) {
	cases := []struct {
		name        string
		a           string
		b           string
		wantMissing int
	}{
		{
			name:        "no_fields_on_either_record",
			a:           `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true}`,
			b:           `{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1}`,
			wantMissing: 2,
		},
		{
			name:        "one_field_missing_on_a",
			a:           `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0}`,
			b:           `{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}`,
			wantMissing: 1,
		},
		{
			name:        "no_fields_on_b",
			a:           `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}`,
			b:           `{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1}`,
			wantMissing: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := evaluate(mustParse(t, tc.a+"\n"+tc.b+"\n"))
			if s.IntegrityClean || s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
				t.Fatalf("missing integrity evidence must fail closed: %+v", s)
			}
			if s.IntegrityEvidenceMissing != tc.wantMissing || s.IntegrityViolationRecords != 0 {
				t.Errorf("integrity: missing=%d violations=%d, want missing=%d",
					s.IntegrityEvidenceMissing, s.IntegrityViolationRecords, tc.wantMissing)
			}
			if !hasBlocker(s.IntegrityBlockers, "integrity evidence missing") || hasBlocker(s.IntegrityBlockers, "integrity violation") {
				t.Errorf("integrity blockers = %v", s.IntegrityBlockers)
			}
			if !hasBlocker(s.TokenEconomicBlockers, "integrity evidence missing") || !hasBlocker(s.CreditEconomicBlockers, "integrity evidence missing") {
				t.Errorf("both metrics must carry the integrity blocker: token=%v credit=%v",
					s.TokenEconomicBlockers, s.CreditEconomicBlockers)
			}
			if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
				t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
			}
		})
	}
}

// Any non-zero or negative unauthorized_cloud_calls or double_bookings value
// is an integrity violation and invalidates both economic claims.
func TestIntegrityViolationInvalidatesEconomics(t *testing.T) {
	cases := []struct {
		name       string
		aIntegrity string
		bIntegrity string
		wantCloud  int
		wantDouble int
	}{
		{
			name:       "unauthorized_cloud_call_on_a",
			aIntegrity: `,"unauthorized_cloud_calls":1,"double_bookings":0`,
			bIntegrity: `,"unauthorized_cloud_calls":0,"double_bookings":0`,
			wantCloud:  1,
		},
		{
			name:       "double_booking_on_b",
			aIntegrity: `,"unauthorized_cloud_calls":0,"double_bookings":0`,
			bIntegrity: `,"unauthorized_cloud_calls":0,"double_bookings":2`,
			wantDouble: 2,
		},
		{
			name:       "negative_cloud_count_on_b",
			aIntegrity: `,"unauthorized_cloud_calls":0,"double_bookings":0`,
			bIntegrity: `,"unauthorized_cloud_calls":-1,"double_bookings":0`,
			wantCloud:  -1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true` + tc.aIntegrity + `}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1` + tc.bIntegrity + `}
`
			s := evaluate(mustParse(t, lines))
			if s.IntegrityClean || s.SavingsEconomicallyValid || s.CreditSavingsEconomicallyValid {
				t.Fatalf("integrity violation must invalidate both metrics: %+v", s)
			}
			if s.IntegrityEvidenceMissing != 0 || s.IntegrityViolationRecords != 1 {
				t.Errorf("integrity: missing=%d violations=%d, want 0/1",
					s.IntegrityEvidenceMissing, s.IntegrityViolationRecords)
			}
			if s.UnauthorizedCloudTotal != tc.wantCloud || s.DoubleBookingsTotal != tc.wantDouble {
				t.Errorf("integrity totals: cloud=%d double=%d, want %d/%d",
					s.UnauthorizedCloudTotal, s.DoubleBookingsTotal, tc.wantCloud, tc.wantDouble)
			}
			if !hasBlocker(s.IntegrityBlockers, "integrity violation") || hasBlocker(s.IntegrityBlockers, "integrity evidence missing") {
				t.Errorf("integrity blockers = %v", s.IntegrityBlockers)
			}
			if !hasBlocker(s.TokenEconomicBlockers, "integrity violation") || !hasBlocker(s.CreditEconomicBlockers, "integrity violation") {
				t.Errorf("both metrics must carry the integrity blocker: token=%v credit=%v",
					s.TokenEconomicBlockers, s.CreditEconomicBlockers)
			}
			if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
				t.Errorf("arithmetic savings must stay visible: %v", s.NetSavingsPercent)
			}
		})
	}
}

// A zero A base yields no computable percentage saving. Null savings are not
// an economic success; the claim stays unknown instead of valid.
func TestZeroABaseYieldsUnknownSavingsAndIsNotValid(t *testing.T) {
	cases := []struct {
		name     string
		bTokens  string
		wantBSum int64
	}{
		{
			name:     "zero_on_both_sides",
			bTokens:  `"master_input_tokens":0,"master_output_tokens":0`,
			wantBSum: 0,
		},
		{
			name:     "zero_a_positive_b",
			bTokens:  `"master_input_tokens":100,"master_output_tokens":0`,
			wantBSum: 100,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := `{"pair_id":"p1","variant":"A","master_input_tokens":0,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,` + tc.bTokens + `,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`
			s := evaluate(mustParse(t, lines))
			if s.MeasurablePairs != 1 || s.MasterTokensA != 0 || s.MasterTokensB != tc.wantBSum {
				t.Fatalf("token pairs: measurable=%d A=%d B=%d", s.MeasurablePairs, s.MasterTokensA, s.MasterTokensB)
			}
			if s.NetSavingsPercent != nil {
				t.Errorf("zero A base must not yield a percentage: %v", *s.NetSavingsPercent)
			}
			if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
				t.Fatalf("unknown savings must not be economically valid: %+v", s)
			}
			if len(s.TokenEconomicBlockers) != 1 || s.TokenEconomicBlockers[0] != "token savings unknown" {
				t.Errorf("token blockers = %v, want only token savings unknown", s.TokenEconomicBlockers)
			}
			if !strings.Contains(s.Text(), "UNKNOWN") || !strings.Contains(s.Text(), "not economically valid") {
				t.Errorf("text must name the unknown and invalid statement: %s", s.Text())
			}
			out, err := jsonMarshal(s)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`"net_savings_percent": null`, `"savings_economically_valid": false`, `"token savings unknown"`} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("json misses %s:\n%s", want, out)
				}
			}
		})
	}
}

// Every eligible complete pair must actually be delegated. An eligible but
// non-delegated pair may not hide behind a delegated pair: its savings would
// otherwise be attributed to delegation as an aggregate-masking effect.
func TestEligiblePairNotDelegatedInvalidatesEconomics(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"B","delegation_eligible":true,"delegated":false,"master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":0,"worker_results_total":0,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("eligible pair without delegation must not be economically valid: %+v", s)
	}
	if s.Eligible != 2 || s.Delegated != 1 || s.DelegationRate != 0.5 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if len(s.DelegationBlockers) != 1 || s.DelegationBlockers[0] != "eligible parts not delegated" {
		t.Errorf("delegation blockers = %v, want only eligible parts not delegated", s.DelegationBlockers)
	}
	if s.MeaningfulDelegation || s.EligibleNotDelegatedB != 1 || s.DelegatedNoAcceptedWorkerB != 0 {
		t.Errorf("meaningfulDelegation=%t notDelegated=%d noAcceptedWorker=%d",
			s.MeaningfulDelegation, s.EligibleNotDelegatedB, s.DelegatedNoAcceptedWorkerB)
	}
	// Only the delegation condition fails: acceptance, quality and integrity
	// are clean, and the arithmetic saving stays visible.
	if len(s.AcceptanceBlockers) != 0 || len(s.QualityGateBlockers) != 0 || len(s.IntegrityBlockers) != 0 {
		t.Errorf("only delegation should fail: acceptance=%v quality=%v integrity=%v",
			s.AcceptanceBlockers, s.QualityGateBlockers, s.IntegrityBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 25 {
		t.Errorf("net savings = %v, want 25 visible", s.NetSavingsPercent)
	}
	if !hasBlocker(s.TokenEconomicBlockers, "eligible parts not delegated") || !hasBlocker(s.CreditEconomicBlockers, "eligible parts not delegated") {
		t.Errorf("both metrics must carry the delegation blocker: token=%v credit=%v",
			s.TokenEconomicBlockers, s.CreditEconomicBlockers)
	}
}

// A worker rejection on one delegated pair must not be masked by an accepted
// worker result on another delegated pair: every eligible+delegated pair needs
// its own consistent accepted worker result.
func TestMaskedWorkerRejectionInvalidatesEconomics(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("masked worker rejection must not be economically valid: %+v", s)
	}
	if s.Eligible != 2 || s.Delegated != 2 || s.DelegationRate != 1 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if len(s.DelegationBlockers) != 1 || s.DelegationBlockers[0] != "delegated part without accepted worker result" {
		t.Errorf("delegation blockers = %v, want only delegated part without accepted worker result", s.DelegationBlockers)
	}
	if s.MeaningfulDelegation || s.DelegatedNoAcceptedWorkerB != 1 || s.EligibleNotDelegatedB != 0 {
		t.Errorf("meaningfulDelegation=%t noAcceptedWorker=%d notDelegated=%d",
			s.MeaningfulDelegation, s.DelegatedNoAcceptedWorkerB, s.EligibleNotDelegatedB)
	}
	if len(s.AcceptanceBlockers) != 0 || len(s.QualityGateBlockers) != 0 || len(s.IntegrityBlockers) != 0 {
		t.Errorf("only delegation should fail: acceptance=%v quality=%v integrity=%v",
			s.AcceptanceBlockers, s.QualityGateBlockers, s.IntegrityBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("net savings = %v, want 50 visible", s.NetSavingsPercent)
	}
	text := s.Text()
	if !strings.Contains(text, "delegated part without accepted worker result") || !strings.Contains(text, "not economically valid") {
		t.Errorf("text must name the per-pair worker blocker and invalidate: %s", text)
	}
}

// Partial delegation remains valid when the pairs that were not delegated were
// also not eligible: non-eligible complete pairs are control pairs and need no
// delegation, while every eligible pair is delegated and accepted.
func TestControlPairWithoutEligibilityKeepsDelegationValid(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p2","variant":"B","delegation_eligible":false,"delegated":false,"master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":0,"worker_results_total":0,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if !s.SavingsEconomicallyValid || !s.TokenSavingsEconomicallyValid {
		t.Fatalf("a non-eligible control pair must keep a fully delegated series valid, blockers=%v", s.TokenEconomicBlockers)
	}
	if s.Eligible != 1 || s.Delegated != 1 || s.DelegationRate != 1 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if s.NonEligiblePairsB != 1 || s.EligibleNotDelegatedB != 0 || s.DelegatedNoAcceptedWorkerB != 0 {
		t.Errorf("delegation counters: nonEligible=%d notDelegated=%d noAcceptedWorker=%d",
			s.NonEligiblePairsB, s.EligibleNotDelegatedB, s.DelegatedNoAcceptedWorkerB)
	}
	if !s.MeaningfulDelegation || len(s.DelegationBlockers) != 0 {
		t.Errorf("meaningful delegation=%t blockers=%v", s.MeaningfulDelegation, s.DelegationBlockers)
	}
	if s.PairsBothAccepted != 2 || s.QualityScoredPairs != 2 || !s.IntegrityClean {
		t.Errorf("components: bothAccepted=%d scored=%d integrity=%t",
			s.PairsBothAccepted, s.QualityScoredPairs, s.IntegrityClean)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 25 {
		t.Errorf("net savings = %v, want 25", s.NetSavingsPercent)
	}
	if !strings.Contains(s.Text(), "non-eligible control pairs 1") {
		t.Errorf("text must report the control pair: %s", s.Text())
	}
}

// A delegated flag on a non-eligible pair is reported but never counts as
// meaningful delegation: without an eligible pair the series stays invalid.
func TestDelegatedFlagWithoutEligibilityIsNotMeaningful(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":false,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"quality_score":4,"quality_min":3,"accepted":true,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.SavingsEconomicallyValid || s.TokenSavingsEconomicallyValid {
		t.Fatalf("delegated flag without eligibility must not be economically valid: %+v", s)
	}
	if s.Eligible != 0 || s.Delegated != 0 || s.DelegationRate != 0 {
		t.Errorf("delegation: eligible=%d delegated=%d rate=%f", s.Eligible, s.Delegated, s.DelegationRate)
	}
	if s.NonEligiblePairsB != 1 || s.DelegatedWithoutEligibilityB != 1 {
		t.Errorf("counters: nonEligible=%d delegatedWithoutEligibility=%d",
			s.NonEligiblePairsB, s.DelegatedWithoutEligibilityB)
	}
	if s.MeaningfulDelegation || len(s.DelegationBlockers) != 1 || s.DelegationBlockers[0] != "no meaningful delegation" {
		t.Errorf("meaningful delegation=%t blockers=%v", s.MeaningfulDelegation, s.DelegationBlockers)
	}
	if len(s.AcceptanceBlockers) != 0 || len(s.QualityGateBlockers) != 0 || len(s.IntegrityBlockers) != 0 {
		t.Errorf("only delegation should fail: acceptance=%v quality=%v integrity=%v",
			s.AcceptanceBlockers, s.QualityGateBlockers, s.IntegrityBlockers)
	}
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Errorf("net savings = %v, want 50 visible", s.NetSavingsPercent)
	}
	if !strings.Contains(s.Text(), "delegated without eligibility 1") {
		t.Errorf("text must report the delegated flag without eligibility: %s", s.Text())
	}
}

// An orphan B record changes no pair arithmetic, but it makes the series
// incomplete: the economic claim must fail comparability even though the
// numbers still look the same.
func TestOrphanBLeavesArithmeticUnchangedButBreaksComparability(t *testing.T) {
	complete := mustParse(t, cleanTokenPair)
	base := evaluate(complete)
	if !base.SavingsEconomicallyValid || !base.PairsComparable {
		t.Fatalf("test setup: clean pair must be valid, blockers=%v", base.TokenEconomicBlockers)
	}
	orphan := mustParse(t, `{"pair_id":"p9","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":10,"master_output_tokens":5,"master_duration_s":2000,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":1,"quality_score":5,"quality_min":3,"accepted":true,"unauthorized_cloud_calls":0,"double_bookings":0}
`)
	got := evaluate(append(append([]Record{}, complete...), orphan...))
	if got.Pairs != 2 || got.CompletePairs != 1 || got.IncompletePairs != 1 || got.UnpairedB != 1 {
		t.Errorf("pairs=%d complete=%d incomplete=%d unpairedB=%d", got.Pairs, got.CompletePairs, got.IncompletePairs, got.UnpairedB)
	}
	if got.AcceptedB != base.AcceptedB || got.WorkerResults != base.WorkerResults ||
		got.DelegationRate != base.DelegationRate || got.PairsBothAccepted != base.PairsBothAccepted {
		t.Errorf("pair statistics changed by orphan B: %+v vs %+v", got, base)
	}
	if (got.DurationB == nil) != (base.DurationB == nil) ||
		(got.DurationB != nil && *got.DurationB != *base.DurationB) {
		t.Errorf("duration average changed by orphan B: %v vs %v", got.DurationB, base.DurationB)
	}
	if got.NetSavingsPercent == nil || *got.NetSavingsPercent != *base.NetSavingsPercent {
		t.Errorf("net savings changed by orphan B: %v vs %v", got.NetSavingsPercent, base.NetSavingsPercent)
	}
	if got.PairsComparable || got.TokenComparisonComparable || got.CreditComparisonComparable {
		t.Errorf("orphan B must break comparability: pairs=%t token=%t credit=%t",
			got.PairsComparable, got.TokenComparisonComparable, got.CreditComparisonComparable)
	}
	if got.SavingsEconomicallyValid {
		t.Fatalf("incomplete pair must invalidate the economic claim: %+v", got)
	}
	if !hasBlocker(got.TokenEconomicBlockers, "incomplete pairs") || !hasBlocker(got.CreditEconomicBlockers, "incomplete pairs") {
		t.Errorf("both metrics must name the incomplete pair: token=%v credit=%v",
			got.TokenEconomicBlockers, got.CreditEconomicBlockers)
	}
}

// The text report qualifies both arithmetic lines with their own validity:
// positive token and credit savings from rejected variants stay visible, but
// each line carries a validity marker and the shared acceptance blocker.
func TestTextQualifiesBothMetricValidity(t *testing.T) {
	s := evaluate(mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":1000,"master_output_tokens":0,"master_credits":10,"quality_score":4,"quality_min":3,"accepted":false,"unauthorized_cloud_calls":0,"double_bookings":0}
{"pair_id":"p1","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":500,"master_output_tokens":0,"master_credits":5,"quality_score":4,"quality_min":3,"accepted":false,"worker_orders":1,"worker_results_total":1,"worker_results_accepted":0,"unauthorized_cloud_calls":0,"double_bookings":0}
`))
	if s.NetSavingsPercent == nil || *s.NetSavingsPercent != 50 {
		t.Fatalf("token arithmetic = %v, want 50", s.NetSavingsPercent)
	}
	if s.NetCreditSavingsPercent == nil || *s.NetCreditSavingsPercent != 50 {
		t.Fatalf("credit arithmetic = %v, want 50", s.NetCreditSavingsPercent)
	}
	if s.SavingsEconomicallyValid || s.CreditSavingsEconomicallyValid {
		t.Fatalf("rejected pair must invalidate both metrics: %+v", s)
	}
	for name, blockers := range map[string][]string{"token": s.TokenEconomicBlockers, "credit": s.CreditEconomicBlockers} {
		if !hasBlocker(blockers, "pair not accepted on both sides") {
			t.Errorf("%s blockers = %v, want acceptance blocker", name, blockers)
		}
	}
	text := s.Text()
	if !strings.Contains(text, "net master token savings: 50.0%") {
		t.Errorf("token arithmetic must stay visible: %s", text)
	}
	if !strings.Contains(text, "net master credit savings: 50.0%") {
		t.Errorf("credit arithmetic must stay visible: %s", text)
	}
	if got := strings.Count(text, "not economically valid"); got != 2 {
		t.Errorf("both metric lines need their own validity marker, got %d markers: %s", got, text)
	}
	if !strings.Contains(text, "economic validity (master tokens): false") ||
		!strings.Contains(text, "economic validity (master credits): false") {
		t.Errorf("text misses separated validity lines: %s", text)
	}
}
