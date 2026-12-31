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
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
)

// serveRewrites serves a site whose /api/* is rewritten to upstream.
func serveRewrites(t *testing.T, upstream *httptest.Server) (*Handler, string) {
	t.Helper()
	t.Cleanup(upstream.Close)
	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false }) // the test dials loopback
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return h, server.URL
}

func decodeAs(t *testing.T, coding string, body []byte) string {
	t.Helper()
	if coding != "" {
		body = decodeBody(t, coding, body)
	}
	return string(body)
}

// TestExternalRewriteEncodesAnUnencodedAnswer: an answer its destination sent
// unencoded, of a type Render's origin compresses, reads Brotli to a client that
// takes any, whatever its method and status, and to another as Render's CDN
// decodes it; to a GET with a Range as that client asks; and every other answer
// as it came, with its length (captured 2026-12-31 on eight destinations of
// Render static sites, w8-routine/595).
func TestExternalRewriteEncodesAnUnencodedAnswer(t *testing.T) {
	const small = `{"ok":true,"items":["one","two","two","two"]}`
	noise := make([]byte, 12<<10)
	for i := range noise {
		noise[i] = byte('a' + rand.IntN(26))
	}
	bodies := map[string]string{"small": small, "medium": string(noise[:5<<10]), "large": string(noise), "empty": ""}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		body := bodies[r.URL.Path[1:]]
		hdr := w.Header()
		hdr.Set("Content-Type", "application/json")
		hdr.Set("Etag", `"v1"`)
		hdr.Set("Accept-Ranges", "bytes")
		hdr.Set("Vary", "Origin")
		hdr.Set("Content-Length", strconv.Itoa(len(body)))
		status := http.StatusOK
		for name, values := range q {
			if name == "status" {
				status, _ = strconv.Atoi(values[0])
				continue
			}
			hdr.Set(name, values[0])
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	_, base := serveRewrites(t, upstream)

	const browser = "gzip, deflate, br, zstd"
	type answer struct{ coding, length, etag, ranges, vary string }
	// The CDN reads a Vary line of the origin's own and folds it into the
	// destination's first.
	cdnVary, bothLines := "Origin, accept-encoding", "Origin|Accept-Encoding"
	encoded := answer{"br", "sized", `"v1"`, "bytes", cdnVary}
	decoded := answer{"", "", `W/"v1"`, "", cdnVary}
	asItCame := answer{"", "sized", `"v1"`, "bytes", cdnVary}
	with := func(a answer, change func(*answer)) answer { change(&a); return a }
	for _, tc := range []struct {
		name, method, path, offer string
		header                    http.Header
		want                      answer
	}{
		{"a client that takes br", "GET", "/api/small", "br", nil, encoded},
		{"a browser", "GET", "/api/small", browser, nil, encoded},
		{"one that weighs gzip higher", "GET", "/api/small", "gzip;q=1.0, br;q=0.5", nil, encoded},
		{"an error", "GET", "/api/small?status=404", "br", nil, encoded},
		{"one of up to 4 KiB in Brotli", "GET", "/api/medium", "br", nil, encoded},
		{"a longer one", "GET", "/api/large", "br", nil, with(encoded, func(a *answer) { a.length = "" })},
		{"a POST", "POST", "/api/small", browser, nil, with(encoded, func(a *answer) { a.vary = bothLines })},
		{"a HEAD", "HEAD", "/api/small", "br", nil, with(encoded, func(a *answer) { a.length = "1" })},
		{"gzip alone", "GET", "/api/small", "gzip", nil, decoded},
		{"no br", "GET", "/api/small", "gzip, br;q=0", nil, decoded},
		{"any coding", "GET", "/api/small", "*", nil, decoded},
		{"no coding", "GET", "/api/small", "", nil, decoded},
		{"a long answer, no coding", "GET", "/api/large", "identity", nil, decoded},
		{"a POST, no coding", "POST", "/api/small", "", nil, with(decoded, func(a *answer) { a.vary = bothLines })},
		{"a HEAD, no coding", "HEAD", "/api/small", "", nil, decoded},
		{"a Range the destination ignores", "GET", "/api/small", "br", http.Header{"Range": {"bytes=0-9"}}, encoded},
		{"that, gzip alone", "GET", "/api/small", "gzip", http.Header{"Range": {"bytes=0-9"}}, with(encoded, func(a *answer) { a.coding = "gzip" })},
		{"that, no coding", "GET", "/api/small", "identity", http.Header{"Range": {"bytes=0-9"}}, asItCame},
		{"that, no Accept-Encoding at the edge", "GET", "/api/small", "gzip", http.Header{"Range": {"bytes=0-9"}, noAcceptEncodingHeader: {"1"}}, asItCame},
		{"a POST with a Range", "POST", "/api/small", "", http.Header{"Range": {"bytes=0-9"}}, with(decoded, func(a *answer) { a.vary = bothLines })},
		{"one encoded in gzip already", "GET", "/api/small?Content-Encoding=gzip", "gzip", nil, with(asItCame, func(a *answer) { a.coding = "gzip" })},
		{"one encoded for the edge, which decodes it", "GET", "/api/small?Content-Encoding=gzip", "gzip", http.Header{noAcceptEncodingHeader: {"1"}}, with(decoded, func(a *answer) { a.coding = "gzip" })},
		{"a partial answer", "GET", "/api/small?status=206", "br", http.Header{"Range": {"bytes=0-9"}}, asItCame},
		{"an empty one", "GET", "/api/empty", "br", nil, asItCame},
		{"one encoded already", "GET", "/api/small?Content-Encoding=zstd", browser, nil, with(asItCame, func(a *answer) { a.coding = "zstd" })},
		{"no-transform", "GET", "/api/small?Cache-Control=no-transform", "br", nil, asItCame},
		{"a type Render's origin does not compress", "GET", "/api/large?Content-Type=text/calendar", "br", nil, asItCame},
		{"one its CDN alone compresses, a file's", "GET", "/api/small?Content-Type=text/markdown", "br", nil, asItCame},
		{"a HEAD of such a type", "HEAD", "/api/large?Content-Type=text/calendar", "br", nil, asItCame},
	} {
		header := maps.Clone(tc.header)
		if header == nil {
			header = http.Header{}
		}
		if tc.offer != "" {
			header.Set("Accept-Encoding", tc.offer)
		}
		resp, body := roundTripTo(t, base, tc.method, tc.path, header)
		name, _, _ := strings.Cut(strings.TrimPrefix(tc.path, "/api/"), "?")
		got := answer{resp.Header.Get("Content-Encoding"), resp.Header.Get("Content-Length"), resp.Header.Get("Etag"),
			resp.Header.Get("Accept-Ranges"), strings.Join(resp.Header.Values("Vary"), "|")}
		want := tc.want
		if want.length == "sized" {
			want.length = strconv.Itoa(len(body))
			if tc.method == http.MethodHead {
				want.length = strconv.Itoa(len(bodies[name]))
			}
		}
		status := http.StatusOK
		if _, sent, ok := strings.Cut(tc.path, "?status="); ok {
			status, _ = strconv.Atoi(sent)
		}
		if got != want || resp.StatusCode != status {
			t.Errorf("%s: %d %+v, want %d %+v", tc.name, resp.StatusCode, got, status, want)
		}
		if tc.method != http.MethodHead && !strings.Contains(tc.path, "Content-Encoding=") {
			if text := decodeAs(t, got.coding, body); text != bodies[name] {
				t.Errorf("%s: a body of %d bytes, want the destination's %d", tc.name, len(text), len(bodies[name]))
			}
		}
	}
}

// TestExternalRewriteStreamsAnEncodedAnswer: each piece of an answer with no
// length reaches a client that takes br as the destination sends it.
func TestExternalRewriteStreamsAnEncodedAnswer(t *testing.T) {
	next := make(chan string)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_ = http.NewResponseController(w).Flush()
		for piece := range next {
			_, _ = io.WriteString(w, piece)
			_ = http.NewResponseController(w).Flush()
		}
	}))
	_, base := serveRewrites(t, upstream)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = testHost
	req.Header.Set("Accept-Encoding", "br")
	resp, err := http.DefaultClient.Do(req) // the header comes before any piece
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Header.Get("Content-Encoding") != "br" {
		t.Fatalf("Content-Encoding %q, want br", resp.Header.Get("Content-Encoding"))
	}
	lines := bufio.NewReader(brotli.NewReader(resp.Body))
	for _, piece := range []string{"one\n", "two\n", "three\n"} {
		next <- piece
		if line, err := lines.ReadString('\n'); err != nil || line != piece {
			t.Fatalf("read %q, %v; want %q before the next piece is sent", line, err, piece)
		}
	}
	close(next)
	if rest, err := io.ReadAll(lines); err != nil || len(rest) != 0 {
		t.Fatalf("after the last piece: %q, %v", rest, err)
	}
}

