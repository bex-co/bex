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

package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// list_projects is the tool Render's MCP server has since render-mcp-server
// e67b4a07 (#290, pinned by w3/m746). These tests read its answer as a client
// written against Render's server does: Render's arguments in, Render's text
// out.

// upstreamProjectSummary is render-mcp-server's projectSummary
// (pkg/project/tools.go), declared here on its own instead of reusing
// mcpProject, so a key bex renamed or dropped decodes to a zero value.
type upstreamProjectSummary struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	OwnerID        string    `json:"ownerId"`
	EnvironmentIDs []string  `json:"environmentIds"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// callListProjects calls list_projects, checks the answer against Render's
// recorded result shape, and returns the projects with the cursor the closing
// sentence names ("" when the list is complete).
func callListProjects(t *testing.T, ctx context.Context, client *mcp.ClientSession, args map[string]any) ([]upstreamProjectSummary, string) {
	t.Helper()
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_projects(%v): err=%v result=%+v", args, err, res)
	}
	rendertest.AssertRenderMCPResult(t, "list_projects", res)
	var projects []upstreamProjectSummary
	cursor := rendertest.DecodeMCPListWithMore(t, res, &projects)
	return projects, cursor
}

// listProjectsSession is an MCP session on a service over st, bound to
// workspace tea-1 as the transport binds the shared workspaceId argument.
func listProjectsSession(t *testing.T, st ProjectStore) (context.Context, *mcp.ClientSession) {
	t.Helper()
	ctx := core.WithWorkspace(ctxAs("user-a"), "tea-1")
	return ctx, newMCPClient(t, ctx, &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st})
}

// seededProjects is n projects of one workspace, ids in list order.
func seededProjects(n int, name func(i int) string) []store.Project {
	created := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	out := make([]store.Project, n)
	for i := range out {
		out[i] = store.Project{ID: fmt.Sprintf("prj-%04d", i+1), TenantID: "tea-1", Name: name(i + 1), CreatedAt: created, UpdatedAt: created}
	}
	return out
}

// An agent calling Render's tool with Render's arguments reads every field
// Render's server returns for a project, with the values REST reports, and
// bex's membership ids beside them.
func TestListProjectsMCPAnswersRendersFields(t *testing.T) {
	created := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	renamed := created.Add(48 * time.Hour)
	envA, envB := ids.EnvironmentStorageID(ids.New(ids.Environment)), ids.EnvironmentStorageID(ids.New(ids.Environment))
	st := &recordingEnvironmentStore{
		fakeProjectStore: newFakeProjectStore(
			store.Project{ID: "prj-1", TenantID: "tea-1", Name: "shop", CreatedAt: created, UpdatedAt: renamed},
			// Never changed: no update time of its own, and no environments.
			store.Project{ID: "prj-2", TenantID: "tea-1", Name: "blog", CreatedAt: created},
			store.Project{ID: "prj-9", TenantID: "tea-other", Name: "someone else's"},
		),
		envs: []store.Environment{
			{ID: envA, ProjectID: "prj-1", TenantID: "tea-1"},
			{ID: envB, ProjectID: "prj-1", TenantID: "tea-1"},
		},
	}
	st.services["prj-1"] = []string{"srv-web"}
	ctx, client := listProjectsSession(t, st)

	projects, cursor := callListProjects(t, ctx, client, map[string]any{"cursor": ""})
	if cursor != "" {
		t.Fatalf("a complete list named cursor %q", cursor)
	}
	want := []upstreamProjectSummary{
		{ID: "prj-1", Name: "shop", OwnerID: "tea-1", EnvironmentIDs: []string{ids.EnvironmentPublicID(envA), ids.EnvironmentPublicID(envB)}, CreatedAt: created, UpdatedAt: renamed},
		{ID: "prj-2", Name: "blog", OwnerID: "tea-1", EnvironmentIDs: []string{}, CreatedAt: created, UpdatedAt: created},
	}
	if len(projects) != len(want) {
		t.Fatalf("projects = %+v, want the workspace's two", projects)
	}
	for i, p := range projects {
		w := want[i]
		if p.ID != w.ID || p.Name != w.Name || p.OwnerID != w.OwnerID || !p.CreatedAt.Equal(w.CreatedAt) || !p.UpdatedAt.Equal(w.UpdatedAt) ||
			p.EnvironmentIDs == nil || !slices.Equal(p.EnvironmentIDs, w.EnvironmentIDs) {
			t.Errorf("project %d = %+v, want %+v", i, p, w)
		}
	}
	// One read serves the page's environments, as on REST (w5/146).
	if len(st.reads) != 1 || !slices.Equal(st.reads[0], []string{"prj-1", "prj-2"}) {
		t.Errorf("environment reads = %v, want one for the listed projects", st.reads)
	}

	// The same answer still carries what bex adds, and nothing else.
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects"})
	if err != nil || res.IsError {
		t.Fatalf("list_projects: %v %+v", err, res)
	}
	var raw []map[string]json.RawMessage
	rendertest.DecodeMCPText(t, res, &raw)
	keys := make([]string, 0, len(raw[0]))
	for k := range raw[0] {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if got, want := strings.Join(keys, ","), "createdAt,databaseIds,environmentIds,id,keyValueIds,name,ownerId,serviceIds,updatedAt"; got != want {
		t.Errorf("project keys = %s, want %s", got, want)
	}
	if string(raw[0]["serviceIds"]) != `["srv-web"]` || string(raw[1]["serviceIds"]) != `[]` {
		t.Errorf("serviceIds = %s and %s, want [\"srv-web\"] and []", raw[0]["serviceIds"], raw[1]["serviceIds"])
	}
	if res.StructuredContent != nil {
		t.Errorf("structuredContent = %v; Render's server sends text only", res.StructuredContent)
	}
}

// Render's two sentences: a workspace with no projects points the agent at the
// tools that list what lives outside a project, and a cursor with nothing
// after it (the last project's, or one that matches none) says so. Neither is
// an empty array, and neither is an error.
func TestListProjectsMCPEmptyAndEndOfList(t *testing.T) {
	text := func(st ProjectStore, args map[string]any) string {
		t.Helper()
		ctx, client := listProjectsSession(t, st)
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_projects(%v): err=%v result=%+v", args, err, res)
		}
		rendertest.AssertRenderMCPResult(t, "list_projects", res)
		return rendertest.MCPText(t, res)
	}

	empty := newFakeProjectStore(store.Project{ID: "prj-9", TenantID: "tea-other", Name: "elsewhere"})
	const noProjects = "No projects found in this workspace. Services and datastores can exist outside a project, so use list_services, list_postgres_instances, or list_key_value to find them."
	if got := text(empty, nil); got != noProjects {
		t.Errorf("empty workspace = %q, want Render's sentence", got)
	}

	one := newFakeProjectStore(seededProjects(1, func(int) string { return "only" })...)
	for _, cursor := range []string{"prj-0001", "prj-unknown"} {
		if got := text(one, map[string]any{"cursor": cursor}); got != "No more projects after this cursor." {
			t.Errorf("cursor %q = %q, want Render's end-of-list sentence", cursor, got)
		}
	}
	// An empty workspace asked with a cursor is at its end too, as on Render.
	if got := text(empty, map[string]any{"cursor": "prj-0001"}); got != "No more projects after this cursor." {
		t.Errorf("empty workspace with a cursor = %q, want Render's end-of-list sentence", got)
	}
}

// One call holds at most 32 KB of projects. A larger workspace's answer ends
// with Render's sentence, and following its cursor reads every project exactly
// once, in order, with no sentence after the last call.
func TestListProjectsMCPStopsAt32KBAndContinues(t *testing.T) {
	const total = 400
	// ~200-byte names: 400 projects are about 160 KB, several calls' worth.
	seeded := seededProjects(total, func(i int) string { return fmt.Sprintf("project-%04d-%s", i, strings.Repeat("n", 180)) })
	ctx, client := listProjectsSession(t, newFakeProjectStore(seeded...))

	var seen []string
	cursor, calls := "", 0
	for {
		args := map[string]any{}
		if cursor != "" {
			args["cursor"] = cursor
		}
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("call %d: err=%v result=%+v", calls, err, res)
		}
		rendertest.AssertRenderMCPResult(t, "list_projects", res)
		array, sentence, more := strings.Cut(rendertest.MCPText(t, res), "\n\n")
		if len(array) > 32<<10 {
			t.Fatalf("call %d returned %d bytes of projects, over Render's 32 KB", calls, len(array))
		}
		var page []upstreamProjectSummary
		next := rendertest.DecodeMCPListWithMore(t, res, &page)
		if len(page) == 0 {
			t.Fatalf("call %d returned no project", calls)
		}
		for _, p := range page {
			seen = append(seen, p.ID)
		}
		calls++
		if !more {
			break
		}
		// Render's sentence, word for word, with this call's count and the
		// last project's id as the cursor.
		want := fmt.Sprintf("More projects exist: this response holds %d of them. To get the next ones, call list_projects again with the same workspaceId and cursor %q.", len(page), page[len(page)-1].ID)
		if sentence != want || next != page[len(page)-1].ID {
			t.Fatalf("call %d closed with %q (cursor %q), want %q", calls, sentence, next, want)
		}
		// A full call leaves no room for one more project. Every seeded
		// project encodes to the same size, so the array's bytes over its
		// count is one project with its separator.
		if perProject := (len(array) - 1) / len(page); len(array)+perProject <= 32<<10 {
			t.Fatalf("call %d stopped at %d bytes (%d a project) with room for another", calls, len(array), perProject)
		}
		cursor = next
		if calls > total {
			t.Fatal("the cursor does not advance")
		}
	}
	if calls < 2 {
		t.Fatalf("%d projects fit one call; the fixture no longer exercises the bound", total)
	}
	if len(seen) != total || !slices.IsSorted(seen) || len(slices.Compact(slices.Clone(seen))) != total {
		t.Fatalf("%d calls returned %d projects (sorted=%v), want each of the %d once, in id order", calls, len(seen), slices.IsSorted(seen), total)
	}
}

// A project too large for the bound on its own is still returned, alone, so a
// call with a cursor always moves forward.
func TestListProjectsMCPKeepsAnOversizedProject(t *testing.T) {
	seeded := seededProjects(3, func(i int) string { return fmt.Sprintf("p%d-%s", i, strings.Repeat("x", 40<<10)) })
	ctx, client := listProjectsSession(t, newFakeProjectStore(seeded...))

	cursor := ""
	for i, want := range []string{"prj-0001", "prj-0002", "prj-0003"} {
		args := map[string]any{}
		if cursor != "" {
			args["cursor"] = cursor
		}
		page, next := callListProjects(t, ctx, client, args)
		if len(page) != 1 || page[0].ID != want {
			t.Fatalf("call %d = %d projects, want %s alone", i, len(page), want)
		}
		if last := i == 2; (next == "") != last {
			t.Fatalf("call %d named cursor %q; only the last call ends the list", i, next)
		}
		cursor = next
	}
}

// limit is bex's own argument: it caps a call below the 32 KB bound and the
// answer closes with the same sentence, so an agent pages the same way.
func TestListProjectsMCPLimitIsAnOptionalCap(t *testing.T) {
	ctx, client := listProjectsSession(t, newFakeProjectStore(seededProjects(5, func(i int) string { return fmt.Sprintf("p%d", i) })...))

	page, cursor := callListProjects(t, ctx, client, map[string]any{"limit": 2})
	if len(page) != 2 || cursor != "prj-0002" {
		t.Fatalf("limit 2 = %d projects, cursor %q; want 2 and prj-0002", len(page), cursor)
	}
	// A cursor with no limit is Render's call: everything that is left.
	rest, cursor := callListProjects(t, ctx, client, map[string]any{"cursor": cursor})
	if len(rest) != 3 || rest[0].ID != "prj-0003" || cursor != "" {
		t.Fatalf("after prj-0002 = %d projects from %v, cursor %q; want the remaining 3 and no cursor", len(rest), rest, cursor)
	}
	// A limit the list fits in closes nothing.
	if all, cursor := callListProjects(t, ctx, client, map[string]any{"limit": 5}); len(all) != 5 || cursor != "" {
		t.Fatalf("limit 5 of 5 = %d projects, cursor %q; want all and no cursor", len(all), cursor)
	}
}
