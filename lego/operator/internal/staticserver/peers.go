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

package staticserver

import (
	"context"
	"errors"
	"io"
	stdlog "log"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// Peer routing (w37/m1135). The Service in front of the static-server
// replicas spreads requests over them, and each replica caches what it
// serves, so without routing every replica would fetch and cache every
// object: the pool would hold one replica's worth of distinct objects and
// fetch each of them once per replica. A replica therefore forwards a
// request for a site's path to the replica that owns the path, by rendezvous
// hashing (cachepolicy.Rendezvous, as the web services' cache tier routes) over
// the replicas the headless peers Service lists, and that replica serves it
// from its cache. The owner is the path's, whatever the coding asked for, so
// the pool fetches each object once and keeps one copy of it and its
// variants.
//
// The owner answers exactly as it would have answered the visitor: the
// forwarding replica sends the request on as the edge sent it, with the
// visitor's forwarding headers and address, and copies the answer back
// unchanged and unbuffered. A replica that cannot reach the owner before it
// answers serves the request itself.

const (
	// peerHopHeader marks a request one replica forwarded to another. Sent
	// by a peer it is served where it arrives, never forwarded again; from
	// anyone else it is dropped (ServeHTTP), and it never leaves the pool
	// (proxy.go).
	peerHopHeader = "X-Bex-Static-Hop"
	// peerRefreshEvery is how often the peers Service is looked up, give or
	// take a fifth, each lookup for at most peerLookupTimeout; a failed
	// forward looks it up at once, at most every peerRefreshMin.
	peerRefreshEvery  = 5 * time.Second
	peerLookupTimeout = 2 * time.Second
	peerRefreshMin    = time.Second
	// A peer is dialed for at most peerDialTimeout, and one that could not be
	// reached is passed over for peerDownFor, so a replica that died before
	// the Service dropped it costs one failed dial, not one a request.
	peerDialTimeout = 500 * time.Millisecond
	peerDownFor     = 5 * time.Second
	// peerHeaderTimeout bounds the wait for the owner's response headers:
	// longer than any fetch the owner makes for them (originFetchTimeout).
	peerHeaderTimeout = 60 * time.Second
)

// forwardedHeaders are what an httputil.ReverseProxy Rewrite drops from the
// request it sends, and the owner must read as the edge sent them: the
// external rewrite proxy passes X-Forwarded-Proto and X-Forwarded-For on
// (proxy.go).
var forwardedHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"}

// Peers is the set of static-server replicas a Handler routes requests among
// (UsePeers).
type Peers struct {
	// self is this replica's address, and host and port the peers Service's
	// name and port, which every replica serves on.
	self, host, port string
	lookup           func(ctx context.Context, host string) ([]string, error)
	members          atomic.Pointer[peerMembers]
	// down holds the peers a forward could not reach, until when they are
	// passed over.
	down       atomic.Pointer[map[string]time.Time]
	refreshNow chan struct{}
	proxy      *httputil.ReverseProxy
	metrics    atomic.Pointer[Metrics]
}

// peerMembers is one lookup's replicas: their addresses, sorted, self among
// them, and the IPs of the others, whose hop marker is honored.
type peerMembers struct {
	addrs   []string
	trusted map[netip.Addr]struct{}
}

// NewPeers routes among the replicas the service (host:port) resolves to,
// self being this replica's IP. Until the first lookup (Start) it knows only
// itself, so it serves every request where it arrives.
func NewPeers(service, self string) (*Peers, error) {
	host, port, err := net.SplitHostPort(service)
	if err != nil {
		return nil, err
	}
	ip, err := netip.ParseAddr(self)
	if err != nil {
		return nil, errors.New("staticserver: peer routing needs this replica's IP")
	}
	return newPeers(net.JoinHostPort(ip.Unmap().String(), port), host, port), nil
}

// newPeers routes among self and the replicas host resolves to, each serving
// on port.
func newPeers(self, host, port string) *Peers {
	p := &Peers{
		self:       self,
		host:       host,
		port:       port,
		lookup:     net.DefaultResolver.LookupHost,
		refreshNow: make(chan struct{}, 1),
	}
	p.setMembers(nil)
	p.down.Store(&map[string]time.Time{})
	p.proxy = &httputil.ReverseProxy{
		Rewrite: rewriteToPeer,
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: peerDialTimeout, KeepAlive: 30 * time.Second}).DialContext,
			DisableCompression:    true, // the owner's coding, as negotiated with the visitor
			MaxIdleConns:          256,
			MaxIdleConnsPerHost:   128,
			IdleConnTimeout:       90 * time.Second, // before the owner's own idle timeout
			ResponseHeaderTimeout: peerHeaderTimeout,
		},
		BufferPool: proxyBuffers{},
		// Every write reaches the visitor at once: a small unframed body
		// stays chunked (w6/214) and an event stream streams.
		FlushInterval:  -1,
		ErrorLog:       stdlog.New(io.Discard, "", 0),
		ModifyResponse: p.answered,
		ErrorHandler:   p.failed,
	}
	return p
}

