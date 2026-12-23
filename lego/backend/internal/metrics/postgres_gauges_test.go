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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestPostgresGaugeSource(t *testing.T) {
	for _, tt := range []struct {
		metric, query, unit, database, slot string
		replica                             bool
	}{
		{
			metric: MetricDatabaseSize,
			query:  `max by (datname) (cnpg_pg_database_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",datname!="",datname!~"postgres|template0|template1"} and on (namespace,pod) (cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a"} == 0))`,
			unit:   unitBytes, database: "web",
		},
		{
			metric: MetricDatabaseIndexesSize,
			query:  `max by (datname) (cnpg_bex_database_indexes_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",datname!="",datname!~"postgres|template0|template1"})`,
			unit:   unitBytes, database: "web", replica: true,
		},
		{
			metric: MetricDatabaseTransactionExhaustion,
			query:  `floor(max(cnpg_pg_database_xid_age{namespace="tea-a",cnpg_io_cluster="dpg-a"}) * 100 / 2000000000)`,
			unit:   unitUnitless, replica: true,
		},
		{
			metric: MetricDatabaseTransactionExhaustionLimit,
			query:  `max(cnpg_pg_settings_setting{namespace="tea-a",cnpg_io_cluster="dpg-a",name="autovacuum_freeze_max_age"} and on (namespace,pod) (cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a"} == 0)) * 100 / 2000000000`,
			unit:   unitUnitless,
		},
		{
			metric: MetricDatabaseReplicationSlotRetainedWAL,
			query:  `max by (slot_name) ((cnpg_bex_replication_slots_retained_wal_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",slot_name!="",slot_name!~"pg_[0-9]+_sync_[0-9]+_[0-9]+"} >= 0) and on (namespace,pod) (cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a"} == 0))`,
			unit:   unitBytes, slot: "cdc",
		},
	} {
		t.Run(tt.metric, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/query_range" || r.URL.Query().Get("query") != tt.query || r.URL.Query().Get("step") != "30" {
					t.Errorf("unexpected Prometheus request %s", r.URL)
				}
				labels := map[string]string{}
				if tt.database != "" {
					labels["datname"] = tt.database
				}
				if tt.slot != "" {
					labels["slot_name"] = tt.slot
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
					"resultType": "matrix",
					"result":     []map[string]any{{"metric": labels, "values": []any{[]any{1796857200, "10"}}}},
				}})
			}))
			t.Cleanup(server.Close)
			start := time.Unix(1796857200, 0)
			series, err := NewPrometheusPostgresGaugeSource(server.URL, server.Client())(context.Background(), PostgresGaugeRequest{
				Namespace: "tea-a", Cluster: "dpg-a", ReadReplica: tt.replica, Metric: tt.metric,
				Start: start, End: start.Add(time.Minute), Resolution: 30 * time.Second,
			})
			if err != nil || len(series) != 1 {
				t.Fatalf("gauge source = %+v, %v", series, err)
			}
			got := series[0]
			if got.Unit != tt.unit || len(got.Points) != 1 || got.Points[0].Value != 10 {
				t.Fatalf("gauge series = %+v, want one point in %s", got, tt.unit)
			}
			if tt.database != "" {
				if len(got.Labels) != 1 || got.Labels[LabelDatabaseName] != tt.database {
					t.Errorf("database labels = %v", got.Labels)
				}
			} else if tt.slot != "" {
				if len(got.Labels) != 1 || got.Labels[LabelSlotName] != tt.slot {
					t.Errorf("slot labels = %v", got.Labels)
				}
			} else if len(got.Labels) != 0 {
				t.Errorf("exhaustion labels = %v, want none", got.Labels)
			}
		})
	}
}

