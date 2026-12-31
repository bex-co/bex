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
	"time"

	"github.com/jackc/pgx/v5"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// GitHubDeployment is a github_deployments row: the GitHub deployment of one
// deploy of a Blueprint's service (w8-routine/m999, ADR026 §9), or of a
// database a Blueprint's sync created (w8-routine/602).
type GitHubDeployment struct {
	DeployID string
	AppID    string
	TenantID string
	// Database marks a database's row, whose DeployID and AppID are both the
	// database's own id.
	Database bool
	// Repo is the GitHub repository (owner/name) that holds the record, and
	// Environment, Ref and the two URLs what it says. They are empty until
	// they are settled, just before the first write; a database's are settled
	// as its row opens.
	Repo           string
	Environment    string
	Ref            string
	EnvironmentURL string
	LogURL         string
	// SentAt is when GitHub was first asked to create the record, zero before,
	// and GitHubID the id it gave, zero until its answer is stored.
	SentAt   time.Time
	GitHubID int64
	// State is the last state GitHub took, "" before the first.
	State string
	// Live marks the app's newest successful record.
	Live     bool
	Failures int
	// GaveUp is why the row closed before the deploy's end was written.
	GaveUp string
	// DeployStatus is the deploy's status when the row was claimed, "" once the
	// deploy is gone with its service. A database's row reads as a deploy that
	// updates until the database is available, then live, and "" once a delete
	// of the database is recorded. It is read, never saved.
	DeployStatus string
	// lease is next_attempt_at as this claim set it: a save applies only while
	// it holds.
	lease time.Time
}

// OpenGitHubDeployments opens a row, due at now, for each started deploy of a
// Blueprint's service that has none: the deploys still running and those that
// ended after since. A deploy canceled before it started gets none, nor does a
// cron job, a build source or a service with no repository. It also makes the
// live record of each deleted service or database due again.
func (s *PGStore) OpenGitHubDeployments(ctx context.Context, now, since time.Time) error {
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO github_deployments (deploy_id, app_id, tenant_id, next_attempt_at)
		SELECT d.id, a.id, a.tenant_id, $1
		  FROM deploys d
		  JOIN apps a ON a.id = d.app_id
		  JOIN blueprint_resource_claims c ON c.tenant_id = a.tenant_id AND c.kind = $3 AND c.name = a.name
		  JOIN blueprints b ON b.id = c.blueprint_id
		 WHERE (d.finished_at IS NULL OR d.finished_at > $2)
		   AND NOT d.status = ANY($4) AND NOT (d.status = $5 AND d.started_at IS NULL)
		   AND `+serviceAppsOnly+` AND a.type <> $6 AND COALESCE(a.repo, '') <> '' AND b.repo <> ''
		   AND NOT EXISTS (SELECT 1 FROM github_deployments g WHERE g.deploy_id = d.id)
		ON CONFLICT (deploy_id) DO NOTHING`,
		now.UTC(), since.UTC(), BlueprintClaimService, []string{DeployCreated, DeployQueued}, DeployCanceled,
		appv1alpha1.TypeCronJob); err != nil {
		return classify("github deployment", err)
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE github_deployments g SET live = FALSE, closed_at = NULL, failures = 0, next_attempt_at = $1
		 WHERE g.live AND CASE WHEN g.for_database THEN `+databaseRetired+`
		       ELSE NOT EXISTS (SELECT 1 FROM apps a WHERE a.id = g.app_id) END`, now.UTC())
	return classify("github deployment", err)
}

// databaseRetired reads whether a delete of row g's database is recorded.
// Every delete is, before the database goes (RetiredDatastoreFor), so one that
// then failed is too.
const databaseRetired = `EXISTS (SELECT 1 FROM usage_retired_resources r
	WHERE r.resource_kind = '` + ResourceKindPostgres + `' AND r.resource_id = g.deploy_id)`

