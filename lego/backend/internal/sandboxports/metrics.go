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
	"net/http"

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
)

var allResults = []requestResult{resultForwarded, resultNotExposed, resultNotRunning, resultUnavailable, resultNoListener}

// Metrics is the edge's own telemetry, on its internal listener. No sandbox,
// workspace, host or port is ever a label. A nil *Metrics records nothing.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	open     prometheus.Gauge
	endings  prometheus.Counter
}

// NewMetrics builds the edge's registry.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "requests_total",
			Help: "Requests the sandbox-ports edge answered, by result: forwarded to a sandbox, or refused (not_exposed 404, not_running 503, unavailable 503, no_listener 502).",
		}, []string{"result"}),
		open: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "open_requests",
			Help: "Requests and WebSockets the sandbox-ports edge is forwarding now.",
		}),
		endings: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "sandbox_ports", Name: "ended_requests_total",
			Help: "Open requests and WebSockets the edge ended because their port was hidden or their sandbox stopped running.",
		}),
	}
	m.registry.MustRegister(m.requests, m.open, m.endings, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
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

func (m *Metrics) opened() {
	if m != nil {
		m.open.Inc()
	}
}

func (m *Metrics) closed() {
	if m != nil {
		m.open.Dec()
	}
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
