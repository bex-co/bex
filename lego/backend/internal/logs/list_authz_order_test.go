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

package logs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// list_authz_order_test.go pins the logs-read authz invariant across REST,
// GraphQL, and MCP: every scoped, project-view, multi-resource, explicit
// single-resource, and live-tail read authorizes its workspace/resource scope
// BEFORE judging caller-supplied filters, limits, or time bounds. An
// unauthorized caller, foreign ownerId, or nonexistent resource paired with a
// malformed filter or timestamp reads 403/404 (and emits a denied audit row on
// denials), never 400 — while an authorized caller targeting a real resource
// still reads each argument's 400 unchanged.

// deniedLogsService serves pod logs for web and web2 behind a checker that
// refuses every relation, with a project scope that refuses every listing:
// the unauthorized caller for these cells.
func deniedLogsService() *Service {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), sampleApp("web2"), podFor("web", "web-1"))
	svc.Base.Authz = denyLogChecker{}
	svc.Projects = &fakeProject{err: core.ErrForbidden}
	return svc
}

func serveLogsREST(svc *Service, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	return rec
}

// TestRESTLogsAuthorizeBeforeJudgingFilter is the invariant through the real
// REST verbs: denied + bad argument => the authz refusal, never 400.
func TestRESTLogsAuthorizeBeforeJudgingFilter(t *testing.T) {
	denied := func(path string) *httptest.ResponseRecorder {
		return serveLogsREST(deniedLogsService(), path)
	}

	badArgPaths := []string{
		"/v1/logs?project=prj-observed&limit=abc",
		"/v1/logs?project=prj-observed&limit=-1",
		"/v1/logs?project=prj-observed&startTime=yesterday",
		"/v1/logs?project=prj-observed&direction=bogus",
		"/v1/logs?project=prj-observed&taskRun=xyz",
		"/v1/logs?project=prj-observed&startTime=2026-12-12T00:00:01Z&endTime=2026-12-11T00:00:00Z",
		"/v1/logs?resource=web&resource=web2&limit=abc",
		"/v1/logs?resource=web&resource=web2&startTime=yesterday",
		"/v1/logs?resource=web&resource=web2&direction=bogus",
		"/v1/logs/values?project=prj-observed&label=host&limit=abc",
		"/v1/logs/values?project=prj-observed&label=host&startTime=yesterday",
	}
	for _, path := range badArgPaths {
		rec := denied(path)
		if rec.Code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400 %s, want the authz refusal, never the argument's 400", path, rec.Body.String())
		}
	}

	// Control: the same caller with valid arguments is refused, and every
	// bad-argument read answers exactly what it answers — no 400/403 split.
	validScoped := denied("/v1/logs?project=prj-observed")
	if validScoped.Code != http.StatusForbidden && validScoped.Code != http.StatusNotFound {
		t.Fatalf("denied valid scoped logs read = %d %s, want 403 or 404", validScoped.Code, validScoped.Body.String())
	}
	for _, path := range badArgPaths[:6] {
		rec := denied(path)
		if rec.Code != validScoped.Code || rec.Body.String() != validScoped.Body.String() {
			t.Errorf("denied GET %s = %d %s, want exactly the valid read's %d %s",
				path, rec.Code, rec.Body.String(), validScoped.Code, validScoped.Body.String())
		}
	}
	validNamed := denied("/v1/logs?resource=web&resource=web2")
	if validNamed.Code != http.StatusForbidden && validNamed.Code != http.StatusNotFound {
		t.Fatalf("denied valid named logs read = %d %s, want 403 or 404", validNamed.Code, validNamed.Body.String())
	}
	for _, path := range badArgPaths[6:9] {
		rec := denied(path)
		if rec.Code != validNamed.Code || rec.Body.String() != validNamed.Body.String() {
			t.Errorf("denied GET %s = %d %s, want exactly the valid read's %d %s",
				path, rec.Code, rec.Body.String(), validNamed.Code, validNamed.Body.String())
		}
	}
	validValues := denied("/v1/logs/values?project=prj-observed&label=host")
	if validValues.Code != http.StatusForbidden && validValues.Code != http.StatusNotFound {
		t.Fatalf("denied valid values read = %d %s, want 403 or 404", validValues.Code, validValues.Body.String())
	}
	for _, path := range badArgPaths[9:] {
		rec := denied(path)
		if rec.Code != validValues.Code || rec.Body.String() != validValues.Body.String() {
			t.Errorf("denied GET %s = %d %s, want exactly the valid read's %d %s",
				path, rec.Code, rec.Body.String(), validValues.Code, validValues.Body.String())
		}
	}

	// Control: an authorized caller still reads each argument's 400, and a
	// valid read still works — the reorder changes nothing past
	// authorization. The project listing succeeds here so the scoped cells
	// reach the argument judgment.
	allowed := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), sampleApp("web2"), podFor("web", "web-1"))
	allowed.Projects = &fakeProject{workspace: "tea-home", resources: []savedsearch.Resource{
		{ID: "web", Name: "web", Type: appv1alpha1.TypeWebService},
		{ID: "web2", Name: "web2", Type: appv1alpha1.TypeWebService},
	}}
	for _, path := range badArgPaths {
		if rec := serveLogsREST(allowed, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	if rec := serveLogsREST(allowed, "/v1/logs?resource=web&startTime="+fixtureDay); rec.Code != http.StatusOK {
		t.Errorf("authorized valid logs read = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestGraphQLLogsAuthorizeBeforeJudgingFilter is the same invariant through
// the real GraphQL fields. The resource arg names one resource (whose
// authorization lives in the verb, by design), so these cells read scoped: a
// project with an environment takes the direct scope path, not the saved
// view, whose document ordering is deferred.
func TestGraphQLLogsAuthorizeBeforeJudgingFilter(t *testing.T) {
	schema, err := gqlSchema(deniedLogsService())
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	denied := func(q string) string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 {
			t.Fatalf("denied %s: want an error, got none", q)
		}
		return res.Errors[0].Message
	}

	valid := denied(`{ logs(project:"prj-observed", environment:"evm-1") { logs { message } } }`)
	if !strings.Contains(valid, "forbidden") && !strings.Contains(valid, "not found") {
		t.Fatalf("denied valid logs = %q, want the authz refusal", valid)
	}
	for _, q := range []string{
		`{ logs(project:"prj-observed", environment:"evm-1", limit: -1) { logs { message } } }`,
		`{ logs(project:"prj-observed", environment:"evm-1", direction: "bogus") { logs { message } } }`,
		`{ logs(project:"prj-observed", environment:"evm-1", startTime: "yesterday") { logs { message } } }`,
	} {
		if msg := denied(q); msg != valid {
			t.Errorf("denied %s error = %q, want exactly the valid read's %q", q, msg, valid)
		}
	}

	validValues := denied(`{ logLabelValues(project:"prj-observed", environment:"evm-1", label: "host") }`)
	if !strings.Contains(validValues, "forbidden") && !strings.Contains(validValues, "not found") {
		t.Fatalf("denied valid logLabelValues = %q, want the authz refusal", validValues)
	}
}

// TestMCPListLogsAuthorizeBeforeJudgingFilter is the same invariant through
// the real list_logs tool.
func TestMCPListLogsAuthorizeBeforeJudgingFilter(t *testing.T) {
	svc := deniedLogsService()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	denied := func(args map[string]any) string {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil {
			return err.Error()
		}
		if res == nil {
			return "<nil result>"
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		if res.IsError {
			return "isError: " + sb.String()
		}
		return sb.String()
	}

	validScoped := denied(map[string]any{"project": "prj-observed"})
	if !strings.Contains(validScoped, "forbidden") && !strings.Contains(validScoped, "not found") {
		t.Fatalf("denied valid scoped list_logs = %q, want the authz refusal", validScoped)
	}
	for _, args := range []map[string]any{
		{"project": "prj-observed", "limit": -1},
		{"project": "prj-observed", "level": []string{"/(/"}},
		{"project": "prj-observed", "startTime": "yesterday"},
	} {
		if msg := denied(args); msg != validScoped {
			t.Errorf("denied list_logs(%v) = %q, want exactly the valid read's %q", args, msg, validScoped)
		}
	}

	validNamed := denied(map[string]any{"resource": []string{"web", "web2"}})
	if !strings.Contains(validNamed, "forbidden") && !strings.Contains(validNamed, "not found") {
		t.Fatalf("denied valid named list_logs = %q, want the authz refusal", validNamed)
	}
	for _, args := range []map[string]any{
		{"resource": []string{"web", "web2"}, "limit": -1},
		{"resource": []string{"web", "web2"}, "startTime": "yesterday"},
	} {
		if msg := denied(args); msg != validNamed {
			t.Errorf("denied list_logs(%v) = %q, want exactly the valid read's %q", args, msg, validNamed)
		}
	}
}

// TestLogsAuthzBeforeValidationExplicitAndSubscribeAcrossSurfaces pins
// w34-routine/188 across REST (/v1/logs, /v1/logs/values, /v1/logs/subscribe,
// projectSubscribe), GraphQL (logs, logLabelValues — single resource and
// project views), and MCP (list_logs, list_log_label_values):
//   - foreign ownerId -> 403 FORBIDDEN (never 400),
//   - unauthorized caller -> 403 FORBIDDEN with a denied audit row (never 400),
//   - nonexistent resource ID -> 404 NOT_FOUND (never 400),
//   - authorized caller on a real resource -> 400 bad request (control).
func TestLogsAuthzBeforeValidationExplicitAndSubscribeAcrossSurfaces(t *testing.T) {
	const (
		ownSrv        = "srv-own00000000000000001"
		missingSrv    = "srv-00000000000000000000"
		missingDB     = "dpg-00000000000000000000"
		ownWorkspace  = "tea-own"
		foreignWS     = "tea-other"
		ownProject    = "prj-observed"
		deniedProject = "prj-denied"
	)

	makeSvc := func(deny bool) (*Service, *auditRows) {
		app := sampleApp(core.CRName(ownWorkspace, "web"))
		app.Namespace = ownWorkspace
		app.Labels = map[string]string{core.LabelTenant: ownWorkspace, core.LabelAppID: ownSrv, core.LabelServiceName: "web"}
		pod := podFor(app.Name, "web-1")
		pod.Namespace = ownWorkspace
		svc := newService(map[string][]string{
			"web-1": {"2026-07-05T00:00:01Z boot ok"},
		}, app, pod)
		svc.Base.Workspace = coretest.Workspaces{ownWorkspace}
		rows := &auditRows{}
		svc.Base.Audit = rows
		if deny {
			svc.Base.Authz = denyLogChecker{}
			svc.Projects = &fakeProject{err: core.ErrForbidden}
		} else {
			svc.Projects = &fakeProject{
				workspace: ownWorkspace,
				resources: []savedsearch.Resource{{ID: ownSrv, Name: "web", Type: appv1alpha1.TypeWebService}},
			}
		}
		return svc, rows
	}

	caller := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession})

	serveRESTAs := func(svc *Service, path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller))
		return rec
	}

	// 1. REST: foreign ownerId (403) and nonexistent resource (404) on single
	// explicit resource across /v1/logs, /v1/logs/values, and /v1/logs/subscribe.
	allowedSvc, _ := makeSvc(false)
	for _, path := range []string{
		"/v1/logs?ownerId=" + foreignWS + "&resource=" + missingSrv + "&direction=bogus",
		"/v1/logs?ownerId=" + foreignWS + "&resource=" + ownSrv + "&startTime=bogus",
		"/v1/logs/values?ownerId=" + foreignWS + "&resource=" + missingSrv + "&label=level&direction=bogus",
		"/v1/logs/values?ownerId=" + foreignWS + "&resource=" + ownSrv + "&label=&direction=bogus",
		"/v1/logs/subscribe?ownerId=" + foreignWS + "&resource=" + missingSrv + "&direction=bogus",
		"/v1/logs/subscribe?ownerId=" + foreignWS + "&resource=" + ownSrv + "&startTime=bogus",
	} {
		if rec := serveRESTAs(allowedSvc, path); rec.Code != http.StatusForbidden {
			t.Errorf("foreign ownerId GET %s = %d %s, want 403", path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{
		"/v1/logs?resource=" + missingSrv + "&direction=bogus",
		"/v1/logs?resource=" + missingSrv + "&startTime=bogus",
		"/v1/logs?resource=" + missingSrv + "&taskRun=xyz",
		"/v1/logs?resource=" + missingDB + "&direction=bogus",
		"/v1/logs/values?resource=" + missingSrv + "&label=level&direction=bogus",
		"/v1/logs/values?resource=" + missingSrv + "&label=&startTime=bogus",
		"/v1/logs/subscribe?resource=" + missingSrv + "&direction=bogus",
		"/v1/logs/subscribe?resource=" + missingSrv + "&startTime=2026-12-12T00:00:01Z&endTime=2026-12-11T00:00:00Z",
	} {
		if rec := serveRESTAs(allowedSvc, path); rec.Code != http.StatusNotFound {
			t.Errorf("nonexistent resource GET %s = %d %s, want 404", path, rec.Code, rec.Body.String())
		}
	}

	// 2. REST: denied caller gets 403 + denied audit row across /v1/logs,
	// /v1/logs/values, /v1/logs/subscribe (single resource, scoped, and
	// projectSubscribe with filterDocument).
	for _, tc := range []struct {
		path      string
		wantAudit string
	}{
		{"/v1/logs?resource=" + ownSrv + "&direction=bogus", "denied " + AuditVerbQueryLogs},
		{"/v1/logs?resource=" + ownSrv + "&startTime=bogus", "denied " + AuditVerbQueryLogs},
		{"/v1/logs/values?resource=" + ownSrv + "&label=level&direction=bogus", "denied " + AuditVerbLogLabelValues},
		{"/v1/logs/subscribe?resource=" + ownSrv + "&direction=bogus", "denied " + AuditVerbFollowLogs},
		{"/v1/logs/subscribe?project=" + deniedProject + "&direction=bogus", ""},
		{"/v1/logs/subscribe?project=" + deniedProject + "&filterDocument=not-json&direction=bogus", ""},
	} {
		deniedSvc, rows := makeSvc(true)
		rec := serveRESTAs(deniedSvc, tc.path)
		if rec.Code != http.StatusForbidden {
			t.Errorf("denied GET %s = %d %s, want 403", tc.path, rec.Code, rec.Body.String())
		}
		if tc.wantAudit != "" {
			if got := rows.verbs(); len(got) != 1 || got[0] != tc.wantAudit {
				t.Errorf("denied GET %s audit = %v, want [%s]", tc.path, got, tc.wantAudit)
			}
		}
	}

	// 3. GraphQL: Query.logs and Query.logLabelValues — single resource and
	// project views (bare project & filterDocument) authorize first.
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

	for _, q := range []string{
		`{ logs(resource: "` + missingSrv + `", direction: "bogus") { hasMore } }`,
		`{ logs(resource: "` + missingSrv + `", startTime: "bogus", limit: -1) { hasMore } }`,
		`{ logLabelValues(resource: "` + missingSrv + `", label: "level", direction: "bogus") }`,
		`{ logLabelValues(resource: "` + missingSrv + `", label: "level", startTime: "bogus") }`,
	} {
		if msg := execGQL(allowedSvc, q); !strings.Contains(msg, "not found") {
			t.Errorf("nonexistent GQL %s = %q, want not found", q, msg)
		}
	}
	for _, tc := range []struct {
		query     string
		wantAudit string
	}{
		{`{ logs(resource: "` + ownSrv + `", direction: "bogus") { hasMore } }`, "denied " + AuditVerbQueryLogs},
		{`{ logs(project: "` + deniedProject + `", direction: "bogus") { hasMore } }`, ""},
		{`{ logs(project: "` + deniedProject + `", filterDocument: {version: 99, filters: []}, direction: "bogus") { hasMore } }`, ""},
		{`{ logLabelValues(resource: "` + ownSrv + `", label: "level", direction: "bogus") }`, "denied " + AuditVerbLogLabelValues},
		{`{ logLabelValues(project: "` + deniedProject + `", label: "bogus", direction: "bogus") }`, ""},
		{`{ logLabelValues(project: "` + deniedProject + `", filterDocument: {version: 99, filters: []}, label: "level", startTime: "bogus") }`, ""},
	} {
		deniedSvc, rows := makeSvc(true)
		if msg := execGQL(deniedSvc, tc.query); !strings.Contains(msg, "forbidden") {
			t.Errorf("denied GQL %s = %q, want forbidden", tc.query, msg)
		}
		if tc.wantAudit != "" {
			if got := rows.verbs(); len(got) != 1 || got[0] != tc.wantAudit {
				t.Errorf("denied GQL %s audit = %v, want [%s]", tc.query, got, tc.wantAudit)
			}
		}
	}

	// 4. MCP: list_logs and list_log_label_values — single explicit resource
	// returns not found (nonexistent) or forbidden + denied audit (unauthorized).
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
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return sb.String()
	}

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_logs", map[string]any{"resource": []string{missingSrv}, "level": []string{"/(/"}}},
		{"list_logs", map[string]any{"resource": []string{missingSrv}, "startTime": "bogus", "limit": -1}},
		{"list_log_label_values", map[string]any{"resource": []string{missingSrv}, "label": "level", "level": []string{"/(/"}}},
		{"list_log_label_values", map[string]any{"resource": []string{missingSrv}, "label": "level", "startTime": "bogus"}},
	} {
		if got := callMCP(allowedSvc, tc.tool, tc.args); !strings.Contains(got, "not found") {
			t.Errorf("nonexistent MCP %s(%v) = %q, want not found", tc.tool, tc.args, got)
		}
	}
	for _, tc := range []struct {
		tool      string
		args      map[string]any
		wantAudit string
	}{
		{"list_logs", map[string]any{"resource": []string{ownSrv}, "level": []string{"/(/"}}, "denied " + AuditVerbQueryLogs},
		{"list_log_label_values", map[string]any{"resource": []string{ownSrv}, "label": "level", "level": []string{"/(/"}}, "denied " + AuditVerbLogLabelValues},
	} {
		deniedSvc, rows := makeSvc(true)
		if got := callMCP(deniedSvc, tc.tool, tc.args); !strings.Contains(got, "forbidden") {
			t.Errorf("denied MCP %s(%v) = %q, want forbidden", tc.tool, tc.args, got)
		}
		if got := rows.verbs(); len(got) != 1 || got[0] != tc.wantAudit {
			t.Errorf("denied MCP %s audit = %v, want [%s]", tc.tool, got, tc.wantAudit)
		}
	}

	// 5. Controls: authorized caller on real resource/project still gets 400.
	for _, path := range []string{
		"/v1/logs?resource=" + ownSrv + "&direction=bogus",
		"/v1/logs/values?resource=" + ownSrv + "&label=level&direction=bogus",
		"/v1/logs/subscribe?resource=" + ownSrv + "&direction=bogus",
		"/v1/logs/subscribe?project=" + ownProject + "&filterDocument=not-json",
	} {
		if rec := serveRESTAs(allowedSvc, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized control GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	for _, q := range []string{
		`{ logs(resource: "` + ownSrv + `", direction: "bogus") { hasMore } }`,
		`{ logs(project: "` + ownProject + `", direction: "bogus") { hasMore } }`,
		`{ logLabelValues(resource: "` + ownSrv + `", label: "level", direction: "bogus") }`,
		`{ logLabelValues(project: "` + ownProject + `", label: "level", direction: "bogus") }`,
	} {
		if msg := execGQL(allowedSvc, q); !strings.Contains(msg, "bad request") {
			t.Errorf("authorized control GQL %s = %q, want bad request", q, msg)
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_logs", map[string]any{"resource": []string{ownSrv}, "level": []string{"/(/"}}},
		{"list_log_label_values", map[string]any{"resource": []string{ownSrv}, "label": "level", "level": []string{"/(/"}}},
	} {
		if got := callMCP(allowedSvc, tc.tool, tc.args); !strings.Contains(got, "bad request") {
			t.Errorf("authorized control MCP %s(%v) = %q, want bad request", tc.tool, tc.args, got)
		}
	}
}
