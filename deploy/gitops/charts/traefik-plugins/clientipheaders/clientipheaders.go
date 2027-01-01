// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package clientipheaders is a Traefik local HTTP middleware on the tenant
// entrypoints (w8/m123). On Render every web service sits behind Cloudflare,
// which overwrites CF-Connecting-IP and True-Client-IP with the real client,
// and Render tells apps to trust them. Traefik rewrites only its own
// X-Forwarded-*/X-Real-IP set, so without this an app trusted whatever the
// caller sent. Every request leaves here with True-Client-IP naming the real
// client: the TCP peer (after PROXY protocol), or Cloudflare's CF-Connecting-IP
// when the peer is a Cloudflare edge — a tenant custom domain behind its own
// Cloudflare proxy.
//
// A request from any other peer gets the Cloudflare headers a Render app
// receives (w4/m687, docs/render-artifacts/edge-headers.md): CF-Connecting-IP,
// CF-IPCountry (country.go), CF-Ray, CF-Visitor and CDN-Loop, whatever the
// caller sent, and its answer carries the same cf-ray. Render's edge refuses a
// caller's own CF-Connecting-IP from outside Cloudflare with 403 "error code:
// 1000" unless the request carries a CDN-Loop too; this edge replaces either,
// and has the access log record which it was (connectingIPClaimHeader,
// w4/m687/t004). A path that
// decodes to a NUL never reaches a route: Cloudflare answers it with its own
// 400 page on every Render host (w8-routine/488). Nor does a path that climbs
// above the root, TRACE, a method Cloudflare does not pass, or a request with
// more header fields than it takes (w8-routine/498, edgeRefusal). No request
// log lists them, as Render's does not (w8-routine/509, edgeRefusalHeader).
//
// It also gives every request Render's Rndr-Id (w8/m125): a fresh id on the
// request to the app and on the response, which the access log keeps, so a
// request line and the app lines that log the header share one searchable
// value. A caller's Rndr-Id is replaced, never trusted.
//
// And Render's X-Request-Start (w8/196): the time the request reached the edge,
// in microseconds since the Unix epoch, which New Relic, AppSignal, Scout and
// Judoscale read to report request-queue time (Judoscale autoscales on it), or
// once the edge has held its body, the time it passed on (holdBody). A
// caller's value is replaced, never trusted, but on a WebSocket's handshake,
// which Render's edge stamps no time on: the app reads the caller's own there,
// or none (w8-routine/580).
//
// Traefik's entrypoints keep a caller's X-Forwarded-* (w8/402), so that
// X-Forwarded-For reaches the app as the caller's list with the client
// appended, as on Render. This sanitizer rewrites or removes every other
// forwarded header, so the app sees what Traefik set for an untrusted caller.
//
// A second instance, configured with originServer, sits in each web service's
// own route (w8/321): Render's edge never hands a web service's Server header
// to clients. It moves the value to X-Render-Origin-Server, and names "Render"
// there when the app sent none. Static sites and platform hosts carry no
// such instance, as Render's static sites carry no such header. It also
// answers with the request's cf-ray whatever the app sent, and with
// cf-cache-status DYNAMIC when the service's edge cache did not set one, as
// Render's edge does (w4/m687). It names the service whose pages have hints
// (edgeHintsKey, w8-routine/m1006).
//
// A third, configured with httpsRedirect, leads every tenant host's route
// and the unknown-host fallback (w8/357): it redirects plain HTTP to HTTPS
// with Render's status codes, which Traefik's own redirectScheme cannot send.
// Its redirects carry Render's cf-cache-status and no Rndr-Id (w4/m703); with
// staticSite it fronts a static site, whose 301s read BYPASS and vary by
// encoding, with platformFallback it fronts the unknown host's 404, which it
// marks too, with dropRndrID it drops Rndr-Id from a suspended service's
// passed-through HTTPS answer where Render sends none (w4/755), and with
// redirectHosts it is the redirecting half of a www/apex pair, sending HTTPS
// on to the canonical host (w4/m966). An HTTPS request it passes on waits
// there until its body has arrived, as on Render (holdBody, w8-routine/525),
// and over HTTP/1.0 its answer keeps a connection that asks for keep-alive
// when it has a length, as Render's does (keepAlive, w8-routine/532).
//
// A fourth, configured with staticSite, sits in each static site's route
// (w8/363): it tells the static server which requests came with no
// Accept-Encoding, which Traefik's forwarder otherwise hides by asking for
// gzip itself, and which came over HTTP/2, and has bex's Traefik build write
// each answer in the order the static server lists, as Render's static sites'
// cache writes it (w8-routine/537), and names the site whose pages have hints
// (w8-routine/m1006). With the static site's redirect, it also
// refuses a request carrying as many header fields as Render's static sites
// refuse, one fewer than its web services take (staticSiteFieldsRefused).
//
// A fifth, configured with submitRateLimitKey, sits ahead of each RateLimit on
// Kratos's self-service submits (charts/kratos-submit-limits) and names the
// client that budget counts (submitKey, docs/ADR012-auth.md §8h).
package bex_client_ip_headers

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/fnv"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// cloudflareRanges is Cloudflare's published edge address space. It must equal
// lego/backend/internal/core/proxiedhosts.go's cloudflareRanges;
// scripts/gitops-validate.sh fails when the two drift.
var cloudflareRanges = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

// cloudflareHeaders are the client-describing headers Cloudflare sets; only a
// Cloudflare peer may pass them on, and the edge sets its own for any other.
// Keys are as hyphenated leaves them, in lower case. CDN-Loop is not here:
// Cloudflare keeps a caller's list and adds itself (cdnLoop).
var cloudflareHeaders = map[string]bool{
	"cf-connecting-ip": true, "cf-connecting-ipv6": true, "cf-ipcountry": true,
	"cf-ray": true, "cf-visitor": true, "cf-worker": true,
}

// alwaysStripped never comes from a party bex trusts; True-Client-IP, Rndr-Id
// and X-Request-Start are rewritten below (a WebSocket's keeps the caller's
// X-Request-Start), edgeRefusalHeader is set only on a refusal,
// connectingIPClaimHeader only once the app has answered, and submitKeyHeader
// only on the way to Kratos.
var alwaysStripped = map[string]bool{"x-client-ip": true, "true-client-ip": true, "rndr-id": true, "x-request-start": true, "x-bex-edge-refusal": true, "x-bex-connecting-ip-claim": true, "x-bex-submit-rate-limit-key": true}

// edgeRefusalHeader marks, in the request the access log records, a request
// the edge answered itself (edgeRefusal, staticSiteFieldsRefused). On Render
// Cloudflare answers it before Render's proxy, whose request log never lists
// it, so the log shipper drops its line (w8-routine/509). It reaches no app
// and no answer, and a caller's is dropped. It must be a header Traefik's
// access log keeps and the shipper reads;
// scripts/gitops-checks/traefik-entrypoints-sanitize-client-identity.sh
// fails when the three drift.
const edgeRefusalHeader = "X-Bex-Edge-Refusal"

// connectingIPClaimHeader marks, in the request the access log records, one
// that came from outside Cloudflare with a CF-Connecting-IP of its own, so
// that what refusing it would hit is known before the edge refuses it
// (w4/m687/t004): "refuse" where Render's edge answers 403, and "pass" where
// the request also carries a CDN-Loop, as one that a proxy behind Cloudflare
// or behind this edge forwards whole does, which Render's edge serves with the
// header replaced. It is set once the app has answered, so no app reads it,
// no answer carries it and a caller's is dropped. bex-api leaves it out of the
// line a tenant reads.
const connectingIPClaimHeader = "X-Bex-Connecting-Ip-Claim"

// forwardedHeaders are the headers Traefik's entrypoint manages (its
// forwardedheaders.XHeadersSet), which the tenant entrypoints now take from
// any caller (forwardedHeaders.insecure, w8/402) so that X-Forwarded-For
// keeps the caller's list. false marks a header removed, as Traefik removed it
// from an untrusted caller; true one kept, because it is X-Forwarded-For,
// setForwarded rewrites it, or Traefik always overwrites it
// (X-Forwarded-Server).
var forwardedHeaders = map[string]bool{
	"x-forwarded-for": true, "x-forwarded-proto": true, "x-forwarded-host": true,
	"x-forwarded-port": true, "x-forwarded-server": true, "x-real-ip": true,
	"x-forwarded-uri": false, "x-forwarded-method": false, "x-forwarded-prefix": false,
	"x-forwarded-tls-client-cert": false, "x-forwarded-tls-client-cert-info": false,
}

// hyphenatedOnly are the other headers the edge reads or sets (cdnLoop,
// staticSite): a caller's stays, but in the hyphenated spelling alone.
var hyphenatedOnly = map[string]bool{"cdn-loop": true, "x-bex-no-accept-encoding": true, "x-bex-edge-http2": true}

