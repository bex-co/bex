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
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// edgeTraefikImage is the Traefik the deployed chart runs: the `image` pin in
// deploy/gitops/base/values/traefik.values.yaml (w8/m145), bex's own build
// since w8-routine/m993.
const edgeTraefikImage = "ghcr.io/bex-co/bex-operator:v3.7.17@sha256:4a454dce80a94e9229651fd9b35e934f7b0db98cdc83326878af3405c4998e93"

// edgeTraefikRunImage is the image the actual-proxy gates run:
// edgeTraefikImage, or BEX_TRAEFIK_IMAGE, as scripts/test_edge_websocket.py
// reads it, to run them on a build before it is pinned.
func edgeTraefikRunImage() string {
	return cmp.Or(os.Getenv("BEX_TRAEFIK_IMAGE"), edgeTraefikImage)
}

// TestEdgeCompressionOnTheDeployedTraefik is w8/m83's actual-proxy gate: the
// operator's own middleware chain, loaded into the deployed Traefik release,
// gzips eligible responses that decode byte for byte, leaves partial, encoded,
// excluded and refused responses as the origin wrote them, and does not
// buffer a stream. The ETag of a web service's route is
// TestETagOnTheDeployedTraefik's, and this chain, with no Rndr-Id, keeps the
// origin's. The status rows pin the
// statuses Render's edge, Cloudflare, gzips at, 200, 403 and 404 and no
// other (w8-routine/529), which bex.17 fails. The no-transform rows pin an
// answer Cloudflare does not gzip and Render's proxy still encodes for a
// client that takes Brotli and for a Range (w8-routine/555), which bex.43
// fails. The type rows pin the types each server of Render's edge encodes
// (w8-routine/568), which bex.52 fails. Opt-in: needs Docker.
func TestEdgeCompressionOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the chain on the deployed Traefik release")
	}
	text := bytes.Repeat([]byte("bex compression probe line\n"), 12000)
	authored := gzipBytes(t, text)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		switch req.URL.Path {
		case "/text":
			h.Set("Content-Type", "text/plain; charset=utf-8")
		case "/etag":
			h.Set("Content-Type", "text/plain")
			h.Set("ETag", `"v1"`)
		case "/no-transform":
			h.Set("Content-Type", "text/plain")
			h.Set("Cache-Control", "no-cache, no-transform")
			h.Set("ETag", `"v1"`)
		case "/authored":
			h.Set("Content-Type", "text/plain")
			h.Set("Content-Encoding", "gzip")
			_, _ = rw.Write(authored)
			return
		case "/small":
			h.Set("Content-Type", "application/json")
			if mediaType := req.URL.Query().Get("type"); mediaType != "" {
				h.Set("Content-Type", mediaType)
			}
			n, _ := strconv.Atoi(req.URL.Query().Get("n"))
			_, _ = rw.Write(edgeSmallBody(n))
			return
		case "/typed":
			h.Set("Content-Type", req.URL.Query().Get("type"))
		case "/stream", "/short-stream":
			h.Set("Content-Type", cmp.Or(req.URL.Query().Get("type"), "application/json"))
			// /short-stream's 31-byte events are each under the 48-byte floor.
			pad := map[string]int{"/stream": 2048, "/short-stream": 10}[req.URL.Path]
			for i := range 3 {
				_, _ = fmt.Fprintf(rw, "{\"event\":%d,\"pad\":%q}\n", i, strings.Repeat("x", pad))
				rw.(http.Flusher).Flush()
				time.Sleep(time.Second)
			}
			return
		case "/events":
			h.Set("Content-Type", "text/event-stream")
		case "/png":
			h.Set("Content-Type", "image/png")
		case "/range":
			h.Set("Content-Type", "text/plain")
			http.ServeContent(rw, req, "probe.txt", time.Time{}, bytes.NewReader(text))
			return
		case "/status":
			h.Set("Content-Type", "text/html; charset=utf-8")
			code, _ := strconv.Atoi(req.URL.Query().Get("code"))
			rw.WriteHeader(code)
		}
		_, _ = rw.Write(text)
	})
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := map[string]any{}
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	base, _ := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "edge-compress", chain: names, middlewares: middlewares, readyPath: "/text",
	})

	for _, tc := range []struct {
		name, path, acceptEncoding, rangeHeader string
		wantStatus                              int
		wantEncoding, wantETag                  string
		want                                    []byte
	}{
		{name: "gzip decodes exactly", path: "/text", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "a Brotli offer still gets gzip", path: "/text", acceptEncoding: "br, gzip", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "Brotli only is identity", path: "/text", acceptEncoding: "br", wantStatus: 200, want: text},
		{name: "a browser offer gets gzip", path: "/text", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "zstd only is identity", path: "/text", acceptEncoding: "zstd", wantStatus: 200, want: text},
		{name: "no offer is identity", path: "/text", wantStatus: 200, want: text},
		{name: "any coding names none", path: "/text", acceptEncoding: "*", wantStatus: 200, want: text},
		{name: "refused coding is identity", path: "/text", acceptEncoding: "gzip;q=0, br;q=0", wantStatus: 200, want: text},
		{name: "strong ETag kept off a web service's route", path: "/etag", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", wantETag: `"v1"`, want: text},
		{name: "no-transform untouched", path: "/no-transform", acceptEncoding: "gzip", wantStatus: 200, wantETag: `"v1"`, want: text},
		{name: "no-transform to a browser offer is gzip, for Render's proxy's Brotli", path: "/no-transform", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 200, wantEncoding: "gzip", wantETag: `"v1"`, want: text},
		{name: "no-transform to a Range the app ignores is gzip, as Render's proxy's", path: "/no-transform", acceptEncoding: "gzip", rangeHeader: "bytes=0-9", wantStatus: 200, wantEncoding: "gzip", wantETag: `"v1"`, want: text},
		{name: "authored encoding passes through", path: "/authored", acceptEncoding: "gzip, br", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "event stream untouched", path: "/events", acceptEncoding: "gzip, br", wantStatus: 200, want: text},
		{name: "image untouched", path: "/png", acceptEncoding: "gzip, br", wantStatus: 200, want: text},
		{name: "small range untouched", path: "/range", acceptEncoding: "gzip, br", rangeHeader: "bytes=0-99", wantStatus: 206, want: text[:100]},
		{name: "large range untouched", path: "/range", acceptEncoding: "gzip, br, zstd", rangeHeader: "bytes=100-200099", wantStatus: 206, want: text[100:200100]},
		{name: "a JSON stream decodes exactly", path: "/stream", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip"},
		// w8/403: Render's edge gzips small API answers; the floor is 48 bytes.
		{name: "a 48-byte body is gzip", path: "/small?n=48", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", want: edgeSmallBody(48)},
		{name: "a 47-byte body is identity", path: "/small?n=47", acceptEncoding: "gzip", wantStatus: 200, want: edgeSmallBody(47)},
		// w8-routine/568: Cloudflare, which gzips from 50 bytes, encodes a
		// type Render's proxy leaves alone, and decodes one only the proxy
		// encodes for a client that takes gzip and no Brotli.
		{name: "a font is gzip", path: "/typed?type=font/ttf", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "a font to a browser offer is gzip", path: "/typed?type=font/ttf", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "JSON:API is gzip", path: "/typed?type=application/vnd.api%2Bjson", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "a 50-byte font is gzip", path: "/small?n=50&type=font/ttf", acceptEncoding: "gzip", wantStatus: 200, wantEncoding: "gzip", want: edgeSmallBody(50)},
		{name: "a 49-byte font is identity", path: "/small?n=49&type=font/ttf", acceptEncoding: "gzip", wantStatus: 200, want: edgeSmallBody(49)},
		{name: "CSV is identity", path: "/typed?type=text/csv", acceptEncoding: "gzip", wantStatus: 200, want: text},
		{name: "CSV to a browser offer is gzip, for Render's proxy's Brotli", path: "/typed?type=text/csv", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "CSV to a Range the app ignores is gzip, as Render's proxy's", path: "/typed?type=text/csv", acceptEncoding: "gzip", rangeHeader: "bytes=0-9", wantStatus: 200, wantEncoding: "gzip", want: text},
		{name: "a type in another case is identity", path: "/typed?type=application/x-mpegURL", acceptEncoding: "gzip", wantStatus: 200, want: text},
		// w8-routine/571: neither server encodes these three.
		{name: "a problem document is identity", path: "/typed?type=application/problem%2Bjson", acceptEncoding: "gzip", wantStatus: 200, want: text},
		{name: "a GraphQL response is identity", path: "/typed?type=application/graphql-response%2Bjson", acceptEncoding: "gzip", wantStatus: 200, want: text},
		{name: "NDJSON to a browser offer is identity", path: "/typed?type=application/x-ndjson", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 200, want: text},
		// w8-routine/529: Render's edge gzips a 200, a 403 and a 404 alone, and
		// passes a redirect's or an error page's body on as the app wrote it.
		{name: "a 403 is gzip", path: "/status?code=403", acceptEncoding: "gzip", wantStatus: 403, wantEncoding: "gzip", want: text},
		{name: "a 404 is gzip", path: "/status?code=404", acceptEncoding: "gzip", wantStatus: 404, wantEncoding: "gzip", want: text},
		{name: "a 201 is identity", path: "/status?code=201", acceptEncoding: "gzip", wantStatus: 201, want: text},
		{name: "a 302 is identity", path: "/status?code=302", acceptEncoding: "gzip", wantStatus: 302, want: text},
		{name: "a 401 is identity", path: "/status?code=401", acceptEncoding: "gzip", wantStatus: 401, want: text},
		{name: "a 405 is identity", path: "/status?code=405", acceptEncoding: "gzip", wantStatus: 405, want: text},
		{name: "a 406 is identity", path: "/status?code=406", acceptEncoding: "gzip", wantStatus: 406, want: text},
		{name: "a 410 is identity", path: "/status?code=410", acceptEncoding: "gzip", wantStatus: 410, want: text},
		{name: "a 418 is identity", path: "/status?code=418", acceptEncoding: "gzip", wantStatus: 418, want: text},
		{name: "a 500 is identity", path: "/status?code=500", acceptEncoding: "gzip", wantStatus: 500, want: text},
		{name: "a 503 to a browser offer is identity", path: "/status?code=503", acceptEncoding: "gzip, deflate, br, zstd", wantStatus: 503, want: text},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, base+tc.path, nil)
			req.Header.Set("Accept-Encoding", tc.acceptEncoding)
			if tc.acceptEncoding == "" {
				req.Header.Del("Accept-Encoding")
			}
			if tc.rangeHeader != "" {
				req.Header.Set("Range", tc.rangeHeader)
			}
			resp, err := (&http.Transport{DisableCompression: true}).RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != tc.wantStatus || resp.Header.Get("Content-Encoding") != tc.wantEncoding || resp.Header.Get("ETag") != tc.wantETag {
				t.Fatalf("got %d encoding %q etag %q, want %d %q %q", resp.StatusCode, resp.Header.Get("Content-Encoding"), resp.Header.Get("ETag"),
					tc.wantStatus, tc.wantEncoding, tc.wantETag)
			}
			if tc.wantEncoding != "" && tc.want != nil && len(body) >= len(text)/10 {
				t.Errorf("encoded body is %d bytes for a %d-byte response", len(body), len(text))
			}
			if tc.wantEncoding == "gzip" {
				body = gunzipBytes(t, body)
			}
			if tc.want != nil && !bytes.Equal(body, tc.want) {
				t.Errorf("decoded body differs from what the origin wrote (%d vs %d bytes)", len(body), len(tc.want))
			}
		})
	}

	assertEdgeStreamUnbuffered(t, base, "/stream", "gzip")
	assertEdgeStreamUnbuffered(t, base, "/short-stream", "gzip")
	assertEdgeStreamUnbuffered(t, base, "/short-stream?type=application/x-ndjson", "")
}

