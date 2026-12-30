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
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// grantHook runs onGrant before each role tuple it writes.
type grantHook struct {
	RoleGranter
	onGrant func()
}

func (g grantHook) GrantWorkspaceRole(ctx context.Context, tenantID, subject, relation string) error {
	g.onGrant()
	return g.RoleGranter.GrantWorkspaceRole(ctx, tenantID, subject, relation)
}

// The repair writes a role under the workspace's lock, on real Postgres and
// OpenFGA: a role change and a removal that arrive while it writes wait for it,
// and what OpenFGA holds in the end is theirs.
func TestARoleChangeAndARemovalWaitForTheRoleRepair(t *testing.T) {
	ctx := context.Background()
	st, checker, roles := realRoleStores(t)
	for _, tc := range []struct {
		name string
		then func(ctx context.Context, s *Service, workspaceID, subject string) error
		want []string
	}{
		{"a role change", func(ctx context.Context, s *Service, workspaceID, subject string) error {
			_, err := s.ChangeRole(ctx, workspaceID, subject, "contributor")
			return err
		}, []string{"contributor"}},
		{"a removal", func(ctx context.Context, s *Service, workspaceID, subject string) error {
			return s.Remove(ctx, workspaceID, subject)
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := ids.New(ids.Workspace)[4:]
			admin, member := "admin-"+run, "member-"+run
			ws, err := st.CreateWorkspace(ctx, "repair-"+run, store.PlanScale, admin)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.AddMember(ctx, member, ws.ID, "viewer"); err != nil {
				t.Fatal(err)
			}
			for subject, role := range map[string]string{admin: "admin", member: "viewer"} {
				if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+subject, role); err != nil {
					t.Fatal(err)
				}
			}
			revoker := &revokeFailer{RoleRevoker: roles}
			revoker.set("user:" + member)
			s := &Service{Base: &core.Base{Authz: checker}, Store: st, Granter: roles, Revoker: revoker}
			actor := core.WithIdentity(ctx, core.Identity{Subject: admin, Method: core.MethodSession})
			if _, err := s.ChangeRole(actor, ws.ID, member, "developer"); err == nil {
				t.Fatal("the injected failure left nothing to repair")
			}
			revoker.set("")
			dueNow(t, st, ws.ID)

			// The second call starts as the repair is about to write Developer, and
			// the repair goes on once that call waits for it or is through.
			second := make(chan error, 1)
			repairer := *s
			repairer.Granter = grantHook{roles, func() {
				done := make(chan struct{})
				go func() {
					second <- tc.then(actor, s, ws.ID, member)
					close(done)
				}()
				waitForLockWaiter(t, st, done)
			}}
			if err := repairer.reconcilePendingRoles(ctx, 500); err != nil {
				t.Fatal(err)
			}
			if err := <-second; err != nil {
				t.Fatalf("%s during the repair: %v", tc.name, err)
			}

			var held []string
			for _, role := range Roles {
				ok, err := checker.(core.FreshChecker).CheckFresh(ctx, "user:"+member, role, core.WorkspaceObject(ws.ID))
				if err != nil {
					t.Fatal(err)
				}
				if ok {
					held = append(held, role)
				}
			}
			if !slices.Equal(held, tc.want) {
				t.Errorf("OpenFGA holds %v for the member, want %v", held, tc.want)
			}
			if pending, err := st.HasPendingRoleReconciliation(ctx, ws.ID, member); err != nil || pending {
				t.Errorf("a role is still queued: %v (%v)", pending, err)
			}
		})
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
