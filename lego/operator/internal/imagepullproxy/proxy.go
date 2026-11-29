/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package imagepullproxy implements the TLS-passthrough HTTP CONNECT proxy
// described in docs/ADR125-stable-tenant-egress.md (D12). Tenant-node
// containerd, bex-operator, and bex-api tunnel external HTTPS OCI registry
// traffic through it so pulls and metadata checks leave from the published
// outbound IP set without terminating TLS or weakening ADR022 per-release
// registry credential isolation.
package imagepullproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

const (
	DefaultDialTimeout          = 10 * time.Second
	DefaultIdleTimeout          = 2 * time.Minute
	DefaultMaxTunnelDuration    = 30 * time.Minute
	DefaultMaxConcurrentTunnels = 256
)

// Config tunes the CONNECT proxy. Zero values use safe production defaults:
// TCP 443 only, netutil.SafeDialContext (denying every non-public IP at dial
// time), and bounded concurrency and lifetimes.
type Config struct {
	AllowedPorts         map[int]struct{}
	DialTimeout          time.Duration
	IdleTimeout          time.Duration
	MaxTunnelDuration    time.Duration
	MaxConcurrentTunnels int
	// DialContext overrides the upstream dialer for tests. Production leaves
	// it nil and gets netutil.SafeDialContext(DialTimeout).
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	Logger      *slog.Logger
}

// ParseAllowedPorts parses a comma-separated list of TCP port numbers (e.g.
// "443"). An empty value defaults to port 443 only.
func ParseAllowedPorts(raw string) (map[int]struct{}, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[int]struct{}{443: {}}, nil
	}
	ports := map[int]struct{}{}
	for part := range strings.SplitSeq(trimmed, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			return nil, fmt.Errorf("empty port entry in %q", raw)
		}
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid port %q in %q", p, raw)
		}
		ports[port] = struct{}{}
	}
	if len(ports) == 0 {
		return nil, fmt.Errorf("at least one allowed port is required")
	}
	return ports, nil
}

// Proxy is a TLS-passthrough HTTP CONNECT proxy with SSRF and resource guards.
type Proxy struct {
	allowedPorts      map[int]struct{}
	dialTimeout       time.Duration
	idleTimeout       time.Duration
	maxTunnelDuration time.Duration
	dialContext       func(ctx context.Context, network, addr string) (net.Conn, error)
	logger            *slog.Logger

	sem      chan struct{}
	draining atomic.Bool

	mu     sync.Mutex
	active map[net.Conn]struct{}
}

// New constructs a Proxy from cfg.
func New(cfg Config) *Proxy {
	allowed := maps.Clone(cfg.AllowedPorts)
	if len(allowed) == 0 {
		allowed = map[int]struct{}{443: {}}
	}
	dialTimeout := cfg.DialTimeout
	if dialTimeout <= 0 {
		dialTimeout = DefaultDialTimeout
	}
	idleTimeout := cfg.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = DefaultIdleTimeout
	}
	maxDuration := cfg.MaxTunnelDuration
	if maxDuration <= 0 {
		maxDuration = DefaultMaxTunnelDuration
	}
	maxConns := cfg.MaxConcurrentTunnels
	if maxConns <= 0 {
		maxConns = DefaultMaxConcurrentTunnels
	}
	dialFn := cfg.DialContext
	if dialFn == nil {
		dialFn = netutil.SafeDialContext(dialTimeout)
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Proxy{
		allowedPorts:      allowed,
		dialTimeout:       dialTimeout,
		idleTimeout:       idleTimeout,
		maxTunnelDuration: maxDuration,
		dialContext:       dialFn,
		logger:            logger,
		sem:               make(chan struct{}, maxConns),
		active:            map[net.Conn]struct{}{},
	}
}

// StartDrain marks /readyz unhealthy so endpoints drain before shutdown.
func (p *Proxy) StartDrain() {
	p.draining.Store(true)
}

// CloseActive closes every currently open hijacked tunnel connection.
func (p *Proxy) CloseActive() {
	p.mu.Lock()
	conns := make([]net.Conn, 0, len(p.active))
	for c := range p.active {
		conns = append(conns, c)
	}
	p.mu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

// ActiveTunnels reports the number of in-flight CONNECT tunnels.
func (p *Proxy) ActiveTunnels() int {
	return len(p.sem)
}

func (p *Proxy) track(conns ...net.Conn) func() {
	p.mu.Lock()
	for _, c := range conns {
		p.active[c] = struct{}{}
	}
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		for _, c := range conns {
			delete(p.active, c)
		}
		p.mu.Unlock()
	}
}

