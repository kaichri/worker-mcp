// Package execute orchestrates one order from validation to settlement.
package execute

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"worker-mcp/internal/ledger"
	"worker-mcp/internal/money"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
)

const (
	CodeShuttingDown      = "SHUTTING_DOWN"
	CodeBudgetExceeded    = "BUDGET_EXCEEDED"
	CodeBudgetUnverified  = "BUDGET_UNVERIFIED"
	CodeDuplicateMismatch = "DUPLICATE_REQUEST_MISMATCH"
	CodeRouteBlocked      = "ROUTE_BLOCKED"
	CodeUnresolved        = "UNRESOLVED_BILLING"
	CodeRateLimited       = "RATE_LIMITED"
	CodeInternal          = "INTERNAL"
	CodeInProgress        = "IN_PROGRESS"
	CodeOutputTruncated   = "OUTPUT_TRUNCATED"
	CodeOutputInvalid     = "OUTPUT_INVALID"
	CodeOutputUnconfirmed = "OUTPUT_UNCONFIRMED"
)

// defaultSettleTimeout bounds every ledger write that closes an order.
const defaultSettleTimeout = 5 * time.Second

// Usage is the compact consumption report. Absent fields are unknown, never zero.
type Usage struct {
	InputTokens     *int64     `json:"input_tokens,omitempty"`
	ReasoningTokens *int64     `json:"reasoning_tokens,omitempty"`
	OutputTokens    *int64     `json:"output_tokens,omitempty"`
	CostUSD         string     `json:"cost_usd,omitempty"`
	CostSource      string     `json:"cost_source,omitempty"`
	ReservedUSD     string     `json:"reserved_usd,omitempty"`
	Credits         *CreditOut `json:"credits,omitempty"`
}

// CreditOut is the consumption in the separate credit unit. USD and credits are
// never converted into each other.
type CreditOut struct {
	Amount     string `json:"amount,omitempty"`
	Source     string `json:"source,omitempty"`
	Rounds     int    `json:"rounds,omitempty"`
	Incomplete bool   `json:"incomplete,omitempty"`
	Reserved   string `json:"reserved,omitempty"`
}

// ErrorOut is a normalized failure without provider raw text.
type ErrorOut struct {
	Code    string   `json:"code"`
	Scope   string   `json:"scope,omitempty"`
	Detail  string   `json:"detail,omitempty"`
	Minimum *int     `json:"minimum,omitempty"`
	Maximum *int     `json:"maximum,omitempty"`
	Allowed []string `json:"allowed,omitempty"`
}

// Response is the compact tool answer.
type Response struct {
	RequestID        string    `json:"request_id,omitempty"`
	Status           string    `json:"status"`
	Result           string    `json:"result,omitempty"`
	Draft            string    `json:"draft,omitempty"`
	ResultStatus     string    `json:"result_status,omitempty"`
	FinishReason     string    `json:"finish_reason,omitempty"`
	ReasoningEffort  string    `json:"reasoning_effort,omitempty"`
	ProviderDispatch string    `json:"provider_dispatch"`
	Format           string    `json:"format,omitempty"`
	Provider         string    `json:"provider,omitempty"`
	Model            string    `json:"model,omitempty"`
	Subprovider      string    `json:"subprovider,omitempty"`
	DurationMS       int64     `json:"duration_ms,omitempty"`
	Usage            *Usage    `json:"usage,omitempty"`
	Attempts         int       `json:"attempts"`
	Reason           string    `json:"reason,omitempty"`
	Duplicate        bool      `json:"duplicate,omitempty"`
	RetryAfterMS     int64     `json:"retry_after_ms,omitempty"`
	Error            *ErrorOut `json:"error,omitempty"`
	Uncertainties    []string  `json:"uncertainties,omitempty"`
}

// JSON renders the response compactly.
func (r Response) JSON() string {
	encoded, err := json.Marshal(r)
	if err != nil {
		return `{"status":"error","error":{"code":"INTERNAL","detail":"response encoding"}}`
	}
	return string(encoded)
}

// IsError reports whether the tool result must be flagged as an error.
func (r Response) IsError() bool { return r.Status == "error" }

// Selector chooses the provider for an order. A pool-backed selector returns
// the selected route and model; an error means that no route matches and the
// order is refused before anything is reserved or sent.
type Selector interface {
	SelectOrder(ctx context.Context, in policy.Input) (provider.Provider, provider.RouteInfo, error)
}

// Config wires the service.
type Config struct {
	Ledger   *ledger.Ledger
	Provider provider.Provider
	// Selector routes each order when set and takes precedence over Provider.
	Selector              Selector
	Profiles              map[string]policy.Profile
	DefaultProfile        string
	Limits                policy.Limits
	MonthLimitNano        int64
	MonthLimitNanoCredits int64
	SettleTimeout         time.Duration
	Logger                *slog.Logger
	Now                   func() time.Time
}

// Service executes orders serially.
type Service struct {
	cfg       Config
	slot      chan struct{}
	accepting atomic.Bool
	// live is the swappable runtime view. An order reads it once at its start,
	// so a concurrent management update never changes a running order.
	live atomic.Pointer[Runtime]
}

// Runtime is the part of the service configuration that the management API
// may replace while the server runs. The ledger, the logger and the clock stay
// with the immutable Config: they are infrastructure, not policy.
type Runtime struct {
	Selector              Selector
	Provider              provider.Provider
	Profiles              map[string]policy.Profile
	DefaultProfile        string
	Limits                policy.Limits
	MonthLimitNano        int64
	MonthLimitNanoCredits int64
}

