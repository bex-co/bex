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
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// memberRace is one workspace on real Postgres and OpenFGA, the primary of an
// org, with an admin and one member, and what a test does to that member.
type memberRace struct {
	t             *testing.T
	ctx           context.Context
	st            *store.PGStore
	s             *Service
	roles         store.MembershipGranter
	checker       core.Checker
	ws            string
	admin, member string
}

func newMemberRace(t *testing.T) *memberRace {
	st, checker, roles := realRoleStores(t)
	run := ids.New(ids.Workspace)[4:]
	r := &memberRace{
		t: t, ctx: context.Background(), st: st, roles: roles, checker: checker, admin: "admin-" + run, member: "member-" + run,
		s: &Service{Base: &core.Base{Authz: checker}, Store: st, Granter: roles, Revoker: roles},
	}
	ws, err := st.CreateWorkspace(r.ctx, "race-"+run, store.PlanScale, r.admin)
	r.must(err)
	r.ws = ws.ID
	_, _, _, err = st.UpgradeToOrganization(r.ctx, r.ws, store.PlanScale, []string{r.admin}, time.Now())
	r.must(err)
	r.must(roles.GrantWorkspaceRole(r.ctx, r.ws, "user:"+r.admin, "admin"))
	return r
}

func (r *memberRace) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *memberRace) as(subject string) context.Context {
	return core.WithIdentity(r.ctx, core.Identity{Subject: subject, Method: core.MethodSession, Email: subject + "@example.com", EmailVerified: true})
}

// seat makes the person a member at role, which OpenFGA has too.
func (r *memberRace) seat(role string) {
	r.t.Helper()
	r.must(r.st.AddMember(r.ctx, r.member, r.ws, role))
	r.must(r.roles.GrantWorkspaceRole(r.ctx, r.ws, "user:"+r.member, role))
}

// invite is a pending invite for the person, as a Developer.
func (r *memberRace) invite() InviteRef {
	r.t.Helper()
	inv, err := r.st.CreateInvite(r.ctx, r.ws, r.member+"@example.com", "developer", "token-"+r.member, r.admin, time.Now().Add(time.Hour))
	r.must(err)
	// Accepting asks for a workspace of the person's own.
	r.must(r.roles.GrantWorkspaceRole(r.ctx, "default", "user:"+r.member, "viewer"))
	return InviteRef{ID: inv.ID}
}

func (r *memberRace) changeRole(s *Service, role string) error {
	_, err := s.ChangeRole(r.as(r.admin), r.ws, r.member, role)
	return err
}

func (r *memberRace) accept(s *Service, ref InviteRef) error {
	_, err := s.AcceptInvite(r.as(r.member), ref)
	return err
}

func (r *memberRace) remove(s *Service) error { return s.Remove(r.as(r.admin), r.ws, r.member) }

func (r *memberRace) deleteAccount(s *Service) error {
	return AccountOffboarder{Store: r.st, Revoker: r.roles, Sessions: s.Sessions}.Remove(r.ctx, r.ws, r.member)
}

// settled fails the test unless OpenFGA holds exactly the role of the person's
// row, want, or none when want is "" and the row is gone, with nothing queued.
func (r *memberRace) settled(want string) {
	r.t.Helper()
	row, err := r.st.GetTenantMember(r.ctx, r.ws, r.member)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		r.t.Fatal(err)
	}
	if row.Role != want {
		r.t.Errorf("the membership's role is %q, want %q", row.Role, want)
	}
	var held, wantHeld []string
	for _, role := range Roles {
		ok, err := r.checker.(core.FreshChecker).CheckFresh(r.ctx, "user:"+r.member, role, core.WorkspaceObject(r.ws))
		r.must(err)
		if ok {
			held = append(held, role)
		}
	}
	if want != "" {
		wantHeld = []string{want}
	}
	if !slices.Equal(held, wantHeld) {
		r.t.Errorf("OpenFGA holds %v for the person, want %v", held, wantHeld)
	}
	if pending, err := r.st.HasPendingRoleReconciliation(r.ctx, r.ws, r.member); err != nil || pending {
		r.t.Errorf("a role is still queued: %v (%v)", pending, err)
	}
}

