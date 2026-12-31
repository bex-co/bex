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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// allowEnterprise approves every Enterprise selection: the operator's
// entitlement is not what these tests are about.
type allowEnterprise struct{}

func (allowEnterprise) CheckEnterpriseEntitlement(context.Context, string, string) error { return nil }

// orgE2E is a server over a real Postgres and a real OpenFGA, the way bex-api
// runs (w7/m464): every org verb writes its rows and its tuples, and the
// checks that gate the next verb are OpenFGA's own.
type orgE2E struct {
	t       *testing.T
	srv     *Server
	st      *store.PGStore
	tenants *tenancy.Service
	fga     core.Checker
	stamp   string
}

func newOrgE2E(t *testing.T, opts ...func(*core.Base, *Deps)) *orgE2E {
	t.Helper()
	dbURI, fgaURL := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	tenants := tenancy.NewTenantService(st, checker.(store.MembershipGranter))
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: checker, Workspace: tenants, Audit: st}
	deps := Deps{
		WorkspaceStore:        st,
		MembersStore:          st,
		WorkspaceGranter:      checker.(workspaces.WorkspaceGranter),
		WorkspaceRevoker:      checker.(workspaces.WorkspaceRevoker),
		MembersGranter:        checker.(members.RoleGranter),
		MembersRevoker:        checker.(members.RoleRevoker),
		OrgTuples:             checker.(core.OrganizationTupleWriter),
		EnterpriseEntitlement: allowEnterprise{},
		Identities:            metadataIdentities{},
		Audit:                 &audit.Service{Base: base, Store: st, UserIDs: st, Emails: metadataIdentities{}},
	}
	for _, opt := range opts {
		opt(base, &deps)
	}
	srv := NewServer(base, deps)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	srv.schema = schema
	return &orgE2E{t: t, srv: srv, st: st, tenants: tenants, fga: checker, stamp: fmt.Sprintf("%d", time.Now().UnixNano())}
}

// person is a signed-in human with a personal Hobby workspace, as onboarding
// makes on first sign-in.
func (e *orgE2E) person(name string) core.Identity {
	e.t.Helper()
	subject := name + "-" + e.stamp
	if _, err := e.tenants.EnsureTenant(context.Background(), subject, subject+"@example.com"); err != nil {
		e.t.Fatalf("onboard %s: %v", subject, err)
	}
	return core.Identity{Subject: subject, Method: "session", Human: true, Email: subject + "@example.com", EmailVerified: true}
}

// joinInvites is a person clicking Join on each invite sent to them
// (w10/m1104): signing in again joins nothing, so they read their pending
// workspace and org invites and accept each by its id.
func (e *orgE2E) joinInvites(id core.Identity) {
	e.t.Helper()
	e.tenants.InvalidateTenant(id.Subject)
	if _, err := e.tenants.EnsureTenant(context.Background(), id.Subject, id.Email); err != nil {
		e.t.Fatalf("sign in %s: %v", id.Subject, err)
	}
	if got := e.ok(id, `{ viewerWorkspaceInvites { id } viewerOrganizationInvites { id } }`); len(got["viewerWorkspaceInvites"].([]any))+len(got["viewerOrganizationInvites"].([]any)) == 0 {
		e.t.Fatalf("%s has no pending invite to join", id.Subject)
	} else {
		for _, inv := range got["viewerWorkspaceInvites"].([]any) {
			e.ok(id, fmt.Sprintf(`mutation { acceptWorkspaceInvite(inviteId: %q) { workspaceId } }`, inv.(map[string]any)["id"]))
		}
		for _, inv := range got["viewerOrganizationInvites"].([]any) {
			e.ok(id, fmt.Sprintf(`mutation { acceptOrganizationInvite(inviteId: %q) { organizationId } }`, inv.(map[string]any)["id"]))
		}
	}
}

func (e *orgE2E) gql(id core.Identity, query string) map[string]any {
	e.t.Helper()
	return graphqlDo(e.t, e.srv, id, query)
}

// ok runs a GraphQL operation that must succeed and returns its data.
func (e *orgE2E) ok(id core.Identity, query string) map[string]any {
	e.t.Helper()
	out := e.gql(id, query)
	if errs, _ := out["errors"].([]any); len(errs) > 0 {
		e.t.Fatalf("%s as %s: %v", strings.SplitN(query, "(", 2)[0], id.Subject, errs)
	}
	data, _ := out["data"].(map[string]any)
	return data
}

// refused runs a GraphQL operation that must answer code.
func (e *orgE2E) refused(id core.Identity, query, code string) {
	e.t.Helper()
	if got := graphqlCode(e.gql(id, query)); got != code {
		e.t.Fatalf("%q as %s answered code %q, want %q", query, id.Subject, got, code)
	}
}

// mcpRefused calls an MCP tool that must answer code in its error text.
func (e *orgE2E) mcpRefused(id core.Identity, tool string, args map[string]any, code string) {
	e.t.Helper()
	res := mcpCall(e.t, e.srv, id, tool, args)
	if !res.IsError || !strings.Contains(mcpText(res), code) {
		e.t.Fatalf("%s as %s = %q (error %v), want %s", tool, id.Subject, mcpText(res), res.IsError, code)
	}
}

