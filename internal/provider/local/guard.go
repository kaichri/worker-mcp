package local

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// localNets are the ranges a local inference endpoint may legitimately live in:
// loopback, the private ranges of RFC 1918 and RFC 4193, and the carrier-grade
// NAT range that site meshes such as Tailscale assign.
var localNets = mustNets(
	"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	"100.64.0.0/10", "::1/128", "fc00::/7",
)

// forbiddenNets never carry a local inference endpoint, whatever the operator
// configures. Link-local addresses host the instance metadata service, which is
// the classic target of a server-side request forgery.
var forbiddenNets = mustNets(
	"0.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4",
	"::/128", "fe80::/10", "ff00::/12",
)

// refused marks a refusal by the local policy of this adapter. Nothing left the
// process, so the order is provably unsent and stays retryable.
var refused = errors.New("local: refused")

// unknownAddress marks an endpoint whose address could not be established. No
// connection was attempted, so the order is unsent as well.
var unknownAddress = errors.New("local: endpoint address unknown")

// endpointGuard restricts the transport of one adapter to the single origin the
// operator configured. It refuses every other host and port, including a
// redirect target, and refuses an address outside the permitted ranges even
// when the configured name resolves there.
type endpointGuard struct {
	host        string
	port        string
	dialTimeout time.Duration
	extra       []*net.IPNet
	resolve     func(ctx context.Context, host string) ([]string, error)
	// servedLocal records whether the address that answered last lay inside the
	// local ranges. One adapter serves one origin and orders run serially, so
	// the value describes the endpoint of the current order.
	servedLocal atomic.Bool
}

func newGuard(u *url.URL, allowed []string, dialTimeout time.Duration,
	resolve func(context.Context, string) ([]string, error)) (*endpointGuard, error) {
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		return nil, errors.New("local: endpoint must carry an explicit port")
	}
	if host == "" {
		return nil, errors.New("local: endpoint has no host")
	}
	g := &endpointGuard{host: strings.ToLower(host), port: port, dialTimeout: dialTimeout, resolve: resolve}
	if g.resolve == nil {
		resolver := &net.Resolver{}
		g.resolve = func(ctx context.Context, name string) ([]string, error) {
			return resolver.LookupHost(ctx, name)
		}
	}
	for _, raw := range allowed {
		netw, err := parseNet(raw)
		if err != nil {
			return nil, err
		}
		g.extra = append(g.extra, netw)
	}
	if ip := net.ParseIP(host); ip != nil {
		if err := g.permits(ip); err != nil {
			return nil, err
		}
		g.servedLocal.Store(isLocal(ip))
	}
	return g, nil
}

// permits rejects a forbidden address and any address outside the local or the
// additionally configured ranges.
func (g *endpointGuard) permits(ip net.IP) error {
	for _, netw := range forbiddenNets {
		if netw.Contains(ip) {
			return fmt.Errorf("%w: address %s is never a permitted endpoint target", refused, ip)
		}
	}
	if !isLocal(ip) {
		for _, netw := range g.extra {
			if netw.Contains(ip) {
				return nil
			}
		}
		return fmt.Errorf("%w: address %s is outside the permitted ranges", refused, ip)
	}
	return nil
}

// addresses resolves the configured host and returns only the permitted
// addresses. Resolving here and dialing the checked address afterwards closes
// the window a rebinding name would otherwise open.
func (g *endpointGuard) addresses(ctx context.Context, host, port string) ([]string, error) {
	if strings.ToLower(host) != g.host || port != g.port {
		return nil, fmt.Errorf("%w: only the configured endpoint may be dialed", refused)
	}
	if net.ParseIP(host) != nil {
		ip := net.ParseIP(host)
		if err := g.permits(ip); err != nil {
			return nil, err
		}
		return []string{net.JoinHostPort(host, port)}, nil
	}
	hosts, err := g.resolve(ctx, host)
	if err != nil {
		return nil, unknownAddress
	}
	var out []string
	for _, raw := range hosts {
		ip := net.ParseIP(raw)
		if ip == nil {
			continue
		}
		if g.permits(ip) != nil {
			continue
		}
		out = append(out, net.JoinHostPort(raw, port))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: none of the resolved addresses is permitted", refused)
	}
	return out, nil
}

// dial implements the dialer of the adapter. Only the first permitted address is
// tried: a second address would look like a second attempt of the order, and
// this adapter never attempts an order twice.
func (g *endpointGuard) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errors.New("local: malformed dial target")
	}
	targets, err := g.addresses(ctx, host, port)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: g.dialTimeout}
	conn, dialErr := dialer.DialContext(ctx, network, targets[0])
	if dialErr == nil {
		if address, _, splitErr := net.SplitHostPort(targets[0]); splitErr == nil {
			if ip := net.ParseIP(address); ip != nil {
				g.servedLocal.Store(isLocal(ip))
			}
		}
	}
	return conn, dialErr
}

// local reports whether the address that answered the last order lay inside the
// local ranges.
func (g *endpointGuard) local() bool { return g.servedLocal.Load() }

// isLocal reports whether the address lies in the ranges a local inference
// endpoint may live in without an explicit operator decision.
func isLocal(ip net.IP) bool {
	for _, netw := range localNets {
		if netw.Contains(ip) {
			return true
		}
	}
	return false
}

// transportFor builds the single-origin transport of one adapter. Redirects are
// never followed, no proxy is used, and the TLS server name is fixed to the
// configured host because the checked address is dialed as an address.
func transportFor(g *endpointGuard, callTimeout time.Duration) *http.Transport {
	var tlsConfig *tls.Config
	if net.ParseIP(g.host) == nil {
		tlsConfig = &tls.Config{ServerName: g.host, MinVersion: tls.VersionTLS12}
	}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           g.dial,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: callTimeout,
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          2,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

func parseNet(raw string) (*net.IPNet, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("local: empty network")
	}
	if _, netw, err := net.ParseCIDR(raw); err == nil {
		return netw, nil
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return nil, fmt.Errorf("local: %q is neither a network nor an address", raw)
	}
	bits := 32
	if ip.To4() == nil {
		bits = 128
	}
	mask := net.CIDRMask(bits, bits)
	return &net.IPNet{IP: ip.Mask(mask), Mask: mask}, nil
}

func mustNets(cidrs ...string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, raw := range cidrs {
		_, netw, err := net.ParseCIDR(raw)
		if err != nil {
			panic("local: bad built-in range " + raw)
		}
		out = append(out, netw)
	}
	return out
}
