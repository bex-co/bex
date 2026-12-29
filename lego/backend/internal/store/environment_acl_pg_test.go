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
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w34-routine/632: a Blueprint's change of one access setting keeps the ones
// another call saved after the Blueprint read the environment, and so does each
// single-setting update; each returns the row it found and the row it left.
func TestPGUpdateEnvironmentACLKeepsWhatItDoesNotName(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	tenant, err := st.CreateWorkspace(ctx, "acl-"+ids.New(ids.Workspace), PlanHobby, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	project, err := st.CreateProject(ctx, tenant.ID, "stack")
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	want := env
	check := func(what string, got Environment, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got.ProtectedStatus != want.ProtectedStatus || got.NetworkIsolationEnabled != want.NetworkIsolationEnabled || !slices.Equal(got.IPAllowList, want.IPAllowList) {
			t.Fatalf("%s = %+v, want %+v", what, got, want)
		}
	}

	office := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32", Description: "office"}}
	err = st.RunGroupingTx(ctx, func(blueprint GroupingStore) error {
		listed, err := blueprint.ListEnvironments(ctx, project.ID)
		if err != nil || len(listed) != 1 {
			t.Fatalf("the Blueprint's environments = %+v, %v", listed, err)
		}
		if _, _, err := st.UpdateEnvironmentACL(ctx, env.ID, EnvironmentACLPatch{IPAllowList: &office}); err != nil {
			return err
		}
		want.IPAllowList = office
		before, after, err := blueprint.UpdateEnvironmentACL(ctx, listed[0].ID, EnvironmentACLPatch{ProtectedStatus: new(core.ProtectedStatusProtected)})
		check("the row the Blueprint found", before, err)
		want.ProtectedStatus = core.ProtectedStatusProtected
		check("the row it left", after, err)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.GetEnvironment(ctx, env.ID)
	check("the row after the Blueprint", row, err)

	_, after, err := st.UpdateEnvironmentACL(ctx, env.ID, EnvironmentACLPatch{NetworkIsolationEnabled: new(true)})
	want.NetworkIsolationEnabled = true
	check("the row after isolation", after, err)
	// A list with no entry, nil included, is a deny-all, not a list left out.
	_, after, err = st.UpdateEnvironmentACL(ctx, env.ID, EnvironmentACLPatch{IPAllowList: new([]core.IPAllowListEntry(nil))})
	want.IPAllowList = []core.IPAllowListEntry{}
	check("the row after a deny-all", after, err)

	// The environment is protected and isolated by now. A write whose caller was
	// judged on it as it was before saves nothing.
	class := core.EnvironmentGateClass
	stale := EnvironmentACLPatch{IPAllowList: &office, Passed: &class}
	if _, _, err := st.UpdateEnvironmentACL(ctx, env.ID, stale); !errors.Is(err, ErrEnvironmentRestricted) {
		t.Fatalf("a Developer's rules on an environment protected meanwhile = %v, want ErrEnvironmentRestricted", err)
	}
	row, err = st.GetEnvironment(ctx, env.ID)
	check("the row after the refusal", row, err)
	if _, _, err := st.UpdateEnvironmentACL(ctx, "env-missing", stale); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown environment = %v, want ErrNotFound", err)
	}
}

// Writes of different settings that meet in the database are all kept.
func TestPGUpdateEnvironmentACLAtOnce(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	tenant, err := st.CreateWorkspace(ctx, "acl-"+ids.New(ids.Workspace), PlanHobby, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	project, err := st.CreateProject(ctx, tenant.ID, "stack")
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(ctx, project.ID, tenant.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	for round := range 20 {
		// Every round changes each setting from what the last one left.
		on := round%2 == 0
		status, rules := core.ProtectedStatusUnprotected, core.DefaultEnvironmentAllowList()
		if on {
			status, rules = core.ProtectedStatusProtected, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.1/32"}}
		}
		var wg sync.WaitGroup
		for _, patch := range []EnvironmentACLPatch{{ProtectedStatus: &status}, {NetworkIsolationEnabled: &on}, {IPAllowList: &rules}} {
			wg.Go(func() {
				if _, _, err := st.UpdateEnvironmentACL(ctx, env.ID, patch); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		got, err := st.GetEnvironment(ctx, env.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.ProtectedStatus != status || got.NetworkIsolationEnabled != on || !slices.Equal(got.IPAllowList, rules) {
			t.Fatalf("round %d left %+v, want %s, isolated %v, %v", round, got, status, on, rules)
		}
	}
}
