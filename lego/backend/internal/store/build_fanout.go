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
	"log"
	"strings"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/jackc/pgx/v5"
)

// Render's trigger-build-source-build deploy.serviceScope values (w4/m596 t002).
const (
	BuildDeployScopeAutoDeployOnly = "autodeploy_only"
	BuildDeployScopeNone           = "none"
	BuildDeployScopeCustom         = "custom"
)

// ErrAwaitingBuildDeployGone is a build-pending service deploy that was already
// promoted or canceled before this fan-out run reached it.
var ErrAwaitingBuildDeployGone = fmt.Errorf("%w: the build-pending deploy was already promoted or canceled", ErrConflict)

type buildDeployScopeKey struct{}

// WithBuildDeployScope stamps build_deploy_scope on the carrier deploy row
// created under ctx.
func WithBuildDeployScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, buildDeployScopeKey{}, scope)
}

// BuildDeployScopeFrom returns the scope set by WithBuildDeployScope, or "".
func BuildDeployScopeFrom(ctx context.Context) string {
	s, _ := ctx.Value(buildDeployScopeKey{}).(string)
	return s
}

type deployRuntimeKey struct{}

// WithDeployRuntime stamps the effective Git runtime on the deploy row created
// or promoted under ctx (w36/m834 t004).
func WithDeployRuntime(ctx context.Context, runtime string) context.Context {
	return context.WithValue(ctx, deployRuntimeKey{}, runtime)
}

// DeployRuntimeFrom returns the runtime set by WithDeployRuntime, or "".
func DeployRuntimeFrom(ctx context.Context) string {
	s, _ := ctx.Value(deployRuntimeKey{}).(string)
	return s
}

type deploySkipsBuildKey struct{}

// WithDeploySkipsBuild marks a deploy created or promoted under ctx as
// reusing an existing artifact with no build step (deploy_only, including a
// no-build static site whose selected release carries an empty Image;
// w35/m1087). PGStore leaves repo, branch and runtime empty on such rows.
func WithDeploySkipsBuild(ctx context.Context) context.Context {
	return context.WithValue(ctx, deploySkipsBuildKey{}, true)
}

// DeploySkipsBuild reports whether ctx was marked with WithDeploySkipsBuild.
func DeploySkipsBuild(ctx context.Context) bool {
	v, _ := ctx.Value(deploySkipsBuildKey{}).(bool)
	return v
}

// StaticRestoreRelease reports whether app's ReleaseConfig selects a retained
// static publication for generation (a static site's Rollback, Restart or
// deploy_only). Such a release copies retained files without building, even
// when a no-build static site's deploy row carries an empty Image (w35/m1087).
func StaticRestoreRelease(app *appv1alpha1.App, generation int64) bool {
	if app == nil || generation <= 0 {
		return false
	}
	ref := app.Spec.ReleaseConfig
	return ref != nil && ref.Generation == generation && ref.StaticPrefix != ""
}

type awaitingBuildDeployKey struct{}

// WithAwaitingBuildDeploy makes the deploy opened under ctx promote the
// pre-created awaiting-build row id in place rather than inserting a new row.
func WithAwaitingBuildDeploy(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, awaitingBuildDeployKey{}, id)
}

// AwaitingBuildDeployID returns the awaiting-build row id set on ctx, or "".
func AwaitingBuildDeployID(ctx context.Context) string {
	id, _ := ctx.Value(awaitingBuildDeployKey{}).(string)
	return id
}

