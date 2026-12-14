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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// dualInviteMailer captures both workspace (/invite#invite=) and organization
// (/invite#org-invite=) invite bearer tokens from mailed invite bodies.
type dualInviteMailer struct {
	wsLinks  map[string]string
	orgLinks map[string]string
}

func (m *dualInviteMailer) Send(_ context.Context, to, _, text, _ string) error {
	if _, after, ok := strings.Cut(text, "/invite#org-invite="); ok {
		m.orgLinks[to], _, _ = strings.Cut(after, "\n")
	} else if _, after, ok := strings.Cut(text, "/invite#invite="); ok {
		m.wsLinks[to], _, _ = strings.Cut(after, "\n")
	}
	return nil
}

// TestAPIKeyCannotAcceptOrPreviewInvitesE2E (w34-routine/044) runs against real
// Postgres and real OpenFGA to prove that a single-workspace All-permissions
// API key minted on workspace A cannot preview or redeem a valid pending
// workspace invite (workspace B) or organization invite (org B) across REST,
// GraphQL, or MCP — leaving both invites pending, tenant_members and
// organization_members untouched, and zero new OpenFGA tuples written — while
// a human signed in with another email is refused INVITE_EMAIL_MISMATCH and the
// invitee previews and redeems both invites cleanly.
func TestAPIKeyCannotAcceptOrPreviewInvitesE2E(t *testing.T) {
	run := uniqueRunSuffix()
	keys := &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}
	mailer := &dualInviteMailer{wsLinks: map[string]string{}, orgLinks: map[string]string{}}

	e := newOrgE2E(t, func(base *core.Base, deps *Deps) {
		base.KeyCreators = keys
		base.KeyGrants = base.Workspace.(core.KeyGrantResolver)
		deps.APIKeys = keys
		deps.KeyBinder = base.Workspace.(apikeys.KeyBinder)
		deps.Mailer = mailer
		deps.InviteBaseURL = "https://dash.example"
	})
	ctx := context.Background()
	mux := e.srv.restHandler()
	gatedREST := e.srv.withScopeClassREST(mux, mux)

	alice := e.person("alice")
	bob := e.person("bob")
	carol := e.person("carol")
	dave := e.person("dave")

	// Workspace A (owned by alice): mint a real All-permissions API key bound to wsA.
	wsA, err := e.st.CreateWorkspace(ctx, "ws-a-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), wsA.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, wsA.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	mintReq := httptest.NewRequest(http.MethodPost, "/v1/api-keys", strings.NewReader(fmt.Sprintf(`{"name":"all-key","ownerId":%q}`, wsA.ID)))
	mintReq.Header.Set("Content-Type", "application/json")
	mintRec := httptest.NewRecorder()
	gatedREST.ServeHTTP(mintRec, mintReq.WithContext(core.WithIdentity(ctx, alice)))
	var minted apikeys.APIKey
	if mintRec.Code != http.StatusCreated || json.Unmarshal(mintRec.Body.Bytes(), &minted) != nil {
		t.Fatalf("mint All key on wsA: %d %s", mintRec.Code, mintRec.Body)
	}
	allKey := core.Identity{Subject: minted.ID, ClientID: minted.ID, Method: core.MethodOAuth2}

	// Workspace B + Organization B (owned by bob): create real pending workspace
	// and organization invites.
	wsB, err := e.st.CreateWorkspace(ctx, "ws-b-"+e.stamp, store.PlanPro, bob.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), wsB.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, wsB.ID, "user:"+bob.Subject); err != nil {
		t.Fatal(err)
	}
	upgraded := e.ok(bob, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id name } } }`, wsB.ID))
	orgB := upgraded["changeWorkspacePlan"].(map[string]any)["organization"].(map[string]any)["id"].(string)

	wsInviteeEmail := carol.Email
	e.ok(bob, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "DEVELOPER") { id } }`, wsB.ID, wsInviteeEmail))
	wsToken := mailer.wsLinks[wsInviteeEmail]
	if wsToken == "" {
		t.Fatalf("workspace invite mail missing token: %v", mailer.wsLinks)
	}

	orgInviteeEmail := dave.Email
	e.ok(bob, fmt.Sprintf(`mutation { inviteOrganizationMember(organizationId: %q, email: %q, role: "MEMBER") { id } }`, orgB, orgInviteeEmail))
	orgToken := mailer.orgLinks[orgInviteeEmail]
	if orgToken == "" {
		t.Fatalf("organization invite mail missing token: %v", mailer.orgLinks)
	}

	const bogusToken = "00000000000000000000000000000000"

	// All-permissions API key is refused 403 FORBIDDEN on every surface for both
	// real pending tokens and bogus tokens (never INVITE_INVALID, never 200).
	for _, tok := range []string{wsToken, bogusToken} {
		for _, path := range []string{"/v1/invites/accept", "/v1/invites/preview"} {
			status, body := restAs(t, e.srv, allKey, http.MethodPost, path, fmt.Sprintf(`{"token":%q}`, tok))
			if status != http.StatusForbidden || body["code"] != "FORBIDDEN" {
				t.Errorf("All key REST POST %s (token=%s) = %d %v, want 403 FORBIDDEN", path, tok, status, body)
			}
		}
		e.refused(allKey, fmt.Sprintf(`mutation { acceptWorkspaceInvite(token: %q) { workspaceId role } }`, tok), "FORBIDDEN")
		e.refused(allKey, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { workspaceId role } }`, tok), "FORBIDDEN")
		for _, tool := range []string{"accept_workspace_invite", "preview_workspace_invite"} {
			res := mcpCall(t, e.srv, allKey, tool, map[string]any{"token": tok})
			if txt := mcpText(res); !res.IsError || !strings.Contains(txt, "FORBIDDEN") || strings.Contains(txt, members.InviteErrorInvalid) {
				t.Errorf("All key MCP %s (token=%s) = isError=%v %q, want FORBIDDEN", tool, tok, res.IsError, txt)
			}
		}
	}
	for _, tok := range []string{orgToken, bogusToken} {
		e.refused(allKey, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { organizationId role } }`, tok), "FORBIDDEN")
		e.refused(allKey, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { organizationId role } }`, tok), "FORBIDDEN")
		for _, tool := range []string{"accept_organization_invite", "preview_organization_invite"} {
			res := mcpCall(t, e.srv, allKey, tool, map[string]any{"token": tok})
			if txt := mcpText(res); !res.IsError || !strings.Contains(txt, "FORBIDDEN") || strings.Contains(txt, members.InviteErrorInvalid) {
				t.Errorf("All key MCP %s (token=%s) = isError=%v %q, want FORBIDDEN", tool, tok, res.IsError, txt)
			}
		}
	}

	// Real Postgres assertions: both invites remain unaccepted and the API key
	// was never inserted into tenant_members (wsB) or organization_members (orgB).
	if inv, err := e.st.GetInviteByToken(ctx, wsToken); err != nil || inv.AcceptedAt != nil {
		t.Fatalf("workspace invite mutated by API key: inv=%+v err=%v", inv, err)
	}
	if inv, err := e.st.GetOrganizationInviteByToken(ctx, orgToken); err != nil || inv.AcceptedAt != nil {
		t.Fatalf("org invite mutated by API key: inv=%+v err=%v", inv, err)
	}
	if m, err := e.st.GetTenantMember(ctx, wsB.ID, allKey.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("API key seated in wsB tenant_members: %+v err=%v", m, err)
	}
	if m, err := e.st.GetOrganizationMember(ctx, orgB, allKey.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("API key seated in orgB organization_members: %+v err=%v", m, err)
	}

	// Real OpenFGA assertions: zero new workspace or organization tuples for the key.
	if allowed, err := e.fga.Check(ctx, "user:"+allKey.Subject, core.RelCanView, core.WorkspaceObject(wsB.ID)); err != nil || allowed {
		t.Fatalf("API key gained OpenFGA access to wsB: allowed=%v err=%v", allowed, err)
	}
	if allowed, err := e.fga.Check(ctx, "user:"+allKey.Subject, core.RelCanView, core.OrganizationObject(orgB)); err != nil || allowed {
		t.Fatalf("API key gained OpenFGA access to orgB: allowed=%v err=%v", allowed, err)
	}

	// A human signed in with another email previews the invite but is refused
	// accepting it, with Render's sentence, on every surface (w10/m1104).
	if status, body := restAs(t, e.srv, dave, http.MethodPost, "/v1/invites/accept", fmt.Sprintf(`{"token":%q}`, wsToken)); status != http.StatusForbidden || body["code"] != members.InviteErrorEmailMismatch || body["message"] != members.InviteEmailMismatchMessage {
		t.Errorf("another email's REST accept = %d %v, want 403 %s", status, body, members.InviteErrorEmailMismatch)
	}
	e.refused(dave, fmt.Sprintf(`mutation { acceptWorkspaceInvite(token: %q) { workspaceId } }`, wsToken), members.InviteErrorEmailMismatch)
	e.refused(carol, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { organizationId } }`, orgToken), members.InviteErrorEmailMismatch)
	if res := mcpCall(t, e.srv, dave, "accept_workspace_invite", map[string]any{"token": wsToken}); !res.IsError || mcpText(res) != members.InviteErrorEmailMismatch+": "+members.InviteEmailMismatchMessage {
		t.Errorf("another email's MCP accept = %q, want %s", mcpText(res), members.InviteErrorEmailMismatch)
	}
	if res := mcpCall(t, e.srv, carol, "accept_organization_invite", map[string]any{"token": orgToken}); !res.IsError || !strings.HasPrefix(mcpText(res), members.InviteErrorEmailMismatch+": ") {
		t.Errorf("another email's MCP org accept = %q, want %s", mcpText(res), members.InviteErrorEmailMismatch)
	}
	if _, err := e.st.GetTenantMember(ctx, wsB.ID, dave.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another email was seated in wsB: %v", err)
	}
	if _, err := e.st.GetOrganizationMember(ctx, orgB, carol.Subject); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another email was seated in orgB: %v", err)
	}

	// Control: the invitee previews and redeems each invite cleanly.
	status, prevBody := restAs(t, e.srv, carol, http.MethodPost, "/v1/invites/preview", fmt.Sprintf(`{"token":%q}`, wsToken))
	if status != http.StatusOK || prevBody["workspaceId"] != wsB.ID {
		t.Fatalf("human REST preview workspace invite = %d %v", status, prevBody)
	}
	status, accBody := restAs(t, e.srv, carol, http.MethodPost, "/v1/invites/accept", fmt.Sprintf(`{"token":%q}`, wsToken))
	if status != http.StatusOK || accBody["workspaceId"] != wsB.ID || accBody["role"] != "DEVELOPER" {
		t.Fatalf("human REST accept workspace invite = %d %v", status, accBody)
	}
	if m, err := e.st.GetTenantMember(ctx, wsB.ID, carol.Subject); err != nil || m.Role != "developer" || m.Kind != store.MemberKindUser {
		t.Fatalf("human wsB membership after accept = %+v err=%v", m, err)
	}

	orgPrev := e.ok(dave, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { organizationId role alreadyMember } }`, orgToken))["organizationInvitePreview"].(map[string]any)
	if orgPrev["organizationId"] != orgB || orgPrev["role"] != "MEMBER" || orgPrev["alreadyMember"] != false {
		t.Fatalf("human GQL preview org invite = %v", orgPrev)
	}
	orgAcc := e.ok(dave, fmt.Sprintf(`mutation { acceptOrganizationInvite(token: %q) { organizationId role joined } }`, orgToken))["acceptOrganizationInvite"].(map[string]any)
	if orgAcc["organizationId"] != orgB || orgAcc["role"] != "MEMBER" || orgAcc["joined"] != true {
		t.Fatalf("human GQL accept org invite = %v", orgAcc)
	}
	if m, err := e.st.GetOrganizationMember(ctx, orgB, dave.Subject); err != nil || m.Role != core.OrgRoleMember {
		t.Fatalf("human orgB membership after accept = %+v err=%v", m, err)
	}
}
