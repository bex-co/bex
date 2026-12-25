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
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func sampleAppWithAutoscaling(name string, as *appv1alpha1.AutoscalingSpec) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Tier = "starter"
	a.Spec.Autoscaling = as
	return a
}

func int32p(v int32) *int32 { return &v }

func sampleDatabase(name string, ha bool) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, HighAvailabilityEnabled: ha},
	}
}

func sampleKeyValue(name string) *appv1alpha1.KeyValue {
	return &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
	}
}

// samplePaidKeyValue is a disk-backed Key Value (starter plan), for tests that
// exercise PVC/disk or container-sourced memory_limit paths. Free stores are
// in memory since w4/m726 (storageGB 0, 25 MiB plan RAM).
func samplePaidKeyValue(name string) *appv1alpha1.KeyValue {
	kv := sampleKeyValue(name)
	kv.Spec.Plan = "starter"
	return kv
}

// --- t001: autoscale-target ---

func TestAutoscaleTargetPresentAndOmitted(t *testing.T) {
	svc := newService(nil, nil,
		sampleAppWithAutoscaling("web", &appv1alpha1.AutoscalingSpec{
			Enabled: true, TargetCPUPercent: int32p(70), TargetMemoryPercent: int32p(80),
		}),
		sampleApp("plain"),
		sampleAppWithAutoscaling("disabled", &appv1alpha1.AutoscalingSpec{Enabled: false, TargetCPUPercent: int32p(70)}),
		sampleAppWithAutoscaling("cpu-only", &appv1alpha1.AutoscalingSpec{Enabled: true, TargetCPUPercent: int32p(60)}),
	)

	cpu, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPUTarget})
	if err != nil || len(cpu) != 1 || cpu[0].Unit != unitPercentage || cpu[0].Points[0].Value != 70 {
		t.Fatalf("cpu_target with autoscaling enabled: %v %+v", err, cpu)
	}
	mem, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricMemoryTarget})
	if err != nil || len(mem) != 1 || mem[0].Points[0].Value != 80 {
		t.Fatalf("memory_target with autoscaling enabled: %v %+v", err, mem)
	}

	// No autoscaling configured at all => omitted, not a fake zero.
	none, err := svc.Metrics(context.Background(), MetricQuery{App: "plain", Metric: MetricCPUTarget})
	if err != nil || len(none) != 0 {
		t.Errorf("no autoscaling spec should omit cpu_target: %v %+v", err, none)
	}

	// Autoscaling configured but disabled => omitted.
	disabled, err := svc.Metrics(context.Background(), MetricQuery{App: "disabled", Metric: MetricCPUTarget})
	if err != nil || len(disabled) != 0 {
		t.Errorf("disabled autoscaling should omit cpu_target: %v %+v", err, disabled)
	}

	// CPU target configured, memory target not => memory_target omitted.
	cpuOnlyMem, err := svc.Metrics(context.Background(), MetricQuery{App: "cpu-only", Metric: MetricMemoryTarget})
	if err != nil || len(cpuOnlyMem) != 0 {
		t.Errorf("unset memory target should be omitted, not faked: %v %+v", err, cpuOnlyMem)
	}
}

func TestAutoscaleTargetsRequireAnEligibleRunningService(t *testing.T) {
	for _, tc := range []struct {
		name, serviceType, tier, servedTier string
		want                                int
	}{
		{name: "paid web", serviceType: appv1alpha1.TypeWebService, tier: "starter", want: 1},
		{name: "paid private", serviceType: appv1alpha1.TypePrivateService, tier: "starter", want: 1},
		{name: "paid worker", serviceType: appv1alpha1.TypeBackgroundWorker, tier: "starter", want: 1},
		{name: "free", serviceType: appv1alpha1.TypeWebService, tier: "free"},
		{name: "untiered legacy App", want: 1},
		{name: "pending paid upgrade", tier: "starter", servedTier: "free"},
		{name: "cron", serviceType: appv1alpha1.TypeCronJob, tier: "starter"},
		{name: "static", serviceType: appv1alpha1.TypeStaticSite, tier: "starter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleAppWithAutoscaling("app", &appv1alpha1.AutoscalingSpec{
				Enabled: true, TargetCPUPercent: int32p(70), TargetMemoryPercent: int32p(80),
			})
			app.Spec.Type, app.Spec.Tier, app.Status.ServedTier = tc.serviceType, tc.tier, tc.servedTier
			svc := newService(nil, nil, app)
			for _, metric := range []string{MetricCPUTarget, MetricMemoryTarget} {
				series, err := svc.Metrics(t.Context(), MetricQuery{App: app.Name, Metric: metric})
				if err != nil || len(series) != tc.want {
					t.Fatalf("%s: got %d series, want %d: %v", metric, len(series), tc.want, err)
				}
			}
		})
	}
}

// --- t002: disk usage ---

// staticDiskUsage serves a fixed disk-USED series regardless of the request.
// Capacity no longer routes through the source (w4/m91) — it is the datastore's
// logical size — so this only ever answers the used series.
func staticDiskUsage(used []MetricSeries) DiskUsageSource {
	return func(_ context.Context, _ DiskUsageRequest) ([]MetricSeries, error) {
		return used, nil
	}
}

func TestDatastoreDiskUsageForDatabaseAndKeyValue(t *testing.T) {
	used := []MetricSeries{{Labels: map[string]string{"instance": "pg-1"}, Points: []MetricPoint{{Value: 1 << 20}}}}
	starter := sampleKeyValue("kv-starter")
	starter.Spec.Plan = "starter"
	svc := newService(nil, nil, sampleDatabase("pg", false), sampleKeyValue("kv"), starter)
	svc.DiskUsage = staticDiskUsage(used)

	dbSeries, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDisk})
	if err != nil || len(dbSeries) != 1 || dbSeries[0].Points[0].Value != 1<<20 {
		t.Fatalf("database disk usage: %v %+v", err, dbSeries)
	}
	// disk_capacity is now the datastore's logical StorageGB (the plan-default
	// size here), converted to bytes — not the physical PVC the source reports.
	kvSeries, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "kv-starter", Metric: MetricDiskCapacity})
	starterTier, _ := tiers.Valkey.ByID("starter")
	wantKV := float64(starterTier.StorageGB) * bytesPerGiB
	if err != nil || len(kvSeries) != 1 || kvSeries[0].Points[0].Value != wantKV {
		t.Fatalf("keyvalue disk capacity: %v %+v (want %v)", err, kvSeries, wantKV)
	}
	// A Free store is in memory (w4/m726): no disk, so no capacity line, as
	// Render's Free disk chart has no data.
	if free, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "kv", Metric: MetricDiskCapacity}); err != nil || len(free) != 0 {
		t.Fatalf("in-memory keyvalue disk capacity: %v %+v, want none", err, free)
	}
}

