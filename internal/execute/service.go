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
)

// defaultSettleTimeout bounds every ledger write that closes an order.
const defaultSettleTimeout = 5 * time.Second

// Usage is the compact consumption report. Absent fields are unknown, never zero.
type Usage struct {
	InputTokens  *int64 `json:"input_tokens,omitempty"`
	OutputTokens *int64 `json:"output_tokens,omitempty"`
	CostUSD      string `json:"cost_usd,omitempty"`
	CostSource   string `json:"cost_source,omitempty"`
	ReservedUSD  string `json:"reserved_usd,omitempty"`
}

// ErrorOut is a normalized failure without provider raw text.
type ErrorOut struct {
	Code   string `json:"code"`
	Scope  string `json:"scope,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Response is the compact tool answer.
type Response struct {
	RequestID     string    `json:"request_id,omitempty"`
	Status        string    `json:"status"`
	Result        string    `json:"result,omitempty"`
	Format        string    `json:"format,omitempty"`
	Provider      string    `json:"provider,omitempty"`
	Model         string    `json:"model,omitempty"`
	Subprovider   string    `json:"subprovider,omitempty"`
	DurationMS    int64     `json:"duration_ms,omitempty"`
	Usage         *Usage    `json:"usage,omitempty"`
	Attempts      int       `json:"attempts"`
	Reason        string    `json:"reason,omitempty"`
	Duplicate     bool      `json:"duplicate,omitempty"`
	RetryAfterMS  int64     `json:"retry_after_ms,omitempty"`
	Error         *ErrorOut `json:"error,omitempty"`
	Uncertainties []string  `json:"uncertainties,omitempty"`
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

// Config wires the service.
type Config struct {
	Ledger         *ledger.Ledger
	Provider       provider.Provider
	Profiles       map[string]policy.Profile
	DefaultProfile string
	Limits         policy.Limits
	MonthLimitNano int64
	SettleTimeout  time.Duration
	Logger         *slog.Logger
	Now            func() time.Time
}

// Service executes orders serially.
type Service struct {
	cfg       Config
	slot      chan struct{}
	accepting atomic.Bool
}

// New builds the service.
func New(cfg Config) (*Service, error) {
	if cfg.Ledger == nil || cfg.Provider == nil {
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
	return s, nil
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
	in, violation := policy.Parse(raw, s.cfg.Limits, s.cfg.Profiles, s.cfg.DefaultProfile)
	if violation != nil {
		return reject(in.RequestID, violation.Code, violation.Field, violation.Detail, 0)
	}
	profile := s.cfg.Profiles[in.Profile]
	prov := s.cfg.Provider
	if profile.Provider != prov.Name() {
		return reject(in.RequestID, policy.CodeNoModel, "profile", "no eligible route", 0)
	}

	req := provider.Request{
		Task:            in.Task,
		Context:         in.Context,
		ModelID:         profile.Model,
		MaxOutputTokens: in.MaxOutputTokens,
		Format:          in.Format,
	}
	estimate, err := prov.Estimate(req)
	if err != nil || !estimate.Verified {
		return reject(in.RequestID, CodeBudgetUnverified, "budget", "no enforceable cost bound", 0)
	}
	bound := estimate.BoundNanoUSD

	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return reject(in.RequestID, provider.CodeCancelled, "request", "not started", 0)
	}

	orderCtx, cancel := context.WithTimeout(ctx, time.Duration(in.TimeoutMS)*time.Millisecond)
	defer cancel()

	reserveCtx, cancelReserve := s.settleCtx()
	outcome, err := s.cfg.Ledger.Reserve(reserveCtx, ledger.ReserveInput{
		Client:           client,
		RequestID:        in.RequestID,
		Fingerprint:      in.Fingerprint,
		Profile:          in.Profile,
		DataClass:        in.DataClass,
		CloudAllowed:     in.CloudAllowed,
		Provider:         prov.Name(),
		RequestedModel:   profile.Model,
		BoundNano:        bound,
		RequestLimitNano: in.BudgetNano,
		MonthWindow:      started.UTC().Format("2006-01"),
		MonthLimitNano:   s.cfg.MonthLimitNano,
		Now:              started,
	})
	cancelReserve()
	if err != nil {
		return reject(in.RequestID, CodeInternal, "", "reservation failed", 0)
	}
	if outcome.Mismatch {
		return reject(in.RequestID, CodeDuplicateMismatch, "request_id", "reused with other input", 0)
	}
	if outcome.Duplicate {
		return s.replay(in.RequestID, outcome.Stored)
	}
	if outcome.BlockedReason != "" {
		return reject(in.RequestID, CodeRouteBlocked, "provider", outcome.BlockedReason, 0)
	}
	if outcome.RequestLimit {
		return reject(in.RequestID, CodeBudgetExceeded, "request", "bound exceeds order budget", 0)
	}
	if outcome.MonthExceeded {
		return reject(in.RequestID, CodeBudgetExceeded, "month", "monthly limit reached", 0)
	}

	if resp, aborted := s.releaseUnsent(orderCtx, in, outcome.AttemptPK, started); aborted {
		return s.logAndReturn(client, in, profile, resp, started, resp.Error.Code)
	}

	quota, qerr := prov.Quota(orderCtx)
	if qerr != nil {
		code, scope := CodeBudgetUnverified, "key"
		var perr *provider.Error
		if errors.As(qerr, &perr) {
			code, scope = perr.Code, perr.Scope
		}
		s.settle(outcome.AttemptPK, ledger.SettleInput{
			State: ledger.StateReleased, ErrorCode: code, ErrorScope: scope,
			DurationMS: s.elapsed(started), Now: s.cfg.Now(),
			Response: reject(in.RequestID, code, scope, "key check failed", 1).JSON(),
		})
		return s.logAndReturn(client, in, profile, reject(in.RequestID, code, scope, "key check failed", 1), started, code)
	}
	if !quota.Verified || quota.RemainingNano == nil {
		s.settle(outcome.AttemptPK, ledger.SettleInput{
			State: ledger.StateReleased, ErrorCode: CodeBudgetUnverified, ErrorScope: "key",
			DurationMS: s.elapsed(started), Now: s.cfg.Now(),
			Response: reject(in.RequestID, CodeBudgetUnverified, "key", "no verified key limit", 1).JSON(),
		})
		return s.logAndReturn(client, in, profile,
			reject(in.RequestID, CodeBudgetUnverified, "key", "no verified key limit", 1), started, CodeBudgetUnverified)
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
		return s.logAndReturn(client, in, profile,
			reject(in.RequestID, CodeBudgetExceeded, "key", "key budget below bound", 1), started, CodeBudgetExceeded)
	}

	if resp, aborted := s.releaseUnsent(orderCtx, in, outcome.AttemptPK, started); aborted {
		return s.logAndReturn(client, in, profile, resp, started, resp.Error.Code)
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
		return s.logAndReturn(client, in, profile,
			reject(in.RequestID, CodeInternal, "", "send marker failed", 0), started, CodeInternal)
	}

	result, inferErr := prov.Infer(orderCtx, req)
	duration := s.elapsed(started)
	if inferErr != nil {
		var perr *provider.Error
		code, scope, sent := provider.CodeInternal, "provider", true
		if errors.As(inferErr, &perr) {
			code, scope, sent = perr.Code, perr.Scope, perr.Sent
		}
		state := ledger.StateHeld
		if !sent {
			state = ledger.StateReleased
		}
		resp := reject(in.RequestID, code, scope, "provider call failed", 1)
		resp.Provider = prov.Name()
		resp.Model = profile.Model
		if sent {
			resp.Uncertainties = append(resp.Uncertainties, "cost: unknown, reservation stays bound")
		}
		// An unresolved attempt keeps no stored answer, so that a replay reports
		// UNRESOLVED_BILLING instead of repeating a transient provider error.
		stored := ""
		if state == ledger.StateReleased {
			stored = resp.JSON()
		}
		s.settle(outcome.AttemptPK, ledger.SettleInput{
			State: state, ErrorCode: code, ErrorScope: scope, DurationMS: duration,
			Now: s.cfg.Now(), Response: stored,
		})
		return s.logAndReturn(client, in, profile, resp, started, code)
	}

	resp := Response{
		RequestID:   in.RequestID,
		Status:      "ok",
		Result:      result.Content,
		Format:      in.Format,
		Provider:    prov.Name(),
		Model:       result.ActualModel,
		Subprovider: result.Subprovider,
		DurationMS:  duration,
		Attempts:    1,
		Reason:      "profile " + in.Profile,
	}
	usage := &Usage{
		InputTokens:  result.Usage.InputTokens,
		OutputTokens: result.Usage.OutputTokens,
		CostSource:   result.Usage.CostSource,
		ReservedUSD:  money.FormatUSD(bound),
	}
	if result.Usage.InputTokens == nil {
		resp.Uncertainties = append(resp.Uncertainties, "input_tokens: unknown")
	}
	if result.Usage.OutputTokens == nil {
		resp.Uncertainties = append(resp.Uncertainties, "output_tokens: unknown")
	}
	if result.FinishReason == "length" {
		resp.Uncertainties = append(resp.Uncertainties, "output truncated at max_output_tokens")
	}
	if in.Format == provider.FormatJSON && !json.Valid([]byte(result.Content)) {
		resp.Uncertainties = append(resp.Uncertainties, "format: requested json, result is not valid JSON")
	}

	state := ledger.StateHeld
	settle := ledger.SettleInput{
		AttemptPK:    outcome.AttemptPK,
		InputTokens:  result.Usage.InputTokens,
		OutputTokens: result.Usage.OutputTokens,
		CostSource:   result.Usage.CostSource,
		ActualModel:  result.ActualModel,
		Subprovider:  result.Subprovider,
		DurationMS:   duration,
		Now:          s.cfg.Now(),
	}
	if result.Usage.CostNanoUSD == nil {
		resp.Uncertainties = append(resp.Uncertainties, "cost: unknown, reservation stays bound")
	} else {
		reported := *result.Usage.CostNanoUSD
		usage.CostUSD = money.FormatUSD(reported)
		settle.ReportedNano = &reported
		state = ledger.StateBooked
		if reported > bound {
			settle.Overrun = true
			resp.Uncertainties = append(resp.Uncertainties, "reported cost exceeded the reserved bound")
			blockCtx, cancelBlock := s.settleCtx()
			blockErr := s.cfg.Ledger.Block(blockCtx, prov.Name(), profile.Model,
				"reported cost exceeded reserved bound", s.cfg.Now())
			cancelBlock()
			if blockErr != nil && s.cfg.Logger != nil {
				s.cfg.Logger.Error("route block failed", "provider", prov.Name(), "model", profile.Model,
					"error", blockErr)
			}
			if s.cfg.Logger != nil {
				s.cfg.Logger.Error("cost overrun", "provider", prov.Name(), "model", profile.Model,
					"bound_nano", bound, "reported_nano", reported)
			}
		}
	}
	resp.Usage = usage
	settle.State = state
	settle.Response = resp.JSON()
	s.settle(outcome.AttemptPK, settle)
	return s.logAndReturn(client, in, profile, resp, started, "")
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
		return resp
	}
	var resp Response
	if err := json.Unmarshal([]byte(stored.Response), &resp); err != nil {
		return reject(requestID, CodeInternal, "", "stored outcome unreadable", 0)
	}
	resp.Duplicate = true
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

func (s *Service) settle(attemptPK int64, in ledger.SettleInput) {
	in.AttemptPK = attemptPK
	ctx, cancel := s.settleCtx()
	defer cancel()
	if err := s.cfg.Ledger.Settle(ctx, in); err != nil && s.cfg.Logger != nil {
		s.cfg.Logger.Error("settlement failed", "attempt", attemptPK, "state", in.State, "error", err)
	}
}

func (s *Service) elapsed(start time.Time) int64 {
	return s.cfg.Now().Sub(start).Milliseconds()
}

func (s *Service) logAndReturn(client string, in policy.Input, profile policy.Profile, resp Response,
	started time.Time, code string) Response {
	if s.cfg.Logger != nil {
		attrs := []any{
			"order", newOrderID(),
			"client", client,
			"profile", in.Profile,
			"provider", profile.Provider,
			"model", profile.Model,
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
		RequestID: requestID,
		Status:    "error",
		Attempts:  attempts,
		Error:     &ErrorOut{Code: code, Scope: scope, Detail: detail},
	}
}

func newOrderID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
