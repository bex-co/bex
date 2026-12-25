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
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
)

// edgeRefusalCase is one request the edge answers as Cloudflare does, and
// that answer: want's headers each exactly once, a value of "ray" meaning
// the request's own.
type edgeRefusalCase struct {
	name, method, path string
	header             http.Header
	code               int
	body               string
	want               map[string]string
}

// badRequestPage is Cloudflare's own 400 page, as Render's hosts send it
// (docs/render-artifacts/edge-headers.md), and cloudflareFront the headers
// its front answers with: no ray minted.
const badRequestPage = "<html>\r\n<head><title>400 Bad Request</title></head>\r\n<body>\r\n" +
	"<center><h1>400 Bad Request</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"

// notAllowedPage is Cloudflare's own 405 page, its answer to TRACE.
const notAllowedPage = "<html>\r\n<head><title>405 Not Allowed</title></head>\r\n<body>\r\n" +
	"<center><h1>405 Not Allowed</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"

var cloudflareFront = map[string]string{"Content-Type": "text/html", "Content-Length": "155", "Cf-Ray": "-"}

// TestCloudflareRefusalsOnTheDeployedTraefik is w8-routine/498's actual-proxy
// gate. On the deployed Traefik release, with the entrypoints configured as in
// production, TRACE gets Cloudflare's 405 page and a method it cannot read, or
// a climb above the root behind an escaped slash, its 400 page, all from its
// front; PURGE its 400 page with its refusals' cache headers, a method outside
// the IANA registry an empty 405, and a 257th header field an empty 400, each
// with the request's ray, over HTTP/1.1, HTTP/2 and plain HTTP, and none
// reaches the app. It also pins what Traefik answers before the plugin can.
// Opt-in: needs Docker.
func TestCloudflareRefusalsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run Cloudflare's refusals on the deployed Traefik release")
	}
	var reached atomic.Int32
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		reached.Add(1)
		rw.Header().Set("X-Probe-Uri", req.RequestURI)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "cloudflare-refusals", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: traefikArgs,
	})
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true, ForceAttemptHTTP2: true}

	for _, tc := range []edgeRefusalCase{
		{"TRACE", "TRACE", "/", http.Header{}, http.StatusMethodNotAllowed, notAllowedPage, cloudflareFront},
		{"a lowercase method", "get", "/", http.Header{}, http.StatusBadRequest, badRequestPage, cloudflareFront},
		{"a climb behind an escaped slash", http.MethodGet, "/a/..%2f..%2fb", http.Header{}, http.StatusBadRequest, badRequestPage, cloudflareFront},
		{"PURGE", "PURGE", "/", http.Header{}, http.StatusBadRequest, badRequestPage, map[string]string{
			"Content-Type": "text/html; charset=UTF-8", "Content-Length": "155", "Cf-Ray": "ray", "X-Frame-Options": "SAMEORIGIN",
			"Cache-Control": "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0",
		}},
		{"an unregistered method", "FOO", "/", http.Header{}, http.StatusMethodNotAllowed, "",
			map[string]string{"Content-Length": "0", "Cf-Cache-Status": "DYNAMIC", "Cf-Ray": "ray"}},
		{"257 header fields", http.MethodGet, "/", headerFields(257, "identity"), http.StatusBadRequest, "",
			map[string]string{"Content-Length": "0", "Cache-Control": "private, no-store", "Cf-Ray": "ray"}},
	} {
		for _, proto := range []struct {
			name string
			rt   http.RoundTripper
			base string
		}{{"HTTP/1.1", h1, tlsBase}, {"HTTP/2", h2, tlsBase}, {"plain HTTP", h1, base}} {
			t.Run(tc.name+" over "+proto.name, func(t *testing.T) {
				before := reached.Load()
				resp, body := edgeRoundTrip(t, proto.rt, tc.method, proto.base+tc.path, tc.header.Clone())
				if reached.Load() != before {
					t.Error("the request reached the app")
				}
				wantEdgeRefusal(t, resp, body, tc)
			})
		}
	}

	// 256 header fields and the registered methods reach the app.
	if resp, _ := edgeRoundTrip(t, h2, http.MethodGet, tlsBase+"/", headerFields(256, "identity")); resp.StatusCode != http.StatusOK || resp.Header.Get("Rndr-Id") == "" {
		t.Errorf("256 header fields answered %d, want the app's 200 with a Rndr-Id", resp.StatusCode)
	}
	for _, method := range []string{"PROPFIND", "MKCALENDAR", "VERSION-CONTROL", "QUERY"} {
		if resp, _ := edgeRoundTrip(t, h2, method, tlsBase+"/", http.Header{}); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want the app's 200", method, resp.StatusCode)
		}
	}

	// What w8-routine/498 leaves for the user: Traefik's entrypoint cleans a
	// plain or %2e climb out of the path before any middleware, so the app
	// sees the cleaned path, and answers CONNECT with an empty 501 itself,
	// without the edge's Server.
	for path, cleaned := range map[string]string{"/../": "/", "/%2e%2e/": "/", "/a/../../b": "/b"} {
		if resp, _ := edgeRoundTrip(t, h1, http.MethodGet, tlsBase+path, http.Header{}); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Probe-Uri") != cleaned {
			t.Errorf("%s answered %d at %q, want the app's 200 at %s", path, resp.StatusCode, resp.Header.Get("X-Probe-Uri"), cleaned)
		}
	}
	if resp, body := edgeRoundTrip(t, h1, http.MethodConnect, tlsBase+"/", http.Header{}); resp.StatusCode != http.StatusNotImplemented ||
		len(body) != 0 || resp.Header.Get("Server") != "" {
		t.Errorf("CONNECT answered %d %q with Server %q, want Traefik's own empty 501", resp.StatusCode, body, resp.Header.Get("Server"))
	}
}