// assertEdgeStreamUnbuffered checks that a client that takes gzip reads the
// stream at path in wantEncoding, gzip or none, and its first event while the
// origin is still sleeping before the second.
func assertEdgeStreamUnbuffered(t *testing.T, base, path, wantEncoding string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, base+path, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	start := time.Now()
	resp, err := (&http.Transport{DisableCompression: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got := resp.Header.Get("Content-Encoding"); got != wantEncoding {
		t.Fatalf("%s encoding = %q, want %q", path, got, wantEncoding)
	}
	events := io.Reader(resp.Body)
	if wantEncoding == "gzip" {
		if events, err = gzip.NewReader(resp.Body); err != nil {
			t.Fatal(err)
		}
	}
	first, err := bufio.NewReader(events).ReadString('\n')
	if err != nil || !strings.HasPrefix(first, `{"event":0`) {
		t.Fatalf("%s first event = %q, %v", path, first, err)
	}
	if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
		t.Fatalf("%s first event arrived after %s: the stream was buffered", path, elapsed)
	}
}

// edgeSmallBody is an n-byte JSON string, a small API answer.
func edgeSmallBody(n int) []byte {
	return []byte(`"` + strings.Repeat("x", max(n-2, 0)) + `"`)
}

func gzipBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	_, _ = w.Write(b)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func gunzipBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// startEdgeOrigin serves handler on every interface, so a Traefik container
// reaches it through host.docker.internal, and returns its port.
func startEdgeOrigin(t *testing.T, handler http.Handler) int {
	t.Helper()
	origin := httptest.NewUnstartedServer(handler)
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	origin.Listener = listener
	origin.Start()
	t.Cleanup(origin.Close)
	return listener.Addr().(*net.TCPAddr).Port
}

// edgeTraefikConfig is one actual-proxy gate's Traefik: the router's
// middleware chain, their definitions, and any extra docker or Traefik
// arguments (a local plugin's mount and flags). readyPath answers
// readyStatus, 200 when unset, once the router serves. tls adds a websecure
// entrypoint whose TLS router carries the same chain, as Traefik's TLS
// sibling of each Ingress rule does. other is the chain of the TLS router of
// a second service, other.onbex.co, when a gate needs one. routers are the
// gate's own, in place of these, and certs the names of each certificate Traefik
// holds, the first its default.
type edgeTraefikConfig struct {
	label                   string
	chain, other            []string
	middlewares             map[string]any
	dockerArgs, traefikArgs []string
	readyPath               string
	readyStatus             int
	tls                     bool
	routers                 map[string]any
	certs                   [][]string
}

// runWebServiceEdge runs Traefik, its container named by label, with the
// entrypoints and a web service's chain as in production in front of origin,
// and returns its plain-HTTP and HTTPS base URLs once port 80 redirects
// readyPath.
func runWebServiceEdge(t *testing.T, label, readyPath string, origin http.Handler) (base, tlsBase string) {
	t.Helper()
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true, false)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	return runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: label, chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: readyPath, readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
}

