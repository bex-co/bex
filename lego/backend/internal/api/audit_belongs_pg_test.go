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
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
)

// Who belongs to a workspace's log is read from its membership rows as they are
// at the refusal, on real Postgres: a member and the workspace's API key are
// named; a person whose invite waits, one who was removed, and another
// workspace's key are not.
func TestARefusalNamesTheWorkspacesPeopleOfTodayPG(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	suffix := ids.New(ids.Workspace)
	person := func(name string) core.Identity {
		return core.Identity{Subject: name + "-" + suffix, Method: core.MethodSession, Human: true}
	}
	key := func(name string) core.Identity {
		id := name + "-" + suffix
		return core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2}
	}
	admin, viewer, invited, removed, stranger := person("admin"), person("viewer"), person("invited"), person("removed"), person("stranger")
	ownKey, otherKey := key("own-key"), key("other-key")

	var workspaces []string
	for _, owner := range []core.Identity{admin, stranger} {
		ws, err := st.CreateWorkspace(ctx, "belongs-"+owner.Subject, store.PlanPro, owner.Subject)
		if err != nil {
			t.Fatal(err)
		}
		workspaces = append(workspaces, ws.ID)
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, ws.ID)
			_ = st.DeleteTenant(context.Background(), ws.ID)
		})
	}
	ws, elsewhere := workspaces[0], workspaces[1]
	for _, member := range []core.Identity{viewer, removed} {
		if err := st.AddMember(ctx, member.Subject, ws, "viewer"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.BindClient(ctx, ownKey.Subject, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.BindClient(ctx, otherKey.Subject, elsewhere); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateInvite(ctx, ws, "invited-"+suffix+"@example.com", "viewer", "token-"+suffix, admin.Subject, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	base := &core.Base{Authz: &fakeChecker{}, Audit: st, Workspace: tenancy.NewTenantService(st, nil)}
	refuse := func(id core.Identity) store.AuditRow {
		t.Helper()
		as := core.WithIdentity(core.WithRequestOrigin(ctx, core.RequestOrigin{
			Transport: core.TransportREST, SourceIP: "198.51.100.23", UserAgent: "Mozilla/5.0",
		}), id)
		if err := base.AuthorizeOnTargetAs(as, "apps.Suspend", core.RelCanOperate, core.WorkspaceObject(ws), "service:web"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s: %v, want ErrForbidden", id.Subject, err)
		}
		rows, err := st.ListAuditEvents(ctx, ws, store.AuditFilter{Limit: 1})
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: the log reads %+v, %v", id.Subject, rows, err)
		}
		return rows[0]
	}

	if row := refuse(removed); row.Caller != removed.Subject {
		t.Fatalf("while a member, the row names %q, want %q", row.Caller, removed.Subject)
	}
	if err := st.RemoveMember(ctx, ws, removed.Subject); err != nil {
		t.Fatal(err)
	}
	base.Workspace.(*tenancy.Service).InvalidateMembership(removed.Subject, ws)

	for _, tc := range []struct {
		name  string
		id    core.Identity
		named bool
	}{
		{"a member", viewer, true},
		{"the workspace's API key", ownKey, true},
		{"a person whose invite waits", invited, false},
		{"a person who was removed", removed, false},
		{"a person of another workspace", stranger, false},
		{"another workspace's API key", otherKey, false},
	} {
		row, want := refuse(tc.id), ""
		if tc.named {
			want = tc.id.Subject
		}
		if row.Caller != want || (row.SourceIP != "") != tc.named || (row.UserAgent != "") != tc.named {
			t.Errorf("%s: the row names %q at %q with %q, want %q", tc.name, row.Caller, row.SourceIP, row.UserAgent, want)
		}
		if row.Verb != "apps.Suspend" || row.Target != "service:web" || row.Outcome != string(core.AuditDenied) || row.CallerMethod != tc.id.Method || row.At.IsZero() {
			t.Errorf("%s: row = %+v, want what was refused, and when", tc.name, row)
		}
	}
}
