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

package agentsessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeSkillUserIDs struct {
	ownIDs map[string]string
	err    error
}

func (f fakeSkillUserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]string, len(subjects))
	for _, s := range subjects {
		if own, ok := f.ownIDs[s]; ok {
			out[s] = own
		}
	}
	return out, nil
}

type failingAfterSkillKeyCreators struct {
	creators     map[string]string
	unattributed map[string]bool
	asked        []string
	failAfter    int
	failErr      error
	calls        int
}

func (f *failingAfterSkillKeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	f.calls++
	f.asked = append(f.asked, clientID)
	if f.failErr != nil && f.calls > f.failAfter {
		return "", false, f.failErr
	}
	if creator, ok := f.creators[clientID]; ok {
		return creator, true, nil
	}
	if f.unattributed[clientID] {
		return "", true, nil
	}
	return "", false, nil
}

func TestAgentSkillAttributionAndPublicUserIDsAcrossSurfaces(t *testing.T) {
	const (
		adminSub   = "11111111-1111-4111-8111-111111111111"
		adminKeyID = "22222222-2222-4222-8222-222222222222"
		devSub     = "33333333-3333-4333-8333-333333333333"
		adminOwnID = "own-cph1rs3idesc73a2b2mg"
		devOwnID   = "own-cph1rs3idesc73a2b2mh"
	)
	adminPubID := ids.UserPublicID(adminOwnID)

	fake := newFakeSkills()
	audit := &auditCapture{}
	svc := environmentService("tea-a", newFakeEnvironments())
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{
		adminSub:   "admin",
		adminKeyID: "admin",
		devSub:     "developer",
	}}
	svc.KeyCreators = coretest.KeyCreators{adminKeyID: adminSub}
	svc.Audit = audit
	svc.Skills = fake
	svc.UserIDs = fakeSkillUserIDs{ownIDs: map[string]string{
		adminSub: adminOwnID,
		devSub:   devOwnID,
	}}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := environmentSchema(t, svc)

	restAs := func(ctx context.Context, method, path string, body any) (int, map[string]any) {
		t.Helper()
		var reader *strings.Reader
		if body == nil {
			reader = strings.NewReader("")
		} else {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = strings.NewReader(string(raw))
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, reader).WithContext(ctx))
		var out map[string]any
		if rec.Body.Len() > 0 {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatalf("%s %s: %v (%s)", method, path, err, rec.Body.String())
			}
		}
		coretest.AssertNoIdentityLeak(t, method+" "+path, out, adminSub, adminKeyID, devSub, adminOwnID, devOwnID)
		return rec.Code, out
	}
	gqlAs := func(ctx context.Context, query string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", query, res.Errors)
		}
		coretest.AssertNoIdentityLeak(t, "GraphQL "+query, res.Data, adminSub, adminKeyID, devSub, adminOwnID, devOwnID)
		return res.Data.(map[string]any)
	}
	mcpAs := func(ctx context.Context, tool string, args map[string]any) map[string]any {
		t.Helper()
		res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s: %v", tool, err)
		}
		if res.IsError {
			t.Fatalf("MCP %s error: %s", tool, res.Content[0].(*mcp.TextContent).Text)
		}
		coretest.AssertNoIdentityLeak(t, "MCP "+tool, res.StructuredContent, adminSub, adminKeyID, devSub, adminOwnID, devOwnID)
		return res.StructuredContent.(map[string]any)
	}

	// 1. Create via MCP with an attributed API key.
	keyCtx := apiKeyCaller(adminKeyID)
	created := mcpAs(keyCtx, "create_agent_skill", map[string]any{
		"ownerId":     "tea-a",
		"name":        "qa-sk-key",
		"description": "Created by API key",
		"body":        "# Repro\nBody v1.\n",
	})
	skillID := created["id"].(string)
	if created["updatedBy"] != adminPubID {
		t.Fatalf("MCP create updatedBy = %v, want %q", created["updatedBy"], adminPubID)
	}
	if fake.rows[skillID].UpdatedBy != adminSub {
		t.Fatalf("stored agent_skills.updated_by = %q, want human creator %q", fake.rows[skillID].UpdatedBy, adminSub)
	}
	if got := fake.versions[skillID][0].CreatedBy; got != adminSub {
		t.Fatalf("stored agent_skill_versions v1 created_by = %q, want human creator %q", got, adminSub)
	}
	// Audit rows continue recording the calling API key identity.
	if len(audit.events) == 0 || audit.events[len(audit.events)-1].Caller != adminKeyID {
		t.Fatalf("audit caller = %+v, want %q", audit.events, adminKeyID)
	}

	// 2. Update via REST with the same API key (version 2) and perform a no-op update via MCP.
	status, patched := restAs(keyCtx, http.MethodPatch, "/v1/agent-skills/"+skillID+"?ownerId=tea-a", map[string]any{
		"body": "# Repro\nBody v2.\n",
	})
	if status != http.StatusOK || patched["updatedBy"] != adminPubID || patched["version"] != float64(2) {
		t.Fatalf("REST update = %d %v, want updatedBy=%q version=2", status, patched, adminPubID)
	}
	if fake.rows[skillID].UpdatedBy != adminSub || fake.versions[skillID][1].CreatedBy != adminSub {
		t.Fatalf("stored v2 actors = (%q, %q), want %q", fake.rows[skillID].UpdatedBy, fake.versions[skillID][1].CreatedBy, adminSub)
	}
	noop := mcpAs(keyCtx, "update_agent_skill", map[string]any{
		"ownerId": "tea-a",
		"skill":   skillID,
		"body":    "# Repro\nBody v2.\n",
	})
	if noop["version"] != float64(2) || noop["updatedBy"] != adminPubID {
		t.Fatalf("MCP no-op update = %v, want version=2 updatedBy=%q", noop, adminPubID)
	}

	// 3. Create + update a second skill via the human creator's Kratos session.
	humanCtx := caller(adminSub)
	status, humanCreated := restAs(humanCtx, http.MethodPost, "/v1/agent-skills?ownerId=tea-a", map[string]any{
		"name":        "qa-sk-human",
		"description": "Created by human session",
		"body":        "# Human\nBody v1.\n",
	})
	if status != http.StatusCreated || humanCreated["updatedBy"] != adminPubID {
		t.Fatalf("REST human create = %d %v, want updatedBy=%q", status, humanCreated, adminPubID)
	}
	humanSkillID := humanCreated["id"].(string)
	gqlUpdated := gqlAs(humanCtx, fmt.Sprintf(`mutation { updateAgentSkill(ownerId: "tea-a", skill: %q, input: { body: "# Human\nBody v2.\n" }) { id version updatedBy } }`, humanSkillID))
	uSkill := gqlUpdated["updateAgentSkill"].(map[string]any)
	if uSkill["updatedBy"] != adminPubID {
		t.Fatalf("GraphQL human update updatedBy = %v, want %q", uSkill["updatedBy"], adminPubID)
	}

	// 4. Verify every read across MCP, REST, and GraphQL emits usr-… (never raw Kratos or Hydra UUIDs).
	devCtx := caller(devSub)
	for _, id := range []string{skillID, humanSkillID} {
		// MCP reads
		mSkill := mcpAs(keyCtx, "get_agent_skill", map[string]any{"ownerId": "tea-a", "skill": id})
		if mSkill["updatedBy"] != adminPubID {
			t.Errorf("MCP get_agent_skill(%s) updatedBy = %v, want %q", id, mSkill["updatedBy"], adminPubID)
		}
		mVers := mcpAs(keyCtx, "list_agent_skill_versions", map[string]any{"ownerId": "tea-a", "skill": id})
		for _, item := range mVers["versions"].([]any) {
			if got := item.(map[string]any)["createdBy"]; got != adminPubID {
				t.Errorf("MCP list_agent_skill_versions(%s) createdBy = %v, want %q", id, got, adminPubID)
			}
		}
		mV1 := mcpAs(keyCtx, "get_agent_skill_version", map[string]any{"ownerId": "tea-a", "skill": id, "version": 1})
		if mV1["createdBy"] != adminPubID {
			t.Errorf("MCP get_agent_skill_version(%s, 1) createdBy = %v, want %q", id, mV1["createdBy"], adminPubID)
		}

		// REST reads
		code, rSkill := restAs(devCtx, http.MethodGet, "/v1/agent-skills/"+id+"?ownerId=tea-a", nil)
		if code != http.StatusOK || rSkill["updatedBy"] != adminPubID {
			t.Errorf("REST get(%s) = %d %v, want updatedBy=%q", id, code, rSkill, adminPubID)
		}
		code, rVers := restAs(devCtx, http.MethodGet, "/v1/agent-skills/"+id+"/versions?ownerId=tea-a", nil)
		if code != http.StatusOK {
			t.Fatalf("REST versions(%s) = %d %v", id, code, rVers)
		}
		for _, item := range rVers["versions"].([]any) {
			if got := item.(map[string]any)["createdBy"]; got != adminPubID {
				t.Errorf("REST versions(%s) createdBy = %v, want %q", id, got, adminPubID)
			}
		}
		code, rV1 := restAs(devCtx, http.MethodGet, "/v1/agent-skills/"+id+"/versions/1?ownerId=tea-a", nil)
		if code != http.StatusOK || rV1["createdBy"] != adminPubID {
			t.Errorf("REST version 1(%s) = %d %v, want createdBy=%q", id, code, rV1, adminPubID)
		}

		// GraphQL reads
		gData := gqlAs(devCtx, fmt.Sprintf(`query {
			agentSkill(ownerId: "tea-a", skill: %q) { id updatedBy }
			agentSkillVersions(ownerId: "tea-a", id: %q) { versions { version createdBy } }
			agentSkillVersion(ownerId: "tea-a", id: %q, version: 1) { version createdBy }
		}`, id, id, id))
		if got := gData["agentSkill"].(map[string]any)["updatedBy"]; got != adminPubID {
			t.Errorf("GraphQL agentSkill(%s) updatedBy = %v, want %q", id, got, adminPubID)
		}
		for _, item := range gData["agentSkillVersions"].(map[string]any)["versions"].([]any) {
			if got := item.(map[string]any)["createdBy"]; got != adminPubID {
				t.Errorf("GraphQL agentSkillVersions(%s) createdBy = %v, want %q", id, got, adminPubID)
			}
		}
		if got := gData["agentSkillVersion"].(map[string]any)["createdBy"]; got != adminPubID {
			t.Errorf("GraphQL agentSkillVersion(%s, 1) createdBy = %v, want %q", id, got, adminPubID)
		}
	}

	// List endpoints across all 3 surfaces.
	mList := mcpAs(devCtx, "list_agent_skills", map[string]any{"ownerId": "tea-a"})
	for _, item := range mList["skills"].([]any) {
		if got := item.(map[string]any)["updatedBy"]; got != adminPubID {
			t.Errorf("MCP list_agent_skills updatedBy = %v, want %q", got, adminPubID)
		}
	}
	code, rList := restAs(devCtx, http.MethodGet, "/v1/agent-skills?ownerId=tea-a", nil)
	if code != http.StatusOK {
		t.Fatalf("REST list = %d %v", code, rList)
	}
	for _, item := range rList["skills"].([]any) {
		if got := item.(map[string]any)["updatedBy"]; got != adminPubID {
			t.Errorf("REST list updatedBy = %v, want %q", got, adminPubID)
		}
	}
	gList := gqlAs(devCtx, `{ agentSkills(ownerId: "tea-a") { skills { id updatedBy } } }`)
	for _, item := range gList["agentSkills"].(map[string]any)["skills"].([]any) {
		if got := item.(map[string]any)["updatedBy"]; got != adminPubID {
			t.Errorf("GraphQL agentSkills updatedBy = %v, want %q", got, adminPubID)
		}
	}
}

