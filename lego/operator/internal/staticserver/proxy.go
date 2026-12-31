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
	"cmp"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
	"github.com/bex-co/bex/lego/operator/internal/notserving"
	"github.com/bex-co/bex/lego/types/netutil"
)

// External rewrites (w8/184). Render's redirects-and-rewrites page says a
// rewrite's destination "can be either a path or a full, publicly accessible
// URL", and serves the destination's content at the original path: the way a
// static frontend reaches its API without CORS. The static server therefore
// fetches the expanded URL itself, for any method, and streams the answer back.
//
// The fetch is the server-side-request-forgery surface of the product, so it is
// closed three ways: validation refuses a literal non-public host when a rule is
// saved; the dialer resolves the host, refuses every non-public address
// (loopback, private, link-local and metadata ranges, cluster-internal names
// resolve to private addresses) and dials the checked address, so a DNS answer
// cannot change between check and use; and the proxy never follows a redirect
// (it passes the 3xx through, so the browser decides), never re-enters the
// platform's own static hosts, and carries a hop marker that refuses a loop.

const (
	// proxyHopHeader marks a request this server proxied, so a destination that
	// leads back here is refused instead of amplified.
	proxyHopHeader = "X-Bex-Static-Proxy"
	// maxProxyBodyBytes bounds a proxied request body, and maxProxyResponseBytes
	// the response streamed back: the static budgets, not an open relay.
	maxProxyBodyBytes     = 32 << 20
	maxProxyResponseBytes = 64 << 20
	proxyTimeout          = 60 * time.Second
	// maxConcurrentProxies bounds proxied requests in flight on one server and
	// maxSiteProxies those of one site (ADR103 F2): a loop through a service
	// that drops the hop marker, or a site used as an open relay, holds one
	// slot per request for up to proxyTimeout, and must not take the rest.
	maxConcurrentProxies = 256
	maxSiteProxies       = 32
	proxyCopyBufferBytes = 32 << 10
)

// hopByHop are the headers a proxy must not forward (RFC 9110 §7.6.1).
var hopByHop = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
	"Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// externalProxy fetches an external rewrite destination.
type externalProxy struct {
	client *http.Client
	gate   *fetchGate
	// encodes bounds the answers being encoded and encoding has them take turns
	// at it (proxyencoding.go).
	encodes  *fetchGate
	encoding sync.Mutex
	// maxResponse bounds the response streamed back (maxProxyResponseBytes).
	maxResponse int64
	// timeout bounds the whole upstream request and response copy (proxyTimeout).
	timeout time.Duration
}