// CreateAwaitingBuildDeploy opens a linked service's deploy row at build
// trigger time while its build_id is still building. The row is immediately
// readable via GetDeploy/ListDeploys and stays awaiting_build until the build
// succeeds (promoted in place) or fails/cancels (closed terminal).
func (s *PGStore) CreateAwaitingBuildDeploy(ctx context.Context, appID, trigger, buildID string, commit CommitInfo, triggeredBy string) (Deploy, error) {
	d, err := insertAwaitingBuildDeploy(ctx, s.Pool, appID, trigger, buildID, commit, triggeredBy)
	if err != nil {
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

func insertAwaitingBuildDeploy(ctx context.Context, q rowQuerier, appID, trigger, buildID string, commit CommitInfo, triggeredBy string) (Deploy, error) {
	d := Deploy{
		ID: ids.New(ids.Deploy), AppID: appID, Trigger: trigger,
		Commit: commit.Hash, CommitMessage: storable(commit.Message), CommitAuthorAt: commit.AuthorAt,
		BuildID: buildID, TriggeredBy: triggeredBy, Status: DeployCreated, AwaitingBuild: true,
	}
	stampTriggerOrigin(ctx, &d)
	err := q.QueryRow(ctx,
		`INSERT INTO deploys (id, app_id, trigger, image, generation, commit, commit_message, commit_author_at, triggered_by, status, overlap_pending, restart_deferred, awaiting_build, build_id, triggered_with_api_key, trigger_user_agent)
		 VALUES ($1, $2, $3, '', 0, $4, $5, $6, $7, $8, false, false, true, $9, $10, $11)
		 RETURNING created_at, updated_at`,
		d.ID, d.AppID, d.Trigger, d.Commit, d.CommitMessage, d.CommitAuthorAt, d.TriggeredBy, d.Status, d.BuildID, d.TriggeredWithAPIKey, d.TriggerUserAgent,
	).Scan(&d.CreatedAt, &d.UpdatedAt)
	return d, err
}

// ErrBuildClosed is a build that stopped running before deploys could be
// planned on it.
var ErrBuildClosed = errors.New("the build is no longer running")

// CreateAwaitingDeploysOnOpenBuild opens an awaiting-build deploy of each of
// appIDs on buildID, a build of carrier carrierID that is still running, as
// CreateAwaitingBuildDeploy does (w2/107). It holds the build's row while it
// writes them, so the close that ends the build (transitionDeploy locks that
// row) comes after them: a success's fan-out promotes them, and a failure or
// cancel closes them in its own transaction. ErrBuildClosed, with nothing
// written, when the build has already closed.
func (s *PGStore) CreateAwaitingDeploysOnOpenBuild(ctx context.Context, carrierID, buildID string, appIDs []string, trigger string, commit CommitInfo, triggeredBy string) ([]Deploy, error) {
	carrierDeployID, ok := ids.Rekind(ids.Deploy, buildID)
	if !ok {
		return nil, ErrBuildClosed
	}
	var out []Deploy
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var open bool
		err := tx.QueryRow(ctx, `SELECT status = ANY($3) FROM deploys WHERE id = $1 AND app_id = $2 FOR SHARE`,
			carrierDeployID, carrierID, openDeployStatuses).Scan(&open)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !open) {
			return ErrBuildClosed
		}
		if err != nil {
			return err
		}
		for _, appID := range appIDs {
			d, err := insertAwaitingBuildDeploy(ctx, tx, appID, trigger, buildID, commit, triggeredBy)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return nil
	})
	if errors.Is(err, ErrBuildClosed) {
		return nil, err
	}
	if err != nil {
		return nil, classify("deploy", err)
	}
	return out, nil
}

// latestLiveCarrierBuildTx returns carrierID's newest live build that has a
// resolved image, with found=false when the carrier has no live build yet.
func latestLiveCarrierBuildTx(ctx context.Context, tx pgx.Tx, carrierID string) (deployID, resolvedImage string, commit CommitInfo, found bool, err error) {
	err = tx.QueryRow(ctx,
		`SELECT id, resolved_image, commit, commit_message, commit_author_at
		 FROM deploys
		 WHERE app_id = $1 AND status = $2 AND resolved_image <> ''
		 ORDER BY finished_at DESC NULLS LAST, created_at DESC, id DESC
		 LIMIT 1`,
		carrierID, DeployLive,
	).Scan(&deployID, &resolvedImage, &commit.Hash, &commit.Message, &commit.AuthorAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", CommitInfo{}, false, nil
	}
	if err != nil {
		return "", "", CommitInfo{}, false, err
	}
	return deployID, resolvedImage, commit, true, nil
}

