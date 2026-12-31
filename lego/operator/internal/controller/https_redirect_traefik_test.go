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

package controller

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/notserving"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestHTTPSRedirectOnTheDeployedTraefik is w8/357's actual-proxy gate. Each
// redirect spec, a web service's, a static site's and the unknown host's,
// runs in the deployed Traefik release, behind the entrypoint sanitizer as in
// production, on a plain router and its TLS sibling. Plain HTTP gets Render's
// codes: 301 for GET, HEAD and a WebSocket upgrade, 307 for every other
// method. Every redirect keeps the path and raw query, even when the caller
// forges X-Forwarded-Proto, and HTTPS reaches the app. Every redirect carries
// Render's cf-cache-status, the request's cf-ray and no rndr-id (w4/m703): a
// static site's 301 reads BYPASS every time, with no Age (w8-routine/539),
// every other redirect DYNAMIC; the unknown host's passed-through answer reads
// DYNAMIC with no rndr-id. A POST that waits to send its body reads 100
// Continue, then the 307 once it is sent (w8-routine/m997). Over HTTPS the
// app reads a request only once its body has arrived, with its
// Content-Length and no Expect (w8-routine/525). A port in the request's host
// is read as on Render (testRedirectReadsThePort). Opt-in: needs Docker.
func TestHTTPSRedirectOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the redirect on the deployed Traefik release")
	}
	for _, route := range []struct {
		name string
		spec map[string]any
		// static301 is the status of a 301 for path, which has a query.
		static301 string
		// passedStatus is the cf-cache-status of an HTTPS answer, and
		// passedRndrID whether it keeps its rndr-id.
		passedStatus string
		passedRndrID bool
	}{
		{"web service", httpsRedirectSpec, "DYNAMIC", "", true},
		{"static site", staticSiteRedirectSpec, "BYPASS", "", true},
		{"unknown host", platformFallbackRedirectSpec, "DYNAMIC", "DYNAMIC", false},
	} {
		t.Run(route.name, func(t *testing.T) {
			testHTTPSRedirectRoute(t, route.spec, route.static301, route.passedStatus, route.passedRndrID)
		})
	}
}

