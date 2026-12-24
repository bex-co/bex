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
	"net/http/httptest"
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

// TestProjectScopeReadsEveryRegionAndRegionStillFilters (w8/426, w10/m1020):
// a project holding an unstamped service, which is in oregon, and a frankfurt
// one answers its logs and CPU metrics with both services through REST,
// GraphQL and MCP, never Render's 400 `multiple_regions`: every resource runs
// in bex's one data center (ADR128). `region=frankfurt` still answers with
// only the frankfurt service.
func TestProjectScopeReadsEveryRegionAndRegionStillFilters(t *testing.T) {
	const ws = "tea-region426"
	now := currentHour()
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
			LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
				return []string{q.App + "-1"}, nil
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
	both := func(surface, body string) {
		t.Helper()
		if strings.Contains(body, "multiple_regions") || !strings.Contains(body, frankfurtID) || !strings.Contains(body, oregonID) {
			t.Fatalf("%s with no region read %s, want both %s and %s", surface, body, oregonID, frankfurtID)
		}
	}
	bothMetrics := func(surface string) {
		t.Helper()
		if got, want := readMetrics(), slices.Sorted(slices.Values([]string{frankfurtApp.Name, oregonApp.Name})); !slices.Equal(got, want) {
			t.Fatalf("%s with no region read the metrics of %v, want %v", surface, got, want)
		}
	}

	// REST: the region keeps its own resources; the unstamped service is in
	// oregon; a resource of the scope named outside the region reads nothing,
	// as Render's logs and metrics read it (w6/356, w6/369).
	onlyFrankfurt("REST logs", conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+"&region=frankfurt"+window, "", http.StatusOK).Body.String())
	w := conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+"&region=oregon"+window, "", http.StatusOK)
	if !strings.Contains(w.Body.String(), oregonID) || strings.Contains(w.Body.String(), frankfurtID) {
		t.Fatalf("REST logs region=oregon = %s, want only the unstamped %s", w.Body.String(), oregonID)
	}
	if body := conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+"&region=frankfurt&resource="+oregonID+window, "", http.StatusOK).Body.String(); strings.Contains(body, oregonID) {
		t.Fatalf("REST logs of the oregon resource with region=frankfurt = %s, want an empty page", body)
	}
	conformDo(t, h, http.MethodGet, "/v1/metrics/cpu?project="+prjID+"&region=frankfurt", "", http.StatusOK)
	onlyFrankfurtMetrics("REST metrics")

	// REST: no region over two regions reads both; one resource named in the
	// project reads only it, and both named read both.
	both("REST logs", conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+window, "", http.StatusOK).Body.String())
	both("REST logs of both named", conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+"&resource="+oregonID+"&resource="+frankfurtID+window, "", http.StatusOK).Body.String())
	both("REST log values", conformDo(t, h, http.MethodGet, "/v1/logs/values?ownerId="+ws+"&label=instance&project="+prjID+window, "", http.StatusOK).Body.String())
	conformDo(t, h, http.MethodGet, "/v1/metrics/cpu?project="+prjID, "", http.StatusOK)
	bothMetrics("REST metrics")
	onlyFrankfurt("REST logs resource", conformDo(t, h, http.MethodGet, "/v1/logs?ownerId="+ws+"&project="+prjID+"&resource="+frankfurtID+window, "", http.StatusOK).Body.String())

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
	if body := gql(`{"query":"{ logs(project:\"` + prjID + `\", resource:\"` + oregonID + `\", region:\"frankfurt\"){ logs { resource } } }"}`); strings.Contains(body, `"errors"`) || strings.Contains(body, oregonID) {
		t.Fatalf("GraphQL logs of an oregon resource with region=frankfurt = %s, want an empty page", body)
	}
	metricsQuery := func(filters string) string {
		return `{"query":"{ metrics(query:{name:\"CPU\", filters:[{field:\"PROJECT\", values:[\"` + prjID + `\"]}` + filters + `]}){ series { unit } } }"}`
	}
	if body := gql(metricsQuery(`, {field:\"REGION\", values:[\"frankfurt\"]}`)); strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL metrics REGION frankfurt = %s", body)
	}
	onlyFrankfurtMetrics("GraphQL metrics")
	body = gql(`{"query":"{ logs(project:\"` + prjID + `\", startTime:\"` + start + `\", endTime:\"` + end + `\"){ logs { resource } } }"}`)
	if strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL logs with no region = %s", body)
	}
	both("GraphQL logs", body)
	if body := gql(metricsQuery("")); strings.Contains(body, `"errors"`) {
		t.Fatalf("GraphQL metrics with no REGION = %s", body)
	}
	bothMetrics("GraphQL metrics")

	// MCP.
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjID, "region": "frankfurt", "startTime": start, "endTime": end})
	if res.IsError {
		t.Fatalf("MCP list_logs region=frankfurt: %s", mcpText(res))
	}
	onlyFrankfurt("MCP list_logs", mcpText(res))
	res = mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjID, "startTime": start, "endTime": end})
	if res.IsError {
		t.Fatalf("MCP list_logs with no region: %s", mcpText(res))
	}
	both("MCP list_logs", mcpText(res))
	if res := mcpCall(t, srv, caller, "get_metrics", map[string]any{"project": prjID, "region": "frankfurt", "metricTypes": []string{"cpu_usage"}}); res.IsError {
		t.Fatalf("MCP get_metrics region=frankfurt: %s", mcpText(res))
	}
	onlyFrankfurtMetrics("MCP get_metrics")
	if res := mcpCall(t, srv, caller, "get_metrics", map[string]any{"project": prjID, "metricTypes": []string{"cpu_usage"}}); res.IsError {
		t.Fatalf("MCP get_metrics with no region: %s", mcpText(res))
	}
	bothMetrics("MCP get_metrics")
}

