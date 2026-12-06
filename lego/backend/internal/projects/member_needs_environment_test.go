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

package projects

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/m764 t002: on Render a resource joins a project only through one of its
// environments, so bex's project membership writes refuse a resource in none
// of the project's environments, with one code and before any write, on REST,
// GraphQL and MCP alike. Keeping and dropping members works as before.

// memberFixture is project prj-1 (environment env-1) keeping "keep" of each
// kind, "ungrouped" of each kind in no project, and "elsewhere" of each kind in
// prj-2's environment env-2.
func memberFixture(t *testing.T) (*Service, *fakeProjectStore, map[string]*fakeResourceIndex) {
	t.Helper()
	base := newFakeProjectStore(
		store.Project{ID: "prj-1", TenantID: "tea-a", Name: "one"},
		store.Project{ID: "prj-2", TenantID: "tea-a", Name: "two"},
	).withEnv("keep", "elsewhere")
	base.services["prj-1"] = []string{"keep"}
	base.services["prj-2"] = []string{"elsewhere"}
	st := withEnvironments(base,
		store.Environment{ID: "env-1", ProjectID: "prj-1", TenantID: "tea-a"},
		store.Environment{ID: "env-2", ProjectID: "prj-2", TenantID: "tea-a"})
	indexes := map[string]*fakeResourceIndex{}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
	for _, kind := range setKinds {
		idx := newFakeResourceIndex("tea-a",
			projectResource{id: "keep", projectID: "prj-1", environmentID: "env-1"},
			projectResource{id: "ungrouped"},
			projectResource{id: "elsewhere", projectID: "prj-2", environmentID: "env-2"},
		)
		kind.wire(svc, idx)
		indexes[kind.name] = idx
	}
	return svc, base, indexes
}

// membershipSurfaces writes one kind's project list on one surface and
// returns the refusal's code ("" for none) and its message.
var membershipSurfaces = map[string]func(t *testing.T, svc *Service, field string, ids []string) (code, message string){
	"REST": func(t *testing.T, svc *Service, field string, ids []string) (string, string) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		route := map[string]string{"serviceIds": "service-links", "databaseIds": "database-links", "keyValueIds": "keyvalue-links"}[field]
		idsJSON, _ := json.Marshal(ids)
		body := `{"` + strings.TrimSuffix(field, "s") + `s":` + string(idsJSON) + `}`
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/v1/projects/prj-1/"+route, strings.NewReader(body)).WithContext(ctxAs("user-a")))
		if rec.Code < 300 {
			return "", ""
		}
		var out struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != http.StatusConflict {
			t.Fatalf("PUT %s = %d %s, want 409", route, rec.Code, rec.Body.String())
		}
		return out.Code, out.Message
	},
	"GraphQL": func(t *testing.T, svc *Service, field string, ids []string) (string, string) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		mutation := map[string]string{"serviceIds": "setProjectServices", "databaseIds": "setProjectDatabases", "keyValueIds": "setProjectKeyValues"}[field]
		res := graphql.Do(graphql.Params{
			Schema: schema, Context: ctxAs("user-a"),
			RequestString:  `mutation($ids: [String!]!) { ` + mutation + `(id: "prj-1", ` + field + `: $ids) { id } }`,
			VariableValues: map[string]any{"ids": ids},
		})
		if len(res.Errors) == 0 {
			return "", ""
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return code, res.Errors[0].Message
	},
	"MCP": func(t *testing.T, svc *Service, field string, ids []string) (string, string) {
		ctx := ctxAs("user-a")
		res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "update_project", Arguments: map[string]any{"id": "prj-1", field: ids}})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			return "", ""
		}
		raw, _ := json.Marshal(res.Content)
		code := ""
		if strings.Contains(string(raw), CodeProjectMemberNeedsEnvironment) {
			code = CodeProjectMemberNeedsEnvironment
		}
		return code, string(raw)
	},
}

var membershipFields = map[string]string{"Services": "serviceIds", "Databases": "databaseIds", "KeyValues": "keyValueIds"}

