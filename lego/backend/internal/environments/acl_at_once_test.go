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

package environments

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// atOnceStore is one replica's store in a test of updates at once.
type atOnceStore struct {
	EnvironmentStore
	beforeWrite func() // each access-settings write runs it first
	afterWrite  func() // and this once it is saved
	refused     func() // runs when another replica holds the environment's lock
}

func (s *atOnceStore) UpdateEnvironmentACL(ctx context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	if s.beforeWrite != nil {
		s.beforeWrite()
	}
	before, after, err = s.EnvironmentStore.UpdateEnvironmentACL(ctx, id, patch)
	if s.afterWrite != nil {
		s.afterWrite()
	}
	return before, after, err
}

func (s *atOnceStore) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	err := s.EnvironmentStore.WithEnvironmentLock(ctx, id, fn)
	if errors.Is(err, store.ErrEnvironmentLocked) && s.refused != nil {
		s.refused()
	}
	return err
}

// within fails the test when done does not close soon: a test of calls that
// wait for each other must not hang the suite.
func within(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Errorf("%s did not happen", what)
	}
}

// aclSettings is each access setting, as an update names it alone.
func aclSettings() map[string]EnvironmentPatch {
	protected, isolated, office := ProtectedStatusProtected, true, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
	return map[string]EnvironmentPatch{
		"protection": {ProtectedStatus: &protected},
		"isolation":  {NetworkIsolationEnabled: &isolated},
		"IP rules":   {IPAllowList: &office},
	}
}

// w34-routine/632: two updates that each change another setting of one
// environment, from the same read and on two replicas, are both saved. Each
// answers both, and a member service enforces both, although the call that
// saved first applies last.
func TestUpdatesAtOnceOfOneEnvironmentKeepEachOthersSettingsPG(t *testing.T) {
	pg, workspaceID, stamp := resourcesWorkspace(t)
	ctx := context.Background()
	project, err := pg.CreateProject(ctx, workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	for firstName, first := range aclSettings() {
		for secondName, second := range aclSettings() {
			if firstName == secondName {
				continue
			}
			t.Run(firstName+", then "+secondName, func(t *testing.T) {
				env, err := pg.CreateEnvironment(ctx, project.ID, workspaceID, firstName+" "+secondName)
				if err != nil {
					t.Fatal(err)
				}
				app, err := pg.CreateApp(ctx, store.App{TenantID: workspaceID, Name: "web-" + ids.New(ids.Service)[4:], Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
				if err != nil {
					t.Fatal(err)
				}
				bothRead, firstSaved, secondDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var reads atomic.Int32
				read := func() {
					if reads.Add(1) == 2 {
						close(bothRead)
					}
					within(t, "the other call's read", bothRead)
				}
				one := &atOnceStore{EnvironmentStore: pg, beforeWrite: read, afterWrite: func() {
					close(firstSaved)
					within(t, "the second call's end", secondDone)
				}}
				two := &atOnceStore{EnvironmentStore: pg, beforeWrite: func() {
					read()
					within(t, "the first call's save", firstSaved)
				}}
				replica, cl := newServiceWithClient(one, sampleApp(app.ID))
				other := &Service{Base: replica.Base, Store: two}
				id := ids.EnvironmentPublicID(env.ID)
				if _, err := replica.SetServices(ctxAs("user-a"), id, []string{app.ID}); err != nil {
					t.Fatal(err)
				}

				var answers [2]EnvironmentView
				var errs [2]error
				var wg sync.WaitGroup
				wg.Go(func() { answers[0], errs[0] = replica.Update(ctxAs("user-a"), id, first) })
				wg.Go(func() {
					defer close(secondDone)
					answers[1], errs[1] = other.Update(ctxAs("user-a"), id, second)
				})
				wg.Wait()
				if err := errors.Join(errs[:]...); err != nil {
					t.Fatal(err)
				}

				want := second.acl().Apply(first.acl().Apply(env))
				row, err := pg.GetEnvironment(ctx, env.ID)
				if err != nil {
					t.Fatal(err)
				}
				for what, got := range map[string]EnvironmentView{"the row": newView(row), "the first answer": answers[0], "the second answer": answers[1]} {
					if got.ProtectedStatus != want.ProtectedStatus || got.NetworkIsolationEnabled != want.NetworkIsolationEnabled || !slices.Equal(got.IPAllowList, want.IPAllowList) {
						t.Errorf("%s = %s, isolated %v, %v; want %s, isolated %v, %v", what,
							got.ProtectedStatus, got.NetworkIsolationEnabled, got.IPAllowList,
							want.ProtectedStatus, want.NetworkIsolationEnabled, want.IPAllowList)
					}
				}
				assertEnforces(t, cl, app.ID, want)
			})
		}
	}
}

// assertEnforces checks that a member service carries e's network isolation and
// IP rules.
func assertEnforces(t *testing.T, cl client.Client, service string, e store.Environment) {
	t.Helper()
	member := getApp(t, cl, service)
	if got, want := member.Labels[core.LabelNetworkIsolation], core.WithNetworkIsolation(e.ID, e.NetworkIsolationEnabled); got != want {
		t.Errorf("the service's isolation = %q, want %q", got, want)
	}
	if got, want := member.Spec.EnvironmentIPAllowList, core.EnvironmentLayerCIDRs(e.IPAllowList); !slices.Equal(got, want) {
		t.Errorf("the service enforces %v, want %v", got, want)
	}
}

// A call that is applying older settings to a member when another replica saves
// newer ones does not put the older ones back: the other waits for it, and holds
// no lock while it does.
func TestSettingsAreAppliedInTurnAcrossReplicasPG(t *testing.T) {
	pg, workspaceID, stamp := resourcesWorkspace(t)
	ctx := context.Background()
	project, err := pg.CreateProject(ctx, workspaceID, "stack-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	env, err := pg.CreateEnvironment(ctx, project.ID, workspaceID, "production")
	if err != nil {
		t.Fatal(err)
	}
	app, err := pg.CreateApp(ctx, store.App{TenantID: workspaceID, Name: "web-" + stamp, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.EnvironmentPublicID(env.ID)
	applying, overtaken := make(chan struct{}), make(chan struct{})
	overtake := sync.OnceFunc(func() { close(overtaken) })
	replica, cl := newServiceWithClient(pg, sampleApp(app.ID))
	if _, err := replica.SetServices(ctxAs("user-a"), id, []string{app.ID}); err != nil {
		t.Fatal(err)
	}
	slow := sync.OnceFunc(func() {
		close(applying)
		within(t, "the other call's wait or end", overtaken)
	})
	slowClient := interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			slow()
			return cl.Patch(ctx, obj, patch, opts...)
		},
	})
	older, newer := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}, []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}
	first := &Service{Base: &core.Base{Authz: allowChecker{}, Client: slowClient, Namespace: "default"}, Store: pg}
	second := &Service{Base: replica.Base, Store: &atOnceStore{EnvironmentStore: pg, refused: overtake}}

	var errs [2]error
	var wg sync.WaitGroup
	wg.Go(func() { _, errs[0] = first.Update(ctxAs("user-a"), id, EnvironmentPatch{IPAllowList: &older}) })
	wg.Go(func() {
		defer overtake()
		within(t, "the first call's work on the member", applying)
		_, errs[1] = second.Update(ctxAs("user-a"), id, EnvironmentPatch{IPAllowList: &newer})
	})
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		t.Fatal(err)
	}
	env.IPAllowList = newer
	assertEnforces(t, cl, app.ID, env)
}

