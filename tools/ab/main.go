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
//   - quality assessment: both sides scored above the pre-registered minimum,
//     no pair with a worse B quality than A
//   - worker failures, timeouts and aborted delegations
//   - master duration and correction effort per variant
//   - integrity evidence: unauthorized cloud calls and double bookings
//
// Arithmetic savings, comparability, quality assessment, integrity and
// economic validity are reported separately, and tokens and credits are
// evaluated separately. An economic savings claim is only valid when every
// necessary condition holds for that metric: comparable complete pairs with
// known master consumption, accepted results on both sides of every pair, no
// quality degradation, meaningful delegation (every eligible part actually
// delegated with a consistent accepted worker result; non-eligible complete
// pairs stay allowed as control pairs) and no failed, timed out or aborted
// orders, a positive net saving, and clean integrity evidence. Missing evidence
// fails closed: it is never treated as clean, accepted or zero.
//
// Master token or credit values that were not reported stay unknown: a
// missing field is never treated as zero, and pairs with a missing or unknown
// side are excluded from the corresponding savings metric instead of being
// imputed. Negative arithmetic savings remain visible even though they are
// not an economic success.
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

// Record is one measured task run in one variant of one pair. Token, credit
// and integrity fields are pointers so that a missing value is distinguishable
// from an explicit zero.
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
	// Integrity evidence per record. Missing fields are unknown evidence and
	// fail closed; an explicit 0 means clean, every non-zero value (including a
	// negative one) is a violation.
	UnauthorizedCloudCalls *int `json:"unauthorized_cloud_calls,omitempty"`
	DoubleBookings         *int `json:"double_bookings,omitempty"`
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

