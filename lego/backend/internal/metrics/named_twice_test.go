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
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// restSeriesResources is the resource label of each series of a REST metrics
// answer.
func restSeriesResources(t *testing.T, body []byte) []string {
	t.Helper()
	var series []renderMetricSeries
	if err := json.Unmarshal(body, &series); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	out := make([]string, 0, len(series))
	for _, s := range series {
		resource := ""
		for _, l := range s.Labels {
			if l.Field == "resource" {
				resource = l.Value
			}
		}
		out = append(out, resource)
	}
	return out
}

// w37/m923 (w34-routine/414): bex reads a service by its name as well as by
// its srv- id, and a service named both ways is one resource. REST, GraphQL
// and MCP read it once and label its one set of series with its id; before,
// each form was read on its own and every series came back twice.
func TestServiceNamedByIDAndNameIsReadOnce(t *testing.T) {
	const name = managedAppName // a name AuthorizeApp resolves, not an id
	svc, calls := newManagedMetricsService(t)
	for _, pair := range [][]string{{managedAppID, name}, {name, managedAppID}} {
		for _, metric := range []string{"cpu", "http-requests"} {
			*calls = managedMetricsCalls{}
			path := "/v1/metrics/" + metric + "?resource=" + pair[0] + "&resource=" + pair[1]
			rec := serveREST(svc, path)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s => %d %s", path, rec.Code, rec.Body)
			}
			if got := restSeriesResources(t, rec.Body.Bytes()); !slices.Equal(got, []string{managedAppID}) {
				t.Errorf("GET %s series resources = %v, want one series of %s", path, got, managedAppID)
			}
			if reads := len(calls.ranged) + len(calls.request); reads != 1 {
				t.Errorf("GET %s read the service %d times, want once", path, reads)
			}
		}
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	*calls = managedMetricsCalls{}
	gql := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(),
		RequestString: fmt.Sprintf(`{ metrics(query: {filters: [{field: "RESOURCE", values: [%q, %q]}], name: "CPU"}) { series { unit } } }`, managedAppID, name),
	})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	if series := gql.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any); len(series) != 1 || len(calls.ranged) != 1 {
		t.Errorf("GraphQL metrics of %s and %s = %d series after %d reads, want one of each", managedAppID, name, len(series), len(calls.ranged))
	}

	*calls = managedMetricsCalls{}
	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resource": []string{managedAppID, name}, "metricTypes": []string{"cpu_usage"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeGetMetrics(t, res)
	if got.ResourceID != managedAppID || len(got.series()) != 1 || len(calls.ranged) != 1 {
		t.Errorf("get_metrics of %s and %s = %s with %d series after %d reads, want %s once", managedAppID, name, got.ResourceID, len(got.series()), len(calls.ranged), managedAppID)
	}
}

// A service named only by its name is answered under its id, as its series
// are labelled (w8/380): MCP get_metrics names it by its resourceId.
func TestGetMetricsByNameAnswersTheServiceID(t *testing.T) {
	svc, _ := newManagedMetricsService(t)
	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resourceId": managedAppName, "metricTypes": []string{"cpu_usage"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, res); got.ResourceID != managedAppID {
		t.Errorf("get_metrics(resourceId: %s).resourceId = %q, want %q", managedAppName, got.ResourceID, managedAppID)
	}
}

// w37/m923 (w34-routine/414): bandwidth-sources reads a service named by its
// id and its name once, four reads and not eight, answering the two sources
// that carried traffic (w6/300) for each value named, as Render answers a
// repeated one (w6/459), and labels every series with the service's id, the
// name alone included.
func TestBandwidthSourcesLabelsTheServiceID(t *testing.T) {
	const id = managedAppID
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: id}
	svc := sourcesService(app)
	reads := 0
	source := svc.RequestMetrics
	svc.RequestMetrics = func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		reads++
		return source(ctx, req)
	}
	window := url.Values{"startTime": {"2026-11-23T00:00:00Z"}, "endTime": {"2026-11-23T02:11:06Z"}}
	for _, resources := range [][]string{{id, "web"}, {"web", id}, {"web"}, {id, "web", id}} {
		reads = 0
		query := url.Values{"resource": resources}
		for k, v := range window {
			query[k] = v
		}
		rec := serveREST(svc, "/v1/metrics/bandwidth-sources?"+query.Encode())
		if rec.Code != http.StatusOK {
			t.Fatalf("bandwidth-sources %v => %d %s", resources, rec.Code, rec.Body)
		}
		var body bandwidthSourcesBody
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Data) != 2*len(resources) || reads != len(bandwidthTrafficSources) {
			t.Errorf("bandwidth-sources %v = %d series after %d reads, want each value's total and http after %d", resources, len(body.Data), reads, len(bandwidthTrafficSources))
		}
		for _, series := range body.Data {
			if series.Labels.Resource != id {
				t.Errorf("bandwidth-sources %v labels %+v, want resource %s", resources, series.Labels, id)
			}
		}
	}
}