func testHTTPSRedirectRoute(t *testing.T, spec map[string]any, status301, passedStatus string, passedRndrID bool) {
	reached := make(chan struct{}, 1)
	origin := heldOrigin(reached, func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("X-Seen-Host", req.Host+" "+req.Header.Get("X-Forwarded-Host"))
		_, _ = io.WriteString(rw, "app "+req.Method)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "https-redirect", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": spec}),
		readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	send := func(t *testing.T, method, url string, header http.Header) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = cmp.Or(header.Get("Host"), "probe.onbex.co")
		maps.Copy(req.Header, header)
		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}
	// edge checks a redirect's or passed-through answer's edge headers.
	edge := func(t *testing.T, resp *http.Response, status string, rndrID bool) {
		t.Helper()
		h := resp.Header
		if h.Get("Cf-Cache-Status") != status || !cfRayShape.MatchString(h.Get("Cf-Ray")) || h.Get("Server") != "cloudflare" ||
			(h.Get("Rndr-Id") != "") != rndrID {
			t.Errorf("%d: cf-cache-status %q cf-ray %q server %q rndr-id %q; want %q, a ray, cloudflare and rndr-id %v",
				resp.StatusCode, h.Get("Cf-Cache-Status"), h.Get("Cf-Ray"), h.Get("Server"), h.Get("Rndr-Id"), status, rndrID)
		}
	}

	const path = "/x/a%20b?q=1&r=%2F"
	const want = "https://probe.onbex.co" + path
	// Go's http.Redirect body, as Render sends it; HEAD and 307s carry none.
	const html = `<a href="https://probe.onbex.co/x/a%20b?q=1&amp;r=%2F">Moved Permanently</a>.` + "\n\n"
	for _, tc := range []struct {
		name, method string
		header       http.Header
		code         int
		contentType  string
		body         string
	}{
		{"GET", http.MethodGet, nil, 301, "text/html; charset=utf-8", html},
		{"HEAD", http.MethodHead, nil, 301, "text/html; charset=utf-8", ""},
		{"POST", http.MethodPost, nil, 307, "", ""},
		{"PUT", http.MethodPut, nil, 307, "", ""},
		{"PATCH", http.MethodPatch, nil, 307, "", ""},
		{"DELETE", http.MethodDelete, nil, 307, "", ""},
		{"OPTIONS", http.MethodOptions, nil, 307, "", ""},
		{"a forged https proto", http.MethodPost, http.Header{"X-Forwarded-Proto": {"https"}}, 307, "", ""},
		{"a WebSocket upgrade", http.MethodGet, http.Header{
			"Connection": {"Upgrade"}, "Upgrade": {"websocket"},
			"Sec-Websocket-Version": {"13"}, "Sec-Websocket-Key": {"dGhlIHNhbXBsZSBub25jZQ=="},
		}, 301, "text/html; charset=utf-8", html},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := send(t, tc.method, base+path, tc.header)
			if resp.StatusCode != tc.code || resp.Header.Get("Location") != want || resp.Header.Get("Content-Type") != tc.contentType || body != tc.body {
				t.Fatalf("%d Location %q Content-Type %q body %q; want %d %q %q %q",
					resp.StatusCode, resp.Header.Get("Location"), resp.Header.Get("Content-Type"), body, tc.code, want, tc.contentType, tc.body)
			}
			status := "DYNAMIC"
			if tc.code == http.StatusMovedPermanently {
				status = status301
			}
			edge(t, resp, status, false)
		})
	}

	testRedirectOfAFragment(t, base, path, want)

	if status301 != "DYNAMIC" {
		// A static site's path with no query: Render's CDN stores none of
		// its 301s, so GET and HEAD read BYPASS with no Age, the first time
		// and the next (w8-routine/539).
		for i, method := range []string{http.MethodGet, http.MethodGet, http.MethodHead, http.MethodHead} {
			resp, _ := send(t, method, base+"/stored", nil)
			edge(t, resp, "BYPASS", false)
			if age := resp.Header.Values("Age"); len(age) != 0 || resp.Header.Get("Vary") != "accept-encoding" {
				t.Errorf("#%d %s /stored: Age %q Vary %q; want no Age, and Vary accept-encoding", i, method, age, resp.Header.Get("Vary"))
			}
		}
	}
	testRedirectLengthToAHead(t, status301 != "DYNAMIC", func(path string) string {
		resp, _ := send(t, http.MethodHead, base+path, nil)
		return resp.Header.Get("Content-Length")
	})

	// w8-routine/m997: a client that waits to send its body reads 100
	// Continue first, and the 307 once the body is sent, on a connection
	// the edge keeps, as Render's edge reads the body before it redirects.
	t.Run("POST waiting for 100 Continue", func(t *testing.T) {
		conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		br := bufio.NewReader(conn)
		_, _ = io.WriteString(conn, "POST "+path+" HTTP/1.1\r\nHost: probe.onbex.co\r\nContent-Length: 3\r\nExpect: 100-continue\r\n\r\n")
		if line, err := br.ReadString('\n'); err != nil || line != "HTTP/1.1 100 Continue\r\n" {
			t.Fatalf("%q %v; want 100 Continue before the body is sent", line, err)
		}
		if line, _ := br.ReadString('\n'); line != "\r\n" {
			t.Fatalf("100 Continue carries %q; want no header", line)
		}
		_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if _, err := br.Peek(1); err == nil {
			t.Fatal("the redirect came before the body was sent")
		}
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, _ = io.WriteString(conn, "a=1")
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		if resp.StatusCode != http.StatusTemporaryRedirect || resp.Header.Get("Location") != want || resp.Close {
			t.Fatalf("%d Location %q Connection %q; want the 307 on a kept connection", resp.StatusCode, resp.Header.Get("Location"), resp.Header.Get("Connection"))
		}
		edge(t, resp, "DYNAMIC", false)
	})

	testRedirectReadsThePort(t, func(url, host string) *http.Response {
		resp, _ := send(t, http.MethodGet, url, http.Header{"Host": {host}})
		return resp
	}, base, tlsBase)
	testHTTPSHoldsTheBody(t, tlsBase, reached)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run("HTTPS "+method+" reaches the app", func(t *testing.T) {
			resp, body := send(t, method, tlsBase+path, nil)
			if resp.StatusCode != http.StatusOK || body != "app "+method || resp.Header.Get("Location") != "" {
				t.Fatalf("%d Location %q body %q; want the app's 200", resp.StatusCode, resp.Header.Get("Location"), body)
			}
			edge(t, resp, passedStatus, passedRndrID)
		})
	}
}