// resolveLinkedFirstBuildTx plans a newly created linked service's create
// deploy against its build source carrier's running build when the source has
// not built yet (w37/031). It holds FOR SHARE on the carrier's open deploy row
// (mirroring CreateAwaitingDeploysOnOpenBuild, w2/107) so TransitionDeploy
// cannot close that build before the awaiting-build row commits: when the build
// succeeds, fanoutPlannedBuildDeploys promotes the create deploy in place (one
// deploy, no canceled row), and when it fails or is canceled,
// closeBuildAwaitingDeploysTx closes the create deploy in the same transaction.
//
// If the carrier's build finished between the caller's CR read and this
// transaction, it adopts the carrier's live build image and commit directly so
// the new service deploys immediately in generation 1 instead of waiting for a
// fan-out that already ran. If the carrier has neither an open build nor a live
// build (e.g. its first build already failed), it keeps the unbuilt defaults.
func resolveLinkedFirstBuildTx(ctx context.Context, tx pgx.Tx, carrierID string, fallbackCommit CommitInfo) (buildSourceImage string, commit CommitInfo, generation int64, awaitingBuild bool, err error) {
	var carrierDeployID string
	var openCommit CommitInfo
	err = tx.QueryRow(ctx,
		`SELECT id, commit, commit_message, commit_author_at
		 FROM deploys
		 WHERE app_id = $1 AND status = ANY($2)
		 ORDER BY overlap_pending ASC, created_at DESC, id DESC
		 LIMIT 1
		 FOR SHARE`,
		carrierID, openDeployStatuses,
	).Scan(&carrierDeployID, &openCommit.Hash, &openCommit.Message, &openCommit.AuthorAt)
	if err == nil {
		if buildID, ok := ids.Rekind(ids.Build, carrierDeployID); ok {
			openCommit.BuildID = buildID
			return "", openCommit, 0, true, nil
		}
		return "", fallbackCommit, FirstDeployGeneration, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", CommitInfo{}, 0, false, err
	}
	liveID, resolvedImage, liveCommit, found, err := latestLiveCarrierBuildTx(ctx, tx, carrierID)
	if err != nil {
		return "", CommitInfo{}, 0, false, err
	}
	if !found {
		return "", fallbackCommit, FirstDeployGeneration, false, nil
	}
	if buildID, ok := ids.Rekind(ids.Build, liveID); ok {
		liveCommit.BuildID = buildID
	}
	return resolvedImage, liveCommit, FirstDeployGeneration, false, nil
}

