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
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// changingStore is a store whose environments change right after a call has
// read one, at the reads that after names. A change that comes while the call
// has the environment's turn waits for its end, as another replica's does.
type changingStore struct {
	EnvironmentStore
	reads   int
	after   map[int]func()
	turn    bool
	waiting []func()
}

func (s *changingStore) GetEnvironment(ctx context.Context, id string) (store.Environment, error) {
	e, err := s.EnvironmentStore.GetEnvironment(ctx, id)
	s.reads++
	if change := s.after[s.reads]; change != nil && s.turn {
		s.waiting = append(s.waiting, change)
	} else if change != nil {
		change()
	}
	return e, err
}

func (s *changingStore) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	s.turn = true
	err := s.EnvironmentStore.WithEnvironmentLock(ctx, id, fn)
	s.turn = false
	for _, change := range s.waiting {
		change()
	}
	s.waiting = nil
	return err
}

// placementFixture is one service and one Postgres database, and an
// environment for them whose settings can change while a call reads them.
type placementFixture struct {
	svc               *Service
	cl                client.Client
	dbs               *fakeDatabaseIndex
	rows              *fakeStore
	st                *changingStore
	service, database string
	e                 store.Environment
}

func newPlacementFixture(t *testing.T) *placementFixture {
	t.Helper()
	f := &placementFixture{rows: newFakeStore(), dbs: newDatabaseIndex(), service: ids.New(ids.Service), database: ids.New(ids.Postgres)}
	f.rows.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	f.st = &changingStore{EnvironmentStore: f.rows}
	f.svc, f.cl = newServiceWithClient(f.st, sampleApp(f.service))
	f.svc.Databases = f.dbs
	f.dbs.add(postgres.PostgresView{ID: f.database, OwnerID: "tea-a"})
	v, err := f.svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	f.e = f.rows.envs[ids.EnvironmentStorageID(v.ID)]
	return f
}

// changeAfterReads has another replica change the environment's IP rules right
// after the next call's reads of an environment that changes names.
func (f *placementFixture) changeAfterReads(t *testing.T, changes map[int][]core.IPAllowListEntry) {
	f.st.reads, f.st.after = 0, map[int]func(){}
	for read, rules := range changes {
		f.st.after[read] = func() {
			other := &Service{Base: f.svc.Base, Store: f.rows, Databases: f.dbs}
			if _, err := other.Update(ctxAs("user-b"), f.e.ID, EnvironmentPatch{IPAllowList: &rules}); err != nil {
				t.Error(err)
			}
		}
	}
}

// members is the inbound-IP layer each of the two carries that is in the
// environment.
func (f *placementFixture) members(t *testing.T) map[string][]string {
	t.Helper()
	layers := map[string][]string{}
	if f.rows.assign[f.e.ID][f.service] {
		layers["service"] = getApp(t, f.cl, f.service).Spec.EnvironmentIPAllowList
	}
	if f.dbs.dbs[f.database].EnvironmentID == f.e.ID {
		layers["database"] = f.dbs.envLayers[f.database]
	}
	return layers
}

// assertEnforced checks that the environment has n members, and that they
// enforce what it reads.
func (f *placementFixture) assertEnforced(t *testing.T, n int, when string) {
	t.Helper()
	members := f.members(t)
	if len(members) != n {
		t.Errorf("%s: %d members, want %d", when, len(members), n)
	}
	for member, got := range members {
		if want := core.EnvironmentLayerCIDRs(f.rows.envs[f.e.ID].IPAllowList); !slices.Equal(got, want) {
			t.Errorf("%s: the %s enforces %v, its environment reads %v", when, member, got, want)
		}
	}
}

