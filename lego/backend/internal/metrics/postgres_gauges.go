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

package metrics

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const (
	MetricDatabaseSize                       = "database_size"
	MetricDatabaseIndexesSize                = "database_indexes_size"
	MetricDatabaseTransactionExhaustion      = "database_transaction_exhaustion"
	MetricDatabaseTransactionExhaustionLimit = "database_transaction_exhaustion_limit"
	MetricDatabaseReplicationSlotActive      = "database_replication_slot_active"
	MetricDatabaseReplicationSlotLag         = "database_replication_slot_lag"
	MetricDatabaseReplicationSlotRetainedWAL = "database_replication_slot_retained_wal"
	MetricDatabaseLoad                       = "database_load"

	LabelDatabaseName  = "databaseName"
	LabelSlotName      = "slotName"
	LabelWaitEventType = "waitEventType"
	LabelWaitEvent     = "waitEvent"
	postgresXIDScale   = 2_000_000_000
	unitUnitless       = "unitless"
)

// PostgresGaugeRequest identifies one CNPG cluster and the gauge to read.
type PostgresGaugeRequest struct {
	Namespace   string
	Cluster     string
	ReadReplica bool
	Metric      string
	Start, End  time.Time
	Resolution  time.Duration
}

type PostgresGaugeSource func(context.Context, PostgresGaugeRequest) ([]MetricSeries, error)

func isPostgresGaugeMetric(metric string) bool {
	return metric == MetricDatabaseSize || metric == MetricDatabaseIndexesSize || unlabeledPostgresGauge(metric)
}

// unlabeledPostgresGauge reports whether metric's series name no resource, as
// Render's document gives them: one series for transaction ID exhaustion and
// its limit, one per slot or wait event. Render's document asks for one
// Postgres at a time on these, since several give series nothing tells apart.
func unlabeledPostgresGauge(metric string) bool {
	switch metric {
	case MetricDatabaseTransactionExhaustion, MetricDatabaseTransactionExhaustionLimit, MetricDatabaseLoad:
		return true
	default:
		return isPostgresSlotMetric(metric)
	}
}

func isPostgresSlotMetric(metric string) bool {
	switch metric {
	case MetricDatabaseReplicationSlotActive, MetricDatabaseReplicationSlotLag, MetricDatabaseReplicationSlotRetainedWAL:
		return true
	default:
		return false
	}
}

// NewPrometheusPostgresGaugeSource reads CNPG's database, settings, slot and load gauges.
func NewPrometheusPostgresGaugeSource(base string, hc *http.Client) PostgresGaugeSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req PostgresGaugeRequest) ([]MetricSeries, error) {
		if req.Metric == MetricDatabaseLoad {
			return readPromPostgresLoad(ctx, hc, base, req)
		}
		query, unit, err := promPostgresGaugeQuery(req)
		if err != nil {
			return nil, err
		}
		series, err := promQueryRange(ctx, hc, base, query, req.Start, req.End, stepSeconds(req.Resolution))
		if err != nil {
			return nil, err
		}
		for i := range series {
			series[i].Unit = unit
			switch {
			case req.Metric == MetricDatabaseSize || req.Metric == MetricDatabaseIndexesSize:
				series[i].Labels = map[string]string{LabelDatabaseName: series[i].Labels["datname"]}
			case isPostgresSlotMetric(req.Metric):
				series[i].Labels = map[string]string{LabelSlotName: series[i].Labels["slot_name"]}
			default:
				series[i].Labels = nil
			}
		}
		return series, nil
	}
}

func promPostgresGaugeQuery(req PostgresGaugeRequest) (query, unit string, err error) {
	cluster := fmt.Sprintf(`namespace=%q,cnpg_io_cluster=%q`, req.Namespace, req.Cluster)
	// A primary and its HA standby share a cluster. A read replica has its own
	// one-pod cluster and remains in recovery while serving reads.
	primary := ""
	if !req.ReadReplica {
		primary = fmt.Sprintf(` and on (namespace,pod) (cnpg_pg_replication_in_recovery{%s} == 0)`, cluster)
	}
	switch req.Metric {
	case MetricDatabaseSize:
		return promPostgresSizeQuery("cnpg_pg_database_size_bytes", cluster, primary), unitBytes, nil
	case MetricDatabaseIndexesSize:
		return promPostgresSizeQuery("cnpg_bex_database_indexes_size_bytes", cluster, primary), unitBytes, nil
	case MetricDatabaseTransactionExhaustion:
		return fmt.Sprintf(`floor(max(cnpg_pg_database_xid_age{%s}%s) * 100 / %d)`, cluster, primary, postgresXIDScale), unitUnitless, nil
	case MetricDatabaseTransactionExhaustionLimit:
		return fmt.Sprintf(`max(cnpg_pg_settings_setting{%s,name="autovacuum_freeze_max_age"}%s) * 100 / %d`, cluster, primary, postgresXIDScale), unitUnitless, nil
	case MetricDatabaseReplicationSlotActive:
		return promPostgresSlotQuery("active", cluster, primary), unitUnitless, nil
	case MetricDatabaseReplicationSlotLag:
		return promPostgresSlotQuery("lag_bytes", cluster, primary), unitBytes, nil
	case MetricDatabaseReplicationSlotRetainedWAL:
		return promPostgresSlotQuery("retained_wal_bytes", cluster, primary), unitBytes, nil
	case MetricDatabaseLoad:
		return promPostgresLoadQuery(req, cluster), unitUnitless, nil
	default:
		return "", "", fmt.Errorf("%w: unknown Postgres gauge", core.ErrBadRequest)
	}
}

