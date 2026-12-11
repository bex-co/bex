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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/audit"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// loggedEvent is one row of the workspace audit log as REST and GraphQL read
// it: Render's event name and what it names.
type loggedEvent struct{ event, target, name string }

// w37/m949 on real Postgres, through the composed REST, GraphQL and MCP
// transports: Render's log accompanies a CreateProjectEvent with a
// CreateEnvironmentEvent and a DeleteProjectEvent with DeleteEnvironmentEvents
// (render.com/docs/audit-logs). A project created with environments and then
// deleted, on each surface, reads in the REST audit-log list (which the
// dashboard's CSV export reads) and in GraphQL auditLogs (its table) as its
// project row, then one row per environment naming its evm- id and its name, and on
// delete one row per environment, then the project's row.
func TestProjectVerbsLogTheirEnvironmentsPG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "prjenvaudit-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, owner.ID)
		_ = st.DeleteTenant(context.Background(), owner.ID)
	})
	base := serverBase(t, st)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	base.Audit = st
	handler, srv := serverWith(t, base, Deps{
		WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st,
		Audit: &audit.Service{Base: base, Store: st},
	})
	session := mcpSessionAs(t, srv, "client-1")

	var want []loggedEvent
	// logged is what one project's create and delete add to the log; the
	// environments' delete rows are in the order the store lists them.
	logged := func(projectID, name string, created, deleted []store.Environment) {
		project := loggedEvent{"CreateProjectEvent", "project:" + projectID, name}
		want = append(want, project)
		for _, e := range created {
			want = append(want, loggedEvent{"CreateEnvironmentEvent", "environment:" + ids.EnvironmentPublicID(e.ID), e.Name})
		}
		for _, e := range deleted {
			want = append(want, loggedEvent{"DeleteEnvironmentEvent", "environment:" + ids.EnvironmentPublicID(e.ID), e.Name})
		}
		project.event = "DeleteProjectEvent"
		want = append(want, project)
	}
	environments := func(projectID string, names []string) (created, listed []store.Environment) {
		t.Helper()
		listed, err := st.ListEnvironmentsForProjects(ctx, []string{projectID})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			i := slices.IndexFunc(listed, func(e store.Environment) bool { return e.Name == name })
			if i < 0 {
				t.Fatalf("project %s has environments %+v, want %v", projectID, listed, names)
			}
			created = append(created, listed[i])
		}
		return created, listed
	}

	// REST: Render's POST /v1/projects with two environments, and Render's
	// delete once empty.
	names := []string{"Production", "Staging"}
	rec := do(t, handler, http.MethodPost, "/v1/projects", testToken,
		fmt.Sprintf(`{"name":"rest-stack","ownerId":%q,"environments":[{"name":"Production"},{"name":"Staging"}]}`, owner.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/projects = %d: %s", rec.Code, rec.Body.String())
	}
	var restProject struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &restProject); err != nil {
		t.Fatal(err)
	}
	created, listed := environments(restProject.ID, names)
	if rec := do(t, handler, http.MethodDelete, "/v1/projects/"+restProject.ID, testToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /v1/projects/%s = %d: %s", restProject.ID, rec.Code, rec.Body.String())
	}
	logged(restProject.ID, "rest-stack", created, listed)

	// GraphQL: createProject with two environments, and the cascading delete.
	data := gql(t, handler, fmt.Sprintf(`mutation { createProject(ownerId: %q, name: "graphql-stack", environments: [{name: "Production"}, {name: "Staging"}]) { id } }`, owner.ID))
	gqlProjectID := data["createProject"].(map[string]any)["id"].(string)
	created, listed = environments(gqlProjectID, names)
	gql(t, handler, fmt.Sprintf(`mutation { deleteProject(id: %q) }`, gqlProjectID))
	logged(gqlProjectID, "graphql-stack", created, listed)

	// MCP: create_project with its one environment, and delete_project.
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "create_project",
		Arguments: map[string]any{"workspaceId": owner.ID, "name": "mcp-stack", "environmentName": "Production"}})
	if err != nil || res.IsError {
		t.Fatalf("create_project: err=%v res=%+v", err, res)
	}
	mcpProjectID := res.StructuredContent.(map[string]any)["id"].(string)
	created, listed = environments(mcpProjectID, names[:1])
	if res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "delete_project",
		Arguments: map[string]any{"workspaceId": owner.ID, "id": mcpProjectID}}); err != nil || res.IsError {
		t.Fatalf("delete_project: err=%v res=%+v", err, res)
	}
	logged(mcpProjectID, "mcp-stack", created, listed)

	// The REST audit-log list, oldest first.
	rec = do(t, handler, http.MethodGet, "/v1/owners/"+owner.ID+"/audit-logs?direction=forward&limit=100", testToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("audit log = %d: %s", rec.Code, rec.Body.String())
	}
	var rows []struct {
		AuditLog struct {
			Event    string            `json:"event"`
			Status   string            `json:"status"`
			Metadata map[string]string `json:"metadata"`
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	var rest []loggedEvent
	for _, row := range rows {
		if row.AuditLog.Status != "success" {
			t.Errorf("%s row status = %q, want success", row.AuditLog.Event, row.AuditLog.Status)
		}
		md := row.AuditLog.Metadata
		target := "project:" + md["project"]
		if md["environment"] != "" {
			target = "environment:" + md["environment"]
		}
		rest = append(rest, loggedEvent{row.AuditLog.Event, target, md["targetName"]})
	}
	if !slices.Equal(rest, want) {
		t.Errorf("REST audit log =\n  %v\nwant\n  %v", rest, want)
	}

	// GraphQL auditLogs, oldest first, reads the same rows.
	data = gql(t, handler, fmt.Sprintf(`{ auditLogs(ownerId: %q, direction: "forward") { action resource targetName status } }`, owner.ID))
	var graphQL []loggedEvent
	for _, raw := range data["auditLogs"].([]any) {
		row := raw.(map[string]any)
		if row["status"] != "success" {
			t.Errorf("GraphQL %v row status = %v, want success", row["action"], row["status"])
		}
		name, _ := row["targetName"].(string)
		graphQL = append(graphQL, loggedEvent{row["action"].(string), row["resource"].(string), name})
	}
	if !slices.Equal(graphQL, want) {
		t.Errorf("GraphQL auditLogs =\n  %v\nwant\n  %v", graphQL, want)
	}
	for _, row := range want {
		if strings.HasPrefix(row.target, "environment:") && !strings.HasPrefix(row.target, "environment:evm-") {
			t.Errorf("environment row %v names no public evm- id", row)
		}
	}
}
