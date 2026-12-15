// Package qoderclient talks to the isolated Qoder adapter over a Unix domain
// socket.
//
// The client verifies the adapter identity before every order, never retries a
// request and treats everything that was written to the socket as possibly
// transmitted, so a connection drop cannot lead to a second attempt.
package qoderclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

// Name is the provider name used in profiles and in the ledger.
const Name = "qoder"

const (
	defaultDialTimeout    = 2 * time.Second
	defaultRequestTimeout = 180 * time.Second
	minSecretBytes        = 16
)

// Expect is the identity the core requires from the adapter. Any difference
// disables the route before an order is transmitted.
type Expect struct {
	Model           string
	ModelID         string
	Effort          string
	MaxOutputTokens int
	CreditBoundNano int64
	CLISHA256       string
	SettingsSHA256  string
}

// Config configures the control channel client.
type Config struct {
	SocketPath     string
	SecretFile     string
	DialTimeout    time.Duration
	RequestTimeout time.Duration
	Expect         Expect
}

// Client is the core side of the control channel.
type Client struct {
	cfg    atomic.Pointer[Config]
	secret []byte
	hello  qoderapi.Hello
	mu     sync.Mutex
	closed bool
}

// New verifies the configuration, reads the shared secret and performs the
// handshake once, so that a mismatching adapter is refused at startup.
func New(cfg Config) (*Client, error) {
	if cfg.SocketPath == "" {
		return nil, errors.New("qoderclient: socket path is required")
	}
	if cfg.SecretFile == "" {
		return nil, errors.New("qoderclient: secret file is required")
	}
	raw, err := os.ReadFile(cfg.SecretFile)
	if err != nil {
		return nil, errors.New("qoderclient: secret file is not readable")
	}
	secret := bytes.TrimSpace(raw)
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("qoderclient: secret must be at least %d bytes", minSecretBytes)
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = defaultDialTimeout
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultRequestTimeout
	}
	if err := validateExpect(cfg.Expect); err != nil {
		return nil, err
	}
	c := &Client{secret: secret}
	c.cfg.Store(&cfg)
	ctx, cancel := context.WithTimeout(context.Background(), cfg.RequestTimeout)
	defer cancel()
	hello, err := c.handshake(ctx)
	if err != nil {
		return nil, err
	}
	c.hello = hello
	return c, nil
}

// snapshot returns the current configuration.
func (c *Client) snapshot() Config { return *c.cfg.Load() }

// Snapshot returns the current configuration for identity comparisons.
func (c *Client) Snapshot() Config { return c.snapshot() }

// Retune swaps the dynamic fields of the configuration without a new
// handshake. Every field the adapter handshake verifies is identity: the
// whole Expect block must be unchanged, so only the timeouts may move. A
// changed identity needs a full reconnect, which the management API refuses
// instead. The swap is atomic for orders that read the configuration
// afterwards.
func (c *Client) Retune(cfg Config) error {
	old := c.snapshot()
	same := old.SocketPath == cfg.SocketPath && old.SecretFile == cfg.SecretFile &&
		old.Expect == cfg.Expect
	if !same {
		return errors.New("qoderclient: retune may only change timeouts, not the verified adapter identity")
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = old.DialTimeout
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = old.RequestTimeout
	}
	c.cfg.Store(&cfg)
	return nil
}

func validateExpect(e Expect) error {
	switch {
	case e.Model == "" || e.ModelID == "":
		return errors.New("qoderclient: expected model and model id are required")
	case e.Effort == "":
		return errors.New("qoderclient: expected effort is required")
	case e.MaxOutputTokens < 1:
		return errors.New("qoderclient: expected output limit must be positive")
	case e.CreditBoundNano < 1:
		return errors.New("qoderclient: expected credit bound must be positive")
	case len(e.CLISHA256) != 64 || len(e.SettingsSHA256) != 64:
		return errors.New("qoderclient: expected digests must be 64 hex characters")
	}
	return nil
}

func (c *Client) Name() string { return Name }
func (c *Client) Cloud() bool  { return true }

// Close stops the client. It never sends anything to the adapter.
func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}

func (c *Client) checkOpen() *provider.Error {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return &provider.Error{Code: provider.CodeUnavailable, Scope: "adapter", Detail: "client closed"}
	}
	return nil
}

// Estimate reserves the credit bound that the adapter reported in its
// handshake. The runtime enforces no cost cap, so the bound is a local stop.
func (c *Client) Estimate(provider.Request) (provider.Estimate, error) {
	if err := c.checkOpen(); err != nil {
		return provider.Estimate{}, err
	}
	return provider.Estimate{
		Basis: "credit reservation; the runtime enforces no cost cap",
		Credits: &provider.CreditEstimate{
			Bound:    c.hello.CreditBoundNano,
			Enforced: false,
			Basis:    "operator-configured reservation per order, not a provider guarantee",
		},
	}, nil
}