// OpenDatabaseGitHubDeployment opens the row of a database a Blueprint's sync
// created, due at now, unless it has one. row holds the database's id, its
// workspace and all its record says. A workspace with no GitHub connection gets
// no row, since nothing could write its record.
func (s *PGStore) OpenDatabaseGitHubDeployment(ctx context.Context, row GitHubDeployment, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO github_deployments (deploy_id, app_id, tenant_id, for_database, repo, environment, ref, log_url, next_attempt_at)
		SELECT $1, $1, $2, TRUE, $3, $4, $5, $6, $7
		 WHERE EXISTS (SELECT 1 FROM git_connections WHERE workspace_id = $2)
		ON CONFLICT (deploy_id) DO NOTHING`,
		row.DeployID, row.TenantID, row.Repo, row.Environment, row.Ref, row.LogURL, now.UTC())
	return classify("github deployment", err)
}

// ClaimGitHubDeployments leases to leaseUntil up to limit rows due at now that
// have something to write: a record not yet begun, one whose deploy ended or is
// gone, or one whose database became available or has a delete recorded. FOR
// UPDATE SKIP LOCKED keeps two replicas off one row. GitHub reads the newest
// record of an environment as its present one, so an app's records begin in the
// order of its deploys: one waits while an older one is still to be created,
// unless that one is failing.
func (s *PGStore) ClaimGitHubDeployments(ctx context.Context, now, leaseUntil time.Time, limit int) ([]GitHubDeployment, error) {
	rows, err := collectWith(scanGitHubDeployment)(s.Pool.Query(ctx, `
		UPDATE github_deployments g SET next_attempt_at = $2
		  FROM (SELECT g.deploy_id, s.deploy_status
		          FROM github_deployments g
		          LEFT JOIN deploys d ON d.id = g.deploy_id
		          LEFT JOIN datastore_observed_checkpoints p ON g.for_database AND p.datastore_id = g.deploy_id
		         CROSS JOIN LATERAL (SELECT CASE WHEN NOT g.for_database THEN COALESCE(d.status, '')
		                                         WHEN `+databaseRetired+` THEN ''
		                                         WHEN p.healthy_transition_at IS NOT NULL THEN $4
		                                         ELSE $5 END AS deploy_status) s
		         WHERE g.closed_at IS NULL AND g.next_attempt_at <= $1
		           AND (g.state = '' OR CASE WHEN g.for_database THEN s.deploy_status <> $5
		                                     ELSE d.id IS NULL OR d.finished_at IS NOT NULL END)
		           AND (g.github_id IS NOT NULL OR NOT EXISTS (
		                SELECT 1 FROM github_deployments o
		                 WHERE o.app_id = g.app_id AND o.deploy_id < g.deploy_id
		                   AND o.closed_at IS NULL AND o.github_id IS NULL AND o.failures = 0))
		         ORDER BY g.next_attempt_at, g.deploy_id LIMIT $3 FOR UPDATE OF g SKIP LOCKED) due
		 WHERE g.deploy_id = due.deploy_id
		RETURNING g.deploy_id, g.app_id, g.tenant_id, g.for_database, g.repo, g.environment, g.ref, g.environment_url, g.log_url,
		          g.sent_at, COALESCE(g.github_id, 0), g.state, g.live, g.failures, g.gave_up, due.deploy_status, g.next_attempt_at`,
		now.UTC(), leaseUntil.UTC(), limit, DeployLive, DeployUpdateInProgress))
	return rows, classify("github deployment", err)
}

func scanGitHubDeployment(row pgx.Row) (GitHubDeployment, error) {
	var g GitHubDeployment
	var sent *time.Time
	err := row.Scan(&g.DeployID, &g.AppID, &g.TenantID, &g.Database, &g.Repo, &g.Environment, &g.Ref, &g.EnvironmentURL, &g.LogURL,
		&sent, &g.GitHubID, &g.State, &g.Live, &g.Failures, &g.GaveUp, &g.DeployStatus, &g.lease)
	g.SentAt = timeOrZero(sent)
	return g, err
}

// SaveGitHubDeployment stores row whole. next is when it is due again, zero to
// keep the claim's lease while the caller goes on, and closed ends it. A live
// row takes the mark from the app's others. It reports false, having changed
// nothing, when the lease ran out and the row is another claim's.
func (s *PGStore) SaveGitHubDeployment(ctx context.Context, row *GitHubDeployment, next time.Time, closed bool) (bool, error) {
	due := row.lease
	if !next.IsZero() {
		due = next.UTC().Truncate(time.Microsecond)
	}
	held := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE github_deployments SET repo = $3, environment = $4, ref = $5, environment_url = $6, log_url = $7,
			       sent_at = $8, github_id = NULLIF($9::bigint, 0), state = $10, live = $11, failures = $12, gave_up = $13,
			       next_attempt_at = $14, closed_at = CASE WHEN $15 THEN clock_timestamp() END
			 WHERE deploy_id = $1 AND next_attempt_at = $2 AND closed_at IS NULL`,
			row.DeployID, row.lease, row.Repo, row.Environment, row.Ref, row.EnvironmentURL, row.LogURL,
			nullTime(row.SentAt.UTC()), row.GitHubID, row.State, row.Live, row.Failures, row.GaveUp, due, closed)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		held = true
		if !row.Live {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE github_deployments SET live = FALSE WHERE live AND app_id = $1 AND deploy_id <> $2`, row.AppID, row.DeployID)
		return err
	})
	if err != nil {
		return false, classify("github deployment", err)
	}
	if held {
		row.lease = due
	}
	return held, nil
}

// KnownGitHubDeployments answers which of GitHub's deployment ids a row holds.
func (s *PGStore) KnownGitHubDeployments(ctx context.Context, ids []int64) (map[int64]bool, error) {
	known := map[int64]bool{}
	rows, err := s.Pool.Query(ctx, `SELECT github_id FROM github_deployments WHERE github_id = ANY($1)`, ids)
	if err != nil {
		return nil, classify("github deployment", err)
	}
	held, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	for _, id := range held {
		known[id] = true
	}
	return known, classify("github deployment", err)
}

// PruneGitHubDeployments deletes the rows closed before before, and keeps each
// app's or database's live one: its deletion still has to be told.
func (s *PGStore) PruneGitHubDeployments(ctx context.Context, before time.Time) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM github_deployments WHERE closed_at < $1 AND NOT live`, before.UTC())
	return classify("github deployment", err)
}

