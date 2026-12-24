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
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/870: migration 0450 keeps a deleted cron job's finished runs on every
// deletion path, whatever code deletes the row, and nothing for any other
// type. They go with the retired record, with a rolled-back create and with
// the workspace.
func TestRetiredCronRunsPG(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	create := func(name, typ string) App {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Type: typ, Image: "busybox:1", Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatalf("CreateApp %s: %v", name, err)
		}
		// Thirty-second runs: the second has only its Job's start, as before
		// w35/m934, and the last ended before any hour still owed.
		facts := recordedRun(app.ID, "old-style", now.Add(-20*time.Minute), appv1alpha1.CronRunSucceeded, true)
		facts = append(facts, recordedRun(app.ID, "too-old", now.Add(-60*time.Hour), appv1alpha1.CronRunSucceeded, true)...)
		facts = append(facts, cronRunFactsWithImage(app.ID, appv1alpha1.CronRun{Name: "waited", Status: appv1alpha1.CronRunSucceeded, ContainerStartTracked: true,
			StartedAt:          now.Add(-10 * time.Minute).Format(time.RFC3339),
			ContainerStartedAt: now.Add(-7 * time.Minute).Format(time.RFC3339),
			FinishedAt:         now.Add(-6 * time.Minute).Format(time.RFC3339)}, "")...)
		if err := st.InsertServiceEventFacts(ctx, facts); err != nil {
			t.Fatal(err)
		}
		return app
	}
	ran := func(app App) map[string]time.Duration {
		t.Helper()
		runs, err := st.CronRunsOverlapping(ctx, app.ID, now.Add(-100*time.Hour), now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]time.Duration{}
		for _, run := range runs {
			out[run.Name] = run.FinishedAt.Sub(run.StartedAt)
		}
		return out
	}
	kept := func(app App) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM usage_retired_cron_runs WHERE app_id = $1`, app.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// A plain row delete, as an older bex-api or a cascade does it.
	cron := create("cron", appv1alpha1.TypeCronJob)
	if err := st.DeleteApp(ctx, cron.ID); err != nil {
		t.Fatal(err)
	}
	if got := ran(cron); len(got) != 2 || got["old-style"] != 30*time.Second || got["waited"] != time.Minute {
		t.Fatalf("a deleted cron job's runs = %v, want old-style 30s and waited 1m", got)
	}

	web := create("web", appv1alpha1.TypeWebService)
	if err := st.DeleteApp(ctx, web.ID); err != nil {
		t.Fatal(err)
	}
	rolled := create("rolled-back", appv1alpha1.TypeCronJob)
	if err := st.RollbackAppCreation(ctx, rolled.ID); err != nil {
		t.Fatal(err)
	}
	live := create("live", appv1alpha1.TypeCronJob)
	inFlight := []appv1alpha1.CronRun{{Name: "in-flight", StartedAt: now.Add(-time.Minute).Format(time.RFC3339), Status: appv1alpha1.CronRunRunning}}
	if err := st.RecordRetiredCronRuns(ctx, live.ID, inFlight); err != nil {
		t.Fatal(err)
	}
	for _, app := range []App{web, rolled, live} {
		if n := kept(app); n != 0 {
			t.Errorf("%s kept %d runs, want none", app.Name, n)
		}
	}

	prune := func() {
		t.Helper()
		if _, err := st.PruneRetiredUsageResources(ctx, time.Now().Add(-50*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	prune()
	if n := kept(cron); n != 2 {
		t.Fatalf("a prune inside the catch-up window left %d runs, want 2", n)
	}
	if _, err := pool.Exec(ctx, `UPDATE usage_retired_resources SET retired_at = now() - interval '3 days' WHERE resource_id = $1`, cron.ID); err != nil {
		t.Fatal(err)
	}
	prune()
	if n := kept(cron); n != 0 {
		t.Fatalf("%d runs outlived their retired record", n)
	}

	if err := st.DeleteTenant(ctx, tenant.ID); err != nil {
		t.Fatalf("DeleteTenant with a cron job: %v", err)
	}
	if n := kept(live); n != 2 {
		t.Fatalf("the workspace cascade kept %d runs, want 2", n)
	}
	prune()
	if n := kept(live); n != 0 {
		t.Fatalf("%d runs of a deleted workspace survived the prune", n)
	}
}

// Migration 0450 down and up again, with a delete working on both sides.
func TestRetiredCronRunsMigrationDownUpPG(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "cron", Type: appv1alpha1.TypeCronJob, Image: "busybox:1", Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, step := range []string{"down", "up"} {
		sql, err := migrationsFS.ReadFile("migrations/0450_retired_cron_runs." + step + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if _, err := tx.Exec(ctx, `SAVEPOINT before_delete`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM apps WHERE id = $1`, app.ID); err != nil {
			t.Fatalf("delete after %s: %v", step, err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_delete`); err != nil {
			t.Fatal(err)
		}
	}
}
