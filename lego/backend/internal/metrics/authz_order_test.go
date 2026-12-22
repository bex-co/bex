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
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// TestRESTMetricsAuthorizesBeforeArgValidation pins the metrics authz
// invariant for the REST app-metrics surface: project/environment/region
// scopes and explicit resources resolve (and authorize) before semantic
// argument and window validation, like MCP get_metrics and every per-resource
// verb. An unauthorized caller naming a bad aggregateBy, aggregationMethod,
// quantile, or aggregateAllMethod reads 403/404, never the argument's 400.
func TestRESTMetricsAuthorizesBeforeArgValidation(t *testing.T) {
	svc, _ := projectFixture(t)
	svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	serveDenied := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		return rec
	}

	open, _ := projectFixture(t)
	serveOpen := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		open.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	badArgPaths := []string{
		"/v1/metrics/cpu?project=prj-x&quantile=abc",
		"/v1/metrics/cpu?project=prj-x&quantile=2",
		"/v1/metrics/http-requests?project=prj-x&aggregateBy=bogus",
		"/v1/metrics/cpu?project=prj-x&aggregationMethod=bogus",
		"/v1/metrics/cpu?project=prj-x&aggregateAllMethod=bogus",
		"/v1/metrics/bandwidth-sources?project=prj-x&quantile=abc",
	}

	// A denied caller is refused before any argument is judged, whatever it
	// holds — on metricQuery and on bandwidth-sources, which share
	// parseMetricParams.
	for _, path := range badArgPaths {
		if rec := serveDenied(path); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("denied %s = %d %s, want 403 or 404", path, rec.Code, rec.Body)
		}
	}
	// Control: the same caller with valid arguments is still refused.
	if rec := serveDenied("/v1/metrics/cpu?project=prj-x"); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied valid cpu read = %d %s, want 403 or 404", rec.Code, rec.Body)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	for _, path := range badArgPaths {
		if rec := serveOpen(path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized %s = %d %s, want 400", path, rec.Code, rec.Body)
		}
	}
	if body := serveOpen("/v1/metrics/cpu?project=prj-x&quantile=abc").Body.String(); !strings.Contains(body, "quantile must be a number between 0 and 1") {
		t.Errorf("authorized bad quantile body = %q, want the quantile refusal", body)
	}
}

type metricsAuditRows struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (a *metricsAuditRows) Record(_ context.Context, ev core.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

func (a *metricsAuditRows) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.events)
}