// reopenBuildFanoutForAwaitingAppTx handles the narrow window where a build
// source's build went live while a newly created linked service's row was still
// creation_pending (hidden from ListBuildAwaitingDeploys so fanout never
// cancels it as deleted before its CR exists). Once CompleteAppCreation clears
// creation_pending, if the awaited carrier build is already live (or was
// superseded by a newer live build), this clears the live build's fan-out
// ledger markers so the kicked reconciler promotes the create deploy at once.
func reopenBuildFanoutForAwaitingAppTx(ctx context.Context, tx pgx.Tx, appID, carrierID string) error {
	var deployID, buildID string
	err := tx.QueryRow(ctx,
		`SELECT id, COALESCE(build_id, '')
		 FROM deploys
		 WHERE app_id = $1 AND awaiting_build AND status = $2
		 ORDER BY created_at DESC, id DESC
		 LIMIT 1`,
		appID, DeployCreated,
	).Scan(&deployID, &buildID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	carrierDeployID, ok := ids.Rekind(ids.Deploy, buildID)
	if !ok {
		return nil
	}
	var carrierStatus string
	err = tx.QueryRow(ctx,
		`SELECT status FROM deploys WHERE id = $1 AND app_id = $2`,
		carrierDeployID, carrierID,
	).Scan(&carrierStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch carrierStatus {
	case DeployLive:
		_, err = tx.Exec(ctx,
			`UPDATE deploys SET fanned_out_at = NULL, fanout_claimed_at = NULL WHERE id = $1 AND status = $2`,
			carrierDeployID, DeployLive)
		return err
	case DeployDeactivated:
		liveID, _, liveCommit, found, err := latestLiveCarrierBuildTx(ctx, tx, carrierID)
		if err != nil || !found {
			return err
		}
		liveBuildID, ok := ids.Rekind(ids.Build, liveID)
		if !ok {
			return nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE deploys
			 SET build_id = $2, commit = $3, commit_message = $4, commit_author_at = $5,
			     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
			 WHERE id = $1 AND awaiting_build AND status = $6`,
			deployID, liveBuildID, liveCommit.Hash, liveCommit.Message, liveCommit.AuthorAt, DeployCreated); err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`UPDATE deploys SET fanned_out_at = NULL, fanout_claimed_at = NULL WHERE id = $1 AND status = $2`,
			liveID, DeployLive)
		return err
	default:
		return nil
	}
}

// ListBuildAwaitingDeploys lists every service deploy still waiting on buildID
// whose service creation has completed (creation_pending = false, so fan-out
// never cancels a brand-new create deploy before its CR exists, w37/031).
func (s *PGStore) ListBuildAwaitingDeploys(ctx context.Context, buildID string) ([]Deploy, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+deployColumns+` FROM deploys
		 WHERE build_id = $1 AND awaiting_build AND status = $2
		   AND EXISTS (
		     SELECT 1 FROM apps a
		     WHERE a.id = deploys.app_id AND `+serviceAppsOnly+` AND NOT a.creation_pending
		   )
		 ORDER BY created_at, id`, buildID, DeployCreated)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deploy
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// BuildDeploy is a deploy that ships a build source build, with the service
// it deploys: an entry of Render's artifact(id).deploys (w2/091).
type BuildDeploy struct {
	Deploy
	// ServiceName is the service's shown name: its display name, else its
	// name.
	ServiceName string
	ServiceType string
}

// ListBuildDeploys lists the deploys of tenantID's services that ship one of
// buildIDs, newest first: those the build started (its fan-out, the services
// a trigger chose, each awaiting deploy while it builds), and any later
// deploy of the same build, such as a rollback to it.
func (s *PGStore) ListBuildDeploys(ctx context.Context, tenantID string, buildIDs []string) ([]BuildDeploy, error) {
	if len(buildIDs) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT `+deployColumns+`, svc.svc_name, svc.svc_type
		 FROM deploys
		 JOIN (SELECT a.id AS svc_id, COALESCE(NULLIF(a.display_name, ''), a.name) AS svc_name, a.type AS svc_type
		       FROM apps a WHERE a.tenant_id = $1 AND `+serviceAppsOnly+`) svc ON svc.svc_id = deploys.app_id
		 WHERE deploys.build_id = ANY($2)
		 ORDER BY deploys.created_at DESC, deploys.id DESC`, tenantID, buildIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BuildDeploy
	for rows.Next() {
		var d BuildDeploy
		if d.Deploy, err = scanDeploy(rows, &d.ServiceName, &d.ServiceType); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LinkedBuild is the build of build source carrierID that made image, and its
// commit: what a release of linked service appID that runs image ships
// (w34-routine/640). A source saved back to an earlier image, or two builds of
// one digest, leave several: the one appID deployed last is the one it runs,
// else the newest. image is the source's own reference, or a digest of it,
// which names the service's copy of a Git build too. The zero CommitInfo when
// no build of the source recorded image.
func (s *PGStore) LinkedBuild(ctx context.Context, appID, carrierID, image string) (CommitInfo, error) {
	if image == "" {
		return CommitInfo{}, nil
	}
	_, digest, _ := strings.Cut(image, "@")
	var c CommitInfo
	var deployID string
	err := s.Pool.QueryRow(ctx,
		`SELECT b.id, b.commit, b.commit_message, b.commit_author_at
		 FROM deploys b
		 WHERE b.app_id = $2
		   AND ($3 IN (b.image, b.resolved_image) OR ($4 <> '' AND split_part(b.resolved_image, '@', 2) = $4))
		 ORDER BY (SELECT max(d.created_at) FROM deploys d
		           WHERE d.build_id = 'bld-' || substr(b.id, 5) AND d.app_id = $1) DESC NULLS LAST,
		          b.created_at DESC, b.id DESC
		 LIMIT 1`, appID, carrierID, image, digest,
	).Scan(&deployID, &c.Hash, &c.Message, &c.AuthorAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CommitInfo{}, nil
	}
	if err != nil {
		return CommitInfo{}, classify("deploy", err)
	}
	c.BuildID = DeployBuildID(deployID)
	return c, nil
}

type chosenBuildKey struct{}

// WithChosenBuild marks the deploy opened under ctx as one whose caller chose
// the build source build it ships (Render's create-deploy buildId), so it
// supersedes the deploys planned on a build still running
// (supersedePlannedDeploys).
func WithChosenBuild(ctx context.Context) context.Context {
	return context.WithValue(ctx, chosenBuildKey{}, true)
}

// supersedePlannedDeploys closes appID's deploys that wait for a build source
// build still running, superseded by deploy id, opened under ctx with trigger,
// when that deploy chose its build: a rollback, or a deploy of a buildId
// (w34-routine/665). They were triggered before it, with their build, and
// would put that build live over the one just chosen when it ends. It runs in
// the transaction that records deploy id, one that waits included, so a build
// that ends at that moment ships before the choice or not at all. Any other
// deploy runs a build older than the one still running, whose deploy stays
// planned.
func supersedePlannedDeploys(ctx context.Context, tx pgx.Tx, appID, id, trigger string) error {
	if chosen, _ := ctx.Value(chosenBuildKey{}).(bool); !chosen && trigger != TriggerRollback {
		return nil
	}
	_, err := tx.Exec(ctx,
		`UPDATE deploys
		 SET status = $2, awaiting_build = false, cancel_reason = $3,
		     finished_at = clock_timestamp(),
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
		 WHERE app_id = $1 AND awaiting_build AND status = $4`,
		appID, DeployCanceled, supersededByReason(id), DeployCreated)
	return err
}

// CancelAwaitingBuildDeploy closes a single awaiting-build deploy row as
// canceled, recording who asked for the cancel. Returns false if it was
// already promoted or closed. A fan-out cancel's reason is an error's own text,
// which can quote build output.
func (s *PGStore) CancelAwaitingBuildDeploy(ctx context.Context, id, reason string, by DeployCanceler) (bool, error) {
	reason = storable(reason)
	tag, err := s.Pool.Exec(ctx,
		`UPDATE deploys
		 SET status = $2, awaiting_build = false, cancel_reason = $3,
		     canceled_by = $5, canceled_with_api_key = $6,
		     finished_at = clock_timestamp(),
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
		 WHERE id = $1 AND awaiting_build AND status = $4`,
		id, DeployCanceled, reason, DeployCreated, by.Subject, by.APIKey)
	if err != nil {
		return false, classify("deploy", err)
	}
	return tag.RowsAffected() == 1, nil
}

// CheckAwaitingBuildDeploy checks that id is still an awaiting-build row for
// appID before openRelease mutates the App CR.
func (s *PGStore) CheckAwaitingBuildDeploy(ctx context.Context, id, appID string) error {
	var waiting bool
	err := s.Pool.QueryRow(ctx, `SELECT awaiting_build AND status = $3 FROM deploys WHERE id = $1 AND app_id = $2`, id, appID, DeployCreated).Scan(&waiting)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !waiting) {
		return ErrAwaitingBuildDeployGone
	}
	return err
}

// CloseBuildAwaitingDeploys closes every service deploy still waiting on
// buildID when the carrier build ends without succeeding.
func (s *PGStore) CloseBuildAwaitingDeploys(ctx context.Context, buildID, status, failureReason, cancelReason string) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		n, err = closeBuildAwaitingDeploysCountTx(ctx, tx, buildID, status, storable(failureReason), storable(cancelReason))
		return err
	})
	return n, err
}

func closeBuildAwaitingDeploysTx(ctx context.Context, tx pgx.Tx, buildID, carrierStatus, failureReason, cancelReason string) error {
	_, err := closeBuildAwaitingDeploysCountTx(ctx, tx, buildID, carrierStatus, failureReason, cancelReason)
	return err
}

func closeBuildAwaitingDeploysCountTx(ctx context.Context, tx pgx.Tx, buildID, carrierStatus, failureReason, cancelReason string) (int64, error) {
	targetStatus := DeployBuildFailed
	targetFailure, targetCancel := failureReason, ""
	if carrierStatus == DeployCanceled {
		targetStatus = DeployCanceled
		targetFailure = ""
		targetCancel = cancelReason
		if targetCancel == "" {
			targetCancel = fmt.Sprintf("build %s was canceled", buildID)
		}
	} else if targetFailure == "" {
		targetFailure = fmt.Sprintf("build %s failed", buildID)
	}
	tag, err := tx.Exec(ctx,
		`UPDATE deploys
		 SET status = $2, awaiting_build = false, failure_reason = $3, cancel_reason = $4,
		     finished_at = clock_timestamp(),
		     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
		 WHERE build_id = $1 AND awaiting_build AND status = $5`,
		buildID, targetStatus, targetFailure, targetCancel, DeployCreated)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// DeferAwaitingBuildDeploy transitions an awaiting-build row in place into a
// restart_deferred queued row when its service has an unadopted deploy in
// flight, keeping its deploy id. Returns deferred=false when nothing is in
// flight or the workspace policy is Override.
func (s *PGStore) DeferAwaitingBuildDeploy(ctx context.Context, id, appID string, req DeferredRequest) (_ Deploy, deferred bool, err error) {
	if err := s.awaitDeployAheadRecorded(ctx, appID); err != nil {
		return Deploy{}, false, classify("deploy", err)
	}
	var out Deploy
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockApp(ctx, tx, appID); err != nil {
			return err
		}
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT awaiting_build AND status = $3 FROM deploys WHERE id = $1 AND app_id = $2 FOR UPDATE`, id, appID, DeployCreated).Scan(&waiting); errors.Is(err, pgx.ErrNoRows) || (err == nil && !waiting) {
			return ErrAwaitingBuildDeployGone
		} else if err != nil {
			return err
		}
		if err := proceedToWaitingDeploy(ctx, tx, appID); err != nil {
			return err
		}
		if deferred, err = appWaitsForActiveDeploy(ctx, tx, appID); err != nil || !deferred {
			return err
		}
		if err := cancelPendingDeploys(ctx, tx, appID, supersededByReason(id)); err != nil {
			return err
		}
		out, err = scanDeploy(tx.QueryRow(ctx,
			`UPDATE deploys
			 SET status = $2, overlap_pending = true, restart_deferred = true, awaiting_build = false,
			     deferred_request = $3,
			     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
			 WHERE id = $1
			 RETURNING `+deployColumns,
			id, DeployQueued, req))
		return err
	})
	if err != nil {
		if errors.Is(err, ErrAwaitingBuildDeployGone) {
			return Deploy{}, false, err
		}
		return Deploy{}, false, classify("deploy", err)
	}
	if !deferred {
		return Deploy{}, false, nil
	}
	return out, true, nil
}

// promoteAwaitingBuildDeploy promotes an awaiting-build deploy row in place
// into the release just opened for its service, preserving its deploy id.
func (s *PGStore) promoteAwaitingBuildDeploy(ctx context.Context, id, appID, image string, generation int64, commit CommitInfo, replaced func(string) string) (Deploy, error) {
	if err := s.awaitDeployAheadRecorded(ctx, appID); err != nil {
		return Deploy{}, classify("deploy", err)
	}
	var d Deploy
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockApp(ctx, tx, appID); err != nil {
			return err
		}
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT awaiting_build AND status = $3 FROM deploys WHERE id = $1 AND app_id = $2 FOR UPDATE`, id, appID, DeployCreated).Scan(&waiting); errors.Is(err, pgx.ErrNoRows) || (err == nil && !waiting) {
			return ErrAwaitingBuildDeployGone
		} else if err != nil {
			return err
		}
		status, cancelReason, _, _, err := prepareDeployCreate(ctx, tx, appID, generation, replaced(id))
		if err != nil {
			return err
		}
		overlapPending := status == DeployQueued
		credentialName, err := registryCredentialName(ctx, tx, appID, ReleaseCredential(ctx))
		if err != nil {
			return err
		}
		d, err = scanDeploy(tx.QueryRow(ctx,
			`UPDATE deploys
			 SET image = $2, generation = $3, commit = $4, commit_message = $5, commit_author_at = $6,
			     build_id = NULLIF($7, ''), status = $8, overlap_pending = $9, awaiting_build = false,
			     cancel_reason = $10,
			     finished_at = CASE WHEN $8 = $11 THEN clock_timestamp() END,
			     free_plan_transition = $12, plan = $13, registry_credential_name = $14,
			     updated_at = GREATEST(updated_at + interval '1 microsecond', clock_timestamp())
			 WHERE id = $1
			 RETURNING `+deployColumns,
			id, image, generation, commit.Hash, storable(commit.Message), commit.AuthorAt, commit.BuildID, status, overlapPending, cancelReason, DeployCanceled,
			FreePlanTransition(ctx), ReleasePlan(ctx), credentialName))
		return err
	})
	if err != nil {
		if errors.Is(err, ErrAwaitingBuildDeployGone) {
			return Deploy{}, err
		}
		return Deploy{}, classify("deploy", err)
	}
	return d, nil
}

