// Package adapter serves the Qoder control channel inside the isolated adapter
// container.
//
// The server accepts exactly two endpoints over a Unix domain socket, requires
// a bearer secret on every request, runs one order at a time and never lets a
// client choose a program, a path or a command line flag.
package adapter

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

// Runtime is the part of the Qoder adapter that the control channel uses.
type Runtime interface {
	Name() string
	Estimate(provider.Request) (provider.Estimate, error)
	Quota(context.Context) (provider.QuotaState, error)
	Infer(context.Context, provider.Request) (provider.Result, error)
	Close()
}

// Config configures the control channel.
type Config struct {
	SocketPath       string
	SecretFile       string
	SocketMode       os.FileMode
	ShutdownGrace    time.Duration
	MaxRequestBytes  int
	MaxResponseBytes int
	MaxTimeoutMS     int
	MaxSeenIDs       int
	Hello            qoderapi.Hello
	Logger           *slog.Logger
}

const (
	defaultSocketMode    = 0o660
	defaultShutdownGrace = 30 * time.Second
	defaultMaxTimeoutMS  = 180_000
	defaultMaxSeenIDs    = 4096
	minSecretBytes       = 16
	staleProbeTimeout    = 500 * time.Millisecond
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// Server owns the socket, the authorization and the serial order execution.
type Server struct {
	cfg     Config
	rt      Runtime
	secret  []byte
	hello   qoderapi.Hello
	ln      net.Listener
	srv     *http.Server
	slot    chan struct{}
	ids     *idRegistry
	closing atomic.Bool
}

// New validates the configuration and reads the shared secret once.
func New(cfg Config, rt Runtime) (*Server, error) {
	if rt == nil {
		return nil, errors.New("adapter: runtime is required")
	}
	if cfg.SocketPath == "" {
		return nil, errors.New("adapter: socket path is required")
	}
	if cfg.SecretFile == "" {
		return nil, errors.New("adapter: secret file is required")
	}
	raw, err := os.ReadFile(cfg.SecretFile)
	if err != nil {
		return nil, errors.New("adapter: secret file is not readable")
	}
	secret := bytes.TrimSpace(raw)
	if len(secret) < minSecretBytes {
		return nil, fmt.Errorf("adapter: secret must be at least %d bytes", minSecretBytes)
	}
	if cfg.SocketMode == 0 {
		cfg.SocketMode = defaultSocketMode
	}
	if cfg.ShutdownGrace <= 0 {
		cfg.ShutdownGrace = defaultShutdownGrace
	}
	if cfg.MaxRequestBytes <= 0 || cfg.MaxRequestBytes > qoderapi.MaxRequestBytes {
		cfg.MaxRequestBytes = qoderapi.MaxRequestBytes
	}
	if cfg.MaxResponseBytes <= 0 || cfg.MaxResponseBytes > qoderapi.MaxResponseBytes {
		cfg.MaxResponseBytes = qoderapi.MaxResponseBytes
	}
	if cfg.MaxTimeoutMS <= 0 {
		cfg.MaxTimeoutMS = defaultMaxTimeoutMS
	}
	if cfg.MaxSeenIDs <= 0 {
		cfg.MaxSeenIDs = defaultMaxSeenIDs
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	hello := cfg.Hello
	hello.ProtocolVersion = qoderapi.ProtocolVersion
	hello.MaxRequestBytes = cfg.MaxRequestBytes
	hello.MaxResultBytes = cfg.MaxResponseBytes
	if err := validateHello(hello); err != nil {
		return nil, err
	}
	return &Server{
		cfg:    cfg,
		rt:     rt,
		secret: secret,
		hello:  hello,
		slot:   make(chan struct{}, 1),
		ids:    newIDRegistry(cfg.MaxSeenIDs),
	}, nil
}

func validateHello(h qoderapi.Hello) error {
	switch {
	case h.Provider == "":
		return errors.New("adapter: hello provider is required")
	case h.Model == "" || h.ModelID == "":
		return errors.New("adapter: hello model and model id are required")
	case h.Effort == "":
		return errors.New("adapter: hello effort is required")
	case h.MaxOutputTokens < 1:
		return errors.New("adapter: hello output limit must be positive")
	case h.CreditBoundNano < 1:
		return errors.New("adapter: hello credit bound must be positive")
	case len(h.CLISHA256) != 64 || len(h.SettingsSHA256) != 64:
		return errors.New("adapter: hello digests must be 64 hex characters")
	}
	return nil
}

// Listen prepares the socket directory, removes a stale socket file and binds
// the socket with the configured mode.
func (s *Server) Listen() error {
	if err := os.MkdirAll(filepath.Dir(s.cfg.SocketPath), 0o770); err != nil {
		return fmt.Errorf("adapter: socket directory not usable: %w", err)
	}
	if fi, err := os.Lstat(s.cfg.SocketPath); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return errors.New("adapter: socket path exists and is not a socket")
		}
		if conn, derr := net.DialTimeout("unix", s.cfg.SocketPath, staleProbeTimeout); derr == nil {
			_ = conn.Close()
			return errors.New("adapter: another adapter is already listening")
		}
		if err := os.Remove(s.cfg.SocketPath); err != nil {
			return fmt.Errorf("adapter: stale socket not removable: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("adapter: socket path not usable: %w", err)
	}
	ln, err := net.Listen("unix", s.cfg.SocketPath)
	if err != nil {
		return fmt.Errorf("adapter: socket not bindable: %w", err)
	}
	if err := os.Chmod(s.cfg.SocketPath, s.cfg.SocketMode); err != nil {
		_ = ln.Close()
		return fmt.Errorf("adapter: socket mode not settable: %w", err)
	}
	s.ln = ln
	// Built before Serve can run, because Shutdown reads the server from the
	// shutdown goroutine while Serve only uses it.
	s.srv = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.cfg.Logger.Handler(), slog.LevelWarn),
	}
	// One order per connection: a connection is never reused for a second order.
	s.srv.SetKeepAlivesEnabled(false)
	return nil
}

