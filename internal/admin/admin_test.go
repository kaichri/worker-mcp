package admin

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/qoderapi"
	"worker-mcp/internal/wiring"
)

// testEnv is a fixed environment with one local mock route.
func testEnv(extra map[string]string) func(string) string {
	base := map[string]string{
		"WORKER_PROVIDER":          "mock",
		"WORKER_MOCK_CONTENT":      "ok",
		"WORKER_PROFILE_NAME":      "default",
		"WORKER_MAX_OUTPUT_TOKENS": "2048",
		"WORKER_REQUEST_LIMIT_USD": "0.05",
		"WORKER_MONTH_LIMIT_USD":   "5",
		"WORKER_LISTEN_ADDR":       "127.0.0.1:0",
		"WORKER_HEALTH_ADDR":       "127.0.0.1:0",
	}
	// The global profile quality is a single-provider field. In routes mode it
	// is refused, so the shared base environment must not inject it there.
	if strings.TrimSpace(extra["WORKER_ROUTES"]) == "" {
		base["WORKER_PROFILE_QUALITY"] = "standard"
	}
	for k, v := range extra {
		base[k] = v
	}
	return func(key string) string { return base[key] }
}

// testTokens is the inline token entry of the harness; the token is "t".
var testTokens = "codex|" + testHash + "|worker:execute|2099-01-01T00:00:00Z"

// testHash is the hash of the fixed test token "t".
var testHash = auth.HashToken("t")

// harness is one running admin service over a mock configuration.
type harness struct {
	t       *testing.T
	service *Service
	file    string
	env     map[string]string
	db      *ledger.Ledger
	exec    *execute.Service
	pl      *pool.Pool
}

func newHarness(t *testing.T, env map[string]string) *harness {
	t.Helper()
	env["WORKER_TOKENS"] = testTokens
	get := testEnv(env)
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = filepath.Join(t.TempDir(), "overrides.json")
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatal(err)
	}
	cfg = startup.Config
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name})
	if err != nil {
		t.Fatal(err)
	}
	db, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc, err := execute.New(execute.Config{
		Ledger: db, Selector: pl, Profiles: profiles, DefaultProfile: cfg.Profile.Name,
		Limits: cfg.Limits, MonthLimitNano: cfg.MonthLimitNano,
	})
	if err != nil {
		t.Fatal(err)
	}
	poolCtx, poolCancel := context.WithCancel(context.Background())
	t.Cleanup(poolCancel)
	go pl.Run(poolCtx)
	adminSvc, err := New(Config{
		BaseEnv: get, Effective: cfg, Startup: startup, Execute: svc, Ledger: db,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		RootCtx: context.Background(), Version: "test",
	}, pl, poolCancel)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, service: adminSvc, file: cfg.ConfigFile, env: env, db: db, exec: svc, pl: pl}
}

func (h *harness) apply(patch map[string]string, release string) (*UpdateResponse, error) {
	h.t.Helper()
	kind := "provider_update"
	for key := range patch {
		if !strings.HasPrefix(key, "WORKER_ROUTE_") {
			kind = "config_update"
			break
		}
	}
	return h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind: kind, Patch: patch, Release: release,
	})
}

func TestApplyDynamicGlobalField(t *testing.T) {
	h := newHarness(t, map[string]string{})
	resp, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, "")
	if err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if resp.Revision != 1 || len(resp.Applied) != 1 {
		t.Fatalf("revision %d applied %v", resp.Revision, resp.Applied)
	}
	if got := h.service.effective.Profile.Quality; got != "high" {
		t.Fatalf("profile quality = %q, want high", got)
	}
	// The override survived in the file.
	raw, err := os.ReadFile(h.file)
	if err != nil {
		t.Fatal(err)
	}
	var file overrideFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if file.Overrides["WORKER_PROFILE_QUALITY"] != "high" || file.Revision != 1 || file.UpdatedBy != "tester" {
		t.Fatalf("file state %+v", file)
	}
	// The audit event is in the ledger.
	ctx := context.Background()
	events, err := h.db.Events(ctx, "", nil, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	var applied, started int
	for _, e := range events {
		switch e.Kind {
		case ledger.EventConfigApplied:
			applied++
			if !strings.Contains(e.Detail, "WORKER_PROFILE_QUALITY") {
				t.Fatalf("audit detail %q", e.Detail)
			}
			if !strings.Contains(e.Detail, `"committed":true`) || !strings.Contains(e.Detail, `"completed":true`) {
				t.Fatalf("committed audit detail %q", e.Detail)
			}
		case ledger.EventConfigApplyStarted:
			started++
		}
	}
	if applied != 1 || started != 1 {
		t.Fatalf("events: config_apply_started=%d config_applied=%d, want 1 and 1 (%+v)", started, applied, events)
	}
}

