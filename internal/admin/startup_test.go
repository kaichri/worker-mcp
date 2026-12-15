// Qualification of the Phase 5b review fixes: reactivation of disabled
// routes, the shared suitability derivation of status and precheck, the
// startup rejection of unknown stored keys, the concurrent-save refusal and
// the live order schema after a dynamic limit change.
package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/wiring"
)

func routeEnv(baseURL string) map[string]string {
	return map[string]string{
		"WORKER_TOKENS":                         testTokens,
		"WORKER_ROUTES":                         "basalt, slot",
		"WORKER_ROUTE_BASALT_KIND":              "local",
		"WORKER_ROUTE_BASALT_BASE_URL":          baseURL,
		"WORKER_ROUTE_BASALT_MODEL":             "basalt-1",
		"WORKER_ROUTE_BASALT_CONTEXT_TOKENS":    "262144",
		"WORKER_ROUTE_BASALT_MAX_OUTPUT_TOKENS": "2048",
		"WORKER_ROUTE_SLOT_KIND":                "local",
		"WORKER_ROUTE_SLOT_BASE_URL":            baseURL,
		"WORKER_ROUTE_SLOT_MODEL":               "slot-1",
		"WORKER_ROUTE_SLOT_CONTEXT_TOKENS":      "4096",
		"WORKER_ROUTE_SLOT_ENABLED":             "false",
	}
}

// TestDisabledRouteStaysReactivatable keeps the reactivation path: a disabled
// route stays a classified field of the running server, its ENABLED flag is
// dynamic, and after the enable the route is wired and poolable again.
func TestDisabledRouteStaysReactivatable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = w.Write([]byte(`{"data":[{"id":"basalt-1"},{"id":"slot-1"}]}`))
		}
	}))
	defer server.Close()

	env := routeEnv(server.URL + "/v1")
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
	if _, _, dyn, ok := classifyKey("WORKER_ROUTE_SLOT_ENABLED", cfg); !ok || !dyn {
		t.Fatalf("the disabled route field is not dynamic: ok=%v dynamic=%v", ok, dyn)
	}
	routes, profiles, err := wiring.Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range routes {
		if r.Name == "slot" {
			t.Fatalf("a disabled route was wired: %+v", r)
		}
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
	poolCtx, poolCancel := context.WithCancel(context.Background())
	defer poolCancel()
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

	// Enabling a local route is not gated; the route joins the pool.
	resp, err := adminSvc.Apply(context.Background(), "tester", UpdateRequest{
		Kind: "provider_update", Patch: map[string]string{"WORKER_ROUTE_SLOT_ENABLED": "true"},
	})
	if err != nil {
		t.Fatalf("re-enabling the disabled route failed: %v", err)
	}
	if resp.Revision != 1 {
		t.Fatalf("revision %d", resp.Revision)
	}
	var found bool
	for _, st := range adminSvc.pool.Snapshot() {
		if st.Route == "slot" {
			found = true
		}
	}
	if !found {
		t.Fatal("the re-enabled route is not in the pool")
	}
}

// TestStatusAndPrecheckShareOneDerivation keeps the two order evaluations
// consistent: the same order parameters must produce the same suitability in
// the operator status and in the bounded precheck, including the implicit
// profile default output bound and the synthetic data class.
func TestStatusAndPrecheckShareOneDerivation(t *testing.T) {
	h := newHarness(t, map[string]string{})
	order := &StatusOrder{
		TaskLength:      5000,
		ContextLength:   1000,
		MaxOutputTokens: 0,
		CloudAllowed:    true,
	}
	status, err := h.service.Status(context.Background(), StatusRequest{Order: order})
	if err != nil {
		t.Fatal(err)
	}
	pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: order})
	if err != nil {
		t.Fatal(err)
	}
	if status.Order == nil || len(status.Order.Routes) != len(pre.Order.Routes) {
		t.Fatalf("status order %+v, precheck %+v", status.Order, pre.Order)
	}
	for i := range status.Order.Routes {
		if status.Order.Routes[i].Route != pre.Order.Routes[i].Route ||
			status.Order.Routes[i].Eligible != pre.Order.Routes[i].Eligible {
			t.Fatalf("route %d diverged: status=%+v precheck=%+v",
				i, status.Order.Routes[i], pre.Order.Routes[i])
		}
	}
}

// TestStartupRefusesUnknownStoredKey re-checks every stored override key
// against the configuration at startup: a key the server no longer knows is
// a loud failure, never a silently ignored value.
func TestStartupRefusesUnknownStoredKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overrides.json")
	file := overrideFile{Version: fileVersion, Revision: 1,
		Overrides: map[string]string{"WORKER_NOT_A_FIELD": "x"}}
	raw, _ := json.Marshal(file)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{ConfigFile: path}
	if _, err := LoadStartup(cfg, func(string) string { return "" }); err == nil {
		t.Fatal("an unknown stored key was accepted at startup")
	}
}