// environmentWithMembers is an environment of one service and one Postgres
// database, on a fake store.
func environmentWithMembers(t *testing.T, wrap func(*fakeStore) EnvironmentStore) (*Service, client.Client, *fakeDatabaseIndex, *fakeStore, string) {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(wrap(st), sampleApp("web"))
	dbs := newDatabaseIndex()
	svc.Databases = dbs
	e, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	dbs.add(postgres.PostgresView{ID: "dpg-1", OwnerID: "tea-a", EnvironmentID: e.ID})
	return svc, cl, dbs, st, e.ID
}

// A save whose settings did not reach every member says so, records what it
// saved, and the same request sent again applies them and records nothing more.
func TestTheSameUpdateAppliesSettingsThatWereOnlySaved(t *testing.T) {
	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
	want := core.EnvironmentLayerCIDRs(office)
	for name, tc := range map[string]struct {
		breakIt func(*Service, *atOnceStore) (repair func())
		refusal string
	}{
		"a member that could not be written": {
			func(svc *Service, _ *atOnceStore) func() {
				dbs := svc.Databases.(*fakeDatabaseIndex)
				svc.Databases = failingDatabaseIndex{fakeDatabaseIndex: dbs, layerErr: errors.New("api server unavailable")}
				return func() { svc.Databases = dbs }
			}, "api server unavailable",
		},
		"another replica that applies for longer than the wait": {
			func(_ *Service, st *atOnceStore) func() {
				free := st.EnvironmentStore
				st.EnvironmentStore = lockedStore{free}
				return func() { st.EnvironmentStore = free }
			}, "conflict: the environment's access settings were saved, but are not applied to all of its services yet, because other changes to them were being applied at the same time; send the same request again",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var st *atOnceStore
				svc, cl, dbs, rows, id := environmentWithMembers(t, func(f *fakeStore) EnvironmentStore {
					st = &atOnceStore{EnvironmentStore: f}
					return st
				})
				sink := &noopAuditSink{}
				svc.Audit = sink
				saves := func() (n int) {
					for _, ev := range sink.allowed() {
						if ev.Verb == core.AuditVerbSetEnvironmentIPAllowList {
							n++
						}
					}
					return n
				}
				repair := tc.breakIt(svc, st)
				began := time.Now()
				if _, err := svc.Update(ctxAs("user-a"), id, EnvironmentPatch{IPAllowList: &office}); err == nil || err.Error() != tc.refusal {
					t.Fatalf("the first call = %v, want %q", err, tc.refusal)
				}
				if took := time.Since(began); took > aclTurnWait {
					t.Errorf("refused after %s, want at most %s", took, aclTurnWait)
				}
				if got := rows.envs[ids.EnvironmentStorageID(id)].IPAllowList; !slices.Equal(got, office) || saves() != 1 {
					t.Fatalf("saved %v with %d audit rows, want %v with one", got, saves(), office)
				}
				recorded := len(sink.allowed())
				repair()
				if _, err := svc.Update(ctxAs("user-a"), id, EnvironmentPatch{IPAllowList: &office}); err != nil {
					t.Fatalf("the same call again: %v", err)
				}
				if got := getApp(t, cl, "web").Spec.EnvironmentIPAllowList; !slices.Equal(got, want) {
					t.Errorf("the service enforces %v, want %v", got, want)
				}
				if got := dbs.envLayers["dpg-1"]; !slices.Equal(got, want) {
					t.Errorf("the database enforces %v, want %v", got, want)
				}
				if got := len(sink.allowed()); got != recorded {
					t.Errorf("the second call recorded %d rows, want none", got-recorded)
				}
			})
		})
	}
}

