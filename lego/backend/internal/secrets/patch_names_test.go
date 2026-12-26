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
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w36/006, w36/017: an environment patch's answer lists every variable and
// secret file the service or build source holds after the save only to a
// caller the environment reads accept, and otherwise the names its patch
// wrote, on REST, GraphQL and MCP alike. Each caller below is also put to the
// reads themselves, so the two cannot come to decide differently.
func TestAPatchAnswersEveryNameOnlyToACallerThatMayReadThem(t *testing.T) {
	patches := []struct {
		name, body, mutation string
		// wrote is what the patch wrote, held what the environment then holds.
		wroteKeys, wroteFiles, heldKeys, heldFiles []string
	}{
		{
			name: "empty", body: `{"saveMode":"save_only"}`,
			mutation:  `mutation($id: String!) { patchServiceEnvironment(serviceId: $id, saveMode: "save_only") { envVarKeys secretFileNames } }`,
			wroteKeys: []string{}, wroteFiles: []string{},
			heldKeys: []string{"HELD_VAR"}, heldFiles: []string{"held.pem"},
		},
		{
			name: "mixed",
			body: `{"saveMode":"save_only","envVars":[{"key":"NEW_VAR","value":"v"}],"secretFiles":[{"name":"new.pem","content":"c"}]}`,
			mutation: `mutation($id: String!) { patchServiceEnvironment(serviceId: $id, saveMode: "save_only",
				envVars: [{key: "NEW_VAR", value: "v"}], secretFiles: [{name: "new.pem", content: "c"}]) { envVarKeys secretFileNames } }`,
			wroteKeys: []string{"NEW_VAR"}, wroteFiles: []string{"new.pem"},
			heldKeys: []string{"HELD_VAR", "NEW_VAR"}, heldFiles: []string{"held.pem", "new.pem"},
		},
	}
	grantOf := func(entries ...string) core.KeyGrantResolver {
		return coretest.KeyGrants{"key-1": core.KeyGrantFromEntries(entries)}
	}
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	person := func(method, scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "person-1", ClientID: "client-1", Method: method, Human: true, CanonicalScopes: scopes,
		})
	}
	session := person(core.MethodSession, "")
	// shown says whose names a caller may read: the service's
	// (services_env: read) and the build source's (build_source_env: read).
	type shown struct{ service, buildSource bool }
	for name, tc := range map[string]struct {
		caller context.Context
		grants core.KeyGrantResolver
		authz  core.Checker
		shown  shown
	}{
		"values write only":  {caller: key, grants: grantOf("services_env:write", "build_source_env:write")},
		"values read_write":  {caller: key, grants: grantOf("services_env:read_write", "build_source_env:read_write"), shown: shown{true, true}},
		"build source write": {caller: key, grants: grantOf("services_env:read_write", "build_source_env:write"), shown: shown{service: true}},
		"service write":      {caller: key, grants: grantOf("services_env:write", "build_source_env:read_write"), shown: shown{buildSource: true}},
		"unscoped key":       {caller: key, shown: shown{true, true}},
		"OAuth write": {
			caller: person(core.MethodOAuth2, core.ScopeWrite),
		},
		"OAuth read and write": {
			caller: person(core.MethodOAuth2, core.ScopeRead+" "+core.ScopeWrite),
		},
		"OAuth write and sensitive": {
			caller: person(core.MethodOAuth2, core.ScopeSensitive+" "+core.ScopeWrite), shown: shown{true, true},
		},
		"dashboard session":              {caller: session, shown: shown{true, true}},
		"role without the read relation": {caller: session, authz: denyingChecker{core.RelCanViewSensitive}},
		"read relation unavailable":      {caller: session, authz: unavailableChecker{core.RelCanViewSensitive}},
	} {
		for _, patch := range patches {
			t.Run(name+"/"+patch.name, func(t *testing.T) {
				bds := ids.New(ids.BuildSource)
				secretStore := newFakeSecretStore()
				for _, id := range []string{"web", bds} {
					secretStore.m[envPath(id)] = map[string]string{"HELD_VAR": "h"}
					secretStore.m[filesPath(id)] = map[string]string{"held.pem": "h"}
				}
				svc := newService(secretStore, sampleApp("web"), gitBuildSource(bds))
				svc.KeyGrants, svc.Authz = tc.grants, tc.authz
				schema, err := graphql.NewSchema(graphql.SchemaConfig{
					Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"ok": &graphql.Field{Type: graphql.Boolean}}}),
					Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
				})
				if err != nil {
					t.Fatal(err)
				}
				tools := mcpSessionAs(t, svc, tc.caller)

				answers := 0
				for _, target := range []struct {
					id, rest string
					full     bool
				}{
					{"web", "/v1/services/web/environment", tc.shown.service},
					{bds, "/v1/build-sources/" + bds + "/environment", tc.shown.buildSource},
				} {
					readCtx, err := svc.envScope(tc.caller, target.id)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := svc.EnvVarKeys(readCtx, target.id); (err == nil) != target.full {
						t.Fatalf("EnvVarKeys(%s) = %v, want readable %v", target.id, err, target.full)
					}
					if _, err := svc.SecretFileNames(readCtx, target.id); (err == nil) != target.full {
						t.Fatalf("SecretFileNames(%s) = %v, want readable %v", target.id, err, target.full)
					}

					check := func(surface, body string) {
						t.Helper()
						answers++
						var got struct{ EnvVarKeys, SecretFileNames []string }
						if err := json.Unmarshal([]byte(body), &got); err != nil {
							t.Fatalf("%s: %v", surface, err)
						}
						wantKeys, wantFiles := patch.wroteKeys, patch.wroteFiles
						if target.full {
							wantKeys, wantFiles = patch.heldKeys, patch.heldFiles
						}
						if !slices.Equal(got.EnvVarKeys, wantKeys) || !slices.Equal(got.SecretFileNames, wantFiles) {
							t.Errorf("%s answered %s, want envVarKeys %v and secretFileNames %v", surface, body, wantKeys, wantFiles)
						}
						if !target.full && strings.Contains(strings.ToLower(body), "held") {
							t.Errorf("%s names what the patch did not: %s", surface, body)
						}
					}

					rec := serveRESTContext(tc.caller, svc, http.MethodPatch, target.rest, patch.body)
					if rec.Code != http.StatusOK {
						t.Fatalf("REST PATCH %s = %d %s", target.rest, rec.Code, rec.Body)
					}
					check("REST "+target.rest, rec.Body.String())

					res := graphql.Do(graphql.Params{Schema: schema, Context: tc.caller, RequestString: patch.mutation, VariableValues: map[string]any{"id": target.id}})
					if len(res.Errors) > 0 {
						t.Fatalf("GraphQL patchServiceEnvironment(%s): %v", target.id, res.Errors)
					}
					raw, _ := json.Marshal(res.Data.(map[string]any)["patchServiceEnvironment"])
					check("GraphQL patchServiceEnvironment "+target.id, string(raw))

					var args map[string]any
					if err := json.Unmarshal([]byte(patch.body), &args); err != nil {
						t.Fatal(err)
					}
					args["serviceId"] = target.id
					tool, err := tools.CallTool(tc.caller, &mcp.CallToolParams{Name: "patch_service_environment", Arguments: args})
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
}

// A grant that cannot be read refuses the patch before it writes, and one that
// stops being readable after the write answers only the names the patch wrote.
func TestAPatchUnderAnUnreadableGrant(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	for name, tc := range map[string]struct {
		answers int // how many reads of the grant succeed
		wantErr error
		stored  []string
	}{
		"before the write": {0, core.ErrAuthzUnavailable, []string{"HELD_VAR"}},
		"after the write":  {1, nil, []string{"HELD_VAR", "NEW_VAR"}},
	} {
		t.Run(name, func(t *testing.T) {
			secretStore := newFakeSecretStore()
			secretStore.m[envPath("web")] = map[string]string{"HELD_VAR": "h"}
			svc := newService(secretStore, sampleApp("web"))
			reads := 0
			svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				if reads++; reads > tc.answers {
					return core.KeyGrant{}, errors.New("grant store down")
				}
				return core.KeyGrantFromEntries([]string{"services_env:read_write"}), nil
			})
			res, err := svc.PatchEnvironment(key, "web", EnvironmentPatch{
				SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: "NEW_VAR", Value: "v"}},
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("PatchEnvironment = %v, want %v", err, tc.wantErr)
			}
			if err == nil && !slices.Equal(res.EnvVarKeys, []string{"NEW_VAR"}) {
				t.Errorf("answered envVarKeys %v, want the name the patch wrote alone", res.EnvVarKeys)
			}
			if got := core.SortedKeys(secretStore.m[envPath("web")]); !slices.Equal(got, tc.stored) {
				t.Errorf("stored %v, want %v", got, tc.stored)
			}
		})
	}
}

