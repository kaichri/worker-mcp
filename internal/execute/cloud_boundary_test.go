package execute_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/mock"
	"worker-mcp/internal/provider/openrouter"
)

type staticSelector struct {
	prov provider.Provider
	info provider.RouteInfo
}

func (s staticSelector) SelectOrder(context.Context, policy.Input) (provider.Provider, provider.RouteInfo, error) {
	return s.prov, s.info, nil
}

func cloudBoundaryProfiles() map[string]policy.Profile {
	return map[string]policy.Profile{
		testProfile: {
			Name: testProfile, Quality: policy.QualityStandard, Cloud: false,
			Provider: "local", Model: "mock-model", DefaultOutputTokens: 256,
		},
	}
}

func cloudBoundaryService(t *testing.T, sel execute.Selector, profiles map[string]policy.Profile) (*execute.Service, *ledger.Ledger) {
	t.Helper()
	led, err := ledger.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = led.Close() })
	svc, err := execute.New(execute.Config{
		Ledger: led, Selector: sel, Profiles: profiles, DefaultProfile: testProfile,
		Limits: testLimits(), MonthLimitNano: testMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, led
}

// TestCloudBoundaryUsesSelectedProviderNotProfileFlag is the P0-2
// counter-probe for a wrong static profile flag: a cloud adapter selected by
// the route must refuse unauthorized orders before any HTTP request, even when
// the profile claims cloud=false.
func TestCloudBoundaryUsesSelectedProviderNotProfileFlag(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	adapter, err := openrouter.New(openrouter.Config{
		BaseURL: srv.URL, APIKey: "test-key", Model: "vendor/cloud-model",
		Subprovider: "Azure", PriceInputNanoPerMTok: 100_000_000,
		PriceOutputNanoPerMTok: 400_000_000, InputOverheadTokens: 32,
		CallTimeout: 2 * time.Second, AllowInsecure: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	selector := staticSelector{prov: adapter, info: provider.RouteInfo{Route: "cloud", Model: "vendor/cloud-model"}}
	svc, led := cloudBoundaryService(t, selector, cloudBoundaryProfiles())
	cases := []struct {
		name string
		raw  string
		code string
	}{
		{"without cloud_allowed", `{"request_id":"r-1","task":"t"}`, policy.CodeCloud},
		{"without explicit data_class", `{"request_id":"r-2","task":"t","cloud_allowed":true}`, policy.CodeDataClass},
		{"blocked data class", `{"request_id":"r-3","task":"t","cloud_allowed":true,"data_class":"business"}`, policy.CodeDataClass},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := svc.Execute(context.Background(), testClient, json.RawMessage(tc.raw))
			if !resp.IsError() || resp.Error.Code != tc.code {
				t.Fatalf("unexpected response: %s", resp.JSON())
			}
			if resp.Attempts != 0 {
				t.Fatalf("refused cloud order attempted dispatch: %s", resp.JSON())
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("an unauthorized cloud order made %d external HTTP requests", hits.Load())
	}
	if n, err := led.CountRequests(context.Background()); err != nil || n != 0 {
		t.Fatalf("refused cloud orders were persisted: %d (%v)", n, err)
	}
}

// TestCloudBoundarySurvivesDynamicConfigSwapAndConcurrency covers a runtime
// configuration update that switches the selector to a cloud adapter while
// unauthorized orders are running. Every unauthorized order must still be
// refused and the cloud provider must never be called.
func TestCloudBoundarySurvivesDynamicConfigSwapAndConcurrency(t *testing.T) {
	local := mock.New("local", false, defaultBehavior())
	cloud := mock.New("cloud", true, defaultBehavior())
	profiles := cloudBoundaryProfiles()
	svc, led := cloudBoundaryService(t, staticSelector{
		prov: local, info: provider.RouteInfo{Route: "local", Model: "mock-model"},
	}, profiles)

	first := svc.Execute(context.Background(), testClient, json.RawMessage(`{"request_id":"before","task":"t"}`))
	if first.IsError() || local.Calls() != 1 {
		t.Fatalf("local order failed before swap: %s", first.JSON())
	}
	cloudRuntime := execute.Runtime{
		Selector: staticSelector{prov: cloud, info: provider.RouteInfo{Route: "cloud", Model: "mock-model"}},
		Profiles: profiles, DefaultProfile: testProfile, Limits: testLimits(), MonthLimitNano: testMonth,
	}
	if err := svc.ApplyRuntime(cloudRuntime); err != nil {
		t.Fatal(err)
	}
	for i, raw := range []string{
		`{"request_id":"swap-1","task":"t"}`,
		`{"request_id":"swap-2","task":"t","cloud_allowed":true}`,
	} {
		resp := svc.Execute(context.Background(), testClient, json.RawMessage(raw))
		if !resp.IsError() || resp.Attempts != 0 {
			t.Fatalf("swapped cloud order %d was not refused: %s", i, resp.JSON())
		}
	}
	if cloud.Calls() != 0 {
		t.Fatalf("cloud provider was called %d times after the swap", cloud.Calls())
	}

	// Concurrent unauthorized orders interleaved with another swap back and
	// forth must never reach either cloud selector.
	backLocal := cloudRuntime
	backLocal.Selector = staticSelector{prov: local, info: provider.RouteInfo{Route: "local", Model: "mock-model"}}
	if err := svc.ApplyRuntime(backLocal); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 40)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			raw := json.RawMessage(fmt.Sprintf(`{"request_id":"con-%d","task":"t"}`, i))
			resp := svc.Execute(context.Background(), testClient, raw)
			if resp.IsError() && resp.Error.Code != policy.CodeCloud && resp.Error.Code != policy.CodeNoModel {
				errs <- resp.JSON()
			}
			if !resp.IsError() && resp.Provider != "local" {
				errs <- resp.JSON()
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			_ = svc.ApplyRuntime(cloudRuntime)
			time.Sleep(time.Millisecond)
			_ = svc.ApplyRuntime(backLocal)
		}
	}()
	wg.Wait()
	close(errs)
	for bad := range errs {
		t.Errorf("unexpected concurrent response: %s", bad)
	}
	if cloud.Calls() != 0 {
		t.Fatalf("concurrent unauthorized orders reached the cloud provider %d times", cloud.Calls())
	}
	if n, err := led.CountRequests(context.Background()); err != nil || n == 0 {
		t.Fatalf("the local orders should be persisted, got %d (%v)", n, err)
	}
}