// meanwhile returns a hook that starts second the first time it runs, and
// returns once second waits for a lock or is through, and a func that waits for
// second to end.
func (r *memberRace) meanwhile(second func() error) (hook func(), wait func() error) {
	var once sync.Once
	ended := make(chan error, 1)
	return func() {
			once.Do(func() {
				done := make(chan struct{})
				go func() {
					ended <- second()
					close(done)
				}()
				waitForLockWaiter(r.t, r.st, done)
			})
		}, func() error {
			select {
			case err := <-ended:
				return err
			case <-time.After(10 * time.Second):
				return errors.New("it never started, or never ended")
			}
		}
}

// grantHook runs onGrant before each role tuple it writes.
type grantHook struct {
	RoleGranter
	onGrant func(context.Context)
}

func (g grantHook) GrantWorkspaceRole(ctx context.Context, tenantID, subject, relation string) error {
	g.onGrant(ctx)
	return g.RoleGranter.GrantWorkspaceRole(ctx, tenantID, subject, relation)
}

// endHook runs as the turns of a member are ended.
type endHook func()

func (h endHook) EndMemberTurns(context.Context, string, []string) error {
	h()
	return nil
}

// lockHook runs beforeLock before a caller takes the workspace's lock.
type lockHook struct {
	*store.PGStore
	beforeLock func()
}

func (l lockHook) WithMembershipLock(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	l.beforeLock()
	return l.PGStore.WithMembershipLock(ctx, tenantID, fn)
}

// roleWriters are the paths that write a person's role to OpenFGA, each once it
// is ready to run as a Developer's.
var roleWriters = map[string]func(r *memberRace) func(*Service) error{
	"the repair": func(r *memberRace) func(*Service) error {
		r.seat("viewer")
		revoker := &revokeFailer{RoleRevoker: r.roles}
		revoker.set("user:" + r.member)
		refused := *r.s
		refused.Revoker = revoker
		if err := r.changeRole(&refused, "developer"); err == nil {
			r.t.Fatal("the injected failure left nothing to repair")
		}
		dueNow(r.t, r.st, r.ws)
		return func(s *Service) error { return s.reconcilePendingRoles(r.ctx, 500) }
	},
	"a role change": func(r *memberRace) func(*Service) error {
		r.seat("viewer")
		return func(s *Service) error { return r.changeRole(s, "developer") }
	},
	"the same role again": func(r *memberRace) func(*Service) error {
		r.must(r.st.AddMember(r.ctx, r.member, r.ws, "developer"))
		return func(s *Service) error { return r.changeRole(s, "developer") }
	},
	"an accepted invite": func(r *memberRace) func(*Service) error {
		ref := r.invite()
		return func(s *Service) error { return r.accept(s, ref) }
	},
	"an org join": func(r *memberRace) func(*Service) error {
		_, err := r.st.Pool.Exec(r.ctx, `INSERT INTO organization_members (organization_id, subject, role)
			SELECT organization_id, $2, 'member' FROM tenants WHERE id = $1`, r.ws, r.member)
		r.must(err)
		return func(s *Service) error {
			_, err := s.join(r.as(r.member), r.ws, "developer", core.AuditVerbJoinWorkspace, func(store.Tenant, string) bool { return true })
			return err
		}
	},
}

// laterChanges are the changes that meet one of roleWriters, each with the role
// it leaves the person.
var laterChanges = map[string]struct {
	run  func(*memberRace, *Service) error
	want string
}{
	"a role change":       {func(r *memberRace, s *Service) error { return r.changeRole(s, "contributor") }, "contributor"},
	"a removal":           {(*memberRace).remove, ""},
	"an account deletion": {(*memberRace).deleteAccount, ""},
}

