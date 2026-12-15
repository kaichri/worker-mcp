package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/local"
	"worker-mcp/internal/wiring"
)

func TestRunTokenProducesMatchingEntry(t *testing.T) {
	var out bytes.Buffer
	if err := runToken([]string{"codex", "24", auth.ScopeExecute + "," + auth.ScopeRead}, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("unexpected output: %q", out.String())
	}
	token := strings.TrimPrefix(lines[0], "token=")
	entry := strings.TrimPrefix(lines[1], "entry=")
	if token == "" || token == lines[0] {
		t.Fatalf("token line malformed: %q", lines[0])
	}
	parsed, err := auth.ParseEntry(entry)
	if err != nil {
		t.Fatalf("entry malformed: %v", err)
	}
	if parsed.Client != "codex" || parsed.Hash != auth.HashToken(token) {
		t.Errorf("entry does not match the token: %+v", parsed)
	}
	if len(parsed.Scopes) != 2 || !parsed.ExpiresAt.After(time.Now()) {
		t.Errorf("unexpected scopes or expiry: %+v", parsed)
	}
	if strings.Contains(out.String(), parsed.Hash+token) {
		t.Error("output mixes token and hash in one field")
	}
}

func TestRunTokenRejectsBadArguments(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"codex", "0"}, {"codex", "abc"}, {""}, {"codex", "24", "  "}} {
		if err := runToken(args, &out); err == nil {
			t.Errorf("arguments %v were accepted", args)
		}
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	if err := run([]string{"deploy"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("unknown command was accepted")
	}
}

func TestRunVersionPrintsAVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Error("version output is empty")
	}
}

func TestHealthcheckCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("WORKER_HEALTH_URL", srv.URL+"/ready")
	if err := run([]string{"healthcheck"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Errorf("healthcheck failed: %v", err)
	}

	t.Setenv("WORKER_HEALTH_URL", "http://127.0.0.1:1/ready")
	if err := run([]string{"healthcheck"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("healthcheck accepted an unreachable service")
	}
}

// closingProvider stands in for a route whose process is terminated by the
// shutdown while an order has already been sent.
type closingProvider struct {
	closed chan struct{}
	once   sync.Once
}

func (p *closingProvider) Name() string { return "mock" }
func (p *closingProvider) Cloud() bool  { return true }

func (p *closingProvider) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{ExpectedNanoUSD: 1_000_000, BoundNanoUSD: 1_000_000, Verified: true, Basis: "test"}, nil
}

func (p *closingProvider) Quota(context.Context) (provider.QuotaState, error) {
	remaining := int64(5_000_000)
	return provider.QuotaState{Verified: true, RemainingNano: &remaining}, nil
}

func (p *closingProvider) Infer(context.Context, provider.Request) (provider.Result, error) {
	<-p.closed
	time.Sleep(200 * time.Millisecond)
	return provider.Result{}, &provider.Error{
		Code: provider.CodeUnavailable, Scope: "process", Sent: true, Detail: "process terminated"}
}

func (p *closingProvider) Close() { p.once.Do(func() { close(p.closed) }) }