// A build source addressed by its name answers by its own permission
// (build_source_env: read), as it does by its id, and never by a service's.
func TestAPatchOfANamedBuildSourceAnswersByItsOwnPermission(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	for name, tc := range map[string]struct {
		grant []string
		want  []string
	}{
		"reads the build source": {[]string{"build_source_env:read_write"}, []string{"HELD_VAR"}},
		"reads services alone":   {[]string{"services_env:read_write", "build_source_env:write"}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			bds := ids.New(ids.BuildSource)
			carrier := gitBuildSource("shared")
			carrier.Labels[core.LabelAppID] = bds
			secretStore := newFakeSecretStore()
			secretStore.m[envPath("shared")] = map[string]string{"HELD_VAR": "h"}
			svc := newService(secretStore, carrier)
			svc.KeyGrants = coretest.KeyGrants{"key-1": core.KeyGrantFromEntries(tc.grant)}
			for _, id := range []string{bds, "shared"} {
				rec := serveRESTContext(key, svc, http.MethodPatch, "/v1/build-sources/"+id+"/environment", `{"saveMode":"save_only"}`)
				var got EnvironmentPatchResult
				if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
					t.Fatalf("PATCH %s = %d %s", id, rec.Code, rec.Body)
				}
				if !slices.Equal(got.EnvVarKeys, tc.want) {
					t.Errorf("PATCH %s answered %v, want %v", id, got.EnvVarKeys, tc.want)
				}
			}
		})
	}
}

// unavailableChecker cannot decide one relation and allows every other.
type unavailableChecker struct{ relation string }

func (c unavailableChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	if relation == c.relation {
		return false, errors.New("authorization store down")
	}
	return true, nil
}
