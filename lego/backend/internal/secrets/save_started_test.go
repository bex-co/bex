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
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w1/208: Render's Environment page opens the deploy or build a save started
// (`JO` after updateServiceEnvVarsV2 / updateArtifactSourceEnvVarsV2), so a
// save answers what it started on every surface: deployId for a service's
// deploying or rebuild save, buildId for a build source's rebuild save, and
// neither when nothing started. rolloutError is absent (REST, MCP) or null
// (GraphQL) unless bex-api refused what the save asked for: the dashboard
// warns on any other answer, and GraphQL's "" warned over every started
// deploy (w3-routine/239).
func TestAnEnvironmentSaveAnswersWhatItStarted(t *testing.T) {
	buildSourceID := ids.New(ids.BuildSource)
	rebuilds := func(svc *Service) *Service {
		svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) {
			return "dep-rebuild", json.RawMessage(`{"id":"dep-rebuild"}`), nil
		}
		return svc
	}
	gitService := func() *Service {
		svc, _ := imageService()
		a := readWeb(t, svc)
		a.Spec.Repo, a.Spec.Image = "https://github.com/acme/web", ""
		if err := svc.Client.Update(context.Background(), a); err != nil {
			t.Fatal(err)
		}
		return svc
	}
	cases := []struct {
		name string
		// service is a fresh Service holding the App id names.
		service func() *Service
		id      string
		mode    SaveMode
		// deployID, buildID and rolloutError are what the save answers; ""
		// reads as absent.
		deployID, buildID, rolloutError string
	}{
		{name: "save only", service: func() *Service { svc, _ := imageService(); return svc }, id: "web", mode: SaveModeOnly},
		{name: "save and deploy", service: func() *Service { svc, _ := imageService(); return svc }, id: "web", mode: SaveModeDeploy, deployID: "dep-test"},
		{name: "save and deploy behind a deploy in flight", service: func() *Service {
			svc, deploys := imageService(savedServed)
			deploys.inFlight = true
			return svc
		}, id: "web", mode: SaveModeDeploy, deployID: "dep-waiting"},
		{name: "save, rebuild, and deploy", service: func() *Service { return rebuilds(gitService()) }, id: "web", mode: SaveModeRebuild, deployID: "dep-rebuild"},
		{name: "a refused rebuild", service: func() *Service {
			svc := gitService()
			svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) {
				return "", nil, errors.New("refused")
			}
			return svc
		}, id: "web", mode: SaveModeRebuild},
		{name: "a suspended service", service: func() *Service {
			svc, _ := imageService()
			a := readWeb(t, svc)
			a.Spec.Suspended = true
			if err := svc.Client.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			return rebuilds(svc)
		}, id: "web", mode: SaveModeDeploy, rolloutError: suspendedSaveMessage},
		{name: "a build source's save and rebuild", service: func() *Service {
			svc := newService(newFakeSecretStore(), gitBuildSource(buildSourceID))
			svc.BuildBuildSource = func(context.Context, string) (string, error) { return "bld-1", nil }
			return svc
		}, id: buildSourceID, mode: SaveModeRebuild, buildID: "bld-1"},
		{name: "a build source's save only", service: func() *Service {
			svc := newService(newFakeSecretStore(), gitBuildSource(buildSourceID))
			svc.BuildBuildSource = func(context.Context, string) (string, error) { return "bld-1", nil }
			return svc
		}, id: buildSourceID, mode: SaveModeOnly},
	}
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		for _, tc := range cases {
			t.Run(surface+"/"+tc.name, func(t *testing.T) {
				got := saveOn(t, tc.service(), surface, tc.id, tc.mode)
				for field, want := range map[string]string{"deployId": tc.deployID, "buildId": tc.buildID, "rolloutError": tc.rolloutError} {
					value, present := got[field]
					if want == "" && value != nil {
						t.Errorf("%s = %v, want none", field, value)
					}
					if want != "" && value != want {
						t.Errorf("%s = %v (present %t), want %q", field, value, present, want)
					}
				}
			})
		}
	}
}

// saveOn sends one environment save of id on surface, as each client sends
// it, and returns the answer.
func saveOn(t *testing.T, svc *Service, surface, id string, mode SaveMode) map[string]any {
	t.Helper()
	envVars := []map[string]any{{"key": "FAKE_FLAG", "value": "on"}}
	var answer map[string]any
	switch surface {
	case "REST":
		path := "/v1/services/" + id + "/environment"
		if kind, _ := ids.KindOf(id); kind == ids.BuildSource {
			path = "/v1/build-sources/" + id + "/environment"
		}
		body, err := json.Marshal(map[string]any{"saveMode": mode, "envVars": envVars})
		if err != nil {
			t.Fatal(err)
		}
		res := serveREST(svc, http.MethodPatch, path, string(body))
		if res.Code != http.StatusOK {
			t.Fatalf("PATCH %s = %d %s", path, res.Code, res.Body.String())
		}
		if err := json.Unmarshal(res.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
	case "GraphQL":
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"ok": &graphql.Field{Type: graphql.Boolean}}}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: auditCtx(),
			RequestString: `mutation($id:String!,$mode:String!,$envVars:[EnvironmentEnvVarPatchInput!]) {
				patchServiceEnvironment(serviceId:$id, saveMode:$mode, envVars:$envVars) { rolledOut rolloutError deployId buildId } }`,
			VariableValues: map[string]any{"id": id, "mode": string(mode), "envVars": []any{envVars[0]}},
		})
		if res.HasErrors() {
			t.Fatalf("GraphQL: %v", res.Errors)
		}
		answer = res.Data.(map[string]any)["patchServiceEnvironment"].(map[string]any)
	case "MCP":
		result, err := mcpSession(t, svc).CallTool(auditCtx(), &mcp.CallToolParams{Name: "patch_service_environment",
			Arguments: map[string]any{"serviceId": id, "saveMode": mode, "envVars": envVars}})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("MCP: %#v", result.Content)
		}
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &answer); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown surface %q", surface)
	}
	return answer
}
