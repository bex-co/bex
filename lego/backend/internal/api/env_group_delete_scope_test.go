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
	"encoding/json"
	"fmt"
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

type envGroupDeleteScopeHarness struct {
	srv         *Server
	grants      *grantStore
	groups      *envgroupstest.Groups
	deployStore *conformMCPDeployStore
	cli         client.Client
	autoSrvID   string
	noAutoSrvID string
	bdsID       string
	queuedDepID string
}

func newEnvGroupDeleteScopeHarness(t *testing.T) *envGroupDeleteScopeHarness {
	t.Helper()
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
			},
			Spec: spec,
		}
	}

	autoApp := makeApp(autoSrvID, "web-auto", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Repo:       "https://github.com/acme/web-auto",
		Branch:     "main",
		AutoDeploy: true,
	})
	noAutoApp := makeApp(noAutoSrvID, "web-noauto", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeWebService,
		Repo:       "https://github.com/acme/web-noauto",
		Branch:     "main",
		AutoDeploy: false,
	})
	bdsApp := makeApp(bdsID, "bds-git", appv1alpha1.AppSpec{
		Type:       appv1alpha1.TypeBuildSource,
		Repo:       "https://github.com/acme/bds",
		Branch:     "main",
		AutoDeploy: true,
	})

	deployStore := &conformMCPDeployStore{
		conformMutableDeployStore: newConformMutableDeployStore(),
	}
	queuedDepID := ids.New(ids.Deploy)
	deployStore.byApp[autoSrvID] = []store.Deploy{
		{
			ID:     queuedDepID,
			AppID:  autoSrvID,
			Image:  "registry.local/acme/web-auto:queued",
			Status: store.DeployQueued,
		},
		{
			ID:     ids.New(ids.Deploy),
			AppID:  autoSrvID,
			Image:  "registry.local/acme/web-auto:live",
			Status: store.DeployLive,
		},
	}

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

	return &envGroupDeleteScopeHarness{
		srv:         srv,
		grants:      grants,
		groups:      groups,
		deployStore: deployStore,
		cli:         cli,
		autoSrvID:   autoSrvID,
		noAutoSrvID: noAutoSrvID,
		bdsID:       bdsID,
		queuedDepID: queuedDepID,
	}
}

func (h *envGroupDeleteScopeHarness) seedGroup(t *testing.T, name string, linkIDs ...string) string {
	t.Helper()
	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	g, err := h.srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    name,
		OwnerID: "tea-a",
		EnvVars: []envgroups.CreateEnvVarInput{{Key: "SECRET", Value: "val", ValueSet: true}},
	})
	if err != nil {
		t.Fatalf("seed group %s: %v", name, err)
	}
	for _, lid := range linkIDs {
		linkCtx := seedCtx
		if k, ok := ids.KindOf(lid); ok && k == ids.BuildSource {
			linkCtx = core.WithBuildSources(seedCtx)
		}
		if _, err := h.srv.EnvGroups.LinkService(linkCtx, g.ID, lid, envgroups.DeployModeNoDeploy); err != nil {
			t.Fatalf("seed link %s -> %s: %v", g.ID, lid, err)
		}
	}
	return g.ID
}

func (h *envGroupDeleteScopeHarness) deployCount(srvID string) int {
	h.deployStore.mu.Lock()
	defer h.deployStore.mu.Unlock()
	return len(h.deployStore.byApp[srvID])
}

func (h *envGroupDeleteScopeHarness) assertQueuedDeployUntouched(t *testing.T) {
	t.Helper()
	h.deployStore.mu.Lock()
	defer h.deployStore.mu.Unlock()
	for _, d := range h.deployStore.byApp[h.autoSrvID] {
		if d.ID == h.queuedDepID {
			if d.Status != store.DeployQueued {
				t.Fatalf("queued deploy %s status changed to %s (cancelReason=%q)", d.ID, d.Status, d.CancelReason)
			}
			return
		}
	}
	t.Fatalf("queued deploy %s missing", h.queuedDepID)
}