// Serve accepts connections until the listener is closed.
func (s *Server) Serve() error {
	if s.ln == nil || s.srv == nil {
		return errors.New("adapter: listener is not open")
	}
	if err := s.srv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown stops accepting, waits for the order in flight up to the context and
// then terminates every runtime process.
func (s *Server) Shutdown(ctx context.Context) error {
	s.closing.Store(true)
	var err error
	if s.srv != nil {
		err = s.srv.Shutdown(ctx)
		if err != nil {
			_ = s.srv.Close()
		}
	} else if s.ln != nil {
		err = s.ln.Close()
	}
	s.rt.Close()
	_ = os.Remove(s.cfg.SocketPath)
	return err
}

// ServeHTTP routes the two endpoints. Everything else is refused.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		s.refuse(w, http.StatusUnauthorized, "", &provider.Error{
			Code: provider.CodeAuthFailed, Scope: "adapter", Detail: "not authorized"})
		return
	}
	switch {
	case r.URL.Path == qoderapi.HelloPath && r.Method == http.MethodGet:
		s.writeHello(w)
	case r.URL.Path == qoderapi.InferPath && r.Method == http.MethodPost:
		s.infer(w, r)
	case r.URL.Path == qoderapi.HelloPath || r.URL.Path == qoderapi.InferPath:
		s.refuse(w, http.StatusMethodNotAllowed, "", &provider.Error{
			Code: provider.CodeInvalidRequest, Scope: "route", Detail: "method not allowed"})
	default:
		s.refuse(w, http.StatusNotFound, "", &provider.Error{
			Code: provider.CodeInvalidRequest, Scope: "route", Detail: "unknown route"})
	}
}

func (s *Server) authorized(r *http.Request) bool {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header[len(prefix):]), s.secret) == 1
}