// Start looks the peers up now and then every peerRefreshEvery until ctx
// ends. A lookup that fails keeps the last members.
func (p *Peers) Start(ctx context.Context) {
	p.refresh(ctx)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(jitter(peerRefreshEvery)):
			case <-p.refreshNow:
			}
			p.refresh(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(peerRefreshMin):
			}
		}
	}()
}

func jitter(d time.Duration) time.Duration {
	return d - d/5 + rand.N(2*d/5)
}

func (p *Peers) refresh(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, peerLookupTimeout)
	defer cancel()
	hosts, err := p.lookup(ctx, p.host)
	if err != nil {
		return
	}
	addrs := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if ip, err := netip.ParseAddr(h); err == nil {
			addrs = append(addrs, net.JoinHostPort(ip.Unmap().String(), p.port))
		}
	}
	p.setMembers(addrs)
}

// setMembers makes the replicas at peers (ip:port each), and self, the
// members.
func (p *Peers) setMembers(peers []string) {
	m := &peerMembers{addrs: []string{p.self}, trusted: map[netip.Addr]struct{}{}}
	for _, addr := range peers {
		ap, err := netip.ParseAddrPort(addr)
		if err != nil || addr == p.self {
			continue
		}
		m.trusted[ap.Addr().Unmap()] = struct{}{}
		m.addrs = append(m.addrs, addr)
	}
	slices.Sort(m.addrs)
	m.addrs = slices.Compact(m.addrs)
	p.members.Store(m)
	p.metrics.Load().peerCount(len(m.addrs))
}

// instrument reports p's members and forwards to m.
func (p *Peers) instrument(m *Metrics) {
	if p == nil || m == nil {
		return
	}
	p.metrics.Store(m)
	m.peerCount(len(p.members.Load().addrs))
}

// owner is the member that owns key, peers marked down passed over. Every
// replica with the same members agrees.
func (p *Peers) owner(key string) string {
	addrs, down, now := p.members.Load().addrs, *p.down.Load(), time.Now()
	if len(down) > 0 {
		addrs = slices.DeleteFunc(slices.Clone(addrs), func(addr string) bool { return now.Before(down[addr]) })
	}
	if owner := cachepolicy.Rendezvous(key, addrs); owner != "" {
		return owner
	}
	return p.self
}

// markDown passes over addr for peerDownFor, and looks the peers up again.
func (p *Peers) markDown(addr string) {
	now := time.Now()
	down := maps.Clone(*p.down.Load())
	maps.DeleteFunc(down, func(_ string, until time.Time) bool { return !now.Before(until) })
	down[addr] = now.Add(peerDownFor)
	p.down.Store(&down)
	select {
	case p.refreshNow <- struct{}{}:
	default:
	}
}

// fromPeer reports whether r arrived from a peer.
func (p *Peers) fromPeer(r *http.Request) bool {
	if p == nil {
		return false
	}
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	_, ok := p.members.Load().trusted[ap.Addr().Unmap()]
	return ok
}

