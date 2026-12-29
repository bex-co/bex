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
	"reflect"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestPGReclaimKeepsAnEnvironmentWithAccessSettings: the disconnect sweep
// leaves an empty environment that is protected, isolated or IP-restricted as
// it is, and so its project. One with the settings a create gives goes.
func TestPGReclaimKeepsAnEnvironmentWithAccessSettings(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	var pairs []GroupingPair
	var kept []Environment
	var bare Environment
	for _, c := range []struct {
		project  string
		status   string
		isolated bool
		rules    []core.IPAllowListEntry
	}{
		{"protected", core.ProtectedStatusProtected, false, core.DefaultEnvironmentAllowList()},
		{"isolated", core.ProtectedStatusUnprotected, true, core.DefaultEnvironmentAllowList()},
		{"allow-listed", core.ProtectedStatusUnprotected, false, []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}},
		{"deny-all", core.ProtectedStatusUnprotected, false, []core.IPAllowListEntry{}},
		{"bare", core.ProtectedStatusUnprotected, false, core.DefaultEnvironmentAllowList()},
	} {
		project, err := f.s.CreateProject(ctx, f.ten.ID, c.project)
		if err != nil {
			t.Fatal(err)
		}
		e, err := f.s.CreateEnvironment(ctx, project.ID, f.ten.ID, "live")
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.SetEnvironmentACL(ctx, e.ID, c.status, c.isolated, c.rules); err != nil {
			t.Fatal(err)
		}
		if e, err = f.s.GetEnvironment(ctx, e.ID); err != nil {
			t.Fatal(err)
		}
		if c.project == "bare" {
			bare = e
		} else {
			kept = append(kept, e)
		}
		pairs = append(pairs, GroupingPair{Project: c.project, Environment: "live"})
	}

	environments, projects, err := f.s.ReclaimEmptyBlueprintGroupings(ctx, f.ten.ID, pairs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(environments) != 1 || environments[0].ID != bare.ID {
		t.Errorf("removed environments = %+v, want the bare one alone", environments)
	}
	if len(projects) != 1 || projects[0].ID != bare.ProjectID {
		t.Errorf("removed projects = %+v, want the bare one's alone", projects)
	}
	for _, want := range kept {
		if got, err := f.s.GetEnvironment(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("after the reclaim = %+v, %v; want it as it was: %+v", got, err, want)
		}
	}
}

// TestPGReclaimSeesAnEnvironmentAConcurrentCreateCommits: a sweep that meets a
// transaction creating an environment in the project it would remove waits for
// it, and keeps the project with the environment in it.
func TestPGReclaimSeesAnEnvironmentAConcurrentCreateCommits(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	project, err := f.s.CreateProject(ctx, f.ten.ID, "busy")
	if err != nil {
		t.Fatal(err)
	}

	creator, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = creator.Rollback(ctx) }()
	created, err := createEnvironment(ctx, creator, project.ID, f.ten.ID, "live")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, _, err := f.s.ReclaimEmptyBlueprintGroupings(ctx, f.ten.ID, []GroupingPair{{Project: "busy", Environment: "old"}}, nil, nil)
		done <- err
	}()
	f.awaitLockWait(t)
	if err := creator.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if _, err := f.s.GetEnvironment(ctx, created.ID); err != nil {
		t.Errorf("the created environment = %v, want it kept", err)
	}
}

// TestPGProjectsMadeInOneTransactionKeepTheirOrder: projects a Blueprint makes
// in one transaction share created_at, and renaming the first of them leaves
// the listing's order as it was.
func TestPGProjectsMadeInOneTransactionKeepTheirOrder(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	if err := f.s.RunGroupingTx(ctx, func(g GroupingStore) error {
		for _, name := range []string{"alpha", "beta", "gamma"} {
			if _, err := g.CreateProject(ctx, f.ten.ID, name); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	listed := func() []string {
		t.Helper()
		projects, err := f.s.ListProjects(ctx, f.ten.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range projects {
			out = append(out, p.ID)
		}
		return out
	}
	before := listed()
	if len(before) != 4 || before[0] != f.proj.ID {
		t.Fatalf("projects = %v, want the fixture's %s and then the three made together", before, f.proj.ID)
	}
	if err := f.s.RenameProject(ctx, before[1], "renamed"); err != nil {
		t.Fatal(err)
	}
	if after := listed(); !slices.Equal(after, before) {
		t.Errorf("projects after renaming %s = %v, want the order before it, %v", before[1], after, before)
	}
}
