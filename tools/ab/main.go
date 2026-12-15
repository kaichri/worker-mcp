// Command ab evaluates a recorded A/B comparison of master work with and
// without worker delegation. It reads one JSON object per line (see
// docs/benchmarks/AB.md, section "Aufzeichnungsformat") and reports the
// pre-registered metrics of the delegation strategy:
//
//   - delegation rate over eligible parts (variant B)
//   - acceptance rate of worker results (variant B)
//   - net master token savings only over unique, complete pairs with both
//     sides known; incomplete pairs and unknown values never enter a sum
//   - net master credit savings separately, never converted into tokens
//   - quality gate: results below the pre-registered minimum per variant
//   - worker failures, timeouts and aborted delegations
//   - master duration and correction effort per variant
//
// Master token or credit values that were not reported stay unknown: a
// missing field is never treated as zero, and pairs with a missing or unknown
// side are excluded from the corresponding savings metric instead of being
// imputed.
//
// Usage: go run ./tools/ab [-json] [records.jsonl]  (default stdin)
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Record is one measured task run in one variant of one pair. Token and
// credit fields are pointers so that a missing value is distinguishable from
// an explicit zero.
type Record struct {
	PairID        string   `json:"pair_id"`
	Variant       string   `json:"variant"` // "A" (self) or "B" (with delegation)
	TaskProfile   string   `json:"task_profile,omitempty"`
	DelegEligible bool     `json:"delegation_eligible,omitempty"`
	Delegated     bool     `json:"delegated,omitempty"`
	Aborted       int      `json:"delegations_aborted,omitempty"` // worker tried, master continued itself
	MasterIn      *int64   `json:"master_input_tokens,omitempty"`
	MasterOut     *int64   `json:"master_output_tokens,omitempty"`
	MasterCredits *float64 `json:"master_credits,omitempty"`
	MasterUnknown bool     `json:"master_tokens_unknown,omitempty"` // master token consumption not reported
	CreditsUnkn   bool     `json:"master_credits_unknown,omitempty"`
	DurationS     float64  `json:"master_duration_s,omitempty"`
	CorrectionMin float64  `json:"master_correction_min,omitempty"`
	WorkerOrders  int      `json:"worker_orders,omitempty"`
	WorkerFailed  int      `json:"worker_orders_failed,omitempty"`
	WorkerTimeout int      `json:"worker_orders_timed_out,omitempty"`
	WorkerAccept  int      `json:"worker_results_accepted,omitempty"`
	WorkerTotal   int      `json:"worker_results_total,omitempty"`
	Accepted      bool     `json:"accepted,omitempty"`
	Quality       int      `json:"quality_score,omitempty"` // pre-registered rubric, 0 means not scored
	QualityMin    int      `json:"quality_min,omitempty"`
}

func main() {
	jsonOut := flag.Bool("json", false, "emit the summary as JSON")
	flag.Parse()
	var r io.Reader = os.Stdin
	if flag.NArg() == 1 {
		f, err := os.Open(flag.Arg(0))
		if err != nil {
			fail(err)
		}
		defer f.Close()
		r = f
	} else if flag.NArg() > 1 {
		fail(fmt.Errorf("usage: ab [-json] [records.jsonl]"))
	}
	records, err := readRecords(r)
	if err != nil {
		fail(err)
	}
	if len(records) == 0 {
		fail(fmt.Errorf("no records"))
	}
	summary := evaluate(records)
	var out []byte
	if *jsonOut {
		out, err = json.MarshalIndent(summary, "", "  ")
	} else {
		out = []byte(summary.Text())
	}
	if err != nil {
		fail(err)
	}
	fmt.Println(string(out))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "ab:", err)
	os.Exit(2)
}

func readRecords(r io.Reader) ([]Record, error) {
	var records []Record
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		var rec Record
		if err := json.Unmarshal([]byte(text), &rec); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if rec.PairID == "" || (rec.Variant != "A" && rec.Variant != "B") {
			return nil, fmt.Errorf("line %d: pair_id and variant A|B required", line)
		}
		key := rec.PairID + "\x00" + rec.Variant
		if seen[key] {
			return nil, fmt.Errorf("line %d: duplicate record for pair %q variant %s", line, rec.PairID, rec.Variant)
		}
		seen[key] = true
		records = append(records, rec)
	}
	return records, scanner.Err()
}

