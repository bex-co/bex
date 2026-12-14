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

package members

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeOrgRoleStore struct {
	*fakeOrgInviteStore
	workspaces    map[string][]store.OrganizationMemberWorkspace
	workspacesErr error
}

func newFakeOrgRoleStore() *fakeOrgRoleStore {
	return &fakeOrgRoleStore{
		fakeOrgInviteStore: newFakeOrgInviteStore(),
		workspaces:         map[string][]store.OrganizationMemberWorkspace{},
	}
}

func (f *fakeOrgRoleStore) SubjectOrganizationWorkspaces(_ context.Context, _, subject string) ([]string, error) {
	if f.workspacesErr != nil {
		return nil, f.workspacesErr
	}
	ws := f.workspaces[subject]
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.WorkspaceID)
	}
	return out, nil
}

func (f *fakeOrgRoleStore) OrganizationMemberWorkspaces(_ context.Context, _ string) (map[string][]store.OrganizationMemberWorkspace, error) {
	if f.workspacesErr != nil {
		return nil, f.workspacesErr
	}
	return f.workspaces, nil
}

func (f *fakeOrgRoleStore) SetOrganizationMemberRole(_ context.Context, orgID, subject, role string) (string, error) {
	m, ok := f.orgMembers[subject]
	if !ok || orgID != f.org.ID {
		return "", store.ErrNotFound
	}
	prev := m.Role
	m.Role = role
	f.orgMembers[subject] = m
	return prev, nil
}

type ownerErrStore struct {
	*fakeStore
	ownerErr error
}

func (s *ownerErrStore) TenantOwnerSubject(context.Context, string) (string, error) {
	return "", s.ownerErr
}