// TestMetricsAuthzBeforeValidationAcrossAllSurfaces pins w34-routine/188 across
// REST, GraphQL, MCP, and core verbs: unauthorized callers and nonexistent
// explicit resources paired with malformed timestamps, inverted windows, bad
// resolutions, aggregations, groupBy, quantiles, or unknown metric names
// receive 403/404 (with denied audit rows on denials), never 400, while
// authorized callers on real resources keep receiving 400.
func TestMetricsAuthzBeforeValidationAcrossAllSurfaces(t *testing.T) {
	const (
		ownSrv     = "srv-c185th5c2rvvnhbfilt0" // projectIDs["web"]
		ownPG      = "dpg-c185th5c2rvvnhbfiltg"
		missingSrv = "srv-00000000000000000000"
		missingPG  = "dpg-00000000000000000000"
		missingKV  = "red-00000000000000000000"
	)

	makeSvc := func(deny bool) (*Service, *metricsAuditRows) {
		svc, _ := projectFixture(t)
		db := sampleDatabase(ownPG, false)
		db.Labels = map[string]string{core.LabelTenant: "tea-a"}
		if err := svc.Client.Create(context.Background(), db); err != nil {
			t.Fatal(err)
		}
		rows := &metricsAuditRows{}
		svc.Audit = rows
		if deny {
			svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
		}
		return svc, rows
	}

	caller := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})

	serveRESTAs := func(svc *Service, path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller))
		return rec
	}

	// 1. REST: explicit nonexistent resource -> 404; denied caller -> 403 + audit row;
	// unauthorized project + invalid region -> 403.
	openSvc, _ := makeSvc(false)
	nonexistentREST := []string{
		"/v1/metrics/cpu?resource=" + missingSrv + "&startTime=bogus",
		"/v1/metrics/cpu?resource=" + missingSrv + "&aggregationMethod=bogus",
		"/v1/metrics/http-requests?resource=" + missingSrv + "&aggregateBy=bogus",
		"/v1/metrics/http-latency?resource=" + missingSrv + "&quantile=abc",
		"/v1/metrics/disk?resource=" + missingPG + "&startTime=bogus",
		"/v1/metrics/disk-usage?resource=" + missingPG + "&resolutionSeconds=1",
		"/v1/metrics/active-connections?resource=" + missingPG + "&startTime=bogus",
		"/v1/metrics/active-connections?resource=" + missingKV + "&startTime=bogus",
		"/v1/metrics/filters/application?resource=" + missingSrv + "&startTime=bogus",
		"/v1/metrics/filters/http?resource=" + missingSrv + "&resolutionSeconds=1",
		"/v1/metrics/filters/path?resource=" + missingSrv + "&statusCode=bogus",
		"/v1/metrics/bandwidth-sources?resource=" + missingSrv + "&startTime=bogus",
		"/v1/metrics/bandwidth-sources?resource=" + missingSrv + "&startTime=2020-01-01T00:00:00Z",
	}
	for _, path := range nonexistentREST {
		if rec := serveRESTAs(openSvc, path); rec.Code != http.StatusNotFound {
			t.Errorf("nonexistent REST GET %s = %d %s, want 404", path, rec.Code, rec.Body.String())
		}
	}

	deniedREST := []string{
		"/v1/metrics/cpu?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/http-requests?resource=" + ownSrv + "&aggregateBy=bogus",
		"/v1/metrics/disk?resource=" + ownPG + "&startTime=bogus",
		"/v1/metrics/active-connections?resource=" + ownPG + "&startTime=bogus",
		"/v1/metrics/active-connections?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/disk?resource=" + ownPG + "&kind=bogus&startTime=bogus",
		"/v1/metrics/filters/application?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/filters/http?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/filters/path?resource=" + ownSrv + "&statusCode=bogus",
		"/v1/metrics/bandwidth-sources?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/cpu?project=prj-x&region=mars&startTime=bogus",
	}
	for _, path := range deniedREST {
		deniedSvc, rows := makeSvc(true)
		if rec := serveRESTAs(deniedSvc, path); rec.Code != http.StatusForbidden {
			t.Errorf("denied REST GET %s = %d %s, want 403", path, rec.Code, rec.Body.String())
		}
		if rows.count() == 0 {
			t.Errorf("denied REST GET %s recorded 0 audit rows, want >= 1", path)
		}
	}

	// 2. GraphQL: Query.metrics (explicit & scoped), Query.projectMetrics,
	// Query.datastoreMetrics, and Query.metricsFilters (explicit & scoped).
	execGQL := func(svc *Service, query string) string {
		t.Helper()
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: caller, RequestString: query})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}

	nonexistentGQL := []string{
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + missingSrv + `"]}], name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + missingSrv + `"]}], name: "BOGUS", start: "bogus"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + missingSrv + `"]}], name: "CPU", aggregateBy: ["BOGUS"]}) { series { unit } } }`,
		`{ datastoreMetrics(query: {resource: "` + missingPG + `", name: "DISK", start: "bogus"}) { unit } }`,
		`{ datastoreMetrics(query: {resource: "` + missingPG + `", name: "BOGUS", start: "bogus"}) { unit } }`,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + missingSrv + `"]}], start: "bogus", outputFilters: ["INSTANCE"]}) { values { field } } }`,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + missingSrv + `"]}, {field: "RESOURCE_TYPE", values: ["bogus"]}], outputFilters: ["INSTANCE"]}) { values { field } } }`,
	}
	for _, q := range nonexistentGQL {
		if msg := execGQL(openSvc, q); !strings.Contains(msg, "not found") {
			t.Errorf("nonexistent GQL %s = %q, want not found", q, msg)
		}
	}

	deniedGQL := []string{
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], name: "BOGUS"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "PROJECT", values: ["prj-x"]}], name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "PROJECT", values: ["prj-x"]}], name: "BOGUS"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "PROJECT", values: ["prj-x"]}], name: "CPU", filterDocument: {version: 99, filters: []}}) { series { unit } } }`,
		`{ projectMetrics(query: {project: "prj-x", name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ projectMetrics(query: {project: "prj-x", name: "BOGUS", resolution: -1}) { series { unit } } }`,
		`{ datastoreMetrics(query: {resource: "` + ownPG + `", name: "DISK", start: "bogus"}) { unit } }`,
		`{ datastoreMetrics(query: {resource: "` + ownPG + `", name: "BOGUS", kind: "bogus"}) { unit } }`,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], start: "bogus", outputFilters: ["INSTANCE"]}) { values { field } } }`,
		`{ metricsFilters(query: {filters: [{field: "PROJECT", values: ["prj-x"]}, {field: "RESOURCE_TYPE", values: ["bogus"]}], start: "bogus", outputFilters: ["INSTANCE"]}) { values { field } } }`,
	}
	for _, q := range deniedGQL {
		deniedSvc, rows := makeSvc(true)
		if msg := execGQL(deniedSvc, q); !strings.Contains(msg, "forbidden") {
			t.Errorf("denied GQL %s = %q, want forbidden", q, msg)
		}
		if rows.count() == 0 {
			t.Errorf("denied GQL %s recorded 0 audit rows, want >= 1", q)
		}
	}

	// 3. MCP: get_metrics and get_datastore_metrics.
	callMCP := func(svc *Service, tool string, args map[string]any) string {
		t.Helper()
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(caller, serverT, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(caller, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		res, err := cs.CallTool(caller, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			return err.Error()
		}
		if !res.IsError {
			t.Fatalf("MCP %s(%v) succeeded, want error", tool, args)
		}
		return rendertest.MCPText(t, res)
	}

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_metrics", map[string]any{"resourceId": missingSrv, "metricTypes": []string{"cpu_usage"}, "startTime": "bogus"}},
		{"get_metrics", map[string]any{"resourceId": missingSrv, "metricTypes": []string{"cpu_usage"}, "endTime": "bogus"}},
		{"get_metrics", map[string]any{"resourceId": missingSrv, "metricTypes": []string{"cpu_usage"}, "resolution": 1}},
		{"get_metrics", map[string]any{"resourceId": missingSrv, "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 2}},
		{"get_metrics", map[string]any{"resourceId": missingSrv, "metricTypes": []string{"cpu_usage"}, "aggregateAllMethod": "BOGUS"}},
		{"get_datastore_metrics", map[string]any{"resourceId": missingPG, "metricTypes": []string{"cpu"}, "startTime": "bogus"}},
		{"get_datastore_metrics", map[string]any{"resourceId": missingPG, "metricTypes": []string{"disk"}, "resolution": 1}},
		{"get_datastore_metrics", map[string]any{"resourceId": missingKV, "metricTypes": []string{"kv_memory"}, "startTime": "bogus"}},
	} {
		if got := callMCP(openSvc, tc.tool, tc.args); !strings.Contains(got, "not found") {
			t.Errorf("nonexistent MCP %s(%v) = %q, want not found", tc.tool, tc.args, got)
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_metrics", map[string]any{"resourceId": ownSrv, "metricTypes": []string{"cpu_usage"}, "startTime": "bogus"}},
		{"get_metrics", map[string]any{"project": "prj-x", "metricTypes": []string{"cpu_usage"}, "startTime": "bogus"}},
		{"get_datastore_metrics", map[string]any{"resourceId": ownPG, "metricTypes": []string{"disk"}, "startTime": "bogus"}},
	} {
		deniedSvc, rows := makeSvc(true)
		if got := callMCP(deniedSvc, tc.tool, tc.args); !strings.Contains(got, "forbidden") {
			t.Errorf("denied MCP %s(%v) = %q, want forbidden", tc.tool, tc.args, got)
		}
		if rows.count() == 0 {
			t.Errorf("denied MCP %s(%v) recorded 0 audit rows, want >= 1", tc.tool, tc.args)
		}
	}

	// 4. Core service verbs: inverted window and invalid outputFilters run
	// after authorization.
	now := fixedClock()
	invertedStart, invertedEnd := now, now.Add(-time.Hour)
	deniedSvc, _ := makeSvc(true)
	if _, err := deniedSvc.Metrics(caller, MetricQuery{App: ownSrv, Metric: MetricCPU, Start: invertedStart, End: invertedEnd}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied Metrics(inverted) = %v, want ErrForbidden", err)
	}
	if _, err := deniedSvc.DatastoreMetrics(caller, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: ownPG, Metric: MetricDisk, Start: invertedStart, End: invertedEnd}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied DatastoreMetrics(inverted) = %v, want ErrForbidden", err)
	}
	if _, err := deniedSvc.MetricsFilters(caller, MetricsFiltersQuery{Resources: []string{ownSrv}, Start: invertedStart, End: invertedEnd, OutputFilters: []string{"INSTANCE", "INSTANCE"}}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied MetricsFilters(inverted+dup) = %v, want ErrForbidden", err)
	}
	if _, err := deniedSvc.PathFilterSuggestions(caller, PathFilterSuggestionsQuery{Apps: []string{ownSrv}, Start: invertedStart, End: invertedEnd}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied PathFilterSuggestions(inverted) = %v, want ErrForbidden", err)
	}

	// 5. Authorized controls: valid existing resources still receive 400.
	for _, path := range []string{
		"/v1/metrics/cpu?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/disk?resource=" + ownPG + "&startTime=bogus",
		"/v1/metrics/active-connections?resource=" + ownPG + "&startTime=bogus",
		"/v1/metrics/filters/application?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/filters/http?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/filters/path?resource=" + ownSrv + "&statusCode=bogus",
		"/v1/metrics/bandwidth-sources?resource=" + ownSrv + "&startTime=bogus",
		"/v1/metrics/cpu?project=prj-x&region=mars",
	} {
		if rec := serveRESTAs(openSvc, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized control REST GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	for _, q := range []string{
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], name: "BOGUS"}) { series { unit } } }`,
		`{ metrics(query: {filters: [{field: "PROJECT", values: ["prj-x"]}], name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ projectMetrics(query: {project: "prj-x", name: "CPU", start: "bogus"}) { series { unit } } }`,
		`{ datastoreMetrics(query: {resource: "` + ownPG + `", name: "DISK", start: "bogus"}) { unit } }`,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + ownSrv + `"]}], start: "bogus", outputFilters: ["INSTANCE"]}) { values { field } } }`,
	} {
		if msg := execGQL(openSvc, q); !strings.Contains(msg, "bad request") {
			t.Errorf("authorized control GQL %s = %q, want bad request", q, msg)
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_metrics", map[string]any{"resourceId": ownSrv, "metricTypes": []string{"cpu_usage"}, "startTime": "bogus"}},
		{"get_datastore_metrics", map[string]any{"resourceId": ownPG, "metricTypes": []string{"disk"}, "startTime": "bogus"}},
	} {
		if got := callMCP(openSvc, tc.tool, tc.args); !strings.Contains(got, "RFC3339") {
			t.Errorf("authorized control MCP %s(%v) = %q, want RFC3339 error", tc.tool, tc.args, got)
		}
	}
}

