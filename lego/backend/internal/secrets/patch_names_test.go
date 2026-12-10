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

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w36/006: an environment patch's answer lists every variable and secret
// file the service or build source holds after the save only to a caller
// that may read those names (services_env: read, build_source_env: read for
// a build source, as EnvVarKeys and SecretFileNames ask since w36/m921). A
// key granted only to set them learns the names its patch wrote, on REST,
// MCP and GraphQL alike, and so does a key whose grant cannot be read.
func TestAPatchAnswersEveryNameOnlyToACallerThatMayReadThem(t *testing.T) {
	const patchBody = `{"saveMode":"save_only","envVars":[{"key":"NEW_VAR","value":"v"}],"secretFiles":[{"name":"new.pem","content":"c"}]}`
	const mutation = `mutation($id: String!) { patchServiceEnvironment(serviceId: $id, saveMode: "save_only",
		envVars: [{key: "NEW_VAR", value: "v"}], secretFiles: [{name: "new.pem", content: "c"}]) { envVarKeys secretFileNames } }`
	grantOf := func(entries ...string) core.KeyGrantResolver {
		return keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries(entries), nil
		})
	}
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	unreadable := keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
		return core.KeyGrant{}, errors.New("grant store down")
	})
	// shown says whose names a caller may read: the service's
	// (services_env: read) and the build source's (build_source_env: read).
	type shown struct{ service, buildSource bool }
	for name, tc := range map[string]struct {
		caller context.Context
		grants core.KeyGrantResolver
		shown  shown
	}{
		"values write only":  {caller: key, grants: grantOf("services_env:write", "build_source_env:write")},
		"values read_write":  {caller: key, grants: grantOf("services_env:read_write", "build_source_env:read_write"), shown: shown{true, true}},
		"build source write": {caller: key, grants: grantOf("services_env:read_write", "build_source_env:write"), shown: shown{service: true}},
		"grant unreadable":   {caller: key, grants: unreadable},
		"dashboard session":  {caller: auditCtx(), shown: shown{true, true}},
	} {
		t.Run(name, func(t *testing.T) {
			bds := ids.New(ids.BuildSource)
			secretStore := newFakeSecretStore()
			for _, id := range []string{"web", bds} {
				secretStore.m[envPath(id)] = map[string]string{"HELD_VAR": "h"}
				secretStore.m[filesPath(id)] = map[string]string{"held.pem": "h"}
			}
			svc := newService(secretStore, sampleApp("web"), gitBuildSource(bds))
			svc.KeyGrants = tc.grants
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"ok": &graphql.Field{Type: graphql.Boolean}}}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			session := mcpSessionAs(t, svc, tc.caller)

			answers := 0
			for _, target := range []struct {
				id, rest string
				full     bool
			}{
				{"web", "/v1/services/web/environment", tc.shown.service},
				{bds, "/v1/build-sources/" + bds + "/environment", tc.shown.buildSource},
			} {
				check := func(surface, body string) {
					t.Helper()
					answers++
					var got struct{ EnvVarKeys, SecretFileNames []string }
					if err := json.Unmarshal([]byte(body), &got); err != nil {
						t.Fatalf("%s: %v", surface, err)
					}
					wantKeys, wantFiles := []string{"NEW_VAR"}, []string{"new.pem"}
					if target.full {
						wantKeys, wantFiles = []string{"HELD_VAR", "NEW_VAR"}, []string{"held.pem", "new.pem"}
					}
					if !slices.Equal(got.EnvVarKeys, wantKeys) || !slices.Equal(got.SecretFileNames, wantFiles) {
						t.Errorf("%s answered %s, want envVarKeys %v and secretFileNames %v", surface, body, wantKeys, wantFiles)
					}
					if !target.full && strings.Contains(strings.ToLower(body), "held") {
						t.Errorf("%s names what the patch did not: %s", surface, body)
					}
				}

				rec := serveRESTContext(tc.caller, svc, http.MethodPatch, target.rest, patchBody)
				if rec.Code != http.StatusOK {
					t.Fatalf("REST PATCH %s = %d %s", target.rest, rec.Code, rec.Body)
				}
				check("REST "+target.rest, rec.Body.String())

				res := graphql.Do(graphql.Params{Schema: schema, Context: tc.caller, RequestString: mutation, VariableValues: map[string]any{"id": target.id}})
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL patchServiceEnvironment(%s): %v", target.id, res.Errors)
				}
				raw, _ := json.Marshal(res.Data.(map[string]any)["patchServiceEnvironment"])
				check("GraphQL patchServiceEnvironment "+target.id, string(raw))

				var args map[string]any
				if err := json.Unmarshal([]byte(patchBody), &args); err != nil {
					t.Fatal(err)
				}
				args["serviceId"] = target.id
				tool, err := session.CallTool(tc.caller, &mcp.CallToolParams{Name: "patch_service_environment", Arguments: args})
				if err != nil || tool.IsError {
					t.Fatalf("MCP patch_service_environment(%s): %v %+v", target.id, err, tool)
				}
				raw, _ = json.Marshal(tool.StructuredContent)
				check("MCP patch_service_environment "+target.id, string(raw))
			}
			if answers != 6 {
				t.Fatalf("checked %d answers, want REST, GraphQL and MCP for both targets", answers)
			}
		})
	}
}