// Quota reports that no headless quota interface exists. The missing
// information is never treated as an unlimited quota.
func (c *Client) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, &provider.Error{
		Code:   provider.CodeQuotaUnverified,
		Scope:  "credits",
		Detail: "no headless quota interface",
	}
}

// Infer transmits one order and waits for the normalized answer. It never
// repeats a request, and it treats a connection that was written to as a
// possibly transmitted order.
func (c *Client) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	if err := c.checkOpen(); err != nil {
		return provider.Result{}, err
	}
	if req.ReasoningEffort != "" && !slices.Contains(c.hello.Efforts, req.ReasoningEffort) {
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidRequest, Scope: "reasoning_effort",
			Detail: "effort is not reported by the adapter"}
	}
	// The identity is verified again before every order, so an adapter restart
	// with a different runtime or model cannot receive an order.
	if _, err := c.handshake(ctx); err != nil {
		return provider.Result{}, err
	}
	cfg := c.snapshot()
	order := qoderapi.Order{
		ProtocolVersion: qoderapi.ProtocolVersion,
		RequestID:       req.RequestID,
		Task:            req.Task,
		Context:         req.Context,
		Model:           cfg.Expect.Model,
		ModelID:         cfg.Expect.ModelID,
		ReasoningEffort: req.ReasoningEffort,
		MaxOutputTokens: req.MaxOutputTokens,
		Format:          req.Format,
		TimeoutMS:       c.timeoutMS(ctx),
	}
	body, err := json.Marshal(order)
	if err != nil {
		return provider.Result{}, &provider.Error{Code: provider.CodeInternal, Scope: "order",
			Detail: "order not encodable"}
	}
	status, raw, st, err := c.do(ctx, http.MethodPost, qoderapi.InferPath, body)
	if err != nil {
		return provider.Result{}, classify(st, err, "order")
	}
	answer, derr := qoderapi.DecodeAnswer(bytes.NewReader(raw), qoderapi.MaxResponseBytes)
	if derr != nil {
		if status != http.StatusOK {
			// The adapter answers every processed order with the contract. A body
			// that is no answer is classified by its status, so that a refusal
			// before the order was processed is never reported as sent.
			return provider.Result{}, statusError(status, st.written.Load() > 0)
		}
		return provider.Result{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "answer",
			Sent: st.written.Load() > 0, Detail: "adapter answer not readable"}
	}
	if answer.ProtocolVersion != qoderapi.ProtocolVersion {
		return provider.Result{}, &provider.Error{Code: provider.CodeProtocolMismatch, Scope: "protocol",
			Sent: st.written.Load() > 0, Detail: "answer version differs"}
	}
	if answer.Error != nil || answer.Status == qoderapi.StatusError {
		perr := qoderapi.FailureTo(answer.Error)
		if perr == nil {
			perr = &provider.Error{Code: provider.CodeInternal, Scope: "answer", Sent: true,
				Detail: "failure without detail"}
		}
		perr.FinishReason = answer.FinishReason
		return provider.Result{}, perr
	}
	if status != http.StatusOK {
		return provider.Result{}, statusError(status, st.written.Load() > 0)
	}
	res := provider.Result{
		Content:       answer.Content,
		ActualModel:   answer.ActualModel,
		Subprovider:   answer.Subprovider,
		FinishReason:  answer.FinishReason,
		Uncertainties: answer.Uncertainties,
	}
	if usage := qoderapi.UsageTo(answer.Usage); usage != nil {
		res.Usage = *usage
	}
	return res, nil
}

func (c *Client) timeoutMS(ctx context.Context) int {
	limit := c.snapshot().RequestTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < limit {
			limit = remaining
		}
	}
	ms := limit.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	return int(ms)
}

func (c *Client) handshake(ctx context.Context) (qoderapi.Hello, error) {
	status, raw, _, err := c.do(ctx, http.MethodGet, qoderapi.HelloPath, nil)
	if err != nil {
		// A handshake can never bill, so it is never reported as sent.
		perr := classify(nil, err, "handshake")
		perr.Sent = false
		return qoderapi.Hello{}, perr
	}
	if status != http.StatusOK {
		return qoderapi.Hello{}, statusError(status, false)
	}
	var hello qoderapi.Hello
	if err := json.Unmarshal(raw, &hello); err != nil {
		return qoderapi.Hello{}, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "handshake",
			Detail: "handshake not readable"}
	}
	if perr := c.verify(hello); perr != nil {
		return qoderapi.Hello{}, perr
	}
	return hello, nil
}

