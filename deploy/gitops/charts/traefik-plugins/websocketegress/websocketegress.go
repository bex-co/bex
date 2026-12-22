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

// Package websocketegress is a Traefik local HTTP middleware. It wraps only
// hijacked downstream connections, so ordinary HTTP response bytes remain in
// Traefik's router counter while an upgraded connection's bytes, WebSocket
// frames or any other protocol's, get their own exact-App counters: server→client bytes (the billable egress meter) and, separately,
// client→server bytes, which exist so the operator's idle check can see a
// connection the client alone is feeding (w1/m161, from w1/102). It also counts
// every request it receives, on arrival: Traefik counts a request only once
// its response ends, so a long first response — a stream — was no activity at
// all until it finished, and a free service slept under it (w4/m164).
package bex_websocket_egress

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMetricsAddr = ":9101"
	maxHandshakeBytes  = 64 * 1024
	maxAppCounters     = 16 * 1024
	// proxyFlushInterval is Traefik's default responseForwarding.flushInterval:
	// how often its proxy flushes a body of known length.
	proxyFlushInterval = 100 * time.Millisecond
)

type Config struct {
	AppID       string `json:"appId,omitempty"`
	MetricsAddr string `json:"metricsAddr,omitempty"`
}

func CreateConfig() *Config { return &Config{MetricsAddr: defaultMetricsAddr} }

var processState = struct {
	once     sync.Once
	ready    atomic.Bool
	count    atomic.Int64
	counters sync.Map // string app id -> *atomic.Uint64, server→client bytes
	// ingress mirrors counters' keys with client→server bytes (w1/m161). Kept in
	// its own map so the egress counter — which bills — keeps its exact meaning.
	ingress sync.Map // string app id -> *atomic.Uint64
	// starts mirrors counters' keys with inbound requests counted on arrival,
	// before the response, for the operator's idle check (w4/m164).
	starts sync.Map // string app id -> *atomic.Uint64
	// handshakeOverflow counts connections whose 101 response header block
	// exceeded maxHandshakeBytes (codex-security 2026-08 F4). It is a
	// monotonic per-connection signal: an oversized header is one tenant's
	// backend behaviour and must never write process-global health state.
	handshakeOverflow atomic.Uint64
	started           int64
}{started: time.Now().Unix()}

type middleware struct {
	next    http.Handler
	appID   string
	counter *atomic.Uint64
	ingress *atomic.Uint64
	starts  *atomic.Uint64
}

func New(_ context.Context, next http.Handler, config *Config, _ string) (http.Handler, error) {
	if config == nil || config.AppID == "" {
		return nil, fmt.Errorf("websocket egress appId is required")
	}
	if strings.ContainsAny(config.AppID, "\n\r\"") {
		return nil, fmt.Errorf("websocket egress appId contains an unsafe metric-label character")
	}
	addr := config.MetricsAddr
	if addr == "" {
		addr = defaultMetricsAddr
	}
	processState.once.Do(func() {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return
		}
		processState.ready.Store(true)
		go serveMetrics(listener)
	})
	value, loaded := processState.counters.LoadOrStore(config.AppID, &atomic.Uint64{})
	if !loaded && processState.count.Add(1) > maxAppCounters {
		processState.counters.CompareAndDelete(config.AppID, value)
		processState.count.Add(-1)
		return nil, fmt.Errorf("websocket egress App counter limit reached")
	}
	// Allocated only past the cap check above, so the App cap bounds every map.
	inbound, _ := processState.ingress.LoadOrStore(config.AppID, &atomic.Uint64{})
	starts, _ := processState.starts.LoadOrStore(config.AppID, &atomic.Uint64{})
	return &middleware{next: next, appID: config.AppID,
		counter: value.(*atomic.Uint64), ingress: inbound.(*atomic.Uint64), starts: starts.(*atomic.Uint64)}, nil
}

func (m *middleware) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	m.starts.Add(1)
	// Traefik answers 101 only to a request that names a protocol, whichever it
	// is, so every connection it can hijack gets the metered writer.
	if request.Header.Get("Upgrade") == "" {
		m.next.ServeHTTP(writer, request)
		return
	}
	wrapped := &hijackWriter{ResponseWriter: writer, rc: http.NewResponseController(writer), counter: m.counter, ingress: m.ingress}
	defer wrapped.stop()
	m.next.ServeHTTP(wrapped, request)
}

// hijackWriter meters the connection an upgrade hijacks. An app may also
// answer the request as ordinary HTTP, and then the writer flushes for the
// proxy: under Traefik's Yaegi interpreter compiled code sees an interpreted
// ResponseWriter with Hijack but without Flush or Unwrap (yaegi
// stdlib/wrapper-composed.go). It follows the proxy's own rules, as
// clientipheaders' originServerWriter does: an event stream or a body of
// unknown length is flushed after the head and every write, any other body
// within proxyFlushInterval of them.
type hijackWriter struct {
	http.ResponseWriter
	rc      *http.ResponseController
	counter *atomic.Uint64
	ingress *atomic.Uint64
	// mu serializes the proxy's writes with the delayed flush's.
	mu      sync.Mutex
	started bool
	stream  bool
	// delayed is the pending flush of a body of known length; done stops it
	// once the handler returns or the connection is hijacked.
	delayed *time.Timer
	done    bool
}

