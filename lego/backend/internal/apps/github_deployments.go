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

package apps

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// github_deployments.go writes each deploy of a Blueprint's service on GitHub
// as a deployment of the Blueprint's repository, as Render does
// (w8-routine/m999, ADR026 §9, docs/render-artifacts/github-deployments.md),
// and each database a Blueprint's sync creates as one of its own
// (w8-routine/602).
//
// It only follows the deploy rows and what is recorded of a database: neither
// waits for it, and GitHub being slow, down or without the permission changes
// nothing but the record. Every replica passes; each row is one replica's at a
// time, under a lease.

const (
	gitHubDeploymentInterval = 5 * time.Second
	// gitHubDeploymentBatch rows are claimed at once, gitHubDeploymentsAtOnce
	// of them written at a time, each within gitHubDeploymentTimeout; the lease
	// covers every wave of a batch and one more.
	gitHubDeploymentBatch   = 24
	gitHubDeploymentsAtOnce = 8
	gitHubDeploymentTimeout = 40 * time.Second
	gitHubDeploymentLease   = (gitHubDeploymentBatch/gitHubDeploymentsAtOnce + 1) * gitHubDeploymentTimeout
	// gitHubDeploymentWindow is how long ago a deploy may have ended and still
	// get its record. bex-api itself ends deploys, so a longer gap is an outage
	// of this pass alone.
	gitHubDeploymentWindow = time.Hour
	// maxGitHubDeploymentFailures writes in a row are tried, the first retry
	// after gitHubDeploymentRetry and each next one after twice as long, up to
	// an hour: three hours in all.
	maxGitHubDeploymentFailures = 10
	gitHubDeploymentRetry       = 15 * time.Second
	// gitHubRefusalTTL is how long an installation that has not granted
	// Deployments is not asked again.
	gitHubRefusalTTL = 10 * time.Minute
	// gitHubDeploymentRetention keeps a closed row for whoever asks why a
	// deploy has no record.
	gitHubDeploymentRetention     = 30 * 24 * time.Hour
	gitHubDeploymentPruneInterval = time.Hour
	// gitHubClockSkew is how much earlier than bex's clock GitHub may date a
	// deployment bex asked for.
	gitHubClockSkew = time.Minute
	// gitHubDeletionRecheck is when a database whose delete is recorded, and
	// that is still there, is looked for again.
	gitHubDeletionRecheck = time.Minute
)

// Why a record is given up (github_deployments.gave_up). A database deleted
// before its record exists reads service_deleted too.
const (
	noRecordServiceDeleted = gaveUp("service_deleted")
	noRecordNotInBlueprint = gaveUp("not_in_blueprint")
	noRecordNoConnection   = gaveUp("no_connection")
	noRecordNotGranted     = gaveUp("not_granted")
	noRecordRefused        = gaveUp("refused")
	noRecordUnreachable    = gaveUp("unreachable")
)

// gaveUp ends a record for a reason no retry changes.
type gaveUp string

func (g gaveUp) Error() string { return "gave up: " + string(g) }

// errDeploymentLeaseLost is a row another claim has by now.
var errDeploymentLeaseLost = errors.New("the lease ran out")

// errDatabaseKept is a database that is still there while a delete of it is
// recorded: it is about to go, or the delete failed.
var errDatabaseKept = errors.New("the database is still there")

// DeploymentsAPI is what the pass needs of GitHub. Implemented by
// *github.Client.
type DeploymentsAPI interface {
	MintDeploymentsToken(ctx context.Context, installationID int64, repository string) (string, error)
	CreateDeployment(ctx context.Context, token, owner, repo, ref, environment string) (github.Deployment, error)
	CreateDeploymentStatus(ctx context.Context, token, owner, repo string, id int64, status github.DeploymentStatus) error
	AppDeployments(ctx context.Context, token, owner, repo, environment string) ([]github.Deployment, error)
	MintRepositoryReadToken(ctx context.Context, installationID int64, repository string) (github.InstallationToken, error)
	AdvertisedCommit(ctx context.Context, token, owner, repo, ref string) (string, error)
}