func (c *Client) verify(hello qoderapi.Hello) *provider.Error {
	mismatch := func(field string) *provider.Error {
		return &provider.Error{Code: provider.CodeProtocolMismatch, Scope: field,
			Detail: "adapter identity differs from the configured route"}
	}
	switch {
	case hello.ProtocolVersion != qoderapi.ProtocolVersion:
		return mismatch("protocol_version")
	case hello.Provider != Name:
		return mismatch("provider")
	}
	cfg := c.snapshot()
	switch {
	case hello.Model != cfg.Expect.Model:
		return mismatch("model")
	case hello.ModelID != cfg.Expect.ModelID:
		return mismatch("model_id")
	case hello.Effort != cfg.Expect.Effort:
		return mismatch("effort")
	case !slices.Contains(hello.Efforts, hello.Effort):
		// The pinned default effort must be among the levels the adapter
		// reports, otherwise per-order efforts are untrustworthy.
		return mismatch("efforts")
	case hello.MaxOutputTokens != cfg.Expect.MaxOutputTokens:
		return mismatch("max_output_tokens")
	case hello.CreditBoundNano != cfg.Expect.CreditBoundNano:
		return mismatch("credit_bound_nano")
	case hello.CLISHA256 != cfg.Expect.CLISHA256:
		return mismatch("cli_sha256")
	case hello.SettingsSHA256 != cfg.Expect.SettingsSHA256:
		return mismatch("settings_sha256")
	}
	return nil
}

// Capabilities is the capability contract derived from the verified handshake.
// The output limit and the effort levels are identity-confirmed fields of the
// adapter. The runtime reports no context window in tokens and no usable token
// usage, so these capabilities stay unclaimed and are named in Unknown. The
// runtime reports "max_tokens" only when the output limit was reached, so that
// reason is distinct; whether "stop" always proves a complete answer is part
// of the open live qualification and stays ambiguous here.
func (c *Client) Capabilities() provider.Capabilities {
	c.mu.Lock()
	hello := c.hello
	c.mu.Unlock()
	caps := provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{
			"length": provider.FinishDistinct,
		},
		MaxOutputTokens:  hello.MaxOutputTokens,
		ReasoningEfforts: slices.Clone(hello.Efforts),
	}
	caps.Unknown = provider.UnknownList(caps)
	return caps
}

// Efforts returns the effort levels the adapter reported in its handshake.
func (c *Client) Efforts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.hello.Efforts)
}

// wireState records what reached the socket, so that a transport failure can be
// classified without guessing.
type wireState struct {
	dialed  atomic.Bool
	written atomic.Int64
}

type countedConn struct {
	net.Conn
	st *wireState
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.st.written.Add(int64(n))
	return n, err
}

// do performs exactly one request on exactly one fresh connection.
func (c *Client) do(ctx context.Context, method, path string, body []byte) (int, []byte, *wireState, error) {
	st := &wireState{}
	dialer := &net.Dialer{Timeout: c.snapshot().DialTimeout}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, "unix", c.snapshot().SocketPath)
			if err != nil {
				return nil, err
			}
			st.dialed.Store(true)
			return &countedConn{Conn: conn, st: st}, nil
		},
	}
	defer transport.CloseIdleConnections()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://adapter"+path, reader)
	if err != nil {
		return 0, nil, st, err
	}
	// The request must never be replayed by the transport.
	req.GetBody = nil
	req.Close = true
	req.Header.Set("Authorization", "Bearer "+string(c.secret))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return 0, nil, st, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(qoderapi.MaxResponseBytes)+1))
	if err != nil {
		return resp.StatusCode, nil, st, err
	}
	if len(raw) > qoderapi.MaxResponseBytes {
		return resp.StatusCode, nil, st, qoderapi.ErrTooLarge
	}
	return resp.StatusCode, raw, st, nil
}

// classify turns a transport failure into a provider error. Everything that was
// written to the socket may have reached the adapter, so the order counts as
// sent and is never repeated.
func classify(st *wireState, err error, scope string) *provider.Error {
	sent := st != nil && st.written.Load() > 0
	code := provider.CodeUnavailable
	detail := "adapter not reachable"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code, detail = provider.CodeTimeout, "adapter did not answer in time"
	case errors.Is(err, context.Canceled):
		code, detail = provider.CodeCancelled, "order cancelled"
	case errors.Is(err, qoderapi.ErrTooLarge):
		code, detail = provider.CodeInvalidResponse, "adapter answer exceeds the contract"
	}
	return &provider.Error{Code: code, Scope: scope, Sent: sent, Detail: detail}
}

// statusError classifies an answer that carries no structured failure. A
// refusal before any order was processed is never reported as sent.
func statusError(status int, written bool) *provider.Error {
	code := provider.CodeInvalidResponse
	scope := "answer"
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		code, scope = provider.CodeAuthFailed, "adapter"
	case status == http.StatusConflict:
		code, scope = provider.CodeProtocolMismatch, "protocol"
	case status == http.StatusServiceUnavailable:
		code, scope = provider.CodeUnavailable, "adapter"
	case status < 500:
		code, scope = provider.CodeInvalidResponse, "answer"
	}
	// An HTTP answer proves the order was written to the socket. The dispatch
	// stays ambiguous and is never reported as provably unsent.
	return &provider.Error{Code: code, Scope: scope, Sent: written,
		Detail: fmt.Sprintf("adapter answered status %d", status)}
}