// TestChangeOrganizationRoleMatchesListAcrossGraphQLAndMCP pins w33/030
// (w34-routine/331): ChangeOrganizationRole must return non-nil Workspaces,
// non-nil WorkspaceRoles, and IsSelf matching ListOrganizationMembers across
// GraphQL and MCP for both members with workspaces and members with zero
// workspaces.
func TestChangeOrganizationRoleMatchesListAcrossGraphQLAndMCP(t *testing.T) {
	st := newFakeOrgRoleStore()
	st.orgMembers["owner-1"] = store.OrganizationMember{
		OrganizationID: "org-1", Subject: "owner-1", Role: core.OrgRoleOwner, CreatedAt: time.Unix(10, 0),
	}
	st.orgMembers["with-ws"] = store.OrganizationMember{
		OrganizationID: "org-1", Subject: "with-ws", Role: core.OrgRoleMember, CreatedAt: time.Unix(20, 0),
	}
	st.orgMembers["no-ws"] = store.OrganizationMember{
		OrganizationID: "org-1", Subject: "no-ws", Role: core.OrgRoleMember, CreatedAt: time.Unix(30, 0),
	}
	st.workspaces["owner-1"] = []store.OrganizationMemberWorkspace{
		{WorkspaceID: "tea-1", Role: "admin"},
	}
	st.workspaces["with-ws"] = []store.OrganizationMemberWorkspace{
		{WorkspaceID: "tea-1", Role: "developer"},
		{WorkspaceID: "tea-2", Role: "admin"},
	}

	s := svc(st, newFakeGranter(), nil, allowAll{})
	s.OrgTuples = &fakeOrgTupleWriter{}
	s.Identities = fakeIdentities{
		"owner-1": {Email: "owner@example.com"},
		"with-ws": {Email: "with-ws@example.com"},
		"no-ws":   {Email: "no-ws@example.com"},
	}

	queryObj := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
	mutObj := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: queryObj, Mutation: mutObj})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	s.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := ctxWith("owner-1")
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	defer cs.Close()

	type gqlOrgMember struct {
		UserID         string                            `json:"userId"`
		Email          string                            `json:"email"`
		Role           string                            `json:"role"`
		CreatedAt      string                            `json:"createdAt"`
		Workspaces     []string                          `json:"workspaces"`
		WorkspaceRoles []OrganizationMemberWorkspaceView `json:"workspaceRoles"`
		IsSelf         bool                              `json:"isSelf"`
	}

	listGQL := func(t *testing.T) map[string]gqlOrgMember {
		t.Helper()
		res := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `query($org: String!) {
				organizationMembers(organizationId: $org) {
					userId email role createdAt workspaces workspaceRoles { workspaceId role } isSelf
				}
			}`,
			VariableValues: map[string]any{"org": "org-1"},
			Context:        ctx,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("organizationMembers errors: %v", res.Errors)
		}
		raw, _ := json.Marshal(res.Data)
		var out struct {
			Members []gqlOrgMember `json:"organizationMembers"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode organizationMembers: %v (%s)", err, raw)
		}
		byID := map[string]gqlOrgMember{}
		for _, m := range out.Members {
			byID[m.UserID] = m
		}
		return byID
	}

	listMCP := func(t *testing.T) map[string]OrganizationMemberView {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "list_organization_members",
			Arguments: map[string]any{"organizationId": "org-1"},
		})
		if err != nil || res.IsError {
			t.Fatalf("list_organization_members: err=%v res=%+v", err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out struct {
			Members []OrganizationMemberView `json:"members"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode list_organization_members: %v (%s)", err, raw)
		}
		byID := map[string]OrganizationMemberView{}
		for _, m := range out.Members {
			byID[m.UserID] = m
		}
		return byID
	}

	withWSUserID := memberSpellings(t, st.fakeStore, "with-ws")["usr"]
	noWSUserID := memberSpellings(t, st.fakeStore, "no-ws")["usr"]
	ownerUserID := memberSpellings(t, st.fakeStore, "owner-1")["usr"]

	if listed := listGQL(t); !listed[ownerUserID].IsSelf || listed[withWSUserID].IsSelf || listed[noWSUserID].IsSelf {
		t.Fatalf("organizationMembers isSelf = owner:%v with-ws:%v no-ws:%v, want true/false/false",
			listed[ownerUserID].IsSelf, listed[withWSUserID].IsSelf, listed[noWSUserID].IsSelf)
	}

	cases := []struct {
		name               string
		userID             string
		gqlRole            string
		mcpRole            string
		wantWorkspaces     []string
		wantWorkspaceRoles []OrganizationMemberWorkspaceView
		wantEmptyRawArray  bool
	}{
		{
			name:           "member with org workspaces",
			userID:         withWSUserID,
			gqlRole:        "OWNER",
			mcpRole:        "OWNER", // no-op on MCP after GraphQL promotion
			wantWorkspaces: []string{"tea-1", "tea-2"},
			wantWorkspaceRoles: []OrganizationMemberWorkspaceView{
				{WorkspaceID: "tea-1", Role: "DEVELOPER"},
				{WorkspaceID: "tea-2", Role: "ADMIN"},
			},
		},
		{
			name:               "member with zero org workspaces",
			userID:             noWSUserID,
			gqlRole:            "GUEST",
			mcpRole:            "OWNER", // updated role on MCP
			wantWorkspaces:     []string{},
			wantWorkspaceRoles: []OrganizationMemberWorkspaceView{},
			wantEmptyRawArray:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// GraphQL mutation selecting workspaceRoles, workspaces, and isSelf.
			gqlRes := graphql.Do(graphql.Params{
				Schema: schema,
				RequestString: `mutation($org: String!, $u: String!, $r: String!) {
					changeOrganizationMemberRole(organizationId: $org, userId: $u, role: $r) {
						userId email role createdAt workspaces workspaceRoles { workspaceId role } isSelf
					}
				}`,
				VariableValues: map[string]any{"org": "org-1", "u": tc.userID, "r": tc.gqlRole},
				Context:        ctx,
			})
			if len(gqlRes.Errors) > 0 {
				t.Fatalf("changeOrganizationMemberRole GraphQL errors: %v", gqlRes.Errors)
			}
			rawGQL, _ := json.Marshal(gqlRes.Data)
			var gqlOut struct {
				Member gqlOrgMember `json:"changeOrganizationMemberRole"`
			}
			if err := json.Unmarshal(rawGQL, &gqlOut); err != nil {
				t.Fatalf("decode GraphQL mutation: %v (%s)", err, rawGQL)
			}
			if gqlOut.Member.WorkspaceRoles == nil || gqlOut.Member.Workspaces == nil {
				t.Fatalf("GraphQL returned nil slices: %+v (%s)", gqlOut.Member, rawGQL)
			}
			if !reflect.DeepEqual(gqlOut.Member.Workspaces, tc.wantWorkspaces) {
				t.Errorf("GraphQL workspaces = %#v, want %#v", gqlOut.Member.Workspaces, tc.wantWorkspaces)
			}
			if !reflect.DeepEqual(gqlOut.Member.WorkspaceRoles, tc.wantWorkspaceRoles) {
				t.Errorf("GraphQL workspaceRoles = %#v, want %#v", gqlOut.Member.WorkspaceRoles, tc.wantWorkspaceRoles)
			}
			if gqlOut.Member.IsSelf {
				t.Errorf("GraphQL isSelf = true, want false")
			}
			if want := listGQL(t)[tc.userID]; !reflect.DeepEqual(gqlOut.Member, want) {
				t.Errorf("GraphQL changeOrganizationMemberRole = %+v, want parity with organizationMembers %+v", gqlOut.Member, want)
			}

			// MCP mutation: verify raw JSON never emits null for workspaceRoles/workspaces
			// and matches list_organization_members byte-for-byte.
			mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "change_organization_member_role",
				Arguments: map[string]any{"organizationId": "org-1", "userId": tc.userID, "role": tc.mcpRole},
			})
			if err != nil || mcpRes.IsError {
				t.Fatalf("MCP change_organization_member_role: err=%v res=%+v", err, mcpRes)
			}
			rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(rawMCP, &fields); err != nil {
				t.Fatalf("decode MCP raw fields: %v (%s)", err, rawMCP)
			}
			if string(fields["workspaceRoles"]) == "null" || string(fields["workspaces"]) == "null" {
				t.Fatalf("MCP emitted null array: %s", rawMCP)
			}
			if tc.wantEmptyRawArray {
				if string(fields["workspaceRoles"]) != "[]" || string(fields["workspaces"]) != "[]" {
					t.Fatalf("MCP zero-workspace arrays = workspaces:%s workspaceRoles:%s, want []", fields["workspaces"], fields["workspaceRoles"])
				}
			}
			var gotMCP OrganizationMemberView
			if err := json.Unmarshal(rawMCP, &gotMCP); err != nil {
				t.Fatalf("decode MCP view: %v (%s)", err, rawMCP)
			}
			if want := listMCP(t)[tc.userID]; !reflect.DeepEqual(gotMCP, want) {
				t.Errorf("MCP change_organization_member_role = %+v, want parity with list_organization_members %+v", gotMCP, want)
			}
		})
	}

	t.Run("workspaces lookup error surfaces", func(t *testing.T) {
		st.workspacesErr = errors.New("db unreachable")
		defer func() { st.workspacesErr = nil }()
		if _, err := s.ChangeOrganizationRole(ctx, "org-1", withWSUserID, "MEMBER"); err == nil {
			t.Fatal("ChangeOrganizationRole with OrganizationMemberWorkspaces error = nil, want error")
		}
	})
}

