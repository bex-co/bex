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
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// mcp_sole_workspace_test.go pins Render's sole-workspace rule (w37/m943): an
// MCP call that names no workspaceId runs only when the caller belongs to
// exactly one workspace, and otherwise answers Render's ErrNoWorkspace before
// the tool runs (render-mcp-server #285, pkg/workspace/tools.go
// withSoleWorkspace at 11c519d).

// renderNoWorkspace is render-mcp-server's config.ErrNoWorkspace at 11c519d
// (pkg/config/config.go:21), copied from upstream rather than from bex's
// errNoWorkspace so that a change to bex's sentence fails here.
const renderNoWorkspace = "no workspace selected. To resolve: (1) call the `list_workspaces` tool to see the workspaces this account has access to, (2) ask the user which workspace to use — do NOT pick one yourself, since acting on the wrong workspace can cause destructive changes to unintended resources, (3) once the user confirms, retry the original tool call with that `workspaceId`. The `select_workspace` tool remains available for clients that rely on MCP session state"

func requireNoWorkspaceSelected(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v, want Render's no-workspace tool error", tool, err)
	}
	if !res.IsError || mcpText(res) != renderNoWorkspace {
		t.Fatalf("%s = error=%t %q, want Render's no-workspace tool error", tool, res.IsError, mcpText(res))
	}
}

// soleWorkspaceServer has two workspaces, each running one service: "person"
// belongs to both, "key-1" (an API key) and "solo" to the first only.
func soleWorkspaceServer(t *testing.T) (srv *Server, base *core.Base, first, second store.Tenant) {
	t.Helper()
	st := newFakeWSStore()
	first = mustCreate(t, st, "first", "hobby", "person")
	second = mustCreate(t, st, "second", "hobby", "person")
	st.addMember(first.ID, "key-1", "developer")
	st.addMember(first.ID, "solo", "admin")
	cl := fakeClient(appWithOwnerLabel("first-web", first.ID), appWithOwnerLabel("second-web", second.ID))
	base = &core.Base{Client: cl, Namespace: "default", Workspace: &apiFakeResolver{store: st}}
	return NewServer(base, Deps{WorkspaceStore: st}), base, first, second
}

func serviceNames(t *testing.T, cs *mcp.ClientSession, args map[string]any) string {
	t.Helper()
	var names []string
	for _, s := range callTool[[]struct{ Name string }](t, cs, "list_services", args) {
		names = append(names, s.Name)
	}
	return strings.Join(names, ",")
}

func TestMCPNoWorkspaceRefusesACallerWithSeveral(t *testing.T) {
	srv, _, first, second := soleWorkspaceServer(t)
	for _, id := range []core.Identity{
		{Subject: "person", Method: "session", Human: true},
		{Subject: "person", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite},
	} {
		t.Run(id.Method, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, id)
			requireNoWorkspaceSelected(t, cs, "list_services", nil)
			if got := serviceNames(t, cs, map[string]any{"workspaceId": second.ID}); got != "second-web" {
				t.Fatalf("list_services in %s = %q, want second-web", second.ID, got)
			}
			// Naming a workspace selects it for that call only: the next call
			// that names none is refused again, nothing was stored.
			requireNoWorkspaceSelected(t, cs, "list_services", map[string]any{})
			if got := serviceNames(t, cs, map[string]any{"workspaceId": first.ID}); got != "first-web" {
				t.Fatalf("list_services in %s = %q, want first-web", first.ID, got)
			}
		})
	}
}