func TestPostgresGaugesAgreeAcrossSurfaces(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("dpg-fixture", false))
	svc.PostgresGauges = func(_ context.Context, req PostgresGaugeRequest) ([]MetricSeries, error) {
		if req.Cluster != "dpg-fixture" {
			t.Errorf("unexpected Postgres cluster %q", req.Cluster)
		}
		series := MetricSeries{Unit: unitUnitless, Points: []MetricPoint{{Timestamp: "2026-12-09T00:00:00Z", Value: 10}}}
		if req.Metric == MetricDatabaseSize || req.Metric == MetricDatabaseIndexesSize {
			series.Unit = unitBytes
			series.Labels = map[string]string{LabelDatabaseName: "app"}
		}
		if isPostgresSlotMetric(req.Metric) {
			series.Labels = map[string]string{LabelSlotName: "cdc"}
			if req.Metric == MetricDatabaseReplicationSlotActive {
				series.Points[0].Value = 1
			} else {
				series.Unit = unitBytes
			}
		}
		if req.Metric == MetricDatabaseLoad {
			series.Labels = map[string]string{LabelWaitEventType: "Lock", LabelWaitEvent: "relation"}
			series.Points[0].Value = 0.5
		}
		return []MetricSeries{series}, nil
	}
	for _, tt := range []struct{ metric, rest, graphql, want string }{
		{MetricDatabaseSize, "postgres-database-size", "DATABASE_SIZE", `{"L":{"databaseName":"app","resource":"dpg-fixture"},"V":[10]}`},
		{MetricDatabaseIndexesSize, "postgres-database-indexes-size", "DATABASE_INDEXES_SIZE", `{"L":{"databaseName":"app","resource":"dpg-fixture"},"V":[10]}`},
		{MetricDatabaseTransactionExhaustion, "postgres-transaction-id-exhaustion", "DATABASE_TRANSACTION_EXHAUSTION", `{"L":{},"V":[10]}`},
		{MetricDatabaseTransactionExhaustionLimit, "postgres-transaction-id-exhaustion-limit", "DATABASE_TRANSACTION_EXHAUSTION_LIMIT", `{"L":{},"V":[10]}`},
		{MetricDatabaseReplicationSlotActive, "postgres-replication-slot-active", "DATABASE_REPLICATION_SLOT_ACTIVE", `{"L":{"slotName":"cdc"},"V":[1]}`},
		{MetricDatabaseReplicationSlotLag, "postgres-replication-slot-lag", "DATABASE_REPLICATION_SLOT_LAG", `{"L":{"slotName":"cdc"},"V":[10]}`},
		{MetricDatabaseReplicationSlotRetainedWAL, "postgres-replication-slot-retained-wal", "DATABASE_REPLICATION_SLOT_RETAINED_WAL", `{"L":{"slotName":"cdc"},"V":[10]}`},
		{MetricDatabaseLoad, "postgres-load", "DATABASE_LOAD", `{"L":{"waitEvent":"relation","waitEventType":"Lock"},"V":[0.5]}`},
	} {
		t.Run(tt.metric, func(t *testing.T) {
			for surface, got := range readActivitySurfaces(t, svc, DatastoreDatabase, "dpg-fixture", tt.metric, tt.rest, tt.graphql) {
				if tt.metric == MetricDatabaseIndexesSize && surface != "graphql" {
					if got.err == "" {
						t.Errorf("%s exposed the GraphQL-only index gauge: %+v", surface, got)
					}
					continue
				}
				if surface == "graphql" && (tt.metric == MetricDatabaseReplicationSlotActive || tt.metric == MetricDatabaseLoad) {
					if !strings.Contains(got.err, "name must be one of") {
						t.Errorf("GraphQL metric %s = %+v, want the unknown-metric refusal", tt.metric, got)
					}
					continue
				}
				if got.err != "" || len(got.series) != 1 || got.series[0] != tt.want {
					t.Errorf("%s returned %+v, want %s", surface, got, tt.want)
				}
			}
		})
	}
}

