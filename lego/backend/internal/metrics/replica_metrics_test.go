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
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m871: a read replica's id (core.ReadReplicaID) reads that replica's own
// CNPG cluster on every metrics surface, as Render gives each replica its
// own metrics, and a Postgres's own id no longer reads its replicas.

const (
	replicaPrimaryID = "dpg-d0000000000000000871"
	replicaName      = "east"
)

var (
	replicaID      = core.ReadReplicaID(replicaPrimaryID, replicaName)
	replicaCluster = appv1alpha1.ReadReplicaClusterName(replicaPrimaryID, replicaName)
)

// replicaService serves a Postgres with HA and the read replicas east and
// west, recording what each source is asked.
type replicaAsks struct {
	resource []DatastoreResourceRequest
	disk     []DiskUsageRequest
	conns    []DBConnectionsRequest
	lag      []ReplicationLagRequest
	activity []DatastoreActivityRequest
	locks    []LockWaitsRequest
}

func replicaService(t *testing.T) (*Service, *replicaAsks) {
	t.Helper()
	db := sampleDatabase(replicaPrimaryID, true)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: replicaName}, {Name: "west"}}
	svc := newService(nil, nil, db)
	asks := &replicaAsks{}
	pod := func(cluster string) map[string]string { return map[string]string{"instance": cluster + "-1"} }
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		asks.resource = append(asks.resource, req)
		return []MetricSeries{{Labels: pod(req.Resource), Unit: resourceUnit(req.Metric), Points: []MetricPoint{{Timestamp: "2026-12-09T00:00:00Z", Value: 0.5}}}}, nil
	}
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		asks.disk = append(asks.disk, req)
		return []MetricSeries{{Labels: pod(req.Resource), Unit: unitBytes, Points: []MetricPoint{{Value: 1}}}}, nil
	}
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		asks.conns = append(asks.conns, req)
		return []MetricSeries{{Labels: pod(req.Cluster), Unit: unitCount, Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc.ReplicationLag = func(_ context.Context, req ReplicationLagRequest) ([]MetricSeries, error) {
		asks.lag = append(asks.lag, req)
		var out []MetricSeries
		for _, c := range req.Clusters {
			out = append(out, MetricSeries{Labels: pod(c), Unit: unitSeconds, Points: []MetricPoint{{Value: 0.2}}})
		}
		return out, nil
	}
	svc.DatastoreActivity = func(_ context.Context, req DatastoreActivityRequest) ([]MetricSeries, error) {
		asks.activity = append(asks.activity, req)
		return nil, nil
	}
	svc.LockWaits = func(_ context.Context, req LockWaitsRequest) ([]MetricSeries, error) {
		asks.locks = append(asks.locks, req)
		return nil, nil
	}
	return svc, asks
}

func TestReadReplicaIDReadsTheReplicasOwnCluster(t *testing.T) {
	svc, asks := replicaService(t)
	read := func(resource, metric string) []MetricSeries {
		t.Helper()
		series, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: resource, Metric: metric})
		if err != nil {
			t.Fatalf("%s %s: %v", metric, resource, err)
		}
		return series
	}

	for _, metric := range []string{MetricCPU, MetricMemory, MetricMemoryRSS, MetricMemoryCache, MetricCPULimit, MetricMemoryLimit} {
		asks.resource = nil
		series := read(replicaID, metric)
		if len(asks.resource) != 1 || asks.resource[0].Resource != replicaCluster || asks.resource[0].Container != postgresContainer {
			t.Fatalf("replica %s asked %+v, want the replica's cluster %s", metric, asks.resource, replicaCluster)
		}
		if len(series) != 1 || series[0].Labels[LabelResource] != replicaID ||
			series[0].Labels["instance"] != ids.ServiceInstanceID(replicaID, replicaCluster+"-1") {
			t.Errorf("replica %s series labels = %v, want resource %s and an instance named from it", metric, series[0].Labels, replicaID)
		}
		// The Postgres's own read measures its own cluster only: the primary
		// and the HA standby, never a replica.
		asks.resource = nil
		read(replicaPrimaryID, metric)
		if len(asks.resource) != 1 || asks.resource[0].Resource != replicaPrimaryID {
			t.Errorf("Postgres %s asked %+v, want its own cluster %s", metric, asks.resource, replicaPrimaryID)
		}
	}

	read(replicaID, MetricDisk)
	if got := asks.disk[0]; got.Resource != replicaCluster || got.PVCPattern != pvcPattern(DatastoreDatabase, replicaCluster) {
		t.Errorf("replica disk asked %+v", got)
	}
	if !regexp.MustCompile(asks.disk[0].PVCPattern).MatchString(replicaCluster+"-1") || regexp.MustCompile(asks.disk[0].PVCPattern).MatchString(replicaPrimaryID+"-1") {
		t.Errorf("replica disk pattern %s must match its own volume only", asks.disk[0].PVCPattern)
	}
	read(replicaID, MetricDBConnections)
	if asks.conns[0].Cluster != replicaCluster {
		t.Errorf("replica connections asked cluster %q, want %q", asks.conns[0].Cluster, replicaCluster)
	}
	read(replicaID, MetricNetworkActivity)
	read(replicaID, MetricLockDelayedQueries)
	if asks.activity[0].Resource != replicaCluster || asks.locks[0].Database != replicaCluster {
		t.Errorf("replica activity asked %+v and lock waits %+v, want the replica's cluster", asks.activity[0], asks.locks[0])
	}

	// The replica's lag is its own; the Postgres's is every replica's, never
	// the HA standby's, each named by its replica.
	lag := read(replicaID, MetricReplicationLag)
	if len(asks.lag) != 1 || len(asks.lag[0].Clusters) != 1 || asks.lag[0].Clusters[0] != replicaCluster {
		t.Fatalf("replica lag asked %+v, want its own cluster", asks.lag)
	}
	if len(lag) != 1 || lag[0].Labels[LabelReplica] != replicaName || lag[0].Labels[LabelResource] != replicaID {
		t.Errorf("replica lag = %+v, want one series of replica %s", lag, replicaName)
	}
	lag = read(replicaPrimaryID, MetricReplicationLag)
	if got := asks.lag[1].Clusters; len(got) != 2 || strings.Contains(strings.Join(got, ","), replicaPrimaryID+",") {
		t.Errorf("Postgres lag asked clusters %v, want both replicas' and not its own", got)
	}
	names := map[string]bool{}
	for _, s := range lag {
		names[s.Labels[LabelReplica]] = true
	}
	if len(lag) != 2 || !names[replicaName] || !names["west"] {
		t.Errorf("Postgres lag replicas = %v, want east and west", names)
	}
}

