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
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// list_authz_order_test.go pins the logs-read authz invariant: a scoped or
// multi-resource historical read authorizes before judging its filter
// arguments, like the metrics, deploy-list, jobs, events, audit, build and
// delivery surfaces already do. An unauthorized caller naming a bad limit,
// time bound or type reads the authz refusal (whatever a valid read answers),
// never the argument's 400 — otherwise the 400/403 split tells an
// unauthorized caller which argument was wrong. An authorized caller still
// reads each argument's 400. REST, GraphQL and MCP share the resolveLogScope
// seam, so all three adapters authorize first.
//
// A single named resource keeps validation first, by design: its
// authorization lives in the per-resource verb (QueryLogs authorizes before
// its own validate), the same split the metrics sweep kept for
// explicit-resource reads. Reordering there would double-audit every read.
// Project-view filterDocument ordering and the live-tail subscription paths
// keep their own order too (the view builder interleaves parsing with
// validation, and tails gate slots and streaming headers first).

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
		"/v1/logs?project=prj-observed&type=bogus",
		"/v1/logs?project=prj-observed&taskRun=xyz",
		"/v1/logs?project=prj-observed&startTime=2026-12-12T00:00:01Z&endTime=2026-12-11T00:00:00Z",
		"/v1/logs?resource=web&resource=web2&limit=abc",
		"/v1/logs?resource=web&resource=web2&startTime=yesterday",
		"/v1/logs?resource=web&resource=web2&type=bogus",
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
		`{ logs(project:"prj-observed", environment:"evm-1", type: "bogus") { logs { message } } }`,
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
		{"project": "prj-observed", "type": []string{"bogus"}},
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