// TestExternalRewriteBoundsItsEncodes: an answer that finds no encode slot of its
// site's, or no memory, goes out unencoded, another site's is encoded still, and
// each gives its slot and memory back.
func TestExternalRewriteBoundsItsEncodes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "[1,2,3]")
	}))
	h, _ := serveRewrites(t, upstream)
	ask := func(method, app string) *httptest.ResponseRecorder {
		site := externalSite(upstream.URL + "/*")
		site.AppID = app
		req := httptest.NewRequest(method, "https://site.onbex.co/api/x", nil)
		req.Header.Set("Accept-Encoding", "br")
		rr := httptest.NewRecorder()
		h.serveExternalRewrite(rr, req, site, "/api/x", mustParseURL(t, upstream.URL+"/x"))
		return rr
	}
	coding := func(app string) string {
		t.Helper()
		rr := ask(http.MethodGet, app)
		got := rr.Header().Get("Content-Encoding")
		if text := decodeAs(t, got, rr.Body.Bytes()); rr.Code != http.StatusOK || text != "[1,2,3]" {
			t.Fatalf("%s: %d %q", app, rr.Code, text)
		}
		return got
	}
	for range maxConcurrentRewriteEncodes + 1 {
		if got := coding("free"); got != "br" {
			t.Fatalf("Content-Encoding %q, want br: a slot was not given back", got)
		}
	}
	for range maxSiteRewriteEncodes {
		h.external.encodes.acquire("busy")
	}
	if busy, free := coding("busy"), coding("free"); busy != "" || free != "br" {
		t.Errorf("a site with every slot taken reads %q and another %q, want none and br", busy, free)
	}
	if got := ask(http.MethodHead, "busy").Header().Get("Content-Encoding"); got != "br" {
		t.Errorf("a HEAD, which encodes nothing, reads %q there, want br", got)
	}
	if !h.liveBodies.TryAcquire(defaultMaxLiveBodyBytes) {
		t.Fatal("an answer kept its lease")
	}
	for range maxSiteRewriteEncodes {
		if got := coding("free"); got != "" {
			t.Errorf("with no memory: Content-Encoding %q, want none", got)
		}
	}
	h.liveBodies.Release(defaultMaxLiveBodyBytes)
	if got := coding("free"); got != "br" {
		t.Errorf("Content-Encoding %q, want br: an answer refused memory kept its slot", got)
	}
}

