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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type roleMapChecker struct {
	// allowed maps subject -> relation -> true for workspace ws.
	ws      string
	allowed map[string]map[string]bool
}

func (c *roleMapChecker) Check(_ context.Context, subject, relation, object string) (bool, error) {
	if object != core.WorkspaceObject(c.ws) {
		return false, nil
	}
	return c.allowed[subject][relation], nil
}

func (c *roleMapChecker) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return c.Check(ctx, subject, relation, object)
}

// TestProjectAndEnvironmentDeleteSafetyAcrossSurfacesPG verifies w2/m811 end
// to end across real Postgres and composed REST, GraphQL, and MCP servers:
//  1. A non-Admin Developer targeting an ACL-bearing environment (or project
//     containing one) gets 403 FORBIDDEN with a denied can_manage audit row
//     ahead of 409 LAST_ENVIRONMENT, ENVIRONMENT_NOT_EMPTY, PROJECT_NOT_EMPTY,
//     and default_sandbox_group_not_deletable (w31/488, w31/493).
//  2. A projects:read_write-only scoped API key is refused 403
//     api_key_permission_denied before deleting any child resource on cascading
//     GraphQL/MCP deleteEnvironment and deleteProject, while empty deletes
//     succeed (w31/059).
//  3. REST DELETE /v1/projects/{id} returns 409 when direct project services,
//     direct Postgres datastores, or project-scoped build sources remain, and
//     cascading delete_project refuses external build-source links upfront and
//     deletes project-only build sources without widening them to workspace
//     scope (w31/309).
func TestProjectAndEnvironmentDeleteSafetyAcrossSurfacesPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "delete-safety-"+ids.New(ids.Workspace), store.PlanPro, "admin-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	if err := st.AddMember(ctx, "dev-1", owner.ID, "developer"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddMember(ctx, "key-prj-only", owner.ID, "admin"); err != nil {
		t.Fatal(err)
	}

	// Project 1: single protected environment holding a service and default sandbox group.
	protectedPrj, err := st.CreateProject(ctx, owner.ID, "protected-prj")
	if err != nil {
		t.Fatal(err)
	}
	protectedEnv, err := st.CreateEnvironment(ctx, protectedPrj.ID, owner.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetEnvironmentACL(ctx, protectedEnv.ID, "protected", false, nil); err != nil {
		t.Fatal(err)
	}
	protectedEnvPublic := ids.EnvironmentPublicID(protectedEnv.ID)
	protectedSvcRow, err := st.CreateApp(ctx, store.App{
		TenantID: owner.ID, Name: "prot-web", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetEnvironmentServices(ctx, protectedEnv.ID, protectedPrj.ID, owner.ID, []string{protectedSvcRow.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSandboxGroup(ctx, owner.ID, "default-sbx", store.SandboxGroupRegion, protectedEnv.ID, 10, 10); err != nil {
		t.Fatal(err)
	}

	// Project 2: two unprotected environments (occupied + sibling) for scoped API-key cascade tests.
	cascadePrj, err := st.CreateProject(ctx, owner.ID, "cascade-prj")
	if err != nil {
		t.Fatal(err)
	}
	cascadeEnv, err := st.CreateEnvironment(ctx, cascadePrj.ID, owner.ID, "staging")
	if err != nil {
		t.Fatal(err)
	}
	cascadeEnvPublic := ids.EnvironmentPublicID(cascadeEnv.ID)
	emptyEnv, err := st.CreateEnvironment(ctx, cascadePrj.ID, owner.ID, "empty-sibling")
	if err != nil {
		t.Fatal(err)
	}
	emptyEnvPublic := ids.EnvironmentPublicID(emptyEnv.ID)
	cascadeSvcRow, err := st.CreateApp(ctx, store.App{
		TenantID: owner.ID, Name: "cascade-web", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetEnvironmentServices(ctx, cascadeEnv.ID, cascadePrj.ID, owner.ID, []string{cascadeSvcRow.ID}, nil); err != nil {
		t.Fatal(err)
	}

	// Project 3: project with direct service, direct Postgres, and project-scoped build source (w31/309).
	directPrj, err := st.CreateProject(ctx, owner.ID, "direct-prj")
	if err != nil {
		t.Fatal(err)
	}
	directSvcRow, err := st.CreateApp(ctx, store.App{
		TenantID: owner.ID, Name: "direct-web", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	directEnv, err := st.CreateEnvironment(ctx, directPrj.ID, owner.ID, "stage")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetEnvironmentServices(ctx, directEnv.ID, directPrj.ID, owner.ID, []string{directSvcRow.ID}, nil); err != nil {
		t.Fatal(err)
	}
	// Remove from environment so directSvcRow stays attached directly to directPrj without an environment.
	if _, err := st.Pool.Exec(ctx, `UPDATE apps SET environment_id = NULL WHERE id = $1`, directSvcRow.ID); err != nil {
		t.Fatal(err)
	}
	bdsID := ids.New(ids.BuildSource)
	bdsRow, err := st.CreateApp(ctx, store.App{
		ID: bdsID, TenantID: owner.ID, Name: bdsID, DisplayName: "direct-bds", Type: store.TypeBuildSource,
		Image: "docker.io/traefik/whoami:latest", ScopeProjectID: directPrj.ID, Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	externalSvcRow, err := st.CreateApp(ctx, store.App{
		TenantID: owner.ID, Name: "external-linked", Image: "nginx:1", Type: "web_service", Branch: "main",
		Port: 80, Replicas: 1, Tier: "starter", BuildSourceID: bdsRow.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Empty project for scoped API-key empty delete control.
	emptyPrj, err := st.CreateProject(ctx, owner.ID, "empty-prj")
	if err != nil {
		t.Fatal(err)
	}

	// Build K8s fake objects for Apps + Postgres + KeyValue.
	makeApp := func(row store.App) *appv1alpha1.App {
		app, _, _ := metadataResources(owner.ID)
		app.Name = row.ID
		app.Labels[store.LabelManagedBy], app.Labels[core.LabelAppID] = store.ManagedByValue, row.ID
		app.Labels[core.LabelServiceName] = row.Name
		if row.Type == store.TypeBuildSource {
			app.Spec.Type = store.TypeBuildSource
		}
		if row.ProjectID != "" {
			app.Labels[core.LabelProject] = row.ProjectID
		}
		if row.EnvironmentID != "" {
			app.Labels[core.LabelEnvironment] = row.EnvironmentID
		}
		return app
	}
	_, cascadeDB, cascadeKV := metadataResources(owner.ID)
	cascadeDB.Name = ids.New(ids.Postgres)
	cascadeDB.Labels[core.LabelProject] = cascadePrj.ID
	cascadeDB.Labels[core.LabelEnvironment] = cascadeEnv.ID
	cascadeKV.Name = ids.New(ids.KeyValue)
	cascadeKV.Labels[core.LabelProject] = cascadePrj.ID
	cascadeKV.Labels[core.LabelEnvironment] = cascadeEnv.ID

	_, directDB, _ := metadataResources(owner.ID)
	directDB.Name = ids.New(ids.Postgres)
	directDB.Labels[core.LabelProject] = directPrj.ID

	cl := fakeClient(
		makeApp(protectedSvcRow),
		makeApp(cascadeSvcRow),
		makeApp(directSvcRow),
		makeApp(bdsRow),
		makeApp(externalSvcRow),
		cascadeDB,
		cascadeKV,
		directDB,
	)

	allPerms := map[string]bool{
		core.RelCanView: true, core.RelCanOperate: true, core.RelCanCreate: true, core.RelCanManage: true,
	}
	devPerms := map[string]bool{
		core.RelCanView: true, core.RelCanOperate: true, core.RelCanCreate: true,
	}
	base := serverBase(t, st)
	base.Client = cl
	base.Authz = &roleMapChecker{
		ws: owner.ID,
		allowed: map[string]map[string]bool{
			"user:admin-1":      allPerms,
			"user:dev-1":        devPerms,
			"user:key-prj-only": allPerms,
		},
	}
	base.KeyGrants = staticKeyGrants{
		"key-prj-only": core.KeyGrantFromEntries([]string{"projects:read_write"}),
	}
	auditSink := &memAuditSink{}
	base.Audit = auditSink

	_, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st,
		AppPlacements: st, EnvGroupsStore: st, SandboxGroups: st, Secrets: newMemSecretStore(),
	})

	adminID := core.Identity{Subject: "admin-1", Method: core.MethodSession}
	devID := core.Identity{Subject: "dev-1", Method: core.MethodSession}
	prjOnlyKeyID := core.Identity{Subject: "key-prj-only", ClientID: "key-prj-only", Method: core.MethodOAuth2}

	restCall := func(id core.Identity, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil).WithContext(core.WithIdentity(context.Background(), id))
		rec := httptest.NewRecorder()
		srv.restHandler().ServeHTTP(rec, req)
		return rec
	}

	devMCP := mcpSessionIdentity(t, srv, devID)
	keyMCP := mcpSessionIdentity(t, srv, prjOnlyKeyID)
	adminMCP := mcpSessionIdentity(t, srv, adminID)

	assertDeniedCanManageAudit := func(label string) {
		t.Helper()
		var denied, allowed int
		for _, ev := range auditSink.events {
			switch ev.Outcome {
			case core.AuditDenied:
				if ev.Relation == core.RelCanManage {
					denied++
				}
			case core.AuditAllowed:
				allowed++
			}
		}
		if denied != 1 || allowed != 0 {
			t.Fatalf("%s audit = %+v, want 1 denied can_manage and 0 allowed", label, auditSink.events)
		}
		auditSink.events = nil
	}

	// --- 1. w31/488 & w31/493: Developer receives 403 ahead of 409 across REST, GraphQL, MCP ---
	auditSink.events = nil
	if rec := restCall(devID, http.MethodDelete, "/v1/environments/"+protectedEnvPublic); rec.Code != http.StatusForbidden {
		t.Fatalf("Developer REST DELETE sole protected env = %d %s, want 403", rec.Code, rec.Body.String())
	}
	assertDeniedCanManageAudit("REST DELETE sole protected env")

	if rec := restCall(devID, http.MethodDelete, "/v1/projects/"+protectedPrj.ID); rec.Code != http.StatusForbidden {
		t.Fatalf("Developer REST DELETE occupied protected project = %d %s, want 403", rec.Code, rec.Body.String())
	}
	assertDeniedCanManageAudit("REST DELETE occupied protected project")

	if out := graphqlDo(t, srv, devID, fmt.Sprintf(`mutation { deleteEnvironment(id:%q) }`, protectedEnvPublic)); graphqlCode(out) != "FORBIDDEN" {
		t.Fatalf("Developer GraphQL deleteEnvironment = %v, want FORBIDDEN", out)
	}
	assertDeniedCanManageAudit("GraphQL deleteEnvironment sole protected env")

	if out := graphqlDo(t, srv, devID, fmt.Sprintf(`mutation { deleteProject(id:%q) }`, protectedPrj.ID)); graphqlCode(out) != "FORBIDDEN" {
		t.Fatalf("Developer GraphQL deleteProject = %v, want FORBIDDEN", out)
	}
	assertDeniedCanManageAudit("GraphQL deleteProject protected project")

	for _, tc := range []struct {
		tool, id string
	}{
		{"delete_environment", protectedEnvPublic},
		{"delete_project", protectedPrj.ID},
	} {
		res, err := devMCP.CallTool(context.Background(), &mcp.CallToolParams{
			Name: tc.tool, Arguments: map[string]any{"id": tc.id},
		})
		if err != nil || !res.IsError {
			t.Fatalf("Developer MCP %s = %+v, %v; want error", tc.tool, res, err)
		}
		if txt, _ := res.Content[0].(*mcp.TextContent); txt == nil || !strings.Contains(txt.Text, "FORBIDDEN") {
			t.Fatalf("Developer MCP %s = %+v, want FORBIDDEN", tc.tool, res.Content[0])
		}
		assertDeniedCanManageAudit("MCP " + tc.tool)
	}

	// Admin still receives Render's 409 precedence on the same protected targets.
	if rec := restCall(adminID, http.MethodDelete, "/v1/environments/"+protectedEnvPublic); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "project contains only this environment") {
		t.Fatalf("Admin REST DELETE sole protected env = %d %s, want 409 LAST_ENVIRONMENT", rec.Code, rec.Body.String())
	}
	if rec := restCall(adminID, http.MethodDelete, "/v1/projects/"+protectedPrj.ID); rec.Code != http.StatusConflict {
		t.Fatalf("Admin REST DELETE occupied protected project = %d %s, want 409 PROJECT_NOT_EMPTY", rec.Code, rec.Body.String())
	}

	// w1/316: an environment holding a service answers Render's sentence on both
	// routes, naming that environment and not its empty sibling.
	for _, path := range []string{"/v1/environments/" + cascadeEnvPublic, "/v1/projects/" + cascadePrj.ID} {
		if rec := restCall(adminID, http.MethodDelete, path); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"cannot delete environment that contains resources: `+cascadeEnvPublic+`"`) {
			t.Fatalf("Admin REST DELETE %s = %d %s, want Render's 409 naming %s", path, rec.Code, rec.Body.String(), cascadeEnvPublic)
		}
	}

	// --- 2. w31/059: projects:read_write-only API key blocked on occupied cascade, allowed on empty ---
	for _, tc := range []struct {
		name, query string
	}{
		{"GraphQL deleteEnvironment occupied", fmt.Sprintf(`mutation { deleteEnvironment(id:%q) }`, cascadeEnvPublic)},
		{"GraphQL deleteProject occupied", fmt.Sprintf(`mutation { deleteProject(id:%q) }`, cascadePrj.ID)},
	} {
		out := graphqlDo(t, srv, prjOnlyKeyID, tc.query)
		if got := graphqlCode(out); got != core.KeyPermissionDeniedCode {
			t.Fatalf("%s = %v (code %q), want %s", tc.name, out, got, core.KeyPermissionDeniedCode)
		}
	}
	for _, tc := range []struct {
		tool, id string
	}{
		{"delete_environment", cascadeEnvPublic},
		{"delete_project", cascadePrj.ID},
	} {
		res, err := keyMCP.CallTool(context.Background(), &mcp.CallToolParams{
			Name: tc.tool, Arguments: map[string]any{"id": tc.id},
		})
		if err != nil || !res.IsError {
			t.Fatalf("scoped key MCP %s = %+v, %v; want error", tc.tool, res, err)
		}
		if txt, _ := res.Content[0].(*mcp.TextContent); txt == nil || !strings.Contains(txt.Text, core.KeyPermissionDeniedCode) {
			t.Fatalf("scoped key MCP %s = %+v, want %s", tc.tool, res.Content[0], core.KeyPermissionDeniedCode)
		}
	}
	// All child resources in cascadePrj must remain untouched after every refusal.
	if _, err := st.GetApp(ctx, cascadeSvcRow.ID); err != nil {
		t.Fatalf("refused scoped key cascade deleted service: %v", err)
	}
	if _, err := st.GetEnvironment(ctx, cascadeEnv.ID); err != nil {
		t.Fatalf("refused scoped key cascade deleted environment: %v", err)
	}
	if _, err := st.GetProject(ctx, cascadePrj.ID); err != nil {
		t.Fatalf("refused scoped key cascade deleted project: %v", err)
	}

	// Empty environment and empty project delete STILL succeed with projects:read_write alone.
	if res, err := keyMCP.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "delete_environment", Arguments: map[string]any{"id": emptyEnvPublic},
	}); err != nil || res.IsError {
		t.Fatalf("scoped key MCP delete_environment(empty) = %+v, %v; want success", res, err)
	}
	if res, err := keyMCP.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "delete_project", Arguments: map[string]any{"id": emptyPrj.ID},
	}); err != nil || res.IsError {
		t.Fatalf("scoped key MCP delete_project(empty) = %+v, %v; want success", res, err)
	}

	// --- 3. w31/309: direct project members & project-scoped build sources ---
	// REST DELETE /v1/projects/{directPrj} refuses 409 while direct service, direct DB, or build source remain.
	if rec := restCall(adminID, http.MethodDelete, "/v1/projects/"+directPrj.ID); rec.Code != http.StatusConflict {
		t.Fatalf("REST DELETE project with direct members + build source = %d %s, want 409", rec.Code, rec.Body.String())
	}
	// Remove direct service and direct DB so ONLY the project-scoped build source remains; REST still refuses 409.
	if _, err := st.Pool.Exec(ctx, `UPDATE apps SET project_id = NULL WHERE id = $1`, directSvcRow.ID); err != nil {
		t.Fatal(err)
	}
	directDB.Labels[core.LabelProject] = ""
	if err := cl.Update(ctx, directDB); err != nil {
		t.Fatal(err)
	}
	if rec := restCall(adminID, http.MethodDelete, "/v1/projects/"+directPrj.ID); rec.Code != http.StatusConflict {
		t.Fatalf("REST DELETE project with only scoped build source = %d %s, want 409", rec.Code, rec.Body.String())
	}
	if got, err := st.GetApp(ctx, bdsRow.ID); err != nil || got.ScopeProjectID != directPrj.ID {
		t.Fatalf("REST refusal altered build source scope = (%+v, %v)", got, err)
	}

	// MCP delete_project refuses upfront with BUILD_SOURCE_LINKED because externalSvcRow links bdsRow.
	res, err := adminMCP.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "delete_project", Arguments: map[string]any{"id": directPrj.ID},
	})
	if err != nil || !res.IsError {
		t.Fatalf("MCP delete_project with externally linked build source = %+v, %v; want error", res, err)
	}
	if txt, _ := res.Content[0].(*mcp.TextContent); txt == nil || !strings.Contains(txt.Text, "BUILD_SOURCE_LINKED") {
		t.Fatalf("MCP delete_project = %+v, want BUILD_SOURCE_LINKED", res.Content[0])
	}
	if _, err := st.GetProject(ctx, directPrj.ID); err != nil {
		t.Fatalf("refused MCP delete_project deleted project: %v", err)
	}

	// Unlink the external service, then MCP delete_project cleanly deletes BOTH the build source and the project.
	if _, err := st.Pool.Exec(ctx, `UPDATE apps SET build_source_id = NULL WHERE id = $1`, externalSvcRow.ID); err != nil {
		t.Fatal(err)
	}
	if res, err := adminMCP.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "delete_project", Arguments: map[string]any{"id": directPrj.ID},
	}); err != nil || res.IsError {
		t.Fatalf("MCP delete_project after unlinking external service = %+v, %v; want success", res, err)
	}
	if _, err := st.GetApp(ctx, bdsRow.ID); err == nil {
		t.Fatalf("project-scoped build source survived cascading project delete (must not widen to workspace scope)")
	}
	if _, err := st.GetProject(ctx, directPrj.ID); err == nil {
		t.Fatalf("project survived cascading delete")
	}
}
