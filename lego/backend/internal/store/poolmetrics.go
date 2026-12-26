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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	poolAcquiredDesc = prometheus.NewDesc("bex_api_db_pool_acquired_connections",
		"Connections of bex-api's control-plane query pool in use now, the agent-session state listener's included.", nil, nil)
	poolIdleDesc = prometheus.NewDesc("bex_api_db_pool_idle_connections",
		"Open connections of bex-api's control-plane query pool that nothing uses now.", nil, nil)
	poolMaxDesc = prometheus.NewDesc("bex_api_db_pool_max_connections",
		"The most connections bex-api's control-plane query pool opens.", nil, nil)
	poolCanceledDesc = prometheus.NewDesc("bex_api_db_pool_canceled_acquires_total",
		"Waits for a control-plane query pool connection that ended with their context, without one.", nil, nil)
	poolWaitDesc = prometheus.NewDesc("bex_api_db_pool_acquire_wait_seconds_total",
		"Seconds callers waited for a control-plane query pool connection because none was idle. Counted only once a caller gets one, so it stays flat while the pool is stuck.", nil, nil)
)

// poolCollector reads the pool once per scrape, so that the series of one
// scrape describe one moment.
type poolCollector struct{ pool *pgxpool.Pool }

// RegisterPoolMetrics registers the bex_api_db_pool_ series of pool.
func RegisterPoolMetrics(registerer prometheus.Registerer, pool *pgxpool.Pool) {
	registerer.MustRegister(poolCollector{pool})
}

// Describe implements prometheus.Collector.
func (c poolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- poolAcquiredDesc
	ch <- poolIdleDesc
	ch <- poolMaxDesc
	ch <- poolCanceledDesc
	ch <- poolWaitDesc
}

// Collect implements prometheus.Collector.
func (c poolCollector) Collect(ch chan<- prometheus.Metric) {
	stat := c.pool.Stat()
	ch <- prometheus.MustNewConstMetric(poolAcquiredDesc, prometheus.GaugeValue, float64(stat.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(poolIdleDesc, prometheus.GaugeValue, float64(stat.IdleConns()))
	ch <- prometheus.MustNewConstMetric(poolMaxDesc, prometheus.GaugeValue, float64(stat.MaxConns()))
	ch <- prometheus.MustNewConstMetric(poolCanceledDesc, prometheus.CounterValue, float64(stat.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolWaitDesc, prometheus.CounterValue, stat.EmptyAcquireWaitTime().Seconds())
}
