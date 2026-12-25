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
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/accounts"
	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// noOry is an account's Hydra and Kratos side, already clean.
type noOry struct{}

func (noOry) CleanupSubject(context.Context, string) error { return nil }
func (noOry) DeleteSessions(context.Context, string) error { return nil }
func (noOry) DeleteIdentity(context.Context, string) error { return nil }

// newAccountDeletionE2E is newOrgE2E with account deletion configured.
func newAccountDeletionE2E(t *testing.T) *orgE2E {
	keys := &creatorKeys{run: uniqueRunSuffix(), keys: map[string]apikeys.APIKey{}}
	return newOrgE2E(t, func(base *core.Base, deps *Deps) {
		deps.APIKeys, deps.KeyBinder = keys, base.Workspace.(*tenancy.Service)
		deps.AccountStore = base.Audit.(*store.PGStore)
		deps.AccountOAuth, deps.AccountKratos = noOry{}, noOry{}
	})
}

// seat puts the person in the workspace, in the row and in OpenFGA.
func (e *orgE2E) seat(id core.Identity, workspaceID, role string) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.st.AddMember(ctx, id.Subject, workspaceID, role); err != nil {
		e.t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, workspaceID, "user:"+id.Subject, role); err != nil {
		e.t.Fatal(err)
	}
}

// ownedOrg is an org of the owner's with a primary and one more workspace.
func (e *orgE2E) ownedOrg(owner core.Identity, name string, inPrimary ...core.Identity) (orgID, primary, secondary string) {
	e.t.Helper()
	ctx := context.Background()
	w, err := e.st.CreateWorkspace(ctx, name+"-"+e.stamp, store.PlanPro, owner.Subject)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, w.ID, "user:"+owner.Subject); err != nil {
		e.t.Fatal(err)
	}
	for _, id := range inPrimary {
		e.seat(id, w.ID, "admin")
	}
	upgraded := e.ok(owner, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { organization { id } } }`, w.ID))["changeWorkspacePlan"].(map[string]any)
	orgID = upgraded["organization"].(map[string]any)["id"].(string)
	second := e.ok(owner, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "%s-2-%s") { id } }`, orgID, name, e.stamp))
	secondary = second["createOrganizationWorkspace"].(map[string]any)["id"].(string)
	e.t.Cleanup(func() {
		for _, id := range []string{w.ID, secondary} {
			_ = e.st.DeleteTenant(context.Background(), id)
		}
	})
	return orgID, w.ID, secondary
}

const deleteAccountMutation = `mutation { deleteAccount(confirmation: "` + accounts.Confirmation + `") { state } }`

// blockedBy expects the person's deletion to be blocked by one workspace, with
// one reason, on REST and GraphQL alike: the same preview, then the same
// refusal.
func (e *orgE2E) blockedBy(id core.Identity, workspaceID, reason, orgID string) {
	e.t.Helper()
	var rest accounts.Preview
	status, raw := restRaw(e.t, e.srv, id, http.MethodGet, "/v1/users/deletion-preview")
	if err := json.Unmarshal(raw, &rest); status != http.StatusOK || err != nil {
		e.t.Fatalf("REST preview = %d %s (%v)", status, raw, err)
	}
	var gql accounts.Preview
	const row = `{ id name action reason organizationId }`
	data, _ := json.Marshal(e.ok(id, `{ accountDeletionPreview { delete `+row+` leave `+row+` blocked `+row+` } }`)["accountDeletionPreview"])
	if err := json.Unmarshal(data, &gql); err != nil {
		e.t.Fatal(err)
	}
	if !reflect.DeepEqual(rest, gql) {
		e.t.Errorf("previews differ:\nREST    %+v\nGraphQL %+v", rest, gql)
	}
	if len(rest.Blocked) != 1 || rest.Blocked[0].ID != workspaceID || rest.Blocked[0].Reason != reason || rest.Blocked[0].OrganizationID != orgID {
		e.t.Fatalf("%s's blocked rows = %+v, want %s for %s of %s", id.Subject, rest.Blocked, workspaceID, reason, orgID)
	}

	status, body := restAs(e.t, e.srv, id, http.MethodDelete, "/v1/users", `{"confirmation":"`+accounts.Confirmation+`"}`)
	params, _ := body["params"].(map[string]any)
	out := e.gql(id, deleteAccountMutation)
	if status != http.StatusConflict || body["code"] != accounts.CodeBlocked || graphqlCode(out) != accounts.CodeBlocked {
		e.t.Fatalf("REST delete = %d %v, GraphQL delete = %v, want both %s", status, body, out, accounts.CodeBlocked)
	}
	extensions, _ := out["errors"].([]any)[0].(map[string]any)["extensions"].(map[string]any)
	want := []any{map[string]any{"id": workspaceID, "name": rest.Blocked[0].Name, "reason": reason, "organizationId": orgID}}
	if !reflect.DeepEqual(params["workspaces"], want) || !reflect.DeepEqual(extensions["workspaces"], want) {
		e.t.Errorf("refused workspaces: REST %v, GraphQL %v, want %v", params["workspaces"], extensions["workspaces"], want)
	}
	if body["message"] == "" || body["message"] != graphqlMessage(out) {
		e.t.Errorf("refusal messages differ: REST %q, GraphQL %q", body["message"], graphqlMessage(out))
	}
}