// Every workspace-scoped tool the server lists refuses the same way, Render's
// and bex's own alike, except the Render tools whose handlers never read the
// workspace and the caller-scoped tools, which run. get_selected_workspace is
// caller-scoped and answers the same sentence: with nothing selected, it is
// Render's answer too.
func TestMCPNoWorkspaceRefusalCoversEveryWorkspaceScopedTool(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	scoped := 0
	for _, tool := range listed.Tools {
		_, callerScoped := mcpCallerScopedTools[tool.Name]
		_, free := mcpWorkspaceFreeTools[tool.Name]
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool.Name, Arguments: map[string]any{}})
		refused := err == nil && res.IsError && mcpText(res) == renderNoWorkspace
		switch {
		case tool.Name == "get_selected_workspace":
			if !refused {
				t.Errorf("get_selected_workspace with nothing selected = %v %+v, want Render's no-workspace sentence", err, res)
			}
		case callerScoped || free:
			if refused {
				t.Errorf("%s answered Render's no-workspace refusal; it needs no workspace", tool.Name)
			}
		case !refused:
			t.Errorf("%s with no workspaceId = %v %+v, want Render's no-workspace refusal", tool.Name, err, res)
		default:
			scoped++
		}
	}
	if scoped < 100 {
		t.Fatalf("only %d workspace-scoped tools refused; the sweep did not reach the registry", scoped)
	}
	for name := range mcpWorkspaceFreeTools {
		found := false
		for _, tool := range listed.Tools {
			found = found || tool.Name == name
		}
		if !found {
			t.Errorf("mcpWorkspaceFreeTools names %s, which the server does not list", name)
		}
	}
}

// Render's get_service, get_deploy, list_deploys, list_events, get_postgres,
// get_key_value and query_render_postgres read no workspace, so its server
// serves them with none selected; bex finds the service in whichever of the
// caller's workspaces holds it.
func TestMCPWorkspaceFreeToolsServeACallerWithSeveral(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	for _, name := range []string{"first-web", "second-web"} {
		got := callTool[struct{ Name string }](t, cs, "get_service", map[string]any{"serviceId": name})
		if got.Name != name {
			t.Fatalf("get_service(%s) = %+v", name, got)
		}
	}
}

func TestMCPSoleWorkspaceCallerIsServed(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	for _, id := range []core.Identity{
		keyOf("key-1"),
		{Subject: "solo", Method: "session", Human: true},
	} {
		t.Run(id.Subject, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, id)
			if got := serviceNames(t, cs, nil); got != "first-web" {
				t.Fatalf("list_services with no workspaceId = %q, want its sole workspace's first-web", got)
			}
			if got := serviceNames(t, cs, map[string]any{"workspaceId": first.ID}); got != "first-web" {
				t.Fatalf("list_services in %s = %q, want first-web", first.ID, got)
			}
		})
	}
}

// A caller with no membership of its own (the platform bootstrap client) keeps
// the single default workspace, as REST's lists keep it (core.ListOwnerIDs).
func TestMCPCallerWithoutMembershipKeepsTheDefaultWorkspace(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, keyOf("bex-bootstrap"))
	if got := serviceNames(t, cs, nil); got != "" {
		t.Fatalf("list_services = %q, want the default workspace's (none)", got)
	}
}

// A membership lookup that fails answers Render's sentence, never a 500 and
// never the caller's oldest workspace; a named workspace does not need it.
func TestMCPNoWorkspaceLookupFailureRefuses(t *testing.T) {
	srv, base, first, _ := soleWorkspaceServer(t)
	base.MemberWorkspaceIDs = func(context.Context, core.Identity) ([]string, error) {
		return nil, errors.New("tenant_members unreachable")
	}
	for _, subject := range []string{"person", "solo"} {
		cs := mcpSessionIdentity(t, srv, core.Identity{Subject: subject, Method: "session", Human: true})
		requireNoWorkspaceSelected(t, cs, "list_services", nil)
		if got := serviceNames(t, cs, map[string]any{"workspaceId": first.ID}); got != "first-web" {
			t.Fatalf("%s: list_services in %s = %q, want first-web", subject, first.ID, got)
		}
	}
}

