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
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestAFreeFormNameIsAcceptedOnEverySurface (w5/m153, replacing w5/093's
// refusal): a service, Postgres or Key Value created with a free-form name,
// as Render's creates allow, succeeds on REST, GraphQL and MCP.
func TestAFreeFormNameIsAcceptedOnEverySurface(t *testing.T) {
	h, srv := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	cs := mcpSessionAs(t, srv, "dana")
	// Render's creates take a free-form name (w5/m153): a service maps it onto
	// a resource name and keeps it as its label; a Postgres or Key Value keeps
	// it as its name. Each surface gets its own name, so none collides.
	for _, tc := range []struct {
		kind, path, body, mutation, tool string
		args                             map[string]any
	}{{
		kind: "service", path: "/v1/services", body: `{"type":"web_service","name":"My API","ownerId":"tea-a","image":{"ownerId":"tea-a","imagePath":"nginx"}}`,
		mutation: `mutation { createService(name: "My Gql API", image: "nginx") { id displayName } }`,
		tool:     "create_web_service", args: map[string]any{"name": "My Mcp API", "image": "nginx", "runtime": "image"},
	}, {
		kind: "Postgres", path: "/v1/postgres", body: `{"name":"Prod DB","ownerId":"tea-a","plan":"basic-256mb","version":"16"}`,
		mutation: `mutation { createDatabase(name: "Gql DB", plan: "basic-256mb") { id } }`,
		tool:     "create_postgres", args: map[string]any{"name": "Mcp DB", "plan": "basic-256mb", "version": 16},
	}, {
		kind: "Key Value", path: "/v1/key-value", body: `{"name":"Prod Cache","ownerId":"tea-a","plan":"starter"}`,
		mutation: `mutation { createKeyValue(name: "Gql Cache", plan: "starter") { id } }`,
		tool:     "create_key_value", args: map[string]any{"name": "Mcp Cache", "plan": "starter"},
	}} {
		t.Run(tc.kind, func(t *testing.T) {
			if rec := do(t, h, http.MethodPost, tc.path, testToken, tc.body); rec.Code != http.StatusCreated {
				t.Fatalf("REST create => %d %s", rec.Code, rec.Body)
			}
			if data := gql(t, h, tc.mutation); data == nil {
				t.Fatal("GraphQL create returned no data")
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil || res.IsError {
				t.Fatalf("MCP %s = %s, %v", tc.tool, fmtMCP(res), err)
			}
		})
	}
}

// createRowStore keeps the row each create writes, as PGStore does: every row
// opens a deploy, and a name a row shows is taken.
type createRowStore struct {
	apps.IntentStore
	rows []store.App
}

func (s *createRowStore) CreateApp(_ context.Context, a store.App) (store.App, error) {
	a.ID = fmt.Sprintf("%s-row%d", store.ServiceIDKind(a.Type).Prefix(), len(s.rows))
	a.Slug, a.FirstDeployID = a.Name, fmt.Sprintf("dep-row%d", len(s.rows))
	s.rows = append(s.rows, a)
	return a, nil
}

func (s *createRowStore) ServiceNameTaken(_ context.Context, _, selfID, name string) (bool, error) {
	return slices.ContainsFunc(s.rows, func(a store.App) bool {
		return a.ID != selfID && cmp.Or(a.DisplayName, a.Name) == name
	}), nil
}

func (s *createRowStore) SetAppDisplayName(_ context.Context, id, name string) error {
	for i := range s.rows {
		if s.rows[i].ID == id {
			s.rows[i].DisplayName = name
		}
	}
	return nil
}

func (*createRowStore) CompleteAppCreation(context.Context, string) error { return nil }

func (*createRowStore) DomainHostsClaimed(context.Context, []string) ([]string, error) {
	return nil, nil
}

func (*createRowStore) ReplaceDomains(context.Context, string, string, []string) error { return nil }

func (*createRowStore) GetAppProtectedStatus(context.Context, string) (string, error) {
	return core.ProtectedStatusUnprotected, nil
}

// TestACreateAnswersItsDeployAndPortUnderAnyName (w34-routine/602): a create
// answers the deploy it opened and the port its PORT selects whether the name
// is a resource name, a free-form one, or one a renamed service freed. The last
// two lost both to the write that labelled the service after its create.
func TestACreateAnswersItsDeployAndPortUnderAnyName(t *testing.T) {
	const env = `[{"key":"PORT","value":"8085"}]`
	kinds := []struct {
		kind, rest, gql, tool string
		args                  map[string]any
		openPorts             any // nil: the type listens on none
	}{{
		kind: "web_service", openPorts: []any{map[string]any{"port": 8085.0, "protocol": "TCP"}},
		rest: `"type":"web_service","image":{"ownerId":"tea-a","imagePath":"nginx"},"envVars":` + env,
		gql:  `image: "nginx", envVars: [{key: "PORT", value: "8085"}]`,
		tool: "create_web_service",
		args: map[string]any{"image": "nginx", "runtime": "image", "envVars": json.RawMessage(env)},
	}, {
		kind: "static_site",
		rest: `"type":"static_site","repo":"https://github.com/acme/site","serviceDetails":{"publishPath":"dist"}`,
		gql:  `type: "static_site", repo: "https://github.com/acme/site", publishPath: "dist"`,
		tool: "create_static_site",
		args: map[string]any{"repo": "https://github.com/acme/site", "buildCommand": "", "publishPath": "dist"},
	}, {
		kind: "cron_job",
		rest: `"type":"cron_job","image":{"ownerId":"tea-a","imagePath":"nginx"},"serviceDetails":{"runtime":"image","schedule":"0 * * * *"}`,
		gql:  `type: "cron_job", image: "nginx", schedule: "0 * * * *"`,
		tool: "create_cron_job",
		args: map[string]any{"image": "nginx", "runtime": "image", "schedule": "0 * * * *"},
	}}
	for _, k := range kinds {
		t.Run(k.kind, func(t *testing.T) {
			base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: coretest.Workspaces{"tea-a"}}
			// Each surface creates under a name of its own that a renamed
			// service was created as.
			for _, surface := range []string{"rest", "graphql", "mcp"} {
				renamed := sampleApp("freed-" + surface)
				renamed.Namespace = base.AppNamespace("tea-a")
				renamed.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelServiceName: renamed.Name}
				renamed.Spec.DisplayName = "Renamed " + surface
				if err := base.Client.Create(context.Background(), renamed); err != nil {
					t.Fatal(err)
				}
			}
			rows := &createRowStore{}
			h, srv := serverWith(t, base, Deps{Store: rows})
			cs := mcpSessionAs(t, srv, "dana")
			surfaces := map[string]func(t *testing.T, name string) (service map[string]any, deployID any){
				"rest": func(t *testing.T, name string) (map[string]any, any) {
					rec := do(t, h, http.MethodPost, "/v1/services", testToken, fmt.Sprintf(`{"name":%q,"ownerId":"tea-a",%s}`, name, k.rest))
					if rec.Code != http.StatusCreated {
						t.Fatalf("REST create => %d %s", rec.Code, rec.Body)
					}
					out := jsonObject(rec.Body.Bytes())
					service, _ := out["service"].(map[string]any)
					return service, out["deployId"]
				},
				"graphql": func(t *testing.T, name string) (map[string]any, any) {
					service, _ := gql(t, h, fmt.Sprintf(`mutation { createService(name: %q, %s) { name latestDeployId openPorts { port protocol } } }`, name, k.gql))["createService"].(map[string]any)
					return service, service["latestDeployId"]
				},
				"mcp": func(t *testing.T, name string) (map[string]any, any) {
					args := maps.Clone(k.args)
					args["name"] = name
					res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: k.tool, Arguments: args})
					if err != nil || res.IsError {
						t.Fatalf("MCP %s = %s, %v", k.tool, fmtMCP(res), err)
					}
					out := jsonObject(mustJSON(t, res.StructuredContent))
					service, _ := out["service"].(map[string]any)
					return service, out["deployId"]
				},
			}
			for surface, create := range surfaces {
				for _, name := range []string{"plain-" + surface, "Free Form " + surface, "freed-" + surface} {
					t.Run(surface+"/"+name, func(t *testing.T) {
						service, deployID := create(t, name)
						row := rows.rows[len(rows.rows)-1]
						if deployID != row.FirstDeployID {
							t.Errorf("deploy id = %v, want %s", deployID, row.FirstDeployID)
						}
						if service["name"] != name || cmp.Or(row.DisplayName, row.Name) != name {
							t.Errorf("the answer is named %v and the row %q labelled %q, want %q", service["name"], row.Name, row.DisplayName, name)
						}
						if strings.HasPrefix(name, "freed-") && row.Name == name {
							t.Errorf("the row took %q, the renamed service's resource name", name)
						}
						openPorts := service["openPorts"]
						if details, ok := service["serviceDetails"].(map[string]any); ok {
							openPorts = details["openPorts"]
						}
						if k.openPorts != nil && !reflect.DeepEqual(openPorts, k.openPorts) {
							t.Errorf("open ports = %v, want %v from PORT", openPorts, k.openPorts)
						}
					})
				}
			}
		})
	}
}
