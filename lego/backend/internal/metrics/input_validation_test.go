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
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestMalformedMetricsQueryInputsArePublicErrors(t *testing.T) {
	for _, input := range []any{nil, "invalid", []any{}} {
		_, err := metricsQueryInputFromArgs(input)
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("metrics(%#v) = %v", input, err)
		}
		_, err = datastoreMetricsQueryInputFromArgs(input)
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("datastore(%#v) = %v", input, err)
		}
		_, _, _, err = metricsFiltersQueryFromArgs(input)
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("filters(%#v) = %v", input, err)
		}
	}
	_, _, _, err := metricsFiltersQueryFromArgs(map[string]any{"filters": []any{}})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "RESOURCE") {
		t.Errorf("empty resource filters = %v", err)
	}
}

func TestMetricsServiceRejectsUnknownNamesAndDefaultedInvalidRanges(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), sampleDatabase("pg", false))
	for _, start := range []time.Time{fixedClock(), fixedClock().Add(time.Hour)} {
		_, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricMemory, Start: start})
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != "end time must be after start time" {
			t.Errorf("defaulted metrics range = %v", err)
		}
		_, err = svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDisk, Start: start})
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != "end time must be after start time" {
			t.Errorf("defaulted datastore range = %v", err)
		}
	}
	_, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: "unknown"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("unknown metrics name = %v", err)
	}
	_, err = svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: "unknown"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("unknown datastore metric name = %v", err)
	}
}

// get_datastore_metrics refuses an id it does not take by the entry's index
// and the ids the resource's kind serves, before it reads any series, and
// never repeats the value (w34-routine/569).
func TestDatastoreMetricsToolNamesTheUnknownEntryAndTheKindsIDs(t *testing.T) {
	web := sampleApp("web")
	web.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1}
	svc := newService(nil, nil, web, sampleDatabase("dpg-pg", false), samplePaidKeyValue("red-kv"))
	reads := 0
	svc.DiskUsage = func(context.Context, DiskUsageRequest) ([]MetricSeries, error) {
		reads++
		return nil, nil
	}
	cs := mcpSession(t, svc)
	call := func(kind, resource string, metricTypes ...string) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_datastore_metrics", Arguments: map[string]any{
			"resourceId": resource, "kind": kind, "metricTypes": metricTypes,
		}})
		if err != nil {
			t.Fatal(err)
		}
		return res.IsError, rendertest.MCPText(t, res)
	}

	for _, tc := range []struct{ kind, resource, ids string }{
		{DatastoreDatabase, "dpg-pg", "disk|disk_capacity|db_connections|replication_lag|replication_apply_lag|" +
			"database_size|database_transaction_exhaustion|database_transaction_exhaustion_limit|" +
			"database_replication_slot_active|database_replication_slot_lag|database_replication_slot_retained_wal|database_load|" +
			"cpu|memory|memory_rss|memory_cache|cpu_limit|memory_limit|" +
			"network_activity|transaction_volume|lock_delayed_queries|lock_delayed_seconds|disk_activity|disk_operations|bandwidth"},
		{DatastoreKeyValue, "red-kv", "disk|disk_capacity|kv_memory|kv_connections|cpu|memory|memory_rss|memory_cache|cpu_limit|memory_limit|disk_activity|bandwidth"},
		{DatastoreService, "web", "disk|disk_capacity|disk_activity|disk_operations"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			// cpu_usage is get_metrics' name for cpu; database_indexes_size is
			// GraphQL's alone; http_requests is a service's metric.
			for _, unknown := range []string{"cpu_usage", "sk-live-secret", MetricDatabaseIndexesSize, MetricHTTPRequests} {
				want := "bad request: metricTypes[2] must be one of " + tc.ids
				if refused, text := call(tc.kind, tc.resource, MetricDisk, MetricDiskCapacity, unknown); !refused || text != want {
					t.Errorf("%s = refused %t %q, want %q", unknown, refused, text, want)
				}
			}
			if reads != 0 {
				t.Errorf("a refused call read %d series", reads)
			}

			// The list is what the tool takes: every id on it reaches its
			// source, and every other id is refused.
			listed := strings.Split(tc.ids, "|")
			for _, id := range datastoreMetricIDs {
				_, text := call(tc.kind, tc.resource, id)
				if refused := strings.HasPrefix(text, "bad request: "); refused == slices.Contains(listed, id) {
					t.Errorf("%s alone = %q, but the refusal lists it: %t", id, text, slices.Contains(listed, id))
				}
			}
			reads = 0
		})
	}

	// An id only another kind has keeps the refusal that says so.
	if refused, text := call(DatastoreKeyValue, "red-kv", MetricDBConnections); !refused || !strings.Contains(text, `metric "db_connections" is Postgres-only`) {
		t.Errorf("db_connections on a Key Value = refused %t %q", refused, text)
	}
}