func TestDatastoreDiskUsagePVCPattern(t *testing.T) {
	// A Postgres's disk is its own cluster's volumes, the HA standby's
	// included; each read replica's are its own (w6/m871).
	replica := appv1alpha1.ReadReplicaClusterName("pg", "a")
	pattern := regexp.MustCompile(pvcPattern(DatastoreDatabase, "pg"))
	for name, want := range map[string]bool{
		"pg-1": true, "pg-12": true, replica + "-1": false,
		"pg-pooler-1": false, "pgx-1": false, "pg-ro-a-1": false, "pg-r-1": false,
	} {
		if got := pattern.MatchString(name); got != want {
			t.Errorf("database pvc pattern %s matches %q = %v, want %v", pattern, name, got, want)
		}
	}
	replicaPattern := regexp.MustCompile(pvcPattern(DatastoreDatabase, replica))
	for name, want := range map[string]bool{replica + "-1": true, "pg-1": false, "pg-2": false} {
		if got := replicaPattern.MatchString(name); got != want {
			t.Errorf("replica pvc pattern %s matches %q = %v, want %v", replicaPattern, name, got, want)
		}
	}
	if got, want := pvcPattern(DatastoreKeyValue, "kv"), `^data-kv-\d+$`; got != want {
		t.Errorf("keyvalue pvc pattern = %q, want %q", got, want)
	}
}

func TestDatastoreMetricsUnavailableWithoutSource(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("pg", false))
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDisk}); err != core.ErrMetricsUnavailable {
		t.Errorf("disk without source => ErrMetricsUnavailable, got %v", err)
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "nope", Metric: MetricDisk}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown database => ErrNotFound, got %v", err)
	}
}

// --- t003: DB active connections ---

func TestDatastoreDBConnectionsRealData(t *testing.T) {
	var got DBConnectionsRequest
	svc := newService(nil, nil, sampleDatabase("pg", false))
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		got = req
		return []MetricSeries{{Labels: map[string]string{"instance": "pg-1"}, Unit: unitCount, Points: []MetricPoint{{Value: 12}}}}, nil
	}

	series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDBConnections})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 12 || series[0].Unit != unitCount {
		t.Fatalf("db_connections: %v %+v", err, series)
	}
	if got.Cluster != "pg" {
		t.Errorf("source should receive the Database name as Cluster, got %q", got.Cluster)
	}
}

func TestDatastoreDBConnectionsNotValidForKeyValue(t *testing.T) {
	svc := newService(nil, nil, sampleKeyValue("kv"))
	svc.DBConnections = func(context.Context, DBConnectionsRequest) ([]MetricSeries, error) {
		t.Fatal("db_connections source should never be called for a keyvalue resource")
		return nil, nil
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "kv", Metric: MetricDBConnections}); err == nil {
		t.Error("db_connections on a keyvalue resource should error")
	}
}

// --- w5/011: Key Value memory + connections (redis_exporter) ---

func TestDatastoreKeyValueMemoryAndConnections(t *testing.T) {
	var got KeyValueStatsRequest
	svc := newService(nil, nil, sampleKeyValue("cache"))
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		got = req
		unit := unitBytes
		if req.Dimension == "connections" {
			unit = unitCount
		}
		return []MetricSeries{{Labels: map[string]string{"instance": "cache-0"}, Unit: unit, Points: []MetricPoint{{Value: 4096}}}}, nil
	}

	mem, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "cache", Metric: MetricKVMemory})
	if err != nil || len(mem) != 1 || mem[0].Unit != unitBytes {
		t.Fatalf("kv_memory: %v %+v", err, mem)
	}
	if got.Dimension != "memory" || got.Resource != "cache" {
		t.Errorf("memory request = %+v", got)
	}

	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "cache", Metric: MetricKVConnections}); err != nil {
		t.Fatalf("kv_connections: %v", err)
	}
	if got.Dimension != "connections" {
		t.Errorf("connections dimension = %q", got.Dimension)
	}
}

func TestDatastoreKeyValueMetricsNotValidForDatabase(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("pg", false))
	svc.KeyValueStats = func(context.Context, KeyValueStatsRequest) ([]MetricSeries, error) {
		t.Fatal("kv stats source should never be called for a database resource")
		return nil, nil
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricKVMemory}); err == nil {
		t.Error("kv_memory on a database resource should error")
	}
}

func TestDatastoreKeyValueMetricsUnavailableWithoutSource(t *testing.T) {
	svc := newService(nil, nil, sampleKeyValue("cache")) // KeyValueStats nil
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "cache", Metric: MetricKVConnections}); err != core.ErrMetricsUnavailable {
		t.Errorf("no source => ErrMetricsUnavailable, got %v", err)
	}
}

// --- t004: replication lag, read replicas only (w6/m871) ---

// Render charts the lag of read replicas only: a Postgres without one, with
// or without an HA standby, answers no series and never queries the source
// (the fake-zero the gate avoids).
func TestReplicationLagOmittedWithoutReadReplicas(t *testing.T) {
	for _, ha := range []bool{false, true} {
		svc := newService(nil, nil, sampleDatabase("pg", ha))
		svc.ReplicationLag = func(context.Context, ReplicationLagRequest) ([]MetricSeries, error) {
			t.Fatal("replication-lag source must not be called without a read replica")
			return nil, nil
		}
		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricReplicationLag})
		if err != nil || len(series) != 0 {
			t.Fatalf("ha=%v: replication_lag without a read replica should be omitted (nil, no error): %v %+v", ha, err, series)
		}
	}
}

func TestReplicationLagUnavailableWithReadReplicasButNoSource(t *testing.T) {
	db := sampleDatabase("pg", true)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}}
	svc := newService(nil, nil, db)
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: MetricReplicationLag}); err != core.ErrMetricsUnavailable {
		t.Errorf("a read replica but no source => ErrMetricsUnavailable, got %v", err)
	}
}

