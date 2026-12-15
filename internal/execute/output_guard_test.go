package execute_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/local"
	"worker-mcp/internal/provider/mock"
	"worker-mcp/internal/provider/openrouter"
)

// W-P1-6: the output limit that the order actually asked for must be enforced
// after the dispatch as well, not only the route limit. A missing output token
// count leaves the answer length unverified, and a reported count over a limit
// or a negative count is a contract violation that is never presented as a
// complete answer. Every case keeps exactly one provider attempt and books the
// reported consumption once.

const (
	guardLocalAnswer = `{"model":"m1","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"42"}}]}`
	guardLocalPromptOnly = `{"model":"m1","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"42"}}],"usage":{"prompt_tokens":31}}`
	guardLocalOverLimit = `{"model":"m1","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"42"}}],"usage":{"prompt_tokens":31,"completion_tokens":12}}`
)

// guardLocalEngine is an OpenAI-compatible endpoint that answers every chat
// request with a fixed body and counts the requests that reached it.
type guardLocalEngine struct {
	body  string
	chats atomic.Int64
}

func (e *guardLocalEngine) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"m1","object":"model","owned_by":"test"}]}`))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		e.chats.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(e.body))
	})
	return mux
}

func guardQueryRow(t *testing.T, path, statement string, dest ...any) {
	t.Helper()
	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()
	if err := side.QueryRow(statement).Scan(dest...); err != nil {
		t.Fatal(err)
	}
}

func guardStates(t *testing.T, path string) (string, string) {
	t.Helper()
	var attempt, request string
	guardQueryRow(t, path, `SELECT state FROM attempts ORDER BY id DESC LIMIT 1`, &attempt)
	guardQueryRow(t, path, `SELECT status FROM requests ORDER BY id DESC LIMIT 1`, &request)
	return attempt, request
}

func guardMaxOrder(id, task string, maxOutput int, cloud bool) json.RawMessage {
	maxTokens := fmt.Sprintf("%d", maxOutput)
	if cloud {
		return json.RawMessage(`{"request_id":"` + id + `","task":"` + task +
			`","cloud_allowed":true,"data_class":"synthetic","max_output_tokens":` + maxTokens + `}`)
	}
	return json.RawMessage(`{"request_id":"` + id + `","task":"` + task +
		`","max_output_tokens":` + maxTokens + `}`)
}

