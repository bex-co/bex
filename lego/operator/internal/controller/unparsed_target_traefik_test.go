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
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"slices"
	"sync/atomic"
	"testing"
)

// TestUnparsedTargetsOnTheDeployedTraefik is w8-routine/m993's actual-proxy
// gate. On bex's Traefik build (deploy/traefik), with the entrypoints
// configured as in production, a request target Go cannot parse gets the
// answer Render's hosts give it over HTTP/1.1, HTTP/2 and plain HTTP:
// Cloudflare's 400 page for a bad escape and for "*", and for an escape the
// target's end cuts short the 520 an HTTPS request gets and the plain-text 400
// a plain-HTTP one gets. None reaches the app, through the tenant entrypoints
// or through one without the sanitizer, and the connection's next HTTP/2
// stream is served. A cut-short escape gets Cloudflare's other refusals
// first, in the order Render's hosts answer them (w8-routine/501). The
// official traefik:v3.7.17 image fails it: it resets the stream, answers
// Go's own 400 and answers OPTIONS * with an empty 200. Opt-in: needs Docker.
func TestUnparsedTargetsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run request targets Go cannot parse on the deployed Traefik build")
	}
	var reached atomic.Int32
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		reached.Add(1)
		rw.Header().Set("X-Probe-Uri", req.RequestURI)
	})
	port := startEdgeOrigin(t, origin)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, port, edgeTraefikConfig{
		label: "unparsed-targets", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: traefikArgs,
	})
	// Entrypoints with no middleware at all, as Traefik's own and the
	// metrics entrypoint run, routing every path to the same app.
	bareBase, bareTLSBase := runEdgeTraefik(t, port, edgeTraefikConfig{
		label: "unparsed-bare", chain: []string{}, tls: true, readyPath: "/",
	})
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true, ForceAttemptHTTP2: true}

	// Cloudflare's answer when Render's proxy resets an HTTPS request it
	// cannot parse, and the proxy's own plain-text 400 Cloudflare passes on
	// over plain HTTP, with no length (w8-routine/584).
	originError := edgeOriginErrorCase
	originBadRequest := edgeRefusalCase{code: http.StatusBadRequest, body: "400 Bad Request", want: map[string]string{
		"Content-Type": "text/plain; charset=utf-8", "Cf-Ray": "ray", "Cf-Cache-Status": "DYNAMIC",
	}}
	front := edgeRefusalCase{code: http.StatusBadRequest, body: badRequestPage, want: cloudflareFront}
	// Cloudflare's refusals that come ahead of a cut-short escape's answer.
	notAllowed := edgeRefusalCase{code: http.StatusMethodNotAllowed, body: notAllowedPage, want: cloudflareFront}
	purge := edgeRefusalCase{code: http.StatusBadRequest, body: badRequestPage, want: map[string]string{
		"Content-Type": "text/html; charset=UTF-8", "Content-Length": "155", "Cf-Ray": "ray",
		"Cache-Control": edgeNoStore, "X-Frame-Options": "SAMEORIGIN",
	}}
	loop := edgeRefusalCase{code: http.StatusForbidden, body: "error code: 1000\n", want: map[string]string{
		"Content-Type": "text/plain; charset=UTF-8", "Content-Length": "17", "Cf-Ray": "ray",
		"Cache-Control": edgeNoStore, "X-Frame-Options": "SAMEORIGIN",
	}}
	tooMany := edgeRefusalCase{code: http.StatusBadRequest, want: map[string]string{
		"Content-Length": "0", "Cache-Control": "private, no-store", "Cf-Ray": "ray",
	}}
	looped := http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}
	for _, ep := range []struct{ name, base, tlsBase string }{
		{"the tenant entrypoints", base, tlsBase},
		{"entrypoints without the sanitizer", bareBase, bareTLSBase},
	} {
		for _, row := range []struct {
			method, target string
			cut            bool
			header         http.Header
			first          *edgeRefusalCase // the refusal that comes ahead of the target's own answer
		}{
			{http.MethodGet, "/%zz", false, nil, nil},
			{http.MethodGet, "/a%G1b", false, nil, nil},
			{http.MethodGet, "/50%off", false, nil, nil},
			{http.MethodGet, "/sale-20%-off.html", false, nil, nil},
			{http.MethodPost, "/%e?x=1", false, nil, nil},
			{http.MethodGet, "/%4#a", false, nil, nil},
			{http.MethodGet, "/a é/../%2e./", false, nil, nil},
			{http.MethodOptions, "*", false, nil, nil},
			{http.MethodGet, "*", false, nil, nil},
			{"PURGE", "/%zz", false, looped, nil},
			{http.MethodGet, "/%e", true, nil, nil},
			{http.MethodGet, "/a%2", true, nil, nil},
			{http.MethodGet, "/100%", true, nil, nil},
			{http.MethodPost, "/%", true, nil, nil},
			{"FOO", "/%e", true, nil, nil},
			{"get", "/%e", true, nil, &front},
			{http.MethodGet, "/%00%e", true, nil, &front},
			{http.MethodGet, "/../%e", true, nil, &front},
			{http.MethodTrace, "/%e", true, looped, &notAllowed},
			{"PURGE", "/%e", true, looped, &purge},
			{http.MethodGet, "/100%", true, looped, &loop},
			{http.MethodGet, "/%e", true, headerFields(257, "identity"), &tooMany},
		} {
			for _, proto := range []struct {
				name string
				rt   http.RoundTripper
				base string
			}{{"HTTP/1.1", h1, ep.tlsBase}, {"HTTP/2", h2, ep.tlsBase}, {"plain HTTP", h1, ep.base}} {
				t.Run(row.method+" "+row.target+" over "+proto.name+" on "+ep.name, func(t *testing.T) {
					before := reached.Load()
					resp, body := edgeTargetRoundTrip(t, proto.rt, row.method, proto.base, row.target, row.header, nil)
					if reached.Load() != before {
						t.Error("the request reached the app")
					}
					tc := front
					switch {
					case row.first != nil:
						tc = *row.first
					case row.cut && proto.base == ep.tlsBase:
						tc = originError
					case row.cut:
						tc = originBadRequest
					}
					wantEdgeRefusal(t, resp, body, tc)
				})
			}
		}
	}

	// A bad escape in the query, and an escaped "%", reach the app, a target
	// with a fragment does without it (w8-routine/587), and one with a space in it
	// has its path written again (w8-routine/594).
	for target, seen := range map[string]string{
		"/?q=%zz": "/?q=%zz", "/?q=50%": "/?q=50%", "/%25zz": "/%25zz", "/a#b": "/a", "/#%zz": "/", "/a?q=1#b?c": "/a?q=1",
		"/é%2F../a é%e": "/a%20%C3%A9",
	} {
		for _, rt := range []http.RoundTripper{h1, h2} {
			resp, _ := edgeTargetRoundTrip(t, rt, http.MethodGet, tlsBase, target, nil, nil)
			if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Probe-Uri") != seen || resp.Header.Get("Rndr-Id") == "" {
				t.Errorf("GET %s over %s: %d at %q, rndr-id %q; want the app's 200 with a Rndr-Id",
					target, resp.Proto, resp.StatusCode, resp.Header.Get("X-Probe-Uri"), resp.Header.Get("Rndr-Id"))
			}
		}
	}

	// An HTTP/2 connection serves its next stream after each refused one.
	keep := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true}
	t.Cleanup(keep.CloseIdleConnections)
	var reused []bool
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused = append(reused, info.Reused) }}
	for _, target := range []string{"/", "/%zz", "/", "/100%", "/"} {
		if resp, _ := edgeTargetRoundTrip(t, keep, http.MethodGet, tlsBase, target, nil, trace); target == "/" && resp.StatusCode != http.StatusOK {
			t.Errorf("GET / after a refused stream answered %d, want the app's 200", resp.StatusCode)
		}
	}
	if want := []bool{false, true, true, true, true}; !slices.Equal(reused, want) {
		t.Errorf("connections reused %v, want %v: a refused stream must leave the connection open", reused, want)
	}
}

// edgeNoStore is the Cache-Control of Cloudflare's coded refusals.
const edgeNoStore = "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0"

// edgeOriginErrorCase is Cloudflare's 520, its answer when it cannot read
// what Render's proxy sent.
var edgeOriginErrorCase = edgeRefusalCase{code: 520, body: "error code: 520\n", want: map[string]string{
	"Content-Type": "text/plain; charset=UTF-8", "Content-Length": "16", "Cf-Ray": "ray",
	"Cache-Control":   edgeNoStore,
	"Expires":         "Thu, 01 Jan 1970 00:00:01 GMT",
	"Referrer-Policy": "same-origin", "X-Frame-Options": "SAMEORIGIN",
}}

// edgeTargetRoundTrip sends method with the raw request target target and
// header to base through rt, as sendToEdge does. trace, when set, follows
// the connection.
func edgeTargetRoundTrip(t *testing.T, rt http.RoundTripper, method, base, target string, header http.Header, trace *httptrace.ClientTrace) (*http.Response, []byte) {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Opaque = target
	req := &http.Request{Method: method, URL: u, Header: http.Header{}}
	if header != nil {
		req.Header = header.Clone()
	}
	if trace != nil {
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	}
	return sendToEdge(t, rt, req)
}
