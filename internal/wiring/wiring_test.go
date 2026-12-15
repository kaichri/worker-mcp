package wiring_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"worker-mcp/internal/adapter"
	"worker-mcp/internal/config"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/qoderclient"
	"worker-mcp/internal/qoderapi"
	"worker-mcp/internal/wiring"
)

const wiringSecret = "0123456789abcdef0123456789abcdef"

type quietRuntime struct {
	mu     sync.Mutex
	closed bool
}

func (r *quietRuntime) Name() string { return qoderclient.Name }

func (r *quietRuntime) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{}, nil
}

func (r *quietRuntime) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, nil
}

func (r *quietRuntime) Close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
}

func (r *quietRuntime) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	credits := int64(250_000_000)
	return provider.Result{
		Content:     "Antwort",
		ActualModel: "qoder-model",
		Usage: provider.Usage{
			Credits: &provider.CreditUsage{Amount: &credits, Source: "adapter", Rounds: 1},
		},
	}, nil
}

// startAdapter serves the real adapter protocol with a stub runtime, so a
// genuine verified qoder client can be built without the pinned CLI runtime.
func startAdapter(t *testing.T, model string) (socket, secretFile string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "wiring")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket = filepath.Join(dir, "adapter.sock")
	secretFile = filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte(wiringSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := adapter.New(adapter.Config{
		SocketPath:   socket,
		SecretFile:   secretFile,
		MaxTimeoutMS: 5_000,
		Hello: qoderapi.Hello{
			Provider:        qoderclient.Name,
			Model:           model,
			ModelID:         model + "-id",
			Effort:          "medium",
			Efforts:         []string{"low", "medium", "high"},
			MaxOutputTokens: 4096,
			CreditBoundNano: 500_000_000,
			CLISHA256:       strings.Repeat("a", 64),
			SettingsSHA256:  strings.Repeat("b", 64),
		},
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
	}, &quietRuntime{})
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

func wiringConfig(socket, secretFile, model string, requestTimeout time.Duration) config.Config {
	return config.Config{
		RoutesMode: true,
		Routes: []config.Route{{
			Name: "q", Kind: config.RouteKindQoder, Enabled: true, Pool: true,
			Quality: policy.QualityStandard, Model: model,
			Qoder: qoderclient.Config{
				SocketPath: socket, SecretFile: secretFile,
				DialTimeout: time.Second, RequestTimeout: requestTimeout,
				Expect: qoderclient.Expect{
					Model: model, ModelID: model + "-id", Effort: "medium",
					MaxOutputTokens: 4096, CreditBoundNano: 500_000_000,
					CLISHA256:      strings.Repeat("a", 64),
					SettingsSHA256: strings.Repeat("b", 64),
				},
			},
		}},
		Profile: policy.Profile{Name: "default", Quality: policy.QualityStandard, DefaultOutputTokens: 256},
	}
}

// TestBuildReusesVerifiedQoderClientWithoutReconnect verifies the hot-reload
// contract: an unchanged qoder identity keeps the connected, verified client
// in service (no second handshake), a purely dynamic change reuses it as
// well, and only an identity change builds a new client.
func TestBuildReusesVerifiedQoderClientWithoutReconnect(t *testing.T) {
	socket, secretFile := startAdapter(t, "qoder-model")
	cfg := wiringConfig(socket, secretFile, "qoder-model", 5*time.Second)
	first, err := qoderclient.New(cfg.Routes[0].Qoder)
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	defer first.Close()
	reuse := map[string]provider.Provider{"q": first}

	routes, _, err := wiring.Build(cfg, reuse)
	if err != nil {
		t.Fatal(err)
	}
	if routes[0].Provider != provider.Provider(first) {
		t.Fatal("unchanged identity did not reuse the connected client")
	}

	// A dynamic timeout change stays on the same verified session.
	dynamic := wiringConfig(socket, secretFile, "qoder-model", 4*time.Second)
	routes, _, err = wiring.Build(dynamic, reuse)
	if err != nil {
		t.Fatal(err)
	}
	if routes[0].Provider != provider.Provider(first) {
		t.Fatal("dynamic change rebuilt the connected client")
	}

	// An identity change must not smuggle the old session into a new route:
	// a second adapter with the other identity backs the rebuilt client.
	otherSocket, otherSecret := startAdapter(t, "other-model")
	renamed := wiringConfig(otherSocket, otherSecret, "other-model", 5*time.Second)
	routes, _, err = wiring.Build(renamed, reuse)
	if err != nil {
		t.Fatal(err)
	}
	if routes[0].Provider == provider.Provider(first) {
		t.Fatal("identity change reused the connected client")
	}
	client, ok := routes[0].Provider.(*qoderclient.Client)
	if !ok || client.Snapshot().Expect.Model != "other-model" {
		t.Fatalf("rebuilt client has wrong identity: %T", routes[0].Provider)
	}
	client.Close()

	// The reused client still serves orders against the same adapter.
	if _, err := first.Infer(context.Background(), provider.Request{
		Task: "probe", RequestID: "wiring-probe-1", Format: "text", MaxOutputTokens: 256,
	}); err != nil {
		t.Fatalf("reused client no longer serves orders: %v", err)
	}
}
