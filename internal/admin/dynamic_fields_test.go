// Qualification of the precheck and dynamic-field review fixes: the route
// field classification follows the exact key form the configuration loader
// reads, a dynamic route patch is really read back into the configuration,
// the local route output bound binds the selection and the adapter, the order
// evaluation rejects hypothetical orders beyond the global limits before any
// input text is synthesized, and the status view fills the cost rank and the
// route block of every route.
package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/wiring"
)

const hash64a = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const hash64b = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// reasonHas reports whether a suitability reason list carries the reason.
func reasonHas(reasons []string, want string) bool {
	for _, r := range reasons {
		if r == want {
			return true
		}
	}
	return false
}

// classificationEnv builds one configuration with one route of every kind. The
// qoder and openrouter routes are enabled and carry their required identity
// fields; no connection is made at load time.
func classificationEnv() map[string]string {
	// The openrouter route's base URL stays on loopback so that qualification
	// never reaches openrouter.ai; the explicit wire test below points this
	// route at its own local stub instead.
	return map[string]string{
		"WORKER_TOKENS":                                    testTokens,
		"WORKER_ROUTES":                                    "unit, price, qt",
		"WORKER_MAX_TIMEOUT_MS":                            "10000",
		"WORKER_DEFAULT_TIMEOUT_MS":                        "5000",
		"WORKER_MAX_OUTPUT_TOKENS":                         "4096",
		"WORKER_ROUTE_UNIT_KIND":                           "local",
		"WORKER_ROUTE_UNIT_BASE_URL":                       "http://127.0.0.1:8080/v1",
		"WORKER_ROUTE_UNIT_MODEL":                          "unit-1",
		"WORKER_ROUTE_UNIT_CONTEXT_TOKENS":                 "262144",
		"WORKER_ROUTE_UNIT_STOP_SEMANTICS":                 "distinct",
		"WORKER_ROUTE_PRICE_KIND":                          "openrouter",
		"WORKER_ROUTE_PRICE_ENABLED":                       "true",
		"WORKER_ROUTE_PRICE_OR_API_KEY":                    "sk-test",
		"WORKER_ROUTE_PRICE_OR_MODEL":                      "cloud-model",
		"WORKER_ROUTE_PRICE_OR_SUBPROVIDER":                "sub-provider",
		"WORKER_ROUTE_PRICE_OR_BASE_URL":                   "http://127.0.0.1:1",
		"WORKER_ROUTE_PRICE_OR_ALLOW_INSECURE":             "true",
		"WORKER_ROUTE_PRICE_OR_CALL_TIMEOUT_MS":            "8000",
		"WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK":  "1000000000",
		"WORKER_ROUTE_PRICE_OR_PRICE_OUTPUT_NANO_PER_MTOK": "2000000000",
		"WORKER_ROUTE_PRICE_OR_INPUT_OVERHEAD_TOKENS":      "64",
		"WORKER_ROUTE_PRICE_OR_REASONING_OUTPUT_BOUND":     "512",
		"WORKER_ROUTE_QT_KIND":                             "qoder",
		"WORKER_ROUTE_QT_ENABLED":                          "true",
		"WORKER_ROUTE_QT_QODER_SOCKET":                     filepath.Join(os.TempDir(), "adapter.sock"),
		"WORKER_ROUTE_QT_QODER_SECRET_FILE":                filepath.Join(os.TempDir(), "adapter.secret"),
		"WORKER_ROUTE_QT_QODER_MODEL":                      "qoder-model",
		"WORKER_ROUTE_QT_QODER_MODEL_ID":                   "qoder-model-1",
		"WORKER_ROUTE_QT_QODER_EFFORT":                     "low",
		"WORKER_ROUTE_QT_QODER_CLI_SHA256":                 hash64a,
		"WORKER_ROUTE_QT_QODER_SETTINGS_SHA256":            hash64b,
		"WORKER_ROUTE_QT_QODER_CREDIT_BOUND":               "100",
		"WORKER_ROUTE_QT_QODER_REQUEST_TIMEOUT_MS":         "5000",
		"WORKER_REQUEST_LIMIT_CREDITS":                     "1000",
		"WORKER_MONTH_LIMIT_CREDITS":                       "10000",
	}
}

func loadClassificationConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(func(key string) string { return classificationEnv()[key] })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// TestRouteFieldClassificationIsCanonical keeps the classification of route
// keys honest: a spelling the configuration loader actually reads is dynamic,
// a wrong-form alias of a dynamic field is refused (the loader never reads it,
// not even after a restart) and the known identity fields stay
// restart-required. The exact form decides, never a trimmed variant.
func TestRouteFieldClassificationIsCanonical(t *testing.T) {
	cfg := loadClassificationConfig(t)
	cases := []struct {
		key      string
		dynamic  bool
		ok       bool
		wantName string
		wantKind string
	}{
		// The forms the loader really reads.
		{"WORKER_ROUTE_UNIT_MODELS", true, true, "unit", "local"},
		{"WORKER_ROUTE_UNIT_MAX_OUTPUT_TOKENS", true, true, "unit", "local"},
		{"WORKER_ROUTE_UNIT_CALL_TIMEOUT_MS", true, true, "unit", "local"},
		{"WORKER_ROUTE_PRICE_QUALITY", true, true, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK", true, true, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_MAX_OUTPUT_TOKENS", true, true, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_CALL_TIMEOUT_MS", true, true, "price", "openrouter"},
		{"WORKER_ROUTE_QT_QODER_REQUEST_TIMEOUT_MS", true, true, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QODER_DIAL_TIMEOUT_MS", true, true, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QUALITY", true, true, "qt", "qoder"},
		// Wrong-form aliases of dynamic fields: never read, never restart-helpful.
		{"WORKER_ROUTE_PRICE_PRICE_INPUT_NANO_PER_MTOK", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_REASONING_EFFORT", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_MAX_OUTPUT_TOKENS", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_CALL_TIMEOUT_MS", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_QUALITY", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_POOL", false, false, "price", "openrouter"},
		{"WORKER_ROUTE_QT_DIAL_TIMEOUT_MS", false, false, "qt", "qoder"},
		{"WORKER_ROUTE_QT_REQUEST_TIMEOUT_MS", false, false, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QODER_QUALITY", false, false, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QODER_POOL", false, false, "qt", "qoder"},
		{"WORKER_ROUTE_UNIT_OR_MODELS", false, false, "unit", "local"},
		// Known identity fields stay restart-required.
		{"WORKER_ROUTE_UNIT_BASE_URL", false, true, "unit", "local"},
		{"WORKER_ROUTE_UNIT_MODEL", false, true, "unit", "local"},
		{"WORKER_ROUTE_PRICE_OR_API_KEY", false, true, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_MODEL", false, true, "price", "openrouter"},
		{"WORKER_ROUTE_PRICE_OR_BASE_URL", false, true, "price", "openrouter"},
		{"WORKER_ROUTE_QT_QODER_SOCKET", false, true, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QODER_MAX_OUTPUT_TOKENS", false, true, "qt", "qoder"},
		{"WORKER_ROUTE_QT_QODER_CREDIT_BOUND", false, true, "qt", "qoder"},
		{"WORKER_ROUTE_UNIT_KIND", false, true, "unit", "local"},
	}
	for _, tc := range cases {
		name, kind, dynamic, ok := classifyKey(tc.key, cfg)
		if ok != tc.ok || dynamic != tc.dynamic || name != tc.wantName || kind != tc.wantKind {
			t.Errorf("%s: got ok=%v dynamic=%v route=%q kind=%q, want ok=%v dynamic=%v route=%q kind=%q",
				tc.key, ok, dynamic, name, kind, tc.ok, tc.dynamic, tc.wantName, tc.wantKind)
		}
	}
}

// TestDynamicRouteFieldsAreEffectivelyRead walks every advertised dynamic
// route field: the patch value is loaded into the configuration the restart
// would build. A field that classifies as dynamic but loads identical is an
// accepted value with no effect and fails this test.
func TestDynamicRouteFieldsAreEffectivelyRead(t *testing.T) {
	cases := map[string]map[string]string{
		"local": {
			"MODELS":                    "u2, u3",
			"REASONING_EFFORT":          "low",
			"ALLOWED_REASONING_EFFORTS": "low, high",
			"CONTEXT_TOKENS":            "131072",
			"MAX_OUTPUT_TOKENS":         "1024",
			"CALL_TIMEOUT_MS":           "9000",
			"DIAL_TIMEOUT_MS":           "1500",
			"STOP_SEMANTICS":            "ambiguous",
			"QUALITY":                   "high",
			"PRIORITY":                  "101",
			"COST_RANK":                 "2",
			"POOL":                      "false",
			"ENABLED":                   "false",
		},
		"openrouter": {
			"QUALITY":                       "high",
			"PRIORITY":                      "101",
			"COST_RANK":                     "2",
			"POOL":                          "true",
			"ENABLED":                       "false",
			"OR_REASONING_EFFORT":           "low",
			"OR_ALLOWED_REASONING_EFFORTS":  "low, high",
			"OR_PRICE_INPUT_NANO_PER_MTOK":  "1100000000",
			"OR_PRICE_OUTPUT_NANO_PER_MTOK": "2100000000",
			"OR_PRICE_REQUEST_NANO":         "5",
			"OR_INPUT_OVERHEAD_TOKENS":      "128",
			"OR_REASONING_OUTPUT_BOUND":     "1024",
			"OR_CONTEXT_TOKENS":             "4096",
			"OR_MAX_OUTPUT_TOKENS":          "2048",
			"OR_CALL_TIMEOUT_MS":            "7000",
		},
		"qoder": {
			"QUALITY":                  "high",
			"PRIORITY":                 "101",
			"COST_RANK":                "2",
			"POOL":                     "true",
			"ENABLED":                  "false",
			"QODER_DIAL_TIMEOUT_MS":    "1500",
			"QODER_REQUEST_TIMEOUT_MS": "4000",
		},
	}
	for kind, fields := range cases {
		for field, value := range fields {
			t.Run(kind+"_"+field, func(t *testing.T) {
				env := classificationEnv()
				get := func(key string) string { return env[key] }
				cfg, err := config.Load(get)
				if err != nil {
					t.Fatal(err)
				}
				var routeName string
				for _, r := range cfg.Routes {
					if r.Kind == kind {
						routeName = r.Name
					}
				}
				// The canonical key form uppercases the route name, exactly as
				// the configuration loader builds the prefix it reads.
				key := routePrefix(routeName) + field
				name, _, dynamic, ok := classifyKey(key, cfg)
				if !ok || !dynamic {
					t.Fatalf("%s is classified as ok=%v dynamic=%v, want a dynamic field", key, ok, dynamic)
				}
				if name != routeName {
					t.Fatalf("%s resolved to route %q, want %q", key, name, routeName)
				}
				env[key] = value
				patched, err := config.Load(get)
				if err != nil {
					t.Fatalf("%s=%s is not loadable: %v", key, value, err)
				}
				for _, p := range patched.Routes {
					if p.Name != routeName {
						continue
					}
					for _, base := range cfg.Routes {
						if base.Name == routeName && reflect.DeepEqual(base, p) {
							t.Fatalf("%s=%s was classified dynamic but loads identical", key, value)
						}
					}
				}
			})
		}
	}
}

// unitEngine is a local endpoint stub that counts chat requests and records
// the last payload.
type unitEngine struct {
	mu       sync.Mutex
	chats    int
	lastBody []byte
}

func (e *unitEngine) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"unit-1","object":"model","owned_by":"unit"}]}`)
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.chats++
		e.lastBody = append([]byte(nil), body...)
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"unit-1","choices":[{"index":0,"finish_reason":"stop",`+
			`"message":{"role":"assistant","content":"42"}}],`+
			`"usage":{"prompt_tokens":31,"completion_tokens":4}}`)
	})
	return mux
}

