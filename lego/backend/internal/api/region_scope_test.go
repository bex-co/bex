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
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// regionScopeProjects is one project holding the services it lists, served
// to the real projects feature, which reads each service's region from its
// App (w8/426).
type regionScopeProjects struct {
	sweepProjectStore
	project  store.Project
	services []store.ProjectService
}

func (p regionScopeProjects) GetProject(_ context.Context, id string) (store.Project, error) {
	if id != p.project.ID {
		return store.Project{}, store.ErrNotFound
	}
	return p.project, nil
}

func (p regionScopeProjects) ListProjectServices(context.Context, string) ([]store.ProjectService, error) {
	return p.services, nil
}

// TestProjectRegionScopeKeepsOnlyThatRegionsResources (w8/426): a project
// holding an unstamped service, which is in oregon, and a frankfurt one
// answers `region=frankfurt` on logs and on CPU metrics with only the
// frankfurt service, through REST, GraphQL and MCP, and the same scope with
// no region is Render's 400 `multiple_regions`.
func TestProjectRegionScopeKeepsOnlyThatRegionsResources(t *testing.T) {
	const ws = "tea-region426"
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	prjID := ids.New(ids.Project)
	oregonID := ids.New(ids.Service)
	frankfurtID := ids.New(ids.Service)

	app := func(name, id, region string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = ws
		a.Labels[core.LabelTenant] = ws
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		if region != "" {
			a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: region}
		}
		return a
	}
	oregonApp := app("unstamped-web", oregonID, "")
	frankfurtApp := app("frankfurt-web", frankfurtID, "frankfurt")

	var mu sync.Mutex
	var metricApps []string
	readMetrics := func() []string {
		mu.Lock()
		defer mu.Unlock()
		got := slices.Sorted(slices.Values(metricApps))
		metricApps = nil
		return slices.Compact(got)
	}
	h, srv := serverWith(t,
		&core.Base{
			Client:    fakeClient(oregonApp, frankfurtApp),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			Clock:     func() time.Time { return now },
			Plans:     proPlan(),
		},
		Deps{
			ProjectsStore: regionScopeProjects{
				project: store.Project{ID: prjID, TenantID: ws, Name: "regions"},
				services: []store.ProjectService{
					{ID: oregonID, Name: "unstamped-web", Type: appv1alpha1.TypeWebService},
					{ID: frankfurtID, Name: "frankfurt-web", Type: appv1alpha1.TypeWebService},
				},
			},
			LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
				return []logs.LogEntry{{
					Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
					Message:   "hello from " + q.App,
					Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
				}}, nil
			},
			ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
				mu.Lock()
				metricApps = append(metricApps, req.App)
				mu.Unlock()
				return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: end, Value: 0.2}}}}, nil
			},
			Region:       "fsn1",
			DashboardURL: "https://dashboard.bex.co",
		},
	)
	window := "&startTime=" + start + "&endTime=" + end
	onlyFrankfurt := func(surface, body string) {
		t.Helper()
		if !strings.Contains(body, frankfurtID) || strings.Contains(body, oregonID) {
			t.Fatalf("%s region=frankfurt read %s, want only %s", surface, body, frankfurtID)
		}
	}
	onlyFrankfurtMetrics := func(surface string) {
		t.Helper()
		if got := readMetrics(); !slices.Equal(got, []string{frankfurtApp.Name}) {
			t.Fatalf("%s region=frankfurt read the metrics of %v, want only %s", surface, got, frankfurtApp.Name)
		}
	}

	// REST: the region keeps its own resources; the unstamped service is in
	// oregon; a resource named outside the region is outside the scope.
	onlyFrankfurt("REST logs", conformDo(t, h, http.MethodGet, "/v1/logs?project="+prjID+"&region=frankfurt"+window, "", http.StatusOK).Body.String())
	w := conformDo(t, h, http.MethodGet, "/v1/logs?project="+prjID+"&region=oregon"+window, "", http.StatusOK)
	if !strings.Contains(w.Body.String(), oregonID) || strings.Contains(w.Body.String(), frankfurtID) {
		t.Fatalf("REST logs region=oregon = %s, want only the unstamped %s", w.Body.String(), oregonID)
	}
	conformDo(t, h, http.MethodGet, "/v1/logs?project="+prjID+"&region=frankfurt&resource="+oregonID+window, "", http.StatusBadRequest)
	conformDo(t, h, http.MethodGet, "/v1/metrics/cpu?project="+prjID+"&region=frankfurt", "", http.StatusOK)
	onlyFrankfurtMetrics("REST metrics")

	// REST: no region over two regions is Render's multiple_regions; one
	// resource named in the project is in one region and reads.
	for _, path := range []string{"/v1/logs?project=" + prjID + window, "/v1/metrics/cpu?project=" + prjID} {
		if w := conformDo(t, h, http.MethodGet, path, "", http.StatusBadRequest); !strings.Contains(w.Body.String(), `"code":"multiple_regions"`) {
			t.Fatalf("GET %s = %s, want code multiple_regions", path, w.Body.String())
		}
	}
	onlyFrankfurt("REST logs resource", conformDo(t, h, http.MethodGet, "/v1/logs?project="+prjID+"&resource="+frankfurtID+window, "", http.StatusOK).Body.String())

	// GraphQL.
	gql := func(query string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL %s = %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	body := gql(`{"query":"{ logs(project:\"` + prjID + `\", region:\"frankfurt\", startTime:\"` + start + `\", endTime:\"` + end + `\"){ logs { resource } } }"}`)
	if strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL logs region=frankfurt = %s", body)
	}
	onlyFrankfurt("GraphQL logs", body)
	if body := gql(`{"query":"{ logs(project:\"` + prjID + `\", resource:\"` + oregonID + `\", region:\"frankfurt\"){ logs { resource } } }"}`); !strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL logs of an oregon resource with region=frankfurt = %s, want a refusal", body)
	}
	metricsQuery := func(filters string) string {
		return `{"query":"{ metrics(query:{name:\"CPU\", filters:[{field:\"PROJECT\", values:[\"` + prjID + `\"]}` + filters + `]}){ series { unit } } }"}`
	}
	if body := gql(metricsQuery(`, {field:\"REGION\", values:[\"frankfurt\"]}`)); strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL metrics REGION frankfurt = %s", body)
	}
	onlyFrankfurtMetrics("GraphQL metrics")
	if body := gql(metricsQuery("")); !strings.Contains(body, "multiple_regions") {
		t.Fatalf("GraphQL metrics with no REGION = %s, want multiple_regions", body)
	}

	// MCP.
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjID, "region": "frankfurt", "startTime": start, "endTime": end})
	if res.IsError {
		t.Fatalf("MCP list_logs region=frankfurt: %s", mcpText(res))
	}
	onlyFrankfurt("MCP list_logs", mcpText(res))
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjID, "startTime": start, "endTime": end}); !res.IsError || !strings.Contains(mcpText(res), "more than one region") {
		t.Fatalf("MCP list_logs with no region = %s, want the multiple_regions refusal", mcpText(res))
	}
	if res := mcpCall(t, srv, caller, "get_metrics", map[string]any{"project": prjID, "region": "frankfurt", "metricTypes": []string{"cpu_usage"}}); res.IsError {
		t.Fatalf("MCP get_metrics region=frankfurt: %s", mcpText(res))
	}
	onlyFrankfurtMetrics("MCP get_metrics")
}

