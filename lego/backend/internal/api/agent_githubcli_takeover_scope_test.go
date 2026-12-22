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
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type apiFakeAgentSessionStore struct {
	agentsessions.Store
	mu   sync.Mutex
	rows map[string]store.AgentSession
}

func newAPIFakeAgentSessionStore() *apiFakeAgentSessionStore {
	return &apiFakeAgentSessionStore{rows: map[string]store.AgentSession{}}
}

func (f *apiFakeAgentSessionStore) GetAgentSession(_ context.Context, id string) (store.AgentSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	return row, nil
}

func (f *apiFakeAgentSessionStore) SetAgentSessionGitHubCLI(_ context.Context, id string, binding *bool) (store.AgentSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	var cfg map[string]any
	if err := json.Unmarshal(row.AgentConfig, &cfg); err != nil {
		return store.AgentSession{}, err
	}
	if binding == nil {
		delete(cfg, "githubCli")
	} else {
		cfg["githubCli"] = *binding
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return store.AgentSession{}, err
	}
	row.AgentConfig = raw
	row.UpdatedAt = time.Date(2026, 12, 8, 0, 0, 1, 0, time.UTC)
	f.rows[id] = row
	return row, nil
}

type apiFakeAgentAutomationStore struct {
	agentsessions.AutomationStore
	mu   sync.Mutex
	seq  int
	rows map[string]store.AgentAutomation
}

func newAPIFakeAgentAutomationStore() *apiFakeAgentAutomationStore {
	return &apiFakeAgentAutomationStore{rows: map[string]store.AgentAutomation{}}
}

func (f *apiFakeAgentAutomationStore) CreateAgentAutomation(_ context.Context, in store.AgentAutomation) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.rows {
		if r.WorkspaceID == in.WorkspaceID && r.Name == in.Name {
			return store.AgentAutomation{}, store.ErrConflict
		}
	}
	f.seq++
	in.Version = 1
	in.CreatedAt = time.Date(2026, 12, 8, 0, 0, f.seq, 0, time.UTC)
	in.UpdatedAt = in.CreatedAt
	f.rows[in.ID] = in
	return in, nil
}

func (f *apiFakeAgentAutomationStore) GetAgentAutomation(_ context.Context, id string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	return row, nil
}

func (f *apiFakeAgentAutomationStore) GetAgentAutomationByName(_ context.Context, ws, name string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.rows {
		if r.WorkspaceID == ws && r.Name == name {
			return r, nil
		}
	}
	return store.AgentAutomation{}, store.ErrNotFound
}

func (f *apiFakeAgentAutomationStore) CountAgentAutomations(_ context.Context, ws string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.rows {
		if r.WorkspaceID == ws {
			n++
		}
	}
	return n, nil
}

func (f *apiFakeAgentAutomationStore) UpdateAgentAutomation(_ context.Context, in store.AgentAutomation, ifVersion int) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.rows[in.ID]
	if !ok {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	if cur.Version != ifVersion {
		return store.AgentAutomation{}, store.ErrAgentAutomationVersion
	}
	in.Version = cur.Version + 1
	in.CreatedAt = cur.CreatedAt
	in.UpdatedAt = time.Date(2026, 12, 8, 0, 1, in.Version, 0, time.UTC)
	f.rows[in.ID] = in
	return in, nil
}

func (f *apiFakeAgentAutomationStore) SetAgentAutomationPaused(_ context.Context, id string, paused bool, reason string) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.rows[id]
	if !ok {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	cur.Enabled = !paused
	cur.PausedReason = reason
	if paused {
		cur.NextFireAt = nil
	}
	cur.Version++
	f.rows[id] = cur
	return cur, nil
}

func (f *apiFakeAgentAutomationStore) ResumeAgentAutomation(_ context.Context, id, workspaceID string, ifVersion int, createdBy string, app *store.AutomationApp, nextFireAt time.Time) (store.AgentAutomation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.rows[id]
	if !ok || cur.WorkspaceID != workspaceID {
		return store.AgentAutomation{}, store.ErrNotFound
	}
	if cur.Version != ifVersion {
		return store.AgentAutomation{}, store.ErrAgentAutomationVersion
	}
	cur.Enabled = true
	cur.PausedReason = ""
	cur.NextFireAt, cur.App = &nextFireAt, app
	if createdBy != "" {
		cur.CreatedBy = createdBy
	}
	cur.Version++
	f.rows[id] = cur
	return cur, nil
}