// testRedirectOfAFragment sends path with a fragment to base over plain HTTP,
// and reads a Location of want, without it (w8-routine/587), and the path of a
// target with a space in it as the edge writes it again (w8-routine/594).
func testRedirectOfAFragment(t *testing.T, base, path, want string) {
	t.Helper()
	answer, _ := rawExchange(t, strings.TrimPrefix(base, "http://"), false, "GET "+path+"#a?b c HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
	if status, _, header, _ := rawAnswerParts(answer); status != "HTTP/1.1 301 Moved Permanently" || header["Location"] != want {
		t.Errorf("a target with a fragment: %q Location %q; want a 301 to %q", status, header["Location"], want)
	}
	answer, _ = rawExchange(t, strings.TrimPrefix(base, "http://"), false, "GET /x//café%2Fmenu 1.pdf%e HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
	if _, _, header, _ := rawAnswerParts(answer); header["Location"] != "https://probe.onbex.co/x/caf%C3%A9/menu%201.pdf" {
		t.Errorf("a target with a space: Location %q", header["Location"])
	}
}

// testRedirectLengthToAHead is w8-routine/556's row of a route's redirect: a
// static site's 301 names its body's Content-Length to a path's first HEAD and
// none to the next, and every other names none. headLength is the
// Content-Length a plain-HTTP HEAD of a path reads.
func testRedirectLengthToAHead(t *testing.T, staticSite bool, headLength func(path string) string) {
	t.Helper()
	first := ""
	if staticSite {
		first = strconv.Itoa(len(`<a href="https://probe.onbex.co/first-556">Moved Permanently</a>.` + "\n\n"))
	}
	for i, want := range []string{first, ""} {
		if got := headLength("/first-556"); got != want {
			t.Errorf("HEAD #%d of /first-556: Content-Length %q, want %q", i+1, got, want)
		}
	}
}

// heldOrigin is app, but for /held, which tells reached when the app first
// reads the request and answers how its body came (w8-routine/525).
func heldOrigin(reached chan<- struct{}, app http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/held" {
			app(rw, req)
			return
		}
		select {
		case reached <- struct{}{}:
		default:
		}
		body, _ := io.ReadAll(req.Body)
		rw.Header().Set("X-Seen-Request-Start", req.Header.Get("X-Request-Start"))
		_, _ = fmt.Fprintf(rw, "%d %v %q %s", req.ContentLength, req.TransferEncoding, req.Header.Get("Expect"), body)
	})
}

// testHTTPSHoldsTheBody is w8-routine/525's rows of a route's chain: over
// HTTPS the edge holds a request until its body has arrived, as Render's
// does, writing 100 Continue at once to a client that waits for it; the
// app, whose /held answer reached tells of, gets the body with its
// Content-Length, a chunked one too, no Expect and an X-Request-Start of
// the moment it passed on, over HTTP/1.1 and HTTP/2.
func testHTTPSHoldsTheBody(t *testing.T, tlsBase string, reached <-chan struct{}) {
	// drain forgets the read of an earlier request.
	drain := func() {
		select {
		case <-reached:
		default:
		}
	}
	notReached := func(t *testing.T) {
		t.Helper()
		select {
		case <-reached:
			t.Fatal("the app read the request before its body was sent")
		case <-time.After(500 * time.Millisecond):
		}
	}
	const heldEcho = `3 [] "" abc`
	for _, tc := range []struct {
		name, head, first, rest string
		cont                    bool
	}{
		{"waiting for 100 Continue", "Content-Length: 3\r\nExpect: 100-continue\r\n", "ab", "c", true},
		{"a chunked body", "Transfer-Encoding: chunked\r\n", "3\r\nabc\r\n", "0\r\n\r\n", false},
	} {
		t.Run("HTTPS holds "+tc.name, func(t *testing.T) {
			drain()
			conn, err := tls.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"), &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			br := bufio.NewReader(conn)
			_, _ = io.WriteString(conn, "POST /held HTTP/1.1\r\nHost: probe.onbex.co\r\n"+tc.head+"\r\n")
			if tc.cont {
				if line, err := br.ReadString('\n'); err != nil || line != "HTTP/1.1 100 Continue\r\n" {
					t.Fatalf("%q %v; want 100 Continue before the body is sent", line, err)
				}
				if line, _ := br.ReadString('\n'); line != "\r\n" {
					t.Fatalf("100 Continue carries %q; want no header", line)
				}
			}
			_, _ = io.WriteString(conn, tc.first)
			notReached(t)
			restAt := time.Now().UnixMicro()
			_, _ = io.WriteString(conn, tc.rest)
			resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK || string(body) != heldEcho || resp.Close {
				t.Fatalf("%d %q Connection %q; want the app's %q on a kept connection", resp.StatusCode, body, resp.Header.Get("Connection"), heldEcho)
			}
			// Render's proxy stamps the request once its body has come. The
			// edge's clock may be a little behind this one; a stamp from before
			// the body's end is over 500 ms early.
			if start, _ := strconv.ParseInt(resp.Header.Get("X-Seen-Request-Start"), 10, 64); start < restAt-(100*time.Millisecond).Microseconds() {
				t.Errorf("X-Request-Start %d names a moment before the body's end was sent (%d)", start, restAt)
			}
		})
	}
	t.Run("HTTP/2 holds a streamed body", func(t *testing.T) {
		drain()
		h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true}
		defer h2.CloseIdleConnections()
		pr, pw := io.Pipe()
		req, err := http.NewRequest(http.MethodPost, tlsBase+"/held", pr)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "probe.onbex.co"
		answered := make(chan string, 1)
		go func() {
			resp, err := h2.RoundTrip(req)
			if err != nil {
				answered <- err.Error()
				return
			}
			defer func() { _ = resp.Body.Close() }()
			body, _ := io.ReadAll(resp.Body)
			answered <- fmt.Sprintf("%s %d %s", resp.Proto, resp.StatusCode, body)
		}()
		_, _ = io.WriteString(pw, "ab")
		notReached(t)
		_, _ = io.WriteString(pw, "c")
		_ = pw.Close()
		if got, want := <-answered, "HTTP/2.0 200 "+heldEcho; got != want {
			t.Fatalf("%q; want %q", got, want)
		}
	})
}

