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
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// hijackableWriter hands over conn as net/http does: with a buffered writer
// bound to the connection itself.
type hijackableWriter struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

func (w hijackableWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, bufio.NewReadWriter(bufio.NewReader(w.conn), bufio.NewWriter(w.conn)), nil
}

// The proxy writes the 101 head through Hijack's buffered writer and the
// payload to the connection. Only the payload counts, every byte of it.
func TestHijackCountsExactlyWhatFollowsTheHead(t *testing.T) {
	const head = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n"
	for _, writes := range [][]string{
		{"\x81\x05hello"},
		{"a"},
		{"HTTP"},
		{"HTTP/1.1 200 OK\r\n\r\nok"},
		{"HTTP/1.1 ", "no end of head"},
		{head},
	} {
		conn, counter := &recordingConn{}, &atomic.Uint64{}
		writer := &hijackWriter{ResponseWriter: hijackableWriter{httptest.NewRecorder(), conn}, counter: counter, ingress: &atomic.Uint64{}}
		wrapped, buffered, err := writer.Hijack()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = buffered.WriteString(head)
		if err := buffered.Flush(); err != nil {
			t.Fatal(err)
		}
		for _, payload := range writes {
			if _, err := wrapped.Write([]byte(payload)); err != nil {
				t.Fatal(err)
			}
		}
		payload := strings.Join(writes, "")
		if got := counter.Load(); got != uint64(len(payload)) {
			t.Errorf("payload %q: counter = %d, want %d", payload, got, len(payload))
		}
		if got := conn.String(); got != head+payload {
			t.Errorf("payload %q: the client received %q", payload, got)
		}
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
	body := metricsBody(false)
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
	wrapped := &downstreamConn{Conn: conn, counter: counter, ingress: &atomic.Uint64{}}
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
	body := metricsBody(false)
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
	body := metricsBody(false)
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
	if body := metricsBody(false); !strings.Contains(body, line(start)) {
		t.Fatalf("metrics body missing %q right after the middleware was built:\n%s", line(start), body)
	}
	first.counter.Add(4100)
	rebuilt := build()
	if rebuilt.counter != first.counter {
		t.Fatal("a rebuilt middleware counts into a new counter, so the App's series would restart")
	}
	if body := metricsBody(false); !strings.Contains(body, line(start+4100)) || strings.Count(body, fmt.Sprintf("{app_id=%q}", appID)) != 3 {
		t.Fatalf("metrics body after a rebuild, want one egress series at %d:\n%s", start+4100, body)
	}
}

// The meter keeps counters for maxAppCounters Apps, and a route never depends
// on having its own: every App past them is served alike, HTTP and upgraded
// connections, counts into the shared overflow counters, adds no series, and
// shows in the overflow gauge once, however often Traefik rebuilds its
// middleware. An App that has counters keeps them.
func TestAppsPastTheCounterLimitAreServed(t *testing.T) {
	// Counters outlive a test run (-count=N), so each run names its own Apps.
	run := time.Now().UnixNano()
	app := func(i int) string { return fmt.Sprintf("srv-limit-%d-%d", run, i) }
	meterRoomFor(t, 3)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" {
			_, _ = io.WriteString(w, "ok")
			return
		}
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = buffered.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: raw\r\nConnection: Upgrade\r\n\r\n")
		_ = buffered.Flush()
		sent := make([]byte, len("hello"))
		if _, err := io.ReadFull(buffered, sent); err != nil {
			t.Error(err)
			return
		}
		_, _ = conn.Write(append(sent, " back"...))
	})
	build := func(i int) *middleware {
		t.Helper()
		handler, err := New(t.Context(), next, &Config{AppID: app(i), MetricsAddr: "127.0.0.1:0"}, app(i))
		if err != nil {
			t.Fatalf("App %d got no handler, so its route would not exist: %v", i, err)
		}
		return handler.(*middleware)
	}
	overflowing := func(want int) {
		t.Helper()
		body := metricsBody(false)
		if !strings.Contains(body, "# TYPE bex_websocket_meter_overflow_apps gauge\n") ||
			!strings.Contains(body, fmt.Sprintf("\nbex_websocket_meter_overflow_apps %d\n", want)) {
			t.Fatalf("want bex_websocket_meter_overflow_apps %d:\n%s", want, body)
		}
	}

	first := build(1)
	build(2)
	build(3)
	overflowing(0)
	for i := 4; i <= 5; i++ {
		handler := build(i)
		server := httptest.NewServer(handler)
		defer server.Close()
		response, err := http.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK || string(answer) != "ok" {
			t.Errorf("App %d answered %d %q over HTTP, want 200 ok", i, response.StatusCode, answer)
		}
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: app\r\nConnection: Upgrade\r\nUpgrade: raw\r\n\r\nhello")
		answer, _ = io.ReadAll(conn)
		_ = conn.Close()
		if got := string(answer); !strings.HasPrefix(got, "HTTP/1.1 101 ") || !strings.HasSuffix(got, "\r\n\r\nhello back") {
			t.Errorf("App %d answered %q on an upgraded connection", i, got)
		}
		overflowing(i - 3)
		if rebuilt := build(i); rebuilt.counter != handler.counter {
			t.Errorf("App %d counts into new counters after a rebuild", i)
		}
		overflowing(i - 3)
		if strings.Contains(metricsBody(false), app(i)) {
			t.Errorf("App %d has a series past the limit", i)
		}
	}
	if fourth, fifth := build(4), build(5); fourth.counter != fifth.counter || fourth.ingress != fifth.ingress || fourth.starts != fifth.starts {
		t.Error("Apps past the limit do not share their counters")
	}
	if again := build(1); again.counter != first.counter || again.ingress != first.ingress || again.starts != first.starts {
		t.Error("an App that has counters lost them once the meter was full")
	}
	if strings.Count(metricsBody(false), app(1)) != 3 {
		t.Error("an App that has counters lost its series once the meter was full")
	}
}