// New builds the service.
func New(cfg Config) (*Service, error) {
	if cfg.Ledger == nil || (cfg.Provider == nil && cfg.Selector == nil) {
		return nil, errors.New("execute: ledger and provider are required")
	}
	if len(cfg.Profiles) == 0 {
		return nil, errors.New("execute: no profile configured")
	}
	if _, ok := cfg.Profiles[cfg.DefaultProfile]; !ok {
		return nil, errors.New("execute: default profile is not configured")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SettleTimeout <= 0 {
		cfg.SettleTimeout = defaultSettleTimeout
	}
	s := &Service{cfg: cfg, slot: make(chan struct{}, 1)}
	s.accepting.Store(true)
	s.live.Store(&Runtime{
		Selector: cfg.Selector, Provider: cfg.Provider, Profiles: cfg.Profiles,
		DefaultProfile: cfg.DefaultProfile, Limits: cfg.Limits,
		MonthLimitNano: cfg.MonthLimitNano, MonthLimitNanoCredits: cfg.MonthLimitNanoCredits,
	})
	return s, nil
}

// ApplyRuntime atomically replaces the routing, the profiles and the limits.
// Orders that are already running keep the view they started with, because
// every order reads the runtime once at its start.
func (s *Service) ApplyRuntime(r Runtime) error {
	if len(r.Profiles) == 0 {
		return errors.New("execute: no profile configured")
	}
	if _, ok := r.Profiles[r.DefaultProfile]; !ok {
		return errors.New("execute: default profile is not configured")
	}
	if r.Selector == nil && r.Provider == nil {
		return errors.New("execute: selector and provider are both empty")
	}
	s.live.Store(&r)
	return nil
}

// Runtime returns the currently installed runtime view. The management API
// uses it to restore the previous view when an apply fails after the swap but
// before its audit completion is durable.
func (s *Service) Runtime() Runtime {
	return *s.live.Load()
}

func (s *Service) InputSchema() json.RawMessage {
	// The live runtime, not the start configuration: after a dynamic limit
	// change the advertised schema must match the enforced bounds.
	rt := s.live.Load()
	return policy.ConfiguredSchema(rt.Limits, rt.Profiles[rt.DefaultProfile])
}

// Accepting reports whether new orders are taken.
func (s *Service) Accepting() bool { return s.accepting.Load() }

// SettleTimeout is the upper bound of one closing ledger write.
func (s *Service) SettleTimeout() time.Duration { return s.cfg.SettleTimeout }

// BeginShutdown stops accepting new orders.
func (s *Service) BeginShutdown() { s.accepting.Store(false) }

// WaitIdle blocks until no order is in flight or the context ends.
func (s *Service) WaitIdle(ctx context.Context) bool {
	select {
	case s.slot <- struct{}{}:
		<-s.slot
		return true
	case <-ctx.Done():
		return false
	}
}

// Execute runs one order. It never resends and never books twice.
func (s *Service) Execute(ctx context.Context, client string, raw json.RawMessage) Response {
	started := s.cfg.Now()
	if !s.Accepting() {
		return reject("", CodeShuttingDown, "", "no new orders", 0)
	}
	rt := s.live.Load()
	in, violation := policy.Parse(raw, rt.Limits, rt.Profiles, rt.DefaultProfile)
	if violation != nil {
		resp := s.rejectEvent(client, in.RequestID, violation.Code, violation.Field, violation.Detail, 0)
		resp.Error.Minimum, resp.Error.Maximum, resp.Error.Allowed = violation.Minimum, violation.Maximum, violation.Allowed
		return resp
	}
	profile := rt.Profiles[in.Profile]
	prov, route, serr := s.selectProvider(ctx, in, profile, rt)
	if serr != nil {
		return s.rejectEvent(client, in.RequestID, policy.CodeNoModel, "profile", "no eligible route", 0)
	}
	if violation := routePermissionViolation(in, prov); violation != nil {
		return s.rejectEvent(client, in.RequestID, violation.Code, violation.Field, violation.Detail, 0)
	}

	req := provider.Request{
		RequestID:       in.RequestID,
		Task:            in.Task,
		Context:         in.Context,
		ModelID:         route.Model,
		MaxOutputTokens: in.MaxOutputTokens,
		Format:          in.Format,
		ReasoningEffort: in.ReasoningEffort,
	}
	estimate, err := prov.Estimate(req)
	credits := estimate.Credits
	switch {
	case err != nil:
		return s.rejectEvent(client, in.RequestID, CodeBudgetUnverified, "budget", "no enforceable cost bound", 0)
	case credits == nil && !estimate.Verified:
		return s.rejectEvent(client, in.RequestID, CodeBudgetUnverified, "budget", "no enforceable cost bound", 0)
	case credits != nil && (estimate.Verified || estimate.BoundNanoUSD != 0):
		return s.rejectEvent(client, in.RequestID, CodeBudgetUnverified, "budget", "usd and credits must not be mixed", 0)
	case credits != nil && credits.Bound <= 0:
		return s.rejectEvent(client, in.RequestID, CodeBudgetUnverified, "credits", "no enforceable credit bound", 0)
	case credits != nil && (in.BudgetNanoCredits <= 0 || rt.MonthLimitNanoCredits <= 0):
		return s.rejectEvent(client, in.RequestID, CodeBudgetUnverified, "credits", "no configured credit limit", 0)
	case credits != nil && in.BudgetUSDRequested:
		// The caller named a USD cap that this route cannot honour. The order
		// is refused instead of silently billing a different unit.
		return s.rejectEvent(client, in.RequestID, policy.CodeValidation, "budget.usd", "not used on a credit route", 0)
	}
	bound := estimate.BoundNanoUSD
	var boundCredits int64
	if credits != nil {
		boundCredits = credits.Bound
	}

	orderCtx, cancel := context.WithTimeout(ctx, time.Duration(in.TimeoutMS)*time.Millisecond)
	defer cancel()
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-orderCtx.Done():
		code := provider.CodeCancelled
		if errors.Is(orderCtx.Err(), context.DeadlineExceeded) {
			code = provider.CodeTimeout
		}
		return s.rejectEvent(client, in.RequestID, code, "request", "order expired while waiting for the execution slot", 0)
	}
	if !s.Accepting() {
		// The shutdown began while the order waited for the execution slot.
		// Nothing was reserved, so the order ends without touching the ledger.
		return reject(in.RequestID, CodeShuttingDown, "", "no new orders", 0)
	}

	reserveCtx, cancelReserve := s.settleCtx()
	outcome, err := s.cfg.Ledger.Reserve(reserveCtx, ledger.ReserveInput{
		Client:                  client,
		RequestID:               in.RequestID,
		Fingerprint:             in.Fingerprint,
		Profile:                 in.Profile,
		DataClass:               in.DataClass,
		CloudAllowed:            in.CloudAllowed,
		Provider:                prov.Name(),
		RequestedModel:          route.Model,
		BoundNano:               bound,
		RequestLimitNano:        in.BudgetNano,
		MonthWindow:             started.UTC().Format("2006-01"),
		MonthLimitNano:          rt.MonthLimitNano,
		BoundNanoCredits:        boundCredits,
		RequestLimitNanoCredits: in.BudgetNanoCredits,
		MonthLimitNanoCredits:   rt.MonthLimitNanoCredits,
		Now:                     started,
	})
	cancelReserve()
	if err != nil {
		return reject(in.RequestID, CodeInternal, "", "reservation failed", 0)
	}
	if outcome.Mismatch {
		return s.rejectEvent(client, in.RequestID, CodeDuplicateMismatch, "request_id", "reused with other input", 0)
	}
	if outcome.Duplicate {
		s.recordDuplicate(client, in.RequestID)
		return s.replay(in.RequestID, outcome.Stored)
	}
	if outcome.BlockedReason != "" {
		return s.rejectEvent(client, in.RequestID, CodeRouteBlocked, "provider", outcome.BlockedReason, 0)
	}
	if outcome.RequestLimit {
		return s.rejectEvent(client, in.RequestID, CodeBudgetExceeded, "request", "bound exceeds order budget", 0)
	}
	if outcome.MonthExceeded {
		return s.rejectEvent(client, in.RequestID, CodeBudgetExceeded, "month", "monthly limit reached", 0)
	}
	if outcome.RequestLimitCredits {
		return s.rejectEvent(client, in.RequestID, CodeBudgetExceeded, "request", "credit bound exceeds order credit budget", 0)
	}
	if outcome.MonthExceededCredits {
		return s.rejectEvent(client, in.RequestID, CodeBudgetExceeded, "month", "monthly credit limit reached", 0)
	}

	if resp, aborted := s.releaseUnsent(orderCtx, in, outcome.AttemptPK, started); aborted {
		return s.logAndReturn(client, in, route, prov.Name(), resp, started, resp.Error.Code)
	}

	quota, qerr := prov.Quota(orderCtx)
	quotaNote := ""
	if credits != nil {
		// A credit route has no headless quota interface. The missing
		// information is never treated as an unlimited quota: the finite local
		// credit limits stay the only bound and the gap is reported.
		switch {
		case qerr != nil || quota.RemainingNanoCredits == nil:
			quotaNote = "quota: not retrievable, the local credit limit is the only bound"
		case *quota.RemainingNanoCredits < boundCredits:
			s.settle(outcome.AttemptPK, ledger.SettleInput{
				State: ledger.StateReleased, ErrorCode: CodeBudgetExceeded, ErrorScope: "credits",
				DurationMS: s.elapsed(started), Now: s.cfg.Now(),
				Response: reject(in.RequestID, CodeBudgetExceeded, "credits", "credit quota below bound", 1).JSON(),
			})
			return s.logAndReturn(client, in, route, prov.Name(),
				reject(in.RequestID, CodeBudgetExceeded, "credits", "credit quota below bound", 1), started,
				CodeBudgetExceeded)
		}
	} else {
		if qerr != nil {
			code, scope := CodeBudgetUnverified, "key"
			var perr *provider.Error
			if errors.As(qerr, &perr) {
				code, scope = perr.Code, perr.Scope
			}
			s.settle(outcome.AttemptPK, ledger.SettleInput{
				State: ledger.StateReleased, ErrorCode: code, ErrorScope: scope,
				DurationMS: s.elapsed(started), Now: s.cfg.Now(),
				Response: reject(in.RequestID, code, scope, "pre-flight check failed", 1).JSON(),
			})
			return s.logAndReturn(client, in, route, prov.Name(),
				reject(in.RequestID, code, scope, "pre-flight check failed", 1), started, code)
		}
		if quota.NoMetering {
			quotaNote = "quota: the endpoint reports no metering, the local limits " +
				"and the order rate limit are the only bounds"
		} else {
			if !quota.Verified || quota.RemainingNano == nil {
				s.settle(outcome.AttemptPK, ledger.SettleInput{
					State: ledger.StateReleased, ErrorCode: CodeBudgetUnverified, ErrorScope: "key",
					DurationMS: s.elapsed(started), Now: s.cfg.Now(),
					Response: reject(in.RequestID, CodeBudgetUnverified, "key", "no verified key limit", 1).JSON(),
				})
				return s.logAndReturn(client, in, route, prov.Name(),
					reject(in.RequestID, CodeBudgetUnverified, "key", "no verified key limit", 1), started,
					CodeBudgetUnverified)
			}
			available := *quota.RemainingNano
			if quota.BudgetNano != nil && *quota.BudgetNano < available {
				available = *quota.BudgetNano
			}
			if available < bound {
				s.settle(outcome.AttemptPK, ledger.SettleInput{
					State: ledger.StateReleased, ErrorCode: CodeBudgetExceeded, ErrorScope: "key",
					DurationMS: s.elapsed(started), Now: s.cfg.Now(),
					Response: reject(in.RequestID, CodeBudgetExceeded, "key", "key budget below bound", 1).JSON(),
				})
				return s.logAndReturn(client, in, route, prov.Name(),
					reject(in.RequestID, CodeBudgetExceeded, "key", "key budget below bound", 1), started,
					CodeBudgetExceeded)
			}
		}
	}

	if resp, aborted := s.releaseUnsent(orderCtx, in, outcome.AttemptPK, started); aborted {
		return s.logAndReturn(client, in, route, prov.Name(), resp, started, resp.Error.Code)
	}
	if violation := routePermissionViolation(in, prov); violation != nil {
		resp := reject(in.RequestID, violation.Code, violation.Field, violation.Detail, 1)
		s.settle(outcome.AttemptPK, ledger.SettleInput{
			State: ledger.StateReleased, ErrorCode: violation.Code, ErrorScope: violation.Field,
			DurationMS: s.elapsed(started), Now: s.cfg.Now(), Response: resp.JSON(),
		})
		return s.logAndReturn(client, in, route, prov.Name(), resp, started, violation.Code)
	}

	sendCtx, cancelSend := s.settleCtx()
	markErr := s.cfg.Ledger.MarkSent(sendCtx, outcome.AttemptPK, s.cfg.Now())
	cancelSend()
	if markErr != nil {
		s.settle(outcome.AttemptPK, ledger.SettleInput{
			State: ledger.StateReleased, ErrorCode: CodeInternal, ErrorScope: "ledger",
			DurationMS: s.elapsed(started), Now: s.cfg.Now(),
			Response: reject(in.RequestID, CodeInternal, "", "send marker failed", 0).JSON(),
		})
		return s.logAndReturn(client, in, route, prov.Name(),
			reject(in.RequestID, CodeInternal, "", "send marker failed", 0), started, CodeInternal)
	}

	result, inferErr := prov.Infer(orderCtx, req)
	caps := provider.CapabilitiesOf(prov)
	if inferErr == nil {
		inferErr = usageContractViolation(caps, in, result)
	}
	duration := s.elapsed(started)
	if inferErr != nil {
		var perr *provider.Error
		code, scope, sent := provider.CodeInternal, "provider", true
		if errors.As(inferErr, &perr) {
			code, scope, sent = perr.Code, perr.Scope, perr.Sent
		}
		// A negative reported count or amount is not a consumption value. Drop
		// it before it reaches the ledger or the answer, so an invalid report
		// can never book a negative usage.
		if perr != nil {
			perr = sanitizeProviderError(perr)
		}
		state := ledger.StateHeld
		if !sent {
			state = ledger.StateReleased
		}
		resp := reject(in.RequestID, code, scope, "provider call failed", 1)
		if sent {
			resp.ProviderDispatch = "possibly_sent"
		}
		if perr != nil {
			resp.FinishReason = perr.FinishReason
			if perr.ResponseReceived {
				resp.ProviderDispatch = "sent"
			}
		}
		resp.Provider = prov.Name()
		resp.ReasoningEffort = in.ReasoningEffort
		resp.Model = route.Model
		settle := ledger.SettleInput{
			State: state, ErrorCode: code, ErrorScope: scope, DurationMS: duration,
			ReasoningTokens: perrReasoning(perr), FinishReason: perrFinishReason(perr),
			Now: s.cfg.Now(),
		}
		if sent && perr != nil && perr.Usage != nil {
			settle.InputTokens = perr.Usage.InputTokens
			settle.OutputTokens = perr.Usage.OutputTokens
			settle.CostSource = perr.Usage.CostSource
		}
		// A failed order can still carry reported consumption, for example a
		// substituted model or a blocked runtime action. Every reported credit
		// is booked, while the order itself stays failed.
		if sent && credits != nil {
			if usage := reportedCredits(perr); usage != nil {
				reported := *usage.Amount
				resp.Usage = &Usage{Credits: &CreditOut{
					Amount:   money.FormatCredits(reported),
					Source:   usage.Source,
					Rounds:   usage.Rounds,
					Reserved: money.FormatCredits(boundCredits),
				}}
				resp.Uncertainties = append(resp.Uncertainties, "credits booked although the order failed")
				settle.State = ledger.StateBooked
				settle.ReportedNanoCredits = &reported
				settle.CreditsSource = usage.Source
				settle.RequestStatus = ledger.RequestFailed
				if reported > boundCredits {
					settle.Overrun = true
					resp.Uncertainties = append(resp.Uncertainties, "reported credits exceeded the reserved bound")
					s.blockRoute(prov.Name(), route.Model, "reported credits exceeded reserved bound")
				}
			} else {
				resp.Uncertainties = append(resp.Uncertainties, "credits: unknown, reservation stays bound")
			}
		} else if sent {
			// A failed call can still report its consumption, for example a
			// substituted model on a route that bills nothing at all. What the
			// provider reports is booked with the failure; only a genuinely
			// unknown amount keeps the reservation bound.
			reported, source := reportedUSD(perr)
			if reported == nil {
				resp.Uncertainties = append(resp.Uncertainties, "cost: unknown, reservation stays bound")
			} else {
				amount := *reported
				resp.Usage = &Usage{CostUSD: money.FormatUSD(amount), CostSource: source}
				if bound > 0 {
					resp.Usage.ReservedUSD = money.FormatUSD(bound)
				}
				settle.State = ledger.StateBooked
				settle.ReportedNano = &amount
				settle.RequestStatus = ledger.RequestFailed
				if amount > bound {
					settle.Overrun = true
					resp.Uncertainties = append(resp.Uncertainties, "reported cost exceeded the reserved bound")
					s.blockRoute(prov.Name(), route.Model, "reported cost exceeded reserved bound")
				}
			}
		}
		// An attempt with unresolved billing keeps no stored answer, so that a
		// replay reports UNRESOLVED_BILLING instead of repeating a transient
		// provider error. A booked attempt has a final outcome and is replayed.
		stored := ""
		if sent && perr != nil && perr.Usage != nil && (settle.InputTokens != nil || settle.OutputTokens != nil || perr.Usage.ReasoningTokens != nil) {
			if resp.Usage == nil {
				resp.Usage = &Usage{CostSource: settle.CostSource}
			}
			resp.Usage.InputTokens = settle.InputTokens
			resp.Usage.OutputTokens = settle.OutputTokens
			resp.Usage.ReasoningTokens = perr.Usage.ReasoningTokens
		}
		if settle.State != ledger.StateHeld {
			stored = resp.JSON()
		}
		settle.Response = stored
		// A settlement failure after dispatch leaves the attempt open in the
		// ledger; the client answer must not present a silently unsettled
		// booking as a clean failure.
		if serr := s.settle(outcome.AttemptPK, settle); serr != nil {
			resp.Uncertainties = append(resp.Uncertainties,
				"billing not settled: the attempt stays open in the ledger")
		}
		return s.logAndReturn(client, in, route, prov.Name(), resp, started, code)
	}

	resp := Response{
		RequestID:        in.RequestID,
		Status:           "ok",
		Result:           result.Content,
		FinishReason:     result.FinishReason,
		ReasoningEffort:  in.ReasoningEffort,
		ProviderDispatch: "sent",
		Format:           in.Format,
		Provider:         prov.Name(),
		Model:            result.ActualModel,
		Subprovider:      result.Subprovider,
		DurationMS:       duration,
		Attempts:         1,
		Reason:           "profile " + in.Profile,
	}
	usage := &Usage{
		InputTokens:     result.Usage.InputTokens,
		OutputTokens:    result.Usage.OutputTokens,
		ReasoningTokens: result.Usage.ReasoningTokens,
		CostSource:      result.Usage.CostSource,
	}
	if bound > 0 {
		usage.ReservedUSD = money.FormatUSD(bound)
	}
	if result.Usage.InputTokens == nil {
		resp.Uncertainties = append(resp.Uncertainties, "input_tokens: unknown")
	}
	if result.Usage.OutputTokens == nil {
		resp.Uncertainties = append(resp.Uncertainties, "output_tokens: unknown")
	}
	code := classifyResult(&resp, caps.FinishReasons, result.ModelSwitched, result.Usage.OutputTokens == nil)
	if quotaNote != "" {
		resp.Uncertainties = append(resp.Uncertainties, quotaNote)
	}
	resp.Uncertainties = append(resp.Uncertainties, result.Uncertainties...)

	settle := ledger.SettleInput{
		AttemptPK:       outcome.AttemptPK,
		InputTokens:     result.Usage.InputTokens,
		OutputTokens:    result.Usage.OutputTokens,
		ReasoningTokens: result.Usage.ReasoningTokens,
		FinishReason:    result.FinishReason,
		CostSource:      result.Usage.CostSource,
		ActualModel:     result.ActualModel,
		Subprovider:     result.Subprovider,
		DurationMS:      duration,
		Now:             s.cfg.Now(),
	}
	// A unit that was bound needs a reported amount before the attempt may be
	// booked; otherwise the reservation stays bound.
	usdOK := credits != nil || result.Usage.CostNanoUSD != nil
	creditOK := true
	if credits != nil {
		cu := result.Usage.Credits
		source, rounds, incomplete := "unknown", 0, false
		if cu != nil {
			source, rounds, incomplete = cu.Source, cu.Rounds, cu.Incomplete
		}
		usage.Credits = &CreditOut{
			Source:     source,
			Rounds:     rounds,
			Incomplete: incomplete,
			Reserved:   money.FormatCredits(boundCredits),
		}
		if cu == nil || cu.Amount == nil {
			creditOK = false
			resp.Uncertainties = append(resp.Uncertainties, "credits: "+source+", reservation stays bound")
		} else {
			reported := *cu.Amount
			usage.Credits.Amount = money.FormatCredits(reported)
			settle.ReportedNanoCredits = &reported
			settle.CreditsSource = cu.Source
			if reported > boundCredits {
				settle.Overrun = true
				resp.Uncertainties = append(resp.Uncertainties, "reported credits exceeded the reserved bound")
				s.blockRoute(prov.Name(), route.Model, "reported credits exceeded reserved bound")
				if s.cfg.Logger != nil {
					s.cfg.Logger.Error("credit overrun", "provider", prov.Name(), "model", route.Model,
						"bound_credits_nano", boundCredits, "reported_credits_nano", reported)
				}
			}
		}
	}
	if credits == nil && result.Usage.CostNanoUSD == nil {
		resp.Uncertainties = append(resp.Uncertainties, "cost: unknown, reservation stays bound")
	}
	if result.Usage.CostNanoUSD != nil {
		reported := *result.Usage.CostNanoUSD
		usage.CostUSD = money.FormatUSD(reported)
		settle.ReportedNano = &reported
		if reported > bound {
			settle.Overrun = true
			resp.Uncertainties = append(resp.Uncertainties, "reported cost exceeded the reserved bound")
			s.blockRoute(prov.Name(), route.Model, "reported cost exceeded reserved bound")
			if s.cfg.Logger != nil {
				s.cfg.Logger.Error("cost overrun", "provider", prov.Name(), "model", route.Model,
					"bound_nano", bound, "reported_nano", reported)
			}
		}
	}
	state := ledger.StateHeld
	if usdOK && creditOK {
		state = ledger.StateBooked
	}
	resp.Usage = usage
	settle.State = state
	if code != "" {
		settle.ErrorCode, settle.ErrorScope = code, "result"
		if state == ledger.StateBooked {
			settle.RequestStatus = ledger.RequestFailed
		}
	}
	settle.Response = resp.JSON()
	// A settlement failure after dispatch leaves the attempt open in the
	// ledger: the answer stays complete, but the billing gap is named, so no
	// reader mistakes an unsettled attempt for a booked one.
	if serr := s.settle(outcome.AttemptPK, settle); serr != nil {
		resp.Uncertainties = append(resp.Uncertainties,
			"billing not settled: the attempt stays open in the ledger")
	}
	return s.logAndReturn(client, in, route, prov.Name(), resp, started, code)
}

