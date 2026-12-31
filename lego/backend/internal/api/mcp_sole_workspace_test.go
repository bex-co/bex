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
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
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

// cloudAgentsNoWorkspace is what /mcp/cloud-agents answers in its place
// (w37/084): renderNoWorkspace without its last sentence, which points at
// select_workspace, a tool that endpoint does not serve. Devin's MCP server,
// its reference, has no such refusal. Written out rather than cut from
// renderNoWorkspace, so that a change to either sentence fails here.
const cloudAgentsNoWorkspace = "no workspace selected. To resolve: (1) call the `list_workspaces` tool to see the workspaces this account has access to, (2) ask the user which workspace to use — do NOT pick one yourself, since acting on the wrong workspace can cause destructive changes to unintended resources, (3) once the user confirms, retry the original tool call with that `workspaceId`"

// renderNoWorkspaceFor is what tool's Render handler answers for a valid call
// with no workspace from a caller with several: get_metrics and
// update_blueprint wrap config.ErrNoWorkspace (w37/m971), copied from
// upstream at 11c519d; every other tool answers it bare.
func renderNoWorkspaceFor(tool string) string {
	switch tool {
	case "get_metrics": // pkg/metrics/repo.go:79-82 under pkg/metrics/tools.go:228-230
		return "failed to get metrics: failed to get workspace: " + renderNoWorkspace
	case "update_blueprint": // pkg/blueprint/tools.go:207-209
		return "The Blueprint could not be retrieved: " + renderNoWorkspace + ". This call did not update it or start planning."
	}
	return renderNoWorkspace
}

// renderLookupNotFoundFor is what tool's Render handler answers when nothing
// holds id, which its resource lookup reads before validate.WorkspaceMatches
// reads the workspace (w37/021): the 404 of GET /services/{id} or
// GET /blueprints/{id}, relayed (render-mcp-server pkg/client/client.go
// ErrorFromResponse), as get_service, list_environment_variables and
// get_blueprint answered it live (2026-12-30, w6/500). update_blueprint wraps
// it in pkg/blueprint/tools.go:207-209. update_environment_variables, unless it
// replaces them, reads the service's variables first, whose 404 names a service
// only for an id that starts as a service's (GET /services/{id}/env-vars, read
// live 2026-12-30, w6/526). An id that is not made of an id's characters is not
// repeated (ADR006).
func renderLookupNotFoundFor(tool, id string) string {
	repeated := ""
	if core.IDCharacters.MatchString(id) {
		repeated = ": " + id
	}
	switch tool {
	case "get_blueprint", "plan_blueprint", "approve_blueprint":
		return "received response code 404: not found" + repeated
	case "update_blueprint":
		return "The Blueprint could not be retrieved: received response code 404: not found" + repeated + ". This call did not update it or start planning."
	case "update_environment_variables":
		if !strings.HasPrefix(id, "srv") && !strings.HasPrefix(id, "crn") {
			return "received response code 404: not found: resource not found" + repeated
		}
	}
	return "received response code 404: not found: service" + repeated
}