// GitHubDeploymentStore holds the records' state. Implemented by
// *store.PGStore.
type GitHubDeploymentStore interface {
	OpenGitHubDeployments(ctx context.Context, now, since time.Time) error
	ClaimGitHubDeployments(ctx context.Context, now, leaseUntil time.Time, limit int) ([]store.GitHubDeployment, error)
	SaveGitHubDeployment(ctx context.Context, row *store.GitHubDeployment, next time.Time, closed bool) (bool, error)
	GetGitHubDeploymentSource(ctx context.Context, deployID string) (store.GitHubDeploymentSource, error)
	KnownGitHubDeployments(ctx context.Context, ids []int64) (map[int64]bool, error)
	PruneGitHubDeployments(ctx context.Context, before time.Time) error
	GetGitConnectionByOwner(ctx context.Context, workspaceID, accountLogin string) (store.GitConnection, error)
}

// GitHubDeployments is the pass that writes the records.
type GitHubDeployments struct {
	GitHub DeploymentsAPI
	Store  GitHubDeploymentStore
	// Apps reads the service a record is about.
	Apps *Service
	// Now is the pass's clock; nil is time.Now.
	Now func() time.Time

	// refusedUntil is, by installation, until when it is not asked for
	// Deployments again.
	refusedUntil sync.Map
	prunedAt     time.Time
}

// Run passes until ctx is done.
func (g *GitHubDeployments) Run(ctx context.Context) {
	core.Poll(ctx, "github deployments", gitHubDeploymentInterval, g.pass)
}

func (g *GitHubDeployments) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// pass opens a row for each deploy that started and writes what is due.
func (g *GitHubDeployments) pass(ctx context.Context) error {
	now := g.now()
	if err := g.Store.OpenGitHubDeployments(ctx, now, now.Add(-gitHubDeploymentWindow)); err != nil {
		return fmt.Errorf("open: %w", err)
	}
	for ctx.Err() == nil {
		now := g.now()
		rows, err := g.Store.ClaimGitHubDeployments(ctx, now, now.Add(gitHubDeploymentLease), gitHubDeploymentBatch)
		if err != nil {
			return fmt.Errorf("claim: %w", err)
		}
		if len(rows) == 0 {
			break // a written row is due again only once its deploy ends or its retry comes
		}
		var writes errgroup.Group
		writes.SetLimit(gitHubDeploymentsAtOnce)
		for _, row := range rows {
			writes.Go(func() error {
				g.record(ctx, &row)
				return nil
			})
		}
		_ = writes.Wait()
	}
	if now.Sub(g.prunedAt) >= gitHubDeploymentPruneInterval {
		if err := g.Store.PruneGitHubDeployments(ctx, now.Add(-gitHubDeploymentRetention)); err != nil {
			return fmt.Errorf("prune: %w", err)
		}
		g.prunedAt = now
	}
	return nil
}

// record brings one record up to its deploy and stores how that went.
func (g *GitHubDeployments) record(ctx context.Context, row *store.GitHubDeployment) {
	writeCtx, cancel := context.WithTimeout(ctx, gitHubDeploymentTimeout)
	defer cancel()
	err := g.write(writeCtx, row)
	var reason gaveUp
	next, closed := g.now(), false
	switch {
	case errors.Is(err, errDeploymentLeaseLost) || ctx.Err() != nil:
		return // the other claim goes on, or the next one after this one's lease
	case err == nil:
		row.Failures = 0
		// The row of a deploy still running stays open, and is due once it ends.
		closed = row.State != github.DeploymentInProgress
		if row.Database {
			// Its one record stays its live one through a delete that failed.
			row.Live = row.State == github.DeploymentSuccess
		}
	case errors.Is(err, errDatabaseKept):
		next = next.Add(gitHubDeletionRecheck)
	case errors.As(err, &reason):
		closed = true
	case errors.Is(err, github.ErrDeploymentsNotGranted):
		reason, closed = noRecordNotGranted, true
	case github.RepositoryRefused(err):
		log.Printf("github deployments: deploy %s: GitHub refused its record: %v", row.DeployID, err)
		reason, closed = noRecordRefused, true
	default:
		row.Failures++
		if row.Failures >= maxGitHubDeploymentFailures {
			log.Printf("github deployments: deploy %s: gave up after %d attempts: %v", row.DeployID, row.Failures, err)
			reason, closed = noRecordUnreachable, true
			break
		}
		next = next.Add(gitHubDeploymentBackoff(row.Failures, err))
	}
	row.GaveUp = string(reason)
	if err := g.save(ctx, row, next, closed); err != nil {
		log.Printf("github deployments: deploy %s: %v", row.DeployID, err)
	}
}

