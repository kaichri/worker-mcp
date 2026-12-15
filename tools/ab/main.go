// Command ab evaluates a recorded A/B comparison of master work with and
// without worker delegation. It reads one JSON object per line (see
// docs/benchmarks/AB.md, section "Aufzeichnungsformat") and reports the
// pre-registered metrics of the delegation strategy:
//
//   - delegation rate over eligible parts (variant B)
//   - acceptance rate of worker results (variant B)
//   - net master token savings per pair, only where both variants have known
//     master tokens; pairs with unknown tokens are reported as unmeasurable,
//     never imputed
//   - quality gate: results below the pre-registered minimum per variant
//   - worker failures, timeouts and aborted delegations
//   - master duration and correction effort per variant
//
// Master token or credit values that were not reported stay unknown: the
// evaluator carries an explicit unknown flag per record and excludes such
// pairs from measurable savings instead of inventing numbers.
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

// Record is one measured task run in one variant of one pair.
type Record struct {
	PairID        string  `json:"pair_id"`
	Variant       string  `json:"variant"` // "A" (self) or "B" (with delegation)
	TaskProfile   string  `json:"task_profile,omitempty"`
	DelegEligible bool    `json:"delegation_eligible,omitempty"`
	Delegated     bool    `json:"delegated,omitempty"`
	Aborted       int     `json:"delegations_aborted,omitempty"` // worker tried, master continued itself
	MasterIn      int64   `json:"master_input_tokens,omitempty"`
	MasterOut     int64   `json:"master_output_tokens,omitempty"`
	MasterUnknown bool    `json:"master_tokens_unknown,omitempty"` // master token consumption not reported
	CreditsUnkn   bool    `json:"master_credits_unknown,omitempty"`
	DurationS     float64 `json:"master_duration_s,omitempty"`
	CorrectionMin float64 `json:"master_correction_min,omitempty"`
	WorkerOrders  int     `json:"worker_orders,omitempty"`
	WorkerFailed  int     `json:"worker_orders_failed,omitempty"`
	WorkerTimeout int     `json:"worker_orders_timed_out,omitempty"`
	WorkerAccept  int     `json:"worker_results_accepted,omitempty"`
	WorkerTotal   int     `json:"worker_results_total,omitempty"`
	Accepted      bool    `json:"accepted,omitempty"`
	Quality       int     `json:"quality_score,omitempty"` // pre-registered rubric, 0 means not scored
	QualityMin    int     `json:"quality_min,omitempty"`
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
		records = append(records, rec)
	}
	return records, scanner.Err()
}

// Summary is the evaluation result of one recorded comparison series.
type Summary struct {
	Pairs             int      `json:"pairs"`
	Records           int      `json:"records"`
	Eligible          int      `json:"eligible_parts_b"`
	Delegated         int      `json:"delegated_parts_b"`
	DelegationRate    float64  `json:"delegation_rate"`
	WorkerResults     int      `json:"worker_results_b"`
	WorkerAccepted    int      `json:"worker_results_accepted_b"`
	AcceptanceRate    float64  `json:"acceptance_rate"`
	WorkerFailed      int      `json:"worker_orders_failed"`
	WorkerTimeout     int      `json:"worker_orders_timed_out"`
	DelegationsAbort  int      `json:"delegations_aborted"`
	UnmeasurablePairs int      `json:"unmeasurable_pairs_unknown_master_tokens"`
	MeasurablePairs   int      `json:"measurable_pairs"`
	MasterTokensA     int64    `json:"master_tokens_sum_a"`
	MasterTokensB     int64    `json:"master_tokens_sum_b"`
	NetSavingsPercent *float64 `json:"net_savings_percent"`
	QualityBelowMinA  int      `json:"quality_below_min_a"`
	QualityBelowMinB  int      `json:"quality_below_min_b"`
	AcceptedA         int      `json:"accepted_a"`
	AcceptedB         int      `json:"accepted_b"`
	DurationA         *float64 `json:"master_duration_avg_s_a"`
	DurationB         *float64 `json:"master_duration_avg_s_b"`
	CorrectionA       *float64 `json:"master_correction_avg_min_a"`
	CorrectionB       *float64 `json:"master_correction_avg_min_b"`
	Profiles          []string `json:"task_profiles,omitempty"`
}

