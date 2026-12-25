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

package usage

import (
	"context"
	"log"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Metrics publishes the rollup's own health: when the oldest hour a meter can
// still write but has not began, per coverage source (w6/m334). It is a start
// time, not an age, so an alert on time() minus it keeps ageing when bex-api
// stops publishing.
type Metrics struct {
	oldestUnmetered *prometheus.GaugeVec
	lateWrites      prometheus.Gauge
	oldestSettled   *prometheus.GaugeVec
}

func NewMetrics(registerer prometheus.Registerer) *Metrics {
	m := &Metrics{
		oldestUnmetered: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "usage", Name: "oldest_unmetered_hour_timestamp_seconds",
			Help: "Start, in Unix seconds, of the oldest hour per coverage source that the rollup can still meter but has not; 0 when every hour inside the 48 h catch-up window is metered. An hour past that window is skipped for good.",
		}, []string{"source"}),
	}
	m.lateWrites = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "bex", Subsystem: "usage", Name: "late_write_records",
		Help: "Rows in usage_late_writes: writes the usage_hourly trigger kept off an exported row after they bypassed the Go guards (w2/m1203). It only grows; alert on its increase.",
	})
	m.oldestSettled = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "bex", Subsystem: "usage", Name: "settled_watermark_oldest_timestamp_seconds",
		Help: "Per kind, the oldest settled watermark across workspaces in Unix seconds: every hour before it is settled and may reach Stripe (w2/m1204). 0 when the kind has none. Normally the start of the current hour; it lags while a hole of that kind waits to be metered or the rollup stops.",
	}, []string{"kind"})
	registerer.MustRegister(m.oldestUnmetered, m.lateWrites, m.oldestSettled)
	return m
}

// setOldestSettled sets every watermarked kind, so a kind whose watermarks
// are gone reads 0 rather than its last value.
func (m *Metrics) setOldestSettled(marks []store.UsageSettledWatermark) {
	oldest := map[string]time.Time{}
	for _, w := range marks {
		if current, seen := oldest[w.Kind]; !seen || w.SettledBefore.Before(current) {
			oldest[w.Kind] = w.SettledBefore
		}
	}
	for _, kind := range store.WatermarkedKinds {
		at := 0.0
		if w, ok := oldest[kind]; ok {
			at = float64(w.Unix())
		}
		m.oldestSettled.WithLabelValues(kind).Set(at)
	}
}

// setOldestUnmetered sets every source, so a source whose hole was metered
// reads 0 again rather than keeping its last start.
func (m *Metrics) setOldestUnmetered(oldest map[string]time.Time) {
	for _, source := range store.UsageStreamSources() {
		start := 0.0
		if hole, ok := oldest[source]; ok {
			start = float64(hole.Unix())
		}
		m.oldestUnmetered.WithLabelValues(source).Set(start)
	}
}

// unmeteredReadTimeout bounds the fleet-wide read so a wedged query cannot
// hold the rollup and compaction ticks behind it.
const unmeteredReadTimeout = 30 * time.Second

// publishUnmeteredHours refreshes the unmetered-hour starts. A failed read
// keeps the last values and logs: the alert ages them from time(), so a hole
// already published still pages.
func (s *Service) publishUnmeteredHours(ctx context.Context) {
	if s.Metrics == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, unmeteredReadTimeout)
	defer cancel()
	now := s.Now().UTC()
	if n, err := s.Store.UsageLateWriteRecords(ctx); err != nil {
		log.Printf("usage: read late-write records: %v", err)
	} else {
		s.Metrics.lateWrites.Set(float64(n))
	}
	// Every replica reads the shared table, so each publishes the same values
	// whichever one holds the rollup lock.
	if marks, err := s.Store.UsageSettledWatermarks(ctx); err != nil {
		log.Printf("usage: read settled watermarks: %v", err)
	} else {
		s.Metrics.setOldestSettled(marks)
	}
	oldest, err := s.oldestFillableHoles(ctx, now)
	if err != nil {
		log.Printf("usage: read oldest unmetered hours: %v", err)
		return
	}
	s.Metrics.setOldestUnmetered(oldest)
}

// oldestFillableHoles is, per source, the oldest unmetered hour a meter will
// still write (coverageFrontiers).
func (s *Service) oldestFillableHoles(ctx context.Context, now time.Time) (map[string]time.Time, error) {
	frontiers, err := s.coverageFrontiers(ctx, now)
	if err != nil {
		return nil, err
	}
	oldest := map[string]time.Time{}
	for _, f := range frontiers {
		if f.Window.IsZero() {
			continue
		}
		if current, seen := oldest[f.Source]; !seen || f.Window.Before(current) {
			oldest[f.Source] = f.Window
		}
	}
	return oldest, nil
}
