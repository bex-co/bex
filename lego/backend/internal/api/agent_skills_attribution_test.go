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
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type apiTestSkillStore struct {
	rows     map[string]store.AgentSkill
	versions map[string][]store.AgentSkillVersion
	ownIDs   map[string]string
}

func (s *apiTestSkillStore) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := make(map[string]string, len(subjects))
	for _, subj := range subjects {
		if own, ok := s.ownIDs[subj]; ok {
			out[subj] = own
		}
	}
	return out, nil
}

func (s *apiTestSkillStore) ListAgentSkills(_ context.Context, ws string) ([]store.AgentSkill, error) {
	out := []store.AgentSkill{}
	for _, row := range s.rows {
		if row.WorkspaceID == ws {
			row.Body, row.Extra = "", ""
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *apiTestSkillStore) ListAgentSkillVersions(_ context.Context, skillID string, before, limit int) ([]store.AgentSkillVersion, error) {
	all := s.versions[skillID]
	out := []store.AgentSkillVersion{}
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		if before <= 0 || all[i].Version < before {
			v := all[i]
			v.Content = ""
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *apiTestSkillStore) GetAgentSkillVersion(_ context.Context, skillID string, version int) (store.AgentSkillVersion, error) {
	for _, v := range s.versions[skillID] {
		if v.Version == version {
			return v, nil
		}
	}
	return store.AgentSkillVersion{}, store.ErrNotFound
}

func (s *apiTestSkillStore) AgentSkillsForDispatch(_ context.Context, ws string, invoked []string) ([]store.AgentSkill, error) {
	out := []store.AgentSkill{}
	for _, row := range s.rows {
		if row.WorkspaceID == ws && (row.Enabled || slices.Contains(invoked, row.Name)) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *apiTestSkillStore) GetAgentSkill(_ context.Context, id string) (store.AgentSkill, error) {
	row, ok := s.rows[id]
	if !ok {
		return store.AgentSkill{}, store.ErrNotFound
	}
	return row, nil
}

func (s *apiTestSkillStore) GetAgentSkillByName(_ context.Context, ws, name string) (store.AgentSkill, error) {
	for _, row := range s.rows {
		if row.WorkspaceID == ws && row.Name == name {
			return row, nil
		}
	}
	return store.AgentSkill{}, store.ErrNotFound
}

func (s *apiTestSkillStore) CreateAgentSkill(_ context.Context, in store.AgentSkill, _ store.AgentSkillLimits) (store.AgentSkill, error) {
	version := in
	in.Version, in.CreatedAt, in.UpdatedAt = 1, time.Unix(1, 0).UTC(), time.Unix(1, 0).UTC()
	in.VersionContent, in.VersionMessage = "", ""
	s.rows[in.ID] = in
	s.versions[in.ID] = append(s.versions[in.ID], store.AgentSkillVersion{
		SkillID: in.ID, Version: 1, Content: version.VersionContent, Message: version.VersionMessage,
		CreatedBy: in.UpdatedBy, CreatedAt: in.CreatedAt,
		ShortID: store.AgentSkillVersionShortID(in.ID, 1, version.VersionContent),
	})
	return in, nil
}

func (s *apiTestSkillStore) UpdateAgentSkill(_ context.Context, in store.AgentSkill, ifVersion int, _ store.AgentSkillLimits) (store.AgentSkill, error) {
	cur, ok := s.rows[in.ID]
	if !ok {
		return store.AgentSkill{}, store.ErrNotFound
	}
	if cur.Version != ifVersion {
		return store.AgentSkill{}, store.ErrAgentSkillVersion
	}
	version := in
	in.Version = cur.Version + 1
	in.UpdatedAt = time.Unix(int64(in.Version), 0).UTC()
	in.VersionContent, in.VersionMessage = "", ""
	s.rows[in.ID] = in
	s.versions[in.ID] = append(s.versions[in.ID], store.AgentSkillVersion{
		SkillID: in.ID, Version: in.Version, Content: version.VersionContent, Message: version.VersionMessage,
		CreatedBy: in.UpdatedBy, CreatedAt: in.UpdatedAt,
		ShortID: store.AgentSkillVersionShortID(in.ID, in.Version, version.VersionContent),
	})
	return in, nil
}

func (s *apiTestSkillStore) DeleteAgentSkill(_ context.Context, id string) error {
	delete(s.rows, id)
	delete(s.versions, id)
	return nil
}

type apiSkillWorkspaceResolver struct {
	ws      string
	members map[string]bool
}

func (r apiSkillWorkspaceResolver) Tenant(_ context.Context, id core.Identity) (string, bool) {
	if r.members[id.Subject] {
		return r.ws, true
	}
	return "", false
}

func (r apiSkillWorkspaceResolver) IsMember(_ context.Context, id core.Identity, ws string) (bool, error) {
	return ws == r.ws && r.members[id.Subject], nil
}

type apiSkillAuthz map[string]bool

func (a apiSkillAuthz) Check(_ context.Context, subject, _, _ string) (bool, error) {
	return a[strings.TrimPrefix(subject, "user:")], nil
}

// TestNewServerWiresAgentSkillUserIDsAcrossSurfaces verifies that NewServer
// wires AgentSessions.UserIDs from AgentSkillStore so MCP (/mcp/cloud-agents),
// REST (/v1/agent-skills), and GraphQL (agentSkill / agentSkillVersions) all
// attribute API-key writes to the human creator and emit public usr-… IDs
// (w34-routine/096).
func TestNewServerWiresAgentSkillUserIDsAcrossSurfaces(t *testing.T) {
	ws := ids.New(ids.Workspace)
	const (
		adminSub   = "11111111-1111-4111-8111-111111111111"
		adminKeyID = "22222222-2222-4222-8222-222222222222"
		adminOwnID = "own-cph1rs3idesc73a2b2mg"
	)
	adminPubID := ids.UserPublicID(adminOwnID)

	skillStore := &apiTestSkillStore{
		rows:     map[string]store.AgentSkill{},
		versions: map[string][]store.AgentSkillVersion{},
		ownIDs:   map[string]string{adminSub: adminOwnID},
	}
	base := &core.Base{
		Authz: apiSkillAuthz{adminSub: true, adminKeyID: true},
		Workspace: apiSkillWorkspaceResolver{
			ws:      ws,
			members: map[string]bool{adminSub: true, adminKeyID: true},
		},
		KeyCreators: coretest.KeyCreators{adminKeyID: adminSub},
	}
	srv := NewServer(base, Deps{
		AgentSkillStore: skillStore,
	})
	if srv.AgentSessions.UserIDs == nil {
		t.Fatal("NewServer did not wire AgentSessions.UserIDs")
	}

	keyID := core.Identity{Subject: adminKeyID, ClientID: adminKeyID, Method: core.MethodOAuth2}

	// 1. Create via /mcp/cloud-agents with attributed API key.
	keyCtx := core.WithIdentity(context.Background(), keyID)
	c1, c2 := mcp.NewInMemoryTransports()
	cloudSrv := srv.MCPToolsetServer(ToolsetCloudAgents)
	if _, err := cloudSrv.Connect(keyCtx, c1, nil); err != nil {
		t.Fatalf("cloud-agents MCP server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.1"}, nil)
	session, err := client.Connect(keyCtx, c2, nil)
	if err != nil {
		t.Fatalf("cloud-agents MCP client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	res, err := session.CallTool(keyCtx, &mcp.CallToolParams{
		Name: "create_agent_skill",
		Arguments: map[string]any{
			"workspaceId": ws,
			"name":        "api-wired-skill",
			"description": "Created over /mcp/cloud-agents",
			"body":        "# Wired\nBody.\n",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("MCP create_agent_skill = (%+v, %v): %s", res, err, mcpText(res))
	}
	var mcpSkill struct {
		ID        string `json:"id"`
		UpdatedBy string `json:"updatedBy"`
	}
	if err := json.Unmarshal([]byte(mcpText(res)), &mcpSkill); err != nil {
		t.Fatalf("unmarshal MCP create: %v (%s)", err, mcpText(res))
	}
	coretest.AssertNoIdentityLeak(t, "MCP create_agent_skill", json.RawMessage(mcpText(res)), adminSub, adminKeyID, adminOwnID)
	if mcpSkill.UpdatedBy != adminPubID {
		t.Fatalf("MCP create updatedBy = %q, want %q", mcpSkill.UpdatedBy, adminPubID)
	}

	// 2. REST read skill + versions.
	mux := srv.restHandler()
	serveREST := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(keyCtx))
		return rec
	}
	rec := serveREST(httptest.NewRequest(http.MethodGet, "/v1/agent-skills/"+mcpSkill.ID, nil))
	coretest.AssertNoIdentityLeak(t, "REST/GraphQL reply", json.RawMessage(rec.Body.Bytes()), adminSub, adminKeyID, adminOwnID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"`+adminPubID+`"`) {
		t.Fatalf("REST GET skill = %d %s, want %q", rec.Code, rec.Body.String(), adminPubID)
	}
	rec = serveREST(httptest.NewRequest(http.MethodGet, "/v1/agent-skills/"+mcpSkill.ID+"/versions", nil))
	coretest.AssertNoIdentityLeak(t, "REST/GraphQL reply", json.RawMessage(rec.Body.Bytes()), adminSub, adminKeyID, adminOwnID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"`+adminPubID+`"`) {
		t.Fatalf("REST GET versions = %d %s, want %q", rec.Code, rec.Body.String(), adminPubID)
	}

	// 3. GraphQL read skill + versions.
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatalf("srv.newSchema: %v", err)
	}
	srv.schema = schema
	gqlBody, _ := json.Marshal(map[string]any{
		"query": `query($owner: String!, $id: String!) {
			agentSkill(ownerId: $owner, skill: $id) { id updatedBy }
			agentSkillVersions(ownerId: $owner, id: $id) { versions { version createdBy } }
		}`,
		"variables": map[string]any{"owner": ws, "id": mcpSkill.ID},
	})
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(string(gqlBody)))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.graphqlHandler().ServeHTTP(rec, req.WithContext(keyCtx))
	coretest.AssertNoIdentityLeak(t, "REST/GraphQL reply", json.RawMessage(rec.Body.Bytes()), adminSub, adminKeyID, adminOwnID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"`+adminPubID+`"`) {
		t.Fatalf("GraphQL query = %d %s, want %q", rec.Code, rec.Body.String(), adminPubID)
	}
}