// w37/m923 (w34-routine/541): get_metrics reads a scope value trimmed, as its
// own check for a call that names nothing reads it (w9/m801): a padded id
// reads its service, a blank entry beside one is absent, and a blank project,
// environment or region beside a resource is no scope.
func TestGetMetricsTrimsScopeValues(t *testing.T) {
	svc, _ := newManagedMetricsService(t)
	cs := mcpSession(t, svc)
	padded := " " + managedAppID + " "
	for _, args := range []map[string]any{
		{"resource": []string{padded}},
		{"resource": []string{"   ", managedAppID}},
		{"resource": []string{managedAppID, " "}},
		{"resourceId": padded},
		{"resourceId": managedAppID, "project": "   "},
		{"resourceId": managedAppID, "environment": "   "},
		{"resourceId": managedAppID, "region": " \t "},
		{"resource": []string{managedAppID}, "project": " ", "environment": " ", "region": " "},
	} {
		args["metricTypes"] = []string{"cpu_usage"}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil || res.IsError {
			t.Errorf("get_metrics %v: err=%v res=%+v", args, err, res)
			continue
		}
		if got := decodeGetMetrics(t, res); got.ResourceID != managedAppID || len(got.series()) != 1 {
			t.Errorf("get_metrics %v = %s with %d series, want one of %s", args, got.ResourceID, len(got.series()), managedAppID)
		}
	}
	// Nothing but blanks still names nothing: Render's own refusal.
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"  "}, "project": " ", "metricTypes": []string{"cpu_usage"},
	}})
	if err != nil || !res.IsError || !strings.Contains(fmt.Sprint(res.Content[0]), "resourceId") {
		t.Errorf("get_metrics of blanks = %v, %+v; want the missing-resourceId refusal", err, res)
	}

	// REST reads the same ids the same way. Its region is read as sent, as
	// Render's is (w6/384): a lone space beside a resource is a region alone.
	for _, path := range []string{
		"/v1/metrics/cpu?resource=" + url.QueryEscape(padded),
		"/v1/metrics/cpu?resource=" + managedAppID + "&project=%20&environment=%20",
	} {
		rec := serveREST(svc, path)
		if got := restSeriesResources(t, rec.Body.Bytes()); rec.Code != http.StatusOK || !slices.Equal(got, []string{managedAppID}) {
			t.Errorf("GET %s => %d %v, want one series of %s", path, rec.Code, got, managedAppID)
		}
	}
	if rec := serveREST(svc, "/v1/metrics/cpu?resource="+managedAppID+"&region=%20"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "filtering metrics by region requires a project or environment filter") {
		t.Errorf("GET /v1/metrics/cpu with region=%%20 => %d %s, want the region-alone 400", rec.Code, rec.Body)
	}
}

// w37/m923: Render's datastore-shaped paths read a service's own disk too
// (kind=service); a service named by its id and its name is read once there.
func TestDiskUsageOfServiceNamedByIDAndNameIsReadOnce(t *testing.T) {
	app := sampleAppWithDisk("web", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10})
	app.Labels = map[string]string{core.LabelAppID: managedAppID}
	svc := newService(nil, nil, app)
	reads := 0
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		reads++
		return []MetricSeries{{Labels: map[string]string{"instance": req.PVCPattern}, Unit: unitBytes, Points: []MetricPoint{{Value: 2048}}}}, nil
	}
	for _, query := range []string{
		"kind=service&resource=" + managedAppID + "&resource=web",
		"kind=service&resource=web&service=" + managedAppID,
	} {
		reads = 0
		rec := serveREST(svc, "/v1/metrics/disk-usage?"+query)
		var series []renderMetricSeries
		if err := json.Unmarshal(rec.Body.Bytes(), &series); err != nil || rec.Code != http.StatusOK || len(series) != 1 || reads != 1 {
			t.Errorf("GET disk-usage?%s => %d %s after %d reads, want one series read once", query, rec.Code, rec.Body, reads)
		}
	}
}
