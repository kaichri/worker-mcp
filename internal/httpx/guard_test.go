package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"worker-mcp/internal/auth"
)

func newGuard(t *testing.T, limit int) *Guard {
	t.Helper()
	expires := time.Unix(1_800_000_000, 0)
	store, err := auth.NewStore([]auth.Entry{
		{Client: "codex", Hash: auth.HashToken("exec-token"), Scopes: []string{auth.ScopeExecute}, ExpiresAt: expires},
		{Client: "reader", Hash: auth.HashToken("read-token"), Scopes: []string{auth.ScopeRead}, ExpiresAt: expires},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Guard{
		AllowedHosts:   map[string]bool{"worker.example": true, "127.0.0.1": true},
		AllowedOrigins: map[string]bool{"https://app.example": true},
		Store:          store,
		Scopes:         []string{auth.ScopeExecute},
		Limiter:        NewLimiter(limit, time.Minute),
		Now:            func() time.Time { return time.Unix(1_700_000_000, 0) },
	}
}

func guarded(t *testing.T, g *Guard) http.Handler {
	t.Helper()
	return g.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := IdentityFromContext(r.Context())
		if id == nil {
			t.Error("handler ran without an identity")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(id.Client))
	}))
}

func do(t *testing.T, h http.Handler, method, host, origin, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://worker.example/mcp", nil)
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGuardAllowsAuthenticatedPost(t *testing.T) {
	h := guarded(t, newGuard(t, 10))
	rec := do(t, h, http.MethodPost, "worker.example", "", "exec-token")
	if rec.Code != http.StatusOK || rec.Body.String() != "codex" {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
}

func TestGuardRejects(t *testing.T) {
	h := guarded(t, newGuard(t, 10))
	cases := []struct {
		name   string
		method string
		host   string
		origin string
		token  string
		status int
	}{
		{"get", http.MethodGet, "worker.example", "", "exec-token", http.StatusMethodNotAllowed},
		{"delete", http.MethodDelete, "worker.example", "", "exec-token", http.StatusMethodNotAllowed},
		{"foreign host", http.MethodPost, "evil.example", "", "exec-token", http.StatusForbidden},
		{"foreign origin", http.MethodPost, "worker.example", "https://evil.example", "exec-token", http.StatusForbidden},
		{"missing token", http.MethodPost, "worker.example", "", "", http.StatusUnauthorized},
		{"wrong token", http.MethodPost, "worker.example", "", "nope", http.StatusUnauthorized},
		{"wrong scope", http.MethodPost, "worker.example", "", "read-token", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, tc.method, tc.host, tc.origin, tc.token)
			if rec.Code != tc.status {
				t.Errorf("status %d, want %d", rec.Code, tc.status)
			}
		})
	}
}

func TestGuardRejectsHostWithPort(t *testing.T) {
	h := guarded(t, newGuard(t, 10))
	if rec := do(t, h, http.MethodPost, "worker.example:8080", "", "exec-token"); rec.Code != http.StatusOK {
		t.Errorf("host with matching name and port rejected: %d", rec.Code)
	}
	if rec := do(t, h, http.MethodPost, "evil.example:8080", "", "exec-token"); rec.Code != http.StatusForbidden {
		t.Errorf("foreign host with port accepted: %d", rec.Code)
	}
}

func TestGuardMatchesIPv6WithAndWithoutPort(t *testing.T) {
	g := newGuard(t, 10)
	g.AllowedHosts = map[string]bool{"[::1]": true, "localhost": true}
	cases := map[string]bool{
		"[::1]":             true,
		"[::1]:8080":        true,
		"[::1]:18082":       true,
		"localhost":         true,
		"localhost:8080":    true,
		"[::2]":             false,
		"[::2]:8080":        false,
		"evil.example:8080": false,
		"":                  false,
		"127.0.0.1:8080":    false,
	}
	for host, want := range cases {
		if got := g.hostAllowed(host); got != want {
			t.Errorf("hostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestGuardUnauthorizedAdvertisesScheme(t *testing.T) {
	h := guarded(t, newGuard(t, 10))
	rec := do(t, h, http.MethodPost, "worker.example", "", "")
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer realm="worker-mcp"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
}

func TestGuardRejectsExpiredToken(t *testing.T) {
	g := newGuard(t, 10)
	store, err := auth.NewStore([]auth.Entry{{
		Client: "codex", Hash: auth.HashToken("exec-token"), Scopes: []string{auth.ScopeExecute},
		ExpiresAt: time.Unix(1_600_000_000, 0),
	}})
	if err != nil {
		t.Fatal(err)
	}
	g.Store = store
	if rec := do(t, guarded(t, g), http.MethodPost, "worker.example", "", "exec-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired token status = %d, want 401", rec.Code)
	}
}

func TestGuardRateLimitsPerClient(t *testing.T) {
	h := guarded(t, newGuard(t, 2))
	for i := 0; i < 2; i++ {
		if rec := do(t, h, http.MethodPost, "worker.example", "", "exec-token"); rec.Code != http.StatusOK {
			t.Fatalf("request %d rejected: %d", i, rec.Code)
		}
	}
	rec := do(t, h, http.MethodPost, "worker.example", "", "exec-token")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("missing Retry-After header")
	}
	if other := do(t, h, http.MethodPost, "worker.example", "", "read-token"); other.Code != http.StatusForbidden {
		t.Errorf("second client must be judged on scope, got %d", other.Code)
	}
}

func TestLimiterResetsWindow(t *testing.T) {
	l := NewLimiter(1, time.Minute)
	start := time.Unix(0, 0)
	if ok, _ := l.Allow("c", start); !ok {
		t.Fatal("first request rejected")
	}
	if ok, _ := l.Allow("c", start.Add(30*time.Second)); ok {
		t.Fatal("second request in window accepted")
	}
	if ok, _ := l.Allow("c", start.Add(61*time.Second)); !ok {
		t.Fatal("request after window rejected")
	}
}