func (h *envGroupDeleteScopeHarness) assertGroupIntact(t *testing.T, gid string, wantLinks []string) {
	t.Helper()
	row, err := h.groups.GetEnvGroup(context.Background(), gid)
	if err != nil {
		t.Fatalf("env group %s should remain intact after refusal, got err=%v", gid, err)
	}
	if !slices.Equal(row.ServiceLinks, wantLinks) {
		t.Fatalf("env group %s ServiceLinks = %v, want %v", gid, row.ServiceLinks, wantLinks)
	}
}

func (h *envGroupDeleteScopeHarness) assertGroupGone(t *testing.T, gid string) {
	t.Helper()
	if _, err := h.groups.GetEnvGroup(context.Background(), gid); err == nil {
		t.Fatalf("env group %s still exists after permitted delete", gid)
	}
}

// TestDeleteEnvGroupScopedKeyGrantsAcrossSurfaces pins w34-routine/080 across
// REST (DELETE /v1/env-groups/{id}), GraphQL (Mutation.deleteEnvGroup), MCP
// (delete_env_group), and GraphQL envGroupActions:
//   - An env_groups:read_write-only key can still delete an unlinked env group.
//   - Deleting a group linked to a service refuses 403 api_key_permission_denied
//     naming the missing grants (services.manage, plus deploys.run when the
//     linked service would roll out) before deleting the group row or touching
//     linked services or deploys.
//   - Deleting a group linked to a build source requires buildsources.manage.
//   - Granting the required permissions succeeds across all three surfaces, and
//     All keys and human sessions remain unaffected.
func TestDeleteEnvGroupScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	wantStatic := []core.KeyAction{core.KeyEnvGroupsManage}
	for _, op := range []string{
		"REST DELETE /v1/env-groups/{id}",
		"GQL Mutation.deleteEnvGroup",
		"MCP delete_env_group",
	} {
		if got := keyPermissionOps[op]; !equalKeyActions(got, wantStatic) {
			t.Errorf("%s: keyPermissionOps = %v, want %v", op, got, wantStatic)
		}
	}

	h := newEnvGroupDeleteScopeHarness(t)

	evgOnly := keyOf("key-del-evg-only")
	h.grants.set(evgOnly.Subject, grantOf("env_groups:read_write"))
	evgSvc := keyOf("key-del-evg-svc")
	h.grants.set(evgSvc.Subject, grantOf("env_groups:read_write", "services:read_write"))
	evgSvcDep := keyOf("key-del-evg-svc-dep")
	h.grants.set(evgSvcDep.Subject, grantOf("env_groups:read_write", "services:read_write", "deploys_run:run"))
	evgBDS := keyOf("key-del-evg-bds")
	h.grants.set(evgBDS.Subject, grantOf("env_groups:read_write", "build_sources:read_write"))
	allKey := keyOf("key-del-all")
	h.grants.set(allKey.Subject, core.AllKeyGrant())
	human := core.Identity{Subject: "alice-human", Method: core.MethodSession}

	deleteREST := func(t *testing.T, id core.Identity, gid string) (int, map[string]any) {
		t.Helper()
		return restAs(t, h.srv, id, http.MethodDelete, "/v1/env-groups/"+gid, "")
	}
	deleteGQL := func(t *testing.T, id core.Identity, gid string) map[string]any {
		t.Helper()
		return graphqlDo(t, h.srv, id, `mutation { deleteEnvGroup(id: "`+gid+`") }`)
	}
	deleteMCP := func(t *testing.T, id core.Identity, gid string) (bool, string) {
		t.Helper()
		res := mcpCall(t, h.srv, id, "delete_env_group", map[string]any{"id": gid})
		return res.IsError, mcpText(res)
	}

	assertRefusedAllSurfaces := func(t *testing.T, key core.Identity, gid string, wantLinks []string, wantRequired []string, wantMCPTexts ...string) {
		t.Helper()
		deploysBefore := h.deployCount(h.autoSrvID)

		st, body := deleteREST(t, key, gid)
		if !grantRefused(st, body) || !slices.Equal(restRequiredGrants(body), wantRequired) {
			t.Errorf("REST DELETE %s = %d %v (required=%v), want 403 %v", gid, st, body, restRequiredGrants(body), wantRequired)
		}

		out := deleteGQL(t, key, gid)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantRequired) {
			t.Errorf("GQL deleteEnvGroup(%s) = %v (required=%v), want %s %v", gid, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantRequired)
		}

		isErr, text := deleteMCP(t, key, gid)
		if !isErr || !strings.Contains(text, core.KeyPermissionDeniedCode) {
			t.Errorf("MCP delete_env_group(%s) = isError=%v %q, want %s", gid, isErr, text, core.KeyPermissionDeniedCode)
		}
		for _, sub := range wantMCPTexts {
			if !strings.Contains(text, sub) {
				t.Errorf("MCP delete_env_group(%s) text %q missing %q", gid, text, sub)
			}
		}

		h.assertGroupIntact(t, gid, wantLinks)
		if after := h.deployCount(h.autoSrvID); after != deploysBefore {
			t.Fatalf("autoSrv deploy count grew %d -> %d despite delete refusal", deploysBefore, after)
		}
		h.assertQueuedDeployUntouched(t)
	}

	t.Run("unlinked group deletes with env_groups:read_write across all surfaces", func(t *testing.T) {
		gREST := h.seedGroup(t, "unlinked-rest")
		if st, body := deleteREST(t, evgOnly, gREST); st != http.StatusNoContent {
			t.Fatalf("REST unlinked delete = %d %v, want 204", st, body)
		}
		h.assertGroupGone(t, gREST)

		gGQL := h.seedGroup(t, "unlinked-gql")
		if out := deleteGQL(t, evgOnly, gGQL); out["errors"] != nil {
			t.Fatalf("GQL unlinked delete errors = %v", out)
		}
		h.assertGroupGone(t, gGQL)

		gMCP := h.seedGroup(t, "unlinked-mcp")
		if isErr, text := deleteMCP(t, evgOnly, gMCP); isErr {
			t.Fatalf("MCP unlinked delete isError: %s", text)
		}
		h.assertGroupGone(t, gMCP)
	})

	t.Run("linked auto-deploy-off service refuses env_groups-only and succeeds with services:read_write", func(t *testing.T) {
		gID := h.seedGroup(t, "linked-noauto-deny", h.noAutoSrvID)
		assertRefusedAllSurfaces(t, evgOnly, gID, []string{h.noAutoSrvID}, []string{"services.manage"}, "Create, update, and delete services")

		// Succeeds across all three surfaces with env_groups + services (no deploys_run needed).
		if st, body := deleteREST(t, evgSvc, gID); st != http.StatusNoContent {
			t.Fatalf("REST noauto delete with services:read_write = %d %v, want 204", st, body)
		}
		h.assertGroupGone(t, gID)

		gGQL := h.seedGroup(t, "linked-noauto-gql", h.noAutoSrvID)
		if out := deleteGQL(t, evgSvc, gGQL); out["errors"] != nil {
			t.Fatalf("GQL noauto delete with services:read_write errors = %v", out)
		}
		h.assertGroupGone(t, gGQL)

		gMCP := h.seedGroup(t, "linked-noauto-mcp", h.noAutoSrvID)
		if isErr, text := deleteMCP(t, evgSvc, gMCP); isErr {
			t.Fatalf("MCP noauto delete with services:read_write isError: %s", text)
		}
		h.assertGroupGone(t, gMCP)
	})

	t.Run("linked auto-deploy-on service refuses without services.manage and deploys.run, succeeds with both", func(t *testing.T) {
		gID := h.seedGroup(t, "linked-auto-deny", h.autoSrvID)

		// env_groups:read_write alone is refused naming both services.manage and deploys.run.
		assertRefusedAllSurfaces(t, evgOnly, gID, []string{h.autoSrvID},
			[]string{"deploys.run", "services.manage"},
			"Create, update, and delete services", "Trigger and cancel deploys")

		// env_groups + services without deploys_run is refused naming deploys.run (no deploy triggered).
		assertRefusedAllSurfaces(t, evgSvc, gID, []string{h.autoSrvID},
			[]string{"deploys.run"},
			"Trigger and cancel deploys")

		// GraphQL envGroupActions agrees with DeleteEnvGroup's refusal.
		queryDeleteOutcome := func(key core.Identity) core.ActionDecision {
			out := graphqlDo(t, h.srv, key, fmt.Sprintf(`{envGroupActions(id:%q,ownerId:"tea-a"){action outcome reason}}`, gID))
			if out["errors"] != nil {
				t.Fatalf("envGroupActions errors: %v", out["errors"])
			}
			data, _ := out["data"].(map[string]any)
			raw, _ := json.Marshal(data["envGroupActions"])
			var rows []core.ActionDecision
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatalf("unmarshal envGroupActions: %v", err)
			}
			for _, r := range rows {
				if r.Action == core.ActionDelete {
					return r
				}
			}
			t.Fatalf("envGroupActions missing delete row: %+v", rows)
			return core.ActionDecision{}
		}
		if d := queryDeleteOutcome(evgOnly); d.Outcome != core.DecisionDenied || d.Reason != core.ReasonInsufficientPermission {
			t.Errorf("envGroupActions(evgOnly) delete = %+v, want denied/insufficient_permission", d)
		}
		if d := queryDeleteOutcome(evgSvc); d.Outcome != core.DecisionDenied || d.Reason != core.ReasonInsufficientPermission {
			t.Errorf("envGroupActions(evgSvc) delete = %+v, want denied/insufficient_permission", d)
		}
		if d := queryDeleteOutcome(evgSvcDep); d.Outcome != core.DecisionAllowed {
			t.Errorf("envGroupActions(evgSvcDep) delete = %+v, want allowed", d)
		}

		// Succeeds with env_groups + services + deploys_run across REST, GraphQL, and MCP.
		before := h.deployCount(h.autoSrvID)
		if st, body := deleteREST(t, evgSvcDep, gID); st != http.StatusNoContent {
			t.Fatalf("REST auto delete with full grants = %d %v, want 204", st, body)
		}
		h.assertGroupGone(t, gID)
		if after := h.deployCount(h.autoSrvID); after <= before {
			t.Errorf("expected REST auto delete to open rollout deploy, count stayed %d", after)
		}

		gGQL := h.seedGroup(t, "linked-auto-gql", h.autoSrvID)
		if out := deleteGQL(t, evgSvcDep, gGQL); out["errors"] != nil {
			t.Fatalf("GQL auto delete with full grants errors = %v", out)
		}
		h.assertGroupGone(t, gGQL)

		gMCP := h.seedGroup(t, "linked-auto-mcp", h.autoSrvID)
		if isErr, text := deleteMCP(t, evgSvcDep, gMCP); isErr {
			t.Fatalf("MCP auto delete with full grants isError: %s", text)
		}
		h.assertGroupGone(t, gMCP)
	})

	t.Run("linked build source requires buildsources.manage across all surfaces", func(t *testing.T) {
		gID := h.seedGroup(t, "linked-bds-deny", h.bdsID)

		assertRefusedAllSurfaces(t, evgOnly, gID, []string{h.bdsID}, []string{"buildsources.manage"}, "Create, update, and delete build sources")
		assertRefusedAllSurfaces(t, evgSvcDep, gID, []string{h.bdsID}, []string{"buildsources.manage"}, "Create, update, and delete build sources")

		// Succeeds with env_groups + build_sources (no services or deploys_run needed).
		if st, body := deleteREST(t, evgBDS, gID); st != http.StatusNoContent {
			t.Fatalf("REST bds delete with build_sources:read_write = %d %v, want 204", st, body)
		}
		h.assertGroupGone(t, gID)

		gGQL := h.seedGroup(t, "linked-bds-gql", h.bdsID)
		if out := deleteGQL(t, evgBDS, gGQL); out["errors"] != nil {
			t.Fatalf("GQL bds delete with build_sources:read_write errors = %v", out)
		}
		h.assertGroupGone(t, gGQL)

		gMCP := h.seedGroup(t, "linked-bds-mcp", h.bdsID)
		if isErr, text := deleteMCP(t, evgBDS, gMCP); isErr {
			t.Fatalf("MCP bds delete with build_sources:read_write isError: %s", text)
		}
		h.assertGroupGone(t, gMCP)
	})

	t.Run("All key and human session remain unaffected", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			id   core.Identity
		}{
			{"all-key", allKey},
			{"human", human},
		} {
			gID := h.seedGroup(t, "linked-"+tc.name, h.autoSrvID, h.bdsID)
			if isErr, text := deleteMCP(t, tc.id, gID); isErr {
				t.Fatalf("%s MCP delete_env_group isError: %s", tc.name, text)
			}
			h.assertGroupGone(t, gID)
		}
	})
}