// w34/011, w6/m871: a Postgres with read replicas serves one replication_lag
// series per replica across REST, GraphQL and MCP, and reports
// ErrMetricsUnavailable when no Prometheus source is wired.
func TestReplicationLagServedForNonHAWithReadReplicasAcrossSurfaces(t *testing.T) {
	const dbID = "dpg-nonhareplica00000000"
	db := sampleDatabase(dbID, false)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}
	replicaPodA := appv1alpha1.ReadReplicaClusterName(dbID, "a") + "-1"
	replicaPodB := appv1alpha1.ReadReplicaClusterName(dbID, "b") + "-1"

	svc := newService(nil, nil, db)
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: dbID, Metric: MetricReplicationLag}); err != core.ErrMetricsUnavailable {
		t.Fatalf("read replicas without source => ErrMetricsUnavailable, got %v", err)
	}

	var gotReq ReplicationLagRequest
	svc.ReplicationLag = func(_ context.Context, req ReplicationLagRequest) ([]MetricSeries, error) {
		gotReq = req
		return []MetricSeries{
			{Labels: map[string]string{"resource": dbID, "instance": replicaPodA}, Unit: unitSeconds, Points: []MetricPoint{{Timestamp: "2026-11-23T00:00:00Z", Value: 0.3}}},
			{Labels: map[string]string{"resource": dbID, "instance": replicaPodB}, Unit: unitSeconds, Points: []MetricPoint{{Timestamp: "2026-11-23T00:00:00Z", Value: 1.2}}},
		}, nil
	}

	// Shared verb.
	verbSeries, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: dbID, Metric: MetricReplicationLag})
	if err != nil || len(verbSeries) != 2 || verbSeries[0].Points[0].Value != 0.3 || verbSeries[1].Points[0].Value != 1.2 {
		t.Fatalf("verb replication_lag for non-HA with read replicas: %v %+v", err, verbSeries)
	}
	wantClusters := []string{appv1alpha1.ReadReplicaClusterName(dbID, "a"), appv1alpha1.ReadReplicaClusterName(dbID, "b")}
	slices.Sort(wantClusters)
	if !slices.Equal(gotReq.Clusters, wantClusters) || gotReq.Namespace != "default" {
		t.Errorf("source request = %+v, want the replicas' clusters %v in namespace default", gotReq, wantClusters)
	}
	if verbSeries[0].Labels[LabelReplica] != "a" || verbSeries[1].Labels[LabelReplica] != "b" {
		t.Errorf("verb replica labels = %v, %v; want a, b", verbSeries[0].Labels, verbSeries[1].Labels)
	}

	// REST /v1/metrics/replication-lag.
	rec := serveREST(svc, "/v1/metrics/replication-lag?resource="+dbID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST replication-lag => %d %s", rec.Code, rec.Body.String())
	}
	restSeries := seriesFrom(t, rec.Body.Bytes())
	if len(restSeries) != 2 || restSeries[0].Values[0].Value != 0.3 || restSeries[1].Values[0].Value != 1.2 {
		t.Fatalf("REST replication-lag series = %+v", restSeries)
	}
	for i, name := range []string{"a", "b"} {
		labels := restSeries[i].Labels
		if labelValue(labels, LabelResource) != dbID || labelValue(labels, "instance") == "" ||
			labelValue(labels, "host") != core.ReadReplicaID(dbID, name) || labelValue(labels, LabelReplica) != "" {
			t.Errorf("REST replica %s labels = %+v, want its host ID", name, labels)
		}
	}

	// GraphQL datastoreMetrics(name: REPLICATION_LAG).
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `{ datastoreMetrics(query: {kind: "database", resource: "` + dbID + `", name: "REPLICATION_LAG"}) { unit labels { field value } values { value } } }`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL replication_lag errors: %v", res.Errors)
	}
	gqlList := res.Data.(map[string]any)["datastoreMetrics"].([]any)
	if len(gqlList) != 2 {
		t.Fatalf("GraphQL replication_lag len = %d, want 2: %+v", len(gqlList), gqlList)
	}
	if got := gqlList[0].(map[string]any)["values"].([]any)[0].(map[string]any)["value"].(float64); got != 0.3 {
		t.Errorf("GraphQL first replica lag = %v, want 0.3", got)
	}
	for i, want := range []string{"a", "b"} {
		if got := gqlLabel(gqlList[i], LabelReplica); got != want {
			t.Errorf("GraphQL series %d replica label = %q, want %q", i, got, want)
		}
	}

	// MCP get_datastore_metrics.
	cs := mcpSession(t, svc)
	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_datastore_metrics",
		Arguments: map[string]any{
			"resourceId":  dbID,
			"metricTypes": []string{MetricReplicationLag},
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP get_datastore_metrics: err=%v isError=%v", err, mcpRes != nil && mcpRes.IsError)
	}
	var mcpOut datastoreMetricsResult
	b, _ := json.Marshal(mcpRes.StructuredContent)
	if err := json.Unmarshal(b, &mcpOut); err != nil {
		t.Fatalf("MCP structured content: %v", err)
	}
	if len(mcpOut.Series) != 2 || mcpOut.Series[0].Points[0].Value != 0.3 || mcpOut.Series[1].Points[0].Value != 1.2 {
		t.Fatalf("MCP replication_lag series = %+v", mcpOut.Series)
	}
	for i, name := range []string{"a", "b"} {
		labels := mcpOut.Series[i].Labels
		if _, oldLabel := labels[LabelReplica]; oldLabel || labels["host"] != core.ReadReplicaID(dbID, name) {
			t.Errorf("MCP replica %s labels = %v, want its host ID", name, labels)
		}
	}
}

