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
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type envDeployGrantHarness struct {
	srv         *Server
	grants      *grantStore
	groups      *envgroupstest.Groups
	deployStore *conformMCPDeployStore
	cli         client.Client
	repoSrvID   string
	imgSrvID    string
	noAutoSrvID string
	groupID     string
}

func newEnvDeployGrantHarness(t *testing.T) *envDeployGrantHarness {
	t.Helper()
	repoSrvID := ids.New(ids.Service)
	imgSrvID := ids.New(ids.Service)
	noAutoSrvID := ids.New(ids.Service)

	makeApp := func(id, name string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      id,
				Namespace: "default",
				UID:       types.UID("uid-" + id),
				Labels: map[string]string{
					core.LabelTenant:      "tea-a",
					core.LabelAppID:       id,
					core.LabelServiceName: name,
				},
			},
			Spec: spec,
		}
	}

	repoApp := makeApp(repoSrvID, "web-repo", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Repo:       "https://github.com/acme/web",
		Branch:     "main",
		AutoDeploy: true,
	})
	imgApp := makeApp(imgSrvID, "web-img", appv1alpha1.AppSpec{
		Type:  appv1alpha1.TypeWebService,
		Image: "docker.io/traefik/whoami:v1.10",
	})
	noAutoApp := makeApp(noAutoSrvID, "web-noauto", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Repo:       "https://github.com/acme/noauto",
		Branch:     "main",
		AutoDeploy: false,
	})

	deployStore := &conformMCPDeployStore{
		conformMutableDeployStore: newConformMutableDeployStore(),
	}
	// Seed one live deploy on repoApp so SaveModeDeploy has a served artifact.
	deployStore.byApp[repoSrvID] = []store.Deploy{{
		ID:     ids.New(ids.Deploy),
		AppID:  repoSrvID,
		Image:  "registry.local/acme/web:live",
		Status: store.DeployLive,
	}}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	groups := envgroupstest.New()
	kv := newMemSecretStore()
	cli := fakeClient(repoApp, imgApp, noAutoApp)
	base := &core.Base{
		Client:    cli,
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		DeployStore:    deployStore,
		Secrets:        kv,
		EnvGroupsStore: groups,
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	// Seed one env group linked to repoSrvID for env-group patch tests.
	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	grp, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:       "shared-eg",
		OwnerID:    "tea-a",
		EnvVars:    []envgroups.CreateEnvVarInput{{Key: "INIT", Value: "v0", ValueSet: true}},
		ServiceIDs: []string{repoSrvID},
	})
	if err != nil {
		t.Fatalf("seed env group: %v", err)
	}
	// Reset repoApp deploys back to just the single seeded live deploy.
	deployStore.mu.Lock()
	deployStore.byApp[repoSrvID] = deployStore.byApp[repoSrvID][len(deployStore.byApp[repoSrvID])-1:]
	deployStore.mu.Unlock()

	return &envDeployGrantHarness{
		srv:         srv,
		grants:      grants,
		groups:      groups,
		deployStore: deployStore,
		cli:         cli,
		repoSrvID:   repoSrvID,
		imgSrvID:    imgSrvID,
		noAutoSrvID: noAutoSrvID,
		groupID:     grp.ID,
	}
}

func (h *envDeployGrantHarness) deployCount(appID string) int {
	h.deployStore.mu.Lock()
	defer h.deployStore.mu.Unlock()
	return len(h.deployStore.byApp[appID])
}

func (h *envDeployGrantHarness) app(t *testing.T, id string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := h.cli.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &a); err != nil {
		t.Fatalf("get app %s: %v", id, err)
	}
	return &a
}

func (h *envDeployGrantHarness) serviceEnvMap(t *testing.T, srvID string) map[string]string {
	t.Helper()
	human := core.Identity{Subject: "reader-human", Method: core.MethodSession}
	ctx := core.WithWorkspace(core.WithIdentity(context.Background(), human), "tea-a")
	vars, err := h.srv.Secrets.ListEnvVars(ctx, srvID)
	if err != nil {
		t.Fatalf("list env vars for %s: %v", srvID, err)
	}
	out := make(map[string]string, len(vars))
	for _, v := range vars {
		out[v.Key] = v.Value
	}
	return out
}

func (h *envDeployGrantHarness) groupRecord(t *testing.T, gid string) store.EnvGroup {
	t.Helper()
	g, err := h.groups.GetEnvGroup(context.Background(), gid)
	if err != nil {
		t.Fatalf("get env group %s: %v", gid, err)
	}
	return g
}