// gitHubDeploymentBackoff is the wait after failures writes in a row, no
// shorter than a rate limit asks for.
func gitHubDeploymentBackoff(failures int, err error) time.Duration {
	wait := min(gitHubDeploymentRetry<<(failures-1), time.Hour)
	var refused *github.APIError
	if errors.As(err, &refused) && refused.RateLimited {
		wait = max(wait, time.Duration(refused.RetryAfter)*time.Second)
	}
	return wait
}

// save stores row, and keeps its lease when next is zero.
func (g *GitHubDeployments) save(ctx context.Context, row *store.GitHubDeployment, next time.Time, closed bool) error {
	held, err := g.Store.SaveGitHubDeployment(ctx, row, next, closed)
	if err == nil && !held {
		err = errDeploymentLeaseLost
	}
	return err
}

// write creates row's deployment unless GitHub has it, says it is in progress,
// and says how the deploy ended once it has. Each answer of GitHub's is stored
// before the next question, so a pass cut off anywhere is taken up from there.
func (g *GitHubDeployments) write(ctx context.Context, row *store.GitHubDeployment) error {
	if row.Database && row.DeployStatus == "" {
		if err := g.confirmDeleted(ctx, row); err != nil {
			return err
		}
	}
	var source store.GitHubDeploymentSource
	if row.GitHubID == 0 {
		if row.DeployStatus == "" {
			return noRecordServiceDeleted
		}
		var err error
		if source, err = g.settle(ctx, row); err != nil {
			return err
		}
	}
	in, err := g.reach(ctx, row)
	if err != nil {
		return err
	}
	if row.GitHubID == 0 {
		if err := g.create(ctx, row, in, source); err != nil {
			return err
		}
	}
	if row.State == "" {
		if err := g.tell(ctx, row, in, github.DeploymentInProgress); err != nil {
			return err
		}
	}
	// A pass cut off may have told the end already.
	if end := deploymentEnd(row.DeployStatus); end != "" && end != row.State {
		return g.tell(ctx, row, in, end)
	}
	return nil
}

// confirmDeleted is nil once row's database is gone or going. Its delete is
// recorded before it runs, so the record alone does not say so.
func (g *GitHubDeployments) confirmDeleted(ctx context.Context, row *store.GitHubDeployment) error {
	var d appv1alpha1.Database
	err := g.Apps.Client.Get(ctx, client.ObjectKey{Namespace: g.Apps.TenantNamespace(row.TenantID), Name: row.DeployID}, &d)
	if err == nil && d.DeletionTimestamp.IsZero() {
		return errDatabaseKept
	}
	return client.IgnoreNotFound(err)
}

// tell gives row's deployment state, and stores that GitHub took it.
func (g *GitHubDeployments) tell(ctx context.Context, row *store.GitHubDeployment, in repositoryAccess, state string) error {
	status := github.DeploymentStatus{State: state, LogURL: row.LogURL, EnvironmentURL: row.EnvironmentURL}
	if row.DeployStatus == "" {
		// Its page and its address went with the service.
		status.LogURL, status.EnvironmentURL = "", ""
	}
	if err := g.GitHub.CreateDeploymentStatus(ctx, in.token, in.owner, in.repo, row.GitHubID, status); err != nil {
		return err
	}
	row.State, row.Live = state, state == github.DeploymentSuccess
	return g.save(ctx, row, time.Time{}, false)
}