// validBeforeWorkspace holds, for each tool of mcpReadBeforeWorkspace, a call
// whose arguments Render reads before the workspace are all valid, and whose
// by-id resource the caller can view in soleWorkspaceServer, so with no
// workspace selected it answers renderNoWorkspaceFor(tool) (w37/m971,
// w37/021).
var validBeforeWorkspace = map[string]map[string]any{
	"list_services":                {"type": "web_service", "mode": "compact", "includePreviews": false},
	"list_projects":                {"cursor": "prj-x"},
	"create_web_service":           {"name": "web", "runtime": "docker", "plan": "starter", "region": "oregon"},
	"create_cron_job":              {"name": "cron", "runtime": "docker", "schedule": "0 * * * *", "plan": "starter"},
	"create_static_site":           {"name": "site", "buildCommand": "make", "publishPath": "dist"},
	"run_cron_job":                 {"serviceId": firstServiceID, "cancelActiveRun": true},
	"cancel_cron_job_run":          {"serviceId": firstServiceID},
	"suspend_service":              {"serviceId": firstServiceID},
	"resume_service":               {"serviceId": firstServiceID},
	"list_environment_variables":   {"serviceId": firstServiceID},
	"update_environment_variables": {"serviceId": firstServiceID, "envVars": []any{map[string]any{"key": "A", "value": "b"}}, "replace": false, "deploy": false},
	"trigger_deploy":               {"serviceId": firstServiceID, "clearCache": true},
	"create_key_value":             {"name": "kv"},
	"create_postgres":              {"name": "pg"},
	"list_log_label_values":        {"label": "level"},
	"get_metrics":                  {"resourceId": firstServiceID, "metricTypes": []any{"cpu_usage", "http_latency"}, "startTime": "2026-12-01T00:00:00Z", "httpLatencyQuantile": 0.5},
	"list_blueprints":              {"limit": 5, "cursor": "exs-x"},
	"create_blueprint":             {"repoUrl": "https://github.com/bex-co/sample", "existingResources": "adopt"},
	"get_blueprint":                {"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)},
	"plan_blueprint":               {"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)},
	"update_blueprint":             {"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "autoSync": false},
	"approve_blueprint":            {"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "web", "key": "A", "value": ""}}},
}

func requireNoWorkspaceSelected(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) {
	t.Helper()
	requireNoWorkspaceRefusal(t, cs, tool, args, renderNoWorkspace)
}

func requireNoWorkspaceRefusal(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any, want string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v, want the no-workspace tool error %q", tool, err, want)
	}
	if !res.IsError || mcpText(res) != want {
		t.Fatalf("%s = error=%t %q, want the no-workspace tool error %q", tool, res.IsError, mcpText(res), want)
	}
}

// soleWorkspaceServer has two workspaces, each running one service (with its
// srv- id), and a Blueprint in the second: "person" belongs to both, "key-1"
// (an API key) and "solo" to the first only.
func soleWorkspaceServer(t *testing.T) (srv *Server, base *core.Base, first, second store.Tenant) {
	t.Helper()
	st := newFakeWSStore()
	first = mustCreate(t, st, "first", "hobby", "person")
	second = mustCreate(t, st, "second", "hobby", "person")
	st.addMember(first.ID, "key-1", "developer")
	st.addMember(first.ID, "solo", "admin")
	cl := fakeClient(appWithID("first-web", first.ID, firstServiceID), appWithID("second-web", second.ID, secondServiceID))
	base = &core.Base{Client: cl, Namespace: "default", Workspace: &apiFakeResolver{store: st}}
	blueprints := &blueprintFixtureStore{rows: map[string]store.Blueprint{
		secondBlueprintKey: {ID: secondBlueprintKey, TenantID: second.ID, Name: "stack", Status: store.BlueprintStatusInSync},
	}}
	return NewServer(base, Deps{WorkspaceStore: st, BlueprintsStore: blueprints}), base, first, second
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
// caller-scoped and answers the same sentence with nothing selected, as a
// normal result (requireNothingSelected). A tool whose Render handler checks
// arguments first is called with valid ones, and answers the sentence as that
// handler words it.
func TestMCPNoWorkspaceRefusalCoversEveryWorkspaceScopedTool(t *testing.T) {
	srv, base, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for name := range mcpReadBeforeWorkspace {
		if _, ok := validBeforeWorkspace[name]; !ok {
			t.Errorf("validBeforeWorkspace has no call for %s", name)
		}
	}
	for name := range validBeforeWorkspace {
		if _, ok := mcpReadBeforeWorkspace[name]; !ok {
			t.Errorf("validBeforeWorkspace names %s, which reads the workspace first", name)
		}
	}
	scoped := 0
	for _, tool := range listed.Tools {
		_, callerScoped := mcpCallerScopedTools[tool.Name]
		_, free := mcpWorkspaceFreeTools[tool.Name]
		args := validBeforeWorkspace[tool.Name]
		if args == nil {
			args = map[string]any{}
		}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool.Name, Arguments: args})
		refused := err == nil && res.IsError && mcpText(res) == renderNoWorkspaceFor(tool.Name)
		switch {
		case tool.Name == "get_selected_workspace":
			if err != nil || res.IsError || mcpText(res) != renderNoWorkspace {
				t.Errorf("get_selected_workspace with nothing selected = %v %+v, want Render's no-workspace sentence as a normal result", err, res)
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
	// No refused call ran its handler: the creates among them made nothing.
	var apps appv1alpha1.AppList
	if err := base.Client.List(context.Background(), &apps); err != nil || len(apps.Items) != 2 {
		t.Fatalf("after the sweep the cluster holds %d apps (%v), want the fixture's 2", len(apps.Items), err)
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

// get_service's handler refuses a serviceId that is no string in mcp-go's
// words, with no workspace, a sole one or a selected one. A call that names
// its workspaceId meets the resolver's sentence first
// (TestMCPNamedWorkspaceReadsTheResourceIDFirst); a serviceId left out is the
// handler's to refuse either way (w37/105).
func TestMCPGetServiceRefusesAMistypedIDWhereRenderReadsIt(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	person := core.Identity{Subject: "person", Method: "session", Human: true}
	selected := mcpSelectingSession(t, srv, person)
	if failed, got := callResult(t, selected, "select_workspace", map[string]any{"ownerID": first.ID}); failed {
		t.Fatalf("select_workspace: %s", got)
	}
	const missing = `required argument "serviceId" not found`
	for name, cs := range map[string]*mcp.ClientSession{
		"several workspaces": mcpSelectingSession(t, srv, person),
		"sole workspace":     mcpSelectingSession(t, srv, core.Identity{Subject: "solo", Method: "session", Human: true}),
		"selected workspace": selected,
	} {
		for _, id := range []any{nil, 7, true, []any{firstServiceID}} {
			for _, tc := range []struct {
				args map[string]any
				want string
			}{
				{map[string]any{"serviceId": id}, `argument "serviceId" is not a string`},
				{map[string]any{"serviceId": id, "workspaceId": first.ID}, "parameter serviceId is not of expected type: string"},
			} {
				if failed, got := callResult(t, cs, "get_service", tc.args); !failed || got != tc.want {
					t.Errorf("%s: get_service %v = error=%t %q, want %q", name, tc.args, failed, got, tc.want)
				}
			}
		}
		for _, args := range []map[string]any{{}, {"workspaceId": first.ID}} {
			if failed, got := callResult(t, cs, "get_service", args); !failed || got != missing {
				t.Errorf("%s: get_service %v = error=%t %q, want %q", name, args, failed, got, missing)
			}
		}
	}
}

// A call that names its workspaceId has its resource id read by Render's
// resolver, through pkg/validate, to look the owner up (render-mcp-server
// 7466ded, pkg/workspace/tools.go resourceOwner, run in-process 2026-12-30):
// one that is no string answers before the workspace's own lookup, before
// another argument the tool would refuse and without get_metrics' lead
// (w37/105). A tool of bex's own keeps its schema's refusal.
func TestMCPNamedWorkspaceReadsTheResourceIDFirst(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	for _, workspaceID := range []string{first.ID, "tea-d0000000000000000000"} {
		for _, tc := range []struct {
			tool, arg string
			args      map[string]any
		}{
			{"get_service", "serviceId", map[string]any{"serviceId": 7}},
			{"trigger_deploy", "serviceId", map[string]any{"serviceId": nil, "clearCache": 7}},
			{"list_deploys", "serviceId", map[string]any{"serviceId": 7, "limit": "x"}},
			{"get_postgres", "postgresId", map[string]any{"postgresId": 7}},
			{"get_key_value", "keyValueId", map[string]any{"keyValueId": 7}},
			{"get_blueprint", "blueprintId", map[string]any{"blueprintId": 7}},
			{"get_metrics", "resourceId", map[string]any{"resourceId": 7}},
		} {
			tc.args["workspaceId"] = workspaceID
			want := "parameter " + tc.arg + " is not of expected type: string"
			if failed, got := callResult(t, cs, tc.tool, tc.args); !failed || got != want {
				t.Errorf("%s %v = error=%t %q, want %q", tc.tool, tc.args, failed, got, want)
			}
		}
	}
	want := `validating "arguments": validating root: validating /properties/serviceId: type: the value has type "integer", want "string"`
	if failed, got := callResult(t, cs, "list_env_vars", map[string]any{"serviceId": 7, "workspaceId": first.ID}); !failed || got != want {
		t.Errorf("list_env_vars = error=%t %q, want %q", failed, got, want)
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

// cloudAgentsSessionIdentity connects a client as id to /mcp/cloud-agents.
func cloudAgentsSessionIdentity(t *testing.T, srv *Server, id core.Identity) *mcp.ClientSession {
	t.Helper()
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

// The cloud-agents mount shares the binding (ADR094): an orchestrator's API key
// reaches one workspace and is served with no workspaceId, while a person's
// OAuth token with two workspaces names the one its session runs in.
func TestMCPCloudAgentsFollowsTheSoleWorkspaceRule(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	person := cloudAgentsSessionIdentity(t, srv, core.Identity{Subject: "person", ClientID: "codex", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeCloudAgents})
	requireNoWorkspaceRefusal(t, person, "list_agent_sessions", nil, cloudAgentsNoWorkspace)

	// The tool itself answers (this server wires no session store), so the
	// call got past the workspace binding.
	res, err := cloudAgentsSessionIdentity(t, srv, keyOf("key-1")).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_agent_sessions", Arguments: map[string]any{}})
	if err != nil || !strings.HasPrefix(mcpText(res), "AGENT_SESSION_NOT_CONFIGURED:") {
		t.Fatalf("a one-workspace API key's list_agent_sessions = %v %q, want the tool's own answer", err, mcpText(res))
	}
}

// On /mcp/cloud-agents every tool that needs a workspace answers a caller with
// several who names none in that endpoint's words, and each name they quote is
// a tool the endpoint lists or an argument of the tool called: select_workspace
// is neither (w37/084). The same call on /mcp answers Render's sentence, which
// names select_workspace, a tool /mcp serves.
func TestMCPCloudAgentsNoWorkspaceNamesOnlyItsTools(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	person := core.Identity{Subject: "person", Method: "session", Human: true}
	cloudAgents := cloudAgentsSessionIdentity(t, srv, person)
	full := mcpSessionIdentity(t, srv, person)
	listed, err := cloudAgents.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	served := map[string]bool{}
	for _, tool := range listed.Tools {
		served[tool.Name] = true
	}
	quoted := regexp.MustCompile("`([^`]*)`")
	refused := 0
	for _, tool := range listed.Tools {
		if _, callerScoped := mcpCallerScopedTools[tool.Name]; callerScoped {
			continue
		}
		call := &mcp.CallToolParams{Name: tool.Name, Arguments: map[string]any{}}
		res, err := cloudAgents.CallTool(context.Background(), call)
		if err != nil {
			t.Fatalf("/mcp/cloud-agents %s: %v", tool.Name, err)
		}
		schema, _ := json.Marshal(tool.InputSchema)
		var arguments struct{ Properties map[string]json.RawMessage }
		if err := json.Unmarshal(schema, &arguments); err != nil {
			t.Fatalf("%s's input schema: %v", tool.Name, err)
		}
		for _, name := range quoted.FindAllStringSubmatch(mcpText(res), -1) {
			if _, argument := arguments.Properties[name[1]]; !served[name[1]] && !argument {
				t.Errorf("/mcp/cloud-agents %s's refusal names `%s`, which that endpoint neither lists nor takes as an argument of %s", tool.Name, name[1], tool.Name)
			}
		}
		if !res.IsError || mcpText(res) != cloudAgentsNoWorkspace {
			t.Errorf("/mcp/cloud-agents %s with no workspaceId = error=%t %q, want %q", tool.Name, res.IsError, mcpText(res), cloudAgentsNoWorkspace)
			continue
		}
		refused++
		requireNoWorkspaceSelected(t, full, tool.Name, map[string]any{})
	}
	if refused < len(agentsessions.CloudAgentsTools) {
		t.Fatalf("only %d of /mcp/cloud-agents' tools refused; the sweep did not reach the toolset's %d", refused, len(agentsessions.CloudAgentsTools))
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
	person, outsider, key := "person-"+run, "outsider-"+run, "key-"+run
	first, err := st.CreateWorkspace(ctx, "first-"+run, store.PlanHobby, person)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), first.ID) })
	second, err := st.CreateWorkspace(ctx, "second-"+run, store.PlanHobby, person)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), second.ID) })
	third, err := st.CreateWorkspace(ctx, "third-"+run, store.PlanHobby, outsider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), third.ID) })
	blueprint := func(tenant, name, status string) string {
		t.Helper()
		bp, err := st.UpsertBlueprint(ctx, store.Blueprint{
			TenantID: tenant, Name: name, Repo: "https://github.com/acme/sole-" + name + "-" + run,
			Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: status,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.BlueprintPublicID(bp.ID)
	}
	viewableBP := blueprint(second.ID, "viewable", store.BlueprintStatusInSync)
	foreignBP := blueprint(third.ID, "foreign", store.BlueprintStatusInSync)
	goneBP := blueprint(first.ID, "gone", "disconnected")
	resolver := tenancy.NewTenantService(st, nil)
	if err := resolver.BindKey(ctx, key, first.ID, ""); err != nil {
		t.Fatal(err)
	}
	const thirdServiceID = "srv-d4th1rd0000000000000"
	cl := fakeClient(
		appWithID("first-web", first.ID, firstServiceID),
		appWithID("second-web", second.ID, secondServiceID),
		appWithID("third-web", third.ID, thirdServiceID),
	)
	srv := NewServer(&core.Base{Client: cl, Namespace: "default", Workspace: resolver}, Deps{Store: st, WorkspaceStore: st, BlueprintsStore: st})

	for _, id := range []core.Identity{
		{Subject: person, Method: "session", Human: true},
		{Subject: person, ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite},
	} {
		cs := mcpSessionIdentity(t, srv, id)
		requireNoWorkspaceSelected(t, cs, "list_services", nil)
		// Render's list_services judges type before it reads the workspace
		// (w37/m971); mode, read the same way, is valid here.
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_services", Arguments: map[string]any{"type": "bogus", "mode": "compact"}})
		if want := `invalid type "bogus": must be one of web_service, static_site, private_service, background_worker, cron_job`; err != nil || !res.IsError || mcpText(res) != want {
			t.Fatalf("%s: list_services type bogus = %v %q, want %q", id.Method, err, mcpText(res), want)
		}
		// w37/021 on real memberships and Blueprint rows: an id nothing
		// holds, a disconnected Blueprint and another tenant's resource answer
		// Render's lookup error; one the caller can view keeps the sentence.
		for _, tc := range []struct {
			tool string
			args map[string]any
			want string
		}{
			{"trigger_deploy", map[string]any{"serviceId": "srv-d4n0b0dy00000000000"}, renderLookupNotFoundFor("trigger_deploy", "srv-d4n0b0dy00000000000")},
			{"trigger_deploy", map[string]any{"serviceId": thirdServiceID}, renderLookupNotFoundFor("trigger_deploy", thirdServiceID)},
			{"trigger_deploy", map[string]any{"serviceId": "third-web"}, renderLookupNotFoundFor("trigger_deploy", "third-web")},
			{"trigger_deploy", map[string]any{"serviceId": firstServiceID}, renderNoWorkspaceFor("trigger_deploy")},
			{"trigger_deploy", map[string]any{"serviceId": "second-web"}, renderNoWorkspaceFor("trigger_deploy")},
			{"plan_blueprint", map[string]any{"blueprintId": "exs-d4n0b0dy00000000000"}, renderLookupNotFoundFor("plan_blueprint", "exs-d4n0b0dy00000000000")},
			{"plan_blueprint", map[string]any{"blueprintId": foreignBP}, renderLookupNotFoundFor("plan_blueprint", foreignBP)},
			{"plan_blueprint", map[string]any{"blueprintId": goneBP}, renderLookupNotFoundFor("plan_blueprint", goneBP)},
			{"plan_blueprint", map[string]any{"blueprintId": viewableBP}, renderNoWorkspaceFor("plan_blueprint")},
			{"update_blueprint", map[string]any{"blueprintId": foreignBP, "name": "x"}, renderLookupNotFoundFor("update_blueprint", foreignBP)},
			{"update_blueprint", map[string]any{"blueprintId": viewableBP, "name": "x"}, renderNoWorkspaceFor("update_blueprint")},
		} {
			if isErr, got := callResult(t, cs, tc.tool, tc.args); !isErr || got != tc.want {
				t.Fatalf("%s: %s %v = error=%t %q, want %q", id.Method, tc.tool, tc.args, isErr, got, tc.want)
			}
		}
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

// readsPast marks a case whose call Render's handler takes up to the
// workspace: it answers the tool's no-workspace sentence.
const readsPast = "(the tool's no-workspace sentence)"

// With no workspace selected and a caller with several, an invalid argument
// Render's handler reads before the workspace answers Render's refusal of it,
// whether bex refuses it in the input schema or in the tool's own check, and
// one it reads after the workspace, forwards to its API unchecked or does not
// read at all answers the sentence (w37/m971, the milestone README's table).
func TestMCPNoWorkspaceRefusesArgumentsInRendersOrder(t *testing.T) {
	srv, base, first, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	envVar := []any{map[string]any{"key": "A", "value": "b"}}
	metric := func(extra map[string]any) map[string]any {
		args := map[string]any{"resourceId": firstServiceID, "metricTypes": []any{"cpu_usage"}}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	const notAService = " is a Postgres database or Key Value instance, not a service. Pass the ID of a service from list_services"
	const blankServiceID = "serviceId is empty. Pass the ID of the service; list_services returns it"
	const notABlueprintID = "blueprintId must be a Blueprint ID starting with exs-"
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_services", map[string]any{"type": "bogus"}, `invalid type "bogus": must be one of web_service, static_site, private_service, background_worker, cron_job`},
		{"list_services", map[string]any{"mode": "tiny"}, `invalid mode "tiny": must be full or compact`},
		{"list_services", map[string]any{"includePreviews": "yes"}, "parameter includePreviews is not of expected type: bool"},

		{"list_projects", map[string]any{"cursor": 7}, "parameter cursor is not of expected type: string"},
		{"list_projects", map[string]any{"limit": "ten"}, readsPast}, // bex's own argument

		{"create_web_service", map[string]any{"name": "web"}, "required parameter not present: runtime"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "plan": "bogus"}, "invalid service plan: bogus"},
		{"create_web_service", map[string]any{"name": 7, "runtime": "docker"}, "parameter name is not of expected type: string"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node"}, "required parameter not present: buildCommand"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "startCommand": 7}, "required parameter not present: buildCommand"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "plan": "bogus"}, "required parameter not present: buildCommand"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "buildCommand": ""}, "required parameter not present: startCommand"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "buildCommand": "npm ci", "startCommand": 7}, "parameter startCommand is not of expected type: string"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "buildCommand": "", "startCommand": ""}, readsPast},
		{"create_web_service", map[string]any{"name": "web", "runtime": "image", "image": "nginx:1"}, readsPast},
		{"create_web_service", map[string]any{"name": "web", "runtime": "cobol"}, "required parameter not present: buildCommand"},    // every runtime but docker reads them
		{"create_web_service", map[string]any{"name": "web", "runtime": "cobol", "buildCommand": "", "startCommand": ""}, readsPast}, // forwarded to Render's API
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "region": "mars"}, readsPast},                      // forwarded too
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "autoDeploy": "maybe"}, readsPast},                 // read after the workspace
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "envVars": "A=b", "plan": "bogus"}, "invalid service plan: bogus"},
		// healthCheckPath is read after region and before name (#318,
		// pkg/service/tools.go at 01fc094); rootDir after the workspace.
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "healthCheckPath": "healthz"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "healthCheckPath": ""}, `healthCheckPath must start with '/', for example '/healthz'; got "". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "healthCheckPath": 7}, "parameter healthCheckPath is not of expected type: string"},
		{"create_web_service", map[string]any{"runtime": "docker", "healthCheckPath": "healthz"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"name": 7, "runtime": "docker", "healthCheckPath": "healthz"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "region": "mars", "healthCheckPath": "healthz"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "plan": "bogus", "healthCheckPath": "healthz"}, "invalid service plan: bogus"},
		{"create_web_service", map[string]any{"runtime": "docker", "plan": "bogus", "healthCheckPath": "healthz"}, "invalid service plan: bogus"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "node", "healthCheckPath": "healthz"}, "required parameter not present: buildCommand"},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "healthCheckPath": "/healthz"}, readsPast},
		{"create_web_service", map[string]any{"name": "web", "runtime": "docker", "rootDir": " /backend"}, readsPast},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "0 * * * *", "rootDir": "  "}, readsPast},
		{"create_static_site", map[string]any{"name": "site", "buildCommand": "make", "rootDir": "/"}, readsPast},

		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "every day"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": ""}, `invalid schedule expression "": empty spec string (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "every day", "plan": "bogus"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "@daily"}, readsPast},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "0 0 31 2 *"}, readsPast},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker"}, "required parameter not present: schedule"},
		{"create_cron_job", map[string]any{"name": "cron", "schedule": "0 * * * *"}, "required parameter not present: runtime"},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "node", "schedule": "0 * * * *"}, "required parameter not present: buildCommand"},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "node", "schedule": "every day"}, "required parameter not present: buildCommand"},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "node", "buildCommand": "", "schedule": "0 * * * *"}, "required parameter not present: startCommand"},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "node", "buildCommand": "", "startCommand": "", "schedule": "0 * * * *"}, readsPast},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "0 * * * *", "plan": "bogus"}, "invalid service plan: bogus"},
		{"create_cron_job", map[string]any{"name": "cron", "runtime": "docker", "schedule": "0 * * * *", "envVars": "A=b"}, readsPast},

		{"create_static_site", map[string]any{"name": "site"}, "required parameter not present: buildCommand"},
		{"create_static_site", map[string]any{}, "required parameter not present: buildCommand"},
		{"create_static_site", map[string]any{"name": 7}, "required parameter not present: buildCommand"},
		{"create_static_site", map[string]any{"name": 7, "buildCommand": "make"}, "parameter name is not of expected type: string"},
		{"create_static_site", map[string]any{"name": "site", "buildCommand": 7}, "parameter buildCommand is not of expected type: string"},
		{"create_static_site", map[string]any{"name": "site", "buildCommand": ""}, readsPast},
		{"create_static_site", map[string]any{"name": "site", "buildCommand": "make", "autoDeploy": "maybe"}, readsPast},

		{"run_cron_job", map[string]any{}, "required parameter not present: serviceId"},
		{"run_cron_job", map[string]any{"serviceId": "srv-x", "cancelActiveRun": "yes"}, "parameter cancelActiveRun is not of expected type: bool"},

		{"cancel_cron_job_run", map[string]any{"serviceId": 7}, "parameter serviceId is not of expected type: string"},
		{"cancel_cron_job_run", map[string]any{"serviceId": firstServiceID, "runId": 7}, readsPast}, // bex's own argument

		{"suspend_service", map[string]any{"serviceId": " "}, blankServiceID},
		{"suspend_service", map[string]any{"serviceId": "dpg-x"}, "dpg-x is a Postgres database, not a service. suspend_service and resume_service work on web services, private services, background workers, static sites, and cron jobs. Suspend or resume a datastore with suspend_postgres, resume_postgres, suspend_keyvalue or resume_keyvalue"},
		{"suspend_service", map[string]any{"serviceId": firstServiceID, "confirm": 7}, readsPast}, // bex's own argument
		{"resume_service", map[string]any{"serviceId": "red-x"}, "red-x is a Key Value instance, not a service. suspend_service and resume_service work on web services, private services, background workers, static sites, and cron jobs. Suspend or resume a datastore with suspend_postgres, resume_postgres, suspend_keyvalue or resume_keyvalue"},

		{"list_environment_variables", map[string]any{"serviceId": ""}, blankServiceID},
		{"list_environment_variables", map[string]any{"serviceId": "dpg-x"}, "dpg-x" + notAService},

		{"update_environment_variables", map[string]any{"serviceId": "srv-x"}, "Environment variables are required"},
		{"update_environment_variables", map[string]any{"serviceId": " ", "envVars": envVar}, blankServiceID},
		{"update_environment_variables", map[string]any{"serviceId": "srv-x", "envVars": "A=b"}, "parameter envVars is not of expected type"},
		{"update_environment_variables", map[string]any{"serviceId": "srv-x", "envVars": envVar, "replace": "yes"}, "parameter replace is not of expected type: bool"},
		{"update_environment_variables", map[string]any{"serviceId": "srv-x", "envVars": envVar, "replace": "yes", "deploy": "no"}, "parameter replace is not of expected type: bool"},
		{"update_environment_variables", map[string]any{"serviceId": firstServiceID, "envVars": envVar, "deploy": "no"}, "parameter deploy is not of expected type: bool"},
		// Render reads deploy after ListEnvVars when replace is not true, and
		// before UpdateEnvVars' lookup when it is (pkg/service/tools.go).
		{"update_environment_variables", map[string]any{"serviceId": "srv-x", "envVars": envVar, "replace": true, "deploy": "no"}, "parameter deploy is not of expected type: bool"},
		{"update_environment_variables", map[string]any{"serviceId": "srv-x", "envVars": envVar, "deploy": "no"}, renderLookupNotFoundFor("update_environment_variables", "srv-x")},

		{"trigger_deploy", map[string]any{"serviceId": "srv-x", "clearCache": 7}, "parameter clearCache is not of expected type: bool"},
		{"trigger_deploy", map[string]any{"serviceId": "srv-x", "clearCache": "yes"}, "bad request: clearCache must be one of clear|do_not_clear"},
		{"trigger_deploy", map[string]any{"serviceId": firstServiceID, "commitId": 7}, readsPast}, // bex's own argument

		{"create_key_value", map[string]any{}, "required parameter not present: name"},
		{"create_key_value", map[string]any{"name": 7}, "parameter name is not of expected type: string"},
		{"create_key_value", map[string]any{"name": "kv", "plan": "bogus"}, readsPast},
		{"create_postgres", map[string]any{"name": 7}, "parameter name is not of expected type: string"},
		{"create_postgres", map[string]any{"name": "pg", "plan": "bogus"}, readsPast},
		{"create_postgres", map[string]any{"name": "pg", "diskSizeGb": "big"}, readsPast},

		{"list_log_label_values", map[string]any{}, "required parameter not present: label"},
		{"list_log_label_values", map[string]any{"label": 7}, "parameter label is not of expected type: string"},
		{"list_log_label_values", map[string]any{"label": "color"}, readsPast}, // forwarded to Render's API
		{"list_log_label_values", map[string]any{"label": "level", "direction": "sideways"}, readsPast},

		{"get_metrics", map[string]any{"metricTypes": []any{"cpu_usage"}}, "resourceId parameter error: required parameter not present: resourceId"},
		{"get_metrics", map[string]any{"resourceId": "srv-x"}, "metricTypes parameter error: required parameter not present: metricTypes"},
		{"get_metrics", map[string]any{"resourceId": "srv-x", "metricTypes": []any{7}}, "metricTypes must be an array of strings"},
		{"get_metrics", map[string]any{"resourceId": "srv-x", "metricTypes": []any{"bogus"}}, "invalid metric type: bogus. Must be one of: cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage"},
		{"get_metrics", map[string]any{"resourceId": "srv-x", "metricTypes": []any{}}, "at least one metric type must be specified"},
		{"get_metrics", metric(map[string]any{"startTime": "yesterday"}), `invalid startTime format, expected RFC3339: parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`},
		{"get_metrics", metric(map[string]any{"cpuUsageAggregationMethod": "P99"}), "invalid cpuUsageAggregationMethod: P99. Must be one of: AVG, MAX, MIN"},
		{"get_metrics", metric(map[string]any{"httpLatencyQuantile": 2}), "invalid httpLatencyQuantile: 2.000000. Must be between 0.0 and 1.0"},
		{"get_metrics", metric(map[string]any{"httpPath": 7}), "httpPath parameter error: parameter httpPath is not of expected type: string"},
		{"get_metrics", map[string]any{"project": "prj-x", "metricTypes": []any{"bogus"}}, "invalid metric type: bogus. Must be one of: cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage"},
		{"get_metrics", metric(map[string]any{"resolution": 5}), readsPast}, // Render's API judges the value
		{"get_metrics", metric(map[string]any{"quantile": 5}), readsPast},   // bex's own alias

		{"list_blueprints", map[string]any{"limit": 500}, "limit must be an integer from 1 to 100"},
		{"list_blueprints", map[string]any{"limit": 1.5}, "limit must be an integer from 1 to 100"},
		{"list_blueprints", map[string]any{"cursor": 7}, "parameter cursor is not of expected type: string"},

		{"create_blueprint", map[string]any{}, "required parameter not present: repoUrl"},
		{"create_blueprint", map[string]any{"repoUrl": "ftp://example.com/sample"}, "repoUrl must be an HTTPS or SSH repository URL starting with https:// or ssh://"},
		{"create_blueprint", map[string]any{"repoUrl": "https://github.com/bex-co/sample", "name": " "}, "name cannot be empty; omit it to use the repository name"},
		{"create_blueprint", map[string]any{"repoUrl": "https://github.com/bex-co/sample", "existingResources": "merge"}, "existingResources must be adopt or create_new"},

		{"get_blueprint", map[string]any{}, "required parameter not present: blueprintId"},
		{"get_blueprint", map[string]any{"blueprintId": 7}, "parameter blueprintId is not of expected type: string"},
		{"get_blueprint", map[string]any{"blueprintId": " "}, notABlueprintID},
		{"get_blueprint", map[string]any{"blueprintId": "x"}, notABlueprintID},
		{"plan_blueprint", map[string]any{"blueprintId": " "}, notABlueprintID},

		{"update_blueprint", map[string]any{"blueprintId": "x", "name": "n"}, notABlueprintID},
		{"update_blueprint", map[string]any{"blueprintId": "exs-x"}, "Provide at least one of name, branch, path, or autoSync."},
		{"update_blueprint", map[string]any{"blueprintId": "exs-x", "branch": " "}, "The branch setting cannot be empty or contain only whitespace. Omit it to keep its current value."},
		{"update_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "path": "../render.yaml"}, readsPast}, // Render's API judges the path

		{"approve_blueprint", map[string]any{"blueprintId": "x"}, notABlueprintID},
		{"approve_blueprint", map[string]any{"blueprintId": "exs-x", "manualEnvVars": []any{map[string]any{"serviceType": "web", "serviceName": "", "key": "A", "value": "b"}}}, "manualEnvVars[0].serviceName cannot be empty"},
		{"approve_blueprint", map[string]any{"blueprintId": "exs-x", "manualEnvVars": []any{map[string]any{"serviceType": "db", "serviceName": "web", "key": "A", "value": "b"}}}, "manualEnvVars[0].serviceType must be one of: web, pserv, worker, cron, buildSource"},
		{"approve_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "syncId": 7}, readsPast}, // bex's own argument
	} {
		want := tc.want
		if want == readsPast {
			want = renderNoWorkspaceFor(tc.tool)
		}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Errorf("%s %v: %v", tc.tool, tc.args, err)
			continue
		}
		if got := mcpText(res); !res.IsError || got != want {
			t.Errorf("%s %v = error=%t %q\nwant %q", tc.tool, tc.args, res.IsError, got, want)
		}
	}
	// Naming a workspace answers the same Render sentences for the w37/022
	// create refusals (missing native commands, missing static buildCommand,
	// invalid cron schedule) before repo is read, and creates nothing.
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"create_web_service", map[string]any{"workspaceId": first.ID, "name": "web", "runtime": "node"}, "required parameter not present: buildCommand"},
		{"create_web_service", map[string]any{"workspaceId": first.ID, "name": "web", "runtime": "node", "buildCommand": ""}, "required parameter not present: startCommand"},
		{"create_cron_job", map[string]any{"workspaceId": first.ID, "name": "cron", "runtime": "node", "schedule": "0 * * * *"}, "required parameter not present: buildCommand"},
		{"create_cron_job", map[string]any{"workspaceId": first.ID, "name": "cron", "runtime": "node", "buildCommand": "", "schedule": "0 * * * *"}, "required parameter not present: startCommand"},
		{"create_cron_job", map[string]any{"workspaceId": first.ID, "name": "cron", "runtime": "docker", "schedule": "every day"}, `invalid schedule expression "every day": expected exactly 5 fields, found 2: [every day] (expected 5 fields: minute hour day-of-month month day-of-week)`},
		{"create_static_site", map[string]any{"workspaceId": first.ID, "name": "site"}, "required parameter not present: buildCommand"},
		// healthCheckPath before name and rootDir, rootDir after the
		// workspace (#318, 01fc094).
		{"create_web_service", map[string]any{"workspaceId": first.ID, "runtime": "docker", "healthCheckPath": "healthz"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"workspaceId": first.ID, "name": 7, "runtime": "docker", "healthCheckPath": ""}, `healthCheckPath must start with '/', for example '/healthz'; got "". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"workspaceId": first.ID, "name": "web", "runtime": "docker", "healthCheckPath": "healthz", "rootDir": "/"}, `healthCheckPath must start with '/', for example '/healthz'; got "healthz". Omit it to create the service without a health check`},
		{"create_web_service", map[string]any{"workspaceId": first.ID, "name": "web", "runtime": "docker", "healthCheckPath": "/healthz", "rootDir": " /backend"}, `rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got "/backend". Omit it to use the repository root`},
		{"create_static_site", map[string]any{"workspaceId": first.ID, "name": "site", "buildCommand": "make", "rootDir": "  "}, `rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got "". Omit it to use the repository root`},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Errorf("%s %v: %v", tc.tool, tc.args, err)
			continue
		}
		if got := mcpText(res); !res.IsError || got != tc.want {
			t.Errorf("%s %v = error=%t %q\nwant %q", tc.tool, tc.args, res.IsError, got, tc.want)
		}
	}
	var apps appv1alpha1.AppList
	if err := base.Client.List(context.Background(), &apps); err != nil || len(apps.Items) != 2 {
		t.Fatalf("after refused creates the cluster holds %d apps (%v), want the fixture's 2", len(apps.Items), err)
	}
}

// Tools whose Render handler reads the workspace first keep refusing before
// any argument: list_logs reads it on its first line (pkg/logs/tools.go:133).
func TestMCPNoWorkspaceBeforeArgumentsWhereRenderReadsItFirst(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	requireNoWorkspaceSelected(t, cs, "list_logs", map[string]any{"direction": "sideways", "limit": 1.5})
	requireNoWorkspaceSelected(t, cs, "list_key_value", map[string]any{"cursor": 7})
	requireNoWorkspaceSelected(t, cs, "delete_service", map[string]any{"serviceId": 7}) // bex's own tools too
}

// mcpReadsWorkspaceFirst are the Render workspace-scoped tools whose handlers
// read the workspace before any argument (render-mcp-server 11c519d:
// pkg/logs/tools.go:133; list_key_value and list_postgres_instances take none).
var mcpReadsWorkspaceFirst = []string{"list_logs", "list_key_value", "list_postgres_instances"}

// mcpReadBeforeWorkspace names only Render's workspace-scoped tools that bex
// registers, and only their upstream arguments or a declared stand-in; every
// other such tool reads the workspace first or never.
func TestMCPReadBeforeWorkspaceTableIsRenders(t *testing.T) {
	pin, err := renderMCPPin()
	if err != nil {
		t.Fatal(err)
	}
	srv, _, _, _ := soleWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, tool := range listed.Tools {
		registered[tool.Name] = true
	}
	for name, row := range mcpReadBeforeWorkspace {
		up, ok := pin.Tool(name)
		if !ok || !slices.Contains(up.Args, "workspaceId") || !registered[name] {
			t.Errorf("mcpReadBeforeWorkspace names %s: in Render's pin %t, workspace-scoped there %t, registered %t", name, ok, slices.Contains(up.Args, "workspaceId"), registered[name])
			continue
		}
		for _, arg := range row {
			if !slices.Contains(up.Args, arg) {
				t.Errorf("mcpReadBeforeWorkspace[%s] names %s, which Render's tool does not take", name, arg)
			}
		}
		if first := renderReadsFirst[name]; len(first) > 0 && slices.Contains(row, first[0]) {
			for _, standIn := range first[1:] {
				if !mcpReadsBeforeWorkspace(name, standIn) {
					t.Errorf("%s's stand-in %s for %s is not read before the workspace", name, standIn, first[0])
				}
			}
		}
	}
	for _, up := range pin.Tools {
		if !slices.Contains(up.Args, "workspaceId") || !registered[up.Name] {
			continue
		}
		_, readsFirst := mcpReadBeforeWorkspace[up.Name]
		_, free := mcpWorkspaceFreeTools[up.Name]
		if !readsFirst && !free && !slices.Contains(mcpReadsWorkspaceFirst, up.Name) {
			t.Errorf("Render's %s is in none of mcpReadBeforeWorkspace, mcpWorkspaceFreeTools and mcpReadsWorkspaceFirst", up.Name)
		}
	}
	if !mcpReadsBeforeWorkspace("get_metrics", "project") || mcpReadsBeforeWorkspace("list_log_label_values", "resource") {
		t.Error("a stand-in counts only where the argument it stands in for is read before the workspace")
	}
	for name, lookup := range mcpLookupBeforeWorkspace {
		if row := mcpReadBeforeWorkspace[name]; !slices.Contains(row, lookup.arg) {
			t.Errorf("mcpLookupBeforeWorkspace[%s] looks up %s, which mcpReadBeforeWorkspace[%s] does not read first", name, lookup.arg, name)
		}
	}
}

// The handler of a call the gate lets through with no workspace never runs:
// the tool's own check sees only the arguments Render reads first, and the
// call answers its refusal or the sentence (w37/m971).
func TestMCPNoWorkspaceRefusalNeverRunsTheHandler(t *testing.T) {
	type kvArgs struct {
		Name string `json:"name"`
		Plan string `json:"plan,omitempty"`
	}
	var ran bool
	var checked []kvArgs
	srv := mcp.NewServer(&mcp.Implementation{Name: "stub", Version: "0"}, nil)
	mcputil.AddTool(srv, &mcp.Tool{Name: "create_key_value"}, func(context.Context, *mcp.CallToolRequest, kvArgs) (*mcp.CallToolResult, any, error) {
		ran = true
		return mcputil.RenderPlainText("created")
	}, func(in kvArgs) error {
		checked = append(checked, in)
		if in.Name == "taken" {
			return core.BadRequestSentence("name taken")
		}
		return nil
	})
	base := &core.Base{
		Workspace: fakeWorkspace{"person": "tea-a"},
		MemberWorkspaceIDs: func(context.Context, core.Identity) ([]string, error) {
			return []string{"tea-a", "tea-b"}, nil
		},
	}
	srv.AddReceivingMiddleware(mcpArgumentRefusal(""))
	srv.AddReceivingMiddleware(mcpWorkspaceMiddleware(mcpWorkspaceGate{base: base}, nil))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "person", Method: "session", Human: true})
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"name": "kv", "plan": "bogus"}, renderNoWorkspace},
		{map[string]any{"name": "taken"}, "name taken"},
		{map[string]any{"name": 7, "plan": 7}, "parameter name is not of expected type: string"},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: tc.args})
		if err != nil || !res.IsError || mcpText(res) != tc.want {
			t.Fatalf("create_key_value %v = %v %q, want %q", tc.args, err, mcpText(res), tc.want)
		}
	}
	if ran {
		t.Fatal("the handler ran for a call that names no workspace")
	}
	if len(checked) != 2 || checked[0] != (kvArgs{Name: "kv"}) {
		t.Fatalf("the check saw %+v, want the two schema-valid calls with plan, read after the workspace, dropped", checked)
	}
	// A named workspace runs the handler as before.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: map[string]any{"name": "kv", "workspaceId": "tea-a"}})
	if err != nil || res.IsError || !ran {
		t.Fatalf("create_key_value in tea-a = %v %q ran=%t, want the handler's answer", err, mcpText(res), ran)
	}
}

// Render's session-store refusal (#292) copied verbatim from upstream
// pkg/workspace/tools.go rather than from bex's helper, so a change to bex's
// wording fails here (w37/023).
func renderSessionWorkspaceReadFailed(cause string) string {
	return "could not read the session's selected workspace: " + cause + ". " +
		"Retry the call, or pass the `workspaceId` the user confirmed"
}

const firstCronID = "crn-d4f1rst0000000000000"

type failingMCPSessions struct {
	err   error
	reads int
}

func (f *failingMCPSessions) MCPSessionWorkspace(context.Context, string, string, time.Time) (string, error) {
	f.reads++
	return "", f.err
}

func (f *failingMCPSessions) SetMCPSessionWorkspace(context.Context, string, string, string, time.Time) error {
	return f.err
}

// twoWorkspacesServer has two workspaces "person" belongs to and wires what the
// by-id read tools need to answer: the first runs a service and a cron job, the
// second a service with an environment variable, a Postgres with a read replica,
// a Key Value and a Blueprint. "solo", "key-1" (an API key) and "reader", whose
// role only views, belong to the first alone.
func twoWorkspacesServer(t *testing.T) (srv *Server, base *core.Base, first, second store.Tenant) {
	t.Helper()
	st := newFakeWSStore()
	first = mustCreate(t, st, "first", "hobby", "person")
	second = mustCreate(t, st, "second", "hobby", "person")
	st.addMember(first.ID, "solo", "admin")
	st.addMember(first.ID, "key-1", "developer")
	st.addMember(first.ID, "reader", "viewer")

	secondDB := ownedDB(secondPostgresID, second.ID)
	secondDB.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "read1"}}
	secondWeb := appWithID("second-web", second.ID, secondServiceID)
	secondWeb.Spec.Env = []appv1alpha1.EnvVar{{Name: "SECOND_ONLY", Value: "secret"}}
	firstCron := appWithID("first-cron", first.ID, firstCronID)
	firstCron.Spec.Type, firstCron.Spec.Schedule = appv1alpha1.TypeCronJob, "0 * * * *"
	base = &core.Base{
		Client: fakeClient(
			appWithID("first-web", first.ID, firstServiceID), firstCron,
			secondWeb, secondDB, ownedKV(secondKeyValueID, second.ID),
		),
		Namespace: "default",
		Workspace: &apiFakeResolver{store: st},
		Authz:     onlyViews{subject: "reader"},
	}
	srv = NewServer(base, Deps{
		WorkspaceStore: st,
		BlueprintsStore: &blueprintPlanFixtureStore{blueprintFixtureStore: &blueprintFixtureStore{rows: map[string]store.Blueprint{
			secondBlueprintKey: {ID: secondBlueprintKey, TenantID: second.ID, Name: "stack", Repo: "https://github.com/acme/stack", Branch: "main", Path: "render.yaml", Status: store.BlueprintStatusInSync},
		}}},
		DeployStore:     &deployFilterStore{},
		Secrets:         newMemSecretStore(),
		PodLogs:         staticLogs(map[string][]string{}),
		LogLabelValues:  func(context.Context, string, string, logs.LogQuery) ([]string, error) { return []string{"info"}, nil },
		ResourceMetrics: func(context.Context, string, string) ([]metrics.PodResourceUsage, error) { return nil, nil },
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return nil, nil
		},
		DatastoreResource: func(context.Context, metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			return nil, nil
		},
	})
	return srv, base, first, second
}

// onlyViews refuses one subject every relation but can_view, as a role with
// less than a tool asks for, and allows everything else.
type onlyViews struct{ subject string }

func (v onlyViews) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	return subject != "user:"+v.subject || relation == core.RelCanView, nil
}

// Ids nothing holds.
const (
	nowhereServiceID   = "srv-c0000000000000000000"
	nowherePostgresID  = "dpg-c0000000000000000000"
	nowhereKeyValueID  = "red-c0000000000000000000"
	nowhereBlueprintID = "exs-c0000000000000000000"
	nowhereDeployID    = "dep-c0000000000000000000"
	nowhereCronRunID   = "crr-c0000000000000000000"
)

// TestMCPInfersNoWorkspaceFromANamedResource is Render's live read of its
// hosted MCP server with no workspace selected and none named, by a caller with
// two (2026-12-30, w6/500): a tool that needs a workspace asks for one whatever
// resource the call names, one of either workspace's, both's, or one that
// exists nowhere, and one that needs none serves a resource of either. The
// upstream flag that would infer it, resource-workspace, is declined in the
// pin. bex's own read tools ask as Render's do, and naming the workspace the
// sentence asks for serves each call.
func TestMCPInfersNoWorkspaceFromANamedResource(t *testing.T) {
	srv, _, _, second := twoWorkspacesServer(t)
	blueprint := ids.BlueprintPublicID(secondBlueprintKey)
	type args = map[string]any
	cpu := []any{"cpu_usage"}
	for _, id := range []core.Identity{
		{Subject: "person", Method: "session", Human: true},
		{Subject: "person", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive},
	} {
		t.Run(id.Method, func(t *testing.T) {
			cs := mcpSelectingSession(t, srv, id)
			for _, tc := range []struct {
				tool   string
				args   args
				served bool // in the second workspace, once named
			}{
				{"list_logs", args{"resource": []any{secondServiceID}}, true},
				{"list_logs", args{"resource": []any{secondServiceID, secondPostgresID, secondKeyValueID}}, true},
				{"list_logs", args{"resource": []any{firstServiceID, secondServiceID}}, false},
				{"list_logs", args{"resource": []any{nowhereServiceID}}, false},
				{"list_logs", args{"resource": []any{}}, false},
				{"list_log_label_values", args{"label": "level", "resource": []any{secondServiceID}}, true},
				{"list_log_label_values", args{"label": "level", "resource": []any{nowhereServiceID}}, false},
				{"get_metrics", args{"resourceId": secondServiceID, "metricTypes": cpu}, true},
				{"get_metrics", args{"resourceId": secondPostgresID + "-ro-read1", "metricTypes": cpu}, true},
				{"get_metrics", args{"resourceId": nowherePostgresID, "metricTypes": cpu}, false},
				{"list_environment_variables", args{"serviceId": secondServiceID}, true},
				{"list_environment_variables", args{"serviceId": " " + secondServiceID + " "}, true},
				{"get_blueprint", args{"blueprintId": blueprint}, true},
				{"get_blueprint", args{"blueprintId": " " + blueprint + " "}, true},
				{"get_blueprint", args{"blueprintId": secondBlueprintKey}, true},
				// bex's own.
				{"list_env_vars", args{"serviceId": secondServiceID}, true},
				{"list_env_vars", args{"serviceId": nowhereServiceID}, false},
				{"list_custom_domains", args{"serviceId": secondServiceID}, true},
				{"get_postgres_logs", args{"postgresId": secondPostgresID}, true},
				{"get_key_value_logs", args{"keyValueId": secondKeyValueID}, true},
				{"get_datastore_metrics", args{"kind": "database", "resource": secondPostgresID, "metricTypes": []any{"cpu"}}, true},
			} {
				requireNoWorkspaceRefusal(t, cs, tc.tool, tc.args, renderNoWorkspaceFor(tc.tool))
				tc.args["workspaceId"] = second.ID
				if failed, got := callResult(t, cs, tc.tool, tc.args); failed == tc.served {
					t.Errorf("%s %v = error=%t %q, want served=%t", tc.tool, tc.args, failed, got, tc.served)
				}
			}
			for _, tc := range []struct {
				tool, arg string
				ids       []string
			}{
				{"get_service", "serviceId", []string{firstServiceID, secondServiceID}},
				{"list_deploys", "serviceId", []string{firstServiceID, secondServiceID}},
				{"get_postgres", "postgresId", []string{secondPostgresID, secondPostgresID + "-ro-read1"}},
				{"get_key_value", "keyValueId", []string{secondKeyValueID}},
			} {
				for _, id := range tc.ids {
					if failed, got := callResult(t, cs, tc.tool, args{tc.arg: id}); failed {
						t.Errorf("%s(%s) with no workspace = %q, want the resource", tc.tool, id, got)
					}
				}
			}
			requireNothingSelected(t, cs)
		})
	}
}

// TestRenderMCPByIDToolsAnswerAMissingResource is Render's live read of its
// hosted MCP server's by-id read tools (2026-12-30, w6/500): each relays its
// REST read's 404, in the same words with no workspace selected, one named and
// one selected, for a caller with several workspaces and with one. Its by-id
// writes make the same lookups first (render-mcp-server bb083ca; the writes
// were not called, w6/526). get_metrics answers its status alone, once a
// workspace is chosen, and names the id for one the call names, a blank one
// included (read live 2026-12-31, w6/527; beside a named workspace Render meets
// "" with a fault of its own and " " with this answer). A resource the
// caller may not see answers as one that exists nowhere, and an id that is not
// made of an id's characters, which Render repeats, is left out (ADR006).
func TestRenderMCPByIDToolsAnswerAMissingResource(t *testing.T) {
	srv, _, first, _ := twoWorkspacesServer(t)
	variables := []any{map[string]any{"key": "A", "value": "b"}}
	const relayed = "received response code 404: not found"
	type args = map[string]any
	for _, caller := range []struct {
		name, subject   string
		named, selected bool
		hides           bool // the second workspace from this caller
	}{
		{"in several workspaces", "person", false, false, false},
		{"in several, naming one", "person", true, false, false},
		{"in several, one selected", "person", false, true, false},
		{"in one workspace", "solo", false, false, true},
		{"in one, naming it", "solo", true, false, true},
		{"in one, selected", "solo", false, true, true},
	} {
		cs := mcpSelectingSession(t, srv, core.Identity{Subject: caller.subject, Method: "session", Human: true})
		if caller.selected {
			selectWorkspace(t, cs, first.ID)
		}
		for _, tc := range []struct {
			tool   string
			args   args
			want   string
			hidden bool
		}{
			{"get_service", args{"serviceId": nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"get_service", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"get_service", args{"serviceId": "no-such-service"}, ": service: no-such-service", false},
			{"get_service", args{"serviceId": "dpg-abc"}, ": service: dpg-abc", false},
			{"get_service", args{"serviceId": "srv-A<b"}, ": service", false},
			{"list_environment_variables", args{"serviceId": " " + nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"list_environment_variables", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"list_environment_variables", args{"serviceId": "no-such-service"}, ": service: no-such-service", false},
			{"list_environment_variables", args{"serviceId": "wfl-c0000000000000000000"}, ": service: wfl-c0000000000000000000", false},
			{"get_deploy", args{"serviceId": firstServiceID, "deployId": nowhereDeployID}, ": deploy " + nowhereDeployID + " for service " + firstServiceID, false},
			{"get_deploy", args{"serviceId": nowhereServiceID, "deployId": nowhereDeployID}, ": deploy " + nowhereDeployID + " for service " + nowhereServiceID, false},
			{"get_deploy", args{"serviceId": secondServiceID, "deployId": nowhereDeployID}, ": deploy " + nowhereDeployID + " for service " + secondServiceID, true},
			{"get_deploy", args{"serviceId": firstServiceID, "deployId": "A<b"}, ": deploy for service " + firstServiceID, false},
			{"get_postgres", args{"postgresId": nowherePostgresID}, ": " + nowherePostgresID, false},
			{"get_postgres", args{"postgresId": secondPostgresID}, ": " + secondPostgresID, true},
			{"get_postgres", args{"postgresId": secondPostgresID + "-ro-nope"}, ": " + secondPostgresID + "-ro-nope", true},
			{"get_postgres", args{"postgresId": nowhereServiceID}, ": " + nowhereServiceID, false},
			{"get_postgres", args{"postgresId": "dpg-A<b"}, "", false},
			{"query_render_postgres", args{"postgresId": nowherePostgresID, "sql": "select 1"}, ": " + nowherePostgresID, false},
			{"query_render_postgres", args{"postgresId": secondPostgresID, "sql": "select 1"}, ": " + secondPostgresID, true},
			{"get_key_value", args{"keyValueId": nowhereKeyValueID}, ": redisDB: " + nowhereKeyValueID, false},
			{"get_key_value", args{"keyValueId": secondKeyValueID}, ": redisDB: " + secondKeyValueID, true},
			{"get_key_value", args{"keyValueId": "red-A<b"}, ": redisDB", false},
			{"get_blueprint", args{"blueprintId": " " + nowhereBlueprintID}, ": " + nowhereBlueprintID, false},
			{"get_blueprint", args{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}, ": " + ids.BlueprintPublicID(secondBlueprintKey), true},
			// The writes.
			{"trigger_deploy", args{"serviceId": nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"trigger_deploy", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"trigger_deploy", args{"serviceId": "srv-A<b"}, ": service", false},
			{"suspend_service", args{"serviceId": " " + nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"suspend_service", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"resume_service", args{"serviceId": " " + nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"resume_service", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"run_cron_job", args{"serviceId": nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"run_cron_job", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"cancel_cron_job_run", args{"serviceId": nowhereServiceID}, ": service: " + nowhereServiceID, false},
			{"cancel_cron_job_run", args{"serviceId": secondServiceID}, ": service: " + secondServiceID, true},
			{"cancel_cron_job_run", args{"serviceId": nowhereServiceID, "runId": nowhereCronRunID}, ": service: " + nowhereServiceID, false},
			{"update_environment_variables", args{"serviceId": " " + nowhereServiceID, "envVars": variables}, ": service: " + nowhereServiceID, false},
			{"update_environment_variables", args{"serviceId": secondServiceID, "envVars": variables, "deploy": false}, ": service: " + secondServiceID, true},
			{"update_environment_variables", args{"serviceId": "no-such-service", "envVars": variables}, ": resource not found: no-such-service", false},
			{"update_environment_variables", args{"serviceId": "no-such-service", "envVars": variables, "replace": true}, ": service: no-such-service", false},
			{"plan_blueprint", args{"blueprintId": " " + nowhereBlueprintID}, ": " + nowhereBlueprintID, false},
			{"plan_blueprint", args{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}, ": " + ids.BlueprintPublicID(secondBlueprintKey), true},
			{"approve_blueprint", args{"blueprintId": " " + nowhereBlueprintID}, ": " + nowhereBlueprintID, false},
			{"approve_blueprint", args{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}, ": " + ids.BlueprintPublicID(secondBlueprintKey), true},
			{"update_blueprint", args{"blueprintId": " " + nowhereBlueprintID, "autoSync": false}, ": " + nowhereBlueprintID, false},
			{"update_blueprint", args{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "autoSync": false}, ": " + ids.BlueprintPublicID(secondBlueprintKey), true},
		} {
			if tc.hidden && !caller.hides {
				continue
			}
			if caller.named {
				tc.args["workspaceId"] = first.ID
			}
			want := relayed + tc.want
			if tc.tool == "update_blueprint" {
				want = "The Blueprint could not be retrieved: " + want + ". This call did not update it or start planning."
			}
			if failed, got := callResult(t, cs, tc.tool, tc.args); !failed || got != want {
				t.Errorf("a caller %s: %s %v = error=%t %q, want %q", caller.name, tc.tool, tc.args, failed, got, want)
			}
		}

		missing := []string{nowhereServiceID, "crn-c0000000000000000000", nowherePostgresID, nowherePostgresID + "-ro-read1", nowhereKeyValueID, "no-such-service", nowhereDeployID, "", " "}
		if caller.hides {
			missing = append(missing, secondServiceID, secondPostgresID, secondKeyValueID)
		}
		for _, id := range missing {
			for _, metricType := range renderMetricTypes {
				// Render reads the metrics in turn and answers the first's refusal.
				call := args{"resourceId": id, "metricTypes": []any{metricType, "cpu_usage"}}
				want := renderMetricsNotFoundFor(metricType)
				switch {
				case caller.named:
					call["workspaceId"] = first.ID
					want = renderResourceNotFound(id)
				case !caller.hides && !caller.selected:
					want = renderNoWorkspaceFor("get_metrics")
				}
				if failed, got := callResult(t, cs, "get_metrics", call); !failed || got != want {
					t.Errorf("a caller %s: get_metrics %v = error=%t %q, want %q", caller.name, call, failed, got, want)
				}
			}
		}
	}
}

// TestRenderMCPCancelRelaysOnlyTheServices404 holds a missing cron run to its
// own words: relayed as the service's 404, it would tell an agent that the
// service it named is gone (w6/526).
func TestRenderMCPCancelRelaysOnlyTheServices404(t *testing.T) {
	srv, _, _, _ := twoWorkspacesServer(t)
	cs := mcpSelectingSession(t, srv, core.Identity{Subject: "solo", Method: "session", Human: true})
	failed, got := callResult(t, cs, "cancel_cron_job_run", map[string]any{"serviceId": firstCronID, "runId": nowhereCronRunID})
	if want := "cron run \"" + nowhereCronRunID + "\" was not found"; !failed || !strings.Contains(got, want) {
		t.Errorf("cancel_cron_job_run of a missing run = error=%t %q, want %q", failed, got, want)
	}
}

// TestMCPHidesAResourceTheCallerMayNotSee calls every tool that names a
// resource with one of a workspace the caller is not in and with one that
// exists nowhere, and holds the two answers to the same words (w6/500):
// whether or not the caller's role holds what the tool asks for, and with the
// caller's workspace left out, named and selected.
func TestMCPHidesAResourceTheCallerMayNotSee(t *testing.T) {
	srv, _, first, _ := twoWorkspacesServer(t)
	hidden := map[string]string{
		"serviceId": secondServiceID, "postgresId": secondPostgresID, "keyValueId": secondKeyValueID,
		"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "resourceId": secondServiceID, "resource": secondServiceID,
	}
	nowhere := map[string]string{
		"serviceId": nowhereServiceID, "postgresId": nowherePostgresID, "keyValueId": nowhereKeyValueID,
		"blueprintId": nowhereBlueprintID, "resourceId": nowhereServiceID, "resource": nowhereServiceID,
	}
	for _, caller := range []core.Identity{
		{Subject: "solo", Method: "session", Human: true},
		{Subject: "reader", Method: "session", Human: true},
		keyOf("key-1"),
	} {
		for _, mode := range []string{"left out", "named", "selected"} {
			cs := mcpSelectingSession(t, srv, caller)
			if mode == "selected" {
				selectWorkspace(t, cs, first.ID)
			}
			listed, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			checked := 0
			for _, tool := range listed.Tools {
				args, arg := namedResourceCall(t, tool)
				if arg == "" {
					continue
				}
				checked++
				answer := func(ids map[string]string) string {
					call := maps.Clone(args)
					call[arg] = ids[arg]
					if arg == "resource" && tool.Name != "get_datastore_metrics" {
						call[arg] = []any{ids[arg]}
					}
					if mode == "named" {
						call["workspaceId"] = first.ID
					}
					_, text := callResult(t, cs, tool.Name, call)
					return strings.ReplaceAll(text, ids[arg], "<id>")
				}
				if got, want := answer(hidden), answer(nowhere); got != want {
					t.Errorf("%s, workspace %s: %s of another workspace's %s = %q, and of one that exists nowhere %q", caller.Subject, mode, tool.Name, arg, got, want)
				}
			}
			if checked < 90 {
				t.Fatalf("the sweep called %d tools; it did not reach the registry", checked)
			}
		}
	}
}

// namedResourceCall is a call of tool with a value for each argument it
// requires, and the first argument that names a resource, "" when none does.
func namedResourceCall(t *testing.T, tool *mcp.Tool) (args map[string]any, resource string) {
	t.Helper()
	raw, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Type any
			Enum []any
		}
		Required []string
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	args = map[string]any{}
	for _, name := range schema.Required {
		switch property := schema.Properties[name]; {
		case len(property.Enum) > 0:
			args[name] = property.Enum[0]
		case name == "metricTypes":
			args[name] = []any{"cpu_usage"}
		case name == "label":
			args[name] = "level"
		case property.Type == "array":
			args[name] = []any{}
		case property.Type == "number", property.Type == "integer":
			args[name] = 1
		case property.Type == "boolean":
			args[name] = false
		case property.Type == "object":
			args[name] = map[string]any{}
		default:
			args[name] = "x"
		}
	}
	for _, name := range append(slices.Clone(mcpResourceArguments), "resource") {
		if _, ok := schema.Properties[name]; ok {
			return args, name
		}
	}
	return args, ""
}

// Mirrors render-mcp-server pkg/workspace/tools_test.go TestScopeToolsFailsOnSessionStoreErrors:
// an unreadable session store is not "no workspace selected". Every
// workspace-scoped call without an explicit workspaceId — including
// workspace-free get_service and a sole-workspace caller — fails in the
// resolver with Render's sentence (sanitized); naming workspaceId bypasses the
// session store and succeeds (w37/023).
func TestMCPSessionStoreErrorFailsInResolver(t *testing.T) {
	srv, base, first, _ := twoWorkspacesServer(t)
	broken := &failingMCPSessions{err: errors.New("postgres://user:secret@10.0.0.9/bex down")}
	srv.mcpSessions = broken
	memberLookups := 0
	base.MemberWorkspaceIDs = func(context.Context, core.Identity) ([]string, error) {
		memberLookups++
		return []string{first.ID}, nil
	}

	want := renderSessionWorkspaceReadFailed("internal error")
	for _, caller := range []core.Identity{
		person,
		{Subject: "solo", Method: "session", Human: true},
	} {
		cs := mcpSelectingSession(t, srv, caller)
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"list_services", nil},
			{"list_environment_variables", map[string]any{"serviceId": firstServiceID}},
			{"get_service", map[string]any{"serviceId": firstServiceID}},
			{"trigger_deploy", map[string]any{"serviceId": firstServiceID}},
		} {
			failed, got := callResult(t, cs, tc.tool, tc.args)
			if !failed || got != want || strings.Contains(got, "secret") {
				t.Errorf("%s %s without workspaceId = error=%t %q, want %q", caller.Subject, tc.tool, failed, got, want)
			}
		}
		if memberLookups != 0 {
			t.Fatalf("session read failure ran %d membership lookups, want 0", memberLookups)
		}
		// Passing explicit workspaceId bypasses the broken session store.
		readsBefore := broken.reads
		if got := callTool[struct{ ID string }](t, cs, "get_service", map[string]any{"serviceId": firstServiceID, "workspaceId": first.ID}); got.ID != firstServiceID {
			t.Fatalf("%s get_service with workspaceId = %+v", caller.Subject, got)
		}
		if broken.reads != readsBefore {
			t.Fatalf("explicit workspaceId read the session store (%d -> %d)", readsBefore, broken.reads)
		}
	}
}

// TestMCPInfersNoWorkspaceOnRealMemberships runs the rule over REAL Postgres
// memberships and Blueprint rows (tenancy.Service + PGStore.BlueprintWorkspace):
// a resource a call names chooses no workspace, a disconnected Blueprint reads
// as absent, and one of a workspace the caller is not in as one that exists
// nowhere (w6/500).
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	  go test ./internal/api -run TestMCPInfersNoWorkspaceOnRealMemberships -v
func TestMCPInfersNoWorkspaceOnRealMemberships(t *testing.T) {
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
	personSub, outsiderSub := "person-"+run, "outsider-"+run
	var tenants []store.Tenant
	for _, w := range []struct{ name, owner string }{{"first-", personSub}, {"second-", personSub}, {"own-", outsiderSub}} {
		tenant, err := st.CreateWorkspace(ctx, w.name+run, store.PlanHobby, w.owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		tenants = append(tenants, tenant)
	}
	first, second := tenants[0], tenants[1]
	liveBP, err := st.UpsertBlueprint(ctx, store.Blueprint{
		TenantID: second.ID, Name: "live-" + run, Repo: "https://github.com/acme/live-" + run,
		Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: store.BlueprintStatusInSync,
	})
	if err != nil {
		t.Fatal(err)
	}
	goneBP, err := st.UpsertBlueprint(ctx, store.Blueprint{
		TenantID: second.ID, Name: "gone-" + run, Repo: "https://github.com/acme/gone-" + run,
		Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: store.BlueprintStatusInSync,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DisconnectBlueprint(ctx, goneBP.ID, second.ID); err != nil {
		t.Fatal(err)
	}

	cl := fakeClient(appWithID("first-web", first.ID, firstServiceID), appWithID("second-web", second.ID, secondServiceID))
	srv := NewServer(&core.Base{Client: cl, Namespace: "default", Workspace: tenancy.NewTenantService(st, nil)},
		Deps{Store: st, WorkspaceStore: st, BlueprintsStore: st, PodLogs: staticLogs(map[string][]string{})})

	livePublic := ids.BlueprintPublicID(liveBP.ID)
	gonePublic := ids.BlueprintPublicID(goneBP.ID)
	personCS := mcpSelectingSession(t, srv, core.Identity{Subject: personSub, Method: "session", Human: true})

	// Tools that need a workspace ask for one, whatever resource names it.
	requireNoWorkspaceSelected(t, personCS, "get_blueprint", map[string]any{"blueprintId": livePublic})
	requireNoWorkspaceSelected(t, personCS, "plan_blueprint", map[string]any{"blueprintId": livePublic})
	requireNoWorkspaceSelected(t, personCS, "list_logs", map[string]any{"resource": []any{secondServiceID}})
	requireNoWorkspaceSelected(t, personCS, "list_logs", map[string]any{"resource": []any{firstServiceID, secondServiceID}})
	if got := callTool[struct{ Name string }](t, personCS, "get_blueprint", map[string]any{"blueprintId": livePublic, "workspaceId": second.ID}); got.Name != "live-"+run {
		t.Fatalf("get_blueprint(%s) in %s = %+v", livePublic, second.ID, got)
	}
	// One that needs none finds the service in either workspace.
	for _, id := range []string{firstServiceID, secondServiceID} {
		if got := callTool[struct{ ID string }](t, personCS, "get_service", map[string]any{"serviceId": id}); got.ID != id {
			t.Fatalf("get_service(%s) = %+v", id, got)
		}
	}
	requireNothingSelected(t, personCS)

	outsiderCS := mcpSessionIdentity(t, srv, core.Identity{Subject: outsiderSub, Method: "session", Human: true})
	for _, tc := range []struct {
		cs   *mcp.ClientSession
		tool string
		args map[string]any
		want string
	}{
		{personCS, "get_blueprint", map[string]any{"blueprintId": gonePublic}, renderLookupNotFoundFor("get_blueprint", gonePublic)},
		{outsiderCS, "get_blueprint", map[string]any{"blueprintId": livePublic}, renderLookupNotFoundFor("get_blueprint", livePublic)},
		{outsiderCS, "get_blueprint", map[string]any{"blueprintId": gonePublic}, renderLookupNotFoundFor("get_blueprint", gonePublic)},
		{outsiderCS, "get_service", map[string]any{"serviceId": secondServiceID}, renderLookupNotFoundFor("get_service", secondServiceID)},
	} {
		if failed, got := callResult(t, tc.cs, tc.tool, tc.args); !failed || got != tc.want {
			t.Errorf("%s %v = error=%t %q, want %q", tc.tool, tc.args, failed, got, tc.want)
		}
	}
}

// With no workspace selected and a caller with several, Render's by-id write
// tools, list_environment_variables and get_blueprint look the resource up
// before validate.WorkspaceMatches reads the workspace (render-mcp-server
// 7466ded, w37/021): an id nothing holds, one held in a workspace the caller
// cannot view and a deleting service answer Render's lookup error, an id the
// caller can view keeps the no-workspace sentence, and nothing runs.
func TestMCPNoWorkspaceByIDLookupAnswersRendersError(t *testing.T) {
	st := newFakeWSStore()
	first := mustCreate(t, st, "first", "hobby", "person")
	second := mustCreate(t, st, "second", "hobby", "person")
	third := mustCreate(t, st, "third", "hobby", "stranger")
	st.addMember(first.ID, "blind", "admin")
	st.addMember(second.ID, "blind", "viewer")

	const (
		thirdServiceID    = "srv-d4th1rd0000000000000"
		deletingServiceID = "srv-d4d3l3t3000000000000"
		missingServiceID  = "srv-d4n0b0dy000000000000"
		firstBlueprintKey = "blp-d4f1rst0000000000000"
		thirdBlueprintKey = "blp-d4th1rd0000000000000"
		missingBlueprint  = "exs-d4n0b0dy000000000000"
	)
	secondApp := appWithID("second-web", second.ID, secondServiceID)
	secondApp.Spec.DisplayName = "Second Display"
	deletingApp := appWithID("deleting-web", first.ID, deletingServiceID)
	now := metav1.NewTime(time.Now())
	deletingApp.DeletionTimestamp = &now
	deletingApp.Finalizers = []string{"app.bex.co/cleanup"}
	cl := fakeClient(appWithID("first-web", first.ID, firstServiceID), secondApp, appWithID("third-web", third.ID, thirdServiceID), deletingApp)
	blueprints := &blueprintFixtureStore{rows: map[string]store.Blueprint{
		firstBlueprintKey:  {ID: firstBlueprintKey, TenantID: first.ID, Name: "first-stack", Status: store.BlueprintStatusInSync},
		secondBlueprintKey: {ID: secondBlueprintKey, TenantID: second.ID, Name: "second-stack", Status: store.BlueprintStatusInSync},
		thirdBlueprintKey:  {ID: thirdBlueprintKey, TenantID: third.ID, Name: "third-stack", Status: store.BlueprintStatusInSync},
	}}
	base := &core.Base{
		Client: cl, Namespace: "default",
		Workspace: &apiFakeResolver{store: st},
		Authz:     denyViewIn{subject: "blind", workspace: second.ID},
	}
	srv := NewServer(base, Deps{WorkspaceStore: st, BlueprintsStore: blueprints})

	serviceCall := func(tool, id string, extra map[string]any) map[string]any {
		args := map[string]any{"serviceId": id}
		if tool == "update_environment_variables" {
			args["envVars"] = []any{map[string]any{"key": "A", "value": "b"}}
		}
		maps.Copy(args, extra)
		return args
	}
	blueprintCall := func(tool, id string) map[string]any {
		args := map[string]any{"blueprintId": id}
		if tool == "update_blueprint" {
			args["autoSync"] = false
		}
		return args
	}
	serviceTools := []string{
		"run_cron_job", "cancel_cron_job_run", "suspend_service", "resume_service",
		"update_environment_variables", "trigger_deploy", "list_environment_variables",
	}
	blueprintTools := []string{"plan_blueprint", "approve_blueprint", "update_blueprint", "get_blueprint"}
	if got := len(serviceTools) + len(blueprintTools); got != len(mcpLookupBeforeWorkspace) {
		t.Fatalf("the test covers %d tools, mcpLookupBeforeWorkspace has %d", got, len(mcpLookupBeforeWorkspace))
	}
	for _, caller := range []core.Identity{
		{Subject: "person", Method: "session", Human: true},
		{Subject: "person", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive},
	} {
		t.Run(caller.Method, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, caller)
			for _, tool := range serviceTools {
				wantNoWS := renderNoWorkspaceFor(tool)
				for _, absent := range []string{missingServiceID, thirdServiceID, deletingServiceID, "nope", "third-web", "wfl-d4n0b0dy000000000000"} {
					want404 := renderLookupNotFoundFor(tool, absent)
					if isErr, got := callResult(t, cs, tool, serviceCall(tool, absent, nil)); !isErr || got != want404 {
						t.Errorf("%s(%q) = error=%t %q, want %q", tool, absent, isErr, got, want404)
					}
				}
				for _, viewable := range []string{firstServiceID, secondServiceID, "first-web", "Second Display"} {
					if isErr, got := callResult(t, cs, tool, serviceCall(tool, viewable, nil)); !isErr || got != wantNoWS {
						t.Errorf("%s(%q) = error=%t %q, want the no-workspace sentence", tool, viewable, isErr, got)
					}
				}
				// A padded id is found where the tool trims it, as Render's do.
				paddedWant := renderLookupNotFoundFor(tool, " "+firstServiceID+" ")
				if mcpLookupBeforeWorkspace[tool].trim {
					paddedWant = wantNoWS
				}
				if isErr, got := callResult(t, cs, tool, serviceCall(tool, " "+firstServiceID+" ", nil)); !isErr || got != paddedWant {
					t.Errorf("%s(padded viewable id) = error=%t %q, want %q", tool, isErr, got, paddedWant)
				}
			}
			// Replacing them, it reads the service first, as the others do.
			for _, absent := range []string{missingServiceID, "nope"} {
				args := serviceCall("update_environment_variables", absent, map[string]any{"replace": true})
				if isErr, got := callResult(t, cs, "update_environment_variables", args); !isErr || got != renderLookupNotFoundFor("trigger_deploy", absent) {
					t.Errorf("update_environment_variables(replace, %q) = error=%t %q, want the service's 404", absent, isErr, got)
				}
			}
			// The tools with no blank or datastore check of their own look a
			// blank or datastore id up, and Render's API holds no such service.
			for _, tool := range []string{"run_cron_job", "cancel_cron_job_run", "trigger_deploy"} {
				for _, bad := range []string{"", "   ", secondPostgresID} {
					if isErr, got := callResult(t, cs, tool, serviceCall(tool, bad, nil)); !isErr || got != renderLookupNotFoundFor(tool, bad) {
						t.Errorf("%s(%q) = error=%t %q, want the 404", tool, bad, isErr, got)
					}
				}
			}
			for _, tool := range blueprintTools {
				wantNoWS := renderNoWorkspaceFor(tool)
				for _, absent := range []string{missingBlueprint, ids.BlueprintPublicID(thirdBlueprintKey), "blp-d4n0b0dy000000000000"} {
					want404 := renderLookupNotFoundFor(tool, absent)
					if isErr, got := callResult(t, cs, tool, blueprintCall(tool, absent)); !isErr || got != want404 {
						t.Errorf("%s(%q) = error=%t %q, want %q", tool, absent, isErr, got, want404)
					}
				}
				for _, viewable := range []string{
					ids.BlueprintPublicID(firstBlueprintKey),
					ids.BlueprintPublicID(secondBlueprintKey),
					" " + ids.BlueprintPublicID(secondBlueprintKey) + " ",
					secondBlueprintKey,
				} {
					if isErr, got := callResult(t, cs, tool, blueprintCall(tool, viewable)); !isErr || got != wantNoWS {
						t.Errorf("%s(%q) = error=%t %q, want %q", tool, viewable, isErr, got, wantNoWS)
					}
				}
			}
		})
	}

	// A member of both workspaces without can_view in the second cannot tell
	// that the second holds a service or Blueprint: it answers as absent, while
	// the first's keep the no-workspace sentence.
	t.Run("member without can_view in the resource's workspace", func(t *testing.T) {
		cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "blind", Method: "session", Human: true})
		for _, tool := range serviceTools {
			for _, hidden := range []string{secondServiceID, "second-web", "Second Display"} {
				if isErr, got := callResult(t, cs, tool, serviceCall(tool, hidden, nil)); !isErr || got != renderLookupNotFoundFor(tool, hidden) {
					t.Errorf("blind %s(%q) = error=%t %q, want the 404", tool, hidden, isErr, got)
				}
			}
			if isErr, got := callResult(t, cs, tool, serviceCall(tool, firstServiceID, nil)); !isErr || got != renderNoWorkspaceFor(tool) {
				t.Errorf("blind %s(first) = error=%t %q, want the no-workspace sentence", tool, isErr, got)
			}
		}
		for _, tool := range blueprintTools {
			if isErr, got := callResult(t, cs, tool, blueprintCall(tool, ids.BlueprintPublicID(secondBlueprintKey))); !isErr || got != renderLookupNotFoundFor(tool, ids.BlueprintPublicID(secondBlueprintKey)) {
				t.Errorf("blind %s(second's Blueprint) = error=%t %q, want the 404", tool, isErr, got)
			}
			if isErr, got := callResult(t, cs, tool, blueprintCall(tool, ids.BlueprintPublicID(firstBlueprintKey))); !isErr || got != renderNoWorkspaceFor(tool) {
				t.Errorf("blind %s(first's Blueprint) = error=%t %q, want %q", tool, isErr, got, renderNoWorkspaceFor(tool))
			}
		}
	})

	// No refused call changed a service.
	for _, key := range []client.ObjectKey{{Namespace: first.ID, Name: "first-web"}, {Namespace: second.ID, Name: "second-web"}} {
		var a appv1alpha1.App
		if err := cl.Get(context.Background(), key, &a); err != nil {
			t.Fatal(err)
		}
		if a.Spec.Suspended {
			t.Fatalf("%s was suspended by a refused call", key)
		}
	}
}

// An authorization outage during the lookup keeps the no-workspace sentence
// rather than claiming the resource does not exist (w37/021).
func TestMCPNoWorkspaceByIDLookupOutageKeepsNoWorkspaceRefusal(t *testing.T) {
	st := newFakeWSStore()
	first := mustCreate(t, st, "first", "hobby", "person")
	second := mustCreate(t, st, "second", "hobby", "person")
	cl := fakeClient(appWithID("first-web", first.ID, firstServiceID))
	blueprints := &blueprintFixtureStore{rows: map[string]store.Blueprint{
		secondBlueprintKey: {ID: secondBlueprintKey, TenantID: second.ID, Name: "stack"},
	}}
	base := &core.Base{
		Client: cl, Namespace: "default",
		Workspace: &apiFakeResolver{store: st},
		Authz:     failingAuthz{},
	}
	srv := NewServer(base, Deps{WorkspaceStore: st, BlueprintsStore: blueprints})
	cs := mcpSessionIdentity(t, srv, person)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"suspend_service", map[string]any{"serviceId": firstServiceID}},
		{"suspend_service", map[string]any{"serviceId": "first-web"}},
		{"list_environment_variables", map[string]any{"serviceId": "first-web"}},
		{"get_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}},
		{"plan_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}},
		{"update_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "autoSync": false}},
	} {
		if isErr, got := callResult(t, cs, tc.tool, tc.args); !isErr || got != renderNoWorkspaceFor(tc.tool) {
			t.Errorf("%s %v during an authz outage = error=%t %q, want %q", tc.tool, tc.args, isErr, got, renderNoWorkspaceFor(tc.tool))
		}
	}
}
