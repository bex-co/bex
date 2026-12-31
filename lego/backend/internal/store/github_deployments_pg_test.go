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
	"fmt"
	"slices"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// gitHubDeploymentWorkspace is a workspace with one Blueprint.
func gitHubDeploymentWorkspace(t *testing.T) (*PGStore, string, string) {
	t.Helper()
	st, ctx := newReplayTestStore(t), context.Background()
	tenant, err := st.CreateTenant(ctx, "ghd-"+ids.New(ids.Owner), PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(ctx, tenant.ID) })
	bp, err := st.UpsertBlueprint(ctx, Blueprint{TenantID: tenant.ID, Name: "shop", Repo: "https://github.com/acme/" + tenant.ID, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return st, tenant.ID, bp.ID
}

// gitHubDeploymentDeploy adds a service and one deploy of it, and returns the
// deploy's id.
func gitHubDeploymentDeploy(t *testing.T, st *PGStore, a App, blueprintID, status string, startedAt, finishedAt *time.Time) string {
	t.Helper()
	ctx := context.Background()
	a.Branch = "main"
	app, err := st.CreateApp(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if blueprintID != "" {
		if err := st.ClaimBlueprintResource(ctx, a.TenantID, BlueprintClaimService, app.Name, blueprintID, ""); err != nil {
			t.Fatal(err)
		}
	}
	id := ids.New(ids.Deploy)
	if _, err := st.Pool.Exec(ctx, `DELETE FROM deploys WHERE app_id = $1`, app.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `INSERT INTO deploys (id, app_id, trigger, image, generation, status, started_at, finished_at)
		VALUES ($1, $2, 'api', '', 1, $3, $4, $5)`, id, app.ID, status, startedAt, finishedAt); err != nil {
		t.Fatal(err)
	}
	return id
}

func gitHubDeploymentRows(t *testing.T, st *PGStore, tenantID string) []string {
	t.Helper()
	rows, err := st.Pool.Query(context.Background(), `SELECT deploy_id FROM github_deployments WHERE tenant_id = $1`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// Which deploys get a record (w8-routine/m999): a started one of a Blueprint's
// service that builds from a repository, running or just ended.
func TestPGOpenGitHubDeployments(t *testing.T) {
	st, tenantID, blueprintID := gitHubDeploymentWorkspace(t)
	now := time.Now()
	since := now.Add(-time.Hour)
	recent, old := now.Add(-time.Minute), now.Add(-2*time.Hour)
	var want []string
	for i, tc := range []struct {
		name              string
		app               App
		unclaimed         bool
		status            string
		started, finished *time.Time
		opens             bool
	}{
		{name: "building", status: DeployBuildInProgress, started: &recent, opens: true},
		{name: "starting", status: DeployUpdateInProgress, started: &recent, opens: true},
		{name: "live", status: DeployLive, started: &recent, finished: &recent, opens: true},
		{name: "live, its start unseen", status: DeployLive, finished: &recent, opens: true},
		{name: "failed", status: DeployBuildFailed, started: &recent, finished: &recent, opens: true},
		{name: "canceled while it built", status: DeployCanceled, started: &recent, finished: &recent, opens: true},
		{name: "a static site", app: App{Type: appv1alpha1.TypeStaticSite}, status: DeployLive, started: &recent, finished: &recent, opens: true},
		{name: "a worker", app: App{Type: appv1alpha1.TypeBackgroundWorker}, status: DeployLive, started: &recent, finished: &recent, opens: true},
		{name: "created", status: DeployCreated},
		{name: "queued", status: DeployQueued},
		{name: "canceled before it started", status: DeployCanceled, finished: &recent},
		{name: "ended long ago", status: DeployLive, started: &old, finished: &old},
		{name: "a cron job", app: App{Type: appv1alpha1.TypeCronJob}, status: DeployLive, started: &recent, finished: &recent},
		{name: "a prebuilt image", app: App{Image: "nginx:1"}, status: DeployLive, started: &recent, finished: &recent},
		{name: "no Blueprint", unclaimed: true, status: DeployLive, started: &recent, finished: &recent},
	} {
		a := tc.app
		a.TenantID, a.Name = tenantID, fmt.Sprintf("s%d-%s", i, ids.New(ids.Owner)[4:12])
		if a.Image == "" {
			a.Repo = "https://github.com/acme/" + tenantID
		}
		owner := blueprintID
		if tc.unclaimed {
			owner = ""
		}
		id := gitHubDeploymentDeploy(t, st, a, owner, tc.status, tc.started, tc.finished)
		if tc.opens {
			want = append(want, id)
		}
		if err := st.OpenGitHubDeployments(context.Background(), now, since); err != nil {
			t.Fatal(err)
		}
		slices.Sort(want)
		if got := gitHubDeploymentRows(t, st, tenantID); !slices.Equal(got, want) {
			t.Fatalf("%s: rows = %v, want %v", tc.name, got, want)
		}
	}
}

// A claim holds a row for its lease, and a save after it ran out, by a replica
// that was held up, changes nothing.
func TestPGClaimGitHubDeploymentsLeases(t *testing.T) {
	st, tenantID, blueprintID := gitHubDeploymentWorkspace(t)
	ctx, now := context.Background(), time.Now()
	id := gitHubDeploymentDeploy(t, st, App{TenantID: tenantID, Name: "web", Repo: "https://github.com/acme/" + tenantID}, blueprintID,
		DeployBuildInProgress, &now, nil)
	if err := st.OpenGitHubDeployments(ctx, now, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	claim := func(at time.Time) *GitHubDeployment {
		t.Helper()
		rows, err := st.ClaimGitHubDeployments(ctx, at, at.Add(time.Minute), 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.DeployID == id {
				return &row
			}
		}
		return nil
	}
	save := func(row *GitHubDeployment, next time.Time, closed bool) bool {
		t.Helper()
		held, err := st.SaveGitHubDeployment(ctx, row, next, closed)
		if err != nil {
			t.Fatal(err)
		}
		return held
	}

	first := claim(now)
	if first == nil || first.DeployStatus != DeployBuildInProgress || first.GitHubID != 0 || !first.SentAt.IsZero() {
		t.Fatalf("claimed = %+v", first)
	}
	if again := claim(now.Add(59 * time.Second)); again != nil {
		t.Fatal("claimed again within the lease")
	}
	second := claim(now.Add(time.Minute))
	if second == nil {
		t.Fatal("not claimed after the lease")
	}
	first.GitHubID = 1
	if save(first, time.Time{}, false) {
		t.Fatal("a save after the lease ran out was kept")
	}

	// The deploy still runs: once GitHub knows, there is nothing to write.
	second.GitHubID, second.SentAt, second.State = 7_000_000_000+now.UnixNano()%1_000_000_000, now, "in_progress"
	if !save(second, time.Time{}, false) || !save(second, now, false) {
		t.Fatal("the claim that holds the lease could not save twice")
	}
	if row := claim(now.Add(2 * time.Minute)); row != nil {
		t.Fatalf("a running deploy's record is due: %+v", row)
	}
	if known, err := st.KnownGitHubDeployments(ctx, []int64{second.GitHubID, 1}); err != nil || len(known) != 1 || !known[second.GitHubID] {
		t.Fatalf("known = %v, %v", known, err)
	}

	if _, err := st.TransitionDeploy(ctx, id, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	ended := claim(now.Add(2 * time.Minute))
	if ended == nil || ended.DeployStatus != DeployLive || ended.State != "in_progress" || ended.GitHubID != second.GitHubID {
		t.Fatalf("ended = %+v", ended)
	}
	ended.State, ended.Live = "success", true
	if !save(ended, now, true) {
		t.Fatal("not closed")
	}
	if row := claim(now.Add(24 * time.Hour)); row != nil {
		t.Fatalf("a closed row was claimed: %+v", row)
	}

	// Retention spares the live record until a newer one takes over.
	prune := func() []string {
		t.Helper()
		if err := st.PruneGitHubDeployments(ctx, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return gitHubDeploymentRows(t, st, tenantID)
	}
	if got := prune(); !slices.Equal(got, []string{id}) {
		t.Fatalf("pruned the live record: %v", got)
	}
	newer := ids.New(ids.Deploy)
	if _, err := st.Pool.Exec(ctx, `INSERT INTO github_deployments (deploy_id, app_id, tenant_id, next_attempt_at) VALUES ($1, $2, $3, $4)`,
		newer, ended.AppID, tenantID, now); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ClaimGitHubDeployments(ctx, now, now.Add(time.Minute), 1000)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(rows, func(row GitHubDeployment) bool { return row.DeployID == newer })
	if at < 0 || rows[at].DeployStatus != "" {
		t.Fatalf("a record whose deploy is gone = %+v", rows)
	}
	rows[at].State, rows[at].Live = "success", true
	if !save(&rows[at], now, true) {
		t.Fatal("not closed")
	}
	if got := prune(); !slices.Equal(got, []string{newer}) {
		t.Fatalf("after a newer success, rows = %v, want %s alone", got, newer)
	}
}

// GitHub reads an environment's newest record as its present one, so a
// service's records begin in the order of its deploys.
func TestPGClaimGitHubDeploymentsInDeployOrder(t *testing.T) {
	st, tenantID, _ := gitHubDeploymentWorkspace(t)
	ctx, now := context.Background(), time.Now()
	for _, tc := range []struct {
		name, older string // older is what the older deploy's row reads
		claims      bool
	}{
		{"another replica creates the older one", "github_id = NULL", false},
		{"the older one exists", "github_id = 6000000000 + (random() * 1e9)::bigint", true},
		{"the older one is failing", "failures = 1", true},
		{"the older one was given up", "closed_at = now()", true},
		{"the older one is another service's", "app_id = 'srv-other'", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := ids.New(ids.Service)
			older, newer := ids.New(ids.Deploy), ids.New(ids.Deploy)
			for id, due := range map[string]time.Time{older: now.Add(time.Minute), newer: now} {
				if _, err := st.Pool.Exec(ctx, `INSERT INTO github_deployments (deploy_id, app_id, tenant_id, next_attempt_at) VALUES ($1, $2, $3, $4)`,
					id, app, tenantID, due); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := st.Pool.Exec(ctx, `UPDATE github_deployments SET `+tc.older+` WHERE deploy_id = $1`, older); err != nil {
				t.Fatal(err)
			}
			rows, err := st.ClaimGitHubDeployments(ctx, now, now.Add(time.Hour), 1000)
			if err != nil {
				t.Fatal(err)
			}
			claimed := slices.ContainsFunc(rows, func(row GitHubDeployment) bool { return row.DeployID == newer })
			if claimed != tc.claims {
				t.Fatalf("the newer one claimed = %v, want %v", claimed, tc.claims)
			}
		})
	}
}

// A database's record is due when it is opened, once the database has been
// available, and once a delete of it is recorded (w8-routine/602).
func TestPGClaimGitHubDeploymentsOfADatabase(t *testing.T) {
	st, tenantID, _ := gitHubDeploymentWorkspace(t)
	ctx, now := context.Background(), time.Now()
	id := ids.New(ids.Postgres)
	t.Cleanup(func() {
		_, _ = st.Pool.Exec(ctx, `DELETE FROM usage_retired_resources WHERE workspace_id = $1`, tenantID)
	})
	open := func() []string {
		t.Helper()
		if err := st.OpenDatabaseGitHubDeployment(ctx, GitHubDeployment{DeployID: id, TenantID: tenantID, Repo: "acme/shop",
			Environment: "main - orders", Ref: "main", LogURL: "https://dashboard.bex.co/d/" + id}, now); err != nil {
			t.Fatal(err)
		}
		return gitHubDeploymentRows(t, st, tenantID)
	}
	if got := open(); len(got) != 0 {
		t.Fatalf("with no GitHub connection, rows = %v", got)
	}
	if _, err := st.BindGitConnection(ctx, GitConnection{WorkspaceID: tenantID, InstallationID: now.UnixNano(), AccountLogin: "acme"}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if got := open(); !slices.Equal(got, []string{id}) {
		t.Fatalf("rows = %v, want %s", got, id)
	}

	at := now
	claim := func() *GitHubDeployment {
		t.Helper()
		if err := st.OpenGitHubDeployments(ctx, at, at.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		rows, err := st.ClaimGitHubDeployments(ctx, at, at.Add(time.Minute), 1000)
		if err != nil {
			t.Fatal(err)
		}
		at = at.Add(2 * time.Minute)
		for _, row := range rows {
			if row.DeployID == id {
				return &row
			}
		}
		return nil
	}
	save := func(row *GitHubDeployment, state string, closed bool) {
		t.Helper()
		row.State, row.Live = state, state == "success"
		if held, err := st.SaveGitHubDeployment(ctx, row, at, closed); err != nil || !held {
			t.Fatalf("save = %v, %v", held, err)
		}
	}
	observe := func(availability string) {
		t.Helper()
		if _, err := st.RecordObservedDatastoreState(ctx, ObservedDatastoreState{DatastoreID: id, WorkspaceID: tenantID, Kind: DatastoreKindPostgres,
			At: at, Availability: availability, AvailabilityObserved: true, ReadyTransitionAt: at}); err != nil {
			t.Fatal(err)
		}
	}

	row := claim()
	if row == nil || !row.Database || row.AppID != id || row.DeployStatus != DeployUpdateInProgress || row.Repo != "acme/shop" ||
		row.Environment != "main - orders" || row.Ref != "main" || row.LogURL != "https://dashboard.bex.co/d/"+id || row.EnvironmentURL != "" {
		t.Fatalf("opened = %+v", row)
	}
	save(row, "in_progress", false)
	if got := open(); len(got) != 1 {
		t.Fatalf("opened twice: %v", got)
	}
	if row := claim(); row != nil {
		t.Fatalf("due before anything is known of the database: %+v", row)
	}
	observe("unhealthy") // provisioning: never available yet
	if row := claim(); row != nil {
		t.Fatalf("due while it provisions: %+v", row)
	}
	observe("healthy")
	observe("unhealthy") // it was available, if only for a moment
	if row = claim(); row == nil || row.DeployStatus != DeployLive || row.State != "in_progress" {
		t.Fatalf("available = %+v", row)
	}
	save(row, "success", true)
	if row := claim(); row != nil {
		t.Fatalf("due while it lives: %+v", row)
	}
	if err := st.PruneGitHubDeployments(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordRetiredUsageResource(ctx, RetiredUsageResource{ResourceKind: ResourceKindPostgres, ResourceID: id, WorkspaceID: tenantID, Name: id, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if row = claim(); row == nil || row.DeployStatus != "" || row.State != "success" {
		t.Fatalf("deleted = %+v", row)
	}
	save(row, "inactive", true)
	if row := claim(); row != nil {
		t.Fatalf("due after its end: %+v", row)
	}
}
