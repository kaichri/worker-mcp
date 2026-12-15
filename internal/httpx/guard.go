// Package httpx guards the MCP endpoint before any expensive processing.
package httpx

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"worker-mcp/internal/auth"
)

type identityKey struct{}

// IdentityFromContext returns the authenticated caller, if any.
func IdentityFromContext(ctx context.Context) *auth.Identity {
	id, _ := ctx.Value(identityKey{}).(*auth.Identity)
	return id
}

// Guard enforces method, host, origin, authentication and rate limits. Scopes
// is the any-of list: a token needs at least one of them to reach the endpoint,
// and every tool enforces its own scope again.
type Guard struct {
	AllowedHosts   map[string]bool
	AllowedOrigins map[string]bool
	Store          *auth.Store
	Scopes         []string
	Limiter        *Limiter
	Logger         *slog.Logger
	Now            func() time.Time
}

// Wrap returns the guarded handler.
func (g *Guard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now
		if g.Now != nil {
			now = g.Now
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !g.hostAllowed(r.Host) {
			g.log(r, "host_rejected", "")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !g.originAllowed(origin) {
			g.log(r, "origin_rejected", "")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		identity, err := g.Store.Authenticate(r.Header.Get("Authorization"), now())
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="worker-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !g.scopeAllowed(identity) {
			g.log(r, "scope_rejected", identity.Client)
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if g.Limiter != nil {
			if ok, retry := g.Limiter.Allow(identity.Client, now()); !ok {
				w.Header().Set("Retry-After", formatSeconds(retry))
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, identity)))
	})
}

func (g *Guard) scopeAllowed(identity *auth.Identity) bool {
	if len(g.Scopes) == 0 {
		return false
	}
	for _, scope := range g.Scopes {
		if identity.Has(scope) {
			return true
		}
	}
	return false
}

func (g *Guard) hostAllowed(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	candidates := []string{host}
	if h, _, err := net.SplitHostPort(host); err == nil {
		candidates = append(candidates, h)
	}
	for _, candidate := range candidates {
		for _, form := range hostForms(candidate) {
			if g.AllowedHosts[form] {
				return true
			}
		}
	}
	return false
}

// hostForms returns the bracketed and the bare form of an IPv6 literal so that
// an allowlist entry matches with and without a port.
func hostForms(host string) []string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return []string{host, host[1 : len(host)-1]}
	}
	if strings.Contains(host, ":") {
		return []string{host, "[" + host + "]"}
	}
	return []string{host}
}

func (g *Guard) originAllowed(origin string) bool {
	return g.AllowedOrigins[strings.ToLower(strings.TrimSpace(origin))]
}

func (g *Guard) log(r *http.Request, event, client string) {
	if g.Logger == nil {
		return
	}
	g.Logger.Warn("request rejected", "event", event, "client", client, "path", r.URL.Path)
}

func formatSeconds(d time.Duration) string {
	seconds := int(d.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return itoa(seconds)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// Limiter is a per-client fixed window rate limiter.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	clients map[string]*bucket
}

type bucket struct {
	start time.Time
	count int
}

// NewLimiter creates a limiter allowing limit requests per window.
func NewLimiter(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, clients: make(map[string]*bucket)}
}

// Allow reports whether a request may proceed and how long to wait otherwise.
func (l *Limiter) Allow(client string, now time.Time) (bool, time.Duration) {
	if l == nil || l.limit <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.clients) > 256 {
		for key, b := range l.clients {
			if now.Sub(b.start) > 2*l.window {
				delete(l.clients, key)
			}
		}
	}
	b, ok := l.clients[client]
	if !ok || now.Sub(b.start) >= l.window {
		l.clients[client] = &bucket{start: now, count: 1}
		return true, 0
	}
	if b.count >= l.limit {
		return false, l.window - now.Sub(b.start)
	}
	b.count++
	return true, 0
}
