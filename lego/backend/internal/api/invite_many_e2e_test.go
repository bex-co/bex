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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// inviteAnswer is the per-address answer every surface gives an invite of
// several emails (w10/m1105): Render's inviteUsersToTeam {success, errors}.
type inviteAnswer struct {
	Success []string                     `json:"success"`
	Invites []struct{ ID, Email string } `json:"invites"`
	Errors  []members.InviteEmailError   `json:"errors"`
}

func decodeInviteAnswer(t *testing.T, v any) inviteAnswer {
	t.Helper()
	raw, _ := json.Marshal(v)
	var a inviteAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("invite answer %s: %v", raw, err)
	}
	return a
}

// assertInviteAnswer checks an answer invited exactly invited and refused
// exactly refused (address -> code), in request order.
func assertInviteAnswer(t *testing.T, surface string, a inviteAnswer, invited []string, refused map[string]string) {
	t.Helper()
	if !slices.Equal(a.Success, invited) || len(a.Invites) != len(invited) {
		t.Errorf("%s invited %v (%d invites), want %v", surface, a.Success, len(a.Invites), invited)
	}
	for i, inv := range a.Invites {
		if i < len(invited) && (inv.Email != invited[i] || !strings.HasPrefix(inv.ID, "inv-")) {
			t.Errorf("%s invite %d = %+v, want %s with an inv- id", surface, i, inv, invited[i])
		}
	}
	got := map[string]string{}
	for _, e := range a.Errors {
		got[e.Email] = e.Code
		if e.Error == "" {
			t.Errorf("%s refused %s without a sentence", surface, e.Email)
		}
	}
	if len(got) != len(refused) {
		t.Errorf("%s refused %v, want %v", surface, got, refused)
	}
	for email, code := range refused {
		if got[email] != code {
			t.Errorf("%s refused %s with %q, want %q", surface, email, got[email], code)
		}
	}
}