func attemptState(t *testing.T, side *sql.DB) string {
	t.Helper()
	var state string
	err := side.QueryRow(`SELECT state FROM attempts ORDER BY id DESC LIMIT 1`).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		// The order has not recorded its attempt yet. Polling continues.
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// Regression for L-4: an order that was already sent must still be settled
// when the provider is closed during the shutdown. Otherwise the deferred
// close of the ledger cuts off the settlement and the attempt stays open.
func TestFinishShutdownSettlesAnOrderThatWasAlreadySent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	prov := &closingProvider{closed: make(chan struct{})}
	pl, err := pool.New(pool.Config{
		Routes: []pool.Route{{
			Name: "default", Profile: "default", Pool: true,
			Quality: policy.QualityStandard, Model: "mock-model", Provider: prov,
		}},
		DefaultProfile: "default",
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := execute.New(execute.Config{
		Ledger:   db,
		Provider: prov,
		Profiles: map[string]policy.Profile{"default": {
			Name: "default", Quality: policy.QualityStandard, Cloud: true,
			Provider: "mock", Model: "mock-model", DefaultOutputTokens: 256,
		}},
		DefaultProfile: "default",
		Limits: policy.Limits{
			MaxTaskBytes: 2000, MaxContextBytes: 4000, MaxOutputTokens: 2048,
			DefaultTimeoutMS: 5000, MaxTimeoutMS: 10_000, RequestLimitNano: 5_000_000,
		},
		MonthLimitNano: 10_000_000,
		Logger:         logger,
	})
	if err != nil {
		t.Fatal(err)
	}

	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()

	done := make(chan execute.Response, 1)
	go func() {
		done <- svc.Execute(context.Background(), "codex",
			json.RawMessage(`{"request_id":"late-1","task":"t","cloud_allowed":true,"data_class":"synthetic"}`))
	}()

	deadline := time.Now().Add(5 * time.Second)
	for attemptState(t, side) != ledger.StateSent && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if state := attemptState(t, side); state != ledger.StateSent {
		t.Fatalf("the order was not sent: state %q", state)
	}

	finishShutdown(logger, svc, func() *pool.Pool { return pl })
	// main returns here, so the deferred close of the ledger follows at once.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	<-done

	if state := attemptState(t, side); state != ledger.StateHeld {
		t.Fatalf("the sent order was not settled before the ledger closed: state %q", state)
	}
}

// TestRoutedModeServesAnOrderEndToEnd covers the composed multi-route server:
// the route table becomes two local routes, the dynamic default profile
// selects the route that matches the quality of the order, and the ledger
// books the selected route.
func TestRoutedModeServesAnOrderEndToEnd(t *testing.T) {
	engineURLs := map[string]string{}
	var mu sync.Mutex
	var mayaDown atomic.Bool
	chats := map[string]int{}
	for _, name := range []string{"basalt", "maya"} {
		mux := http.NewServeMux()
		mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
			if name == "maya" && mayaDown.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"` + name + `-1","object":"model",` +
				`"meta":{"n_ctx":262144}}]}`))
		})
		mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			chats[name]++
			mu.Unlock()
			_, _ = w.Write([]byte(`{"model":"` + name + `-1","choices":[{"index":0,` +
				`"finish_reason":"stop","message":{"role":"assistant","content":"fertig"}}],` +
				`"usage":{"prompt_tokens":31,"completion_tokens":4}}`))
		})
		server := httptest.NewServer(mux)
		defer server.Close()
		engineURLs[name] = server.URL
	}

	cfg := config.Config{
		RoutesMode: true,
		Profile: policy.Profile{
			Name: "default", Quality: policy.QualityHigh, DefaultOutputTokens: 2048,
		},
		Routes: []config.Route{
			{
				Name: "basalt", Kind: config.RouteKindLocal, Enabled: true, Pool: true,
				Quality: policy.QualityStandard, Priority: 100, Model: "basalt-1",
				Local: local.Config{
					BaseURL: engineURLs["basalt"] + "/v1", Model: "basalt-1",
					ContextTokens: 262144, CallTimeout: 5 * time.Second, DialTimeout: time.Second,
					StopSemantics: local.StopDistinct,
				},
			},
			{
				Name: "maya", Kind: config.RouteKindLocal, Enabled: true, Pool: true,
				Quality: policy.QualityHigh, Priority: 10, Model: "maya-1",
				Local: local.Config{
					BaseURL: engineURLs["maya"] + "/v1", Model: "maya-1",
					ContextTokens: 262144, CallTimeout: 5 * time.Second, DialTimeout: time.Second,
					StopSemantics: local.StopDistinct,
				},
			},
		},
		Limits: policy.Limits{
			MaxTaskBytes: 2000, MaxContextBytes: 4000, MaxOutputTokens: 2048,
			DefaultTimeoutMS: 5000, MaxTimeoutMS: 10_000, RequestLimitNano: 5_000_000,
		},
		MonthLimitNano: 10_000_000,
	}
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 || len(profiles) != 3 {
		t.Fatalf("routes = %d, profiles = %d", len(routes), len(profiles))
	}
	db, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	routePool, err := pool.New(pool.Config{
		Routes: routes, DefaultProfile: cfg.Profile.Name,
		Probe: func(ctx context.Context, r pool.Route) (provider.QuotaState, error) {
			return r.Provider.Quota(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	routePool.ProbeAll(context.Background())
	svc, err := execute.New(execute.Config{
		Ledger:         db,
		Selector:       routePool,
		Profiles:       profiles,
		DefaultProfile: cfg.Profile.Name,
		Limits:         cfg.Limits,
		MonthLimitNano: cfg.MonthLimitNano,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"request_id":"e2e-1","task":"rechne","min_quality":"high","cloud_allowed":true,"data_class":"synthetic"}`)
	resp := svc.Execute(context.Background(), "codex", raw)
	if resp.IsError() {
		t.Fatalf("the routed order failed: %s", resp.JSON())
	}
	if resp.Provider != "local" || resp.Model != "maya-1" {
		t.Fatalf("the order did not reach the high quality route: %s", resp.JSON())
	}
	mu.Lock()
	if chats["maya"] != 1 || chats["basalt"] != 0 {
		t.Fatalf("chat counts = %v, want maya only", chats)
	}
	mu.Unlock()

	// The preferred route keeps serving while it is available.
	standard := json.RawMessage(`{"request_id":"e2e-2","task":"rechne","cloud_allowed":true,"data_class":"synthetic"}`)
	if resp := svc.Execute(context.Background(), "codex", standard); resp.IsError() ||
		resp.Model != "maya-1" {
		t.Fatalf("the standard order did not stay on the preferred route: %s", resp.JSON())
	}

	// When the preferred route fails its health probe, the pool falls over to
	// the remaining route without sending anything to the dead one.
	mayaDown.Store(true)
	routePool.ProbeAll(context.Background())
	failover := json.RawMessage(`{"request_id":"e2e-3","task":"rechne","cloud_allowed":true,"data_class":"synthetic"}`)
	if resp := svc.Execute(context.Background(), "codex", failover); resp.IsError() ||
		resp.Model != "basalt-1" {
		t.Fatalf("the order did not fail over to the remaining route: %s", resp.JSON())
	}
	mu.Lock()
	defer mu.Unlock()
	if chats["basalt"] != 1 || chats["maya"] != 2 {
		t.Fatalf("chat counts = %v", chats)
	}
}

