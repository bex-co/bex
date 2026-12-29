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
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// TestDecodedOnTheDeployedTraefik is w8-routine/540's actual-proxy gate. On
// bex's Traefik build, with the entrypoints and a web service's chain as in
// production, an answer the app encoded reaches the client as Render's edge
// gave it on 2026-12-27 (docs/render-artifacts/edge-headers.md § An answer
// the app encoded): passed on as it came only when its coding is gzip or br
// and the client takes it, and otherwise decoded, deflate and zstd for every
// client, gzipped again for a client that takes gzip, with no length; a
// HEAD's with no Content-Encoding and no length, or gzip to a client that
// takes it; a coding the edge does not know and a partial answer as they
// came; and a body that does not decode as the bytes it came with and their
// length, a br one to a client that takes br too (w8-routine/550,
// 2026-12-29), but a gzip or deflate one to a client that takes gzip as it
// came. A browser, which takes Brotli, reads gzip where Render's edge writes
// br, and a client that takes br alone the bytes (ADR018 § Deploys,
// difference (3)). Under no-transform the edge decodes as ever and encodes
// for no client, a browser among them (w8-routine/555). "*" names no coding,
// so a client that sends it alone reads as one that names none
// (w8-routine/557). The header of an event stream the app encoded in br waits
// for its first piece, as on Render (w8-routine/565, 2026-12-29); a gzip one's
// comes at once to a client that takes gzip, whose body the edge passes on
// unread. Over HTTPS on HTTP/1.1 and HTTP/2. bex.28 fails it: the edge decoded
// only the gzip its forwarder asked for itself and passed every other coding
// on. So does bex.36, which passed every br body on to a client that takes br,
// bex.43, which gzipped under no-transform, and bex.44, which passed gzip and
// br on to "*". Opt-in: needs Docker.
func TestDecodedOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read what the deployed Traefik build decodes")
	}
	doc := strings.Repeat(`{"probe": "bex decodes what Render's edge decodes"}`+"\n", 30)
	png := append([]byte("\x89PNG\x0D\x0A\x1A\x0A"), bytes.Repeat([]byte{0, 1, 2, 3}, 100)...)
	origin := decodedProbeOrigin(t, doc, png)
	_, tlsBase := runWebServiceEdge(t, "decoded", "/deflate", origin)

	const browser = "gzip, deflate, br, zstd"
	// What the client reads: the app's answer decoded, gzipped again, or as
	// the app sent it.
	const decoded, gzipped, asItCame, none = "decoded", "gzipped", "as it came", ""
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, DisableCompression: true}
	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true}
	t.Cleanup(h1.CloseIdleConnections)
	t.Cleanup(h2.CloseIdleConnections)
	for _, row := range []struct {
		method, path, acceptEncoding string
		wantEncoding, wantBody       string
		// wantFraming is the HTTP/1.1 framing; over HTTP/2 a chunked
		// answer carries no content-length.
		wantFraming string
	}{
		{"GET", "/deflate", "", "", decoded, framedChunked},
		{"GET", "/deflate", "gzip, deflate", "gzip", gzipped, framedChunked},
		{"GET", "/deflate", "deflate", "", decoded, framedChunked},
		{"GET", "/deflate", browser, "gzip", gzipped, framedChunked},
		{"GET", "/zstd", "zstd", "", decoded, framedChunked},
		{"GET", "/zstd", "gzip", "gzip", gzipped, framedChunked},
		{"GET", "/br", "br", "br", asItCame, framedLength},
		{"GET", "/br", browser, "br", asItCame, framedLength},
		{"GET", "/br", "", "", decoded, framedChunked},
		{"GET", "/br", "gzip", "gzip", gzipped, framedChunked},
		{"GET", "/gzip", "", "", decoded, framedChunked},
		{"GET", "/gzip", "deflate", "", decoded, framedChunked},
		{"GET", "/gzip", "br", "", decoded, framedChunked},
		{"GET", "/gzip", "gzip;q=0", "", decoded, framedChunked},
		{"GET", "/gzip", "gzip", "gzip", asItCame, framedLength},
		{"GET", "/gzip", "*", "", decoded, framedChunked},
		{"GET", "/gzip", "br;q=0, *", "", decoded, framedChunked},
		{"GET", "/gzip", "gzip, *", "gzip", asItCame, framedLength},
		{"GET", "/br", "*", "", decoded, framedChunked},
		{"HEAD", "/gzip", "", "", none, framedNone},
		{"HEAD", "/gzip", "gzip", "gzip", none, framedLength},
		{"HEAD", "/br", "br", "br", none, framedLength},
		{"HEAD", "/deflate", "", "", none, framedNone},
		{"HEAD", "/deflate", "gzip", "gzip", none, framedNone},
		{"HEAD", "/gzip", "*", "", none, framedNone},
		{"HEAD", "/deflate", "*", "", none, framedNone},
		{"HEAD", "/png-deflate", "gzip", "", none, framedNone},
		{"GET", "/png-deflate", "gzip", "", decoded, framedChunked},
		{"GET", "/untyped-deflate", "gzip", "", decoded, framedChunked},
		{"GET", "/fake?ce=deflate", "", "", asItCame, framedLength},
		{"GET", "/fake?ce=deflate", "gzip", "deflate", asItCame, framedLength},
		{"GET", "/fake?ce=deflate", "*", "", asItCame, framedLength},
		{"GET", "/fake?ce=gzip", "", "", asItCame, framedLength},
		{"GET", "/fake?ce=gzip", "gzip", "gzip", asItCame, framedLength},
		{"GET", "/fake?ce=gzip", browser, "gzip", asItCame, framedLength},
		{"GET", "/fake?ce=br", "gzip", "gzip", gzipped, framedChunked},
		{"GET", "/fake?ce=br", "br", "", asItCame, framedLength},
		{"GET", "/fake?ce=br", browser, "gzip", gzipped, framedChunked},
		{"GET", "/fake?ce=zstd", "", "", asItCame, framedLength},
		{"GET", "/fake?ce=foo", "", "foo", asItCame, framedLength},
		{"GET", "/fake?ce=identity", "gzip", "identity", asItCame, framedLength},
		{"GET", "/partial", "", "deflate", asItCame, framedLength},
		{"GET", "/deflate?cc=no-transform", "gzip", "", decoded, framedChunked},
		{"GET", "/deflate?cc=no-transform", browser, "", decoded, framedChunked},
		{"HEAD", "/deflate?cc=no-transform", "gzip", "", none, framedNone},
		{"GET", "/gzip?cc=no-transform", "gzip", "gzip", asItCame, framedLength},
		{"GET", "/fake?ce=br&cc=no-transform", "gzip", "", asItCame, framedLength},
		{"GET", "/fake?ce=br&cc=no-transform", browser, "", asItCame, framedLength},
	} {
		for _, rt := range []*http.Transport{h1, h2} {
			req, err := http.NewRequest(row.method, tlsBase+row.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			// A tenant host on 443, which the redirect passes on.
			req.Host = "probe.onbex.co"
			if row.acceptEncoding != "" {
				req.Header.Set("Accept-Encoding", row.acceptEncoding)
			}
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			what := row.method + " " + row.path + ", Accept-Encoding " + strconv.Quote(row.acceptEncoding) + ", " + resp.Proto
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if got := strings.Join(resp.Header.Values("Content-Encoding"), ", "); got != row.wantEncoding {
				t.Errorf("%s: %d, Content-Encoding %q, want %q", what, resp.StatusCode, got, row.wantEncoding)
			}
			wantVary := []string{"accept-encoding"}
			if row.method == http.MethodHead {
				wantVary = nil
			}
			if got := resp.Header.Values("Vary"); !slices.Equal(got, wantVary) {
				t.Errorf("%s: Vary %q, want %q", what, got, wantVary)
			}
			if got := decodedProbeBody(t, row.wantBody, body); row.wantBody != none && !bytes.Equal(got, origin.answer(row.path, row.wantBody == asItCame)) {
				t.Errorf("%s: %q, want the app's answer %s", what, got, row.wantBody)
			}
			if row.path == "/untyped-deflate" && resp.Header.Get("Content-Type") != "" {
				t.Errorf("%s: Content-Type %q, want none: Render's proxy types no encoded body", what, resp.Header.Get("Content-Type"))
			}
			want := row.wantFraming
			if resp.ProtoMajor == 2 && want == framedChunked {
				want = framedNone
			}
			resp.Body = io.NopCloser(bytes.NewReader(body))
			if got := framedAs(t, resp); got != want {
				t.Errorf("%s: framed %s (%v), want %s", what, got, resp.Header, want)
			}
		}
	}

	for _, row := range []struct {
		coding, acceptEncoding, wantEncoding string
		held                                 bool
	}{
		{"br", "", "", true},
		{"br", "gzip", "", true},
		{"br", "br", "br", true},
		{"br", browser, "br", true},
		{"gzip", "gzip", "gzip", false},
		{"gzip", browser, "gzip", false},
	} {
		for _, rt := range []*http.Transport{h1, h2} {
			req, err := http.NewRequest(http.MethodGet, tlsBase+"/lagging?ce="+row.coding, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = "probe.onbex.co"
			if row.acceptEncoding != "" {
				req.Header.Set("Accept-Encoding", row.acceptEncoding)
			}
			start := time.Now()
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			waited := time.Since(start)
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			what := "a lagging " + row.coding + " event stream, Accept-Encoding " + strconv.Quote(row.acceptEncoding) + ", " + resp.Proto
			if held := waited >= decodedProbeLag; held != row.held {
				t.Errorf("%s: the header came after %v, held for the first piece %t, want %t", what, waited, held, row.held)
			}
			if got := resp.Header.Get("Content-Encoding"); got != row.wantEncoding {
				t.Errorf("%s: Content-Encoding %q, want %q", what, got, row.wantEncoding)
			}
			want := origin.doc
			if row.wantEncoding != "" {
				want = origin.encoded[row.coding]
			}
			if !bytes.Equal(body, want) {
				t.Errorf("%s: %q, want the app's stream", what, body)
			}
		}
	}
}

// decodedProbeLag is how long after its header /lagging sends its first piece.
const decodedProbeLag = time.Second

// decodedProbe is TestDecodedOnTheDeployedTraefik's app, which encodes
// whatever the request named, as go-httpbin's /deflate and /gzip do, and
// names a coding its body is not in, as its /response-headers does, with the
// Cache-Control the query names in cc. Its /lagging flushes the header of an
// event stream in the query's ce and sends the stream decodedProbeLag later.
type decodedProbe struct {
	http.HandlerFunc
	doc, png []byte
	encoded  map[string][]byte
}

func decodedProbeOrigin(t *testing.T, doc string, png []byte) *decodedProbe {
	t.Helper()
	p := &decodedProbe{doc: []byte(doc), png: png, encoded: map[string][]byte{}}
	for _, coding := range []string{"gzip", "deflate", "br", "zstd"} {
		p.encoded[coding] = encodeProbe(t, coding, p.doc)
	}
	p.encoded["png-deflate"] = encodeProbe(t, "deflate", png)
	p.encoded["untyped-deflate"] = p.encoded["deflate"]
	p.HandlerFunc = func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		// The origin is a Go server, which would type an answer itself.
		h["Content-Type"] = nil
		if cc := req.URL.Query().Get("cc"); cc != "" {
			h.Set("Cache-Control", cc)
		}
		path := strings.TrimPrefix(req.URL.Path, "/")
		body := p.encoded[path]
		switch path {
		case "fake":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Encoding", req.URL.Query().Get("ce"))
			body = p.doc
		case "partial":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Encoding", "deflate")
			h.Set("Content-Range", "bytes 0-9/"+strconv.Itoa(len(p.encoded["deflate"])))
			h.Set("Content-Length", "10")
			rw.WriteHeader(http.StatusPartialContent)
			_, _ = rw.Write(p.encoded["deflate"][:10])
			return
		case "lagging":
			ce := req.URL.Query().Get("ce")
			h.Set("Content-Type", "text/event-stream")
			h.Set("Content-Encoding", ce)
			_ = http.NewResponseController(rw).Flush()
			time.Sleep(decodedProbeLag)
			_, _ = rw.Write(p.encoded[ce])
			return
		case "png-deflate":
			h.Set("Content-Type", "image/png")
			h.Set("Content-Encoding", "deflate")
		case "untyped-deflate":
			h.Set("Content-Encoding", "deflate")
		default:
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Encoding", path)
		}
		h.Set("Content-Length", strconv.Itoa(len(body)))
		if req.Method != http.MethodHead {
			_, _ = rw.Write(body)
		}
	}
	return p
}

// answer is the app's answer to path, decoded unless asItCame.
func (p *decodedProbe) answer(path string, asItCame bool) []byte {
	name, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "?")
	switch {
	case name == "fake":
		return p.doc
	case name == "partial":
		return p.encoded["deflate"][:10]
	case asItCame:
		return p.encoded[name]
	case name == "png-deflate":
		return p.png
	}
	return p.doc
}

// encodeProbe returns body encoded in coding.
func encodeProbe(t *testing.T, coding string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.WriteCloser
	switch coding {
	case "gzip":
		w = gzip.NewWriter(&buf)
	case "deflate":
		w = zlib.NewWriter(&buf)
	case "br":
		w = brotli.NewWriter(&buf)
	case "zstd":
		zw, err := zstd.NewWriter(&buf)
		if err != nil {
			t.Fatal(err)
		}
		w = zw
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// decodedProbeBody is the body a client read, gunzipped when the edge
// gzipped it.
func decodedProbeBody(t *testing.T, read string, body []byte) []byte {
	t.Helper()
	if read != "gzipped" {
		return body
	}
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Errorf("a gzipped body that does not gunzip: %v", err)
		return nil
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Errorf("a gzipped body that does not gunzip: %v", err)
	}
	return got
}
