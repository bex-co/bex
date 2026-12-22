// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_websocket_egress

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDownstreamCountsFramesButNotHandshake(t *testing.T) {
	server, client := net.Pipe()
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: server, counter: counter, ingress: &atomic.Uint64{}}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, client)
		close(done)
	}()
	handshake := []byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n")
	frame := []byte{0x81, 0x05, 'h', 'e', 'l', 'l', 'o'}
	if _, err := wrapped.Write(append(handshake, frame...)); err != nil {
		t.Fatal(err)
	}
	if got := counter.Load(); got != uint64(len(frame)) {
		t.Fatalf("counter = %d, want frame bytes %d", got, len(frame))
	}
	_ = wrapped.Close()
	_ = client.Close()
	<-done
}

func TestDownstreamCountsFrameWhenHandshakeAlreadyFlushed(t *testing.T) {
	buffer := &recordingConn{}
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: buffer, counter: counter, ingress: &atomic.Uint64{}}
	frame := []byte{0x82, 0x03, 1, 2, 3}
	if _, err := wrapped.Write(frame); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != uint64(len(frame)) || !bytes.Equal(buffer.Bytes(), frame) {
		t.Fatal("frame was not forwarded and counted exactly once")
	}
}

func TestDownstreamDoesNotCountClientReads(t *testing.T) {
	server, client := net.Pipe()
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: server, counter: counter, ingress: &atomic.Uint64{}}
	want := []byte("client-to-server")
	go func() { _, _ = client.Write(want) }()
	got := make([]byte, len(want))
	if _, err := io.ReadFull(wrapped, got); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != 0 || !bytes.Equal(got, want) {
		t.Fatal("client bytes were not forwarded unchanged or were counted")
	}
	_ = wrapped.Close()
	_ = client.Close()
}

func TestDownstreamCountsClientReadsAsIngressOnly(t *testing.T) {
	server, client := net.Pipe()
	egress, ingress := &atomic.Uint64{}, &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: server, counter: egress, ingress: ingress}
	want := []byte("client-to-server")
	go func() { _, _ = client.Write(want) }()
	got := make([]byte, len(want))
	if _, err := io.ReadFull(wrapped, got); err != nil {
		t.Fatal(err)
	}
	if ingress.Load() != uint64(len(want)) {
		t.Fatalf("ingress = %d, want %d — a client-only WebSocket must be visible to the idle check", ingress.Load(), len(want))
	}
	// The egress counter bills; it must stay blind to reads (w1/m161).
	if egress.Load() != 0 {
		t.Fatalf("egress = %d, want 0 — client bytes are not billable egress", egress.Load())
	}
	if !bytes.Equal(got, want) {
		t.Fatal("client bytes were not forwarded unchanged")
	}
	_ = wrapped.Close()
	_ = client.Close()
}

func TestMetricsExposeBothDirections(t *testing.T) {
	body := metricsBody()
	for _, want := range []string{
		"# TYPE bex_websocket_egress_bytes_total counter",
		"# TYPE bex_websocket_ingress_bytes_total counter",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics body missing %q:\n%s", want, body)
		}
	}
}

func TestDownstreamCountsOnlySuccessfullyWrittenBytes(t *testing.T) {
	wantErr := errors.New("short write")
	conn := &shortWriteConn{limit: 3, err: wantErr}
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: conn, counter: counter, ingress: &atomic.Uint64{}, decided: true}
	written, err := wrapped.Write([]byte("abcdef"))
	if written != 3 || !errors.Is(err, wantErr) {
		t.Fatalf("Write = (%d, %v), want (3, %v)", written, err, wantErr)
	}
	if counter.Load() != 3 {
		t.Fatalf("counter = %d, want 3", counter.Load())
	}
}

func TestMiddlewareDoesNotCountOrdinaryHTTPAsWebSocketBytes(t *testing.T) {
	counter := &atomic.Uint64{}
	handler := &middleware{
		next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte("ordinary HTTP"))
		}),
		counter: counter,
		starts:  &atomic.Uint64{},
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if counter.Load() != 0 {
		t.Fatalf("ordinary HTTP counter = %d, want 0", counter.Load())
	}
}