// usageContractViolation checks the usage a provider reported after the
// dispatch. A negative count or amount is a contract violation, as is an output
// token count over the order limit or the route capability. Any violation
// enters the failure path so valid reported consumption is booked and the
// answer is never presented as complete. A missing output count is not a
// violation here; classifyResult keeps such an answer unconfirmed instead.
func usageContractViolation(caps provider.Capabilities, in policy.Input, result provider.Result) error {
	violation := &provider.Error{
		Code:             provider.CodeInvalidResponse,
		Scope:            "engine",
		Sent:             true,
		ResponseReceived: true,
		FinishReason:     result.FinishReason,
		Usage:            &result.Usage,
	}
	if field := result.Usage.NegativeTokenField(); field != "" {
		violation.Detail = "engine reported a negative " + field + " count"
		return violation
	}
	if result.Usage.CostNanoUSD != nil && *result.Usage.CostNanoUSD < 0 {
		violation.Detail = "engine reported a negative cost"
		return violation
	}
	if result.Usage.Credits != nil && result.Usage.Credits.Amount != nil &&
		*result.Usage.Credits.Amount < 0 {
		violation.Detail = "engine reported negative credits"
		return violation
	}
	if result.Usage.OutputTokens == nil {
		return nil
	}
	limit := in.MaxOutputTokens
	if caps.MaxOutputTokens > 0 && (limit <= 0 || caps.MaxOutputTokens < limit) {
		limit = caps.MaxOutputTokens
	}
	if limit > 0 && *result.Usage.OutputTokens > int64(limit) {
		violation.Detail = "engine reported more output tokens than the order or route limit allows"
		return violation
	}
	return nil
}

