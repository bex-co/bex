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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/389: Render labels a Postgres's series with its resource alone. Read
// live 2026-12-24 about 12:40 UTC with the reference account's Render CLI
// login, read-only, on its running Postgres, which has no HA standby: cpu,
// memory, disk-usage, disk-capacity and active-connections each answer one
// series, `labels: [{"field":"resource","value":"<its id>"}]`. bex answers a
// Postgres without high availability, and a read replica, so on those REST
// reads, the limits and MCP get_metrics: its Pods make one series, an
// instance and the one that replaced it included. GraphQL datastoreMetrics
// keeps each Pod's INSTANCE, the dashboard's line names, and so do bex's own
// REST paths. A Postgres with high availability keeps its primary and
// standby apart until Render's answer for one is read (w6/408).
func TestRenderMetricsLabelAPostgresByItsResourceAlone(t *testing.T) {
	const (
		ws         = "tea-cli"
		pg         = "dpg-c185th5c2rvvnhbfiltg"
		ha         = "dpg-c185th5c2rvvnhbfilth"
		t0, t1, t2 = "2026-12-24T12:00:00Z", "2026-12-24T12:01:00Z", "2026-12-24T12:02:00Z"
	)
	database := func(name string, highAvailability bool) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
			Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", HighAvailability: highAvailability, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "ro"}}},
			Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, HighAvailabilityEnabled: highAvailability},
		}
	}
	replica := core.ReadReplicaID(pg, "ro")
	// Each cluster's first instance gives way to a second at t1, where both
	// have a point; on a Postgres with high availability they are its
	// primary and standby.
	pods := func(cluster, unit string) []metrics.MetricSeries {
		return []metrics.MetricSeries{
			{Labels: map[string]string{"instance": cluster + "-1"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: t0, Value: 1}, {Timestamp: t1, Value: 3}}},
			{Labels: map[string]string{"instance": cluster + "-2"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: t1, Value: 2}, {Timestamp: t2, Value: 5}}},
		}
	}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(database(pg, false), database(ha, true)), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
			return pods(req.Resource, "bytes"), nil
		},
		DBConnections: func(_ context.Context, req metrics.DBConnectionsRequest) ([]metrics.MetricSeries, error) {
			return pods(req.Cluster, "count"), nil
		},
		DatastoreResource: func(_ context.Context, req metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			return pods(req.Resource, "cpu"), nil
		},
	})

	type series struct {
		Labels []struct{ Field, Value string }
		Values []struct {
			Timestamp string
			Value     float64
		}
	}
	// labels is each series' labels as field=value, in the order answered.
	labels := func(answer []series) [][]string {
		out := [][]string{}
		for _, s := range answer {
			var fields []string
			for _, l := range s.Labels {
				fields = append(fields, l.Field+"="+l.Value)
			}
			out = append(out, fields)
		}
		return out
	}
	merged := fmt.Sprintf("%s=1 %s=3 %s=5", t0, t1, t2)
	values := func(s series) string {
		var points []string
		for _, v := range s.Values {
			points = append(points, fmt.Sprintf("%s=%g", v.Timestamp, v.Value))
		}
		return strings.Join(points, " ")
	}
	rest := func(query string) []series {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var answer []series
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &answer) != nil {
			t.Fatalf("GET %s = %d %s, want 200 and its series", query, rec.Code, rec.Body)
		}
		return answer
	}
	byResource := func(resource string) [][]string { return [][]string{{"resource=" + resource}} }
	instanceIDs := func(answer []series) [][]string {
		// Each instance's public id, as its Pod's name with the slug cut.
		got := labels(answer)
		for _, fields := range got {
			for i, f := range fields {
				if strings.HasPrefix(f, "instance=") {
					fields[i] = f[:strings.LastIndexByte(f, '-')+1] + "<slug>"
				}
			}
		}
		return got
	}
	podIDs := func(resource string) [][]string {
		return [][]string{
			{"instance=" + resource + "-<slug>", "resource=" + resource},
			{"instance=" + resource + "-<slug>", "resource=" + resource},
		}
	}

	// Render's reads of a Postgres without high availability, and of a read
	// replica: one series, its resource alone.
	for _, resource := range []string{pg, replica} {
		for _, path := range []string{"cpu", "memory", "cpu-limit", "memory-limit", "disk-usage", "active-connections"} {
			answer := rest(path + "?resource=" + resource)
			if got := labels(answer); !reflect.DeepEqual(got, byResource(resource)) || values(answer[0]) != merged {
				t.Errorf("GET %s?resource=%s = %v %v, want %v with %s", path, resource, got, answer, byResource(resource), merged)
			}
		}
		if got := labels(rest("disk-capacity?resource=" + resource)); !reflect.DeepEqual(got, byResource(resource)) {
			t.Errorf("GET disk-capacity?resource=%s = %v, want %v", resource, got, byResource(resource))
		}
	}
	// Two Postgres read at once are a series each.
	if got := labels(rest("cpu?resource=" + pg + "&resource=" + replica)); !reflect.DeepEqual(got, append(byResource(pg), byResource(replica)...)) {
		t.Errorf("GET cpu of a Postgres and its replica = %v, want a series each by its resource", got)
	}
	// A Postgres with high availability keeps its two instances apart.
	for _, path := range []string{"cpu", "disk-usage", "active-connections"} {
		if got := instanceIDs(rest(path + "?resource=" + ha)); !reflect.DeepEqual(got, podIDs(ha)) {
			t.Errorf("GET %s?resource=%s = %v, want %v", path, ha, got, podIDs(ha))
		}
	}
	// bex's own REST paths keep each Pod's instance, as GraphQL
	// datastoreMetrics does.
	if got := instanceIDs(rest("db-connections?resource=" + pg)); !reflect.DeepEqual(got, podIDs(pg)) {
		t.Errorf("GET db-connections?resource=%s = %v, want %v", pg, got, podIDs(pg))
	}
	body, _ := json.Marshal(map[string]string{"query": `{ datastoreMetrics(query: {resource: "` + pg + `", name: "CPU"}) { labels { field value } } }`})
	rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	var gql struct {
		Data struct {
			DatastoreMetrics []series `json:"datastoreMetrics"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &gql); err != nil {
		t.Fatalf("GraphQL datastoreMetrics = %s: %v", rec.Body, err)
	}
	for i := range gql.Data.DatastoreMetrics {
		for j, l := range gql.Data.DatastoreMetrics[i].Labels {
			gql.Data.DatastoreMetrics[i].Labels[j].Field = strings.ToLower(l.Field)
		}
	}
	if got := instanceIDs(gql.Data.DatastoreMetrics); !reflect.DeepEqual(got, podIDs(pg)) {
		t.Errorf("GraphQL datastoreMetrics CPU of %s = %v, want %v", pg, got, podIDs(pg))
	}

	// MCP get_metrics answers as REST does.
	mcpRead := func(resource string, metricTypes ...string) map[string][]series {
		t.Helper()
		args, _ := json.Marshal(map[string]any{"resourceId": resource, "metricTypes": metricTypes})
		raw := mcpTool(t, h, testToken, "get_metrics", string(args)).Body.String()
		if i := strings.Index(raw, "{"); i >= 0 {
			raw = raw[i:]
		}
		var rpc struct {
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		var answer struct {
			Metrics []struct {
				Type string
				Data []series
			}
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &rpc); err != nil || rpc.Result.IsError || len(rpc.Result.Content) != 1 ||
			json.Unmarshal([]byte(rpc.Result.Content[0].Text), &answer) != nil {
			t.Fatalf("MCP get_metrics %s = %s, want its metrics", args, raw)
		}
		out := map[string][]series{}
		for _, m := range answer.Metrics {
			out[m.Type] = m.Data
		}
		return out
	}
	for _, resource := range []string{pg, replica} {
		for metricType, answer := range mcpRead(resource, "cpu_usage", "memory_usage", "cpu_limit", "memory_limit", "active_connections") {
			if got := labels(answer); !reflect.DeepEqual(got, byResource(resource)) || values(answer[0]) != merged {
				t.Errorf("MCP get_metrics %s of %s = %v %v, want %v with %s", metricType, resource, got, answer, byResource(resource), merged)
			}
		}
	}
	for metricType, answer := range mcpRead(ha, "cpu_usage", "active_connections") {
		if got := instanceIDs(answer); !reflect.DeepEqual(got, podIDs(ha)) {
			t.Errorf("MCP get_metrics %s of %s = %v, want %v", metricType, ha, got, podIDs(ha))
		}
	}
}