// TestProjectViewReadsEveryRegionUnlessItNamesOne (w8/427, w10/m1020): a
// project holding an unstamped (oregon) web service and two frankfurt ones:
// its Application Logs view (GraphQL logs with a
// filterDocument), the Edit view's value discovery (logLabelValues), the live
// tail and the Service Metrics view (projectMetrics) each read only the
// region they name. With no region each reads all three, never Render's
// multiple_regions: every resource runs in bex's one data center (ADR128).
func TestProjectViewReadsEveryRegionUnlessItNamesOne(t *testing.T) {
	const ws = "tea-region427"
	// Inside the Pro plan's 14 days, which the reads floor at on the wall
	// clock (applyWorkspacePlan).
	now := time.Now().UTC().Truncate(time.Hour)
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
	all := []string{oregonID, frankfurtID, frankfurt2ID}

	// Application Logs, the view's filter document beside the region.
	const doc = `filterDocument:{version:1, filters:[]}`
	window := `, startTime:\"` + start + `\", endTime:\"` + end + `\"`
	viewLogs := func(args string) string {
		return gql(`{"query":"{ logs(project:\"` + prjID + `\", type:\"app\", ` + args + window + `){ logs { resource } resources { id } } }"}`)
	}
	reads("view logs region=frankfurt", viewLogs(doc+`, region:\"frankfurt\"`), frankfurtID, frankfurt2ID)
	reads("view logs region=oregon", viewLogs(doc+`, region:\"oregon\"`), oregonID)
	reads("view logs with no region", viewLogs(doc), all...)
	reads("a bare project view", gql(`{"query":"{ logs(project:\"`+prjID+`\"`+window+`){ logs { resource } } }"}`), all...)
	if body := viewLogs(doc + `, region:\"fsn1\"`); !strings.Contains(body, `"errors"`) || !strings.Contains(body, "region must be one of") {
		t.Fatalf("view logs region=fsn1 = %s, want Render's region refusal", body)
	}
	// A view whose own filters keep one resource reads it with no region.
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
	reads("logLabelValues with no region", values(""), all...)

	// The live tail streams a view over two regions, and refuses a region
	// outside Render's before it streams. A tail stays open until its client
	// leaves, so this client leaves on a short deadline.
	tail := "/v1/logs/subscribe?ownerId=" + ws + "&project=" + prjID + "&type=app&filterDocument=%7B%22version%22%3A1%2C%22filters%22%3A%5B%5D%7D"
	tailCtx, cancelTail := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelTail()
	tailReq := httptest.NewRequest(http.MethodGet, tail, nil).WithContext(tailCtx)
	tailReq.Header.Set("Authorization", "Bearer "+testToken)
	tailRec := httptest.NewRecorder()
	h.ServeHTTP(tailRec, tailReq)
	if tailRec.Code != http.StatusOK || strings.Contains(tailRec.Body.String(), "multiple_regions") {
		t.Fatalf("project tail with no region = %d %s, want it to stream", tailRec.Code, tailRec.Body.String())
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
	reads("projectMetrics with no region", metricsBody(""), all...)
	if got := readMetrics(); !slices.Equal(got, slices.Sorted(slices.Values(all))) {
		t.Fatalf("projectMetrics with no region read %v, want %v", got, all)
	}
}

// TestNamedResourcesInTwoRegionsReadTogether (w8/428, w10/m1020): resources
// named with `resource` and no project are read whatever regions they name,
// where Render's logs read "all resources must be in the same region" and
// its metrics answer 400 `multiple_regions`: every resource runs in bex's one
// data center (ADR128). An unstamped service, which is in oregon, and a
// frankfurt one read together on REST logs, log values, the tail and the
// metrics endpoints, on GraphQL metrics and metricsFilters, and on MCP, as
// two oregon services do. A frankfurt service of another workspace answers
// its own refusal, never a 400 that would name its region.
func TestNamedResourcesInTwoRegionsReadTogether(t *testing.T) {
	const ws = "tea-region428"
	now := currentHour()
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
			RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.App}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: end, Value: 1}}}}, nil
			},
			DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
				return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.Resource}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: end, Value: 1024}}}}, nil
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
	twoRegions := named(oregonID, frankfurtID)
	oneRegion := named(oregonID, oregon2ID)
	readsBoth := func(surface, body string) {
		t.Helper()
		if strings.Contains(body, "multiple_regions") || !strings.Contains(body, oregonID) || !strings.Contains(body, frankfurtID) {
			t.Fatalf("%s over two regions = %s, want both %s and %s", surface, body, oregonID, frankfurtID)
		}
	}

	// REST: logs, log values and the CPU metrics answer with both services;
	// the other metrics endpoints, a filter discovery among them, answer 200.
	for _, path := range []string{
		"/v1/logs?ownerId=" + ws + "&" + twoRegions,
		"/v1/logs/values?ownerId=" + ws + "&label=instance&" + twoRegions,
		"/v1/metrics/cpu?" + twoRegions,
	} {
		readsBoth("GET "+path, conformDo(t, h, http.MethodGet, path, "", http.StatusOK).Body.String())
	}
	for _, path := range []string{
		"/v1/metrics/disk-usage?" + twoRegions,
		"/v1/metrics/bandwidth-sources?" + twoRegions,
		"/v1/metrics/filters/application?" + twoRegions,
		"/v1/metrics/filters/path?resource=" + oregonID + "&resource=" + frankfurtID,
		"/v1/logs?ownerId=" + ws + "&" + oneRegion,
		"/v1/logs/values?ownerId=" + ws + "&label=instance&" + oneRegion,
		"/v1/metrics/cpu?" + oneRegion,
		"/v1/metrics/filters/application?" + oneRegion,
	} {
		if body := conformDo(t, h, http.MethodGet, path, "", http.StatusOK).Body.String(); strings.Contains(body, "multiple_regions") {
			t.Fatalf("GET %s = %s", path, body)
		}
	}
	// The tail streams both. It stays open until its client leaves, so this
	// client leaves on a short deadline.
	tailCtx, cancelTail := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelTail()
	tailReq := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?ownerId="+ws+"&"+twoRegions, nil).WithContext(tailCtx)
	tailReq.Header.Set("Authorization", "Bearer "+testToken)
	tailRec := httptest.NewRecorder()
	h.ServeHTTP(tailRec, tailReq)
	if tailRec.Code != http.StatusOK || strings.Contains(tailRec.Body.String(), "multiple_regions") {
		t.Fatalf("GET /v1/logs/subscribe over two regions = %d %s, want it to stream", tailRec.Code, tailRec.Body.String())
	}
	// The other workspace's frankfurt service is refused as it is alone:
	// the 400 never tells a caller where a resource it cannot read is.
	for _, path := range []string{"/v1/logs?ownerId=" + ws + "&" + named(oregonID, foreignID), "/v1/metrics/cpu?" + named(oregonID, foreignID)} {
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
	// Each series of GraphQL metrics is labelled with its resource.
	var twoRegionMetrics struct {
		Data struct {
			Metrics struct {
				Series []struct {
					Labels []struct{ Field, Value string }
				}
			}
		}
		Errors []any
	}
	gqlLabelled := `{"query":"{ metrics(query:{name:\"CPU\", start:\"` + start + `\", end:\"` + end + `\", filters:[` + gqlResources(oregonID, frankfurtID) + `]}){ series { labels { field value } } } }"}`
	if body := gql(gqlLabelled); json.Unmarshal([]byte(body), &twoRegionMetrics) != nil || len(twoRegionMetrics.Errors) > 0 {
		t.Fatalf("GraphQL metrics over two regions = %s", body)
	}
	var seriesOf []string
	for _, series := range twoRegionMetrics.Data.Metrics.Series {
		for _, l := range series.Labels {
			if l.Field == "RESOURCE" {
				seriesOf = append(seriesOf, l.Value)
			}
		}
	}
	if slices.Sort(seriesOf); !slices.Equal(seriesOf, slices.Sorted(slices.Values([]string{oregonID, frankfurtID}))) {
		t.Fatalf("GraphQL metrics over two regions answered the series of %v, want %s and %s", seriesOf, oregonID, frankfurtID)
	}
	for _, query := range []string{metricsQuery(oregonID, frankfurtID), filtersQuery(oregonID, frankfurtID), metricsQuery(oregonID, oregon2ID), filtersQuery(oregonID, oregon2ID)} {
		if body := gql(query); strings.Contains(body, `"errors"`) {
			t.Fatalf("GraphQL %s = %s", query, body)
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
		res := mcpRead(tool.name, tool.args(), oregonID, frankfurtID)
		if res.IsError {
			t.Fatalf("MCP %s over two regions: %s", tool.name, mcpText(res))
		}
		readsBoth("MCP "+tool.name, mcpText(res))
		if res := mcpRead(tool.name, tool.args(), oregonID, oregon2ID); res.IsError {
			t.Fatalf("MCP %s over one region: %s", tool.name, mcpText(res))
		}
	}
}

// TestRegionlessStaticSiteAndBuildSourcesReadBesideServices pins w9/m800/t003
// (w31/494, w31/501) and w10/m1020: pairing a global static_site or a Build
// Source (bds-..., image-backed or a git-backed oregon one) with a frankfurt
// service succeeds across REST, GraphQL and MCP for both project-scoped and
// named-resource queries, as a mix of oregon and frankfurt services does;
// `region=frankfurt` keeps the global static site, and the Region picker
// lists no region for it.
func TestRegionlessStaticSiteAndBuildSourcesReadBesideServices(t *testing.T) {
	const ws = "tea-region800"
	now := currentHour()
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
		"/v1/logs?ownerId=" + ws + "&project=" + prjID + window,
		"/v1/metrics/http-requests?project=" + prjID + window,
		"/v1/metrics/http-requests?project=" + prjID + "&region=frankfurt" + window,
		"/v1/metrics/http-requests?project=" + prjID + "&region=frankfurt&resource=" + staticID + window,
		"/v1/metrics/filters/path?project=" + prjID,
	} {
		conformDo(t, h, http.MethodGet, path, "", http.StatusOK)
	}

	// Named multi-resource REST: [static_site, frankfurt] and [image_bds, frankfurt] succeed.
	for _, path := range []string{
		"/v1/logs?ownerId=" + ws + "&" + named(staticID, frankfurtID),
		"/v1/logs/values?ownerId=" + ws + "&label=instance&" + named(staticID, frankfurtID),
		"/v1/metrics/http-requests?" + named(staticID, frankfurtID),
		"/v1/metrics/disk-usage?" + named(staticID, frankfurtID),
		"/v1/metrics/filters/application?" + named(staticID, frankfurtID),
		"/v1/metrics/filters/path?resource=" + staticID + "&resource=" + frankfurtID,
		"/v1/logs?ownerId=" + ws + "&" + named(imageBDSID, frankfurtID),
		"/v1/logs/values?ownerId=" + ws + "&label=instance&" + named(imageBDSID, frankfurtID),
	} {
		conformDo(t, h, http.MethodGet, path, "", http.StatusOK)
	}

	// A git-backed oregon Build Source + frankfurt web, and static_site +
	// oregon + frankfurt, read every one they name. A Build Source's lines
	// name no instance (w6/365), so its values read is the resource label's.
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/v1/logs?ownerId=" + ws + "&" + named(gitBDSID, frankfurtID), []string{gitBDSID, frankfurtID}},
		{"/v1/logs/values?ownerId=" + ws + "&label=resource&" + named(gitBDSID, frankfurtID), []string{gitBDSID, frankfurtID}},
		{"/v1/logs?ownerId=" + ws + "&" + named(staticID, oregonID, frankfurtID), []string{oregonID, frankfurtID}},
		{"/v1/metrics/http-requests?" + named(staticID, oregonID, frankfurtID), []string{staticID, oregonID, frankfurtID}},
	} {
		body := conformDo(t, h, http.MethodGet, tc.path, "", http.StatusOK).Body.String()
		for _, id := range tc.want {
			if !strings.Contains(body, id) {
				t.Fatalf("GET %s = %s, want %s read", tc.path, body, id)
			}
		}
	}

	// GraphQL: project and named queries with static_site + frankfurt succeed.
	gql := func(query string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, query)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL %s = %d %s", query, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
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

	// MCP: project-scoped and named-resource calls with static_site / image_bds / git_oregon_bds succeed.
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
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"resource": []string{gitBDSID, frankfurtID}, "startTime": start, "endTime": end}); res.IsError || !strings.Contains(mcpText(res), gitBDSID) || !strings.Contains(mcpText(res), frankfurtID) {
		t.Fatalf("MCP list_logs(git_oregon_bds, frankfurt) = %s, want both read", mcpText(res))
	}
}

