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
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// TestMetricsReadsJudgeTheirArgumentsBeforeTheResource pins the order of
// Render's /metrics reads, read live on 2026-12-22 (w6/329): a read's
// arguments are judged before the resource it names is looked up, so a
// resource that does not exist and one the caller may not read answer the
// arguments' 400, as a resource the caller reads does. The resource is still
// authorized first, so the denied caller leaves its denied row.
func TestMetricsReadsJudgeTheirArgumentsBeforeTheResource(t *testing.T) {
	const (
		ownSrv     = "srv-c185th5c2rvvnhbfilt0" // projectIDs["web"]
		ownPG      = "dpg-c185th5c2rvvnhbfiltg"
		missingSrv = "srv-00000000000000000000"
		missingPG  = "dpg-00000000000000000000"
	)
	// The fixture's clock is 1970-01-12, so an endTime alone at the epoch
	// opens an hour before now and ends before it: Render's empty window.
	const emptyWindow = "&endTime=1970-01-01T00:00:00Z"
	const windowRefusal = "end time must be after start time"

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
	serve := func(svc *Service, path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller))
		return rec
	}

	// Each path takes its resource and then the arguments, which the control
	// leaves out to show the refusal is theirs.
	for _, tc := range []struct {
		path, args, refusal string
		datastore           bool
	}{
		{"/v1/metrics/cpu?resource=%s", emptyWindow, windowRefusal, false},
		{"/v1/metrics/memory?resource=%s", "&startTime=1970-01-02T00:00:00Z&endTime=1970-01-01T00:00:00Z", windowRefusal, false},
		{"/v1/metrics/http-latency?resource=%s&quantile=0.95", emptyWindow, windowRefusal, false},
		{"/v1/metrics/http-latency?resource=%s&quantile=0.95", "&quantile=2", "quantile must be a number between 0 and 1", false},
		{"/v1/metrics/http-requests?resource=%s", "&aggregateBy=bogus", "field aggregateBy has invalid value: bogus", false},
		{"/v1/metrics/instance-count?resource=%s", "&instance=bogus", "invalid filter for query name", false},
		{"/v1/metrics/cpu?resource=%s", "&aggregationMethod=bogus", "aggregationMethod must be one of", false},
		{"/v1/metrics/cpu?resource=%s", "&resolutionSeconds=1", "resolutionSeconds must be a number of at least 30", false},
		{"/v1/metrics/cpu?resource=%s", "&startTime=bogus", "startTime must be an RFC3339 timestamp", false},
		{"/v1/metrics/bandwidth?resource=%s", emptyWindow, windowRefusal, false},
		{"/v1/metrics/bandwidth-sources?resource=%s", emptyWindow, windowRefusal, false},
		{"/v1/metrics/filters/application?resource=%s", emptyWindow, windowRefusal, false},
		{"/v1/metrics/filters/http?service=%s", emptyWindow, windowRefusal, false},
		{"/v1/metrics/disk-usage?resource=%s", emptyWindow, windowRefusal, true},
		{"/v1/metrics/active-connections?resource=%s", emptyWindow, windowRefusal, true},
		{"/v1/metrics/replication-lag?resource=%s", emptyWindow, windowRefusal, true},
	} {
		own, missing := ownSrv, missingSrv
		if tc.datastore {
			own, missing = ownPG, missingPG
		}
		openSvc, _ := makeSvc(false)
		path := fmt.Sprintf(tc.path, missing) + tc.args
		if rec := serve(openSvc, path); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.refusal) {
			t.Errorf("missing resource GET %s = %d %s, want 400 %q", path, rec.Code, rec.Body, tc.refusal)
		}
		if rec := serve(openSvc, fmt.Sprintf(tc.path, missing)); rec.Code != http.StatusNotFound {
			t.Errorf("control: missing resource GET %s = %d %s, want 404", fmt.Sprintf(tc.path, missing), rec.Code, rec.Body)
		}

		deniedSvc, rows := makeSvc(true)
		path = fmt.Sprintf(tc.path, own) + tc.args
		if rec := serve(deniedSvc, path); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.refusal) {
			t.Errorf("denied GET %s = %d %s, want 400 %q", path, rec.Code, rec.Body, tc.refusal)
		}
		if rows.count() == 0 {
			t.Errorf("denied GET %s recorded no denied row", path)
		}
		deniedSvc, _ = makeSvc(true)
		if rec := serve(deniedSvc, fmt.Sprintf(tc.path, own)); rec.Code != http.StatusForbidden {
			t.Errorf("control: denied GET %s = %d %s, want 403", fmt.Sprintf(tc.path, own), rec.Code, rec.Body)
		}
	}

	// Render looks the resource up before the refusals it ties to the
	// resource: bandwidth-sources' 2025-03-09 floor, and filters/path's
	// filters. bex keeps the resource's answer first there.
	for _, path := range []string{
		"/v1/metrics/bandwidth-sources?resource=%s&startTime=1970-01-01T00:00:00Z",
		"/v1/metrics/filters/path?resource=%s&statusCode=bogus",
	} {
		openSvc, _ := makeSvc(false)
		if rec := serve(openSvc, fmt.Sprintf(path, missingSrv)); rec.Code != http.StatusNotFound {
			t.Errorf("missing resource GET %s = %d %s, want 404", fmt.Sprintf(path, missingSrv), rec.Code, rec.Body)
		}
		deniedSvc, _ := makeSvc(true)
		if rec := serve(deniedSvc, fmt.Sprintf(path, ownSrv)); rec.Code != http.StatusForbidden {
			t.Errorf("denied GET %s = %d %s, want 403", fmt.Sprintf(path, ownSrv), rec.Code, rec.Body)
		}
	}

	// A project or environment resolves before the window is judged, and
	// after a parameter that does not parse, as Render's does.
	openSvc, _ := makeSvc(false)
	for path, want := range map[string]int{
		"/v1/metrics/cpu?project=prj-missing" + emptyWindow: http.StatusNotFound,
		"/v1/metrics/cpu?project=prj-missing&quantile=2":    http.StatusBadRequest,
	} {
		if rec := serve(openSvc, path); rec.Code != want {
			t.Errorf("GET %s = %d %s, want %d", path, rec.Code, rec.Body, want)
		}
	}
	for path, want := range map[string]int{
		"/v1/metrics/cpu?project=prj-x" + emptyWindow:     http.StatusForbidden,
		"/v1/metrics/cpu?project=prj-x&quantile=2":        http.StatusBadRequest,
		"/v1/metrics/cpu?environment=evm-x" + emptyWindow: http.StatusForbidden,
	} {
		deniedSvc, rows := makeSvc(true)
		if rec := serve(deniedSvc, path); rec.Code != want {
			t.Errorf("denied GET %s = %d %s, want %d", path, rec.Code, rec.Body, want)
		}
		if rows.count() == 0 {
			t.Errorf("denied GET %s recorded no denied row", path)
		}
	}

	// MCP get_metrics: Render's handler judges its own arguments before it
	// reads anything, and the REST read it makes judges the window before the
	// resource (render-oss/render-mcp-server pkg/metrics/tools.go, repo.go).
	callMCP := func(svc *Service, args map[string]any) string {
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
		res, err := cs.CallTool(caller, &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil {
			return err.Error()
		}
		if !res.IsError {
			t.Fatalf("get_metrics(%v) succeeded, want an error", args)
		}
		return rendertest.MCPText(t, res)
	}
	for _, tc := range []struct {
		args    map[string]any
		refusal string
	}{
		{map[string]any{"metricTypes": []string{"cpu_usage"}, "endTime": "1970-01-01T00:00:00Z"}, windowRefusal},
		{map[string]any{"metricTypes": []string{"bandwidth_usage"}, "endTime": "1970-01-01T00:00:00Z"}, windowRefusal},
		{map[string]any{"metricTypes": []string{"cpu_usage"}, "startTime": "bogus"}, "invalid startTime format, expected RFC3339"},
		{map[string]any{"metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 2}, "invalid httpLatencyQuantile: 2.000000"},
		{map[string]any{"metricTypes": []string{"bogus"}}, "invalid metric type: bogus"},
		{map[string]any{"metricTypes": []string{"cpu_usage"}, "resolution": 1}, "resolution must be a number of at least 30"},
	} {
		openSvc, _ := makeSvc(false)
		args := map[string]any{"resourceId": missingSrv}
		for k, v := range tc.args {
			args[k] = v
		}
		if got := callMCP(openSvc, args); !strings.Contains(got, tc.refusal) {
			t.Errorf("missing resource get_metrics(%v) = %q, want %q", args, got, tc.refusal)
		}
		deniedSvc, rows := makeSvc(true)
		args["resourceId"] = ownSrv
		if got := callMCP(deniedSvc, args); !strings.Contains(got, tc.refusal) {
			t.Errorf("denied get_metrics(%v) = %q, want %q", args, got, tc.refusal)
		}
		if rows.count() == 0 {
			t.Errorf("denied get_metrics(%v) recorded no denied row", args)
		}
	}
	openSvc, _ = makeSvc(false)
	if got := callMCP(openSvc, map[string]any{"resourceId": missingSrv, "metricTypes": []string{"cpu_usage"}}); !strings.Contains(got, "not found") {
		t.Errorf("control: missing resource get_metrics = %q, want not found", got)
	}
	deniedSvc, _ := makeSvc(true)
	if got := callMCP(deniedSvc, map[string]any{"resourceId": ownSrv, "metricTypes": []string{"cpu_usage"}}); !strings.Contains(got, "forbidden") {
		t.Errorf("control: denied get_metrics = %q, want forbidden", got)
	}
}

// TestRESTNotFoundTellsNothingAboutAnotherWorkspace: REST answers a resource
// that exists nowhere Render's `not found: <id>` (w6/330, w6/342), and a
// resource that a workspace the request names does not hold the same answer,
// byte for byte, on a service, a Postgres and a filter read, so the sentence
// tells a caller nothing about the other workspace. GraphQL and MCP keep the
// 404 as it was.
func TestRESTNotFoundTellsNothingAboutAnotherWorkspace(t *testing.T) {
	const (
		otherSrv   = "srv-c185th5c2rvvnhbfilt9"
		otherPG    = "dpg-c185th5c2rvvnhbfilt9"
		missingSrv = "srv-c185th5c2rvvnhbfilt8"
		missingPG  = "dpg-c185th5c2rvvnhbfilt8"
	)
	app := sampleApp("other-web")
	app.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: otherSrv}
	db := sampleDatabase(otherPG, false)
	db.Labels = map[string]string{core.LabelTenant: "tea-other"}
	svc := newService(nil, nil, app, db)
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-mine", members: map[string]bool{"tea-mine": true, "tea-other": true}}
	named := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession}), "tea-mine")
	serve := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(named))
		return rec
	}
	for _, path := range []string{
		"/v1/metrics/cpu?resource=%s",
		"/v1/metrics/http-latency?quantile=0.5&resource=%s",
		"/v1/metrics/active-connections?resource=%s",
		"/v1/metrics/filters/application?resource=%s",
		"/v1/metrics/disk-usage?resource=%s",
	} {
		other, missing := otherSrv, missingSrv
		if strings.Contains(path, "disk-usage") {
			other, missing = otherPG, missingPG
		}
		held, absent := serve(fmt.Sprintf(path, other)), serve(fmt.Sprintf(path, missing))
		if absent.Code != http.StatusNotFound || !strings.Contains(absent.Body.String(), `"message":"not found: `+missing+`"`) {
			t.Errorf("GET %s = %d %s, want 404 not found: <id>", fmt.Sprintf(path, missing), absent.Code, absent.Body)
		}
		if held.Code != absent.Code || strings.ReplaceAll(held.Body.String(), other, missing) != absent.Body.String() {
			t.Errorf("GET %s = %d %s, want the answer an id that exists nowhere reads: %d %s", fmt.Sprintf(path, other), held.Code, held.Body, absent.Code, absent.Body)
		}
	}

	// GraphQL and MCP answer the 404 as before.
	if _, err := svc.namedResources(named, savedsearch.ResolvedScope{IDs: []string{missingSrv}}); !errors.Is(err, core.ErrNotFound) || err.Error() != "not found" {
		t.Errorf("namedResources(missing) = %v, want the plain 404", err)
	}
}
