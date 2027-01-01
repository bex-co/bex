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
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// answerGap stands for the 6,000 s the tenant edge waits between two reads
// of an app's answer once its header has come (traefik.values.yaml's
// serversTransport.forwardingTimeouts.responseGapTimeout), scaled down.
const answerGap = 2 * time.Second

// TestAnswerGapOnTheDeployedTraefik is w37/071's actual-proxy gate. On
// bex's Traefik build, with the entrypoints, the default ServersTransport's
// two waits and a web service's chain as in production, the waits scaled
// down: an answer whose header and first bytes came and that then sends
// nothing ends answerGap after its last byte as Render's edge ends it, as if
// whole, over HTTP/1.1 with its chunked body's end and the connection kept
// and over HTTP/2 with END_STREAM, and the app's connection closes then; an
// answer that keeps sending, a pause shorter than the gap between each two
// pieces, is passed on whole however long it lasts; an app that never
// answers still gets the 524 at the wait for the header; and a WebSocket
// whose app sends nothing for the gap closes with a TLS close, whatever the
// client sends, while one whose app keeps sending is kept. With the gap at
// 0 the silent answers and the WebSocket stay open and it fails, and bex.39
// refuses the flag. Opt-in: needs Docker.
func TestAnswerGapOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the answer gap of the deployed Traefik build")
	}
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true, false)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	origin := newAnswerGapOrigin(t)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	traefikArgs = append(traefikArgs,
		fmt.Sprintf("--serversTransport.forwardingTimeouts.responseHeaderTimeout=%s", answerWait),
		fmt.Sprintf("--serversTransport.forwardingTimeouts.responseGapTimeout=%s", answerGap))
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "answer-gap", chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	insecure := &tls.Config{InsecureSkipVerify: true}
	for _, ep := range []struct {
		name string
		rt   *http.Transport
	}{
		{"HTTP/1.1", &http.Transport{TLSClientConfig: insecure, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}},
		{"HTTP/2", &http.Transport{TLSClientConfig: insecure, ForceAttemptHTTP2: true}},
	} {
		t.Cleanup(ep.rt.CloseIdleConnections)
		t.Run(ep.name, func(t *testing.T) {
			t.Run("silent after its header", func(t *testing.T) { checkSilentAnswerEnds(t, ep.rt, tlsBase, origin, 1) })
			t.Run("silent after three pieces", func(t *testing.T) { checkSilentAnswerEnds(t, ep.rt, tlsBase, origin, 3) })
			t.Run("a piece every half gap", func(t *testing.T) { checkSendingAnswerKept(t, ep.rt, tlsBase) })
			t.Run("an app that never answers", func(t *testing.T) { checkOriginTimeout(t, ep.rt, tlsBase) })
		})
	}
	t.Run("the HTTP/1.1 end", func(t *testing.T) { checkSilentAnswerH1End(t, tlsBase) })
	t.Run("the HTTP/2 end", func(t *testing.T) { checkSilentAnswerH2End(t, tlsBase) })
	t.Run("a WebSocket its app leaves silent", func(t *testing.T) { checkSilentWebSocketEnds(t, tlsBase, origin) })
	t.Run("a WebSocket its app keeps sending on", func(t *testing.T) { checkSendingWebSocketKept(t, tlsBase) })
}

// answerGapOrigin is the app behind the edge. /stall?id=&n= sends its header
// and n pieces, one every half gap, then nothing, and records when its
// connection ended; /drip sends a piece every half gap for three gaps and
// ends; /ws?id= answers an upgrade, then reads what the client sends and
// sends nothing, and records when its connection ended; /wsdrip answers an
// upgrade and sends a byte every half gap for three gaps; every other path
// is answerWaitOrigin's.
type answerGapOrigin struct {
	t     *testing.T
	wait  http.Handler
	mu    sync.Mutex
	ended map[string]time.Time
}

func newAnswerGapOrigin(t *testing.T) *answerGapOrigin {
	return &answerGapOrigin{t: t, wait: answerWaitOrigin(t), ended: map[string]time.Time{}}
}

