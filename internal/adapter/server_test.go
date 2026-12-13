package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

const testSecret = "0123456789abcdef0123456789abcdef"

// stubRuntime records every order and lets a test decide what one order does.
type stubRuntime struct {
	mu      sync.Mutex
	calls   []provider.Request
	active  int
	maxSeen int
	closed  bool
	infer   func(ctx context.Context, req provider.Request) (provider.Result, error)
}

func (s *stubRuntime) Name() string { return "qoder" }

func (s *stubRuntime) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{}, nil
}

func (s *stubRuntime) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, nil
}

func (s *stubRuntime) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func (s *stubRuntime) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.active++
	if s.active > s.maxSeen {
		s.maxSeen = s.active
	}
	infer := s.infer
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}()

	if infer != nil {
		return infer(ctx, req)
	}
	return provider.Result{Content: "answer", ActualModel: "qoder-model"}, nil
}

func (s *stubRuntime) recorded() []provider.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]provider.Request(nil), s.calls...)
}

func (s *stubRuntime) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func (s *stubRuntime) concurrency() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxSeen
}

func (s *stubRuntime) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// syncBuffer collects log output that the server writes from its own goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func testHello() qoderapi.Hello {
	return qoderapi.Hello{
		Provider:        "qoder",
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		Effort:          "medium",
		Efforts:         []string{"low", "medium", "high"},
		MaxOutputTokens: 4096,
		CreditBoundNano: 500_000_000,
		CLISHA256:       strings.Repeat("a", 64),
		SettingsSHA256:  strings.Repeat("b", 64),
	}
}

func newDir(t *testing.T) string {
	t.Helper()
	// The path stays short because a Unix domain socket path is bounded.
	dir, err := os.MkdirTemp("", "wm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func writeSecret(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(path, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// startServer binds an adapter in a fresh directory and serves it.
func startServer(t *testing.T, rt Runtime, mutate func(*Config)) (*Server, string, *syncBuffer) {
	t.Helper()
	return startServerIn(t, newDir(t), rt, mutate)
}

func startServerIn(t *testing.T, dir string, rt Runtime, mutate func(*Config)) (*Server, string, *syncBuffer) {
	t.Helper()
	socket := filepath.Join(dir, "adapter.sock")
	logs := &syncBuffer{}
	cfg := Config{
		SocketPath:   socket,
		SecretFile:   writeSecret(t, dir),
		MaxTimeoutMS: 5_000,
		Hello:        testHello(),
		Logger:       slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	srv, err := New(cfg, rt)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return srv, socket, logs
}

func newTestClient(socket string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
		},
	}}
}

func validOrder() qoderapi.Order {
	return qoderapi.Order{
		ProtocolVersion: qoderapi.ProtocolVersion,
		RequestID:       "req-1",
		Task:            "Nenne die drei Schritte.",
		Context:         "Nur dieser Text ist erlaubt.",
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		ReasoningEffort: "medium",
		MaxOutputTokens: 512,
		Format:          provider.FormatText,
		TimeoutMS:       2_000,
	}
}

func rawRequest(c *http.Client, method, path, secret string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "http://adapter"+path, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Close = true
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(qoderapi.MaxResponseBytes)+1))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, raw, nil
}

func request(t *testing.T, c *http.Client, method, path, secret string, body []byte) (int, []byte) {
	t.Helper()
	status, raw, err := rawRequest(c, method, path, secret, body)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	return status, raw
}

func sendOrder(c *http.Client, order qoderapi.Order) (int, qoderapi.Answer, error) {
	raw, err := json.Marshal(order)
	if err != nil {
		return 0, qoderapi.Answer{}, err
	}
	return sendRaw(c, testSecret, raw)
}

func sendRaw(c *http.Client, secret string, body []byte) (int, qoderapi.Answer, error) {
	status, raw, err := rawRequest(c, http.MethodPost, qoderapi.InferPath, secret, body)
	if err != nil {
		return 0, qoderapi.Answer{}, err
	}
	answer, err := qoderapi.DecodeAnswer(bytes.NewReader(raw), qoderapi.MaxResponseBytes)
	if err != nil {
		return status, qoderapi.Answer{}, fmt.Errorf("answer not readable (status %d): %w: %s", status, err, raw)
	}
	return status, answer, nil
}

