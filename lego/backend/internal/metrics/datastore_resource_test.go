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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w1/m180: Render scopes cpu, memory and their limits to Postgres and Key
// Value ids. They are the datastore's own container's series.

func recordingResourceSource(asked *[]DatastoreResourceRequest) DatastoreResourceSource {
	return func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		*asked = append(*asked, req)
		return []MetricSeries{{
			Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: resourceUnit(req.Metric),
			Points: []MetricPoint{{Value: 0.25}},
		}}, nil
	}
}

func TestDatastoreResourceMetricsReadTheDatastoreContainer(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("dpg-pg", false), samplePaidKeyValue("red-kv"))
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)
	kvMemoryAsked := false
	svc.KeyValueStats = func(context.Context, KeyValueStatsRequest) ([]MetricSeries, error) {
		kvMemoryAsked = true
		return []MetricSeries{{Unit: unitBytes, Points: []MetricPoint{{Value: 4096}}}}, nil
	}

	for _, tc := range []struct {
		kind, resource, metric, container, unit string
	}{
		{DatastoreDatabase, "dpg-pg", MetricCPU, postgresContainer, unitCores},
		{DatastoreDatabase, "dpg-pg", MetricMemory, postgresContainer, unitBytes},
		{DatastoreDatabase, "dpg-pg", MetricCPULimit, postgresContainer, unitCores},
		{DatastoreDatabase, "dpg-pg", MetricMemoryLimit, postgresContainer, unitBytes},
		{DatastoreKeyValue, "red-kv", MetricCPU, keyValueContainer, unitCores},
		{DatastoreKeyValue, "red-kv", MetricCPULimit, keyValueContainer, unitCores},
		{DatastoreKeyValue, "red-kv", MetricMemoryLimit, keyValueContainer, unitBytes},
	} {
		asked = nil
		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: tc.kind, Resource: tc.resource, Metric: tc.metric})
		if err != nil || len(series) != 1 || series[0].Unit != tc.unit {
			t.Fatalf("%s %s = %+v, %v", tc.metric, tc.resource, series, err)
		}
		if len(asked) != 1 || asked[0].Container != tc.container || asked[0].Resource != tc.resource ||
			asked[0].Namespace != "default" || asked[0].Metric != tc.metric {
			t.Errorf("%s %s asked %+v, want the %s container", tc.metric, tc.resource, asked, tc.container)
		}
	}

	// A Key Value's memory stays its used-memory series (w8/061), not the
	// container's working set.
	asked = nil
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "red-kv", Metric: MetricMemory}); err != nil {
		t.Fatal(err)
	}
	if !kvMemoryAsked || len(asked) != 0 {
		t.Errorf("Key Value memory read kv_memory=%v container=%+v, want kv_memory only", kvMemoryAsked, asked)
	}

	svc.DatastoreResource = nil
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "dpg-pg", Metric: MetricCPU}); !errors.Is(err, core.ErrMetricsUnavailable) {
		t.Errorf("no source = %v, want ErrMetricsUnavailable", err)
	}
}

func TestPromDatastoreResourceQueryScopesToTheInstanceContainer(t *testing.T) {
	base := DatastoreResourceRequest{Namespace: "tea-x", Resource: "red-a.b", Container: keyValueContainer}
	for metric, want := range map[string][]string{
		MetricCPU:         {"rate(container_cpu_usage_seconds_total{", "max by (pod, container)"},
		MetricMemory:      {"container_memory_working_set_bytes{", "max by (pod, container)"},
		MetricCPULimit:    {"kube_pod_container_resource_limits{", `resource="cpu"`},
		MetricMemoryLimit: {"kube_pod_container_resource_limits{", `resource="memory"`},
	} {
		req := base
		req.Metric = metric
		q := promDatastoreResourceQuery(req)
		for _, part := range append(want, `namespace="tea-x"`, `pod=~"red-a\\.b-[0-9]+"`, `container="valkey"`) {
			if !strings.Contains(q, part) {
				t.Errorf("%s query %s lacks %s", metric, q, part)
			}
		}
	}
}

