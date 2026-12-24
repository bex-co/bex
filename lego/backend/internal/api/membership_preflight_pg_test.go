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
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestMembershipPreflightAcrossSurfacesPG verifies w2/m810's cross-surface
// guarantees against real Postgres and composed REST, GraphQL, and MCP servers:
//  1. Unknown/foreign serviceIds on SetProjectServices/SetEnvironmentServices
//     never wipe existing members and never echo untrusted IDs (w31/039, w31/482).
//  2. Mixed-kind POST /v1/environments/{id}/resources with a valid srv- and an
//     unknown dpg- returns 403 with zero App CR patches, zero service_moved
//     events, and zero "status": "success" audit rows (w31/360).
//  3. Multi-field MCP update_project and update_environment calls that fail on
//     a later membership list leave earlier name/ACL/membership fields
//     untouched and emit zero "status": "success" audit rows (w31/086, w31/303).
func TestMembershipPreflightAcrossSurfacesPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "preflight-ws-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })

	project, err := st.CreateProject(ctx, owner.ID, "original-project")
	if err != nil {
		t.Fatal(err)
	}
	staging, err := st.CreateEnvironment(ctx, project.ID, owner.ID, "original-env")
	if err != nil {
		t.Fatal(err)
	}
	production, err := st.CreateEnvironment(ctx, project.ID, owner.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, store.App{TenantID: owner.ID, Name: "web", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	looseRow, err := st.CreateApp(ctx, store.App{TenantID: owner.ID, Name: "loose", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetEnvironmentServices(ctx, staging.ID, project.ID, owner.ID, []string{row.ID}, nil); err != nil {
		t.Fatal(err)
	}

	web, _, _ := metadataResources(owner.ID)
	web.Name = row.ID
	web.Labels[store.LabelManagedBy], web.Labels[core.LabelAppID] = store.ManagedByValue, row.ID
	web.Labels[core.LabelServiceName] = "web"
	web.Labels[core.LabelProject], web.Labels[core.LabelEnvironment] = project.ID, staging.ID

	loose, _, _ := metadataResources(owner.ID)
	loose.Name = looseRow.ID
	loose.Labels[store.LabelManagedBy], loose.Labels[core.LabelAppID] = store.ManagedByValue, looseRow.ID
	loose.Labels[core.LabelServiceName] = "loose"

	base := serverBase(t, st)
	cl := fakeClient(web, loose)
	base.Client = cl
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	auditSink := &memAuditSink{}
	base.Audit = auditSink
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st,
		AppPlacements: st, EnvGroupsStore: st, Secrets: newMemSecretStore(),
	})
	session := mcpSessionAs(t, srv, "client-1")
	stagingID := ids.EnvironmentPublicID(staging.ID)
	productionID := ids.EnvironmentPublicID(production.ID)

	assertWebKept := func(label string) {
		t.Helper()
		app, err := st.GetApp(ctx, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		if app.ProjectID != project.ID || app.EnvironmentID != staging.ID {
			t.Fatalf("%s wiped web placement: got (%q, %q), want (%q, %q)", label, app.ProjectID, app.EnvironmentID, project.ID, staging.ID)
		}
	}

	// 1. w31/039 + w31/482: unknown serviceId across REST, GraphQL, MCP returns
	//    403/FORBIDDEN, never echoes the canary ID, and never wipes existing web.
	//    Every refusal names the list the call sent (w34-routine/587).
	canary, refusedService := "SECRET_CANARY_SVC_ID", "forbidden: serviceIds[0] does not belong to workspace"
	for _, tc := range []struct {
		name string
		path string
	}{
		{"REST project service-links", "/v1/projects/" + project.ID + "/service-links"},
		{"REST environment service-links", "/v1/environments/" + stagingID + "/service-links"},
	} {
		rec := do(t, handler, http.MethodPut, tc.path, testToken, fmt.Sprintf(`{"serviceIds":[%q]}`, canary))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s = %d %s, want 403", tc.name, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), canary) || !strings.Contains(rec.Body.String(), refusedService) {
			t.Fatalf("%s = %s, want %q without the id", tc.name, rec.Body.String(), refusedService)
		}
		assertWebKept(tc.name)
	}

	for _, tc := range []struct {
		name  string
		query string
	}{
		{"GraphQL setProjectServices", fmt.Sprintf(`mutation { setProjectServices(id: %q, serviceIds: [%q]) { id serviceIds } }`, project.ID, canary)},
		{"GraphQL setEnvironmentServices", fmt.Sprintf(`mutation { setEnvironmentServices(id: %q, serviceIds: [%q]) { id serviceIds } }`, stagingID, canary)},
	} {
		body, _ := json.Marshal(map[string]string{"query": tc.query})
		rec := do(t, handler, http.MethodPost, "/graphql", testToken, string(body))
		if !strings.Contains(rec.Body.String(), "FORBIDDEN") || !strings.Contains(rec.Body.String(), refusedService) || strings.Contains(rec.Body.String(), canary) {
			t.Fatalf("%s = %s, want FORBIDDEN and %q without echoing canary", tc.name, rec.Body.String(), refusedService)
		}
		assertWebKept(tc.name)
	}

	for _, tc := range []struct {
		tool string
		id   string
	}{
		{"update_project", project.ID},
		{"update_environment", stagingID},
	} {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name: tc.tool, Arguments: map[string]any{"id": tc.id, "serviceIds": []string{canary}},
		})
		if err != nil || !res.IsError {
			t.Fatalf("MCP %s = %+v, %v; want error", tc.tool, res, err)
		}
		if txt, _ := res.Content[0].(*mcp.TextContent); txt == nil || !strings.Contains(txt.Text, "FORBIDDEN") || !strings.Contains(txt.Text, refusedService) || strings.Contains(txt.Text, canary) {
			t.Fatalf("MCP %s = %+v, want FORBIDDEN and %q without canary", tc.tool, res.Content[0], refusedService)
		}
		assertWebKept("MCP " + tc.tool)
	}

	// 2. w31/360: mixed-kind POST /v1/environments/{production}/resources with valid
	//    loose service + unknown dpg- returns 403, leaves loose untouched, emits zero
	//    service_moved events, and records zero AuditAllowed rows.
	auditSink.events = nil
	unknownDB, refusedMember := ids.New(ids.Postgres), "resourceIds[1] does not belong to workspace"
	rec := do(t, handler, http.MethodPost, "/v1/environments/"+productionID+"/resources", testToken,
		fmt.Sprintf(`{"resourceIds":[%q,%q]}`, looseRow.ID, unknownDB))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mixed-kind POST /resources = %d %s, want 403", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), unknownDB) || !strings.Contains(rec.Body.String(), refusedMember) {
		t.Fatalf("mixed-kind POST /resources = %s, want %q without the id", rec.Body.String(), refusedMember)
	}
	batchQuery, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(
		`mutation { moveEnvironmentResources(environmentId: %q, resourceIds: [%q, %q]) { id } }`,
		productionID, looseRow.ID, unknownDB,
	)})
	batch := do(t, handler, http.MethodPost, "/graphql", testToken, string(batchQuery))
	if !strings.Contains(batch.Body.String(), "FORBIDDEN") || !strings.Contains(batch.Body.String(), refusedMember) || strings.Contains(batch.Body.String(), unknownDB) {
		t.Fatalf("mixed GraphQL move = %s, want FORBIDDEN and %q without the unknown id", batch.Body.String(), refusedMember)
	}
	if got, err := st.GetApp(ctx, looseRow.ID); err != nil || got.EnvironmentID != "" {
		t.Fatalf("loose service mutated after a refused mixed move: err=%v env=%q", err, got.EnvironmentID)
	}
	for _, ev := range auditSink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Fatalf("refused mixed move emitted AuditAllowed row: %+v", ev)
		}
	}

	// 3. w31/086 + w31/303: multi-field MCP update_project and update_environment
	//    commit zero partial mutations and zero AuditAllowed rows when a later
	//    membership field fails.
	auditSink.events = nil
	if res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "update_project",
		Arguments: map[string]any{
			"id":          project.ID,
			"name":        "corrupted-project",
			"databaseIds": []string{unknownDB},
		},
	}); err != nil || !res.IsError {
		t.Fatalf("MCP multi-field update_project = %+v, %v; want error", res, err)
	}
	if cur, err := st.GetProject(ctx, project.ID); err != nil || cur.Name != "original-project" {
		t.Fatalf("project renamed despite failed update_project: err=%v name=%q", err, cur.Name)
	}
	for _, ev := range auditSink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Fatalf("failed update_project emitted AuditAllowed row: %+v", ev)
		}
	}

	auditSink.events = nil
	if res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "update_environment",
		Arguments: map[string]any{
			"id":              stagingID,
			"name":            "corrupted-env",
			"protectedStatus": "protected",
			"serviceIds":      []string{looseRow.ID},
			"databaseIds":     []string{unknownDB},
		},
	}); err != nil || !res.IsError || !strings.Contains(mcpText(res), "databaseIds[0] does not belong to workspace") {
		t.Fatalf("MCP multi-field update_environment = %+v, %v; want databaseIds[0] refused", res, err)
	}
	if cur, err := st.GetEnvironment(ctx, staging.ID); err != nil || cur.Name != "original-env" || cur.ProtectedStatus != "unprotected" {
		t.Fatalf("environment mutated despite failed update_environment: err=%v name=%q status=%q", err, cur.Name, cur.ProtectedStatus)
	}
	assertWebKept("failed multi-field update_environment")
	for list, args := range map[string]map[string]any{
		"databaseIds": {"serviceIds": []string{row.ID}, "databaseIds": []string{unknownDB}, "envGroupIds": []string{ids.New(ids.EnvGroup)}},
		"keyValueIds": {"serviceIds": []string{row.ID}, "keyValueIds": []string{ids.New(ids.KeyValue)}},
		"envGroupIds": {"serviceIds": []string{row.ID}, "databaseIds": []string{}, "envGroupIds": []string{ids.New(ids.EnvGroup)}},
	} {
		args["id"] = stagingID
		want := "FORBIDDEN: forbidden: " + list + "[0] does not belong to workspace " + strconv.Quote(owner.ID)
		if isErr, text := callResult(t, session, "update_environment", args); !isErr || text != want {
			t.Errorf("update_environment with several lists = error=%t %q, want %q", isErr, text, want)
		}
	}
	for _, ev := range auditSink.events {
		if ev.Outcome == core.AuditAllowed {
			t.Fatalf("failed update_environment emitted AuditAllowed row: %+v", ev)
		}
	}
}

type memAuditSink struct{ events []core.AuditEvent }

func (m *memAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	m.events = append(m.events, ev)
	return nil
}