// TestChangeRoleIsOwnerMatchesListAcrossSurfaces pins w33/030 (the remaining
// IsOwner gap of w34-routine/268): mutatedMemberView must populate IsOwner via
// TenantOwnerSubject on both no-op and updated role returns so REST, GraphQL,
// and MCP agree with List.
func TestChangeRoleIsOwnerMatchesListAcrossSurfaces(t *testing.T) {
	listBySubject := func(t *testing.T, s *Service, ctx context.Context) map[string]MemberView {
		t.Helper()
		ms, err := s.List(ctx, "tea-1")
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		out := map[string]MemberView{}
		for _, m := range ms {
			out[m.Subject] = m
		}
		return out
	}

	t.Run("same-role noop on workspace creator preserves isOwner across REST GraphQL and MCP", func(t *testing.T) {
		st := ownerWorkspace(t, "owner-1", "admin-2")
		s := svc(st, newFakeGranter(), nil, allowAll{})
		s.Identities = fakeIdentities{
			"owner-1": {Email: "owner@example.com", MFAEnabled: true},
			"admin-2": {Email: "admin2@example.com"},
		}
		ctx := ctxWith("admin-2")
		ownerUserID := memberSpellings(t, st, "owner-1")["usr"]

		want := listBySubject(t, s, ctx)["owner-1"]
		if !want.IsOwner || !strings.HasPrefix(want.UserID, "usr-") || want.Email != "owner@example.com" || !want.MFAEnabled || !want.IdentityResolved || want.IsSelf {
			t.Fatalf("unexpected List baseline for owner-1: %+v", want)
		}

		// Service direct (no-op path).
		gotSvc, err := s.ChangeRole(ctx, "tea-1", ownerUserID, "ADMIN")
		if err != nil {
			t.Fatalf("ChangeRole noop: %v", err)
		}
		if !reflect.DeepEqual(gotSvc, want) {
			t.Fatalf("ChangeRole noop = %+v, want List parity %+v", gotSvc, want)
		}

		// REST PATCH /v1/workspaces/{workspaceId}/members/{userId}.
		mux := http.NewServeMux()
		s.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodPatch, "/v1/workspaces/tea-1/members/"+ownerUserID, strings.NewReader(`{"role":"ADMIN"}`)).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST PATCH = %d %s", rec.Code, rec.Body)
		}
		var gotREST MemberView
		if err := json.Unmarshal(rec.Body.Bytes(), &gotREST); err != nil {
			t.Fatalf("decode REST: %v (%s)", err, rec.Body)
		}
		wantWire := want
		wantWire.Subject = "" // json:"-"
		if !reflect.DeepEqual(gotREST, wantWire) {
			t.Errorf("REST PATCH = %+v, want %+v", gotREST, wantWire)
		}

		// GraphQL Mutation.changeWorkspaceMemberRole.
		queryObj := graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()})
		mutObj := graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()})
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: queryObj, Mutation: mutObj})
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `mutation($w: String!, $u: String!, $r: String!) {
				changeWorkspaceMemberRole(workspaceId: $w, userId: $u, role: $r) {
					userId email role createdAt mfaEnabled identityResolved isOwner isSelf
				}
			}`,
			VariableValues: map[string]any{"w": "tea-1", "u": ownerUserID, "r": "ADMIN"},
			Context:        ctx,
		})
		if len(gqlRes.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v", gqlRes.Errors)
		}
		rawGQL, _ := json.Marshal(gqlRes.Data)
		var gqlOut struct {
			Member MemberView `json:"changeWorkspaceMemberRole"`
		}
		if err := json.Unmarshal(rawGQL, &gqlOut); err != nil {
			t.Fatalf("decode GraphQL: %v (%s)", err, rawGQL)
		}
		if !reflect.DeepEqual(gqlOut.Member, wantWire) {
			t.Errorf("GraphQL changeWorkspaceMemberRole = %+v, want %+v", gqlOut.Member, wantWire)
		}

		// MCP change_workspace_member_role.
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		s.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		mcpCtx := core.WithWorkspace(ctx, "tea-1")
		if _, err := srv.Connect(mcpCtx, serverT, nil); err != nil {
			t.Fatalf("mcp connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(mcpCtx, clientT, nil)
		if err != nil {
			t.Fatalf("mcp client connect: %v", err)
		}
		defer cs.Close()
		mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "change_workspace_member_role",
			Arguments: map[string]any{"userId": ownerUserID, "role": "ADMIN"},
		})
		if err != nil || mcpRes.IsError {
			t.Fatalf("MCP change_workspace_member_role: err=%v res=%+v", err, mcpRes)
		}
		rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
		var gotMCP MemberView
		if err := json.Unmarshal(rawMCP, &gotMCP); err != nil {
			t.Fatalf("decode MCP: %v (%s)", err, rawMCP)
		}
		if !reflect.DeepEqual(gotMCP, wantWire) {
			t.Errorf("MCP change_workspace_member_role = %+v, want %+v", gotMCP, wantWire)
		}
	})

	t.Run("updated role on bound creator returns isOwner true matching List", func(t *testing.T) {
		st := newFakeStore(store.PlanPro)
		st.ownerSubject = "owner-1"
		st.seedMember("owner-1", "developer")
		st.seedMember("admin-2", "admin")
		s := svc(st, newFakeGranter(), nil, allowAll{})
		s.Identities = fakeIdentities{"owner-1": {Email: "owner@example.com", MFAEnabled: true}}
		ctx := ctxWith("admin-2")

		got, err := s.ChangeRole(ctx, "tea-1", "owner-1", "ADMIN")
		if err != nil {
			t.Fatalf("ChangeRole promote bound creator: %v", err)
		}
		want := listBySubject(t, s, ctx)["owner-1"]
		if !got.IsOwner {
			t.Fatalf("ChangeRole updated bound creator IsOwner = false, want true")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ChangeRole updated = %+v, want List parity %+v", got, want)
		}
	})

	t.Run("demoting workspace creator clears isOwner matching List", func(t *testing.T) {
		st := ownerWorkspace(t, "owner-1", "admin-2")
		s := svc(st, newFakeGranter(), nil, allowAll{})
		s.Identities = fakeIdentities{"owner-1": {Email: "owner@example.com", MFAEnabled: true}}
		ctx := ctxWith("admin-2")

		got, err := s.ChangeRole(ctx, "tea-1", "owner-1", "DEVELOPER")
		if err != nil {
			t.Fatalf("ChangeRole demote creator: %v", err)
		}
		want := listBySubject(t, s, ctx)["owner-1"]
		if got.IsOwner {
			t.Fatalf("demoted creator IsOwner = true, want false")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ChangeRole demote = %+v, want List parity %+v", got, want)
		}
	})

	t.Run("updated role on non-owner returns isOwner false matching List", func(t *testing.T) {
		st := ownerWorkspace(t, "owner-1", "admin-2")
		st.seedMember("dev-3", "developer")
		s := svc(st, newFakeGranter(), nil, allowAll{})
		s.Identities = fakeIdentities{"dev-3": {Email: "dev3@example.com"}}
		ctx := ctxWith("admin-2")

		got, err := s.ChangeRole(ctx, "tea-1", "dev-3", "ADMIN")
		if err != nil {
			t.Fatalf("ChangeRole dev-3: %v", err)
		}
		want := listBySubject(t, s, ctx)["dev-3"]
		if got.IsOwner {
			t.Fatalf("non-owner IsOwner = true, want false")
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ChangeRole non-owner = %+v, want List parity %+v", got, want)
		}
	})

	t.Run("TenantOwnerSubject store error surfaces on noop and updated returns", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			role string
		}{
			{name: "noop", role: "DEVELOPER"},
			{name: "updated", role: "ADMIN"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				base := ownerWorkspace(t, "owner-1", "admin-2")
				base.seedMember("dev-3", "developer")
				st := &ownerErrStore{fakeStore: base, ownerErr: errors.New("owner lookup failed")}
				s := svc(st, newFakeGranter(), nil, allowAll{})
				if _, err := s.ChangeRole(ctxWith("admin-2"), "tea-1", "dev-3", tc.role); err == nil {
					t.Fatalf("ChangeRole(%s) with TenantOwnerSubject error = nil, want error", tc.name)
				}
			})
		}
	})
}