func TestGraphQLDatastoreResourceNames(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("dpg-pg", false), samplePaidKeyValue("red-kv"))
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)
	svc.KeyValueStats = func(context.Context, KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: unitBytes, Points: []MetricPoint{{Value: 4096}}}}, nil
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	query := func(kind, resource, name string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ datastoreMetrics(query: {kind: "` + kind + `", resource: "` + resource + `", name: "` + name + `"}) { unit values { value } } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s %s: %v", name, resource, res.Errors)
		}
		return res.Data.(map[string]any)["datastoreMetrics"].([]any)[0].(map[string]any)
	}
	for _, name := range []string{"CPU", "MEMORY", "CPU_LIMIT", "MEMORY_LIMIT"} {
		asked = nil
		query("DATABASE", "dpg-pg", name)
		if len(asked) != 1 || asked[0].Container != postgresContainer {
			t.Errorf("Postgres %s asked %+v", name, asked)
		}
	}
	if got := query("KEYVALUE", "red-kv", "MEMORY"); got["values"].([]any)[0].(map[string]any)["value"].(float64) != 4096 {
		t.Errorf("Key Value MEMORY = %+v, want the used-memory series", got)
	}
}

// w34/m589: datastore cpu/memory/cpu-limit/memory-limit honor instance
// filtering, percentage normalization against DatastoreResource limit history,
// and replica aggregation (normalize -> project -> select -> aggregate).
func TestDatastoreAppMetricShapingOptions(t *testing.T) {
	const (
		pgID = "dpg-c185th5c2rvvnhbfiltg"
		kvID = "red-c185th5c2rvvnhbfiltg"
		ts1  = "2026-10-17T00:00:00Z"
		ts2  = "2026-10-17T00:01:00Z"
	)
	svc := newService(nil, nil, sampleDatabase(pgID, true), samplePaidKeyValue(kvID))
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		switch req.Metric {
		case MetricCPU:
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitCores, Points: []MetricPoint{
					{Timestamp: ts1, Value: 0.2},
					{Timestamp: ts2, Value: 0.2},
				}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitCores, Points: []MetricPoint{
					{Timestamp: ts1, Value: 0.6},
					{Timestamp: ts2, Value: 0.6},
				}},
			}, nil
		case MetricCPULimit:
			// Replica 1 upgrades its limit mid-window (0.5 -> 1.0 cores) while
			// replica 2 stays at 1.0 core, proving per-timestamp stepped join.
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitCores, Points: []MetricPoint{
					{Timestamp: ts1, Value: 0.5},
					{Timestamp: ts2, Value: 1.0},
				}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitCores, Points: []MetricPoint{
					{Timestamp: ts1, Value: 1.0},
					{Timestamp: ts2, Value: 1.0},
				}},
			}, nil
		case MetricMemory:
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(256 << 20)}}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(768 << 20)}}},
			}, nil
		case MetricMemoryLimit:
			if req.Kind == DatastoreKeyValue {
				return []MetricSeries{
					{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(512 << 20)}}},
				}, nil
			}
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(512 << 20)}}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(1024 << 20)}}},
			}, nil
		default:
			return nil, nil
		}
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{
			{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts1, Value: float64(128 << 20)}}},
		}, nil
	}
	ctx := context.Background()

	// Instance selection by raw pod name and by canonical public instance ID.
	id2 := ids.ServiceInstanceID(pgID, pgID+"-2")
	for _, sel := range []string{pgID + "-2", id2} {
		series, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, Instances: []string{sel}}, pgID)
		if err != nil || len(series) != 1 || series[0].Labels["instance"] != id2 || series[0].Points[0].Value != 0.6 {
			t.Fatalf("instance=%q => %+v, %v, want only replica 2", sel, series, err)
		}
	}
	// Limit routes also honor instance filtering.
	for _, m := range []string{MetricCPULimit, MetricMemoryLimit} {
		series, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: m, Instances: []string{pgID + "-2"}}, pgID)
		if err != nil || len(series) != 1 || series[0].Labels["instance"] != id2 {
			t.Fatalf("%s instance=replica 2 => %+v, %v, want only replica 2", m, series, err)
		}
	}
	// Unknown instance ID returns empty, never broadening to all replicas.
	empty, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, Instances: []string{pgID + "-does-not-exist"}}, pgID)
	if err != nil || len(empty) != 0 {
		t.Fatalf("unknown instance => %+v, %v, want empty []", empty, err)
	}

	// Percentage normalization joins per-pod, per-timestamp limit history.
	pct, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, Percentage: true}, pgID)
	if err != nil || len(pct) != 2 {
		t.Fatalf("cpu percentage => %+v, %v", pct, err)
	}
	if pct[0].Unit != unitPercentage || !closeTo(pct[0].Points[0].Value, 40) || !closeTo(pct[0].Points[1].Value, 20) {
		t.Errorf("replica 1 pct = %+v, want 40%% then 20%% (stepped limit)", pct[0])
	}
	if pct[1].Unit != unitPercentage || !closeTo(pct[1].Points[0].Value, 60) || !closeTo(pct[1].Points[1].Value, 60) {
		t.Errorf("replica 2 pct = %+v, want 60%% then 60%%", pct[1])
	}

	// Normalization precedes replica aggregation: ts1 avg(40,60)=50, ts2 avg(20,60)=40.
	aggPct, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, Percentage: true, ReplicaAggregate: "AVG"}, pgID)
	if err != nil || len(aggPct) != 1 || aggPct[0].Unit != unitPercentage ||
		!closeTo(aggPct[0].Points[0].Value, 50) || !closeTo(aggPct[0].Points[1].Value, 40) {
		t.Fatalf("percentage + AVG = %+v, %v, want [50, 40]", aggPct, err)
	}
	// Selection precedes aggregation: only replica 2 + AVG = [60, 60].
	selAgg, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, Percentage: true, Instances: []string{pgID + "-2"}, ReplicaAggregate: "AVG"}, pgID)
	if err != nil || len(selAgg) != 1 || !closeTo(selAgg[0].Points[0].Value, 60) {
		t.Fatalf("selected percentage + AVG = %+v, %v, want 60", selAgg, err)
	}

	// Key Value memory maps to MetricKVMemory and normalizes against MetricMemoryLimit (128Mi/512Mi = 25%).
	kvPct, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricMemory, Percentage: true, Instances: []string{kvID + "-0"}}, kvID)
	if err != nil || len(kvPct) != 1 || kvPct[0].Unit != unitPercentage || !closeTo(kvPct[0].Points[0].Value, 25) {
		t.Fatalf("KV memory percentage = %+v, %v, want 25%%", kvPct, err)
	}

	// Absolute replica MAX still works.
	series, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, ReplicaAggregate: "MAX"}, pgID)
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 0.6 {
		t.Fatalf("MAX across instances = %+v, %v, want one series at 0.6", series, err)
	}

	// Unsupported metrics still fail with 400.
	for _, q := range []MetricQuery{
		{Metric: MetricCPULimit, Percentage: true},
		{Metric: MetricMemoryLimit, Percentage: true},
		{Metric: MetricHTTPRequests, Percentage: true},
		{Metric: MetricHTTPRequests, Instances: []string{pgID + "-1"}},
		{Metric: MetricBandwidth, Instances: []string{pgID + "-1"}},
		{Metric: MetricInstanceCount, Percentage: true},
		{Metric: MetricCPU, Instances: []string{""}},
	} {
		if _, err := svc.datastoreAppMetric(ctx, q, pgID); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v = %v, want ErrBadRequest", q, err)
		}
	}

	// No datastore metric has a per-request status axis: a statusCode filter
	// is refused, valid or not, before any store — never an unfiltered 200.
	// (Invalid values must fail here too: datastoreAppMetric drops StatusCodes
	// when building its DatastoreMetricQuery, so without its own validation
	// even garbage would read as unfiltered.)
	innerStore := svc.DatastoreResource
	storeCalls := 0
	svc.DatastoreResource = func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		storeCalls++
		return innerStore(ctx, req)
	}
	for _, q := range []MetricQuery{
		{Metric: MetricCPU, StatusCodes: []string{"5xx"}},
		{Metric: MetricMemory, StatusCodes: []string{"2xx"}},
		{Metric: MetricCPU, StatusCodes: []string{"bogus"}},
	} {
		if _, err := svc.datastoreAppMetric(ctx, q, pgID); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v = %v, want ErrBadRequest", q, err)
		}
	}
	if storeCalls != 0 {
		t.Errorf("a statusCode-filtered datastore read reached the store %d times", storeCalls)
	}
	svc.DatastoreResource = innerStore

	// Key Value memory percentage without DatastoreResource reports ErrMetricsUnavailable.
	svc.DatastoreResource = nil
	if _, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricMemory, Percentage: true}, kvID); !errors.Is(err, core.ErrMetricsUnavailable) {
		t.Errorf("KV memory percentage without limit source = %v, want ErrMetricsUnavailable", err)
	}
}

