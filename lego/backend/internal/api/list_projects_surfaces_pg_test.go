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
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// listedProject is what the three surfaces are compared on. GraphQL's Project
// has no environmentIds or timestamps of Render's shape, so it fills the first
// two fields only (w31/058 owns the GraphQL field).
type listedProject struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	OwnerID        string    `json:"ownerId"`
	EnvironmentIDs []string  `json:"environmentIds"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// MCP list_projects is Render's tool since render-mcp-server e67b4a07 (w3/m746).
// Over real rows and the composed transports, it lists the projects REST
// GET /v1/projects and GraphQL projects list for the same workspace: the same
// ids in the same order, each with REST's name, environment ids and
// timestamps, and its cursor is REST's, so a page boundary falls in the same
// place on all three.
func TestListProjectsAgreesOnRESTGraphQLAndMCPPG(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	owner, err := st.CreateWorkspace(ctx, "projects-"+ids.New(ids.Workspace), store.PlanHobby, "client-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), owner.ID) })
	wantEnvironments := map[string][]string{}
	for i := range 5 {
		project, err := st.CreateProject(ctx, owner.ID, fmt.Sprintf("project-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		wantEnvironments[project.ID] = []string{}
		// Zero, one and two environments, so the ids are not all alike.
		for j := range i % 3 {
			env, err := st.CreateEnvironment(ctx, project.ID, owner.ID, fmt.Sprintf("env-%d", j))
			if err != nil {
				t.Fatal(err)
			}
			wantEnvironments[project.ID] = append(wantEnvironments[project.ID], ids.EnvironmentPublicID(env.ID))
		}
	}
	base := serverBase(t, st)
	base.Authz = &fakeMembershipChecker{memberOf: map[string]string{owner.ID: "user:client-1"}}
	handler, srv := serverWith(t, base, Deps{WorkspaceStore: st, Store: st, ProjectsStore: st, EnvironmentsStore: st})
	session := mcpSessionAs(t, srv, "client-1")

	// Each surface is read two projects at a time, following its own cursor.
	const pageSize = 2
	rest := func(cursor string) (page []listedProject, next string) {
		t.Helper()
		path := fmt.Sprintf("/v1/projects?ownerId=%s&limit=%d", owner.ID, pageSize)
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		rec := do(t, handler, http.MethodGet, path, testToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
		}
		var items []struct {
			Cursor  string `json:"cursor"`
			Project struct {
				listedProject
				Owner struct {
					ID string `json:"id"`
				} `json:"owner"`
			} `json:"project"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			p := item.Project.listedProject
			p.OwnerID = item.Project.Owner.ID
			page, next = append(page, p), item.Cursor
		}
		return page, next
	}
	graphQL := func(cursor string) (page []listedProject, next string) {
		t.Helper()
		args := fmt.Sprintf("ownerId: %q, limit: %d", owner.ID, pageSize)
		if cursor != "" {
			args += fmt.Sprintf(", cursor: %q", cursor)
		}
		raw, _ := json.Marshal(gql(t, handler, `{ projects(`+args+`) { id name ownerId } }`)["projects"])
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		if len(page) > 0 {
			next = page[len(page)-1].ID
		}
		return page, next
	}
	mcpTool := func(cursor string) (page []listedProject, next string) {
		t.Helper()
		args := map[string]any{"workspaceId": owner.ID, "limit": pageSize}
		if cursor != "" {
			args["cursor"] = cursor
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_projects(%v): err=%v result=%+v", args, err, res)
		}
		rendertest.AssertRenderMCPResult(t, "list_projects", res)
		if rendertest.MCPText(t, res) == "No more projects after this cursor." {
			return nil, ""
		}
		return page, rendertest.DecodeMCPListWithMore(t, res, &page)
	}
	walk := func(read func(string) ([]listedProject, string)) (all []listedProject, pages [][]string) {
		t.Helper()
		cursor := ""
		for range 10 {
			page, next := read(cursor)
			if len(page) == 0 {
				return all, pages
			}
			var pageIDs []string
			for _, p := range page {
				pageIDs = append(pageIDs, p.ID)
			}
			all, pages = append(all, page...), append(pages, pageIDs)
			if next == "" {
				return all, pages
			}
			cursor = next
		}
		t.Fatal("the cursor does not reach the end of five projects")
		return nil, nil
	}

	restAll, restPages := walk(rest)
	graphQLAll, graphQLPages := walk(graphQL)
	mcpAll, mcpPages := walk(mcpTool)
	if len(restAll) != 5 {
		t.Fatalf("REST listed %d projects, want the workspace's 5", len(restAll))
	}
	if !slices.EqualFunc(restPages, mcpPages, slices.Equal[[]string]) || !slices.EqualFunc(restPages, graphQLPages, slices.Equal[[]string]) {
		t.Fatalf("pages differ:\n REST    %v\n GraphQL %v\n MCP     %v", restPages, graphQLPages, mcpPages)
	}
	for i, want := range restAll {
		if got := graphQLAll[i]; got.ID != want.ID || got.Name != want.Name || got.OwnerID != owner.ID {
			t.Errorf("GraphQL project %d = %+v, want REST's %s %q in %s", i, got, want.ID, want.Name, owner.ID)
		}
		got := mcpAll[i]
		if got.ID != want.ID || got.Name != want.Name || got.OwnerID != owner.ID || want.OwnerID != owner.ID ||
			!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) || got.CreatedAt.IsZero() {
			t.Errorf("MCP project %d = %+v, want REST's %+v", i, got, want)
		}
		// Both read the stored environments, in one order.
		if !slices.Equal(got.EnvironmentIDs, want.EnvironmentIDs) || !slices.Equal(slices.Sorted(slices.Values(got.EnvironmentIDs)), slices.Sorted(slices.Values(wantEnvironments[want.ID]))) {
			t.Errorf("project %s environmentIds: MCP %v, REST %v, stored %v", want.ID, got.EnvironmentIDs, want.EnvironmentIDs, wantEnvironments[want.ID])
		}
	}

	// Render's call, with no limit: every project in one answer and no cursor.
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: map[string]any{"workspaceId": owner.ID}})
	if err != nil || res.IsError {
		t.Fatalf("list_projects: err=%v result=%+v", err, res)
	}
	var whole []listedProject
	if cursor := rendertest.DecodeMCPListWithMore(t, res, &whole); cursor != "" || len(whole) != 5 {
		t.Fatalf("list_projects with no limit = %d projects, cursor %q; want 5 and none", len(whole), cursor)
	}
	// A workspace the caller is no member of is refused, not listed as empty.
	other, err := st.CreateWorkspace(ctx, "projects-other-"+ids.New(ids.Workspace), store.PlanHobby, "client-2")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), other.ID) })
	refused, err := session.CallTool(core.WithIdentity(ctx, core.Identity{Subject: "client-1", Method: "session"}),
		&mcp.CallToolParams{Name: "list_projects", Arguments: map[string]any{"workspaceId": other.ID}})
	if err != nil || !refused.IsError {
		t.Fatalf("list_projects of another workspace = %+v (err %v), want a tool error", refused, err)
	}
}
