package local

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

func guardFor(t *testing.T, rawURL string, allowed []string,
	resolve func(context.Context, string) ([]string, error)) *endpointGuard {
	t.Helper()
	endpoint, err := parseEndpoint(rawURL)
	if err != nil {
		t.Fatalf("parseEndpoint(%q): %v", rawURL, err)
	}
	guard, err := newGuard(endpoint, allowed, time.Second, resolve)
	if err != nil {
		t.Fatalf("newGuard(%q): %v", rawURL, err)
	}
	return guard
}

func hostPort(t *testing.T, endpoint string) (string, string) {
	t.Helper()
	parsed, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	return host, port
}

func fixedResolve(addresses ...string) func(context.Context, string) ([]string, error) {
	return func(context.Context, string) ([]string, error) { return addresses, nil }
}

func failingResolve(context.Context, string) ([]string, error) {
	return nil, context.DeadlineExceeded
}

func TestGuardPermitsLocalRanges(t *testing.T) {
	guard := guardFor(t, "http://engine.internal:8080/v1", nil, failingResolve)
	for _, address := range []string{"127.0.0.1", "10.10.4.9", "172.20.3.2", "192.168.178.40",
		"100.64.0.7", "fd00::1234", "::1"} {
		guard.resolve = fixedResolve(address)
		targets, err := guard.addresses(context.Background(), "engine.internal", "8080")
		if err != nil {
			t.Errorf("%s refused: %v", address, err)
			continue
		}
		if !strings.Contains(targets[0], address) {
			t.Errorf("%s resolved to %q", address, targets[0])
		}
	}
}

func TestGuardRefusesPublicAndReservedAddresses(t *testing.T) {
	for _, address := range []string{"8.8.8.8", "141.1.1.1", "169.254.169.254", "0.0.0.0",
		"224.0.0.22", "240.0.0.1", "fe80::1", "::", "ff02::1"} {
		t.Run(address, func(t *testing.T) {
			guard := guardFor(t, "http://engine.internal:8080/v1", nil, fixedResolve(address))
			if _, err := guard.addresses(context.Background(), "engine.internal", "8080"); err == nil {
				t.Errorf("%s accepted as a local endpoint", address)
			}
		})
	}
}

func TestGuardNeverPermitsTheMetadataRangeEvenWhenConfigured(t *testing.T) {
	guard := guardFor(t, "http://engine.internal:8080/v1",
		[]string{"169.254.0.0/16", "0.0.0.0/0"}, fixedResolve("169.254.169.254"))
	if _, err := guard.addresses(context.Background(), "engine.internal", "8080"); err == nil {
		t.Fatal("the metadata range was accepted as an endpoint target")
	}
}

func TestGuardPermitsAnOperatorAllowedTargetAndSaysItWasOutside(t *testing.T) {
	guard := guardFor(t, "http://engine.example.net:8080/v1", []string{"203.0.113.7"},
		fixedResolve("203.0.113.7"))
	targets, err := guard.addresses(context.Background(), "engine.example.net", "8080")
	if err != nil {
		t.Fatalf("an operator-allowed address was refused: %v", err)
	}
	if len(targets) != 1 || !strings.HasPrefix(targets[0], "203.0.113.7") {
		t.Fatalf("unexpected target %v", targets)
	}
	if guard.local() {
		t.Error("a target outside the local ranges must not be reported as local")
	}
}

func TestGuardKeepsTheConfiguredOrigin(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	host, port := hostPort(t, server.URL)
	guard := guardFor(t, server.URL+"/v1", nil, failingResolve)

	if _, err := guard.addresses(context.Background(), "127.0.0.1", "9"); err == nil {
		t.Error("another port was accepted")
	}
	if _, err := guard.addresses(context.Background(), "attacker.example", port); err == nil {
		t.Error("another host was accepted")
	}
	if _, err := guard.addresses(context.Background(), host, port); err != nil {
		t.Errorf("the configured origin was refused: %v", err)
	}
	if _, err := guard.dial(context.Background(), "tcp", "127.0.0.1:9"); err == nil {
		t.Error("a dial to another port went through")
	}
	if _, err := guard.dial(context.Background(), "tcp", "attacker.example:"+port); err == nil {
		t.Error("a dial to another host went through")
	}
}

func TestGuardNeedsAWorkingLookup(t *testing.T) {
	guard := guardFor(t, "http://engine.internal:8080/v1", nil, failingResolve)
	if _, err := guard.addresses(context.Background(), "engine.internal", "8080"); err == nil {
		t.Fatal("a failing lookup must refuse the order")
	}
	guard.resolve = fixedResolve("not-an-address")
	if _, err := guard.addresses(context.Background(), "engine.internal", "8080"); err == nil {
		t.Fatal("an unparsable address must refuse the order")
	}
}