// A request counts as it arrives, before the response it is waiting on: a
// stream that has not finished is still traffic (w4/m164). The response
// writer passes through unwrapped, so streaming interfaces are untouched.
func TestMiddlewareCountsRequestStartBeforeResponse(t *testing.T) {
	starts := &atomic.Uint64{}
	release := make(chan struct{})
	seen := make(chan uint64, 1)
	var unwrapped bool
	handler := &middleware{
		next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			_, unwrapped = writer.(*httptest.ResponseRecorder)
			seen <- starts.Load()
			<-release
		}),
		counter: &atomic.Uint64{},
		starts:  starts,
	}
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "https://example.test/events", nil))
		close(done)
	}()
	if got := <-seen; got != 1 {
		t.Fatalf("starts while the response is open = %d, want 1", got)
	}
	close(release)
	<-done
	if starts.Load() != 1 || !unwrapped {
		t.Fatalf("starts = %d, unwrapped writer = %v; want one count and the original writer", starts.Load(), unwrapped)
	}

	// Plain HTTP and a WebSocket upgrade are inbound requests too.
	handler.next = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodHead, "http://example.test/", nil))
	upgrade := httptest.NewRequest(http.MethodGet, "/", nil)
	upgrade.Header.Set("Upgrade", "websocket")
	handler.ServeHTTP(httptest.NewRecorder(), upgrade)
	if starts.Load() != 3 {
		t.Fatalf("starts = %d after HTTP and an upgrade, want 3", starts.Load())
	}
}

// Each App router counts into its own series, exported per app_id.
func TestRequestStartsArePerApp(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	handlers := map[string]http.Handler{}
	for _, appID := range []string{"srv-starts-a", "srv-starts-b"} {
		handler, err := New(t.Context(), next, &Config{AppID: appID, MetricsAddr: "127.0.0.1:0"}, appID)
		if err != nil {
			t.Fatal(err)
		}
		handlers[appID] = handler
	}
	// Process-wide counters outlive a test run (-count=N): compare deltas.
	a, b := handlers["srv-starts-a"].(*middleware).starts, handlers["srv-starts-b"].(*middleware).starts
	beforeA, beforeB := a.Load(), b.Load()
	for range 2 {
		handlers["srv-starts-a"].ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	if a.Load() != beforeA+2 || b.Load() != beforeB {
		t.Fatalf("starts a=%d b=%d, want a=%d b=%d", a.Load(), b.Load(), beforeA+2, beforeB)
	}
	body := metricsBody()
	for _, want := range []string{
		"# TYPE bex_http_request_starts_total counter",
		fmt.Sprintf("bex_http_request_starts_total{app_id=%q} %d\n", "srv-starts-a", a.Load()),
		fmt.Sprintf("bex_http_request_starts_total{app_id=%q} %d\n", "srv-starts-b", b.Load()),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics body missing %q:\n%s", want, body)
		}
	}
}

func TestMetricsExposeProcessStartForBoundaryResetDetection(t *testing.T) {
	body := metricsBody()
	if !strings.Contains(body, "bex_websocket_meter_process_start_time_seconds ") {
		t.Fatalf("metrics body missing process start: %s", body)
	}
}

// Every protocol a request can upgrade to is metered; a request that names
// none keeps the original writer.
func TestMiddlewareWrapsEveryUpgrade(t *testing.T) {
	wrapped := false
	handler := &middleware{
		next: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			_, wrapped = writer.(*hijackWriter)
		}),
		counter: &atomic.Uint64{},
		starts:  &atomic.Uint64{},
	}
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodConnect, "/", nil))
	if wrapped {
		t.Fatal("a request without an upgrade was wrapped")
	}
	for _, protocol := range []string{"websocket", "WebSocket", "websocket/13", "raw"} {
		wrapped = false
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Upgrade", protocol)
		handler.ServeHTTP(httptest.NewRecorder(), request)
		if !wrapped {
			t.Errorf("an upgrade to %q was not wrapped", protocol)
		}
	}
}