// Summary is the evaluation result of one recorded comparison series. It keeps
// arithmetic savings, comparability, quality assessment, integrity and
// economic validity as separate fields, and reports the token and credit
// metrics separately. The *_blockers slices name every reason why a flag is
// false; they are empty (JSON []) when the corresponding statement holds.
type Summary struct {
	Pairs                 int      `json:"pairs"`
	Records               int      `json:"records"`
	CompletePairs         int      `json:"complete_pairs"`
	IncompletePairs       int      `json:"incomplete_pairs"`
	DuplicateVariants     int      `json:"duplicate_variants"`
	UnpairedA             int      `json:"unpaired_a_records"`
	UnpairedB             int      `json:"unpaired_b_records"`
	PairsComparable       bool     `json:"pairs_comparable"`
	ComparabilityBlockers []string `json:"comparability_blockers"`

	Eligible         int     `json:"eligible_parts_b"`
	Delegated        int     `json:"delegated_parts_b"`
	DelegationRate   float64 `json:"delegation_rate"`
	WorkerResults    int     `json:"worker_results_b"`
	WorkerAccepted   int     `json:"worker_results_accepted_b"`
	AcceptanceRate   float64 `json:"acceptance_rate"`
	WorkerFailed     int     `json:"worker_orders_failed"`
	WorkerTimeout    int     `json:"worker_orders_timed_out"`
	DelegationsAbort int     `json:"delegations_aborted"`
	// Delegation is checked pairwise: every eligible complete pair must be
	// delegated and report a consistent accepted worker result. Non-eligible
	// complete pairs are control pairs; a delegated flag without eligibility is
	// reported but never counts as meaningful delegation.
	NonEligiblePairsB            int      `json:"non_eligible_pairs_b"`
	EligibleNotDelegatedB        int      `json:"eligible_pairs_not_delegated_b"`
	DelegatedNoAcceptedWorkerB   int      `json:"delegated_pairs_without_accepted_worker_b"`
	DelegatedWithoutEligibilityB int      `json:"delegated_parts_without_eligibility_b"`
	MeaningfulDelegation         bool     `json:"meaningful_delegation"`
	DelegationBlockers           []string `json:"delegation_blockers"`

	AcceptedA              int      `json:"accepted_a"`
	AcceptedB              int      `json:"accepted_b"`
	PairsBothAccepted      int      `json:"pairs_both_accepted"`
	AcceptanceDeficitPairs int      `json:"acceptance_deficit_pairs"`
	AcceptanceBlockers     []string `json:"acceptance_blockers"`

	// Master token metric. The arithmetic savings fields stay visible even
	// when the economic claim is not valid.
	UnmeasurablePairs             int      `json:"unmeasurable_pairs_unknown_master_tokens"`
	MeasurablePairs               int      `json:"measurable_pairs"`
	MasterTokensA                 int64    `json:"master_tokens_sum_a"`
	MasterTokensB                 int64    `json:"master_tokens_sum_b"`
	NetSavingsPercent             *float64 `json:"net_savings_percent"`
	TokenComparisonComparable     bool     `json:"token_comparison_comparable"`
	TokenSavingsEconomicallyValid bool     `json:"token_savings_economically_valid"`

	// Master credit metric, never derived from token or worker values.
	UnmeasurableCreditPairs        int      `json:"unmeasurable_pairs_unknown_master_credits"`
	MeasurableCreditPairs          int      `json:"measurable_credit_pairs"`
	MasterCreditsA                 float64  `json:"master_credits_sum_a"`
	MasterCreditsB                 float64  `json:"master_credits_sum_b"`
	NetCreditSavingsPercent        *float64 `json:"net_credit_savings_percent"`
	CreditComparisonComparable     bool     `json:"credit_comparison_comparable"`
	CreditSavingsEconomicallyValid bool     `json:"credit_savings_economically_valid"`

	QualityBelowMinA     int      `json:"quality_below_min_a"`
	QualityBelowMinB     int      `json:"quality_below_min_b"`
	QualityScoredPairs   int      `json:"quality_scored_pairs"`
	QualityDegradedPairs int      `json:"quality_degraded_pairs"`
	QualityGatePassed    bool     `json:"quality_gate_passed"`
	QualityGateBlockers  []string `json:"quality_gate_blockers"`

	IntegrityEvidenceMissing  int      `json:"integrity_evidence_missing_records"`
	IntegrityViolationRecords int      `json:"integrity_violation_records"`
	UnauthorizedCloudTotal    int      `json:"unauthorized_cloud_calls_total"`
	DoubleBookingsTotal       int      `json:"double_bookings_total"`
	IntegrityClean            bool     `json:"integrity_clean"`
	IntegrityBlockers         []string `json:"integrity_blockers"`

	// savings_economically_valid keeps its stable name and means the token
	// metric; the token/credit flags name the metric explicitly.
	SavingsEconomicallyValid bool     `json:"savings_economically_valid"`
	TokenEconomicBlockers    []string `json:"token_economic_blockers"`
	CreditEconomicBlockers   []string `json:"credit_economic_blockers"`

	DurationA   *float64 `json:"master_duration_avg_s_a"`
	DurationB   *float64 `json:"master_duration_avg_s_b"`
	CorrectionA *float64 `json:"master_correction_avg_min_a"`
	CorrectionB *float64 `json:"master_correction_avg_min_b"`
	Profiles    []string `json:"task_profiles,omitempty"`
}