// TestSuspendedHeadersOnTheDeployedTraefik is w4/755's actual-proxy gate: all
// four suspended route shapes (owner/platform × web service/static site) run
// through the deployed Traefik release, with the production entrypoint
// middlewares and the route chain the operator writes for each
// (suspendedRoute), in front of notserving.WriteSuspended as the activator
// calls it. It proves cf-cache-status, x-render-routing, rndr-id,
// x-render-origin-server, server and cf-ray end to end, and the Vary of each
// answer to a request naming gzip and to one naming no encoding: none on a
// web service's, as on Render (w8-routine/542), and Accept-Encoding on an
// owner-suspended static site's GET and HEAD alone. A route whose IP rules
// name other addresses than the client's answers the edge's 403 instead.
// Opt-in: needs Docker.
func TestSuspendedHeadersOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the suspended routes on the deployed Traefik release")
	}
	for _, tc := range []struct {
		name          string
		typ           string
		platform      bool
		wantRouting   string
		wantGetCache  string
		wantPostCache string
		wantGetVary   string
		wantPage      string
		ipRules       []string
	}{
		{
			name:          "owner-suspended web service",
			typ:           appv1alpha1.TypeWebService,
			platform:      false,
			wantRouting:   notserving.RoutingSuspendByUser,
			wantGetCache:  "DYNAMIC",
			wantPostCache: "DYNAMIC",
			wantGetVary:   "",
			wantPage:      notserving.SuspendedPage,
		},
		{
			name:          "platform-suspended web service",
			typ:           appv1alpha1.TypeWebService,
			platform:      true,
			wantRouting:   notserving.RoutingSuspend,
			wantGetCache:  "DYNAMIC",
			wantPostCache: "DYNAMIC",
			wantGetVary:   "",
			wantPage:      notserving.PlatformSuspendedPage,
		},
		{
			name:          "owner-suspended static site",
			typ:           appv1alpha1.TypeStaticSite,
			platform:      false,
			wantRouting:   notserving.RoutingSuspendByUser,
			wantGetCache:  "BYPASS",
			wantPostCache: "DYNAMIC",
			wantGetVary:   "Accept-Encoding",
			wantPage:      notserving.SuspendedPage,
		},
		{
			name:          "platform-suspended static site",
			typ:           appv1alpha1.TypeStaticSite,
			platform:      true,
			wantRouting:   notserving.RoutingSuspend,
			wantGetCache:  "DYNAMIC",
			wantPostCache: "DYNAMIC",
			wantGetVary:   "",
			wantPage:      notserving.PlatformSuspendedPage,
		},
		{
			name:    "suspended web service with IP rules",
			typ:     appv1alpha1.TypeWebService,
			ipRules: []string{"203.0.113.0/24"},
		},
		{
			name:    "suspended static site with IP rules",
			typ:     appv1alpha1.TypeStaticSite,
			ipRules: []string{"203.0.113.0/24"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := appWithAllowList("probe", tc.ipRules, tc.typ)
			app.Spec.Suspended = true
			if tc.platform {
				app.Annotations = map[string]string{appv1alpha1.AnnotationFreeHoursSuspended: "2026-11"}
			}
			chain, middlewares := suspendedRoute(t, app)
			origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
				notserving.WriteSuspended(rw, req, notserving.SuspendedOptions{
					Platform:   app.PlatformSuspended(),
					StaticSite: app.Spec.Type == appv1alpha1.TypeStaticSite,
				})
			})
			dockerArgs, traefikArgs := tenantEdgeArgs(t, websocketEgressPlugin)
			_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
				label: "suspended-headers", chain: chain, tls: true,
				middlewares: tenantEdgeMiddlewares(middlewares),
				readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
				dockerArgs: dockerArgs, traefikArgs: traefikArgs,
			})
			// DisableCompression: a request with no Accept-Encoding names none.
			transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true, DisableCompression: true}
			for _, m := range []struct {
				method, wantCache, wantVary string
			}{
				{http.MethodGet, tc.wantGetCache, tc.wantGetVary},
				{http.MethodHead, tc.wantGetCache, tc.wantGetVary},
				{http.MethodPost, tc.wantPostCache, ""},
			} {
				for _, acceptEncoding := range []string{"gzip", ""} {
					req, err := http.NewRequest(m.method, tlsBase+"/", nil)
					if err != nil {
						t.Fatal(err)
					}
					req.Host = "probe.onbex.co"
					if acceptEncoding != "" {
						req.Header.Set("Accept-Encoding", acceptEncoding)
					}
					resp, err := transport.RoundTrip(req)
					if err != nil {
						t.Fatal(err)
					}
					body, _ := io.ReadAll(resp.Body)
					_ = resp.Body.Close()
					h := resp.Header
					if tc.ipRules != nil {
						if resp.StatusCode != http.StatusForbidden || h.Get("X-Render-Routing") != "" || h.Get("Rndr-Id") != "" ||
							(m.method != http.MethodHead && string(body) != "Forbidden") {
							t.Errorf("%s %q = %d %v %q, want the edge's 403 with no x-render-routing or rndr-id", m.method, acceptEncoding, resp.StatusCode, h, body)
						}
						continue
					}
					if resp.StatusCode != http.StatusServiceUnavailable {
						t.Fatalf("%s %q: status = %d, want 503", m.method, acceptEncoding, resp.StatusCode)
					}
					wantBody := tc.wantPage
					if m.method == http.MethodHead {
						wantBody = ""
					}
					if h.Get("X-Render-Routing") != tc.wantRouting ||
						h.Get("Cf-Cache-Status") != m.wantCache ||
						strings.Join(h.Values("Vary"), ", ") != m.wantVary ||
						h.Get("Rndr-Id") != "" ||
						h.Get("X-Render-Origin-Server") != "" ||
						h.Get("Content-Type") != "text/html; charset=utf-8" ||
						h.Get("Content-Length") != strconv.Itoa(len(tc.wantPage)) ||
						h.Get("Content-Encoding") != "" ||
						h.Get("Retry-After") != "" ||
						h.Get("Cache-Control") != "" ||
						string(body) != wantBody ||
						h.Get("Server") != "cloudflare" ||
						!cfRayShape.MatchString(h.Get("Cf-Ray")) {
						t.Errorf("%s %q: routing=%q cache=%q vary=%q rndr-id=%q origin=%q ct=%q length=%q encoding=%q retry=%q cc=%q server=%q ray=%q body=%q; want routing=%q cache=%q vary=%q, no rndr-id or origin, server=cloudflare",
							m.method, acceptEncoding, h.Get("X-Render-Routing"), h.Get("Cf-Cache-Status"), h.Values("Vary"), h.Get("Rndr-Id"), h.Get("X-Render-Origin-Server"),
							h.Get("Content-Type"), h.Get("Content-Length"), h.Get("Content-Encoding"), h.Get("Retry-After"), h.Get("Cache-Control"), h.Get("Server"), h.Get("Cf-Ray"), string(body),
							tc.wantRouting, m.wantCache, m.wantVary)
					}
				}
			}
		})
	}
}