func TestProjectMembershipRefusesAResourceInNoneOfItsEnvironments(t *testing.T) {
	for surface, write := range membershipSurfaces {
		for kind, field := range membershipFields {
			for _, added := range []string{"ungrouped", "elsewhere"} {
				t.Run(surface+"/"+kind+"/"+added, func(t *testing.T) {
					svc, st, indexes := memberFixture(t)
					code, message := write(t, svc, field, []string{"keep", added})
					if code != CodeProjectMemberNeedsEnvironment {
						t.Fatalf("adding %s = code %q (%s), want %s", added, code, message, CodeProjectMemberNeedsEnvironment)
					}
					want := "POST /v1/environments/{environmentId}/resources"
					if surface == "MCP" {
						want = "update_environment"
					}
					if !strings.Contains(message, added) || !strings.Contains(message, want) {
						t.Errorf("message %q does not name %s and %s", message, added, want)
					}
					// Nothing changed: both projects' lists and every placement.
					if !slices.Equal(st.services["prj-1"], []string{"keep"}) || !slices.Equal(st.services["prj-2"], []string{"elsewhere"}) || !st.envAttached["elsewhere"] {
						t.Errorf("services moved: prj-1=%v prj-2=%v", st.services["prj-1"], st.services["prj-2"])
					}
					if kind != "Services" {
						if idx := indexes[kind]; len(idx.relabels) != 0 {
							t.Errorf("%s relabeled %v", kind, idx.relabelPairs())
						}
					}
				})
			}
		}
	}
}

func TestProjectMembershipStillKeepsAndDropsMembers(t *testing.T) {
	for surface, write := range membershipSurfaces {
		for kind, field := range membershipFields {
			t.Run(surface+"/"+kind, func(t *testing.T) {
				svc, st, indexes := memberFixture(t)
				if code, message := write(t, svc, field, []string{"keep"}); code != "" {
					t.Fatalf("keeping the member = %s %s, want success", code, message)
				}
				if code, message := write(t, svc, field, []string{}); code != "" {
					t.Fatalf("dropping the member = %s %s, want success", code, message)
				}
				if kind == "Services" {
					if len(st.services["prj-1"]) != 0 {
						t.Errorf("services = %v after dropping, want none", st.services["prj-1"])
					}
					return
				}
				if got := join(indexes[kind].relabelPairs()); got != "keep=>" {
					t.Errorf("relabels = %q, want only keep leaving the project", got)
				}
			})
		}
	}
}

// A member already in the project with no environment (one exists only until
// w1/m764's repair has run) is kept as it is; a replay writes nothing.
func TestProjectMembershipKeepsAProjectOnlyMemberAsItIs(t *testing.T) {
	for _, kind := range setKinds {
		t.Run(kind.name, func(t *testing.T) {
			st := withEnvironments(newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a"}),
				store.Environment{ID: "env-1", ProjectID: "prj-1", TenantID: "tea-a"})
			idx := newFakeResourceIndex("tea-a", projectResource{id: "loose", projectID: "prj-1"})
			svc := projectServiceWith(st, allowChecker{})
			kind.wire(svc, idx)
			if _, err := kind.set(svc, context.Background(), "prj-1", []string{"loose"}); err == nil {
				t.Fatal("an unauthenticated write passed")
			}
			if _, err := kind.set(svc, ctxAs("user-a"), "prj-1", []string{"loose"}); err != nil {
				t.Fatalf("keeping a project-only member: %v", err)
			}
			if len(idx.relabels) != 0 {
				t.Errorf("a replay relabeled %v", idx.relabelPairs())
			}
		})
	}
}

// w31/481: plural refusals for Postgres datastores print "Postgres databases",
// never "Postgress".
func TestMemberNeedsEnvironmentPluralWording(t *testing.T) {
	pgErr := memberNeedsEnvironment("Postgres", []string{"dpg-1", "dpg-2"}, addToEnvironmentRoute)
	if !strings.Contains(pgErr.Error(), "Postgres databases dpg-1, dpg-2 are") {
		t.Fatalf("Postgres plural = %q, want 'Postgres databases dpg-1, dpg-2 are'", pgErr.Error())
	}
	if strings.Contains(pgErr.Error(), "Postgress") {
		t.Fatalf("Postgres plural contains typo 'Postgress': %q", pgErr.Error())
	}
	mcpErr := withMCPEnvironmentWrite(pgErr)
	if !strings.Contains(mcpErr.Error(), "Postgres databases dpg-1, dpg-2 are") || strings.Contains(mcpErr.Error(), "Postgress") {
		t.Fatalf("MCP Postgres plural = %q", mcpErr.Error())
	}
	if kvErr := memberNeedsEnvironment("Key Value", []string{"red-1", "red-2"}, addToEnvironmentRoute); !strings.Contains(kvErr.Error(), "Key Values red-1, red-2 are") {
		t.Fatalf("Key Value plural = %q", kvErr.Error())
	}
	if svcErr := memberNeedsEnvironment("Service", []string{"srv-1", "srv-2"}, addToEnvironmentRoute); !strings.Contains(svcErr.Error(), "Services srv-1, srv-2 are") {
		t.Fatalf("Service plural = %q", svcErr.Error())
	}
}