func evaluate(records []Record) Summary {
	s := Summary{
		ComparabilityBlockers:  []string{},
		DelegationBlockers:     []string{},
		AcceptanceBlockers:     []string{},
		QualityGateBlockers:    []string{},
		IntegrityBlockers:      []string{},
		TokenEconomicBlockers:  []string{},
		CreditEconomicBlockers: []string{},
	}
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
		// Integrity evidence is assessed on every recorded run, including
		// incomplete pairs: a violation in a diagnosis record still taints the
		// series, and missing evidence fails closed.
		integrityViolation := false
		if rec.UnauthorizedCloudCalls == nil || rec.DoubleBookings == nil {
			s.IntegrityEvidenceMissing++
		}
		if rec.UnauthorizedCloudCalls != nil {
			s.UnauthorizedCloudTotal += *rec.UnauthorizedCloudCalls
			if *rec.UnauthorizedCloudCalls != 0 {
				integrityViolation = true
			}
		}
		if rec.DoubleBookings != nil {
			s.DoubleBookingsTotal += *rec.DoubleBookings
			if *rec.DoubleBookings != 0 {
				integrityViolation = true
			}
		}
		if integrityViolation {
			s.IntegrityViolationRecords++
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
	// quality counts, durations, corrections — is computed exclusively from
	// complete, unique pairs. A single-sided record is a diagnosis (UnpairedA /
	// UnpairedB) and enters none of the compared numbers: an orphaned B record
	// must not turn into an acceptance, a duration or a worker outcome. A
	// single-sided record does make the series incomplete, so the economic
	// claim fails comparability.
	var bEligible, bDelegated int
	var nonEligiblePairs, eligibleNotDelegated, eligibleDelegatedAccepted int
	var delegatedNoAccepted, delegatedWithoutEligibility int
	for _, pair := range order {
		a, hasA := byPair[pair]["A"]
		b, hasB := byPair[pair]["B"]
		if !hasA || !hasB {
			s.IncompletePairs++
			if hasA {
				s.UnpairedA++
			}
			if hasB {
				s.UnpairedB++
			}
			continue
		}
		s.CompletePairs++

		// Acceptance is pairwise and fail-closed: a missing accepted field is
		// false, so a pair counts as accepted only when both variants are
		// accepted. Comparing the sums AcceptedB >= AcceptedA would let one
		// rejection mask another.
		if a.Accepted && b.Accepted {
			s.PairsBothAccepted++
		}
		if a.Accepted && !b.Accepted {
			s.AcceptanceDeficitPairs++
		}
		s.AcceptedA += b2i(a.Accepted)
		if belowMin(*a) {
			s.QualityBelowMinA++
		}
		// Quality is assessed independently of token/credit measurability:
		// both sides need a score and a positive minimum, no side below its
		// minimum and no pair with a worse B than A quality.
		if a.Quality > 0 && a.QualityMin > 0 && b.Quality > 0 && b.QualityMin > 0 {
			s.QualityScoredPairs++
		}
		if a.Quality > 0 && b.Quality > 0 && b.Quality < a.Quality {
			s.QualityDegradedPairs++
		}
		durA.add(a.DurationS)
		corA.add(a.CorrectionMin)
		if b.DelegEligible {
			bEligible++
			if b.Delegated {
				bDelegated++
				// Every eligible+delegated pair must report a consistent
				// accepted worker result; one rejected worker result must not
				// hide behind another pair's accepted result.
				if consistentWorkerAccept(*b) {
					eligibleDelegatedAccepted++
				} else {
					delegatedNoAccepted++
				}
			} else {
				eligibleNotDelegated++
			}
		} else {
			nonEligiblePairs++
			if b.Delegated {
				delegatedWithoutEligibility++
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

		// Savings are computed exclusively from complete, unique pairs whose
		// metric is known on both sides. An incomplete pair or an unknown
		// value enters neither the numerator nor the denominator.
		if tokensKnown(*a) && tokensKnown(*b) {
			s.MeasurablePairs++
			s.MasterTokensA += *a.MasterIn + *a.MasterOut
			s.MasterTokensB += *b.MasterIn + *b.MasterOut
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
	s.Eligible, s.Delegated = bEligible, bDelegated
	s.NonEligiblePairsB = nonEligiblePairs
	s.EligibleNotDelegatedB = eligibleNotDelegated
	s.DelegatedNoAcceptedWorkerB = delegatedNoAccepted
	s.DelegatedWithoutEligibilityB = delegatedWithoutEligibility
	if bEligible > 0 {
		s.DelegationRate = float64(bDelegated) / float64(bEligible)
	}
	if s.WorkerResults > 0 {
		s.AcceptanceRate = float64(s.WorkerAccepted) / float64(s.WorkerResults)
	}
	if s.MeasurablePairs > 0 && s.MasterTokensA > 0 {
		net := 100 * (1 - float64(s.MasterTokensB)/float64(s.MasterTokensA))
		s.NetSavingsPercent = &net
	}
	if s.MeasurableCreditPairs > 0 && s.MasterCreditsA > 0 {
		net := 100 * (1 - s.MasterCreditsB/s.MasterCreditsA)
		s.NetCreditSavingsPercent = &net
	}
	s.DurationA, s.DurationB = durA.avg(), durB.avg()
	s.CorrectionA, s.CorrectionB = corA.avg(), corB.avg()

	// --- Comparability ---------------------------------------------------
	// Complete and unique A/B pairs are the precondition for every compared
	// statement. Incomplete pairs and duplicate variants never count as
	// comparable, even when a partial arithmetic result looks good.
	if s.Pairs == 0 {
		s.ComparabilityBlockers = append(s.ComparabilityBlockers, "no pairs")
	}
	if s.IncompletePairs > 0 {
		s.ComparabilityBlockers = append(s.ComparabilityBlockers, "incomplete pairs")
	}
	if s.DuplicateVariants > 0 {
		s.ComparabilityBlockers = append(s.ComparabilityBlockers, "duplicate variants")
	}
	s.PairsComparable = len(s.ComparabilityBlockers) == 0
	s.TokenComparisonComparable = s.PairsComparable && s.UnmeasurablePairs == 0 && s.MeasurablePairs > 0
	s.CreditComparisonComparable = s.PairsComparable && s.UnmeasurableCreditPairs == 0 && s.MeasurableCreditPairs > 0

	// --- Acceptance (pairwise) -------------------------------------------
	// Every complete pair must be accepted on both sides. "acceptance deficit"
	// stays the name for an accepted A with a rejected B; a pair that is not
	// accepted on both sides for another reason is named separately.
	pairsNotBothAccepted := s.CompletePairs - s.PairsBothAccepted
	if s.AcceptanceDeficitPairs > 0 {
		s.AcceptanceBlockers = append(s.AcceptanceBlockers, "acceptance deficit")
	}
	if pairsNotBothAccepted > s.AcceptanceDeficitPairs {
		s.AcceptanceBlockers = append(s.AcceptanceBlockers, "pair not accepted on both sides")
	}

	// --- Quality ---------------------------------------------------------
	// An unscored pair is not a passed gate: both sides need a score and a
	// positive minimum on every pair, no score below its minimum and no pair
	// with B quality below A quality.
	if s.Pairs == 0 {
		s.QualityGateBlockers = append(s.QualityGateBlockers, "no pairs")
	}
	if s.QualityScoredPairs < s.Pairs {
		s.QualityGateBlockers = append(s.QualityGateBlockers, "quality not scored on every pair")
	}
	if s.QualityBelowMinA > 0 || s.QualityBelowMinB > 0 {
		s.QualityGateBlockers = append(s.QualityGateBlockers, "quality below minimum")
	}
	if s.QualityDegradedPairs > 0 {
		s.QualityGateBlockers = append(s.QualityGateBlockers, "quality degradation")
	}
	s.QualityGatePassed = len(s.QualityGateBlockers) == 0

	// --- Delegation ------------------------------------------------------
	// Delegation is checked pairwise, not by aggregate existence: every
	// eligible complete pair must actually be delegated and report a consistent
	// accepted worker result. Otherwise a non-delegated or worker-rejected pair
	// could hide behind a successful one. At least one eligible pair must exist,
	// and no worker order may have failed, timed out or been aborted.
	// Non-eligible complete pairs are allowed as control pairs; delegated=true
	// without eligibility never counts as meaningful delegation.
	brokenDelegation := s.WorkerFailed > 0 || s.WorkerTimeout > 0 || s.DelegationsAbort > 0
	if brokenDelegation {
		s.DelegationBlockers = append(s.DelegationBlockers, "broken delegation run")
	}
	meaningfulWork := s.Eligible > 0 && eligibleDelegatedAccepted > 0
	if !meaningfulWork {
		s.DelegationBlockers = append(s.DelegationBlockers, "no meaningful delegation")
	}
	if s.EligibleNotDelegatedB > 0 {
		s.DelegationBlockers = append(s.DelegationBlockers, "eligible parts not delegated")
	}
	if s.DelegatedNoAcceptedWorkerB > 0 {
		s.DelegationBlockers = append(s.DelegationBlockers, "delegated part without accepted worker result")
	}
	s.MeaningfulDelegation = len(s.DelegationBlockers) == 0

	// --- Integrity -------------------------------------------------------
	// Unauthorized cloud calls and double bookings must be explicitly reported
	// as clean (0) for every record. Missing evidence is unknown and fails
	// closed; any non-zero value, including a negative one, is a violation.
	if s.IntegrityEvidenceMissing > 0 {
		s.IntegrityBlockers = append(s.IntegrityBlockers, "integrity evidence missing")
	}
	if s.IntegrityViolationRecords > 0 {
		s.IntegrityBlockers = append(s.IntegrityBlockers, "integrity violation")
	}
	s.IntegrityClean = len(s.IntegrityBlockers) == 0

	// --- Economic validity, per metric -----------------------------------
	// Both metrics share comparability, pairwise acceptance, quality,
	// meaningful delegation and integrity. They differ only in the known
	// master consumption and the positive net saving of their own metric.
	tokenBlockers := append([]string{}, s.ComparabilityBlockers...)
	if s.UnmeasurablePairs > 0 {
		tokenBlockers = append(tokenBlockers, "unknown master tokens")
	}
	tokenBlockers = append(tokenBlockers, s.AcceptanceBlockers...)
	tokenBlockers = append(tokenBlockers, s.QualityGateBlockers...)
	tokenBlockers = append(tokenBlockers, s.DelegationBlockers...)
	tokenBlockers = append(tokenBlockers, s.IntegrityBlockers...)
	switch {
	case s.NetSavingsPercent == nil:
		tokenBlockers = append(tokenBlockers, "token savings unknown")
	case *s.NetSavingsPercent <= 0:
		tokenBlockers = append(tokenBlockers, "no positive token savings")
	}
	s.TokenEconomicBlockers = tokenBlockers

	creditBlockers := append([]string{}, s.ComparabilityBlockers...)
	if s.UnmeasurableCreditPairs > 0 {
		creditBlockers = append(creditBlockers, "unknown master credits")
	}
	creditBlockers = append(creditBlockers, s.AcceptanceBlockers...)
	creditBlockers = append(creditBlockers, s.QualityGateBlockers...)
	creditBlockers = append(creditBlockers, s.DelegationBlockers...)
	creditBlockers = append(creditBlockers, s.IntegrityBlockers...)
	switch {
	case s.NetCreditSavingsPercent == nil:
		creditBlockers = append(creditBlockers, "credit savings unknown")
	case *s.NetCreditSavingsPercent <= 0:
		creditBlockers = append(creditBlockers, "no positive credit savings")
	}
	s.CreditEconomicBlockers = creditBlockers

	s.TokenSavingsEconomicallyValid = len(s.TokenEconomicBlockers) == 0
	s.CreditSavingsEconomicallyValid = len(s.CreditEconomicBlockers) == 0
	s.SavingsEconomicallyValid = s.TokenSavingsEconomicallyValid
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

// consistentWorkerAccept reports whether a B record reports a consistent
// accepted worker result: at least one accepted result out of a positive result
// total, never more accepted results than total results.
func consistentWorkerAccept(rec Record) bool {
	return rec.WorkerAccept > 0 && rec.WorkerTotal > 0 && rec.WorkerAccept <= rec.WorkerTotal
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

func blockerText(blockers []string) string {
	if len(blockers) == 0 {
		return "none"
	}
	return strings.Join(blockers, ", ")
}

// Text renders the summary as a compact human-readable report. Arithmetic
// savings, comparability, acceptance, quality, integrity and the economic
// validity of both metrics are separate lines; unknown values are named as
// unknown, never replaced by numbers, and negative savings stay visible.
func (s Summary) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "A/B evaluation: %d pairs, %d records (%d incomplete, %d duplicate variants)\n",
		s.Pairs, s.Records, s.IncompletePairs, s.DuplicateVariants)
	fmt.Fprintf(&b, "comparability: pairs comparable: %t; complete pairs %d/%d (unpaired A %d, unpaired B %d); token comparison comparable: %t; credit comparison comparable: %t [blockers: %s]\n",
		s.PairsComparable, s.CompletePairs, s.Pairs, s.UnpairedA, s.UnpairedB,
		s.TokenComparisonComparable, s.CreditComparisonComparable, blockerText(s.ComparabilityBlockers))
	fmt.Fprintf(&b, "delegation rate (eligible parts, B): %d/%d = %.1f%%\n", s.Delegated, s.Eligible, 100*s.DelegationRate)
	fmt.Fprintf(&b, "delegation details (B): non-eligible control pairs %d; eligible not delegated %d; delegated without accepted worker result %d; delegated without eligibility %d\n",
		s.NonEligiblePairsB, s.EligibleNotDelegatedB, s.DelegatedNoAcceptedWorkerB, s.DelegatedWithoutEligibilityB)
	fmt.Fprintf(&b, "worker result acceptance (B): %d/%d = %.1f%%\n", s.WorkerAccepted, s.WorkerResults, 100*s.AcceptanceRate)
	fmt.Fprintf(&b, "worker failures/timeouts/aborted delegations: %d/%d/%d\n", s.WorkerFailed, s.WorkerTimeout, s.DelegationsAbort)
	fmt.Fprintf(&b, "meaningful delegation: %t [blockers: %s]\n", s.MeaningfulDelegation, blockerText(s.DelegationBlockers))
	fmt.Fprintf(&b, "acceptance (pairwise): A %d, B %d; both accepted %d/%d; acceptance deficit pairs %d [blockers: %s]\n",
		s.AcceptedA, s.AcceptedB, s.PairsBothAccepted, s.CompletePairs, s.AcceptanceDeficitPairs, blockerText(s.AcceptanceBlockers))
	if s.NetSavingsPercent != nil {
		fmt.Fprintf(&b, "net master token savings: %.1f%% (A %d, B %d tokens, %d measurable pairs, %d unmeasurable pairs)",
			*s.NetSavingsPercent, s.MasterTokensA, s.MasterTokensB, s.MeasurablePairs, s.UnmeasurablePairs)
		if !s.TokenSavingsEconomicallyValid {
			b.WriteString(" [not economically valid: " + blockerText(s.TokenEconomicBlockers) + "]")
		}
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "net master token savings: UNKNOWN (A %d, B %d known tokens, %d measurable, %d unmeasurable, %d incomplete pairs) [not economically valid: %s]\n",
			s.MasterTokensA, s.MasterTokensB, s.MeasurablePairs, s.UnmeasurablePairs, s.IncompletePairs, blockerText(s.TokenEconomicBlockers))
	}
	fmt.Fprintf(&b, "economic validity (master tokens): %t [blockers: %s]\n", s.TokenSavingsEconomicallyValid, blockerText(s.TokenEconomicBlockers))
	if s.NetCreditSavingsPercent != nil {
		fmt.Fprintf(&b, "net master credit savings: %.1f%% (A %.3f, B %.3f credits, %d measurable pairs, %d unmeasurable pairs)",
			*s.NetCreditSavingsPercent, s.MasterCreditsA, s.MasterCreditsB, s.MeasurableCreditPairs, s.UnmeasurableCreditPairs)
		if !s.CreditSavingsEconomicallyValid {
			b.WriteString(" [not economically valid: " + blockerText(s.CreditEconomicBlockers) + "]")
		}
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "net master credit savings: UNKNOWN (A %.3f, B %.3f known credits, %d measurable, %d unmeasurable pairs) [not economically valid: %s]\n",
			s.MasterCreditsA, s.MasterCreditsB, s.MeasurableCreditPairs, s.UnmeasurableCreditPairs, blockerText(s.CreditEconomicBlockers))
	}
	fmt.Fprintf(&b, "economic validity (master credits): %t [blockers: %s]\n", s.CreditSavingsEconomicallyValid, blockerText(s.CreditEconomicBlockers))
	fmt.Fprintf(&b, "quality below minimum: A %d, B %d; quality gate passed: %t\n",
		s.QualityBelowMinA, s.QualityBelowMinB, s.QualityGatePassed)
	fmt.Fprintf(&b, "quality assessment: scored pairs %d/%d; degraded pairs %d [blockers: %s]\n",
		s.QualityScoredPairs, s.Pairs, s.QualityDegradedPairs, blockerText(s.QualityGateBlockers))
	fmt.Fprintf(&b, "integrity: clean: %t; missing evidence records %d; violation records %d (unauthorized cloud calls total %d, double bookings total %d) [blockers: %s]\n",
		s.IntegrityClean, s.IntegrityEvidenceMissing, s.IntegrityViolationRecords, s.UnauthorizedCloudTotal, s.DoubleBookingsTotal, blockerText(s.IntegrityBlockers))
	fmt.Fprintf(&b, "accepted tasks: A %d, B %d\n", s.AcceptedA, s.AcceptedB)
	fmt.Fprintf(&b, "master duration avg: A %s, B %s seconds\n", optSeconds(s.DurationA), optSeconds(s.DurationB))
	fmt.Fprintf(&b, "master correction avg: A %s, B %s minutes\n", optSeconds(s.CorrectionA), optSeconds(s.CorrectionB))
	if len(s.Profiles) > 0 {
		fmt.Fprintf(&b, "task profiles: %s\n", strings.Join(s.Profiles, ", "))
	}
	return strings.TrimRight(b.String(), "\n")
}

func optSeconds(v *float64) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.1f", *v)
}