// TestServiceEnvironmentDeployAndRebuildRequireDeploysRun pins w34-routine/078
// Path A: a services_env:read_write-only key cannot trigger service rebuilds or
// deploys via MCP update_environment_variables (with vars, empty envVars:[], or
// on an image-backed service), coherent environment patches (saveMode rebuild
// or deploy across REST/GraphQL/MCP), non-staged MCP/GraphQL single-item env
// writes, or direct deploys.Service.Rebuild. Staged writes (REST env-vars,
// saveMode save_only, update_environment_variables deploy:false) still succeed
// with services_env alone, and deploys/rebuilds succeed once deploys_run:run is
// granted.
func TestServiceEnvironmentDeployAndRebuildRequireDeploysRun(t *testing.T) {
	h := newEnvDeployGrantHarness(t)

	envOnly := keyOf("key-env-only")
	h.grants.set(envOnly.Subject, grantOf("services_env:read_write"))
	envAndDeploy := keyOf("key-env-deploy")
	h.grants.set(envAndDeploy.Subject, grantOf("services_env:read_write", "deploys_run:run"))
	svcOnly := keyOf("key-svc-only")
	h.grants.set(svcOnly.Subject, grantOf("services:read_write"))
	deployOnly := keyOf("key-deploy-only")
	h.grants.set(deployOnly.Subject, grantOf("deploys_run:run"))

	wantDeploy := []string{"deploys.run"}

	t.Run("MCP update_environment_variables refuses services_env-only when deploying", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			srvID string
			args  map[string]any
		}{
			{
				name:  "default deploy with envVars on repo service",
				srvID: h.repoSrvID,
				args:  map[string]any{"serviceId": h.repoSrvID, "envVars": []map[string]any{{"key": "BYP_A1", "value": "v1"}}},
			},
			{
				name:  "explicit deploy:true with envVars",
				srvID: h.repoSrvID,
				args:  map[string]any{"serviceId": h.repoSrvID, "deploy": true, "envVars": []map[string]any{{"key": "BYP_A1B", "value": "v1"}}},
			},
			{
				name:  "empty envVars:[] (Bypass A2)",
				srvID: h.repoSrvID,
				args:  map[string]any{"serviceId": h.repoSrvID, "envVars": []map[string]any{}},
			},
			{
				name:  "image-backed service (clamped SaveModeDeploy)",
				srvID: h.imgSrvID,
				args:  map[string]any{"serviceId": h.imgSrvID, "envVars": []map[string]any{{"key": "BYP_IMG", "value": "v1"}}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				beforeDeploys := h.deployCount(tc.srvID)
				beforeEnv := h.serviceEnvMap(t, tc.srvID)

				res := mcpCall(t, h.srv, envOnly, "update_environment_variables", tc.args)
				text := mcpText(res)
				if !res.IsError || !strings.Contains(text, core.KeyPermissionDeniedCode) || !strings.Contains(text, "Trigger and cancel deploys") {
					t.Fatalf("update_environment_variables = isError=%v %q, want %s naming Trigger and cancel deploys", res.IsError, text, core.KeyPermissionDeniedCode)
				}
				if got := h.deployCount(tc.srvID); got != beforeDeploys {
					t.Fatalf("deploy count grew %d -> %d despite refusal", beforeDeploys, got)
				}
				if got := h.serviceEnvMap(t, tc.srvID); len(got) != len(beforeEnv) {
					t.Fatalf("env mutated despite refusal: before=%v after=%v", beforeEnv, got)
				}
			})
		}

		// Positive control: deploy:false works with services_env:read_write alone and triggers no deploy.
		beforeDeploys := h.deployCount(h.repoSrvID)
		res := mcpCall(t, h.srv, envOnly, "update_environment_variables", map[string]any{
			"serviceId": h.repoSrvID,
			"deploy":    false,
			"envVars":   []map[string]any{{"key": "STAGED_ONLY", "value": "ok"}},
		})
		if res.IsError {
			t.Fatalf("update_environment_variables(deploy:false) failed for services_env key: %s", mcpText(res))
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
			t.Fatalf("deploy:false opened a deploy (%d -> %d)", beforeDeploys, got)
		}
		if got := h.serviceEnvMap(t, h.repoSrvID)["STAGED_ONLY"]; got != "ok" {
			t.Fatalf("deploy:false did not persist STAGED_ONLY, got %q", got)
		}

		// Positive control: adding deploys_run:run allows default deploy (both with vars and empty envVars:[]).
		res = mcpCall(t, h.srv, envAndDeploy, "update_environment_variables", map[string]any{
			"serviceId": h.repoSrvID,
			"envVars":   []map[string]any{{"key": "WITH_DEPLOY", "value": "ok"}},
		})
		if res.IsError {
			t.Fatalf("update_environment_variables with deploys_run failed: %s", mcpText(res))
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys+1 {
			t.Fatalf("expected 1 new deploy (%d -> %d), got %d", beforeDeploys, beforeDeploys+1, got)
		}
	})

	t.Run("coherent service patch refuses rebuild and deploy without deploys_run across REST/GraphQL/MCP", func(t *testing.T) {
		for _, mode := range []string{"rebuild", "deploy"} {
			for _, empty := range []bool{false, true} {
				beforeDeploys := h.deployCount(h.repoSrvID)
				beforeEnv := h.serviceEnvMap(t, h.repoSrvID)

				restBody := `{"saveMode":"` + mode + `","envVars":[{"key":"BYP_PATCH","value":"v1"}]}`
				gqlVars := `, envVars: [{key: "BYP_PATCH", value: "v1"}]`
				mcpVars := []map[string]any{{"key": "BYP_PATCH", "value": "v1"}}
				if empty {
					restBody = `{"saveMode":"` + mode + `","envVars":[]}`
					gqlVars = `, envVars: []`
					mcpVars = []map[string]any{}
				}

				st, b := restAs(t, h.srv, envOnly, http.MethodPatch, "/v1/services/"+h.repoSrvID+"/environment", restBody)
				if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantDeploy) {
					t.Errorf("REST PATCH (%s, empty=%v) = %d %v (required=%v), want 403 %v", mode, empty, st, b, restRequiredGrants(b), wantDeploy)
				}
				out := graphqlDo(t, h.srv, envOnly, `mutation { patchServiceEnvironment(serviceId: "`+h.repoSrvID+`", saveMode: "`+mode+`"`+gqlVars+`) { rolledOut } }`)
				if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantDeploy) {
					t.Errorf("GQL patchServiceEnvironment (%s, empty=%v) = %v (required=%v), want %s %v", mode, empty, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantDeploy)
				}
				res := mcpCall(t, h.srv, envOnly, "patch_service_environment", map[string]any{
					"serviceId": h.repoSrvID,
					"saveMode":  mode,
					"envVars":   mcpVars,
				})
				if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), "Trigger and cancel deploys") {
					t.Errorf("MCP patch_service_environment (%s, empty=%v) = isError=%v %q, want %s", mode, empty, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
				}

				if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
					t.Fatalf("(%s, empty=%v) deploy count grew %d -> %d", mode, empty, beforeDeploys, got)
				}
				if got := h.serviceEnvMap(t, h.repoSrvID); len(got) != len(beforeEnv) {
					t.Fatalf("(%s, empty=%v) env mutated despite refusal: before=%v after=%v", mode, empty, beforeEnv, got)
				}
			}
		}

		// Positive controls: save_only works with services_env alone; rebuild & deploy work with deploys_run.
		beforeDeploys := h.deployCount(h.repoSrvID)
		if st, b := restAs(t, h.srv, envOnly, http.MethodPatch, "/v1/services/"+h.repoSrvID+"/environment", `{"saveMode":"save_only","envVars":[{"key":"SAVE_ONLY_REST","value":"1"}]}`); st != http.StatusOK {
			t.Fatalf("REST save_only = %d %v, want 200", st, b)
		}
		if out := graphqlDo(t, h.srv, envOnly, `mutation { patchServiceEnvironment(serviceId: "`+h.repoSrvID+`", saveMode: "save_only", envVars: [{key: "SAVE_ONLY_GQL", value: "1"}]) { rolledOut } }`); out["errors"] != nil {
			t.Fatalf("GQL save_only errors = %v", out)
		}
		if res := mcpCall(t, h.srv, envOnly, "patch_service_environment", map[string]any{"serviceId": h.repoSrvID, "saveMode": "save_only", "envVars": []map[string]any{{"key": "SAVE_ONLY_MCP", "value": "1"}}}); res.IsError {
			t.Fatalf("MCP save_only isError: %s", mcpText(res))
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
			t.Fatalf("save_only opened deploys (%d -> %d)", beforeDeploys, got)
		}

		if st, b := restAs(t, h.srv, envAndDeploy, http.MethodPatch, "/v1/services/"+h.repoSrvID+"/environment", `{"saveMode":"rebuild","envVars":[{"key":"REBUILD_OK","value":"1"}]}`); st != http.StatusOK {
			t.Fatalf("REST rebuild with deploys_run = %d %v, want 200", st, b)
		}
		if out := graphqlDo(t, h.srv, envAndDeploy, `mutation { patchServiceEnvironment(serviceId: "`+h.repoSrvID+`", saveMode: "rebuild", envVars: [{key: "REBUILD_GQL", value: "1"}]) { rolledOut deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL rebuild with deploys_run errors = %v", out)
		}
		if res := mcpCall(t, h.srv, envAndDeploy, "patch_service_environment", map[string]any{"serviceId": h.repoSrvID, "saveMode": "rebuild", "envVars": []map[string]any{{"key": "REBUILD_MCP", "value": "1"}}}); res.IsError {
			t.Fatalf("MCP rebuild with deploys_run isError: %s", mcpText(res))
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys+3 {
			t.Fatalf("rebuild with deploys_run opened %d deploys, want 3", got-beforeDeploys)
		}
	})

	t.Run("non-staged MCP/GraphQL single-item service writes require deploys_run while REST staged writes keep working", func(t *testing.T) {
		beforeDeploys := h.deployCount(h.repoSrvID)
		beforeRestart := h.app(t, h.repoSrvID).Spec.RestartedAt

		// Staged REST writes still succeed with services_env:read_write alone and trigger zero deploys.
		if st, b := restAs(t, h.srv, envOnly, http.MethodPut, "/v1/services/"+h.repoSrvID+"/env-vars/REST_STAGED", `{"value":"1"}`); st != http.StatusOK {
			t.Fatalf("REST PUT env-var = %d %v, want 200", st, b)
		}
		if st, b := restAs(t, h.srv, envOnly, http.MethodPut, "/v1/services/"+h.repoSrvID+"/secret-files/rest.txt", `{"content":"ok"}`); st != http.StatusCreated {
			t.Fatalf("REST PUT secret-file = %d %v, want 201", st, b)
		}
		if h.deployCount(h.repoSrvID) != beforeDeploys || h.app(t, h.repoSrvID).Spec.RestartedAt != beforeRestart {
			t.Fatalf("staged REST env write triggered rollout")
		}

		// Non-staged MCP single-item writes refuse services_env:read_write alone.
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"set_env_var", map[string]any{"serviceId": h.repoSrvID, "key": "MCP_NO_DEPLOY", "value": "1"}},
			{"update_env_vars", map[string]any{"serviceId": h.repoSrvID, "envVars": []map[string]any{{"key": "MCP_NO_DEPLOY", "value": "1"}}}},
			{"delete_env_var", map[string]any{"serviceId": h.repoSrvID, "key": "REST_STAGED"}},
			{"set_secret_file", map[string]any{"serviceId": h.repoSrvID, "name": "mcp.txt", "content": "x"}},
			{"delete_secret_file", map[string]any{"serviceId": h.repoSrvID, "name": "rest.txt"}},
		} {
			res := mcpCall(t, h.srv, envOnly, tc.tool, tc.args)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP %s with services_env-only = isError=%v %q, want %s", tc.tool, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
		}

		// Non-staged GraphQL single-item writes refuse services_env:read_write alone.
		for _, q := range []string{
			`mutation { setEnvVar(serviceId: "` + h.repoSrvID + `", key: "GQL_NO_DEPLOY", value: "1") }`,
			`mutation { setEnvVars(serviceId: "` + h.repoSrvID + `", envVars: [{key: "GQL_NO_DEPLOY", value: "1"}]) }`,
			`mutation { deleteEnvVar(serviceId: "` + h.repoSrvID + `", key: "REST_STAGED") }`,
			`mutation { setSecretFile(serviceId: "` + h.repoSrvID + `", name: "gql.txt", content: "x") }`,
			`mutation { deleteSecretFile(serviceId: "` + h.repoSrvID + `", name: "rest.txt") }`,
		} {
			out := graphqlDo(t, h.srv, envOnly, q)
			if graphqlCode(out) != core.KeyPermissionDeniedCode {
				t.Errorf("GQL %s with services_env-only = %v, want %s", q, out, core.KeyPermissionDeniedCode)
			}
		}
		if h.deployCount(h.repoSrvID) != beforeDeploys || h.app(t, h.repoSrvID).Spec.RestartedAt != beforeRestart {
			t.Fatalf("refused MCP/GraphQL single-item writes rolled service")
		}

		// Adding deploys_run:run allows MCP/GraphQL single-item writes.
		if res := mcpCall(t, h.srv, envAndDeploy, "set_env_var", map[string]any{"serviceId": h.repoSrvID, "key": "MCP_WITH_DEPLOY", "value": "1"}); res.IsError {
			t.Fatalf("MCP set_env_var with deploys_run failed: %s", mcpText(res))
		}
		if out := graphqlDo(t, h.srv, envAndDeploy, `mutation { setEnvVar(serviceId: "`+h.repoSrvID+`", key: "GQL_WITH_DEPLOY", value: "1") }`); out["errors"] != nil {
			t.Fatalf("GQL setEnvVar with deploys_run failed: %v", out)
		}
	})

	t.Run("deploys.Service.Rebuild enforces KeyDeploysRun as defense-in-depth", func(t *testing.T) {
		beforeDeploys := h.deployCount(h.repoSrvID)
		for _, caller := range []core.Identity{envOnly, svcOnly} {
			ctx := core.WithWorkspace(core.WithIdentity(context.Background(), caller), "tea-a")
			_, err := h.srv.Deploys.Rebuild(ctx, h.repoSrvID)
			var codedErr *core.CodedError
			if !errors.As(err, &codedErr) || codedErr.Code != core.KeyPermissionDeniedCode {
				t.Fatalf("Rebuild(%s) = %v, want %s", caller.Subject, err, core.KeyPermissionDeniedCode)
			}
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
			t.Fatalf("refused Rebuild created deploys (%d -> %d)", beforeDeploys, got)
		}
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), deployOnly), "tea-a")
		if _, err := h.srv.Deploys.Rebuild(ctx, h.repoSrvID); err != nil {
			t.Fatalf("Rebuild with deploys_run:run = %v, want nil", err)
		}
		if got := h.deployCount(h.repoSrvID); got != beforeDeploys+1 {
			t.Fatalf("allowed Rebuild created %d deploys, want 1", got-beforeDeploys)
		}
	})
}

// TestEnvGroupPatchDeployAndRebuildRequireDeploysRun pins w34-routine/078
// Path B: an env_group_values:read_write-only key cannot trigger linked
// service rebuilds or deploys via REST PATCH /v1/env-groups/{id}/contents,
// MCP patch_env_group_environment, or GQL patchEnvGroupEnvironment with
// saveMode "rebuild" or "deploy" (including empty envVars:[]), and leaves
// the group untouched. saveMode "save_only" still works with
// env_group_values alone, and rebuild/deploy succeed once deploys_run:run is
// granted.
func TestEnvGroupPatchDeployAndRebuildRequireDeploysRun(t *testing.T) {
	h := newEnvDeployGrantHarness(t)

	egOnly := keyOf("key-eg-values-only")
	h.grants.set(egOnly.Subject, grantOf("env_group_values:read_write"))
	egAndDeploy := keyOf("key-eg-values-deploy")
	h.grants.set(egAndDeploy.Subject, grantOf("env_group_values:read_write", "deploys_run:run"))
	wantDeploy := []string{"deploys.run"}

	for _, mode := range []string{"rebuild", "deploy"} {
		for _, empty := range []bool{false, true} {
			beforeDeploys := h.deployCount(h.repoSrvID)
			beforeGen := h.groupRecord(t, h.groupID).Content.Generation

			restBody := `{"saveMode":"` + mode + `","envVars":[{"key":"QA_EG_BYP","value":"v1"}]}`
			gqlVars := `, envVars: [{key: "QA_EG_BYP", value: "v1"}]`
			mcpVars := []map[string]any{{"key": "QA_EG_BYP", "value": "v1"}}
			if empty {
				restBody = `{"saveMode":"` + mode + `","envVars":[]}`
				gqlVars = `, envVars: []`
				mcpVars = []map[string]any{}
			}

			st, b := restAs(t, h.srv, egOnly, http.MethodPatch, "/v1/env-groups/"+h.groupID+"/contents", restBody)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantDeploy) {
				t.Errorf("REST PATCH contents (%s, empty=%v) = %d %v (required=%v), want 403 %v", mode, empty, st, b, restRequiredGrants(b), wantDeploy)
			}
			out := graphqlDo(t, h.srv, egOnly, `mutation { patchEnvGroupEnvironment(id: "`+h.groupID+`", saveMode: "`+mode+`"`+gqlVars+`) { rolledOut } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantDeploy) {
				t.Errorf("GQL patchEnvGroupEnvironment (%s, empty=%v) = %v (required=%v), want %s %v", mode, empty, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantDeploy)
			}
			res := mcpCall(t, h.srv, egOnly, "patch_env_group_environment", map[string]any{
				"id":       h.groupID,
				"saveMode": mode,
				"envVars":  mcpVars,
			})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), "Trigger and cancel deploys") {
				t.Errorf("MCP patch_env_group_environment (%s, empty=%v) = isError=%v %q, want %s", mode, empty, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}

			if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
				t.Fatalf("(%s, empty=%v) linked deploy count grew %d -> %d despite refusal", mode, empty, beforeDeploys, got)
			}
			if got := h.groupRecord(t, h.groupID).Content.Generation; got != beforeGen {
				t.Fatalf("(%s, empty=%v) group content generation changed %d -> %d despite refusal", mode, empty, beforeGen, got)
			}
		}
	}

	// save_only succeeds across REST, GraphQL, and MCP with env_group_values alone and opens no deploys.
	beforeDeploys := h.deployCount(h.repoSrvID)
	if st, b := restAs(t, h.srv, egOnly, http.MethodPatch, "/v1/env-groups/"+h.groupID+"/contents", `{"saveMode":"save_only","envVars":[{"key":"EG_SAVE_REST","value":"1"}]}`); st != http.StatusOK {
		t.Fatalf("REST save_only = %d %v, want 200", st, b)
	}
	if out := graphqlDo(t, h.srv, egOnly, `mutation { patchEnvGroupEnvironment(id: "`+h.groupID+`", saveMode: "save_only", envVars: [{key: "EG_SAVE_GQL", value: "1"}]) { rolledOut } }`); out["errors"] != nil {
		t.Fatalf("GQL save_only errors = %v", out)
	}
	if res := mcpCall(t, h.srv, egOnly, "patch_env_group_environment", map[string]any{"id": h.groupID, "saveMode": "save_only", "envVars": []map[string]any{{"key": "EG_SAVE_MCP", "value": "1"}}}); res.IsError {
		t.Fatalf("MCP save_only isError: %s", mcpText(res))
	}
	if got := h.deployCount(h.repoSrvID); got != beforeDeploys {
		t.Fatalf("save_only opened linked deploys (%d -> %d)", beforeDeploys, got)
	}

	// Adding deploys_run:run allows rebuild across REST, GraphQL, and MCP and triggers linked rebuilds.
	if st, b := restAs(t, h.srv, egAndDeploy, http.MethodPatch, "/v1/env-groups/"+h.groupID+"/contents", `{"saveMode":"rebuild","envVars":[{"key":"EG_REB_REST","value":"1"}]}`); st != http.StatusOK {
		t.Fatalf("REST rebuild with deploys_run = %d %v, want 200", st, b)
	}
	if out := graphqlDo(t, h.srv, egAndDeploy, `mutation { patchEnvGroupEnvironment(id: "`+h.groupID+`", saveMode: "rebuild", envVars: [{key: "EG_REB_GQL", value: "1"}]) { rolledOut } }`); out["errors"] != nil {
		t.Fatalf("GQL rebuild with deploys_run errors = %v", out)
	}
	if res := mcpCall(t, h.srv, egAndDeploy, "patch_env_group_environment", map[string]any{"id": h.groupID, "saveMode": "rebuild", "envVars": []map[string]any{{"key": "EG_REB_MCP", "value": "1"}}}); res.IsError {
		t.Fatalf("MCP rebuild with deploys_run isError: %s", mcpText(res))
	}
	if got := h.deployCount(h.repoSrvID); got != beforeDeploys+3 {
		t.Fatalf("rebuild with deploys_run opened %d linked deploys, want 3", got-beforeDeploys)
	}
}