func TestReadReplicaIDRefusals(t *testing.T) {
	svc, _ := replicaService(t)
	for _, resource := range []string{
		core.ReadReplicaID(replicaPrimaryID, "gone"),        // no such replica
		core.ReadReplicaID("dpg-d0000000000000000872", "a"), // no such Postgres
	} {
		_, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: resource, Metric: MetricCPU})
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s: err = %v, want not found", resource, err)
		}
	}
	// Another workspace's Postgres refuses its replicas as it refuses itself.
	foreign := sampleDatabase("dpg-d0000000000000000873", false)
	foreign.Labels = map[string]string{core.LabelTenant: "tea-other"}
	foreign.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}}
	svc = newService(nil, nil, foreign)
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-mine", members: map[string]bool{"tea-mine": true}}
	svc.Authz = denyResourceChecker{denyTenant: "tea-other"}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	_, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: core.ReadReplicaID(foreign.Name, "a"), Metric: MetricCPU})
	if !errors.Is(err, core.ErrForbidden) {
		t.Errorf("foreign replica err = %v, want forbidden", err)
	}
}

// The task's acceptance: GET /v1/metrics/cpu?resource=<replica id> answers
// 200 with the replica's series, and GraphQL and MCP answer the same. REST
// and MCP get_metrics label it with the replica's id alone, as Render labels
// a Postgres's (w6/389); GraphQL names its instance for the dashboard.
func TestReadReplicaIDOnRESTGraphQLAndMCP(t *testing.T) {
	svc, _ := replicaService(t)
	wantInstance := ids.ServiceInstanceID(replicaID, replicaCluster+"-1")

	rec := serveREST(svc, "/v1/metrics/cpu?resource="+replicaID)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST cpu for a replica = %d %s", rec.Code, rec.Body)
	}
	rest := seriesFrom(t, rec.Body.Bytes())
	if len(rest) != 1 || len(rest[0].Labels) != 1 || labelValue(rest[0].Labels, LabelResource) != replicaID {
		t.Fatalf("REST cpu for a replica = %+v", rest)
	}
	rec = serveREST(svc, "/v1/metrics/replication-lag?resource="+replicaID)
	if lag := seriesFrom(t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(lag) != 1 ||
		labelValue(lag[0].Labels, "host") != replicaID || labelValue(lag[0].Labels, LabelReplica) != "" {
		t.Errorf("REST replication-lag for a replica = %d %s", rec.Code, rec.Body)
	}
	if rec := serveREST(svc, "/v1/metrics/cpu?resource="+core.ReadReplicaID(replicaPrimaryID, "gone")); rec.Code != http.StatusNotFound {
		t.Errorf("REST cpu for an unknown replica = %d, want 404", rec.Code)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct{ name, request, field string }{
		{"metrics", `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + replicaID + `"]}], name: "CPU"}) { series { labels { field value } } } }`, "metrics"},
		{"datastoreMetrics", `{ datastoreMetrics(query: {resource: "` + replicaID + `", name: "CPU"}) { labels { field value } } }`, "datastoreMetrics"},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q.request})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", q.name, res.Errors)
		}
		data := res.Data.(map[string]any)[q.field]
		list, ok := data.([]any)
		if !ok {
			list = data.(map[string]any)["series"].([]any)
		}
		if len(list) != 1 || gqlLabel(list[0], filterFieldResource) != replicaID || gqlLabel(list[0], filterFieldInstance) != wantInstance {
			t.Errorf("GraphQL %s for a replica = %+v", q.name, list)
		}
	}

	cs := mcpSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": replicaID, "metricTypes": []string{"cpu_usage"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeGetMetrics(t, res)
	if s := got.series(); got.ResourceID != replicaID || len(s) != 1 || len(s[0].Labels) != 1 || s[0].label(LabelResource) != replicaID {
		t.Errorf("MCP get_metrics for a replica = %+v", got)
	}
	res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_datastore_metrics", Arguments: map[string]any{
		"resourceId": replicaID, "metricTypes": []string{MetricReplicationLag},
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP get_datastore_metrics for a replica: %v %+v", err, res)
	}
	var out datastoreMetricsResult
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil || len(out.Series) != 1 ||
		out.Series[0].Labels["host"] != replicaID || out.Series[0].Labels[LabelReplica] != "" {
		t.Errorf("MCP get_datastore_metrics lag for a replica = %+v (%v)", out.Series, err)
	}
}