// newGuardService builds a single-provider service for one profile. The
// provider argument is the same instance the test uses to count inferences.
func newGuardService(t *testing.T, prov provider.Provider, profile policy.Profile) (*execute.Service, *ledger.Ledger, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "worker.db")
	led, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	svc, err := execute.New(execute.Config{
		Ledger:         led,
		Provider:       prov,
		Profiles:       map[string]policy.Profile{profile.Name: profile},
		DefaultProfile: profile.Name,
		Limits:         testLimits(),
		MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, led, path
}

func guardLocalProfile() policy.Profile {
	return policy.Profile{
		Name: "local", Quality: policy.QualityStandard, Cloud: false,
		Provider: "local", Model: "m1", DefaultOutputTokens: 5,
	}
}

// TestLocalRouteWithoutReportedUsageIsUnconfirmedAndBooked is Lead-Probe 7:
// with route limit 5 and an engine that reports no usage, the answer length
// cannot be verified against the order limit. The answer becomes an unconfirmed
// draft (error, OUTPUT_UNCONFIRMED), the attempt is closed as failed and the
// missing output count is not booked as a value. A replay does not send again.
func TestLocalRouteWithoutReportedUsageIsUnconfirmedAndBooked(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		body string
	}{
		{"no usage", "p7-none", guardLocalAnswer},
		{"only prompt tokens", "p7-prompt", guardLocalPromptOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := &guardLocalEngine{body: tc.body}
			src := httptest.NewServer(engine.handler())
			t.Cleanup(src.Close)
			adapter, err := local.New(local.Config{
				BaseURL: src.URL + "/v1", Model: "m1", ContextTokens: 4096,
				MaxOutputTokens: 5, StopSemantics: local.StopDistinct, CallTimeout: 2 * time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			svc, led, path := newGuardService(t, adapter, guardLocalProfile())
			raw := guardMaxOrder(tc.id, "t", 5, false)
			resp := svc.Execute(context.Background(), testClient, raw)
			if !resp.IsError() || resp.Status != "error" || resp.ResultStatus != "unconfirmed" {
				t.Fatalf("an answer without a verified output length must be unconfirmed: %s", resp.JSON())
			}
			if resp.Result != "" || resp.Draft != "42" {
				t.Fatalf("the unconfirmed text was not kept as a draft: %s", resp.JSON())
			}
			if resp.Error == nil || resp.Error.Code != execute.CodeOutputUnconfirmed || resp.Error.Scope != "result" {
				t.Fatalf("unexpected error: %s", resp.JSON())
			}
			if resp.Usage == nil || resp.Usage.OutputTokens != nil || resp.Usage.CostSource != "local" {
				t.Fatalf("the missing output usage must stay unknown: %s", resp.JSON())
			}
			if !contains(resp.Uncertainties, "output_tokens: unknown") {
				t.Fatalf("the missing output count was not reported: %v", resp.Uncertainties)
			}
			if resp.ProviderDispatch != "sent" {
				t.Fatalf("dispatch = %q, want sent", resp.ProviderDispatch)
			}
			if got := engine.chats.Load(); got != 1 {
				t.Fatalf("engine chats = %d, want exactly 1", got)
			}
			if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
				t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
			}
			var outTokens sql.NullInt64
			guardQueryRow(t, path, `SELECT output_tokens FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens)
			if outTokens.Valid {
				t.Fatalf("an unverified output count was booked as %d", outTokens.Int64)
			}
			if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != 0 {
				t.Fatalf("month booked = %d (%v), want 0 for the local route", booked, err)
			}
			replay := svc.Execute(context.Background(), testClient, raw)
			if !replay.Duplicate || replay.ResultStatus != "unconfirmed" || !replay.IsError() {
				t.Fatalf("the replay lost the unconfirmed outcome: %s", replay.JSON())
			}
			if got := engine.chats.Load(); got != 1 {
				t.Fatalf("the replay sent the order again: chats = %d", got)
			}
			var attempts int
			guardQueryRow(t, path, `SELECT COUNT(*) FROM attempts`, &attempts)
			if attempts != 1 {
				t.Fatalf("attempts = %d, want 1", attempts)
			}
		})
	}
}

// TestLocalRouteReportingOverTheOrderLimitFailsAndBooksUsage is Lead-Probe 8 at
// the local adapter: the route allows 2048, the order asks for 5 tokens and the
// engine reports 12. The answer must fail instead of completing, with exactly
// one dispatch and the reported tokens booked once.
func TestLocalRouteReportingOverTheOrderLimitFailsAndBooksUsage(t *testing.T) {
	engine := &guardLocalEngine{body: guardLocalOverLimit}
	src := httptest.NewServer(engine.handler())
	t.Cleanup(src.Close)
	adapter, err := local.New(local.Config{
		BaseURL: src.URL + "/v1", Model: "m1", ContextTokens: 4096,
		MaxOutputTokens: 2048, StopSemantics: local.StopDistinct, CallTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, led, path := newGuardService(t, adapter, guardLocalProfile())
	raw := guardMaxOrder("p8-local", "t", 5, false)
	resp := svc.Execute(context.Background(), testClient, raw)
	if !resp.IsError() || resp.Error == nil ||
		resp.Error.Code != provider.CodeInvalidResponse || resp.Error.Scope != "engine" {
		t.Fatalf("an engine answer beyond the order limit must fail: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "" || resp.ResultStatus != "" {
		t.Fatalf("the over-limit answer leaked into the result: %s", resp.JSON())
	}
	if resp.ProviderDispatch != "sent" || resp.FinishReason != "stop" {
		t.Fatalf("dispatch or finish reason lost: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 12 {
		t.Fatalf("the reported output tokens were not booked with the failure: %s", resp.JSON())
	}
	if got := engine.chats.Load(); got != 1 {
		t.Fatalf("engine chats = %d, want exactly 1", got)
	}
	if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens int64
	guardQueryRow(t, path, `SELECT output_tokens FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens)
	if outTokens != 12 {
		t.Fatalf("booked output tokens = %d, want 12", outTokens)
	}
	if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != 0 {
		t.Fatalf("month booked = %d (%v), want 0 for the local route", booked, err)
	}
	replay := svc.Execute(context.Background(), testClient, raw)
	if !replay.Duplicate || replay.Error == nil || replay.Error.Code != provider.CodeInvalidResponse {
		t.Fatalf("the booked failure was not replayed: %s", replay.JSON())
	}
	if got := engine.chats.Load(); got != 1 {
		t.Fatalf("the replay sent the order again: chats = %d", got)
	}
	var attempts int
	guardQueryRow(t, path, `SELECT COUNT(*) FROM attempts`, &attempts)
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// TestServiceGuardEnforcesOrderLimitForAnyProvider is Lead-Probe 8 at the
// service level: the provider has no route output bound, the order asks for 5
// tokens and the engine reports 12. The service guard must fail the order and
// book the reported tokens and cost exactly once, for every provider.
func TestServiceGuardEnforcesOrderLimitForAnyProvider(t *testing.T) {
	b := defaultBehavior()
	b.OutputTokens = 12
	f := newFixture(t, b)
	raw := guardMaxOrder("p8-service", "t", 5, true)
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error == nil ||
		resp.Error.Code != provider.CodeInvalidResponse || resp.Error.Scope != "engine" {
		t.Fatalf("an engine answer beyond the order limit must fail: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "" || resp.ResultStatus != "" {
		t.Fatalf("the over-limit answer leaked into the result: %s", resp.JSON())
	}
	if resp.ProviderDispatch != "sent" || resp.FinishReason != "stop" {
		t.Fatalf("dispatch or finish reason lost: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 12 {
		t.Fatalf("the reported output tokens were not booked with the failure: %s", resp.JSON())
	}
	if resp.Usage.CostUSD != "0.0002" || resp.Usage.ReservedUSD != "0.001" {
		t.Fatalf("the reported cost was not booked with the failure: %s", resp.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Fatalf("provider calls = %d, want 1", f.prov.Calls())
	}
	if state, request := guardStates(t, f.path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens, reportedNano int64
	guardQueryRow(t, f.path,
		`SELECT output_tokens, reported_nano FROM attempts ORDER BY id DESC LIMIT 1`,
		&outTokens, &reportedNano)
	if outTokens != 12 || reportedNano != testCost {
		t.Fatalf("booked tokens/cost = %d/%d, want 12/%d", outTokens, reportedNano, testCost)
	}
	if booked := f.monthBooked(t); booked != testCost {
		t.Fatalf("month booked = %d, want the reported cost %d", booked, testCost)
	}
	replay := f.run(t, raw)
	if !replay.Duplicate || replay.Error == nil || replay.Error.Code != provider.CodeInvalidResponse {
		t.Fatalf("the booked failure was not replayed: %s", replay.JSON())
	}
	if f.prov.Calls() != 1 || f.monthBooked(t) != testCost {
		t.Fatalf("the replay dispatched or booked again: calls=%d booked=%d", f.prov.Calls(), f.monthBooked(t))
	}
	var attempts int
	guardQueryRow(t, f.path, `SELECT COUNT(*) FROM attempts`, &attempts)
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// TestServiceGuardEnforcesRouteCapabilityLimit keeps the route capability part
// of the guard: the order allows 12 tokens, the route only 5, and the engine
// reports 8. The answer fails on the smaller route limit and is booked once.
func TestServiceGuardEnforcesRouteCapabilityLimit(t *testing.T) {
	b := defaultBehavior()
	b.OutputTokens = 8
	capped := &cappedProvider{Provider: mock.New("mock", true, b), caps: provider.Capabilities{
		FinishReasons:   map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
		MaxOutputTokens: 5,
	}}
	svc, led, path := newGuardService(t, capped, testProfiles()[testProfile])
	raw := guardMaxOrder("p8-route-cap", "t", 12, true)
	resp := svc.Execute(context.Background(), testClient, raw)
	if !resp.IsError() || resp.Error == nil ||
		resp.Error.Code != provider.CodeInvalidResponse || resp.Error.Scope != "engine" {
		t.Fatalf("an engine answer beyond the route limit must fail: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 8 {
		t.Fatalf("the reported output tokens were not booked with the failure: %s", resp.JSON())
	}
	if capped.Calls() != 1 {
		t.Fatalf("provider calls = %d, want 1", capped.Calls())
	}
	if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens int64
	guardQueryRow(t, path, `SELECT output_tokens FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens)
	if outTokens != 8 {
		t.Fatalf("booked output tokens = %d, want 8", outTokens)
	}
	if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != testCost {
		t.Fatalf("month booked = %d (%v), want %d", booked, err, testCost)
	}
}

// TestServiceGuardRejectsNegativeOutputTokens keeps a negative reported count a
// contract violation: the answer never completes and the invalid value is
// dropped instead of being booked as a negative consumption.
func TestServiceGuardRejectsNegativeOutputTokens(t *testing.T) {
	b := defaultBehavior()
	b.OutputTokens = -3
	f := newFixture(t, b)
	raw := guardMaxOrder("p8-negative", "t", 5, true)
	resp := f.run(t, raw)
	if !resp.IsError() || resp.Error == nil || resp.Error.Code != provider.CodeInvalidResponse {
		t.Fatalf("a negative output count must fail the order: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "" || resp.ResultStatus != "" {
		t.Fatalf("a negative output count leaked into the result: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens != nil {
		t.Fatalf("the invalid negative count must not be shown: %s", resp.JSON())
	}
	if resp.Usage.InputTokens == nil || *resp.Usage.InputTokens != 120 {
		t.Fatalf("the valid input count was lost: %s", resp.JSON())
	}
	if f.prov.Calls() != 1 {
		t.Fatalf("provider calls = %d, want 1", f.prov.Calls())
	}
	if state, request := guardStates(t, f.path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens sql.NullInt64
	guardQueryRow(t, f.path, `SELECT output_tokens FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens)
	if outTokens.Valid {
		t.Fatalf("the invalid negative count was booked as %d", outTokens.Int64)
	}
	if booked := f.monthBooked(t); booked != testCost {
		t.Fatalf("month booked = %d, want the reported cost %d", booked, testCost)
	}
}

// TestNegativeInputTokensNeverCompleteOrBookNegative keeps the adjacent usage
// path honest: a negative input token count is a contract violation too, the
// answer never completes and no negative number reaches the ledger. Valid
// fields of the same report (output tokens, cost) are still booked.
func TestNegativeInputTokensNeverCompleteOrBookNegative(t *testing.T) {
	t.Run("local adapter", func(t *testing.T) {
		engine := &guardLocalEngine{body: `{"model":"m1","choices":[{"index":0,"finish_reason":"stop",` +
			`"message":{"role":"assistant","content":"42"}}],` +
			`"usage":{"prompt_tokens":-31,"completion_tokens":4}}`}
		src := httptest.NewServer(engine.handler())
		t.Cleanup(src.Close)
		adapter, err := local.New(local.Config{
			BaseURL: src.URL + "/v1", Model: "m1", ContextTokens: 4096,
			MaxOutputTokens: 2048, StopSemantics: local.StopDistinct, CallTimeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		svc, led, path := newGuardService(t, adapter, guardLocalProfile())
		resp := svc.Execute(context.Background(), testClient, guardMaxOrder("neg-input-local", "t", 64, false))
		if !resp.IsError() || resp.Error == nil || resp.Error.Code != provider.CodeInvalidResponse {
			t.Fatalf("a negative input count must fail the order: %s", resp.JSON())
		}
		if resp.Result != "" || resp.Draft != "" || resp.ResultStatus != "" {
			t.Fatalf("a negative usage report leaked into the result: %s", resp.JSON())
		}
		if resp.Usage == nil || resp.Usage.InputTokens != nil ||
			resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 4 {
			t.Fatalf("only the invalid input count must be dropped: %s", resp.JSON())
		}
		if got := engine.chats.Load(); got != 1 {
			t.Fatalf("engine chats = %d, want exactly 1", got)
		}
		if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
			t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
		}
		var inTokens sql.NullInt64
		var outTokens int64
		guardQueryRow(t, path,
			`SELECT input_tokens, output_tokens FROM attempts ORDER BY id DESC LIMIT 1`,
			&inTokens, &outTokens)
		if inTokens.Valid || outTokens != 4 {
			t.Fatalf("booked input/output = %v/%d, want NULL/4", inTokens, outTokens)
		}
		if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != 0 {
			t.Fatalf("month booked = %d (%v), want 0 for the local route", booked, err)
		}
	})

	t.Run("service provider", func(t *testing.T) {
		b := defaultBehavior()
		b.InputTokens = -5
		f := newFixture(t, b)
		resp := f.run(t, guardMaxOrder("neg-input-service", "t", 64, true))
		if !resp.IsError() || resp.Error == nil || resp.Error.Code != provider.CodeInvalidResponse {
			t.Fatalf("a negative input count must fail the order: %s", resp.JSON())
		}
		if resp.Usage == nil || resp.Usage.InputTokens != nil ||
			resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 80 ||
			resp.Usage.CostUSD != "0.0002" {
			t.Fatalf("only the invalid input count must be dropped: %s", resp.JSON())
		}
		if f.prov.Calls() != 1 {
			t.Fatalf("provider calls = %d, want 1", f.prov.Calls())
		}
		if state, request := guardStates(t, f.path); state != ledger.StateBooked || request != ledger.RequestFailed {
			t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
		}
		var inTokens sql.NullInt64
		var outTokens int64
		guardQueryRow(t, f.path,
			`SELECT input_tokens, output_tokens FROM attempts ORDER BY id DESC LIMIT 1`,
			&inTokens, &outTokens)
		if inTokens.Valid || outTokens != 80 {
			t.Fatalf("booked input/output = %v/%d, want NULL/80", inTokens, outTokens)
		}
	})
}

// TestNegativeCostAndCreditsAreSanitized keeps the metadata honest when a
// provider reports a negative amount: the invalid amount is dropped, the cost
// or credit source becomes unknown instead of claiming "reported", valid token
// counts are still booked, and the reservation stays bound without a resend.
func TestNegativeCostAndCreditsAreSanitized(t *testing.T) {
	t.Run("negative cost", func(t *testing.T) {
		b := defaultBehavior()
		b.CostNano = -200_000
		f := newFixture(t, b)
		raw := guardMaxOrder("neg-cost", "t", 128, true)
		resp := f.run(t, raw)
		if !resp.IsError() || resp.Error == nil || resp.Error.Code != provider.CodeInvalidResponse {
			t.Fatalf("a negative cost must fail the order: %s", resp.JSON())
		}
		if resp.Usage == nil || resp.Usage.CostUSD != "" || resp.Usage.CostSource != "unknown" {
			t.Fatalf("the negative cost must be dropped with an unknown source: %s", resp.JSON())
		}
		if resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 80 {
			t.Fatalf("the valid output count was lost: %s", resp.JSON())
		}
		if !contains(resp.Uncertainties, "cost: unknown, reservation stays bound") {
			t.Fatalf("missing uncertainty for the unknown cost: %v", resp.Uncertainties)
		}
		if f.prov.Calls() != 1 {
			t.Fatalf("provider calls = %d, want 1", f.prov.Calls())
		}
		if state, _ := guardStates(t, f.path); state != ledger.StateHeld {
			t.Fatalf("attempt state = %s, want held", state)
		}
		var reportedNano sql.NullInt64
		guardQueryRow(t, f.path, `SELECT reported_nano FROM attempts ORDER BY id DESC LIMIT 1`, &reportedNano)
		if reportedNano.Valid {
			t.Fatalf("the negative cost was booked as %d", reportedNano.Int64)
		}
		replay := f.run(t, raw)
		if !replay.Duplicate || replay.Error == nil || replay.Error.Code != execute.CodeUnresolved {
			t.Fatalf("the held attempt must replay as unresolved: %s", replay.JSON())
		}
		if f.prov.Calls() != 1 {
			t.Fatalf("the replay sent the order again: calls = %d", f.prov.Calls())
		}
	})

	t.Run("negative credits", func(t *testing.T) {
		b := creditBehavior()
		b.CreditNano = -testCreditCost
		f := newCreditFixture(t, b, testCreditMonth)
		raw := order("neg-credits", "t")
		resp := f.run(t, raw)
		if !resp.IsError() || resp.Error == nil || resp.Error.Code != provider.CodeInvalidResponse {
			t.Fatalf("negative credits must fail the order: %s", resp.JSON())
		}
		if !contains(resp.Uncertainties, "credits: unknown, reservation stays bound") {
			t.Fatalf("the dropped credits must be reported as unknown: %v", resp.Uncertainties)
		}
		if resp.Usage == nil || resp.Usage.Credits != nil {
			t.Fatalf("a negative credit amount must not be shown: %s", resp.JSON())
		}
		if f.prov.Calls() != 1 {
			t.Fatalf("provider calls = %d, want 1", f.prov.Calls())
		}
		if state, _ := guardStates(t, f.path); state != ledger.StateHeld {
			t.Fatalf("attempt state = %s, want held", state)
		}
		if booked := f.monthBookedCredits(t); booked != testCreditBound {
			t.Fatalf("month credits booked = %d, want the bound %d", booked, testCreditBound)
		}
		replay := f.run(t, raw)
		if !replay.Duplicate || replay.Error == nil || replay.Error.Code != execute.CodeUnresolved {
			t.Fatalf("the held attempt must replay as unresolved: %s", replay.JSON())
		}
		if f.prov.Calls() != 1 {
			t.Fatalf("the replay sent the order again: calls = %d", f.prov.Calls())
		}
	})
}

// TestOpenRouterRouteReportingOverTheLimitFailsAndBooksUsage is the W-P2-14(i)
// case end to end: an OpenRouter route allows 5 output tokens, the provider
// reports 12 in a complete-looking answer. The route must fail, book the
// reported tokens and cost once, and never present the answer as complete.
func TestOpenRouterRouteReportingOverTheLimitFailsAndBooksUsage(t *testing.T) {
	var posts, keyGets atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			keyGets.Add(1)
			_, _ = w.Write([]byte(`{"data":{"is_management_key":false,"limit":5,"limit_remaining":"5"}}`))
		case "/chat/completions":
			posts.Add(1)
			_, _ = w.Write([]byte(`{"model":"vendor/model","provider":"Azure","choices":[{"index":0,"finish_reason":"stop",` +
				`"message":{"role":"assistant","content":"a very long answer","tool_calls":null}}],` +
				`"usage":{"cost":0.000001,"prompt_tokens":24,"completion_tokens":12}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	adapter, err := openrouter.New(openrouter.Config{
		BaseURL: srv.URL, AllowInsecure: true, APIKey: "test-key", Model: "vendor/model",
		Subprovider: "Azure", PriceInputNanoPerMTok: 100_000_000, PriceOutputNanoPerMTok: 400_000_000,
		InputOverheadTokens: 32, ContextTokens: 4096, MaxOutputTokens: 5, CallTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	profile := policy.Profile{
		Name: testProfile, Quality: policy.QualityStandard, Cloud: true,
		Provider: "openrouter", Model: "vendor/model", DefaultOutputTokens: 5,
	}
	svc, led, path := newGuardService(t, adapter, profile)
	raw := guardMaxOrder("or-12-at-5", "t", 5, true)
	resp := svc.Execute(context.Background(), testClient, raw)
	if !resp.IsError() || resp.Error == nil ||
		resp.Error.Code != provider.CodeInvalidResponse || resp.Error.Scope != "engine" {
		t.Fatalf("an OpenRouter answer beyond the route limit must fail: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "" || resp.ResultStatus != "" {
		t.Fatalf("the over-limit answer leaked into the result: %s", resp.JSON())
	}
	if resp.ProviderDispatch != "sent" || resp.FinishReason != "stop" {
		t.Fatalf("dispatch or finish reason lost: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens == nil || *resp.Usage.OutputTokens != 12 {
		t.Fatalf("the reported output tokens were not booked with the failure: %s", resp.JSON())
	}
	if resp.Usage.CostUSD != "0.000001" || resp.Usage.CostSource != "reported" {
		t.Fatalf("the reported cost was not booked with the failure: %s", resp.JSON())
	}
	if posts.Load() != 1 || keyGets.Load() != 1 {
		t.Fatalf("provider traffic = %d posts / %d key checks, want 1/1", posts.Load(), keyGets.Load())
	}
	if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens, reportedNano int64
	guardQueryRow(t, path, `SELECT output_tokens, reported_nano FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens, &reportedNano)
	if outTokens != 12 || reportedNano != 1000 {
		t.Fatalf("booked tokens/cost = %d/%d, want 12/1000", outTokens, reportedNano)
	}
	if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != 1000 {
		t.Fatalf("month booked = %d (%v), want 1000", booked, err)
	}
	replay := svc.Execute(context.Background(), testClient, raw)
	if !replay.Duplicate || replay.Error == nil || replay.Error.Code != provider.CodeInvalidResponse {
		t.Fatalf("the booked failure was not replayed: %s", replay.JSON())
	}
	if posts.Load() != 1 || keyGets.Load() != 1 {
		t.Fatalf("the replay reached the provider: %d posts / %d key checks", posts.Load(), keyGets.Load())
	}
	if booked, _ := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); booked != 1000 {
		t.Fatalf("the replay booked twice: %d", booked)
	}
	var attempts int
	guardQueryRow(t, path, `SELECT COUNT(*) FROM attempts`, &attempts)
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// TestUnconfirmedOutputStillBooksReportedCost covers consumption independent of
// the result quality: the provider reports its input tokens and cost but no
// output count. The answer stays unconfirmed, while the reported cost is booked
// exactly once and never again on replay.
func TestUnconfirmedOutputStillBooksReportedCost(t *testing.T) {
	var posts, keyGets atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			keyGets.Add(1)
			_, _ = w.Write([]byte(`{"data":{"is_management_key":false,"limit":5,"limit_remaining":"5"}}`))
		case "/chat/completions":
			posts.Add(1)
			_, _ = w.Write([]byte(`{"model":"vendor/model","provider":"Azure","choices":[{"index":0,"finish_reason":"stop",` +
				`"message":{"role":"assistant","content":"result text","tool_calls":null}}],` +
				`"usage":{"cost":0.000001,"prompt_tokens":24}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	adapter, err := openrouter.New(openrouter.Config{
		BaseURL: srv.URL, AllowInsecure: true, APIKey: "test-key", Model: "vendor/model",
		Subprovider: "Azure", PriceInputNanoPerMTok: 100_000_000, PriceOutputNanoPerMTok: 400_000_000,
		InputOverheadTokens: 32, ContextTokens: 4096, MaxOutputTokens: 5, CallTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	profile := policy.Profile{
		Name: testProfile, Quality: policy.QualityStandard, Cloud: true,
		Provider: "openrouter", Model: "vendor/model", DefaultOutputTokens: 5,
	}
	svc, led, path := newGuardService(t, adapter, profile)
	raw := guardMaxOrder("or-no-output", "t", 5, true)
	resp := svc.Execute(context.Background(), testClient, raw)
	if !resp.IsError() || resp.Status != "error" || resp.ResultStatus != "unconfirmed" {
		t.Fatalf("an answer without a reported output count must be unconfirmed: %s", resp.JSON())
	}
	if resp.Result != "" || resp.Draft != "result text" {
		t.Fatalf("the unconfirmed text was not kept as a draft: %s", resp.JSON())
	}
	if resp.Error == nil || resp.Error.Code != execute.CodeOutputUnconfirmed || resp.Error.Scope != "result" {
		t.Fatalf("unexpected error: %s", resp.JSON())
	}
	if resp.Usage == nil || resp.Usage.OutputTokens != nil {
		t.Fatalf("the missing output count must stay unknown: %s", resp.JSON())
	}
	if resp.Usage.InputTokens == nil || *resp.Usage.InputTokens != 24 {
		t.Fatalf("the reported input tokens were lost: %s", resp.JSON())
	}
	if resp.Usage.CostUSD != "0.000001" || resp.Usage.CostSource != "reported" {
		t.Fatalf("the reported cost must be booked with the unconfirmed answer: %s", resp.JSON())
	}
	if posts.Load() != 1 || keyGets.Load() != 1 {
		t.Fatalf("provider traffic = %d posts / %d key checks, want 1/1", posts.Load(), keyGets.Load())
	}
	if state, request := guardStates(t, path); state != ledger.StateBooked || request != ledger.RequestFailed {
		t.Fatalf("attempt = %s, request = %s, want booked/failed", state, request)
	}
	var outTokens sql.NullInt64
	var reportedNano int64
	guardQueryRow(t, path, `SELECT output_tokens, reported_nano FROM attempts ORDER BY id DESC LIMIT 1`, &outTokens, &reportedNano)
	if outTokens.Valid || reportedNano != 1000 {
		t.Fatalf("booked output tokens/cost = %v/%d, want NULL/1000", outTokens, reportedNano)
	}
	if booked, err := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); err != nil || booked != 1000 {
		t.Fatalf("month booked = %d (%v), want 1000", booked, err)
	}
	replay := svc.Execute(context.Background(), testClient, raw)
	if !replay.Duplicate || replay.ResultStatus != "unconfirmed" || !replay.IsError() {
		t.Fatalf("the unconfirmed outcome was not replayed: %s", replay.JSON())
	}
	if posts.Load() != 1 || keyGets.Load() != 1 {
		t.Fatalf("the replay reached the provider: %d posts / %d key checks", posts.Load(), keyGets.Load())
	}
	if booked, _ := led.MonthBooked(context.Background(), time.Now().UTC().Format("2006-01")); booked != 1000 {
		t.Fatalf("the replay booked twice: %d", booked)
	}
	var attempts int
	guardQueryRow(t, path, `SELECT COUNT(*) FROM attempts`, &attempts)
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

// TestOutputUnverifiedKeepsTheClassificationOrder locks the order in
// classifyResult: truncation, unknown finish, empty or invalid JSON keep their
// meaning; only a usable answer whose output length is unverified becomes an
// unconfirmed draft.
func TestOutputUnverifiedKeepsTheClassificationOrder(t *testing.T) {
	zero := int64(0)
	terminal := func(content, finish string) provider.Result {
		return provider.Result{
			Content: content, ActualModel: "glm-5.3-flash", Subprovider: "llama-cpp",
			FinishReason: finish,
			Usage:        provider.Usage{CostNanoUSD: &zero, CostSource: "local"},
		}
	}
	cases := []struct {
		name, format, status, code string
		answer                     provider.Result
	}{
		{"length wins over missing usage", "text", "truncated", execute.CodeOutputTruncated,
			terminal("partial", "length")},
		{"unknown finish wins over missing usage", "text", "unconfirmed", execute.CodeOutputUnconfirmed,
			terminal("partial", "error")},
		{"empty answer stays invalid", "text", "invalid", execute.CodeOutputInvalid,
			terminal(" ", "stop")},
		{"invalid JSON stays invalid", "json", "invalid", execute.CodeOutputInvalid,
			terminal("not json", "stop")},
		{"missing output usage becomes unconfirmed", "text", "unconfirmed", execute.CodeOutputUnconfirmed,
			terminal("42", "stop")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newLocalFixture(t, &noMeteringRoute{answer: tc.answer})
			raw := json.RawMessage(`{"request_id":"order-class","task":"t","format":"` + tc.format + `"}`)
			resp := f.run(t, raw)
			if resp.ResultStatus != tc.status || !resp.IsError() || resp.Error == nil || resp.Error.Code != tc.code {
				t.Fatalf("unexpected classification: %s", resp.JSON())
			}
			if tc.name == "missing output usage becomes unconfirmed" {
				if resp.Draft != "42" || resp.Result != "" {
					t.Fatalf("the unverified answer was not kept as a draft: %s", resp.JSON())
				}
				if !contains(resp.Uncertainties, "output_tokens: unknown") {
					t.Fatalf("the missing output count was not reported: %v", resp.Uncertainties)
				}
			}
		})
	}
}