// hyphenated writes "-" for every other punctuation mark a field name may hold
// (RFC 9110's tchar). A CGI-style server or framework (Rack, PHP, WSGI) may
// read such spellings of a name as one variable, True_Client_IP and
// True-Client-IP both as HTTP_TRUE_CLIENT_IP, so the edge takes each for the
// name it stands for, and no app gets one of a header the edge sets, removes
// or reads. It is compiled code: every field of every request passes through it.
var hyphenated = strings.NewReplacer("!", "-", "#", "-", "$", "-", "%", "-", "&", "-", "'", "-", "*", "-",
	"+", "-", ".", "-", "^", "-", "_", "-", "`", "-", "|", "-", "~", "-")

// traefikAdded are the fields Traefik's entrypoint adds before any middleware
// where the caller sent none (and X-Forwarded-Server over the caller's): one
// of each is left out of the caller's count of header fields.
var traefikAdded = []string{"X-Real-Ip", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Forwarded-Host", "X-Forwarded-Server"}

// maxHeaderFields is the most header fields, Host counted and each line of a
// repeated name too, that Render's edge passes to a web service: 256 reached
// httpbin.onrender.com and 257 were refused, over HTTP/2 and HTTP/1.1 alike
// (captured 2026-12-24, w8-routine/498). Its static sites take one fewer.
// Connection counts nowhere, and an Upgrade it passes on once, as bex's Traefik
// build leaves one line of it (captured 2026-12-30, w8-routine/576).
const (
	maxHeaderFields           = 256
	maxStaticSiteHeaderFields = 255
)

// passedMethods are the methods Cloudflare passes to a Render service: the
// IANA HTTP method registry, less CONNECT, TRACE and PRI, which it answers
// itself (captured 2026-12-24, w8-routine/498: every one of them sent).
// Traefik's entrypoint answers CONNECT before any middleware.
var passedMethods = map[string]bool{
	"ACL": true, "BASELINE-CONTROL": true, "BIND": true, "CHECKIN": true, "CHECKOUT": true,
	"COPY": true, "DELETE": true, "GET": true, "HEAD": true, "LABEL": true, "LINK": true,
	"LOCK": true, "MERGE": true, "MKACTIVITY": true, "MKCALENDAR": true, "MKCOL": true,
	"MKREDIRECTREF": true, "MKWORKSPACE": true, "MOVE": true, "OPTIONS": true,
	"ORDERPATCH": true, "PATCH": true, "POST": true, "PROPFIND": true, "PROPPATCH": true,
	"PUT": true, "QUERY": true, "REBIND": true, "REPORT": true, "SEARCH": true,
	"UNBIND": true, "UNCHECKOUT": true, "UNLINK": true, "UNLOCK": true, "UPDATE": true,
	"UPDATEREDIRECTREF": true, "VERSION-CONTROL": true,
}

type Config struct {
	// Colo is the three-letter data-center code that ends every CF-Ray the
	// entrypoint's sanitizer mints, as Cloudflare names the data center that
	// handled a request: the IATA code of Cloudflare's nearest to the cluster.
	Colo string `json:"colo,omitempty"`
	// OriginServer makes this instance the per-web-service Server rename
	// (w8/321) instead of the entrypoint's request sanitizer.
	OriginServer bool `json:"originServer,omitempty"`
	// NoDeploy translates a direct route's empty load balancer response.
	NoDeploy bool `json:"noDeploy,omitempty"`
	// EdgeCache says that the route leads to the service's edge cache, which
	// has no such response. A route with neither leads to the maintenance page.
	EdgeCache bool `json:"edgeCache,omitempty"`
	// HTTPSRedirect makes this instance a route's HTTP-to-HTTPS redirect
	// (w8/357) instead.
	HTTPSRedirect bool `json:"httpsRedirect,omitempty"`
	// StaticSite makes this instance a static site's no-Accept-Encoding
	// marker (w8/363) instead. With HTTPSRedirect it makes the redirect a
	// static site's (w4/m703): a plugin from before that field reads such a
	// spec as a plain redirect, so either rollout order still redirects.
	StaticSite bool `json:"staticSite,omitempty"`
	// PlatformFallback, with HTTPSRedirect, makes the redirect the
	// unknown-host fallback's (w4/m703): the answer it passes through reads
	// cf-cache-status DYNAMIC and carries no Rndr-Id. Traefik ignores a field
	// an older plugin does not know.
	PlatformFallback bool `json:"platformFallback,omitempty"`
	// DropRndrID, with HTTPSRedirect, drops Rndr-Id from a passed-through
	// HTTPS answer (w4/755): Render omits rndr-id on a suspended static site's
	// and a platform-suspended web service's 503. Traefik ignores a field an
	// older plugin does not know, so the plugin and operator roll out in
	// either order.
	DropRndrID bool `json:"dropRndrID,omitempty"`
	// RedirectHosts, with HTTPSRedirect, maps each redirecting half of a
	// www/apex pair to its canonical host (w4/m966): plain HTTP goes to
	// HTTPS on the same host first, as everywhere, and HTTPS on to the
	// canonical host, with the same codes and answer, a static site's too
	// with StaticSite. A plugin from before this field reads such a spec as
	// a plain redirect and passes HTTPS on to the operator's redirectRegex
	// behind it.
	RedirectHosts map[string]string `json:"redirectHosts,omitempty"`
	// Workspace, with HTTPSRedirect, is the workspace whose share of the
	// edge pod's room a body held on this route takes (hold.go, w37/m1148),
	// and of its codecs' memory an answer takes (edgeWorkspaceKey).
	// A route that names none shares one share with every other such route;
	// a plugin from before this field ignores it.
	Workspace string `json:"workspace,omitempty"`
	// SubmitRateLimitKey makes this instance the one that names the client a
	// RateLimit on Kratos's self-service submits counts (submitKey) instead.
	// A plugin from before this field reads such a spec as the entrypoint's
	// sanitizer and names none, so a route takes it only once every edge pod
	// runs a plugin that knows it.
	SubmitRateLimitKey bool `json:"submitRateLimitKey,omitempty"`
}

// defaultColo is Frankfurt, Cloudflare's nearest data center to bex's
// Falkenstein and Nuremberg regions.
const defaultColo = "FRA"

func CreateConfig() *Config { return &Config{Colo: defaultColo} }

type sanitizer struct {
	next       http.Handler
	cloudflare []*net.IPNet
	colo       string
}

func New(_ context.Context, next http.Handler, config *Config, name string) (http.Handler, error) {
	if config != nil && config.HTTPSRedirect {
		startHold()
		if config.StaticSite {
			redirectPeersOnce.Do(func() { go redirectPeers.run() })
		}
		return &httpsRedirect{
			next:       next,
			staticSite: config.StaticSite,
			fallback:   config.PlatformFallback,
			dropRndrID: config.DropRndrID,
			canonical:  lowerHosts(config.RedirectHosts),
			workspace:  config.Workspace,
		}, nil
	}
	if config != nil && config.OriginServer {
		o := &originServer{next: next, noDeploy: config.NoDeploy}
		if config.NoDeploy || config.EdgeCache {
			o.hints = name
		}
		return o, nil
	}
	if config != nil && config.StaticSite {
		return &staticSite{next: next, hints: name}, nil
	}
	if config != nil && config.SubmitRateLimitKey {
		return &submitKey{next: next}, nil
	}
	s := &sanitizer{next: next, colo: defaultColo}
	if config != nil && config.Colo != "" {
		s.colo = config.Colo
	}
	startCountries()
	for _, cidr := range cloudflareRanges {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, err
		}
		s.cloudflare = append(s.cloudflare, n)
	}
	return s, nil
}