func classifyResult(resp *Response, finish map[string]provider.FinishSemantics, modelSwitched, outputUnverified bool) string {
	// Only a finish reason the route proves distinct may yield "complete". An
	// undeclared or ambiguous mapping keeps the answer as an unconfirmed draft.
	// The same holds when the endpoint answered with another allowed model than
	// the probed one: the route's finish semantics were confirmed for the
	// requested model only, so the switching answer's completion state is not
	// proven and the answer stays a draft.
	semantics := provider.Capabilities{FinishReasons: finish}.ReasonSemantics
	var code, detail string
	switch {
	case resp.FinishReason == "length":
		resp.ResultStatus, code, detail = "truncated", CodeOutputTruncated, "output limit reached"
	case resp.FinishReason != "stop":
		resp.ResultStatus, code, detail = "unconfirmed", CodeOutputUnconfirmed, "provider did not confirm a complete answer"
	case semantics(resp.FinishReason) != provider.FinishDistinct || modelSwitched:
		if strings.TrimSpace(resp.Result) == "" {
			// An empty answer on an ambiguous route is indistinguishable from
			// budget exhaustion and is treated as truncated.
			resp.ResultStatus, code, detail = "truncated", CodeOutputTruncated,
				"empty answer on a route that reports completion ambiguously"
		} else {
			resp.Draft = resp.Result
			resp.ResultStatus, code, detail = "unconfirmed", CodeOutputUnconfirmed,
				"provider reported stop on a route where completion is not confirmed"
			if modelSwitched {
				resp.Uncertainties = append(resp.Uncertainties,
					`finish_reason "stop" came from another model than requested; the completion state is not confirmed for this order`)
			} else {
				resp.Uncertainties = append(resp.Uncertainties,
					`finish_reason "stop" is not confirmed on this route; the answer is only a draft`)
			}
		}
	case strings.TrimSpace(resp.Result) == "":
		resp.ResultStatus, code, detail = "invalid", CodeOutputInvalid, "answer is empty"
	case resp.Format == provider.FormatJSON && !json.Valid([]byte(resp.Result)):
		resp.ResultStatus, code, detail = "invalid", CodeOutputInvalid, "answer is not valid JSON"
	case outputUnverified:
		// Without a reported output token count the answer length cannot be
		// checked against the order limit. The text is kept only as a draft:
		// the answer never counts as complete.
		resp.Draft = resp.Result
		resp.ResultStatus, code, detail = "unconfirmed", CodeOutputUnconfirmed,
			"output length was not confirmed by a reported token count"
		resp.Uncertainties = append(resp.Uncertainties,
			"output tokens were not reported; the answer length could not be verified against the order limit")
	default:
		resp.ResultStatus = "complete"
		return ""
	}
	resp.Status = "error"
	resp.Result = ""
	resp.Error = &ErrorOut{Code: code, Scope: "result", Detail: detail}
	return code
}

