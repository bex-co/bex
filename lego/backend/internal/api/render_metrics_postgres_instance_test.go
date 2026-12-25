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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/371: Render's /metrics reads refuse an instance of a Postgres. Read live
// 2026-12-24 with the reference account's Render CLI login, on a Postgres
// whose id has bex's two parts (`dpg-<id>`, an older Render database): a
// Postgres's series carry `resource` alone, filters/application lists no
// instance of it, and an id whose first two parts name it answers 400
// `invalid instance ID <id>` on cpu, memory, their limits,
// filters/application, disk-usage, disk-capacity and active-connections,
// whichever resource the read names or a project. It answers after the
// window, a named resource's 404 and every other instance's 404, and after
// an id of no instance's shape.
func TestRenderMetricsRefuseAPostgresInstanceAsRendersLiveRead(t *testing.T) {
	const (
		ws      = "tea-cli"
		pg      = "dpg-c185th5c2rvvnhbfiltg"
		theirs  = "dpg-c185th5c2rvvnhbfilth" // another workspace's
		prj     = "prj-c185th5c2rvvnhbfiltg"
		env     = "evm-c185th5c2rvvnhbfiltg"
		missing = "srv-c185th5c2rvvnhbfiltj"
		past    = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
		ts      = "2026-12-24T12:00:00Z"
	)
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Labels[core.LabelTenant] = ws
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pg, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "ro"}}},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, HighAvailabilityEnabled: true},
	}
	theirDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: theirs, Namespace: "tea-other", Labels: map[string]string{core.LabelTenant: "tea-other"}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	replica := core.ReadReplicaID(pg, "ro")
	perInstance := func(resource, unit string) []metrics.MetricSeries {
		return []metrics.MetricSeries{
			{Labels: map[string]string{"instance": resource + "-1"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 1}}},
			{Labels: map[string]string{"instance": resource + "-2"}, Unit: unit, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 2}}},
		}
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(web, db, theirDB), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
			return perInstance(req.Resource, "bytes"), nil
		},
		DBConnections: func(_ context.Context, req metrics.DBConnectionsRequest) ([]metrics.MetricSeries, error) {
			return perInstance(req.Cluster, "count"), nil
		},
		DatastoreResource: func(_ context.Context, req metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			if req.Metric == metrics.MetricMemory || req.Metric == metrics.MetricMemoryLimit {
				return perInstance(req.Resource, "bytes"), nil
			}
			return perInstance(req.Resource, "cpu"), nil
		},
	})
	srv.Metrics.Projects = &round9Projects{
		workspace: ws,
		byProject: map[string][]savedsearch.Resource{prj: {
			{ID: pg, Type: savedsearch.KindPostgres, EnvironmentID: env, Region: "oregon"},
			{ID: webID, Type: appv1alpha1.TypeWebService, EnvironmentID: env, Region: "oregon"},
		}},
		envProj: map[string]string{env: prj},
	}
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	expect := func(query string, status int, msg string) {
		t.Helper()
		if got, gotMsg, body := read(query); got != status || gotMsg != msg {
			t.Errorf("GET %s = %d %s, want %d %q", query, got, body, status, msg)
		}
	}

	ours := pg + "-abcde"
	refusal := "invalid instance ID " + ours
	for _, path := range []string{
		"cpu", "memory", "cpu-limit", "memory-limit",
		"filters/application", "disk-usage", "disk-capacity", "active-connections",
	} {
		// Whichever resource the read names, the Postgres, another or its
		// project. A read that names only the instance is refused alike
		// (TestRenderMetricsReadThatNamesOnlyAnInstanceReadsItsResource, w6/387).
		for _, scope := range []string{"resource=" + pg + "&", "resource=" + webID + "&", "project=" + prj + "&"} {
			expect(path+"?"+scope+"instance="+ours, http.StatusBadRequest, refusal)
		}
		// Any slug, a pod's name among them, and beside an instance kept.
		for _, instance := range []string{pg + "-", pg + "-1", pg + "-abcdefghij"} {
			expect(path+"?resource="+pg+"&instance="+instance, http.StatusBadRequest, "invalid instance ID "+instance)
		}
		expect(path+"?resource="+pg+"&instance="+ours+"&instance="+webID+"-abcde", http.StatusBadRequest, refusal)
		expect(path+"?resource="+pg+"&instance="+webID+"-abcde&instance="+ours, http.StatusBadRequest, refusal)
		// A slug of other characters is not repeated (ADR006).
		expect(path+"?resource="+pg+"&instance="+pg+"-ABCDE", http.StatusBadRequest, "invalid instance ID")

		// After the window, a named resource's 404 and every other
		// instance's, in either order, and an id of no instance's shape.
		expect(path+"?resource="+pg+"&instance="+ours+past, http.StatusBadRequest, "end time must be after start time")
		expect(path+"?resource="+missing+"&instance="+ours, http.StatusNotFound, "not found: "+missing)
		for instances, want := range map[string]string{
			ours + "&instance=a-b-c": "not found: a-b",
			"a-b-c&instance=" + ours: "not found: a-b",
			ours + "&instance=z-b-c": "not found: z-b",
		} {
			expect(path+"?resource="+pg+"&instance="+instances, http.StatusNotFound, want)
		}
		for _, pair := range [][2]string{{ours, "bogus"}, {"bogus", ours}} {
			expect(path+"?resource="+pg+"&instance="+pair[0]+"&instance="+pair[1], http.StatusBadRequest, "invalid instance id: bogus")
		}
		// A Postgres the caller cannot read is a resource that does not
		// exist, as any other's.
		expect(path+"?resource="+webID+"&instance="+theirs+"-abcde", http.StatusNotFound, "not found: "+theirs)
		// A read replica's own instance id, of five parts, is no
		// instance's shape.
		expect(path+"?resource="+replica+"&instance="+replica+"-abcde", http.StatusBadRequest, "invalid instance id: "+replica+"-abcde")
	}
	// resolutionSeconds under 30 answers first, in the gate's words until
	// w6/388.
	if status, msg, body := read("cpu?resource=" + pg + "&instance=" + ours + "&resolutionSeconds=10"); status != http.StatusBadRequest || msg == refusal {
		t.Errorf("GET cpu with resolutionSeconds=10 = %d %s, want its own 400 first", status, body)
	}

	// A Postgres's series still read, and filters/application lists no
	// instance of it or of its read replica.
	for _, path := range []string{"cpu", "memory", "disk-usage", "active-connections"} {
		status, _, body := read(path + "?resource=" + pg)
		var series []json.RawMessage
		if status != http.StatusOK || json.Unmarshal([]byte(body), &series) != nil || len(series) == 0 {
			t.Errorf("GET %s?resource=%s = %d %s, want its series", path, pg, status, body)
		}
	}
	for _, resource := range []string{pg, replica} {
		if status, _, body := read("filters/application?resource=" + resource); status != http.StatusOK || body != "[]" {
			t.Errorf("GET filters/application?resource=%s = %d %s, want 200 []", resource, status, body)
		}
	}

	// GraphQL metrics and metricsFilters refuse it in the same words, and
	// metricsFilters lists no instance of a Postgres.
	graphQL := func(query string) (map[string]any, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"query": query})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		var out struct {
			Data   map[string]any `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("graphql %d %s: %v", rec.Code, rec.Body, err)
		}
		if len(out.Errors) > 0 {
			return out.Data, out.Errors[0].Message
		}
		return out.Data, ""
	}
	for _, resource := range []string{pg, webID} {
		for _, query := range []string{
			`{ metrics(query: {filters: [{field: "RESOURCE", values: ["%s"]}, {field: "INSTANCE", values: ["%s"]}], name: "CPU"}) { series { unit } } }`,
			`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["%s"]}, {field: "INSTANCE", values: ["%s"]}], outputFilters: ["INSTANCE"]}) { values { field values } } }`,
		} {
			q := fmt.Sprintf(query, resource, ours)
			if _, msg := graphQL(q); msg != refusal {
				t.Errorf("GraphQL %s = %q, want %q", q, msg, refusal)
			}
		}
	}
	data, msg := graphQL(`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + pg + `"]}], outputFilters: ["INSTANCE"]}) { values { field values } } }`)
	if got, _ := json.Marshal(data); msg != "" || string(got) != `{"metricsFilters":{"values":[{"field":"INSTANCE","values":[]}]}}` {
		t.Errorf("GraphQL metricsFilters of a Postgres = %s %q, want no instance", got, msg)
	}

	// MCP get_metrics refuses it on the Postgres's reads and beside a service.
	for _, args := range []string{
		fmt.Sprintf(`{"resourceId":%q,"metricTypes":["cpu_usage","active_connections"],"instance":[%q]}`, pg, ours),
		fmt.Sprintf(`{"resourceId":%q,"metricTypes":["cpu_usage"],"instance":[%q]}`, webID, ours),
	} {
		body := mcpTool(t, h, testToken, "get_metrics", args).Body.String()
		if !strings.Contains(body, `"isError":true`) || !strings.Contains(body, refusal) {
			t.Errorf("MCP get_metrics %s = %s, want the error %q", args, body, refusal)
		}
	}
}