func evaluate(records []Record) Summary {
	var s Summary
	seenProfiles := map[string]bool{}
	byPair := map[string]map[string]*Record{}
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
			order = append(order, rec.PairID)
		}
		byPair[rec.PairID][rec.Variant] = rec
	}
	s.Pairs = len(order)
	sort.Strings(s.Profiles)

	var bEligible, bDelegated int
	for i := range records {
		rec := &records[i]
		switch rec.Variant {
		case "A":
			s.MasterTokensA += knownTokens(*rec)
			s.AcceptedA += b2i(rec.Accepted)
			if belowMin(*rec) {
				s.QualityBelowMinA++
			}
			durA.add(rec.DurationS)
			corA.add(rec.CorrectionMin)
		case "B":
			if rec.DelegEligible {
				bEligible++
				if rec.Delegated {
					bDelegated++
				}
			}
			s.WorkerTotal(rec)
			s.WorkerFailed += rec.WorkerFailed
			s.WorkerTimeout += rec.WorkerTimeout
			s.DelegationsAbort += rec.Aborted
			s.MasterTokensB += knownTokens(*rec)
			s.AcceptedB += b2i(rec.Accepted)
			if belowMin(*rec) {
				s.QualityBelowMinB++
			}
			durB.add(rec.DurationS)
			corB.add(rec.CorrectionMin)
		}
	}
	s.Eligible, s.Delegated = bEligible, bDelegated
	if bEligible > 0 {
		s.DelegationRate = float64(bDelegated) / float64(bEligible)
	}
	if s.WorkerResults > 0 {
		s.AcceptanceRate = float64(s.WorkerAccepted) / float64(s.WorkerResults)
	}

	for _, pair := range order {
		a, hasA := byPair[pair]["A"]
		b, hasB := byPair[pair]["B"]
		if !hasA || !hasB {
			continue
		}
		if a.MasterUnknown || b.MasterUnknown {
			s.UnmeasurablePairs++
			continue
		}
		s.MeasurablePairs++
	}
	if s.MasterTokensA > 0 && s.MasterTokensB > 0 && s.MeasurablePairs > 0 {
		net := 100 * (1 - float64(s.MasterTokensB)/float64(s.MasterTokensA))
		s.NetSavingsPercent = &net
	}
	s.DurationA, s.DurationB = durA.avg(), durB.avg()
	s.CorrectionA, s.CorrectionB = corA.avg(), corB.avg()
	return s
}

func (s *Summary) WorkerTotal(rec *Record) {
	s.WorkerResults += rec.WorkerTotal
	s.WorkerAccepted += rec.WorkerAccept
}

func knownTokens(rec Record) int64 {
	if rec.MasterUnknown {
		return 0
	}
	return rec.MasterIn + rec.MasterOut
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
	fmt.Fprintf(&b, "A/B evaluation: %d pairs, %d records\n", s.Pairs, s.Records)
	fmt.Fprintf(&b, "delegation rate (eligible parts, B): %d/%d = %.1f%%\n", s.Delegated, s.Eligible, 100*s.DelegationRate)
	fmt.Fprintf(&b, "worker result acceptance (B): %d/%d = %.1f%%\n", s.WorkerAccepted, s.WorkerResults, 100*s.AcceptanceRate)
	fmt.Fprintf(&b, "worker failures/timeouts/aborted delegations: %d/%d/%d\n", s.WorkerFailed, s.WorkerTimeout, s.DelegationsAbort)
	if s.NetSavingsPercent != nil {
		fmt.Fprintf(&b, "net master token savings: %.1f%% (A %d, B %d tokens, %d measurable pairs)\n",
			*s.NetSavingsPercent, s.MasterTokensA, s.MasterTokensB, s.MeasurablePairs)
	} else {
		fmt.Fprintf(&b, "net master token savings: UNKNOWN (A %d, B %d known tokens, %d unmeasurable pairs)\n",
			s.MasterTokensA, s.MasterTokensB, s.UnmeasurablePairs)
	}
	fmt.Fprintf(&b, "quality below minimum: A %d, B %d\n", s.QualityBelowMinA, s.QualityBelowMinB)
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