// ServeHTTP handles origin-form /healthz and /readyz probes and HTTP CONNECT
// tunnels. Every other method or forward-proxy HTTP request is rejected.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Host == "" && r.URL.Scheme == "" {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "ok\n")
			return
		case "/readyz":
			if p.draining.Load() {
				http.Error(w, "draining", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "ok\n")
			return
		}
	}
	if r.Method != http.MethodConnect {
		w.Header().Set("Allow", http.MethodConnect)
		http.Error(w, "only HTTP CONNECT is allowed", http.StatusMethodNotAllowed)
		return
	}

	target := r.Host
	if target == "" {
		target = r.URL.Host
	}
	host, portStr, err := net.SplitHostPort(target)
	if err != nil || host == "" {
		http.Error(w, "CONNECT target must be host:port", http.StatusBadRequest)
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		http.Error(w, "invalid target port", http.StatusBadRequest)
		return
	}
	if _, ok := p.allowedPorts[port]; !ok {
		w.Header().Set(netutil.ProxyErrorHeader, netutil.ProxyErrorDisallowedPort)
		http.Error(w, "target port is not allowed", http.StatusForbidden)
		return
	}
	if strings.EqualFold(host, "localhost") {
		w.Header().Set(netutil.ProxyErrorHeader, netutil.ProxyErrorBlockedAddress)
		http.Error(w, "target address is blocked", http.StatusForbidden)
		return
	}

	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
	default:
		http.Error(w, "proxy tunnel capacity reached", http.StatusServiceUnavailable)
		return
	}

	dialCtx, cancel := context.WithTimeout(r.Context(), p.dialTimeout)
	upstream, err := p.dialContext(dialCtx, "tcp", net.JoinHostPort(host, portStr))
	cancel()
	if err != nil {
		if errors.Is(err, netutil.ErrBlockedAddress) {
			w.Header().Set(netutil.ProxyErrorHeader, netutil.ProxyErrorBlockedAddress)
			http.Error(w, "target address is blocked", http.StatusForbidden)
			return
		}
		p.logger.Warn("upstream dial failed", "target", net.JoinHostPort(host, portStr), "error", err)
		http.Error(w, "upstream dial failed", http.StatusBadGateway)
		return
	}
	defer func() { _ = upstream.Close() }()

	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, clientRW, err := hj.Hijack()
	if err != nil {
		p.logger.Warn("hijack failed", "target", net.JoinHostPort(host, portStr), "error", err)
		return
	}
	defer func() { _ = clientConn.Close() }()

	untrack := p.track(clientConn, upstream)
	defer untrack()

	if err := clientConn.SetWriteDeadline(time.Now().Add(p.dialTimeout)); err != nil {
		return
	}
	if _, err := io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	p.relay(clientConn, clientRW, upstream)
}

func (p *Proxy) relay(clientConn net.Conn, clientRW *bufio.ReadWriter, upstream net.Conn) {
	maxDeadline := time.Now().Add(p.maxTunnelDuration)
	client := &deadlineConn{Conn: clientConn, idle: p.idleTimeout, max: maxDeadline}
	up := &deadlineConn{Conn: upstream, idle: p.idleTimeout, max: maxDeadline}
	client.bump()
	up.bump()

	var clientReader io.Reader = client
	if clientRW != nil && clientRW.Reader.Buffered() > 0 {
		// Drain any bytes the client pipelined immediately after CONNECT
		// (e.g. an early TLS ClientHello) before reading raw clientConn.
		clientReader = io.MultiReader(io.LimitReader(clientRW.Reader, int64(clientRW.Reader.Buffered())), client)
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := io.Copy(up, clientReader)
		finishSide(upstream, clientConn, err)
	})

	_, err := io.Copy(client, up)
	finishSide(clientConn, upstream, err)
	wg.Wait()
}

// finishSide half-closes dst's write direction on clean EOF so the peer can
// finish flushing, or closes both sides immediately on transport error/timeout.
func finishSide(dst, src net.Conn, copyErr error) {
	if copyErr == nil {
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
			return
		}
	}
	_ = dst.Close()
	_ = src.Close()
}

type deadlineConn struct {
	net.Conn
	idle time.Duration
	max  time.Time
}

func (c *deadlineConn) nextDeadline() time.Time {
	d := time.Now().Add(c.idle)
	if d.After(c.max) {
		return c.max
	}
	return d
}

func (c *deadlineConn) bump() {
	_ = c.SetDeadline(c.nextDeadline())
}

func (c *deadlineConn) Read(p []byte) (int, error) {
	_ = c.SetReadDeadline(c.nextDeadline())
	n, err := c.Conn.Read(p)
	if n > 0 {
		_ = c.SetReadDeadline(c.nextDeadline())
	}
	return n, err
}

func (c *deadlineConn) Write(p []byte) (int, error) {
	_ = c.SetWriteDeadline(c.nextDeadline())
	n, err := c.Conn.Write(p)
	if n > 0 {
		_ = c.SetWriteDeadline(c.nextDeadline())
	}
	return n, err
}