func (e *unitEngine) chatCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.chats
}

func (e *unitEngine) payload() []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]byte(nil), e.lastBody...)
}

// routesHarness is one running admin service over a local route whose
// endpoint is the stub engine. The block source serves the harness map, so a
// test can block a route without touching the ledger.
type routesHarness struct {
	t       *testing.T
	service *Service
	exec    *execute.Service
	pl      *pool.Pool
	engine  *unitEngine
	file    string
	env     map[string]string
	blocks  map[pool.BlockKey]string
}

func newRoutesHarness(t *testing.T, env map[string]string) *routesHarness {
	t.Helper()
	h := &routesHarness{t: t, env: env, blocks: map[pool.BlockKey]string{}}
	engine := &unitEngine{}
	server := httptest.NewServer(engine.handler())
	t.Cleanup(server.Close)
	h.engine = engine
	env["WORKER_TOKENS"] = testTokens
	env["WORKER_ROUTE_UNIT_BASE_URL"] = server.URL + "/v1"
	// The qoder client reads its adapter secret at construction time; the
	// classification harness never connects to the socket but needs the file.
	secret := filepath.Join(t.TempDir(), "adapter.secret")
	if err := os.WriteFile(secret, []byte("test-secret-16-bytes-or-more"), 0o600); err != nil {
		t.Fatal(err)
	}
	env["WORKER_ROUTE_QT_QODER_SECRET_FILE"] = secret
	get := func(key string) string { return env[key] }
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
	pl, err := pool.New(pool.Config{Routes: routes, DefaultProfile: cfg.Profile.Name,
		Blocks: func(context.Context) (map[pool.BlockKey]string, error) {
			return h.blocks, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	db, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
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
			return h.blocks, nil
		},
		RootCtx: context.Background(), Version: "test",
	}, pl, poolCancel)
	if err != nil {
		t.Fatal(err)
	}
	h.service, h.exec, h.file, h.pl = adminSvc, svc, cfg.ConfigFile, pl
	return h
}

