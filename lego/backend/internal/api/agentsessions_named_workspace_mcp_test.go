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
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type multiWorkspaceSessionChecker struct {
	ws       *fakeWSStore
	sessions *apiFakeAgentSessionStore
}

func (c multiWorkspaceSessionChecker) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	sub := strings.TrimPrefix(subject, "user:")
	wsID := ""
	switch {
	case strings.HasPrefix(object, core.WorkspaceObjectPrefix):
		wsID = strings.TrimPrefix(object, core.WorkspaceObjectPrefix)
	case strings.HasPrefix(object, core.AgentSessionObjectPrefix):
		row, err := c.sessions.GetAgentSession(ctx, strings.TrimPrefix(object, core.AgentSessionObjectPrefix))
		if err != nil {
			return false, nil
		}
		wsID = row.WorkspaceID
	default:
		return false, nil
	}
	for _, m := range c.ws.members[wsID] {
		if m.Subject == sub {
			return roleGrants[m.Role][relation], nil
		}
	}
	return false, nil
}

func (c multiWorkspaceSessionChecker) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return c.Check(ctx, subject, relation, object)
}

func (f *apiFakeAgentSessionStore) CountAgentSessionChildren(_ context.Context, workspaceID, parentID string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, row := range f.rows {
		if row.WorkspaceID == workspaceID && row.ParentSessionID == parentID {
			count++
		}
	}
	return count, nil
}

func (f *apiFakeAgentSessionStore) AgentSessionOutcomeTurns(context.Context, string, int) (int, json.RawMessage, bool, error) {
	return -1, nil, false, nil
}

func (f *apiFakeAgentSessionStore) AgentSessionTurns(context.Context, string) ([]store.AgentSessionTurn, error) {
	return nil, nil
}

func (f *apiFakeAgentSessionStore) AgentSessionTurnStart(context.Context, string, int) (time.Time, error) {
	return time.Time{}, store.ErrNotFound
}

func (f *apiFakeAgentSessionStore) AgentSessionTurnStarter(context.Context, string, int) (string, error) {
	return "", store.ErrNotFound
}

func (f *apiFakeAgentSessionStore) AgentSessionTranscript(context.Context, string, int64, int64, int) ([]store.AgentSessionTranscriptPart, error) {
	return nil, nil
}

func (f *apiFakeAgentSessionStore) DeleteAgentSession(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.rows[id]; !ok {
		return store.ErrNotFound
	}
	delete(f.rows, id)
	return nil
}

func (f *apiFakeAgentSessionStore) SetAgentSessionArchived(_ context.Context, id string, archived bool) (store.AgentSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if archived {
		now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
		row.ArchivedAt = &now
	} else {
		row.ArchivedAt = nil
	}
	f.rows[id] = row
	return row, nil
}