func TestAgentSkillWriteFailsClosedOnKeyCreatorLookupError(t *testing.T) {
	const (
		adminSub   = "11111111-1111-4111-8111-111111111111"
		adminKeyID = "22222222-2222-4222-8222-222222222222"
	)

	fake := newFakeSkills()
	creators := &failingAfterSkillKeyCreators{
		creators: map[string]string{adminKeyID: adminSub},
	}
	svc := environmentService("tea-a", newFakeEnvironments())
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{
		adminSub:   "admin",
		adminKeyID: "admin",
	}}
	svc.KeyCreators = creators
	svc.Skills = fake

	keyCtx := apiKeyCaller(adminKeyID)

	// Fail on call 3 (after AuthorizeWorkspaceTarget's 2 keyCeiling calls) during Create.
	creators.calls = 0
	creators.failAfter = 2
	creators.failErr = errors.New("hydra unavailable")
	if _, err := svc.CreateAgentSkill(keyCtx, "tea-a", AgentSkillInput{
		Name: str("fail-closed"), Description: str("Should not persist"), Body: str("Body\n"),
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("CreateAgentSkill err = %v, want ErrAuthzUnavailable", err)
	}
	if len(fake.rows) != 0 {
		t.Fatalf("failed CreateAgentSkill wrote %d rows, want 0", len(fake.rows))
	}

	// Seed a skill cleanly, then fail on call 3 during Update.
	creators.failErr = nil
	seeded, err := svc.CreateAgentSkill(keyCtx, "tea-a", AgentSkillInput{
		Name: str("seeded-skill"), Description: str("Seeded"), Body: str("v1\n"),
	})
	if err != nil {
		t.Fatalf("seed CreateAgentSkill: %v", err)
	}

	creators.calls = 0
	creators.failAfter = 2
	creators.failErr = errors.New("hydra unavailable")
	if _, err := svc.UpdateAgentSkill(keyCtx, "tea-a", seeded.ID, AgentSkillInput{
		Body: str("v2\n"),
	}); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("UpdateAgentSkill err = %v, want ErrAuthzUnavailable", err)
	}
	if fake.rows[seeded.ID].Version != 1 || len(fake.versions[seeded.ID]) != 1 {
		t.Fatalf("failed UpdateAgentSkill mutated skill: version=%d versions=%d", fake.rows[seeded.ID].Version, len(fake.versions[seeded.ID]))
	}
}