// GitHubDeploymentSource is what a deploy's record is made from.
type GitHubDeploymentSource struct {
	// ServiceName is the service's resource name, ShownName the one it shows.
	ServiceName string
	ShownName   string
	ServiceType string
	// Repo, Branch and Commit are what the deploy ran from: its own where it
	// recorded them, else the service's repository and branch.
	Repo   string
	Branch string
	Commit string
	// DeployBlueprintID is the Blueprint whose sync triggered the deploy, "" for
	// any other trigger. The other three are the Blueprint that claims the
	// service.
	DeployBlueprintID string
	BlueprintID       string
	BlueprintRepo     string
	BlueprintBranch   string
}

// GetGitHubDeploymentSource reads deployID's source. ErrNotFound is a deploy
// that is gone, or whose service no Blueprint claims.
func (s *PGStore) GetGitHubDeploymentSource(ctx context.Context, deployID string) (GitHubDeploymentSource, error) {
	var out GitHubDeploymentSource
	err := s.Pool.QueryRow(ctx, `
		SELECT a.name, `+appDisplayLabel+`, a.type, COALESCE(NULLIF(d.repo, ''), a.repo, ''), COALESCE(NULLIF(d.branch, ''), a.branch),
		       d.commit, COALESCE(d.blueprint_id, ''), b.id, b.repo, b.branch
		  FROM deploys d
		  JOIN apps a ON a.id = d.app_id
		  JOIN blueprint_resource_claims c ON c.tenant_id = a.tenant_id AND c.kind = $2 AND c.name = a.name
		  JOIN blueprints b ON b.id = c.blueprint_id
		 WHERE d.id = $1 AND `+serviceAppsOnly, deployID, BlueprintClaimService,
	).Scan(&out.ServiceName, &out.ShownName, &out.ServiceType, &out.Repo, &out.Branch,
		&out.Commit, &out.DeployBlueprintID, &out.BlueprintID, &out.BlueprintRepo, &out.BlueprintBranch)
	return out, classify("github deployment", err)
}