func (h *routesHarness) order(id, profile string, maxOutput int) execute.Response {
	h.t.Helper()
	raw := `{"request_id":"` + id + `","task":"answer with 42","max_output_tokens":` +
		itoa(maxOutput) + `,"cloud_allowed":false,"data_class":"synthetic"`
	if profile != "" {
		raw += `,"profile":"` + profile + `"`
	}
	raw += `}`
	return h.exec.Execute(context.Background(), "tester", json.RawMessage(raw))
}

// withoutQoder drops the qoder route for harnesses that build real provider
// instances: the qoder client performs its verified handshake against the
// adapter socket, which no test here runs.
func withoutQoder(env map[string]string) map[string]string {
	env["WORKER_ROUTES"] = "unit, price"
	for key := range env {
		if strings.HasPrefix(key, "WORKER_ROUTE_QT_") {
			delete(env, key)
		}
	}
	return env
}

func itoa(v int) string {
	out, _ := json.Marshal(v)
	return string(out)
}

// TestApplyRefusesWrongFormRouteFields keeps the update engine from accepting
// a key the loader never reads: a wrong-form alias of a dynamic field is
// INVALID_FIELD with the actually read form named, and the canonical patch is
// applied and really visible in the configuration.
func TestApplyRefusesWrongFormRouteFields(t *testing.T) {
	h := newRoutesHarness(t, withoutQoder(classificationEnv()))
	for _, key := range []string{
		"WORKER_ROUTE_PRICE_PRICE_INPUT_NANO_PER_MTOK",
		"WORKER_ROUTE_PRICE_OR_QUALITY",
	} {
		_, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
			Kind: "provider_update", Patch: map[string]string{key: "1"},
		})
		uerr, ok := err.(*UpdateError)
		if !ok || uerr.Code != CodeInvalidField {
			t.Fatalf("%s: err = %v, want %s", key, err, CodeInvalidField)
		}
	}
	// The refusal names the form the loader reads.
	_, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind:  "provider_update",
		Patch: map[string]string{"WORKER_ROUTE_PRICE_PRICE_INPUT_NANO_PER_MTOK": "1"},
	})
	uerr, ok := err.(*UpdateError)
	if !ok || !strings.Contains(uerr.Detail, "WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK") {
		t.Fatalf("the refusal must name the effective key: %v", err)
	}
	// The canonical patch is applied and really read back.
	resp, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind: "provider_update",
		Patch: map[string]string{
			"WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK": "1100000000",
		},
	})
	if err != nil {
		t.Fatalf("canonical patch refused: %v", err)
	}
	if resp.Revision != 1 || resp.Applied[0] != "WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK" {
		t.Fatalf("apply result %+v", resp)
	}
	got := int64(0)
	for _, r := range h.service.effective.Routes {
		if r.Name == "price" {
			got = r.OpenRouter.PriceInputNanoPerMTok
		}
	}
	if got != 1_100_000_000 {
		t.Fatalf("price after the patch = %d, want 1100000000", got)
	}
}