// runEdgeTraefik runs the deployed Traefik release in Docker, routing every
// path through cfg's chain to the origin port, and returns its plain-HTTP
// base URL, and with cfg.tls its HTTPS one, once cfg.readyPath is routed.
func runEdgeTraefik(t *testing.T, originPort int, cfg edgeTraefikConfig) (base, tlsBase string) {
	t.Helper()
	router := func(entryPoint, rule string, chain []string) map[string]any {
		return map[string]any{"rule": rule, "service": "origin", "middlewares": chain, "entryPoints": []string{entryPoint}}
	}
	routers := map[string]any{"web": router("web", "PathPrefix(`/`)", cfg.chain)}
	if cfg.tls {
		routers["websecure"] = router("websecure", "PathPrefix(`/`)", cfg.chain)
		if cfg.other != nil {
			routers["other"] = router("websecure", "Host(`other.onbex.co`)", cfg.other)
		}
		for _, name := range []string{"websecure", "other"} {
			if secure, ok := routers[name].(map[string]any); ok {
				secure["tls"] = map[string]any{}
			}
		}
	}
	if cfg.routers != nil {
		routers = cfg.routers
	}
	routing := map[string]any{
		"routers": routers,
		"services": map[string]any{"origin": map[string]any{"loadBalancer": map[string]any{"servers": []any{
			map[string]any{"url": fmt.Sprintf("http://host.docker.internal:%d", originPort)}}}}},
	}
	if len(cfg.middlewares) > 0 {
		routing["middlewares"] = cfg.middlewares
	}
	dir := t.TempDir()
	dynamic, _ := json.Marshal(map[string]any{"http": routing, "tls": edgeCertificates(t, dir, cfg.certs)})
	if err := os.WriteFile(filepath.Join(dir, "dynamic.yml"), dynamic, 0o644); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("bex-%s-it-%d", cfg.label, os.Getpid())
	// Docker picks each host port as it binds it: a port picked here first
	// could be taken by a test beside this one before the bind.
	args := make([]string, 0, 16+len(cfg.dockerArgs)+len(cfg.traefikArgs))
	args = append(args, "run", "-d", "--rm", "--name", name, "--add-host", "host.docker.internal:host-gateway",
		"-p", "127.0.0.1::8000", "-v", dir+":/dynamic:ro")
	traefikArgs := []string{"--entrypoints.web.address=:8000"}
	if cfg.tls {
		args = append(args, "-p", "127.0.0.1::8443")
		traefikArgs = append(traefikArgs, "--entrypoints.websecure.address=:8443")
	}
	args = append(args, cfg.dockerArgs...)
	args = append(args, edgeTraefikRunImage(), "--providers.file.filename=/dynamic/dynamic.yml",
		// The configuration never changes, so no inotify watch, which a host
		// out of inotify instances cannot give.
		"--providers.file.watch=false")
	args = append(args, traefikArgs...)
	args = append(args, cfg.traefikArgs...)
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	base = "http://" + publishedAddr(t, name, "8000")
	if cfg.tls {
		tlsBase = "https://" + publishedAddr(t, name, "8443")
	}
	waitForRoute(t, name, base+cfg.readyPath, cmp.Or(cfg.readyStatus, http.StatusOK))
	return base, tlsBase
}

// publishedAddr is the host address Docker bound for the container's port.
func publishedAddr(t *testing.T, container, port string) string {
	t.Helper()
	out, err := exec.Command("docker", "port", container, port+"/tcp").Output()
	if err != nil {
		t.Fatalf("docker port %s %s: %v", container, port, err)
	}
	return strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

// waitForRoute waits until Traefik serves the router, which answers url for
// probe.onbex.co with status, failing with its log. It names a host because
// the edge answers an address no router takes yet with a 403 of its own, which
// a test of a route that refuses would take for its route's; a name gets 409.
func waitForRoute(t *testing.T, container, url string, status int) {
	t.Helper()
	// The answer itself, not where a redirect leads.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	deadline := time.Now().Add(60 * time.Second)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "probe.onbex.co"
	for time.Now().Before(deadline) {
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == status {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	logs, _ := exec.Command("docker", "logs", container).CombinedOutput()
	t.Fatalf("Traefik never routed %s:\n%s", url, logs)
}