// newExternalProxy builds the proxy over the platform's SSRF dialer; unsafe
// decides which resolved addresses are refused (netutil.UnsafeOriginIP in
// production, a looser one in tests that dial a loopback server).
func newExternalProxy(unsafe func(net.IP) bool) *externalProxy {
	return &externalProxy{client: &http.Client{
		Transport: &http.Transport{
			DialContext:           netutil.SafeDialContextFunc(10*time.Second, unsafe),
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       30 * time.Second,
		},
		// A redirect is the destination's answer, not this server's to follow: it
		// would be a second, unvalidated destination.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	},
		gate:        newFetchGate(maxConcurrentProxies, 0, maxSiteProxies),
		encodes:     newFetchGate(maxConcurrentRewriteEncodes, 0, maxSiteRewriteEncodes),
		maxResponse: maxProxyResponseBytes, timeout: proxyTimeout}
}

// serveExternalRewrite proxies r to target and relays the answer as Render does
// (captured 2026-12-31 on 116 rewrites of 81 sites, w8-routine/593,
// docs/render-artifacts/edge-headers.md § An external rewrite's answer): the
// destination's own fields, HSTS or its absence included, and neither a header
// rule of the site's nor its platform host's HSTS default, so a rule for the
// site's pages never replaces what its API says. The fields the CDN writes are
// the only ones that differ: its cache status (defaultCacheStatus: it stores no
// such answer, whatever the Cache-Control allows), its Vary (relayVary), a
// Cache-Control where a destination elsewhere sent none, those of the encoding
// of an answer that came unencoded (encodeRewrite) and those of the first answer
// for a path (firstRelayed), all in that CDN's order (listRelayedOrder). Errors
// answer 502 (an unreachable or refused destination, serveRewriteError), 508 (a
// loop), 413 (a body over the budget) or 503 (the site's or the server's proxies
// all in flight), and a response over its budget is aborted.
func (h *Handler) serveExternalRewrite(w http.ResponseWriter, r *http.Request, site Site, requestPath string, target *url.URL) {
	// Whatever the destination answers, or its failure, is the destination's,
	// never the object store's.
	noteOutcome(r, outcomeRewriteExternal)
	site.Headers = nil // no answer below carries one, an error of ours included
	if r.Header.Get(proxyHopHeader) != "" {
		serveSiteError(w, site, requestPath, http.StatusLoopDetected, "rewrite loop")
		return
	}
	// A destination on one of the platform's own static hosts would re-enter this
	// server for another tenant's site; refuse it by name, ahead of any dial.
	if _, own := h.resolver.Resolve(hostOnly(target.Host)); own {
		serveSiteError(w, site, requestPath, http.StatusLoopDetected, "rewrite loop")
		return
	}

	if !h.external.gate.acquire(site.AppID) {
		h.metrics.shed(shedExternalProxy)
		serveSiteBusy(w, r, site, requestPath)
		return
	}
	defer h.external.gate.release(site.AppID)

	ctx, cancel := context.WithTimeout(r.Context(), cmp.Or(h.external.timeout, proxyTimeout))
	defer cancel()
	first, method := h.firstRelayed(r, site), r.Method
	if first {
		method = http.MethodGet
	}
	out, err := newRewriteRequest(ctx, w, r, method, target)
	if err != nil {
		serveRewriteError(w, r)
		return
	}

	resp, err := h.external.client.Do(out)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			serveSiteError(w, site, requestPath, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		serveRewriteError(w, r)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusSwitchingProtocols {
		serveRewriteError(w, r)
		return
	}

	hdr := w.Header()
	copyProxyResponseHeaders(hdr, resp.Header, site.PlatformHost)
	stripHopByHop(hdr)
	enc := h.encodeRewrite(r, site, resp, hdr)
	defer enc.release()
	elsewhere := !site.onPlatform(target.Hostname())
	order := relayedOrder{
		status:    elsewhere && resp.Header.Get(cachepolicy.StatusHeader) != "",
		ray:       elsewhere && resp.Header.Get("Cf-Ray") != "",
		ownVary:   relayVary(hdr, r),
		rangesOut: enc.unframed && resp.Header.Get("Accept-Ranges") != "",
		weakened:  hdr.Get("Etag") != resp.Header.Get("Etag"),
	}
	if reads(r) {
		hdr.Del("Age") // that of the destination's cache, which Render's CDN leaves out (w8-routine/595)
	}
	// Render adds it where the destination runs outside the region its static
	// sites are served from. Every service of bex's runs beside this server
	// (ADR128 D5), so there it is a destination that is not bex's.
	if len(hdr.Values("Cache-Control")) == 0 && elsewhere {
		hdr.Set("Cache-Control", "max-age=0")
	}
	// The length of an answer encoded here is known only as its header goes out.
	writeHeader := func() {
		if first && resp.StatusCode == http.StatusOK {
			order.addRanges(hdr, resp, enc.unframed)
		}
		listRelayedOrder(hdr, r, resp.StatusCode, order)
		w.WriteHeader(resp.StatusCode)
	}
	stream := shouldStreamProxyResponse(resp, hdr)
	// A HEAD has nothing more to read but the length its body would have encoded.
	if r.Method == http.MethodHead && (method == http.MethodHead || enc.coding == "" || stream) {
		writeHeader()
		return
	}
	if enc.coding == "" {
		writeHeader()
		if copyProxyBody(w, http.NewResponseController(w), r.Context(), resp.Body, h.external.maxResponse, stream) && enc.unframed {
			flushUnframed(w)
		}
		return
	}
	answer := newEncodedAnswer(w, writeHeader, enc.coding, h.external)
	if copyProxyBody(answer, answer, r.Context(), resp.Body, h.external.maxResponse, stream) {
		_ = answer.Close()
	}
}

// newRewriteRequest is the request, with method, that an external rewrite of r to
// target asks its destination: r's own fields and body, less what is the edge's,
// this server's or the connection's.
func newRewriteRequest(ctx context.Context, w http.ResponseWriter, r *http.Request, method string, target *url.URL) (*http.Request, error) {
	body := io.Reader(nil)
	if r.Body != nil && r.Body != http.NoBody {
		body = http.MaxBytesReader(w, r.Body, maxProxyBodyBytes)
	}
	out, err := http.NewRequestWithContext(ctx, method, withVisitorQuery(target, r.URL.RawQuery).String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		out.ContentLength = r.ContentLength
	}
	for name, values := range r.Header {
		out.Header[name] = append([]string(nil), values...)
	}
	stripHopByHop(out.Header)
	if protocol := r.Header.Get("Upgrade"); protocol != "" {
		out.Header.Set("Connection", "Upgrade")
		out.Header.Set("Upgrade", protocol)
	}
	out.Header.Del("X-Forwarded-Server") // the edge's pod name, not the visitor's (ADR103 F1)
	out.Header.Del(noAcceptEncodingHeader)
	out.Header.Del(peerHopHeader) // the pool's own marker (peers.go)
	out.Host = target.Host
	out.Header.Set(proxyHopHeader, "1")
	out.Header.Set("X-Forwarded-Host", r.Host)
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		out.Header.Set("X-Forwarded-Proto", proto)
	}
	return out, nil
}

// routingRewriteError is Render's X-Render-Routing on the answer to a rewrite
// whose destination gave none.
const routingRewriteError = "rewrite-error"

// serveRewriteError answers a rewrite whose destination gave no answer, one that
// cannot be reached, that the dialer refuses or that ran out of time, as Render
// does: an empty 502 that names itself in X-Render-Routing (captured 2026-12-31
// on 26 static sites, w8-routine/593). So does an Upgrade no rewrite carries: a
// WebSocket its destination opens, which Render's static sites pass on for none,
// and any other protocol asked of a destination that speaks HTTP/2, which Go's
// client refuses to send there, Render's as this one (w8-routine/595).
//
// Its fields read by name, then cf-cache-status and Cloudflare's Server, and its
// Vary ahead of them to a GET over HTTP/1.1 and a PUT, or between those two. A
// HEAD's names no length.
func serveRewriteError(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	hdr.Set(notserving.RoutingHeader, routingRewriteError)
	if r.Method != http.MethodHead || r.Header.Get("Upgrade") != "" {
		hdr.Set("Content-Length", "0")
	}
	relayVary(hdr, r)
	if r.Method == http.MethodPut || r.Method == http.MethodGet && r.Header.Get(edgeHTTP2Header) == "" {
		listEdgeOrder(hdr, []string{ownVaryName}, []string{cacheStatusKey, serverKey})
	} else {
		listEdgeOrder(hdr, nil, []string{cacheStatusKey, ownVaryName, serverKey})
	}
	w.WriteHeader(http.StatusBadGateway)
}

// relayVary writes a relayed answer's Vary as Render's CDN does on a GET, a HEAD
// and a PUT, whatever the status and the client's Accept-Encoding (222 answers
// of 37 rewrites, captured 2026-12-31, w8-routine/593): an answer with none
// reads accept-encoding, one whose first line names neither that nor "*" reads
// that line with it, the lines after it left out, and any other keeps its own.
// An answer to another method, or to an Upgrade (w8-routine/595), keeps its own
// too. It reports whether the Vary is all the CDN's.
func relayVary(hdr http.Header, r *http.Request) (own bool) {
	if !reads(r) && r.Method != http.MethodPut || r.Header.Get("Upgrade") != "" {
		return false
	}
	vary := hdr.Values("Vary")
	switch {
	case len(vary) == 0:
		hdr.Set("Vary", "accept-encoding")
		return true
	case !coversAcceptEncoding(vary[:1]):
		hdr.Set("Vary", vary[0]+", accept-encoding")
	}
	return false
}

var proxyCopyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, proxyCopyBufferBytes)
		return &b
	},
}