// TestProjectViewReadsOneRegionAtATime (w8/427): a project's observability
// views read one region at a time, as Render's Region picker does. A project
// holding an unstamped (oregon) web service and two frankfurt ones lists
// frankfurt then oregon to the picker (projectRegions, the region holding the
// most first), and its Application Logs view (GraphQL logs with a
// filterDocument), the Edit view's value discovery (logLabelValues), the live
// tail and the Service Metrics view (projectMetrics) each read only the
// region they name. With no region the views answer Render's
// multiple_regions, unless their own filters keep one region.
func TestProjectViewReadsOneRegionAtATime(t *testing.T) {
	const ws = "tea-region427"
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	prjID := ids.New(ids.Project)
	oregonID := ids.New(ids.Service)
	frankfurtID := ids.New(ids.Service)
	frankfurt2ID := ids.New(ids.Service)

	app := func(name, id, region string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = ws
		a.Labels[core.LabelTenant] = ws
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		if region != "" {
			a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: region}
		}
		return a
	}
	oregonApp := app("view-unstamped", oregonID, "")
	frankfurtApp := app("view-frankfurt", frankfurtID, "frankfurt")
	frankfurt2App := app("view-frankfurt-2", frankfurt2ID, "frankfurt")
	appIDs := map[string]string{oregonApp.Name: oregonID, frankfurtApp.Name: frankfurtID, frankfurt2App.Name: frankfurt2ID}

	var mu sync.Mutex
	var metricApps []string
	readMetrics := func() []string {
		mu.Lock()
		defer mu.Unlock()
		got := slices.Sorted(slices.Values(metricApps))
		metricApps = nil
		return slices.Compact(got)
	}
	h, _ := serverWith(t,
		&core.Base{
			Client:    fakeClient(oregonApp, frankfurtApp, frankfurt2App),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			Clock:     func() time.Time { return now },
			Plans:     proPlan(),
		},
		Deps{
			ProjectsStore: regionScopeProjects{
				project: store.Project{ID: prjID, TenantID: ws, Name: "views"},
				services: []store.ProjectService{
					{ID: oregonID, Name: oregonApp.Name, Type: appv1alpha1.TypeWebService},
					{ID: frankfurtID, Name: frankfurtApp.Name, Type: appv1alpha1.TypeWebService},
					{ID: frankfurt2ID, Name: frankfurt2App.Name, Type: appv1alpha1.TypeWebService},
				},
			},
			LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
				return []logs.LogEntry{{
					Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
					Message:   "hello from " + q.App,
					Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
				}}, nil
			},
			LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
				return []string{q.App + "-1"}, nil
			},
			ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
				mu.Lock()
				metricApps = append(metricApps, appIDs[req.App])
				mu.Unlock()
				return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: end, Value: 0.2}}}}, nil
			},
			Region:       "fsn1",
			DashboardURL: "https://dashboard.bex.co",
		},
	)
	gql := func(query string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL %s = %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	reads := func(surface, body string, want ...string) {
		t.Helper()
		if strings.Contains(body, `"errors"`) {
			t.Fatalf("%s = %s", surface, body)
		}
		for _, id := range []string{oregonID, frankfurtID, frankfurt2ID} {
			if strings.Contains(body, id) != slices.Contains(want, id) {
				t.Fatalf("%s read %s, want exactly %v", surface, body, want)
			}
		}
	}
	refusesMultipleRegions := func(surface, body string) {
		t.Helper()
		if !strings.Contains(body, `"errors"`) || !strings.Contains(body, "multiple_regions") {
			t.Fatalf("%s with no region = %s, want multiple_regions", surface, body)
		}
	}

	// The picker: frankfurt holds two of the three, so it is listed, and a
	// view opens, first.
	if body := gql(`{"query":"{ projectRegions(projectId:\"` + prjID + `\") }"}`); !strings.Contains(body, `"projectRegions":["frankfurt","oregon"]`) {
		t.Fatalf("projectRegions = %s, want [frankfurt oregon]", body)
	}

	// Application Logs, the view's filter document beside the region.
	const doc = `filterDocument:{version:1, filters:[]}`
	window := `, startTime:\"` + start + `\", endTime:\"` + end + `\"`
	viewLogs := func(args string) string {
		return gql(`{"query":"{ logs(project:\"` + prjID + `\", type:\"app\", ` + args + window + `){ logs { resource } resources { id } } }"}`)
	}
	reads("view logs region=frankfurt", viewLogs(doc+`, region:\"frankfurt\"`), frankfurtID, frankfurt2ID)
	reads("view logs region=oregon", viewLogs(doc+`, region:\"oregon\"`), oregonID)
	refusesMultipleRegions("view logs", viewLogs(doc))
	refusesMultipleRegions("a bare project view", gql(`{"query":"{ logs(project:\"`+prjID+`\"`+window+`){ logs { resource } } }"}`))
	if body := viewLogs(doc + `, region:\"fsn1\"`); !strings.Contains(body, `"errors"`) || !strings.Contains(body, "region must be one of") {
		t.Fatalf("view logs region=fsn1 = %s, want Render's region refusal", body)
	}
	// A view whose own filters keep one region reads it with no region.
	frankfurtOnly := `filterDocument:{version:1, filters:[{field:\"RESOURCE\", operator:\"IS\", values:[\"` + frankfurtID + `\"]}]}`
	reads("a one-region view with no region", viewLogs(frankfurtOnly), frankfurtID)
	// ... and in another region it reads nothing.
	reads("a frankfurt view with region=oregon", viewLogs(frankfurtOnly+`, region:\"oregon\"`))

	// The Edit view's value discovery: Render's logValues reads the
	// project in the picked region.
	values := func(args string) string {
		return gql(`{"query":"{ logLabelValues(label:\"instance\", project:\"` + prjID + `\", type:\"app\"` + args + window + `) }"}`)
	}
	reads("logLabelValues region=oregon", values(`, region:\"oregon\"`), oregonID)
	reads("view logLabelValues region=frankfurt", values(`, `+doc+`, region:\"frankfurt\"`), frankfurtID, frankfurt2ID)
	refusesMultipleRegions("logLabelValues", values(""))

	// The live tail refuses a view over two regions, or a region outside
	// Render's, before it streams.
	tail := "/v1/logs/subscribe?project=" + prjID + "&type=app&filterDocument=%7B%22version%22%3A1%2C%22filters%22%3A%5B%5D%7D"
	if w := conformDo(t, h, http.MethodGet, tail, "", http.StatusBadRequest); !strings.Contains(w.Body.String(), `"code":"multiple_regions"`) {
		t.Fatalf("project tail with no region = %s, want multiple_regions", w.Body.String())
	}
	conformDo(t, h, http.MethodGet, tail+"&region=fsn1", "", http.StatusBadRequest)

	// Service Metrics.
	metricsBody := func(region string) string {
		return gql(`{"query":"{ projectMetrics(query:{project:\"` + prjID + `\", name:\"CPU\", start:\"` + start + `\", end:\"` + end + `\"` + region + `}){ resources { id status } } }"}`)
	}
	reads("projectMetrics region=frankfurt", metricsBody(`, region:\"frankfurt\"`), frankfurtID, frankfurt2ID)
	if got := readMetrics(); !slices.Equal(got, []string{frankfurtID, frankfurt2ID}) && !slices.Equal(got, []string{frankfurt2ID, frankfurtID}) {
		t.Fatalf("projectMetrics region=frankfurt read %v", got)
	}
	reads("projectMetrics region=oregon", metricsBody(`, region:\"oregon\"`), oregonID)
	if got := readMetrics(); !slices.Equal(got, []string{oregonID}) {
		t.Fatalf("projectMetrics region=oregon read %v", got)
	}
	refusesMultipleRegions("projectMetrics", metricsBody(""))
	if got := readMetrics(); len(got) != 0 {
		t.Fatalf("a refused projectMetrics read %v", got)
	}
}