// deploymentEnd is what GitHub is told of a deploy that reads status: "" while
// it runs. A canceled deploy is inactive, as on Render, and so is one that a
// newer deploy replaced before GitHub could be told that it went live, and one
// gone with its service.
func deploymentEnd(status string) string {
	switch status {
	case store.DeployLive:
		return github.DeploymentSuccess
	case store.DeployCanceled, store.DeployDeactivated, "":
		return github.DeploymentInactive
	}
	if store.IsTerminalDeployStatus(status) {
		return github.DeploymentFailure
	}
	return ""
}

// settle decides what row's record says and where it goes. The record is the
// Blueprint's: it goes in the Blueprint's repository, also for a service that
// builds another one. The sync that created a database settled its row
// (openDatabaseDeployment).
func (g *GitHubDeployments) settle(ctx context.Context, row *store.GitHubDeployment) (store.GitHubDeploymentSource, error) {
	if row.Database {
		return store.GitHubDeploymentSource{Branch: row.Ref}, nil
	}
	source, err := g.Store.GetGitHubDeploymentSource(ctx, row.DeployID)
	if errors.Is(err, store.ErrNotFound) {
		return source, noRecordNotInBlueprint
	}
	if err != nil {
		return source, err
	}
	owner, repo, ok := github.OwnerRepo(source.BlueprintRepo)
	if !ok {
		return source, noRecordNoConnection
	}
	serviceOwner, serviceRepo, ok := github.OwnerRepo(source.Repo)
	if !ok || !strings.EqualFold(owner+"/"+repo, serviceOwner+"/"+serviceRepo) {
		// The deployed commit is another repository's.
		source.Branch, source.Commit = source.BlueprintBranch, ""
	}
	app, err := g.Apps.nameHolder(ctx, row.TenantID, source.ServiceName)
	if err != nil {
		return source, err
	}
	if app == nil {
		return source, fmt.Errorf("service %s has no App", row.AppID)
	}
	// A claim reserves a name; the label, or a sync that made the deploy, says
	// that the Blueprint manages the service (blueprintResourceOwner).
	if source.DeployBlueprintID != source.BlueprintID && app.Labels[core.LabelBlueprint] != source.BlueprintID {
		return source, noRecordNotInBlueprint
	}
	if !row.SentAt.IsZero() {
		return source, nil // what GitHub was first asked stands
	}
	row.Repo = owner + "/" + repo
	row.Environment = source.Branch + " - " + source.ShownName
	row.EnvironmentURL = g.Apps.view(app).URL
	row.LogURL = g.Apps.Metadata.DashboardURL(
		path.Join(resourcemeta.ServiceDashboardRoute(source.ServiceType), row.AppID, "deploys"), row.DeployID)
	return source, nil
}

// repositoryAccess is a repository and the token that writes its deployments.
type repositoryAccess struct {
	installationID     int64
	owner, repo, token string
}

// reach mints the token for row's repository through the workspace's own
// connection. An installation that has not granted Deployments is not asked
// again for gitHubRefusalTTL.
func (g *GitHubDeployments) reach(ctx context.Context, row *store.GitHubDeployment) (repositoryAccess, error) {
	var in repositoryAccess
	in.owner, in.repo, _ = strings.Cut(row.Repo, "/")
	connection, err := g.Store.GetGitConnectionByOwner(ctx, row.TenantID, in.owner)
	if errors.Is(err, store.ErrNotFound) {
		return in, noRecordNoConnection
	}
	if err != nil {
		return in, err
	}
	in.installationID = connection.InstallationID
	if until, ok := g.refusedUntil.Load(in.installationID); ok && g.now().Before(until.(time.Time)) {
		return in, github.ErrDeploymentsNotGranted
	}
	in.token, err = g.GitHub.MintDeploymentsToken(ctx, in.installationID, in.repo)
	if errors.Is(err, github.ErrDeploymentsNotGranted) {
		g.refusedUntil.Store(in.installationID, g.now().Add(gitHubRefusalTTL))
		log.Printf("github deployments: installation %d has not granted Deployments: write; its deploys get no record", in.installationID)
	}
	return in, err
}

