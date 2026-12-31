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
	"testing"
	"time"
)

// first_applied_at says when a Blueprint's whole file was first applied. Every
// reader answers it, a failure never sets it, and what set it first stands
// (w8-routine/603).
func TestBlueprintFirstAppliedAtPG(t *testing.T) {
	st := openLifecyclePG(t)
	ctx := t.Context()
	tenant := lifecycleTenant(t, st, "applied")
	now := time.Now().UTC().Truncate(time.Microsecond)
	// applied is the stamp by every reader, which must agree.
	applied := func(t *testing.T, id string) *time.Time {
		t.Helper()
		got, err := st.GetBlueprint(ctx, id, tenant.ID)
		if err != nil {
			t.Fatal(err)
		}
		same := func(reader string, b Blueprint) {
			if (b.FirstAppliedAt == nil) != (got.FirstAppliedAt == nil) || b.FirstAppliedAt != nil && !b.FirstAppliedAt.Equal(*got.FirstAppliedAt) {
				t.Errorf("%s reads first_applied_at %v, GetBlueprint %v", reader, b.FirstAppliedAt, got.FirstAppliedAt)
			}
		}
		listed, err := st.ListBlueprints(ctx, tenant.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range listed {
			if b.ID == id {
				same("ListBlueprints", b)
			}
		}
		updated, err := st.UpdateBlueprint(ctx, id, tenant.ID, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		same("UpdateBlueprint", updated)
		return got.FirstAppliedAt
	}
	settle := func(t *testing.T, id, state string, at time.Time) Blueprint {
		t.Helper()
		before := applied(t, id)
		b, run, err := st.AdmitBlueprintSyncRun(ctx, id, tenant.ID, BlueprintSync{State: BlueprintSyncStateRunning, StartedAt: at})
		if err != nil {
			t.Fatal(err)
		}
		// What a sync reads of its Blueprint, which decides what it asks for.
		staged, err := st.StageBlueprintManifest(ctx, id, tenant.ID, b.ExecutionGeneration, run.ID, "services: []")
		if err != nil {
			t.Fatal(err)
		}
		if (b.FirstAppliedAt == nil) != (before == nil) || (staged.FirstAppliedAt == nil) != (before == nil) {
			t.Errorf("admitted with first_applied_at %v and staged with %v, want %v", b.FirstAppliedAt, staged.FirstAppliedAt, before)
		}
		done, err := st.CompleteBlueprintSync(ctx, id, tenant.ID, run.ID, b.ExecutionGeneration, state, at, nil)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	planned := func(t *testing.T, name string) string {
		t.Helper()
		b, err := st.CreatePlannedBlueprint(ctx, Blueprint{TenantID: tenant.ID, Name: name, Repo: "example/" + name, Branch: "main", Path: "render.yaml", AutoSync: true})
		if err != nil || b.FirstAppliedAt != nil {
			t.Fatalf("a planned Blueprint = %+v, %v; want nothing applied", b, err)
		}
		return b.ID
	}

	t.Run("the first success sets it, and only that", func(t *testing.T) {
		id := planned(t, "sync")
		for range 2 {
			if b := settle(t, id, BlueprintSyncStateError, now); b.FirstAppliedAt != nil || b.Status != BlueprintStatusError {
				t.Fatalf("after a failed sync = %+v, want nothing applied", b)
			}
		}
		if at := applied(t, id); at != nil {
			t.Errorf("a failed sync set %v", at)
		}
		if b := settle(t, id, BlueprintSyncStateSuccess, now); b.FirstAppliedAt == nil || !b.FirstAppliedAt.Equal(now) {
			t.Errorf("after a success = %v, want %v", b.FirstAppliedAt, now)
		}
		settle(t, id, BlueprintSyncStateError, now.Add(time.Hour))
		settle(t, id, BlueprintSyncStateSuccess, now.Add(2*time.Hour))
		if at := applied(t, id); at == nil || !at.Equal(now) {
			t.Errorf("after later syncs = %v, want still %v", at, now)
		}
	})
	t.Run("a plan that finds nothing to change", func(t *testing.T) {
		for _, first := range []string{"", BlueprintSyncStateError} {
			id := planned(t, "settled"+first)
			if first != "" {
				settle(t, id, first, now)
			}
			if b, err := st.SettleNoChangesPlan(ctx, id, tenant.ID, "services: []"); err != nil || b.FirstAppliedAt == nil {
				t.Errorf("settled = %+v, %v; want it applied", b, err)
			}
		}
	})
	t.Run("a direct deploy", func(t *testing.T) {
		deploy := func(name string) Blueprint {
			b, err := st.UpsertBlueprint(ctx, Blueprint{TenantID: tenant.ID, Name: name, Repo: "example/" + name, Branch: "main", Manifest: "services: []", Status: BlueprintStatusInSync})
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		if b := deploy("registered"); b.FirstAppliedAt == nil {
			t.Error("the Blueprint it registers has nothing applied")
		}
		failed := planned(t, "failed")
		settle(t, failed, BlueprintSyncStateError, now)
		if b := deploy("failed"); b.ID != failed || b.FirstAppliedAt == nil {
			t.Errorf("a Blueprint whose first sync failed = %+v, want it applied", b)
		}
		waiting := planned(t, "waiting")
		if b := deploy("waiting"); b.ID != waiting || b.FirstAppliedAt != nil {
			t.Errorf("a Blueprint that waits for its first approval = %+v, want nothing applied", b)
		}
	})
	t.Run("a one-step create", func(t *testing.T) {
		b, run, err := st.AdmitBlueprintCreate(ctx, Blueprint{TenantID: tenant.ID, Name: "create", Repo: "example/create", Branch: "main", AutoSync: true},
			BlueprintSync{State: BlueprintSyncStateRunning, StartedAt: now}, "")
		if err != nil || b.FirstAppliedAt != nil {
			t.Fatalf("admitted = %+v, %v; want nothing applied", b, err)
		}
		if b, err = st.CompleteBlueprintSync(ctx, b.ID, tenant.ID, run.ID, b.ExecutionGeneration, BlueprintSyncStateSuccess, now, nil); err != nil || b.FirstAppliedAt == nil {
			t.Errorf("completed = %+v, %v; want it applied", b, err)
		}
	})
}

// Migration 0486 leaves an existing Blueprint an update unless its own history
// shows that its first sync failed.
func TestBlueprintFirstAppliedMigrationPG(t *testing.T) {
	ctx := t.Context()
	db, m := databaseAt(t, ctx, 485)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const tenant = "tea-a"
	exec(`INSERT INTO tenants (id, name, plan) VALUES ($1, $1, 'hobby')`, tenant)
	made := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	type run struct {
		state string
		after time.Duration // of the Blueprint's creation
		plan  bool          // it was planned, with actions
	}
	const minute = time.Minute
	cases := map[string]struct {
		status    string
		noChanges bool
		runs      []run
		want      time.Duration // since made; -1 for nothing applied
	}{
		"waits for its first approval":           {status: "created", runs: []run{{"created", minute, true}}, want: -1},
		"its approval was refused before writes": {status: "created", runs: []run{{"error", minute, true}}, want: -1},
		"synced":                                 {status: "in_sync", runs: []run{{"success", minute, false}, {"success", 2 * minute, false}}, want: minute},
		"synced, then failed":                    {status: "error", runs: []run{{"success", minute, true}, {"error", 2 * minute, true}}, want: minute},
		"its create failed":                      {status: "error", runs: []run{{"error", 0, false}}, want: -1},
		"its create failed, auto-sync turned":    {status: "in_sync", runs: []run{{"error", 0, false}}, want: -1},
		"its create still runs":                  {status: "syncing", runs: []run{{"running", 0, false}}, want: -1},
		"its create failed, a push finished it":  {status: "in_sync", runs: []run{{"error", 0, false}, {"success", minute, false}}, want: minute},
		"its first approval failed":              {status: "paused", runs: []run{{"error", minute, true}}, want: -1},
		"a plan found nothing to change":         {status: "in_sync", noChanges: true, want: 3 * minute},
		"a deploy registered it without a run":   {status: "paused", want: 5 * minute},
		"registered so, and a push failed":       {status: "error", runs: []run{{"error", minute, false}}, want: 5 * minute},
	}
	for name, tc := range cases {
		exec(`INSERT INTO blueprints (id, tenant_id, name, repo, branch, manifest, status, created_at, last_sync_at) VALUES ($1, $2, $1, $1, 'main', '', $3, $4, $5)`,
			name, tenant, tc.status, made, made.Add(5*minute))
		if tc.noChanges {
			exec(`UPDATE blueprints SET no_changes_planned_at = $2 WHERE id = $1`, name, made.Add(3*minute))
		}
		for i, r := range tc.runs {
			at := made.Add(r.after)
			exec(`INSERT INTO blueprint_syncs (id, blueprint_id, commit_id, state, started_at, completed_at, created_at) VALUES ($1::text || $2::int, $1, '', $3, $4, $4, $4)`,
				name, i, r.state, at)
			if r.plan {
				exec(`UPDATE blueprint_syncs SET plan_path = 'render.yaml', plan_actions = '[]' WHERE id = $1::text || $2::int`, name, i)
			}
		}
	}
	if err := m.Migrate(486); err != nil {
		t.Fatal(err)
	}
	for name, tc := range cases {
		var got *time.Time
		if err := db.QueryRow(ctx, `SELECT first_applied_at FROM blueprints WHERE id = $1`, name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if tc.want < 0 && got != nil || tc.want >= 0 && (got == nil || !got.Equal(made.Add(tc.want))) {
			t.Errorf("%s: first_applied_at = %v, want %v after %v (-1ns: none)", name, got, tc.want, made)
		}
	}
}