// TestDatastorePercentageEndToEndOverHTTP exercises the production Prometheus
// sources (NewPrometheusDatastoreResourceSource + NewPrometheusKeyValueStatsSource)
// against a stub Prometheus server for Postgres CPU and Key Value memory
// percentage + instance filtering.
func TestDatastorePercentageEndToEndOverHTTP(t *testing.T) {
	const (
		pgID = "dpg-c185th5c2rvvnhbfiltg"
		kvID = "red-c185th5c2rvvnhbfiltg"
	)
	base := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC).Unix()
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		var result string
		switch {
		case strings.Contains(q, "container_cpu_usage_seconds_total"):
			result = fmt.Sprintf(`[
			  {"metric":{"pod":%q},"values":[[%d,"0.25"]]},
			  {"metric":{"pod":%q},"values":[[%d,"0.75"]]}]`, pgID+"-1", base, pgID+"-2", base)
		case strings.Contains(q, "kube_pod_container_resource_limits") && strings.Contains(q, `resource="cpu"`):
			result = fmt.Sprintf(`[
			  {"metric":{"pod":%q},"values":[[%d,"0.5"]]},
			  {"metric":{"pod":%q},"values":[[%d,"1"]]}]`, pgID+"-1", base, pgID+"-2", base)
		case strings.Contains(q, "redis_memory_used_bytes"):
			result = fmt.Sprintf(`[{"metric":{"pod":%q},"values":[[%d,"134217728"]]}]`, kvID+"-0", base)
		case strings.Contains(q, "kube_pod_container_resource_limits") && strings.Contains(q, `resource="memory"`):
			result = fmt.Sprintf(`[{"metric":{"pod":%q},"values":[[%d,"536870912"]]}]`, kvID+"-0", base)
		default:
			t.Errorf("unexpected PromQL: %q", q)
			result = `[]`
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":%s}}`, result)
	}))
	defer stub.Close()

	svc := newService(nil, nil, sampleDatabase(pgID, true), samplePaidKeyValue(kvID))
	svc.DatastoreResource = NewPrometheusDatastoreResourceSource(stub.URL, stub.Client())
	svc.KeyValueStats = NewPrometheusKeyValueStatsSource(stub.URL, stub.Client())
	start := time.Unix(base, 0).UTC()
	end := start.Add(5 * time.Minute)

	// Postgres CPU percentage filtered to replica 2: 0.75 / 1.0 = 75%.
	pgSeries, err := svc.datastoreAppMetric(context.Background(), MetricQuery{
		Metric: MetricCPU, Percentage: true, Instances: []string{pgID + "-2"},
		Start: start, End: end, Resolution: time.Minute,
	}, pgID)
	if err != nil || len(pgSeries) != 1 || pgSeries[0].Unit != unitPercentage || !closeTo(pgSeries[0].Points[0].Value, 75) {
		t.Fatalf("Postgres CPU percentage filtered = %+v, %v, want 75%%", pgSeries, err)
	}
	if pgSeries[0].Labels["resource"] != pgID || pgSeries[0].Labels["instance"] != ids.ServiceInstanceID(pgID, pgID+"-2") {
		t.Errorf("Postgres labels = %+v, want canonical resource & instance", pgSeries[0].Labels)
	}

	// Key Value memory percentage: 128MiB / 512MiB = 25%.
	kvSeries, err := svc.datastoreAppMetric(context.Background(), MetricQuery{
		Metric: MetricMemory, Percentage: true,
		Start: start, End: end, Resolution: time.Minute,
	}, kvID)
	if err != nil || len(kvSeries) != 1 || kvSeries[0].Unit != unitPercentage || !closeTo(kvSeries[0].Points[0].Value, 25) {
		t.Fatalf("KV memory percentage = %+v, %v, want 25%%", kvSeries, err)
	}
}

