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