func TestAgentSkillLegacyKeyUUIDsAndDeletedMarkersOnRead(t *testing.T) {
	const (
		adminSub          = "11111111-1111-4111-8111-111111111111"
		liveKeyUUID       = "22222222-2222-4222-8222-222222222222"
		unattribKeyUUID   = "33333333-3333-4333-8333-333333333333"
		revokedKeyUUID    = "44444444-4444-4444-8444-444444444444"
		unmappedHumanUUID = "55555555-5555-4555-8555-555555555555"
		adminOwnID        = "own-cph1rs3idesc73a2b2mg"
		deletedMapped     = "deleted:own-00000000000000000009"
		deletedMappedOwn  = "own-00000000000000000009"
		deletedUnmapped   = "deleted:own-00000000000000000008"
	)
	adminPubID := ids.UserPublicID(adminOwnID)
	deletedPubID := ids.UserPublicID(deletedMappedOwn)

	fake := newFakeSkills()
	skillID := ids.New(ids.AgentSkill)
	now := time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)
	fake.rows[skillID] = store.AgentSkill{
		ID: skillID, WorkspaceID: "tea-a", Name: "legacy-skill", Description: "Legacy actors",
		Triggers: []string{"user", "model"}, Enabled: true, Body: "Body\n",
		Version: 6, UpdatedBy: liveKeyUUID, CreatedAt: now, UpdatedAt: now,
	}
	fake.versions[skillID] = []store.AgentSkillVersion{
		{SkillID: skillID, Version: 1, ShortID: "0000001", Message: "Add", Content: "v1\n", CreatedBy: liveKeyUUID, CreatedAt: now},
		{SkillID: skillID, Version: 2, ShortID: "0000002", Message: "Update", Content: "v2\n", CreatedBy: unattribKeyUUID, CreatedAt: now},
		{SkillID: skillID, Version: 3, ShortID: "0000003", Message: "Update", Content: "v3\n", CreatedBy: revokedKeyUUID, CreatedAt: now},
		{SkillID: skillID, Version: 4, ShortID: "0000004", Message: "Update", Content: "v4\n", CreatedBy: unmappedHumanUUID, CreatedAt: now},
		{SkillID: skillID, Version: 5, ShortID: "0000005", Message: "Update", Content: "v5\n", CreatedBy: deletedMapped, CreatedAt: now},
		{SkillID: skillID, Version: 6, ShortID: "0000006", Message: "Update", Content: "v6\n", CreatedBy: deletedUnmapped, CreatedAt: now},
	}

	creators := &failingAfterSkillKeyCreators{
		creators:     map[string]string{liveKeyUUID: adminSub},
		unattributed: map[string]bool{unattribKeyUUID: true},
	}
	svc := environmentService("tea-a", newFakeEnvironments())
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{adminSub: "admin"}}
	svc.KeyCreators = creators
	svc.Skills = fake
	svc.UserIDs = fakeSkillUserIDs{ownIDs: map[string]string{
		adminSub:      adminOwnID,
		deletedMapped: deletedMappedOwn,
	}}

	ctx := caller(adminSub)

	// Single read and list resolve the live legacy key UUID to the human creator's usr-… ID.
	gotSkill, err := svc.AgentSkill(ctx, "tea-a", skillID)
	if err != nil || gotSkill.UpdatedBy != adminPubID {
		t.Fatalf("AgentSkill = (%+v, %v), want updatedBy=%q", gotSkill, err, adminPubID)
	}
	gotList, err := svc.AgentSkills(ctx, "tea-a")
	if err != nil || len(gotList.Skills) != 1 || gotList.Skills[0].UpdatedBy != adminPubID {
		t.Fatalf("AgentSkills = (%+v, %v), want updatedBy=%q", gotList, err, adminPubID)
	}

	// Version list + single version reads project every actor class without leaking any internal UUID.
	creators.asked = nil
	vers, err := svc.AgentSkillVersions(ctx, "tea-a", skillID, "", 10)
	if err != nil {
		t.Fatalf("AgentSkillVersions: %v", err)
	}
	wantByVersion := map[int]string{
		1: adminPubID,
		2: "",
		3: "",
		4: "",
		5: deletedPubID,
		6: deletedUnmapped,
	}
	for _, v := range vers.Versions {
		if want := wantByVersion[v.Version]; v.CreatedBy != want {
			t.Errorf("version %d createdBy = %q, want %q", v.Version, v.CreatedBy, want)
		}
		for _, leaked := range []string{adminSub, liveKeyUUID, unattribKeyUUID, revokedKeyUUID, unmappedHumanUUID} {
			if v.CreatedBy == leaked {
				t.Errorf("version %d leaked raw UUID %q", v.Version, leaked)
			}
		}
		single, err := svc.AgentSkillVersion(ctx, "tea-a", skillID, v.Version)
		if err != nil || single.CreatedBy != wantByVersion[v.Version] {
			t.Errorf("AgentSkillVersion(%d) = (%q, %v), want %q", v.Version, single.CreatedBy, err, wantByVersion[v.Version])
		}
	}
	// Deleted-user markers must never be sent to Hydra KeyCreators.
	for _, asked := range creators.asked {
		if store.DeletedSubject(asked) {
			t.Errorf("KeyCreators was queried with deleted marker %q", asked)
		}
	}
}