// TestOrganizationsE2E walks Render's organization lifecycle (w7/m464,
// docs/ADR115-organizations.md) through GraphQL, MCP and REST: an upgrade
// makes an org with its upgrader as Owner; the Owner creates Public and
// Invite-only workspaces on the org's plan; a Member joins only the Public
// one; an Owner joins any as admin but holds no workspace until then; a
// workspace invite makes a newcomer a Member, and a Guest gets one workspace;
// an org holds two Billing people; the org log is the Owner's and never mixes
// with a workspace's; a secondary's plan is the primary's; and a downgrade is
// refused by name until Render's preconditions hold, then deletes the org.
func TestOrganizationsE2E(t *testing.T) {
	e := newOrgE2E(t)
	ctx := context.Background()
	alice, bob, carol, dave := e.person("alice"), e.person("bob"), e.person("carol"), e.person("dave")

	// alice's workspace, with bob in it as a developer.
	acme, err := e.st.CreateWorkspace(ctx, "acme-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, 'developer')`, acme.ID, bob.Subject); err != nil {
		t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+bob.Subject, "developer"); err != nil {
		t.Fatal(err)
	}

	// The upgrade to Scale creates the org: acme is the primary, alice the
	// Owner, bob a Member.
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { id plan organization { id } primary privacy } }`, acme.ID))
	orgs := e.ok(alice, `{ organizations { id name plan primaryWorkspaceId viewerRole workspaces { id primary privacy viewerIsMember } } }`)["organizations"].([]any)
	if len(orgs) != 1 {
		t.Fatalf("alice's organizations = %v", orgs)
	}
	org := orgs[0].(map[string]any)
	orgID := org["id"].(string)
	if org["primaryWorkspaceId"] != acme.ID || org["viewerRole"] != "OWNER" || org["plan"] != "scale" {
		t.Fatalf("org = %v", org)
	}
	if role := e.ok(bob, fmt.Sprintf(`{ organization(id: %q) { viewerRole } }`, orgID))["organization"].(map[string]any)["viewerRole"]; role != "MEMBER" {
		t.Fatalf("bob's org role = %v", role)
	}
	// A non-member is told the same thing for this org as for an unknown one,
	// on GraphQL and MCP.
	e.refused(dave, fmt.Sprintf(`{ organization(id: %q) { id } }`, orgID), core.CodeOrganizationNotFound)
	e.refused(dave, `{ organization(id: "org-doesnotexist00000000") { id } }`, core.CodeOrganizationNotFound)
	e.mcpRefused(dave, "get_organization", map[string]any{"organizationId": orgID}, core.CodeOrganizationNotFound)
	// GraphQL and MCP read the same org.
	var mcpOrg workspaces.OrganizationView
	raw, _ := json.Marshal(mcpCall(t, e.srv, alice, "get_organization", map[string]any{"organizationId": orgID}).StructuredContent)
	if err := json.Unmarshal(raw, &mcpOrg); err != nil || mcpOrg.ID != orgID || mcpOrg.ViewerRole != "OWNER" || mcpOrg.PrimaryWorkspaceID != acme.ID {
		t.Fatalf("MCP get_organization = %+v %v", mcpOrg, err)
	}

	// alice creates a Public workspace on GraphQL and an Invite-only one on
	// MCP: both on the org's plan, with no payment step.
	pub := e.ok(alice, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "pub-%s", privacy: "public") { id plan privacy primary } }`, orgID, e.stamp))["createOrganizationWorkspace"].(map[string]any)
	pubID := pub["id"].(string)
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), pubID) })
	if pub["plan"] != "scale" || pub["privacy"] != "public" || pub["primary"] != false {
		t.Fatalf("public workspace = %v", pub)
	}
	privRes := mcpCall(t, e.srv, alice, "create_organization_workspace", map[string]any{"organizationId": orgID, "name": "priv-" + e.stamp})
	if privRes.IsError {
		t.Fatalf("MCP create_organization_workspace: %s", mcpText(privRes))
	}
	var priv struct {
		workspaces.WorkspaceView
		OrganizationID string `json:"organizationId"`
		Privacy        string `json:"privacy"`
	}
	raw, _ = json.Marshal(privRes.StructuredContent)
	if err := json.Unmarshal(raw, &priv); err != nil || priv.ID == "" || priv.OrganizationID != orgID || priv.Privacy != store.PrivacyInviteOnly {
		t.Fatalf("MCP create_organization_workspace = %s (err=%v), want organizationId=%s privacy=%s", raw, err, orgID, store.PrivacyInviteOnly)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), priv.ID) })
	if p, _ := e.st.GetTenant(ctx, priv.ID); p.Plan != store.PlanScale || p.Privacy != store.PrivacyInviteOnly || p.OrganizationID != orgID {
		t.Fatalf("invite-only workspace = %+v", p)
	}
	// Only an Owner creates org workspaces.
	e.refused(bob, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "nope-%s") { id } }`, orgID, e.stamp), "FORBIDDEN")

	// bob, a Member, joins the Public workspace as a Developer and is refused
	// the Invite-only one, on GraphQL and MCP alike.
	joined := e.ok(bob, fmt.Sprintf(`mutation { joinWorkspace(workspaceId: %q) { role joined } }`, pubID))["joinWorkspace"].(map[string]any)
	if joined["role"] != "DEVELOPER" || joined["joined"] != true {
		t.Fatalf("bob's join = %v", joined)
	}
	if out := e.gql(bob, fmt.Sprintf(`mutation { joinWorkspace(workspaceId: %q) { role } }`, priv.ID)); graphqlCode(out) == "" && out["errors"] == nil {
		t.Fatalf("bob joined an Invite-only workspace: %v", out)
	}
	wantForbidden := core.MCPError(core.ErrForbidden).Error()
	if res := mcpCall(t, e.srv, bob, "join_workspace", map[string]any{"workspaceId": priv.ID}); !res.IsError || mcpText(res) != wantForbidden {
		t.Fatalf("MCP join of an Invite-only workspace = %q (error %v), want %q", mcpText(res), res.IsError, wantForbidden)
	}
	// bob is no Owner: no joining as admin.
	if res := mcpCall(t, e.srv, bob, "join_workspace_as_admin", map[string]any{"workspaceId": priv.ID}); !res.IsError || mcpText(res) != wantForbidden {
		t.Fatalf("a Member joined as admin = %q (error %v), want %q", mcpText(res), res.IsError, wantForbidden)
	}

	// dave enters the org through an org invite he joins. The invite names no
	// role and makes him a Member, as Render's inviteUsersToOrg(emails, orgId)
	// does; one straight to Owner is refused on GraphQL and MCP and leaves no
	// invite (w10/072).
	daveEmail := dave.Subject + "@example.com"
	if out := e.gql(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q, role: "OWNER") { id } }`, orgID, daveEmail)); !strings.Contains(fmt.Sprint(out["errors"]), "role must be MEMBER") {
		t.Fatalf("a GraphQL invite straight to Owner = %v, want refused", out)
	}
	e.mcpRefused(alice, "invite_organization_members", map[string]any{"organizationId": orgID, "emails": []string{daveEmail}, "role": "OWNER"}, "role must be MEMBER")
	for _, inv := range e.ok(alice, fmt.Sprintf(`{ organizationInvites(organizationId: %q) { email } }`, orgID))["organizationInvites"].([]any) {
		if inv.(map[string]any)["email"] == daveEmail {
			t.Fatal("a refused invite straight to Owner left an invite")
		}
	}
	inv := e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q) { id role } }`, orgID, daveEmail))["inviteOrganizationMember"].(map[string]any)
	if inv["role"] != "MEMBER" {
		t.Fatalf("an org invite with no role = %v, want role MEMBER", inv)
	}
	e.joinInvites(dave)
	if role := e.ok(dave, fmt.Sprintf(`{ organization(id: %q) { viewerRole } }`, orgID))["organization"].(map[string]any)["viewerRole"]; role != "MEMBER" {
		t.Fatalf("dave's org role after joining = %v, want MEMBER", role)
	}
	// alice promotes him to Owner, as Render's Promote to owner does. A member
	// with zero org workspaces still returns non-null empty workspaces and
	// workspaceRoles on GraphQL and MCP (w33/030).
	zeroWS := e.ok(alice, fmt.Sprintf(`mutation { changeOrganizationMemberRole(organizationId: %q, userId: %q, role: "OWNER") { role email userId workspaces workspaceRoles { workspaceId role } isSelf } }`, orgID, dave.Subject))["changeOrganizationMemberRole"].(map[string]any)
	if zeroWS["role"] != "OWNER" || !reflect.DeepEqual(zeroWS["workspaces"], []any{}) || !reflect.DeepEqual(zeroWS["workspaceRoles"], []any{}) || zeroWS["isSelf"] != false {
		t.Fatalf("changeOrganizationMemberRole (zero workspaces) = %v, want OWNER, empty workspaces/workspaceRoles and isSelf=false", zeroWS)
	}
	// He is in no org workspace until he joins one as admin.
	if out := e.gql(dave, fmt.Sprintf(`{ workspace(id: %q) { id } }`, priv.ID)); out["errors"] == nil {
		t.Fatalf("an Owner read a workspace he never joined: %v", out)
	}
	if ok, _ := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+dave.Subject, core.RelCanManage, core.WorkspaceObject(priv.ID)); ok {
		t.Fatal("an Owner is an implicit workspace admin")
	}
	zeroMCPRes := mcpCall(t, e.srv, alice, "change_organization_member_role", map[string]any{"organizationId": orgID, "userId": dave.Subject, "role": "OWNER"})
	if zeroMCPRes.IsError {
		t.Fatalf("MCP change_organization_member_role (zero workspaces): %s", mcpText(zeroMCPRes))
	}
	raw, _ = json.Marshal(zeroMCPRes.StructuredContent)
	var zeroMCPFields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &zeroMCPFields); err != nil || string(zeroMCPFields["workspaceRoles"]) != "[]" || string(zeroMCPFields["workspaces"]) != "[]" {
		t.Fatalf("MCP change_organization_member_role (zero workspaces) raw = %s (%v), want [] for workspaces and workspaceRoles", raw, err)
	}
	asAdmin := e.ok(dave, fmt.Sprintf(`mutation { joinWorkspaceAsAdmin(workspaceId: %q) { role joined } }`, priv.ID))["joinWorkspaceAsAdmin"].(map[string]any)
	if asAdmin["role"] != "ADMIN" {
		t.Fatalf("dave's join as admin = %v", asAdmin)
	}
	e.ok(dave, fmt.Sprintf(`{ workspace(id: %q) { id } }`, priv.ID))

	// carol enters through a workspace invite to the Public workspace: she
	// becomes a Member of the org, as Render does without SSO. alice makes
	// her a Guest; a Guest sees only her workspace and not the members, and a
	// workspace invite to a second org workspace is refused by name.
	e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, pubID, carol.Subject+"@example.com"))
	e.joinInvites(carol)
	if m, err := e.st.GetOrganizationMember(ctx, orgID, carol.Subject); err != nil || m.Role != store.OrgRoleMember {
		t.Fatalf("carol's org role after redemption = %+v %v", m, err)
	}
	// The changed member reads back as organizationMembers lists them: email,
	// userId, workspaces, workspaceRoles, and isSelf (w7/087, w33/030), on
	// GraphQL and MCP.
	changed := e.ok(alice, fmt.Sprintf(`mutation { changeOrganizationMemberRole(organizationId: %q, userId: %q, role: "GUEST") { role email userId workspaces workspaceRoles { workspaceId role } isSelf } }`, orgID, carol.Subject))["changeOrganizationMemberRole"].(map[string]any)
	wantCarolRoles := []any{map[string]any{"workspaceId": pubID, "role": "DEVELOPER"}}
	if changed["role"] != "GUEST" || changed["email"] != carol.Subject+"@example.com" || !strings.HasPrefix(fmt.Sprint(changed["userId"]), "usr-") ||
		!reflect.DeepEqual(changed["workspaces"], []any{pubID}) || !reflect.DeepEqual(changed["workspaceRoles"], wantCarolRoles) || changed["isSelf"] != false {
		t.Fatalf("changeOrganizationMemberRole = %v, want carol's full member view with workspaceRoles", changed)
	}
	var mcpChanged members.OrganizationMemberView
	raw, _ = json.Marshal(mcpCall(t, e.srv, alice, "change_organization_member_role", map[string]any{"organizationId": orgID, "userId": carol.Subject, "role": "GUEST"}).StructuredContent)
	if err := json.Unmarshal(raw, &mcpChanged); err != nil || mcpChanged.Email != changed["email"] || mcpChanged.UserID != changed["userId"] ||
		!slices.Equal(mcpChanged.Workspaces, []string{pubID}) ||
		!reflect.DeepEqual(mcpChanged.WorkspaceRoles, []members.OrganizationMemberWorkspaceView{{WorkspaceID: pubID, Role: "DEVELOPER"}}) ||
		mcpChanged.IsSelf {
		t.Fatalf("MCP change_organization_member_role = %+v (%s) %v, want %v", mcpChanged, raw, err, changed)
	}
	guestView := e.ok(carol, fmt.Sprintf(`{ organization(id: %q) { viewerRole workspaces { id } } }`, orgID))["organization"].(map[string]any)
	if ws := guestView["workspaces"].([]any); guestView["viewerRole"] != "GUEST" || len(ws) != 1 || ws[0].(map[string]any)["id"] != pubID {
		t.Fatalf("carol's view as a Guest = %v", guestView)
	}
	if out := e.gql(carol, fmt.Sprintf(`{ organizationMembers(organizationId: %q) { userId } }`, orgID)); out["errors"] == nil {
		t.Fatalf("a Guest listed the org's members: %v", out)
	}
	e.refused(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, priv.ID, carol.Subject+"@example.com"), core.CodeOrganizationGuestSingleWorkspace)
	// Members and Owners see the members, with each one's workspaces.
	listed := e.ok(bob, fmt.Sprintf(`{ organizationMembers(organizationId: %q) { userId role workspaces } }`, orgID))["organizationMembers"].([]any)
	if len(listed) != 4 {
		t.Fatalf("org members = %v", listed)
	}

	// Two Billing people per org: bob in acme and a pending invite to the
	// Public workspace; a third is refused on GraphQL, REST and MCP alike.
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspaceMemberRole(workspaceId: %q, userId: %q, role: "BILLING") { role } }`, acme.ID, bob.Subject))
	e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: "billing2-%s@example.com", role: "BILLING") { id } }`, pubID, e.stamp))
	e.refused(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: "billing3-%s@example.com", role: "BILLING") { id } }`, priv.ID, e.stamp), core.CodeOrganizationBillingLimit)
	e.refused(alice, fmt.Sprintf(`mutation { changeWorkspaceMemberRole(workspaceId: %q, userId: %q, role: "BILLING") { role } }`, pubID, carol.Subject), core.CodeOrganizationBillingLimit)
	e.mcpRefused(alice, "change_workspace_member_role", map[string]any{"workspaceId": pubID, "userId": carol.Subject, "role": "BILLING"}, core.CodeOrganizationBillingLimit)
	ownIDs, err := e.st.OwnerIDsForSubjects(ctx, []string{carol.Subject})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPatch, "/v1/owners/"+pubID+"/members/"+ownIDs[carol.Subject], strings.NewReader(`{"role":"WORKSPACE_BILLING"}`)).
		WithContext(core.WithIdentity(ctx, alice))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.srv.restHandler().ServeHTTP(rec, req)
	var restErr map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &restErr)
	if rec.Code != http.StatusConflict || restErr["code"] != core.CodeOrganizationBillingLimit {
		t.Fatalf("REST PATCH to a third Billing member = %d %s", rec.Code, rec.Body)
	}

	// A secondary's plan is the primary's; Scale -> Enterprise on the
	// primary moves all three.
	e.refused(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "enterprise") { id } }`, pubID), core.CodeOrganizationPlanOnPrimary)
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "enterprise") { id } }`, acme.ID))
	for _, id := range []string{acme.ID, pubID, priv.ID} {
		if w, _ := e.st.GetTenant(ctx, id); w.Plan != store.PlanEnterprise {
			t.Fatalf("%s plan = %s after the primary moved to enterprise", id, w.Plan)
		}
	}

	// The downgrade is refused, naming each unmet precondition; the primary
	// is downgraded, never deleted.
	out := e.gql(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "pro") { id } }`, acme.ID))
	if graphqlCode(out) != core.CodeOrganizationDowngradeBlocked {
		t.Fatalf("downgrade with preconditions = %v", out)
	}
	kinds := preconditionKinds(out)
	if !slices.Equal(kinds, []string{"secondary_workspaces", "member_roles"}) {
		t.Fatalf("downgrade preconditions = %v, want the secondaries and bob's Billing role", kinds)
	}
	e.refused(alice, fmt.Sprintf(`mutation { deleteWorkspace(id: %q, confirmation: %q) }`, acme.ID, workspaces.DeleteConfirmation(acme.Label())), core.CodeOrganizationPrimaryDelete)

	// The org log is the Owner's: it lists the org's events, and no
	// workspace log carries them. REST asked for bex's own events too and
	// GraphQL list the same rows; REST's default lists the Render events among
	// them (w22/m903).
	status, raw := restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=100&includeBexEvents=true")
	if status != http.StatusOK {
		t.Fatalf("org audit log = %d %s", status, raw)
	}
	var rows []struct {
		AuditLog struct {
			ID, Event string
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	events := map[string]int{}
	var restIDs []string
	for _, r := range rows {
		events[r.AuditLog.Event]++
		restIDs = append(restIDs, r.AuditLog.ID)
	}
	for _, want := range []string{"CreateOrganizationEvent", "CreateWorkspaceEvent", "JoinTeamEvent", "InviteToOrgEvent", "AcceptOrgInviteEvent", "AddOrgMemberEvent", "ChangeOrgRoleEvent"} {
		if events[want] == 0 {
			t.Errorf("org log lacks %s: %v", want, events)
		}
	}
	gqlRows := e.ok(alice, fmt.Sprintf(`{ organizationAuditLogs(organizationId: %q, limit: 100) { id action } }`, orgID))["organizationAuditLogs"].([]any)
	var gqlIDs, renderIDs []string
	for _, r := range gqlRows {
		gqlIDs = append(gqlIDs, r.(map[string]any)["id"].(string))
		if !strings.Contains(r.(map[string]any)["action"].(string), ".") {
			renderIDs = append(renderIDs, r.(map[string]any)["id"].(string))
		}
	}
	if !slices.Equal(restIDs, gqlIDs) {
		t.Fatalf("org log rows differ: REST %v, GraphQL %v", restIDs, gqlIDs)
	}
	status, raw = restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=100")
	rows = nil
	if err := json.Unmarshal(raw, &rows); status != http.StatusOK || err != nil {
		t.Fatalf("org audit log = %d %s (%v)", status, raw, err)
	}
	var defaultIDs []string
	for _, r := range rows {
		defaultIDs = append(defaultIDs, r.AuditLog.ID)
	}
	if len(renderIDs) == len(gqlIDs) || !slices.Equal(defaultIDs, renderIDs) {
		t.Fatalf("REST's default org log = %v, want only the Render events %v of %v", defaultIDs, renderIDs, gqlIDs)
	}
	for _, who := range []core.Identity{bob, carol} {
		if status, _ := restRaw(t, e.srv, who, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs"); status != http.StatusForbidden {
			t.Errorf("org audit log as %s = %d, want 403", who.Subject, status)
		}
	}
	status, raw = restRaw(t, e.srv, alice, http.MethodGet, "/v1/owners/"+acme.ID+"/audit-logs?limit=1000")
	if status != http.StatusOK {
		t.Fatalf("workspace audit log = %d %s", status, raw)
	}
	for _, orgEvent := range []string{"CreateOrganizationEvent", "JoinTeamEvent", "InviteToOrgEvent", "AcceptOrgInviteEvent", "AddOrgMemberEvent", "ChangeOrgRoleEvent", "ChangeWorkspacePrivacyEvent"} {
		if strings.Contains(string(raw), orgEvent) {
			t.Errorf("the workspace log carries the org event %s", orgEvent)
		}
	}

	// Clear the preconditions: delete the secondaries, give bob back a role
	// Pro offers. The downgrade then deletes the org and leaves acme
	// standalone with its members.
	for _, w := range []string{pubID, priv.ID} {
		ws, _ := e.st.GetTenant(ctx, w)
		e.ok(alice, fmt.Sprintf(`mutation { deleteWorkspace(id: %q, confirmation: %q) }`, w, workspaces.DeleteConfirmation(ws.Label())))
	}
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspaceMemberRole(workspaceId: %q, userId: %q, role: "DEVELOPER") { role } }`, acme.ID, bob.Subject))
	done := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "pro") { plan organization { id } primary privacy } }`, acme.ID))["changeWorkspacePlan"].(map[string]any)
	if done["plan"] != "pro" || done["organization"] != nil || done["primary"] != false {
		t.Fatalf("after the downgrade = %v", done)
	}
	if orgs := e.ok(alice, `{ organizations { id } }`)["organizations"].([]any); len(orgs) != 0 {
		t.Fatalf("organizations after the downgrade = %v", orgs)
	}
	if ok, _ := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+alice.Subject, core.RelCanManage, core.OrganizationObject(orgID)); ok {
		t.Fatal("the dissolved org's Owner tuple survived")
	}
	if ms, _ := e.st.ListTenantMembers(ctx, acme.ID); len(ms) != 2 {
		t.Fatalf("acme's members after the downgrade = %+v", ms)
	}
}

// through is id signed in through an OAuth client, holding every capability a
// connected agent is granted.
func through(id core.Identity, clientID string, platform bool) core.Identity {
	id.Method, id.ClientID, id.PlatformClient = core.MethodOAuth2, clientID, platform
	id.CanonicalScopes = connectedAgent().CanonicalScopes
	return id
}

// TestOrganizationPlanIsItsOwnersE2E walks who may change an org's plan, on a
// real Postgres and OpenFGA: the Owner, by session and by API key; no connected
// app; not an Admin of the primary who is an org Member, by session, bex CLI or
// API key; and, in an org with no Owner, that Admin. The same people read what a
// change would do. Nobody deletes the primary. Whatever is refused leaves the
// org, its members and every sign-in rule as they were.
func TestOrganizationPlanIsItsOwnersE2E(t *testing.T) {
	keys := &creatorKeys{run: uniqueRunSuffix(), keys: map[string]apikeys.APIKey{}}
	e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
		base.KeyCreators = keys
		base.KeyGrants = base.Workspace.(core.KeyGrantResolver)
		base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		deps.APIKeys = keys
		deps.KeyBinder = base.Workspace.(apikeys.KeyBinder)
	})
	ctx := context.Background()
	alice, bob := e.person("alice"), e.person("bob")

	changePlan := func(workspaceID, plan string) string {
		return fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: %q) { plan organization { id } } }`, workspaceID, plan)
	}
	planEffects := func(workspaceID, plan string) string {
		return fmt.Sprintf(`{ workspacePlanChangeEffects(id: %q, plan: %q) { kind items } }`, workspaceID, plan)
	}
	// newOrg is an Enterprise org alice owns with every sign-in rule on, whose
	// primary bob is an Admin of and an org Member; and a key each made there.
	newOrg := func(name string) (primary store.Tenant, orgID string, keys map[string]core.Identity) {
		t.Helper()
		primary, err := e.st.CreateWorkspace(ctx, name+"-"+e.stamp, store.PlanPro, alice.Subject)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), primary.ID) })
		if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, primary.ID, "user:"+alice.Subject); err != nil {
			t.Fatal(err)
		}
		if err := e.st.AddMember(ctx, bob.Subject, primary.ID, "admin"); err != nil {
			t.Fatal(err)
		}
		if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, primary.ID, "user:"+bob.Subject, "admin"); err != nil {
			t.Fatal(err)
		}
		keys = map[string]core.Identity{}
		for _, who := range []core.Identity{alice, bob} {
			created := e.ok(who, fmt.Sprintf(`mutation { createApiKey(name: "plan", ownerId: %q, permissions: {grants: [{permission: "workspaces", level: "read_write"}]}) { id } }`, primary.ID))
			id := created["createApiKey"].(map[string]any)["id"].(string)
			keys[who.Subject] = keyOf(id)
		}
		up := e.ok(alice, changePlan(primary.ID, store.PlanEnterprise))["changeWorkspacePlan"].(map[string]any)
		orgID = up["organization"].(map[string]any)["id"].(string)
		if _, err := e.st.SetOrganizationRequireTwoFactor(ctx, orgID, true); err != nil {
			t.Fatal(err)
		}
		if _, err := e.st.Pool.Exec(ctx, `UPDATE tenants SET require_two_factor = true, require_google_login = true, billing_email = 'bills@example.com' WHERE id = $1`, primary.ID); err != nil {
			t.Fatal(err)
		}
		return primary, orgID, keys
	}
	// state is what a plan change could take away.
	state := func(workspaceID, orgID string) string {
		t.Helper()
		var out string
		if err := e.st.Pool.QueryRow(ctx, `SELECT concat_ws(' ', t.plan, t.organization_id, t.require_two_factor, t.require_google_login, t.billing_email,
				o.require_two_factor, (SELECT string_agg(m.subject || '=' || m.role, ',' ORDER BY m.subject) FROM organization_members m WHERE m.organization_id = o.id))
			FROM tenants t LEFT JOIN organizations o ON o.id = $2 WHERE t.id = $1`, workspaceID, orgID).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	acme, orgID, orgKeys := newOrg("owned")
	before := state(acme.ID, orgID)
	kept := func(what string) {
		t.Helper()
		if got := state(acme.ID, orgID); got != before {
			t.Fatalf("%s left %q, want %q", what, got, before)
		}
	}
	bobKey, aliceKey := orgKeys[bob.Subject], orgKeys[alice.Subject]

	// A connected app changes no plan, up or down.
	for _, plan := range []string{store.PlanScale, store.PlanPro, store.PlanHobby} {
		e.refused(through(alice, "claude", false), changePlan(acme.ID, plan), "FORBIDDEN")
	}
	kept("a connected app's downgrade")
	standalone, err := e.st.CreateWorkspace(ctx, "standalone-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), standalone.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, standalone.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	e.refused(through(alice, "claude", false), changePlan(standalone.ID, store.PlanScale), "FORBIDDEN")
	if got, err := e.st.GetTenant(ctx, standalone.ID); err != nil || got.Plan != store.PlanPro || got.OrganizationID != "" {
		t.Fatalf("a connected app's upgrade left %+v, %v", got, err)
	}

	// The primary's Admin who is no Owner: refused whichever credential asks,
	// and told why before asking. A primary is downgraded, never deleted.
	for credential, id := range map[string]core.Identity{"session": bob, "bex CLI": through(bob, "bex-cli", true), "API key": bobKey} {
		for _, plan := range []string{store.PlanScale, store.PlanPro} {
			e.refused(id, changePlan(acme.ID, plan), core.CodeOrganizationPlanOwnerRequired)
			if got := e.blockerItems(id, acme.ID, plan); len(got) != 1 || got[core.PreconditionOrganizationOwner] == nil {
				t.Errorf("%s: blockers to %s = %v, want %s alone", credential, plan, got, core.PreconditionOrganizationOwner)
			}
			e.refused(id, planEffects(acme.ID, plan), core.CodeOrganizationPlanOwnerRequired)
		}
		kept("a Member's plan change by " + credential)
	}
	deletePrimary := fmt.Sprintf(`mutation { deleteWorkspace(id: %q, confirmation: %q) }`, acme.ID, workspaces.DeleteConfirmation(acme.Label()))
	e.refused(bob, deletePrimary, core.CodeOrganizationPrimaryDelete)
	e.refused(alice, deletePrimary, core.CodeOrganizationPrimaryDelete)
	kept("deleting the primary")

	// The Owner: by API key within the org's plans, by session out of them.
	if got := e.blockerItems(alice, acme.ID, store.PlanScale); len(got) != 0 {
		t.Fatalf("the Owner's blockers = %v, want none", got)
	}
	for _, id := range []core.Identity{alice, aliceKey} {
		if got := e.ok(id, planEffects(acme.ID, store.PlanPro))["workspacePlanChangeEffects"].([]any); len(got) == 0 {
			t.Fatal("the Owner reads no effect of a move to Pro")
		}
	}
	if got := e.ok(aliceKey, changePlan(acme.ID, store.PlanScale))["changeWorkspacePlan"].(map[string]any); got["plan"] != store.PlanScale || got["organization"] == nil {
		t.Fatalf("the Owner's key to Scale = %v", got)
	}
	if got := e.ok(alice, changePlan(acme.ID, store.PlanPro))["changeWorkspacePlan"].(map[string]any); got["plan"] != store.PlanPro || got["organization"] != nil {
		t.Fatalf("the Owner's session to Pro = %v", got)
	}

	// An org left with no Owner is still its primary's Admin's to downgrade.
	ownerless, orgID, _ := newOrg("ownerless")
	if _, err := e.st.Pool.Exec(ctx, `DELETE FROM organization_members WHERE organization_id = $1 AND role = 'owner'`, orgID); err != nil {
		t.Fatal(err)
	}
	if got := e.blockerItems(bob, ownerless.ID, store.PlanPro); len(got) != 0 {
		t.Fatalf("the ownerless org's blockers = %v, want none", got)
	}
	if got := e.ok(bob, changePlan(ownerless.ID, store.PlanPro))["changeWorkspacePlan"].(map[string]any); got["plan"] != store.PlanPro || got["organization"] != nil {
		t.Fatalf("the ownerless org's Admin to Pro = %v", got)
	}
}

// orgInviteMailer keeps the org invite links it is asked to send.
type orgInviteMailer struct{ links map[string]string }

func (m *orgInviteMailer) Send(_ context.Context, to, _, text, _ string) error {
	if _, after, ok := strings.Cut(text, "/org-invite/"); ok {
		m.links[to], _, _ = strings.Cut(after, "\n")
	}
	return nil
}

// TestOrganizationInviteLinkE2E (w7/083, w10/m1104): an org invite's emailed
// link joins the org for the signed-in invitee, on GraphQL and MCP alike;
// another email is refused INVITE_EMAIL_MISMATCH, and a link used once is
// refused by name for anyone else. The redemption is the org's
// AcceptOrgInviteEvent.
func TestOrganizationInviteLinkE2E(t *testing.T) {
	mailer := &orgInviteMailer{links: map[string]string{}}
	e := newOrgE2E(t, func(_ *core.Base, d *Deps) {
		d.Mailer = mailer
		d.InviteBaseURL = "https://dash.example"
	})
	ctx := context.Background()
	alice, erin, frank := e.person("alice"), e.person("erin"), e.person("frank")
	acme, err := e.st.CreateWorkspace(ctx, "acme-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	upgraded := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id name } } }`, acme.ID))
	org := upgraded["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)
	orgID, orgName := org["id"].(string), org["name"].(string)

	// alice invites erin's address; the mail's link carries the token.
	invited := erin.Email
	e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q, role: "MEMBER") { id } }`, orgID, invited))
	token := mailer.links[invited]
	if token == "" {
		t.Fatalf("the org invite mail carries no token: %v", mailer.links)
	}

	// frank, signed in with another email, may review it but not join through
	// it, on either surface (w10/m1104).
	e.refused(frank, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { role } }`, token), members.InviteErrorEmailMismatch)
	e.mcpRefused(frank, "accept_organization_invite", map[string]any{"token": token}, members.InviteErrorEmailMismatch)
	if _, err := e.st.GetOrganizationMember(ctx, orgID, frank.Subject); err == nil {
		t.Fatal("another email joined the org through the link")
	}

	// erin reviews it, then joins through it.
	preview := e.ok(erin, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { organizationId organizationName role inviterEmail alreadyMember } }`, token))["organizationInvitePreview"].(map[string]any)
	if preview["organizationId"] != orgID || preview["organizationName"] != orgName || preview["role"] != "MEMBER" ||
		preview["inviterEmail"] != alice.Subject+"@example.com" || preview["alreadyMember"] != false {
		t.Fatalf("erin's preview = %v", preview)
	}
	accepted := e.ok(erin, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { organizationId organizationName role joined } }`, token))["acceptOrganizationInvite"].(map[string]any)
	if accepted["organizationId"] != orgID || accepted["organizationName"] != orgName || accepted["role"] != "MEMBER" || accepted["joined"] != true {
		t.Fatalf("erin's acceptance = %v", accepted)
	}
	if role := e.ok(erin, fmt.Sprintf(`{ organization(id: %q) { viewerRole } }`, orgID))["organization"].(map[string]any)["viewerRole"]; role != "MEMBER" {
		t.Fatalf("erin's org role after the link = %v", role)
	}
	// A used link reads as used, for her as for anyone (w10/m1115), so it
	// opens no dialog; nobody else may use it, on either surface.
	e.refused(erin, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { role } }`, token), members.InviteErrorAlreadyAccepted)
	e.refused(frank, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { role } }`, token), members.InviteErrorAlreadyAccepted)
	e.refused(frank, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { role } }`, token), members.InviteErrorAlreadyAccepted)
	e.mcpRefused(frank, "accept_organization_invite", map[string]any{"token": token}, members.InviteErrorAlreadyAccepted)
	e.refused(frank, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { role } }`, strings.Repeat("0", 32)), members.InviteErrorInvalid)
	if _, err := e.st.GetOrganizationMember(ctx, orgID, frank.Subject); err == nil {
		t.Fatal("a used link added a second person to the org")
	}

	// alice invites frank on MCP with no role, as Render's inviteUsersToOrg
	// takes none, and he joins as a Member through his own link on MCP
	// (w10/072).
	invitedFrank := frank.Email
	res := mcpCall(t, e.srv, alice, "invite_organization_member", map[string]any{"organizationId": orgID, "email": invitedFrank})
	if res.IsError {
		t.Fatalf("MCP invite_organization_member with no role: %s", mcpText(res))
	}
	if role := res.StructuredContent.(map[string]any)["role"]; role != "MEMBER" {
		t.Fatalf("MCP invite_organization_member with no role = %v, want role MEMBER", res.StructuredContent)
	}
	res = mcpCall(t, e.srv, frank, "accept_organization_invite", map[string]any{"token": mailer.links[invitedFrank]})
	if res.IsError {
		t.Fatalf("MCP accept_organization_invite: %s", mcpText(res))
	}
	var viaMCP members.AcceptedOrganizationInviteView
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &viaMCP); err != nil || viaMCP.OrganizationID != orgID || viaMCP.Role != "MEMBER" || !viaMCP.Joined {
		t.Fatalf("MCP acceptance = %+v %v", viaMCP, err)
	}
	if role := e.ok(frank, fmt.Sprintf(`{ organization(id: %q) { viewerRole } }`, orgID))["organization"].(map[string]any)["viewerRole"]; role != "MEMBER" {
		t.Fatalf("frank's org role after the link = %v", role)
	}

	// Each redemption is one AcceptOrgInviteEvent in the org log, by its redeemer.
	status, body := restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=100")
	if status != http.StatusOK {
		t.Fatalf("org audit log = %d %s", status, body)
	}
	var rows []struct {
		AuditLog struct {
			Event string `json:"event"`
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatal(err)
	}
	accepts := 0
	for _, r := range rows {
		if r.AuditLog.Event == "AcceptOrgInviteEvent" {
			accepts++
		}
	}
	if accepts != 2 {
		t.Fatalf("org log has %d AcceptOrgInviteEvent rows, want 2: %s", accepts, body)
	}
}

