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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// TestWhoEndsAMembershipOrAnInviteE2E walks every operation that removes a
// workspace member, leaves a workspace or revokes an invite, on real Postgres
// and OpenFGA: an app a person connected with bex.read and bex.write is refused
// and ends nothing, an Admin's API key does what Render's keys do, and the bex
// CLI and a session do all of it (ADR012 §7).
func TestWhoEndsAMembershipOrAnInviteE2E(t *testing.T) {
	keys := &creatorKeys{run: uniqueRunSuffix(), keys: map[string]apikeys.APIKey{}}
	e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
		base.KeyCreators = keys
		base.KeyGrants = base.Workspace.(core.KeyGrantResolver)
		base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		deps.APIKeys = keys
		deps.KeyBinder = base.Workspace.(apikeys.KeyBinder)
	})
	ctx := context.Background()
	alice := e.person("alice")
	ws, err := e.st.CreateWorkspace(ctx, "ends-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), ws.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, ws.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	orgID := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id } } }`, ws.ID))["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)["id"].(string)
	aliceKey := keyOf(e.ok(alice, fmt.Sprintf(`mutation { createApiKey(name: "members", ownerId: %q) { id } }`, ws.ID))["createApiKey"].(map[string]any)["id"].(string))

	n := 0
	fresh := func(kind string) string { n++; return fmt.Sprintf("%s%d-%s", kind, n, e.stamp) }
	member := func() string {
		t.Helper()
		subject := fresh("member")
		if err := e.st.AddMember(ctx, subject, ws.ID, "developer"); err != nil {
			t.Fatal(err)
		}
		if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, ws.ID, "user:"+subject, "developer"); err != nil {
			t.Fatal(err)
		}
		return subject
	}
	isMember := func(subject string) bool {
		t.Helper()
		role, err := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+subject, core.RelCanView, core.WorkspaceObject(ws.ID))
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.st.GetTenantMember(ctx, ws.ID, subject)
		if row := err == nil; row != role {
			t.Errorf("%s: row %v, role %v; want them to agree", subject, row, role)
		}
		return err == nil
	}
	invite := func() string {
		t.Helper()
		return e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, ws.ID, fresh("invitee")+"@example.com"))["inviteWorkspaceMember"].(map[string]any)["id"].(string)
	}
	invited := func(id string) bool { _, err := e.st.GetInvite(ctx, ws.ID, id); return err == nil }
	orgInvite := func() string {
		t.Helper()
		return e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q) { id } }`, orgID, fresh("invitee")+"@example.com"))["inviteOrganizationMember"].(map[string]any)["id"].(string)
	}
	orgInvited := func(id string) bool {
		t.Helper()
		return strings.Contains(fmt.Sprint(e.ok(alice, fmt.Sprintf(`{ organizationInvites(organizationId: %q) { id } }`, orgID))), id)
	}

	// Each surface's call names its target as {target} and answers "" when it
	// went through, else its refusal.
	naming := func(call, target string) string { return strings.ReplaceAll(call, "{target}", target) }
	rest := func(path string) func(core.Identity, string) string {
		return func(id core.Identity, target string) string {
			t.Helper()
			status, body := restAs(t, e.srv, id, http.MethodDelete, naming(path, target), "")
			if status == http.StatusNoContent {
				return ""
			}
			return fmt.Sprintf("%d %v", status, body)
		}
	}
	gql := func(mutation string) func(core.Identity, string) string {
		return func(id core.Identity, target string) string {
			t.Helper()
			if out := e.gql(id, naming(mutation, target)); out["errors"] != nil {
				return graphqlCode(out) + fmt.Sprint(out["errors"])
			}
			return ""
		}
	}
	tool := func(name string, args map[string]string) func(core.Identity, string) string {
		return func(id core.Identity, target string) string {
			t.Helper()
			named := map[string]any{}
			for arg, value := range args {
				named[arg] = naming(value, target)
			}
			res := mcpCall(t, e.srv, id, name, named)
			if !res.IsError {
				return ""
			}
			return mcpText(res)
		}
	}
	userID := func(call func(core.Identity, string) string) func(core.Identity, string) string {
		return func(id core.Identity, subject string) string {
			t.Helper()
			owned, err := e.st.OwnerIDsForSubjects(ctx, []string{subject})
			if err != nil || owned[subject] == "" {
				t.Fatalf("user id of %s: %v", subject, err)
			}
			return call(id, owned[subject])
		}
	}
	wsPath := "/v1/workspaces/" + ws.ID
	for _, op := range []struct {
		name   string
		self   bool // the target makes the call
		key    bool // an Admin's API key may
		target func() string
		there  func(string) bool
		call   func(core.Identity, string) string
	}{
		{"REST owners remove", false, true, member, isMember, userID(rest("/v1/owners/" + ws.ID + "/members/{target}"))},
		{"REST remove", false, true, member, isMember, rest(wsPath + "/members/{target}")},
		{"GraphQL remove", false, true, member, isMember, gql(`mutation { removeWorkspaceMember(workspaceId: "` + ws.ID + `", userId: "{target}") }`)},
		{"MCP remove", false, true, member, isMember, tool("remove_workspace_member", map[string]string{"workspaceId": ws.ID, "userId": "{target}"})},
		{"REST leave", true, false, member, isMember, rest(wsPath + "/members/me")},
		{"GraphQL leave", true, false, member, isMember, gql(`mutation { leaveWorkspace(workspaceId: "` + ws.ID + `") }`)},
		{"MCP leave", true, false, member, isMember, tool("leave_workspace", map[string]string{"workspaceId": ws.ID})},
		{"REST revoke", false, true, invite, invited, rest(wsPath + "/invites/{target}")},
		{"GraphQL revoke", false, true, invite, invited, gql(`mutation { revokeWorkspaceInvite(workspaceId: "` + ws.ID + `", inviteId: "{target}") }`)},
		{"MCP revoke", false, true, invite, invited, tool("revoke_workspace_invite", map[string]string{"workspaceId": ws.ID, "inviteId": "{target}"})},
		{"GraphQL org revoke", false, false, orgInvite, orgInvited, gql(`mutation { revokeOrganizationInvite(organizationId: "` + orgID + `", inviteId: "{target}") }`)},
		{"MCP org revoke", false, false, orgInvite, orgInvited, tool("revoke_organization_invite", map[string]string{"organizationId": orgID, "inviteId": "{target}"})},
	} {
		target := op.target()
		caller := func(clientID string, platform bool) core.Identity {
			person := alice
			if op.self {
				person = core.Identity{Subject: target, Method: "session", Human: true}
			}
			if clientID == "" {
				return person
			}
			id := through(person, clientID, platform)
			id.CanonicalScopes = core.ScopeRead + " " + core.ScopeWrite
			return id
		}

		if got := op.call(caller("claude", false), target); !strings.Contains(got, "FORBIDDEN") || !strings.Contains(got, "apps connected with OAuth cannot do this") {
			t.Errorf("%s through a connected app = %q, want the class's FORBIDDEN", op.name, got)
		}
		if !op.there(target) {
			t.Errorf("%s through a connected app ended it", op.name)
			target = op.target()
		}
		if got := op.call(aliceKey, target); op.key != (got == "") || op.key == op.there(target) {
			t.Errorf("%s by an Admin's key = %q, still there: %v; want it to go through: %v", op.name, got, op.there(target), op.key)
		}
		for name, clientID := range map[string]string{"the bex CLI": "bex-cli", "a session": ""} {
			if !op.there(target) {
				target = op.target()
			}
			if got := op.call(caller(clientID, true), target); got != "" || op.there(target) {
				t.Errorf("%s through %s = %q, still there: %v; want it ended", op.name, name, got, op.there(target))
			}
		}
	}
}