// TestEnvGroupLinkAndUnlinkDeployModesRequireDeploysRun pins w34-routine/078
// Path C (Update 2026-12-03): a key holding env_groups:read_write +
// services:read_write without deploys_run:run cannot trigger rebuilds or
// deploys via link_env_group/unlink_env_group across MCP, REST, and GraphQL
// (whether deployMode is BUILD_AND_DEPLOY, DEPLOY_ONLY, or omitted on a
// deploying target), and no App CR or group link is mutated on refusal.
// NO_DEPLOY and Auto-Deploy-off targets stay allowed without deploys_run, and
// CreateEnvGroup with serviceIds stages links in pendingServiceIds without
// triggering deploys.
func TestEnvGroupLinkAndUnlinkDeployModesRequireDeploysRun(t *testing.T) {
	h := newEnvDeployGrantHarness(t)

	linkNoDeploy := keyOf("key-link-no-deploy")
	h.grants.set(linkNoDeploy.Subject, grantOf("env_groups:read_write", "env_group_values:read", "services:read_write"))
	linkWithDeploy := keyOf("key-link-with-deploy")
	h.grants.set(linkWithDeploy.Subject, grantOf("env_groups:read_write", "env_group_values:read", "services:read_write", "deploys_run:run"))
	createNoDeploy := keyOf("key-create-no-deploy")
	h.grants.set(createNoDeploy.Subject, grantOf("env_groups:read_write", "services:read_write"))
	wantDeploy := []string{"deploys.run"}

	// Create a fresh unlinked env group for link/unlink tests.
	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	fresh, err := h.srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "link-target-eg",
		OwnerID: "tea-a",
	})
	if err != nil {
		t.Fatalf("seed link group: %v", err)
	}
	gid := fresh.ID

	assertNotLinked := func(t *testing.T, srvID string) {
		t.Helper()
		if slices.Contains(h.groupRecord(t, gid).ServiceLinks, srvID) {
			t.Fatalf("group %s unexpectedly contains link %s", gid, srvID)
		}
		a := h.app(t, srvID)
		if slices.Contains(a.Spec.EnvFromSecrets, gid+"-env") || slices.Contains(a.Spec.FilesFromSecrets, gid+"-files") {
			t.Fatalf("app %s was mutated with group %s ref despite refusal", srvID, gid)
		}
		for k, v := range a.Annotations {
			if strings.Contains(v, gid) {
				t.Fatalf("app %s annotation %q=%q was mutated with group %s despite refusal", srvID, k, v, gid)
			}
		}
	}

	t.Run("link refused on BUILD_AND_DEPLOY, DEPLOY_ONLY, and omitted deploying defaults without deploys_run", func(t *testing.T) {
		for _, srvID := range []string{h.repoSrvID, h.imgSrvID} {
			beforeDeploys := h.deployCount(srvID)

			// REST POST omits deployMode -> ownerMode resolves to BUILD_AND_DEPLOY (repo) or DEPLOY_ONLY (img).
			st, b := restAs(t, h.srv, linkNoDeploy, http.MethodPost, "/v1/env-groups/"+gid+"/services/"+srvID, "")
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantDeploy) {
				t.Errorf("REST POST link(%s) = %d %v (required=%v), want 403 %v", srvID, st, b, restRequiredGrants(b), wantDeploy)
			}

			for _, mode := range []string{"", "BUILD_AND_DEPLOY", "DEPLOY_ONLY"} {
				mcpArgs := map[string]any{"id": gid, "serviceId": srvID}
				gqlMode := ""
				if mode != "" {
					mcpArgs["deployMode"] = mode
					gqlMode = ", deployMode: " + mode
				}
				if srvID == h.imgSrvID && mode == "BUILD_AND_DEPLOY" {
					const invalid = "ENV_GROUP_DEPLOY_MODE_INVALID"
					res := mcpCall(t, h.srv, linkWithDeploy, "link_env_group", mcpArgs)
					if !res.IsError || !strings.Contains(mcpText(res), invalid) {
						t.Errorf("MCP accepted an image rebuild: %q", mcpText(res))
					}
					out := graphqlDo(t, h.srv, linkWithDeploy, `mutation { linkEnvGroup(id: "`+gid+`", serviceId: "`+srvID+`"`+gqlMode+`) { deployId } }`)
					if graphqlCode(out) != invalid {
						t.Errorf("GraphQL accepted an image rebuild: %v", out)
					}
					continue
				}
				res := mcpCall(t, h.srv, linkNoDeploy, "link_env_group", mcpArgs)
				if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), "Trigger and cancel deploys") {
					t.Errorf("MCP link_env_group(%s, %q) = isError=%v %q, want %s", srvID, mode, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
				}
				out := graphqlDo(t, h.srv, linkNoDeploy, `mutation { linkEnvGroup(id: "`+gid+`", serviceId: "`+srvID+`"`+gqlMode+`) { deployId } }`)
				if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantDeploy) {
					t.Errorf("GQL linkEnvGroup(%s, %q) = %v (required=%v), want %s %v", srvID, mode, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantDeploy)
				}
			}

			if got := h.deployCount(srvID); got != beforeDeploys {
				t.Fatalf("refused link on %s created deploys (%d -> %d)", srvID, beforeDeploys, got)
			}
			assertNotLinked(t, srvID)
		}
	})

	t.Run("NO_DEPLOY and Auto-Deploy-off links succeed without deploys_run; deploying unlink is refused", func(t *testing.T) {
		// REST POST on Auto-Deploy-off repo service resolves to NO_DEPLOY and succeeds.
		beforeNoAuto := h.deployCount(h.noAutoSrvID)
		if st, b := restAs(t, h.srv, linkNoDeploy, http.MethodPost, "/v1/env-groups/"+gid+"/services/"+h.noAutoSrvID, ""); st != http.StatusOK {
			t.Fatalf("REST link Auto-Deploy-off = %d %v, want 200", st, b)
		}
		if h.deployCount(h.noAutoSrvID) != beforeNoAuto {
			t.Fatalf("Auto-Deploy-off link triggered deploy")
		}
		if st, b := restAs(t, h.srv, linkNoDeploy, http.MethodDelete, "/v1/env-groups/"+gid+"/services/"+h.noAutoSrvID, ""); st != http.StatusNoContent {
			t.Fatalf("REST unlink Auto-Deploy-off = %d %v, want 204", st, b)
		}

		// MCP NO_DEPLOY link on Auto-Deploy-on repo service succeeds with 0 deploys.
		beforeRepo := h.deployCount(h.repoSrvID)
		if res := mcpCall(t, h.srv, linkNoDeploy, "link_env_group", map[string]any{"id": gid, "serviceId": h.repoSrvID, "deployMode": "NO_DEPLOY"}); res.IsError {
			t.Fatalf("MCP link NO_DEPLOY failed: %s", mcpText(res))
		}
		if h.deployCount(h.repoSrvID) != beforeRepo {
			t.Fatalf("NO_DEPLOY link triggered deploy")
		}

		// Bypass C2: REST DELETE omits deployMode -> BUILD_AND_DEPLOY -> refused with 403 deploys.run, link stays intact.
		st, b := restAs(t, h.srv, linkNoDeploy, http.MethodDelete, "/v1/env-groups/"+gid+"/services/"+h.repoSrvID, "")
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantDeploy) {
			t.Fatalf("REST DELETE unlink = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantDeploy)
		}
		for _, mode := range []string{"", "BUILD_AND_DEPLOY", "DEPLOY_ONLY"} {
			mcpArgs := map[string]any{"id": gid, "serviceId": h.repoSrvID}
			gqlMode := ""
			if mode != "" {
				mcpArgs["deployMode"] = mode
				gqlMode = ", deployMode: " + mode
			}
			res := mcpCall(t, h.srv, linkNoDeploy, "unlink_env_group", mcpArgs)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP unlink_env_group(%q) = isError=%v %q, want %s", mode, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
			out := graphqlDo(t, h.srv, linkNoDeploy, `mutation { unlinkEnvGroup(id: "`+gid+`", serviceId: "`+h.repoSrvID+`"`+gqlMode+`) { deployId } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantDeploy) {
				t.Errorf("GQL unlinkEnvGroup(%q) = %v, want %s %v", mode, out, core.KeyPermissionDeniedCode, wantDeploy)
			}
		}
		if h.deployCount(h.repoSrvID) != beforeRepo {
			t.Fatalf("refused unlink triggered deploy")
		}
		if !slices.Contains(h.groupRecord(t, gid).ServiceLinks, h.repoSrvID) {
			t.Fatalf("refused unlink mutated group links")
		}

		// Explicit NO_DEPLOY unlink succeeds with 0 deploys.
		if out := graphqlDo(t, h.srv, linkNoDeploy, `mutation { unlinkEnvGroup(id: "`+gid+`", serviceId: "`+h.repoSrvID+`", deployMode: NO_DEPLOY) { deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL unlink NO_DEPLOY errors = %v", out)
		}
		if h.deployCount(h.repoSrvID) != beforeRepo {
			t.Fatalf("NO_DEPLOY unlink triggered deploy")
		}
	})

	t.Run("CreateEnvGroup with serviceIds stages links in pendingServiceIds without deploys when lacking deploys_run", func(t *testing.T) {
		beforeRepo := h.deployCount(h.repoSrvID)
		beforeImg := h.deployCount(h.imgSrvID)
		st, b := restAs(t, h.srv, createNoDeploy, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"create-staged-links","serviceIds":["`+h.repoSrvID+`","`+h.imgSrvID+`"]}`)
		if st != http.StatusCreated {
			t.Fatalf("CreateEnvGroup without deploys_run = %d %v, want 201", st, b)
		}
		if got, _ := b["pendingServiceIds"].([]any); len(got) != 2 {
			t.Fatalf("CreateEnvGroup pendingServiceIds = %v, want both services staged pending", b["pendingServiceIds"])
		}
		if h.deployCount(h.repoSrvID) != beforeRepo || h.deployCount(h.imgSrvID) != beforeImg {
			t.Fatalf("CreateEnvGroup triggered deploys without deploys_run: repo=%d->%d img=%d->%d",
				beforeRepo, h.deployCount(h.repoSrvID), beforeImg, h.deployCount(h.imgSrvID))
		}
	})

	t.Run("link and unlink with BUILD_AND_DEPLOY succeed across MCP/REST/GraphQL once deploys_run:run is granted", func(t *testing.T) {
		beforeRepo := h.deployCount(h.repoSrvID)

		// MCP link BUILD_AND_DEPLOY -> triggers rebuild.
		if res := mcpCall(t, h.srv, linkWithDeploy, "link_env_group", map[string]any{"id": gid, "serviceId": h.repoSrvID, "deployMode": "BUILD_AND_DEPLOY"}); res.IsError {
			t.Fatalf("MCP link BUILD_AND_DEPLOY with deploys_run failed: %s", mcpText(res))
		}
		// REST DELETE unlink (default BUILD_AND_DEPLOY) -> triggers rebuild.
		if st, b := restAs(t, h.srv, linkWithDeploy, http.MethodDelete, "/v1/env-groups/"+gid+"/services/"+h.repoSrvID, ""); st != http.StatusNoContent {
			t.Fatalf("REST unlink with deploys_run = %d %v, want 204", st, b)
		}
		// GQL link BUILD_AND_DEPLOY -> triggers rebuild.
		if out := graphqlDo(t, h.srv, linkWithDeploy, `mutation { linkEnvGroup(id: "`+gid+`", serviceId: "`+h.repoSrvID+`", deployMode: BUILD_AND_DEPLOY) { deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL link BUILD_AND_DEPLOY with deploys_run errors = %v", out)
		}
		// GQL unlink BUILD_AND_DEPLOY -> triggers rebuild.
		if out := graphqlDo(t, h.srv, linkWithDeploy, `mutation { unlinkEnvGroup(id: "`+gid+`", serviceId: "`+h.repoSrvID+`", deployMode: BUILD_AND_DEPLOY) { deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL unlink BUILD_AND_DEPLOY with deploys_run errors = %v", out)
		}
		// REST POST link (default BUILD_AND_DEPLOY) -> triggers rebuild.
		if st, b := restAs(t, h.srv, linkWithDeploy, http.MethodPost, "/v1/env-groups/"+gid+"/services/"+h.repoSrvID, ""); st != http.StatusOK {
			t.Fatalf("REST link with deploys_run = %d %v, want 200", st, b)
		}
		// MCP unlink BUILD_AND_DEPLOY -> triggers rebuild.
		if res := mcpCall(t, h.srv, linkWithDeploy, "unlink_env_group", map[string]any{"id": gid, "serviceId": h.repoSrvID, "deployMode": "BUILD_AND_DEPLOY"}); res.IsError {
			t.Fatalf("MCP unlink BUILD_AND_DEPLOY with deploys_run failed: %s", mcpText(res))
		}

		if got := h.deployCount(h.repoSrvID); got != beforeRepo+6 {
			t.Fatalf("expected 6 rebuild deploys with deploys_run, got %d", got-beforeRepo)
		}
	})
}

func TestEnvGroupSingleItemWritesRequireDeploysRun(t *testing.T) {
	h := newEnvDeployGrantHarness(t)

	egOnly := keyOf("key-eg-single-only")
	h.grants.set(egOnly.Subject, grantOf("env_group_values:read_write"))
	egAndDeploy := keyOf("key-eg-single-deploy")
	h.grants.set(egAndDeploy.Subject, grantOf("env_group_values:read_write", "deploys_run:run"))
	wantDeploy := []string{"deploys.run"}
	gid := h.groupID

	// Seed a var and a file to delete, with a key allowed to roll.
	if st, b := restAs(t, h.srv, egAndDeploy, http.MethodPut, "/v1/env-groups/"+gid+"/env-vars/QA_EG_DEL", `{"value":"gone"}`); st != http.StatusOK {
		t.Fatalf("seed QA_EG_DEL = %d %v, want 200", st, b)
	}
	if st, b := restAs(t, h.srv, egAndDeploy, http.MethodPut, "/v1/env-groups/"+gid+"/secret-files/QA_EG_DEL_FILE", `{"content":"gone"}`); st != http.StatusOK {
		t.Fatalf("seed QA_EG_DEL_FILE = %d %v, want 200", st, b)
	}

	// Every single-item and replace-all group write rolls linked services
	// (SaveModeDeploy), so without deploys_run each is refused on every
	// surface before anything is written or rolled.
	for _, tc := range []struct {
		name string
		rest func() (int, map[string]any)
		gql  string
		mcp  struct {
			tool string
			args map[string]any
		}
	}{
		{
			name: "replace-all vars",
			rest: func() (int, map[string]any) {
				return restAs(t, h.srv, egOnly, http.MethodPut, "/v1/env-groups/"+gid+"/env-vars", `[{"key":"QA_EG_S1","value":"v1"}]`)
			},
			gql: `mutation { setEnvGroupVars(id: "` + gid + `", envVars: [{key: "QA_EG_S1", value: "v1"}]) }`,
			mcp: struct {
				tool string
				args map[string]any
			}{tool: "update_env_group_vars", args: map[string]any{"id": gid, "envVars": []map[string]any{{"key": "QA_EG_S1", "value": "v1"}}}},
		},
		{
			name: "set var",
			rest: func() (int, map[string]any) {
				return restAs(t, h.srv, egOnly, http.MethodPut, "/v1/env-groups/"+gid+"/env-vars/QA_EG_S2", `{"value":"v1"}`)
			},
			gql: `mutation { setEnvGroupVar(id: "` + gid + `", key: "QA_EG_S2", value: "v1") }`,
			mcp: struct {
				tool string
				args map[string]any
			}{tool: "set_env_group_var", args: map[string]any{"id": gid, "key": "QA_EG_S2", "value": "v1"}},
		},
		{
			name: "delete var",
			rest: func() (int, map[string]any) {
				return restAs(t, h.srv, egOnly, http.MethodDelete, "/v1/env-groups/"+gid+"/env-vars/QA_EG_DEL", "")
			},
			gql: `mutation { deleteEnvGroupVar(id: "` + gid + `", key: "QA_EG_DEL") }`,
			mcp: struct {
				tool string
				args map[string]any
			}{tool: "delete_env_group_var", args: map[string]any{"id": gid, "key": "QA_EG_DEL"}},
		},
		{
			name: "set file",
			rest: func() (int, map[string]any) {
				return restAs(t, h.srv, egOnly, http.MethodPut, "/v1/env-groups/"+gid+"/secret-files/QA_EG_F1", `{"content":"c1"}`)
			},
			gql: `mutation { setEnvGroupSecretFile(id: "` + gid + `", name: "QA_EG_F1", content: "c1") }`,
			mcp: struct {
				tool string
				args map[string]any
			}{tool: "set_env_group_secret_file", args: map[string]any{"id": gid, "name": "QA_EG_F1", "content": "c1"}},
		},
		{
			name: "delete file",
			rest: func() (int, map[string]any) {
				return restAs(t, h.srv, egOnly, http.MethodDelete, "/v1/env-groups/"+gid+"/secret-files/QA_EG_DEL_FILE", "")
			},
			gql: `mutation { deleteEnvGroupSecretFile(id: "` + gid + `", name: "QA_EG_DEL_FILE") }`,
			mcp: struct {
				tool string
				args map[string]any
			}{tool: "delete_env_group_secret_file", args: map[string]any{"id": gid, "name": "QA_EG_DEL_FILE"}},
		},
	} {
		t.Run(tc.name+" refused without deploys_run", func(t *testing.T) {
			// The harness's fake Apps carry no managed-by label, so the
			// rollout tracker opens no deploy rows here: the App's
			// release-identity stamp (what makes the operator roll the
			// linked service in production) is the faithful proxy.
			beforeRestart := h.app(t, h.repoSrvID).Spec.RestartedAt
			beforeGen := h.groupRecord(t, gid).Content.Generation

			if st, b := tc.rest(); !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantDeploy) {
				t.Errorf("REST %s = %d %v (required=%v), want 403 %v", tc.name, st, b, restRequiredGrants(b), wantDeploy)
			}
			if out := graphqlDo(t, h.srv, egOnly, tc.gql); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantDeploy) {
				t.Errorf("GQL %s = %v (required=%v), want %s %v", tc.name, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantDeploy)
			}
			if res := mcpCall(t, h.srv, egOnly, tc.mcp.tool, tc.mcp.args); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), "Trigger and cancel deploys") {
				t.Errorf("MCP %s = isError=%v %q, want %s", tc.name, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}

			if got := h.app(t, h.repoSrvID).Spec.RestartedAt; got != beforeRestart {
				t.Fatalf("%s: linked service release stamp moved %q -> %q despite refusal", tc.name, beforeRestart, got)
			}
			if got := h.groupRecord(t, gid).Content.Generation; got != beforeGen {
				t.Fatalf("%s: group content generation changed %d -> %d despite refusal", tc.name, beforeGen, got)
			}
		})
	}

	// With deploys_run granted the same write succeeds and stamps the linked service's release.
	beforeRestart := h.app(t, h.repoSrvID).Spec.RestartedAt
	if st, b := restAs(t, h.srv, egAndDeploy, http.MethodPut, "/v1/env-groups/"+gid+"/env-vars/QA_EG_OK", `{"value":"v1"}`); st != http.StatusOK {
		t.Fatalf("REST set var with deploys_run = %d %v, want 200", st, b)
	}
	if got := h.app(t, h.repoSrvID).Spec.RestartedAt; got == "" || got == beforeRestart {
		t.Fatalf("set var with deploys_run left linked service release stamp at %q (was %q)", got, beforeRestart)
	}

	// A group with no linked service rolls nothing, so env_group_values alone
	// still writes it on every surface: deploys.run guards the roll, not the
	// write (as a NO_DEPLOY link needs no deploys.run).
	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	bare, err := h.srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{Name: "unlinked-single-item-eg", OwnerID: "tea-a"})
	if err != nil {
		t.Fatalf("seed unlinked group: %v", err)
	}
	if st, b := restAs(t, h.srv, egOnly, http.MethodPut, "/v1/env-groups/"+bare.ID+"/env-vars/QA_EG_BARE", `{"value":"v1"}`); st != http.StatusOK {
		t.Errorf("REST set var on an unlinked group without deploys_run = %d %v, want 200", st, b)
	}
	if out := graphqlDo(t, h.srv, egOnly, `mutation { setEnvGroupSecretFile(id: "`+bare.ID+`", name: "QA_EG_BARE_F", content: "c1") }`); graphqlCode(out) != "" {
		t.Errorf("GQL set file on an unlinked group without deploys_run = %v, want success", out)
	}
	if res := mcpCall(t, h.srv, egOnly, "delete_env_group_var", map[string]any{"id": bare.ID, "key": "QA_EG_BARE"}); res.IsError {
		t.Errorf("MCP delete var on an unlinked group without deploys_run = %q, want success", mcpText(res))
	}
}
