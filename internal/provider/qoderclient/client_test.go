package qoderclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func testExpect() Expect {
	return Expect{
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		Effort:          "medium",
		MaxOutputTokens: 4096,
		CreditBoundNano: 500_000_000,
		CLISHA256:       strings.Repeat("a", 64),
		SettingsSHA256:  strings.Repeat("b", 64),
	}
}

func testHello() qoderapi.Hello {
	return qoderapi.Hello{
		ProtocolVersion: qoderapi.ProtocolVersion,
		Build:           "test",
		Provider:        Name,
		Model:           "qoder-model",
		ModelID:         "qoder-model-id",
		Effort:          "medium",
		Efforts:         []string{"low", "medium", "high"},
		MaxOutputTokens: 4096,
		CreditBoundNano: 500_000_000,
		MaxRequestBytes: qoderapi.MaxRequestBytes,
		MaxResultBytes:  qoderapi.MaxResponseBytes,
		CLISHA256:       strings.Repeat("a", 64),
		SettingsSHA256:  strings.Repeat("b", 64),
	}
}

// fakeAdapter is a control channel that a test can drive. It counts
// connections and orders so that a forbidden retry becomes visible.
type fakeAdapter struct {
	ln         net.Listener
	socket     string
	secretFile string
	mu         sync.Mutex
	conns      int
	hellos     int
	infers     int
	orders     []qoderapi.Order
	hello      func(n int) qoderapi.Hello
	infer      func(w http.ResponseWriter, r *http.Request, order qoderapi.Order)
}

func startFakeAdapter(t *testing.T, hello func(n int) qoderapi.Hello, infer func(http.ResponseWriter, *http.Request, qoderapi.Order)) *fakeAdapter {
	t.Helper()
	dir, err := os.MkdirTemp("", "wc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket := filepath.Join(dir, "adapter.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAdapter{ln: ln, hello: hello, infer: infer}
	srv := &http.Server{Handler: f}
	go func() { _ = srv.Serve(&countingListener{Listener: ln, f: f}) }()
	t.Cleanup(func() { _ = srv.Close() })

	secretFile := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	f.socket = socket
	f.secretFile = secretFile
	return f
}

type countingListener struct {
	net.Listener
	f *fakeAdapter
}

func (l *countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.f.mu.Lock()
		l.f.conns++
		l.f.mu.Unlock()
	}
	return conn, err
}

func (f *fakeAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+testSecret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == qoderapi.HelloPath && r.Method == http.MethodGet:
		f.mu.Lock()
		f.hellos++
		n := f.hellos
		f.mu.Unlock()
		h := testHello()
		if f.hello != nil {
			h = f.hello(n)
		}
		writeJSON(w, http.StatusOK, h)
	case r.URL.Path == qoderapi.InferPath && r.Method == http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, int64(qoderapi.MaxRequestBytes)+1))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var order qoderapi.Order
		if err := json.Unmarshal(raw, &order); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.infers++
		f.orders = append(f.orders, order)
		f.mu.Unlock()
		if f.infer != nil {
			f.infer(w, r, order)
			return
		}
		writeJSON(w, http.StatusOK, qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       order.RequestID,
			Status:          qoderapi.StatusOK,
			Content:         "answer",
			ActualModel:     "qoder-model",
		})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeAdapter) counts() (conns, hellos, infers int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.conns, f.hellos, f.infers
}