// missingScopeChecker holds only the listed relations, and only on tea-a.
type missingScopeChecker map[string]bool

func (c missingScopeChecker) Check(_ context.Context, _, relation, object string) (bool, error) {
	return object == core.WorkspaceObject("tea-a") && c[relation], nil
}

// TestAMissingMetricScopeNeedsActivityAccess pins what a project or
// environment scope that exists nowhere answers on every surface: a member
// without can_view_activity (Billing) is refused with one denied metrics row,
// exactly as a scope that exists refuses them, and a member who holds it reads
// the not-found and leaves no row.
func TestAMissingMetricScopeNeedsActivityAccess(t *testing.T) {
	billing := missingScopeChecker{core.RelCanView: true, core.RelCanViewBilling: true}
	viewer := missingScopeChecker{core.RelCanView: true, core.RelCanViewActivity: true}
	setup := func(authz core.Checker) (*Service, *metricsAuditRows) {
		svc, _ := projectFixture(t)
		rows := &metricsAuditRows{}
		svc.Authz, svc.Audit, svc.Workspace = authz, rows, coretest.Workspaces{"tea-a"}
		return svc, rows
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})
	keepAll := func(savedsearch.Resource) bool { return true }

	reads := map[string]func(*Service) error{
		"project": func(s *Service) error {
			_, err := s.resolveMetricScope(ctx, savedsearch.ScopeRequest{Project: "prj-missing"}, maxMetricResources, keepAll)
			return err
		},
		"environment": func(s *Service) error {
			_, err := s.resolveMetricScope(ctx, savedsearch.ScopeRequest{Environment: "evm-missing"}, maxMetricResources, keepAll)
			return err
		},
		"project view": func(s *Service) error {
			s.Projects = fakeProjects{err: core.NotFound("project")}
			_, err := s.projectMetrics(ctx, ProjectMetricQuery{Project: "prj-missing", Metric: MetricCPU})
			return err
		},
	}
	for name, read := range reads {
		svc, rows := setup(billing)
		if err := read(svc); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s without activity access = %v, want forbidden", name, err)
		}
		if len(rows.events) != 1 || rows.events[0].Outcome != core.AuditDenied || rows.events[0].Verb != AuditVerbMetrics ||
			rows.events[0].Resource != core.WorkspaceObject("tea-a") {
			t.Errorf("%s audit = %+v, want one denied %s row on tea-a", name, rows.events, AuditVerbMetrics)
		}

		svc, rows = setup(viewer)
		if err := read(svc); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s with activity access = %v, want not found", name, err)
		}
		if rows.count() != 0 {
			t.Errorf("%s audit = %+v, want no row", name, rows.events)
		}
	}

	// REST answers the same refusal for a missing scope as for a real one.
	svc, _ := setup(billing)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, scope := range []string{"project=prj-x", "project=prj-missing", "environment=evm-missing"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/metrics/cpu?"+scope, nil).WithContext(ctx))
		if rec.Code != http.StatusForbidden {
			t.Errorf("GET /v1/metrics/cpu?%s = %d %s, want 403", scope, rec.Code, rec.Body)
		}
	}

	// A scope outside the workspace the request names keeps ADR072's
	// not-found, which the projects read already recorded.
	svc, rows := setup(billing)
	svc.Projects = fakeProjects{err: core.ErrNotInNamedWorkspace}
	if err := reads["project"](svc); !errors.Is(err, core.ErrNotInNamedWorkspace) {
		t.Errorf("a scope outside the named workspace = %v, want not found there", err)
	}
	if rows.count() != 0 {
		t.Errorf("a scope outside the named workspace audit = %+v, want no second row", rows.events)
	}
}