func TestApplyRefusesRestartRequiredAndUnknownKeys(t *testing.T) {
	h := newHarness(t, map[string]string{})
	for _, key := range []string{"WORKER_QODER_BASE_URL", "WORKER_NOT_A_FIELD", "WORKER_ROUTE_GHOST_MODELS"} {
		_, err := h.apply(map[string]string{key: "x"}, "")
		if err == nil {
			t.Fatalf("%s accepted", key)
		}
		uerr, ok := err.(*UpdateError)
		if !ok {
			t.Fatalf("%s: wrong error type %T", key, err)
		}
		want := CodeRestartRequired
		if strings.Contains(key, "NOT_A_FIELD") || strings.Contains(key, "GHOST") {
			want = CodeInvalidField
		}
		if uerr.Code != want {
			t.Fatalf("%s: code %s, want %s", key, uerr.Code, want)
		}
	}
	if h.service.revision != 0 {
		t.Fatalf("revision moved to %d on refusals", h.service.revision)
	}
}

func TestApplyCostRaiseNeedsRelease(t *testing.T) {
	h := newHarness(t, map[string]string{})
	_, err := h.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "10"}, "")
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeReleaseRequired {
		t.Fatalf("err = %v, want %s", err, CodeReleaseRequired)
	}
	if len(uerr.Gated) == 0 || !strings.Contains(uerr.Gated[0], "5") {
		t.Fatalf("gated = %v", uerr.Gated)
	}
	// With the release the raise applies.
	resp, err := h.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "10"}, "Betreiber-Freigabe 2026-12-14")
	if err != nil {
		t.Fatalf("apply with release failed: %v", err)
	}
	if got := h.service.effective.MonthLimitNano; got != 10_000_000_000 {
		t.Fatalf("month limit nano = %d", got)
	}
	if resp.Changes["WORKER_MONTH_LIMIT_USD"] == "" {
		t.Fatal("missing change record")
	}
	// A whitespace-only release note is not a release: the gate stays closed.
	h2 := newHarness(t, map[string]string{})
	wsErr := func() error {
		_, err := h2.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "10"}, "   \t\n  ")
		return err
	}()
	if wsErr == nil {
		t.Fatal("a whitespace-only release note passed the gate")
	}
	uerr2, ok := wsErr.(*UpdateError)
	if !ok || uerr2.Code != CodeReleaseRequired {
		t.Fatalf("err = %v, want %s", wsErr, CodeReleaseRequired)
	}
	// Surrounding whitespace is trimmed before the audit record is written.
	if _, err := h2.apply(map[string]string{"WORKER_MONTH_LIMIT_USD": "10"}, "  Freigabe vom Betreiber  "); err != nil {
		t.Fatalf("apply with padded release failed: %v", err)
	}
	events, err := h2.db.Events(context.Background(), ledger.EventConfigApplied, nil, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || !strings.Contains(events[0].Detail, `"operator_release":"Freigabe vom Betreiber"`) ||
		strings.Contains(events[0].Detail, "Freigabe  ") {
		t.Fatalf("audit detail = %q", events[0].Detail)
	}
}

func TestApplyInvalidValueLeavesStateUntouched(t *testing.T) {
	h := newHarness(t, map[string]string{})
	_, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "notanumber"}, "")
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeInvalidConfig {
		t.Fatalf("err = %v", err)
	}
	if h.service.revision != 0 || h.service.effective.Limits.MaxOutputTokens != 2048 {
		t.Fatal("state changed despite the refused patch")
	}
}

func TestApplyEmptyValueRemovesOverride(t *testing.T) {
	h := newHarness(t, map[string]string{})
	if _, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "high"}, ""); err != nil {
		t.Fatal(err)
	}
	// An empty value deletes the override, the environment value wins again.
	if _, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": ""}, ""); err != nil {
		t.Fatalf("removal failed: %v", err)
	}
	if got := h.service.effective.Profile.Quality; got != "standard" {
		t.Fatalf("quality = %q, want the environment value standard", got)
	}
	raw, _ := os.ReadFile(h.file)
	var file overrideFile
	_ = json.Unmarshal(raw, &file)
	if _, present := file.Overrides["WORKER_PROFILE_QUALITY"]; present {
		t.Fatal("override not removed from the file")
	}
}