// w34-routine/635: members that a failed request puts back in their environment
// enforce what it reads, also when its rules change at any read on the way.
func TestAMemberPutBackDuringAChangeEnforcesWhatItsEnvironmentReads(t *testing.T) {
	for read, reads := 1, 1; read <= reads; read++ {
		f := newPlacementFixture(t)
		group := ids.New(ids.EnvGroup)
		groups := &failingEnvGroupIndex{refuse: group}
		groups.groups = []envgroups.EnvGroupView{{ID: group, OwnerID: "tea-a", EnvironmentID: f.e.ID}}
		f.svc.EnvGroups = groups
		if _, err := f.svc.ChangeResources(ctxAs("user-a"), f.e.ID, []string{f.service, f.database}, true); err != nil {
			t.Fatal(err)
		}
		f.changeAfterReads(t, map[int][]core.IPAllowListEntry{read: officeOnly})
		if _, err := f.svc.ChangeResources(ctxAs("user-a"), f.e.ID, []string{f.service, f.database, group}, false); err == nil {
			t.Fatal("the removal succeeded, want the group to refuse it")
		}
		reads = f.st.reads
		f.assertEnforced(t, 2, fmt.Sprintf("rules changed at read %d", read))
	}
}

// Rules that change and change back while a member is being placed are found,
// though the environment then reads as it did when the call began.
func TestAMemberPlacedWhileRulesChangeAndChangeBackEnforcesThem(t *testing.T) {
	for back, reads := 2, 2; back <= reads; back++ {
		for read := 1; read < back; read++ {
			f := newPlacementFixture(t)
			f.changeAfterReads(t, map[int][]core.IPAllowListEntry{read: officeOnly, back: f.e.IPAllowList})
			if _, err := f.svc.ChangeResources(ctxAs("user-a"), f.e.ID, []string{f.service, f.database}, true); err != nil {
				t.Fatal(err)
			}
			reads = f.st.reads
			f.assertEnforced(t, 2, fmt.Sprintf("rules changed at read %d and back at read %d", read, back))
		}
	}
}

// A placement whose environment changed meanwhile, and whose turn to apply that
// does not come, says so in time, and an add is undone. The same request again
// leaves its members with what the environment reads.
func TestAPlacementThatWaitsTooLongForItsTurnCanBeSentAgain(t *testing.T) {
	const refusal = "conflict: other changes to the environment's access settings were being applied at the same time; send the same request again"
	for name, tc := range map[string]struct {
		place   func(*placementFixture) error
		members int
		after   int // of them left placed by the refusal
	}{
		"add": {func(f *placementFixture) error {
			_, err := f.svc.ChangeResources(ctxAs("user-a"), f.e.ID, []string{f.service, f.database}, true)
			return err
		}, 2, 0},
		"replace the services": {func(f *placementFixture) error {
			_, err := f.svc.SetServices(ctxAs("user-a"), f.e.ID, []string{f.service})
			return err
		}, 1, 1},
		"replace the databases": {func(f *placementFixture) error {
			_, err := f.svc.SetDatabases(ctxAs("user-a"), f.e.ID, []string{f.database})
			return err
		}, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				refused := 0
				for read, reads := 1, 1; read <= reads; read++ {
					f := newPlacementFixture(t)
					f.changeAfterReads(t, map[int][]core.IPAllowListEntry{read: officeOnly})
					f.st.EnvironmentStore = lockedStore{f.rows}
					when, began := fmt.Sprintf("rules changed at read %d", read), time.Now()
					err := tc.place(f)
					if took := time.Since(began); took > aclTurnWait {
						t.Errorf("answered after %s, want at most %s", took, aclTurnWait)
					}
					reads = f.st.reads
					f.st.EnvironmentStore = f.rows
					if err != nil {
						refused++
						var partial *core.CodedError
						if !errors.Is(err, core.ErrConflict) || !errors.As(err, &partial) && err.Error() != refusal {
							t.Errorf("%s: refused with %q, want %q", when, err, refusal)
						}
						if left := f.members(t); len(left) != tc.after {
							t.Errorf("%s: the refusal left %v placed, want %d", when, left, tc.after)
						}
						if err := tc.place(f); err != nil {
							t.Fatalf("the same request again: %v", err)
						}
					}
					f.assertEnforced(t, tc.members, when)
				}
				if refused == 0 {
					t.Error("no change of the rules made the placement wait for its turn")
				}
			})
		})
	}
}
