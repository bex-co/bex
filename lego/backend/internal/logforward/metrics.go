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

package logforward

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics are the forwarder's delivery health (ADR129 D9). Labels are bounded
// reasons, never a workspace: per-workspace detail would exceed ADR010's
// series budget, so it is logged instead.
type Metrics struct {
	sent         prometheus.Counter
	droppedTotal *prometheus.CounterVec
	failures     *prometheus.CounterVec
	refusals     *prometheus.CounterVec
	pollErrors   *prometheus.CounterVec
	unrouted     prometheus.Counter
}

// NewMetrics registers the forwarder's counters on reg (nil registers none).
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		sent: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bex_log_forwarder_lines_sent_total", Help: "Log lines written to a destination."}),
		droppedTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_log_forwarder_lines_dropped_total", Help: "Log lines dropped before delivery, by reason (overflow, write, closed, rejected)."}, []string{"reason"}),
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_log_forwarder_send_failures_total", Help: "Failed dials and writes, by reason."}, []string{"reason"}),
		refusals: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_log_forwarder_https_refusals_total", Help: "Non-2xx answers of an HTTPS intake, by provider and status class (auth, payload, rate_limited, server)."}, []string{"provider", "status_class"}),
		pollErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "bex_log_forwarder_source_errors_total", Help: "Failed reads of Loki, the settings, the tokens or the resource directory, by source."}, []string{"source"}),
		unrouted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "bex_log_forwarder_lines_unrouted_total", Help: "Loki lines whose resource the directory does not know, so no setting applies."}),
	}
	if reg != nil {
		reg.MustRegister(m.sent, m.droppedTotal, m.failures, m.refusals, m.pollErrors, m.unrouted)
	}
	return m
}

func (m *Metrics) sentLine() {
	if m != nil {
		m.sent.Inc()
	}
}

func (m *Metrics) dropped(reason string) {
	if m != nil {
		m.droppedTotal.WithLabelValues(reason).Inc()
	}
}

func (m *Metrics) failure(reason string) {
	if m != nil {
		m.failures.WithLabelValues(reason).Inc()
	}
}

func (m *Metrics) httpRefusal(provider, class string) {
	if m != nil {
		m.refusals.WithLabelValues(provider, class).Inc()
	}
}

func (m *Metrics) sourceError(source string) {
	if m != nil {
		m.pollErrors.WithLabelValues(source).Inc()
	}
}

func (m *Metrics) unroutedLine() {
	if m != nil {
		m.unrouted.Inc()
	}
}

// RegisterGauges exposes the destination count, how many failed their last
// dial or write, and the age of the oldest buffered line, read from f at scrape
// time.
func RegisterGauges(reg prometheus.Registerer, f func() (destinations, failing int, oldest time.Duration)) {
	reg.MustRegister(
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "bex_log_forwarder_destinations", Help: "Destinations the forwarder holds a sender for."},
			func() float64 { n, _, _ := f(); return float64(n) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "bex_log_forwarder_destinations_failing", Help: "Destinations whose last dial or write failed."},
			func() float64 { _, n, _ := f(); return float64(n) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "bex_log_forwarder_oldest_buffered_age_seconds", Help: "Age of the oldest line waiting for a destination, over all destinations."},
			func() float64 { _, _, age := f(); return age.Seconds() }),
	)
}