func TestReplicationApplyLagScopesBothReplicaViewsAcrossSurfaces(t *testing.T) {
	const dbID = "dpg-nonhareplica00000000"
	db := sampleDatabase(dbID, false)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}
	replicaA := core.ReadReplicaID(dbID, "a")
	clusterA := appv1alpha1.ReadReplicaClusterName(dbID, "a")
	clusterB := appv1alpha1.ReadReplicaClusterName(dbID, "b")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		if !strings.Contains(query, `namespace="default",cnpg_io_cluster="`+dbID+`",usename="streaming_replica",application_name=~"`) ||
			!strings.Contains(query, "replay_lag_seconds") || !strings.Contains(query, " - cnpg_pg_stat_replication_flush_lag_seconds") ||
			!strings.Contains(query, clusterA) {
			t.Errorf("unexpected Prometheus query: %s", query)
		}
		points := []string{fmt.Sprintf(`{"metric":{"application_name":%q},"values":[[%d,"4.1"]]}`, clusterA, fixedClock().Unix())}
		if strings.Contains(query, clusterB) {
			points = append(points, fmt.Sprintf(`{"metric":{"application_name":%q},"values":[[%d,"0.02"]]}`, clusterB, fixedClock().Unix()))
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[%s]}}`, strings.Join(points, ","))
	}))
	t.Cleanup(ts.Close)
	svc := newService(nil, nil, db)
	svc.ReplicationLag = NewPrometheusReplicationLagSource(ts.URL, ts.Client())
	for resource, count := range map[string]int{dbID: 2, replicaA: 1} {
		rec := serveREST(svc, "/v1/metrics/replication-apply-lag?resource="+resource)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST apply lag for %s: %d %s", resource, rec.Code, rec.Body.String())
		}
		series := seriesFrom(t, rec.Body.Bytes())
		if len(series) != count || series[0].Unit != unitSeconds || series[0].Values[0].Value != 4.1 ||
			labelValue(series[0].Labels, "host") != replicaA || labelValue(series[0].Labels, LabelReplica) != "" ||
			labelValue(series[0].Labels, LabelResource) != resource {
			t.Errorf("REST apply lag for %s: %+v", resource, series)
		}
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(`{
			primary: datastoreMetrics(query: {kind: "database", resource: %q, name: "DATABASE_REPLICATION_APPLY_LAG"}) {
				unit labels { field value } values { value }
			}
			replica: metrics(query: {name: "DATABASE_REPLICATION_APPLY_LAG", filters: [
				{field: "RESOURCE", values: [%q]}, {field: "CUSTOM", values: [%q]}
			]}) { series { unit labels { field value } values { value } } }
		}`, dbID, dbID, replicaA+"-.*"),
	})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL apply lag: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	primary := data["primary"].([]any)
	replica := data["replica"].(map[string]any)["series"].([]any)
	if len(primary) != 2 || gqlLabel(primary[1], LabelReplica) != "b" ||
		len(replica) != 1 || gqlLabel(replica[0], "CUSTOM") != replicaA || gqlLabel(replica[0], "HOST") != replicaA ||
		replica[0].(map[string]any)["values"].([]any)[0].(map[string]any)["value"] != 4.1 {
		t.Errorf("GraphQL apply lag: %+v", data)
	}
	cs := mcpSession(t, svc)
	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_datastore_metrics", Arguments: map[string]any{
			"resourceId": replicaA, "metricTypes": []string{MetricReplicationApplyLag},
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP apply lag: result=%+v err=%v", mcpRes, err)
	}
	var out datastoreMetricsResult
	b, _ := json.Marshal(mcpRes.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Series) != 1 || out.Series[0].Labels["host"] != replicaA || out.Series[0].Labels[LabelReplica] != "" || out.Series[0].Points[0].Value != 4.1 {
		t.Errorf("MCP apply lag: %+v", out)
	}
}

// gqlLabel is a GraphQL series' label value by field, "" when it has none.
func gqlLabel(series any, field string) string {
	for _, l := range series.(map[string]any)["labels"].([]any) {
		if label := l.(map[string]any); label["field"] == field {
			value, _ := label["value"].(string)
			return value
		}
	}
	return ""
}

// --- w5/m71: matchers derive from the resolved CR's metadata.name ---

// The datastore-metrics identifier contract: `resource` is the CR name (the
// typed id), and every Prometheus matcher is built from the authorized CR's
// metadata.name — never from a display name or a raw input the finder didn't
// resolve. These tests pin both halves: an id-named CR yields id-derived
// matchers, and a display-name input fails closed (an explicit error, not the
// silent empty series the dashboard's empty charts hid — w5/044).
func TestDatastoreMatchersUseResolvedCRName(t *testing.T) {
	kv := samplePaidKeyValue("red-cache")
	kv.Spec.Name = "sessions-cache" // display name must never reach a matcher
	var gotDisk DiskUsageRequest
	var gotStats KeyValueStatsRequest
	svc := newService(nil, nil, kv)
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		gotDisk = req
		return nil, nil
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		gotStats = req
		return nil, nil
	}

	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "red-cache", Metric: MetricDisk}); err != nil {
		t.Fatalf("disk by id: %v", err)
	}
	if gotDisk.Resource != "red-cache" || gotDisk.PVCPattern != `^data-red-cache-\d+$` {
		t.Errorf("disk request = %+v, want resource red-cache + id-derived pvc pattern", gotDisk)
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "red-cache", Metric: MetricKVMemory}); err != nil {
		t.Fatalf("kv_memory by id: %v", err)
	}
	if gotStats.Resource != "red-cache" {
		t.Errorf("kv stats request resource = %q, want the CR name red-cache", gotStats.Resource)
	}
}

func TestDatastoreDisplayNameFailsClosed(t *testing.T) {
	kv := sampleKeyValue("red-cache")
	kv.Spec.Name = "sessions-cache"
	svc := newService(nil, nil, kv)
	svc.DiskUsage = func(context.Context, DiskUsageRequest) ([]MetricSeries, error) {
		t.Fatal("a display-name input must never reach a source — fail closed before querying")
		return nil, nil
	}
	// The original dashboard bug (w5/044) sent Spec.Name here; it must be an
	// explicit lookup error, not silently-empty series.
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "sessions-cache", Metric: MetricDisk}); err == nil {
		t.Error("display-name resource should error (not empty series)")
	}
}

// --- REST fragment ---

func TestRESTDatastoreMetrics(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("pg", false))
	svc.DiskUsage = staticDiskUsage([]MetricSeries{{Labels: map[string]string{"instance": "pg-1"}, Unit: unitBytes, Points: []MetricPoint{{Value: 5}}}})

	var series []renderMetricSeries
	rec := serveREST(svc, "/v1/metrics/disk?resource=pg")
	if rec.Code != 200 {
		t.Fatalf("disk?resource=pg => %d, body %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &series)
	if len(series) != 1 || series[0].Values[0].Value != 5 {
		t.Fatalf("disk series: %+v", series)
	}

	if serveREST(svc, "/v1/metrics/disk").Code != 400 {
		t.Error("missing resource => 400")
	}
	if serveREST(svc, "/v1/metrics/disk?resource=nope").Code != 404 {
		t.Error("unknown database => 404")
	}
}

// w34/m589: repeatable resource arrays on Render's datastore REST endpoints
// (/disk-usage, /disk-capacity, /active-connections, /replication-lag),
// supporting mixed resource kinds, canonical resource labels, checkFanOut 400,
// and fail-closed per-resource authorization.
func TestRESTMultiResourceDatastoreMetrics(t *testing.T) {
	const (
		pgA = "dpg-aaaaaaaaaaaaaaaaaaaa"
		pgB = "dpg-bbbbbbbbbbbbbbbbbbbb"
		kvC = "red-cccccccccccccccccccc"
		srv = "srv-dddddddddddddddddddd"
	)
	dbA := pgWithStorage(pgA, "basic-1gb", 0, 0)
	dbA.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}}
	dbB := pgWithStorage(pgB, "basic-256mb", 0, 0)
	dbB.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}}
	kv := sampleKeyValue(kvC)
	kv.Spec.Plan = "free"
	kv.Spec.StorageGB = 2
	app := sampleAppWithDisk(srv, &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 7})
	app.Labels = map[string]string{core.LabelAppID: srv}

	// Foreign database owned by another workspace — must fail closed (403).
	foreignDB := sampleDatabase("dpg-ffffffffffffffffffff", true)
	foreignDB.Labels = map[string]string{core.LabelTenant: "tea-other"}

	svc := newService(nil, nil, dbA, dbB, kv, app, foreignDB)
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		val := float64(100)
		switch req.Resource {
		case pgA:
			val = 100
		case srv:
			val = 200
		case kvC:
			val = 300
		}
		// Intentionally omit "resource" label here to prove DatastoreMetrics
		// stamps the canonical resource label on every returned series.
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitBytes, Points: []MetricPoint{{Value: val}}}}, nil
	}
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Cluster + "-1"}, Unit: unitCount, Points: []MetricPoint{{Value: 11}}}}, nil
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitCount, Points: []MetricPoint{{Value: 22}}}}, nil
	}
	svc.ReplicationLag = func(_ context.Context, req ReplicationLagRequest) ([]MetricSeries, error) {
		val := 0.25
		if req.Clusters[0] == appv1alpha1.ReadReplicaClusterName(pgB, "a") {
			val = 0.75
		}
		return []MetricSeries{{Labels: map[string]string{"instance": req.Clusters[0] + "-1"}, Unit: unitSeconds, Points: []MetricPoint{{Value: val}}}}, nil
	}

	byResource := func(t *testing.T, body []byte) map[string]float64 {
		t.Helper()
		series := seriesFrom(t, body)
		out := make(map[string]float64, len(series))
		for _, s := range series {
			res := labelValue(s.Labels, LabelResource)
			if res == "" {
				t.Fatalf("series missing resource label: %+v", s)
			}
			out[res] = s.Values[0].Value
		}
		return out
	}

	// Mixed dpg- + srv- + red- on disk-usage (using deprecated service= alias too).
	rec := serveREST(svc, "/v1/metrics/disk-usage?resource="+pgA+"&resource="+kvC+"&service="+srv)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi disk-usage => %d %s", rec.Code, rec.Body)
	}
	gotDisk := byResource(t, rec.Body.Bytes())
	if gotDisk[pgA] != 100 || gotDisk[srv] != 200 || gotDisk[kvC] != 300 || len(gotDisk) != 3 {
		t.Errorf("multi disk-usage = %v, want {pgA:100, srv:200, kvC:300}", gotDisk)
	}

	// Mixed dpg- + srv- + red- on disk-capacity.
	rec = serveREST(svc, "/v1/metrics/disk-capacity?resource="+pgA+"&resource="+srv+"&resource="+kvC)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi disk-capacity => %d %s", rec.Code, rec.Body)
	}
	const gib = float64(bytesPerGiB)
	gotCap := byResource(t, rec.Body.Bytes())
	if gotCap[pgA] != 5*gib || gotCap[srv] != 7*gib || gotCap[kvC] != 2*gib || len(gotCap) != 3 {
		t.Errorf("multi disk-capacity = %v, want {pgA:5GiB, srv:7GiB, kvC:2GiB}", gotCap)
	}

	// Mixed dpg- + red- on active-connections.
	rec = serveREST(svc, "/v1/metrics/active-connections?resource="+pgA+"&resource="+kvC)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi active-connections => %d %s", rec.Code, rec.Body)
	}
	gotConn := byResource(t, rec.Body.Bytes())
	if gotConn[pgA] != 11 || gotConn[kvC] != 22 || len(gotConn) != 2 {
		t.Errorf("multi active-connections = %v, want {pgA:11, kvC:22}", gotConn)
	}
	// A service beside them adds no series, as Render's answers a service
	// [] (w6/342).
	rec = serveREST(svc, "/v1/metrics/active-connections?resource="+pgA+"&resource="+srv)
	if gotConn := byResource(t, rec.Body.Bytes()); rec.Code != http.StatusOK || gotConn[pgA] != 11 || len(gotConn) != 1 {
		t.Errorf("active-connections with service = %d %s, want pgA's series alone", rec.Code, rec.Body)
	}

	// Multi-resource replication-lag.
	rec = serveREST(svc, "/v1/metrics/replication-lag?resource="+pgA+"&resource="+pgB)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi replication-lag => %d %s", rec.Code, rec.Body)
	}
	gotLag := byResource(t, rec.Body.Bytes())
	if gotLag[pgA] != 0.25 || gotLag[pgB] != 0.75 || len(gotLag) != 2 {
		t.Errorf("multi replication-lag = %v, want {pgA:0.25, pgB:0.75}", gotLag)
	}
	// Key Value in replication-lag fails closed with 400.
	if rec := serveREST(svc, "/v1/metrics/replication-lag?resource="+pgA+"&resource="+kvC); rec.Code != http.StatusBadRequest {
		t.Errorf("replication-lag with kv = %d %s, want 400", rec.Code, rec.Body)
	}

	// Empty multi-resource response serializes as [] (never null).
	noHA := sampleDatabase("dpg-11111111111111111111", false)
	noHASvc := newService(nil, nil, noHA)
	rec = serveREST(noHASvc, "/v1/metrics/replication-lag?resource=dpg-11111111111111111111")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("empty replication-lag = %d %q, want 200 []", rec.Code, rec.Body.String())
	}

	// One Postgres named 51 times is read once, as Render reads it; 51
	// Postgres, each found and counted once, fail with 400
	// too_many_resources (w6/418).
	repeated := url.Values{"resource": slices.Repeat([]string{pgA}, maxMetricResources+1)}
	distinct := url.Values{}
	overObjs := []client.Object{}
	for i := 0; i <= maxMetricResources; i++ {
		id := fmt.Sprintf("dpg-%020d", i)
		distinct.Add("resource", id)
		overObjs = append(overObjs, sampleDatabase(id, true))
	}
	overSvc := newService(nil, nil, overObjs...)
	for _, path := range []string{"disk-usage", "disk-capacity", "active-connections", "replication-lag"} {
		once := serveREST(svc, "/v1/metrics/"+path+"?resource="+pgA)
		if rec := serveREST(svc, "/v1/metrics/"+path+"?"+repeated.Encode()); rec.Code != http.StatusOK || rec.Body.String() != once.Body.String() {
			t.Errorf("%s of one Postgres named 51 times = %d %s, want 200 %s", path, rec.Code, rec.Body, once.Body)
		}
		rec := serveREST(overSvc, "/v1/metrics/"+path+"?"+distinct.Encode())
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"too many resources requested (max 50, got 51)"`) {
			t.Errorf("over-cap %s = %d %s, want 400 %s", path, rec.Code, rec.Body, TooManyResourcesCode)
		}
	}

	// Fail-closed authorization: unknown second resource -> 404; forbidden second resource -> 403/404.
	if rec := serveREST(svc, "/v1/metrics/disk-usage?resource="+pgA+"&resource=dpg-zzzzzzzzzzzzzzzzzzzz"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown second resource = %d %s, want 404", rec.Code, rec.Body)
	}
	serveWithUser := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		mux.ServeHTTP(rec, req)
		return rec
	}
	// All-denied checker -> 403/404.
	svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	if rec := serveWithUser("/v1/metrics/disk-usage?resource=" + pgA + "&resource=" + pgB); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("forbidden resource list = %d %s, want 403 or 404", rec.Code, rec.Body)
	}
	// Selective denial: first resource (tea-mine) allowed, second (tea-other) forbidden -> 403 (never partial 200).
	dbA.Labels = map[string]string{core.LabelTenant: "tea-mine"}
	if err := svc.Client.Update(context.Background(), dbA); err != nil {
		t.Fatal(err)
	}
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-mine", members: map[string]bool{"tea-mine": true}}
	svc.Authz = denyResourceChecker{denyTenant: "tea-other"}
	if rec := serveWithUser("/v1/metrics/disk-usage?resource=" + pgA + "&resource=dpg-ffffffffffffffffffff"); rec.Code != http.StatusForbidden {
		t.Errorf("mixed authorized + forbidden resource list = %d %s, want 403", rec.Code, rec.Body)
	}
}

