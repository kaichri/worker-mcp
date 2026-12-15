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

// A partial pair (only one variant recorded) is neither measurable nor counted
// as an unknown-token exclusion.
func TestPartialPairsAreExcluded(t *testing.T) {
	records := mustParse(t, `{"pair_id":"p1","variant":"A","master_input_tokens":100}
{"pair_id":"p2","variant":"A","master_input_tokens":100}
{"pair_id":"p2","variant":"B","delegation_eligible":true,"delegated":true,"master_input_tokens":60}
`)
	s := evaluate(records)
	if s.Pairs != 2 || s.MeasurablePairs != 1 || s.UnmeasurablePairs != 0 {
		t.Fatalf("pairs=%d measurable=%d unmeasurable=%d", s.Pairs, s.MeasurablePairs, s.UnmeasurablePairs)
	}
	if s.MasterTokensA != 200 || s.MasterTokensB != 60 {
		t.Errorf("tokens: A=%d B=%d", s.MasterTokensA, s.MasterTokensB)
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