// finishDeletion runs the accounts worker until the person's deletion is done.
func (e *orgE2E) finishDeletion(id core.Identity) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	stopped := make(chan struct{})
	go func() { defer close(stopped); e.srv.Accounts.Run(ctx) }()
	defer func() { cancel(); <-stopped }()
	for {
		var state, lastError string
		if err := e.st.Pool.QueryRow(ctx, `SELECT state, last_error FROM account_deletions WHERE subject = $1`, id.Subject).Scan(&state, &lastError); err != nil {
			e.t.Fatalf("%s's deletion: %v", id.Subject, err)
		}
		if lastError != "" {
			e.t.Fatalf("%s's deletion failed a pass: %s", id.Subject, lastError)
		}
		if state == store.AccountDeletionDone {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// orgIntact expects the org's row, and the owner's role in it, in both stores.
func (e *orgE2E) orgIntact(orgID string, owner core.Identity, want bool) {
	e.t.Helper()
	ctx := context.Background()
	_, err := e.st.GetOrganization(ctx, orgID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		e.t.Fatal(err)
	}
	granted, fgaErr := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+owner.Subject, store.OrgRoleOwner, core.OrganizationObject(orgID))
	if fgaErr != nil {
		e.t.Fatal(fgaErr)
	}
	if (err == nil) != want || granted != want {
		e.t.Errorf("org %s exists = %v and %s owns it in OpenFGA = %v, want both %v", orgID, err == nil, owner.Subject, granted, want)
	}
}

// TestAccountDeletionKeepsOrganizationsE2E deletes accounts through REST and
// GraphQL against a real Postgres and OpenFGA: an org other people use
// outlives every account, someone who owns a whole org alone deletes theirs in
// one step, and an accepted deletion always finishes.
func TestAccountDeletionKeepsOrganizationsE2E(t *testing.T) {
	e := newAccountDeletionE2E(t)
	ctx := context.Background()

	t.Run("the org's Owner is in no workspace", func(t *testing.T) {
		owner, admin := e.person("owner"), e.person("admin")
		orgID, primary, _ := e.ownedOrg(owner, "kept", admin)
		e.ok(admin, fmt.Sprintf(`mutation { removeWorkspaceMember(workspaceId: %q, userId: %q) }`, primary, owner.Subject))
		e.blockedBy(admin, primary, store.AccountBlockedOrganizationPrimary, orgID)
		e.orgIntact(orgID, owner, true)

		// The Owner does what the reason asks; then the deletion goes through.
		e.ok(owner, fmt.Sprintf(`mutation { joinWorkspaceAsAdmin(workspaceId: %q) { joined } }`, primary))
		e.ok(admin, deleteAccountMutation)
		e.finishDeletion(admin)
		e.orgIntact(orgID, owner, true)
	})

	t.Run("the org's only Owner", func(t *testing.T) {
		owner, admin := e.person("only-owner"), e.person("successor")
		orgID, primary, secondary := e.ownedOrg(owner, "handover", admin)
		e.blockedBy(owner, primary, store.AccountBlockedLastOrganizationOwner, orgID)
		e.orgIntact(orgID, owner, true)

		e.ok(owner, fmt.Sprintf(`mutation { changeOrganizationMemberRole(organizationId: %q, userId: %q, role: "OWNER") { role } }`, orgID, admin.Subject))
		e.ok(owner, deleteAccountMutation)
		e.finishDeletion(owner)
		e.orgIntact(orgID, admin, true)
		// Their own workspace went with them, and the org's log says so.
		logged := e.ok(admin, fmt.Sprintf(`{ organizationAuditLogs(organizationId: %q, limit: 100) { action } }`, orgID))["organizationAuditLogs"]
		if _, err := e.st.GetTenant(ctx, secondary); !errors.Is(err, store.ErrNotFound) || !strings.Contains(fmt.Sprint(logged), "DeleteWorkspaceEvent") {
			t.Errorf("the owner's own workspace: %v; the org's log: %v", err, logged)
		}
	})

	t.Run("the whole org is one person's", func(t *testing.T) {
		owner, guest := e.person("solo"), e.person("late")
		orgID, _, secondary := e.ownedOrg(owner, "solo")
		invite := e.ok(owner, fmt.Sprintf(`mutation { inviteWorkspaceMember(workspaceId: %q, email: %q, role: "ADMIN") { id } }`, secondary, guest.Email))["inviteWorkspaceMember"].(map[string]any)["id"]
		e.ok(owner, deleteAccountMutation)

		// Accepted but not finished: the invite no longer seats anyone.
		out := e.gql(guest, fmt.Sprintf(`mutation { acceptWorkspaceInvite(inviteId: %q) { workspaceId } }`, invite))
		if graphqlCode(out) != members.InviteErrorInvalid || !strings.Contains(fmt.Sprint(out["errors"]), "the workspace this invite is for is being deleted") {
			t.Errorf("joining a workspace being deleted = %v", out)
		}
		e.finishDeletion(owner)
		e.orgIntact(orgID, owner, false)
	})

	// Refused means nothing was taken: the one who stays keeps their grants.
	t.Run("the Admin who stays asks to leave", func(t *testing.T) {
		owner, leaving, staying := e.person("chair"), e.person("leaving"), e.person("staying")
		orgID, primary, _ := e.ownedOrg(owner, "staffed", leaving, staying)
		e.ok(owner, fmt.Sprintf(`mutation { leaveWorkspace(workspaceId: %q) }`, primary))
		e.ok(leaving, deleteAccountMutation)
		e.refused(staying, fmt.Sprintf(`mutation { leaveWorkspace(workspaceId: %q) }`, primary), members.ErrorLastAdmin)
		e.refused(owner, fmt.Sprintf(`mutation { removeOrganizationMember(organizationId: %q, userId: %q) }`, orgID, staying.Subject), core.CodeOrganizationMemberLastAdmin)
		if ok, err := e.fga.(core.FreshChecker).CheckFresh(ctx, "user:"+staying.Subject, core.RelCanManage, core.WorkspaceObject(primary)); err != nil || !ok {
			t.Errorf("the staying Admin's grant = %v (%v), want it kept", ok, err)
		}
		e.finishDeletion(leaving)
	})

	t.Run("a plan that lists the primary first", func(t *testing.T) {
		owner := e.person("earlier")
		orgID, primary, secondary := e.ownedOrg(owner, "earlier")
		plan, _ := json.Marshal([]store.AccountWorkspaceDisposition{
			{ID: primary, Name: "primary", Action: store.AccountWorkspaceDelete},
			{ID: secondary, Name: "secondary", Action: store.AccountWorkspaceDelete},
		})
		if _, err := e.st.Pool.Exec(ctx, `INSERT INTO account_deletions (subject, deleted_marker, workspace_plan) VALUES ($1, $2, $3)`,
			owner.Subject, "deleted:own-"+e.stamp, plan); err != nil {
			t.Fatal(err)
		}
		e.finishDeletion(owner)
		e.orgIntact(orgID, owner, false)
		if _, err := e.st.GetTenant(ctx, secondary); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("the second workspace after the deletion: %v", err)
		}
	})
}