// TestRESTActiveConnectionsAuthorizesBeforeKindRefusal: the
// active-connections adapter judges authorization before it answers a
// service, like the verb does for its filters. An unauthorized caller naming
// a service-kind resource reads 403/404, never the service's empty answer —
// otherwise the split tells an unauthorized caller whether an id names a
// service.
func TestRESTActiveConnectionsAuthorizesBeforeKindRefusal(t *testing.T) {
	const srvID = "srv-eeeeeeeeeeeeeeeeeeee"
	app := sampleApp(srvID)
	app.Labels = map[string]string{core.LabelAppID: srvID}

	serveAs := func(svc *Service, path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		return rec
	}

	// Denied caller: authorization refusal, not the kind 400.
	denied := newService(nil, nil, app)
	denied.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	if rec := serveAs(denied, "/v1/metrics/active-connections?resource="+srvID); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied active-connections with service = %d %s, want 403 or 404", rec.Code, rec.Body)
	}

	// Control: an authorized caller reads no series, as Render answers a
	// service [] (w6/342).
	open := newService(nil, nil, app)
	if rec := serveAs(open, "/v1/metrics/active-connections?resource="+srvID); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("authorized active-connections with service = %d %s, want 200 []", rec.Code, rec.Body)
	}
}

// --- GraphQL fragment ---