// TestDatastoreAppMetricGuardsRunAuthzThenFiltersThenBackend: the datastore
// App-metric verb judges guards in the service verb's order (window, then
// authorization, then filter refusal, then the backend read). An unknown
// resource with a garbage filter reads the authorization refusal (404/403),
// never a 400 for the filter — like metricsInWindow reads an unknown app —
// and a refused host/path/groupBy filter never reaches a backend, so a
// failing store cannot turn the 400 into a backend error.
func TestDatastoreAppMetricGuardsRunAuthzThenFiltersThenBackend(t *testing.T) {
	const pgID = "dpg-c185th5c2rvvnhbguard"
	svc := newService(nil, nil, sampleDatabase(pgID, false))
	storeCalls := 0
	svc.DatastoreResource = func(_ context.Context, _ DatastoreResourceRequest) ([]MetricSeries, error) {
		storeCalls++
		return nil, fmt.Errorf("store exploded")
	}
	ctx := context.Background()

	// Authorization before filter validation: an unknown resource with a
	// garbage statusCode must read the authorization refusal, not a 400.
	if _, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, StatusCodes: []string{"bogus"}}, "dpg-does-not-exist"); errors.Is(err, core.ErrBadRequest) ||
		(!errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden)) {
		t.Errorf("unknown datastore + garbage statusCode = %v, want the authorization refusal (not ErrBadRequest)", err)
	}

	// Filter validation before any backend: host, path and aggregateBy=host
	// on a metric with no such axis 400 without calling the store, even
	// though the wired store would fail.
	for _, q := range []MetricQuery{
		{Metric: MetricCPU, Hosts: []string{"example.com"}},
		{Metric: MetricCPU, Paths: []string{"/api/*"}},
		{Metric: MetricCPU, GroupBy: groupByHost},
		{Metric: MetricMemory, Hosts: []string{"example.com"}, Paths: []string{"/api/*"}},
	} {
		if _, err := svc.datastoreAppMetric(ctx, q, pgID); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%+v = %v, want ErrBadRequest", q, err)
		}
	}
	// An invalid statusCode on a known resource still 400s.
	if _, err := svc.datastoreAppMetric(ctx, MetricQuery{Metric: MetricCPU, StatusCodes: []string{"bogus"}}, pgID); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("known datastore + garbage statusCode = %v, want ErrBadRequest", err)
	}
	if storeCalls != 0 {
		t.Errorf("refused datastore filters reached the backend %d times, want 0", storeCalls)
	}
}