// TestNamedResourcesInTwoRegionsAnswerMultipleRegions (w8/428): resources
// named with `resource` and no project are read only in one region, as
// Render's logs ("all resources must be in the same region") and metrics
// ("the queried resources span more than one region") are. An unstamped
// service, which is in oregon, and a frankfurt one answer 400
// `multiple_regions` on REST logs, log values, the tail and the metrics
// endpoints, on GraphQL metrics and metricsFilters, and on MCP; two oregon
// services still read. A frankfurt service of another workspace answers its
// own refusal, never a 400 that would name its region.
func TestNamedResourcesInTwoRegionsAnswerMultipleRegions(t *testing.T) {
	const ws = "tea-region428"
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	oregonID := ids.New(ids.Service)
	oregon2ID := ids.New(ids.Service)
	frankfurtID := ids.New(ids.Service)
	foreignID := ids.New(ids.Service)

	app := func(name, id, tenant, region string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = tenant
		a.Labels[core.LabelTenant] = tenant
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		if region != "" {
			a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: region}
		}
		return a
	}
	h, srv := serverWith(t,
		&core.Base{
			Client: fakeClient(
				app("named-unstamped", oregonID, ws, ""),
				app("named-oregon", oregon2ID, ws, "oregon"),
				app("named-frankfurt", frankfurtID, ws, "frankfurt"),
				app("named-foreign", foreignID, "tea-region428-other", "frankfurt"),
			),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			Clock:     func() time.Time { return now },
			Plans:     proPlan(),
		},
		Deps{
			LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
				return []logs.LogEntry{{
					Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
					Message:   "hello from " + q.App,
					Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
				}}, nil
			},
			LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
				return []string{q.App + "-1"}, nil
			},
			ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: end, Value: 0.2}}}}, nil
			},
			InstanceFilterValues: func(context.Context, metrics.InstanceFilterValuesRequest) ([]string, error) {
				return []string{"web-1"}, nil
			},
			Region:       "fsn1",
			DashboardURL: "https://dashboard.bex.co",
		},
	)
	window := "&startTime=" + start + "&endTime=" + end
	named := func(resources ...string) string {
		return "resource=" + strings.Join(resources, "&resource=") + window
	}
	twoRegions := named(oregonID, frankfurtID)
	oneRegion := named(oregonID, oregon2ID)
	refuses := func(surface, body string) {
		t.Helper()
		if !strings.Contains(body, "multiple_regions") || !strings.Contains(body, "frankfurt, oregon") {
			t.Fatalf("%s over two regions = %s, want multiple_regions naming frankfurt and oregon", surface, body)
		}
	}

	// REST: logs, log values, the tail (before it streams) and the metrics
	// endpoints, a filter discovery among them.
	for _, path := range []string{
		"/v1/logs?" + twoRegions,
		"/v1/logs/values?label=instance&" + twoRegions,
		"/v1/logs/subscribe?" + twoRegions,
		"/v1/metrics/cpu?" + twoRegions,
		"/v1/metrics/disk-usage?" + twoRegions,
		"/v1/metrics/bandwidth-sources?" + twoRegions,
		"/v1/metrics/filters/application?" + twoRegions,
		"/v1/metrics/filters/path?" + twoRegions,
	} {
		refuses("GET "+path, conformDo(t, h, http.MethodGet, path, "", http.StatusBadRequest).Body.String())
	}
	for _, path := range []string{
		"/v1/logs?" + oneRegion,
		"/v1/logs/values?label=instance&" + oneRegion,
		"/v1/metrics/cpu?" + oneRegion,
		"/v1/metrics/filters/application?" + oneRegion,
	} {
		conformDo(t, h, http.MethodGet, path, "", http.StatusOK)
	}
	// The other workspace's frankfurt service is refused as it is alone:
	// the 400 never tells a caller where a resource it cannot read is.
	for _, path := range []string{"/v1/logs?" + named(oregonID, foreignID), "/v1/metrics/cpu?" + named(oregonID, foreignID)} {
		alone := strings.Replace(path, "resource="+oregonID+"&", "", 1)
		want := do(t, h, http.MethodGet, alone, testToken, "").Code
		if want != http.StatusNotFound && want != http.StatusForbidden {
			t.Fatalf("GET %s = %d, want the authorization refusal", alone, want)
		}
		if w := conformDo(t, h, http.MethodGet, path, "", want); strings.Contains(w.Body.String(), "region") {
			t.Fatalf("GET %s = %s, names a region", path, w.Body.String())
		}
	}

	// GraphQL: metrics and metricsFilters name their resources in a filter.
	gql := func(query string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL %s = %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	gqlResources := func(a, b string) string {
		return `{field:\"RESOURCE\", values:[\"` + a + `\", \"` + b + `\"]}`
	}
	metricsQuery := func(a, b string) string {
		return `{"query":"{ metrics(query:{name:\"CPU\", start:\"` + start + `\", end:\"` + end + `\", filters:[` + gqlResources(a, b) + `]}){ series { unit } } }"}`
	}
	filtersQuery := func(a, b string) string {
		return `{"query":"{ metricsFilters(query:{start:\"` + start + `\", end:\"` + end + `\", filters:[` + gqlResources(a, b) + `], outputFilters:[\"INSTANCE\"]}){ values { field } } }"}`
	}
	twoRegionMetrics := gql(metricsQuery(oregonID, frankfurtID))
	refuses("GraphQL metrics", twoRegionMetrics)
	refuses("GraphQL metricsFilters", gql(filtersQuery(oregonID, frankfurtID)))
	// The code is under errorCode too, where Render's project Service Metrics
	// page reads it, beside the code bex's page reads (w2/087). REST's body
	// answers as before, with no errorCode.
	var refused struct {
		Errors []struct {
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(twoRegionMetrics), &refused); err != nil || len(refused.Errors) == 0 {
		t.Fatalf("GraphQL metrics over two regions = %s (%v)", twoRegionMetrics, err)
	}
	if ext := refused.Errors[0].Extensions; ext["code"] != "multiple_regions" || ext["errorCode"] != "multiple_regions" {
		t.Fatalf("GraphQL metrics over two regions extensions = %v, want code and errorCode multiple_regions", ext)
	}
	if body := conformDo(t, h, http.MethodGet, "/v1/metrics/cpu?"+twoRegions, "", http.StatusBadRequest).Body.String(); strings.Contains(body, "errorCode") {
		t.Fatalf("REST metrics over two regions = %s, want no errorCode", body)
	}
	for _, query := range []string{metricsQuery(oregonID, oregon2ID), filtersQuery(oregonID, oregon2ID)} {
		if body := gql(query); strings.Contains(body, `"errors"`) {
			t.Fatalf("GraphQL %s over one region = %s", query, body)
		}
	}

	// MCP.
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	mcpRead := func(tool string, args map[string]any, resources ...string) *mcp.CallToolResult {
		t.Helper()
		args["resource"] = resources
		return mcpCall(t, srv, caller, tool, args)
	}
	tools := []struct {
		name string
		args func() map[string]any
	}{
		{"list_logs", func() map[string]any { return map[string]any{"startTime": start, "endTime": end} }},
		{"list_log_label_values", func() map[string]any { return map[string]any{"label": "instance", "startTime": start, "endTime": end} }},
		{"get_metrics", func() map[string]any {
			return map[string]any{"metricTypes": []string{"cpu_usage"}, "startTime": start, "endTime": end}
		}},
	}
	for _, tool := range tools {
		if res := mcpRead(tool.name, tool.args(), oregonID, frankfurtID); !res.IsError || !strings.Contains(mcpText(res), "more than one region (frankfurt, oregon)") {
			t.Fatalf("MCP %s over two regions = %s, want the multiple_regions refusal", tool.name, mcpText(res))
		}
		if res := mcpRead(tool.name, tool.args(), oregonID, oregon2ID); res.IsError {
			t.Fatalf("MCP %s over one region: %s", tool.name, mcpText(res))
		}
	}
}

// TestRegionlessStaticSiteAndImageBuildSourceNeverTriggerMultipleRegions pins
// w9/m800/t003 (w31/494, w31/501): pairing a global static_site or image-backed
// Build Source (bds-...) with a frankfurt service succeeds across REST, GraphQL
// and MCP for both project-scoped and named-resource queries, while git-backed
// oregon Build Sources and genuine multi-region mixes still return
// multiple_regions.
func TestRegionlessStaticSiteAndImageBuildSourceNeverTriggerMultipleRegions(t *testing.T) {
	const ws = "tea-region800"
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	prjID := ids.New(ids.Project)
	frankfurtID := ids.New(ids.Service)
	oregonID := ids.New(ids.Service)
	staticID := ids.New(ids.Service)
	imageBDSID := ids.New(ids.BuildSource)
	gitBDSID := ids.New(ids.BuildSource)

	frankfurtApp := conformApp("fra-web", frankfurtID)
	frankfurtApp.Namespace = ws
	frankfurtApp.Labels[core.LabelTenant] = ws
	frankfurtApp.Spec.Type = appv1alpha1.TypeWebService
	frankfurtApp.Spec.Tier = "starter"
	frankfurtApp.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "frankfurt"}

	oregonApp := conformApp("ore-web", oregonID)
	oregonApp.Namespace = ws
	oregonApp.Labels[core.LabelTenant] = ws
	oregonApp.Spec.Type = appv1alpha1.TypeWebService
	oregonApp.Spec.Tier = "starter"
	oregonApp.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "oregon"}

	staticApp := conformApp("global-site", staticID)
	staticApp.Namespace = ws
	staticApp.Labels[core.LabelTenant] = ws
	staticApp.Spec.Type = appv1alpha1.TypeStaticSite
	staticApp.Spec.PublishPath = "dist"

	imageBDS := conformApp(ws+"-"+imageBDSID, imageBDSID)
	imageBDS.Namespace = ws
	imageBDS.Labels[core.LabelTenant] = ws
	imageBDS.Spec.Type = appv1alpha1.TypeBuildSource
	imageBDS.Spec.Image = "docker.io/library/nginx:latest"
	imageBDS.Spec.Repo = ""

	gitBDS := conformApp(ws+"-"+gitBDSID, gitBDSID)
	gitBDS.Namespace = ws
	gitBDS.Labels[core.LabelTenant] = ws
	gitBDS.Spec.Type = appv1alpha1.TypeBuildSource
	gitBDS.Spec.Repo = "https://github.com/bex-co/example"
	gitBDS.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "oregon"}

	h, srv := serverWith(t,
		&core.Base{
			Client:    fakeClient(frankfurtApp, oregonApp, staticApp, imageBDS, gitBDS),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			Clock:     func() time.Time { return now },
			Plans:     proPlan(),
		},
		Deps{
			ProjectsStore: regionScopeProjects{
				project: store.Project{ID: prjID, TenantID: ws, Name: "fra-and-static"},
				services: []store.ProjectService{
					{ID: staticID, Name: staticApp.Name, Type: appv1alpha1.TypeStaticSite},
					{ID: frankfurtID, Name: frankfurtApp.Name, Type: appv1alpha1.TypeWebService},
				},
			},
			LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
				return []logs.LogEntry{{
					Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
					Message:   "hello from " + q.App,
					Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
				}}, nil
			},
			LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
				return []string{q.App + "-1"}, nil
			},
			ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: end, Value: 0.2}}}}, nil
			},
			RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.App}, Unit: "requests", Points: []metrics.MetricPoint{{Timestamp: end, Value: 1}}}}, nil
			},
			InstanceFilterValues: func(context.Context, metrics.InstanceFilterValuesRequest) ([]string, error) {
				return []string{"web-1"}, nil
			},
			PathFilterSuggestions: func(context.Context, metrics.PathFilterSuggestionsRequest) ([]string, error) {
				return []string{"/"}, nil
			},
			Region:       "fsn1",
			DashboardURL: "https://dashboard.bex.co",
		},
	)

	window := "&startTime=" + start + "&endTime=" + end
	named := func(resources ...string) string {
		return "resource=" + strings.Join(resources, "&resource=") + window
	}

	// Project scope combining static_site + frankfurt web succeeds with no region and with region=frankfurt.
	for _, path := range []string{
		"/v1/logs?project=" + prjID + window,
		"/v1/metrics/http-requests?project=" + prjID + window,
		"/v1/metrics/http-requests?project=" + prjID + "&region=frankfurt" + window,
		"/v1/metrics/http-requests?project=" + prjID + "&region=frankfurt&resource=" + staticID + window,
		"/v1/metrics/filters/path?project=" + prjID + window,
	} {
		conformDo(t, h, http.MethodGet, path, "", http.StatusOK)
	}

	// Named multi-resource REST: [static_site, frankfurt] and [image_bds, frankfurt] succeed.
	for _, path := range []string{
		"/v1/logs?" + named(staticID, frankfurtID),
		"/v1/logs/values?label=instance&" + named(staticID, frankfurtID),
		"/v1/metrics/http-requests?" + named(staticID, frankfurtID),
		"/v1/metrics/disk-usage?" + named(staticID, frankfurtID),
		"/v1/metrics/filters/application?" + named(staticID, frankfurtID),
		"/v1/metrics/filters/path?" + named(staticID, frankfurtID),
		"/v1/logs?" + named(imageBDSID, frankfurtID),
		"/v1/logs/values?label=instance&" + named(imageBDSID, frankfurtID),
	} {
		conformDo(t, h, http.MethodGet, path, "", http.StatusOK)
	}

	// Controls: git-backed oregon Build Source + frankfurt web, and static_site + oregon + frankfurt fail multiple_regions.
	for _, path := range []string{
		"/v1/logs?" + named(gitBDSID, frankfurtID),
		"/v1/logs/values?label=instance&" + named(gitBDSID, frankfurtID),
		"/v1/logs?" + named(staticID, oregonID, frankfurtID),
		"/v1/metrics/http-requests?" + named(staticID, oregonID, frankfurtID),
	} {
		w := conformDo(t, h, http.MethodGet, path, "", http.StatusBadRequest)
		if !strings.Contains(w.Body.String(), "multiple_regions") || !strings.Contains(w.Body.String(), "frankfurt, oregon") {
			t.Fatalf("GET %s = %s, want multiple_regions (frankfurt, oregon)", path, w.Body.String())
		}
	}

	// GraphQL: projectRegions lists only frankfurt; project and named queries with static_site + frankfurt succeed.
	gql := func(query string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL %s = %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if body := gql(`{"query":"{ projectRegions(projectId:\"` + prjID + `\") }"}`); !strings.Contains(body, `"projectRegions":["frankfurt"]`) {
		t.Fatalf("projectRegions(static_site + frankfurt) = %s, want [frankfurt]", body)
	}
	for _, query := range []string{
		`{"query":"{ logs(project:\"` + prjID + `\", startTime:\"` + start + `\", endTime:\"` + end + `\"){ logs { resource } } }"}`,
		`{"query":"{ metrics(query:{name:\"HTTP_REQUESTS\", start:\"` + start + `\", end:\"` + end + `\", filters:[{field:\"PROJECT\", values:[\"` + prjID + `\"]}]}) { series { unit } } }"}`,
		`{"query":"{ metrics(query:{name:\"HTTP_REQUESTS\", start:\"` + start + `\", end:\"` + end + `\", filters:[{field:\"RESOURCE\", values:[\"` + staticID + `\", \"` + frankfurtID + `\"]}]}) { series { unit } } }"}`,
		`{"query":"{ metricsFilters(query:{start:\"` + start + `\", end:\"` + end + `\", filters:[{field:\"RESOURCE\", values:[\"` + staticID + `\", \"` + frankfurtID + `\"]}], outputFilters:[\"INSTANCE\"]}) { values { field } } }"}`,
		`{"query":"{ metricsPathFilterSuggestions(query:{serviceIDs:[\"` + staticID + `\", \"` + frankfurtID + `\"]}) { paths } }"}`,
	} {
		if body := gql(query); strings.Contains(body, `"errors"`) {
			t.Fatalf("GraphQL %s = %s", query, body)
		}
	}

	// MCP: project-scoped and named-resource calls with static_site / image_bds succeed; git_oregon_bds + frankfurt fails.
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_logs", map[string]any{"project": prjID, "startTime": start, "endTime": end}},
		{"get_metrics", map[string]any{"project": prjID, "metricTypes": []string{"cpu_usage", "http_request_count"}, "startTime": start, "endTime": end}},
		{"list_logs", map[string]any{"resource": []string{staticID, frankfurtID}, "startTime": start, "endTime": end}},
		{"list_logs", map[string]any{"resource": []string{imageBDSID, frankfurtID}, "startTime": start, "endTime": end}},
		{"get_metrics", map[string]any{"resource": []string{staticID, frankfurtID}, "metricTypes": []string{"http_request_count"}, "startTime": start, "endTime": end}},
	} {
		if res := mcpCall(t, srv, caller, tc.tool, tc.args); res.IsError {
			t.Fatalf("MCP %s(%v) = %s", tc.tool, tc.args, mcpText(res))
		}
	}
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"resource": []string{gitBDSID, frankfurtID}, "startTime": start, "endTime": end}); !res.IsError || !strings.Contains(mcpText(res), "more than one region (frankfurt, oregon)") {
		t.Fatalf("MCP list_logs(git_oregon_bds, frankfurt) = %s, want multiple_regions", mcpText(res))
	}
}

