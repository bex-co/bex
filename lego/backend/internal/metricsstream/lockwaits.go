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

package metricsstream

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/metrics"
)

// lockWaitLag holds the end of each read back from now, so a log line Loki
// ingests a moment late is still inside a window read later.
const lockWaitLag = 30 * time.Second

// lockTotals accumulates, per Postgres cluster, the slow lock waits counted
// since the exporter started: Render's render.postgres.slow.lock.count and
// .time are cumulative sums, and bex has no Prometheus counter for them, only
// the log_lock_waits lines the Lock-Delayed Queries graph counts in Loki
// (metrics.NewLokiLockWaitsSource, ADR129 D13).
type lockTotals struct {
	mu sync.Mutex
	by map[string]*lockCluster // namespace/cluster
}

type lockCluster struct {
	through     time.Time          // the end of the last window counted
	count, secs map[string]float64 // by pod
}

// withSlowLocks adds the two slow-lock series to each instance of a Postgres
// resource Prometheus reported, zero until the instance's first slow wait. A
// failed Loki read adds nothing and counts nothing, so the next read covers
// the same window again.
func (e *Exporter) withSlowLocks(ctx context.Context, namespace string, target Datastore, resources []Resource) []Resource {
	if e.LockWaits == nil || target.Cluster == "" || len(resources) == 0 {
		return resources
	}
	count, secs, ok := e.locks.advance(ctx, e.LockWaits, namespace, target.Cluster, e.startedAt, e.now())
	if !ok {
		return resources
	}
	for i, r := range resources {
		pod := ""
		for _, a := range r.Attrs {
			if a.Key == "service.instance.id" {
				pod = a.Value
			}
		}
		if !strings.HasPrefix(pod, target.Cluster+"-") {
			continue // the service's own disk and limit series
		}
		resources[i].Metrics = append(r.Metrics,
			Metric{Name: "render.postgres.slow.lock.count", Unit: "{lock}", Cumulative: true, Points: []Point{{Value: count[pod]}}},
			Metric{Name: "render.postgres.slow.lock.time", Unit: "s", Cumulative: true, Points: []Point{{Value: secs[pod]}}})
	}
	return resources
}

// advance counts the waits Loki holds for a cluster between the end of the
// last window (or startedAt) and now less lockWaitLag, and returns the running
// totals by pod.
func (l *lockTotals) advance(ctx context.Context, src metrics.LockWaitsSource, namespace, cluster string, startedAt, now time.Time) (count, secs map[string]float64, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := namespace + "/" + cluster
	if l.by == nil {
		l.by = map[string]*lockCluster{}
	}
	c := l.by[key]
	if c == nil {
		c = &lockCluster{through: startedAt, count: map[string]float64{}, secs: map[string]float64{}}
		l.by[key] = c
	}
	end := now.Add(-lockWaitLag)
	if !end.After(c.through) {
		return c.count, c.secs, true
	}
	// One bucket spans the window: the sum of every point is the window's total.
	window := end.Sub(c.through)
	req := metrics.LockWaitsRequest{Namespace: namespace, Database: cluster, Start: c.through.Add(time.Nanosecond), End: end, Resolution: window.Round(time.Second) + time.Second}
	read := func(metric string) (map[string]float64, bool) {
		req.Metric = metric
		series, err := src(ctx, req)
		if err != nil {
			log.Printf("metrics-exporter: slow locks of %s: %v", cluster, err)
			return nil, false
		}
		by := map[string]float64{}
		for _, s := range series {
			for _, p := range s.Points {
				by[s.Labels["instance"]] += p.Value
			}
		}
		return by, true
	}
	n, okN := read(metrics.MetricLockDelayedQueries)
	s, okS := read(metrics.MetricLockDelayedSeconds)
	if !okN || !okS {
		return nil, nil, false
	}
	for pod, v := range n {
		c.count[pod] += v
	}
	for pod, v := range s {
		c.secs[pod] += v
	}
	c.through = end
	return c.count, c.secs, true
}