// TestOrganizationAuditLogStartsOnBexAPIsClockE2E (w22/023): bex-api stamps
// each audit row's at, so the org's history has to start on the same clock.
// Here bex-api's clock runs a minute behind the database's, the way a colima
// VM's runs ahead of its Mac's, and the org's first events are still listed:
// a bound from Postgres's now() would start the log after them.
func TestOrganizationAuditLogStartsOnBexAPIsClockE2E(t *testing.T) {
	e := newOrgE2E(t, func(b *core.Base, _ *Deps) {
		b.Clock = func() time.Time { return time.Now().Add(-time.Minute) }
	})
	ctx := context.Background()
	alice := e.person("alice")
	acme, err := e.st.CreateWorkspace(ctx, "skew-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	upgraded := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id } } }`, acme.ID))
	orgID := upgraded["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)["id"].(string)
	e.ok(alice, fmt.Sprintf(`mutation { renameOrganization(organizationId: %q, name: %q) { id } }`, orgID, "skew-renamed-"+e.stamp))
	e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q, role: "MEMBER") { id } }`, orgID, "skew-"+e.stamp+"@example.com"))

	status, body := restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=100")
	if status != http.StatusOK {
		t.Fatalf("org audit log = %d %s", status, body)
	}
	var rows []struct {
		AuditLog struct {
			Event string `json:"event"`
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatal(err)
	}
	var events []string
	for _, r := range rows {
		events = append(events, r.AuditLog.Event)
	}
	slices.Sort(events)
	if want := []string{"ChangeOrgNameEvent", "CreateOrganizationEvent", "InviteToOrgEvent"}; !slices.Equal(events, want) {
		t.Fatalf("org log lists %v, want %v", events, want)
	}
}

// preconditionKinds reads the kinds of an ORGANIZATION_DOWNGRADE_BLOCKED
// refusal's preconditions.
func preconditionKinds(out map[string]any) []string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return nil
	}
	// GraphQL carries a coded error's params beside its code in extensions.
	ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
	pre, _ := ext["preconditions"].([]any)
	var kinds []string
	for _, p := range pre {
		kinds = append(kinds, p.(map[string]any)["kind"].(string))
	}
	return kinds
}

// TestOrganizationDowngradePreconditionsE2E clears Render's downgrade
// preconditions one at a time (w7/m464 t005, render.com/docs/organizations:
// "Reassign all team members and pending invites with the Billing, Viewer, or
// Contributor role", "Delete any inbound IP rules for services, environments,
// and workspaces"): each refusal names exactly what is still unmet, and the
// downgrade goes through once nothing is. The org log also starts at the org:
// a row from before it was created is not listed.
func TestOrganizationDowngradePreconditionsE2E(t *testing.T) {
	e := newOrgE2E(t)
	ctx := context.Background()
	alice, vic := e.person("alice"), e.person("vic")
	acme, err := e.st.CreateWorkspace(ctx, "pre-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { id } }`, acme.ID))
	org, err := e.st.ListOrganizationsForSubject(ctx, alice.Subject)
	if err != nil || len(org) != 1 {
		t.Fatalf("orgs = %+v %v", org, err)
	}
	orgID := org[0].ID

	// A row from before the org existed is not in its log.
	early := "aud-early" + e.stamp
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO audit_events (id, workspace_id, verb, resource, outcome, at) VALUES ($1, $2, $3, $4, 'allowed', $5)`,
		early, orgID, core.AuditVerbOrgRenamed, core.OrganizationObject(orgID), org[0].AuditVisibleFrom.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, raw := restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=1000"); strings.Contains(string(raw), early) {
		t.Fatalf("the org log lists a row from before the org: %s", raw)
	}

	// A Viewer, a pending Contributor invite, a workspace rule and an
	// environment rule.
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, 'viewer')`, acme.ID, vic.Subject); err != nil {
		t.Fatal(err)
	}
	e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: "contrib-%s@example.com", role: "CONTRIBUTOR") { id } }`, acme.ID, e.stamp))
	rule := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	if err := e.st.SetWorkspaceIPAllowList(ctx, acme.ID, rule); err != nil {
		t.Fatal(err)
	}
	project, err := e.st.CreateProject(ctx, acme.ID, "pre-"+e.stamp)
	if err != nil {
		t.Fatal(err)
	}
	env, err := e.st.CreateEnvironment(ctx, project.ID, acme.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetEnvironmentACL(ctx, env.ID, "unprotected", false, rule); err != nil {
		t.Fatal(err)
	}

	downgrade := fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "pro") { plan } }`, acme.ID)
	wantKinds := func(want ...string) {
		t.Helper()
		out := e.gql(alice, downgrade)
		if graphqlCode(out) != core.CodeOrganizationDowngradeBlocked {
			t.Fatalf("downgrade = %v, want %s", out, core.CodeOrganizationDowngradeBlocked)
		}
		if got := preconditionKinds(out); !slices.Equal(got, want) {
			t.Fatalf("downgrade preconditions = %v, want %v", got, want)
		}
		// The plan page lists exactly what the refusal names (w3/m708).
		if got, refused := e.blockerItems(alice, acme.ID, "pro"), preconditionItems(out); !reflect.DeepEqual(got, refused) {
			t.Fatalf("plan page blockers = %v, refusal = %v", got, refused)
		}
	}
	wantKinds("member_roles", "invite_roles", "inbound_ip_rules")
	if _, err := e.st.Pool.Exec(ctx, `UPDATE tenant_members SET role = 'developer' WHERE tenant_id = $1 AND subject = $2`, acme.ID, vic.Subject); err != nil {
		t.Fatal(err)
	}
	wantKinds("invite_roles", "inbound_ip_rules")
	if _, err := e.st.Pool.Exec(ctx, `DELETE FROM tenant_invites WHERE tenant_id = $1`, acme.ID); err != nil {
		t.Fatal(err)
	}
	wantKinds("inbound_ip_rules")
	if err := e.st.SetWorkspaceIPAllowList(ctx, acme.ID, core.DefaultEnvironmentAllowList()); err != nil {
		t.Fatal(err)
	}
	wantKinds("inbound_ip_rules") // the environment's rule is still there
	if err := e.st.SetEnvironmentACL(ctx, env.ID, "unprotected", false, core.DefaultEnvironmentAllowList()); err != nil {
		t.Fatal(err)
	}
	if got := e.blockerItems(alice, acme.ID, "pro"); len(got) != 0 {
		t.Fatalf("plan page blockers with nothing unmet = %v", got)
	}
	if plan := e.ok(alice, downgrade)["changeWorkspacePlan"].(map[string]any)["plan"]; plan != "pro" {
		t.Fatalf("downgrade with nothing unmet = %v", plan)
	}
	if _, err := e.st.GetOrganization(ctx, orgID); err == nil {
		t.Fatal("the org survived its downgrade")
	}
}

