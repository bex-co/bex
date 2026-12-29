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

package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
)

// oidcIssuerHost is the tests' issuer host (BEX_OIDC_ISSUER_URL's host in
// production, oidc.bex.co).
const oidcIssuerHost = "oidc.example"

func testOIDCIssuer(t *testing.T) *oidcissuer.Issuer {
	t.Helper()
	iss, err := oidcissuer.New("https://"+oidcIssuerHost, &oidcissuer.KeySet{})
	if err != nil {
		t.Fatal(err)
	}
	return iss
}

// TestOIDCIssuerOwnsItsHost drives the composed handler, every wrapper
// included: on the issuer host, however the request spells it, only the issuer
// answers (so /healthz is its empty 200, and no API route is reachable there),
// and the issuer's paths answer nothing on any other host.
func TestOIDCIssuerOwnsItsHost(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{OIDCIssuer: testOIDCIssuer(t)})
	srv.HydraAdminURL = fakeHydraURL(t)
	reg := prometheus.NewRegistry()
	srv.OriginMetrics = NewOriginMetrics(reg)
	composed, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	h := srv.OriginMetrics.Middleware(composed)
	const discovery = "/tea-c0000000000000000000/.well-known/openid-configuration"
	serve := func(host, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://test"+path, nil)
		req.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	// The port, the letter case and a trailing dot are not part of the name.
	upper := strings.ToUpper(oidcIssuerHost)
	spellings := []string{oidcIssuerHost, oidcIssuerHost + ":443", oidcIssuerHost + ":54020", upper, upper + ":443", oidcIssuerHost + ".", upper + ".:443"}
	for _, host := range spellings {
		w := serve(host, discovery)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), `{"issuer":"https://`+oidcIssuerHost+`/tea-c0000000000000000000",`) {
			t.Errorf("discovery on %s = %d %q", host, w.Code, w.Body.String())
		}
		// The last is a path Go's router would redirect to its cleaned form.
		for _, path := range []string{"/pricing", "/v1/services", "/graphql", "/agents.md", "/" + discovery} {
			if w := serve(host, path); w.Code != http.StatusNotFound || w.Body.String() != "404 page not found\n" {
				t.Errorf("%s on %s = %d %q, want the issuer's 404", path, host, w.Code, w.Body.String())
			}
		}
		// /healthz is the issuer's own empty 200, as on Render, not the API's "ok".
		if w := serve(host, "/healthz"); w.Code != http.StatusOK || w.Body.Len() != 0 {
			t.Errorf("/healthz on %s = %d %q, want the issuer's empty 200", host, w.Code, w.Body.String())
		}
	}
	// Every spelling is metered as the issuer's one route.
	routes := labelValues(gatherSamples(t, reg), "bex_api_http_request_duration_seconds", "route")
	if !slices.Equal(routes, []string{oidcIssuerHost + "/"}) {
		t.Errorf("route labels = %v, want the issuer's alone", routes)
	}

	// The match is exact: a name that only starts or ends like the issuer's is
	// not its host.
	for _, host := range []string{"api.example", "API.example.:443", "x" + oidcIssuerHost, "x." + oidcIssuerHost, oidcIssuerHost + ".test", oidcIssuerHost + "..", ""} {
		if w := serve(host, discovery); w.Code == http.StatusOK {
			t.Errorf("the issuer answered on %q: %d %q", host, w.Code, w.Body.String())
		}
		if w := serve(host, "/healthz"); w.Code != http.StatusOK || w.Body.String() != "ok" {
			t.Errorf("/healthz on %q = %d %q, want the API's", host, w.Code, w.Body.String())
		}
		if w := serve(host, "/v1/services"); w.Code != http.StatusUnauthorized {
			t.Errorf("/v1/services on %q = %d, want the API's 401", host, w.Code)
		}
	}
}