func (s *sanitizer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := r.Header
	peer := peerIP(r.RemoteAddr)
	// Ordinary traffic carries no CF-Connecting-IP, so it skips the range scan.
	var client net.IP
	claimed := h.Get("CF-Connecting-IP")
	fromCloudflare := claimed != "" && peer != nil && s.fromCloudflare(peer)
	if fromCloudflare {
		client = net.ParseIP(claimed)
	}
	// Render's edge refuses a CF-Connecting-IP from outside Cloudflare when the
	// request's first CDN-Loop line is missing or empty (captured 2027-01-01).
	// This one replaces it and records it: refusing every one took down sites
	// whose own proxy forwards Cloudflare's headers to other bex services on
	// 2026-11-27 (w4/m687/t004).
	claim := ""
	if claimed != "" && !fromCloudflare {
		claim = "pass"
		if h.Get("CDN-Loop") == "" {
			claim = "refuse"
		}
	}
	refused := false
	// The header fields the caller sent, as Cloudflare counts them: Host, and
	// each line of every other, Transfer-Encoding too, which Go takes out of
	// the map.
	fields := len(r.TransferEncoding)
	if r.Host != "" {
		fields++
	}
	for name, values := range h {
		fields += len(values)
		if name == "X-Request-Start" && asksForWebSocket(r) {
			continue
		}
		spelled := hyphenated.Replace(name)
		key, respelled := strings.ToLower(spelled), spelled != name
		keep, forwarded := forwardedHeaders[key]
		// A trusted edge's CF-* stay only in Cloudflare's own hyphenated form.
		if alwaysStripped[key] || (cloudflareHeaders[key] && (client == nil || respelled)) ||
			(forwarded && (!keep || respelled)) || (respelled && hyphenatedOnly[key]) {
			delete(h, name)
		}
	}
	if fields > maxStaticSiteHeaderFields { // only near a limit is the exact count needed
		fields -= len(h["Connection"])
		for _, name := range traefikAdded {
			if len(h[name]) > 0 {
				fields--
			}
		}
	}
	setForwarded(r)
	id, ray := requestIDs(s.colo)
	switch {
	case client != nil:
		// Cloudflare's own CF-* and CDN-Loop stay as it sent them.
		h.Set("CF-Connecting-IP", client.String())
		h.Set("True-Client-IP", client.String())
		ray = h.Get("CF-Ray")
	default:
		if peer != nil {
			h.Set("True-Client-IP", peer.String())
			h.Set("CF-Connecting-IP", peer.String())
			h.Set("CF-IPCountry", country(peer))
		}
		h.Set("CF-Ray", ray)
		// The scheme the client reached the edge with, never a caller's.
		visitor := `{"scheme":"http"}`
		if r.TLS != nil {
			visitor = `{"scheme":"https"}`
		}
		h.Set("CF-Visitor", visitor)
		loop, looped := cdnLoop(h.Values("CDN-Loop"))
		h.Set("CDN-Loop", loop)
		refused = refused || looped
	}
	// Set before the app answers: an app that sends its own Rndr-Id adds a
	// second value after ours, and Header.Get still reads ours.
	h.Set("Rndr-Id", id)
	// At the edge, before any activator wake, so queue time includes the
	// spin-up, as on Render; a tenant route does it again once a body has come
	// (holdBody).
	stampRequestStart(r)
	// None of these answers carries a Rndr-Id: Cloudflare answers before
	// Render's edge sees the request, and Render's request log never lists
	// it, so its access-log line is marked for the shipper to drop.
	if edgeRefusal(w, r, ray, refused, fields) {
		h.Set(edgeRefusalHeader, "1")
		return
	}
	if fields > maxStaticSiteHeaderFields {
		// Only a static site's redirect or marker reads it (staticSiteFieldsRefused).
		r = r.WithContext(context.WithValue(r.Context(), staticSiteFieldsKey{}, true))
	}
	w.Header().Set("Rndr-Id", id)
	s.next.ServeHTTP(w, r)
	if claim != "" {
		h.Set(connectingIPClaimHeader, claim)
	}
}

// edgeRefusal answers r as Cloudflare answers it on every Render host, and
// reports whether it did, in the order Render's hosts answered a request
// that met more than one (captured 2026-12-24, w8-routine/498). First its
// front, with a cf-ray of "-" (frontRefusal): a method holding anything but
// A-Z, "_" and "-", a path that decodes to a NUL (w8-routine/488) or climbs
// above the root, then TRACE. Then, with the request's ray: PURGE, a
// CDN-Loop past maxCDNLoops (error 1000), more than maxHeaderFields header
// fields, and last any other method Cloudflare does not pass. CONNECT never
// gets here: Traefik's entrypoint answers it with an empty 501 first.
func edgeRefusal(w http.ResponseWriter, r *http.Request, ray string, looped bool, fields int) bool {
	// Nearly every request: one lookup, so the interpreter scans no method.
	passed := passedMethods[r.Method]
	// One expression, not a case list, which Yaegi v0.16.1 misreads.
	unreadable := !passed && !cloudflareMethod(r.Method) || strings.IndexByte(r.URL.Path, 0) >= 0 || climbsAboveRoot(r.RequestURI)
	switch {
	case unreadable:
		frontRefusal(w, r, http.StatusBadRequest, badRequestBody)
		return true
	case r.Method == http.MethodTrace:
		frontRefusal(w, r, http.StatusMethodNotAllowed, notAllowedBody)
		return true
	}
	h := w.Header()
	if ray != "" {
		h.Set("Cf-Ray", ray)
	}
	switch {
	case r.Method == "PURGE":
		keepAlive(w, r)
		h[edgeOrderKey] = purgeOrder
		refuse(w, http.StatusBadRequest, "text/html; charset=UTF-8", badRequestBody)
	case looped:
		readBody(r)
		keepAlive(w, r)
		refuse(w, http.StatusForbidden, "text/plain; charset=UTF-8", refusalBody)
	case fields > maxHeaderFields:
		readBody(r)
		keepAlive(w, r)
		tooManyFields(w, false)
	case !passed:
		// Cloudflare's cache answers it, so it reads DYNAMIC.
		readBody(r)
		keepAlive(w, r)
		h.Set("Content-Length", "0")
		h.Set("Cf-Cache-Status", "DYNAMIC")
		w.WriteHeader(http.StatusMethodNotAllowed)
	default:
		return false
	}
	return true
}

// edgeOrderKey is the key under which an answer of Cloudflare's own lists
// its fields in the order and spelling Render's hosts write them, which bex's
// Traefik build writes them in over HTTP/1 (its patch 0016, w8-routine/526).
// A field name holds no space, so no client or app can send the key, and no
// server writes it, Traefik's own builds included. Every other answer of
// Cloudflare's own, error 1000 and the 405 to a method Cloudflare does not
// pass among them, reads in the order the build gives an answer it passes
// on: Date, Content-Type, its length and Connection first, its other fields
// by name, and cf-cache-status, Server and CF-RAY last.
const edgeOrderKey = "Edge Order"

// edgeWorkspaceKey is the key under which a tenant route names its workspace
// on the answer's header before the app answers, so that bex's Traefik build
// takes the memory its gzip and its decoders hold for the answer from that
// workspace's share (its patch 0013). Like edgeOrderKey it holds a space: no
// client or app can send it, and no server writes it, a build from before
// the patch included.
const edgeWorkspaceKey = "Edge Workspace"

// The orders of Cloudflare's own answers that read otherwise, as Render's
// hosts wrote them (captured 2026-12-26): its front's pages, PURGE's 400 and
// the empty 400 to too many header fields; redirectOrder gives a redirect's.
// A field an answer does not carry is skipped.
var (
	frontOrder  = []string{"Server", "Date", "Content-Type", "Content-Length", "Connection", "CF-RAY"}
	purgeOrder  = []string{"Date", "Content-Type", "Content-Length", "Connection", "X-Frame-Options", "Cache-Control", "Expires", "Referrer-Policy", "Server", "CF-RAY"}
	fieldsOrder = []string{"Date", "Content-Length", "Connection", "Server", "Cache-Control", "Vary", "CF-RAY"}
)

// noServerOrder is the order of noServer's fields, whose Vary a GET over HTTP/1
// reads ahead of the rest (noServerGetOrder), as on a static site's redirect
// (captured 2026-12-30, w8-routine/577). To an Upgrade Render's proxy's own
// spelling reaches the client (noServerUpgradeOrder, captured the same day,
// w8-routine/581).
var (
	noServerOrder    = []string{"Date", "Content-Type", "Content-Length", "Connection", "x-content-type-options", "x-render-routing", "cf-cache-status", "Vary", "Server", "CF-RAY"}
	noServerGetOrder = []string{"Date", "Content-Type", "Content-Length", "Connection", "Vary", "x-content-type-options", "x-render-routing", "cf-cache-status", "Server", "CF-RAY"}

	noServerUpgradeOrder = []string{"Date", "Content-Type", "Content-Length", "Connection", "X-Content-Type-Options", "X-Render-Routing", "cf-cache-status", "Server", "CF-RAY"}
)

// redirectOrder is the order of a redirect's fields (captured 2026-12-29,
// w8-routine/549). A static site's Vary, the one a redirect carries, comes
// ahead of its location, but after cf-cache-status in the answer to a HEAD
// and in every one over HTTP/2. The HTTP-to-HTTPS hop spells Location so, and
// a pair's hop on to its canonical host, over HTTPS, location.
func redirectOrder(r *http.Request) []string {
	location := "location"
	if plainHTTP(r) {
		location = "Location"
	}
	if r.Method == http.MethodHead || r.ProtoMajor == 2 {
		return []string{"Date", "Content-Type", "Content-Length", "Connection", location, "cf-cache-status", "Vary", "Server", "CF-RAY"}
	}
	return []string{"Date", "Content-Type", "Content-Length", "Connection", "Vary", location, "cf-cache-status", "Server", "CF-RAY"}
}