func (o *answerGapOrigin) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	switch req.URL.Path {
	case "/stall", "/drip":
		n, _ := strconv.Atoi(req.URL.Query().Get("n"))
		if req.URL.Path == "/drip" {
			n = 6
		}
		// A type the edge does not compress, so each piece passes on as
		// the app flushed it.
		rw.Header().Set("Content-Type", "application/octet-stream")
		for i := range n {
			if i > 0 {
				time.Sleep(answerGap / 2)
			}
			_, _ = fmt.Fprintf(rw, "piece %d\n", i)
			_ = http.NewResponseController(rw).Flush()
		}
		if req.URL.Path == "/drip" {
			return
		}
		select {
		case <-req.Context().Done():
			o.end(id)
		case <-time.After(5 * answerGap):
		}
	case "/ws", "/wsdrip":
		conn, buf, err := http.NewResponseController(rw).Hijack()
		if err != nil {
			o.t.Errorf("hijack: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * answerGap))
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		_ = buf.Flush()
		if req.URL.Path == "/wsdrip" {
			for range 6 {
				time.Sleep(answerGap / 2)
				_, _ = buf.WriteString("s")
				_ = buf.Flush()
			}
			return
		}
		if _, err := io.Copy(io.Discard, buf); err == nil {
			o.end(id)
		}
	default:
		o.wait.ServeHTTP(rw, req)
	}
}

func (o *answerGapOrigin) end(id string) {
	o.mu.Lock()
	o.ended[id] = time.Now()
	o.mu.Unlock()
}

// endedAt is when the app saw the connection of request id end.
func (o *answerGapOrigin) endedAt(id string) (time.Time, bool) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		o.mu.Lock()
		at, ok := o.ended[id]
		o.mu.Unlock()
		if ok || time.Now().After(deadline) {
			return at, ok
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// checkAppEnded: the app saw request id's connection end want after start.
func checkAppEnded(t *testing.T, origin *answerGapOrigin, id string, start time.Time, want time.Duration) {
	t.Helper()
	at, ok := origin.endedAt(id)
	if !ok {
		t.Fatalf("the app's connection stayed open")
	}
	if d := at.Sub(start); d < want-200*time.Millisecond || d > want+1500*time.Millisecond {
		t.Errorf("the app's connection ended after %v, want %v", d, want)
	}
}

// pieces is what /stall and /drip send before they stop or end.
func pieces(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "piece %d\n", i)
	}
	return b.String()
}

// answerGapID names one request to the origin.
func answerGapID(t *testing.T) string {
	return fmt.Sprintf("%s-%d", strings.ReplaceAll(t.Name(), "/", "-"), time.Now().UnixNano())
}

// checkSilentAnswerEnds: an answer that sends its header and n pieces, one
// every half gap, and then nothing, ends a gap after its last piece as if
// whole, with every piece passed on; the app's connection closes then.
func checkSilentAnswerEnds(t *testing.T, rt http.RoundTripper, tlsBase string, origin *answerGapOrigin, n int) {
	t.Helper()
	id := answerGapID(t)
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/stall?id=%s&n=%d", tlsBase, id, n), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "probe.onbex.co"
	start := time.Now()
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	want := time.Duration(n-1)*answerGap/2 + answerGap
	if resp.StatusCode != http.StatusOK || string(body) != pieces(n) || err != nil {
		t.Errorf("got %d %q, error %v; want 200, the %d pieces, then the body's end", resp.StatusCode, body, err, n)
	}
	if took < want || took > want+1500*time.Millisecond {
		t.Errorf("the answer ended after %v, want a gap after its last piece, %v", took, want)
	}
	checkAppEnded(t, origin, id, start, want)
}

// checkSendingAnswerKept: an answer whose pieces come a half gap apart for
// three gaps is passed on whole.
func checkSendingAnswerKept(t *testing.T, rt http.RoundTripper, tlsBase string) {
	t.Helper()
	resp, body := edgeTargetRoundTrip(t, rt, http.MethodGet, tlsBase, "/drip", nil, nil)
	if resp.StatusCode != http.StatusOK || string(body) != pieces(6) {
		t.Errorf("an answer that keeps sending: %d %q, want 200 and its 6 pieces", resp.StatusCode, body)
	}
}

// edgeTLS12 dials the edge over TLS 1.2, whose alerts its records show, and
// returns the connection and what it read.
func edgeTLS12(t *testing.T, tlsBase string) (*tls.Conn, *recordingConn) {
	t.Helper()
	tcp, err := net.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	raw := &recordingConn{Conn: tcp}
	conn := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(6 * answerGap))
	return conn, raw
}

// checkSilentAnswerH1End reads how a cut HTTP/1.1 answer ends over TLS:
// its piece, then the chunked body's end a gap later, with no TLS close,
// and the connection serves the next request, as Render's edge keeps it.
func checkSilentAnswerH1End(t *testing.T, tlsBase string) {
	t.Helper()
	conn, raw := edgeTLS12(t, tlsBase)
	br := bufio.NewReader(conn)
	start := time.Now()
	_, _ = io.WriteString(conn, "GET /stall?id=h1-end&n=1 HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n")
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	if err != nil || string(body) != pieces(1) || !slices.Equal(resp.TransferEncoding, []string{"chunked"}) || resp.Close {
		t.Errorf("read %q (%v), chunked %v, close %v; want its piece and the chunked body's end on a kept connection",
			body, err, resp.TransferEncoding, resp.Close)
	}
	if took < answerGap || took > answerGap+1500*time.Millisecond {
		t.Errorf("the answer ended after %v, want the gap of %v", took, answerGap)
	}
	if raw.alerted() {
		t.Errorf("the connection got a TLS close, want it kept")
	}
	_, _ = io.WriteString(conn, "GET /drip HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
	next, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("the next request on the connection: %v", err)
	}
	if body, err := io.ReadAll(next.Body); err != nil || string(body) != pieces(6) {
		t.Errorf("the next request on the connection: %d %q (%v), want 200 and its 6 pieces", next.StatusCode, body, err)
	}
}

