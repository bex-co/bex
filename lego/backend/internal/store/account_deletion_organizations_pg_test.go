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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// accountOrg is an org on a real Postgres with two workspaces: acme, its
// primary, and beta. People are named "alice"; id gives the subject, unique per
// run, and only its own rows are removed.
type accountOrg struct {
	t                  *testing.T
	ctx                context.Context
	st                 *PGStore
	stamp              string
	acme, beta, orgID  string
	acmeName, betaName string
}

func (o *accountOrg) id(name string) string { return name + "-" + o.stamp }

func (o *accountOrg) must(err error) {
	o.t.Helper()
	if err != nil {
		o.t.Fatal(err)
	}
}

func (o *accountOrg) exec(sql string, args ...any) {
	o.t.Helper()
	_, err := o.st.Pool.Exec(o.ctx, sql, args...)
	o.must(err)
}

// newAccountOrg gives the org's people their org roles and seats them in the
// two workspaces, each named "<person>:<role>".
func newAccountOrg(t *testing.T, org, acme, beta string) *accountOrg {
	t.Helper()
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	o := &accountOrg{t: t, ctx: ctx, st: st, stamp: uniqueMachineRun()}
	o.acmeName, o.betaName = o.id("acme"), o.id("beta")
	primary, err := st.CreateWorkspace(ctx, o.acmeName, PlanPro, o.id("founder"))
	o.must(err)
	_, created, _, err := st.UpgradeToOrganization(ctx, primary.ID, PlanScale, []string{o.id("founder")}, time.Now())
	o.must(err)
	secondary, err := st.CreateOrganizationWorkspace(ctx, created.ID, o.betaName, PrivacyInviteOnly, o.id("founder"))
	o.must(err)
	o.acme, o.beta, o.orgID = primary.ID, secondary.ID, created.ID
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM account_deletions WHERE subject LIKE '%-' || $1`, o.stamp)
		for _, id := range []string{o.acme, o.beta} {
			_ = st.DeleteTenant(context.Background(), id)
		}
	})
	o.exec(`DELETE FROM tenant_members WHERE subject = $1`, o.id("founder"))
	o.exec(`DELETE FROM organization_members WHERE subject = $1`, o.id("founder"))
	for _, person := range strings.Fields(org) {
		name, role, _ := strings.Cut(person, ":")
		o.exec(`INSERT INTO organization_members (organization_id, subject, role) VALUES ($1, $2, $3)`, o.orgID, o.id(name), role)
	}
	for workspace, people := range map[string]string{o.acme: acme, o.beta: beta} {
		for _, person := range strings.Fields(people) {
			name, role, _ := strings.Cut(person, ":")
			o.must(st.AddMember(ctx, o.id(name), workspace, role))
		}
	}
	return o
}

// plan is what deleting the person's account would do, as "<workspace>
// <action> [<reason>]" in the plan's order.
func (o *accountOrg) plan(name string) []string {
	o.t.Helper()
	rows, err := o.st.PreviewAccountDeletion(o.ctx, o.id(name), nil)
	o.must(err)
	return o.describe(rows)
}

func (o *accountOrg) describe(rows []AccountWorkspaceDisposition) []string {
	o.t.Helper()
	var out []string
	for _, row := range rows {
		known := map[string]string{o.acme: o.acmeName, o.beta: o.betaName}
		if known[row.ID] != row.Name {
			o.t.Errorf("row %+v is not one of %v", row, known)
		}
		if about := row.Reason == AccountBlockedOrganizationPrimary || row.Reason == AccountBlockedLastOrganizationOwner; about != (row.OrganizationID == o.orgID) || (row.Reason != "") != (row.Action == AccountWorkspaceBlocked) {
			o.t.Errorf("row %+v: a blocked row has a reason, and one about the org names it", row)
		}
		label := strings.TrimSuffix(row.Name, "-"+o.stamp) + " " + row.Action
		if row.Reason != "" {
			label += " " + row.Reason
		}
		out = append(out, label)
	}
	return out
}

// begin starts the person's account deletion.
func (o *accountOrg) begin(name string) error {
	_, err := o.st.BeginAccountDeletion(o.ctx, o.id(name), o.id(name)+"@example.com", nil)
	return err
}

// waits returns once a transaction waits on a lock, and fails the test if what
// was started finished without waiting. The result stays in done.
func (o *accountOrg) waits(what string, done chan error) {
	o.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		select {
		case err := <-done:
			o.t.Errorf("%s did not wait: %v", what, err)
			done <- err
			return
		default:
		}
		var waiting bool
		o.must(o.st.Pool.QueryRow(o.ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting))
		if waiting {
			return
		}
	}
	o.t.Errorf("%s neither finished nor waited", what)
}

// refused expects Begin to block on exactly these rows and to write no intent.
func (o *accountOrg) refused(name string, want ...string) {
	o.t.Helper()
	var blocked *AccountDeletionBlockedError
	if err := o.begin(name); !errors.As(err, &blocked) {
		o.t.Fatalf("%s's deletion = %v, want it blocked", name, err)
	}
	if got := o.describe(blocked.Workspaces); !slices.Equal(got, want) {
		o.t.Errorf("%s's deletion was blocked by %v, want %v", name, got, want)
	}
	if pending, err := o.st.AccountDeletionTombstoned(o.ctx, o.id(name)); err != nil || pending {
		o.t.Errorf("a blocked deletion wrote an intent (%v, %v)", pending, err)
	}
}

// An account deletion keeps an org other people still use, and keeps it an
// Owner. Preview and Begin give the same rows with the same reasons, and the
// step each reason asks for unblocks the deletion. An org that is the person's
// alone goes with the account, its other workspaces before its primary.
func TestAccountDeletionKeepsOrganizationsPG(t *testing.T) {
	const alone = AccountBlockedOrganizationPrimary
	for name, tc := range map[string]struct {
		org, acme, beta string
		blocked         []string // alice's plan when it is blocked
		handover        func(o *accountOrg)
		allowed         []string // alice's plan once it is not
	}{
		"an Owner alone in the primary, beta is used by others": {
			org: "alice:owner bob:member", acme: "alice:admin", beta: "alice:admin bob:admin",
			blocked: []string{"beta leave", "acme blocked " + alone},
			handover: func(o *accountOrg) {
				_, err := o.st.SetOrganizationMemberRole(o.ctx, o.orgID, o.id("bob"), OrgRoleOwner)
				o.must(err)
				_, err = o.st.JoinOrganizationWorkspace(o.ctx, o.acme, o.id("bob"), "admin")
				o.must(err)
			},
			allowed: []string{"beta leave", "acme leave"},
		},
		"a Member alone in the primary, whose Owner is in no workspace": {
			org: "alice:member bob:owner", acme: "alice:admin", beta: "alice:admin",
			blocked: []string{"beta delete", "acme blocked " + alone},
			handover: func(o *accountOrg) {
				_, err := o.st.JoinOrganizationWorkspace(o.ctx, o.acme, o.id("bob"), "admin")
				o.must(err)
			},
			allowed: []string{"beta delete", "acme leave"},
		},
		"the primary has other people and no other Admin": {
			org: "alice:owner bob:owner", acme: "alice:admin bob:developer",
			blocked:  []string{"acme blocked " + alone},
			handover: func(o *accountOrg) { o.must(o.st.UpdateMemberRole(o.ctx, o.acme, o.id("bob"), "admin")) },
			allowed:  []string{"acme leave"},
		},
		"the last Owner, the primary has another Admin": {
			org: "alice:owner bob:member", acme: "alice:admin bob:admin",
			blocked: []string{"acme blocked " + AccountBlockedLastOrganizationOwner},
			handover: func(o *accountOrg) {
				_, err := o.st.SetOrganizationMemberRole(o.ctx, o.orgID, o.id("bob"), OrgRoleOwner)
				o.must(err)
			},
			allowed: []string{"acme leave"},
		},
		"the last Owner is in none of its workspaces": {
			org: "alice:owner bob:member", acme: "bob:admin",
			blocked: []string{"acme blocked " + AccountBlockedLastOrganizationOwner},
			handover: func(o *accountOrg) {
				_, err := o.st.SetOrganizationMemberRole(o.ctx, o.orgID, o.id("bob"), OrgRoleOwner)
				o.must(err)
			},
		},
		"beta has no other Admin and the org is otherwise alice's": {
			org: "alice:owner bob:member", acme: "alice:admin", beta: "alice:admin bob:viewer",
			blocked:  []string{"beta blocked " + AccountBlockedLastAdmin, "acme blocked " + alone},
			handover: func(o *accountOrg) { o.must(o.st.RemoveMember(o.ctx, o.beta, o.id("bob"))) },
			allowed:  []string{"beta delete", "acme delete"},
		},
		"the whole org is alice's": {
			org: "alice:owner", acme: "alice:admin", beta: "alice:admin",
			allowed: []string{"beta delete", "acme delete"},
		},
		"one of two Owners": {
			org: "alice:owner bob:owner", acme: "alice:admin bob:admin", beta: "alice:admin",
			allowed: []string{"beta delete", "acme leave"},
		},
		"a Member of an org that has no Owner": {
			org: "alice:member bob:member", acme: "alice:admin bob:admin",
			allowed: []string{"acme leave"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := newAccountOrg(t, tc.org, tc.acme, tc.beta)
			if tc.blocked != nil {
				if got := o.plan("alice"); !slices.Equal(got, tc.blocked) {
					t.Errorf("preview = %v, want %v", got, tc.blocked)
				}
				o.refused("alice", slices.DeleteFunc(slices.Clone(tc.blocked), func(row string) bool { return !strings.Contains(row, "blocked") })...)
				tc.handover(o)
			}
			if got := o.plan("alice"); !slices.Equal(got, tc.allowed) {
				t.Errorf("preview once allowed = %v, want %v", got, tc.allowed)
			}
			o.must(o.begin("alice"))
			// Asked again, it answers the stored row.
			stored, err := o.st.BeginAccountDeletion(o.ctx, o.id("alice"), o.id("alice")+"@example.com", nil)
			o.must(err)
			if got := o.describe(stored.Workspaces); !slices.Equal(got, tc.allowed) {
				t.Errorf("stored plan = %v, want %v", got, tc.allowed)
			}
		})
	}
}

// The person who stays behind has to stay. Of two Owners, or two Admins, whose
// deletions start at once, one is accepted; the other neither starts theirs nor
// gives up the role until someone else holds it.
func TestAccountDeletionLeavesSomeoneWhoStaysPG(t *testing.T) {
	both := func(t *testing.T, o *accountOrg) (leaving, staying string) {
		t.Helper()
		names := []string{"alice", "bob"}
		results := make([]chan error, len(names))
		for i, name := range names {
			results[i] = make(chan error, 1)
			go func() { results[i] <- o.begin(name) }()
		}
		accepted := map[string]bool{}
		for i, name := range names {
			err := <-results[i]
			var blocked *AccountDeletionBlockedError
			if err != nil && !errors.As(err, &blocked) {
				t.Fatalf("%s's deletion: %v", name, err)
			}
			accepted[name] = err == nil
		}
		if accepted["alice"] == accepted["bob"] {
			t.Fatalf("accepted deletions = %v, want exactly one", accepted)
		}
		if accepted["alice"] {
			return "alice", "bob"
		}
		return "bob", "alice"
	}
	t.Run("Owners", func(t *testing.T) {
		o := newAccountOrg(t, "alice:owner bob:owner carol:member", "carol:admin alice:admin bob:admin", "")
		leaving, staying := both(t, o)
		if got, want := o.plan(staying), []string{"acme blocked " + AccountBlockedLastOrganizationOwner}; !slices.Equal(got, want) {
			t.Errorf("the staying Owner's preview = %v, want %v", got, want)
		}
		if _, err := o.st.SetOrganizationMemberRole(o.ctx, o.orgID, o.id(staying), OrgRoleMember); !errors.Is(err, ErrLastOwner) {
			t.Errorf("demoting the Owner who stays = %v, want ErrLastOwner", err)
		}
		if err := o.st.RemoveOrganizationMember(o.ctx, o.orgID, o.id(staying)); !errors.Is(err, ErrLastOwner) {
			t.Errorf("removing the Owner who stays = %v, want ErrLastOwner", err)
		}
		o.must(o.st.RemoveOrganizationMember(o.ctx, o.orgID, o.id(leaving)))
		_, err := o.st.SetOrganizationMemberRole(o.ctx, o.orgID, o.id("carol"), OrgRoleOwner)
		o.must(err)
		o.must(o.begin(staying))
	})
	// They share no workspace, so only the org's own lock puts one deletion after
	// the other.
	t.Run("Owners in different workspaces", func(t *testing.T) {
		o := newAccountOrg(t, "alice:owner bob:owner carol:member", "carol:admin alice:admin", "carol:admin bob:admin")
		alice := make(chan error, 1)
		o.must(pgx.BeginFunc(o.ctx, o.st.Pool, func(tx pgx.Tx) error {
			// Begin's own steps for bob: the org's lock, then the intent.
			if err := lockSubjectOrganizations(o.ctx, tx, o.id("bob")); err != nil {
				return err
			}
			go func() { alice <- o.begin("alice") }()
			o.waits("alice's deletion", alice)
			_, err := tx.Exec(o.ctx, `INSERT INTO account_deletions (subject, deleted_marker) VALUES ($1, 'deleted:own-test')`, o.id("bob"))
			return err
		}))
		var blocked *AccountDeletionBlockedError
		if err := <-alice; !errors.As(err, &blocked) {
			t.Fatalf("alice's deletion after bob's = %v, want it blocked", err)
		}
		if got, want := o.describe(blocked.Workspaces), []string{"acme blocked " + AccountBlockedLastOrganizationOwner}; !slices.Equal(got, want) {
			t.Errorf("alice's deletion was blocked by %v, want %v", got, want)
		}
	})
	t.Run("Admins", func(t *testing.T) {
		o := newAccountOrg(t, "carol:owner alice:member bob:member", "carol:admin", "alice:admin bob:admin")
		leaving, staying := both(t, o)
		if err := o.st.RemoveMember(o.ctx, o.beta, o.id(staying)); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("removing the Admin who stays = %v, want ErrLastAdmin", err)
		}
		if err := o.st.UpdateMemberRole(o.ctx, o.beta, o.id(staying), "viewer"); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("demoting the Admin who stays = %v, want ErrLastAdmin", err)
		}
		// So the accepted deletion always finds the Admin its plan counted on.
		o.must(o.st.RemoveAccountMember(o.ctx, o.beta, o.id(leaving)))
		if got, want := o.plan(staying), []string{"beta delete"}; !slices.Equal(got, want) {
			t.Errorf("the last person's preview = %v, want %v", got, want)
		}
	})
}

// A workspace that goes with an accepted account deletion seats no one, and an
// org that ends with one takes no one in, from the moment the deletion is
// accepted: whoever joins either blocks the deletion or is refused.
func TestAccountDeletionSeatsNoOneInItsWorkspacesPG(t *testing.T) {
	invite := func(o *accountOrg, workspace string) (InviteRef, string) {
		email := o.id("dave") + "@example.com"
		_, err := o.st.CreateInvite(o.ctx, workspace, email, "admin", o.id("token"), o.id("alice"), time.Now().Add(time.Hour))
		o.must(err)
		return InviteRef{Token: o.id("token")}, email
	}
	t.Run("every way in", func(t *testing.T) {
		o := newAccountOrg(t, "alice:owner", "alice:admin", "alice:admin")
		ref, email := invite(o, o.beta)
		orgInvite, err := o.st.CreateOrganizationInvite(o.ctx, o.orgID, o.id("erin")+"@example.com", OrgRoleOwner, o.id("org-token"), o.id("alice"), time.Now().Add(time.Hour))
		o.must(err)
		solo, err := o.st.CreateWorkspace(o.ctx, o.id("solo"), PlanPro, o.id("frank"))
		o.must(err)
		o.must(o.begin("alice"))
		_, inviteErr := o.st.AcceptInvite(o.ctx, ref, o.id("dave"), email)
		_, joinErr := o.st.JoinOrganizationWorkspace(o.ctx, o.beta, o.id("dave"), "admin")
		_, _, orgErr := o.st.AcceptOrganizationInvite(o.ctx, InviteRef{ID: orgInvite.ID}, o.id("erin"), orgInvite.Email)
		_, _, attachErr := o.st.AttachWorkspaceToOrganization(o.ctx, solo.ID, o.orgID)
		for way, err := range map[string]error{
			"a workspace invite": inviteErr, "an org join": joinErr, "an org invite": orgErr, "a transfer into the org": attachErr,
			"a direct seat": o.st.AddMember(o.ctx, o.id("dave"), o.beta, "admin"),
			"a role change": o.st.UpdateMemberRole(o.ctx, o.beta, o.id("alice"), "viewer"),
		} {
			if !errors.Is(err, ErrNotFound) || way != "a role change" && !errors.Is(err, ErrWorkspaceDeleting) {
				t.Errorf("%s = %v, want the workspace reported as being deleted", way, err)
			}
		}
		// The stranger to the invite is still told only that it is not theirs.
		if _, err := o.st.AcceptInvite(o.ctx, ref, o.id("erin"), "erin@example.com"); !errors.Is(err, ErrInviteEmailMismatch) {
			t.Errorf("the invite for someone else = %v, want ErrInviteEmailMismatch", err)
		}
		if members, err := o.st.ListTenantMembers(o.ctx, o.beta); err != nil || len(members) != 1 || members[0].Role != "admin" {
			t.Errorf("beta's members = %+v (%v), want alice alone, an admin", members, err)
		}
		if members, err := o.st.ListOrganizationMembers(o.ctx, o.orgID); err != nil || len(members) != 1 {
			t.Errorf("the org's members = %+v (%v), want alice alone", members, err)
		}
	})
	t.Run("a workspace the account only leaves still seats people", func(t *testing.T) {
		o := newAccountOrg(t, "alice:member bob:owner", "bob:admin", "alice:admin bob:admin")
		ref, email := invite(o, o.beta)
		o.must(o.begin("alice"))
		_, err := o.st.AcceptInvite(o.ctx, ref, o.id("dave"), email)
		o.must(err)
	})
	// It waits only so long: a waiter holds a connection the holder may need.
	t.Run("a workspace that stays locked", func(t *testing.T) {
		wait := admissionLockWait
		admissionLockWait = 50 * time.Millisecond
		t.Cleanup(func() { admissionLockWait = wait })
		o := newAccountOrg(t, "alice:owner", "alice:admin", "alice:admin")
		ref, email := invite(o, o.beta)
		o.must(o.st.WithTenantAdvisoryLock(o.ctx, o.beta, func(context.Context) error {
			// Someone else's invite is refused without waiting.
			if _, err := o.st.AcceptInvite(o.ctx, ref, o.id("erin"), "erin@example.com"); !errors.Is(err, ErrInviteEmailMismatch) {
				t.Errorf("the invite for someone else = %v, want ErrInviteEmailMismatch", err)
			}
			ctx, cancel := context.WithTimeout(o.ctx, 10*time.Second)
			defer cancel()
			_, err := o.st.AcceptInvite(ctx, ref, o.id("dave"), email)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != WorkspaceBusyCode || !errors.Is(err, core.ErrUnavailable) {
				t.Errorf("the join = %v, want a 503 %s", err, WorkspaceBusyCode)
			}
			return nil
		}))
		_, err := o.st.AcceptInvite(o.ctx, ref, o.id("dave"), email)
		o.must(err)
	})
	// A join waits for a deletion that is being accepted, and then is refused.
	for way, join := range map[string]func(o *accountOrg, ref InviteRef, email string) error{
		"an invite": func(o *accountOrg, ref InviteRef, email string) error {
			_, err := o.st.AcceptInvite(o.ctx, ref, o.id("dave"), email)
			return err
		},
		"an org join": func(o *accountOrg, _ InviteRef, _ string) error {
			_, err := o.st.JoinOrganizationWorkspace(o.ctx, o.beta, o.id("dave"), "admin")
			return err
		},
	} {
		t.Run(way+" at the same moment", func(t *testing.T) {
			o := newAccountOrg(t, "alice:owner", "alice:admin", "alice:admin")
			ref, email := invite(o, o.beta)
			joined := make(chan error, 1)
			o.must(pgx.BeginFunc(o.ctx, o.st.Pool, func(tx pgx.Tx) error {
				// Begin's own steps: the workspace's lock, then the intent.
				if err := o.st.lockTenant(o.ctx, tx, o.beta); err != nil {
					return err
				}
				go func() { joined <- join(o, ref, email) }()
				o.waits("the join", joined)
				_, err := tx.Exec(o.ctx, `INSERT INTO account_deletions (subject, deleted_marker, workspace_plan)
					VALUES ($1, 'deleted:own-test', jsonb_build_array(jsonb_build_object('id', $2::text, 'name', 'beta', 'action', 'delete')))`, o.id("alice"), o.beta)
				return err
			}))
			if err := <-joined; !errors.Is(err, ErrWorkspaceDeleting) {
				t.Errorf("the join after the deletion was accepted = %v, want ErrWorkspaceDeleting", err)
			}
		})
	}
}