// keepAlive marks an answer over HTTP/1 with the Connection header bex's
// Traefik build keeps an HTTP/1.0 connection on: Render's edge keeps one
// whose request asks for keep-alive after an answer of its own, as it keeps
// an HTTP/1.1 one (captured 2026-12-26, w8-routine/524), and after one it
// passes on with a length or no body (w8-routine/532). The server keeps it
// only after an answer with a length or no body, writes the header where it
// names any connection it keeps, and writes "close" in its place on one it
// closes. Over HTTP/1.1 as over HTTP/1.0, it sends a marked answer at once,
// never held for a body still on its way (readBody, w8-routine/533). HTTP/2
// has no Connection header.
func keepAlive(w http.ResponseWriter, r *http.Request) {
	if r.ProtoMajor == 1 {
		w.Header().Set("Connection", "keep-alive")
	}
}

// readBody reads and discards a request's body (discardBody) before
// an answer Render's edge gives only once the body has arrived:
// error 1000, too many header fields and the 405 to a method Cloudflare
// does not pass each came once the body had, and kept the connection,
// where PURGE's 400 came at once and the connection then closed, unless
// the whole body came with the request (captured 2026-12-27,
// w8-routine/533). bex's Traefik build sends an answer keepAlive marks at
// once, and ends the connection after it unless the body has been read; a
// client that waits for "100 Continue" has read it before either, as on
// Render (w8-routine/534). Over HTTP/2 each comes once the body has too,
// PURGE's at once, and the connection's other streams are served (captured
// 2026-12-29, w8-routine/553). When the body stops coming, the build ends
// the connection or resets the stream, and the answer goes nowhere.
func readBody(r *http.Request) {
	if r.Body != nil {
		noHTTP2Continue(r)
		discardBody(r.Body)
	}
}

// noContinueKey is the context key under which bex's Traefik build gives an
// HTTP/2 request that asks for "100 Continue" a function that has none
// written (its patch 0031). It must equal the build's EdgeNoContinueKey.
const noContinueKey = "Edge No Continue"

// noHTTP2Continue has bex's Traefik build write no "100 Continue" as r's body
// is first read over HTTP/2: Render's edge writes none there, ahead of its
// own answers or of an app's, where over HTTP/1.1 it writes one at once
// (captured 2026-12-29, w8-routine/553). Go's server writes it on that read,
// which stays so on a host of bex's own, the S3 API's among them.
func noHTTP2Continue(r *http.Request) {
	if none, ok := r.Context().Value(noContinueKey).(func()); ok {
		none()
	}
}

// cloudflareMethod reports whether Cloudflare's front reads method as a
// method at all: A-Z, "_" and "-" only, so "get", "Get" and "GET2" are refused
// as a bad request (captured 2026-12-24).
func cloudflareMethod(method string) bool {
	for i := 0; i < len(method); i++ {
		if c := method[i]; (c < 'A' || c > 'Z') && c != '_' && c != '-' {
			return false
		}
	}
	return method != ""
}

// climbsAboveRoot reports whether a raw request target's path climbs above
// the root through a ".." segment a "/" follows, read as Cloudflare's front
// reads it: escapes decoded, %2e and %2f among them, repeated slashes merged,
// the query left out. Render's hosts refused /../, /a/../../b, /%2e%2e/,
// /..%2f and //../, and served /.., /a/.. and /a/../.. as the root (captured
// 2026-12-24). Traefik's entrypoint has already decoded %2e and cleaned the
// dot segments out of the path and RequestURI (sanitizePath), so on the edge
// only a climb behind an escaped slash, /..%2f, still shows here.
func climbsAboveRoot(target string) bool {
	if !strings.HasPrefix(target, "/") { // absolute form: its path, if any
		_, rest, ok := strings.Cut(target, "://")
		i := strings.IndexByte(rest, '/')
		if !ok || i < 0 {
			return false
		}
		target = rest[i:]
	}
	target, _, _ = strings.Cut(target, "?")
	// Nearly every request: no dot segment and no escaped dot or slash.
	if !strings.Contains(target, "..") && !strings.Contains(target, "%2") {
		return false
	}
	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}
	segments := strings.Split(target, "/")
	depth := 0
	for i, segment := range segments {
		switch segment {
		case "", ".":
		case "..":
			if i == len(segments)-1 {
				return false
			}
			if depth == 0 {
				return true
			}
			depth--
		default:
			depth++
		}
	}
	return false
}

// staticSiteFieldsKey marks, in a request's context, a request with more
// header fields than Render's static sites take.
type staticSiteFieldsKey struct{}

// staticSiteFieldsRefused answers a request the entrypoint's sanitizer marked
// with staticSiteFieldsKey as Render's static sites answer it, ahead of the
// plain-HTTP redirect (captured 2026-12-24), and reports whether it did.
func staticSiteFieldsRefused(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Value(staticSiteFieldsKey{}) == nil {
		return false
	}
	delete(w.Header(), "Rndr-Id")
	r.Header.Set(edgeRefusalHeader, "1")
	readBody(r)
	keepAlive(w, r)
	tooManyFields(w, r.Header.Get("Upgrade") == "")
	return true
}

// tooManyFields answers as Render's edge answered too many header fields: 400,
// empty, never stored, and on a static site varying by encoding, in lower
// case, but to an Upgrade (varies). The answer's cf-ray is already the
// request's.
func tooManyFields(w http.ResponseWriter, varies bool) {
	h := w.Header()
	h[edgeOrderKey] = fieldsOrder
	h.Set("Content-Length", "0")
	h.Set("Cache-Control", "private, no-store")
	if varies {
		h["Vary"] = []string{"accept-encoding"}
	}
	w.WriteHeader(http.StatusBadRequest)
}

// refusalBody is Cloudflare's answer to a request it refuses as a loop,
// error 1000, byte for byte as Render's edge sent it (captured 2026-11-27),
// and noNameBody its answer over plain HTTP to a host that is no name of a
// zone's, error 1003 (captured 2026-12-30, w8-routine/577).
const (
	refusalBody = "error code: 1000\n"
	noNameBody  = "error code: 1003\n"
)

// refuse answers as Render's edge answered a CDN-Loop past maxCDNLoops (and a
// forged CF-Connecting-IP) and a host with a dot ahead with a 403, and PURGE
// with a 400: contentType and body, never cached. Traefik's entrypoint pre-sets
// a nil Content-Type to stop net/http's sniffing, which Set replaces.
func refuse(w http.ResponseWriter, code int, contentType, body string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cache-Control", "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0")
	h.Set("Expires", "Thu, 01 Jan 1970 00:00:01 GMT")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	w.WriteHeader(code)
	_, _ = io.WriteString(w, body)
}

// badRequestBody and notAllowedBody are the pages Cloudflare's front answers
// a request it cannot take with, a path holding a NUL among them, and TRACE:
// 155 bytes each, each line ending in CRLF, byte for byte as Render's hosts
// sent them (captured 2026-12-24).
const (
	badRequestBody = "<html>\r\n<head><title>400 Bad Request</title></head>\r\n<body>\r\n" +
		"<center><h1>400 Bad Request</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
	notAllowedBody = "<html>\r\n<head><title>405 Not Allowed</title></head>\r\n<body>\r\n" +
		"<center><h1>405 Not Allowed</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
)

// frontRefusal answers as Render's hosts answered /a%00b and TRACE: code,
// text/html, body, a cf-ray of "-", as no ray was minted, and over HTTP/1
// the connection closed. HEAD gets the same head; net/http drops the body.
func frontRefusal(w http.ResponseWriter, r *http.Request, code int, body string) {
	h := w.Header()
	h[edgeOrderKey] = frontOrder
	h.Set("Content-Type", "text/html")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cf-Ray", "-")
	if r.ProtoMajor == 1 {
		h.Set("Connection", "close")
	}
	w.WriteHeader(code)
	_, _ = io.WriteString(w, body)
}

// maxCDNLoops is the most Cloudflare hops Render's edge let a request claim:
// a caller's "cloudflare; loops=15" reached the app as loops=16, and loops=16
// was refused with error 1000 (captured 2026-11-27).
const maxCDNLoops = 16

