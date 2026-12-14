package qoderclient

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/adapter"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

// stubRuntime stands in for the pinned Qoder runtime inside the adapter.
type stubRuntime struct {
	mu     sync.Mutex
	calls  []provider.Request
	closed bool
	infer  func(ctx context.Context, req provider.Request) (provider.Result, error)
}

func (s *stubRuntime) Name() string { return Name }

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
	infer := s.infer
	s.mu.Unlock()
	if infer != nil {
		return infer(ctx, req)
	}
	credits := int64(250_000_000)
	return provider.Result{
		Content:     "die Antwort",
		ActualModel: "qoder-model",
		Usage: provider.Usage{
			Credits: &provider.CreditUsage{Amount: &credits, Source: "adapter", Rounds: 1},
		},
	}, nil
}

func (s *stubRuntime) recorded() []provider.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]provider.Request(nil), s.calls...)
}

// startRealAdapter runs the adapter server of the isolation container with a
// stub runtime, so that both sides of the contract are exercised together.
func startRealAdapter(t *testing.T, rt adapter.Runtime) (socket, secretFile string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "wi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket = filepath.Join(dir, "adapter.sock")
	secretFile = filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := adapter.New(adapter.Config{
		SocketPath:   socket,
		SecretFile:   secretFile,
		MaxTimeoutMS: 5_000,
		Hello: qoderapi.Hello{
			Provider:        Name,
			Model:           testExpect().Model,
			ModelID:         testExpect().ModelID,
			Effort:          testExpect().Effort,
			Efforts:         []string{"low", "medium", "high"},
			MaxOutputTokens: testExpect().MaxOutputTokens,
			CreditBoundNano: testExpect().CreditBoundNano,
			CLISHA256:       testExpect().CLISHA256,
			SettingsSHA256:  testExpect().SettingsSHA256,
		},
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}, rt)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	return socket, secretFile
}

func newRealClient(t *testing.T, socket, secretFile string) *Client {
	t.Helper()
	c, err := New(Config{
		SocketPath:     socket,
		SecretFile:     secretFile,
		DialTimeout:    time.Second,
		RequestTimeout: 5 * time.Second,
		Expect:         testExpect(),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func TestClientAndAdapterInteroperate(t *testing.T) {
	rt := &stubRuntime{}
	socket, secretFile := startRealAdapter(t, rt)
	c := newRealClient(t, socket, secretFile)

	res, err := c.Infer(context.Background(), testRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "die Antwort" || res.ActualModel != "qoder-model" {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.Usage.Credits == nil || res.Usage.Credits.Amount == nil ||
		*res.Usage.Credits.Amount != 250_000_000 {
		t.Errorf("unexpected credit usage: %+v", res.Usage.Credits)
	}
	calls := rt.recorded()
	if len(calls) != 1 {
		t.Fatalf("runtime calls = %d", len(calls))
	}
	if calls[0].Task != testRequest().Task || calls[0].Context != testRequest().Context ||
		calls[0].RequestID != testRequest().RequestID {
		t.Errorf("the order changed on the way: %+v", calls[0])
	}
}

// The duplicate barrier of the adapter survives the client. A second order with
// the same id is refused and never reaches the runtime.
func TestDuplicateOrderIsRefusedAcrossTheControlChannel(t *testing.T) {
	rt := &stubRuntime{}
	socket, secretFile := startRealAdapter(t, rt)
	c := newRealClient(t, socket, secretFile)

	if _, err := c.Infer(context.Background(), testRequest()); err != nil {
		t.Fatal(err)
	}
	_, err := c.Infer(context.Background(), testRequest())
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("unexpected error: %v", err)
	}
	if perr.Code != provider.CodeDuplicateRequest || !perr.Sent {
		t.Errorf("unexpected failure: %+v", perr)
	}
	if len(rt.recorded()) != 1 {
		t.Errorf("the duplicate reached the runtime: %d calls", len(rt.recorded()))
	}
}

// A runtime failure that was never transmitted releases the id, so the caller
// may send the same order again. A failure that may have been transmitted keeps
// the id reserved.
func TestRetryRulesAcrossTheControlChannel(t *testing.T) {
	t.Run("unsent", func(t *testing.T) {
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
				return provider.Result{Content: "die Antwort"}, nil
			},
		}
		socket, secretFile := startRealAdapter(t, rt)
		c := newRealClient(t, socket, secretFile)

		if _, err := c.Infer(context.Background(), testRequest()); err == nil {
			t.Fatal("expected a failure")
		}
		if _, err := c.Infer(context.Background(), testRequest()); err != nil {
			t.Errorf("the same id was not usable after an unsent order: %v", err)
		}
		if len(rt.recorded()) != 2 {
			t.Errorf("runtime calls = %d", len(rt.recorded()))
		}
	})

	t.Run("possibly sent", func(t *testing.T) {
		rt := &stubRuntime{
			infer: func(context.Context, provider.Request) (provider.Result, error) {
				return provider.Result{}, &provider.Error{
					Code: provider.CodeTimeout, Scope: "process", Sent: true,
					Detail: "process did not answer in time",
				}
			},
		}
		socket, secretFile := startRealAdapter(t, rt)
		c := newRealClient(t, socket, secretFile)

		if _, err := c.Infer(context.Background(), testRequest()); err == nil {
			t.Fatal("expected a failure")
		}
		_, err := c.Infer(context.Background(), testRequest())
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Code != provider.CodeDuplicateRequest {
			t.Fatalf("a possibly sent order was repeatable: %v", err)
		}
		if len(rt.recorded()) != 1 {
			t.Errorf("the second order reached the runtime: %d calls", len(rt.recorded()))
		}
	})
}

// The adapter keeps the order text out of its log even when the client sends it.
func TestOrderTextNeverReachesTheAdapterLog(t *testing.T) {
	logs := &syncBuffer{}
	rt := &stubRuntime{}

	dir, err := os.MkdirTemp("", "wi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "adapter.sock")
	secretFile := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := adapter.New(adapter.Config{
		SocketPath:   socket,
		SecretFile:   secretFile,
		MaxTimeoutMS: 5_000,
		Hello: qoderapi.Hello{
			Provider:        Name,
			Model:           testExpect().Model,
			ModelID:         testExpect().ModelID,
			Effort:          testExpect().Effort,
			Efforts:         []string{testExpect().Effort},
			MaxOutputTokens: testExpect().MaxOutputTokens,
			CreditBoundNano: testExpect().CreditBoundNano,
			CLISHA256:       testExpect().CLISHA256,
			SettingsSHA256:  testExpect().SettingsSHA256,
		},
		Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}, rt)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	c := newRealClient(t, socket, secretFile)
	req := testRequest()
	req.Task = "GEHEIMER-AUFTRAG"
	req.Context = "GEHEIMER-KONTEXT"
	if _, err := c.Infer(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	out := logs.String()
	for _, secret := range []string{"GEHEIMER-AUFTRAG", "GEHEIMER-KONTEXT", "die Antwort", testSecret} {
		if strings.Contains(out, secret) {
			t.Errorf("the adapter log contains %q: %s", secret, out)
		}
	}
}