// TestMCPAgentSessionsHonorWorkspaceIDAndSelection pins w34-routine/162 end to
// end through mcpBindCallWorkspace on both /mcp and /mcp/cloud-agents: a
// multi-workspace caller who passes workspaceId=tea-A (or selects tea-A via
// select_workspace) receives AGENT_SESSION_NOT_FOUND instead of reading or
// mutating a session in tea-B, while workspaceId=tea-B succeeds.
func TestMCPAgentSessionsHonorWorkspaceIDAndSelection(t *testing.T) {
	wsStore := newFakeWSStore()
	wsA := mustCreate(t, wsStore, "alpha", "hobby", "dual-user")
	wsB := mustCreate(t, wsStore, "bravo", "hobby", "dual-user")

	sessions := newAPIFakeAgentSessionStore()
	sessB := ids.New(ids.AgentSession)
	sessions.rows[sessB] = store.AgentSession{
		ID:          sessB,
		WorkspaceID: wsB.ID,
		Repo:        "bex-co/example",
		AgentConfig: json.RawMessage(`{"agent":"claude","task":"qa"}`),
		Phase:       agentsessions.PhaseCompleted,
		Status:      agentsessions.PhaseCompleted,
		CreatedBy:   "dual-user",
		CreatedAt:   time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC),
	}

	base := &core.Base{
		Client:    fakeClient(sampleApp("web")),
		Namespace: "default",
		Authz:     multiWorkspaceSessionChecker{ws: wsStore, sessions: sessions},
		Workspace: &apiFakeResolver{store: wsStore},
	}
	srv := NewServer(base, Deps{
		WorkspaceStore:           wsStore,
		AgentSessionStore:        sessions,
		AgentSessionTuples:       apiNoopSessionTuples{},
		AgentSessionTicketSecret: []byte("01234567890123456789012345678901"),
		AgentSessionGatewayURL:   "https://gateway.example.test",
		AgentModelProxyURL:       "http://proxy.internal:8080",
	})
	srv.AgentSessions.Sandbox = apiNoopSessionLifecycle{}

	dualID := core.Identity{Subject: "dual-user", Method: core.MethodSession, Human: true}

	// 1. /mcp with explicit workspaceId = wsA refuses read, archive, and delete of wsB's session.
	fullClient := mcpSelectingSession(t, srv, dualID)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_agent_session", map[string]any{"workspaceId": wsA.ID, "id": sessB}},
		{"wait_agent_sessions", map[string]any{"workspaceId": wsA.ID, "ids": []string{sessB}, "timeoutSeconds": 1}},
		{"archive_agent_session", map[string]any{"workspaceId": wsA.ID, "id": sessB}},
		{"delete_agent_session", map[string]any{"workspaceId": wsA.ID, "id": sessB}},
	} {
		isErr, text := callResult(t, fullClient, tc.tool, tc.args)
		if !isErr || !strings.Contains(text, "AGENT_SESSION_NOT_FOUND") {
			t.Errorf("/mcp %s(workspaceId=wsA, id=sessB): isErr=%v text=%q, want AGENT_SESSION_NOT_FOUND", tc.tool, isErr, text)
		}
	}
	if row, ok := sessions.rows[sessB]; !ok || row.ArchivedAt != nil {
		t.Fatalf("sessB mutated or deleted across /mcp workspaceId=wsA calls: ok=%v archived=%v", ok, row.ArchivedAt)
	}

	// 2. /mcp with select_workspace(wsA) and omitted workspaceId also refuses wsB's session.
	selectWorkspace(t, fullClient, wsA.ID)
	if isErr, text := callResult(t, fullClient, "get_agent_session", map[string]any{"id": sessB}); !isErr || !strings.Contains(text, "AGENT_SESSION_NOT_FOUND") {
		t.Errorf("/mcp selected wsA get_agent_session(sessB): isErr=%v text=%q, want AGENT_SESSION_NOT_FOUND", isErr, text)
	}

	// 3. /mcp/cloud-agents with explicit workspaceId = wsA refuses wsB's session, and wsB succeeds.
	cloudCtx := core.WithIdentity(context.Background(), dualID)
	cloudServer := srv.MCPToolsetServer(ToolsetCloudAgents)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := cloudServer.Connect(cloudCtx, st, nil); err != nil {
		t.Fatal(err)
	}
	cloudClient, err := mcp.NewClient(&mcp.Implementation{Name: "cloud-test", Version: "0"}, nil).Connect(cloudCtx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cloudClient.Close() })

	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_agent_session", map[string]any{"workspaceId": wsA.ID, "id": sessB}},
		{"wait_agent_sessions", map[string]any{"workspaceId": wsA.ID, "ids": []string{sessB}, "timeoutSeconds": 1}},
	} {
		isErr, text := callResult(t, cloudClient, tc.tool, tc.args)
		if !isErr || !strings.Contains(text, "AGENT_SESSION_NOT_FOUND") {
			t.Errorf("/mcp/cloud-agents %s(workspaceId=wsA, id=sessB): isErr=%v text=%q, want AGENT_SESSION_NOT_FOUND", tc.tool, isErr, text)
		}
	}

	// 4. Control: matching workspaceId = wsB succeeds on both /mcp and /mcp/cloud-agents.
	if isErr, text := callResult(t, cloudClient, "get_agent_session", map[string]any{"workspaceId": wsB.ID, "id": sessB}); isErr || !strings.Contains(text, sessB) {
		t.Errorf("/mcp/cloud-agents get_agent_session(workspaceId=wsB, id=sessB): isErr=%v text=%q, want success", isErr, text)
	}
	if isErr, text := callResult(t, fullClient, "get_agent_session", map[string]any{"workspaceId": wsB.ID, "id": sessB}); isErr || !strings.Contains(text, sessB) {
		t.Errorf("/mcp get_agent_session(workspaceId=wsB, id=sessB): isErr=%v text=%q, want success", isErr, text)
	}
}