// Whatever changes a member while another call writes their role to OpenFGA
// waits for it, and what OpenFGA holds in the end is the later one's.
func TestAChangeToAMemberWaitsForTheOneBeforeIt(t *testing.T) {
	for first, ready := range roleWriters {
		for second, tc := range laterChanges {
			t.Run(second+" during "+first, func(t *testing.T) {
				r := newMemberRace(t)
				run := ready(r)
				hook, wait := r.meanwhile(func() error { return tc.run(r, r.s) })
				s := *r.s
				s.Granter = grantHook{r.roles, func(ctx context.Context) {
					if _, limited := ctx.Deadline(); !limited {
						t.Error("the lock is held over OpenFGA without a time limit")
					}
					hook()
				}}
				r.must(run(&s))
				if err := wait(); err != nil {
					t.Fatalf("%s: %v", second, err)
				}
				r.settled(tc.want)
			})
		}
	}
}

// An invite or an org join commits before it can take the lock, so a change may
// run whole in between, and is not undone.
func TestAJoinGrantsWhatIsLeftOfTheMembership(t *testing.T) {
	for _, first := range []string{"an accepted invite", "an org join"} {
		for second, tc := range laterChanges {
			t.Run(second+" inside "+first, func(t *testing.T) {
				r := newMemberRace(t)
				run := roleWriters[first](r)
				s := *r.s
				ran := false
				s.Store = lockHook{r.st, func() {
					ran = true
					r.must(tc.run(r, r.s))
				}}
				r.must(run(&s))
				if !ran {
					t.Fatal("the join never took the lock")
				}
				r.settled(tc.want)
			})
		}
	}
}

// An exit is one step for everyone else: a change that arrives after its revoke
// finds no membership, and an invite accepted then seats the person anew.
func TestAChangeDuringAnExitGivesNothingBack(t *testing.T) {
	for first, exit := range map[string]func(*memberRace, *Service) error{
		"a removal":           (*memberRace).remove,
		"a leave":             func(r *memberRace, s *Service) error { return s.LeaveWorkspace(r.as(r.member), r.ws) },
		"an account deletion": (*memberRace).deleteAccount,
	} {
		for second, tc := range map[string]struct {
			run     func(*memberRace, InviteRef) error
			refused error
			want    string
		}{
			"a role change":       {func(r *memberRace, _ InviteRef) error { return r.changeRole(r.s, "contributor") }, core.ErrNotFound, ""},
			"the same role again": {func(r *memberRace, _ InviteRef) error { return r.changeRole(r.s, "admin") }, nil, ""},
			"an accepted invite":  {func(r *memberRace, ref InviteRef) error { return r.accept(r.s, ref) }, nil, "developer"},
		} {
			t.Run(second+" during "+first, func(t *testing.T) {
				r := newMemberRace(t)
				r.seat("admin")
				ref := r.invite()
				hook, wait := r.meanwhile(func() error { return tc.run(r, ref) })
				s := *r.s
				s.Sessions = endHook(hook)
				r.must(exit(r, &s))
				if err := wait(); !errors.Is(err, tc.refused) {
					t.Fatalf("%s: %v, want %v", second, err, tc.refused)
				}
				r.settled(tc.want)
			})
		}
	}
}

// waitForLockWaiter returns once a session of this database waits for an
// advisory lock, or done is closed.
func waitForLockWaiter(t *testing.T, st *store.PGStore, done <-chan struct{}) {
	deadline := time.After(10 * time.Second)
	for {
		var waiting bool
		if err := st.Pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND NOT granted
			  AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Error(err)
			return
		}
		if waiting {
			return
		}
		select {
		case <-done:
			return
		case <-deadline:
			t.Error("the second call neither waited for the repair nor ended")
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}