func TestPostgresGaugeRefusalsAndRetention(t *testing.T) {
	db := sampleDatabase("dpg-fixture", false)
	db.Labels = map[string]string{core.LabelTenant: retentionTea}
	other := sampleDatabase("dpg-other", false)
	other.Labels = map[string]string{core.LabelTenant: retentionTea}
	svc, _, _ := retentionService("hobby", db, other, samplePaidKeyValue("red-fixture"), diskService("srv-fixture"))
	var calls []PostgresGaugeRequest
	svc.PostgresGauges = func(_ context.Context, req PostgresGaugeRequest) ([]MetricSeries, error) {
		calls = append(calls, req)
		return nil, nil
	}
	for _, kind := range []struct{ name, id string }{{DatastoreKeyValue, "red-fixture"}, {DatastoreService, "srv-fixture"}} {
		_, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
			Kind: kind.name, Resource: kind.id, Metric: MetricDatabaseSize,
		})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), MetricDatabaseSize) {
			t.Errorf("invalid %s returned %v", kind.name, err)
		}
	}
	// Render's document asks for one Postgres at a time on these, and its
	// live reads take several, each read (w6/348).
	svc.Projects = fakeProjects{workspace: retentionTea, resources: []savedsearch.Resource{
		{ID: db.Name, Type: savedsearch.KindPostgres},
		{ID: other.Name, Type: savedsearch.KindPostgres},
	}}
	for _, path := range []string{
		"postgres-transaction-id-exhaustion", "postgres-transaction-id-exhaustion-limit",
		"postgres-replication-slot-active", "postgres-replication-slot-lag", "postgres-replication-slot-retained-wal",
		"postgres-load",
	} {
		for _, query := range []string{"resource=dpg-fixture&resource=dpg-other", "project=prj-fixture"} {
			calls = nil
			rec := serveREST(svc, "/v1/metrics/"+path+"?"+query)
			if rec.Code != http.StatusOK || len(calls) != 2 || calls[0].Cluster == calls[1].Cluster {
				t.Errorf("%s?%s = %d %s with reads %+v, want both Postgres read", path, query, rec.Code, rec.Body.String(), calls)
			}
		}
	}
	calls = nil
	floor := retentionNow.Add(-7 * retentionDay)
	q := DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: db.Name, Metric: MetricDatabaseSize,
		Start: floor.Add(-time.Hour - time.Second), End: floor.Add(-time.Second), Resolution: time.Minute}
	series, err := svc.DatastoreMetrics(context.Background(), q)
	if err != nil || len(series) != 0 || len(calls) != 0 {
		t.Fatalf("window before floor returned %+v, %v with %d backend reads", series, err, len(calls))
	}
	q.End = floor.Add(time.Hour)
	if _, err := svc.DatastoreMetrics(context.Background(), q); err != nil || len(calls) != 1 || !calls[0].Start.Equal(floor.Add(59*time.Second)) {
		t.Fatalf("retention grid = %+v, %v", calls, err)
	}
}