// start runs once, under mu, as the final head is written with code.
func (w *hijackWriter) start(code int) {
	if w.started {
		return
	}
	w.started = true
	// No body follows a 204 or 304, which the proxy does not flush either.
	if code == http.StatusNoContent || code == http.StatusNotModified {
		w.done = true
		return
	}
	header := w.ResponseWriter.Header()
	mediaType, _, _ := mime.ParseMediaType(header.Get("Content-Type"))
	w.stream = header.Get("Content-Length") == "" || mediaType == "text/event-stream"
}

func (w *hijackWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ResponseWriter.WriteHeader(code)
	// An informational answer (100, 103) precedes the real one.
	if code >= 100 && code <= 199 {
		return
	}
	w.start(code)
	w.flushed()
}

func (w *hijackWriter) Write(payload []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.start(http.StatusOK)
	written, err := w.ResponseWriter.Write(payload)
	w.flushed()
	return written, err
}

// flushed flushes a stream at once and schedules the delayed flush of any
// other body, under mu.
func (w *hijackWriter) flushed() {
	switch {
	case w.done:
	case w.stream:
		_ = w.rc.Flush()
	case w.delayed == nil:
		w.delayed = time.AfterFunc(proxyFlushInterval, w.delayedFlush)
	}
}

func (w *hijackWriter) delayedFlush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.delayed = nil
	if !w.done {
		_ = w.rc.Flush()
	}
}

// stop ends the delayed flush: nothing may write to the response once the
// handler has returned or the connection is hijacked.
func (w *hijackWriter) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.done = true
	if w.delayed != nil {
		w.delayed.Stop()
		w.delayed = nil
	}
}

func (w *hijackWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *hijackWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.rc.Flush()
}

func (w *hijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("underlying response writer does not support hijacking")
	}
	w.stop()
	conn, readWriter, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}
	return &downstreamConn{Conn: conn, counter: w.counter, ingress: w.ingress}, readWriter, nil
}

type downstreamConn struct {
	net.Conn
	counter  *atomic.Uint64
	ingress  *atomic.Uint64
	mu       sync.Mutex
	decided  bool
	httpHead bool
	// overflow marks a connection whose response header block exceeded
	// maxHandshakeBytes. Once set, the buffered prefix is dropped and
	// subsequent writes are counted as frame bytes directly: the tenant's
	// egress stays metered (conservatively — header bytes get counted as
	// frames) instead of silently discarded.
	overflow bool
	pending  []byte
}

// CloseRead and CloseWrite preserve half-close support exposed by TCP
// connections through the wrapper. The fallback matches net.Conn's only
// available close operation for transports without half-close support.
func (c *downstreamConn) CloseRead() error {
	if closer, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return closer.CloseRead()
	}
	return c.Conn.Close()
}

func (c *downstreamConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return c.Conn.Close()
}

// Read counts what the client sends on the hijacked connection. The egress
// counter deliberately ignores reads — it meters billable egress — but a
// WebSocket the client alone is feeding is still traffic, and the operator's
// idle check has to see it or a free service sleeps under real use (w1/m161,
// from w1/102). No handshake accounting is needed here: net/http consumed the
// upgrade request before Hijack, so everything read after it is frame bytes.
func (c *downstreamConn) Read(payload []byte) (int, error) {
	read, err := c.Conn.Read(payload)
	if read > 0 {
		c.ingress.Add(uint64(read))
	}
	return read, err
}

func (c *downstreamConn) Write(payload []byte) (int, error) {
	written, err := c.Conn.Write(payload)
	if written > 0 {
		c.account(payload[:written])
	}
	return written, err
}

// account excludes a 101 response header if the reverse proxy emits it on the
// hijacked connection. If net/http flushed the header before Hijack, the first
// bytes are a WebSocket frame and the entire write is counted.
//
// An oversized header block (> maxHandshakeBytes) is a per-connection
// condition, handled per connection (codex-security 2026-08 F4): the buffered
// prefix is dropped, the rest of that connection's writes are counted as frame
// bytes (conservative attribution — the tenant's egress stays metered), and a
// monotonic overflow counter records the anomaly. It must NOT write the
// process-global readiness flag: one tenant choosing strange response headers
// cannot be allowed to zero a fleet-wide health gauge that only sync.Once can
// ever set true again.
func (c *downstreamConn) account(payload []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.overflow {
		// Header parsing is over for this connection; count everything from
		// here on. Includes any header bytes after the drop — deliberately
		// conservative rather than unmetered.
		c.counter.Add(uint64(len(payload)))
		return
	}
	if c.decided && !c.httpHead {
		c.counter.Add(uint64(len(payload)))
		return
	}
	c.pending = append(c.pending, payload...)
	if !c.decided {
		if len(c.pending) < len("HTTP/") {
			return
		}
		c.httpHead = bytes.HasPrefix(c.pending, []byte("HTTP/"))
		c.decided = true
		if !c.httpHead {
			c.counter.Add(uint64(len(c.pending)))
			c.pending = nil
			return
		}
	}
	if len(c.pending) > maxHandshakeBytes {
		// An unbounded/malformed response is not silently treated as frame
		// bytes for the part we could parse, nor allowed to grow the buffer
		// without bound. Count it as egress (fail toward the tenant, not
		// toward silence) and stop header-parsing this connection.
		c.counter.Add(uint64(len(c.pending)))
		c.pending = nil
		c.httpHead = false
		c.overflow = true
		processState.handshakeOverflow.Add(1)
		return
	}
	if end := bytes.Index(c.pending, []byte("\r\n\r\n")); end >= 0 {
		frameStart := end + 4
		c.counter.Add(uint64(len(c.pending) - frameStart))
		c.pending = nil
		c.httpHead = false
	}
}