func (s *Server) writeHello(w http.ResponseWriter) {
	raw, err := json.Marshal(s.hello)
	if err != nil {
		s.refuse(w, http.StatusInternalServerError, "", &provider.Error{
			Code: provider.CodeInternal, Scope: "handshake", Detail: "handshake not encodable"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) infer(w http.ResponseWriter, r *http.Request) {
	if s.closing.Load() {
		s.refuse(w, http.StatusServiceUnavailable, "", &provider.Error{
			Code: provider.CodeUnavailable, Scope: "adapter", Detail: "adapter is shutting down"})
		return
	}
	order, err := qoderapi.DecodeOrder(http.MaxBytesReader(w, r.Body, int64(s.cfg.MaxRequestBytes)),
		s.cfg.MaxRequestBytes)
	if err != nil {
		detail := "order not usable"
		if errors.Is(err, qoderapi.ErrTooLarge) {
			detail = "order exceeds the request limit"
		}
		s.refuse(w, http.StatusBadRequest, "", &provider.Error{
			Code: provider.CodeInvalidRequest, Scope: "order", Detail: detail})
		return
	}
	if perr, status := s.validate(order); perr != nil {
		s.refuse(w, status, order.RequestID, perr)
		return
	}
	if !s.ids.reserve(order.RequestID) {
		// An order with this id may already have been transmitted. The refusal
		// keeps the reservation bound, so the id cannot be sent a second time.
		s.refuse(w, http.StatusConflict, order.RequestID, &provider.Error{
			Code: provider.CodeDuplicateRequest, Scope: "request_id", Sent: true,
			Detail: "an order with this id may already have been sent"})
		return
	}

	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-r.Context().Done():
		s.ids.release(order.RequestID)
		s.refuse(w, http.StatusServiceUnavailable, order.RequestID, &provider.Error{
			Code: provider.CodeCancelled, Scope: "order", Detail: "not started"})
		return
	}

	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(order.TimeoutMS)*time.Millisecond)
	defer cancel()
	result, err := s.rt.Infer(ctx, provider.Request{
		RequestID:       order.RequestID,
		Task:            order.Task,
		Context:         order.Context,
		ModelID:         order.Model,
		MaxOutputTokens: order.MaxOutputTokens,
		ReasoningEffort: order.ReasoningEffort,
		Format:          order.Format,
	})
	if err != nil {
		perr := &provider.Error{Code: provider.CodeInternal, Scope: "provider", Sent: true,
			Detail: "order failed"}
		var typed *provider.Error
		if errors.As(err, &typed) {
			perr = typed
		}
		if !perr.Sent {
			// Nothing was transmitted, so an explicit retry with the same id
			// stays possible.
			s.ids.release(order.RequestID)
		}
		s.logOrder(order.RequestID, perr.Code, perr.Scope, time.Since(started))
		s.refuse(w, http.StatusOK, order.RequestID, perr)
		return
	}

	answer := qoderapi.Answer{
		ProtocolVersion: qoderapi.ProtocolVersion,
		RequestID:       order.RequestID,
		Status:          qoderapi.StatusOK,
		Content:         result.Content,
		ActualModel:     result.ActualModel,
		Subprovider:     result.Subprovider,
		FinishReason:    result.FinishReason,
		Usage:           qoderapi.UsageFrom(&result.Usage),
		Uncertainties:   result.Uncertainties,
	}
	if _, err := qoderapi.EncodeAnswer(answer, s.cfg.MaxResponseBytes); err != nil {
		// The order ran, so its consumption stays reportable even though the
		// answer itself does not fit the contract.
		perr := &provider.Error{Code: provider.CodeInvalidResponse, Scope: "response", Sent: true,
			ResponseReceived: true, FinishReason: result.FinishReason,
			Detail: "answer exceeds the response limit", Usage: &result.Usage}
		s.logOrder(order.RequestID, perr.Code, perr.Scope, time.Since(started))
		s.refuse(w, http.StatusOK, order.RequestID, perr)
		return
	}
	s.logOrder(order.RequestID, "", "", time.Since(started))
	s.writeAnswer(w, http.StatusOK, answer)
}

// validate checks the order against the pinned identity of this adapter. A
// client can neither switch the model nor the reasoning level.
func (s *Server) validate(order qoderapi.Order) (*provider.Error, int) {
	if order.ProtocolVersion != qoderapi.ProtocolVersion {
		return &provider.Error{Code: provider.CodeProtocolMismatch, Scope: "protocol",
			Detail: "unsupported protocol version"}, http.StatusConflict
	}
	if !requestIDPattern.MatchString(order.RequestID) {
		return &provider.Error{Code: provider.CodeInvalidRequest, Scope: "request_id",
			Detail: "invalid format"}, http.StatusBadRequest
	}
	if strings.TrimSpace(order.Task) == "" {
		return &provider.Error{Code: provider.CodeInvalidRequest, Scope: "task",
			Detail: "empty"}, http.StatusBadRequest
	}
	if order.Model != s.hello.Model || order.ModelID != s.hello.ModelID {
		return &provider.Error{Code: provider.CodeModelMismatch, Scope: "model",
			Detail: "requested model is not the pinned model"}, http.StatusConflict
	}
	if order.ReasoningEffort != "" && order.ReasoningEffort != s.hello.Effort {
		return &provider.Error{Code: provider.CodeDenied, Scope: "reasoning",
			Detail: "requested reasoning level is not configured"}, http.StatusBadRequest
	}
	if order.MaxOutputTokens < 1 || order.MaxOutputTokens > s.hello.MaxOutputTokens {
		return &provider.Error{Code: provider.CodeInvalidRequest, Scope: "max_output_tokens",
			Detail: "out of range"}, http.StatusBadRequest
	}
	if order.Format != provider.FormatText && order.Format != provider.FormatJSON {
		return &provider.Error{Code: provider.CodeInvalidRequest, Scope: "format",
			Detail: "unknown format"}, http.StatusBadRequest
	}
	if order.TimeoutMS < 1 || order.TimeoutMS > s.cfg.MaxTimeoutMS {
		return &provider.Error{Code: provider.CodeInvalidRequest, Scope: "timeout_ms",
			Detail: "out of range"}, http.StatusBadRequest
	}
	return nil, 0
}

func (s *Server) logOrder(requestID, code, scope string, elapsed time.Duration) {
	if code == "" {
		s.cfg.Logger.Info("order finished", "request_id", requestID,
			"duration_ms", elapsed.Milliseconds())
		return
	}
	s.cfg.Logger.Warn("order failed", "request_id", requestID, "code", code, "scope", scope,
		"duration_ms", elapsed.Milliseconds())
}

func (s *Server) refuse(w http.ResponseWriter, status int, requestID string, perr *provider.Error) {
	s.writeAnswer(w, status, qoderapi.Answer{
		ProtocolVersion: qoderapi.ProtocolVersion,
		RequestID:       requestID,
		Status:          qoderapi.StatusError,
		FinishReason:    perr.FinishReason,
		Error:           qoderapi.FailureFrom(perr),
	})
}

func (s *Server) writeAnswer(w http.ResponseWriter, status int, answer qoderapi.Answer) {
	raw, err := qoderapi.EncodeAnswer(answer, s.cfg.MaxResponseBytes)
	if err != nil {
		sent := true
		if answer.Error != nil {
			sent = answer.Error.Sent
		}
		raw, err = qoderapi.EncodeAnswer(qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       answer.RequestID,
			Status:          qoderapi.StatusError,
			Error: &qoderapi.Failure{Code: provider.CodeInternal, Scope: "response", Sent: sent,
				Detail: "answer not encodable"},
		}, s.cfg.MaxResponseBytes)
		if err != nil {
			http.Error(w, "adapter failure", http.StatusInternalServerError)
			return
		}
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

// idRegistry is the local duplicate barrier of one adapter process. It keeps a
// bounded number of ids; the core ledger stays the authoritative protection.
type idRegistry struct {
	mu    sync.Mutex
	max   int
	order []string
	seen  map[string]struct{}
}

func newIDRegistry(max int) *idRegistry {
	return &idRegistry{max: max, seen: make(map[string]struct{}, max)}
}

func (r *idRegistry) reserve(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.seen[id]; ok {
		return false
	}
	r.seen[id] = struct{}{}
	r.order = append(r.order, id)
	if len(r.order) > r.max {
		oldest := r.order[0]
		r.order = r.order[1:]
		delete(r.seen, oldest)
	}
	return true
}

func (r *idRegistry) release(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.seen[id]; !ok {
		return
	}
	delete(r.seen, id)
	for i, v := range r.order {
		if v == id {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}
