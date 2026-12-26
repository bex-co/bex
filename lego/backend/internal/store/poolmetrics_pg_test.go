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

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// What BexApiDatabasePoolExhausted reads: a full pool shows as acquired at the
// maximum, and a caller that gave up waiting as a canceled acquire.
func TestPoolMetricsShowAFullPoolAndTheAcquireItFailed(t *testing.T) {
	const size = 2
	st, ctx := newPoolTestStore(t, size)
	registry := prometheus.NewRegistry()
	RegisterPoolMetrics(registry, st.Pool)
	scrape := func() map[string]float64 {
		t.Helper()
		families, err := registry.Gather()
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]float64{}
		for _, family := range families {
			m := family.GetMetric()[0]
			values[family.GetName()] = m.GetGauge().GetValue() + m.GetCounter().GetValue()
		}
		return values
	}
	want := func(when string, values, wanted map[string]float64) {
		t.Helper()
		for name, n := range wanted {
			if got, ok := values["bex_api_db_pool_"+name]; !ok || got != n {
				t.Errorf("%s: %s = %v (exported: %v), want %v", when, name, got, ok, n)
			}
		}
	}

	var conns []*pgxpool.Conn
	for range size {
		conn, err := st.Pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(conn.Release) // before the pool closes, which waits for it
		conns = append(conns, conn)
	}
	full := scrape()
	want("full", full, map[string]float64{
		"acquired_connections": size, "idle_connections": 0, "max_connections": size,
	})

	waiting, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := st.Pool.Acquire(waiting); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("an acquire from a full pool: %v, want its deadline", err)
	}
	want("after an acquire timed out", scrape(), map[string]float64{
		"acquired_connections":    size,
		"canceled_acquires_total": full["bex_api_db_pool_canceled_acquires_total"] + 1,
		// The failed wait is not in it, so an alert cannot read it.
		"acquire_wait_seconds_total": full["bex_api_db_pool_acquire_wait_seconds_total"],
	})

	for _, conn := range conns {
		conn.Release()
	}
	want("released", scrape(), map[string]float64{
		"acquired_connections": 0, "idle_connections": size, "max_connections": size,
	})
}