func postOrder(t *testing.T, c *http.Client, order qoderapi.Order) (int, qoderapi.Answer) {
	t.Helper()
	status, answer, err := sendOrder(c, order)
	if err != nil {
		t.Fatal(err)
	}
	return status, answer
}

func postRaw(t *testing.T, c *http.Client, secret string, body []byte) (int, qoderapi.Answer) {
	t.Helper()
	status, answer, err := sendRaw(c, secret, body)
	if err != nil {
		t.Fatal(err)
	}
	return status, answer
}

func hello(t *testing.T, c *http.Client, secret string) (int, qoderapi.Hello) {
	t.Helper()
	status, raw := request(t, c, http.MethodGet, qoderapi.HelloPath, secret, nil)
	var h qoderapi.Hello
	if status == http.StatusOK {
		if err := json.Unmarshal(raw, &h); err != nil {
			t.Fatalf("handshake not readable: %v", err)
		}
	}
	return status, h
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the expected state was not reached")
}

func TestHandshakeReportsThePinnedIdentity(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	status, h := hello(t, c, testSecret)
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	want := testHello()
	if h.ProtocolVersion != qoderapi.ProtocolVersion || h.Provider != want.Provider ||
		h.Model != want.Model || h.ModelID != want.ModelID || h.Effort != want.Effort ||
		h.MaxOutputTokens != want.MaxOutputTokens || h.CreditBoundNano != want.CreditBoundNano ||
		h.CLISHA256 != want.CLISHA256 || h.SettingsSHA256 != want.SettingsSHA256 {
		t.Errorf("unexpected identity: %+v", h)
	}
	if h.MaxRequestBytes != qoderapi.MaxRequestBytes || h.MaxResultBytes != qoderapi.MaxResponseBytes {
		t.Errorf("unexpected limits: %+v", h)
	}
	if rt.callCount() != 0 {
		t.Error("the handshake reached the runtime")
	}
}

func TestHandshakeIsRefusedWithoutTheSecret(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	for name, secret := range map[string]string{
		"no header":     "",
		"wrong secret":  strings.Repeat("z", 32),
		"short secret":  "abc",
		"prefix secret": testSecret[:16],
	} {
		t.Run(name, func(t *testing.T) {
			status, _ := request(t, c, http.MethodGet, qoderapi.HelloPath, secret, nil)
			if status != http.StatusUnauthorized {
				t.Errorf("status = %d", status)
			}
		})
	}
	status, answer := postRaw(t, c, "wrong-secret", mustJSON(t, validOrder()))
	if status != http.StatusUnauthorized || answer.Error == nil || answer.Error.Code != provider.CodeAuthFailed {
		t.Errorf("an unauthorized order was not refused: %d %+v", status, answer.Error)
	}
	if rt.callCount() != 0 {
		t.Error("an unauthorized order reached the runtime")
	}
}

func TestOnlyTheTwoEndpointsExist(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	cases := []struct {
		method string
		path   string
		status int
	}{
		{http.MethodPost, qoderapi.HelloPath, http.StatusMethodNotAllowed},
		{http.MethodGet, qoderapi.InferPath, http.StatusMethodNotAllowed},
		{http.MethodPut, qoderapi.InferPath, http.StatusMethodNotAllowed},
		{http.MethodGet, "/v1/exec", http.StatusNotFound},
		{http.MethodPost, "/", http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			status, _ := request(t, c, tc.method, tc.path, testSecret, nil)
			if status != tc.status {
				t.Errorf("status = %d, want %d", status, tc.status)
			}
		})
	}
	if rt.callCount() != 0 {
		t.Error("an unknown route reached the runtime")
	}
}