// TestActiveConnectionsGuardsRunAuthzThenValidation: the active-connections
// verb judges guards in authz-first order (authorization, then window and
// kind/percentage validation, then the backend read — like Metrics and
// datastoreAppMetric). An unauthorized caller naming a service-kind resource,
// an inverted window, or percentage reads the authorization refusal (403/404),
// never a 400. Otherwise the window, kind ("srv-" is not a Postgres or Key
// Value id), and percentage answers become an authorization oracle.
func TestActiveConnectionsGuardsRunAuthzThenValidation(t *testing.T) {
	const (
		pgID  = "dpg-c185th5c2rvvnhbconn1"
		srvID = "srv-c185th5c2rvvnhbconn2"
	)
	svc := newService(nil, nil, sampleDatabase(pgID, false), sampleApp(srvID))
	storeCalls := 0
	svc.DBConnections = func(context.Context, DBConnectionsRequest) ([]MetricSeries, error) {
		storeCalls++
		return nil, fmt.Errorf("store exploded")
	}
	svc.KeyValueStats = func(context.Context, KeyValueStatsRequest) ([]MetricSeries, error) {
		storeCalls++
		return nil, fmt.Errorf("store exploded")
	}
	// Deny every relation: the caller may read nothing.
	svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	now := time.Now().UTC().Truncate(time.Second)

	// Authorization before window validation: a denied caller with an inverted
	// window reads the authorization refusal, not the window 400.
	inverted := MetricQuery{Start: now, End: now.Add(-time.Hour), Resolution: time.Minute}
	if _, err := svc.activeConnections(ctx, inverted, pgID); errors.Is(err, core.ErrBadRequest) ||
		(!errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden)) {
		t.Errorf("denied inverted-window active-connections = %v, want the authorization refusal (not ErrBadRequest)", err)
	}
	// Control: an authorized caller with an inverted window still reads 400
	// without reaching any backend.
	allowedSvc := newService(nil, nil, sampleDatabase(pgID, false))
	allowedSvc.DBConnections = svc.DBConnections
	if _, err := allowedSvc.activeConnections(ctx, inverted, pgID); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("authorized inverted-window active-connections = %v, want ErrBadRequest", err)
	}
	// Authorization before the kind: a denied caller naming a service-kind
	// resource reads the authorization refusal, not its answer.
	if _, err := svc.activeConnections(ctx, MetricQuery{}, srvID); errors.Is(err, core.ErrBadRequest) ||
		(!errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden)) {
		t.Errorf("denied service-kind active-connections = %v, want the authorization refusal (not ErrBadRequest)", err)
	}
	// Authorization before percentage validation: a denied percentage read
	// of an unknown database reads the authorization refusal, not the
	// percentage 400.
	if _, err := svc.activeConnections(ctx, MetricQuery{Percentage: true}, "dpg-does-not-exist"); errors.Is(err, core.ErrBadRequest) ||
		(!errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrForbidden)) {
		t.Errorf("denied percentage active-connections = %v, want the authorization refusal (not ErrBadRequest)", err)
	}
	if storeCalls != 0 {
		t.Errorf("denied active-connections reached the backend %d times, want 0", storeCalls)
	}

	// Controls on an authorized caller: a service answers no series, as
	// Render's answers it [] (w6/342), the percentage refusal stays a 400,
	// and neither reaches a backend.
	open := newService(nil, nil, sampleDatabase(pgID, false), sampleApp(srvID))
	open.DBConnections = svc.DBConnections
	open.KeyValueStats = svc.KeyValueStats
	if series, err := open.activeConnections(context.Background(), MetricQuery{}, srvID); err != nil || len(series) != 0 {
		t.Errorf("authorized service-kind active-connections = %v %v, want no series", series, err)
	}
	if _, err := open.activeConnections(context.Background(), inverted, srvID); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("authorized service-kind active-connections with an inverted window = %v, want ErrBadRequest", err)
	}
	if _, err := open.activeConnections(context.Background(), MetricQuery{Percentage: true}, pgID); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("authorized percentage active-connections = %v, want ErrBadRequest", err)
	}
	if storeCalls != 0 {
		t.Errorf("refused active-connections reached the backend %d times, want 0", storeCalls)
	}
}