// suspendedRoute is the route chain the operator writes for a suspended
// app's public host, and the Middlewares it names, from a reconcile against a
// fake cluster, named without their namespace, as the file provider reads
// them. The route must lead to the activator, which answers the suspension.
func suspendedRoute(t *testing.T, app *appv1alpha1.App) (chain []string, middlewares map[string]any) {
	t.Helper()
	ctx := context.Background()
	scheme := newIPAllowListScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app.DeepCopy()).Build()
	r := &AppReconciler{
		Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
		HTTPSRedirect: true, ActivatorService: "bex-activator", ActivatorPort: 8080,
	}
	hosts := []string{app.Name + ".onbex.co"}
	var reason string
	var err error
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		reason, err = r.convergeStaticRouting(ctx, app, hosts)
	} else {
		svc, port, berr := r.ingressBackend(ctx, app, 10000, false, false)
		if berr != nil {
			t.Fatal(berr)
		}
		reason, err = r.reconcileIngressWithMiddlewares(ctx, app, hosts, svc, port)
	}
	if err != nil {
		t.Fatalf("%s: %v", reason, err)
	}
	ing := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: app.Name, Namespace: app.Namespace}, ing); err != nil {
		t.Fatal(err)
	}
	if backend := ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name; backend != activatorAliasName(app.Name) {
		t.Fatalf("suspended route leads to %q, want the activator", backend)
	}
	middlewares = map[string]any{}
	for ref := range strings.SplitSeq(ing.Annotations[traefikRouterMiddlewaresAnnotation], ",") {
		name := strings.TrimSuffix(strings.TrimPrefix(ref, app.Namespace+"-"), "@kubernetescrd")
		mw := &unstructured.Unstructured{}
		mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: app.Namespace}, mw); err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		chain = append(chain, name)
		middlewares[name] = mw.Object["spec"]
	}
	return chain, middlewares
}