// wantEdgeRefusal fails t unless resp and body are tc's answer, with the
// edge's Server and no Rndr-Id, and a front refusal (cf-ray "-") closes an
// HTTP/1 connection only.
func wantEdgeRefusal(t *testing.T, resp *http.Response, body []byte, tc edgeRefusalCase) {
	t.Helper()
	if resp.StatusCode != tc.code || string(body) != tc.body {
		t.Fatalf("answer %d %q, want %d %q", resp.StatusCode, body, tc.code, tc.body)
	}
	want := map[string]string{"Server": "cloudflare"}
	for name, value := range tc.want {
		if value != "ray" {
			want[name] = value
		} else if !cfRayShape.MatchString(resp.Header.Get(name)) {
			t.Errorf("%s = %q, want the request's ray", name, resp.Header.Get(name))
		}
	}
	wantHeaders(t, resp.Header, want)
	if resp.Header.Get("Rndr-Id") != "" {
		t.Errorf("the answer carries Rndr-Id %q", resp.Header.Get("Rndr-Id"))
	}
	if tc.want["Cf-Ray"] == "-" && resp.ProtoMajor == 1 != resp.Close {
		t.Errorf("%s answered with close %v, want the connection closed over HTTP/1 only", resp.Proto, resp.Close)
	}
}

// edgeRoundTrip sends one request for probe.onbex.co through rt and reads
// its answer.
func edgeRoundTrip(t *testing.T, rt http.RoundTripper, method, url string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	return sendToEdge(t, rt, req)
}

// sendToEdge sends req for probe.onbex.co through rt and reads its answer.
func sendToEdge(t *testing.T, rt http.RoundTripper, req *http.Request) (*http.Response, []byte) {
	t.Helper()
	req.Host = "probe.onbex.co"
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL.RequestURI(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

// headerFields is a request header that, with Host, makes n header fields,
// and sets the User-Agent and Accept-Encoding a Go client would add.
func headerFields(n int, encoding string) http.Header {
	h := http.Header{"User-Agent": {"probe"}, "Accept-Encoding": {encoding}}
	for i := len(h); i < n-1; i++ {
		h["X-H"+strconv.Itoa(i)] = []string{"v"}
	}
	return h
}
