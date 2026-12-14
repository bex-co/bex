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
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// invite_link_preview_test.go is w10/m1115: what Render's invite dialog reads
// from an emailed link or the pending invites. The inviter is named as
// Render's invitedBy names them, beside their email, on every surface; and a
// used link reads as used whoever opens it, so it opens no dialog.

// previews is the invite previews of one caller on each surface that has one:
// REST, GraphQL and MCP for a workspace invite, GraphQL and MCP for an org's.
func previews(t *testing.T, s *Service, ctx context.Context) map[string]surfaceCall {
	t.Helper()
	unwrap := func(c surfaceCall, key string) surfaceCall {
		if c.code == "" {
			c.body, _ = c.body[key].(map[string]any)
		}
		return c
	}
	return map[string]surfaceCall{
		"REST":        restCall(t, s, ctx, http.MethodPost, "/v1/invites/preview", fmt.Sprintf(`{"token":%q}`, wsInviteToken)),
		"GraphQL":     unwrap(gqlCall(t, s, ctx, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { inviteId inviterEmail inviterName alreadyMember } }`, wsInviteToken), nil), "workspaceInvitePreview"),
		"MCP":         mcpCall(t, s, ctx, "preview_workspace_invite", map[string]any{"token": wsInviteToken}),
		"GraphQL org": unwrap(gqlCall(t, s, ctx, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { inviteId inviterEmail inviterName alreadyMember } }`, orgInviteToken), nil), "organizationInvitePreview"),
		"MCP org":     mcpCall(t, s, ctx, "preview_organization_invite", map[string]any{"token": orgInviteToken}),
	}
}

// pendingInvites is the caller's pending invites on each surface, the
// workspace ones on REST, GraphQL and MCP, the org ones on GraphQL and MCP.
func pendingInvites(t *testing.T, s *Service, ctx context.Context) map[string][]any {
	t.Helper()
	return map[string][]any{
		"REST":        asList(restCall(t, s, ctx, http.MethodGet, "/v1/viewer/invites", "").body["list"]),
		"GraphQL":     asList(gqlCall(t, s, ctx, `{ viewerWorkspaceInvites { id inviterEmail inviterName } }`, nil).body["viewerWorkspaceInvites"]),
		"MCP":         asList(mcpCall(t, s, ctx, "list_viewer_workspace_invites", nil).body["invites"]),
		"GraphQL org": asList(gqlCall(t, s, ctx, `{ viewerOrganizationInvites { id inviterEmail inviterName } }`, nil).body["viewerOrganizationInvites"]),
		"MCP org":     asList(mcpCall(t, s, ctx, "list_viewer_organization_invites", nil).body["invites"]),
	}
}

// TestTheInviterIsNamedOnEverySurface: an inviter with a Kratos name is named
// beside their email by the previews and the pending invites on REST, GraphQL
// and MCP alike, read in the one identity batch that resolves the email; an
// inviter without one carries the email alone (GraphQL null, REST and MCP
// omitted), as Render's dialog then names them by email.
func TestTheInviterIsNamedOnEverySurface(t *testing.T) {
	bob := ctxAs("bob", "bob@example.com")
	for _, tc := range []struct {
		name, inviterName string
	}{
		{name: "named", inviterName: "Ada Admin"},
		{name: "unnamed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := addresseeFixture()
			s, _, _ := addresseeService(st)
			identities := &countingIdentities{fakeIdentities: fakeIdentities{"admin-1": {Email: "admin@example.com", Name: tc.inviterName}}}
			s.Identities = identities

			check := func(surface string, got map[string]any) {
				t.Helper()
				if got["inviterEmail"] != "admin@example.com" {
					t.Errorf("%s: inviterEmail = %v, want admin@example.com", surface, got["inviterEmail"])
				}
				name, present := got["inviterName"]
				switch {
				case tc.inviterName != "" && name != tc.inviterName:
					t.Errorf("%s: inviterName = %v, want %q", surface, name, tc.inviterName)
				case tc.inviterName == "" && name != nil:
					t.Errorf("%s: inviterName = %v, want none", surface, name)
				case tc.inviterName == "" && present && !strings.HasPrefix(surface, "GraphQL"):
					t.Errorf("%s: an unnamed inviter's inviterName is present (%v); REST and MCP omit it", surface, name)
				}
			}
			for surface, c := range previews(t, s, bob) {
				if c.code != "" {
					t.Fatalf("%s preview refused: %s %s", surface, c.code, c.msg)
				}
				check(surface+" preview", c.body)
			}
			for surface, list := range pendingInvites(t, s, bob) {
				if len(list) != 1 {
					t.Fatalf("%s: pending invites = %v, want one", surface, list)
				}
				check(surface+" pending", list[0].(map[string]any))
			}
			if identities.emails != 0 {
				t.Errorf("the inviter was read by %d email-only lookups beside the identity batch; one batch reads both", identities.emails)
			}
		})
	}
}

