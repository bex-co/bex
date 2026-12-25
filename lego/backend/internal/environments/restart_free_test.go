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
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/638: an environment's IP rules restart no member, whether they
// change or the member moves, so a Ready Postgres and Key Value read available
// before their operator has seen the write. A change that does restart one,
// sent right after, still reads config_restart.
func TestAnEnvironmentsRulesLeaveItsDatastoresAvailable(t *testing.T) {
	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
	for name, tc := range map[string]struct {
		run func(ctx context.Context, svc *Service, kind string) error
		// writes is how many generations the call may add: 0 for a change of
		// labels alone.
		writes int64
	}{
		"its environment's rules change": {func(ctx context.Context, svc *Service, _ string) error {
			_, err := svc.Update(ctx, "evm-delete", EnvironmentPatch{IPAllowList: &office})
			return err
		}, 1},
		"its environment's isolation changes": {func(ctx context.Context, svc *Service, _ string) error {
			// The rules it carries already: only the label changes.
			_, err := svc.Update(ctx, "evm-delete", EnvironmentPatch{NetworkIsolationEnabled: new(true)})
			return err
		}, 0},
		"it moves to another environment": {func(ctx context.Context, svc *Service, kind string) error {
			return setMembers(ctx, svc, kind, "evm-other", "other", "member")
		}, 2},
		"it moves to another project": {func(ctx context.Context, svc *Service, kind string) error {
			return setMembers(ctx, svc, kind, "evm-far", "member")
		}, 2},
		"it leaves its environment": {func(ctx context.Context, svc *Service, kind string) error {
			return setMembers(ctx, svc, kind, "evm-delete")
		}, 1},
	} {
		for _, kind := range []string{"postgres", "keyvalue"} {
			t.Run(kind+" "+name, func(t *testing.T) {
				svc, cl, st := datastorePlacementService(t, rendertest.DatastorePatches())
				st.addProject(store.Project{ID: "prj-2", TenantID: "tea-a"})
				for id, project := range map[string]string{"evm-delete": "prj-1", "evm-other": "prj-1", "evm-far": "prj-2"} {
					st.envs[id] = store.Environment{ID: id, ProjectID: project, TenantID: "tea-a", IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}}
				}
				ctx := ctxAs("user-a")
				readyDatastores(t, cl, 4)
				if err := tc.run(ctx, svc, kind); err != nil {
					t.Fatal(err)
				}
				status, generation := memberStatus(t, svc, cl, kind)
				if status != core.DatastoreAvailable {
					t.Errorf("reads %s at generation %d, last seen at 4; want available", status, generation)
				}
				if generation != 4+tc.writes {
					t.Errorf("the call added %d generations, want %d", generation-4, tc.writes)
				}
				var err error
				if kind == "postgres" {
					_, err = svc.Databases.(*postgres.Service).UpdatePostgres(ctx, "member", postgres.PostgresPatch{Plan: new("basic-1gb")})
				} else {
					_, err = svc.KeyValues.(*keyvalue.Service).UpdateKeyValue(ctx, "member", keyvalue.KeyValuePatch{Plan: new("standard")})
				}
				if err != nil {
					t.Fatal(err)
				}
				if status, _ := memberStatus(t, svc, cl, kind); status != core.DatastoreConfigRestart {
					t.Errorf("a restart after it reads %s, want config_restart", status)
				}
			})
		}
	}
}

// setMembers makes ids environmentID's members of kind.
func setMembers(ctx context.Context, svc *Service, kind, environmentID string, ids ...string) error {
	set := svc.SetDatabases
	if kind == "keyvalue" {
		set = svc.SetKeyValues
	}
	_, err := set(ctx, environmentID, ids)
	return err
}

// readyDatastores makes the member datastores Ready, their operator having
// seen generation.
func readyDatastores(t *testing.T, cl client.Client, generation int64) {
	t.Helper()
	key := client.ObjectKey{Namespace: "default", Name: "member"}
	var db appv1alpha1.Database
	var kv appv1alpha1.KeyValue
	for _, obj := range []client.Object{&db, &kv} {
		if err := cl.Get(t.Context(), key, obj); err != nil {
			t.Fatal(err)
		}
		obj.SetGeneration(generation)
		rendertest.DatastoreServes(obj)
	}
	db.Spec.Plan, kv.Spec.Plan = "basic-256mb", "starter"
	for _, obj := range []client.Object{&db, &kv} {
		if err := cl.Update(t.Context(), obj); err != nil {
			t.Fatal(err)
		}
	}
}

// memberStatus is what the API answers for the member of kind, and its
// generation.
func memberStatus(t *testing.T, svc *Service, cl client.Client, kind string) (status string, generation int64) {
	t.Helper()
	var obj client.Object
	if kind == "postgres" {
		view, err := svc.Databases.(*postgres.Service).GetPostgres(ctxAs("user-a"), "member")
		if err != nil {
			t.Fatal(err)
		}
		status, obj = view.Status, &appv1alpha1.Database{}
	} else {
		view, err := svc.KeyValues.(*keyvalue.Service).GetKeyValue(ctxAs("user-a"), "member")
		if err != nil {
			t.Fatal(err)
		}
		status, obj = view.Status, &appv1alpha1.KeyValue{}
	}
	if err := cl.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "member"}, obj); err != nil {
		t.Fatal(err)
	}
	return status, obj.GetGeneration()
}