func (f *fakeAdapter) lastOrder(t *testing.T) qoderapi.Order {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.orders) == 0 {
		t.Fatal("no order was transmitted")
	}
	return f.orders[len(f.orders)-1]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func newClient(t *testing.T, f *fakeAdapter, expect Expect) *Client {
	t.Helper()
	c, err := New(Config{
		SocketPath:     f.socket,
		SecretFile:     f.secretFile,
		DialTimeout:    time.Second,
		RequestTimeout: 5 * time.Second,
		Expect:         expect,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func testRequest() provider.Request {
	return provider.Request{
		RequestID:       "req-1",
		Task:            "Nenne die drei Schritte.",
		Context:         "Nur dieser Text ist erlaubt.",
		ModelID:         "ignored-by-the-client",
		ReasoningEffort: "medium",
		MaxOutputTokens: 512,
		Format:          provider.FormatText,
	}
}

func TestInferMapsTheNormalizedAnswer(t *testing.T) {
	inTokens, outTokens, credits := int64(120), int64(64), int64(250_000_000)
	f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
		writeJSON(w, http.StatusOK, qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       order.RequestID,
			Status:          qoderapi.StatusOK,
			Content:         "die Antwort",
			ActualModel:     "qoder-model",
			Subprovider:     "qoder",
			FinishReason:    "stop",
			Uncertainties:   []string{"eine Annahme"},
			Usage: &qoderapi.Usage{
				InputTokens:  &inTokens,
				OutputTokens: &outTokens,
				Credits:      &qoderapi.Credits{AmountNano: &credits, Source: "adapter", Rounds: 1},
			},
		})
	})
	c := newClient(t, f, testExpect())

	res, err := c.Infer(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "die Antwort" || res.ActualModel != "qoder-model" || res.Subprovider != "qoder" ||
		res.FinishReason != "stop" || len(res.Uncertainties) != 1 {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.Usage.InputTokens == nil || *res.Usage.InputTokens != inTokens ||
		res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != outTokens {
		t.Errorf("unexpected token usage: %+v", res.Usage)
	}
	if res.Usage.Credits == nil || res.Usage.Credits.Amount == nil ||
		*res.Usage.Credits.Amount != credits || res.Usage.Credits.Rounds != 1 {
		t.Errorf("unexpected credit usage: %+v", res.Usage.Credits)
	}
	if res.Usage.CostNanoUSD != nil {
		t.Errorf("an unknown cost became a value: %+v", res.Usage.CostNanoUSD)
	}
}

// The client sends its own pinned identity. A request cannot switch the model.
func TestOrderCarriesThePinnedIdentity(t *testing.T) {
	f := startFakeAdapter(t, nil, nil)
	c := newClient(t, f, testExpect())

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := c.Infer(ctx, testRequest()); err != nil {
		t.Fatal(err)
	}
	order := f.lastOrder(t)
	if order.Model != testExpect().Model || order.ModelID != testExpect().ModelID {
		t.Errorf("the order carries another identity: %+v", order)
	}
	if order.RequestID != "req-1" || order.Task != testRequest().Task ||
		order.Context != testRequest().Context || order.Format != provider.FormatText ||
		order.MaxOutputTokens != 512 || order.ReasoningEffort != "medium" {
		t.Errorf("the order lost data: %+v", order)
	}
	if order.TimeoutMS < 1 || order.TimeoutMS > 5_000 {
		t.Errorf("unexpected timeout: %d", order.TimeoutMS)
	}
	if order.ProtocolVersion != qoderapi.ProtocolVersion {
		t.Errorf("unexpected protocol version: %d", order.ProtocolVersion)
	}
}

// A handshake that differs in any field disables the route before an order is
// transmitted.
func TestHandshakeMismatchDisablesTheRoute(t *testing.T) {
	cases := map[string]func(*qoderapi.Hello){
		"protocol_version":  func(h *qoderapi.Hello) { h.ProtocolVersion = qoderapi.ProtocolVersion + 1 },
		"provider":          func(h *qoderapi.Hello) { h.Provider = "openrouter" },
		"model":             func(h *qoderapi.Hello) { h.Model = "other-model" },
		"model_id":          func(h *qoderapi.Hello) { h.ModelID = "other-model-id" },
		"effort":            func(h *qoderapi.Hello) { h.Effort = "high" },
		"max_output_tokens": func(h *qoderapi.Hello) { h.MaxOutputTokens = 1024 },
		"credit_bound_nano": func(h *qoderapi.Hello) { h.CreditBoundNano = 1 },
		"cli_sha256":        func(h *qoderapi.Hello) { h.CLISHA256 = strings.Repeat("c", 64) },
		"settings_sha256":   func(h *qoderapi.Hello) { h.SettingsSHA256 = strings.Repeat("d", 64) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := startFakeAdapter(t, func(int) qoderapi.Hello {
				h := testHello()
				mutate(&h)
				return h
			}, nil)

			_, err := New(Config{
				SocketPath:     f.socket,
				SecretFile:     f.secretFile,
				DialTimeout:    time.Second,
				RequestTimeout: 2 * time.Second,
				Expect:         testExpect(),
			})
			if err == nil {
				t.Fatal("a mismatching adapter was accepted")
			}
			var perr *provider.Error
			if !errors.As(err, &perr) || perr.Code != provider.CodeProtocolMismatch || perr.Scope != name {
				t.Fatalf("unexpected error: %v", err)
			}
			if perr.Sent {
				t.Error("a refused handshake was reported as sent")
			}
			if _, _, infers := f.counts(); infers != 0 {
				t.Errorf("an order was transmitted: %d", infers)
			}
		})
	}
}

// The identity is verified again before every order, so an adapter that was
// restarted with another runtime never receives an order.
func TestIdentityIsVerifiedBeforeEveryOrder(t *testing.T) {
	f := startFakeAdapter(t, func(n int) qoderapi.Hello {
		h := testHello()
		// The client handshakes once at start and once before every order.
		if n > 2 {
			h.CLISHA256 = strings.Repeat("c", 64)
		}
		return h
	}, nil)
	c := newClient(t, f, testExpect())

	if _, err := c.Infer(context.Background(), testRequest()); err != nil {
		t.Fatal(err)
	}
	_, err := c.Infer(context.Background(), testRequest())
	if err == nil {
		t.Fatal("an order reached an adapter with another runtime")
	}
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeProtocolMismatch || perr.Scope != "cli_sha256" {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, _, infers := f.counts(); infers != 1 {
		t.Errorf("the second order was transmitted: %d orders", infers)
	}
}

func TestStructuredFailureIsMapped(t *testing.T) {
	credits := int64(250_000_000)
	f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
		writeJSON(w, http.StatusOK, qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       order.RequestID,
			Status:          qoderapi.StatusError,
			Error: &qoderapi.Failure{
				Code:         provider.CodeTimeout,
				Scope:        "process",
				Sent:         true,
				RetryAfterMS: 1_500,
				Detail:       "process did not answer in time",
				Usage:        &qoderapi.Usage{Credits: &qoderapi.Credits{AmountNano: &credits, Source: "adapter", Rounds: 1}},
			},
		})
	})
	c := newClient(t, f, testExpect())

	_, err := c.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("unexpected error: %v", err)
	}
	if perr.Code != provider.CodeTimeout || perr.Scope != "process" || !perr.Sent ||
		perr.RetryAfter != 1500*time.Millisecond || perr.Detail != "process did not answer in time" {
		t.Errorf("unexpected failure: %+v", perr)
	}
	if perr.Usage == nil || perr.Usage.Credits == nil || perr.Usage.Credits.Amount == nil ||
		*perr.Usage.Credits.Amount != credits {
		t.Errorf("the reported consumption was lost: %+v", perr.Usage)
	}
}