// create creates row's deployment and stores its id. When an earlier attempt
// got no answer, GitHub may have it: the one it then holds is taken instead.
func (g *GitHubDeployments) create(ctx context.Context, row *store.GitHubDeployment, in repositoryAccess, source store.GitHubDeploymentSource) error {
	if row.SentAt.IsZero() {
		row.SentAt = g.now()
	} else if id, err := g.unanswered(ctx, row, in); err != nil {
		return err
	} else if id != 0 {
		row.GitHubID = id
		return g.save(ctx, row, time.Time{}, false)
	}
	row.Ref = g.ref(ctx, in, source.Branch, source.Commit)
	if err := g.save(ctx, row, time.Time{}, false); err != nil {
		return err
	}
	created, err := g.GitHub.CreateDeployment(ctx, in.token, in.owner, in.repo, row.Ref, row.Environment)
	if err != nil {
		return err
	}
	row.GitHubID = created.ID
	return g.save(ctx, row, time.Time{}, false)
}

// unanswered is the deployment an earlier attempt created without bex learning
// of it, 0 for none: the oldest this App wrote to the environment since, that
// no other deploy has.
func (g *GitHubDeployments) unanswered(ctx context.Context, row *store.GitHubDeployment, in repositoryAccess) (int64, error) {
	held, err := g.GitHub.AppDeployments(ctx, in.token, in.owner, in.repo, row.Environment)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for _, d := range held {
		if d.CreatedAt.After(row.SentAt.Add(-gitHubClockSkew)) {
			ids = append(ids, d.ID)
		}
	}
	known, err := g.Store.KnownGitHubDeployments(ctx, ids)
	if err != nil {
		return 0, err
	}
	var oldest int64
	for _, id := range ids {
		if !known[id] && (oldest == 0 || id < oldest) {
			oldest = id
		}
	}
	return oldest, nil
}

// ref is what a record of commit on branch names: the branch, as Render's
// does, while commit is its head, and the commit otherwise, so that the record
// is always of the code that was deployed.
func (g *GitHubDeployments) ref(ctx context.Context, in repositoryAccess, branch, commit string) string {
	if commit == "" {
		return branch
	}
	reads, err := g.GitHub.MintRepositoryReadToken(ctx, in.installationID, in.repo)
	if err != nil {
		return commit
	}
	if head, err := g.GitHub.AdvertisedCommit(ctx, reads.Token, in.owner, in.repo, branch); err != nil || !strings.EqualFold(head, commit) {
		return commit
	}
	return branch
}

// openDatabaseDeployment opens the GitHub deployment of d, which the Blueprint
// sync that ctx applies has just created. Render writes one, of the branch's
// head, as the database is created, so a database the Blueprint finds gets
// none. A failure does not fail the sync: the next one would find the database
// and open none either.
func (s *Service) openDatabaseDeployment(ctx context.Context, tenantID string, d *appv1alpha1.Database) {
	req, _ := ctx.Value(deployAuthorityKey{}).(DeployRequest)
	if req.BlueprintID == "" || tenantID == "" || s.Blueprints == nil {
		return
	}
	b, err := s.Blueprints.GetBlueprint(ctx, req.BlueprintID, tenantID)
	if owner, repo, ok := github.OwnerRepo(b.Repo); err == nil && ok {
		err = s.Blueprints.OpenDatabaseGitHubDeployment(ctx, store.GitHubDeployment{
			DeployID: d.Name, TenantID: tenantID, Repo: owner + "/" + repo,
			Environment: b.Branch + " - " + d.Spec.Name, Ref: b.Branch,
			LogURL: s.Metadata.DashboardURL(resourcemeta.PostgresDashboardRoute, d.Name),
		}, s.Now())
	}
	if err != nil {
		log.Printf("github deployments: database %s gets no record: %v", d.Name, err)
	}
}