// Summary is the evaluation result of one recorded comparison series.
type Summary struct {
	Pairs                    int      `json:"pairs"`
	Records                  int      `json:"records"`
	IncompletePairs          int      `json:"incomplete_pairs"`
	DuplicateVariants        int      `json:"duplicate_variants"`
	Eligible                 int      `json:"eligible_parts_b"`
	Delegated                int      `json:"delegated_parts_b"`
	DelegationRate           float64  `json:"delegation_rate"`
	WorkerResults            int      `json:"worker_results_b"`
	WorkerAccepted           int      `json:"worker_results_accepted_b"`
	AcceptanceRate           float64  `json:"acceptance_rate"`
	WorkerFailed             int      `json:"worker_orders_failed"`
	WorkerTimeout            int      `json:"worker_orders_timed_out"`
	DelegationsAbort         int      `json:"delegations_aborted"`
	UnmeasurablePairs        int      `json:"unmeasurable_pairs_unknown_master_tokens"`
	MeasurablePairs          int      `json:"measurable_pairs"`
	MasterTokensA            int64    `json:"master_tokens_sum_a"`
	MasterTokensB            int64    `json:"master_tokens_sum_b"`
	NetSavingsPercent        *float64 `json:"net_savings_percent"`
	UnmeasurableCreditPairs  int      `json:"unmeasurable_pairs_unknown_master_credits"`
	MeasurableCreditPairs    int      `json:"measurable_credit_pairs"`
	MasterCreditsA           float64  `json:"master_credits_sum_a"`
	MasterCreditsB           float64  `json:"master_credits_sum_b"`
	NetCreditSavingsPercent  *float64 `json:"net_credit_savings_percent"`
	QualityBelowMinA         int      `json:"quality_below_min_a"`
	QualityBelowMinB         int      `json:"quality_below_min_b"`
	QualityGatePassed        bool     `json:"quality_gate_passed"`
	SavingsEconomicallyValid bool     `json:"savings_economically_valid"`
	// UnpairedB counts B-side records without their A counterpart. They are a
	// diagnosis only: they enter no pair statistic, no acceptance count and no
	// duration average.
	UnpairedB   int      `json:"unpaired_b_records"`
	AcceptedA   int      `json:"accepted_a"`
	AcceptedB   int      `json:"accepted_b"`
	DurationA   *float64 `json:"master_duration_avg_s_a"`
	DurationB   *float64 `json:"master_duration_avg_s_b"`
	CorrectionA *float64 `json:"master_correction_avg_min_a"`
	CorrectionB *float64 `json:"master_correction_avg_min_b"`
	Profiles    []string `json:"task_profiles,omitempty"`
}