// An app may answer an upgrade request as ordinary HTTP. The proxy behind an
// interpreted writer cannot flush, so the writer does: a stream at once, a
// body of known length after the proxy's interval, and nothing once the
// handler has returned.
func TestDeclinedUpgradeIsFlushedAsTheProxyWould(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, contentLength string
		code                             int
		atOnce, later                    bool
	}{
		{name: "event stream", contentType: "text/event-stream; charset=utf-8", contentLength: "5", code: 200, atOnce: true, later: true},
		{name: "unknown length", contentType: "application/x-ndjson", code: 200, atOnce: true, later: true},
		{name: "known length", contentType: "text/plain", contentLength: "5", code: 200, later: true},
		{name: "no body", code: 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			var writer *hijackWriter
			var atOnce, later bool
			handler := &middleware{
				next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					writer = w.(*hijackWriter)
					flushed := func() bool {
						writer.mu.Lock()
						defer writer.mu.Unlock()
						return recorder.Flushed
					}
					if tc.contentType != "" {
						w.Header().Set("Content-Type", tc.contentType)
					}
					if tc.contentLength != "" {
						w.Header().Set("Content-Length", tc.contentLength)
					}
					w.WriteHeader(tc.code)
					atOnce = flushed()
					time.Sleep(2 * proxyFlushInterval)
					later = flushed()
					if tc.code == http.StatusOK {
						_, _ = w.Write([]byte("hello"))
					}
				}),
				counter: &atomic.Uint64{},
				starts:  &atomic.Uint64{},
			}
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set("Upgrade", "TLS/1.2")
			handler.ServeHTTP(recorder, request)
			if atOnce != tc.atOnce || later != tc.later {
				t.Errorf("flushed at once = %v, after the interval = %v; want %v, %v", atOnce, later, tc.atOnce, tc.later)
			}
			if !writer.done || writer.delayed != nil {
				t.Error("a flush is still pending after the handler returned")
			}
		})
	}
}

func TestFailedHijackDoesNotCount(t *testing.T) {
	counter := &atomic.Uint64{}
	wantErr := errors.New("hijack failed")
	writer := &hijackWriter{
		ResponseWriter: failingHijackWriter{ResponseRecorder: httptest.NewRecorder(), err: wantErr},
		counter:        counter,
	}
	if _, _, err := writer.Hijack(); !errors.Is(err, wantErr) {
		t.Fatalf("Hijack error = %v, want %v", err, wantErr)
	}
	if counter.Load() != 0 {
		t.Fatalf("failed hijack counter = %d, want 0", counter.Load())
	}
}

func TestAbruptCloseLeavesCompleteFrameCountDeterministic(t *testing.T) {
	conn := &recordingConn{}
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: conn, counter: counter, ingress: &atomic.Uint64{}}
	handshake := []byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n")
	frame := []byte{0x82, 0x04, 1, 2, 3, 4}
	if _, err := wrapped.Write(append(handshake, frame...)); err != nil {
		t.Fatal(err)
	}
	if err := wrapped.Close(); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != uint64(len(frame)) {
		t.Fatalf("counter after close = %d, want %d", counter.Load(), len(frame))
	}
}