// TestThePendingInvitesNameTheirInvitersInOneBatch: several invites from
// several inviters cost one identity read, not one per invite.
func TestThePendingInvitesNameTheirInvitersInOneBatch(t *testing.T) {
	st := addresseeFixture()
	st.invites["inv-ws-2"] = store.Invite{
		ID: "inv-ws-2", TenantID: "tea-1", Email: "bob@example.com", Role: "developer",
		Token: strings.Repeat("a", 32), InvitedBy: "admin-2", CreatedAt: time.Unix(12, 0), ExpiresAt: time.Now().Add(time.Hour),
	}
	s, _, _ := addresseeService(st)
	identities := &countingIdentities{fakeIdentities: fakeIdentities{
		"admin-1": {Email: "admin@example.com", Name: "Ada Admin"},
		"admin-2": {Email: "grace@example.com", Name: "Grace"},
	}}
	s.Identities = identities
	invs, err := s.ListReceivedInvites(ctxAs("bob", "bob@example.com"))
	if err != nil || len(invs) != 2 {
		t.Fatalf("pending invites = %+v, %v", invs, err)
	}
	named := map[string]string{}
	for _, inv := range invs {
		named[inv.InviterEmail] = inv.InviterName
	}
	if named["admin@example.com"] != "Ada Admin" || named["grace@example.com"] != "Grace" {
		t.Errorf("inviters = %v", named)
	}
	if identities.batches != 1 || identities.emails != 0 {
		t.Errorf("identity reads: %d batches and %d email reads, want one batch", identities.batches, identities.emails)
	}
}

// TestAUsedInviteReadsAsUsedWhoeverOpensIt: once accepted, an invite's link
// answers INVITE_ALREADY_ACCEPTED on every surface, for the member who used it
// as for anyone else, so the dashboard opens no dialog for it; a lapsed one
// answers INVITE_EXPIRED to a member too. alreadyMember is left to a
// still-pending invite whose invitee already belongs.
func TestAUsedInviteReadsAsUsedWhoeverOpensIt(t *testing.T) {
	bob := ctxAs("bob", "bob@example.com")
	carol := ctxAs("carol", "carol@example.com")

	t.Run("accepted", func(t *testing.T) {
		st := addresseeFixture()
		s, _, _ := addresseeService(st)
		if _, err := s.AcceptInvite(bob, InviteRef{Token: wsInviteToken}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AcceptOrganizationInvite(bob, InviteRef{Token: orgInviteToken}); err != nil {
			t.Fatal(err)
		}
		for who, ctx := range map[string]context.Context{"the member who used it": bob, "another account": carol} {
			for surface, c := range previews(t, s, ctx) {
				if c.code != InviteErrorAlreadyAccepted {
					t.Errorf("%s, %s: preview = %q %v, want %s", who, surface, c.code, c.body, InviteErrorAlreadyAccepted)
				}
			}
		}
	})

	t.Run("lapsed, to a member", func(t *testing.T) {
		st := addresseeFixture()
		st.seedMember("bob", "viewer")
		st.orgMembers["bob"] = store.OrganizationMember{OrganizationID: "org-1", Subject: "bob", Role: core.OrgRoleMember}
		inv := st.invites["inv-ws"]
		inv.ExpiresAt = time.Now().Add(-time.Hour)
		st.invites["inv-ws"] = inv
		org := st.orgInvites["inv-org"]
		org.ExpiresAt = time.Now().Add(-time.Hour)
		st.orgInvites["inv-org"] = org
		s, _, _ := addresseeService(st)
		for surface, c := range previews(t, s, bob) {
			if c.code != InviteErrorExpired {
				t.Errorf("%s: preview = %q %v, want %s", surface, c.code, c.body, InviteErrorExpired)
			}
		}
	})

	t.Run("pending, to a member", func(t *testing.T) {
		st := addresseeFixture()
		st.seedMember("bob", "viewer")
		st.orgMembers["bob"] = store.OrganizationMember{OrganizationID: "org-1", Subject: "bob", Role: core.OrgRoleMember}
		s, _, _ := addresseeService(st)
		for surface, c := range previews(t, s, bob) {
			if c.code != "" || c.body["alreadyMember"] != true {
				t.Errorf("%s: preview = %q %v, want alreadyMember", surface, c.code, c.body)
			}
		}
		for surface, c := range previews(t, s, carol) {
			if c.code != "" || c.body["alreadyMember"] != false {
				t.Errorf("%s: another account's preview = %q %v, want a pending invite", surface, c.code, c.body)
			}
		}
	})
}