func evaluate(records []Record) Summary {
	var s Summary
	seenProfiles := map[string]bool{}
	byPair := map[string]map[string]*Record{}
	byPairCount := map[string]map[string]int{}
	var order []string
	durA, durB, corA, corB := sums{}, sums{}, sums{}, sums{}
	for i := range records {
		rec := &records[i]
		s.Records++
		if rec.TaskProfile != "" && !seenProfiles[rec.TaskProfile] {
			seenProfiles[rec.TaskProfile] = true
			s.Profiles = append(s.Profiles, rec.TaskProfile)
		}
		if _, ok := byPair[rec.PairID]; !ok {
			byPair[rec.PairID] = map[string]*Record{}
			byPairCount[rec.PairID] = map[string]int{}
			order = append(order, rec.PairID)
		}
		byPairCount[rec.PairID][rec.Variant]++
		if byPairCount[rec.PairID][rec.Variant] > 1 {
			s.DuplicateVariants++
			continue
		}
		byPair[rec.PairID][rec.Variant] = rec
	}
	s.Pairs = len(order)
	sort.Strings(s.Profiles)

	// Every A/B statistic — acceptance, worker outcomes, delegation share,
	// durations, corrections, quality counts — is computed exclusively from
	// complete, unique pairs. A single-sided record is a diagnosis (UnpairedB)
	// and enters none of the compared numbers: an orphaned B record must not
	// turn into an acceptance, a duration or a worker outcome.
	var bEligible, bDelegated int
	for _, pair := range order {
		a, hasA := byPair[pair]["A"]
		b, hasB := byPair[pair]["B"]
		if !hasA || !hasB {
			s.IncompletePairs++
			if hasB {
				s.UnpairedB++
			}
			continue
		}
		s.AcceptedA += b2i(a.Accepted)
		if belowMin(*a) {
			s.QualityBelowMinA++
		}
		durA.add(a.DurationS)
		corA.add(a.CorrectionMin)
		if b.DelegEligible {
			bEligible++
			if b.Delegated {
				bDelegated++
			}
		}
		s.WorkerResults += b.WorkerTotal
		s.WorkerAccepted += b.WorkerAccept
		s.WorkerFailed += b.WorkerFailed
		s.WorkerTimeout += b.WorkerTimeout
		s.DelegationsAbort += b.Aborted
		s.AcceptedB += b2i(b.Accepted)
		if belowMin(*b) {
			s.QualityBelowMinB++
		}
		durB.add(b.DurationS)
		corB.add(b.CorrectionMin)
	}
	s.Eligible, s.Delegated = bEligible, bDelegated
	if bEligible > 0 {
		s.DelegationRate = float64(bDelegated) / float64(bEligible)
	}
	if s.WorkerResults > 0 {
		s.AcceptanceRate = float64(s.WorkerAccepted) / float64(s.WorkerResults)
	}

	// Savings are computed exclusively from complete, unique pairs whose
	// metric is known on both sides. An incomplete pair or an unknown value
	// enters neither the numerator nor the denominator.
	qualityScoredPairs := 0
	for _, pair := range order {
		a, hasA := byPair[pair]["A"]
		b, hasB := byPair[pair]["B"]
		if !hasA || !hasB {
			continue
		}
		if tokensKnown(*a) && tokensKnown(*b) {
			s.MeasurablePairs++
			s.MasterTokensA += *a.MasterIn + *a.MasterOut
			s.MasterTokensB += *b.MasterIn + *b.MasterOut
			if a.Quality > 0 && b.Quality > 0 && a.QualityMin > 0 && b.QualityMin > 0 {
				qualityScoredPairs++
			}
		} else {
			s.UnmeasurablePairs++
		}
		if creditsKnown(*a) && creditsKnown(*b) {
			s.MeasurableCreditPairs++
			s.MasterCreditsA += *a.MasterCredits
			s.MasterCreditsB += *b.MasterCredits
		} else {
			s.UnmeasurableCreditPairs++
		}
	}
	if s.MeasurablePairs > 0 && s.MasterTokensA > 0 {
		net := 100 * (1 - float64(s.MasterTokensB)/float64(s.MasterTokensA))
		s.NetSavingsPercent = &net
	}
	if s.MeasurableCreditPairs > 0 && s.MasterCreditsA > 0 {
		net := 100 * (1 - s.MasterCreditsB/s.MasterCreditsA)
		s.NetCreditSavingsPercent = &net
	}
	s.QualityGatePassed = s.QualityBelowMinA == 0 && s.QualityBelowMinB == 0
	// An economic statement needs a passed quality gate, scored quality on
	// every measurable pair, a delegation outcome that is not worse than the
	// undelegated side and no failed, timed out or aborted worker orders. An
	// acceptance deficit or a broken delegation run proves nothing about the
	// economics, however good the token ratio looks.
	s.SavingsEconomicallyValid = s.QualityGatePassed && s.MeasurablePairs > 0 &&
		qualityScoredPairs == s.MeasurablePairs &&
		s.AcceptedB >= s.AcceptedA &&
		s.WorkerFailed == 0 && s.WorkerTimeout == 0 && s.DelegationsAbort == 0
	s.DurationA, s.DurationB = durA.avg(), durB.avg()
	s.CorrectionA, s.CorrectionB = corA.avg(), corB.avg()
	return s
}

// tokensKnown requires both token fields on both sides and no explicit unknown
// flag. Missing fields are unknown, never zero.
func tokensKnown(rec Record) bool {
	return !rec.MasterUnknown && rec.MasterIn != nil && rec.MasterOut != nil
}

// creditsKnown requires an explicit credit value and no unknown flag.
func creditsKnown(rec Record) bool {
	return !rec.CreditsUnkn && rec.MasterCredits != nil
}