func TestAgentSkillReadFailsClosedOnUserIDLookupError(t *testing.T) {
	const adminSub = "11111111-1111-4111-8111-111111111111"

	fake := newFakeSkills()
	svc := environmentService("tea-a", newFakeEnvironments())
	svc.Authz = roleChecker{workspace: "tea-a", roles: map[string]string{adminSub: "admin"}}
	svc.Skills = fake

	ctx := caller(adminSub)
	created, err := svc.CreateAgentSkill(ctx, "tea-a", AgentSkillInput{
		Name: str("lookup-err"), Description: str("Lookup failure"), Body: str("Body\n"),
	})
	if err != nil {
		t.Fatalf("CreateAgentSkill: %v", err)
	}

	lookupErr := errors.New("owner_ids unreachable")
	svc.UserIDs = fakeSkillUserIDs{err: lookupErr}

	if _, err := svc.AgentSkills(ctx, "tea-a"); !errors.Is(err, lookupErr) {
		t.Errorf("AgentSkills err = %v, want %v", err, lookupErr)
	}
	if _, err := svc.AgentSkill(ctx, "tea-a", created.ID); !errors.Is(err, lookupErr) {
		t.Errorf("AgentSkill err = %v, want %v", err, lookupErr)
	}
	if _, err := svc.AgentSkillVersions(ctx, "tea-a", created.ID, "", 10); !errors.Is(err, lookupErr) {
		t.Errorf("AgentSkillVersions err = %v, want %v", err, lookupErr)
	}
	if _, err := svc.AgentSkillVersion(ctx, "tea-a", created.ID, 1); !errors.Is(err, lookupErr) {
		t.Errorf("AgentSkillVersion err = %v, want %v", err, lookupErr)
	}
}
