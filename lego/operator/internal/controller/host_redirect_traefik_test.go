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
// lower case, cf-cache-status DYNAMIC, a cf-ray and no rndr-id. While an
// edge pod still runs a plugin from before redirectHosts, the RedirectRegex
// behind it still sends HTTPS to the canonical host, and an inbound IP rule
// refuses a caller before either. Opt-in: needs Docker.
func TestHostRedirectOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the www/apex redirect on the deployed Traefik release")
	}
	const source, canonical = "www.example.com", "example.com"
	pair := map[string]any{
		"probe-pair":  hostRedirectsSpec(map[string]string{source: canonical}, false),
		"probe-regex": redirectRegexHTTPMiddlewareSpec(source, canonical),
	}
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
		base, tlsBase := run(t, "host-redirect", []string{"probe-pair", "probe-regex"}, pair, http.StatusMovedPermanently)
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

	// A static site's pair: the HTTP hop is the stored copy, MISS then HIT,
	// and the hop on to the canonical host reads BYPASS, both varying by
	// encoding.
	t.Run("a static site's pair", func(t *testing.T) {
		static := map[string]any{"probe-pair": hostRedirectsSpec(map[string]string{source: canonical}, true), "probe-regex": pair["probe-regex"]}
		base, tlsBase := run(t, "host-redirect-static", []string{"probe-pair", "probe-regex"}, static, http.StatusMovedPermanently)
		for i, tc := range []struct {
			url, location, status string
		}{
			{tlsBase + "/stored", "https://" + canonical + "/stored", "BYPASS"},
			{tlsBase + "/stored", "https://" + canonical + "/stored", "BYPASS"},
			{base + "/stored", "https://" + source + "/stored", "MISS"},
			{base + "/stored", "https://" + source + "/stored", "HIT"},
		} {
			resp, _ := send(t, http.MethodGet, tc.url, source)
			h := resp.Header
			if resp.StatusCode != 301 || h.Get("Location") != tc.location || h.Get("Cf-Cache-Status") != tc.status || h.Get("Vary") != "accept-encoding" || h.Get("Rndr-Id") != "" {
				t.Errorf("#%d %s: %d %v; want 301 to %q reading %s, varying by encoding, with no rndr-id", i, tc.url, resp.StatusCode, h, tc.location, tc.status)
			}
		}
	})

	// An edge pod not yet on redirectHosts reads the plugin's spec as
	// httpsRedirectSpec: HTTP still goes to HTTPS on its own host, and HTTPS
	// reaches the RedirectRegex, never the app.
	t.Run("an older plugin", func(t *testing.T) {
		older := map[string]any{"probe-pair": httpsRedirectSpec, "probe-regex": pair["probe-regex"]}
		base, tlsBase := run(t, "host-redirect-older", []string{"probe-pair", "probe-regex"}, older, http.StatusMovedPermanently)
		if resp, _ := send(t, http.MethodGet, base+"/x?q=1", source); resp.StatusCode != 301 || resp.Header.Get("Location") != "https://"+source+"/x?q=1" {
			t.Errorf("http GET: %d Location %q; want 301 to https on the same host", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp, body := send(t, http.MethodGet, tlsBase+"/x?q=1", source); resp.StatusCode != 301 || resp.Header.Get("Location") != "https://"+canonical+"/x?q=1" {
			t.Errorf("https GET: %d Location %q body %q; want the RedirectRegex's 301 to the canonical host", resp.StatusCode, resp.Header.Get("Location"), body)
		}
	})

	t.Run("an inbound IP rule refuses first", func(t *testing.T) {
		refused := map[string]any{"probe-deny": cidrMiddlewareSpec([]string{"192.0.2.0/24"})}
		maps.Copy(refused, pair)
		base, tlsBase := run(t, "host-redirect-deny", []string{"probe-deny", "probe-pair", "probe-regex"}, refused, http.StatusForbidden)
		for _, url := range []string{base + "/x?q=1", tlsBase + "/x?q=1"} {
			if resp, _ := send(t, http.MethodGet, url, source); resp.StatusCode != http.StatusForbidden || resp.Header.Get("Location") != "" {
				t.Errorf("%s: %d Location %q; want 403 before any redirect", url, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
	})
}
