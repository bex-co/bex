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

package workspaces

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// privacyOrgFakeStore extends fakeStore with the OrganizationStore methods
// needed to exercise CreateOrganizationWorkspace and SetWorkspacePrivacy
// offline, tracking DB write counts so negative tests assert zero writes.
type privacyOrgFakeStore struct {
	*fakeStore
	OrganizationStore
	orgs            map[string]store.Organization
	orgRoles        map[string]map[string]string // orgID -> subject -> role
	createCalls     int
	setPrivacyCalls int
}

func newPrivacyOrgFakeStore() *privacyOrgFakeStore {
	return &privacyOrgFakeStore{
		fakeStore: newFakeStore(),
		orgs:      map[string]store.Organization{},
		orgRoles:  map[string]map[string]string{},
	}
}

func (f *privacyOrgFakeStore) seedOrg(orgID, primaryID, owner string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Unix(1700000000, 0).UTC()
	f.orgs[orgID] = store.Organization{
		ID:                 orgID,
		Name:               "Acme Org",
		Plan:               store.PlanScale,
		PrimaryWorkspaceID: primaryID,
		CreatedAt:          now,
	}
	f.orgRoles[orgID] = map[string]string{owner: core.OrgRoleOwner}
	f.tenants[primaryID] = store.Tenant{
		ID:             primaryID,
		Name:           "acme-primary",
		DisplayName:    "Acme Primary",
		Plan:           store.PlanScale,
		OrganizationID: orgID,
		Privacy:        core.PrivacyPublic,
		CreatedAt:      now,
	}
	f.members[primaryID] = []store.TenantMember{{TenantID: primaryID, Subject: owner, Role: "admin"}}
}

func (f *privacyOrgFakeStore) ListOrganizationsForSubject(_ context.Context, subject string) ([]store.OrganizationMembership, error) {
	var out []store.OrganizationMembership
	for orgID, roles := range f.orgRoles {
		if role, ok := roles[subject]; ok {
			out = append(out, store.OrganizationMembership{
				Organization: f.orgs[orgID],
				Role:         role,
			})
		}
	}
	return out, nil
}

func (f *privacyOrgFakeStore) OrganizationRole(_ context.Context, orgID, subject string) (store.Organization, string, error) {
	o, ok := f.orgs[orgID]
	if !ok {
		return store.Organization{}, "", store.ErrNotFound
	}
	role, ok := f.orgRoles[orgID][subject]
	if !ok {
		return store.Organization{}, "", store.ErrNotFound
	}
	return o, role, nil
}

func (f *privacyOrgFakeStore) CreateOrganizationWorkspace(_ context.Context, orgID, name, privacy, creator string) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	o, ok := f.orgs[orgID]
	if !ok {
		return store.Tenant{}, store.ErrNotFound
	}
	id := fmt.Sprintf("tea-org-%d", len(f.tenants)+1)
	t := store.Tenant{
		ID:             id,
		Name:           name,
		DisplayName:    name,
		Plan:           o.Plan,
		OrganizationID: orgID,
		Privacy:        privacy,
		CreatedAt:      time.Unix(1700000000+int64(len(f.tenants)+1), 0).UTC(),
	}
	f.tenants[id] = t
	f.members[id] = []store.TenantMember{{TenantID: id, Subject: creator, Role: "admin"}}
	return t, nil
}

func (f *privacyOrgFakeStore) SetWorkspacePrivacy(_ context.Context, workspaceID, privacy string) (store.Tenant, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setPrivacyCalls++
	t, ok := f.tenants[workspaceID]
	if !ok {
		return store.Tenant{}, false, store.ErrNotFound
	}
	if t.Privacy == privacy {
		return t, false, nil
	}
	t.Privacy = privacy
	f.tenants[workspaceID] = t
	return t, true, nil
}

func newPrivacyTestService(t *testing.T) (*Service, *privacyOrgFakeStore, *recordedTuples, *orgAuditSink, string, string) {
	t.Helper()
	st := newPrivacyOrgFakeStore()
	orgID, wsID, owner := "org-privacy-1", "tea-org-primary", "user-owner"
	st.seedOrg(orgID, wsID, owner)
	tuples := &recordedTuples{}
	sink := &orgAuditSink{}
	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Authz:     &fakeChecker{allow: true},
			Workspace: &fakeResolver{store: st},
			Audit:     sink,
		},
		Store:     st,
		Granter:   &fakeGranter{},
		OrgTuples: tuples,
	}
	return svc, st, tuples, sink, orgID, wsID
}

