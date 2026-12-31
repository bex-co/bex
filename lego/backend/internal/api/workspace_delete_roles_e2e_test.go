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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// deleteRace is one workspace on REAL Postgres and REAL OpenFGA, with an admin
// and one member, and a delete of it that can start while another call runs.
type deleteRace struct {
	t             *testing.T
	ctx           context.Context
	st            *store.PGStore
	fga           *hookedGranter
	keys          *hookedKeyStore
	binder        *hookedBinder
	fault         *teardownFault
	srv           *Server
	mux           http.Handler
	ws            store.Tenant
	admin, member string
	ended         chan error
}

// hookedGranter is OpenFGA with a hook before each role it is given.
type hookedGranter struct {
	store.MembershipGranter
	core.Checker
	core.FreshChecker
	onGrant func()
}

func (g *hookedGranter) GrantWorkspaceRole(ctx context.Context, tenantID, subject, relation string) error {
	if g.onGrant != nil {
		g.onGrant()
	}
	return g.MembershipGranter.GrantWorkspaceRole(ctx, tenantID, subject, relation)
}

func (g *hookedGranter) GrantWorkspaceAdmin(ctx context.Context, tenantID, subject string) error {
	return g.GrantWorkspaceRole(ctx, tenantID, subject, "admin")
}

// hookedKeyStore is the key registry with a hook before a key is created.
type hookedKeyStore struct {
	*creatorKeys
	onCreate func()
}

func (k *hookedKeyStore) Create(ctx context.Context, name, createdBy string, at core.SignIn) (apikeys.APIKey, error) {
	if k.onCreate != nil {
		k.onCreate()
	}
	return k.creatorKeys.Create(ctx, name, createdBy, at)
}

// hookedBinder is the workspace's lock with a hook before a mint takes it.
type hookedBinder struct {
	*tenancy.Service
	beforeLock func()
}

func (b *hookedBinder) WithTenantAdvisoryLock(ctx context.Context, tenantID string, fn func(context.Context) error) error {
	if b.beforeLock != nil {
		b.beforeLock()
	}
	return b.Service.WithTenantAdvisoryLock(ctx, tenantID, fn)
}

func newDeleteRace(t *testing.T) *deleteRace {
	dbURI, fgaURL := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dbURI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	run := uniqueRunSuffix()
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	r := &deleteRace{
		t: t, ctx: context.Background(), st: store.NewPGStore(pool),
		fga:   &hookedGranter{MembershipGranter: checker.(store.MembershipGranter), Checker: checker, FreshChecker: checker.(core.FreshChecker)},
		keys:  &hookedKeyStore{creatorKeys: &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}},
		fault: &teardownFault{failing: map[string]bool{}},
		admin: "admin-" + run, member: "member-" + run, ended: make(chan error, 1),
	}
	r.binder = &hookedBinder{Service: tenancy.NewTenantService(r.st, r.fga)}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: checker, Workspace: r.binder.Service, KeyCreators: r.keys}
	r.srv = NewServer(base, Deps{
		Store: r.st, WorkspaceStore: r.st, MembersStore: r.st, EventStore: r.st, SSHKeysStore: r.st,
		WorkspaceGranter: checker.(workspaces.WorkspaceGranter), WorkspaceRevoker: r.fga,
		MembersGranter: r.fga, MembersRevoker: r.fga,
		APIKeys: r.keys, KeyBinder: r.binder, Secrets: newMemSecretStore(),
		WorkspacePreCascadePurgers: []workspaces.WorkspacePurger{r.fault},
	})
	r.mux = r.srv.restHandler()
	r.ws, err = r.st.CreateWorkspace(r.ctx, "race-"+run, store.PlanPro, r.admin)
	r.must(err)
	r.grant(r.admin, "admin")
	return r
}

func (r *deleteRace) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

// grant writes a role to OpenFGA alone, past the hooks.
func (r *deleteRace) grant(subject, role string) {
	r.t.Helper()
	r.must(r.fga.MembershipGranter.GrantWorkspaceRole(r.ctx, r.ws.ID, "user:"+subject, role))
}

// seat makes the member one at role, which OpenFGA has too.
func (r *deleteRace) seat(role string) {
	r.t.Helper()
	r.must(r.st.AddMember(r.ctx, r.member, r.ws.ID, role))
	r.grant(r.member, role)
}

func (r *deleteRace) asAdmin() context.Context {
	return core.WithIdentity(r.ctx, core.Identity{Subject: r.admin, Method: core.MethodSession, Human: true})
}

func (r *deleteRace) deleteWorkspace() error {
	return r.srv.Workspaces.Delete(r.asAdmin(), r.ws.ID, workspaces.DeleteConfirmation(r.ws.Label()))
}