// TestDatastoreNamedRegionChecksRespectKindAndBareNames pins w9/m800/t004
// (w31/500): serveDatastoreResources resolves each named resource's kind via
// cmp.Or(base.Kind, datastoreKindFor(id)) before checking regions so bare
// Postgres/KeyValue CR names succeed in the same region (and return
// multiple_regions across regions) rather than 404, while mismatched kind,
// invalid kind, and active-connections on services return their own refusal
// rather than multiple_regions.
func TestDatastoreNamedRegionChecksRespectKindAndBareNames(t *testing.T) {
	const ws = "tea-region500"
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	window := "&startTime=" + start + "&endTime=" + end

	dbObj := func(name, region string) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:        name,
				Namespace:   ws,
				Labels:      map[string]string{core.LabelTenant: ws},
				Annotations: map[string]string{appv1alpha1.AnnotationRegion: region},
			},
			Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb", StorageGB: 5},
		}
	}
	kvObj := func(name, region string) *appv1alpha1.KeyValue {
		return &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{
				Name:        name,
				Namespace:   ws,
				Labels:      map[string]string{core.LabelTenant: ws},
				Annotations: map[string]string{appv1alpha1.AnnotationRegion: region},
			},
			Spec: appv1alpha1.KeyValueSpec{Plan: "starter", StorageGB: 1},
		}
	}
	srvOreID := ids.New(ids.Service)
	srvFraID := ids.New(ids.Service)
	srvOre := conformApp("ore-svc", srvOreID)
	srvOre.Namespace = ws
	srvOre.Labels[core.LabelTenant] = ws
	srvOre.Spec.Type = appv1alpha1.TypeWebService
	srvOre.Spec.Tier = "starter"
	srvOre.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "oregon"}

	srvFra := conformApp("fra-svc", srvFraID)
	srvFra.Namespace = ws
	srvFra.Labels[core.LabelTenant] = ws
	srvFra.Spec.Type = appv1alpha1.TypeWebService
	srvFra.Spec.Tier = "starter"
	srvFra.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "frankfurt"}

	h, _ := serverWith(t,
		&core.Base{
			Client: fakeClient(
				dbObj("bare-pg-fra1", "frankfurt"),
				dbObj("bare-pg-fra2", "frankfurt"),
				dbObj("bare-pg-ore", "oregon"),
				kvObj("bare-kv-fra1", "frankfurt"),
				kvObj("bare-kv-fra2", "frankfurt"),
				kvObj("bare-kv-ore", "oregon"),
				srvOre,
				srvFra,
			),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			Clock:     func() time.Time { return now },
			Plans:     proPlan(),
		},
		Deps{
			DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.Resource}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: end, Value: 1024}}}}, nil
			},
			Region:       "fsn1",
			DashboardURL: "https://dashboard.bex.co",
		},
	)

	// Bare Postgres CR names: same region => 200; different regions => 400 multiple_regions.
	conformDo(t, h, http.MethodGet, "/v1/metrics/disk-usage?resource=bare-pg-fra1&resource=bare-pg-fra2"+window, "", http.StatusOK)
	w := conformDo(t, h, http.MethodGet, "/v1/metrics/disk-usage?resource=bare-pg-fra1&resource=bare-pg-ore"+window, "", http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "multiple_regions") || !strings.Contains(w.Body.String(), "frankfurt, oregon") {
		t.Fatalf("bare Postgres cross-region = %s, want multiple_regions", w.Body.String())
	}

	// Bare Key Value CR names with kind=keyvalue: same region => 200; different regions => 400 multiple_regions.
	conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=keyvalue&resource=bare-kv-fra1&resource=bare-kv-fra2"+window, "", http.StatusOK)
	w = conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=keyvalue&resource=bare-kv-fra1&resource=bare-kv-ore"+window, "", http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "multiple_regions") || !strings.Contains(w.Body.String(), "frankfurt, oregon") {
		t.Fatalf("bare KeyValue cross-region = %s, want multiple_regions", w.Body.String())
	}

	// Mismatched kind=database with two cross-region services => 404 (not multiple_regions).
	w = conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=database&resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusNotFound)
	if strings.Contains(w.Body.String(), "multiple_regions") {
		t.Fatalf("kind=database on services = %s, want 404", w.Body.String())
	}

	// Invalid kind=bogus with two cross-region services => 400 unknown datastore kind (not multiple_regions).
	w = conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=bogus&resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "unknown datastore kind") || !strings.Contains(w.Body.String(), "bogus") || strings.Contains(w.Body.String(), "multiple_regions") {
		t.Fatalf("kind=bogus on services = %s, want unknown datastore kind", w.Body.String())
	}

	// active-connections with two cross-region services => 400 active connections refusal (not multiple_regions).
	w = conformDo(t, h, http.MethodGet, "/v1/metrics/active-connections?resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "active connections need a Postgres (dpg-) or Key Value (red-) resource") || strings.Contains(w.Body.String(), "multiple_regions") {
		t.Fatalf("active-connections on services = %s, want active connections refusal", w.Body.String())
	}
}