// peerRequest is what a forwarded request carries to the proxy's hooks.
type peerRequest struct {
	owner string
	// local serves the request on this replica instead.
	local func()
}

type peerRequestKey struct{}

// forward hands r, a request for site's path, to the replica that owns the
// object it names (directPath), unless this one does or r is not for the
// site's own content (a GET or HEAD of a live site, no git metadata). A path
// answersEmptyMiss names no object, but its owner alone knows whether it has
// been answered (emptyCopy). It reports whether it answered r: with the owner's
// answer or, when the owner could not be reached, its own.
func (h *Handler) forward(w http.ResponseWriter, r *http.Request, site Site) bool {
	p := h.peers
	if p == nil || site.Unavailable || r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	requestPath := normalizePath(r.URL.Path)
	if hasGitSegment(requestPath) {
		return false
	}
	owner := p.owner(site.cacheKey(directPath(requestPath)))
	if owner == p.self {
		return false
	}
	req := &peerRequest{owner: owner, local: func() { h.serve(w, r, site, true) }}
	p.proxy.ServeHTTP(&peerWriter{ResponseWriter: w, rc: http.NewResponseController(w)},
		r.WithContext(context.WithValue(r.Context(), peerRequestKey{}, req)))
	return true
}

// rewriteToPeer addresses the request to its owner, as the edge sent it.
func rewriteToPeer(pr *httputil.ProxyRequest) {
	req := pr.In.Context().Value(peerRequestKey{}).(*peerRequest)
	pr.Out.URL.Scheme, pr.Out.URL.Host = "http", req.owner
	pr.Out.Host = pr.In.Host
	for _, name := range forwardedHeaders {
		if v, ok := pr.In.Header[name]; ok {
			pr.Out.Header[name] = v
		}
	}
	// The owner charges the request's fetches to the visitor (clientKey),
	// not to this replica.
	if pr.Out.Header.Get(trueClientIPHeader) == "" {
		if host, _, err := net.SplitHostPort(pr.In.RemoteAddr); err == nil {
			pr.Out.Header.Set(trueClientIPHeader, host)
		}
	}
	pr.Out.Header.Set(peerHopHeader, "1")
	// A GET or HEAD body means nothing to the owner.
	pr.Out.Body, pr.Out.ContentLength = nil, 0
	pr.Out.Header.Del("Content-Length")
}

func (p *Peers) answered(*http.Response) error {
	p.metrics.Load().peerForward(peerForwarded)
	return nil
}

// failed is a forward the owner did not answer: nothing has been written, so
// this replica serves the request itself, unless the visitor has left.
func (p *Peers) failed(_ http.ResponseWriter, out *http.Request, _ error) {
	req := out.Context().Value(peerRequestKey{}).(*peerRequest)
	if out.Context().Err() != nil {
		p.metrics.Load().peerForward(peerCanceled)
		return
	}
	p.markDown(req.owner)
	p.metrics.Load().peerForward(peerFallback)
	req.local()
}

// peerWriter writes a forwarded request's answer. Each write extends the
// connection's write deadline, as a streamed body's writes do (stream.go):
// the owner may stream a large file for longer than the server's
// WriteTimeout.
type peerWriter struct {
	http.ResponseWriter
	rc *http.ResponseController
}

func (w *peerWriter) WriteHeader(code int) {
	_ = w.rc.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	w.ResponseWriter.WriteHeader(code)
}

func (w *peerWriter) Write(p []byte) (int, error) {
	_ = w.rc.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	return w.ResponseWriter.Write(p)
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (w *peerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// proxyBuffers lends the peer proxy the external rewrite proxy's copy
// buffers (proxyCopyBufPool), so a forwarded answer allocates none.
type proxyBuffers struct{}

func (proxyBuffers) Get() []byte  { return *proxyCopyBufPool.Get().(*[]byte) }
func (proxyBuffers) Put(b []byte) { proxyCopyBufPool.Put(&b) }