// startDelete returns a hook that starts the delete the first time it runs, and
// returns once the delete waits for a lock or is through.
func (r *deleteRace) startDelete() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			done := make(chan struct{})
			go func() {
				r.ended <- r.deleteWorkspace()
				close(done)
			}()
			for deadline := time.After(10 * time.Second); ; {
				var waiting bool
				if err := r.st.Pool.QueryRow(r.ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks
					WHERE locktype = 'advisory' AND NOT granted
					  AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
					r.t.Error(err)
				}
				if waiting {
					return
				}
				select {
				case <-done:
					return
				case <-deadline:
					r.t.Error("the delete neither waited nor ended")
					return
				case <-time.After(5 * time.Millisecond):
				}
			}
		})
	}
}

// nobodyHasARole fails the test for each role that OpenFGA still has in the
// workspace, for a person or for a key that was ever minted.
func (r *deleteRace) nobodyHasARole(when string) {
	r.t.Helper()
	subjects := []string{r.admin, r.member}
	for n := range r.keys.n {
		subjects = append(subjects, fmt.Sprintf("key%d-%s", n+1, r.keys.run)) // creatorKeys.Create
	}
	for _, subject := range subjects {
		for _, tuple := range fgaWorkspaceTuples(r.t, os.Getenv("BEX_TEST_OPENFGA_URL"), os.Getenv("BEX_TEST_OPENFGA_TOKEN"), "user:"+subject) {
			if strings.HasSuffix(tuple, " "+core.WorkspaceObject(r.ws.ID)) {
				r.t.Errorf("%s: %s still holds %s", when, subject, tuple)
			}
		}
	}
}

func (r *deleteRace) mint(subject string) *httptest.ResponseRecorder {
	return e2eCall(r.mux, r.ctx, subject, http.MethodPost, "/v1/api-keys", `{"name":"k","ownerId":"`+r.ws.ID+`"}`)
}

// A delete leaves nobody a role in the workspace, neither while its teardown
// waits for a retry nor once the workspace is gone, whatever else was writing a
// role as it started and whatever the members' rows say.
func TestAWorkspaceDeleteLeavesNobodyARoleE2E(t *testing.T) {
	for name, run := range map[string]func(*deleteRace){
		"a role change": func(r *deleteRace) {
			r.seat("viewer")
			r.fga.onGrant = r.startDelete()
			_, err := r.srv.Members.ChangeRole(r.asAdmin(), r.ws.ID, r.member, "developer")
			r.must(err)
		},
		"roles the row does not name": func(r *deleteRace) {
			r.seat("viewer")
			for _, role := range members.Roles {
				r.grant(r.member, role)
			}
			r.startDelete()()
		},
		"a key being minted": func(r *deleteRace) {
			r.seat("developer")
			r.keys.onCreate = r.startDelete()
			if rec := r.mint(r.member); rec.Code != http.StatusCreated {
				r.t.Errorf("the mint before the delete = %d %s, want 201", rec.Code, rec.Body)
			}
		},
		"a key minted after the delete started": func(r *deleteRace) {
			r.seat("developer")
			r.binder.beforeLock = r.startDelete()
			if rec := r.mint(r.member); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "being deleted") {
				r.t.Errorf("the mint in a workspace being deleted = %d %s, want a 403 that says so", rec.Code, rec.Body)
			}
		},
		"onboarding": func(r *deleteRace) {
			_, err := r.st.Pool.Exec(r.ctx, `UPDATE tenants SET owner_identity_id = $2 WHERE id = $1`, r.ws.ID, r.member)
			r.must(err)
			r.must(r.st.AddMember(r.ctx, r.member, r.ws.ID, "admin"))
			r.fga.onGrant = r.startDelete()
			got, err := r.binder.EnsureTenant(r.ctx, r.member, "")
			if err != nil || got != r.ws.ID {
				r.t.Errorf("the owner resolves to (%q, %v), want their workspace %s", got, err, r.ws.ID)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newDeleteRace(t)
			r.fault.set(r.ws.ID, true)
			run(r)
			select {
			case err := <-r.ended:
				if err == nil {
					t.Fatal("the delete reported success while its teardown failed")
				}
				var coded *core.CodedError
				if errors.As(err, &coded) {
					t.Fatalf("the delete never reached its teardown: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the delete never started, or never ended")
			}
			r.nobodyHasARole("half deleted")
			r.fault.set(r.ws.ID, false)
			r.must(r.deleteWorkspace())
			r.nobodyHasARole("deleted")
		})
	}
}
