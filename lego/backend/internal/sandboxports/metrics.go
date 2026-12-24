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

package sandboxports

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// requestResult is what a request ended in: the closed label of
// bex_sandbox_ports_requests_total.
type requestResult string

const (
	resultForwarded   requestResult = "forwarded"
	resultNotExposed  requestResult = "not_exposed"
	resultNotRunning  requestResult = "not_running"
	resultUnavailable requestResult = "unavailable"
	resultNoListener  requestResult = "no_listener"
	// resultHeld is an operator's hold on the sandbox's or its workspace's
	// public URLs (w22/m938); resultOverCapacity the replica's ceiling on
	// open requests (w22/m938).
	resultHeld         requestResult = "held"
	resultOverCapacity requestResult = "over_capacity"
	// resultWakeTimeout is a request held for a waking sandbox past the hold's
	// bound (w8-routine/m990): 502 when the sandbox runs and nothing listens,
	// 503 when it still does not run. A held request that is forwarded counts
	// as forwarded.
	resultWakeTimeout requestResult = "wake_timeout"
)

var allResults = []requestResult{resultForwarded, resultNotExposed, resultNotRunning, resultUnavailable, resultNoListener, resultHeld, resultOverCapacity, resultWakeTimeout}

// The direction label of bex_sandbox_ports_bytes_total: out is what the
// sandbox served to the visitor, in what the visitor sent it.
const (
	directionOut = "out"
	directionIn  = "in"
)

// Metrics is the edge's own telemetry, on its internal listener. No sandbox,
// host or port is ever a label; the bytes and open requests carry the
// workspace's sandbox namespace (w22/m938), the egress meter's label for the
// same workspace, so one series per workspace that served a URL. A nil
// *Metrics records nothing.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	open     *prometheus.GaugeVec
	limit    prometheus.Gauge
	bytes    *prometheus.CounterVec
	endings  prometheus.Counter
	waits    prometheus.Histogram
}

// NewMetrics builds the edge's registry.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "requests_total",
			Help: "Requests the sandbox-ports edge answered, by result: forwarded to a sandbox, or refused (not_exposed 404, not_running 503, unavailable 503, no_listener 502, held 503 for an operator's hold, over_capacity 503 past the replica's ceiling on open requests, wake_timeout 502 or 503 for a request held past the bound while its sandbox woke).",
		}, []string{"result"}),
		open: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "open_requests",
			Help: "Requests and WebSockets the sandbox-ports edge is forwarding now, by the workspace's sandbox namespace.",
		}, []string{"namespace"}),
		limit: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "open_requests_limit",
			Help: "The replica's ceiling on open requests (BEX_SANDBOX_PORTS_MAX_OPEN); past it the edge answers 503 with Retry-After.",
		}),
		bytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "bytes_total",
			Help: "Bytes carried through public sandbox URLs, by the workspace's sandbox namespace and direction: out is what the sandbox served (response bodies and WebSocket frames), in what visitors sent it. The egress meter cannot see these (the edge is a pod), so out feeds SandboxWorkspaceEgressHigh.",
		}, []string{"namespace", "direction"}),
		endings: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "ended_requests_total",
			Help: "Open requests and WebSockets the edge ended because their port was hidden, their sandbox stopped running or an operator held its URLs.",
		}),
	}
	m.waits = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: "bex", Subsystem: "sandbox_ports", Name: "wake_wait_seconds",
		Help:    "How long the edge held a request to a suspending, suspended or resuming sandbox before it forwarded or answered it, whatever it ended in.",
		Buckets: []float64{0.5, 1, 2, 5, 10, 15, 20, 30},
	})
	m.registry.MustRegister(m.requests, m.open, m.limit, m.bytes, m.endings, m.waits, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	// Every label value exists from the start, so a rate over a quiet series
	// is 0, not absent.
	for _, r := range allResults {
		m.requests.WithLabelValues(string(r))
	}
	return m
}

func (m *Metrics) answered(r requestResult) {
	if m != nil {
		m.requests.WithLabelValues(string(r)).Inc()
	}
}

func (m *Metrics) forwarded() { m.answered(resultForwarded) }

// waited records one request's hold for a waking sandbox.
func (m *Metrics) waited(d time.Duration) {
	if m != nil {
		m.waits.Observe(d.Seconds())
	}
}

func (m *Metrics) setLimit(n int) {
	if m != nil {
		m.limit.Set(float64(n))
	}
}

// workspace is one workspace's series, looked up once per forwarded request.
func (m *Metrics) workspace(namespace string) *workspaceMeter {
	if m == nil {
		return nil
	}
	return &workspaceMeter{
		out:  m.bytes.WithLabelValues(namespace, directionOut),
		in:   m.bytes.WithLabelValues(namespace, directionIn),
		open: m.open.WithLabelValues(namespace),
	}
}

// workspaceMeter counts one workspace's forwarded requests and bytes. A nil
// *workspaceMeter counts nothing.
type workspaceMeter struct {
	out, in prometheus.Counter
	open    prometheus.Gauge
}

func (w *workspaceMeter) opened() {
	if w != nil {
		w.open.Inc()
	}
}

func (w *workspaceMeter) closed() {
	if w != nil {
		w.open.Dec()
	}
}

func (w *workspaceMeter) served(n int) {
	if w != nil && n > 0 {
		w.out.Add(float64(n))
	}
}

func (w *workspaceMeter) received(n int) {
	if w != nil && n > 0 {
		w.in.Add(float64(n))
	}
}

// meteredWriter counts a response's body as served. A WebSocket's frames go
// through the connection Hijack hands the reverse proxy, which counts both
// ways; the 101's own header lines are not counted, as no header is.
type meteredWriter struct {
	http.ResponseWriter
	m *workspaceMeter
}

func (w *meteredWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.m.served(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the server's writer for Flush
// and deadlines.
func (w *meteredWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *meteredWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, brw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, err
	}
	return &meteredConn{Conn: conn, m: w.m}, brw, nil
}

// meteredConn is a hijacked visitor connection: what the sandbox writes to it
// is served, what the visitor sends through it received.
type meteredConn struct {
	net.Conn
	m *workspaceMeter
}

func (c *meteredConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.m.received(n)
	return n, err
}

func (c *meteredConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.m.served(n)
	return n, err
}

// errNoCloseWrite ends the reverse proxy's copy as its own errCopyDone does
// when the connection cannot half-close.
var errNoCloseWrite = errors.New("sandbox-ports: connection cannot half-close")

// CloseWrite keeps the half-close the reverse proxy sends when the sandbox
// ends its side of a WebSocket.
func (c *meteredConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errNoCloseWrite
}

// meteredBody counts a request's body as received.
type meteredBody struct {
	io.ReadCloser
	m *workspaceMeter
}

func (b meteredBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.m.received(n)
	return n, err
}

func (m *Metrics) ended(n int) {
	if m != nil && n > 0 {
		m.endings.Add(float64(n))
	}
}

// InternalHandler is the edge's probe and metrics listener: /healthz answers
// 200 once the process is up, /readyz 200 until the edge starts draining, and
// /metrics the registry.
func InternalHandler(m *Metrics, ready *serve.Readiness) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("GET /readyz", ready.Handler())
	mux.Handle("GET /metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{}))
	return mux
}