func TestOrderReachesTheRuntimeUnchanged(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	status, answer := postOrder(t, c, order)
	if status != http.StatusOK || answer.Status != qoderapi.StatusOK {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	if answer.RequestID != order.RequestID || answer.Content != "answer" ||
		answer.ActualModel != "qoder-model" {
		t.Errorf("unexpected answer: %+v", answer)
	}
	calls := rt.recorded()
	if len(calls) != 1 {
		t.Fatalf("runtime calls = %d", len(calls))
	}
	got := calls[0]
	if got.RequestID != order.RequestID || got.Task != order.Task || got.Context != order.Context ||
		got.MaxOutputTokens != order.MaxOutputTokens || got.ReasoningEffort != order.ReasoningEffort ||
		got.Format != order.Format {
		t.Errorf("the order changed on the way: %+v", got)
	}
}

func TestOrderValidationRefusesBeforeTheRuntime(t *testing.T) {
	cases := map[string]struct {
		mutate func(*qoderapi.Order)
		status int
		code   string
	}{
		"protocol version": {
			func(o *qoderapi.Order) { o.ProtocolVersion = qoderapi.ProtocolVersion + 1 },
			http.StatusConflict, provider.CodeProtocolMismatch,
		},
		"request id format": {
			func(o *qoderapi.Order) { o.RequestID = "req 1/../../etc" },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"empty request id": {
			func(o *qoderapi.Order) { o.RequestID = "" },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"long request id": {
			func(o *qoderapi.Order) { o.RequestID = strings.Repeat("a", 65) },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"empty task": {
			func(o *qoderapi.Order) { o.Task = "   " },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"other model": {
			func(o *qoderapi.Order) { o.Model = "other-model" },
			http.StatusConflict, provider.CodeModelMismatch,
		},
		"other model id": {
			func(o *qoderapi.Order) { o.ModelID = "other-model-id" },
			http.StatusConflict, provider.CodeModelMismatch,
		},
		"other reasoning level": {
			func(o *qoderapi.Order) { o.ReasoningEffort = "high" },
			http.StatusBadRequest, provider.CodeDenied,
		},
		"output tokens above the pinned limit": {
			func(o *qoderapi.Order) { o.MaxOutputTokens = 4097 },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"output tokens zero": {
			func(o *qoderapi.Order) { o.MaxOutputTokens = 0 },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"unknown format": {
			func(o *qoderapi.Order) { o.Format = "yaml" },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"timeout above the limit": {
			func(o *qoderapi.Order) { o.TimeoutMS = 5_001 },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
		"timeout zero": {
			func(o *qoderapi.Order) { o.TimeoutMS = 0 },
			http.StatusBadRequest, provider.CodeInvalidRequest,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rt := &stubRuntime{}
			_, socket, _ := startServer(t, rt, nil)
			c := newTestClient(socket)

			order := validOrder()
			tc.mutate(&order)
			status, answer := postOrder(t, c, order)
			if status != tc.status {
				t.Errorf("status = %d, want %d", status, tc.status)
			}
			if answer.Error == nil || answer.Error.Code != tc.code {
				t.Errorf("unexpected failure: %+v", answer.Error)
			}
			if rt.callCount() != 0 {
				t.Error("a refused order reached the runtime")
			}
		})
	}
}

// An order that names no reasoning level keeps the pinned level of the adapter.
func TestOrderWithoutReasoningLevelUsesThePinnedLevel(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	order.ReasoningEffort = ""
	if status, answer := postOrder(t, c, order); status != http.StatusOK || answer.Status != qoderapi.StatusOK {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	if got := rt.recorded()[0].ReasoningEffort; got != "" {
		t.Errorf("reasoning level = %q", got)
	}
}

func TestMalformedOrdersAreRefused(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	valid := mustJSON(t, validOrder())
	cases := map[string]string{
		"empty body":       "",
		"not json":         "task=hello",
		"truncated":        string(valid[:len(valid)-5]),
		"unknown field":    `{"protocol_version":1,"request_id":"r","task":"t","model":"qoder-model","model_id":"qoder-model-id","max_output_tokens":1,"format":"text","timeout_ms":1,"command":["/bin/sh"]}`,
		"trailing content": string(valid) + `{"task":"second"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, answer := postRaw(t, c, testSecret, []byte(body))
			if status != http.StatusBadRequest || answer.Error == nil ||
				answer.Error.Code != provider.CodeInvalidRequest {
				t.Errorf("unexpected answer: %d %+v", status, answer.Error)
			}
		})
	}
	if rt.callCount() != 0 {
		t.Error("a malformed order reached the runtime")
	}
}

func TestOversizedOrderIsRefused(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, func(cfg *Config) { cfg.MaxRequestBytes = 4096 })
	c := newTestClient(socket)

	order := validOrder()
	order.Task = strings.Repeat("x", 8192)
	status, answer := postOrder(t, c, order)
	if status != http.StatusBadRequest || answer.Error == nil ||
		answer.Error.Code != provider.CodeInvalidRequest {
		t.Fatalf("unexpected answer: %d %+v", status, answer.Error)
	}
	if rt.callCount() != 0 {
		t.Error("an oversized order reached the runtime")
	}
}

func TestOversizedAnswerKeepsTheReportedUsage(t *testing.T) {
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			credits := int64(250_000_000)
			return provider.Result{
				Content: strings.Repeat("y", 8192),
				Usage: provider.Usage{
					Credits: &provider.CreditUsage{Amount: &credits, Source: "adapter", Rounds: 1},
				},
			}, nil
		},
	}
	_, socket, _ := startServer(t, rt, func(cfg *Config) { cfg.MaxResponseBytes = 2048 })
	c := newTestClient(socket)

	status, answer := postOrder(t, c, validOrder())
	if status != http.StatusOK || answer.Error == nil {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	if answer.Error.Code != provider.CodeInvalidResponse || answer.Error.Scope != "response" || !answer.Error.Sent {
		t.Errorf("unexpected failure: %+v", answer.Error)
	}
	if answer.Error.Usage == nil || answer.Error.Usage.Credits == nil ||
		answer.Error.Usage.Credits.AmountNano == nil || *answer.Error.Usage.Credits.AmountNano != 250_000_000 {
		t.Errorf("the reported consumption was lost: %+v", answer.Error.Usage)
	}
}

// An unknown amount must stay unknown on the wire and must never become zero.
func TestUnknownConsumptionStaysUnknown(t *testing.T) {
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			return provider.Result{
				Content: "answer",
				Usage: provider.Usage{
					Credits: &provider.CreditUsage{Source: "adapter", Rounds: 1},
				},
			}, nil
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	status, raw := request(t, c, http.MethodPost, qoderapi.InferPath, testSecret, mustJSON(t, validOrder()))
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	for _, field := range []string{`"input_tokens":null`, `"output_tokens":null`, `"cost_nano_usd":null`, `"amount_nano":null`} {
		if !bytes.Contains(raw, []byte(field)) {
			t.Errorf("the answer does not carry %s: %s", field, raw)
		}
	}
	if bytes.Contains(raw, []byte(`"input_tokens":0`)) || bytes.Contains(raw, []byte(`"amount_nano":0`)) {
		t.Errorf("an unknown amount became zero: %s", raw)
	}
}

func TestDuplicateRequestIDIsRefused(t *testing.T) {
	release := make(chan struct{})
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			<-release
			return provider.Result{Content: "answer"}, nil
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = sendOrder(c, order)
	}()
	waitFor(t, func() bool { return rt.callCount() == 1 })

	status, answer := postOrder(t, c, order)
	if status != http.StatusConflict || answer.Error == nil ||
		answer.Error.Code != provider.CodeDuplicateRequest || !answer.Error.Sent {
		t.Errorf("unexpected answer: %d %+v", status, answer.Error)
	}
	close(release)
	<-done
	if rt.callCount() != 1 {
		t.Errorf("the duplicate reached the runtime: %d calls", rt.callCount())
	}
}

// An order that was never transmitted may be sent again under the same id.
func TestIDOfAnUnsentOrderIsReleased(t *testing.T) {
	var attempts int
	var mu sync.Mutex
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			mu.Lock()
			attempts++
			first := attempts == 1
			mu.Unlock()
			if first {
				return provider.Result{}, &provider.Error{
					Code: provider.CodeUnavailable, Scope: "process", Sent: false,
					Detail: "process not started",
				}
			}
			return provider.Result{Content: "answer"}, nil
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	status, answer := postOrder(t, c, order)
	if status != http.StatusOK || answer.Error == nil || answer.Error.Sent {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	status, answer = postOrder(t, c, order)
	if status != http.StatusOK || answer.Status != qoderapi.StatusOK {
		t.Errorf("the same id was not usable after an unsent order: %d %+v", status, answer)
	}
	if rt.callCount() != 2 {
		t.Errorf("runtime calls = %d", rt.callCount())
	}
}

// An order that may have been transmitted keeps its id reserved.
func TestIDOfASentOrderStaysReserved(t *testing.T) {
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			return provider.Result{}, &provider.Error{
				Code: provider.CodeTimeout, Scope: "process", Sent: true,
				Detail: "process did not answer in time",
			}
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	status, answer := postOrder(t, c, order)
	if status != http.StatusOK || answer.Error == nil || !answer.Error.Sent {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	status, answer = postOrder(t, c, order)
	if status != http.StatusConflict || answer.Error == nil ||
		answer.Error.Code != provider.CodeDuplicateRequest {
		t.Errorf("a possibly sent order was repeatable: %d %+v", status, answer.Error)
	}
	if rt.callCount() != 1 {
		t.Errorf("the second order reached the runtime: %d calls", rt.callCount())
	}
}

func TestOrdersRunOneAtATime(t *testing.T) {
	release := make(chan struct{})
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			<-release
			return provider.Result{Content: "answer"}, nil
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		order := validOrder()
		order.RequestID = fmt.Sprintf("req-%d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = sendOrder(c, order)
		}()
	}
	waitFor(t, func() bool { return rt.callCount() == 1 })
	time.Sleep(100 * time.Millisecond)
	if got := rt.concurrency(); got != 1 {
		t.Errorf("concurrent orders = %d", got)
	}
	close(release)
	wg.Wait()
	if got := rt.concurrency(); got != 1 {
		t.Errorf("concurrent orders = %d", got)
	}
	if rt.callCount() != 4 {
		t.Errorf("runtime calls = %d", rt.callCount())
	}
}

func TestTimeoutEndsTheOrder(t *testing.T) {
	rt := &stubRuntime{
		infer: func(ctx context.Context, _ provider.Request) (provider.Result, error) {
			<-ctx.Done()
			return provider.Result{}, &provider.Error{
				Code: provider.CodeTimeout, Scope: "process", Sent: true,
				Detail: "process did not answer in time",
			}
		},
	}
	_, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	order.TimeoutMS = 100
	started := time.Now()
	status, answer := postOrder(t, c, order)
	if status != http.StatusOK || answer.Error == nil || answer.Error.Code != provider.CodeTimeout {
		t.Fatalf("unexpected answer: %d %+v", status, answer)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Errorf("the order took %v", elapsed)
	}
}

func TestConnectionCloseCancelsTheOrder(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan error, 1)
	rt := &stubRuntime{
		infer: func(ctx context.Context, _ provider.Request) (provider.Result, error) {
			close(started)
			<-ctx.Done()
			cancelled <- ctx.Err()
			return provider.Result{}, &provider.Error{
				Code: provider.CodeCancelled, Scope: "process", Sent: true,
				Detail: "order cancelled",
			}
		},
	}
	_, socket, _ := startServer(t, rt, nil)

	order := validOrder()
	// The deadline sits above every wait below, so only a closed connection can
	// end the order while this test is still running.
	order.TimeoutMS = 5_000

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://adapter"+qoderapi.InferPath,
		bytes.NewReader(mustJSON(t, order)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testSecret)
	req.Header.Set("Content-Type", "application/json")
	go func() {
		resp, err := newTestClient(socket).Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the order did not start")
	}
	cancel()
	select {
	case err := <-cancelled:
		if err != context.Canceled {
			t.Errorf("the order ended with %v, want a cancelled context", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the runtime was not cancelled")
	}
}

// A connection that is accepted while the shutdown began is refused before the
// runtime is touched and before the order id is reserved.
func TestOrderDuringShutdownIsRefused(t *testing.T) {
	rt := &stubRuntime{}
	srv, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	srv.closing.Store(true)
	status, answer := postOrder(t, c, validOrder())
	if status != http.StatusServiceUnavailable || answer.Error == nil ||
		answer.Error.Code != provider.CodeUnavailable {
		t.Errorf("unexpected answer: %d %+v", status, answer.Error)
	}
	if rt.callCount() != 0 {
		t.Error("an order during shutdown reached the runtime")
	}
}

func TestShutdownWaitsForTheOrderInFlight(t *testing.T) {
	release := make(chan struct{})
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			<-release
			return provider.Result{Content: "answer"}, nil
		},
	}
	srv, socket, _ := startServer(t, rt, nil)
	c := newTestClient(socket)

	type outcome struct {
		status int
		answer qoderapi.Answer
		err    error
	}
	result := make(chan outcome, 1)
	go func() {
		status, answer, err := sendOrder(c, validOrder())
		result <- outcome{status, answer, err}
	}()
	waitFor(t, func() bool { return rt.callCount() == 1 })

	shutdownDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		shutdownDone <- srv.Shutdown(ctx)
	}()

	select {
	case err := <-shutdownDone:
		t.Fatalf("the shutdown returned before the order ended: %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	got := <-result
	if got.err != nil {
		t.Fatalf("the order in flight failed: %v", got.err)
	}
	if got.status != http.StatusOK || got.answer.Status != qoderapi.StatusOK {
		t.Errorf("the order in flight was cut off: %d %+v", got.status, got.answer)
	}
	if err := <-shutdownDone; err != nil {
		t.Errorf("shutdown error: %v", err)
	}
	if !rt.isClosed() {
		t.Error("the runtime was not closed")
	}
	if _, err := os.Lstat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the socket file survived the shutdown: %v", err)
	}
	// The control channel is gone, so no second order can reach the adapter.
	if _, err := net.DialTimeout("unix", socket, time.Second); err == nil {
		t.Error("the socket still accepts connections after the shutdown")
	}
}

func TestListenReplacesAStaleSocket(t *testing.T) {
	dir := newDir(t)
	socket := filepath.Join(dir, "adapter.sock")

	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	unixLn, ok := ln.(*net.UnixListener)
	if !ok {
		t.Fatal("not a unix listener")
	}
	unixLn.SetUnlinkOnClose(false)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(socket); err != nil {
		t.Fatalf("the stale socket was removed by the listener: %v", err)
	}

	rt := &stubRuntime{}
	_, bound, _ := startServerIn(t, dir, rt, nil)
	if bound != socket {
		t.Fatalf("socket = %s", bound)
	}
	if status, _ := hello(t, newTestClient(socket), testSecret); status != http.StatusOK {
		t.Errorf("the adapter did not take over the stale socket: %d", status)
	}
}

func TestListenRefusesASecondAdapter(t *testing.T) {
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)

	second, err := New(Config{
		SocketPath: socket,
		SecretFile: filepath.Join(filepath.Dir(socket), "adapter.secret"),
		Hello:      testHello(),
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, &stubRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	err = second.Listen()
	if err == nil {
		t.Fatal("a second adapter bound the socket")
	}
	if !strings.Contains(err.Error(), "already listening") {
		t.Errorf("unexpected error: %v", err)
	}
	if status, _ := hello(t, newTestClient(socket), testSecret); status != http.StatusOK {
		t.Errorf("the running adapter was disturbed: %d", status)
	}
}

func TestListenRefusesAFileThatIsNoSocket(t *testing.T) {
	dir := newDir(t)
	socket := filepath.Join(dir, "adapter.sock")
	if err := os.WriteFile(socket, []byte("not a socket"), 0o600); err != nil {
		t.Fatal(err)
	}

	srv, err := New(Config{
		SocketPath: socket,
		SecretFile: writeSecret(t, dir),
		Hello:      testHello(),
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, &stubRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err == nil {
		t.Fatal("a regular file was replaced by a socket")
	}
	if data, err := os.ReadFile(socket); err != nil || string(data) != "not a socket" {
		t.Errorf("the existing file was modified: %q %v", data, err)
	}
}

func TestNewRefusesAnUnusableSecret(t *testing.T) {
	dir := newDir(t)

	short := filepath.Join(dir, "short.secret")
	if err := os.WriteFile(short, []byte("tooshort"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{
		SocketPath: filepath.Join(dir, "adapter.sock"),
		SecretFile: short,
		Hello:      testHello(),
	}, &stubRuntime{}); err == nil {
		t.Error("a short secret was accepted")
	}
	if _, err := New(Config{
		SocketPath: filepath.Join(dir, "adapter.sock"),
		SecretFile: filepath.Join(dir, "missing.secret"),
		Hello:      testHello(),
	}, &stubRuntime{}); err == nil {
		t.Error("a missing secret file was accepted")
	}
}

func TestNewRefusesAnIncompleteIdentity(t *testing.T) {
	dir := newDir(t)

	cases := map[string]func(*qoderapi.Hello){
		"provider":        func(h *qoderapi.Hello) { h.Provider = "" },
		"model":           func(h *qoderapi.Hello) { h.Model = "" },
		"model id":        func(h *qoderapi.Hello) { h.ModelID = "" },
		"effort":          func(h *qoderapi.Hello) { h.Effort = "" },
		"output limit":    func(h *qoderapi.Hello) { h.MaxOutputTokens = 0 },
		"credit bound":    func(h *qoderapi.Hello) { h.CreditBoundNano = 0 },
		"cli digest":      func(h *qoderapi.Hello) { h.CLISHA256 = "abc" },
		"settings digest": func(h *qoderapi.Hello) { h.SettingsSHA256 = "abc" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			h := testHello()
			mutate(&h)
			if _, err := New(Config{
				SocketPath: filepath.Join(dir, "adapter.sock"),
				SecretFile: writeSecret(t, dir),
				Hello:      h,
			}, &stubRuntime{}); err == nil {
				t.Error("an incomplete identity was accepted")
			}
		})
	}
	if _, err := New(Config{SocketPath: "x", SecretFile: "y", Hello: testHello()}, nil); err == nil {
		t.Error("a missing runtime was accepted")
	}
}

// The adapter logs the order id, the classification and the duration. It never
// logs the order text, the answer text or the secret.
func TestLogsCarryNoOrderText(t *testing.T) {
	rt := &stubRuntime{
		infer: func(context.Context, provider.Request) (provider.Result, error) {
			return provider.Result{Content: "GEHEIME-ANTWORT"}, nil
		},
	}
	_, socket, logs := startServer(t, rt, nil)
	c := newTestClient(socket)

	order := validOrder()
	order.Task = "GEHEIMER-AUFTRAG"
	order.Context = "GEHEIMER-KONTEXT"
	if status, _ := postOrder(t, c, order); status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	out := logs.String()
	for _, secret := range []string{"GEHEIMER-AUFTRAG", "GEHEIMER-KONTEXT", "GEHEIME-ANTWORT", testSecret} {
		if strings.Contains(out, secret) {
			t.Errorf("the log contains %q: %s", secret, out)
		}
	}
	if !strings.Contains(out, order.RequestID) {
		t.Errorf("the log does not name the order: %s", out)
	}
}

func TestSocketModeIsRestricted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not enforce Unix permission bits")
	}
	rt := &stubRuntime{}
	_, socket, _ := startServer(t, rt, nil)

	fi, err := os.Lstat(socket)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("not a socket: %v", fi.Mode())
	}
	if perm := fi.Mode().Perm(); perm != 0o660 {
		t.Errorf("socket mode = %o", perm)
	}
}