// cdnLoop is the CDN-Loop (RFC 8586) the app receives, as Cloudflare writes
// it on Render: the caller's list with each member re-joined by "; ", every
// "cloudflare" member's loops counted up by one (a missing or unreadable
// count reads as none), or "cloudflare; loops=1" added when no member names
// Cloudflare. looped reports a count past maxCDNLoops, which Cloudflare
// refuses.
func cdnLoop(values []string) (loop string, looped bool) {
	if len(values) == 0 { // nearly every request: spare the interpreter the parse
		return "cloudflare; loops=1", false
	}
	var members []string
	found := false
	for _, member := range strings.Split(strings.Join(values, ","), ",") {
		params := strings.Split(member, ";")
		for i := range params {
			params[i] = strings.TrimSpace(params[i])
		}
		if params[0] == "" && len(params) == 1 {
			continue
		}
		if strings.EqualFold(params[0], "cloudflare") {
			found = true
			loops, at := 0, len(params)
			for i, p := range params[1:] {
				if name, value, ok := strings.Cut(p, "="); ok && strings.EqualFold(strings.TrimSpace(name), "loops") {
					loops, _ = strconv.Atoi(strings.TrimSpace(value))
					at = i + 1
					break
				}
			}
			if loops < 0 {
				loops = 0
			}
			loops++
			looped = looped || loops > maxCDNLoops
			count := "loops=" + strconv.Itoa(loops)
			if at == len(params) {
				params = append(params, count)
			} else {
				params[at] = count
			}
		}
		members = append(members, strings.Join(params, "; "))
	}
	if !found {
		members = append(members, "cloudflare; loops=1")
	}
	return strings.Join(members, ", "), looped
}

// setForwarded writes what Traefik's entrypoint wrote for an untrusted caller
// (forwardedheaders rewrite, v3.7.17), now that it keeps a caller's values:
// the scheme from the TLS state; the port from the Host, else the scheme's;
// the Host; and the TCP peer, after PROXY protocol, as X-Real-Ip, in Traefik's
// raw form (peerIP's normalizing would change it for a v4-mapped peer). A
// WebSocket's handshake reads https as any request does, as on Render
// (captured 2026-12-30, w8-routine/575), where Traefik writes wss: an app that
// takes only https for secure, as ASP.NET Core, Django and Express do, would
// redirect or refuse it.
func setForwarded(r *http.Request) {
	h := r.Header
	proto, port := "http", "80"
	if r.TLS != nil {
		proto, port = "https", "443"
	}
	h.Set("X-Forwarded-Proto", proto)
	if _, p, err := net.SplitHostPort(r.Host); err == nil && p != "" {
		port = p
	}
	h.Set("X-Forwarded-Port", port)
	if r.Host != "" {
		h.Set("X-Forwarded-Host", r.Host)
	} else {
		h.Del("X-Forwarded-Host")
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host, _, _ = strings.Cut(host, "%")
		h.Set("X-Real-Ip", host)
	} else {
		h.Del("X-Real-Ip")
	}
}

// requestIDs mints one random value in two shapes: Render's Rndr-Id, 8-4-4
// lowercase hex, 18 characters, as in its "303516bf-4995-4cb9" (w4/583), and
// Cloudflare's CF-Ray, the same 16 hex characters, "-" and the data center, as
// in "a60d86a06ea867d9-CMH". So a cf-ray a client quotes names the Rndr-Id the
// request log keeps.
func requestIDs(colo string) (id, ray string) {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails on supported platforms (Go 1.24+)
	x := hex.EncodeToString(b[:])
	return x[0:8] + "-" + x[8:12] + "-" + x[12:16], x + "-" + colo
}

func (s *sanitizer) fromCloudflare(ip net.IP) bool {
	for _, n := range s.cloudflare {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// peerIP is the request's TCP peer, which Traefik has already replaced with
// the PROXY-protocol client on the load-balanced entrypoints. nil when
// RemoteAddr is not an address. A zone names an interface, not a client, as
// setForwarded already strips it for X-Real-Ip and bex-api's canonicalIP
// strips it from every header it reads: a zoned peer still names its client
// here, instead of leaving True-Client-IP and CF-Connecting-IP unset.
func peerIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host, _, _ = strings.Cut(host, "%")
	ip := net.ParseIP(host)
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}

// httpsRedirect sends a plain-HTTP request to the same URL on https with
// Render's codes (captured 2026-11-20): 301 for GET and HEAD, and a
// temporary 307 for every other method, which keeps the method and body and
// is not cached. Render's answer is Go's http.Redirect, body included.
// Traefik's redirectScheme answers every method but GET with 308.
//
// Like that middleware, it reads the scheme from the TLS state, overridden
// by X-Forwarded-Proto, which the entrypoint's sanitizer sets from the TLS
// state in place of a caller's (setForwarded). The Location names the host in
// lower case, as Render's does (captured 2026-12-11), and keeps a port other
// than 80. HTTPS is served whatever port its Host names, and the app reads the
// host in lower case and with that port, but for 443 (captured 2026-12-30,
// w8-routine/573). A Host whose port is none never gets here: bex's Traefik
// build answers it (its patch 0043).
//
// A host with a dot at its end names no service on Render, though Traefik's
// Host rule takes it for the one without: HTTPS gets the unknown host's 404
// (noServer, captured 2026-12-30, w8-routine/577), and plain HTTP the redirect
// to the same name. One with a dot ahead (.onbex.co), which Traefik's rule for
// the platform's wildcard takes too, is no name: plain HTTP gets error 1003, and
// over HTTPS no certificate names it, so bex's Traefik build answers it.
//
// On the redirecting half of a www/apex pair (canonical), an HTTPS request
// goes on to the canonical host the same way: Render answers http://www.x/p
// with a 301 to https://www.x/p and that with a 301 to https://x/p, the
// path and raw query kept byte for byte, 307 for every other method, and
// the same body and edge headers (captured 2026-12-11, w4/m966).
//
// Render's edge answers its redirects before Render's proxy, so they carry
// the request's cf-ray and no rndr-id (captured 2026-11-27, w4/m703); the
// access log keeps the request's Rndr-Id. A web service's redirect and the
// unknown host's read cf-cache-status DYNAMIC, as does every 307. A static
// site's 301 reads BYPASS: Render's CDN stores none (w8-routine/539).
type httpsRedirect struct {
	next http.Handler
	// staticSite marks a static site's redirect.
	staticSite bool
	// fallback marks the unknown-host fallback's, whose passed-through 404
	// reads DYNAMIC with no rndr-id, as Render's no-such-service answer does.
	fallback bool
	// dropRndrID removes the sanitizer's Rndr-Id on a passed-through HTTPS
	// answer, without touching Cf-Cache-Status (which the backend sets).
	dropRndrID bool
	// canonical maps a redirecting host, in lower case, to the host its
	// HTTPS requests go on to.
	canonical map[string]string
	// workspace takes the room a held body needs (holdBody) and the memory
	// an answer's codecs hold (edgeWorkspaceKey).
	workspace string
}

// lowerHosts is hosts with every name in lower case.
func lowerHosts(hosts map[string]string) map[string]string {
	out := make(map[string]string, len(hosts))
	for source, target := range hosts {
		out[strings.ToLower(source)] = strings.ToLower(target)
	}
	return out
}

func (h *httpsRedirect) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.staticSite && staticSiteFieldsRefused(w, r) {
		return
	}
	plain := plainHTTP(r)
	host, port, own := strings.ToLower(r.Host), "", "443"
	if plain {
		own = "80"
	}
	if i := strings.LastIndexByte(host, ':'); i > strings.LastIndexByte(host, ']') {
		host, port = host[:i], host[i+1:]
	}
	named := host // with a port that is not the scheme's own
	if port != "" && strings.TrimLeft(port, "0") != own {
		named += ":" + port
	}
	if !plain {
		if strings.HasSuffix(host, ".") {
			h.noServer(w, r)
			return
		}
		if target, ok := h.canonical[host]; ok {
			h.redirect(w, r, host, target)
			return
		}
		if r.Host != named {
			r.Host = named
			r.Header.Set("X-Forwarded-Host", named)
		}
		if h.fallback {
			// Traefik's proxy adds the activator's headers to these; it
			// sends neither.
			hdr := w.Header()
			delete(hdr, "Rndr-Id")
			hdr["Cf-Cache-Status"] = []string{"DYNAMIC"}
		} else if h.dropRndrID {
			delete(w.Header(), "Rndr-Id")
		}
		// Render's edge keeps an HTTP/1.0 connection that asks for
		// keep-alive after an answer it passes on, an app's, a static
		// site's or the unknown host's, when the answer has a length or no
		// body (captured 2026-12-26, w8-routine/532); an answer of a type
		// the edge compresses reaches the client with no length, and
		// closes it. So does one to a request with an Upgrade the app does
		// not take (captured 2026-12-30, w8-routine/576); bex's Traefik
		// build leaves the mark out of the 101 of one it takes.
		if r.ProtoMajor == 1 && r.ProtoMinor == 0 {
			keepAlive(w, r)
		}
		answer, release, ok := holdBody(w, r, h.workspace)
		if !ok {
			return
		}
		defer release()
		if h.workspace != "" {
			w.Header()[edgeWorkspaceKey] = []string{h.workspace}
		}
		h.next.ServeHTTP(answer, r)
		return
	}
	if strings.HasPrefix(host, ".") {
		delete(w.Header(), "Rndr-Id")
		r.Header.Set(edgeRefusalHeader, "1")
		keepAlive(w, r)
		refuse(w, http.StatusForbidden, "text/plain; charset=UTF-8", noNameBody)
		return
	}
	h.redirect(w, r, host, named)
}