// checkSilentAnswerH2End reads how a cut HTTP/2 answer ends: its stream
// ends with END_STREAM a gap after its piece, and the connection serves
// the next stream.
func checkSilentAnswerH2End(t *testing.T, tlsBase string) {
	t.Helper()
	conn, err := tls.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"),
		&tls.Config{InsecureSkipVerify: true, ServerName: "probe.onbex.co", NextProtos: []string{"h2"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(4 * answerGap))
	_, _ = io.WriteString(conn, http2.ClientPreface)
	fr := http2.NewFramer(conn, conn)
	fr.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	request := func(stream uint32, path string) {
		var block bytes.Buffer
		enc := hpack.NewEncoder(&block)
		for _, f := range [][2]string{{":method", "GET"}, {":scheme", "https"}, {":authority", "probe.onbex.co"}, {":path", path}} {
			_ = enc.WriteField(hpack.HeaderField{Name: f[0], Value: f[1]})
		}
		if err := fr.WriteHeaders(http2.HeadersFrameParam{StreamID: stream, BlockFragment: block.Bytes(), EndStream: true, EndHeaders: true}); err != nil {
			t.Fatal(err)
		}
	}
	// readStream reads frames until stream ends, and returns its data.
	readStream := func(stream uint32) []byte {
		var data []byte
		for {
			f, err := fr.ReadFrame()
			if err != nil {
				t.Fatalf("stream %d: %v after %q", stream, err, data)
			}
			switch f := f.(type) {
			case *http2.SettingsFrame:
				if !f.IsAck() {
					_ = fr.WriteSettingsAck()
				}
			case *http2.DataFrame:
				if f.StreamID == stream {
					data = append(data, f.Data()...)
					if f.StreamEnded() {
						return data
					}
				}
			case *http2.RSTStreamFrame:
				t.Fatalf("stream %d reset with %v after %q, want it ended", f.StreamID, f.ErrCode, data)
			case *http2.GoAwayFrame:
				t.Fatalf("GOAWAY %v after %q, want the stream ended alone", f.ErrCode, data)
			}
		}
	}
	_ = fr.WriteSettings()
	start := time.Now()
	request(1, "/stall?id=h2-end&n=1")
	if data := readStream(1); string(data) != pieces(1) {
		t.Errorf("stream 1 ended with %q, want its piece", data)
	}
	if took := time.Since(start); took < answerGap || took > answerGap+1500*time.Millisecond {
		t.Errorf("the stream ended after %v, want the gap of %v", took, answerGap)
	}
	request(3, "/drip")
	if data := readStream(3); string(data) != pieces(6) {
		t.Errorf("the next stream on the connection ended with %q, want its 6 pieces", data)
	}
}

// edgeUpgrade sends a WebSocket upgrade for path over TLS 1.2 and returns
// the connection once its 101 has come.
func edgeUpgrade(t *testing.T, tlsBase, path string) (*tls.Conn, *recordingConn, *bufio.Reader, time.Time) {
	t.Helper()
	conn, raw := edgeTLS12(t, tlsBase)
	start := time.Now()
	_, _ = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade: %v %v, want 101", resp, err)
	}
	return conn, raw, br, start
}

// checkSilentWebSocketEnds: a WebSocket whose app sends nothing after its
// 101 closes a gap later with a TLS close and no frame, as Render's edge
// ends one, though the client sends every third of a gap; the app's
// connection closes then too.
func checkSilentWebSocketEnds(t *testing.T, tlsBase string, origin *answerGapOrigin) {
	t.Helper()
	id := answerGapID(t)
	conn, raw, br, start := edgeUpgrade(t, tlsBase, "/ws?id="+id)
	go func() {
		for range 6 {
			if _, err := conn.Write([]byte("client")); err != nil {
				return
			}
			time.Sleep(answerGap / 3)
		}
	}()
	got, err := io.ReadAll(br)
	took := time.Since(start)
	if len(got) != 0 || !raw.alerted() {
		t.Errorf("read %q (%v), TLS close %v; want no byte, then a TLS close", got, err, raw.alerted())
	}
	if took < answerGap || took > answerGap+1500*time.Millisecond {
		t.Errorf("the WebSocket closed after %v, want the gap of %v", took, answerGap)
	}
	checkAppEnded(t, origin, id, start, answerGap)
}

// checkSendingWebSocketKept: a WebSocket whose app sends a byte every half
// gap for three gaps is kept.
func checkSendingWebSocketKept(t *testing.T, tlsBase string) {
	t.Helper()
	_, _, br, _ := edgeUpgrade(t, tlsBase, "/wsdrip")
	got := make([]byte, 6)
	if _, err := io.ReadFull(br, got); err != nil || string(got) != "ssssss" {
		t.Errorf("read %q (%v), want every byte the app sent", got, err)
	}
}