func TestLiteralEndpointIsCheckedAtStartup(t *testing.T) {
	for _, tc := range []struct {
		name     string
		endpoint string
		allowed  []string
		ok       bool
	}{
		{"loopback", "http://127.0.0.1:8080/v1", nil, true},
		{"private lan", "http://192.168.178.20:8080/v1", nil, true},
		{"tailscale range", "http://100.64.0.7:8080/v1", nil, true},
		{"public refused", "http://203.0.113.7:8080/v1", nil, false},
		{"public allowed", "http://203.0.113.7:8080/v1", []string{"203.0.113.0/24"}, true},
		{"metadata refused with config", "http://169.254.169.254:8080/v1", []string{"0.0.0.0/0"}, false},
		{"unspecified refused", "http://[::]:8080/v1", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{BaseURL: tc.endpoint, Model: testModel, ContextTokens: 4096,
				CallTimeout: time.Second, AllowedNets: tc.allowed}
			_, err := New(cfg)
			if tc.ok && err != nil {
				t.Errorf("endpoint refused: %v", err)
			}
			if !tc.ok && err == nil {
				t.Error("endpoint accepted")
			}
		})
	}
}

func TestNamedEndpointResolvingOutsideTheRangesNeverReachesTheEngine(t *testing.T) {
	for _, address := range []string{"8.8.8.8", "169.254.169.254"} {
		t.Run(address, func(t *testing.T) {
			var allowed []string
			if address == "169.254.169.254" {
				// The forbidden range stays forbidden even with a wide setting.
				allowed = []string{"0.0.0.0/0"}
			}
			adapter, err := New(Config{
				BaseURL: "http://engine.internal:8080/v1", Model: testModel, ContextTokens: 4096,
				CallTimeout: time.Second, DialTimeout: time.Second, AllowedNets: allowed,
				Resolve: fixedResolve(address),
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := adapter.Quota(context.Background()); err == nil {
				t.Fatal("a name outside the permitted ranges must refuse the order")
			}
			_, err = adapter.Infer(context.Background(), request())
			if err == nil {
				t.Fatal("the chat request must be refused as well")
			}
			if perr := mustProviderError(t, err); perr.Sent {
				t.Errorf("nothing may reach an endpoint outside the ranges: %+v", perr)
			}
		})
	}
}

func TestTransportUsesNoProxyAndPinsTheTLSName(t *testing.T) {
	local := guardFor(t, "http://127.0.0.1:8080/v1", nil, failingResolve)
	transport := transportFor(local, time.Second)
	if transport.Proxy != nil {
		t.Error("a proxy would open a second, unconfigured target")
	}
	if transport.TLSClientConfig != nil {
		t.Error("a literal address needs no pinned server name")
	}

	named := guardFor(t, "https://inference.example.net:8080/v1", nil, failingResolve)
	secure := transportFor(named, 30*time.Second)
	if secure.TLSClientConfig == nil || secure.TLSClientConfig.ServerName != "inference.example.net" {
		t.Fatalf("the server name must stay pinned to the configured host: %+v", secure.TLSClientConfig)
	}
	if secure.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Error("the minimum TLS version is not set")
	}
	if secure.ResponseHeaderTimeout != 30*time.Second {
		t.Errorf("response header timeout = %v", secure.ResponseHeaderTimeout)
	}
}

// TestLeaveStatementFollowsTheRecordedAddress covers the statement itself. A
// listener outside the local ranges cannot be bound in a test, so the recorded
// address state is set directly.
func TestLeaveStatementFollowsTheRecordedAddress(t *testing.T) {
	_, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	adapter.guard.servedLocal.Store(false)
	if statement := adapter.leaveStatement(); !strings.Contains(statement, "left this machine") {
		t.Errorf("an order outside the local ranges must say so: %q", statement)
	}
	adapter.guard.servedLocal.Store(true)
	if statement := adapter.leaveStatement(); statement != "" {
		t.Errorf("a local order needs no statement: %q", statement)
	}
}

func TestLocalOrderCarriesNoLeaveStatement(t *testing.T) {
	_, endpoint := newStub(t)
	adapter := newTestAdapter(t, endpoint, nil)
	result, err := adapter.Infer(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range result.Uncertainties {
		if strings.Contains(statement, "left this machine") {
			t.Errorf("a local order was reported as leaving the machine: %v", result.Uncertainties)
		}
	}
	if !adapter.guard.local() {
		t.Error("the loopback endpoint must be recorded as local")
	}
}

func TestOrderToAStoppedEngineStaysUnsent(t *testing.T) {
	// A port that nothing listens on: the order never reached an inference
	// endpoint, so it stays retryable.
	adapter := newTestAdapter(t, "http://127.0.0.1:1/v1", func(cfg *Config) {
		cfg.CallTimeout = 2 * time.Second
	})
	_, err := adapter.Infer(context.Background(), request())
	var perr *provider.Error
	if !errors.As(err, &perr) {
		t.Fatalf("unexpected error type: %v", err)
	}
	if perr.Code != provider.CodeUnavailable || perr.Sent {
		t.Errorf("unexpected classification: %+v", perr)
	}
	if perr.Usage != nil {
		t.Errorf("an unsent failure must not report consumption: %+v", perr.Usage)
	}
	if adapter.Chats() != 1 {
		t.Errorf("the counter records the attempted request: %d", adapter.Chats())
	}
}