func TestGraphQLDatastoreMetrics(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("pg", false))
	svc.DBConnections = func(context.Context, DBConnectionsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: unitCount, Points: []MetricPoint{{Value: 3}}}}, nil
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ datastoreMetrics(query: {resource: "pg", name: "DB_CONNECTIONS"}) { unit values { value } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	first := res.Data.(map[string]any)["datastoreMetrics"].([]any)[0].(map[string]any)
	if first["unit"] != unitCount || first["values"].([]any)[0].(map[string]any)["value"].(float64) != 3 {
		t.Errorf("db connections via graphql: %+v", first)
	}
}

// --- Prometheus source builders (no live backend) ---

func TestPrometheusDBConnectionsRoundTrip(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"pod":"pg-1"},"values":[[1000000,"3"]]}]}}`))
	}))
	defer ts.Close()
	series, err := NewPrometheusDBConnectionsSource(ts.URL, ts.Client())(context.Background(), DBConnectionsRequest{
		Namespace: "default", Cluster: "pg", Start: time.Unix(1_000_000, 0), End: time.Unix(1_000_120, 0), Resolution: 60 * time.Second,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 3 || series[0].Labels["instance"] != "pg-1" || series[0].Unit != unitCount {
		t.Fatalf("db connections roundtrip: %v %+v", err, series)
	}
}

func TestPrometheusReplicationLagRoundTrip(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"pod":"pg-2"},"values":[[1000000,"0.4"]]}]}}`))
	}))
	defer ts.Close()
	clusters := []string{appv1alpha1.ReadReplicaClusterName("pg", "a")}
	series, err := NewPrometheusReplicationLagSource(ts.URL, ts.Client())(context.Background(), ReplicationLagRequest{
		Namespace: "default", Clusters: clusters, Start: time.Unix(1_000_000, 0), End: time.Unix(1_000_120, 0), Resolution: 60 * time.Second,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 0.4 || series[0].Unit != unitSeconds {
		t.Fatalf("replication lag roundtrip: %v %+v", err, series)
	}
	wantQuery := promReplicationLagQuery("default", clusters)
	if gotQuery != wantQuery {
		t.Errorf("query = %q, want %q", gotQuery, wantQuery)
	}
	if !strings.Contains(gotQuery, "and on (pod) cnpg_pg_replication_in_recovery{") || !strings.Contains(gotQuery, "== 1)") {
		t.Errorf("replication lag query must exclude primary pod via cnpg_pg_replication_in_recovery == 1: %q", gotQuery)
	}
}

// TestReplicationLagQueryOnPrometheus evaluates promReplicationLagQuery in
// Prometheus's engine (`promtool test rules`) to prove only the named read
// replicas' clusters are read (w6/m871): the primary pod's 0 and the HA
// standby in the primary's cluster stay out, as do a replica not asked for
// and unrelated clusters.
func TestReplicationLagQueryOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	replicaCluster := appv1alpha1.ReadReplicaClusterName("pg", "a")
	replicaPod := replicaCluster + "-1"
	otherReplica := appv1alpha1.ReadReplicaClusterName("pg", "b")
	expr := promReplicationLagQuery("ns", []string{replicaCluster})
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 60s\ntests:\n  - interval: 60s\n    input_series:\n")
	for _, s := range []struct{ series, values string }{
		// Primary pod: CNPG reports lag=0 and in_recovery=0 -> must be excluded.
		{`cnpg_pg_replication_lag{namespace="ns",cnpg_io_cluster="pg",pod="pg-1"}`, "0x5"},
		{`cnpg_pg_replication_in_recovery{namespace="ns",cnpg_io_cluster="pg",pod="pg-1"}`, "0x5"},
		// HA standby pod: in recovery, but no read replica -> excluded.
		{`cnpg_pg_replication_lag{namespace="ns",cnpg_io_cluster="pg",pod="pg-2"}`, "0.25x5"},
		{`cnpg_pg_replication_in_recovery{namespace="ns",cnpg_io_cluster="pg",pod="pg-2"}`, "1x5"},
		// Read replica cluster pod: in_recovery=1 -> included.
		{fmt.Sprintf(`cnpg_pg_replication_lag{namespace="ns",cnpg_io_cluster=%q,pod=%q}`, replicaCluster, replicaPod), "1.5x5"},
		{fmt.Sprintf(`cnpg_pg_replication_in_recovery{namespace="ns",cnpg_io_cluster=%q,pod=%q}`, replicaCluster, replicaPod), "1x5"},
		// A replica not asked for -> excluded.
		{fmt.Sprintf(`cnpg_pg_replication_lag{namespace="ns",cnpg_io_cluster=%q,pod=%q}`, otherReplica, otherReplica+"-1"), "7x5"},
		{fmt.Sprintf(`cnpg_pg_replication_in_recovery{namespace="ns",cnpg_io_cluster=%q,pod=%q}`, otherReplica, otherReplica+"-1"), "1x5"},
		// Unrelated cluster with shared prefix -> must be excluded.
		{`cnpg_pg_replication_lag{namespace="ns",cnpg_io_cluster="pg-extra",pod="pg-extra-2"}`, "9.9x5"},
		{`cnpg_pg_replication_in_recovery{namespace="ns",cnpg_io_cluster="pg-extra",pod="pg-extra-2"}`, "1x5"},
	} {
		fmt.Fprintf(&b, "      - series: '%s'\n        values: '%s'\n", s.series, s.values)
	}
	b.WriteString("    promql_expr_test:\n")
	fmt.Fprintf(&b, "      - expr: '%s'\n        eval_time: 3m\n        exp_samples:\n", strings.ReplaceAll(expr, "'", "''"))
	fmt.Fprintf(&b, "          - labels: '{pod=%q}'\n            value: 1.5\n", replicaPod)
	runPromtoolTests(t, promtool, b.String())
}

func TestPrometheusDiskUsageRoundTrip(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"persistentvolumeclaim":"pg-1"},"values":[[1000000,"1048576"]]}]}}`))
	}))
	defer ts.Close()
	series, err := NewPrometheusDiskUsageSource(ts.URL, ts.Client())(context.Background(), DiskUsageRequest{
		Namespace: "default", Resource: "pg", PVCPattern: `^pg-\d+$`,
		Start: time.Unix(1_000_000, 0), End: time.Unix(1_000_120, 0), Resolution: 60 * time.Second,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 1048576 || series[0].Labels["instance"] != "pg-1" || series[0].Unit != unitBytes {
		t.Fatalf("disk usage roundtrip: %v %+v", err, series)
	}
}

func TestPrometheusKeyValueStatsRoundTrip(t *testing.T) {
	var gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"pod":"cache-0"},"values":[[1000000,"4096"]]}]}}`))
	}))
	defer ts.Close()
	series, err := NewPrometheusKeyValueStatsSource(ts.URL, ts.Client())(context.Background(), KeyValueStatsRequest{
		Namespace: "default", Resource: "cache", Dimension: "memory",
		Start: time.Unix(1_000_000, 0), End: time.Unix(1_000_120, 0), Resolution: 60 * time.Second,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 4096 || series[0].Labels["instance"] != "cache-0" || series[0].Labels["resource"] != "cache" || series[0].Unit != unitBytes {
		t.Fatalf("kv stats roundtrip: %v %+v", err, series)
	}
	if _, still := series[0].Labels["pod"]; still {
		t.Errorf("raw pod label should not leak: %+v", series[0].Labels)
	}
	if !strings.Contains(gotQuery, "redis_memory_used_bytes") || !strings.Contains(gotQuery, `pod=~"cache-[0-9]+"`) {
		t.Errorf("unexpected query: %q", gotQuery)
	}
}

// --- w1/m86: a service's attached persistent disk (ADR082 D6) ---

func sampleAppWithDisk(name string, disk *appv1alpha1.DiskSpec) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Disk = disk
	return a
}