// ReapTerminalBuildAwaitingDeploys closes any awaiting-build deploy whose
// carrier build already reached a terminal non-live status.
func (s *PGStore) ReapTerminalBuildAwaitingDeploys(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE deploys AS d
		 SET status = CASE WHEN c.status = $1 THEN $1 ELSE $2 END,
		     awaiting_build = false,
		     failure_reason = CASE WHEN c.status = $1 THEN '' ELSE COALESCE(NULLIF(c.failure_reason, ''), 'build ' || d.build_id || ' failed') END,
		     cancel_reason = CASE WHEN c.status = $1 THEN COALESCE(NULLIF(c.cancel_reason, ''), 'build ' || d.build_id || ' was canceled') ELSE '' END,
		     finished_at = clock_timestamp(),
		     updated_at = GREATEST(d.updated_at + interval '1 microsecond', clock_timestamp())
		 FROM deploys AS c
		 WHERE d.awaiting_build AND d.status = $3
		   AND c.id = 'dep-' || substr(d.build_id, 5)
		   AND c.status = ANY($4)`,
		DeployCanceled, DeployBuildFailed, DeployCreated,
		[]string{DeployBuildFailed, DeployUpdateFailed, DeployPreDeployFailed, DeployCanceled})
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// BuildFanoutLedger makes a build source's fan-out durable (ADR097 §5,
// w9/m180 t002). A carrier deploy that went live is fanned out to its linked
// services once: the run that claims the build holds a lease, completes it
// when every linked service has been considered, and the reconciler's resync
// re-runs any live build whose run never completed (a bex-api restart mid
// fan-out) once its lease has expired. The fan-out itself skips a service
// already on the build, so a re-run opens no second deploy.
//
// Optional on Store: a store without it keeps the best-effort fan-out.
type BuildFanoutLedger interface {
	// ClaimBuildFanout takes the fan-out of carrier deploy deployID for lease.
	// False when it is already complete or another run holds a live lease.
	ClaimBuildFanout(ctx context.Context, deployID string, lease time.Duration) (bool, error)
	// CompleteBuildFanout records that deployID's fan-out finished.
	CompleteBuildFanout(ctx context.Context, deployID string) error
	// PendingBuildFanouts lists, per build source carrier, its latest live
	// deploy when that deploy's fan-out is incomplete and unclaimed (or its
	// lease expired). An older live build is superseded by a newer one.
	PendingBuildFanouts(ctx context.Context, lease time.Duration) ([]Deploy, error)
}

func (s *PGStore) ClaimBuildFanout(ctx context.Context, deployID string, lease time.Duration) (bool, error) {
	var id string
	err := s.Pool.QueryRow(ctx,
		`UPDATE deploys SET fanout_claimed_at = now()
		 WHERE id = $1 AND fanned_out_at IS NULL
		   AND (fanout_claimed_at IS NULL OR fanout_claimed_at < now() - make_interval(secs => $2))
		 RETURNING id`, deployID, lease.Seconds()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *PGStore) CompleteBuildFanout(ctx context.Context, deployID string) error {
	// Refuse to seal the build's fan-out if a completed service still has an
	// awaiting_build deploy on it (closes the race where CompleteAppCreation
	// released a create deploy while an earlier fan-out pass was in flight,
	// w37/031).
	_, err := s.Pool.Exec(ctx,
		`UPDATE deploys
		 SET fanned_out_at = now()
		 WHERE id = $1 AND fanned_out_at IS NULL
		   AND NOT EXISTS (
		     SELECT 1 FROM deploys d
		     JOIN apps a ON a.id = d.app_id
		     WHERE d.build_id = 'bld-' || substr(deploys.id, 5)
		       AND d.awaiting_build
		       AND d.status = $2
		       AND `+serviceAppsOnly+`
		       AND NOT a.creation_pending
		   )`, deployID, DeployCreated)
	return err
}

func (s *PGStore) PendingBuildFanouts(ctx context.Context, lease time.Duration) ([]Deploy, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+deployColumns+` FROM (
		   SELECT DISTINCT ON (d.app_id) d.*
		   FROM deploys d JOIN apps a ON a.id = d.app_id
		   WHERE a.type = $1 AND d.status = $2
		   ORDER BY d.app_id, d.finished_at DESC NULLS LAST, d.generation DESC, d.id DESC
		 ) deploys
		 WHERE fanned_out_at IS NULL
		   AND (fanout_claimed_at IS NULL OR fanout_claimed_at < now() - make_interval(secs => $3))
		 ORDER BY app_id`, TypeBuildSource, DeployLive, lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deploy
	for rows.Next() {
		d, err := scanDeploy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

const defaultFanoutLease = 10 * time.Minute

func (r *Reconciler) fanoutLease() time.Duration {
	if r.FanoutLease > 0 {
		return r.FanoutLease
	}
	return defaultFanoutLease
}

// startFanout runs one build's fan-out in the background. With a ledger, the
// run claims the build first (a concurrent run, or another replica, skips it)
// and completes it afterwards; an interrupted run's claim expires and the
// resync takes it over.
func (r *Reconciler) startFanout(ctx context.Context, b BuiltSource) {
	ledger, durable := r.Store.(BuildFanoutLedger)
	r.fanouts.Add(1)
	go func() {
		defer r.fanouts.Done()
		ctx := context.WithoutCancel(ctx)
		if durable {
			claimed, err := ledger.ClaimBuildFanout(ctx, b.DeployID, r.fanoutLease())
			if err != nil {
				log.Printf("controlplane: claim fan-out of build %s: %v", b.DeployID, err)
				return
			}
			if !claimed {
				return
			}
		}
		if err := r.BuildFanout.BuildSucceeded(ctx, b); err != nil {
			// Left open: the resync retries once the lease expires.
			log.Printf("controlplane: fan-out of build %s incomplete: %v", b.DeployID, err)
			return
		}
		if durable {
			if err := ledger.CompleteBuildFanout(ctx, b.DeployID); err != nil {
				log.Printf("controlplane: complete fan-out of build %s: %v", b.DeployID, err)
			}
		}
	}()
}

// resyncBuildFanouts re-runs the fan-out of every carrier's latest live build
// whose fan-out never completed, e.g. because bex-api restarted mid run
// (ADR097 §5, w9/m180 t002). It needs the carrier's CR for its namespace and
// name, so a carrier not yet projected waits for a later pass.
func (r *Reconciler) resyncBuildFanouts(ctx context.Context, desired []DesiredApp, byID map[string]*appv1alpha1.App) {
	ledger, ok := r.Store.(BuildFanoutLedger)
	if !ok || r.BuildFanout == nil {
		return
	}
	pending, err := ledger.PendingBuildFanouts(ctx, r.fanoutLease())
	if err != nil {
		log.Printf("controlplane: list pending build fan-outs: %v", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	tenantOf := make(map[string]string, len(desired))
	for _, d := range desired {
		if d.Type == TypeBuildSource {
			tenantOf[d.ID] = d.TenantID
		}
	}
	for _, dep := range pending {
		tenant, isCarrier := tenantOf[dep.AppID]
		cur := byID[dep.AppID]
		if !isCarrier || cur == nil {
			continue
		}
		image := dep.ResolvedImage
		if image == "" {
			image = cur.Status.Image
		}
		r.startFanout(ctx, BuiltSource{
			TenantID: tenant, CarrierID: dep.AppID, DeployID: dep.ID, BuildDeployScope: dep.BuildDeployScope, Commit: dep.CommitInfo(),
			Namespace: cur.Namespace, Carrier: cur.Name, Image: image,
		})
	}
}
