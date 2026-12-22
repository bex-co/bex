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

	"github.com/bex-co/bex/lego/operator/internal/edgecache"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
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
	}, gate: newFetchGate(maxConcurrentProxies, 0, maxSiteProxies), maxResponse: maxProxyResponseBytes, timeout: proxyTimeout}
}

// serveExternalRewrite proxies r to target and writes the answer, with the
// site's custom headers applied to it as to any response. Errors answer 502
// (an unreachable or refused destination), 508 (a loop), 413 (a body over
// the budget) or 503 (the site's or the server's proxies all in flight), and
// a response over its budget is aborted.
func (h *Handler) serveExternalRewrite(w http.ResponseWriter, r *http.Request, site Site, requestPath string, target *url.URL) {
	// Whatever the destination answers, or its failure, is the destination's,
	// never the object store's.
	noteOutcome(r, outcomeRewriteExternal)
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
	body := io.Reader(nil)
	if r.Body != nil && r.Body != http.NoBody {
		body = http.MaxBytesReader(w, r.Body, maxProxyBodyBytes)
	}
	out, err := http.NewRequestWithContext(ctx, r.Method, withVisitorQuery(target, r.URL.RawQuery).String(), body)
	if err != nil {
		serveSiteError(w, site, requestPath, http.StatusBadGateway, "bad gateway")
		return
	}
	if body != nil {
		out.ContentLength = r.ContentLength
	}
	for name, values := range r.Header {
		out.Header[name] = append([]string(nil), values...)
	}
	stripHopByHop(out.Header)
	out.Header.Del("X-Forwarded-Server") // the edge's pod name, not the visitor's (ADR103 F1)
	out.Header.Del(noAcceptEncodingHeader)
	out.Header.Del(peerHopHeader) // the pool's own marker (peers.go)
	out.Host = target.Host
	out.Header.Set(proxyHopHeader, "1")
	out.Header.Set("X-Forwarded-Host", r.Host)
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		out.Header.Set("X-Forwarded-Proto", proto)
	}

	resp, err := h.external.client.Do(out)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			serveSiteError(w, site, requestPath, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		serveSiteError(w, site, requestPath, http.StatusBadGateway, "bad gateway")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	hdr := w.Header()
	copyProxyResponseHeaders(hdr, resp.Header, site.PlatformHost)
	stripHopByHop(hdr)
	hdr.Del("Content-Length") // re-framed by the response writer below
	applyHeaders(hdr, site.Headers, requestPath)
	if site.PlatformHost {
		// Match setFileHeaders: platform-host HSTS cannot be downgraded or
		// suppressed by an upstream or custom header rule.
		hdr.Set("Strict-Transport-Security", defaultStrictTransportSecurity)
	}
	// Not one of the site's files: Render's edge reports such an answer as
	// it reports a web service's, whatever the destination sent (w4/m703).
	hdr.Set(edgecache.StatusHeader, "DYNAMIC")
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	copyProxyBody(w, r.Context(), resp.Body, h.external.maxResponse, shouldStreamProxyResponse(resp, hdr))
}

var proxyCopyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, proxyCopyBufferBytes)
		return &b
	},
}

// copyProxyResponseHeaders copies upstream response headers in canonical form,
// skipping platform-owned edge headers so an upstream cannot spoof routing or
// duplicate edge tracing headers. On the shared platform suffix (*.onbex.co),
// any Set-Cookie carrying a Domain attribute is dropped (matching applyHeaders),
// while host-only cookies and all custom-domain cookies pass through intact.
func copyProxyResponseHeaders(dst, src http.Header, platformHost bool) {
	for name, values := range src {
		canon := http.CanonicalHeaderKey(name)
		if _, owned := edgeOwnedHeaders[canon]; owned {
			continue
		}
		if canon == "Set-Cookie" && platformHost {
			for _, v := range values {
				if !appv1alpha1.CrossTenantSetCookie(canon, v) {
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
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified {
		return false
	}
	if resp.ContentLength < 0 {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(hdr.Get("Content-Type"))
	return err == nil && mediaType == "text/event-stream"
}

// copyProxyBody copies up to limit bytes from body to w, aborting via
// http.ErrAbortHandler if the upstream exceeds limit (ADR103 F3) or fails
// mid-stream while the client is still connected. When stream is true, headers
// and each written chunk are flushed incrementally via ResponseController.
func copyProxyBody(w http.ResponseWriter, clientCtx context.Context, body io.Reader, limit int64, stream bool) {
	var rc *http.ResponseController
	if stream {
		rc = http.NewResponseController(w)
		_ = rc.Flush()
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
				return
			}
			written += int64(n)
			if stream {
				_ = rc.Flush()
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) || clientCtx.Err() != nil {
				return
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