// copyProxyResponseHeaders copies upstream response headers in canonical form,
// skipping those the edge writes over any origin's (edgeWrittenHeaders). A
// destination behind an edge like Render's relays what that edge added, as on
// Render: its X-Render-Origin-Server, its X-Render-Routing and its Rndr-Id, a
// second value beside this request's. On the shared platform suffix (*.onbex.co),
// any Set-Cookie carrying a Domain attribute is dropped (matching applyHeaders),
// while host-only cookies and all custom-domain cookies pass through intact.
func copyProxyResponseHeaders(dst, src http.Header, platformHost bool) {
	for name, values := range src {
		canon := http.CanonicalHeaderKey(name)
		if _, written := edgeWrittenHeaders[canon]; written {
			continue
		}
		if canon == "Set-Cookie" && platformHost {
			for _, v := range values {
				if !crossTenantSetCookie(canon, v) {
					dst[canon] = append(dst[canon], v)
				}
			}
			continue
		}
		dst[canon] = append(dst[canon], values...)
	}
}

// shouldStreamProxyResponse reports whether resp should flush headers and each
// body chunk immediately: SSE (text/event-stream) or unknown-length / chunked
// streaming bodies, excluding bodyless 204/304 answers.
func shouldStreamProxyResponse(resp *http.Response, hdr http.Header) bool {
	if bodyless(resp.StatusCode) {
		return false
	}
	if resp.ContentLength < 0 {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(hdr.Get("Content-Type"))
	return err == nil && mediaType == "text/event-stream"
}

// bodyless reports whether an answer under code never has a body.
func bodyless(code int) bool {
	return code == http.StatusNoContent || code == http.StatusNotModified
}

// copyProxyBody copies up to limit bytes from body to w, aborting via
// http.ErrAbortHandler if the upstream exceeds limit (ADR103 F3) or fails
// mid-stream while the client is still connected, and reports whether it copied
// the whole. When stream is true, headers and each written chunk are flushed
// incrementally.
func copyProxyBody(w io.Writer, flusher interface{ Flush() error }, clientCtx context.Context, body io.Reader, limit int64, stream bool) bool {
	if stream {
		_ = flusher.Flush()
	}
	bp := proxyCopyBufPool.Get().(*[]byte)
	defer proxyCopyBufPool.Put(bp)
	buf := *bp
	var written int64
	for {
		rem := limit - written
		readMax := int64(len(buf))
		if rem < readMax {
			readMax = rem + 1
		}
		n, rerr := body.Read(buf[:readMax])
		if n > 0 {
			if int64(n) > rem {
				panic(http.ErrAbortHandler)
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return false
			}
			written += int64(n)
			if stream {
				_ = flusher.Flush()
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return true
			}
			if clientCtx.Err() != nil {
				return false
			}
			panic(http.ErrAbortHandler)
		}
	}
}

// withVisitorQuery joins the destination's own query with the visitor's, for
// an external rewrite's upstream request and a redirect's Location.
func withVisitorQuery(target *url.URL, visitorQuery string) *url.URL {
	u := *target
	switch {
	case u.RawQuery == "":
		u.RawQuery = visitorQuery
	case visitorQuery != "":
		u.RawQuery += "&" + visitorQuery
	}
	return &u
}

func stripHopByHop(h http.Header) {
	// Names the Connection header lists are hop-by-hop too.
	for _, value := range h.Values("Connection") {
		for name := range strings.SplitSeq(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopByHop {
		h.Del(name)
	}
}