// restSend is restAs for an answer that is not a JSON object.
func restSend(t *testing.T, srv *Server, id core.Identity, method, path, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(core.WithIdentity(context.Background(), id))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux := srv.restHandler()
	srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// TestInviteManyAndLapsedInvitesE2E is w10/m1105's definition of done against
// a real Postgres and OpenFGA, on REST, GraphQL and MCP: three emails with one
// member invite two and name the third; a request the seats cannot take
// invites nobody; an invite that lapsed is listed with its expiry, takes no
// seat, can be resent or revoked, and inviting its address again replaces it,
// for a workspace and for an organization; and an org's Billing cap counts the
// addresses of the same request.
func TestInviteManyAndLapsedInvitesE2E(t *testing.T) {
	e := newOrgE2E(t)
	ctx := context.Background()
	alice, bob := e.person("alice"), e.person("bob")
	ws, err := e.st.CreateWorkspace(ctx, "many-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), ws.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, ws.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, 'developer')`, ws.ID, bob.Subject); err != nil {
		t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, ws.ID, "user:"+bob.Subject, "developer"); err != nil {
		t.Fatal(err)
	}
	addr := func(name string) string { return name + "-" + e.stamp + "@example.com" }
	member := map[string]string{bob.Email: members.InviteErrorAlreadyMember}

	// Three emails, one of them a member's: two invited, the third named, on
	// every surface.
	gql := e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q, %q, %q], role: "DEVELOPER") { success invites { id email } errors { email error code } } }`,
		ws.ID, addr("g1"), bob.Email, addr("g2")))["inviteWorkspaceMembers"]
	gqlAnswer := decodeInviteAnswer(t, gql)
	assertInviteAnswer(t, "GraphQL", gqlAnswer, []string{addr("g1"), addr("g2")}, member)

	status, body := restSend(t, e.srv, alice, http.MethodPost, "/v1/workspaces/"+ws.ID+"/members",
		fmt.Sprintf(`{"emails": [%q, %q, %q], "role": "DEVELOPER"}`, addr("r1"), bob.Email, addr("r2")))
	if status != http.StatusOK {
		t.Fatalf("REST invite many = %d %s", status, body)
	}
	var restAnswer inviteAnswer
	if err := json.Unmarshal(body, &restAnswer); err != nil {
		t.Fatal(err)
	}
	assertInviteAnswer(t, "REST", restAnswer, []string{addr("r1"), addr("r2")}, member)

	res := mcpCall(t, e.srv, alice, "invite_workspace_members", map[string]any{
		"workspaceId": ws.ID, "emails": []string{addr("m1"), bob.Email, addr("m2")}, "role": "DEVELOPER"})
	if res.IsError {
		t.Fatalf("MCP invite_workspace_members: %s", mcpText(res))
	}
	mcpAnswer := decodeInviteAnswer(t, res.StructuredContent)
	assertInviteAnswer(t, "MCP", mcpAnswer, []string{addr("m1"), addr("m2")}, member)

	// A request the plan's seats cannot take whole invites nobody, on every
	// surface: a Hobby workspace already has its one member.
	hobby, err := e.st.CreateWorkspace(ctx, "many-hobby-"+e.stamp, store.PlanHobby, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), hobby.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, hobby.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	e.refused(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q, %q], role: "ADMIN") { success } }`,
		hobby.ID, addr("h1"), addr("h2")), core.PlanLimitCode)
	if status, body := restAs(t, e.srv, alice, http.MethodPost, "/v1/workspaces/"+hobby.ID+"/members",
		fmt.Sprintf(`{"emails": [%q, %q], "role": "ADMIN"}`, addr("h1"), addr("h2"))); status != http.StatusBadRequest || body["code"] != core.PlanLimitCode {
		t.Errorf("REST over the seat limit = %d %v, want 400 PLAN_LIMIT", status, body)
	}
	e.mcpRefused(alice, "invite_workspace_members", map[string]any{"workspaceId": hobby.ID, "emails": []string{addr("h1"), addr("h2")}, "role": "ADMIN"}, core.PlanLimitCode)
	if invs, err := e.st.ListUnacceptedInvites(ctx, hobby.ID); err != nil || len(invs) != 0 {
		t.Fatalf("a refused request wrote invites %+v %v", invs, err)
	}

	// An invite that lapses is listed with its expiry on every surface and
	// takes no seat.
	seats := func() float64 {
		return e.ok(alice, fmt.Sprintf(`{ workspaceSeatUsage(workspaceId: %q) { used } }`, ws.ID))["workspaceSeatUsage"].(map[string]any)["used"].(float64)
	}
	usedBefore := seats()
	age := func(table, id string) {
		t.Helper()
		if _, err := e.st.Pool.Exec(ctx, `UPDATE `+table+` SET expires_at = now() - interval '1 hour' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	g1, g2 := gqlAnswer.Invites[0].ID, gqlAnswer.Invites[1].ID
	age("tenant_invites", g1)
	if got := seats(); got != usedBefore-1 {
		t.Errorf("seats used after an invite lapsed = %v, want %v", got, usedBefore-1)
	}
	lapsedIn := func(surface string, list any, id string) {
		t.Helper()
		raw, _ := json.Marshal(list)
		var invs []members.InviteView
		if err := json.Unmarshal(raw, &invs); err != nil {
			t.Fatalf("%s list %s: %v", surface, raw, err)
		}
		i := slices.IndexFunc(invs, func(v members.InviteView) bool { return v.ID == id })
		if i < 0 {
			t.Fatalf("%s list omits the lapsed invite %s: %s", surface, id, raw)
		}
		if at, err := time.Parse(time.RFC3339, invs[i].ExpiresAt); err != nil || !at.Before(time.Now()) {
			t.Errorf("%s lists %s expiring %q, want its past expiry", surface, id, invs[i].ExpiresAt)
		}
	}
	lapsedIn("GraphQL", e.ok(alice, fmt.Sprintf(`{ workspaceInvites(workspaceId: %q) { id email expiresAt } }`, ws.ID))["workspaceInvites"], g1)
	status, body = restSend(t, e.srv, alice, http.MethodGet, "/v1/workspaces/"+ws.ID+"/invites", "")
	var restList []members.InviteView
	if status != http.StatusOK || json.Unmarshal(body, &restList) != nil {
		t.Fatalf("REST invites = %d %s", status, body)
	}
	lapsedIn("REST", restList, g1)
	res = mcpCall(t, e.srv, alice, "list_workspace_invites", map[string]any{"workspaceId": ws.ID})
	if res.IsError {
		t.Fatalf("MCP list_workspace_invites: %s", mcpText(res))
	}
	lapsedIn("MCP", res.StructuredContent.(map[string]any)["invites"], g1)

	// Inviting a lapsed address again replaces the invite, on every surface.
	renewed := e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "ADMIN") { id } }`, ws.ID, addr("g1")))["inviteWorkspaceMember"].(map[string]any)["id"].(string)
	if renewed == g1 {
		t.Fatal("GraphQL re-invite kept the lapsed invite's id")
	}
	if _, err := e.st.GetInvite(ctx, ws.ID, g1); err == nil {
		t.Error("the lapsed invite outlived its replacement")
	}
	age("tenant_invites", restAnswer.Invites[0].ID)
	if status, body := restAs(t, e.srv, alice, http.MethodPost, "/v1/workspaces/"+ws.ID+"/members",
		fmt.Sprintf(`{"email": %q, "role": "DEVELOPER"}`, addr("r1"))); status != http.StatusCreated || body["id"] == restAnswer.Invites[0].ID {
		t.Errorf("REST re-invite after expiry = %d %v, want 201 and a new invite", status, body)
	}
	age("tenant_invites", mcpAnswer.Invites[0].ID)
	if res := mcpCall(t, e.srv, alice, "invite_workspace_member", map[string]any{"workspaceId": ws.ID, "email": addr("m1"), "role": "DEVELOPER"}); res.IsError {
		t.Errorf("MCP re-invite after expiry: %s", mcpText(res))
	}
	// An outstanding invite still refuses a second one.
	e.refused(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, ws.ID, addr("g1")), members.InviteErrorAlreadyInvited)

	// A lapsed invite is resent (same id, a fresh expiry) or revoked.
	age("tenant_invites", g2)
	resent := e.ok(alice, fmt.Sprintf(`mutation { resendWorkspaceInvite(workspaceId: %q, inviteId: %q) { id expiresAt } }`, ws.ID, g2))["resendWorkspaceInvite"].(map[string]any)
	if at, err := time.Parse(time.RFC3339, resent["expiresAt"].(string)); resent["id"] != g2 || err != nil || !at.After(time.Now()) {
		t.Errorf("resent lapsed invite = %v, want %s with a future expiry", resent, g2)
	}
	age("tenant_invites", restAnswer.Invites[1].ID)
	if status, _ := restSend(t, e.srv, alice, http.MethodDelete, "/v1/workspaces/"+ws.ID+"/invites/"+restAnswer.Invites[1].ID, ""); status != http.StatusNoContent {
		t.Errorf("REST revoke of a lapsed invite = %d, want 204", status)
	}

	// The same for an organization: Owner alice, Member bob.
	orgID := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id } } }`, ws.ID))["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)["id"].(string)
	inOrg := map[string]string{bob.Email: core.CodeOrganizationAlreadyMember}
	orgGQL := decodeInviteAnswer(t, e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMembers(organizationId: %q, emails: [%q, %q, %q], role: "MEMBER") { success invites { id email } errors { email error code } } }`,
		orgID, addr("o1"), bob.Email, addr("o2")))["inviteOrganizationMembers"])
	assertInviteAnswer(t, "GraphQL org", orgGQL, []string{addr("o1"), addr("o2")}, inOrg)
	res = mcpCall(t, e.srv, alice, "invite_organization_members", map[string]any{
		"organizationId": orgID, "emails": []string{addr("p1"), bob.Email}, "role": "OWNER"})
	if res.IsError {
		t.Fatalf("MCP invite_organization_members: %s", mcpText(res))
	}
	assertInviteAnswer(t, "MCP org", decodeInviteAnswer(t, res.StructuredContent), []string{addr("p1")}, inOrg)

	o1, o2 := orgGQL.Invites[0].ID, orgGQL.Invites[1].ID
	age("organization_invites", o1)
	lapsedIn("GraphQL org", e.ok(alice, fmt.Sprintf(`{ organizationInvites(organizationId: %q) { id email expiresAt } }`, orgID))["organizationInvites"], o1)
	res = mcpCall(t, e.srv, alice, "list_organization_invites", map[string]any{"organizationId": orgID})
	if res.IsError {
		t.Fatalf("MCP list_organization_invites: %s", mcpText(res))
	}
	lapsedIn("MCP org", res.StructuredContent.(map[string]any)["invites"], o1)
	if again := e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q, role: "MEMBER") { id } }`, orgID, addr("o1")))["inviteOrganizationMember"].(map[string]any)["id"]; again == o1 {
		t.Error("org re-invite kept the lapsed invite's id")
	}
	age("organization_invites", o2)
	if ok := e.ok(alice, fmt.Sprintf(`mutation { revokeOrganizationInvite(organizationId: %q, inviteId: %q) }`, orgID, o2))["revokeOrganizationInvite"]; ok != true {
		t.Errorf("revoke a lapsed org invite = %v", ok)
	}

	// An org holds two Billing people, counting the addresses of the same
	// request: the third address of one request is refused.
	billing := decodeInviteAnswer(t, e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMembers(workspaceId: %q, emails: [%q, %q, %q], role: "BILLING") { success invites { id email } errors { email error code } } }`,
		ws.ID, addr("b1"), addr("b2"), addr("b3")))["inviteWorkspaceMembers"])
	assertInviteAnswer(t, "GraphQL billing", billing, []string{addr("b1"), addr("b2")}, map[string]string{addr("b3"): core.CodeOrganizationBillingLimit})
}