// TestInstanceCountOnPrometheus evaluates the instance count of a datastore
// (w6/455) and of a service (w6/479) in Prometheus's engine: its own instances
// alone, 0 while none runs, as Render answers a suspended one, and no sample
// where nobody knows, since a node's cAdvisor or Prometheus itself was away. A
// gap in the monitoring must never read as a stopped service.
func TestInstanceCountOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	datastore := func(resource string) func(time.Duration) string {
		return func(resolution time.Duration) string {
			return promDatastoreResourceQuery(DatastoreResourceRequest{
				Kind: DatastoreDatabase, Namespace: "ns", Resource: resource, Container: postgresContainer,
				Metric: MetricInstanceCount, Resolution: resolution,
			})
		}
	}
	service := func(app string, zeroWhenNone bool) func(time.Duration) string {
		return func(resolution time.Duration) string {
			return promResourceQueryFor(ResourceMetricsRangeRequest{
				Namespace: "ns", App: app, NotBefore: time.Unix(1, 0), ZeroWhenNone: zeroWhenNone,
				Metric: MetricInstanceCount, Resolution: resolution,
			})
		}
	}
	pg, ha := datastore("pg"), datastore("ha")
	web, asleep, job := service("web", true), service("asleep", true), service("job", false)
	onA, onB := service("on-a", true), service("on-b", true)
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n")
	workingSet := func(namespace, pod, container string) string {
		return fmt.Sprintf(`container_memory_working_set_bytes{namespace=%q,pod=%q,container=%q}`, namespace, pod, container)
	}
	for _, s := range []struct{ series, values string }{
		// Node b's cAdvisor answers no scrape from 8m to 11m45s. Prometheus
		// stops at 14m and starts at 20m, and reads node a 15 seconds before
		// node b each time, and kube-state-metrics with node a.
		{`up{job="kubernetes-cadvisor",node="a"}`, "1x55 _x24 1x16"},
		{`up{job="kubernetes-cadvisor",node="b"}`, "1x31 0x15 1x8 _x24 1x15"},
		{`kube_node_info{node="a"}`, "1x55 _x24 1x16"},
		{`kube_node_info{node="b"}`, "1x55 _x24 1x16"},
		{`up{job="bex-api"}`, "0x96"},
		// pg and web run until they are suspended at 3m, sidecar and all.
		{workingSet("ns", "pg-1", "postgres"), "5x12"},
		{workingSet("ns", "pg-1", "plugin-barman-cloud"), "5x12"},
		{workingSet("ns", "web-5f6d7c8b9-abcde", "app"), "5x12"},
		{workingSet("ns", "web-5f6d7c8b9-fghij", "app"), "5x12"},
		// ha is a primary and a standby.
		{workingSet("ns", "ha-1", "postgres"), "5x56"},
		{workingSet("ns", "ha-2", "postgres"), "5x56"},
		// Each of these runs all along. A sample carries cAdvisor's time, here
		// 30 seconds before its scrape's, but for on-b's from 20m.
		{workingSet("ns", "on-a-5f6d7c8b9-abcde", "app"), "5x53 _x24 5x18"},
		{workingSet("ns", "on-b-5f6d7c8b9-abcde", "app"), "5x29 _x16 5x8 _x26 5x15"},
		// A cron job's run.
		{workingSet("ns", "job-29000000-abcde", "app"), "5x12"},
		// None of these is an instance of pg, web or asleep.
		{workingSet("ns", "pg-1-initdb-x2k4p", "postgres"), "5x56"},
		{workingSet("ns", "pg-extra-1", "postgres"), "5x56"},
		{workingSet("other", "pg-1", "postgres"), "5x56"},
		{workingSet("ns", "web-api-5f6d7c8b9-abcde", "app"), "5x56"},
		{workingSet("other", "asleep-5f6d7c8b9-abcde", "app"), "5x56"},
	} {
		fmt.Fprintf(&b, "      - series: '%s'\n        values: '%s'\n", s.series, s.values)
	}
	b.WriteString("    promql_expr_test:\n")
	const unknown = -1
	for _, tc := range []struct {
		at    string
		count func(time.Duration) string
		step  time.Duration
		want  float64
	}{
		{"2m", pg, time.Minute, 1},
		{"6m", pg, time.Minute, 0},
		// A coarse step holds the most instances that ran inside it.
		{"6m", pg, 5 * time.Minute, 1},
		{"10m", pg, time.Minute, unknown},
		{"13m30s", pg, time.Minute, 0},
		{"17m", pg, time.Minute, unknown},
		{"2m", ha, time.Minute, 2},
		// An instance that reports counts, whichever node is away.
		{"10m", ha, time.Minute, 2},

		{"2m", web, time.Minute, 2},
		{"6m", web, time.Minute, 0},
		{"6m", web, 5 * time.Minute, 2},
		{"13m30s", web, 5 * time.Minute, 0},
		{"10m", web, time.Minute, unknown},
		{"10m", web, 5 * time.Minute, unknown},
		{"6m", asleep, time.Minute, 0},
		// A service that runs is never 0: not as its node goes away, nor as
		// Prometheus stops, when its samples run out before its node's
		// scrapes, nor as Prometheus starts, when only node a has a sample.
		{"10m", onA, time.Minute, 1},
		{"9m10s", onB, time.Minute, unknown},
		{"10m", onB, time.Minute, unknown},
		{"13m30s", onB, time.Minute, 1},
		{"14m50s", onA, time.Minute, unknown},
		{"15m10s", onB, time.Minute, unknown},
		{"17m", onA, time.Minute, unknown},
		{"20m5s", onA, time.Minute, 1},
		{"20m5s", onB, time.Minute, unknown},
		{"20m5s", asleep, time.Minute, unknown},
		{"20m30s", onB, time.Minute, 1},
		{"20m30s", asleep, time.Minute, 0},
		// A cron job is not counted between its runs.
		{"2m", job, time.Minute, 1},
		{"6m", job, time.Minute, unknown},
	} {
		fmt.Fprintf(&b, "      - expr: '%s'\n        eval_time: %s\n        exp_samples:\n", tc.count(tc.step), tc.at)
		if tc.want != unknown {
			fmt.Fprintf(&b, "          - labels: '{}'\n            value: %g\n", tc.want)
		}
	}
	runPromtoolTests(t, promtool, b.String())
}
