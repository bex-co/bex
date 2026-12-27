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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// w2/m1010: a malformed `level` pattern is the caller's 400 on every logs
// read, before the tail opens, and a time bound sent empty is refused where
// it used to read as omitted.

// A /regex/ that does not compile and a value over the length cap are refused
// on history, label values and the live tail, as the other line filters are.
func TestLevelPatternIsCheckedLikeTheOtherFilters(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, level := range []string{"/[/", strings.Repeat("a", maxFilterPatternLen+1)} {
		for _, route := range []string{"/v1/logs?", "/v1/logs/values?label=level&", "/v1/logs/subscribe?"} {
			// A subscribe that is not refused streams until its deadline.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route+"resource=web&level="+level, nil).WithContext(ctx))
			cancel()
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid level filter") {
				t.Errorf("%slevel=%.12s = %d %s, want a 400 naming the level filter", route, level, rec.Code, rec.Body.String())
			}
		}
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ logs(resource:"web", level:"/[/") { logs { message } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "invalid level filter") {
		t.Errorf("GraphQL logs(level:\"/[/\") errors = %v, want the level refusal", res.Errors)
	}

	cs := mcpLogsClient(t, svc)
	got, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{"resource": []string{"web"}, "level": []string{"/[/"}}})
	if err != nil || !got.IsError || !strings.Contains(rendertest.MCPText(t, got), "invalid level filter") {
		t.Errorf("MCP list_logs level=/[/ = %v %+v, want the level refusal", err, got)
	}
}

// GraphQL reads a bound sent "" or garbled as a refusal, as REST's gate
// does, and an omitted or null one as an open bound.
func TestGraphQLLogTimeBoundSentEmptyIsRefused(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z first boot ok"}}, sampleApp("web"), podFor("web", "web-1"))
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"startTime", "endTime"} {
		for _, sent := range []string{"", "yesterday"} {
			value := strconv.Quote(sent)
			for _, query := range []string{
				`{ logs(resource:"web", ` + field + `:` + value + `) { logs { message } } }`,
				`{ logLabelValues(resource:"web", label:"level", ` + field + `:` + value + `) }`,
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
				// REST's sentence, Render's schema decoder's (w6/m1173).
				want := `could not parse filter parameters: schema: error converting value for "` + field +
					`". Details: parsing time "` + sent + `" as "2006-01-02T15:04:05Z07:00": cannot parse "` + sent + `" as "2006"`
				if len(res.Errors) == 0 || res.Errors[0].Message != want {
					t.Errorf("%s errors = %v, want %q", query, res.Errors, want)
				}
			}
		}
	}
	for _, args := range []string{``} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ logs(resource:"web"` + args + `) { logs { message } } }`})
		if len(res.Errors) > 0 {
			t.Errorf("logs(%q) errors = %v, want the default window", args, res.Errors)
		}
	}
}

// A project, environment or region read that resolves to no sandbox group
// refuses the sandbox-only filters as a service read does, on REST, GraphQL
// and MCP, whether the scope is empty or holds only datastores.
func TestSandboxFiltersAreRefusedWhereNoSandboxGroupIsRead(t *testing.T) {
	svc, project := projectFixture()
	const sandboxRefusal = "sandbox group resource (sbg-)"
	for name, resources := range map[string][]savedsearch.Resource{
		"empty project":          nil,
		"datastore-only project": {{ID: postgresID, Name: "orders-db", Type: savedsearch.KindPostgres}},
		"full project":           {{ID: projectWeb, Name: "storefront", Type: "web_service"}},
	} {
		project.set(resources...)
		for _, filter := range []string{"sandbox=sbx-d4b2c0j5lhkc73a1b2e0", "type=sandbox"} {
			for _, route := range []string{"/v1/logs?", "/v1/logs/values?label=level&"} {
				rec := serveREST(svc, http.MethodGet, route+"project=prj-observed&startTime="+fixtureDay+"&"+filter)
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), sandboxRefusal) {
					t.Errorf("%s: %s%s = %d %s, want a 400 naming the sandbox group", name, route, filter, rec.Code, rec.Body.String())
				}
			}
		}
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range []string{`type:"sandbox"`, `sandbox:["sbx-d4b2c0j5lhkc73a1b2e0"]`} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ logs(project:"prj-observed", ` + args + `) { logs { message } } }`})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, sandboxRefusal) {
				t.Errorf("%s: GraphQL logs(%s) errors = %v, want the sandbox refusal", name, args, res.Errors)
			}
		}
		cs := mcpLogsClient(t, svc)
		for _, args := range []map[string]any{{"type": []string{"sandbox"}}, {"sandbox": []string{"sbx-d4b2c0j5lhkc73a1b2e0"}}} {
			args["project"] = "prj-observed"
			got, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
			if err != nil || !got.IsError || !strings.Contains(rendertest.MCPText(t, got), sandboxRefusal) {
				t.Errorf("%s: MCP list_logs %v = %v %+v, want the sandbox refusal", name, args, err, got)
			}
		}
	}
}

// With no resource at all the sandbox type is refused too, not answered as an
// empty page.
func TestSandboxTypeWithNoResourcesResolvedIsRefused(t *testing.T) {
	svc := &Service{}
	if err := svc.checkSandboxResources(context.Background(), nil, LogQuery{Types: []string{LogTypeSandbox}}); err == nil || !strings.Contains(err.Error(), "sandbox group resource (sbg-)") {
		t.Errorf("checkSandboxResources(no resources, type=sandbox) = %v, want the sandbox refusal", err)
	}
	if err := svc.checkSandboxResources(context.Background(), []string{sbxGroup}, LogQuery{Types: []string{LogTypeSandbox}, Sandbox: []string{"sbx-1"}}); err != nil {
		t.Errorf("a sandbox group read refused its own filters: %v", err)
	}
}