// routePermissionViolation re-checks the cloud boundary against the provider
// that was actually selected, immediately before anything is reserved or sent.
func routePermissionViolation(in policy.Input, prov provider.Provider) *policy.Violation {
	if !prov.Cloud() {
		return nil
	}
	if !in.CloudAllowed {
		return &policy.Violation{Code: policy.CodeCloud, Field: "cloud_allowed", Detail: "cloud processing not approved"}
	}
	if !in.DataClassExplicit {
		return &policy.Violation{Code: policy.CodeDataClass, Field: "data_class", Detail: "explicit data_class required for cloud processing"}
	}
	if in.DataClass != policy.DataSynthetic && in.DataClass != policy.DataApproved {
		return &policy.Violation{Code: policy.CodeDataClass, Field: "data_class", Detail: "class not permitted"}
	}
	return nil
}

// selectProvider resolves the route of one order. Without a selector the
// single configured provider serves every profile that names it, which is the
// v0.0.5 behaviour.
func (s *Service) selectProvider(ctx context.Context, in policy.Input,
	profile policy.Profile, rt *Runtime) (provider.Provider, provider.RouteInfo, error) {
	if rt.Selector != nil {
		return rt.Selector.SelectOrder(ctx, in)
	}
	if profile.Provider != rt.Provider.Name() {
		return nil, provider.RouteInfo{}, errors.New("execute: profile names another provider")
	}
	return rt.Provider, provider.RouteInfo{Route: profile.Name, Model: profile.Model}, nil
}