// Evaluate the production expressions across a percentage boundary and a
// freeze. A table-sync slot's series never reach a slot metric (w22/085).
func TestPostgresGaugeQueriesOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const fixture = `rule_files: []
evaluation_interval: 1m
tests:
  - interval: 1m
    input_series:
      - series: 'cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1"}'
        values: '0 0 0'
      - series: 'cnpg_pg_replication_in_recovery{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2"}'
        values: '1 1 1'
      - series: 'cnpg_pg_database_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="app"}'
        values: '4 8 12'
      - series: 'cnpg_pg_database_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="reporting"}'
        values: '10 11 12'
      - series: 'cnpg_pg_database_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="postgres"}'
        values: '40 40 40'
      - series: 'cnpg_pg_database_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",datname="app"}'
        values: '80 80 80'
      - series: 'cnpg_bex_database_indexes_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="app"}'
        values: '2 4 8'
      - series: 'cnpg_bex_database_indexes_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",datname="app"}'
        values: '80 80 80'
      - series: 'cnpg_bex_database_indexes_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="postgres"}'
        values: '20 20 20'
      - series: 'cnpg_bex_database_indexes_size_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a-r-0123456789",pod="dpg-a-r-0123456789-1",datname="app"}'
        values: '3 5 9'
      - series: 'cnpg_pg_database_xid_age{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="app"}'
        values: '100 15 42'
      - series: 'cnpg_pg_database_xid_age{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",datname="reporting"}'
        values: '19999999 39999999 10'
      - series: 'cnpg_pg_database_xid_age{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",datname="reporting"}'
        values: '80000000 80000000 80000000'
      - series: 'cnpg_pg_database_xid_age{namespace="tea-a",cnpg_io_cluster="dpg-a-r-0123456789",pod="dpg-a-r-0123456789-1",datname="reporting"}'
        values: '40000000 40000000 40000000'
      - series: 'cnpg_pg_settings_setting{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",name="autovacuum_freeze_max_age"}'
        values: '200000000 200000000 200000000'
      - series: 'cnpg_pg_settings_setting{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",name="unrelated"}'
        values: '1000000000 1000000000 1000000000'
      - series: 'cnpg_bex_replication_slots_active{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="cdc"}'
        values: '1 0 0'
      - series: 'cnpg_bex_replication_slots_lag_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="cdc"}'
        values: '80 8192 95469856'
      - series: 'cnpg_bex_replication_slots_lag_bytes{namespace="tea-b",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="elsewhere"}'
        values: '8192 8192 8192'
      - series: 'cnpg_bex_replication_slots_lag_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",slot_name="standby"}'
        values: '8192 8192 8192'
      - series: 'cnpg_bex_replication_slots_retained_wal_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="cdc"}'
        values: '80 16384 -1'
      - series: 'cnpg_bex_replication_slots_active{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="pg_16401_sync_16384_7448187437716318241"}'
        values: '1 1 1'
      - series: 'cnpg_bex_replication_slots_lag_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="pg_16401_sync_16384_7448187437716318241"}'
        values: '4096 4096 4096'
      - series: 'cnpg_bex_replication_slots_retained_wal_bytes{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="pg_16401_sync_16384_7448187437716318241"}'
        values: '4096 4096 4096'
      - series: 'cnpg_pg_replication_slots_pg_wal_lsn_diff{namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",slot_name="physical"}'
        values: '80 8192 95469856'
    promql_expr_test:
`
	var rules strings.Builder
	rules.WriteString(fixture)
	for _, tc := range []struct {
		metric, cluster, at string
		samples             []promTestSample
	}{
		{MetricDatabaseSize, "dpg-a", "1m", []promTestSample{{`{datname="app"}`, 8}, {`{datname="reporting"}`, 11}}},
		{MetricDatabaseIndexesSize, "dpg-a", "1m", []promTestSample{{`{datname="app"}`, 4}}},
		{MetricDatabaseIndexesSize, "dpg-a-r-0123456789", "1m", []promTestSample{{`{datname="app"}`, 5}}},
		{MetricDatabaseTransactionExhaustion, "dpg-a", "0m", []promTestSample{{"{}", 0}}},
		{MetricDatabaseTransactionExhaustion, "dpg-a", "1m", []promTestSample{{"{}", 1}}},
		{MetricDatabaseTransactionExhaustion, "dpg-a", "2m", []promTestSample{{"{}", 0}}},
		{MetricDatabaseTransactionExhaustion, "dpg-a-r-0123456789", "1m", []promTestSample{{"{}", 2}}},
		{MetricDatabaseTransactionExhaustionLimit, "dpg-a", "2m", []promTestSample{{"{}", 10}}},
		{MetricDatabaseReplicationSlotActive, "dpg-a", "0m", []promTestSample{{`{slot_name="cdc"}`, 1}}},
		{MetricDatabaseReplicationSlotActive, "dpg-a", "1m", []promTestSample{{`{slot_name="cdc"}`, 0}}},
		{MetricDatabaseReplicationSlotLag, "dpg-a", "2m", []promTestSample{{`{slot_name="cdc"}`, 95469856}}},
		{MetricDatabaseReplicationSlotRetainedWAL, "dpg-a", "1m", []promTestSample{{`{slot_name="cdc"}`, 16384}}},
		{MetricDatabaseReplicationSlotRetainedWAL, "dpg-a", "2m", nil},
	} {
		req := PostgresGaugeRequest{Namespace: "tea-a", Cluster: tc.cluster, Metric: tc.metric, ReadReplica: tc.cluster != "dpg-a"}
		query, _, err := promPostgresGaugeQuery(req)
		if err != nil {
			t.Fatal(err)
		}
		appendPromTestExpression(&rules, query, tc.at, tc.samples)
	}
	runPromtoolTests(t, promtool, rules.String())
}

type promTestSample struct {
	labels string
	value  float64
}

func appendPromTestExpression(rules *strings.Builder, query, at string, samples []promTestSample) {
	fmt.Fprintf(rules, "      - expr: '%s'\n        eval_time: %s\n", strings.ReplaceAll(query, "'", "''"), at)
	if len(samples) == 0 {
		rules.WriteString("        exp_samples: []\n")
		return
	}
	rules.WriteString("        exp_samples:\n")
	for _, want := range samples {
		fmt.Fprintf(rules, "          - labels: '%s'\n            value: %g\n", strings.ReplaceAll(want.labels, "'", "''"), want.value)
	}
}