// serveMetrics uses a tiny bounded HTTP/1 listener instead of net/http.Server.
// Traefik executes local plugins through Yaegi, whose reflection bridge can
// silently drop writes made by a plugin callback passed to net/http.
func serveMetrics(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			processState.ready.Store(false)
			return
		}
		go serveMetricsConnection(conn)
	}
}

func serveMetricsConnection(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(io.LimitReader(conn, 8*1024))
	requestLine, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return
		}
		if line == "\r\n" {
			break
		}
	}
	if !strings.HasPrefix(requestLine, "GET /metrics ") {
		body := "not found\n"
		_, _ = conn.Write([]byte("HTTP/1.1 404 Not Found\r\nContent-Type: text/plain\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body))
		return
	}
	body := metricsBody()
	_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: text/plain; version=0.0.4\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body))
}

func metricsBody() string {
	var body strings.Builder
	body.WriteString("# HELP bex_websocket_egress_bytes_total Bytes written from an App router to public clients on a connection after its upgrade, WebSocket or any other protocol.\n")
	body.WriteString("# TYPE bex_websocket_egress_bytes_total counter\n")
	var appIDs []string
	processState.counters.Range(func(key, _ any) bool {
		appIDs = append(appIDs, key.(string))
		return true
	})
	sort.Strings(appIDs)
	for _, appID := range appIDs {
		value, _ := processState.counters.Load(appID)
		body.WriteString("bex_websocket_egress_bytes_total{app_id=" + strconv.Quote(appID) + "} " + strconv.FormatUint(value.(*atomic.Uint64).Load(), 10) + "\n")
	}
	body.WriteString("# HELP bex_websocket_ingress_bytes_total Bytes read from public clients on an App's connection after its upgrade, WebSocket or any other protocol.\n")
	body.WriteString("# TYPE bex_websocket_ingress_bytes_total counter\n")
	for _, appID := range appIDs {
		var read uint64
		if value, ok := processState.ingress.Load(appID); ok {
			read = value.(*atomic.Uint64).Load()
		}
		body.WriteString("bex_websocket_ingress_bytes_total{app_id=" + strconv.Quote(appID) + "} " + strconv.FormatUint(read, 10) + "\n")
	}
	body.WriteString("# HELP bex_http_request_starts_total Requests an App router received, counted on arrival before the response.\n")
	body.WriteString("# TYPE bex_http_request_starts_total counter\n")
	for _, appID := range appIDs {
		var started uint64
		if value, ok := processState.starts.Load(appID); ok {
			started = value.(*atomic.Uint64).Load()
		}
		body.WriteString("bex_http_request_starts_total{app_id=" + strconv.Quote(appID) + "} " + strconv.FormatUint(started, 10) + "\n")
	}
	body.WriteString("# HELP bex_websocket_meter_healthy 1 when the per-router hijack wrapper and metrics listener are healthy.\n")
	body.WriteString("# TYPE bex_websocket_meter_healthy gauge\n")
	healthy := 0
	if processState.ready.Load() {
		healthy = 1
	}
	body.WriteString("bex_websocket_meter_healthy " + strconv.Itoa(healthy) + "\n")
	body.WriteString("# HELP bex_websocket_meter_handshake_overflow_total Connections whose 101 response header block exceeded the handshake buffer and switched to conservative whole-write counting.\n")
	body.WriteString("# TYPE bex_websocket_meter_handshake_overflow_total counter\n")
	body.WriteString("bex_websocket_meter_handshake_overflow_total " + strconv.FormatUint(processState.handshakeOverflow.Load(), 10) + "\n")
	body.WriteString("# HELP bex_websocket_meter_process_start_time_seconds Unix time when this process-local WebSocket counter started.\n")
	body.WriteString("# TYPE bex_websocket_meter_process_start_time_seconds gauge\n")
	body.WriteString("bex_websocket_meter_process_start_time_seconds " + strconv.FormatInt(processState.started, 10) + "\n")
	return body.String()
}