// rejectEvent returns the rejection response and, when no attempt was made,
// records the refusal in the ledger event table. Refusals after an attempt
// are already visible as attempts and are not recorded again.
func (s *Service) rejectEvent(client, requestID, code, field, detail string, attempts int) Response {
	resp := reject(requestID, code, field, detail, attempts)
	if attempts == 0 {
		s.recordRejection(client, requestID, code, field, detail)
	}
	return resp
}

// recordRejection persists one refused order. A failed event write never
// changes the response of the order.
func (s *Service) recordRejection(client, requestID, code, field, detail string) {
	doc, err := json.Marshal(map[string]string{"field": field, "detail": detail})
	if err != nil {
		doc = []byte("{}")
	}
	ctx, cancel := s.settleCtx()
	defer cancel()
	err = s.cfg.Ledger.RecordEvent(ctx, ledger.EventInput{
		Kind: ledger.EventRejected, Client: client, Action: code, Target: requestID,
		Detail: string(doc), Timestamp: s.cfg.Now(),
	})
	if err != nil && s.cfg.Logger != nil {
		s.cfg.Logger.Warn("rejection event failed", "code", code, "error", err)
	}
}

// recordDuplicate persists one replay that was served from the ledger.
func (s *Service) recordDuplicate(client, requestID string) {
	ctx, cancel := s.settleCtx()
	defer cancel()
	err := s.cfg.Ledger.RecordEvent(ctx, ledger.EventInput{
		Kind: ledger.EventDuplicate, Client: client, Action: "replay", Target: requestID,
		Detail: "{}", Timestamp: s.cfg.Now(),
	})
	if err != nil && s.cfg.Logger != nil {
		s.cfg.Logger.Warn("duplicate event failed", "error", err)
	}
}