// noServerBody is Render's answer for a host that names no service.
const noServerBody = "Not Found\n"

// noServer answers r as Render's proxy answers a host that names no service,
// once its body has arrived, as the activator answers one no route of the
// platform's names. A static site's edge has its cache read the answer to a GET
// or a HEAD, and varies those and a PUT's by encoding, as on its redirect, but
// none to an Upgrade (captured 2026-12-30). No service's request log lists it.
func (h *httpsRedirect) noServer(w http.ResponseWriter, r *http.Request) {
	readBody(r)
	r.Header.Set(edgeRefusalHeader, "1")
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	hdr := w.Header()
	delete(hdr, "Rndr-Id")
	hdr["Content-Type"] = []string{"text/plain; charset=utf-8"}
	hdr["Content-Length"] = []string{strconv.Itoa(len(noServerBody))}
	hdr["X-Content-Type-Options"] = []string{"nosniff"}
	hdr["X-Render-Routing"] = []string{"no-server"}
	hdr["Cf-Cache-Status"] = []string{"DYNAMIC"}
	if h.staticSite && read {
		hdr["Cf-Cache-Status"] = []string{"BYPASS"}
	}
	upgrade := r.Header.Get("Upgrade") != ""
	if h.staticSite && !upgrade && (read || r.Method == http.MethodPut) {
		hdr["Vary"] = []string{"accept-encoding"}
	}
	hdr[edgeOrderKey] = noServerOrder
	if upgrade {
		hdr[edgeOrderKey] = noServerUpgradeOrder
	} else if r.ProtoMajor == 1 && r.Method == http.MethodGet {
		hdr[edgeOrderKey] = noServerGetOrder
	}
	keepAlive(w, r)
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, noServerBody)
}

// redirect answers r, a request to the host from, with Render's redirect to
// the same path and raw query on https://to.
//
// Render's edge reads the request's body to its end before it redirects
// (readBody), a "100 Continue" first to a client that waits for it to
// send the body (Expect: 100-continue), which bex's Traefik build writes as
// soon as the request has been read (w8-routine/534) and Go's server on
// this first read (captured 2026-12-25, w8-routine/m997).
func (h *httpsRedirect) redirect(w http.ResponseWriter, r *http.Request, from, to string) {
	readBody(r)
	uri := r.RequestURI
	if !strings.HasPrefix(uri, "/") { // absolute-form: keep its path and query
		if uri = r.URL.RequestURI(); !strings.HasPrefix(uri, "/") {
			uri = "/" // a target with no path
		}
	}
	target := "https://" + to + uri
	if u, err := url.Parse(target); err == nil {
		target = u.String()
	}
	code := http.StatusTemporaryRedirect
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		code = http.StatusMovedPermanently
	}
	hdr := w.Header()
	// Traefik's entrypoint pre-sets a nil Content-Type to stop net/http's
	// sniffing, which http.Redirect would take for one already chosen and
	// leave out its own, with its body.
	delete(hdr, "Content-Type")
	delete(hdr, "Rndr-Id")
	status := "DYNAMIC"
	// Render's CDN reads no static site's request with an Upgrade: its
	// redirect does not vary, and a HEAD's names its length each time
	// (captured 2026-12-30, w8-routine/580).
	cdn := h.staticSite && r.Header.Get("Upgrade") == ""
	if h.staticSite && code == http.StatusMovedPermanently {
		// Render's CDN stores no static-site 301: the HTTP-to-HTTPS hop
		// reads BYPASS with no Age on every request, a path's first and
		// its next, HEAD and a query alike (captured 2026-12-27,
		// w8-routine/539), as the hop on to a pair's canonical host does
		// (captured 2026-12-11, w4/m966). It varies by encoding, in lower
		// case; a web service's 301 does not.
		status = "BYPASS"
		marked := false
		if cdn {
			hdr["Vary"] = []string{"accept-encoding"}
			key := redirectKey(r, from)
			var tell bool
			if marked, tell = staticRedirects.mark(key, time.Now()); tell {
				redirectPeers.send(key)
			}
		}
		if !marked && r.Method == http.MethodHead {
			// The length of the body http.Redirect writes to a GET.
			body := "<a href=\"" + html.EscapeString(target) + "\">" + http.StatusText(code) + "</a>.\n\n"
			hdr["Content-Length"] = []string{strconv.Itoa(len(body))}
		}
	}
	if cdn && r.Method == http.MethodPut {
		// A static site's PUT 307 alone varies by encoding, with or without
		// a body, on both hops (captured 2026-12-11, w4/845); PATCH, POST and
		// DELETE carry none.
		hdr["Vary"] = []string{"accept-encoding"}
	}
	hdr["Cf-Cache-Status"] = []string{status}
	hdr[edgeOrderKey] = redirectOrder(r)
	// Render's edge keeps an HTTP/1.0 connection that asks for keep-alive
	// after its redirect (captured 2026-12-26, w8-routine/524).
	keepAlive(w, r)
	http.Redirect(w, r, target, code)
}

// redirectMarks are the paths whose static-site 301 the edge has answered to a
// GET or a HEAD, by redirectKey. Render's names its body's Content-Length to
// the first HEAD of a path, and none to a HEAD after it or after a GET,
// whatever the query (captured 2026-12-29 on port 80 of 4 static sites and on
// 52 pairs' hop on, w8-routine/556). It forgets a path that nobody asks for,
// at no fixed age: 2 of 154 up to 22 minutes after the last request, 8 of 60
// after 27 to 40, 11 of 30 after 47 to 65 and 30 of 40 after 67 to 87.
//
// They are in two sets, of which the older goes and the newer takes its place
// every redirectMarkTurn, or once it is full: a path is forgotten one to two
// turns after its last request, a flood of paths forgets the oldest first, and
// nothing walks a set in the interpreter.
type redirectMarks struct {
	mu           sync.Mutex
	newer, older map[uint64]bool
	turned       time.Time
}

const (
	redirectMarkTurn = 45 * time.Minute
	// maxRedirectMarks bounds each of the two sets.
	maxRedirectMarks = 1 << 14
)

func newRedirectMarks() *redirectMarks {
	return &redirectMarks{newer: map[uint64]bool{}, older: map[uint64]bool{}}
}

// staticRedirects is shared by every static site's redirect instance: Traefik
// interprets the plugin once and builds each instance from it, again on every
// configuration change, which would empty an instance's own.
var staticRedirects = newRedirectMarks()

// mark marks key at now, and reports whether it was marked, and whether to tell
// the other pods: they keep the path as long as this one when each hears of it
// once a turn.
func (m *redirectMarks) mark(key uint64, now time.Time) (marked, tell bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if since := now.Sub(m.turned); since >= redirectMarkTurn || len(m.newer) >= maxRedirectMarks {
		m.newer, m.older = map[uint64]bool{}, m.newer
		if since >= 2*redirectMarkTurn {
			m.older = map[uint64]bool{}
		}
		m.turned = now
	}
	if m.newer[key] {
		return true, false
	}
	m.newer[key] = true
	return m.older[key], true
}

// redirectKey is a hash of the scheme, host and path of r, a request to host,
// as in Cloudflare's cache key, which here leaves out the query. Every edge pod
// makes the same one.
func redirectKey(r *http.Request, host string) uint64 {
	scheme := "https://"
	if plainHTTP(r) {
		scheme = "http://"
	}
	h := fnv.New64a()
	_, _ = io.WriteString(h, scheme+host+r.URL.EscapedPath())
	return h.Sum64()
}

// markPeers shares marks among the edge's pods, each in a datagram of its own:
// the load balancer hands a client's next connection to another pod, which
// would name a path's length again. One that is lost costs that and no more.
// A pod takes datagrams only from the others that lookup lists, and opens no
// port while it is the only one.
type markPeers struct {
	marks  *redirectMarks
	listen string                   // the UDP address this pod receives on, and sends from
	lookup func() ([]string, error) // every pod's address, its own among them
	mu     sync.Mutex
	conn   net.PacketConn
	peers  map[string]net.Addr // replaced whole, never changed
}