// w6/261: pg-sni-proxy meters a read replica's egress under its id, so its
// bandwidth is its own series on GraphQL, as Render gives each replica its
// own Bandwidth chart, and its Postgres's read, the one its bill reads,
// counts its replicas' too (egressquery.Datastore). Render's REST bandwidth
// reads answer no Postgres, a replica included (w6/318).
func TestAReadReplicasBandwidthIsItsOwn(t *testing.T) {
	db := sampleDatabase(replicaPrimaryID, true)
	db.Labels = map[string]string{core.LabelTenant: "tea-a"}
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: replicaName}, {Name: "west"}}
	svc, queries := egressService(t, db)
	read := func(id string) string {
		return egressquery.SumIncreases(egressquery.Datastore(id, "postgres", true), 60)
	}
	if mine, its := read(replicaID), read(replicaPrimaryID); !strings.Contains(mine, `resource_id="`+replicaID+`"`) || mine == its {
		t.Fatalf("the replica's read %q must select its own series, apart from its Postgres's %q", mine, its)
	}

	for _, name := range []string{"BANDWIDTH", "ENRICHED_BANDWIDTH"} {
		series := gqlMetricSeries(t, svc, replicaID, name)
		if len(series) != 1 || series[0].label("RESOURCE") != replicaID || series[0].Unit != "MB" || series[0].Values[0].Value != 4000.0/bytesPerMiB {
			t.Errorf("GraphQL %s for a replica = %+v", name, series)
		}
	}
	if !slices.Contains(queries(), read(replicaID)) {
		t.Errorf("replica reads = %q, want its own series %q", queries(), read(replicaID))
	}
	gqlMetricSeries(t, svc, replicaPrimaryID, "BANDWIDTH")
	if !slices.Contains(queries(), read(replicaPrimaryID)) {
		t.Errorf("Postgres reads = %q, want its own and its replicas' %q", queries(), read(replicaPrimaryID))
	}

	rec := serveREST(svc, "/v1/metrics/bandwidth?resource="+replicaID)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"not found: service: `+replicaID+`"`) {
		t.Errorf("REST bandwidth for a replica = %d %s, want Render's 404 for an id that is not a service", rec.Code, rec.Body)
	}
	svc.Clock = func() time.Time { return sourcesNow }
	rec = serveREST(svc, "/v1/metrics/bandwidth-sources?"+url.Values{
		"resource": {replicaID}, "startTime": {"2026-11-23T00:00:00Z"}, "endTime": {"2026-11-23T02:11:06Z"},
	}.Encode())
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("REST bandwidth-sources for a replica = %d %s, want []", rec.Code, rec.Body)
	}
	if rec := serveREST(svc, "/v1/metrics/bandwidth?resource="+core.ReadReplicaID(replicaPrimaryID, "gone")); rec.Code != http.StatusNotFound ||
		strings.Contains(rec.Body.String(), "service:") {
		t.Errorf("REST bandwidth for an unknown replica = %d %s, want the plain 404", rec.Code, rec.Body)
	}

	// Its month to date is its own egress. It bills on its Postgres's usage
	// rows, so the Postgres's attack windows take their hours off it.
	var asked [][]egressquery.Spec
	svc.MonthToDateBandwidthSource = func(_ context.Context, specs []egressquery.Spec, _, _ time.Time) (BandwidthBytes, []string, error) {
		asked = append(asked, specs)
		return BandwidthBytes{NAT: 3 << 20}, nil, nil
	}
	windows := &attackWindowsFake{}
	svc.AttackWindows = windows
	got, err := svc.MonthToDateBandwidth(context.Background(), replicaID)
	if err != nil || got.NATEgressBandwidthMB != 3 {
		t.Fatalf("replica month to date = %+v, %v", got, err)
	}
	if want := egressquery.Datastore(replicaID, "postgres", true); len(asked) != 1 || !slices.Equal(asked[0], want) {
		t.Errorf("replica month to date read %+v, want its own %+v", asked, want)
	}
	if windows.workspaceID != "tea-a" || windows.serviceID != replicaPrimaryID {
		t.Errorf("attack windows read for %q/%q, want tea-a/%s", windows.workspaceID, windows.serviceID, replicaPrimaryID)
	}
	if _, err := svc.MonthToDateBandwidth(context.Background(), core.ReadReplicaID(replicaPrimaryID, "gone")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown replica month to date: %v, want not found", err)
	}
}

func TestReadReplicaKeepsItsPostgresRetention(t *testing.T) {
	svc, _ := replicaService(t)
	want, err := svc.MetricsRetention(context.Background(), replicaPrimaryID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.MetricsRetention(context.Background(), replicaID)
	if err != nil || (got == nil) != (want == nil) || (got != nil && got.Window != want.Window) {
		t.Errorf("replica retention = %+v, %v; want its Postgres's %+v", got, err, want)
	}
	if _, err := svc.MetricsRetention(context.Background(), core.ReadReplicaID(replicaPrimaryID, "gone")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown replica retention err = %v, want not found", err)
	}
}

// Render's Memory chart plots Working set, RSS and Page cache: the
// container's cAdvisor gauges, read like the working set.
func TestMemoryRSSAndPageCacheReadCAdvisor(t *testing.T) {
	base := DatastoreResourceRequest{Namespace: "tea-x", Resource: "dpg-a", Container: postgresContainer}
	for metric, gauge := range map[string]string{
		MetricMemory:      "container_memory_working_set_bytes{",
		MetricMemoryRSS:   "container_memory_rss{",
		MetricMemoryCache: "container_memory_cache{",
	} {
		req := base
		req.Metric = metric
		q := promDatastoreResourceQuery(req)
		for _, part := range []string{gauge, "max by (pod, container)", `pod=~"dpg-a-[0-9]+"`, `container="postgres"`} {
			if !strings.Contains(q, part) {
				t.Errorf("%s query %s lacks %s", metric, q, part)
			}
		}
		if resourceUnit(metric) != unitBytes {
			t.Errorf("%s unit = %s, want bytes", metric, resourceUnit(metric))
		}
	}

	// A Key Value's RSS and page cache are its Valkey container's, beside
	// its used memory; a service's disk has neither.
	svc := newService(nil, nil, samplePaidKeyValue("red-kv"), sampleAppWithDisk("web", &appv1alpha1.DiskSpec{Name: "d", MountPath: "/d", SizeGB: 1}))
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)
	for _, metric := range []string{MetricMemoryRSS, MetricMemoryCache} {
		asked = nil
		if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "red-kv", Metric: metric}); err != nil {
			t.Fatal(err)
		}
		if len(asked) != 1 || asked[0].Metric != metric || asked[0].Container != keyValueContainer {
			t.Errorf("Key Value %s asked %+v", metric, asked)
		}
		if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreService, Resource: "web", Metric: metric}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("service %s err = %v, want 400", metric, err)
		}
	}
}

// The datastore Metrics page's Percentage tab reads every Memory line and
// CPU as a share of the instance's limit through datastoreMetrics.
func TestGraphQLDatastoreMetricsPercentage(t *testing.T) {
	svc := newService(nil, nil, sampleDatabase("dpg-pg", false))
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		value := float64(256 << 20) // usage
		if req.Metric == MetricMemoryLimit {
			value = 1024 << 20
		}
		return []MetricSeries{{Labels: map[string]string{"instance": "dpg-pg-1"}, Unit: resourceUnit(req.Metric),
			Points: []MetricPoint{{Timestamp: "2026-12-09T00:00:00Z", Value: value}}}}, nil
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"MEMORY", "MEMORY_RSS", "MEMORY_CACHE"} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ datastoreMetrics(query: {resource: "dpg-pg", name: "` + name + `", percentage: true}) { unit values { value } } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", name, res.Errors)
		}
		s := res.Data.(map[string]any)["datastoreMetrics"].([]any)[0].(map[string]any)
		if s["unit"] != unitPercentage || s["values"].([]any)[0].(map[string]any)["value"].(float64) != 25 {
			t.Errorf("%s percentage = %+v, want 25 percent", name, s)
		}
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ datastoreMetrics(query: {resource: "dpg-pg", name: "DISK", percentage: true}) { unit } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "percentage applies only to cpu and memory") {
		t.Errorf("DISK percentage errors = %v, want the cpu-and-memory refusal", res.Errors)
	}
}

// A replica renamed from "east" keeps "east" as its key (w6/m1160): its id
// reads its key's cluster, its lag series is labelled with its key, the id's
// suffix, and its new name reads nothing.
func TestARenamedReplicasMetricsReadItsKeysCluster(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaPrimaryID},
		Spec: appv1alpha1.DatabaseSpec{ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reports", Key: "east"}}}}
	cluster := appv1alpha1.ReadReplicaClusterName(replicaPrimaryID, "east")
	target, err := postgresTargetOf(db, core.ReadReplicaID(replicaPrimaryID, "east"))
	if err != nil || target.cluster != cluster || target.id != core.ReadReplicaID(replicaPrimaryID, "east") {
		t.Fatalf("target = %+v %v, want the key's cluster %s", target, err, cluster)
	}
	if _, err := postgresTargetOf(db, core.ReadReplicaID(replicaPrimaryID, "reports")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("the new name's id = %v, want ErrNotFound", err)
	}
	if got := (postgresTarget{db: db}).lagReplicas(); len(got) != 1 || got[cluster] != "east" {
		t.Errorf("the Postgres's lag replicas = %v, want its key's cluster labelled east", got)
	}
}