// reportedCredits returns the credits that a failed call still reported.
func reportedCredits(perr *provider.Error) *provider.CreditUsage {
	if perr == nil || perr.Usage == nil || perr.Usage.Credits == nil {
		return nil
	}
	if perr.Usage.Credits.Amount == nil {
		return nil
	}
	return perr.Usage.Credits
}

// perrReasoning returns the reasoning tokens that a failed call reported.
func perrReasoning(perr *provider.Error) *int64 {
	if perr == nil || perr.Usage == nil {
		return nil
	}
	return perr.Usage.ReasoningTokens
}

// perrFinishReason returns the finish reason that a failed call received.
func perrFinishReason(perr *provider.Error) string {
	if perr == nil {
		return ""
	}
	return perr.FinishReason
}

// sanitizeProviderError copies a provider failure with a sanitized usage, so
// invalid negative reports are dropped before settlement and before the answer
// is rendered. The original error stays untouched for the provider layer.
func sanitizeProviderError(perr *provider.Error) *provider.Error {
	if perr == nil || perr.Usage == nil {
		return perr
	}
	clean := *perr
	usage := sanitizeUsage(perr.Usage)
	clean.Usage = &usage
	return &clean
}

// sanitizeUsage drops negative counts and amounts: they are not consumption
// values and must never reduce a ledger sum. A dropped value stays unknown.
func sanitizeUsage(u *provider.Usage) provider.Usage {
	out := *u
	if out.InputTokens != nil && *out.InputTokens < 0 {
		out.InputTokens = nil
	}
	if out.OutputTokens != nil && *out.OutputTokens < 0 {
		out.OutputTokens = nil
	}
	if out.ReasoningTokens != nil && *out.ReasoningTokens < 0 {
		out.ReasoningTokens = nil
	}
	if out.CostNanoUSD != nil && *out.CostNanoUSD < 0 {
		out.CostNanoUSD = nil
		out.CostSource = "unknown"
	}
	if out.Credits != nil {
		credits := *out.Credits
		if credits.Amount != nil && *credits.Amount < 0 {
			credits.Amount = nil
			credits.Source = "unknown"
		}
		out.Credits = &credits
	}
	return out
}