// TestOIDCIssuerHostAnswersBareAsRendersDoes is w8-routine/436: the issuer
// host is served past the API's CORS, security-header and RateLimit wrappers,
// so the composed handler gives Render's issuer's answers (probed 2026-12-10):
// OPTIONS is the issuer's own 405 or 404, and nothing carries CORS, CSP, HSTS,
// X-Frame-Options, Vary: Origin or a budget. The API host keeps every wrapper.
func TestOIDCIssuerHostAnswersBareAsRendersDoes(t *testing.T) {
	build := func(rl *RateLimiter) http.Handler {
		srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{OIDCIssuer: testOIDCIssuer(t)})
		srv.HydraAdminURL = fakeHydraURL(t)
		srv.CORSOrigin = corsTestOrigin
		srv.RateLimiter = rl
		h, err := srv.Handler()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := build(NewRateLimiter(6000, 1000))
	// A browser's preflight from the dashboard, through an edge that asks for
	// gzip, over TLS (so today's wrappers would add HSTS).
	serve := func(host, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://"+host+path, nil)
		req.Header.Set("Origin", corsTestOrigin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		req.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	headers := func(w *httptest.ResponseRecorder) string {
		var names []string
		for name, values := range w.Result().Header {
			names = append(names, name+": "+strings.Join(values, ", "))
		}
		slices.Sort(names)
		return strings.Join(names, "; ")
	}

	const jwks = "/tea-c0000000000000000000/.well-known/jwks.json"
	const discovery = "/tea-c0000000000000000000/.well-known/openid-configuration"
	for _, method := range []string{http.MethodOptions, http.MethodHead, http.MethodPost} {
		for _, path := range []string{jwks, discovery, "/tea-abc/.well-known/jwks.json", "/healthz"} {
			w := serve(oidcIssuerHost, method, path)
			if got := headers(w); w.Code != http.StatusMethodNotAllowed || w.Body.Len() != 0 || got != "Allow: GET" {
				t.Errorf("%s %s = %d %q [%s], want 405 with Allow: GET alone", method, path, w.Code, w.Body.String(), got)
			}
		}
	}
	for _, path := range []string{"/", "/v1/services"} {
		w := serve(oidcIssuerHost, http.MethodOptions, path)
		want := "Content-Encoding: gzip; Content-Type: text/plain; charset=utf-8; Vary: Accept-Encoding; X-Content-Type-Options: nosniff"
		if got := headers(w); w.Code != http.StatusNotFound || got != want {
			t.Errorf("OPTIONS %s = %d [%s], want the issuer's 404 [%s]", path, w.Code, got, want)
		}
	}
	if w := serve(oidcIssuerHost, http.MethodGet, "/healthz"); w.Code != http.StatusOK || w.Body.Len() != 0 || len(w.Result().Header) != 0 {
		t.Errorf("GET /healthz = %d %q [%s], want an empty 200 with no header", w.Code, w.Body.String(), headers(w))
	}
	// The test key set is never loaded, so only discovery answers 200; the
	// JWKS is written by the same code.
	w := serve(oidcIssuerHost, http.MethodGet, discovery)
	want := "Cache-Control: public, max-age=300; Content-Encoding: gzip; Content-Type: application/json; Vary: Accept-Encoding"
	if got := headers(w); w.Code != http.StatusOK || got != want {
		t.Errorf("GET discovery = %d [%s], want Render's headers [%s]", w.Code, got, want)
	}

	// The API host keeps its preflight, CORS grant and hardening headers.
	w = serve("api.example", http.MethodOptions, "/healthz")
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != corsTestOrigin {
		t.Errorf("API preflight = %d [%s], want 204 with the CORS grant", w.Code, headers(w))
	}
	w = serve("api.example", http.MethodGet, "/healthz")
	if w.Code != http.StatusOK || w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("API /healthz = %d [%s], want the security headers", w.Code, headers(w))
	}

	// The issuer still spends the shared limiter: a caller past its budget
	// gets the 429, which names the budget as any refusal does.
	h = build(NewRateLimiter(60, 1))
	if w := serve(oidcIssuerHost, http.MethodGet, discovery); w.Code != http.StatusOK || w.Header().Get("RateLimit-Limit") != "" {
		t.Errorf("first GET = %d [%s], want 200 with no RateLimit header", w.Code, headers(w))
	}
	if w := serve(oidcIssuerHost, http.MethodGet, discovery); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Errorf("second GET = %d [%s], want the limiter's 429", w.Code, headers(w))
	}
}
