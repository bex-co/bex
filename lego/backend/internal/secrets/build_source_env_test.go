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
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func imageBuildSource(id string) *appv1alpha1.App {
	carrier := gitBuildSource(id)
	carrier.Spec.Repo = ""
	carrier.Spec.Image = "docker.io/traefik/whoami:v1.10"
	return carrier
}

// TestImageBuildSourceRefusesEnvAndSecretWritesAcrossSurfaces pins w36/m835
// t002 (w34-routine/048, w34-routine/480): post-create env-var, secret-file,
// and PatchEnvironment writes on an image-backed build source return 400
// across REST, GraphQL, and MCP with zero persisted state, while reads and
// deletes of legacy entries stay safe and git build sources continue working.
func TestImageBuildSourceRefusesEnvAndSecretWritesAcrossSurfaces(t *testing.T) {
	imgID := ids.New(ids.BuildSource)
	gitID := ids.New(ids.BuildSource)

	t.Run("service methods reject image build source writes before persisting", func(t *testing.T) {
		st := newFakeSecretStore()
		svc := newService(st, imageBuildSource(imgID), gitBuildSource(gitID))
		ctx := buildSourceCtx()

		if _, err := svc.SetEnvVar(ctx, imgID, "K", EnvVarWrite{Value: "v", ValueSet: true}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetEnvVar(img) = %v, want 400", err)
		}
		if _, err := svc.SetEnvVars(ctx, imgID, []EnvVarView{{Key: "K", Value: "v", ValueSet: true}}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetEnvVars(img) = %v, want 400", err)
		}
		if _, err := svc.SetSecretFile(ctx, imgID, "a.txt", "body"); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetSecretFile(img) = %v, want 400", err)
		}
		if _, err := svc.SetSecretFiles(ctx, imgID, []SecretFileView{{Name: "a.txt", Content: "body", ContentSet: true}}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetSecretFiles(img) = %v, want 400", err)
		}
		for _, mode := range []SaveMode{SaveModeOnly, SaveModeDeploy, SaveModeRebuild} {
			if _, err := svc.PatchEnvironment(ctx, imgID, EnvironmentPatch{
				SaveMode: mode,
				EnvVars:  []EnvVarPatch{{Key: "K", Value: "v", ValueSet: true}},
			}); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("PatchEnvironment(img, %s) = %v, want 400", mode, err)
			}
		}
		if len(st.m[envPath(imgID)]) != 0 || len(st.m[filesPath(imgID)]) != 0 {
			t.Fatalf("refused writes persisted state: env=%v files=%v", st.m[envPath(imgID)], st.m[filesPath(imgID)])
		}

		// Positive control: git build source still accepts staged env/secret writes.
		if _, err := svc.SetEnvVar(ctx, gitID, "K", EnvVarWrite{Value: "v", ValueSet: true}); err != nil {
			t.Fatalf("SetEnvVar(git) = %v, want nil", err)
		}
		if _, err := svc.SetSecretFile(ctx, gitID, "a.txt", "body"); err != nil {
			t.Fatalf("SetSecretFile(git) = %v, want nil", err)
		}
	})

	t.Run("REST, GraphQL, and MCP reject image build source writes with 400", func(t *testing.T) {
		st := newFakeSecretStore()
		svc := newService(st, imageBuildSource(imgID))

		// REST
		for _, tc := range []struct{ method, path, body string }{
			{http.MethodPut, "/v1/build-sources/" + imgID + "/env-vars", `[{"key":"K","value":"v"}]`},
			{http.MethodPut, "/v1/build-sources/" + imgID + "/env-vars/K", `{"value":"v"}`},
			{http.MethodPut, "/v1/build-sources/" + imgID + "/secret-files", `[{"name":"a.txt","content":"x"}]`},
			{http.MethodPut, "/v1/build-sources/" + imgID + "/secret-files/a.txt", `{"content":"x"}`},
			{http.MethodPatch, "/v1/build-sources/" + imgID + "/environment", `{"saveMode":"save_only","envVars":[{"key":"K","value":"v"}]}`},
			{http.MethodPatch, "/v1/build-sources/" + imgID + "/environment", `{"saveMode":"rebuild","envVars":[{"key":"K","value":"v"}]}`},
		} {
			res := serveREST(svc, tc.method, tc.path, tc.body)
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "image-backed") {
				t.Errorf("REST %s %s = %d %s, want 400 image-backed", tc.method, tc.path, res.Code, res.Body.String())
			}
		}

		// GraphQL
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`mutation { setEnvVar(serviceId:"` + imgID + `", key:"K", value:"v") }`,
			`mutation { setEnvVars(serviceId:"` + imgID + `", envVars:[{key:"K", value:"v"}]) }`,
			`mutation { setSecretFile(serviceId:"` + imgID + `", name:"a.txt", content:"x") }`,
			`mutation { patchServiceEnvironment(serviceId:"` + imgID + `", saveMode:"save_only", envVars:[{key:"K", value:"v"}]) { rolledOut } }`,
			`mutation { patchServiceEnvironment(serviceId:"` + imgID + `", saveMode:"rebuild", envVars:[{key:"K", value:"v"}]) { rolledOut } }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: auditCtx(), RequestString: q})
			if !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "image-backed") {
				t.Errorf("GraphQL %s = %+v, want 400 image-backed", q, res.Errors)
			}
		}

		// MCP
		cs := mcpSession(t, svc)
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"set_env_var", map[string]any{"serviceId": imgID, "key": "K", "value": "v"}},
			{"update_env_vars", map[string]any{"serviceId": imgID, "envVars": []map[string]any{{"key": "K", "value": "v"}}}},
			{"set_secret_file", map[string]any{"serviceId": imgID, "name": "a.txt", "content": "x"}},
			{"patch_service_environment", map[string]any{"serviceId": imgID, "saveMode": "save_only", "envVars": []map[string]any{{"key": "K", "value": "v"}}}},
			{"patch_service_environment", map[string]any{"serviceId": imgID, "saveMode": "rebuild", "envVars": []map[string]any{{"key": "K", "value": "v"}}}},
		} {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("MCP %s: %v", tc.tool, err)
			}
			text := toolText(res)
			if !res.IsError || !strings.Contains(text, "image-backed") {
				t.Errorf("MCP %s = isError=%v %q, want 400 image-backed", tc.tool, res.IsError, text)
			}
		}

		if len(st.m[envPath(imgID)]) != 0 || len(st.m[filesPath(imgID)]) != 0 {
			t.Fatalf("refused cross-surface writes persisted state: env=%v files=%v", st.m[envPath(imgID)], st.m[filesPath(imgID)])
		}
	})

	t.Run("legacy reads and deletes stay safe on image build sources", func(t *testing.T) {
		st := newFakeSecretStore()
		st.m[envPath(imgID)] = map[string]string{"LEGACY_ENV": "v1", "LEGACY_PATCH": "v2"}
		st.m[filesPath(imgID)] = map[string]string{"legacy.txt": "body"}
		svc := newService(st, imageBuildSource(imgID))
		ctx := buildSourceCtx()

		if err := svc.DeleteEnvVar(ctx, imgID, "LEGACY_ENV"); err != nil {
			t.Fatalf("DeleteEnvVar(img legacy) = %v, want nil", err)
		}
		if err := svc.DeleteSecretFile(ctx, imgID, "legacy.txt"); err != nil {
			t.Fatalf("DeleteSecretFile(img legacy) = %v, want nil", err)
		}
		if _, err := svc.PatchEnvironment(ctx, imgID, EnvironmentPatch{
			SaveMode: SaveModeOnly,
			EnvVars:  []EnvVarPatch{{Key: "LEGACY_PATCH", Delete: true}},
		}); err != nil {
			t.Fatalf("delete-only PatchEnvironment(img legacy) = %v, want nil", err)
		}
		if len(st.m[envPath(imgID)]) != 0 || len(st.m[filesPath(imgID)]) != 0 {
			t.Fatalf("legacy entries not cleaned: env=%v files=%v", st.m[envPath(imgID)], st.m[filesPath(imgID)])
		}
	})
}

// TestPatchEnvironmentRejectsRebuildOnNonBuildableServices pins w36/m835 t002
// (w34-routine/428): saveMode "rebuild" is rejected with 400 on image-backed
// and build-source-linked services across REST, GraphQL, and MCP without
// modifying env or calling RebuildService, while Render's MCP
// update_environment_variables still succeeds on them via SaveModeDeploy
// (preserving the served artifact).
func TestPatchEnvironmentRejectsRebuildOnNonBuildableServices(t *testing.T) {
	newNonBuildable := func(kind string) *appv1alpha1.App {
		a := sampleApp("web")
		a.Labels = map[string]string{core.LabelAppID: "srv-web"}
		if kind == "build-source-linked" {
			a.Spec.Repo = ""
			a.Spec.Image = ""
			a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "bds-1", Image: "registry.local/bds-1@sha256:aaa"}
		}
		return a
	}

	for _, kind := range []string{"image-backed", "build-source-linked"} {
		t.Run(kind+" rejected on REST, GraphQL, and MCP patch_service_environment", func(t *testing.T) {
			st := newFakeSecretStore()
			st.m[envPath("web")] = map[string]string{"KEEP": "v1"}
			svc := newService(st, newNonBuildable(kind))
			rebuilt := 0
			svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) {
				rebuilt++
				return "dep-bad", json.RawMessage(`{"id":"dep-bad"}`), nil
			}

			// REST
			res := serveREST(svc, http.MethodPatch, "/v1/services/web/environment", `{"saveMode":"rebuild","envVars":[{"key":"NEW","value":"1"}]}`)
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "saveMode") {
				t.Errorf("REST rebuild on %s = %d %s, want 400 naming valid saveModes", kind, res.Code, res.Body.String())
			}

			// GraphQL
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			gqlRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       auditCtx(),
				RequestString: `mutation { patchServiceEnvironment(serviceId:"web", saveMode:"rebuild", envVars:[{key:"NEW", value:"1"}]) { rolledOut } }`,
			})
			if !gqlRes.HasErrors() || !strings.Contains(gqlRes.Errors[0].Message, "saveMode") {
				t.Errorf("GraphQL rebuild on %s = %+v, want 400 naming valid saveModes", kind, gqlRes.Errors)
			}

			// MCP patch_service_environment
			cs := mcpSession(t, svc)
			mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "patch_service_environment",
				Arguments: map[string]any{"serviceId": "web", "saveMode": "rebuild", "envVars": []map[string]any{{"key": "NEW", "value": "1"}}},
			})
			if err != nil {
				t.Fatalf("MCP patch_service_environment: %v", err)
			}
			if !mcpRes.IsError || !strings.Contains(toolText(mcpRes), "saveMode") {
				t.Errorf("MCP patch_service_environment rebuild on %s = isError=%v %q, want 400 naming valid saveModes", kind, mcpRes.IsError, toolText(mcpRes))
			}

			if rebuilt != 0 || !maps.Equal(st.m[envPath("web")], map[string]string{"KEEP": "v1"}) {
				t.Fatalf("refused rebuild mutated %s: rebuilt=%d env=%v", kind, rebuilt, st.m[envPath("web")])
			}
		})
	}

	t.Run("MCP update_environment_variables still works on image-backed service via SaveModeDeploy", func(t *testing.T) {
		st := newFakeSecretStore()
		app := managedApp("web")
		app.Labels[store.LabelAppID] = "srv-web"
		app.Spec.Image = "traefik/whoami:v1.10"
		svc := newService(st, app)
		tick := time.Unix(1_000_000, 0).UTC()
		svc.Clock = func() time.Time { tick = tick.Add(time.Second); return tick }
		rec := &recordingDeploys{}
		svc.Rollout = &rollout.Tracker{Store: rec}
		rebuilt := 0
		svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) {
			rebuilt++
			return "dep-rebuild", json.RawMessage(`{"id":"dep-rebuild"}`), nil
		}
		deployPayload := json.RawMessage(`{"id":"dep-test","status":"update_in_progress","trigger":"service_updated"}`)
		svc.DeployJSON = func(context.Context, string, string) (json.RawMessage, error) {
			return deployPayload, nil
		}

		cs := mcpSession(t, svc)
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "update_environment_variables",
			Arguments: map[string]any{"serviceId": "web", "envVars": vars("A", "1")},
		})
		if err != nil || res.IsError {
			t.Fatalf("update_environment_variables on image service: err=%v result=%q", err, toolText(res))
		}
		if rebuilt != 0 {
			t.Fatalf("image service called RebuildService %d times, want 0 (must use SaveModeDeploy)", rebuilt)
		}
		if st.m[envPath("web")]["A"] != "1" {
			t.Fatalf("env not saved: %v", st.m[envPath("web")])
		}
		if !strings.Contains(toolText(res), string(deployPayload)) {
			t.Fatalf("expected Render deploy JSON in reply, got %q", toolText(res))
		}
		if len(rec.rows) != 1 || rec.rows[0].Trigger != store.TriggerConfigChange {
			t.Fatalf("opened deploys = %+v, want 1 config_change deploy", rec.rows)
		}

		// Empty merge on an image-backed service still deploys (matching Render's contract).
		resEmpty, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "update_environment_variables",
			Arguments: map[string]any{"serviceId": "web", "envVars": vars()},
		})
		if err != nil || resEmpty.IsError {
			t.Fatalf("empty merge on image service: err=%v result=%q", err, toolText(resEmpty))
		}
		if rebuilt != 0 || len(rec.rows) != 2 {
			t.Fatalf("empty merge on image service: rebuilt=%d deploys=%d, want 0/2", rebuilt, len(rec.rows))
		}
	})
}