func promPostgresSizeQuery(gauge, cluster, primary string) string {
	return fmt.Sprintf(`max by (datname) (%s{%s,datname!="",datname!~"postgres|template0|template1"}%s)`, gauge, cluster, primary)
}

// promSlotMatcher selects the logical slots Render reports, for the slot
// endpoints and charts and the metrics stream alike. It leaves out the slot a
// subscription creates to copy each table's first data,
// pg_<subid>_sync_<relid>_<sysid>: permanent since PostgreSQL 14, so the CNPG
// query's NOT temporary keeps it, and absent from Render's slot metrics
// (metrics-streams-reference § Logical replication slots; w22/085).
const promSlotMatcher = `slot_name!="",slot_name!~"pg_[0-9]+_sync_[0-9]+_[0-9]+"`

// The custom CNPG query emits -1 when a value is unavailable. Filtering it
// before grouping preserves a gap, including retained WAL after invalidation.
func promPostgresSlotQuery(gauge, cluster, primary string) string {
	return fmt.Sprintf(`max by (slot_name) ((cnpg_bex_replication_slots_%s{%s,%s} >= 0)%s)`, gauge, cluster, promSlotMatcher, primary)
}

func promPostgresLoadQuery(req PostgresGaugeRequest, cluster string) string {
	const metric = "cnpg_bex_postgres_load_active_sessions"
	match := cluster + `,job="cnpg-tenant-db-load"`
	if !req.ReadReplica {
		match += `,in_recovery="false"`
	}
	step := stepSeconds(req.Resolution)
	// Sum each wait group over the step and divide by all successful
	// observations. A group absent in one sample contributes zero, and a
	// fully idle step has no wait series. The recovery label is recorded at
	// collection time, so a promotion preserves earlier primary history.
	return fmt.Sprintf(`sum by (wait_event_type,wait_event) (sum_over_time(%s{%s,wait_event!=""}[%ds])) / scalar(sum(count_over_time(%s{%s,wait_event=""}[%ds])))`,
		metric, match, step, metric, match, step)
}

// Evaluate each bucket at its end so the first lookback starts inside the
// request. A separate, shorter last bucket covers any remaining interval.
func postgresLoadRanges(req PostgresGaugeRequest) []PostgresGaugeRequest {
	end, ok := untilNow(req.Start, req.End)
	if !ok {
		return nil
	}
	startSecond := req.Start.Unix()
	if req.Start.Nanosecond() != 0 {
		startSecond++
	}
	endSecond := end.Unix()
	span := endSecond - startSecond
	if span <= 0 {
		return nil
	}
	step := stepSeconds(req.Resolution)
	rest := span % step
	var ranges []PostgresGaugeRequest
	if span >= step {
		full := req
		full.Start = time.Unix(startSecond+step, 0)
		full.End = time.Unix(endSecond-rest, 0)
		ranges = append(ranges, full)
	}
	if rest != 0 {
		req.Start = time.Unix(endSecond, 0)
		req.End = req.Start
		req.Resolution = time.Duration(rest) * time.Second
		ranges = append(ranges, req)
	}
	return ranges
}

func readPromPostgresLoad(ctx context.Context, hc *http.Client, base string, req PostgresGaugeRequest) ([]MetricSeries, error) {
	type waitGroup struct{ eventType, event string }
	index := map[waitGroup]int{}
	var result []MetricSeries
	for _, window := range postgresLoadRanges(req) {
		query, unit, err := promPostgresGaugeQuery(window)
		if err != nil {
			return nil, err
		}
		rows, err := promQueryRange(ctx, hc, base, query, window.Start, window.End, stepSeconds(window.Resolution))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			group := waitGroup{row.Labels["wait_event_type"], row.Labels["wait_event"]}
			if i, ok := index[group]; ok {
				result[i].Points = append(result[i].Points, row.Points...)
				continue
			}
			index[group] = len(result)
			result = append(result, MetricSeries{
				Unit: unit, Labels: map[string]string{LabelWaitEventType: group.eventType, LabelWaitEvent: group.event},
				Points: row.Points,
			})
		}
	}
	return result, nil
}