const (
	// redirectPeersHost is the headless Service that lists the edge's Ready
	// pods (base/values/traefik.values.yaml), and redirectPeersPort the port
	// they share their marks on.
	redirectPeersHost  = "traefik-peers.traefik.svc.cluster.local"
	redirectPeersPort  = "9103"
	redirectPeersEvery = 5 * time.Second
)

var (
	redirectPeers     = &markPeers{marks: staticRedirects, listen: ":" + redirectPeersPort, lookup: lookupRedirectPeers}
	redirectPeersOnce sync.Once
)

func lookupRedirectPeers() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), redirectPeersEvery)
	defer cancel()
	ips, err := net.DefaultResolver.LookupHost(ctx, redirectPeersHost)
	addrs := make([]string, 0, len(ips))
	for _, ip := range ips {
		addrs = append(addrs, net.JoinHostPort(ip, redirectPeersPort))
	}
	return addrs, err
}

func (p *markPeers) run() {
	for {
		p.refresh()
		time.Sleep(redirectPeersEvery)
	}
}

// refresh looks the peers up; a lookup that fails keeps the last ones.
func (p *markPeers) refresh() {
	addrs, err := p.lookup()
	if err != nil {
		return
	}
	peers := map[string]net.Addr{}
	for _, addr := range addrs {
		if a, err := net.ResolveUDPAddr("udp", addr); err == nil {
			peers[a.String()] = a
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.peers = peers
	if p.conn == nil && len(peers) > 1 {
		if conn, err := net.ListenPacket("udp", p.listen); err == nil {
			p.conn = conn
			go p.receive(conn)
		}
	}
}

func (p *markPeers) receive(conn net.PacketConn) {
	buf := make([]byte, 9) // a byte more than a mark, which a longer datagram fills
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		p.mu.Lock()
		_, known := p.peers[from.String()]
		p.mu.Unlock()
		if known && n == 8 {
			p.marks.mark(binary.BigEndian.Uint64(buf[:8]), time.Now())
		}
	}
}

// send tells the other pods that this one marked key.
func (p *markPeers) send(key uint64) {
	p.mu.Lock()
	conn, peers := p.conn, p.peers
	p.mu.Unlock()
	if conn == nil {
		return
	}
	mark := make([]byte, 8)
	binary.BigEndian.PutUint64(mark, key)
	for _, addr := range peers {
		_, _ = conn.WriteTo(mark, addr)
	}
}

func plainHTTP(r *http.Request) bool {
	switch strings.ToLower(r.Header.Get("X-Forwarded-Proto")) {
	case "http":
		return true
	case "https":
		return false
	}
	return r.TLS == nil
}

// noAcceptEncodingHeader marks a static-site request whose client sent no
// Accept-Encoding. It must equal lego/operator/internal/staticserver's
// noAcceptEncodingHeader; scripts/gitops-validate.sh fails when the two drift.
const noAcceptEncodingHeader = "X-Bex-No-Accept-Encoding"

// edgeHTTP2Header marks a static-site request that reached the edge over
// HTTP/2, which Traefik's forwarder sends on over HTTP/1.1: Render's
// Cloudflare writes the cf-cache-status of a GET's answer it decodes after
// the origin's fields over HTTP/2, where over HTTP/1.1 it sits among them
// (captured 2026-12-27, w8-routine/537). It must equal
// lego/operator/internal/staticserver's edgeHTTP2Header;
// scripts/gitops-checks/traefik-entrypoints-sanitize-client-identity.sh fails
// when the two drift.
const edgeHTTP2Header = "X-Bex-Edge-Http2"

// edgeOrderHeader is the field in which the static server lists the order
// Render's static sites' cache, Cloudflare's, writes each of its answers in:
// a file's Cache-Control first, the site's own answers with cf-cache-status
// and Server last. It must equal lego/operator/internal/staticserver's
// edgeOrderHeader, which the same check reads.
const edgeOrderHeader = "X-Bex-Edge-Order"

// edgeOriginOrderKey is the key under which a static site's answer names
// edgeOrderHeader, so that bex's Traefik build writes the answer in the order
// that field lists and never sends the field (its patch 0022). Like
// edgeOrderKey it holds a space, so no client or app can send it, and an
// app's own X-Bex-Edge-Order reaches its client as any other field.
const edgeOriginOrderKey = "Edge Origin Order"

// edgeHintsKey is the key under which a route that leads to a service's own
// answers names that service, so that bex's Traefik build sends the links its
// pages named last in a 103 Early Hints before it asks the service, as Render's
// edge does (its traefik-patches/0030, w8-routine/m1006). The name is the one
// Traefik gives the route's own Middleware, by its workspace's namespace and its
// service, so no other service reads or writes its hints. The IP rules stand
// ahead of the plugin's instance, and the routes of a suspended service and of a
// maintenance page name none. Like edgeOrderKey it holds a space: no client or
// app can send it, and no server writes it.
const edgeHintsKey = "Edge Hints"

// markHints names service, if any, for a request a 103 may answer: Render's edge
// sends one over HTTP/2 alone, to a GET or a HEAD.
func markHints(w http.ResponseWriter, r *http.Request, service string) {
	if service != "" && r.ProtoMajor == 2 && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		w.Header()[edgeHintsKey] = []string{service}
	}
}

// staticSite marks a request with no Accept-Encoding for the static server,
// and drops a caller's own marker. Traefik's forwarder, Go's http.Transport,
// asks for gzip on a GET with no Accept-Encoding and no Range and decodes the
// answer itself, so the static server sees a gzip client. On Render such a
// client gets an icon identity with its strong tag, Content-Length and
// Accept-Ranges (captured 2026-11-21, w8/363), and the static server needs
// the marker to answer it that way.
//
// It marks a request that came over HTTP/2 for the static server too, and
// names the field its answer lists its order in (edgeOriginOrderKey). It
// refuses a request with too many header fields for a static site, where its
// route has no redirect ahead of it. hints is the site's name for
// edgeHintsKey, which a suspended site's answer, the one with no Rndr-Id
// (DropRndrID), does not carry.
type staticSite struct {
	next  http.Handler
	hints string
}

func (s *staticSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if staticSiteFieldsRefused(w, r) {
		return
	}
	r.Header.Del(noAcceptEncodingHeader)
	if r.Header.Get("Accept-Encoding") == "" {
		r.Header.Set(noAcceptEncodingHeader, "1")
	}
	r.Header.Del(edgeHTTP2Header)
	if r.ProtoMajor == 2 {
		r.Header.Set(edgeHTTP2Header, "1")
	}
	w.Header()[edgeOriginOrderKey] = []string{edgeOrderHeader}
	if len(w.Header()["Rndr-Id"]) > 0 {
		markHints(w, r, s.hints)
	}
	s.next.ServeHTTP(w, r)
}

// submitKeyHeader names the client whose budget a self-service submit to Kratos
// spends. Only submitKey sets it, on the routes that carry one, so no tenant's
// app reads it; the sanitizer drops a caller's on every route. The chart's
// RateLimits read it: scripts/kratos-submit-limits-validate.sh fails when the
// two names drift.
const submitKeyHeader = "X-Bex-Submit-Rate-Limit-Key"

// submitKey writes submitKeyHeader from the True-Client-IP the sanitizer set,
// which it leaves as it is: an IPv4 address as it is, and an IPv6 address as
// its /64, the smallest block one subscriber holds, as bex-api's own
// per-client limits count it (lego/types/netutil.SourceKey). A request with no
// True-Client-IP carries no key.
type submitKey struct{ next http.Handler }

func (s *submitKey) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if ip := net.ParseIP(r.Header.Get("True-Client-IP")); ip != nil {
		key := ip.String() // an IPv4-mapped address reads as IPv4
		if ip.To4() == nil {
			key = ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
		}
		r.Header.Set(submitKeyHeader, key)
	}
	s.next.ServeHTTP(w, r)
}

// originServerHeader is where Render's edge puts a web service's own Server
// header, and "Render" when the app sent none (captured 2026-11-14: a uvicorn
// app answers "x-render-origin-server: uvicorn", an Express app "Render").
const originServerHeader = "X-Render-Origin-Server"

// proxyFlushInterval is Traefik's default responseForwarding.flushInterval:
// how often its proxy flushes a body of known length.
const proxyFlushInterval = 100 * time.Millisecond

// streamHeadWait is how long the head of a stream with no Content-Type waits
// for the stream's first piece. Render's proxy, Go's httputil.ReverseProxy,
// flushes a stream's head from a timer it starts as the head is written
// (maxLatencyWriter), so a first piece the app sends right behind its head
// usually goes out with it and gets the type Go's server sniffs, while a head
// whose first piece lags goes out with none: uvicorn's
// httpbin.onrender.com/stream/chars/20/10, which sends its first piece at
// once, read "text/plain; charset=utf-8" in 17 of 21 reads, whatever the
// Accept-Encoding (2026-12-28 UTC, bex w8-routine/541).
const streamHeadWait = 10 * time.Millisecond