func (f *apiFakeAgentAutomationStore) DeleteAgentAutomation(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.rows[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.rows, id)
	return nil
}

type apiNoopSessionTuples struct{}

func (apiNoopSessionTuples) GrantAgentSessionWorkspace(context.Context, string, string) error {
	return nil
}
func (apiNoopSessionTuples) RevokeAgentSessionWorkspace(context.Context, string, string) error {
	return nil
}

type apiNoopSessionLifecycle struct {
	agentsessions.SandboxLifecycle
}

func (apiNoopSessionLifecycle) AgentTemplates() []sandbox.AgentTemplate { return nil }

type sessionAwareRoles struct {
	roles    subjectRoles
	sessions *apiFakeAgentSessionStore
}

func (a sessionAwareRoles) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	if id, ok := strings.CutPrefix(object, "agent_session:"); ok {
		row, err := a.sessions.GetAgentSession(ctx, id)
		if err != nil {
			return false, nil
		}
		return a.roles.Check(ctx, subject, relation, core.WorkspaceObject(row.WorkspaceID))
	}
	return a.roles.Check(ctx, subject, relation, object)
}

func (a sessionAwareRoles) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return a.Check(ctx, subject, relation, object)
}

// Scoped API keys cannot bypass workspace.settings.manage on
// update_agent_session, take_over_agent_automation, explicit githubCli
// bindings (create_agent_session, create_agent_automation,
// update_agent_automation), or cross-owner automation management across REST,
// GraphQL, and MCP (w34-routine/069).
func TestAgentGitHubCLIAndTakeOverScopedKeyPermissionsAcrossSurfaces(t *testing.T) {
	wantBoth := []core.KeyAction{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}
	for _, op := range []string{
		"GQL Mutation.updateAgentSession",
		"MCP update_agent_session",
		"REST PATCH /v1/agent-sessions/{id}",
		"GQL Mutation.takeOverAgentAutomation",
		"MCP take_over_agent_automation",
		"REST POST /v1/agent-automations/{id}/take-over",
	} {
		if got := keyPermissionOps[op]; !slices.Equal(got, wantBoth) {
			t.Errorf("keyPermissionOps[%q] = %v, want %v", op, got, wantBoth)
		}
	}

	const (
		ws               = "tea-a"
		adminUser        = "admin-user"
		devUser          = "dev-user"
		keyAgentsOnly    = "key-agents-rw"
		keyWorkspaceOnly = "key-workspace-rw"
		keyBoth          = "key-agents-workspace-rw"
		keyAll           = "key-all"
		existingSessID   = "ags-00000000000000000001"
		missingSessID    = "ags-00000000000000000000"
	)

	roles := subjectRoles{
		adminUser:        "admin",
		devUser:          "developer",
		keyAgentsOnly:    "admin",
		keyWorkspaceOnly: "admin",
		keyBoth:          "admin",
		keyAll:           "admin",
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{
		keyAgentsOnly:    grantOf("agents:read_write"),
		keyWorkspaceOnly: grantOf("workspaces:read_write"),
		keyBoth:          grantOf("agents:read_write", "workspaces:read_write"),
		keyAll:           core.AllKeyGrant(),
	}}
	sessions := newAPIFakeAgentSessionStore()
	sessions.rows[existingSessID] = store.AgentSession{
		ID:          existingSessID,
		WorkspaceID: ws,
		Repo:        "bex-co/example",
		AgentConfig: json.RawMessage(`{"agent":"claude","task":"qa"}`),
		Phase:       agentsessions.PhaseRunning,
		CreatedBy:   adminUser,
		CreatedAt:   time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	}
	automations := newAPIFakeAgentAutomationStore()
	envs := newAPIFakeAgentEnvStore()

	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Authz:     sessionAwareRoles{roles: roles, sessions: sessions},
		Workspace: coretest.Workspaces{ws},
		KeyCreators: coretest.KeyCreators{
			keyAgentsOnly:    adminUser,
			keyWorkspaceOnly: adminUser,
			keyBoth:          adminUser,
			keyAll:           adminUser,
		},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		AgentSessionStore:        sessions,
		AgentAutomationStore:     automations,
		AgentEnvironmentStore:    envs,
		AgentSessionTuples:       apiNoopSessionTuples{},
		AgentSessionTicketSecret: []byte("01234567890123456789012345678901"),
		AgentSessionGatewayURL:   "https://gateway.example.test",
		AgentModelProxyURL:       "http://proxy.internal:8080",
	})
	srv.AgentSessions.Sandbox = apiNoopSessionLifecycle{}
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	const (
		wsManageLabel     = "Update workspace settings, plan, and billing"
		agentsManageLabel = "Start, steer, and delete agent sessions; create, update, and delete automations (skills and repository environments also need Workspaces Read & write)"
	)

	assertRESTDenied := func(t *testing.T, status int, body map[string]any, wantAction core.KeyAction, wantLabel string) {
		t.Helper()
		if !grantRefused(status, body) {
			t.Fatalf("REST = %d %v, want 403 %s", status, body, core.KeyPermissionDeniedCode)
		}
		if req := restRequiredGrants(body); !slices.Contains(req, string(wantAction)) {
			t.Errorf("REST required = %v, want %q", req, wantAction)
		}
		if msg, _ := body["message"].(string); !strings.Contains(msg, wantLabel) {
			t.Errorf("REST message = %q, want %q", msg, wantLabel)
		}
	}
	assertGQLDenied := func(t *testing.T, out map[string]any, wantAction core.KeyAction, wantLabel string) {
		t.Helper()
		if code := graphqlCode(out); code != core.KeyPermissionDeniedCode {
			t.Fatalf("GraphQL code = %q, want %q (%v)", code, core.KeyPermissionDeniedCode, out)
		}
		if req := graphqlRequiredGrants(out); !slices.Contains(req, string(wantAction)) {
			t.Errorf("GraphQL required = %v, want %q", req, wantAction)
		}
		errs, _ := out["errors"].([]any)
		msg, _ := errs[0].(map[string]any)["message"].(string)
		if !strings.Contains(msg, wantLabel) {
			t.Errorf("GraphQL message = %q, want %q", msg, wantLabel)
		}
	}
	assertMCPDenied := func(t *testing.T, res *mcp.CallToolResult, wantLabel string) {
		t.Helper()
		text := mcpText(res)
		if !res.IsError || !strings.Contains(text, core.KeyPermissionDeniedCode) {
			t.Fatalf("MCP = isError=%v text=%q, want %s", res.IsError, text, core.KeyPermissionDeniedCode)
		}
		if !strings.Contains(text, wantLabel) {
			t.Errorf("MCP text = %q, want %q", text, wantLabel)
		}
	}

	t.Run("Bypass A: update_agent_session requires both agents:read_write and workspaces:read_write on REST, GraphQL, and MCP", func(t *testing.T) {
		for _, sessID := range []string{missingSessID, existingSessID} {
			// agents:read_write-only key must get api_key_permission_denied (not FORBIDDEN).
			id := keyOf(keyAgentsOnly)
			status, body := restAs(t, srv, id, http.MethodPatch, "/v1/agent-sessions/"+sessID, `{"agentConfig":{"githubCli":false}}`)
			assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

			out := graphqlDo(t, srv, id, `mutation { updateAgentSession(id: "`+sessID+`", agentConfig: {githubCli: false}) { id } }`)
			assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

			res := mcpCall(t, srv, id, "update_agent_session", map[string]any{
				"id":          sessID,
				"agentConfig": map[string]any{"githubCli": false},
			})
			assertMCPDenied(t, res, wsManageLabel)

			// workspaces:read_write-only key must also be refused (missing agents.manage).
			wsOnly := keyOf(keyWorkspaceOnly)
			status, body = restAs(t, srv, wsOnly, http.MethodPatch, "/v1/agent-sessions/"+sessID, `{}`)
			assertRESTDenied(t, status, body, core.KeyAgentsManage, agentsManageLabel)

			out = graphqlDo(t, srv, wsOnly, `mutation { updateAgentSession(id: "`+sessID+`") { id } }`)
			assertGQLDenied(t, out, core.KeyAgentsManage, agentsManageLabel)

			res = mcpCall(t, srv, wsOnly, "update_agent_session", map[string]any{"id": sessID})
			assertMCPDenied(t, res, agentsManageLabel)
		}

		// agents:read_write + workspaces:read_write succeeds on REST, GraphQL, and MCP.
		both := keyOf(keyBoth)
		status, body := restAs(t, srv, both, http.MethodPatch, "/v1/agent-sessions/"+existingSessID, `{"agentConfig":{"githubCli":false}}`)
		if status != http.StatusOK {
			t.Fatalf("REST update_agent_session(both) = %d %v, want 200", status, body)
		}
		out := graphqlDo(t, srv, both, `mutation { updateAgentSession(id: "`+existingSessID+`", agentConfig: {githubCli: true}) { id agentConfig { githubCli } } }`)
		if out["errors"] != nil {
			t.Fatalf("GraphQL updateAgentSession(both) failed: %v", out)
		}
		res := mcpCall(t, srv, both, "update_agent_session", map[string]any{
			"id":             existingSessID,
			"resetGithubCli": true,
		})
		if res.IsError {
			t.Fatalf("MCP update_agent_session(both) failed: %s", mcpText(res))
		}
	})

	t.Run("create_agent_session with explicit githubCli refused for agents-only key across REST, GraphQL, and MCP", func(t *testing.T) {
		id := keyOf(keyAgentsOnly)
		status, body := restAs(t, srv, id, http.MethodPost, "/v1/agent-sessions",
			`{"ownerId":"`+ws+`","repo":"bex-co/example","agentConfig":{"agent":"claude","task":"qa","githubCli":false}}`)
		assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

		out := graphqlDo(t, srv, id, `mutation { createAgentSession(ownerId: "`+ws+`", repo: "bex-co/example", agentConfig: {agent: "claude", task: "qa", githubCli: true}) { id } }`)
		assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

		res := mcpCall(t, srv, id, "create_agent_session", map[string]any{
			"repo":        "bex-co/example",
			"agentConfig": map[string]any{"agent": "claude", "task": "qa", "githubCli": false},
		})
		assertMCPDenied(t, res, wsManageLabel)
	})

	t.Run("Bypass B: create/update_agent_automation githubCli and take_over_agent_automation across REST, GraphQL, and MCP", func(t *testing.T) {
		agentsOnly := keyOf(keyAgentsOnly)
		wsOnly := keyOf(keyWorkspaceOnly)
		both := keyOf(keyBoth)

		triggerJSON := `[{"type":"schedule","schedule":{"frequency":"custom","cron":"0 0 1 1 *","timezone":"UTC"}}]`
		triggerGQL := `[{type: "schedule", schedule: {frequency: "custom", cron: "0 0 1 1 *", timezone: "UTC"}}]`
		triggerMCP := []any{map[string]any{
			"type":     "schedule",
			"schedule": map[string]any{"frequency": "custom", "cron": "0 0 1 1 *", "timezone": "UTC"},
		}}

		// 1. create_agent_automation with explicit githubCli is refused for agents-only key across all 3 surfaces.
		status, body := restAs(t, srv, agentsOnly, http.MethodPost, "/v1/agent-automations?ownerId="+ws,
			`{"name":"qa-gh-rest","enabled":false,"triggers":`+triggerJSON+`,"template":{"agentConfig":{"agent":"claude","githubCli":false},"task":"qa noop"}}`)
		assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

		out := graphqlDo(t, srv, agentsOnly, `mutation { createAgentAutomation(ownerId: "`+ws+`", input: {name: "qa-gh-gql", enabled: false, triggers: `+triggerGQL+`, template: {task: "qa noop", agentConfig: {agent: "claude", githubCli: false}}}) { id } }`)
		assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

		res := mcpCall(t, srv, agentsOnly, "create_agent_automation", map[string]any{
			"name":     "qa-gh-mcp",
			"enabled":  false,
			"triggers": triggerMCP,
			"template": map[string]any{
				"agentConfig": map[string]any{"agent": "claude", "githubCli": false},
				"task":        "qa noop",
			},
		})
		assertMCPDenied(t, res, wsManageLabel)

		if len(automations.rows) != 0 {
			t.Fatalf("refused create_agent_automation wrote rows: %+v", automations.rows)
		}

		// 2. create_agent_automation WITHOUT githubCli succeeds for agents-only key.
		res = mcpCall(t, srv, agentsOnly, "create_agent_automation", map[string]any{
			"name":     "qa-plain-mcp",
			"enabled":  false,
			"triggers": triggerMCP,
			"template": map[string]any{
				"agentConfig": map[string]any{"agent": "claude"},
				"task":        "qa noop",
			},
		})
		if res.IsError {
			t.Fatalf("MCP plain create_agent_automation failed: %s", mcpText(res))
		}
		var plainID string
		for id := range automations.rows {
			plainID = id
		}

		// 3. update_agent_automation changing githubCli is refused for agents-only key across REST, GraphQL, and MCP.
		status, body = restAs(t, srv, agentsOnly, http.MethodPatch, "/v1/agent-automations/"+plainID+"?ownerId="+ws,
			`{"template":{"agentConfig":{"agent":"claude","githubCli":false},"task":"qa noop"}}`)
		assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

		out = graphqlDo(t, srv, agentsOnly, `mutation { updateAgentAutomation(ownerId: "`+ws+`", id: "`+plainID+`", input: {template: {task: "qa noop", agentConfig: {agent: "claude", githubCli: false}}}) { id } }`)
		assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

		res = mcpCall(t, srv, agentsOnly, "update_agent_automation", map[string]any{
			"automation": plainID,
			"template": map[string]any{
				"agentConfig": map[string]any{"agent": "claude", "githubCli": false},
				"task":        "qa noop",
			},
		})
		assertMCPDenied(t, res, wsManageLabel)

		// 4. With both grants, setting githubCli=false on update succeeds, and agents-only can still save keeping false.
		status, body = restAs(t, srv, both, http.MethodPatch, "/v1/agent-automations/"+plainID+"?ownerId="+ws,
			`{"template":{"agentConfig":{"agent":"claude","githubCli":false},"task":"qa noop"}}`)
		if status != http.StatusOK {
			t.Fatalf("REST update_agent_automation(both, false) = %d %v, want 200", status, body)
		}
		status, body = restAs(t, srv, agentsOnly, http.MethodPatch, "/v1/agent-automations/"+plainID+"?ownerId="+ws,
			`{"template":{"agentConfig":{"agent":"claude","githubCli":false},"task":"qa kept false"}}`)
		if status != http.StatusOK {
			t.Fatalf("REST update_agent_automation(agents-only keeping false) = %d %v, want 200", status, body)
		}
		// Flipping false -> true is refused for agents-only key across MCP, REST, and GraphQL.
		res = mcpCall(t, srv, agentsOnly, "update_agent_automation", map[string]any{
			"automation": plainID,
			"template": map[string]any{
				"agentConfig": map[string]any{"agent": "claude", "githubCli": true},
				"task":        "qa flip",
			},
		})
		assertMCPDenied(t, res, wsManageLabel)

		// 5. take_over_agent_automation requires both agents:read_write and workspaces:read_write across all 3 surfaces.
		status, body = restAs(t, srv, agentsOnly, http.MethodPost, "/v1/agent-automations/"+plainID+"/take-over?ownerId="+ws, `{}`)
		assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

		out = graphqlDo(t, srv, agentsOnly, `mutation { takeOverAgentAutomation(ownerId: "`+ws+`", id: "`+plainID+`") { id } }`)
		assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

		res = mcpCall(t, srv, agentsOnly, "take_over_agent_automation", map[string]any{"automation": plainID})
		assertMCPDenied(t, res, wsManageLabel)

		// workspaces:read_write-only key is also refused on take_over_agent_automation.
		status, body = restAs(t, srv, wsOnly, http.MethodPost, "/v1/agent-automations/"+plainID+"/take-over?ownerId="+ws, `{}`)
		assertRESTDenied(t, status, body, core.KeyAgentsManage, agentsManageLabel)

		out = graphqlDo(t, srv, wsOnly, `mutation { takeOverAgentAutomation(ownerId: "`+ws+`", id: "`+plainID+`") { id } }`)
		assertGQLDenied(t, out, core.KeyAgentsManage, agentsManageLabel)

		res = mcpCall(t, srv, wsOnly, "take_over_agent_automation", map[string]any{"automation": plainID})
		assertMCPDenied(t, res, agentsManageLabel)

		// Both grants, All key, and human admin succeed on take_over_agent_automation across REST, GraphQL, and MCP.
		status, body = restAs(t, srv, both, http.MethodPost, "/v1/agent-automations/"+plainID+"/take-over?ownerId="+ws, `{}`)
		if status != http.StatusOK {
			t.Fatalf("REST take_over_agent_automation(both) = %d %v, want 200", status, body)
		}
		out = graphqlDo(t, srv, keyOf(keyAll), `mutation { takeOverAgentAutomation(ownerId: "`+ws+`", id: "`+plainID+`") { id } }`)
		if out["errors"] != nil {
			t.Fatalf("GraphQL takeOverAgentAutomation(all) failed: %v", out)
		}
		res = mcpCall(t, srv, core.Identity{Subject: adminUser, Method: core.MethodSession}, "take_over_agent_automation", map[string]any{"automation": plainID})
		if res.IsError {
			t.Fatalf("MCP take_over_agent_automation(human admin) failed: %s", mcpText(res))
		}

		// 6. Cross-owner pause/resume/delete via admin override requires workspaces:read_write across all 3 surfaces.
		devAutoStatus, devAuto := restAs(t, srv, core.Identity{Subject: devUser, Method: core.MethodSession}, http.MethodPost, "/v1/agent-automations?ownerId="+ws,
			`{"name":"dev-owned","enabled":false,"triggers":`+triggerJSON+`,"template":{"agentConfig":{"agent":"claude"},"task":"dev noop"}}`)
		if devAutoStatus != http.StatusCreated {
			t.Fatalf("dev create automation = %d %v", devAutoStatus, devAuto)
		}
		devAutoID, _ := devAuto["id"].(string)

		status, body = restAs(t, srv, agentsOnly, http.MethodPost, "/v1/agent-automations/"+devAutoID+"/pause?ownerId="+ws, `{}`)
		assertRESTDenied(t, status, body, core.KeyWorkspaceSettingsManage, wsManageLabel)

		out = graphqlDo(t, srv, agentsOnly, `mutation { resumeAgentAutomation(ownerId: "`+ws+`", id: "`+devAutoID+`") { id } }`)
		assertGQLDenied(t, out, core.KeyWorkspaceSettingsManage, wsManageLabel)

		res = mcpCall(t, srv, agentsOnly, "delete_agent_automation", map[string]any{"automation": devAutoID})
		assertMCPDenied(t, res, wsManageLabel)

		// With both grants, cross-owner pause and delete succeed.
		status, body = restAs(t, srv, both, http.MethodPost, "/v1/agent-automations/"+devAutoID+"/pause?ownerId="+ws, `{}`)
		if status != http.StatusOK {
			t.Fatalf("REST cross-owner pause(both) = %d %v, want 200", status, body)
		}
		res = mcpCall(t, srv, both, "delete_agent_automation", map[string]any{"automation": devAutoID})
		if res.IsError {
			t.Fatalf("MCP cross-owner delete(both) failed: %s", mcpText(res))
		}
	})

	t.Run("creator role ceiling refuses demoted admin key even with both grants", func(t *testing.T) {
		roles[adminUser] = "developer"
		defer func() { roles[adminUser] = "admin" }()
		both := keyOf(keyBoth)

		status, body := restAs(t, srv, both, http.MethodPatch, "/v1/agent-sessions/"+existingSessID, `{"agentConfig":{"githubCli":false}}`)
		if status != http.StatusForbidden || body["code"] == core.KeyPermissionDeniedCode {
			t.Fatalf("demoted creator REST update_agent_session = %d %v, want 403 non-grant forbidden", status, body)
		}
		out := graphqlDo(t, srv, both, `mutation { updateAgentSession(id: "`+existingSessID+`", agentConfig: {githubCli: false}) { id } }`)
		if code := graphqlCode(out); code == "" || code == core.KeyPermissionDeniedCode {
			t.Fatalf("demoted creator GraphQL updateAgentSession code = %q, want non-grant forbidden (%v)", code, out)
		}
		res := mcpCall(t, srv, both, "update_agent_session", map[string]any{
			"id":          existingSessID,
			"agentConfig": map[string]any{"githubCli": false},
		})
		if !res.IsError || strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Fatalf("demoted creator MCP update_agent_session = isError=%v text=%q, want non-grant forbidden", res.IsError, mcpText(res))
		}
	})

	t.Run("grant-store outage fails closed across REST, GraphQL, and MCP", func(t *testing.T) {
		grants.err = errors.New("grant store down")
		defer func() { grants.err = nil }()
		id := keyOf(keyBoth)

		status, _ := restAs(t, srv, id, http.MethodPatch, "/v1/agent-sessions/"+existingSessID, `{"agentConfig":{"githubCli":false}}`)
		if status != http.StatusServiceUnavailable {
			t.Fatalf("outage REST status = %d, want 503", status)
		}
		out := graphqlDo(t, srv, id, `mutation { updateAgentSession(id: "`+existingSessID+`", agentConfig: {githubCli: false}) { id } }`)
		if out["errors"] == nil {
			t.Fatalf("outage GraphQL unexpectedly succeeded: %v", out)
		}
		res := mcpCall(t, srv, id, "update_agent_session", map[string]any{"id": existingSessID})
		if !res.IsError {
			t.Fatalf("outage MCP unexpectedly succeeded: %s", mcpText(res))
		}
	})
}