func TestOverridesResumeAfterRestart(t *testing.T) {
	h := newHarness(t, map[string]string{})
	if _, err := h.apply(map[string]string{"WORKER_PROFILE_QUALITY": "low"}, ""); err != nil {
		t.Fatal(err)
	}
	// A fresh service over the same environment and the same file resumes the
	// persisted quality: LoadStartup applies the override before the pool is
	// built, exactly as the server start does.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = h.file
	startup, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatal(err)
	}
	cfg = startup.Config
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name})
	if err != nil {
		t.Fatal(err)
	}
	db, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, err := execute.New(execute.Config{
		Ledger: db, Selector: pl, Profiles: profiles, DefaultProfile: cfg.Profile.Name,
		Limits: cfg.Limits, MonthLimitNano: cfg.MonthLimitNano,
	})
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := New(Config{
		BaseEnv: get, Effective: cfg, Startup: startup, Execute: svc, Ledger: db,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return map[pool.BlockKey]string{}, nil
		},
		RootCtx: context.Background(), Version: "test",
	}, pl, nil)
	if err != nil {
		t.Fatalf("resume failed: %v", err)
	}
	if got := fresh.effective.Profile.Quality; got != "low" {
		t.Fatalf("resumed quality = %q, want low", got)
	}
	if fresh.revision != 1 {
		t.Fatalf("resumed revision = %d", fresh.revision)
	}
}

