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

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

// w10/m1105 t001-t002: an invite that lapsed unaccepted no longer holds its
// address's slot. A new invite to that address replaces it, for a workspace
// and for an organization alike, while an outstanding invite still conflicts.
// Until it is replaced, the lapsed invite stays listed with its expiry, can be
// resent or revoked, and takes no seat.
func TestLapsedInviteIsListedAndReplacedPG(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	ws, err := st.CreateWorkspace(ctx, "lapsed-"+stamp, PlanPro, "lapsed-admin-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	lapsed, fresh := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	ids := func(invs []Invite) []string {
		out := []string{}
		for _, inv := range invs {
			out = append(out, inv.ID)
		}
		return out
	}

	old, err := st.CreateInvite(ctx, ws.ID, "late@example.com", "developer", "tok-late-"+stamp, "admin", lapsed)
	if err != nil {
		t.Fatal(err)
	}
	// Listed with its expiry for the Team page; absent from the outstanding
	// list a plan change counts, and from the seats.
	all, err := st.ListUnacceptedInvites(ctx, ws.ID)
	if err != nil || !slices.Equal(ids(all), []string{old.ID}) || !all[0].ExpiresAt.Before(time.Now()) {
		t.Fatalf("unaccepted invites = %+v %v, want the lapsed one with its past expiry", all, err)
	}
	if outstanding, err := st.ListInvites(ctx, ws.ID); err != nil || len(outstanding) != 0 {
		t.Fatalf("outstanding invites = %+v %v, want none", outstanding, err)
	}
	if n, err := st.CountInvites(ctx, ws.ID); err != nil || n != 0 {
		t.Fatalf("seats held by invites = %d %v, want 0", n, err)
	}

	// Re-inviting the address replaces the lapsed row in one write.
	renewed, err := st.CreateInvite(ctx, ws.ID, "late@example.com", "admin", "tok-renewed-"+stamp, "admin", fresh)
	if err != nil {
		t.Fatalf("re-invite after expiry: %v", err)
	}
	if all, _ := st.ListUnacceptedInvites(ctx, ws.ID); !slices.Equal(ids(all), []string{renewed.ID}) {
		t.Fatalf("after re-invite = %v, want only %s", ids(all), renewed.ID)
	}
	if _, err := st.GetInviteByToken(ctx, "tok-late-"+stamp); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the replaced invite's link = %v, want ErrNotFound", err)
	}
	// An outstanding invite still holds the slot.
	if _, err := st.CreateInvite(ctx, ws.ID, "late@example.com", "developer", "tok-again-"+stamp, "admin", fresh); !errors.Is(err, ErrConflict) {
		t.Fatalf("re-invite while outstanding = %v, want ErrConflict", err)
	}
	// An accepted invite is history: it never holds the slot (the index
	// excludes it) and a new invite never replaces it.
	if _, err := st.AcceptInvite(ctx, InviteRef{ID: renewed.ID}, "late-subject-"+stamp, "late@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateInvite(ctx, ws.ID, "late@example.com", "developer", "tok-after-"+stamp, "admin", lapsed); err != nil {
		t.Fatalf("invite after an accepted one: %v", err)
	}
	var accepted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_invites WHERE id = $1 AND accepted_at IS NOT NULL`, renewed.ID).Scan(&accepted); err != nil || accepted != 1 {
		t.Fatalf("accepted invite rows = %d %v, want the accepted one kept", accepted, err)
	}

	// A lapsed invite is resent (revived, same id) and revoked by its id.
	lapsedTwo, err := st.CreateInvite(ctx, ws.ID, "two@example.com", "developer", "tok-two-"+stamp, "admin", lapsed)
	if err != nil {
		t.Fatal(err)
	}
	if resent, err := st.RefreshInvite(ctx, ws.ID, lapsedTwo.ID, "tok-two-b-"+stamp, fresh); err != nil || resent.ID != lapsedTwo.ID || !resent.ExpiresAt.After(time.Now()) {
		t.Fatalf("resend a lapsed invite = %+v %v", resent, err)
	}
	lapsedThree, err := st.CreateInvite(ctx, ws.ID, "three@example.com", "developer", "tok-three-"+stamp, "admin", lapsed)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteInvite(ctx, ws.ID, lapsedThree.ID); err != nil {
		t.Fatalf("revoke a lapsed invite: %v", err)
	}

	// The same for an organization's invites.
	f := newOrgFixture(t, ctx, st, "orglapsed")
	orgOld, err := st.CreateOrganizationInvite(ctx, f.org.ID, "org-late@example.com", OrgRoleMember, "otok-late-"+stamp, f.owner, lapsed)
	if err != nil {
		t.Fatal(err)
	}
	orgAll, err := st.ListOrganizationInvites(ctx, f.org.ID)
	if err != nil || len(orgAll) != 1 || orgAll[0].ID != orgOld.ID || !orgAll[0].ExpiresAt.Before(time.Now()) {
		t.Fatalf("org invites = %+v %v, want the lapsed one with its past expiry", orgAll, err)
	}
	orgNew, err := st.CreateOrganizationInvite(ctx, f.org.ID, "org-late@example.com", OrgRoleOwner, "otok-renewed-"+stamp, f.owner, fresh)
	if err != nil {
		t.Fatalf("org re-invite after expiry: %v", err)
	}
	if orgAll, _ := st.ListOrganizationInvites(ctx, f.org.ID); len(orgAll) != 1 || orgAll[0].ID != orgNew.ID {
		t.Fatalf("org invites after re-invite = %+v, want only %s", orgAll, orgNew.ID)
	}
	if _, err := st.CreateOrganizationInvite(ctx, f.org.ID, "org-late@example.com", OrgRoleMember, "otok-again-"+stamp, f.owner, fresh); !errors.Is(err, ErrConflict) {
		t.Fatalf("org re-invite while outstanding = %v, want ErrConflict", err)
	}
	orgLapsed, err := st.CreateOrganizationInvite(ctx, f.org.ID, "org-two@example.com", OrgRoleMember, "otok-two-"+stamp, f.owner, lapsed)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteOrganizationInvite(ctx, f.org.ID, orgLapsed.ID); err != nil {
		t.Fatalf("revoke a lapsed org invite: %v", err)
	}
}