// TestSandboxPortsRndrIDOnTheDeployedTraefik is w9/163's actual-proxy gate:
// behind the sandbox-ports route's Middleware (config/sandbox-ports, the
// suspended web service's spec), an answer reads the Rndr-Id the edge gave it
// and nothing else. The edge gives the request's back on every answer but its
// own 404, so a live port's answer, a WebSocket's 101 included, has exactly
// one, and the 404 has none. Opt-in: needs Docker.
func TestSandboxPortsRndrIDOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the sandbox-ports route on the deployed Traefik release")
	}
	// The edge's contract (lego/backend/internal/sandboxports Proxy).
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		id := req.Header.Get("Rndr-Id")
		switch req.URL.Path {
		case "/none":
			rw.Header().Set("Cf-Cache-Status", "DYNAMIC")
			rw.Header().Set("X-Render-Routing", "no-server")
			http.Error(rw, "Not Found", http.StatusNotFound)
		case "/ws":
			conn, _, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nRndr-Id: "+id+"\r\n\r\n")
		default:
			rw.Header().Set("Rndr-Id", id)
			rw.Header().Set("X-Seen-Rndr-Id", id)
			_, _ = io.WriteString(rw, "app")
		}
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "sandbox-ports", chain: []string{"sandbox-ports-rndr-id"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"sandbox-ports-rndr-id": suspendedWebRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	for _, tc := range []struct {
		path, status string
		code, ids    int
	}{
		{"/none", "DYNAMIC", http.StatusNotFound, 0},
		{"/", "", http.StatusOK, 1},
		{"/ws", "", http.StatusSwitchingProtocols, 1},
	} {
		req, err := http.NewRequest(http.MethodGet, tlsBase+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "sbx-0123456789abcdefghij--8080.onbex.co"
		if tc.code == http.StatusSwitchingProtocols {
			req.Header = http.Header{
				"Connection": {"Upgrade"}, "Upgrade": {"websocket"},
				"Sec-Websocket-Version": {"13"}, "Sec-Websocket-Key": {"dGhlIHNhbXBsZSBub25jZQ=="},
			}
		}
		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		ids := resp.Header.Values("Rndr-Id")
		if resp.StatusCode != tc.code || len(ids) != tc.ids || resp.Header.Get("Cf-Cache-Status") != tc.status ||
			!cfRayShape.MatchString(resp.Header.Get("Cf-Ray")) {
			t.Errorf("%s = %d %v; want %d, %d Rndr-Id, cf-cache-status %q", tc.path, resp.StatusCode, resp.Header, tc.code, tc.ids, tc.status)
		}
		if seen := resp.Header.Get("X-Seen-Rndr-Id"); seen != "" && ids[0] != seen {
			t.Errorf("%s answered Rndr-Id %q, the edge saw %q", tc.path, ids[0], seen)
		}
	}
}
