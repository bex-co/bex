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
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEnvGroupLinkRequiresValuesViewAcrossSurfaces pins w34-routine/083:
// linking an env group to a service or build source (via direct MCP/REST/GQL
// link endpoints, composite CreateService/CreateBuildSource, or Blueprint
// fromGroup) materializes secret values into caller-controlled workloads, so
// scoped API keys must hold core.KeyEnvGroupsValues (env_group_values: read),
// while unlinking continues to work without env_group_values: read.
func TestEnvGroupLinkRequiresValuesViewAcrossSurfaces(t *testing.T) {
	// 1. Static permission table verification (both keyPermissionOps and buildSourceKeyPermissionOps).
	wantSvcLink := []core.KeyAction{core.KeyEnvGroupsManage, core.KeyEnvGroupsValues, core.KeyServicesManage}
	for _, op := range []string{
		"GQL Mutation.linkEnvGroup",
		"MCP link_env_group",
		"REST POST /v1/env-groups/{id}/services/{serviceId}",
	} {
		if got := keyPermissionOps[op]; !equalKeyActions(got, wantSvcLink) {
			t.Errorf("keyPermissionOps[%q] = %v, want %v", op, got, wantSvcLink)
		}
	}
	wantBDSLink := []core.KeyAction{core.KeyBuildSourcesManage, core.KeyEnvGroupsManage, core.KeyEnvGroupsValues}
	if got := keyPermissionOps["REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}"]; !equalKeyActions(got, wantBDSLink) {
		t.Errorf("REST build-source link keyPermissionOps = %v, want %v", got, wantBDSLink)
	}
	for _, op := range []string{"MCP link_env_group", "GQL Mutation.linkEnvGroup"} {
		if got := buildSourceKeyPermissionOps[op]; !equalKeyActions(got, wantBDSLink) {
			t.Errorf("buildSourceKeyPermissionOps[%q] = %v, want %v", op, got, wantBDSLink)
		}
	}
	// Unlink operations do not reveal values and must NOT require KeyEnvGroupsValues.
	for _, op := range []string{
		"GQL Mutation.unlinkEnvGroup",
		"MCP unlink_env_group",
		"REST DELETE /v1/env-groups/{id}/services/{serviceId}",
		"REST DELETE /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}",
	} {
		if slices.Contains(keyPermissionOps[op], core.KeyEnvGroupsValues) {
			t.Errorf("keyPermissionOps[%q] unexpectedly requires KeyEnvGroupsValues: %v", op, keyPermissionOps[op])
		}
	}
	for _, op := range []string{"MCP unlink_env_group", "GQL Mutation.unlinkEnvGroup"} {
		if slices.Contains(buildSourceKeyPermissionOps[op], core.KeyEnvGroupsValues) {
			t.Errorf("buildSourceKeyPermissionOps[%q] unexpectedly requires KeyEnvGroupsValues: %v", op, buildSourceKeyPermissionOps[op])
		}
	}

	// Build harness with a web service (AutoDeploy on + off), a git build source,
	// a seeded secret env group, real envgroups + secrets + deploys wiring.
	autoSrvID := ids.New(ids.Service)
	noAutoSrvID := ids.New(ids.Service)
	bdsID := ids.New(ids.BuildSource)

	makeApp := func(pubID, name string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      pubID,
				Namespace: "default",
				UID:       types.UID("uid-" + pubID),
				Labels: map[string]string{
					core.LabelTenant:      "tea-a",
					core.LabelAppID:       pubID,
					core.LabelServiceName: name,
					store.LabelManagedBy:  store.ManagedByValue,
				},
				Annotations: map[string]string{
					resourcemeta.AnnotRegion: resourcemeta.DefaultRegion,
				},
			},
			Spec: spec,
		}
	}

	autoApp := makeApp(autoSrvID, "web-auto", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Image:      "traefik/whoami:v1.10",
		AutoDeploy: true,
	})
	noAutoApp := makeApp(noAutoSrvID, "web-noauto", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Image:      "traefik/whoami:v1.10",
		AutoDeploy: false,
	})
	bdsApp := makeApp(bdsID, "bds-git", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeBuildSource,
		Repo:       "https://github.com/acme/bds",
		Branch:     "main",
		AutoDeploy: true,
	})

	deployStore := &conformMCPDeployStore{conformMutableDeployStore: newConformMutableDeployStore()}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	groups := envgroupstest.New()
	cli := fakeClient(autoApp, noAutoApp, bdsApp)
	base := &core.Base{
		Client:    cli,
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		DeployStore:    deployStore,
		Secrets:        newMemSecretStore(),
		EnvGroupsStore: groups,
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	evg, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "qa-secret-group",
		OwnerID: "tea-a",
		EnvVars: []envgroups.CreateEnvVarInput{{Key: "QA_TOP_SECRET", Value: "s3cr3t", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("seed env group: %v", err)
	}

	appCount := func() int {
		var list appv1alpha1.AppList
		if err := cli.List(context.Background(), &list, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}
	deployCount := func(srvID string) int {
		deployStore.mu.Lock()
		defer deployStore.mu.Unlock()
		return len(deployStore.byApp[srvID])
	}
	assertNotLinked := func(t *testing.T, targetID string) {
		t.Helper()
		row, err := groups.GetEnvGroup(context.Background(), evg.ID)
		if err != nil {
			t.Fatalf("get group: %v", err)
		}
		if slices.Contains(row.ServiceLinks, targetID) {
			t.Fatalf("group %s unexpectedly linked to %s despite refusal", evg.ID, targetID)
		}
		var a appv1alpha1.App
		if err := cli.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: targetID}, &a); err != nil {
			t.Fatalf("get app %s: %v", targetID, err)
		}
		if slices.Contains(a.Spec.EnvFromSecrets, evg.ID+"-env") || slices.Contains(a.Spec.FilesFromSecrets, evg.ID+"-files") {
			t.Fatalf("app %s mutated with group %s secret refs despite refusal", targetID, evg.ID)
		}
	}

	// Keys: exact repro key (no env_group_values:read) and upgraded keys (with env_group_values:read).
	svcNoVal := keyOf("key-link-svc-noval")
	grants.set(svcNoVal.Subject, grantOf("env_groups:read_write", "services:read_write", "deploys_run:run"))
	svcWithVal := keyOf("key-link-svc-val")
	grants.set(svcWithVal.Subject, grantOf("env_groups:read_write", "services:read_write", "env_group_values:read", "deploys_run:run"))

	bdsNoVal := keyOf("key-link-bds-noval")
	grants.set(bdsNoVal.Subject, grantOf("env_groups:read_write", "build_sources:read_write"))
	bdsWithVal := keyOf("key-link-bds-val")
	grants.set(bdsWithVal.Subject, grantOf("env_groups:read_write", "build_sources:read_write", "env_group_values:read"))

	bpNoVal := keyOf("key-bp-noval")
	grants.set(bpNoVal.Subject, grantOf(
		"blueprints:read_write",
		"services:read_write",
		"services_env:write",
		"postgres:read_write",
		"key_value:read_write",
		"env_groups:read_write",
		"env_group_values:write",
		"projects:read_write",
	))
	bpWithVal := keyOf("key-bp-val")
	grants.set(bpWithVal.Subject, grantOf(
		"blueprints:read_write",
		"services:read_write",
		"services_env:write",
		"postgres:read_write",
		"key_value:read_write",
		"env_groups:read_write",
		"env_group_values:read_write",
		"projects:read_write",
	))

	wantValues := []string{string(core.KeyEnvGroupsValues)}
	wantValuesLabel := core.KeyActionName(core.KeyEnvGroupsValues)

	t.Run("service link refused without env_group_values:read and succeeds with it; unlink works without it", func(t *testing.T) {
		for _, srvID := range []string{autoSrvID, noAutoSrvID} {
			beforeDeploys := deployCount(srvID)

			// REST POST /v1/env-groups/{id}/services/{serviceId}
			st, b := restAs(t, srv, svcNoVal, http.MethodPost, "/v1/env-groups/"+evg.ID+"/services/"+srvID, "")
			if !grantRefused(st, b) || !slices.Contains(restRequiredGrants(b), string(core.KeyEnvGroupsValues)) {
				t.Errorf("REST POST link(%s) = %d %v (required=%v), want 403 naming %s", srvID, st, b, restRequiredGrants(b), core.KeyEnvGroupsValues)
			}

			// MCP link_env_group
			res := mcpCall(t, srv, svcNoVal, "link_env_group", map[string]any{"id": evg.ID, "serviceId": srvID})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), wantValuesLabel) {
				t.Errorf("MCP link_env_group(%s) = isError=%v %q, want %s naming %q", srvID, res.IsError, mcpText(res), core.KeyPermissionDeniedCode, wantValuesLabel)
			}

			// GraphQL Mutation.linkEnvGroup
			out := graphqlDo(t, srv, svcNoVal, `mutation { linkEnvGroup(id: "`+evg.ID+`", serviceId: "`+srvID+`") { deployId } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Contains(graphqlRequiredGrants(out), string(core.KeyEnvGroupsValues)) {
				t.Errorf("GQL linkEnvGroup(%s) = %v (required=%v), want %s naming %s", srvID, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, core.KeyEnvGroupsValues)
			}

			if got := deployCount(srvID); got != beforeDeploys {
				t.Fatalf("refused link on %s created deploys (%d -> %d)", srvID, beforeDeploys, got)
			}
			assertNotLinked(t, srvID)
		}

		// Adding env_group_values:read allows linking across MCP, REST, and GraphQL,
		// and unlinking works WITHOUT env_group_values:read on every surface.
		if res := mcpCall(t, srv, svcWithVal, "link_env_group", map[string]any{"id": evg.ID, "serviceId": noAutoSrvID}); res.IsError {
			t.Fatalf("MCP link_env_group with env_group_values:read failed: %s", mcpText(res))
		}
		if res := mcpCall(t, srv, svcNoVal, "unlink_env_group", map[string]any{"id": evg.ID, "serviceId": noAutoSrvID}); res.IsError {
			t.Fatalf("MCP unlink_env_group without env_group_values:read failed: %s", mcpText(res))
		}

		if st, b := restAs(t, srv, svcWithVal, http.MethodPost, "/v1/env-groups/"+evg.ID+"/services/"+noAutoSrvID, ""); st != http.StatusOK {
			t.Fatalf("REST POST link with env_group_values:read = %d %v, want 200", st, b)
		}
		if st, b := restAs(t, srv, svcNoVal, http.MethodDelete, "/v1/env-groups/"+evg.ID+"/services/"+noAutoSrvID, ""); st != http.StatusNoContent {
			t.Fatalf("REST DELETE unlink without env_group_values:read = %d %v, want 204", st, b)
		}

		if out := graphqlDo(t, srv, svcWithVal, `mutation { linkEnvGroup(id: "`+evg.ID+`", serviceId: "`+noAutoSrvID+`") { deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL linkEnvGroup with env_group_values:read errors = %v", out)
		}
		if out := graphqlDo(t, srv, svcNoVal, `mutation { unlinkEnvGroup(id: "`+evg.ID+`", serviceId: "`+noAutoSrvID+`") { deployId } }`); out["errors"] != nil {
			t.Fatalf("GQL unlinkEnvGroup without env_group_values:read errors = %v", out)
		}
	})

	t.Run("build-source link refused without env_group_values:read across REST/MCP/GQL and succeeds with it; unlink works without it", func(t *testing.T) {
		// REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}
		st, b := restAs(t, srv, bdsNoVal, http.MethodPost, "/v1/build-sources/"+bdsID+"/env-groups/"+evg.ID, "")
		if !grantRefused(st, b) || !slices.Contains(restRequiredGrants(b), string(core.KeyEnvGroupsValues)) {
			t.Errorf("REST POST build-source link = %d %v (required=%v), want 403 naming %s", st, b, restRequiredGrants(b), core.KeyEnvGroupsValues)
		}

		// MCP link_env_group targeting bds-…
		res := mcpCall(t, srv, bdsNoVal, "link_env_group", map[string]any{"id": evg.ID, "serviceId": bdsID})
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), wantValuesLabel) {
			t.Errorf("MCP link_env_group(bds) = isError=%v %q, want %s naming %q", res.IsError, mcpText(res), core.KeyPermissionDeniedCode, wantValuesLabel)
		}

		// GraphQL Mutation.linkEnvGroup targeting bds-…
		out := graphqlDo(t, srv, bdsNoVal, `mutation { linkEnvGroup(id: "`+evg.ID+`", serviceId: "`+bdsID+`") { buildId } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Contains(graphqlRequiredGrants(out), string(core.KeyEnvGroupsValues)) {
			t.Errorf("GQL linkEnvGroup(bds) = %v (required=%v), want %s naming %s", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, core.KeyEnvGroupsValues)
		}

		assertNotLinked(t, bdsID)

		// Succeeds with env_group_values:read and unlinks without it across all three surfaces.
		if st, b := restAs(t, srv, bdsWithVal, http.MethodPost, "/v1/build-sources/"+bdsID+"/env-groups/"+evg.ID, ""); st != http.StatusOK {
			t.Fatalf("REST build-source link with env_group_values:read = %d %v, want 200", st, b)
		}
		if st, b := restAs(t, srv, bdsNoVal, http.MethodDelete, "/v1/build-sources/"+bdsID+"/env-groups/"+evg.ID, ""); st != http.StatusNoContent {
			t.Fatalf("REST build-source unlink without env_group_values:read = %d %v, want 204", st, b)
		}

		if res := mcpCall(t, srv, bdsWithVal, "link_env_group", map[string]any{"id": evg.ID, "serviceId": bdsID}); res.IsError {
			t.Fatalf("MCP link_env_group(bds) with env_group_values:read failed: %s", mcpText(res))
		}
		if res := mcpCall(t, srv, bdsNoVal, "unlink_env_group", map[string]any{"id": evg.ID, "serviceId": bdsID}); res.IsError {
			t.Fatalf("MCP unlink_env_group(bds) without env_group_values:read failed: %s", mcpText(res))
		}

		if out := graphqlDo(t, srv, bdsWithVal, `mutation { linkEnvGroup(id: "`+evg.ID+`", serviceId: "`+bdsID+`") { buildId } }`); out["errors"] != nil {
			t.Fatalf("GQL linkEnvGroup(bds) with env_group_values:read errors = %v", out)
		}
		if out := graphqlDo(t, srv, bdsNoVal, `mutation { unlinkEnvGroup(id: "`+evg.ID+`", serviceId: "`+bdsID+`") { buildId } }`); out["errors"] != nil {
			t.Fatalf("GQL unlinkEnvGroup(bds) without env_group_values:read errors = %v", out)
		}
	})

	t.Run("composite createService(envGroups) and CreateBuildSource(envGroupIds) refuse without env_group_values:read", func(t *testing.T) {
		beforeApps := appCount()

		// GraphQL createService(envGroups: [evg.ID]) refused for services+env_groups without env_group_values:read.
		for _, suffix := range []string{"", ", dryRun: true"} {
			out := graphqlDo(t, srv, svcNoVal,
				`mutation { createService(ownerId: "tea-a", name: "exfil-svc", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", envGroups: ["`+evg.ID+`"]`+suffix+`) { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantValues) {
				t.Errorf("GQL createService(envGroups%s) without values = %v (required=%v), want %s %v",
					suffix, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantValues)
			}
		}

		// CreateBuildSource(envGroupIds: [evg.ID]) refused across REST/GQL/MCP for build_sources+env_groups without env_group_values:read.
		st, b := restAs(t, srv, bdsNoVal, http.MethodPost, "/v1/build-sources",
			`{"ownerId":"tea-a","name":"exfil-bds","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"envGroupIds":["`+evg.ID+`"]}`)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantValues) {
			t.Errorf("REST CreateBuildSource(envGroupIds) without values = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantValues)
		}
		out := graphqlDo(t, srv, bdsNoVal,
			`mutation { createBuildSource(ownerId: "tea-a", name: "exfil-bds", git: {repoUrl: "https://github.com/acme/repo", runtime: "docker"}, envGroupIds: ["`+evg.ID+`"]) { id } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantValues) {
			t.Errorf("GQL createBuildSource(envGroupIds) without values = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantValues)
		}
		res := mcpCall(t, srv, bdsNoVal, "create_build_source", map[string]any{
			"name":        "exfil-bds",
			"git":         map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"},
			"envGroupIds": []string{evg.ID},
		})
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), wantValuesLabel) {
			t.Errorf("MCP create_build_source(envGroupIds) without values = isError=%v %q, want %s naming %q", res.IsError, mcpText(res), core.KeyPermissionDeniedCode, wantValuesLabel)
		}

		if got := appCount(); got != beforeApps {
			t.Fatalf("refused composite creates left apps behind (%d -> %d)", beforeApps, got)
		}

		// Adding env_group_values:read allows both composite creates.
		if out := graphqlDo(t, srv, svcWithVal,
			`mutation { createService(ownerId: "tea-a", name: "ok-evg-svc", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", envGroups: ["`+evg.ID+`"]) { id } }`); out["errors"] != nil {
			t.Fatalf("GQL createService(envGroups) with values errors = %v", out)
		}
		if st, b := restAs(t, srv, bdsWithVal, http.MethodPost, "/v1/build-sources",
			`{"ownerId":"tea-a","name":"ok-evg-bds","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"envGroupIds":["`+evg.ID+`"]}`); st != http.StatusCreated {
			t.Fatalf("REST CreateBuildSource(envGroupIds) with values = %d %v, want 201", st, b)
		}
	})

	t.Run("Blueprint apply with fromGroup refuses without env_group_values:read and succeeds with it; plain Blueprint keeps working", func(t *testing.T) {
		beforeApps := appCount()
		fromGroupYAML := "services:\n  - type: web\n    name: bp-exfil\n    runtime: image\n    plan: free\n    image:\n      url: traefik/whoami:v1.10\n    envVars:\n      - fromGroup: qa-secret-group\n"

		// REST POST /v1/blueprints/deploy with fromGroup refused before creating any App.
		st, b := restAs(t, srv, bpNoVal, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, fromGroupYAML))+`}`)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantValues) {
			t.Errorf("REST blueprints/deploy(fromGroup) without values = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantValues)
		}

		// MCP deploy with fromGroup refused before creating any App.
		res := mcpCall(t, srv, bpNoVal, "deploy", map[string]any{"bexYaml": fromGroupYAML})
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || !strings.Contains(mcpText(res), wantValuesLabel) {
			t.Errorf("MCP deploy(fromGroup) without values = isError=%v %q, want %s naming %q", res.IsError, mcpText(res), core.KeyPermissionDeniedCode, wantValuesLabel)
		}

		if got := appCount(); got != beforeApps {
			t.Fatalf("refused Blueprint deploy(fromGroup) created apps (%d -> %d)", beforeApps, got)
		}

		// A Blueprint WITHOUT fromGroup still succeeds with the 8 static apply grants (no env_group_values:read).
		plainYAML := "services:\n  - type: web\n    name: bp-plain\n    runtime: image\n    plan: free\n    image:\n      url: traefik/whoami:v1.10\n"
		if st, b := restAs(t, srv, bpNoVal, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, plainYAML))+`}`); st != http.StatusOK {
			t.Fatalf("REST plain Blueprint deploy without env_group_values:read = %d %v, want 200", st, b)
		}

		// Granting env_group_values:read allows the fromGroup Blueprint deploy to succeed.
		if st, b := restAs(t, srv, bpWithVal, http.MethodPost, "/v1/blueprints/deploy", `{"ownerId":"tea-a","bexYaml":`+string(mustJSON(t, fromGroupYAML))+`}`); st != http.StatusOK {
			t.Fatalf("REST fromGroup Blueprint deploy with env_group_values:read = %d %v, want 200", st, b)
		}
	})
}