// A transport failure after the order was written counts as sent, and the
// order is never transmitted a second time.
func TestDropAfterTheOrderWasWrittenCountsAsSent(t *testing.T) {
	f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, _ qoderapi.Order) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("the test adapter cannot hijack the connection")
			return
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	})
	c := newClient(t, f, testExpect())

	_, err := c.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("unexpected error: %v", err)
	}
	if !perr.Sent {
		t.Errorf("an order that was written was reported as unsent: %+v", perr)
	}
	conns, _, infers := f.counts()
	if infers != 1 || conns != 3 {
		t.Errorf("the order was repeated: %d connections, %d orders", conns, infers)
	}
}

// A refusal before the order was processed is never reported as sent.
func TestRefusalBeforeProcessingIsNotSent(t *testing.T) {
	f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
		writeJSON(w, http.StatusBadRequest, qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       order.RequestID,
			Status:          qoderapi.StatusError,
			Error:           &qoderapi.Failure{Code: provider.CodeInvalidRequest, Scope: "task", Detail: "empty"},
		})
	})
	c := newClient(t, f, testExpect())

	_, err := c.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Sent {
		t.Fatalf("unexpected error: %v", err)
	}
	if perr.Code != provider.CodeInvalidRequest {
		t.Errorf("unexpected code: %s", perr.Code)
	}
}

func TestStatusWithoutAStructuredFailure(t *testing.T) {
	cases := map[string]struct {
		status int
		code   string
		sent   bool
	}{
		"unauthorized":        {http.StatusUnauthorized, provider.CodeAuthFailed, false},
		"forbidden":           {http.StatusForbidden, provider.CodeAuthFailed, false},
		"conflict":            {http.StatusConflict, provider.CodeProtocolMismatch, false},
		"service unavailable": {http.StatusServiceUnavailable, provider.CodeUnavailable, false},
		"server error":        {http.StatusInternalServerError, provider.CodeInvalidResponse, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, _ qoderapi.Order) {
				w.WriteHeader(tc.status)
			})
			c := newClient(t, f, testExpect())

			_, err := c.Infer(context.Background(), testRequest())
			var perr *provider.Error
			if !errors.As(err, &perr) {
				t.Fatalf("unexpected error: %v", err)
			}
			if perr.Code != tc.code || perr.Sent != tc.sent {
				t.Errorf("unexpected failure: %+v", perr)
			}
			if _, _, infers := f.counts(); infers != 1 {
				t.Errorf("the order was repeated: %d orders", infers)
			}
		})
	}
}