func TestStatusAndProvidersAndConfig(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()
	status, err := h.service.Status(ctx, StatusRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if status.Version != "test" || status.Profile != "default" || len(status.Routes) != 1 {
		t.Fatalf("status %+v", status)
	}
	if status.Month == nil || status.Month.Orders != 0 {
		t.Fatalf("month %+v", status.Month)
	}
	providers := h.service.Providers()
	if len(providers) != 1 || providers[0].Provider != "mock" {
		t.Fatalf("providers %+v", providers)
	}
	if providers[0].Capabilities == nil || len(providers[0].Capabilities.Unknown) == 0 {
		t.Fatal("capability view incomplete")
	}
	view := h.service.ConfigGet()
	if view.Revision != 0 || view.Profile.Name != "default" {
		t.Fatalf("config view %+v", view)
	}
	// Suitability evaluation answers without dispatching anything. The
	// single-provider profile is pinned to its route and evaluated with the
	// same eligibility filters as the selection and execute paths: a quality
	// floor above the route quality makes it ineligible, a floor it meets
	// selects it.
	suit, err := h.service.Status(ctx, StatusRequest{Order: &StatusOrder{MinQuality: "high"}})
	if err != nil {
		t.Fatal(err)
	}
	if suit.Order == nil || len(suit.Order.Routes) != 1 {
		t.Fatalf("suitability %+v", suit.Order)
	}
	if suit.Order.Routes[0].Selected || suit.Order.Routes[0].Eligible {
		t.Fatalf("pinned route below the quality floor must be ineligible: %+v", suit.Order.Routes[0])
	}
	if !reasonHas(suit.Order.Routes[0].Reasons, "quality") {
		t.Fatalf("pinned route reasons = %v, want quality", suit.Order.Routes[0].Reasons)
	}
	suit, err = h.service.Status(ctx, StatusRequest{Order: &StatusOrder{MinQuality: "standard"}})
	if err != nil {
		t.Fatal(err)
	}
	if suit.Order == nil || len(suit.Order.Routes) != 1 {
		t.Fatalf("suitability %+v", suit.Order)
	}
	if !suit.Order.Routes[0].Selected || !suit.Order.Routes[0].Eligible {
		t.Fatalf("pinned route meeting the filters must be selected and eligible: %+v", suit.Order.Routes[0])
	}
	if len(suit.Order.Routes[0].Reasons) != 0 {
		t.Fatalf("pinned route must have no reasons: %v", suit.Order.Routes[0].Reasons)
	}
}

func TestHistoryAndUsageRead(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()
	stats, err := h.service.Usage(ctx, UsageRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Orders != 0 {
		t.Fatalf("usage %+v", stats)
	}
	orders, err := h.service.History(ctx, HistoryRequest{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 0 {
		t.Fatalf("history %+v", orders)
	}
}

// qoderFakeAdapter is a minimal qoder adapter: a unix-socket HTTP server that
// answers the hello handshake with the pinned identity.
type qoderFakeAdapter struct {
	ln net.Listener
}

func (f *qoderFakeAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != qoderapi.HelloPath || r.Method != http.MethodGet {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(qoderapi.Hello{
		ProtocolVersion: qoderapi.ProtocolVersion, Provider: "qoder",
		Model: "qoder-model", ModelID: "qoder-model-1", Effort: "low",
		Efforts: []string{"low", "high"}, MaxOutputTokens: 2048, CLISHA256: strings.Repeat("a", 64),
		SettingsSHA256: strings.Repeat("b", 64), CreditBoundNano: 100_000_000_000,
	})
}

func startQoderFake(t *testing.T) (socket, secret string) {
	t.Helper()
	dir := t.TempDir()
	socket = filepath.Join(dir, "adapter.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: &qoderFakeAdapter{ln: ln}}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	secret = filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secret, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	return socket, secret
}

// TestApplyQoderRetuneRunsAfterCommit covers the ordering of the qoder retune:
// a failed persistence leaves the reused client with its old dynamic fields,
// and a committed apply retunes it to the new values.
func TestApplyQoderRetuneRunsAfterCommit(t *testing.T) {
	socket, secret := startQoderFake(t)
	env := map[string]string{
		"WORKER_ROUTES":                            "qt",
		"WORKER_ROUTE_QT_KIND":                     "qoder",
		"WORKER_ROUTE_QT_ENABLED":                  "true",
		"WORKER_ROUTE_QT_QODER_SOCKET":             socket,
		"WORKER_ROUTE_QT_QODER_SECRET_FILE":        secret,
		"WORKER_ROUTE_QT_QODER_MODEL":              "qoder-model",
		"WORKER_ROUTE_QT_QODER_MODEL_ID":           "qoder-model-1",
		"WORKER_ROUTE_QT_QODER_EFFORT":             "low",
		"WORKER_ROUTE_QT_QODER_CLI_SHA256":         strings.Repeat("a", 64),
		"WORKER_ROUTE_QT_QODER_SETTINGS_SHA256":    strings.Repeat("b", 64),
		"WORKER_ROUTE_QT_QODER_CREDIT_BOUND":       "100",
		"WORKER_ROUTE_QT_QODER_REQUEST_TIMEOUT_MS": "5000",
		"WORKER_MAX_TIMEOUT_MS":                    "10000",
		"WORKER_DEFAULT_TIMEOUT_MS":                "5000",
		"WORKER_TOKENS":                            testTokens,
		"WORKER_REQUEST_LIMIT_CREDITS":             "1000",
		"WORKER_MONTH_LIMIT_CREDITS":               "10000",
	}
	build := func() *Service {
		t.Helper()
		get := testEnv(env)
		cfg, err := config.Load(get)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConfigFile = filepath.Join(t.TempDir(), "overrides.json")
		routes, profiles, err := wiring.Build(cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name})
		if err != nil {
			t.Fatal(err)
		}
		db, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		svc, err := execute.New(execute.Config{
			Ledger: db, Selector: pl, Profiles: profiles, DefaultProfile: cfg.Profile.Name,
			Limits: cfg.Limits, MonthLimitNano: cfg.MonthLimitNano,
		})
		if err != nil {
			t.Fatal(err)
		}
		poolCtx, poolCancel := context.WithCancel(context.Background())
		t.Cleanup(poolCancel)
		go pl.Run(poolCtx)
		adminSvc, err := New(Config{
			BaseEnv: get, Effective: cfg, Execute: svc, Ledger: db,
			Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
				return map[pool.BlockKey]string{}, nil
			},
			RootCtx: context.Background(), Version: "test",
		}, pl, poolCancel)
		if err != nil {
			t.Fatal(err)
		}
		return adminSvc
	}

	// The committed apply retunes the reused client to the new timeout.
	svc := build()
	client, ok := svc.reuse["qt"].(*qoderClient)
	if !ok || client == nil {
		t.Fatalf("route qt has no reused qoder client: %T", svc.reuse["qt"])
	}
	if _, err := svc.Apply(context.Background(), "tester", UpdateRequest{
		Kind:    "provider_update",
		Patch:   map[string]string{"WORKER_ROUTE_QT_QODER_REQUEST_TIMEOUT_MS": "6000"},
		Release: "",
	}); err != nil {
		t.Fatalf("retuning apply failed: %v", err)
	}
	if got := client.Snapshot().RequestTimeout.Milliseconds(); got != 6000 {
		t.Fatalf("committed retune did not apply: %d ms", got)
	}

	// The failed persistence aborts the apply before any retune: the reused
	// client keeps its old dynamic fields. The file store is pointed at a
	// directory after startup, so the save fails while the apply is running.
	broken := build()
	brokenDir := filepath.Join(t.TempDir(), "broken-overrides")
	if err := os.Mkdir(brokenDir, 0o700); err != nil {
		t.Fatal(err)
	}
	broken.file = newFileStore(brokenDir)
	client2, ok := broken.reuse["qt"].(*qoderClient)
	if !ok || client2 == nil {
		t.Fatalf("route qt has no reused qoder client: %T", broken.reuse["qt"])
	}
	_, err := broken.Apply(context.Background(), "tester", UpdateRequest{
		Kind:  "provider_update",
		Patch: map[string]string{"WORKER_ROUTE_QT_QODER_REQUEST_TIMEOUT_MS": "7000"},
	})
	uerr, ok := err.(*UpdateError)
	if !ok || uerr.Code != CodeUnavailable {
		t.Fatalf("err = %v, want %s", err, CodeUnavailable)
	}
	if got := client2.Snapshot().RequestTimeout.Milliseconds(); got != 5000 {
		t.Fatalf("a failed apply retuned the running client: %d ms", got)
	}
}