// TestLocalOutputLimitBindsOrders keeps the confirmed route output bound a
// real limit: a dynamic and a pinned order above it find no eligible route
// before the wire, an order within it dispatches with its own cap, and a
// dynamic retune moves the bound.
func TestLocalOutputLimitBindsOrders(t *testing.T) {
	env := withoutQoder(classificationEnv())
	env["WORKER_ROUTE_UNIT_MAX_OUTPUT_TOKENS"] = "5"
	h := newRoutesHarness(t, env)

	// The dynamic selection excludes the route through its capabilities.
	resp := h.order("big-dynamic", "", 12)
	if resp.Error == nil || resp.Error.Code != "NO_ELIGIBLE_MODEL" {
		t.Fatalf("dynamic order above the route limit: %+v", resp)
	}
	if resp.ProviderDispatch != "not_sent" {
		t.Fatalf("dispatch = %q, want not_sent", resp.ProviderDispatch)
	}
	if chats := h.engine.chatCount(); chats != 0 {
		t.Fatalf("the endpoint received %d chat requests", chats)
	}

	// The pinned order is refused by the same eligibility filter as the dynamic
	// order: no route is selected, so nothing reaches the adapter or the wire.
	resp = h.order("big-pinned", "unit", 12)
	if resp.Error == nil || resp.Error.Code != "NO_ELIGIBLE_MODEL" {
		t.Fatalf("pinned order above the route limit: %+v", resp)
	}
	if resp.ProviderDispatch != "not_sent" {
		t.Fatalf("dispatch = %q, want not_sent", resp.ProviderDispatch)
	}
	if chats := h.engine.chatCount(); chats != 0 {
		t.Fatalf("the endpoint received %d chat requests", chats)
	}

	// An order within the bound dispatches and the payload carries the cap.
	resp = h.order("small", "unit", 5)
	if resp.Error != nil {
		t.Fatalf("order within the bound refused: %+v", resp.Error)
	}
	if chats := h.engine.chatCount(); chats != 1 {
		t.Fatalf("chat requests = %d, want 1", chats)
	}
	var payload struct {
		MaxTokens int `json:"max_tokens"`
	}
	if err := json.Unmarshal(h.engine.payload(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.MaxTokens != 5 {
		t.Fatalf("payload max_tokens = %d, want 5", payload.MaxTokens)
	}

	// A dynamic retune of the route bound takes effect for the next order.
	if _, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind:  "provider_update",
		Patch: map[string]string{"WORKER_ROUTE_UNIT_MAX_OUTPUT_TOKENS": "7"},
	}); err != nil {
		t.Fatalf("retune refused: %v", err)
	}
	resp = h.order("medium", "unit", 6)
	if resp.Error != nil {
		t.Fatalf("order within the retuned bound refused: %+v", resp.Error)
	}
	if chats := h.engine.chatCount(); chats != 2 {
		t.Fatalf("chat requests after the retune = %d, want 2", chats)
	}
}