// The claim a service's disk graph reads must be the claim the operator
// created. Both sides derive it from appv1alpha1.DiskPVCName, so this asserts
// the pattern the source actually receives — including for a name long enough
// to be truncated, which is where a hand-copied second spelling of the rule
// would silently return an empty graph instead of an error.
func TestDatastoreServiceDiskQueriesTheOperatorsClaimName(t *testing.T) {
	for _, name := range []string{"web", strings.Repeat("a", 70)} {
		var got DiskUsageRequest
		svc := newService(nil, nil, sampleAppWithDisk(name, &appv1alpha1.DiskSpec{
			Name: "data", MountPath: "/var/data", SizeGB: 10,
		}))
		svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
			got = req
			return []MetricSeries{{Labels: map[string]string{"instance": req.PVCPattern}, Unit: unitBytes, Points: []MetricPoint{{Value: 2048}}}}, nil
		}

		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
			Kind: DatastoreService, Resource: name, Metric: MetricDisk,
		})
		if err != nil || len(series) != 1 || series[0].Points[0].Value != 2048 {
			t.Fatalf("service disk: %v %+v", err, series)
		}
		want := `^` + regexp.QuoteMeta(appv1alpha1.DiskPVCName(name)) + `$`
		if got.PVCPattern != want {
			t.Errorf("pattern for %q: got %q, want %q", name, got.PVCPattern, want)
		}
		// No ordinal suffix: a disk-bearing service is capped at one instance,
		// so there is exactly one claim (unlike a datastore's `-\d+`).
		if strings.Contains(got.PVCPattern, `\d`) {
			t.Errorf("service disk pattern should name one claim, got %q", got.PVCPattern)
		}
		if got.Resource != name {
			t.Errorf("source should receive the app name, got %q", got.Resource)
		}
	}
}

// A diskless service is not an error — the Disk tab asks for the graph before
// it knows whether a disk exists, and a 4xx there would render as a failure
// rather than "no disk yet".
func TestDatastoreServiceWithoutADiskReportsNoSeries(t *testing.T) {
	svc := newService(nil, nil, sampleAppWithDisk("web", nil))
	svc.DiskUsage = func(context.Context, DiskUsageRequest) ([]MetricSeries, error) {
		t.Fatal("a service with no disk should never reach the PVC source")
		return nil, nil
	}
	series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
		Kind: DatastoreService, Resource: "web", Metric: MetricDisk,
	})
	if err != nil || series != nil {
		t.Fatalf("diskless service => (nil, nil), got %v %+v", err, series)
	}
}

// A service has no datastore process, so the datastore-process metrics are a
// caller error rather than an empty answer.
func TestDatastoreServiceRejectsNonDiskMetrics(t *testing.T) {
	svc := newService(nil, nil, sampleAppWithDisk("web", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}))
	for _, m := range []string{MetricDBConnections, MetricReplicationLag, MetricKVMemory, MetricKVConnections} {
		if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
			Kind: DatastoreService, Resource: "web", Metric: m,
		}); err == nil {
			t.Errorf("%s on a service resource should error", m)
		}
	}
}

// An unknown service is NotFound, not an empty graph — the same shape the
// Database path returns, so the dashboard's error handling is uniform.
func TestDatastoreServiceUnknownResourceIsNotFound(t *testing.T) {
	svc := newService(nil, nil, sampleAppWithDisk("web", nil))
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
		Kind: DatastoreService, Resource: "nope", Metric: MetricDisk,
	}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown service => ErrNotFound, got %v", err)
	}
}

// --- w4/m91: disk_capacity is the logical/billed size, not the physical PVC ---

// pgWithStorage builds a Database with an explicit plan, spec override, and
// allocated high-water so the logical-size resolution can be pinned exactly.
func pgWithStorage(name, plan string, specGB, allocatedGB int32) *appv1alpha1.Database {
	d := sampleDatabase(name, false)
	d.Spec.Plan = plan
	d.Spec.StorageGB = specGB
	d.Status.AllocatedStorageGB = allocatedGB
	return d
}

// physicalPVCSource answers any disk read with a fixed "physical PVC" capacity —
// the pre-w4/m91 kubelet_volume_stats_capacity_bytes value (a fixed 10 GiB
// Hetzner floor). Wiring it and still getting the logical size proves
// disk_capacity never reads the source: if it regressed to the kubelet series,
// every assertion below would see this bogus value instead.
func physicalPVCSource(capacityBytes float64) DiskUsageSource {
	return func(_ context.Context, _ DiskUsageRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": "pvc-0"}, Unit: unitBytes, Points: []MetricPoint{{Value: capacityBytes}}}}, nil
	}
}

func TestDiskCapacityIsLogicalSizeNotPhysicalPVC(t *testing.T) {
	const gib = float64(bytesPerGiB)
	cases := []struct {
		name    string
		db      *appv1alpha1.Database
		wantGiB float64
	}{
		{"basic-256mb reads its 1 GiB floor", pgWithStorage("pg1", "basic-256mb", 0, 0), 1},
		{"basic-1gb reads its 5 GiB floor", pgWithStorage("pg5", "basic-1gb", 0, 0), 5},
		{"spec override grows past the plan floor", pgWithStorage("pgo", "basic-256mb", 20, 0), 20},
		{"autoscaled allocated high-water wins", pgWithStorage("pga", "basic-1gb", 5, 15), 15},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newService(nil, nil, tc.db)
			svc.DiskUsage = physicalPVCSource(10 * gib) // bogus physical value; must be ignored
			series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
				Kind: DatastoreDatabase, Resource: tc.db.Name, Metric: MetricDiskCapacity,
			})
			if err != nil || len(series) != 1 || len(series[0].Points) != 1 {
				t.Fatalf("disk_capacity: %v %+v", err, series)
			}
			if got := series[0].Points[0].Value; got != tc.wantGiB*gib {
				t.Errorf("disk_capacity = %v bytes, want %v GiB (%v bytes) — not the 10 GiB physical PVC", got, tc.wantGiB, tc.wantGiB*gib)
			}
			if series[0].Unit != unitBytes {
				t.Errorf("unit = %q, want %q", series[0].Unit, unitBytes)
			}
		})
	}
}

// disk_capacity is config-shaped: it needs no Prometheus source (like cpu_limit).
// disk (USED), which was always accurate, still requires the kubelet source.
func TestDiskCapacityNeedsNoSourceButUsedStillDoes(t *testing.T) {
	svc := newService(nil, nil, pgWithStorage("pg", "basic-1gb", 0, 0)) // DiskUsage nil
	series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
		Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDiskCapacity,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 5*float64(bytesPerGiB) {
		t.Fatalf("disk_capacity without a source should be the logical size: %v %+v", err, series)
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
		Kind: DatastoreDatabase, Resource: "pg", Metric: MetricDisk,
	}); err != core.ErrMetricsUnavailable {
		t.Errorf("disk (used) without a source => ErrMetricsUnavailable, got %v", err)
	}
}