func belowMin(rec Record) bool {
	return rec.QualityMin > 0 && rec.Quality > 0 && rec.Quality < rec.QualityMin
}

type sums struct {
	total, n float64
}

func (s *sums) add(v float64) {
	if v <= 0 {
		return
	}
	s.total += v
	s.n++
}

func (s *sums) avg() *float64 {
	if s.n == 0 {
		return nil
	}
	avg := s.total / s.n
	return &avg
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Text renders the summary as a compact human-readable report. Unknown values
// are named as unknown, never replaced by numbers.
func (s Summary) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "A/B evaluation: %d pairs, %d records (%d incomplete, %d duplicate variants)\n",
		s.Pairs, s.Records, s.IncompletePairs, s.DuplicateVariants)
	fmt.Fprintf(&b, "delegation rate (eligible parts, B): %d/%d = %.1f%%\n", s.Delegated, s.Eligible, 100*s.DelegationRate)
	fmt.Fprintf(&b, "worker result acceptance (B): %d/%d = %.1f%%\n", s.WorkerAccepted, s.WorkerResults, 100*s.AcceptanceRate)
	fmt.Fprintf(&b, "worker failures/timeouts/aborted delegations: %d/%d/%d\n", s.WorkerFailed, s.WorkerTimeout, s.DelegationsAbort)
	if s.UnpairedB > 0 {
		fmt.Fprintf(&b, "unpaired B records (diagnosis only, no pair statistic): %d\n", s.UnpairedB)
	}
	if s.NetSavingsPercent != nil {
		fmt.Fprintf(&b, "net master token savings: %.1f%% (A %d, B %d tokens, %d measurable pairs)",
			*s.NetSavingsPercent, s.MasterTokensA, s.MasterTokensB, s.MeasurablePairs)
		if !s.SavingsEconomicallyValid {
			b.WriteString(" [not economically valid: " + s.economicBlocker() + "]")
		}
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "net master token savings: UNKNOWN (A %d, B %d known tokens, %d measurable, %d unmeasurable, %d incomplete pairs)\n",
			s.MasterTokensA, s.MasterTokensB, s.MeasurablePairs, s.UnmeasurablePairs, s.IncompletePairs)
	}
	if s.NetCreditSavingsPercent != nil {
		fmt.Fprintf(&b, "net master credit savings: %.1f%% (A %.3f, B %.3f credits, %d measurable pairs)\n",
			*s.NetCreditSavingsPercent, s.MasterCreditsA, s.MasterCreditsB, s.MeasurableCreditPairs)
	} else {
		fmt.Fprintf(&b, "net master credit savings: UNKNOWN (%d measurable, %d unmeasurable pairs)\n",
			s.MeasurableCreditPairs, s.UnmeasurableCreditPairs)
	}
	fmt.Fprintf(&b, "quality below minimum: A %d, B %d; quality gate passed: %t\n",
		s.QualityBelowMinA, s.QualityBelowMinB, s.QualityGatePassed)
	fmt.Fprintf(&b, "accepted tasks: A %d, B %d\n", s.AcceptedA, s.AcceptedB)
	fmt.Fprintf(&b, "master duration avg: A %s, B %s seconds\n", optSeconds(s.DurationA), optSeconds(s.DurationB))
	fmt.Fprintf(&b, "master correction avg: A %s, B %s minutes\n", optSeconds(s.CorrectionA), optSeconds(s.CorrectionB))
	if len(s.Profiles) > 0 {
		fmt.Fprintf(&b, "task profiles: %s\n", strings.Join(s.Profiles, ", "))
	}
	return strings.TrimRight(b.String(), "\n")
}

// economicBlocker names the first reason why the savings statement is not
// economically valid, so the text output says what is missing.
func (s Summary) economicBlocker() string {
	switch {
	case !s.QualityGatePassed:
		return "quality gate not proven"
	case s.MeasurablePairs == 0:
		return "no measurable pairs"
	case s.WorkerFailed > 0 || s.WorkerTimeout > 0 || s.DelegationsAbort > 0:
		return "broken delegation run"
	case s.AcceptedB < s.AcceptedA:
		return "acceptance deficit"
	default:
		return "quality not scored on every measurable pair"
	}
}

func optSeconds(v *float64) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.1f", *v)
}
