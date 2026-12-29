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
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w22/m311: the first group of a workspace is its default, names are unique per
// workspace, the cap is enforced in the create transaction, and the database
// itself refuses a second default.
func TestSandboxGroupsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-groups").ID
	other := lifecycleTenant(t, st, "sandbox-groups-other").ID

	first, err := st.CreateSandboxGroup(ctx, ws, "CI agents", SandboxGroupRegion, "", 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !first.IsDefault || first.ConcurrencyLimit != 10 || first.Region != "oregon" || first.WorkspaceID != ws || !strings.HasPrefix(first.ID, "sbg-") {
		t.Fatalf("first group = %+v, want the workspace's default", first)
	}
	if kind, ok := ids.KindOf(first.ID); !ok || kind != ids.SandboxGroup {
		t.Fatalf("id %q is not a minted sandbox group id", first.ID)
	}
	second, err := st.CreateSandboxGroup(ctx, ws, "Nightly", SandboxGroupRegion, "", 5, 3)
	if err != nil || second.IsDefault {
		t.Fatalf("second group = %+v, %v, want a non-default group", second, err)
	}

	// Names are unique within a workspace, and only there.
	if _, err := st.CreateSandboxGroup(ctx, ws, "CI agents", SandboxGroupRegion, "", 1, 3); !errors.Is(err, ErrSandboxGroupNameTaken) {
		t.Fatalf("duplicate name = %v, want ErrSandboxGroupNameTaken", err)
	}
	if g, err := st.CreateSandboxGroup(ctx, other, "CI agents", SandboxGroupRegion, "", 1, 3); err != nil || !g.IsDefault {
		t.Fatalf("same name in another workspace = %+v, %v, want that workspace's own default", g, err)
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "", SandboxGroupRegion, "", 1, 3); err == nil {
		t.Error("an empty name was stored")
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, strings.Repeat("a", 101), SandboxGroupRegion, "", 1, 3); err == nil {
		t.Error("a 101-character name was stored")
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "zero", SandboxGroupRegion, "", 0, 3); err == nil {
		t.Error("a concurrency limit of 0 was stored")
	}

	// The cap counts the workspace's groups and refuses the one past it; a
	// refused create leaves nothing behind.
	if _, err := st.CreateSandboxGroup(ctx, ws, "Third", SandboxGroupRegion, "", 1, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "Fourth", SandboxGroupRegion, "", 1, 3); !errors.Is(err, ErrSandboxGroupLimit) {
		t.Fatalf("create past the cap = %v, want ErrSandboxGroupLimit", err)
	}
	list, err := st.SandboxGroups(ctx, ws)
	if err != nil || len(list) != 3 {
		t.Fatalf("list = %d groups (%v), want 3", len(list), err)
	}
	if list[0].Name != "Third" || list[2].ID != first.ID {
		t.Fatalf("list order = %v, want newest first", []string{list[0].Name, list[1].Name, list[2].Name})
	}
	defaults := 0
	for _, g := range list {
		if g.IsDefault {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatalf("%d default groups, want exactly 1", defaults)
	}

	// A group is only ever read inside its own workspace.
	if _, err := st.SandboxGroup(ctx, other, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign get = %v, want ErrNotFound", err)
	}
	if owner, err := st.SandboxGroupWorkspace(ctx, second.ID); err != nil || owner != ws {
		t.Fatalf("routing read = %q, %v, want %q", owner, err, ws)
	}
	if _, err := st.SandboxGroupWorkspace(ctx, ids.New(ids.SandboxGroup)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("routing read of an unknown id = %v, want ErrNotFound", err)
	}

	// The limit changes in place and stops nothing; a foreign update finds no group.
	updated, err := st.SetSandboxGroupLimit(ctx, ws, second.ID, 2)
	if err != nil || updated.ConcurrencyLimit != 2 || !updated.UpdatedAt.After(second.UpdatedAt) {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if _, err := st.SetSandboxGroupLimit(ctx, other, second.ID, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign update = %v, want ErrNotFound", err)
	}
	if got, _ := st.SandboxGroup(ctx, ws, second.ID); got.ConcurrencyLimit != 2 {
		t.Fatalf("a foreign update changed the group to %d", got.ConcurrencyLimit)
	}

	// The database, not just the transaction above, refuses a second default.
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET is_default = true WHERE id = $1`, second.ID); err == nil {
		t.Fatal("two defaults in one workspace were accepted")
	}
}

// w1/m760: a rename keeps a name unique among the workspace's live groups,
// through the same index and refusal as a create, writes nothing when the name
// is already the group's, and never reaches another workspace's group or one
// being deleted.
func TestSandboxGroupRenamePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-rename").ID
	other := lifecycleTenant(t, st, "sandbox-group-rename-other").ID
	create := func(workspace, name string) SandboxGroup {
		t.Helper()
		g, err := st.CreateSandboxGroup(ctx, workspace, name, SandboxGroupRegion, "", 10, 10)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	alpha, beta := create(ws, "alpha"), create(ws, "beta")
	create(other, "delta")

	renamed, err := st.SetSandboxGroupName(ctx, ws, alpha.ID, "gamma")
	if err != nil || renamed.Name != "gamma" || renamed.ID != alpha.ID || !renamed.UpdatedAt.After(alpha.UpdatedAt) {
		t.Fatalf("rename = %+v, %v, want gamma with a later updatedAt", renamed, err)
	}
	if renamed.ConcurrencyLimit != alpha.ConcurrencyLimit || renamed.IsDefault != alpha.IsDefault {
		t.Fatalf("rename changed more than the name: %+v, was %+v", renamed, alpha)
	}
	// The group's own name is not taken, and writes nothing.
	same, err := st.SetSandboxGroupName(ctx, ws, alpha.ID, "gamma")
	if err != nil || same.Name != "gamma" || !same.UpdatedAt.Equal(renamed.UpdatedAt) {
		t.Fatalf("rename to the current name = %+v, %v, want the group unchanged (updatedAt %v)", same, err, renamed.UpdatedAt)
	}

	// Another live group's name is create's refusal, and nothing changes.
	if _, err := st.SetSandboxGroupName(ctx, ws, alpha.ID, "beta"); !errors.Is(err, ErrSandboxGroupNameTaken) {
		t.Fatalf("rename to another group's name = %v, want ErrSandboxGroupNameTaken", err)
	}
	if got, _ := st.SandboxGroup(ctx, ws, alpha.ID); got.Name != "gamma" || !got.UpdatedAt.Equal(renamed.UpdatedAt) {
		t.Fatalf("the refused rename left %+v", got)
	}
	// Names are compared exactly, as create compares them.
	if g, err := st.SetSandboxGroupName(ctx, ws, alpha.ID, "Beta"); err != nil || g.Name != "Beta" {
		t.Fatalf("rename to a name differing in case = %+v, %v, want it stored", g, err)
	}
	// A name another workspace uses is free here.
	if g, err := st.SetSandboxGroupName(ctx, ws, alpha.ID, "delta"); err != nil || g.Name != "delta" {
		t.Fatalf("rename to another workspace's name = %+v, %v", g, err)
	}
	// Another workspace's group is not found there, and stays as it was.
	if _, err := st.SetSandboxGroupName(ctx, other, beta.ID, "hijacked"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign rename = %v, want ErrNotFound", err)
	}
	if got, _ := st.SandboxGroup(ctx, ws, beta.ID); got.Name != "beta" {
		t.Fatalf("a foreign rename changed the group to %q", got.Name)
	}
	if _, err := st.SetSandboxGroupName(ctx, ws, ids.New(ids.SandboxGroup), "ghost"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename of an unknown id = %v, want ErrNotFound", err)
	}

	// A group being deleted cannot be renamed, and its name is free.
	doomed := create(ws, "epsilon")
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, doomed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSandboxGroupName(ctx, ws, doomed.ID, "zeta"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename of a group being deleted = %v, want ErrNotFound", err)
	}
	if g, err := st.SetSandboxGroupName(ctx, ws, beta.ID, "epsilon"); err != nil || g.Name != "epsilon" {
		t.Fatalf("rename to a deleting group's name = %+v, %v, want it free", g, err)
	}

	// Two renames racing to one free name: the index lets exactly one win,
	// and the other is the same refusal.
	left, right := create(ws, "left"), create(ws, "right")
	for round := range 5 {
		name := fmt.Sprintf("race-%d", round)
		start := make(chan struct{})
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, g := range []SandboxGroup{left, right} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = st.SetSandboxGroupName(ctx, ws, g.ID, name)
			}()
		}
		close(start)
		wg.Wait()
		won, refused := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				won++
			case errors.Is(err, ErrSandboxGroupNameTaken):
				refused++
			default:
				t.Fatalf("round %d: %v", round, err)
			}
		}
		holders := 0
		for _, g := range mustSandboxGroups(t, st, ws) {
			if g.Name == name {
				holders++
			}
		}
		if won != 1 || refused != 1 || holders != 1 {
			t.Fatalf("round %d: %d won, %d refused, %d groups named %s; want exactly one of each", round, won, refused, holders, name)
		}
	}
}

// A workspace has exactly one default however many first requests race to make it.
func TestEnsureDefaultSandboxGroupIsExactlyOnePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-default").ID

	var wg sync.WaitGroup
	got := make([]SandboxGroup, 12)
	errs := make([]error, len(got))
	for i := range got {
		wg.Go(func() { got[i], errs[i] = st.EnsureDefaultSandboxGroup(ctx, ws, 1000) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("ensure %d: %v", i, err)
		}
		if got[i].ID != got[0].ID {
			t.Fatalf("ensure %d returned %s, want the one default %s", i, got[i].ID, got[0].ID)
		}
	}
	if !got[0].IsDefault || got[0].Name != DefaultSandboxGroupName || got[0].ConcurrencyLimit != 1000 || got[0].Region != "oregon" {
		t.Fatalf("default group = %+v", got[0])
	}
	list, err := st.SandboxGroups(ctx, ws)
	if err != nil || len(list) != 1 {
		t.Fatalf("workspace has %d groups (%v), want 1", len(list), err)
	}

	// A group created after the default is not the default.
	next, err := st.CreateSandboxGroup(ctx, ws, "Later", SandboxGroupRegion, "", 5, 10)
	if err != nil || next.IsDefault {
		t.Fatalf("group after the default = %+v, %v", next, err)
	}
	if again, err := st.EnsureDefaultSandboxGroup(ctx, ws, 1000); err != nil || again.ID != got[0].ID {
		t.Fatalf("ensure after a second group = %+v, %v, want the original default", again, err)
	}
}

// A workspace whose first group is created by hand, outside an environment,
// has that group as its default (Render: "The first group created outside an
// environment becomes the workspace's default"), and ensure then returns it
// instead of adding another.
func TestFirstExplicitGroupIsTheDefaultPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-first").ID
	first, err := st.CreateSandboxGroup(ctx, ws, "Mine", SandboxGroupRegion, "", 7, 10)
	if err != nil || !first.IsDefault {
		t.Fatalf("first group = %+v, %v", first, err)
	}
	got, err := st.EnsureDefaultSandboxGroup(ctx, ws, 1000)
	if err != nil || got.ID != first.ID || got.Name != "Mine" {
		t.Fatalf("ensure = %+v, %v, want %s", got, err, first.ID)
	}
}

// A workspace that has groups but no default (which these writes cannot produce,
// but a manual repair or a future delete could) gets its oldest group as the
// default, instead of a second "Default" group or an error.
func TestEnsureDefaultPromotesTheOldestGroupWhenNoneIsDefaultPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-nodefault").ID
	oldest, err := st.CreateSandboxGroup(ctx, ws, "Oldest", SandboxGroupRegion, "", 7, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "Newer", SandboxGroupRegion, "", 7, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET is_default = false WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	got, err := st.EnsureDefaultSandboxGroup(ctx, ws, 1000)
	if err != nil || got.ID != oldest.ID || !got.IsDefault {
		t.Fatalf("ensure with no default = %+v, %v, want the oldest group %s promoted", got, err, oldest.ID)
	}
	if list, err := st.SandboxGroups(ctx, ws); err != nil || len(list) != 2 {
		t.Fatalf("workspace has %d groups (%v), want its 2 and no extra Default", len(list), err)
	}
}

// DefaultSandboxGroup answers the group EnsureDefaultSandboxGroup would, and
// writes nothing: the marked default, else the oldest group outside an
// environment (a group taken out of its environment is not marked), else
// ErrNotFound where ensure would add a group.
func TestDefaultSandboxGroupReadsWhatEnsureWouldAnswerPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-default-read").ID
	env := sandboxGroupEnvironment(t, st, ws, "staging")

	if got, err := st.DefaultSandboxGroup(ctx, ws); !errors.Is(err, ErrNotFound) {
		t.Fatalf("default of a workspace with no group = %+v, %v, want ErrNotFound", got, err)
	}
	placed, err := st.CreateSandboxGroup(ctx, ws, "Placed", SandboxGroupRegion, env.ID, 7, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.DefaultSandboxGroup(ctx, ws); !errors.Is(err, ErrNotFound) {
		t.Fatalf("default with every group in an environment = %+v, %v, want ErrNotFound", got, err)
	}
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, placed.ID, env.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := st.DefaultSandboxGroup(ctx, ws); err != nil || got.ID != placed.ID {
		t.Fatalf("default once the group left its environment = %+v, %v, want %s", got, err, placed.ID)
	}
	if list := mustSandboxGroups(t, st, ws); len(list) != 1 || list[0].IsDefault {
		t.Fatalf("groups after the reads = %+v, want the one group, still not marked the default", list)
	}
	ensured, err := st.EnsureDefaultSandboxGroup(ctx, ws, 1000)
	if err != nil || ensured.ID != placed.ID || !ensured.IsDefault {
		t.Fatalf("ensure = %+v, %v, want %s promoted", ensured, err, placed.ID)
	}

	// The marked default wins over an older group outside an environment.
	newer, err := st.CreateSandboxGroup(ctx, ws, "Newer", SandboxGroupRegion, "", 7, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, newer.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := st.DefaultSandboxGroup(ctx, ws); err != nil || got.ID != newer.ID {
		t.Fatalf("default after set-default = %+v, %v, want %s", got, err, newer.ID)
	}
}

// Bindings carry the lease, refuse a group of another workspace, are pruned only
// once old and unleased and absent from the live list, and die with the workspace.
func TestSandboxGroupMembersPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	tenant := lifecycleTenant(t, st, "sandbox-members")
	ws := tenant.ID
	other := lifecycleTenant(t, st, "sandbox-members-other").ID
	g, err := st.CreateSandboxGroup(ctx, ws, "g", SandboxGroupRegion, "", 5, 10)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := st.CreateSandboxGroup(ctx, other, "g", SandboxGroupRegion, "", 5, 10)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	a, b := fmt.Sprintf("sbx-a%d", stamp), fmt.Sprintf("sbx-b%d", stamp)
	lease := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	bind := func(sandbox, group string, until time.Time, workspace string) error {
		return st.WithSandboxAdmission(ctx, workspace, func(adm SandboxAdmission) error { return adm.Bind(ctx, sandbox, group, until) })
	}
	if err := bind(a, g.ID, lease, ws); err != nil {
		t.Fatal(err)
	}
	if err := bind(b, g.ID, lease, ws); err != nil {
		t.Fatal(err)
	}
	// A sandbox of this workspace cannot be bound to another workspace's group.
	if err := bind("sbx-x"+fmt.Sprint(stamp), foreign.ID, lease, ws); err == nil {
		t.Fatal("a sandbox was bound to another workspace's group")
	}
	members, err := st.SandboxGroupMembers(ctx, ws)
	if err != nil || len(members) != 2 || members[a].GroupID != g.ID || members[a].LeaseUntil == nil || !members[a].LeaseUntil.Equal(lease) {
		t.Fatalf("members = %+v (%v), want a and b in %s with the lease", members, err, g.ID)
	}
	single, err := st.GetSandboxGroupMember(ctx, ws, a)
	if err != nil || single.GroupID != g.ID || single.LeaseUntil == nil || !single.LeaseUntil.Equal(lease) {
		t.Fatalf("GetSandboxGroupMember = (%+v, %v), want group %s", single, err, g.ID)
	}
	if _, err := st.GetSandboxGroupMember(ctx, ws, "sbx-missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSandboxGroupMember missing err = %v, want ErrNotFound", err)
	}

	// A re-bind renews the lease and keeps the group.
	later := lease.Add(time.Hour)
	if err := bind(a, foreign.ID, later, ws); err != nil {
		t.Fatal(err) // an existing binding only renews its lease; the group argument is not applied
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); members[a].GroupID != g.ID {
		t.Fatalf("a re-bind moved the sandbox to %s", members[a].GroupID)
	}
	if err := bind(a, g.ID, later, ws); err != nil {
		t.Fatal(err)
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); !members[a].LeaseUntil.Equal(later) || members[a].GroupID != g.ID {
		t.Fatalf("re-bound member = %+v, want the renewed lease in the same group", members[a])
	}
	if err := st.SetSandboxSlotLease(ctx, ws, a, nil); err != nil {
		t.Fatal(err)
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); members[a].LeaseUntil != nil {
		t.Fatalf("lease after clear = %v, want none", members[a].LeaseUntil)
	}

	// Prune: young rows survive, and so does a row with a live lease; an old,
	// unleased row that is not in the live list goes.
	if err := st.PruneSandboxGroupMembers(ctx, ws, nil); err != nil {
		t.Fatal(err)
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); len(members) != 2 {
		t.Fatalf("a young row was pruned: %v", members)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_group_members SET created_at = now() - interval '1 hour' WHERE workspace_id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSandboxGroupMembers(ctx, ws, []string{b}); err != nil {
		t.Fatal(err)
	}
	members, _ = st.SandboxGroupMembers(ctx, ws)
	if _, kept := members[a]; kept || len(members) != 1 {
		t.Fatalf("after prune = %v, want only the leased b (a is old, unleased and not live)", members)
	}
	if err := st.PruneSandboxGroupMembers(ctx, ws, []string{a}); err != nil {
		t.Fatal(err)
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); len(members) != 1 {
		t.Fatalf("a leased row was pruned: %v", members)
	}
	if err := st.ReleaseSandboxSlot(ctx, ws, b); err != nil {
		t.Fatal(err)
	}
	if members, _ = st.SandboxGroupMembers(ctx, ws); len(members) != 0 {
		t.Fatalf("after release = %v", members)
	}

	// Deleting the workspace removes its groups and their bindings.
	if err := bind(a, g.ID, lease, ws); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteTenant(ctx, ws); err != nil {
		t.Fatal(err)
	}
	var groups, bound int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_groups WHERE workspace_id = $1`, ws).Scan(&groups); err != nil {
		t.Fatal(err)
	}
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_group_members WHERE workspace_id = $1`, ws).Scan(&bound); err != nil {
		t.Fatal(err)
	}
	if groups != 0 || bound != 0 {
		t.Fatalf("a deleted workspace left %d groups and %d bindings", groups, bound)
	}
	if got, err := st.SandboxGroups(ctx, other); err != nil || len(got) != 1 {
		t.Fatalf("deleting one workspace changed another's groups: %v %v", got, err)
	}
}

// The admission lock makes count-then-bind one critical section per workspace:
// however many creates race, no more than the limit are admitted. The sleep
// widens the window a missing lock would need to overshoot.
func TestSandboxAdmissionNeverExceedsTheLimitPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-admit").ID
	const limit, racers = 3, 24
	g, err := st.CreateSandboxGroup(ctx, ws, "g", SandboxGroupRegion, "", limit, 10)
	if err != nil {
		t.Fatal(err)
	}
	var admitted, refused, inside, overlapped atomic.Int32
	var wg sync.WaitGroup
	for i := range racers {
		wg.Go(func() {
			err := st.WithSandboxAdmission(ctx, ws, func(adm SandboxAdmission) error {
				if inside.Add(1) != 1 {
					overlapped.Add(1)
				}
				defer inside.Add(-1)
				members, err := adm.Members(ctx)
				if err != nil {
					return err
				}
				if len(members) >= limit {
					refused.Add(1)
					return nil
				}
				time.Sleep(5 * time.Millisecond)
				if err := adm.Bind(ctx, fmt.Sprintf("sbx-race%02d", i), g.ID, time.Now().Add(time.Hour)); err != nil {
					return err
				}
				admitted.Add(1)
				return nil
			})
			if err != nil {
				t.Errorf("racer %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if overlapped.Load() != 0 {
		t.Fatalf("%d admissions ran inside another's critical section", overlapped.Load())
	}
	members, err := st.SandboxGroupMembers(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	if admitted.Load() != limit || len(members) != limit || refused.Load() != racers-limit {
		t.Fatalf("admitted %d, refused %d, bound %d of %d racers; want exactly %d admitted", admitted.Load(), refused.Load(), len(members), racers, limit)
	}
}

// EnsureDefault inside an admission transaction is the deferred ensure: a
// refused admission (its callback returns an error after ensuring) leaves
// no default group behind, and an admitted one binds to the group it
// ensured.
func TestSandboxAdmissionEnsureDefaultPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-admit-ensure").ID
	refused := errors.New("refused")
	err := st.WithSandboxAdmission(ctx, ws, func(adm SandboxAdmission) error {
		if _, err := adm.EnsureDefault(ctx, 10); err != nil {
			return err
		}
		return refused
	})
	if !errors.Is(err, refused) {
		t.Fatalf("refused admission = %v, want %v", err, refused)
	}
	if _, err := st.DefaultSandboxGroup(ctx, ws); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a refused admission left a default group behind: %v", err)
	}
	var ensured SandboxGroup
	if err := st.WithSandboxAdmission(ctx, ws, func(adm SandboxAdmission) error {
		var err error
		ensured, err = adm.EnsureDefault(ctx, 10)
		if err != nil {
			return err
		}
		return adm.Bind(ctx, "sbx-ensured", ensured.ID, time.Now().Add(time.Hour))
	}); err != nil {
		t.Fatalf("admitted admission ensuring the default: %v", err)
	}
	got, err := st.DefaultSandboxGroup(ctx, ws)
	if err != nil || got.ID != ensured.ID {
		t.Fatalf("default group after the admitted admission = %+v, %v; want the ensured %+v", got, err, ensured)
	}
	members, err := st.SandboxGroupMembers(ctx, ws)
	if err != nil || members["sbx-ensured"].GroupID != ensured.ID {
		t.Fatalf("binding after the admitted admission = %v, %v; want group %q", members, err, ensured.ID)
	}
}

// Admission locks are per workspace: one workspace's slow admission does not
// hold another's.
func TestSandboxAdmissionLockIsPerWorkspacePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	a := lifecycleTenant(t, st, "sandbox-lock-a").ID
	b := lifecycleTenant(t, st, "sandbox-lock-b").ID
	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- st.WithSandboxAdmission(ctx, a, func(SandboxAdmission) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	other := make(chan error, 1)
	go func() { other <- st.WithSandboxAdmission(ctx, b, func(SandboxAdmission) error { return nil }) }()
	select {
	case err := <-other:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("another workspace's admission waited on this workspace's lock")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A waiter that cannot get the workspace's lock in time gives up with a named
// error instead of holding a pooled connection for ever.
func TestSandboxAdmissionWaitIsBoundedPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-busy").ID
	defer func(old time.Duration) { sandboxAdmissionLockTimeout = old }(sandboxAdmissionLockTimeout)
	sandboxAdmissionLockTimeout = 200 * time.Millisecond

	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- st.WithSandboxAdmission(ctx, ws, func(SandboxAdmission) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	started := time.Now()
	err := st.WithSandboxAdmission(ctx, ws, func(SandboxAdmission) error {
		t.Error("an admission ran while another held the workspace's lock")
		return nil
	})
	if !errors.Is(err, ErrSandboxAdmissionBusy) || time.Since(started) > 5*time.Second {
		t.Fatalf("waiter = %v after %v, want ErrSandboxAdmissionBusy within the bound", err, time.Since(started))
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// The lock is free again.
	if err := st.WithSandboxAdmission(ctx, ws, func(SandboxAdmission) error { return nil }); err != nil {
		t.Fatalf("admission after the holder finished = %v", err)
	}
}

// w2/m359: a default swap leaves exactly one default however many race, the
// default is never deleted (by the store and by the database), and a group
// being deleted is invisible and leaves the cap.
func TestSandboxGroupDefaultSwapAndDeletePG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-groups-delete").ID
	a, err := st.CreateSandboxGroup(ctx, ws, "a", SandboxGroupRegion, "", 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateSandboxGroup(ctx, ws, "b", SandboxGroupRegion, "", 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			target := a.ID
			if i%2 == 1 {
				target = b.ID
			}
			if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, target); err != nil {
				t.Errorf("set default %s: %v", target, err)
			}
		}()
	}
	wg.Wait()
	groups, err := st.SandboxGroups(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	defaults := 0
	for _, g := range groups {
		if g.IsDefault {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatalf("%d defaults after racing swaps, want 1", defaults)
	}

	if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, a.ID); !errors.Is(err, ErrSandboxGroupIsDefault) {
		t.Fatalf("mark the default deleting = %v, want ErrSandboxGroupIsDefault", err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET deleting_at = now() WHERE id = $1`, a.ID); err == nil {
		t.Fatal("the database let the default group be marked deleting")
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SandboxGroup(ctx, ws, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a group being deleted reads %v, want ErrNotFound", err)
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a second delete = %v, want ErrNotFound", err)
	}
	if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("make a group being deleted the default = %v, want ErrNotFound", err)
	}
	// No sandbox is admitted to a group whose delete started.
	bind := func(groupID, sandboxID string, lease time.Time) error {
		return st.WithSandboxAdmission(ctx, ws, func(adm SandboxAdmission) error { return adm.Bind(ctx, sandboxID, groupID, lease) })
	}
	if err := bind(b.ID, "sbx-late", time.Now().Add(time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bind into a group being deleted = %v, want ErrNotFound", err)
	}
	// It leaves the cap at once: with the cap at 2, a new group fits.
	if _, err := st.CreateSandboxGroup(ctx, ws, "c", SandboxGroupRegion, "", 10, 2); err != nil {
		t.Fatalf("a create once a group is being deleted = %v", err)
	}
	// A create admitted just before the mark still holds its lease: the group
	// stays until the lease ends, so its sandbox can be terminated first.
	d, err := st.CreateSandboxGroup(ctx, ws, "d", SandboxGroupRegion, "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := bind(d.ID, "sbx-starting", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSandboxGroup(ctx, ws, d.ID); err == nil {
		t.Fatal("a group with a leased binding was removed")
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_group_members SET lease_until = now() - interval '1 minute' WHERE sandbox_id = 'sbx-starting'`); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSandboxGroup(ctx, ws, d.ID); err != nil {
		t.Fatalf("remove once the lease ended = %v", err)
	}
	if err := st.DeleteSandboxGroup(ctx, ws, b.ID); err != nil {
		t.Fatal(err)
	}
	// Its name is free again.
	if _, err := st.CreateSandboxGroup(ctx, ws, "b", SandboxGroupRegion, "", 10, 0); err != nil {
		t.Fatalf("re-create a deleted group's name = %v", err)
	}
	if err := st.DeleteSandboxGroup(ctx, ws, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SandboxGroup(ctx, ws, a.ID); err != nil {
		t.Fatalf("DeleteSandboxGroup removed a group whose delete never started: %v", err)
	}
}

// sandboxGroupEnvironment is an environment of a fresh project of ws.
func sandboxGroupEnvironment(t *testing.T, st *PGStore, ws, name string) Environment {
	t.Helper()
	ctx := context.Background()
	project, err := st.CreateProject(ctx, ws, name)
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(ctx, project.ID, ws, name)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// w22/m412: a group records the project environment it was placed in, and every
// read of a group returns it, whichever path read it.
func TestSandboxGroupEnvironmentPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-env").ID
	env := sandboxGroupEnvironment(t, st, ws, "staging")

	// A group created in an environment is not the default, which cannot be in
	// one: the first created outside an environment is (round 14, w2/m1156).
	placed, err := st.CreateSandboxGroup(ctx, ws, "Placed", SandboxGroupRegion, env.ID, 10, 5)
	if err != nil || placed.EnvironmentID != env.ID || placed.IsDefault {
		t.Fatalf("create in an environment = %+v, %v, want environment %s and not the default", placed, err, env.ID)
	}
	loose, err := st.CreateSandboxGroup(ctx, ws, "Loose", SandboxGroupRegion, "", 10, 5)
	if err != nil || loose.EnvironmentID != "" || !loose.IsDefault {
		t.Fatalf("create in no environment = %+v, %v, want an empty environment and the default", loose, err)
	}

	for name, read := range map[string]func() (SandboxGroup, error){
		"get by id": func() (SandboxGroup, error) { return st.SandboxGroup(ctx, ws, placed.ID) },
		"set limit": func() (SandboxGroup, error) { return st.SetSandboxGroupLimit(ctx, ws, placed.ID, 4) },
	} {
		if got, err := read(); err != nil || got.EnvironmentID != env.ID {
			t.Errorf("%s returned environment %q (%v), want %s", name, got.EnvironmentID, err, env.ID)
		}
	}
	// A default placed before round 14 stays where it is; the default-group
	// read (which EnsureDefaultSandboxGroup answers without a lock) carries its
	// environment too.
	makeOlderDefault(t, st, ws, placed.ID)
	if got, err := st.EnsureDefaultSandboxGroup(ctx, ws, 1000); err != nil || got.ID != placed.ID || got.EnvironmentID != env.ID {
		t.Errorf("default group = %+v (%v), want %s in %s", got, err, placed.ID, env.ID)
	}
	list, err := st.SandboxGroups(ctx, ws)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %d groups (%v), want 2", len(list), err)
	}
	byName := map[string]string{}
	for _, g := range list {
		byName[g.Name] = g.EnvironmentID
	}
	if byName["Placed"] != env.ID || byName["Loose"] != "" {
		t.Fatalf("list environments = %v, want Placed in %s and Loose in none", byName, env.ID)
	}
	if got, err := st.SandboxGroup(ctx, ws, loose.ID); err != nil || got.EnvironmentID != "" {
		t.Fatalf("a group in no environment reads %q (%v), want empty", got.EnvironmentID, err)
	}

	// The delete path reads the group it marks and the sweeper claims it again;
	// both carry the environment so the teardown knows what it removes.
	marked, err := st.MarkSandboxGroupDeleting(ctx, ws, loose.ID)
	if err != nil || marked.EnvironmentID != "" {
		t.Fatalf("mark deleting = %+v, %v", marked, err)
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "Doomed", SandboxGroupRegion, env.ID, 10, 5); err != nil {
		t.Fatal(err)
	}
	doomed := ""
	for _, g := range mustSandboxGroups(t, st, ws) {
		if g.Name == "Doomed" {
			doomed = g.ID
		}
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, doomed); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET deleting_at = now() - interval '1 hour' WHERE id = $1`, doomed); err != nil {
		t.Fatal(err)
	}
	claimed, err := st.ClaimStaleSandboxGroupDeletes(ctx, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range claimed {
		if g.ID == doomed {
			found = true
			if g.EnvironmentID != env.ID {
				t.Errorf("claimed group carries environment %q, want %s", g.EnvironmentID, env.ID)
			}
		}
	}
	if !found {
		t.Fatalf("the stale delete of %s was not claimed (%d claimed)", doomed, len(claimed))
	}
}

func mustSandboxGroups(t *testing.T, st *PGStore, ws string) []SandboxGroup {
	t.Helper()
	list, err := st.SandboxGroups(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// w22/m412: deleting the environment (or the project it sits in) keeps its
// groups and clears their field, as env_groups.environment_id does. Nothing but
// membership ties a group to an environment, so nothing else may go with it.
// w22/030: an environment, or a project, holding the workspace's default group
// is not deleted at all, as Render refuses it.
func TestDeletingAnEnvironmentKeepsItsSandboxGroupsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-env-delete").ID
	env := sandboxGroupEnvironment(t, st, ws, "doomed")
	addSiblingEnvironment(t, st, env)
	other := sandboxGroupEnvironment(t, st, ws, "kept")

	// Two groups in the doomed environment, one in another, one in none.
	var inDoomed []SandboxGroup
	for _, c := range []struct{ name, env string }{{"a", env.ID}, {"b", env.ID}, {"c", other.ID}, {"d", ""}} {
		g, err := st.CreateSandboxGroup(ctx, ws, c.name, SandboxGroupRegion, c.env, 10, 10)
		if err != nil {
			t.Fatal(err)
		}
		if c.env == env.ID {
			inDoomed = append(inDoomed, g)
		}
	}
	// The workspace's first group, a, is its default: the environment that
	// holds it stays, and so does the project, until another is the default.
	// A group created in an environment is not the default; an older placement
	// is a default made so afterwards.
	defaultID := inDoomed[0].ID
	if inDoomed[0].IsDefault {
		t.Fatalf("group a = %+v, want a group created in an environment not to be the default", inDoomed[0])
	}
	makeOlderDefault(t, st, ws, defaultID)
	if err := st.DeleteEnvironment(ctx, env.ID); !errors.Is(err, ErrContainsDefaultSandboxGroup) {
		t.Fatalf("deleting the environment that holds the default group = %v, want ErrContainsDefaultSandboxGroup", err)
	}
	if err := st.DeleteProject(ctx, env.ProjectID); !errors.Is(err, ErrContainsDefaultSandboxGroup) {
		t.Fatalf("deleting the project whose environment holds the default group = %v, want ErrContainsDefaultSandboxGroup", err)
	}
	if got, err := st.SandboxGroup(ctx, ws, defaultID); err != nil || got.EnvironmentID != env.ID {
		t.Fatalf("after the refusals the default group = %+v, %v, want it still in %s", got, err, env.ID)
	}
	if _, err := st.GetEnvironment(ctx, env.ID); err != nil {
		t.Fatalf("the refused environment is gone: %v", err)
	}
	var d string
	for _, g := range mustSandboxGroups(t, st, ws) {
		if g.Name == "d" {
			d = g.ID
		}
	}
	if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, d); err != nil {
		t.Fatal(err)
	}
	inDoomed[0].IsDefault = false

	if err := st.DeleteEnvironment(ctx, env.ID); err != nil {
		t.Fatalf("deleting an environment that holds groups: %v", err)
	}
	for _, g := range inDoomed {
		got, err := st.SandboxGroup(ctx, ws, g.ID)
		if err != nil {
			t.Fatalf("group %s did not survive its environment's delete: %v", g.Name, err)
		}
		if got.EnvironmentID != "" || got.Name != g.Name || got.IsDefault != g.IsDefault {
			t.Errorf("group %s after the delete = %+v, want the same group with no environment", g.Name, got)
		}
	}
	byName := map[string]string{}
	for _, g := range mustSandboxGroups(t, st, ws) {
		byName[g.Name] = g.EnvironmentID
	}
	if len(byName) != 4 || byName["a"] != "" || byName["b"] != "" || byName["c"] != other.ID || byName["d"] != "" {
		t.Fatalf("groups after the delete = %v, want a, b and d in none and c still in %s", byName, other.ID)
	}

	// A project delete cascades to its environments and reaches the same
	// result, once the default group is not in one of them.
	c := ""
	for _, g := range mustSandboxGroups(t, st, ws) {
		if g.Name == "c" {
			c = g.ID
		}
	}
	makeOlderDefault(t, st, ws, c)
	if err := st.DeleteProject(ctx, other.ProjectID); !errors.Is(err, ErrContainsDefaultSandboxGroup) {
		t.Fatalf("deleting the project that holds the default group = %v, want ErrContainsDefaultSandboxGroup", err)
	}
	if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, d); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteProject(ctx, other.ProjectID); err != nil {
		t.Fatalf("deleting a project whose environment holds a group: %v", err)
	}
	for _, g := range mustSandboxGroups(t, st, ws) {
		if g.EnvironmentID != "" {
			t.Errorf("group %s still names environment %s after its project was deleted", g.Name, g.EnvironmentID)
		}
	}
	if got := len(mustSandboxGroups(t, st, ws)); got != 4 {
		t.Fatalf("%d groups remain after the project delete, want all 4", got)
	}
}

// w22/m412: the database refuses a group in an environment that does not exist,
// and the migration declares the column as nullable, ON DELETE SET NULL, with a
// partial index that holds only the placed groups.
func TestSandboxGroupEnvironmentMigrationPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-env-migration").ID

	if _, err := st.CreateSandboxGroup(ctx, ws, "Nowhere", SandboxGroupRegion, "env-"+strings.Repeat("a", 20), 10, 5); err == nil {
		t.Fatal("a group was created in an environment that does not exist")
	}
	if list := mustSandboxGroups(t, st, ws); len(list) != 0 {
		t.Fatalf("a refused create left %d groups", len(list))
	}

	var nullable string
	if err := st.Pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'sandbox_groups' AND column_name = 'environment_id'`).Scan(&nullable); err != nil || nullable != "YES" {
		t.Fatalf("sandbox_groups.environment_id nullable = %q (%v), want a nullable column", nullable, err)
	}
	var onDelete string
	if err := st.Pool.QueryRow(ctx, `SELECT c.confdeltype::text FROM pg_constraint c
		WHERE c.conrelid = 'sandbox_groups'::regclass AND c.contype = 'f' AND c.confrelid = 'environments'::regclass`).Scan(&onDelete); err != nil || onDelete != "n" {
		t.Fatalf("foreign key to environments has ON DELETE %q (%v), want SET NULL (n)", onDelete, err)
	}
	var def string
	if err := st.Pool.QueryRow(ctx, `SELECT indexdef FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename = 'sandbox_groups' AND indexname = 'sandbox_groups_environment_idx'`).Scan(&def); err != nil ||
		!strings.Contains(def, "(environment_id)") || !strings.Contains(def, "WHERE (environment_id IS NOT NULL)") {
		t.Fatalf("index = %q (%v), want a partial index on environment_id IS NOT NULL", def, err)
	}
}

// w22/m603: a group moves between environments only from where the caller saw
// it. The write answers where the group is afterwards, so a caller whose view
// is stale learns where another writer put it instead of overwriting that;
// another workspace's group, a group being deleted and an environment that
// does not exist change nothing.
func TestSetSandboxGroupEnvironmentPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-move").ID
	other := lifecycleTenant(t, st, "sandbox-group-move-other").ID
	a := sandboxGroupEnvironment(t, st, ws, "a")
	b := sandboxGroupEnvironment(t, st, ws, "b")
	// The first group outside an environment is the default, which no move
	// puts in one (TestTheDefaultSandboxGroupStaysOutOfEnvironmentsPG).
	if _, err := st.CreateSandboxGroup(ctx, ws, "home", SandboxGroupRegion, "", 10, 5); err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateSandboxGroup(ctx, ws, "mover", SandboxGroupRegion, "", 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	read := func() SandboxGroup {
		t.Helper()
		got, err := st.SandboxGroup(ctx, ws, g.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	for _, step := range []struct{ from, to, want string }{
		{"", a.ID, a.ID},   // into an environment
		{a.ID, b.ID, b.ID}, // moved to another
		{a.ID, "", b.ID},   // a stale caller: left where it is
		{b.ID, b.ID, b.ID}, // already there
		{b.ID, "", ""},     // out of it
		{"", "", ""},       // in none, stays in none
		{b.ID, a.ID, ""},   // stale again
	} {
		before := read()
		now, err := st.SetSandboxGroupEnvironment(ctx, ws, g.ID, step.from, step.to)
		after := read()
		if err != nil || now != step.want || after.EnvironmentID != step.want {
			t.Fatalf("move %q → %q = %q, %v (stored %q), want %q", step.from, step.to, now, err, after.EnvironmentID, step.want)
		}
		if moved := before.EnvironmentID != after.EnvironmentID; moved != after.UpdatedAt.After(before.UpdatedAt) {
			t.Errorf("move %q → %q: moved %v but updatedAt %v → %v", step.from, step.to, moved, before.UpdatedAt, after.UpdatedAt)
		}
	}

	if _, err := st.SetSandboxGroupEnvironment(ctx, other, g.ID, "", a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another workspace moving the group = %v, want ErrNotFound", err)
	}
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, g.ID, "", "env-"+strings.Repeat("z", 20)); err == nil {
		t.Fatal("a move into an environment that does not exist was stored")
	}
	if got := read(); got.EnvironmentID != "" {
		t.Fatalf("refused moves left the group in %q", got.EnvironmentID)
	}
	if _, err := st.CreateSandboxGroup(ctx, ws, "doomed", SandboxGroupRegion, "", 10, 5); err != nil {
		t.Fatal(err)
	}
	var doomed string
	for _, sg := range mustSandboxGroups(t, st, ws) {
		if sg.Name == "doomed" {
			doomed = sg.ID
		}
	}
	if _, err := st.MarkSandboxGroupDeleting(ctx, ws, doomed); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, doomed, "", a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("moving a group being deleted = %v, want ErrNotFound", err)
	}
}

// makeOlderDefault makes id the workspace's default directly, as a default
// placed in an environment before round 14 (w2/m1156) is: no write makes a
// group in an environment the default any more.
func makeOlderDefault(t *testing.T, st *PGStore, ws, id string) {
	t.Helper()
	ctx := context.Background()
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET is_default = false WHERE workspace_id = $1 AND id <> $2`, ws, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET is_default = true WHERE workspace_id = $1 AND id = $2`, ws, id); err != nil {
		t.Fatal(err)
	}
}

// w6/299: the workspace's default group is never put in an environment, and
// a group in one is never made the default (Render's add-resources-to-
// environment and set-default-sandbox-group), however the two writes race.
// A default an older write placed stays where it is and may leave.
func TestTheDefaultSandboxGroupStaysOutOfEnvironmentsPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-default-env").ID
	a := sandboxGroupEnvironment(t, st, ws, "a")
	b := sandboxGroupEnvironment(t, st, ws, "b")
	home, err := st.CreateSandboxGroup(ctx, ws, "home", SandboxGroupRegion, "", 10, 5)
	if err != nil || !home.IsDefault {
		t.Fatalf("first group = %+v, %v, want the default", home, err)
	}
	other, err := st.CreateSandboxGroup(ctx, ws, "other", SandboxGroupRegion, "", 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) SandboxGroup {
		t.Helper()
		got, err := st.SandboxGroup(ctx, ws, id)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if now, err := st.SetSandboxGroupEnvironment(ctx, ws, home.ID, "", a.ID); !errors.Is(err, ErrDefaultSandboxGroupInEnvironment) || now != "" {
		t.Fatalf("moving the default into an environment = %q, %v, want ErrDefaultSandboxGroupInEnvironment", now, err)
	}
	if got := read(home.ID); got.EnvironmentID != "" || !got.IsDefault {
		t.Fatalf("the refused move left the default as %+v", got)
	}
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, other.ID, "", a.ID); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := st.SetDefaultSandboxGroup(ctx, ws, other.ID); !errors.Is(err, ErrDefaultSandboxGroupInEnvironment) || changed {
		t.Fatalf("making a group in an environment the default = changed %v, %v, want ErrDefaultSandboxGroupInEnvironment", changed, err)
	}
	if got := read(home.ID); !got.IsDefault {
		t.Fatalf("the refused set-default moved the default off home: %+v", got)
	}

	// A set-default and a move of the same group race: one of them wins and
	// the other is refused, never both.
	for i := range 20 {
		if _, err := st.SetSandboxGroupEnvironment(ctx, ws, other.ID, a.ID, ""); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, home.ID); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, _, err := st.SetDefaultSandboxGroup(ctx, ws, other.ID); err != nil && !errors.Is(err, ErrDefaultSandboxGroupInEnvironment) {
				t.Errorf("round %d: set default: %v", i, err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := st.SetSandboxGroupEnvironment(ctx, ws, other.ID, "", a.ID); err != nil && !errors.Is(err, ErrDefaultSandboxGroupInEnvironment) {
				t.Errorf("round %d: move: %v", i, err)
			}
		}()
		wg.Wait()
		if got := read(other.ID); got.IsDefault == (got.EnvironmentID != "") {
			t.Fatalf("round %d: the race left the group default %v in %q, want exactly one write to win", i, got.IsDefault, got.EnvironmentID)
		}
	}

	// An older placement: the default is already in a. Making it the default
	// again changes nothing; moving it to b is refused; taking it out is not.
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, other.ID, read(other.ID).EnvironmentID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE sandbox_groups SET environment_id = $2 WHERE id = $1`, home.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	makeOlderDefault(t, st, ws, home.ID)
	if g, changed, err := st.SetDefaultSandboxGroup(ctx, ws, home.ID); err != nil || changed || g.EnvironmentID != a.ID {
		t.Fatalf("set default on the placed default = %+v, changed %v, %v, want it unchanged in %s", g, changed, err, a.ID)
	}
	if _, err := st.SetSandboxGroupEnvironment(ctx, ws, home.ID, a.ID, b.ID); !errors.Is(err, ErrDefaultSandboxGroupInEnvironment) {
		t.Fatalf("moving the placed default to another environment = %v, want ErrDefaultSandboxGroupInEnvironment", err)
	}
	if now, err := st.SetSandboxGroupEnvironment(ctx, ws, home.ID, a.ID, ""); err != nil || now != "" {
		t.Fatalf("taking the placed default out = %q, %v, want it in none", now, err)
	}
}