// TestPrecheckRejectsOrderBeyondGlobalLimits keeps the order evaluation from
// promising what the execution path refuses: values beyond the global output
// maximum and the global length limits mark every route ineligible with the
// same reason the order refusal uses, and no input text of that size is
// synthesized.
func TestPrecheckRejectsOrderBeyondGlobalLimits(t *testing.T) {
	h := newHarness(t, map[string]string{})
	for _, tc := range []struct {
		name   string
		order  *StatusOrder
		reason string
	}{
		{"output above the global maximum",
			&StatusOrder{MaxOutputTokens: 2049}, "max_output_tokens"},
		{"negative output",
			&StatusOrder{MaxOutputTokens: -1}, "max_output_tokens"},
		{"task above the global maximum",
			&StatusOrder{TaskLength: 1_000_000}, "task_length"},
		{"context above the global maximum",
			&StatusOrder{ContextLength: 1_000_000}, "context_length"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, err := h.service.Status(context.Background(), StatusRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			if status.Order == nil || len(status.Order.Routes) == 0 {
				t.Fatalf("status order missing: %+v", status.Order)
			}
			for _, s := range status.Order.Routes {
				if s.Eligible || s.Selected {
					t.Fatalf("%s marked eligible/selected: %+v", s.Route, s)
				}
				if !reasonHas(s.Reasons, tc.reason) {
					t.Fatalf("reasons = %v, want %q", s.Reasons, tc.reason)
				}
			}
			pre, err := h.service.Precheck(context.Background(), PrecheckRequest{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range pre.Order.Routes {
				if s.Eligible || s.Selected {
					t.Fatalf("precheck marked %s eligible/selected: %+v", s.Route, s)
				}
				if !reasonHas(s.Reasons, tc.reason) {
					t.Fatalf("precheck reasons = %v, want %q", s.Reasons, tc.reason)
				}
			}
		})
	}
	// A value within the limits stays evaluatable.
	ok := &StatusOrder{TaskLength: 100, ContextLength: 100, MaxOutputTokens: 64}
	status, err := h.service.Status(context.Background(), StatusRequest{Order: ok})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range status.Order.Routes {
		if !s.Eligible {
			t.Fatalf("in-bounds order refused: %+v", s)
		}
	}
}

// openrouterStub is a cloud endpoint stub that serves the key quota check and
// one chat call, records the last chat payload and answers with fixed usage.
type openrouterStub struct {
	mu       sync.Mutex
	chats    int
	lastBody []byte
}

func (s *openrouterStub) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/key", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"is_management_key":false,"limit":5,"limit_remaining":50}}`)
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.chats++
		s.lastBody = append([]byte(nil), body...)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"cloud-model","provider":"sub-provider","choices":[{"finish_reason":"stop",`+
			`"message":{"content":"ok","tool_calls":null}}],`+
			`"usage":{"cost":0.000001,"prompt_tokens":10,"completion_tokens":2}}`)
	})
	return mux
}

func (s *openrouterStub) chatCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chats
}

func (s *openrouterStub) payload() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.lastBody...)
}

// TestDynamicPriceChangeReachesTheWire is the runtime half of the review's
// price probe: the classification tests prove that a dynamic price value is
// loaded into the configuration, this probe proves that the running server
// sends the committed price to the provider on the very next order, without
// a restart. The old payload carried the old price, the new one carries it.
func TestDynamicPriceChangeReachesTheWire(t *testing.T) {
	env := withoutQoder(classificationEnv())
	env["WORKER_REQUEST_LIMIT_USD"] = "5"
	env["WORKER_MONTH_LIMIT_USD"] = "50"
	stub := &openrouterStub{}
	server := httptest.NewServer(stub.handler())
	t.Cleanup(server.Close)
	env["WORKER_ROUTE_PRICE_OR_BASE_URL"] = server.URL
	env["WORKER_ROUTE_PRICE_OR_ALLOW_INSECURE"] = "true"
	h := newRoutesHarness(t, env)

	// maxPrice reads the provider routing block of the captured payload.
	maxPrice := func(t *testing.T) (prompt, completion float64) {
		t.Helper()
		var payload struct {
			Provider struct {
				MaxPrice struct {
					Prompt     float64 `json:"prompt"`
					Completion float64 `json:"completion"`
				} `json:"max_price"`
			} `json:"provider"`
		}
		if err := json.Unmarshal(stub.payload(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Provider.MaxPrice.Prompt, payload.Provider.MaxPrice.Completion
	}
	order := func(id string) execute.Response {
		raw := `{"request_id":"` + id + `","task":"answer with 42","profile":"price",` +
			`"cloud_allowed":true,"data_class":"synthetic","max_output_tokens":64}`
		return h.exec.Execute(context.Background(), "tester", json.RawMessage(raw))
	}

	// The first order carries the configured price: 1 and 2 USD per MTok.
	resp := order("price-old")
	if resp.Error != nil {
		t.Fatalf("the pinned cloud order failed: %+v", resp.Error)
	}
	if chats := stub.chatCount(); chats != 1 {
		t.Fatalf("chat requests = %d, want 1", chats)
	}
	prompt, completion := maxPrice(t)
	if prompt != 1 || completion != 2 {
		t.Fatalf("first payload max_price = %v/%v, want 1/2", prompt, completion)
	}

	// The dynamic price patch is committed and reaches the next order on the
	// wire.
	if _, err := h.service.Apply(context.Background(), "tester", UpdateRequest{
		Kind:  "provider_update",
		Patch: map[string]string{"WORKER_ROUTE_PRICE_OR_PRICE_INPUT_NANO_PER_MTOK": "2000000000"},
	}); err != nil {
		t.Fatalf("price patch refused: %v", err)
	}
	resp = order("price-new")
	if resp.Error != nil {
		t.Fatalf("the order after the price patch failed: %+v", resp.Error)
	}
	if chats := stub.chatCount(); chats != 2 {
		t.Fatalf("chat requests after the patch = %d, want 2", chats)
	}
	prompt, completion = maxPrice(t)
	if prompt != 2 || completion != 2 {
		t.Fatalf("payload after the patch max_price = %v/%v, want 2/2", prompt, completion)
	}
}

// TestStatusFillsCostRankAndBlocked keeps the status route view complete: the
// cost rank from the configuration and an active route block with its reason
// are visible per route.
func TestStatusFillsCostRankAndBlocked(t *testing.T) {
	env := classificationEnv()
	env["WORKER_ROUTE_UNIT_COST_RANK"] = "2"
	h := newRoutesHarness(t, withoutQoder(env))
	h.blocks[pool.BlockKey{Provider: "local", Model: "unit-1"}] = "operator block"
	h.pl.RefreshBlocks(context.Background())
	status, err := h.service.Status(context.Background(), StatusRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var unit *RouteStatus
	for i := range status.Routes {
		if status.Routes[i].Name == "unit" {
			unit = &status.Routes[i]
		}
	}
	if unit == nil {
		t.Fatalf("route unit missing: %+v", status.Routes)
	}
	if unit.CostRank != 2 {
		t.Fatalf("cost rank = %d, want 2", unit.CostRank)
	}
	if !unit.Blocked {
		t.Fatalf("the blocked route is not reported as blocked: %+v", unit)
	}
	if unit.Detail == "" {
		t.Fatalf("the block reason is not visible: %+v", unit)
	}
}