// TestDatastoreNamedResourcesRespectKindAndBareNames pins w9/m800/t004
// (w31/500) and w10/m1020: serveDatastoreResources resolves each named
// resource's kind via cmp.Or(base.Kind, datastoreKindFor(id)), so bare
// Postgres/KeyValue CR names read rather than 404, in one region or across
// regions, while mismatched kind, invalid kind, and active-connections on
// services return their own refusal.
func TestDatastoreNamedResourcesRespectKindAndBareNames(t *testing.T) {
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

	// Bare Postgres CR names read in one region and across regions.
	for _, pair := range [][2]string{{"bare-pg-fra1", "bare-pg-fra2"}, {"bare-pg-fra1", "bare-pg-ore"}} {
		body := conformDo(t, h, http.MethodGet, "/v1/metrics/disk-usage?resource="+pair[0]+"&resource="+pair[1]+window, "", http.StatusOK).Body.String()
		if !strings.Contains(body, pair[0]) || !strings.Contains(body, pair[1]) {
			t.Fatalf("bare Postgres %v = %s, want both read", pair, body)
		}
	}

	// Bare Key Value CR names with kind=keyvalue read in one region and across regions.
	for _, pair := range [][2]string{{"bare-kv-fra1", "bare-kv-fra2"}, {"bare-kv-fra1", "bare-kv-ore"}} {
		body := conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=keyvalue&resource="+pair[0]+"&resource="+pair[1]+window, "", http.StatusOK).Body.String()
		if !strings.Contains(body, pair[0]) || !strings.Contains(body, pair[1]) {
			t.Fatalf("bare Key Value %v = %s, want both read", pair, body)
		}
	}

	// Mismatched kind=database with two cross-region services => 404.
	conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=database&resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusNotFound)

	// Invalid kind=bogus with two cross-region services => 400 naming the
	// kinds, and not the one sent (w22/m1214).
	w := conformDo(t, h, http.MethodGet, "/v1/metrics/disk?kind=bogus&resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "kind must be one of database|keyvalue|service") || strings.Contains(w.Body.String(), "bogus") {
		t.Fatalf("kind=bogus on services = %s, want the kinds named and not the value", w.Body.String())
	}

	// active-connections with two cross-region services => [], as Render
	// answers a service's active connections (w6/342).
	w = conformDo(t, h, http.MethodGet, "/v1/metrics/active-connections?resource="+srvOreID+"&resource="+srvFraID+window, "", http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("active-connections on services = %s, want []", w.Body.String())
	}
}
