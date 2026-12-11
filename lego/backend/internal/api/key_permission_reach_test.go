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
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w33/m974: a scoped key reaches only what its permissions name. Each case is
// one operation a key with the area's own write used to reach: the refusal
// names the missing permission on every surface the operation has, and a key
// that holds it (or a signed-in member) is not refused by the grant.

// reachCall is one operation on one surface.
type reachCall struct {
	surface string // REST, GQL, MCP or MCP cloud-agents
	method  string // REST
	path    string // REST
	body    string // REST
	doc     string // GQL
	tool    string // MCP
	args    map[string]any
}

func (c reachCall) String() string {
	switch c.surface {
	case "REST":
		return "REST " + c.method + " " + c.path
	case "GQL":
		return "GQL " + c.doc
	}
	return c.surface + " " + c.tool
}

// reachRefusal is the call's grant refusal as id: whether it was refused and
// the actions the refusal names (sorted).
func reachRefusal(t *testing.T, srv *Server, id core.Identity, c reachCall) (bool, []string, string) {
	t.Helper()
	switch c.surface {
	case "REST":
		status, body := restAs(t, srv, id, c.method, c.path, c.body)
		msg, _ := body["message"].(string)
		return grantRefused(status, body), restRequiredGrants(body), msg
	case "GQL":
		out := graphqlDo(t, srv, id, c.doc)
		msg := ""
		if errs, _ := out["errors"].([]any); len(errs) > 0 {
			msg, _ = errs[0].(map[string]any)["message"].(string)
		}
		return graphqlCode(out) == core.KeyPermissionDeniedCode, graphqlRequiredGrants(out), msg
	case "MCP":
		res := mcpCall(t, srv, id, c.tool, c.args)
		text := mcpText(res)
		return res.IsError && strings.Contains(text, core.KeyPermissionDeniedCode), nil, text
	case "MCP cloud-agents":
		res := mcpToolsetCall(t, srv, ToolsetCloudAgents, id, c.tool, c.args)
		text := mcpText(res)
		return res.IsError && strings.Contains(text, core.KeyPermissionDeniedCode), nil, text
	}
	t.Fatalf("unknown surface %q", c.surface)
	return false, nil, ""
}