// The refusal comes before the tool: a refused call never reaches the handler.
func TestMCPNoWorkspaceRefusalNeverRunsTheTool(t *testing.T) {
	base := &core.Base{
		Workspace: fakeWorkspace{"person": "tea-a"},
		MemberWorkspaceIDs: func(context.Context, core.Identity) ([]string, error) {
			return []string{"tea-a", "tea-b"}, nil
		},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "person", Method: "session", Human: true})
	ran := false
	next := func(context.Context, string, mcp.Request) (mcp.Result, error) {
		ran = true
		return &mcp.CallToolResult{}, nil
	}
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "delete_service", Arguments: json.RawMessage(`{"serviceId":"web"}`)}}
	result, err := mcpBindCallWorkspace(ctx, mcpWorkspaceGate{base: base}, "tools/call", req, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := result.(*mcp.CallToolResult); ran || res == nil || !res.IsError || mcpText(res) != renderNoWorkspace {
		t.Fatalf("ran=%t result=%+v, want Render's refusal and no tool run", ran, result)
	}
}

// The cloud-agents mount shares the binding (ADR094): an orchestrator's API key
// reaches one workspace and is served with no workspaceId, while a person's
// OAuth token with two workspaces names the one its session runs in.
func TestMCPCloudAgentsFollowsTheSoleWorkspaceRule(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	connect := func(id core.Identity) *mcp.ClientSession {
		ctx := core.WithIdentity(context.Background(), id)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.MCPToolsetServer(ToolsetCloudAgents).Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "orchestrator", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return cs
	}
	person := connect(core.Identity{Subject: "person", ClientID: "codex", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeCloudAgents})
	requireNoWorkspaceSelected(t, person, "list_agent_sessions", nil)

	// The tool itself answers (this server wires no session store), so the
	// call got past the workspace binding.
	res, err := connect(keyOf("key-1")).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_agent_sessions", Arguments: map[string]any{}})
	if err != nil || !strings.HasPrefix(mcpText(res), "AGENT_SESSION_NOT_CONFIGURED:") {
		t.Fatalf("a one-workspace API key's list_agent_sessions = %v %q, want the tool's own answer", err, mcpText(res))
	}
}

// TestMCPSoleWorkspaceRuleOnRealMemberships runs the rule over REAL Postgres
// memberships: the tenant_members rows a person's two workspaces and a bound
// API key write, read back through the production resolver
// (tenancy.Service) and store (ListTenantsForSubject).
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	  go test ./internal/api -run TestMCPSoleWorkspaceRuleOnRealMemberships -v
func TestMCPSoleWorkspaceRuleOnRealMemberships(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	if dbURI == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	run := uniqueRunSuffix()
	person, key := "person-"+run, "key-"+run
	first, err := st.CreateWorkspace(ctx, "first-"+run, store.PlanHobby, person)
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateWorkspace(ctx, "second-"+run, store.PlanHobby, person)
	if err != nil {
		t.Fatal(err)
	}
	resolver := tenancy.NewTenantService(st, nil)
	if err := resolver.BindKey(ctx, key, first.ID, ""); err != nil {
		t.Fatal(err)
	}
	cl := fakeClient(appWithOwnerLabel("first-web", first.ID), appWithOwnerLabel("second-web", second.ID))
	srv := NewServer(&core.Base{Client: cl, Namespace: "default", Workspace: resolver}, Deps{Store: st, WorkspaceStore: st})

	for _, id := range []core.Identity{
		{Subject: person, Method: "session", Human: true},
		{Subject: person, ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite},
	} {
		cs := mcpSessionIdentity(t, srv, id)
		requireNoWorkspaceSelected(t, cs, "list_services", nil)
		for workspace, want := range map[string]string{first.ID: "first-web", second.ID: "second-web"} {
			if got := serviceNames(t, cs, map[string]any{"workspaceId": workspace}); got != want {
				t.Fatalf("%s: list_services in %s = %q, want %s", id.Method, workspace, got, want)
			}
		}
	}

	cs := mcpSessionIdentity(t, srv, keyOf(key))
	for _, args := range []map[string]any{nil, {"workspaceId": first.ID}} {
		if got := serviceNames(t, cs, args); got != "first-web" {
			t.Fatalf("API key list_services %v = %q, want its workspace's first-web", args, got)
		}
	}
}