// TestSetWorkspacePrivacyRejectsBlankAndWhitespace proves SetWorkspacePrivacy
// rejects "" and whitespace-only values with 400 INVALID_PRIVACY before any
// OpenFGA tuple delete, DB write, or audit event — never flipping a public
// workspace to invite_only (w33/031, w34-routine/336).
func TestSetWorkspacePrivacyRejectsBlankAndWhitespace(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-owner", Method: core.MethodSession, Human: true})

	for _, bad := range []string{"", "   ", "\t\n ", "bogus"} {
		t.Run(fmt.Sprintf("%q", bad), func(t *testing.T) {
			svc, st, tuples, sink, _, wsID := newPrivacyTestService(t)

			_, err := svc.SetWorkspacePrivacy(ctx, wsID, bad)
			if !isCoded(err, core.ErrBadRequest, core.CodeInvalidPrivacy) {
				t.Fatalf("SetWorkspacePrivacy(%q) = %v, want 400 %s", bad, err, core.CodeInvalidPrivacy)
			}
			got, err := st.GetTenant(ctx, wsID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Privacy != core.PrivacyPublic {
				t.Fatalf("stored privacy mutated to %q, want %q", got.Privacy, core.PrivacyPublic)
			}
			if st.setPrivacyCalls != 0 {
				t.Fatalf("store.SetWorkspacePrivacy called %d times, want 0", st.setPrivacyCalls)
			}
			if len(tuples.writes) != 0 || len(tuples.deletes) != 0 {
				t.Fatalf("org tuples mutated: writes=%+v deletes=%+v", tuples.writes, tuples.deletes)
			}
			if len(sink.events) != 0 {
				t.Fatalf("audit events emitted = %+v, want 0", sink.events)
			}
		})
	}
}

func TestSetWorkspacePrivacyValidValuesAndCreateDefault(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-owner", Method: core.MethodSession, Human: true})

	t.Run("set accepts public, invite_only, and invite-only", func(t *testing.T) {
		svc, st, tuples, sink, orgID, wsID := newPrivacyTestService(t)

		cases := []struct {
			input       string
			wantPrivacy string
			wantWrites  int
			wantDeletes int
			wantEvents  int
		}{
			{"invite_only", core.PrivacyInviteOnly, 0, 1, 1},
			{" PUBLIC ", core.PrivacyPublic, 1, 1, 2},
			{"Invite-Only", core.PrivacyInviteOnly, 1, 2, 3},
			{"invite-only", core.PrivacyInviteOnly, 1, 2, 3}, // no-op
			{"public", core.PrivacyPublic, 2, 2, 4},
		}
		for _, tc := range cases {
			v, err := svc.SetWorkspacePrivacy(ctx, wsID, tc.input)
			if err != nil {
				t.Fatalf("SetWorkspacePrivacy(%q): %v", tc.input, err)
			}
			if v.OrganizationID != orgID || v.Privacy != tc.wantPrivacy {
				t.Fatalf("SetWorkspacePrivacy(%q) view = {Org:%q Privacy:%q}, want {Org:%q Privacy:%q}",
					tc.input, v.OrganizationID, v.Privacy, orgID, tc.wantPrivacy)
			}
			got, _ := st.GetTenant(ctx, wsID)
			if got.Privacy != tc.wantPrivacy {
				t.Fatalf("stored privacy after %q = %q, want %q", tc.input, got.Privacy, tc.wantPrivacy)
			}
			if len(tuples.writes) != tc.wantWrites || len(tuples.deletes) != tc.wantDeletes {
				t.Fatalf("after %q tuples writes=%d deletes=%d, want %d/%d",
					tc.input, len(tuples.writes), len(tuples.deletes), tc.wantWrites, tc.wantDeletes)
			}
			if len(sink.events) != tc.wantEvents {
				t.Fatalf("after %q audit events=%d, want %d", tc.input, len(sink.events), tc.wantEvents)
			}
		}
	})

	t.Run("create defaults omitted privacy to invite_only and rejects a blank one", func(t *testing.T) {
		svc, st, tuples, sink, orgID, _ := newPrivacyTestService(t)

		v, err := svc.CreateOrganizationWorkspace(ctx, orgID, "default-priv", nil)
		if err != nil {
			t.Fatalf("CreateOrganizationWorkspace(omitted privacy): %v", err)
		}
		if v.OrganizationID != orgID || v.Privacy != core.PrivacyInviteOnly {
			t.Fatalf("omitted privacy view = {Org:%q Privacy:%q}, want {Org:%q Privacy:%q}",
				v.OrganizationID, v.Privacy, orgID, core.PrivacyInviteOnly)
		}

		pub, err := svc.CreateOrganizationWorkspace(ctx, orgID, "explicit-pub", new("PUBLIC"))
		if err != nil {
			t.Fatalf("CreateOrganizationWorkspace(PUBLIC): %v", err)
		}
		if pub.OrganizationID != orgID || pub.Privacy != core.PrivacyPublic {
			t.Fatalf("public view = {Org:%q Privacy:%q}, want {Org:%q Privacy:%q}",
				pub.OrganizationID, pub.Privacy, orgID, core.PrivacyPublic)
		}

		createsBefore := st.createCalls
		tuplesBefore := len(tuples.writes)
		eventsBefore := len(sink.events)
		for _, bad := range []string{"", "   ", "bogus"} {
			if _, err := svc.CreateOrganizationWorkspace(ctx, orgID, "bad-priv", &bad); !isCoded(err, core.ErrBadRequest, core.CodeInvalidPrivacy) {
				t.Fatalf("CreateOrganizationWorkspace(%q) = %v, want 400 %s", bad, err, core.CodeInvalidPrivacy)
			}
		}
		if st.createCalls != createsBefore || len(tuples.writes) != tuplesBefore || len(sink.events) != eventsBefore {
			t.Fatalf("invalid create privacy mutated state: creates %d->%d tuples %d->%d events %d->%d",
				createsBefore, st.createCalls, tuplesBefore, len(tuples.writes), eventsBefore, len(sink.events))
		}
	})
}

// TestMCPOrganizationWorkspaceSchemasAndOutputs proves create_organization_workspace
// and set_workspace_privacy declare enum: ["public", "invite_only"] on privacy,
// expose and populate organizationId and privacy in outputSchema, structuredContent,
// and text JSON, reject blank/whitespace privacy, and leave list_workspaces and
// REST GET /v1/owners unchanged (w33/031, w34-routine/336, w34-routine/337).
func TestMCPOrganizationWorkspaceSchemasAndOutputs(t *testing.T) {
	svc, st, tuples, sink, orgID, wsID := newPrivacyTestService(t)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-owner", Method: core.MethodSession, Human: true})
	ctx = core.WithWorkspace(ctx, wsID)

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	toolsByName := map[string]*mcp.Tool{}
	for _, tl := range listed.Tools {
		toolsByName[tl.Name] = tl
	}

	type propSchema struct {
		Type any      `json:"type"`
		Enum []string `json:"enum"`
	}
	type objSchema struct {
		Properties map[string]propSchema `json:"properties"`
		Required   []string              `json:"required"`
	}
	decodeSchema := func(t *testing.T, name string, raw any) objSchema {
		t.Helper()
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatalf("%s marshal schema: %v", name, err)
		}
		var out objSchema
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("%s unmarshal schema: %v (%s)", name, err, b)
		}
		return out
	}

	wantEnum := []string{core.PrivacyPublic, core.PrivacyInviteOnly}
	for _, tc := range []struct {
		tool            string
		privacyRequired bool
	}{
		{"create_organization_workspace", false},
		{"set_workspace_privacy", true},
	} {
		tl := toolsByName[tc.tool]
		if tl == nil {
			t.Fatalf("missing MCP tool %q", tc.tool)
		}
		inSchema := decodeSchema(t, tc.tool+".inputSchema", tl.InputSchema)
		privProp, ok := inSchema.Properties["privacy"]
		if !ok {
			t.Fatalf("%s inputSchema missing privacy property", tc.tool)
		}
		if privProp.Type != "string" || !slices.Equal(privProp.Enum, wantEnum) {
			t.Fatalf("%s inputSchema.properties.privacy = %+v, want type=string enum=%v", tc.tool, privProp, wantEnum)
		}
		if gotReq := slices.Contains(inSchema.Required, "privacy"); gotReq != tc.privacyRequired {
			t.Fatalf("%s privacy required = %v, want %v (required=%v)", tc.tool, gotReq, tc.privacyRequired, inSchema.Required)
		}

		outSchema := decodeSchema(t, tc.tool+".outputSchema", tl.OutputSchema)
		for _, field := range []string{"id", "name", "slug", "plan", "organizationId", "privacy"} {
			prop, ok := outSchema.Properties[field]
			if !ok || prop.Type != "string" {
				t.Fatalf("%s outputSchema missing string property %q (got %+v)", tc.tool, field, outSchema.Properties)
			}
		}
	}

	assertResultFields := func(t *testing.T, label string, res *mcp.CallToolResult, wantOrgID, wantPrivacy string) {
		t.Helper()
		if res.IsError {
			t.Fatalf("%s returned error: %+v", label, res.Content)
		}
		rawStructured, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("%s marshal structuredContent: %v", label, err)
		}
		var structured map[string]any
		if err := json.Unmarshal(rawStructured, &structured); err != nil {
			t.Fatalf("%s unmarshal structuredContent: %v", label, err)
		}
		if structured["organizationId"] != wantOrgID || structured["privacy"] != wantPrivacy {
			t.Fatalf("%s structuredContent = %s, want organizationId=%q privacy=%q", label, rawStructured, wantOrgID, wantPrivacy)
		}
		if len(res.Content) == 0 {
			t.Fatalf("%s has empty Content", label)
		}
		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("%s Content[0] is %T, want *mcp.TextContent", label, res.Content[0])
		}
		var textObj map[string]any
		if err := json.Unmarshal([]byte(tc.Text), &textObj); err != nil {
			t.Fatalf("%s text JSON invalid: %v (%s)", label, err, tc.Text)
		}
		if textObj["organizationId"] != wantOrgID || textObj["privacy"] != wantPrivacy {
			t.Fatalf("%s text JSON = %s, want organizationId=%q privacy=%q", label, tc.Text, wantOrgID, wantPrivacy)
		}
	}

	// create_organization_workspace: omitted privacy defaults to invite_only and
	// returns both organizationId and privacy.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_organization_workspace",
		Arguments: map[string]any{"organizationId": orgID, "name": "mcp-default"},
	})
	if err != nil {
		t.Fatalf("create_organization_workspace(default): %v", err)
	}
	assertResultFields(t, "create_organization_workspace(default)", res, orgID, core.PrivacyInviteOnly)

	// create_organization_workspace: explicit privacy=public returns public + orgID.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_organization_workspace",
		Arguments: map[string]any{"organizationId": orgID, "name": "mcp-public", "privacy": core.PrivacyPublic},
	})
	if err != nil {
		t.Fatalf("create_organization_workspace(public): %v", err)
	}
	assertResultFields(t, "create_organization_workspace(public)", res, orgID, core.PrivacyPublic)

	assertSchemaEnumError := func(t *testing.T, label string, res *mcp.CallToolResult, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s returned unexpected protocol error: %v", label, err)
		}
		if res == nil || !res.IsError || len(res.Content) == 0 {
			t.Fatalf("%s = %+v, want IsError result", label, res)
		}
		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(tc.Text, "/properties/privacy") || !strings.Contains(tc.Text, "enum") {
			t.Fatalf("%s error content = %+v, want /properties/privacy enum error", label, res.Content[0])
		}
	}

	// create_organization_workspace: explicit blank/whitespace/bogus privacy is
	// rejected by the enum inputSchema before touching the store.
	for _, bad := range []string{"", "   ", "bogus"} {
		createsBefore := st.createCalls
		tuplesBefore := len(tuples.writes)
		eventsBefore := len(sink.events)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "create_organization_workspace",
			Arguments: map[string]any{"organizationId": orgID, "name": "mcp-bad", "privacy": bad},
		})
		assertSchemaEnumError(t, fmt.Sprintf("create_organization_workspace(%q)", bad), res, err)
		if st.createCalls != createsBefore || len(tuples.writes) != tuplesBefore || len(sink.events) != eventsBefore {
			t.Fatalf("create_organization_workspace(%q) mutated side effects", bad)
		}
	}

	// set_workspace_privacy: blank/whitespace/bogus are refused with zero state mutations.
	for _, bad := range []string{"", "   ", "bogus"} {
		createsBefore := st.setPrivacyCalls
		tuplesBefore := len(tuples.deletes)
		eventsBefore := len(sink.events)
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "set_workspace_privacy",
			Arguments: map[string]any{"privacy": bad},
		})
		assertSchemaEnumError(t, fmt.Sprintf("set_workspace_privacy(%q)", bad), res, err)
		if got, _ := st.GetTenant(ctx, wsID); got.Privacy != core.PrivacyPublic {
			t.Fatalf("set_workspace_privacy(%q) mutated privacy to %q", bad, got.Privacy)
		}
		if st.setPrivacyCalls != createsBefore || len(tuples.deletes) != tuplesBefore || len(sink.events) != eventsBefore {
			t.Fatalf("set_workspace_privacy(%q) mutated side effects", bad)
		}
	}

	// set_workspace_privacy: valid flip public -> invite_only -> public returns
	// populated organizationId and privacy in both structuredContent and text JSON.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "set_workspace_privacy",
		Arguments: map[string]any{"privacy": core.PrivacyInviteOnly},
	})
	if err != nil {
		t.Fatalf("set_workspace_privacy(invite_only): %v", err)
	}
	assertResultFields(t, "set_workspace_privacy(invite_only)", res, orgID, core.PrivacyInviteOnly)

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "set_workspace_privacy",
		Arguments: map[string]any{"privacy": core.PrivacyPublic},
	})
	if err != nil {
		t.Fatalf("set_workspace_privacy(public): %v", err)
	}
	assertResultFields(t, "set_workspace_privacy(public)", res, orgID, core.PrivacyPublic)

	// WorkspaceView's json:"-" tags must stay intact: neither MCP list_workspaces
	// nor REST GET /v1/owners exposes organizationId or privacy.
	listRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_workspaces", Arguments: map[string]any{}})
	if err != nil || listRes.IsError {
		t.Fatalf("list_workspaces: %+v %v", listRes, err)
	}
	var mcpOwners []map[string]any
	if err := json.Unmarshal([]byte(listRes.Content[0].(*mcp.TextContent).Text), &mcpOwners); err != nil || len(mcpOwners) == 0 {
		t.Fatalf("list_workspaces decode: %v (%s)", err, listRes.Content[0].(*mcp.TextContent).Text)
	}
	for _, owner := range mcpOwners {
		if _, hasOrg := owner["organizationId"]; hasOrg {
			t.Fatalf("list_workspaces leaked organizationId: %v", owner)
		}
		if _, hasPriv := owner["privacy"]; hasPriv {
			t.Fatalf("list_workspaces leaked privacy: %v", owner)
		}
	}

	rest := httptest.NewRecorder()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	mux.ServeHTTP(rest, httptest.NewRequest(http.MethodGet, "/v1/owners", nil).WithContext(ctx))
	if rest.Code != http.StatusOK {
		t.Fatalf("GET /v1/owners = %d %s", rest.Code, rest.Body)
	}
	var restOwners []struct {
		Owner map[string]any `json:"owner"`
	}
	if err := json.Unmarshal(rest.Body.Bytes(), &restOwners); err != nil || len(restOwners) == 0 {
		t.Fatalf("GET /v1/owners decode: %v (%s)", err, rest.Body)
	}
	for _, row := range restOwners {
		if _, hasOrg := row.Owner["organizationId"]; hasOrg {
			t.Fatalf("GET /v1/owners leaked organizationId: %v", row.Owner)
		}
		if _, hasPriv := row.Owner["privacy"]; hasPriv {
			t.Fatalf("GET /v1/owners leaked privacy: %v", row.Owner)
		}
	}
}