// TestOversizedHandshakeStaysPerConnection is the codex-security 2026-08 F4
// regression: a 101 response whose header block exceeds maxHandshakeBytes is
// one tenant's backend behaviour. Before the fix that branch stored false into
// the process-global readiness flag — which only sync.Once can set true again
// — permanently zeroing bex_websocket_meter_healthy for the fleet, and left
// the connection in header-buffering mode so its frames were silently
// discarded from the counter.
func TestOversizedHandshakeStaysPerConnection(t *testing.T) {
	// Only New() (once.Do + a successful listen) sets ready in production;
	// establish the healthy baseline the overflow branch must not disturb.
	processState.ready.Store(true)
	defer processState.ready.Store(false)

	conn := &recordingConn{}
	counter := &atomic.Uint64{}
	wrapped := &downstreamConn{Conn: conn, counter: counter, ingress: &atomic.Uint64{}}

	// A header block past the cap with no terminator in sight.
	header := append([]byte("HTTP/1.1 101 Switching Protocols\r\nX-Pad: "), bytes.Repeat([]byte("a"), maxHandshakeBytes)...)
	if _, err := wrapped.Write(header); err != nil {
		t.Fatal(err)
	}

	// The health gauge must be untouched by a per-connection overflow...
	if !processState.ready.Load() {
		t.Fatal("oversized handshake cleared the process-global health gauge")
	}
	// ...and the overflow is surfaced as its own monotonic counter instead.
	if got := processState.handshakeOverflow.Load(); got != 1 {
		t.Fatalf("handshakeOverflow = %d, want 1", got)
	}

	// Subsequent frames on the same connection must still be counted —
	// conservatively attributed rather than silently dropped.
	frame := []byte{0x82, 0x04, 1, 2, 3, 4}
	before := counter.Load()
	if _, err := wrapped.Write(frame); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != before+uint64(len(frame)) {
		t.Fatalf("frame after oversized handshake: counter %d → %d; want +%d — egress must stay metered",
			before, counter.Load(), len(frame))
	}

	// And the buffered prefix itself was counted, not discarded into a
	// forever-growing pending slice.
	if len(wrapped.pending) != 0 {
		t.Fatalf("pending buffer = %d bytes after overflow; want 0", len(wrapped.pending))
	}
	if counter.Load() < uint64(maxHandshakeBytes) {
		t.Fatalf("counter = %d; the oversized header bytes must be counted conservatively, not silently dropped", counter.Load())
	}

	// A second, ordinary connection must be entirely unaffected: it parses its
	// handshake, excludes it, and counts only frames.
	other := &downstreamConn{Conn: &recordingConn{}, counter: counter, ingress: &atomic.Uint64{}}
	handshake := []byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n")
	otherFrame := []byte{0x81, 0x02, 'o', 'k'}
	before = counter.Load()
	if _, err := other.Write(append(handshake, otherFrame...)); err != nil {
		t.Fatal(err)
	}
	if counter.Load() != before+uint64(len(otherFrame)) {
		t.Fatalf("second connection after another's overflow: counter %d → %d; want +%d",
			before, counter.Load(), len(otherFrame))
	}
}

type recordingConn struct{ bytes.Buffer }

func (c *recordingConn) Close() error                       { return nil }
func (c *recordingConn) LocalAddr() net.Addr                { return nil }
func (c *recordingConn) RemoteAddr() net.Addr               { return nil }
func (c *recordingConn) SetDeadline(_ time.Time) error      { return nil }
func (c *recordingConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *recordingConn) SetWriteDeadline(_ time.Time) error { return nil }

type shortWriteConn struct {
	recordingConn
	limit int
	err   error
}

func (c *shortWriteConn) Write(payload []byte) (int, error) {
	_, _ = c.recordingConn.Write(payload[:c.limit])
	return c.limit, c.err
}

type failingHijackWriter struct {
	*httptest.ResponseRecorder
	err error
}

func (w failingHijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, w.err
}

// Billing counts a series that first appears inside an hour from zero
// (w6/133, ADR023 § New series count from zero), so an App's counter must
// appear at zero when its router's middleware is built, and survive Traefik
// rebuilding that middleware on every configuration change: a rebuild that
// replaced or dropped the counter would bring the series back without the
// bytes it had already exported, or carrying an old value.
func TestAppCounterStartsAtZeroAndSurvivesMiddlewareRebuilds(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	const appID = "srv-series-lifetime"
	build := func() *middleware {
		handler, err := New(t.Context(), next, &Config{AppID: appID, MetricsAddr: "127.0.0.1:0"}, appID)
		if err != nil {
			t.Fatal(err)
		}
		return handler.(*middleware)
	}
	first := build()
	// Process-wide counters outlive a test run (-count=N): start from its value.
	start := first.counter.Load()
	line := func(v uint64) string {
		return fmt.Sprintf("bex_websocket_egress_bytes_total{app_id=%q} %d\n", appID, v)
	}
	if body := metricsBody(); !strings.Contains(body, line(start)) {
		t.Fatalf("metrics body missing %q right after the middleware was built:\n%s", line(start), body)
	}
	first.counter.Add(4100)
	rebuilt := build()
	if rebuilt.counter != first.counter {
		t.Fatal("a rebuilt middleware counts into a new counter, so the App's series would restart")
	}
	if body := metricsBody(); !strings.Contains(body, line(start+4100)) || strings.Count(body, fmt.Sprintf("{app_id=%q}", appID)) != 3 {
		t.Fatalf("metrics body after a rebuild, want one egress series at %d:\n%s", start+4100, body)
	}
}
