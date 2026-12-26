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
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// movingStore is a store where another call moves service, to each of path in
// turn ("" for none), just before a call looks back at it.
type movingStore struct {
	*fakeStore
	service string
	path    []string
	taken   map[string]bool // environments whose turn another call keeps
	deleted string          // an environment that is deleted as a call reads it
}

func (s *movingStore) GetEnvironment(ctx context.Context, id string) (store.Environment, error) {
	if id == s.deleted {
		if err := s.DeleteEnvironment(ctx, id); err != nil {
			return store.Environment{}, err
		}
	}
	return s.fakeStore.GetEnvironment(ctx, id)
}

func (s *movingStore) ServiceEnvironments(ctx context.Context, serviceIDs []string) (map[string]string, error) {
	if len(s.path) > 0 {
		s.mu.Lock()
		for _, services := range s.assign {
			delete(services, s.service)
		}
		if to := s.path[0]; to != "" {
			s.assign[to] = map[string]bool{s.service: true}
		}
		s.path = s.path[1:]
		s.mu.Unlock()
	}
	return s.fakeStore.ServiceEnvironments(ctx, serviceIDs)
}

func (s *movingStore) WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	if s.taken[id] {
		return store.ErrEnvironmentLocked
	}
	return s.fakeStore.WithEnvironmentLock(ctx, id, fn)
}

// movingFixture is a service in the first of three environments, and the store
// it moves in. The second is isolated and admits the office alone.
func movingFixture(t *testing.T) (svc *Service, st *movingStore, app func() (string, []string, string), envs []string) {
	t.Helper()
	st = &movingStore{fakeStore: newFakeStore(), service: ids.New(ids.Service)}
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, cl := newServiceWithClient(st, sampleApp(st.service))
	for _, name := range []string{"staging", "production", "preview"} {
		v, err := svc.Create(ctxAs("user-a"), "prj-1", name)
		if err != nil {
			t.Fatal(err)
		}
		envs = append(envs, ids.EnvironmentStorageID(v.ID))
	}
	if _, err := svc.SetACL(ctxAs("user-a"), envs[1], ProtectedStatusUnprotected, true, officeOnly); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), envs[0], []string{st.service}); err != nil {
		t.Fatal(err)
	}
	return svc, st, func() (string, []string, string) {
		a := getApp(t, cl, st.service)
		return a.Labels[core.LabelEnvironment], a.Spec.EnvironmentIPAllowList, a.Labels[core.LabelNetworkIsolation]
	}, envs
}

var vpnOnly = []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}}

// w34-routine/636: a service that keeps moving while a change of its first
// environment's settings follows it enforces the rules of where it ends up.
func TestAServiceIsFollowedToWhereItEndsUp(t *testing.T) {
	for _, path := range [][]int{{1}, {-1}, {1, 2}, {2, 1}, {1, -1}, {-1, 1}, {1, 0}, {2, -1, 1}} {
		svc, st, app, envs := movingFixture(t)
		last := ""
		for _, i := range path {
			if last = ""; i >= 0 {
				last = envs[i]
			}
			st.path = append(st.path, last)
		}
		if _, err := svc.SetACL(ctxAs("user-a"), envs[0], ProtectedStatusUnprotected, false, vpnOnly); err != nil {
			t.Fatal(err)
		}
		var want store.MemberRules
		if last != "" {
			want = st.envs[last].MemberRules()
		}
		if in, layer, isolation := app(); in != last || !slices.Equal(layer, want.IPLayer) || isolation != core.WithNetworkIsolation(last, want.Isolated) {
			t.Errorf("moved along %v of %v: labeled %q, enforces %v, isolated in %q; want %q, %v", path, envs, in, layer, isolation, last, want)
		}
	}
}

// One whose new environment is deleted before it is followed there is in none.
func TestAServiceFollowedToADeletedEnvironmentEnforcesNothing(t *testing.T) {
	svc, st, app, envs := movingFixture(t)
	st.path, st.deleted = []string{envs[1]}, envs[1]
	if _, err := svc.SetACL(ctxAs("user-a"), envs[0], ProtectedStatusUnprotected, true, vpnOnly); err != nil {
		t.Fatal(err)
	}
	if in, layer, isolation := app(); in != "" || layer != nil || isolation != "" {
		t.Errorf("labeled %q, enforces %v, isolated in %q; want nothing", in, layer, isolation)
	}
}

// A change of settings whose service moved to an environment that others keep
// applying settings to has done its own work: it succeeds, and in time. The
// service is the projector's to repair.
func TestAServiceThatCannotBeFollowedFailsNoOtherCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, st, app, envs := movingFixture(t)
		st.path, st.taken = []string{envs[1]}, map[string]bool{envs[1]: true}
		began := time.Now()
		if _, err := svc.SetACL(ctxAs("user-a"), envs[0], ProtectedStatusUnprotected, false, vpnOnly); err != nil {
			t.Errorf("a change of settings failed over a service that left: %v", err)
		}
		if took := time.Since(began); took > aclTurnWait {
			t.Errorf("answered after %s, want at most %s", took, aclTurnWait)
		}
		if _, layer, _ := app(); !slices.Equal(layer, core.EnvironmentLayerCIDRs(vpnOnly)) {
			t.Errorf("the service enforces %v: its new environment's turn was not taken", layer)
		}
	})
}

// A service that a Blueprint sync has moved in its App alone, or in its row
// alone, stays as the sync wrote it while the settings of either environment
// change. A move by hand takes it where it says.
func TestAServiceASyncIsMovingIsLeftToIt(t *testing.T) {
	for _, at := range []int{0, 1} { // where the App is; the row is in the other
		svc, st, app, envs := movingFixture(t)
		a := getApp(t, svc.Client, st.service)
		core.MarkServiceMove(a, envs[0], envs[1])
		a.Labels[core.LabelEnvironment] = envs[at]
		if err := svc.Client.Update(context.Background(), a); err != nil {
			t.Fatal(err)
		}
		_, before, _ := app()
		row := envs[1-at]
		st.assign[envs[at]] = map[string]bool{}
		st.assign[row] = map[string]bool{st.service: true}

		if _, err := svc.SetACL(ctxAs("user-a"), row, ProtectedStatusUnprotected, true, vpnOnly); err != nil {
			t.Fatal(err)
		}
		if in, layer, isolation := app(); in != envs[at] || !slices.Equal(layer, before) || isolation != "" {
			t.Errorf("the App in environment %d is labeled %q of %v, enforces %v, isolated in %q", at, in, envs, layer, isolation)
		}

		if _, err := svc.SetServices(ctxAs("user-a"), envs[2], []string{st.service}); err != nil {
			t.Fatal(err)
		}
		if in, _, _ := app(); in != envs[2] || getApp(t, svc.Client, st.service).Annotations[core.AnnotServiceMove] != "" {
			t.Errorf("moved by hand from environment %d: labeled %q, want %q and no mark", at, in, envs[2])
		}
	}

	// Nor does a mark left behind keep a move by hand between the same two.
	svc, st, app, envs := movingFixture(t)
	a := getApp(t, svc.Client, st.service)
	core.MarkServiceMove(a, envs[0], envs[1])
	if err := svc.Client.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetServices(ctxAs("user-a"), envs[1], []string{st.service}); err != nil {
		t.Fatal(err)
	}
	if in, _, _ := app(); in != envs[1] {
		t.Errorf("moved by hand with a mark left behind: labeled %q, want %q", in, envs[1])
	}
}