type originServer struct {
	next     http.Handler
	noDeploy bool
	hints    string // the service's name for edgeHintsKey
}

// edgeWebSocketKey is the key under which a web service's route marks the
// answer to a WebSocket's handshake before the app answers, so that bex's
// Traefik build makes that handshake with the app as Render's proxy does, and
// writes its answer in the order that proxy's reads (its patch 0045,
// w8-routine/576). Like edgeOrderKey it holds a space: no client or app can
// send it, and no server writes it, a build from before the patch included. It
// must equal the build's EdgeWebSocketKey.
const edgeWebSocketKey = "Edge WebSocket"

// stampRequestStart names now in r's X-Request-Start, unless r asks for a
// WebSocket, in Render's format: bare microseconds since the epoch, no "t="
// prefix.
func stampRequestStart(r *http.Request) {
	if !asksForWebSocket(r) {
		r.Header.Set("X-Request-Start", strconv.FormatInt(time.Now().UnixMicro(), 10))
	}
}

// asksForWebSocket reports whether r asks for a WebSocket. The build reads any
// Upgrade that names one as "websocket" alone.
func asksForWebSocket(r *http.Request) bool { return r.Header.Get("Upgrade") == "websocket" }

func (o *originServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if asksForWebSocket(r) {
		w.Header()[edgeWebSocketKey] = []string{"1"}
	}
	markHints(w, r, o.hints)
	ow := &originServerWriter{
		ResponseWriter: w, rc: http.NewResponseController(w), ray: r.Header.Get("Cf-Ray"),
		head: r.Method == http.MethodHead,
	}
	if o.noDeploy {
		// The load balancer calls http.Error before dispatch when no
		// endpoint is ready. Even an identical 503 from the app has read
		// a byte from the upstream connection (w7/m1028).
		ow.noResponse.Store(true)
		trace := &httptrace.ClientTrace{GotFirstResponseByte: func() { ow.noResponse.Store(false) }}
		r = r.WithContext(httptrace.WithClientTrace(r.Context(), trace))
	}
	// The delayed flush ends with the handler however it ends, a panic such
	// as the proxy's http.ErrAbortHandler included: net/http then closes the
	// connection, and nothing may write to it.
	defer ow.stop()
	o.next.ServeHTTP(ow, r)
	ow.mu.Lock()
	defer ow.mu.Unlock()
	// A handler that wrote nothing gets its response from net/http after it
	// returns, so the move still lands; after a write it changes nothing.
	if !ow.moved {
		ow.moveServer(http.StatusOK)
	}
}

// originServerWriter moves the app's Server header just before the response
// head is written. The 101 of an upgrade passes it by: the proxy writes it on
// the hijacked connection, a WebSocket's as edgeWebSocketKey has it written.
//
// Under Traefik's Yaegi interpreter, compiled code sees an interpreted
// ResponseWriter only through Yaegi's wrapper, which keeps Hijack but drops
// Flush and Unwrap (yaegi stdlib/wrapper-composed.go). The proxy behind this
// writer therefore cannot flush, so the writer flushes for it, by the
// proxy's own rules (httputil.ReverseProxy.flushInterval, maxLatencyWriter):
// an event stream or a body of unknown length after the head and every
// write, and any other body within proxyFlushInterval of its head and of
// each write. The head of a stream with no type waits up to streamHeadWait
// for the stream's first piece, as the proxy's own timer lets it, so the
// compress middleware's typeWriter types it by that piece. It must be the
// last middleware: a compiled one after it would see it without Flush too.
type originServerWriter struct {
	head       bool
	noResponse atomic.Bool
	replaced   bool
	http.ResponseWriter
	rc *http.ResponseController
	// mu serializes the proxy's writes with the delayed flush's.
	mu     sync.Mutex
	moved  bool
	stream bool
	// headWaits is set while the head of a stream with no Content-Type or
	// Content-Encoding, to a request that is not a HEAD, waits for its body.
	headWaits bool
	// server is the app's Server header taken off an informational answer.
	server []string
	// ray is the request's CF-Ray, which the entrypoint's sanitizer set.
	ray string
	// delayed is the pending flush of a body of known length, or of the
	// head of an untyped stream; done stops it once the handler ends,
	// however it ends, or the connection is hijacked.
	delayed *time.Timer
	done    bool
}

// moveServer runs once, under mu, as the head is about to be written with
// code. The proxy copies the app's headers in canonical form, so plain map
// access finds them, and costs the interpreter no reflective method call.
func (w *originServerWriter) moveServer(code int) {
	w.moved = true
	h := w.ResponseWriter.Header()
	server := h["Server"]
	if len(server) == 0 {
		server = w.server
	}
	delete(h, "Server")
	if len(server) == 0 || server[0] == "" {
		server = []string{"Render"}
	}
	h[originServerHeader] = server
	if w.ray != "" {
		h["Cf-Ray"] = []string{w.ray}
	}
	// Set by the service's edge cache when caching is on (lego/operator's
	// edgecache); Render's edge reports every other answer as DYNAMIC.
	if len(h["Cf-Cache-Status"]) == 0 {
		h["Cf-Cache-Status"] = []string{"DYNAMIC"}
	}
	// No body follows a 204 or 304, which the proxy does not flush either.
	if code == http.StatusNoContent || code == http.StatusNotModified {
		w.done = true
		return
	}
	w.stream = len(h["Content-Length"]) == 0 || isEventStream(h["Content-Type"])
	w.headWaits = w.stream && !w.head && len(h["Content-Type"]) == 0 && len(h["Content-Encoding"]) == 0
}

func isEventStream(contentType []string) bool {
	if len(contentType) == 0 {
		return false
	}
	mediaType, _, _ := mime.ParseMediaType(contentType[0])
	return mediaType == "text/event-stream"
}

func (w *originServerWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	// An informational answer (100, 103) precedes the real one. It goes out
	// with the header map as it stands, so the app's Server moves now too.
	if code >= 100 && code <= 199 && code != http.StatusSwitchingProtocols {
		h := w.ResponseWriter.Header()
		if server := h["Server"]; len(server) > 0 {
			w.server = server
			delete(h, "Server")
			h[originServerHeader] = server
		}
		w.ResponseWriter.WriteHeader(code)
		return
	}
	if !w.moved && code == http.StatusServiceUnavailable && w.noResponse.Load() {
		const body = "Bad Gateway\n"
		w.replaced = true
		h := w.Header()
		h.Del("Retry-After")
		h.Set("X-Render-Routing", "no-deploy")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Content-Length", strconv.Itoa(len(body)))
		h.Set("X-Content-Type-Options", "nosniff")
		w.moveServer(http.StatusBadGateway)
		w.ResponseWriter.WriteHeader(http.StatusBadGateway)
		if !w.head {
			_, _ = io.WriteString(w.ResponseWriter, body)
		}
		return
	}
	if !w.moved {
		w.moveServer(code)
	}
	w.ResponseWriter.WriteHeader(code)
	w.flushed()
}

func (w *originServerWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.replaced {
		return len(b), nil
	}
	if !w.moved {
		w.moveServer(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	if n > 0 {
		w.headWaits = false
	}
	w.flushed()
	return n, err
}

// flushed flushes a stream at once and schedules the delayed flush of any
// other body, under mu. An untyped stream's head, before its body starts,
// gets a delayed flush of streamHeadWait instead, which the flush of its
// first piece takes over.
func (w *originServerWriter) flushed() {
	switch {
	case w.done:
	case w.headWaits:
		if w.delayed == nil {
			w.delayed = time.AfterFunc(streamHeadWait, w.delayedFlush)
		}
	case w.stream:
		w.stopDelayed()
		_ = w.rc.Flush()
	case w.delayed == nil:
		w.delayed = time.AfterFunc(proxyFlushInterval, w.delayedFlush)
	}
}

func (w *originServerWriter) delayedFlush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.delayed = nil
	if !w.done {
		_ = w.rc.Flush()
	}
}

// stop ends the delayed flush: nothing may write to the response once the
// handler has returned or the connection is hijacked.
func (w *originServerWriter) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.done = true
	w.stopDelayed()
}

func (w *originServerWriter) stopDelayed() {
	if w.delayed != nil {
		w.delayed.Stop()
		w.delayed = nil
	}
}

func (w *originServerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *originServerWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.moved {
		w.moveServer(http.StatusOK)
	}
	if w.headWaits {
		// The head waits for the stream's first piece, as after WriteHeader.
		w.flushed()
		return
	}
	_ = w.rc.Flush()
}

func (w *originServerWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("underlying response writer does not support hijacking")
	}
	w.stop()
	return hijacker.Hijack()
}