// TestExternalRewriteAbortsAnEncodedAnswer: an answer that breaks off, or passes
// the response budget, never reads as a whole one.
func TestExternalRewriteAbortsAnEncodedAnswer(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "20")
		_, _ = io.WriteString(w, strings.Repeat("1", 20-len(r.URL.Query().Get("short"))))
	}))
	// Each budget is set on a handler of its own: an answer that was broken off is
	// still in its handler when the client has the error.
	get := func(budget int64, path string) (string, error) {
		h, base := serveRewrites(t, upstream)
		h.external.maxResponse = budget
		req, err := http.NewRequest(http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = testHost
		req.Header.Set("Accept-Encoding", "br")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(brotli.NewReader(resp.Body))
		return string(body), err
	}
	if body, err := get(20, "/api/x"); err != nil || len(body) != 20 {
		t.Fatalf("an answer within the budget: %q, %v", body, err)
	}
	if body, err := get(20, "/api/x?short=1"); err == nil {
		t.Errorf("an answer that broke off reads as whole: %q", body)
	}
	if body, err := get(19, "/api/x"); err == nil {
		t.Errorf("an answer over the budget reads as whole: %q", body)
	}
}

// TestRewriteEncoderFitsItsLease measures what encoding an answer as long as the
// response budget lets one be holds, of noise, the worst case for its output.
func TestRewriteEncoderFitsItsLease(t *testing.T) {
	noise, chunk := rand.NewChaCha8([32]byte{}), make([]byte, proxyCopyBufferBytes)
	live := func() int64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	before := live()
	answer := newEncodedAnswer(discardWriter{http.Header{}}, func() {}, codingBrotli, newExternalProxy(nil))
	for range maxProxyResponseBytes / len(chunk) {
		_, _ = noise.Read(chunk)
		if _, err := answer.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	held := live() - before
	runtime.KeepAlive(answer)
	if held > rewriteEncodeLease {
		t.Fatalf("an answer in encoding holds %d KiB, beyond its %d KiB lease", held>>10, rewriteEncodeLease>>10)
	}
	t.Logf("an answer in encoding holds %d KiB (lease %d KiB)", held>>10, rewriteEncodeLease>>10)
}

type discardWriter struct{ hdr http.Header }

func (w discardWriter) Header() http.Header       { return w.hdr }
func (discardWriter) WriteHeader(int)             {}
func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

// TestExternalRewritePassesAnUpgradeOn: a request's Upgrade reaches a
// destination over HTTP/1.1 and its answer reads its own Vary. One over HTTP/2
// is never asked for anything but a WebSocket, and a WebSocket it opens reaches
// nobody: both read Render's rewrite-error (captured 2026-12-31 on 15
// destinations of Render static sites, w8-routine/595).
func TestExternalRewritePassesAnUpgradeOn(t *testing.T) {
	var asked atomic.Int32
	destination := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Path == "/open" {
			w.Header().Set("Connection", "Upgrade")
			w.Header().Set("Upgrade", r.Header.Get("Upgrade"))
			w.WriteHeader(http.StatusSwitchingProtocols)
			return
		}
		w.Header()["Vary"] = []string{"Origin", "Accept"}
		w.Header().Set("X-Asked", r.Proto+" "+r.Header.Get("Connection")+" "+r.Header.Get("Upgrade"))
		w.WriteHeader(http.StatusBadRequest)
	})
	http1 := httptest.NewServer(destination)
	http2 := httptest.NewUnstartedServer(destination)
	http2.EnableHTTP2 = true
	http2.StartTLS()
	for _, tc := range []struct {
		name, path, upgrade string
		upstream            *httptest.Server
		asked               string // "" reads the rewrite error
		reaches             int32
	}{
		{"foo over HTTP/1.1", "/api/x", "foo", http1, "HTTP/1.1 Upgrade foo", 1},
		{"a WebSocket over HTTP/1.1", "/api/x", "websocket", http1, "HTTP/1.1 Upgrade websocket", 1},
		{"a WebSocket the destination opens", "/api/open", "websocket", http1, "", 1},
		{"no Upgrade over HTTP/2", "/api/x", "", http2, "HTTP/2.0  ", 1},
		{"foo over HTTP/2", "/api/x", "foo", http2, "", 0},
		{"a WebSocket, HTTP/2 to be had", "/api/x", "websocket", http2, "HTTP/1.1 Upgrade websocket", 1},
	} {
		h, _ := serveRewrites(t, tc.upstream)
		if transport, ok := tc.upstream.Client().Transport.(*http.Transport); ok && tc.upstream == http2 {
			h.external.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: transport.TLSClientConfig.RootCAs}
		}
		header := http.Header{}
		vary := []string{"Origin, accept-encoding"}
		if tc.upgrade != "" {
			header, vary = http.Header{"Connection": {"Upgrade"}, "Upgrade": {tc.upgrade}}, []string{"Origin", "Accept"}
		}
		code, routing := http.StatusBadRequest, ""
		if tc.asked == "" {
			code, routing, vary = http.StatusBadGateway, routingRewriteError, nil
		}
		asked.Store(0)
		rr := doWith(h, http.MethodGet, tc.path, header)
		if rr.Code != code || rr.Header().Get("X-Asked") != tc.asked || rr.Header().Get("X-Render-Routing") != routing ||
			!slices.Equal(rr.Header().Values("Vary"), vary) || asked.Load() != tc.reaches {
			t.Errorf("%s: %d %v after %d requests to the destination, want %d, X-Asked %q, X-Render-Routing %q, Vary %q after %d",
				tc.name, rr.Code, rr.Header(), asked.Load(), code, tc.asked, routing, vary, tc.reaches)
		}
	}
}

// TestExternalRewriteLeavesTheDestinationsAgeOut: Render's CDN passes the Age of
// a destination's cache on in no answer to a GET or a HEAD (18 of 18 of two
// destinations, captured 2026-12-31, w8-routine/595), and in one to an OPTIONS.
func TestExternalRewriteLeavesTheDestinationsAgeOut(t *testing.T) {
	h, _ := serveRewrites(t, httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Age", "60")
	})))
	for method, want := range map[string]string{http.MethodGet: "", http.MethodHead: "", http.MethodOptions: "60"} {
		if got := do(h, method, "/api/x").Header().Get("Age"); got != want {
			t.Errorf("%s: Age %q, want %q", method, got, want)
		}
	}
}