// TestWriteDeadlineMarginFollowsTheCommittedTimeout keeps the listener wiring
// honest: the callback that a committed timeout change installs stores the
// committed maximum plus the settlement margin, exactly as the production
// wiring does.
func TestWriteDeadlineMarginFollowsTheCommittedTimeout(t *testing.T) {
	w := &writeDeadliner{}
	w.set(30 * time.Second)
	if got := time.Duration(w.marginNS.Load()); got != 30*time.Second+time.Minute {
		t.Fatalf("write margin = %v, want 1m30s", got)
	}
	w.set(180 * time.Second)
	if got := time.Duration(w.marginNS.Load()); got != 4*time.Minute {
		t.Fatalf("write margin after the change = %v, want 4m", got)
	}
}

// TestWriteDeadlineAdoptionAfterACommittedChange proves the mechanism the
// dynamic write deadline relies on: the middleware extends the write deadline
// per request from the atomic margin, so a response that outlives the current
// margin is cut and after a committed change a request on a new connection
// completes. The server-level deadline stays untouched in this probe; the
// stored margin is the only one, exactly as the per-request extension decides.
func TestWriteDeadlineAdoptionAfterACommittedChange(t *testing.T) {
	const slowResponse = 700 * time.Millisecond
	target := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(slowResponse)
		w.WriteHeader(http.StatusOK)
	})
	w := &writeDeadliner{}
	w.setMargin(100 * time.Millisecond)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: w.middleware(target)}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })

	// Under the short margin the slow response is cut.
	cut := &http.Client{Timeout: 5 * time.Second}
	if resp, err := cut.Get("http://" + listener.Addr().String() + "/"); err == nil {
		resp.Body.Close()
		t.Fatal("the slow response was not cut by the short write margin")
	}

	// The committed change raises the margin; a request on a new connection
	// completes.
	w.setMargin(5 * time.Second)
	fresh := &http.Client{Timeout: 5 * time.Second}
	resp, err := fresh.Get("http://" + listener.Addr().String() + "/")
	if err != nil {
		t.Fatalf("the slow response failed under the raised margin: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}