func TestMarkSandboxGroupDeletingGuarded(t *testing.T) {
	st := openLifecyclePG(t)
	ctx := context.Background()
	ws := lifecycleTenant(t, st, "sbg-guard").ID

	if _, err := st.CreateSandboxGroup(ctx, ws, "primary", SandboxGroupRegion, "", 10, 5); err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateSandboxGroup(ctx, ws, "guarded", SandboxGroupRegion, "", 10, 5)
	if err != nil {
		t.Fatal(err)
	}

	// Guard on empty group observes hasCredentials=false; returning an error rolls back.
	sentinel := errors.New("guard-refused")
	var seenCreds bool
	_, err = st.MarkSandboxGroupDeletingGuarded(ctx, ws, g.ID, func(_ context.Context, _ SandboxGroup, hasCreds bool) error {
		seenCreds = hasCreds
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("guard refusal = %v, want sentinel verbatim", err)
	}
	if seenCreds {
		t.Fatal("empty group reported hasCredentials=true")
	}
	if _, err := st.SandboxGroup(ctx, ws, g.ID); err != nil {
		t.Fatalf("group became invisible after guard refusal: %v", err)
	}

	// Add a credential: guard observes hasCredentials=true and refusal keeps group & credential intact.
	cfg := SandboxCredentialConfig{
		Domain:    "api.example.invalid",
		Enabled:   true,
		Injection: SandboxCredentialInjection{Type: "header", Name: "Authorization", Template: "${SECRET}"},
	}
	if _, _, err := st.CreateSandboxGroupCredential(ctx, ws, g.ID, "cred-1", func(_ context.Context, salt []byte) (SandboxCredentialPreparedWrite, error) {
		return SandboxCredentialPreparedWrite{
			Config:      cfg,
			UpdatedBy:   "usr-admin",
			Fingerprint: SandboxCredentialFingerprint(salt, cfg, "val"),
			SecretRef:   SandboxCredentialSecretRef(salt, "val"),
			SecretBytes: 3,
		}, nil
	}); err != nil {
		t.Fatalf("create credential: %v", err)
	}

	_, err = st.MarkSandboxGroupDeletingGuarded(ctx, ws, g.ID, func(_ context.Context, _ SandboxGroup, hasCreds bool) error {
		seenCreds = hasCreds
		return sentinel
	})
	if !errors.Is(err, sentinel) || !seenCreds {
		t.Fatalf("guard with cred = (err=%v, seenCreds=%v), want (sentinel, true)", err, seenCreds)
	}
	if creds, err := st.ListSandboxGroupCredentials(ctx, ws, g.ID); err != nil || len(creds) != 1 {
		t.Fatalf("credentials after guard refusal = %d, %v, want 1", len(creds), err)
	}

	// Passing guard marks deleting_at and hides the group from reads.
	if _, err := st.MarkSandboxGroupDeletingGuarded(ctx, ws, g.ID, func(_ context.Context, _ SandboxGroup, hasCreds bool) error {
		if !hasCreds {
			return errors.New("expected hasCreds=true")
		}
		return nil
	}); err != nil {
		t.Fatalf("passing guard = %v, want nil", err)
	}
	if _, err := st.SandboxGroup(ctx, ws, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("group still visible after passing guard: %v", err)
	}
}

// w33/m1060 t003/t006: UpdateSandboxGroup and SetSandboxGroupLimit preserve
// updated_at on no-ops, combined rename + limit executes atomically (a name
// collision rolls back concurrency_limit too), and SetDefaultSandboxGroup
// reports changed=false when the group is already default.
func TestUpdateSandboxGroupAtomicAndNoOpPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ws := lifecycleTenant(t, st, "sandbox-group-atomic-update").ID

	alpha, err := st.CreateSandboxGroup(ctx, ws, "alpha", SandboxGroupRegion, "", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	beta, err := st.CreateSandboxGroup(ctx, ws, "beta", SandboxGroupRegion, "", 10, 10)
	if err != nil {
		t.Fatal(err)
	}

	// 1. SetSandboxGroupLimit and UpdateSandboxGroup with unchanged values leave updated_at untouched.
	sameLimit := 10
	sameName := "alpha"
	g, changed, err := st.UpdateSandboxGroup(ctx, ws, alpha.ID, nil, &sameLimit)
	if err != nil || changed || !g.UpdatedAt.Equal(alpha.UpdatedAt) {
		t.Fatalf("no-op limit UpdateSandboxGroup = (changed=%v, updatedAt=%v, err=%v), want (false, %v, nil)", changed, g.UpdatedAt, err, alpha.UpdatedAt)
	}
	g, changed, err = st.UpdateSandboxGroup(ctx, ws, alpha.ID, &sameName, &sameLimit)
	if err != nil || changed || !g.UpdatedAt.Equal(alpha.UpdatedAt) {
		t.Fatalf("no-op combined UpdateSandboxGroup = (changed=%v, updatedAt=%v, err=%v), want (false, %v, nil)", changed, g.UpdatedAt, err, alpha.UpdatedAt)
	}
	g2, err := st.SetSandboxGroupLimit(ctx, ws, alpha.ID, 10)
	if err != nil || !g2.UpdatedAt.Equal(alpha.UpdatedAt) {
		t.Fatalf("no-op SetSandboxGroupLimit = (updatedAt=%v, err=%v), want (%v, nil)", g2.UpdatedAt, err, alpha.UpdatedAt)
	}

	// 2. Combined rename + limit updates both columns atomically and advances updated_at.
	newName := "gamma"
	newLimit := 4
	updated, changed, err := st.UpdateSandboxGroup(ctx, ws, alpha.ID, &newName, &newLimit)
	if err != nil || !changed || updated.Name != "gamma" || updated.ConcurrencyLimit != 4 || !updated.UpdatedAt.After(alpha.UpdatedAt) {
		t.Fatalf("combined update = (%+v, changed=%v, err=%v), want gamma/4/changed=true with later updatedAt", updated, changed, err)
	}

	// 3. Combined rename to a taken name + new limit rolls back BOTH columns atomically.
	takenName := "beta"
	collidingLimit := 9
	if _, changed, err := st.UpdateSandboxGroup(ctx, ws, alpha.ID, &takenName, &collidingLimit); !errors.Is(err, ErrSandboxGroupNameTaken) || changed {
		t.Fatalf("colliding combined update = (changed=%v, err=%v), want (false, ErrSandboxGroupNameTaken)", changed, err)
	}
	reloaded, err := st.SandboxGroup(ctx, ws, alpha.ID)
	if err != nil || reloaded.Name != "gamma" || reloaded.ConcurrencyLimit != 4 || !reloaded.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("after colliding combined update, group = %+v (%v), want unchanged gamma/4 at %v", reloaded, err, updated.UpdatedAt)
	}

	// 4. SetDefaultSandboxGroup reports changed=false on current default, changed=true on swap.
	defNoOp, changed, err := st.SetDefaultSandboxGroup(ctx, ws, alpha.ID)
	if err != nil || changed || !defNoOp.IsDefault || !defNoOp.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("no-op SetDefaultSandboxGroup = (%+v, changed=%v, err=%v), want unchanged", defNoOp, changed, err)
	}
	defSwap, changed, err := st.SetDefaultSandboxGroup(ctx, ws, beta.ID)
	if err != nil || !changed || !defSwap.IsDefault {
		t.Fatalf("real SetDefaultSandboxGroup = (%+v, changed=%v, err=%v), want changed=true", defSwap, changed, err)
	}
}
