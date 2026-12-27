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

package objectstorage

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// UsageGaugeInterval is how often the usage gauges are refreshed. The meter
// flushes to usage_hourly every minute (TransferFlushInterval), so a faster read
// would only repeat itself.
const UsageGaugeInterval = time.Minute

// UsageTotals reads the platform's object storage totals. *store.PGStore implements it.
type UsageTotals interface {
	ObjectStorageEgressSince(ctx context.Context, since time.Time) (int64, error)
	ObjectStorageLargestRegionBytes(ctx context.Context) (int64, error)
}

// UsageMonitor publishes the two object storage totals an alert reads from the
// database. Every bex-api replica reads the same rows, so they agree.
//
//   - bex_usage_object_storage_egress_month_bytes, the month-to-date bytes read out
//     of object storage (ADR112 D4). Prometheus keeps only three days, so a month
//     cannot be summed there: the meters in usage_hourly are the source, over the
//     current UTC calendar month.
//   - bex_usage_object_storage_largest_region_cap_ratio, how full the fullest
//     region of any workspace is (ADR112 D8). The quota gate works from readings, so
//     a region can pass its cap by a little; well past it, the gate is not holding.
type UsageMonitor struct {
	egress, fullest prometheus.Gauge
	usage           UsageTotals
	now             func() time.Time
}

// NewUsageMonitor registers the gauges on registerer.
func NewUsageMonitor(registerer prometheus.Registerer, usage UsageTotals) *UsageMonitor {
	m := &UsageMonitor{
		egress: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_egress_month_bytes",
			Help: "Bytes read out of object storage by every workspace since the start of the current UTC month: Render's presigned reads, the S3 surface's streamed reads and public bucket reads together, each workspace by the larger of its egress reading (a presigned URL once, listings) and its billed downloads (each use of a URL). About Wasabi's own egress: over it for what the public gateway served from its cache, under it for a workspace that both lists much and uses URLs again, which is a fair-use ratio against stored volume on a shared account.",
		}),
		fullest: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "usage", Name: "object_storage_largest_region_cap_ratio",
			Help: "The most bytes any workspace stored in one region when the sweep last listed it, as a share of the per-region storage cap: 1 is a region at its cap.",
		}),
		usage: usage,
		now:   time.Now,
	}
	registerer.MustRegister(m.egress, m.fullest)
	return m
}

// publish refreshes the gauges. A failed read keeps its gauge's last value and
// returns the error for the loop to log: an alert would rather read a stale total
// than none.
func (m *UsageMonitor) publish(ctx context.Context) error {
	month, egressErr := m.usage.ObjectStorageEgressSince(ctx, store.MonthStartUTC(m.now()))
	if egressErr == nil {
		m.egress.Set(float64(month))
	}
	stored, storedErr := m.usage.ObjectStorageLargestRegionBytes(ctx)
	if storedErr == nil {
		m.fullest.Set(float64(stored) / float64(MaxWorkspaceBytes))
	}
	return errors.Join(egressErr, storedErr)
}

// Run refreshes the gauges every interval until ctx ends.
func (m *UsageMonitor) Run(ctx context.Context, interval time.Duration) {
	core.Poll(ctx, "object storage usage gauges", interval, m.publish)
}