// KeyValue rides the same logical-size path: capacity equals its StorageGB, not
// the physical data-<name> PVC.
func TestKeyValueDiskCapacityIsLogicalStorage(t *testing.T) {
	kv := sampleKeyValue("cache")
	kv.Spec.Plan = "free" // 1 GiB floor
	kv.Spec.StorageGB = 3 // grown past it
	svc := newService(nil, nil, kv)
	svc.DiskUsage = physicalPVCSource(10 * float64(bytesPerGiB))
	series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
		Kind: DatastoreKeyValue, Resource: "cache", Metric: MetricDiskCapacity,
	})
	if err != nil || len(series) != 1 || series[0].Points[0].Value != 3*float64(bytesPerGiB) {
		t.Fatalf("kv disk_capacity should equal the logical StorageGB: %v %+v", err, series)
	}
}

// A service's attached disk (ADR082) shares the same split, so its capacity is
// the requested spec.disk.sizeGB, not the 10 GiB PVC Hetzner's floor provides
// (w8/215). A pre-w8/215 operator folded that physical floor into
// status.disk.allocatedSizeGB, so the status must not leak into the reading.
func TestServiceDiskCapacityIsRequestedSize(t *testing.T) {
	for _, sizeGB := range []int32{1, 5, 25} {
		app := sampleAppWithDisk("web", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: sizeGB})
		app.Status.Disk = &appv1alpha1.DiskStatus{AllocatedSizeGB: max(sizeGB, 10), CapacityGB: max(sizeGB, 10)}
		svc := newService(nil, nil, app)
		svc.DiskUsage = physicalPVCSource(10 * float64(bytesPerGiB))
		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
			Kind: DatastoreService, Resource: "web", Metric: MetricDiskCapacity,
		})
		if err != nil || len(series) != 1 || series[0].Points[0].Value != float64(sizeGB)*float64(bytesPerGiB) {
			t.Fatalf("sizeGB=%d: service disk_capacity should be the requested size, not the physical volume: %v %+v", sizeGB, err, series)
		}
	}
}

// All three API surfaces resolve disk_capacity through the same verb, so they
// must return byte-identical logical bytes (DoD: REST/GraphQL/MCP agree). The
// Key Value case carries the status a default Free store's operator now
// produces on a 10 GiB provider floor (w4/m193): logical 1 GiB, physical 10.
func TestDiskCapacityIdenticalAcrossRESTGraphQLMCP(t *testing.T) {
	freeKV := sampleKeyValue("cache")
	freeKV.Spec.Plan = "free"
	freeKV.Status.AllocatedStorageGB = 1
	freeKV.Status.StorageCapacityGB = 10
	for _, tc := range []struct {
		name, kind, resource string
		obj                  client.Object
		want                 float64
	}{
		{"database", DatastoreDatabase, "pg", pgWithStorage("pg", "basic-1gb", 0, 0), 5 * float64(bytesPerGiB)},
		{"free keyvalue on a physical floor", DatastoreKeyValue, "cache", freeKV, float64(bytesPerGiB)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newService(nil, nil, tc.obj)
			svc.DiskUsage = physicalPVCSource(10 * float64(bytesPerGiB))

			// Service verb — the shared seam every adapter calls.
			series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{
				Kind: tc.kind, Resource: tc.resource, Metric: MetricDiskCapacity,
			})
			if err != nil || len(series) != 1 || series[0].Points[0].Value != tc.want {
				t.Fatalf("verb disk_capacity: %v %+v", err, series)
			}

			// REST.
			var rest []renderMetricSeries
			rec := serveREST(svc, "/v1/metrics/disk-capacity?resource="+tc.resource+"&kind="+tc.kind)
			if rec.Code != 200 {
				t.Fatalf("REST disk-capacity => %d %s", rec.Code, rec.Body.String())
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &rest)
			if len(rest) != 1 || rest[0].Values[0].Value != tc.want {
				t.Fatalf("REST disk_capacity = %+v, want %v", rest, tc.want)
			}

			// GraphQL.
			schema, err := gqlSchema(svc)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: `{ datastoreMetrics(query: {kind: "` + tc.kind + `", resource: "` + tc.resource + `", name: "DISK_CAPACITY"}) { unit values { value } } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			gqlFirst := res.Data.(map[string]any)["datastoreMetrics"].([]any)[0].(map[string]any)
			if gqlFirst["values"].([]any)[0].(map[string]any)["value"].(float64) != tc.want {
				t.Errorf("GraphQL disk_capacity = %+v, want %v", gqlFirst, tc.want)
			}

			// MCP.
			cs := mcpSession(t, svc)
			result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_datastore_metrics", Arguments: map[string]any{
				"resource": tc.resource, "kind": tc.kind, "metricTypes": []string{MetricDiskCapacity},
			}})
			if err != nil || result.IsError {
				t.Fatalf("MCP get_datastore_metrics: err %v isError %v", err, result != nil && result.IsError)
			}
			var mcpOut datastoreMetricsResult
			b, _ := json.Marshal(result.StructuredContent)
			if err := json.Unmarshal(b, &mcpOut); err != nil {
				t.Fatalf("MCP structured content: %v", err)
			}
			if len(mcpOut.Series) != 1 || mcpOut.Series[0].Points[0].Value != tc.want {
				t.Fatalf("MCP disk_capacity = %+v, want %v", mcpOut, tc.want)
			}
		})
	}
}

// A Postgres with high availability and two read replicas answers REST
// replication-lag with exactly the two replicas' series, each labeled host
// with its replica's id, as Render documents ("High availability standbys are
// not included"); the primary's own cluster, which holds the HA standby, is
// never asked for (w2/m910).
func TestReplicationLagHostLabelsEachReadReplicaNotTheStandby(t *testing.T) {
	const dbID = "dpg-hareplicas0000000000"
	db := sampleDatabase(dbID, true)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "east"}, {Name: "west"}}
	svc := newService(nil, nil, db)
	svc.ReplicationLag = func(_ context.Context, req ReplicationLagRequest) ([]MetricSeries, error) {
		var out []MetricSeries
		for _, cluster := range req.Clusters {
			if cluster == dbID {
				t.Errorf("replication-lag asked for the primary's cluster %s, which holds the HA standby", cluster)
			}
			out = append(out, MetricSeries{Labels: map[string]string{"instance": cluster + "-1"}, Unit: unitSeconds,
				Points: []MetricPoint{{Timestamp: "2026-12-09T00:00:00Z", Value: 0.5}}})
		}
		return out, nil
	}
	rec := serveREST(svc, "/v1/metrics/replication-lag?resource="+dbID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST replication-lag => %d %s", rec.Code, rec.Body.String())
	}
	var hosts []string
	for _, series := range seriesFrom(t, rec.Body.Bytes()) {
		hosts = append(hosts, labelValue(series.Labels, "host"))
	}
	slices.Sort(hosts)
	if want := []string{core.ReadReplicaID(dbID, "east"), core.ReadReplicaID(dbID, "west")}; !slices.Equal(hosts, want) {
		t.Fatalf("REST replication-lag hosts = %q, want one series per read replica, %q", hosts, want)
	}
}
