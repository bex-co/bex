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
	"crypto/tls"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestHostRedirectOnTheDeployedTraefik is w4/m966's actual-proxy gate. The
// redirect Ingress's chain, as the operator writes it, runs in the deployed
// Traefik release behind the entrypoint sanitizer, on a plain router and its
// TLS sibling, and answers as Render's redirecting half of a www/apex pair
// did (docs/render-artifacts/custom-domain-pairing.md, 2026-12-11): plain
// HTTP goes to HTTPS on its own host, HTTPS on to the canonical host, each
// with 301 for GET and HEAD and 307 for every other method, Go's
// http.Redirect body, the path and raw query byte for byte, the host in
// lower case, cf-cache-status DYNAMIC, a cf-ray and no rndr-id. The plugin's
// redirect stands alone (w4/846), an inbound IP rule refuses a caller before
// it, and where BEX_HTTPS_REDIRECT is off the RedirectRegex alone still sends
// the redirecting half to the canonical host. Opt-in: needs Docker.
func TestHostRedirectOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the www/apex redirect on the deployed Traefik release")
	}
	const source, canonical = "www.example.com", "example.com"
	pair := map[string]any{"probe-pair": hostRedirectsSpec(map[string]string{source: canonical}, false)}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = io.WriteString(rw, "app "+req.Method)
	})
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	send := func(t *testing.T, method, url, host string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}
	run := func(t *testing.T, label string, chain []string, middlewares map[string]any, readyStatus int) (base, tlsBase string) {
		t.Helper()
		dockerArgs, traefikArgs := tenantEdgeArgs(t)
		return runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
			label: label, chain: chain, tls: true,
			middlewares: tenantEdgeMiddlewares(middlewares),
			readyPath:   "/ready", readyStatus: readyStatus,
			dockerArgs: dockerArgs, traefikArgs: traefikArgs,
		})
	}

	t.Run("the operator's chain", func(t *testing.T) {
		base, tlsBase := run(t, "host-redirect", []string{"probe-pair"}, pair, http.StatusMovedPermanently)
		const path = "/m966/a%20b/c;d?x=%zz&y=1+2&&z"
		for _, tc := range []struct {
			name, method string
			tls          bool
			host         string
			code         int
			location     string
		}{
			{"http GET", http.MethodGet, false, source, 301, "https://" + source + path},
			{"http HEAD", http.MethodHead, false, source, 301, "https://" + source + path},
			{"http POST", http.MethodPost, false, source, 307, "https://" + source + path},
			{"http with an uppercase host", http.MethodGet, false, "WWW.Example.COM", 301, "https://" + source + path},
			{"https GET", http.MethodGet, true, source, 301, "https://" + canonical + path},
			{"https HEAD", http.MethodHead, true, source, 301, "https://" + canonical + path},
			{"https POST", http.MethodPost, true, source, 307, "https://" + canonical + path},
			{"https PUT", http.MethodPut, true, source, 307, "https://" + canonical + path},
			{"https OPTIONS", http.MethodOptions, true, source, 307, "https://" + canonical + path},
			{"https with an uppercase host", http.MethodGet, true, "WWW.Example.COM", 301, "https://" + canonical + path},
			{"https with an explicit :443", http.MethodGet, true, source + ":443", 301, "https://" + canonical + path},
		} {
			t.Run(tc.name, func(t *testing.T) {
				url := base + path
				if tc.tls {
					url = tlsBase + path
				}
				resp, body := send(t, tc.method, url, tc.host)
				contentType, wantBody := "", ""
				if tc.code == http.StatusMovedPermanently {
					contentType = "text/html; charset=utf-8"
					if tc.method == http.MethodGet {
						wantBody = `<a href="` + strings.ReplaceAll(tc.location, "&", "&amp;") + `">Moved Permanently</a>.` + "\n\n"
					}
				}
				h := resp.Header
				if resp.StatusCode != tc.code || h.Get("Location") != tc.location || h.Get("Content-Type") != contentType || body != wantBody ||
					h.Get("Cf-Cache-Status") != "DYNAMIC" || !cfRayShape.MatchString(h.Get("Cf-Ray")) || h.Get("Server") != "cloudflare" || h.Get("Rndr-Id") != "" {
					t.Fatalf("%d Location %q Content-Type %q body %q headers %v; want %d to %q, %q, %q, DYNAMIC, a ray, cloudflare and no rndr-id",
						resp.StatusCode, h.Get("Location"), h.Get("Content-Type"), body, h, tc.code, tc.location, contentType, wantBody)
				}
			})
		}
	})

	// A static site's pair: the HTTP hop and the hop on to the canonical
	// host both read BYPASS every time, as Render's CDN stores neither
	// (w4/m966, w8-routine/539), both varying by encoding with no Age.
	t.Run("a static site's pair", func(t *testing.T) {
		// h2HeaderNames asks for probe.onbex.co.
		static := map[string]any{"probe-pair": hostRedirectsSpec(map[string]string{source: canonical, "probe.onbex.co": canonical}, true)}
		base, tlsBase := run(t, "host-redirect-static", []string{"probe-pair"}, static, http.StatusMovedPermanently)
		for i, tc := range []struct {
			url, location, status string
		}{
			{tlsBase + "/stored", "https://" + canonical + "/stored", "BYPASS"},
			{tlsBase + "/stored", "https://" + canonical + "/stored", "BYPASS"},
			{base + "/stored", "https://" + source + "/stored", "BYPASS"},
			{base + "/stored", "https://" + source + "/stored", "BYPASS"},
		} {
			resp, _ := send(t, http.MethodGet, tc.url, source)
			h := resp.Header
			if resp.StatusCode != 301 || h.Get("Location") != tc.location || h.Get("Cf-Cache-Status") != tc.status || h.Get("Vary") != "accept-encoding" || h.Get("Rndr-Id") != "" || len(h.Values("Age")) != 0 {
				t.Errorf("#%d %s: %d %v; want 301 to %q reading %s, varying by encoding, with no rndr-id and no Age", i, tc.url, resp.StatusCode, h, tc.location, tc.status)
			}
		}
		staticPairHopOrder(t, tlsBase, source)
	})

	// BEX_HTTPS_REDIRECT=false: the RedirectRegex alone sends either scheme
	// to the canonical host in one hop, never to the app. It matches only the
	// redirecting host, so the readiness probe reaches the origin.
	t.Run("the redirect turned off", func(t *testing.T) {
		regex := map[string]any{"probe-regex": redirectRegexHTTPMiddlewareSpec(source, canonical)}
		base, tlsBase := run(t, "host-redirect-off", []string{"probe-regex"}, regex, http.StatusOK)
		for _, url := range []string{base + "/x?q=1", tlsBase + "/x?q=1"} {
			if resp, body := send(t, http.MethodGet, url, "WWW.Example.COM"); resp.StatusCode != 301 || resp.Header.Get("Location") != "https://"+canonical+"/x?q=1" {
				t.Errorf("%s: %d Location %q body %q; want the RedirectRegex's 301 to the canonical host", url, resp.StatusCode, resp.Header.Get("Location"), body)
			}
		}
	})

	t.Run("an inbound IP rule refuses first", func(t *testing.T) {
		refused := map[string]any{"probe-deny": cidrMiddlewareSpec([]string{"192.0.2.0/24"})}
		maps.Copy(refused, pair)
		base, tlsBase := run(t, "host-redirect-deny", []string{"probe-deny", "probe-pair"}, refused, http.StatusForbidden)
		for _, url := range []string{base + "/x?q=1", tlsBase + "/x?q=1"} {
			if resp, _ := send(t, http.MethodGet, url, source); resp.StatusCode != http.StatusForbidden || resp.Header.Get("Location") != "" {
				t.Errorf("%s: %d Location %q; want 403 before any redirect", url, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
	})
}

// staticPairHopOrder reads the order of the hop from source, a static site's
// redirecting host, and from probe.onbex.co, on to the canonical host over
// HTTPS: location in lower case, and ahead of vary to a HEAD and over HTTP/2,
// as 12 static pairs' read on Render on 2026-12-29 (w8-routine/549). A path's
// first HEAD names the length of its GET's body, and the next none, as 52
// pairs' did that day (w8-routine/556).
func staticPairHopOrder(t *testing.T, tlsBase, source string) {
	t.Helper()
	for method, want := range map[string][]string{
		http.MethodGet:  {"Date", "Content-Type", "Content-Length", "Connection", "Vary", "location", "cf-cache-status", "Server", "CF-RAY"},
		http.MethodHead: {"Date", "Content-Type", "Connection", "location", "cf-cache-status", "Vary", "Server", "CF-RAY"},
	} {
		answers, _ := keepAliveExchange(t, tlsBase, method+" /stored HTTP/1.1\r\nHost: "+source+"\r\nConnection: close\r\n\r\n")
		if len(answers) != 1 || !slices.Equal(answers[0].names, want) {
			t.Errorf("%s over HTTPS: %+v; want one answer with the fields %q", method, answers, want)
		}
	}
	h2HeaderNames(t, tlsBase, http.MethodGet, "/stored") // a HEAD before any GET would name a length
	for method, want := range map[string][]string{
		http.MethodGet:  {":status", "date", "content-type", "content-length", "location", "cf-cache-status", "vary", "server", "cf-ray"},
		http.MethodHead: {":status", "date", "content-type", "location", "cf-cache-status", "vary", "server", "cf-ray"},
	} {
		if got := h2HeaderNames(t, tlsBase, method, "/stored"); !slices.Equal(got, want) {
			t.Errorf("%s over HTTP/2:\n got %q\nwant %q", method, got, want)
		}
	}
	const body = `<a href="https://example.com/first-556">Moved Permanently</a>.` + "\n\n"
	for i, want := range []string{strconv.Itoa(len(body)), ""} {
		answers, _ := keepAliveExchange(t, tlsBase, "HEAD /first-556 HTTP/1.1\r\nHost: "+source+"\r\nConnection: close\r\n\r\n")
		if len(answers) != 1 || answers[0].header.Get("Content-Length") != want {
			t.Errorf("HEAD #%d of a path over HTTPS: %+v; want one answer with Content-Length %q", i+1, answers, want)
		}
		length := ""
		for _, hf := range h2AnswerFields(t, tlsBase, http.MethodHead, "/first-556") { // to probe.onbex.co
			if hf.Name == "content-length" {
				length = hf.Value
			}
		}
		if length != want {
			t.Errorf("HEAD #%d of a path over HTTP/2: content-length %q, want %q", i+1, length, want)
		}
	}
}