func TestAnswerVersionAndSizeAreChecked(t *testing.T) {
	t.Run("version", func(t *testing.T) {
		f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
			writeJSON(w, http.StatusOK, qoderapi.Answer{
				ProtocolVersion: qoderapi.ProtocolVersion + 1,
				RequestID:       order.RequestID,
				Status:          qoderapi.StatusOK,
				Content:         "answer",
			})
		})
		c := newClient(t, f, testExpect())

		_, err := c.Infer(context.Background(), testRequest())
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Code != provider.CodeProtocolMismatch || !perr.Sent {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("size", func(t *testing.T) {
		f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
			writeJSON(w, http.StatusOK, qoderapi.Answer{
				ProtocolVersion: qoderapi.ProtocolVersion,
				RequestID:       order.RequestID,
				Status:          qoderapi.StatusOK,
				Content:         strings.Repeat("y", qoderapi.MaxResponseBytes),
			})
		})
		c := newClient(t, f, testExpect())

		_, err := c.Infer(context.Background(), testRequest())
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidResponse || !perr.Sent {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("not readable", func(t *testing.T) {
		f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, _ qoderapi.Order) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>502</html>"))
		})
		c := newClient(t, f, testExpect())

		_, err := c.Infer(context.Background(), testRequest())
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Code != provider.CodeInvalidResponse || !perr.Sent {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

// An unknown credit amount stays unknown. It is never read as zero.
func TestUnknownCreditsStayUnknown(t *testing.T) {
	f := startFakeAdapter(t, nil, func(w http.ResponseWriter, _ *http.Request, order qoderapi.Order) {
		writeJSON(w, http.StatusOK, qoderapi.Answer{
			ProtocolVersion: qoderapi.ProtocolVersion,
			RequestID:       order.RequestID,
			Status:          qoderapi.StatusOK,
			Content:         "answer",
			Usage:           &qoderapi.Usage{Credits: &qoderapi.Credits{Source: "adapter", Rounds: 2, Incomplete: true}},
		})
	})
	c := newClient(t, f, testExpect())

	res, err := c.Infer(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.Credits == nil || res.Usage.Credits.Amount != nil {
		t.Errorf("an unknown credit amount became a value: %+v", res.Usage.Credits)
	}
	if !res.Usage.Credits.Incomplete || res.Usage.Credits.Rounds != 2 {
		t.Errorf("the credit metadata was lost: %+v", res.Usage.Credits)
	}
	if res.Usage.InputTokens != nil || res.Usage.OutputTokens != nil || res.Usage.CostNanoUSD != nil {
		t.Errorf("unknown token counts became values: %+v", res.Usage)
	}
}

func TestDialFailureIsNotSent(t *testing.T) {
	dir, err := os.MkdirTemp("", "wc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	secretFile := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = New(Config{
		SocketPath:     filepath.Join(dir, "missing.sock"),
		SecretFile:     secretFile,
		DialTimeout:    500 * time.Millisecond,
		RequestTimeout: time.Second,
		Expect:         testExpect(),
	})
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Sent || perr.Code != provider.CodeUnavailable {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestTimeoutIsReportedAsSent(t *testing.T) {
	f := startFakeAdapter(t, nil, func(_ http.ResponseWriter, r *http.Request, _ qoderapi.Order) {
		<-r.Context().Done()
	})
	c := newClient(t, f, testExpect())

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := c.Infer(ctx, testRequest())
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("unexpected error: %v", err)
	}
	if perr.Code != provider.CodeTimeout || !perr.Sent {
		t.Errorf("unexpected failure: %+v", perr)
	}
	if _, _, infers := f.counts(); infers != 1 {
		t.Errorf("the order was repeated: %d orders", infers)
	}
}

func TestCancellationIsReported(t *testing.T) {
	started := make(chan struct{})
	f := startFakeAdapter(t, nil, func(_ http.ResponseWriter, r *http.Request, _ qoderapi.Order) {
		close(started)
		<-r.Context().Done()
	})
	c := newClient(t, f, testExpect())

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := c.Infer(ctx, testRequest())
		errCh <- err
	}()
	<-started
	cancel()
	err := <-errCh
	var perr *provider.Error
	if !errors.As(err, &perr) || perr.Code != provider.CodeCancelled {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEstimateAndQuotaFollowTheHandshake(t *testing.T) {
	f := startFakeAdapter(t, nil, nil)
	c := newClient(t, f, testExpect())

	est, err := c.Estimate(testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if est.Credits == nil || est.Credits.Bound != testExpect().CreditBoundNano || est.Credits.Enforced {
		t.Errorf("unexpected estimate: %+v", est.Credits)
	}
	if _, err := c.Quota(context.Background()); err == nil {
		t.Error("a missing quota interface was reported as a quota")
	} else {
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Code != provider.CodeQuotaUnverified {
			t.Errorf("unexpected quota error: %v", err)
		}
	}
	if c.Name() != Name || !c.Cloud() {
		t.Errorf("unexpected provider identity: %s cloud=%v", c.Name(), c.Cloud())
	}
}

func TestClosedClientTransmitsNothing(t *testing.T) {
	f := startFakeAdapter(t, nil, nil)
	c := newClient(t, f, testExpect())
	c.Close()

	if _, err := c.Estimate(testRequest()); err == nil {
		t.Error("a closed client produced an estimate")
	}
	if _, err := c.Infer(context.Background(), testRequest()); err == nil {
		t.Error("a closed client transmitted an order")
	}
	if conns, hellos, infers := f.counts(); conns != 1 || hellos != 1 || infers != 0 {
		t.Errorf("the closed client still talked to the adapter: %d %d %d", conns, hellos, infers)
	}
}

func TestNewValidatesItsConfiguration(t *testing.T) {
	dir, err := os.MkdirTemp("", "wc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	secretFile := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(dir, "short.secret")
	if err := os.WriteFile(short, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := map[string]Config{
		"no socket":    {SecretFile: secretFile, Expect: testExpect()},
		"no secret":    {SocketPath: filepath.Join(dir, "a.sock"), Expect: testExpect()},
		"short secret": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: short, Expect: testExpect()},
		"missing secret": {
			SocketPath: filepath.Join(dir, "a.sock"),
			SecretFile: filepath.Join(dir, "missing"),
			Expect:     testExpect(),
		},
		"no model": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: secretFile, Expect: Expect{
			ModelID: "id", Effort: "medium", MaxOutputTokens: 1, CreditBoundNano: 1,
			CLISHA256: strings.Repeat("a", 64), SettingsSHA256: strings.Repeat("b", 64),
		}},
		"no effort": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: secretFile, Expect: Expect{
			Model: "m", ModelID: "id", MaxOutputTokens: 1, CreditBoundNano: 1,
			CLISHA256: strings.Repeat("a", 64), SettingsSHA256: strings.Repeat("b", 64),
		}},
		"no output limit": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: secretFile, Expect: Expect{
			Model: "m", ModelID: "id", Effort: "medium", CreditBoundNano: 1,
			CLISHA256: strings.Repeat("a", 64), SettingsSHA256: strings.Repeat("b", 64),
		}},
		"no credit bound": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: secretFile, Expect: Expect{
			Model: "m", ModelID: "id", Effort: "medium", MaxOutputTokens: 1,
			CLISHA256: strings.Repeat("a", 64), SettingsSHA256: strings.Repeat("b", 64),
		}},
		"short digest": {SocketPath: filepath.Join(dir, "a.sock"), SecretFile: secretFile, Expect: Expect{
			Model: "m", ModelID: "id", Effort: "medium", MaxOutputTokens: 1, CreditBoundNano: 1,
			CLISHA256: "abc", SettingsSHA256: strings.Repeat("b", 64),
		}},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := New(cfg); err == nil {
				t.Error("an incomplete configuration was accepted")
			}
		})
	}
}

// The secret never appears in an error message.
func TestErrorsNeverCarryTheSecret(t *testing.T) {
	f := startFakeAdapter(t, func(int) qoderapi.Hello {
		h := testHello()
		h.Model = "other-model"
		return h
	}, nil)

	_, err := New(Config{
		SocketPath:     f.socket,
		SecretFile:     f.secretFile,
		DialTimeout:    time.Second,
		RequestTimeout: time.Second,
		Expect:         testExpect(),
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), testSecret) {
		t.Errorf("the error carries the secret: %v", err)
	}
}

// A body that is not an answer must not be interpreted as one.
func TestClientSendsExactlyOneOrderPerConnection(t *testing.T) {
	f := startFakeAdapter(t, nil, nil)
	c := newClient(t, f, testExpect())

	for i := 0; i < 3; i++ {
		req := testRequest()
		req.RequestID = "req-" + string(rune('a'+i))
		if _, err := c.Infer(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	conns, hellos, infers := f.counts()
	if infers != 3 {
		t.Errorf("orders = %d", infers)
	}
	if conns != hellos+infers {
		t.Errorf("connections = %d, handshakes = %d, orders = %d", conns, hellos, infers)
	}
}

// syncBuffer collects log output that a server writes from its own goroutine.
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