// preconditionItems reads an ORGANIZATION_DOWNGRADE_BLOCKED refusal's
// preconditions as kind → items.
func preconditionItems(out map[string]any) map[string][]string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return nil
	}
	ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
	pre, _ := ext["preconditions"].([]any)
	got := map[string][]string{}
	for _, p := range pre {
		entry := p.(map[string]any)
		items := []string{}
		for _, item := range entry["items"].([]any) {
			items = append(items, item.(string))
		}
		got[entry["kind"].(string)] = items
	}
	return got
}

// blockerItems reads workspacePlanChangeBlockers (w3/m708) as kind → items,
// the plan page's view of what ChangePlan would refuse.
func (e *orgE2E) blockerItems(id core.Identity, workspaceID, plan string) map[string][]string {
	e.t.Helper()
	data := e.ok(id, fmt.Sprintf(`{ workspacePlanChangeBlockers(id: %q, plan: %q) { kind items } }`, workspaceID, plan))
	got := map[string][]string{}
	for _, b := range data["workspacePlanChangeBlockers"].([]any) {
		entry := b.(map[string]any)
		items := []string{}
		for _, item := range entry["items"].([]any) {
			items = append(items, item.(string))
		}
		got[entry["kind"].(string)] = items
	}
	return got
}

// TestOrganizationDowngradeNamesPeopleE2E (w7/087): a blocked downgrade names
// each person by email, as the Members page does. member_roles keeps Render's
// meaning, the Billing, Viewer and Contributor roles, whatever the target; a
// Hobby target, which seats one member, also names everyone beyond the
// Owner, pending invites included. Once they are gone the downgrade goes
// through.
func TestOrganizationDowngradeNamesPeopleE2E(t *testing.T) {
	e := newOrgE2E(t)
	ctx := context.Background()
	alice, vic, dev := e.person("alice"), e.person("vic"), e.person("dev")
	acme, err := e.st.CreateWorkspace(ctx, "names-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { id } }`, acme.ID))
	org, err := e.st.ListOrganizationsForSubject(ctx, alice.Subject)
	if err != nil || len(org) != 1 {
		t.Fatalf("orgs = %+v %v", org, err)
	}
	for _, m := range []struct{ subject, role string }{{vic.Subject, "viewer"}, {dev.Subject, "developer"}} {
		if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, $3)`, acme.ID, m.subject, m.role); err != nil {
			t.Fatal(err)
		}
	}
	invitee := "later-" + e.stamp + "@example.com"
	e.ok(alice, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, acme.ID, invitee))
	vicItem, devItem := vic.Subject+"@example.com:viewer", dev.Subject+"@example.com:developer"

	refusal := func(plan string) map[string][]string {
		t.Helper()
		out := e.gql(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: %q) { plan } }`, acme.ID, plan))
		if graphqlCode(out) != core.CodeOrganizationDowngradeBlocked {
			t.Fatalf("downgrade to %s = %v, want %s", plan, out, core.CodeOrganizationDowngradeBlocked)
		}
		refused := preconditionItems(out)
		if got := e.blockerItems(alice, acme.ID, plan); !reflect.DeepEqual(got, refused) {
			t.Fatalf("plan page blockers for %s = %v, refusal = %v", plan, got, refused)
		}
		return refused
	}
	if got, want := refusal("pro"), map[string][]string{core.PreconditionMemberRoles: {vicItem}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Pro downgrade preconditions = %v, want %v", got, want)
	}
	if got, want := refusal("hobby"), map[string][]string{
		core.PreconditionMemberRoles: {vicItem},
		core.PreconditionMemberLimit: {vicItem, devItem, invitee + ":developer"},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Hobby downgrade preconditions = %v, want %v", got, want)
	}

	if _, err := e.st.Pool.Exec(ctx, `DELETE FROM tenant_members WHERE tenant_id = $1 AND subject = ANY($2)`, acme.ID, []string{vic.Subject, dev.Subject}); err != nil {
		t.Fatal(err)
	}
	if got, want := refusal("hobby"), map[string][]string{core.PreconditionMemberLimit: {invitee + ":developer"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Hobby downgrade with the invite left = %v, want %v", got, want)
	}
	if _, err := e.st.Pool.Exec(ctx, `DELETE FROM tenant_invites WHERE tenant_id = $1`, acme.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.blockerItems(alice, acme.ID, "hobby"); len(got) != 0 {
		t.Fatalf("plan page blockers with the Owner alone = %v", got)
	}
	if plan := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "hobby") { plan } }`, acme.ID))["changeWorkspacePlan"].(map[string]any)["plan"]; plan != "hobby" {
		t.Fatalf("Hobby downgrade with the Owner alone = %v", plan)
	}
}

// TestOrganizationsMCPWorkspaceToolsE2E guards w34-routine/020: over MCP,
// set_workspace_privacy (workspace-scoped via core.NamedWorkspace) and
// join_workspace / join_workspace_as_admin (caller/org-scoped in
// mcpCallerScopedTools) must succeed on valid calls, enforce exact handler
// refusals (never "missing properties" or middleware "cannot access
// workspace" on join verbs), and enforce workspace-scoped API key boundaries.
func TestOrganizationsMCPWorkspaceToolsE2E(t *testing.T) {
	keys := &creatorKeys{run: uniqueRunSuffix(), keys: map[string]apikeys.APIKey{}}
	e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
		tenants := base.Workspace.(*tenancy.Service)
		base.KeyCreators = keys
		base.KeyGrants = tenants
		base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		deps.APIKeys = keys
		deps.KeyBinder = tenants
	})
	ctx := context.Background()

	alice, bob, dave := e.person("alice"), e.person("bob"), e.person("dave")
	acme, err := e.st.CreateWorkspace(ctx, "mcp-org-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, 'developer')`, acme.ID, bob.Subject); err != nil {
		t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+bob.Subject, "developer"); err != nil {
		t.Fatal(err)
	}

	// Upgrade acme to Scale (creates org: alice=Owner, bob=Member), invite
	// dave and promote him to Owner (in no org workspace yet), and create a
	// second workspace.
	orgID := e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id } } }`, acme.ID))["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)["id"].(string)
	e.ok(alice, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q) { id } }`, orgID, dave.Subject+"@example.com"))
	e.joinInvites(dave)
	e.ok(alice, fmt.Sprintf(`mutation { changeOrganizationMemberRole(organizationId: %q, userId: %q, role: "OWNER") { role } }`, orgID, dave.Subject))

	sec := e.ok(alice, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "sec-%s", privacy: "invite_only") { id } }`, orgID, e.stamp))["createOrganizationWorkspace"].(map[string]any)
	secID := sec["id"].(string)
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), secID) })

	// 1. Negative MCP join_workspace while sec is invite_only: handler refuses
	// with FORBIDDEN, never SDK "missing properties" or middleware
	// "cannot access workspace".
	wantForbidden := core.MCPError(core.ErrForbidden).Error()
	res := mcpCall(t, e.srv, bob, "join_workspace", map[string]any{"workspaceId": secID})
	if !res.IsError || mcpText(res) != wantForbidden {
		t.Fatalf("MCP join_workspace on invite_only = %q (error %v), want %q", mcpText(res), res.IsError, wantForbidden)
	}
	res = mcpCall(t, e.srv, bob, "join_workspace_as_admin", map[string]any{"workspaceId": secID})
	if !res.IsError || mcpText(res) != wantForbidden {
		t.Fatalf("MCP join_workspace_as_admin as Member = %q (error %v), want %q", mcpText(res), res.IsError, wantForbidden)
	}

	// 2. Positive MCP set_workspace_privacy with explicit workspaceId flips
	// sec from invite_only -> public.
	res = mcpCall(t, e.srv, alice, "set_workspace_privacy", map[string]any{"workspaceId": secID, "privacy": "public"})
	if res.IsError {
		t.Fatalf("MCP set_workspace_privacy(public): %s", mcpText(res))
	}
	var wsView struct {
		workspaces.WorkspaceView
		OrganizationID string `json:"organizationId"`
		Privacy        string `json:"privacy"`
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &wsView); err != nil || wsView.ID != secID || wsView.OrganizationID != orgID || wsView.Privacy != store.PrivacyPublic {
		t.Fatalf("MCP set_workspace_privacy = %s (err=%v), want id=%s organizationId=%s privacy=%s", raw, err, secID, orgID, store.PrivacyPublic)
	}
	if got, err := e.st.GetTenant(ctx, secID); err != nil || got.Privacy != store.PrivacyPublic {
		t.Fatalf("stored privacy after MCP set_workspace_privacy = %+v %v, want public", got, err)
	}
	// Blank and whitespace-only privacy must be rejected with INVALID_PRIVACY
	// on GraphQL and refused on MCP without flipping the public workspace back
	// to invite_only (w33/031, w34-routine/336).
	for _, blank := range []string{"", "   "} {
		e.refused(alice, fmt.Sprintf(`mutation { setWorkspacePrivacy(workspaceId: %q, privacy: %q) { id privacy } }`, secID, blank), core.CodeInvalidPrivacy)
		if badRes := mcpCall(t, e.srv, alice, "set_workspace_privacy", map[string]any{"workspaceId": secID, "privacy": blank}); !badRes.IsError {
			t.Fatalf("MCP set_workspace_privacy(%q) unexpectedly succeeded: %s", blank, mcpText(badRes))
		}
		if got, err := e.st.GetTenant(ctx, secID); err != nil || got.Privacy != store.PrivacyPublic {
			t.Fatalf("blank privacy %q mutated stored privacy to %+v %v", blank, got, err)
		}
	}

	// 3. Positive MCP join_workspace: bob (org Member, not yet in sec) joins
	// the now-public workspace via MCP and gains developer membership.
	res = mcpCall(t, e.srv, bob, "join_workspace", map[string]any{"workspaceId": secID})
	if res.IsError {
		t.Fatalf("MCP join_workspace(public): %s", mcpText(res))
	}
	var joined members.JoinedWorkspaceView
	raw, _ = json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &joined); err != nil || joined.WorkspaceID != secID || joined.Role != "DEVELOPER" || !joined.Joined {
		t.Fatalf("MCP join_workspace = %+v %v, want {WorkspaceID:%s Role:DEVELOPER Joined:true}", joined, err, secID)
	}
	if m, err := e.st.GetTenantMember(ctx, secID, bob.Subject); err != nil || m.Role != "developer" {
		t.Fatalf("bob membership after MCP join_workspace = %+v %v, want developer", m, err)
	}

	// 4. Negative MCP set_workspace_privacy as a Developer (member, not admin)
	// reaches SetWorkspacePrivacy and refuses with FORBIDDEN (never
	// "missing properties" or "cannot access workspace").
	res = mcpCall(t, e.srv, bob, "set_workspace_privacy", map[string]any{"workspaceId": secID, "privacy": "invite_only"})
	if !res.IsError || mcpText(res) != wantForbidden {
		t.Fatalf("MCP set_workspace_privacy as developer = %q (error %v), want %q", mcpText(res), res.IsError, wantForbidden)
	}

	// 5. Standalone workspace refusal on MCP set_workspace_privacy in alice's
	// personal Hobby workspace. She belongs to two, so the call names it: an
	// omitted workspaceId is refused before the tool runs (w37/m943).
	personal, ok := e.tenants.Tenant(ctx, alice)
	if !ok {
		t.Fatal("alice has no personal workspace")
	}
	e.mcpRefused(alice, "set_workspace_privacy", map[string]any{"workspaceId": personal, "privacy": "public"}, core.CodeOrganizationWorkspaceRequired)

	// 6. Flip sec back to invite_only via MCP, then positive MCP
	// join_workspace_as_admin: dave (org Owner, not yet in sec) joins as admin.
	res = mcpCall(t, e.srv, alice, "set_workspace_privacy", map[string]any{"workspaceId": secID, "privacy": "invite_only"})
	if res.IsError {
		t.Fatalf("MCP set_workspace_privacy(invite_only): %s", mcpText(res))
	}
	res = mcpCall(t, e.srv, dave, "join_workspace_as_admin", map[string]any{"workspaceId": secID})
	if res.IsError {
		t.Fatalf("MCP join_workspace_as_admin: %s", mcpText(res))
	}
	var joinedAdmin members.JoinedWorkspaceView
	raw, _ = json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &joinedAdmin); err != nil || joinedAdmin.WorkspaceID != secID || joinedAdmin.Role != "ADMIN" || !joinedAdmin.Joined {
		t.Fatalf("MCP join_workspace_as_admin = %+v %v, want {WorkspaceID:%s Role:ADMIN Joined:true}", joinedAdmin, err, secID)
	}
	if m, err := e.st.GetTenantMember(ctx, secID, dave.Subject); err != nil || m.Role != "admin" {
		t.Fatalf("dave membership after MCP join_workspace_as_admin = %+v %v, want admin", m, err)
	}

	// A join is a durable membership, so it takes the mint class on GraphQL
	// and MCP (w34-routine/223): a connected app is refused and writes neither
	// the row nor the tuple, and a platform client joins as a session does.
	open := e.ok(alice, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "open-%s", privacy: "public") { id } }`, orgID, e.stamp))["createOrganizationWorkspace"].(map[string]any)
	openID := open["id"].(string)
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), openID) })
	const connectedApp = "apps connected with OAuth cannot do this"
	for _, c := range []struct {
		person         core.Identity
		mutation, tool string
	}{
		{bob, "joinWorkspace", "join_workspace"},
		{dave, "joinWorkspaceAsAdmin", "join_workspace_as_admin"},
	} {
		app := through(c.person, "claude", false)
		out := e.gql(app, fmt.Sprintf(`mutation { %s(workspaceId: %q) { joined } }`, c.mutation, openID))
		if graphqlCode(out) != "FORBIDDEN" || !strings.Contains(fmt.Sprint(out["errors"]), connectedApp) {
			t.Errorf("%s through a connected app = %v, want FORBIDDEN %q", c.mutation, out, connectedApp)
		}
		e.mcpRefused(app, c.tool, map[string]any{"workspaceId": openID}, connectedApp)
		if m, err := e.st.GetTenantMember(ctx, openID, c.person.Subject); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("a refused %s left membership %+v %v", c.mutation, m, err)
		}
		if ok, err := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+c.person.Subject, core.RelCanView, core.WorkspaceObject(openID)); err != nil || ok {
			t.Errorf("a refused %s left can_view = %v %v, want false", c.mutation, ok, err)
		}
	}
	cliJoin := e.ok(through(bob, "bex-cli", true), fmt.Sprintf(`mutation { joinWorkspace(workspaceId: %q) { role joined } }`, openID))["joinWorkspace"].(map[string]any)
	if cliJoin["role"] != "DEVELOPER" || cliJoin["joined"] != true {
		t.Fatalf("joinWorkspace through a platform client = %v, want DEVELOPER joined", cliJoin)
	}
	if res := mcpCall(t, e.srv, through(dave, "bex-cli", true), "join_workspace_as_admin", map[string]any{"workspaceId": openID}); res.IsError {
		t.Fatalf("join_workspace_as_admin through a platform client: %s", mcpText(res))
	}
	if m, err := e.st.GetTenantMember(ctx, openID, dave.Subject); err != nil || m.Role != "admin" {
		t.Fatalf("dave's membership after the platform client's join = %+v %v, want admin", m, err)
	}

	// 7. Workspace-scoped API key bound to acme with workspaces:read_write
	// may toggle acme's privacy (explicit or omitted workspaceId), must NOT
	// toggle sec's privacy, and must NOT call join_workspace / join_workspace_as_admin.
	minted, err := e.srv.APIKeys.CreateAPIKey(core.WithIdentity(ctx, alice), acme.ID, "settings-key", &core.KeyGrant{
		Grants: []core.KeyGrantEntry{{Permission: "workspaces", Level: core.KeyLevelReadWrite}},
	})
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	keyID := core.Identity{Subject: minted.ID, ClientID: minted.ID, Method: core.MethodOAuth2}

	res = mcpCall(t, e.srv, keyID, "set_workspace_privacy", map[string]any{"workspaceId": acme.ID, "privacy": "public"})
	if res.IsError {
		t.Fatalf("API key set_workspace_privacy on bound workspace = %s", mcpText(res))
	}
	res = mcpCall(t, e.srv, keyID, "set_workspace_privacy", map[string]any{"privacy": "invite_only"})
	if res.IsError {
		t.Fatalf("API key set_workspace_privacy with omitted workspaceId = %s", mcpText(res))
	}
	if got, err := e.st.GetTenant(ctx, acme.ID); err != nil || got.Privacy != store.PrivacyInviteOnly {
		t.Fatalf("acme privacy after API key toggle = %+v %v, want invite_only", got, err)
	}
	res = mcpCall(t, e.srv, keyID, "set_workspace_privacy", map[string]any{"workspaceId": secID, "privacy": "public"})
	if !res.IsError || !strings.Contains(mcpText(res), core.ErrForbidden.Error()) {
		t.Fatalf("API key set_workspace_privacy on unbound workspace = %q (error %v), want forbidden", mcpText(res), res.IsError)
	}
	if got, err := e.st.GetTenant(ctx, secID); err != nil || got.Privacy != store.PrivacyInviteOnly {
		t.Fatalf("sec privacy mutated by acme-bound API key: %+v %v", got, err)
	}
	for _, tool := range []string{"join_workspace", "join_workspace_as_admin"} {
		res = mcpCall(t, e.srv, keyID, tool, map[string]any{"workspaceId": secID})
		if !res.IsError {
			t.Fatalf("API key %s unexpectedly succeeded: %s", tool, mcpText(res))
		}
	}

	// Removing an org member is mint class on GraphQL and MCP
	// (w34-routine/269): an Owner's connected app and an API key are refused
	// and end nothing, and a platform client removes as a session does.
	removeBob := fmt.Sprintf(`mutation { removeOrganizationMember(organizationId: %q, userId: %q) }`, orgID, bob.Subject)
	removeBobArgs := map[string]any{"organizationId": orgID, "userId": bob.Subject}
	app := through(alice, "claude", false)
	if out := e.gql(app, removeBob); graphqlCode(out) != "FORBIDDEN" || !strings.Contains(fmt.Sprint(out["errors"]), connectedApp) {
		t.Errorf("removeOrganizationMember through a connected app = %v, want FORBIDDEN %q", out, connectedApp)
	}
	e.mcpRefused(app, "remove_organization_member", removeBobArgs, connectedApp)
	if out := e.gql(keyID, removeBob); out["errors"] == nil {
		t.Errorf("removeOrganizationMember with an API key = %v, want a refusal", out)
	}
	if res := mcpCall(t, e.srv, keyID, "remove_organization_member", removeBobArgs); !res.IsError {
		t.Errorf("remove_organization_member with an API key succeeded: %s", mcpText(res))
	}
	if _, err := e.st.GetOrganizationMember(ctx, orgID, bob.Subject); err != nil {
		t.Fatalf("bob's org membership after refused removals: %v", err)
	}
	if _, err := e.st.GetTenantMember(ctx, openID, bob.Subject); err != nil {
		t.Fatalf("bob's workspace membership after refused removals: %v", err)
	}
	e.ok(through(alice, "bex-cli", true), removeBob)
	if m, err := e.st.GetOrganizationMember(ctx, orgID, bob.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("bob's org membership after a platform client's removal = %+v %v, want none", m, err)
	}
	if m, err := e.st.GetTenantMember(ctx, openID, bob.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("bob's workspace membership after a platform client's removal = %+v %v, want none", m, err)
	}

	// 8. Org-scoped MCP tools (list_organizations, get_organization, etc.)
	// do not advertise a bogus workspaceId in tools/list, while join_workspace
	// and join_workspace_as_admin keep their required workspaceId.
	cs := mcpSessionIdentity(t, e.srv, dave)
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	schemas := map[string]struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}{}
	outSchemas := map[string]struct {
		Properties map[string]any `json:"properties"`
	}{}
	for _, tl := range listed.Tools {
		b, _ := json.Marshal(tl.InputSchema)
		var s struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatalf("%s schema: %v", tl.Name, err)
		}
		schemas[tl.Name] = s
		if tl.OutputSchema != nil {
			ob, _ := json.Marshal(tl.OutputSchema)
			var os struct {
				Properties map[string]any `json:"properties"`
			}
			if err := json.Unmarshal(ob, &os); err != nil {
				t.Fatalf("%s outputSchema: %v", tl.Name, err)
			}
			outSchemas[tl.Name] = os
		}
	}
	for _, orgTool := range []string{
		"list_organizations", "get_organization", "create_organization_workspace",
		"list_organization_members", "list_organization_invites", "invite_organization_member",
		"revoke_organization_invite", "change_organization_member_role", "remove_organization_member",
	} {
		if schemas[orgTool].Properties["workspaceId"] != nil {
			t.Errorf("org-scoped tool %s unexpectedly advertises workspaceId", orgTool)
		}
	}
	for _, joinTool := range []string{"join_workspace", "join_workspace_as_admin"} {
		if !slices.Contains(schemas[joinTool].Required, "workspaceId") {
			t.Errorf("%s must require workspaceId, got required=%v", joinTool, schemas[joinTool].Required)
		}
	}
	if schemas["set_workspace_privacy"].Properties["workspaceId"] == nil || slices.Contains(schemas["set_workspace_privacy"].Required, "workspaceId") {
		t.Errorf("set_workspace_privacy should advertise optional workspaceId, got props=%v required=%v",
			schemas["set_workspace_privacy"].Properties, schemas["set_workspace_privacy"].Required)
	}
	for _, tool := range []string{"create_organization_workspace", "set_workspace_privacy"} {
		privProp, _ := schemas[tool].Properties["privacy"].(map[string]any)
		rawEnum, _ := json.Marshal(privProp["enum"])
		if string(rawEnum) != `["public","invite_only"]` {
			t.Errorf("%s privacy enum = %s, want [\"public\",\"invite_only\"]", tool, rawEnum)
		}
		if outSchemas[tool].Properties["organizationId"] == nil || outSchemas[tool].Properties["privacy"] == nil {
			t.Errorf("%s outputSchema missing organizationId/privacy: %v", tool, outSchemas[tool].Properties)
		}
	}
}