// TestFileSaveDetectsConcurrentChange refuses to overwrite a file another
// writer has advanced since the caller loaded it.
func TestFileSaveDetectsConcurrentChange(t *testing.T) {
	store := newFileStore(filepath.Join(t.TempDir(), "overrides.json"))
	loaded, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	// An external writer bumps the revision on disk; the caller's state stays
	// at the revision it loaded.
	loaded.Overrides["WORKER_PROFILE_QUALITY"] = "low"
	external := overrideFile{Version: fileVersion, Revision: loaded.Revision + 1,
		Overrides: map[string]string{"WORKER_PROFILE_QUALITY": "low"}}
	raw, _ := json.Marshal(external)
	if err := os.WriteFile(store.path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded.Overrides["WORKER_PROFILE_QUALITY"] = "high"
	if err := store.save(loaded, "tester", time.Now()); err == nil {
		t.Fatal("a concurrent file change was silently overwritten")
	}
}

// TestRetireGraceCoversMaxOrder keeps the retirement window longer than the
// longest allowed order: a replaced provider must stay alive until the
// settlement of an order that selected it.
func TestRetireGraceCoversMaxOrder(t *testing.T) {
	h := newHarness(t, map[string]string{})
	want := time.Duration(h.service.effective.Limits.MaxTimeoutMS)*time.Millisecond + 30*time.Second
	if h.service.retireAfter < want {
		t.Fatalf("retire grace %v is shorter than the longest order %v", h.service.retireAfter, want)
	}
}

// TestSchemaFollowsDynamicLimitChange keeps the advertised schema and the
// enforced limits consistent: after a committed dynamic limit change the
// order schema reports the new maximum and the schema sync ran.
func TestSchemaFollowsDynamicLimitChange(t *testing.T) {
	h := newHarness(t, map[string]string{})
	synced := make(chan struct{}, 1)
	h.service.SetSchemaSync(func(OrderBounds) { synced <- struct{}{} })
	before := string(h.exec.InputSchema())
	if !strings.Contains(before, `"maximum":2048`) {
		t.Fatalf("schema before the change lacks the start maximum: %s", before)
	}
	if _, err := h.apply(map[string]string{"WORKER_MAX_OUTPUT_TOKENS": "100"}, ""); err != nil {
		t.Fatal(err)
	}
	after := string(h.exec.InputSchema())
	if !strings.Contains(after, `"maximum":100`) {
		t.Fatalf("schema after the change still reports the old maximum: %s", after)
	}
	select {
	case <-synced:
	default:
		t.Fatal("the schema sync callback did not run after the apply")
	}
}

// TestLoadStartupDropsOrphanRouteOverrides keeps a removed route from
// bricking the next start: a stale route override whose route is no longer
// configured is ignored and counted, while a wrong-form field of a configured
// route still fails loudly.
func TestLoadStartupDropsOrphanRouteOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overrides.json")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Single-provider base without any route: WORKER_ROUTE_GONE_* is orphan.
	get := testEnv(map[string]string{"WORKER_TOKENS": testTokens})
	cfg, err := config.Load(get)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConfigFile = path
	write(`{"version":1,"revision":4,"overrides":{"WORKER_ROUTE_GONE_ENABLED":"true","WORKER_PROFILE_QUALITY":"high"}}`)
	st, err := LoadStartup(cfg, get)
	if err != nil {
		t.Fatalf("an orphan route override blocked the startup: %v", err)
	}
	if st.Revision != 4 || st.DroppedFields != 1 {
		t.Fatalf("startup revision=%d dropped=%d, want 4 and 1", st.Revision, st.DroppedFields)
	}
	if len(st.Overrides) != 1 || st.Overrides["WORKER_PROFILE_QUALITY"] != "high" {
		t.Fatalf("loaded overrides = %v, want only the valid dynamic field", st.Overrides)
	}
	if st.Config.Profile.Quality != "high" {
		t.Fatalf("valid override not effective: quality=%q", st.Config.Profile.Quality)
	}

	// A wrong-form field of a configured route is not an orphan and stays a
	// loud startup failure.
	routeEnv := classificationEnv()
	routeGet := func(key string) string { return routeEnv[key] }
	routeCfg, err := config.Load(routeGet)
	if err != nil {
		t.Fatal(err)
	}
	routeCfg.ConfigFile = path
	write(`{"version":1,"revision":4,"overrides":{"WORKER_ROUTE_PRICE_OR_QUALITY":"high"}}`)
	if _, err := LoadStartup(routeCfg, routeGet); err == nil {
		t.Fatal("a wrong-form field of a configured route was accepted at startup")
	}
}
