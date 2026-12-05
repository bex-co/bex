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
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/191: Render's server keeps an environment's env group and the services
// it links together, and its dashboard matches each refusal by the server's
// words. Over the composed transports against real SQL, neither a service the
// group links nor the group leaves the environment, wherever it is going and
// on every surface that moves it: REST with a 400 (Render's documented
// refusal on its environment-resources writes, whose body carries no code),
// GraphQL with the code in its extensions, MCP with the code ahead of the
// words. Moving both in one request is refused too, and nothing moves. Once
// the link is gone, both move.
func TestLinkedServiceAndEnvGroupStayInTheirEnvironmentPG(t *testing.T) {
	const serviceWords = "cannot move service out of environment with linked env groups"
	const groupWords = "cannot move env group out of environment with linked services"
	ctx, _, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "linked-moves-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	project, err := st.CreateProject(ctx, owner.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	staging, err := st.CreateEnvironment(ctx, project.ID, owner.ID, "staging")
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
	if _, err := st.ChangeEnvironmentServices(ctx, staging.ID, project.ID, owner.ID, []string{row.ID}, true, nil); err != nil {
		t.Fatal(err)
	}
	web, _, _ := metadataResources(owner.ID)
	web.Name = row.ID
	web.Labels[store.LabelManagedBy], web.Labels[core.LabelAppID] = store.ManagedByValue, row.ID
	web.Labels[core.LabelServiceName] = "web"
	web.Labels[core.LabelProject], web.Labels[core.LabelEnvironment] = project.ID, staging.ID
	now := time.Now().UTC()
	group, err := st.InsertEnvGroup(ctx, store.EnvGroup{ID: ids.New(ids.EnvGroup), TenantID: owner.ID, Name: "cfg",
		EnvironmentID: staging.ID, ServiceLinks: []string{row.ID}, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}

	base := serverBase(t, st)
	base.Client = fakeClient(web)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	handler, srv := serverWith(t, base, Deps{WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st,
		AppPlacements: st, EnvGroupsStore: st, Secrets: newMemSecretStore()})
	session := mcpSessionAs(t, srv, "client-1")
	stagingID, productionID := ids.EnvironmentPublicID(staging.ID), ids.EnvironmentPublicID(production.ID)

	rest := func(method, path, body, words string) {
		t.Helper()
		rec := do(t, handler, method, path, testToken, body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), words) {
			t.Fatalf("%s %s = %d %s, want 400 with %q", method, path, rec.Code, rec.Body.String(), words)
		}
	}
	graphQL := func(mutation, code, words string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"query": "mutation { " + mutation + " }"})
		rec := do(t, handler, http.MethodPost, "/graphql", testToken, string(body))
		var out struct {
			Errors []struct {
				Message    string         `json:"message"`
				Extensions map[string]any `json:"extensions"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Errors) != 1 ||
			out.Errors[0].Extensions["code"] != code || out.Errors[0].Message != words {
			t.Fatalf("GraphQL %s = %s, want one %s error", mutation, rec.Body.String(), code)
		}
	}
	tool := func(name string, args map[string]any, code, words string) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !res.IsError || len(res.Content) == 0 {
			t.Fatalf("MCP %s = %+v, %v; want a tool error", name, res, err)
		}
		if text, _ := res.Content[0].(*mcp.TextContent); text == nil || !strings.HasPrefix(text.Text, code+": ") || !strings.Contains(text.Text, words) {
			t.Fatalf("MCP %s error = %+v, want %s with %q", name, res.Content[0], code, words)
		}
	}
	placed := func(wantService, wantGroup string) {
		t.Helper()
		svc := decodeObject(t, do(t, handler, http.MethodGet, "/v1/services/"+row.ID, testToken, "").Body.Bytes())
		if svc["environmentId"] != wantService {
			t.Fatalf("web is in %v, want %s", svc["environmentId"], wantService)
		}
		g := decodeObject(t, do(t, handler, http.MethodGet, "/v1/env-groups/"+group.ID, testToken, "").Body.Bytes())
		if g["environmentId"] != wantGroup {
			t.Fatalf("cfg is in %v, want %s", g["environmentId"], wantGroup)
		}
	}

	// The service.
	rest(http.MethodPost, "/v1/environments/"+productionID+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, row.ID), serviceWords)
	rest(http.MethodDelete, "/v1/environments/"+stagingID+"/resources?resourceIds="+row.ID, "", serviceWords)
	graphQL(fmt.Sprintf(`setEnvironmentServices(id: %q, serviceIds: [%q]) { id }`, productionID, row.ID), core.CodeServiceMoveLinkedEnvGroups, serviceWords)
	graphQL(fmt.Sprintf(`setProjectServices(id: %q, serviceIds: []) { id }`, project.ID), core.CodeServiceMoveLinkedEnvGroups, serviceWords)
	tool("update_environment", map[string]any{"id": productionID, "serviceIds": []string{row.ID}}, core.CodeServiceMoveLinkedEnvGroups, serviceWords)
	tool("update_project", map[string]any{"id": project.ID, "serviceIds": []string{}}, core.CodeServiceMoveLinkedEnvGroups, serviceWords)
	placed(stagingID, stagingID)

	// The group, to another environment and to the workspace.
	rest(http.MethodPost, "/v1/environments/"+productionID+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, group.ID), groupWords)
	rest(http.MethodDelete, "/v1/environments/"+stagingID+"/resources?resourceIds="+group.ID, "", groupWords)
	rest(http.MethodPatch, "/v1/env-groups/"+group.ID+"/environment", `{"environmentId":""}`, groupWords)
	graphQL(fmt.Sprintf(`moveEnvGroup(id: %q, environmentId: %q) { id }`, group.ID, productionID), core.CodeEnvGroupMoveLinkedServices, groupWords)
	tool("move_env_group", map[string]any{"id": group.ID, "environmentId": ""}, core.CodeEnvGroupMoveLinkedServices, groupWords)
	placed(stagingID, stagingID)

	// Both at once: the service is judged with its group still in staging.
	rest(http.MethodPost, "/v1/environments/"+productionID+"/resources", fmt.Sprintf(`{"resourceIds":[%q,%q]}`, row.ID, group.ID), serviceWords)
	placed(stagingID, stagingID)

	// Unlinked, each moves.
	unlinked, err := st.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	unlinked.ServiceLinks = nil
	if _, err := st.UpdateEnvGroupMeta(ctx, unlinked); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, handler, http.MethodPost, "/v1/environments/"+productionID+"/resources", testToken,
		fmt.Sprintf(`{"resourceIds":[%q,%q]}`, row.ID, group.ID)); rec.Code != http.StatusCreated {
		t.Fatalf("moving the unlinked pair = %d %s", rec.Code, rec.Body.String())
	}
	placed(productionID, productionID)
}