// reportedUSD returns the USD amount that a failed call still reported, or nil
// when the consumption stayed unknown.
func reportedUSD(perr *provider.Error) (*int64, string) {
	if perr == nil || perr.Usage == nil || perr.Usage.CostNanoUSD == nil {
		return nil, ""
	}
	source := perr.Usage.CostSource
	if source == "" {
		source = "unknown"
	}
	return perr.Usage.CostNanoUSD, source
}

func (s *Service) blockRoute(providerName, model, reason string) {
	ctx, cancel := s.settleCtx()
	defer cancel()
	if err := s.cfg.Ledger.Block(ctx, providerName, model, reason, s.cfg.Now()); err != nil && s.cfg.Logger != nil {
		s.cfg.Logger.Error("route block failed", "provider", providerName, "model", model, "error", err)
	}
}

func (s *Service) replay(requestID string, stored *ledger.Stored) Response {
	if stored == nil {
		return reject(requestID, CodeInternal, "", "missing stored outcome", 0)
	}
	if stored.Response == "" {
		status := CodeInProgress
		detail := "order still in flight"
		if stored.State == ledger.StateHeld {
			status = CodeUnresolved
			detail = "billing unresolved, no automatic resend"
		}
		resp := reject(requestID, status, "request_id", detail, 0)
		resp.Duplicate = true
		resp.ProviderDispatch = "unknown"
		return resp
	}
	var resp Response
	if err := json.Unmarshal([]byte(stored.Response), &resp); err != nil {
		return reject(requestID, CodeInternal, "", "stored outcome unreadable", 0)
	}
	resp.Duplicate = true
	if resp.ProviderDispatch == "" {
		resp.ProviderDispatch = "unknown"
	}
	if resp.Status == "ok" && resp.ResultStatus == "" {
		// v0.0.4 did not store the finish reason. Its explicit length warning
		// is evidence of truncation; other legacy successes remain unconfirmed.
		// The stored response was classified at settle time; this second pass
		// only upgrades legacy v0.0.4 responses without a result status, whose
		// route semantics are unknown.
		if slices.Contains(resp.Uncertainties, "output truncated at max_output_tokens") {
			resp.FinishReason = "length"
		}
		classifyResult(&resp, nil, false, resp.Usage == nil || resp.Usage.OutputTokens == nil)
	}
	return resp
}

// settleCtx returns a context that is independent of the client request, so a
// cancelled or timed out order still closes its attempt in the ledger.
func (s *Service) settleCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), s.cfg.SettleTimeout)
}

// releaseUnsent closes a reserved attempt when the order context ended before
// anything was transmitted. The attempt is provably unbilled and stays retryable.
func (s *Service) releaseUnsent(ctx context.Context, in policy.Input, attemptPK int64,
	started time.Time) (Response, bool) {
	err := ctx.Err()
	if err == nil {
		return Response{}, false
	}
	code := provider.CodeCancelled
	if errors.Is(err, context.DeadlineExceeded) {
		code = provider.CodeTimeout
	}
	resp := reject(in.RequestID, code, "request", "not started", 1)
	s.settle(attemptPK, ledger.SettleInput{
		State: ledger.StateReleased, ErrorCode: code, ErrorScope: "request",
		DurationMS: s.elapsed(started), Now: s.cfg.Now(), Response: resp.JSON(),
	})
	return resp, true
}

func (s *Service) settle(attemptPK int64, in ledger.SettleInput) error {
	in.AttemptPK = attemptPK
	ctx, cancel := s.settleCtx()
	defer cancel()
	err := s.cfg.Ledger.Settle(ctx, in)
	if err != nil && s.cfg.Logger != nil {
		s.cfg.Logger.Error("settlement failed", "attempt", attemptPK, "state", in.State, "error", err)
	}
	return err
}

func (s *Service) elapsed(start time.Time) int64 {
	return s.cfg.Now().Sub(start).Milliseconds()
}

func (s *Service) logAndReturn(client string, in policy.Input, route provider.RouteInfo,
	providerName string, resp Response, started time.Time, code string) Response {
	if s.cfg.Logger != nil {
		attrs := []any{
			"order", newOrderID(),
			"client", client,
			"profile", in.Profile,
			"route", route.Route,
			"provider", providerName,
			"model", route.Model,
			"attempts", resp.Attempts,
			"duration_ms", s.elapsed(started),
			"status", resp.Status,
		}
		if code != "" {
			attrs = append(attrs, "error_code", code)
		}
		s.cfg.Logger.Info("order finished", attrs...)
	}
	return resp
}

func reject(requestID, code, scope, detail string, attempts int) Response {
	return Response{
		RequestID:        requestID,
		Status:           "error",
		ProviderDispatch: "not_sent",
		Attempts:         attempts,
		Error:            &ErrorOut{Code: code, Scope: scope, Detail: detail},
	}
}

func newOrderID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
