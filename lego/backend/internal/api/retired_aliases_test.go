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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// retired_aliases_test.go keeps the second names bex served for one operation
// retired (w22/m1228, the round after w1/m55). Each line says where a caller
// goes instead, so a name that is registered again fails with that pointer.
// docs/render-artifacts/deprecated-surface-removal-2026-12-27.md is the record
// a caller reads.

// retiredAlias is one retired name on one surface. surface is "MCP", "REST" or
// a GraphQL type ("Query", "Mutation", "Service", "ServiceEventDetails");
// replacement is what a caller uses instead, empty when nothing replaces it.
type retiredAlias struct{ surface, name, replacement, why string }

var retiredAliases = []retiredAlias{
	{"MCP", "list_service_events", "list_events", "Render's tool: eventTypes is an array, the first page reaches back 7 days, and the answer is text"},
	{"MCP", "get_git_connection", "list_git_connections", "a workspace holds several connections"},
	{"Query", "gitConnection", "gitConnections", "a workspace holds several connections"},
	{"REST", "GET /v1/git/connection", "GET /v1/git/connections", "a workspace holds several connections"},
	{"REST", "DELETE /v1/git/connection", "DELETE /v1/git/connections/{installationId}", "a delete names its installation"},
	{"Mutation", "setIdleTimeout", "", "a free web service spins down after a fixed 15 minutes, as on Render"},
	{"Service", "idleTTLSeconds", "", "a free web service spins down after a fixed 15 minutes, as on Render"},
	{"ServiceEventDetails", "instanceCountFrom", "fromInstances", "the name Render's API uses, as bex's REST and MCP do"},
	{"ServiceEventDetails", "instanceCountTo", "toInstances", "the name Render's API uses, as bex's REST and MCP do"},
}

// keptNames look like the retired ones but stay on purpose. A change that
// drops one has to drop it here too, and say why in the removal record.
var keptNames = []struct{ surface, name, why string }{
	{"MCP", "get_datastore_metrics", "no alias: a bex extension with data list_metrics lacks (disk, replication lag, slots, lock delays, load)"},
	{"ServiceEventDetails", "fromCount", "the released mobile app reads it"},
	{"ServiceEventDetails", "toCount", "the released mobile app reads it"},
}

func (a retiredAlias) String() string {
	if a.replacement == "" {
		return a.surface + " " + a.name + " was retired in w22/m1228 and nothing replaces it: " + a.why
	}
	return a.surface + " " + a.name + " was retired in w22/m1228 for " + a.replacement + ": " + a.why
}

// TestRetiredAliasesStayRetired: no retired name is served, its replacement
// is, and calling a retired tool or route answers as an unknown one does.
func TestRetiredAliasesStayRetired(t *testing.T) {
	tools := map[string]*mcp.Tool{}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		tools[tool.Name] = tool
	}
	schema := servedSchema(t)
	field := func(typeName, name string) bool {
		obj, ok := schema.TypeMap()[typeName].(*graphql.Object)
		if !ok {
			t.Fatalf("the schema has no object type %s", typeName)
		}
		_, served := obj.Fields()[name]
		return served
	}
	h, srv := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}, Deps{})
	unknownRoute := do(t, h, http.MethodGet, "/v1/git/no-such-route", testToken, "")
	cs := mcpSession(t, srv)

	for _, a := range retiredAliases {
		switch a.surface {
		case "MCP":
			if tools[a.name] != nil {
				t.Errorf("tools/list serves %s. %s", a.name, a)
			}
			if tools[a.replacement] == nil {
				t.Errorf("tools/list lacks %s, the replacement of %s", a.replacement, a.name)
			}
			_, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: a.name, Arguments: map[string]any{}})
			if want := mcpToolNotFound(a.name).Error(); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("calling %s = %v, want the unknown-tool refusal %q", a.name, err, want)
			}
		case "REST":
			method, path, _ := strings.Cut(a.name, " ")
			res := do(t, h, method, path, testToken, "")
			if res.Code != unknownRoute.Code || res.Body.String() != unknownRoute.Body.String() {
				t.Errorf("%s = %d %s, want what an unknown route answers, %d %s. %s",
					a.name, res.Code, res.Body, unknownRoute.Code, unknownRoute.Body, a)
			}
		default:
			if field(a.surface, a.name) {
				t.Errorf("GraphQL %s.%s is served. %s", a.surface, a.name, a)
			}
			if a.replacement != "" && !field(a.surface, a.replacement) {
				t.Errorf("GraphQL %s lacks %s, the replacement of %s", a.surface, a.replacement, a.name)
			}
		}
	}
	for _, k := range keptNames {
		served := tools[k.name] != nil
		if k.surface != "MCP" {
			served = field(k.surface, k.name)
		}
		if !served {
			t.Errorf("%s %s is no longer served; it stays because %s", k.surface, k.name, k.why)
		}
	}
	// REST PATCH and MCP update_service keep idleTTLSeconds, so 0 succeeds and
	// any other value gets the fixed-window sentence instead of an unknown
	// field (w1/m1124); TestIdleTTLRefusalIsTheSameOnRESTAndMCP holds the
	// answers.
	var properties map[string]any
	if tool := tools["update_service"]; tool != nil {
		schema, _ := tool.InputSchema.(map[string]any)
		properties, _ = schema["properties"].(map[string]any)
	}
	if _, ok := properties["idleTTLSeconds"]; !ok {
		t.Error("MCP update_service no longer takes idleTTLSeconds; it stays so that 0 succeeds and any other value gets the fixed-window sentence")
	}

	if unknownRoute.Code != http.StatusNotFound {
		t.Fatalf("an unknown route answered %d, want 404", unknownRoute.Code)
	}
	// The REST replacements are routed: without a GitHub App they answer 503,
	// never the unknown route's 404.
	for _, call := range [][2]string{{http.MethodGet, "/v1/git/connections"}, {http.MethodDelete, "/v1/git/connections/1"}} {
		if res := do(t, h, call[0], call[1], testToken, ""); res.Code == http.StatusNotFound {
			t.Errorf("%s %s = 404, want it routed", call[0], call[1])
		}
	}
}