// The ids behind the overflow gauge are bounded too: past maxOverflowApps the
// gauge stays there, and Apps are still served.
func TestOverflowGaugeIsBounded(t *testing.T) {
	meterRoomFor(t, 0)
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for i := range maxOverflowApps + 10 {
		appID := fmt.Sprintf("srv-overflow-%d", i)
		if _, err := New(t.Context(), next, &Config{AppID: appID, MetricsAddr: "127.0.0.1:0"}, appID); err != nil {
			t.Fatal(err)
		}
	}
	if want := fmt.Sprintf("\nbex_websocket_meter_overflow_apps %d\n", maxOverflowApps); !strings.Contains(metricsBody(false), want) {
		t.Fatalf("metrics body missing %q", want)
	}
}

// meterRoomFor leaves the meter room for n more Apps until the test ends.
func meterRoomFor(t *testing.T, n int) {
	t.Helper()
	processState.mu.Lock()
	defer processState.mu.Unlock()
	limit := maxAppCounters
	maxAppCounters = processState.apps + n
	t.Cleanup(func() {
		processState.mu.Lock()
		defer processState.mu.Unlock()
		maxAppCounters = limit
		clear(processState.overflowApps)
	})
}

// A draining edge pod's WebSocket bytes reach a reader only through a scrape
// after bex's Traefik build has drained (traefik-patches/0012, w37/064): a
// scrape reports bex_websocket_meter_drained 1 only once the build has
// written the drained file since this process started, and only such a
// scrape, once answered, writes the scraped file the build waits for before
// it exits.
func TestScrapeReportsTheDrainAndAnswersIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drained")
	scraped := path + drainedScrapedSuffix
	defer func(file string) { processState.drainedFile = file }(processState.drainedFile)
	scrape := func() string {
		server, client := net.Pipe()
		go serveMetricsConnection(server)
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.WriteString(client, "GET /metrics HTTP/1.1\r\nHost: test\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		answer, err := io.ReadAll(client)
		if err != nil {
			t.Fatal(err)
		}
		_ = client.Close()
		return string(answer)
	}
	// answered waits a moment for the scraped file, which the meter writes
	// just after it closed the scrape's connection.
	answered := func() bool {
		for range 20 {
			if _, err := os.Stat(scraped); err == nil {
				return true
			}
			time.Sleep(10 * time.Millisecond)
		}
		return false
	}
	check := func(name, want string, wantAnswered bool) {
		t.Helper()
		if body := scrape(); !strings.Contains(body, "\nbex_websocket_meter_drained "+want+"\n") ||
			!strings.Contains(body, "# TYPE bex_websocket_meter_drained gauge\n") {
			t.Fatalf("%s: want bex_websocket_meter_drained %s:\n%s", name, want, body)
		}
		if got := answered(); got != wantAnswered {
			t.Fatalf("%s: scraped file written %v, want %v", name, got, wantAnswered)
		}
	}

	processState.drainedFile = ""
	check("no drained file named", "0", false)

	processState.drainedFile = path
	check("Traefik serving", "0", false)

	if err := os.WriteFile(path, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	earlier := processState.started.Add(-time.Minute)
	if err := os.Chtimes(path, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	check("a file an earlier container left", "0", false)

	now := time.Now()
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	check("Traefik drained", "1", true)
}
