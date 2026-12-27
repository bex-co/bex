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
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestSandboxGroupPlacementThroughTheComposedAPIPG (w22/m412): a sandbox group
// is placed in a project environment through the composed server, whose wiring
// hands the sandbox feature the same resolver every other resource kind uses.
// REST (through Render's request gate), GraphQL and MCP create it in an
// environment of the workspace and read it back; another workspace's
// environment is the not-found of an id that does not exist; a Developer is
// refused a protected environment and an Admin is not; an official Render
// client's create, which names no environment, is unchanged.
func TestSandboxGroupPlacementThroughTheComposedAPIPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	workspace := func(owner string) store.Tenant {
		t.Helper()
		tenant, err := st.CreateWorkspace(ctx, "sbgroup-env-"+ids.New(ids.Workspace), store.PlanHobby, owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		return tenant
	}
	mine, theirs := workspace("client-1"), workspace("client-2")
	environment := func(tenant store.Tenant, name, protectedStatus string) string {
		t.Helper()
		project, err := st.CreateProject(ctx, tenant.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		e, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetEnvironmentACL(ctx, e.ID, protectedStatus, false, e.IPAllowList); err != nil {
			t.Fatal(err)
		}
		return ids.EnvironmentPublicID(e.ID)
	}
	staging, prod := environment(mine, "staging", "unprotected"), environment(mine, "production", "protected")
	foreign := environment(theirs, "theirs", "unprotected")

	// Stub OpenSandbox upstream that serves live sandboxes and records deletes
	// so cascading environment/project deletes verify sandbox termination (w22/044).
	var (
		sbxMu         sync.Mutex
		liveSandboxes = map[string]bool{}
		terminated    []string
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sbxMu.Lock()
		defer sbxMu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sandboxes":
			items := make([]map[string]any, 0, len(liveSandboxes))
			for id := range liveSandboxes {
				items = append(items, map[string]any{
					"id": id, "status": map[string]any{"state": "Running"},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/sandboxes/"):
			id := strings.TrimPrefix(r.URL.Path, "/sandboxes/")
			delete(liveSandboxes, id)
			terminated = append(terminated, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	role := &placementRoleChecker{}
	base := serverBase(t, st)
	base.Client = fakeClient()
	base.Authz = role
	base.KeyCreators = coretest.KeyCreators{"client-1": "identity-1"} // the export class asks who a key acts for
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st,
		SandboxClient: sandbox.NewClient(upstream.URL), SandboxGroups: st,
		SandboxKeys: staticSandboxKeyProvider("test-opensandbox-key"),
	})
	session := mcpSessionAs(t, srv, "client-1")

	// Each surface creates a group in the staging environment and answers its
	// public evm- id; REST goes through Render's request gate, which widens the
	// create body for the field.
	rest := decodeObject(t, do(t, handler, http.MethodPost, "/v1/sandbox-groups", testToken,
		fmt.Sprintf(`{"ownerId":%q,"name":"rest","environmentId":%q}`, mine.ID, staging)).Body.Bytes())
	if rest["environmentId"] != staging {
		t.Fatalf("REST create = %v, want environmentId %s", rest, staging)
	}
	gqlGroup := gql(t, handler, fmt.Sprintf(`mutation { createSandboxGroup(name: "graphql", ownerId: %q, environmentId: %q) { id environmentId } }`, mine.ID, staging))["createSandboxGroup"].(map[string]any)
	if gqlGroup["environmentId"] != staging {
		t.Fatalf("GraphQL create = %v, want environmentId %s", gqlGroup, staging)
	}
	mcpGroup := callTool[map[string]any](t, session, "create_sandbox_group", map[string]any{"name": "mcp", "workspaceId": mine.ID, "environmentId": staging})
	if mcpGroup["environmentId"] != staging {
		t.Fatalf("MCP create = %v, want environmentId %s", mcpGroup, staging)
	}

	// Reads echo it on every surface.
	restID, gqlID, mcpID := rest["id"].(string), gqlGroup["id"].(string), mcpGroup["id"].(string)
	got := decodeObject(t, do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+restID, testToken, "").Body.Bytes())
	if got["environmentId"] != staging {
		t.Fatalf("REST get = %v, want environmentId %s", got, staging)
	}
	read := gql(t, handler, fmt.Sprintf(`{ sandboxGroup(id: %q) { environmentId } sandboxGroups { id environmentId } }`, gqlID))
	if read["sandboxGroup"].(map[string]any)["environmentId"] != staging {
		t.Fatalf("GraphQL get = %v, want environmentId %s", read, staging)
	}
	if listed := callTool[map[string]any](t, session, "get_sandbox_group", map[string]any{"id": mcpID}); listed["environmentId"] != staging {
		t.Fatalf("MCP get = %v, want environmentId %s", listed, staging)
	}

	// An official Render client's create names no environment: unchanged.
	plain := decodeObject(t, do(t, handler, http.MethodPost, "/v1/sandbox-groups", testToken,
		fmt.Sprintf(`{"ownerId":%q,"name":"plain","region":"oregon"}`, mine.ID)).Body.Bytes())
	if v, present := plain["environmentId"]; !present || v != nil {
		t.Fatalf("a create with no environment = %v, want an explicit null environmentId", plain)
	}

	// Another workspace's environment is not found, as an unknown id is, on
	// every surface, and no group is written.
	before := len(mustGroups(t, st, mine.ID))
	notFound := codedRefusal{status: http.StatusNotFound, code: core.NotFoundCode}
	unknown := ids.EnvironmentPublicID("env-" + "aaaaaaaaaaaaaaaaaaaa")
	for _, env := range []string{foreign, unknown} {
		notFound.onRenderREST(t, handler, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"nope","environmentId":%q}`, mine.ID, env))
		notFound.onGraphQL(t, handler, fmt.Sprintf(`mutation { createSandboxGroup(name: "nope", ownerId: %q, environmentId: %q) { id } }`, mine.ID, env))
		notFound.onMCP(t, session, "create_sandbox_group", map[string]any{"name": "nope", "workspaceId": mine.ID, "environmentId": env})
	}

	// A protected environment needs an Admin on every surface.
	refused := codedRefusal{status: http.StatusForbidden, code: core.ProtectedPlacementCode, params: map[string]any{"environmentId": prod}}
	refused.onRenderREST(t, handler, http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"prod","environmentId":%q}`, mine.ID, prod))
	refused.onGraphQL(t, handler, fmt.Sprintf(`mutation { createSandboxGroup(name: "prod", ownerId: %q, environmentId: %q) { id } }`, mine.ID, prod))
	refused.onMCP(t, session, "create_sandbox_group", map[string]any{"name": "prod", "workspaceId": mine.ID, "environmentId": prod})
	if after := len(mustGroups(t, st, mine.ID)); after != before {
		t.Fatalf("the refused creates left %d groups, want none", after-before)
	}
	role.admin = true
	admin := decodeObject(t, do(t, handler, http.MethodPost, "/v1/sandbox-groups", testToken,
		fmt.Sprintf(`{"ownerId":%q,"name":"prod","environmentId":%q}`, mine.ID, prod)).Body.Bytes())
	if admin["environmentId"] != prod {
		t.Fatalf("an Admin's create = %v, want environmentId %s", admin, prod)
	}

	// A sibling lets staging go: a project's only environment cannot be
	// deleted (w1/181). Staging holds the workspace's default group (rest, made so below) plus non-default groups (gql, mcp):
	// - GraphQL and MCP cascading deletes refuse with 409 default_sandbox_group_not_deletable
	//   before deleting anything (w22/030).
	// - REST DELETE /v1/environments/{id} and /v1/projects/{id} count sandbox groups
	//   as occupying resources and refuse with 409 ENVIRONMENT_NOT_EMPTY / PROJECT_NOT_EMPTY (w22/044).
	// A group created in an environment is never the default, and neither
	// adding the default to one (round 14, w2/m1156) nor making a group in one
	// the default (w6/299) is allowed: rest is made the default in the store,
	// as an older placement has it.
	for _, q := range []string{
		`UPDATE sandbox_groups SET is_default = false WHERE workspace_id = $1 AND id <> $2`,
		`UPDATE sandbox_groups SET is_default = true WHERE workspace_id = $1 AND id = $2`,
	} {
		if _, err := st.Pool.Exec(ctx, q, mine.ID, restID); err != nil {
			t.Fatal(err)
		}
	}
	stagingRow, err := st.GetEnvironment(ctx, ids.EnvironmentStorageID(staging))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateEnvironment(ctx, stagingRow.ProjectID, mine.ID, "sibling"); err != nil {
		t.Fatal(err)
	}
	containsDefault := func(kind, id string) codedRefusal {
		return codedRefusal{status: http.StatusConflict, code: core.DefaultSandboxGroupNotDeletableCode,
			msg: fmt.Sprintf("This %s contains the default sandbox group. Make another group the default first.", kind), params: map[string]any{"id": id}}
	}
	envRefusal, projectRefusal := containsDefault("environment", staging), containsDefault("project", stagingRow.ProjectID)
	envOccupied := codedRefusal{
		status: http.StatusConflict,
		code:   "ENVIRONMENT_NOT_EMPTY",
		msg:    "cannot delete environment that contains resources: " + staging,
		params: map[string]any{"id": staging},
	}
	projectOccupied := func(projectID, environmentID string) codedRefusal {
		return codedRefusal{
			status: http.StatusConflict,
			code:   "PROJECT_NOT_EMPTY",
			msg:    "cannot delete environment that contains resources: " + environmentID,
			params: map[string]any{"id": projectID},
		}
	}
	envOccupied.onRenderREST(t, handler, http.MethodDelete, "/v1/environments/"+staging, "")
	envRefusal.onGraphQL(t, handler, fmt.Sprintf(`mutation { deleteEnvironment(id: %q) }`, staging))
	envRefusal.onMCP(t, session, "delete_environment", map[string]any{"id": staging})
	projectOccupied(stagingRow.ProjectID, staging).onRenderREST(t, handler, http.MethodDelete, "/v1/projects/"+stagingRow.ProjectID, "")
	projectRefusal.onGraphQL(t, handler, fmt.Sprintf(`mutation { deleteProject(id: %q) }`, stagingRow.ProjectID))
	projectRefusal.onMCP(t, session, "delete_project", map[string]any{"id": stagingRow.ProjectID})
	if got := decodeObject(t, do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+restID, testToken, "").Body.Bytes()); got["environmentId"] != staging || got["isDefault"] != true {
		t.Fatalf("the default group after the refusals = %v, want it still the default in %s", got, staging)
	}
	if got := decodeObject(t, do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+gqlID, testToken, "").Body.Bytes()); got["environmentId"] != staging {
		t.Fatalf("non-default sibling group after refused delete = %v, want it still in %s", got, staging)
	}

	// Move the default to `plain` (outside every project). Bind one running
	// sandbox to `restID` (in staging) and create a non-default group in
	// `sibling` (the remaining environment of staging's project) with another
	// running sandbox for the project-delete cascade check.
	siblingEnv, err := st.CreateEnvironment(ctx, stagingRow.ProjectID, mine.ID, "sibling-project-cascade")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetDefaultSandboxGroup(ctx, mine.ID, plain["id"].(string)); err != nil {
		t.Fatal(err)
	}
	siblingGroup := decodeObject(t, do(t, handler, http.MethodPost, "/v1/sandbox-groups", testToken,
		fmt.Sprintf(`{"ownerId":%q,"name":"sibling-group","environmentId":%q}`, mine.ID, ids.EnvironmentPublicID(siblingEnv.ID))).Body.Bytes())
	siblingGroupID := siblingGroup["id"].(string)
	stageSbxID, projSbxID := "sbx-stage000000000000000", "sbx-proj0000000000000000"
	lease := time.Now().Add(time.Hour)
	for _, bind := range []struct{ sbx, group string }{{stageSbxID, restID}, {projSbxID, siblingGroupID}} {
		if err := st.WithSandboxAdmission(ctx, mine.ID, func(a store.SandboxAdmission) error {
			return a.Bind(ctx, bind.sbx, bind.group, lease)
		}); err != nil {
			t.Fatal(err)
		}
	}
	sbxMu.Lock()
	liveSandboxes[stageSbxID] = true
	liveSandboxes[projSbxID] = true
	sbxMu.Unlock()

	// REST DELETE /v1/environments/{staging} still refuses 409 ENVIRONMENT_NOT_EMPTY
	// when only non-default sandbox groups remain, leaving groups and sandboxes intact (w22/044).
	envOccupied.onRenderREST(t, handler, http.MethodDelete, "/v1/environments/"+staging, "")
	projectOccupied(stagingRow.ProjectID, staging).onRenderREST(t, handler, http.MethodDelete, "/v1/projects/"+stagingRow.ProjectID, "")
	if got := decodeObject(t, do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+restID, testToken, "").Body.Bytes()); got["environmentId"] != staging {
		t.Fatalf("REST occupied refusal mutated non-default group = %v, want still in %s", got, staging)
	}
	sbxMu.Lock()
	if len(terminated) != 0 {
		t.Fatalf("REST occupied refusal terminated sandboxes: %v", terminated)
	}
	sbxMu.Unlock()

	// GraphQL deleteEnvironment cascades to delete staging's non-default sandbox
	// groups (404) and terminates their running sandboxes, matching Render (w22/044).
	if out := gql(t, handler, fmt.Sprintf(`mutation { deleteEnvironment(id: %q) }`, staging)); out["deleteEnvironment"] != staging {
		t.Fatalf("GraphQL deleteEnvironment = %v, want %s", out, staging)
	}
	for _, goneID := range []string{restID, gqlID, mcpID} {
		if res := do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+goneID, testToken, ""); res.Code != http.StatusNotFound {
			t.Fatalf("GET deleted group %s after deleteEnvironment = %d %s, want 404", goneID, res.Code, res.Body)
		}
	}
	sbxMu.Lock()
	if !slices.Equal(terminated, []string{stageSbxID}) {
		t.Fatalf("terminated after deleteEnvironment = %v, want [%s]", terminated, stageSbxID)
	}
	sbxMu.Unlock()

	// Project cascade (MCP delete_project on staging's project, which now holds
	// only siblingGroupID in siblingEnv): REST refuses 409 PROJECT_NOT_EMPTY
	// while the non-default group is present, and MCP delete_project deletes
	// siblingGroupID and terminates its running sandbox, leaving the ungrouped
	// default group intact.
	projectOccupied(stagingRow.ProjectID, ids.EnvironmentPublicID(siblingEnv.ID)).onRenderREST(t, handler, http.MethodDelete, "/v1/projects/"+stagingRow.ProjectID, "")
	callTool[map[string]any](t, session, "delete_project", map[string]any{"id": stagingRow.ProjectID})
	if res := do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+siblingGroupID, testToken, ""); res.Code != http.StatusNotFound {
		t.Fatalf("GET deleted group %s after delete_project = %d %s, want 404", siblingGroupID, res.Code, res.Body)
	}
	sbxMu.Lock()
	if !slices.Equal(terminated, []string{stageSbxID, projSbxID}) {
		t.Fatalf("terminated after delete_project = %v, want [%s %s]", terminated, stageSbxID, projSbxID)
	}
	sbxMu.Unlock()
	if got := decodeObject(t, do(t, handler, http.MethodGet, "/v1/sandbox-groups/"+plain["id"].(string), testToken, "").Body.Bytes()); got["isDefault"] != true {
		t.Fatalf("ungrouped default group after cascades = %v, want it untouched", got)
	}
}

type staticSandboxKeyProvider string

func (k staticSandboxKeyProvider) WorkspaceKey(context.Context, string) (string, error) {
	return string(k), nil
}

func (k staticSandboxKeyProvider) SandboxKeyLookup(context.Context, string) (string, bool, error) {
	return string(k), true, nil
}

func mustGroups(t *testing.T, st *store.PGStore, workspace string) []store.SandboxGroup {
	t.Helper()
	groups, err := st.SandboxGroups(context.Background(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	return groups
}