// lockedStore is a store whose environments another replica never lets go.
type lockedStore struct{ EnvironmentStore }

func (lockedStore) WithEnvironmentLock(context.Context, string, func(context.Context) error) error {
	return store.ErrEnvironmentLocked
}

// The wait for the workspace's network isolation is part of the one wait a call
// has, which must fit in a GraphQL document's time.
func TestAnIsolationChangeWaitsNoLongerThanAnother(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _, _, _, id := environmentWithMembers(t, func(f *fakeStore) EnvironmentStore { return lockedStore{f} })
		svc.EnforceIsolation = func(context.Context, string) error {
			time.Sleep(store.IsolationTurnWait)
			return nil
		}
		on, began := true, time.Now()
		if _, err := svc.Update(ctxAs("user-a"), id, EnvironmentPatch{NetworkIsolationEnabled: &on}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("Update = %v, want a conflict", err)
		}
		if took := time.Since(began); took <= store.IsolationTurnWait || took > aclTurnWait {
			t.Errorf("answered after %s, want more than %s and at most %s", took, store.IsolationTurnWait, aclTurnWait)
		}
	})
}

// An update takes the permission that the environment needs when it is written.
func TestAnUpdateIsJudgedOnTheEnvironmentItChanges(t *testing.T) {
	open, notIsolated, everyone := ProtectedStatusUnprotected, false, []core.IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}}
	patch := EnvironmentPatch{ProtectedStatus: &open, NetworkIsolationEnabled: &notIsolated, IPAllowList: &everyone}
	for setting, restrict := range aclSettings() {
		t.Run(setting, func(t *testing.T) {
			for _, admin := range []bool{false, true} {
				var st *atOnceStore
				svc, _, _, rows, id := environmentWithMembers(t, func(f *fakeStore) EnvironmentStore {
					st = &atOnceStore{EnvironmentStore: f}
					return st
				})
				svc.Authz = roleChecker{map[string]bool{core.RelCanView: true, core.RelCanCreate: true, core.RelCanManage: admin}}
				var restricted store.Environment
				st.beforeWrite = sync.OnceFunc(func() {
					var err error
					if _, restricted, err = rows.UpdateEnvironmentACL(t.Context(), ids.EnvironmentStorageID(id), restrict.acl()); err != nil {
						t.Error(err)
					}
				})
				_, err := svc.Update(ctxAs("user-a"), id, patch)
				got := rows.envs[restricted.ID]
				if !admin {
					if !errors.Is(err, core.ErrForbidden) || !got.ACLBearing() {
						t.Errorf("a developer's update = %v and left %+v, want a refusal and the restriction kept", err, got)
					}
				} else if err != nil || got.ACLBearing() {
					t.Errorf("an admin's update = %v and left %+v, want it saved", err, got)
				}
			}
		})
	}
}