// mcpToolsetCall calls tool as id on one of the mounted MCP toolsets
// (/mcp/cloud-agents).
func mcpToolsetCall(t *testing.T, srv *Server, toolset string, id core.Identity, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	ctx := core.WithIdentity(context.Background(), id)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.MCPToolsetServer(toolset).Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("%s server connect: %v", toolset, err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("%s client connect: %v", toolset, err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s %s as %s: %v", toolset, tool, id.Subject, err)
	}
	return res
}

// wantReach asserts each call refuses a key granted without (naming missing
// and its catalog name) and is not refused by the grant for one granted with,
// nor for a signed-in member.
func wantReach(t *testing.T, calls []reachCall, without, with []string, missing core.KeyAction) {
	t.Helper()
	srv, grants := scopedKeyServer(t)
	lacking, holding := keyOf("key-lacking"), keyOf("key-holding")
	grants.set(lacking.Subject, grantOf(without...))
	grants.set(holding.Subject, grantOf(with...))
	label := core.KeyActionName(missing)
	for _, c := range calls {
		refused, required, msg := reachRefusal(t, srv, lacking, c)
		if !refused {
			t.Errorf("%s as a key with %v was not refused (%s)", c, without, msg)
			continue
		}
		if required != nil && !slices.Contains(required, string(missing)) {
			t.Errorf("%s refusal names %v, want %s among them", c, required, missing)
		}
		if !strings.Contains(msg, label) {
			t.Errorf("%s refusal = %q, want it to name %q", c, msg, label)
		}
		if refused, _, msg := reachRefusal(t, srv, holding, c); refused {
			t.Errorf("%s as a key with %v was refused by its grant: %s", c, with, msg)
		}
		if refused, _, msg := reachRefusal(t, srv, sessionOf("member"), c); refused {
			t.Errorf("%s as a signed-in member was refused by a grant: %s", c, msg)
		}
	}
}

// A shell reads every environment variable and secret file (printenv,
// /etc/secrets): Render's "View environment variables and secret files" row,
// which Services Read & write does not grant.
func TestScopedKeyShellTicketNeedsTheEnvironmentVariableView(t *testing.T) {
	wantReach(t, []reachCall{
		{surface: "REST", method: http.MethodPost, path: "/v1/services/web/shell-ticket", body: `{}`},
		{surface: "GQL", doc: `mutation { createShellSession(id: "web") { ticket } }`},
	}, []string{"services:read_write"}, []string{"services:read_write", "services_env:read"}, core.KeyServicesEnv)
}

// The six Admin-only cloud-agent configuration verbs need Workspaces Read &
// write's "Update workspace settings" beside agents: read_write: a
// repository environment's setup runs in every member's agent sandbox, and a
// skill is injected into every member's sessions.
func TestScopedKeyAgentSkillsAndRepositoryEnvironmentsNeedWorkspaceSettingsManage(t *testing.T) {
	skill := map[string]any{"name": "s", "description": "d", "body": "b"}
	steps := map[string]any{"repo": "bex-co/example", "setup": []any{map[string]any{"name": "a", "run": "true"}}, "checks": []any{}}
	var calls []reachCall
	// /mcp/cloud-agents carries the skill verbs, not the repository
	// environment ones.
	for _, mcpSurface := range []string{"MCP", "MCP cloud-agents"} {
		calls = append(calls,
			reachCall{surface: mcpSurface, tool: "create_agent_skill", args: skill},
			reachCall{surface: mcpSurface, tool: "update_agent_skill", args: map[string]any{"skill": "s", "description": "d2"}},
			reachCall{surface: mcpSurface, tool: "delete_agent_skill", args: map[string]any{"skill": "s"}},
		)
	}
	calls = append(calls,
		reachCall{surface: "MCP", tool: "set_agent_repo_environment", args: steps},
		reachCall{surface: "MCP", tool: "delete_agent_repo_environment", args: map[string]any{"repo": "bex-co/example"}},
		reachCall{surface: "MCP", tool: "build_agent_repo_environment", args: map[string]any{"repo": "bex-co/example"}},
		reachCall{surface: "REST", method: http.MethodPost, path: "/v1/agent-skills", body: `{"name":"s","description":"d","body":"b"}`},
		reachCall{surface: "REST", method: http.MethodPatch, path: "/v1/agent-skills/s", body: `{"description":"d2"}`},
		reachCall{surface: "REST", method: http.MethodDelete, path: "/v1/agent-skills/s"},
		reachCall{surface: "REST", method: http.MethodPut, path: "/v1/agent-repo-environments/bex-co/example", body: `{"setup":[],"checks":[]}`},
		reachCall{surface: "REST", method: http.MethodDelete, path: "/v1/agent-repo-environments/bex-co/example"},
		reachCall{surface: "REST", method: http.MethodPost, path: "/v1/agent-repo-environments/bex-co/example/builds"},
		reachCall{surface: "GQL", doc: `mutation { createAgentSkill(input: {name: "s", description: "d", body: "b"}) { id } }`},
		reachCall{surface: "GQL", doc: `mutation { updateAgentSkill(skill: "s", input: {description: "d2"}) { id } }`},
		reachCall{surface: "GQL", doc: `mutation { deleteAgentSkill(skill: "s") }`},
		reachCall{surface: "GQL", doc: `mutation { setAgentRepoEnvironment(repo: "bex-co/example", setup: [], checks: []) { repo } }`},
		reachCall{surface: "GQL", doc: `mutation { deleteAgentRepoEnvironment(repo: "bex-co/example") }`},
		reachCall{surface: "GQL", doc: `mutation { buildAgentRepoEnvironment(repo: "bex-co/example") { id } }`},
	)
	wantReach(t, calls, []string{"agents:read_write"}, []string{"agents:read_write", "workspaces:read_write"}, core.KeyWorkspaceSettingsManage)

	// Reading them is unchanged: agents: read alone.
	srv, grants := scopedKeyServer(t)
	reader := keyOf("key-agents-read")
	grants.set(reader.Subject, grantOf("agents:read"))
	for _, c := range []reachCall{
		{surface: "REST", method: http.MethodGet, path: "/v1/agent-skills"},
		{surface: "REST", method: http.MethodGet, path: "/v1/agent-repo-environments"},
		{surface: "GQL", doc: `{ agentSkills { items { name } } }`},
		{surface: "MCP", tool: "list_agent_skills", args: map[string]any{}},
		{surface: "MCP", tool: "list_agent_repo_environments", args: map[string]any{}},
		{surface: "MCP cloud-agents", tool: "list_agent_skills", args: map[string]any{}},
	} {
		if refused, _, msg := reachRefusal(t, srv, reader, c); refused {
			t.Errorf("%s as an agents: read key was refused: %s", c, msg)
		}
	}
}

// Making a bucket public is the Admin check its verb already makes, and its
// exposure outlives the key: Render's Object storage row grants uploading and
// deleting objects, nothing about publishing a bucket.
func TestScopedKeyBucketPublishingNeedsWorkspaceSettingsManage(t *testing.T) {
	wantReach(t, []reachCall{
		{surface: "REST", method: http.MethodPut, path: "/v1/object-storage/tea-a/buckets/b/public", body: `{"enabled":true}`},
		{surface: "GQL", doc: `mutation { setObjectBucketPublic(name: "b", enabled: true) { name } }`},
	}, []string{"objects:read_write"}, []string{"objects:read_write", "workspaces:read_write"}, core.KeyWorkspaceSettingsManage)
}

// A preview answers whoever may make the change it previews: the login
// requirement impact lists API key names and SSH key fingerprints, and the
// plan change previews name services, environments, databases and other
// workspaces.
func TestScopedKeyPreviewsNeedThePermissionOfTheirWrite(t *testing.T) {
	wantReach(t, []reachCall{
		{surface: "GQL", doc: `{ workspaceLoginRequirementImpact(workspaceId: "tea-a", requirement: "two_factor") { members { id } } }`},
		{surface: "GQL", doc: `{ workspacePlanChangeBlockers(workspaceId: "tea-a", plan: "hobby") { code } }`},
		{surface: "GQL", doc: `{ workspacePlanChangeEffects(workspaceId: "tea-a", plan: "hobby") { kind } }`},
	}, []string{"workspaces:read"}, []string{"workspaces:read_write"}, core.KeyWorkspaceSettingsManage)
}

// w4/m967: Render's custom-domain reads behind a service's Custom Domains
// section are owner reads of the workspace's services, as customDomains is.
func TestScopedKeyCustomDomainOwnerReadsNeedServicesView(t *testing.T) {
	wantReach(t, []reachCall{
		{surface: "GQL", doc: `{ customDomainCountsByService(ownerId: "tea-a", limit: 11) { count } }`},
		{surface: "GQL", doc: `{ owner(ownerId: "tea-a") { id customDomainCreateEligibility { allowed } } }`},
	}, []string{"postgres:read"}, []string{"services:read"}, core.KeyServicesView)
}
