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
	MetricDatabaseTransactionExhaustion      = "database_transaction_exhaustion"
	MetricDatabaseTransactionExhaustionLimit = "database_transaction_exhaustion_limit"
	MetricDatabaseReplicationSlotActive      = "database_replication_slot_active"
	MetricDatabaseReplicationSlotLag         = "database_replication_slot_lag"
	MetricDatabaseReplicationSlotRetainedWAL = "database_replication_slot_retained_wal"

	LabelDatabaseName = "databaseName"
	LabelSlotName     = "slotName"
	postgresXIDScale  = 2_000_000_000
	unitUnitless      = "unitless"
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
	return metric == MetricDatabaseSize || requiresSinglePostgresID(metric)
}

func requiresSinglePostgresID(metric string) bool {
	return metric == MetricDatabaseTransactionExhaustion || metric == MetricDatabaseTransactionExhaustionLimit || isPostgresSlotMetric(metric)
}

func isPostgresSlotMetric(metric string) bool {
	switch metric {
	case MetricDatabaseReplicationSlotActive, MetricDatabaseReplicationSlotLag, MetricDatabaseReplicationSlotRetainedWAL:
		return true
	default:
		return false
	}
}

// NewPrometheusPostgresGaugeSource reads CNPG's database, settings and slot gauges.
func NewPrometheusPostgresGaugeSource(base string, hc *http.Client) PostgresGaugeSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req PostgresGaugeRequest) ([]MetricSeries, error) {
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
			case req.Metric == MetricDatabaseSize:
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
		return fmt.Sprintf(`max by (datname) (cnpg_pg_database_size_bytes{%s,datname!="",datname!~"postgres|template0|template1"}%s)`, cluster, primary), unitBytes, nil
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
	default:
		return "", "", fmt.Errorf("%w: unknown Postgres gauge %q", core.ErrBadRequest, req.Metric)
	}
}

// The custom CNPG query emits -1 when a value is unavailable. Filtering it
// before grouping preserves a gap, including retained WAL after invalidation.
func promPostgresSlotQuery(gauge, cluster, primary string) string {
	return fmt.Sprintf(`max by (slot_name) ((cnpg_bex_replication_slots_%s{%s,slot_name!=""} >= 0)%s)`, gauge, cluster, primary)
}
