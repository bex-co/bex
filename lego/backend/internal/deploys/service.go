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

// Package deploys is the deploy-history feature (w2/m5): every rollout of a
// store-managed App is a row in lego/backend/internal/store, listable and
// triggerable over REST/GraphQL/MCP under Render's names (list_deploys /
// get_deploy / POST .../deploys) — the poll-loop a Render-trained agent
// already knows how to run. It requires the control-plane store
// (BEX_CP_DB_URI): deploy history has no CR-only equivalent to fall back to,
// so with the store unwired every verb reports core.ErrDeploysUnavailable
// (503) — the env-vars precedent, omitted rather than faked.
package deploys

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DeployStore is the Service's seam to the control-plane store — the narrow
// slice of Store it needs, the same way apps.IntentStore narrows Store to the
// lifecycle verbs' writes. *store.PGStore satisfies it.
type DeployStore interface {
	// CreateDeploy opens a deploy row; generation is the App CR's
	// metadata.generation this deploy runs under, captured once at open time
	// (w2/m10) — Cancel derives its build-Job identity from the stored value,
	// never a fresh re-fetch (store.CancelRelease). commit is the resolved commit
	// this deploy runs (w9/001), zero when unresolvable.
	CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error)
	// LatestDeployCommit returns the newest non-empty commit for the app, or
	// zero CommitInfo — rollout.Tracker carries it onto config_change rows.
	LatestDeployCommit(ctx context.Context, appID string) (store.CommitInfo, error)
	// CreateRollbackDeploy opens a "rollback"-triggered deploy row (w2/m10)
	// naming image and running resolved, provenance-tagged with the source
	// deploy id and the target's own commit metadata (w9/001).
	CreateRollbackDeploy(ctx context.Context, appID, image, resolved, rollbackOf string, generation int64, commit store.CommitInfo, triggeredBy string) (store.Deploy, error)
	// CreateRestartDeploy opens a Restart's deploy row; a latest-pending row it
	// replaces is canceled naming the restart and its undeployed change (w8/m119).
	CreateRestartDeploy(ctx context.Context, appID, image string, generation int64, commit store.CommitInfo, triggeredBy string) (store.Deploy, error)
	ListDeploys(ctx context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error)
	GetDeploy(ctx context.Context, appID, deployID string) (store.Deploy, error)
	// DeployIDByGeneration returns appID's deploy id at generation, or "" when
	// none exists.
	DeployIDByGeneration(ctx context.Context, appID string, generation int64) (string, error)
	// CancelDeploy closes a still-open deploy row canceled, recording who
	// asked for it (store.PGStore.CancelDeploy, w1/m762): Cancel's write path,
	// CAS-guarded as the reconciler's write-back is, so whichever closes the
	// row first wins.
	CancelDeploy(ctx context.Context, id string, by store.DeployCanceler) (bool, error)
	// SetAppImage clears a legacy row image when deploying from a repository.
	// Image overrides and rollbacks select a release without changing this row.
	SetAppImage(ctx context.Context, id string, image string) error
	// SetAppSuspended lifts a Free plan's suspension with the deploy that
	// applies a saved paid plan (core.DeployLiftsFreePlanSuspension).
	SetAppSuspended(ctx context.Context, id string, suspended bool) error
	// InsertServiceEventFact appends a closed lifecycle fact exactly once
	// (store.PGStore's idempotent-by-source-key insert) — Cancel's route to the
	// build_started/build_ended pair the reconciler itself can never emit for a
	// deploy it closes directly (w6/m128).
	InsertServiceEventFact(ctx context.Context, fact store.ServiceEventFact) (bool, error)
}

// CommitResolver resolves a repo ref (branch, tag, or SHA) to the exact
// commit it points at, via a GitHub connection or anonymous public lookup —
// github.Service's DeployCommitSource satisfies it (w9/001). nil on the
// Service ⇒ deploy rows carry no commit metadata (omitted, not faked).
// ok=false (nil err) means "nothing to resolve" (no connection, repo not in
// the grant, a host that cannot say). store.ErrCommitNotFound is the host's
// answer that the repository has no such commit, which refuses a deploy of a
// commit the caller named (w8/280); commit metadata is otherwise provenance,
// so callers treat any other non-nil err like ok=false rather than failing
// the deploy.
type CommitResolver interface {
	ResolveCommit(ctx context.Context, workspaceID, repoURL, ref string) (store.CommitInfo, bool, error)
}

// PullSecretPreparer materializes the source credential selected in Settings
// only when a deploy actually starts. apps.Service's bridge satisfies it.
type PullSecretPreparer interface {
	EnsurePullSecret(ctx context.Context, app *appv1alpha1.App) (string, error)
	// EnsureCredentialPullSecret refreshes credentialID's pull Secret for app
	// from its stored token, for a Restart or rollback whose release runs image
	// and recorded that credential (w8/m529), and returns the Secret and the
	// credential it holds: credentialID, or the one that replaced it. Neither:
	// the credential is gone.
	EnsureCredentialPullSecret(ctx context.Context, app *appv1alpha1.App, image, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error)
}

// DeployView is the neutral projection of a store.Deploy the adapters render
// in Render's deploy shape. CommitID/CommitMessage (w9/001) are the resolved
// commit a build-from-git deploy ran, "" when unresolved — the adapters omit
// rather than fake them. CommitAuthorAt (w2/m42) is the git author timestamp
// captured from the same GitHub commit object — nil when unavailable.
// RollbackOf is a bex extra (w2/m10): empty for every deploy except one
// Rollback created, naming the source deploy it restores.
type DeployView struct {
	ID            string
	ServiceID     string
	Status        string
	Image         string
	ImageSHA      string // Render's image.sha (w8/m122), "" while unknown and wherever Image is
	Trigger       string
	RollbackOf    string
	CommitID      string
	CommitMessage string
	// RegistryCredentialName is Render's image.registryCredential (w27/007),
	// store.Deploy's: "" for an anonymous pull and wherever Image is.
	RegistryCredentialName string
	// BuildID is the build source build this deploy shipped (Render's
	// deploy.buildId), "" for any other deploy.
	BuildID string
	// Repo and Runtime carry the Git provenance recorded on the deploy row
	// when it opened (w36/m834 t004), internal-only so public deploy DTOs stay
	// Render-compatible while buildView renders immutable build history.
	Repo    string
	Runtime string
	// BuildGone reports that the build this deploy ran on is no longer kept,
	// so it cannot be rolled back to: the registry does not hold it
	// (BuildStored, w8/m156), the build is 7 days old and the service is a
	// Free web service or was one when it made the build (freeBuildExpired,
	// w41/m5, w41/016), or a static site's
	// deploy has no retained publication to restore (staticPublicationGone,
	// w4/m197). RuntimeChanged reports that the deploy was built for a runtime
	// other than the service's current one, which no rollback runs
	// (otherRuntime, w41/m5). SettingsGone reports that the settings the deploy
	// ran with are no longer stored (settingsNotStored, w34-routine/653). All
	// are set by List and Get, which have the service at hand; false wherever
	// that is unknown.
	BuildGone      bool
	RuntimeChanged bool
	SettingsGone   bool
	CommitAuthorAt *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	StartedAt      *time.Time
	FinishedAt     *time.Time
	// PreDeployStatus is the pre-deploy command's outcome for this deploy (w1/m33):
	// "" (no step) | "running" | "succeeded" | "failed" | "canceled" (closed while
	// still running, w4/187). A deploy that fails its
	// migration is update_failed with PreDeployStatus "failed"; one that fails its
	// health check is update_failed with PreDeployStatus "" — the field is how a
	// client tells the two apart. Its logs are retrievable via the logs surface
	// (`type=predeploy`).
	PreDeployStatus string
	// InitialDeployHookStatus is how the service's one-time initialDeployHook
	// ran after this deploy went live (w33/m435): "" (it did not run for this
	// deploy) | "running" | "succeeded" | "failed". It never changes Status: a
	// deploy is live before the hook starts and stays live whatever it does.
	// Read off the App's status, which keeps the latest run only, so a deploy
	// whose failed run a later deploy retried reads "" again. Its output is in
	// the deploy's log. A bex extra beyond Render's deploy shape.
	InitialDeployHookStatus string
	// InitialDeployHookFinishedAt is when that run ended, nil while it runs:
	// where this deploy's log ends, after FinishedAt.
	InitialDeployHookFinishedAt *time.Time
	// FailureReason is the actionable cause of a failed deploy (w9/011) — the
	// operator's diagnosis (crash loop with the $PORT hint, image-pull failure,
	// build error) or a health-gate-timeout line. Empty unless Status is a
	// failure. A bex extra beyond Render's deploy shape, like RollbackOf.
	FailureReason string
	// CancelReason is the neutral cause of a non-user cancel (w4/089) — today
	// "Superseded by dep-…" when a newer release replaced this row. Empty for
	// deploys.Cancel and every non-canceled status.
	CancelReason string
	// StallReason is why an OPEN deploy is not progressing (w4/m112) — the
	// operator's live diagnosis of the current revision's pods (a failing
	// health check naming its path, a crash loop, an image pull, a quota
	// block). Empty while a rollout progresses normally, and cleared the
	// moment the deploy goes terminal, when FailureReason takes over. An
	// observation, never a verdict: a deploy carrying one may still go live.
	// A bex extra beyond Render's deploy shape, like FailureReason.
	StallReason string
	// ClearCache, BlueprintID, BlueprintSyncID and FreePlanTransition are the
	// trigger facts Render's deploy page Notices read (w1/m659): a deploy that
	// cleared the build cache, the Blueprint and sync run (public exs- and
	// exe- ids) that opened it, "" for any other deploy, and a settings deploy
	// that moved the service to the free plan. GraphQL only: Render's public
	// deploy object carries none of them.
	ClearCache         bool
	BlueprintID        string
	BlueprintSyncID    string
	FreePlanTransition bool
	// TimedOutSeconds is the rollout budget a failed deploy ran out of
	// (store.DeployEnd, w8/m146), 0 for any other deploy: Render's
	// deploy_ended reason.timedOutSeconds, which its deploy page reads as
	// "Timed out" (w1/m659).
	TimedOutSeconds int32
	// ReservedPort is the reserved port the operator's scan found the
	// deploy's instance serving HTTP on, read from its stall reason while it
	// is open and its failure reason once it failed (w1/m659); 0 for none.
	ReservedPort int32
	// triggeredBy is the identity subject that opened the deploy
	// (store.Deploy.TriggeredBy), "" for none. Never rendered as is: GraphQL's
	// triggerDetails.user names the person it resolves to.
	triggeredBy string
	// TriggerUser is Render's triggerDetails.user (w1/m756): the person who
	// triggered the deploy, as withPeople resolves TriggeredBy; nil until
	// then, and for a deploy nobody triggered.
	TriggerUser *core.UserRef
	// canceledBy is the identity subject that asked for the deploy's cancel
	// (store.Deploy.CanceledBy), "" for none. Never rendered as is: GraphQL's
	// canceledBy names the person it resolves to.
	canceledBy string
	// CanceledWithAPIKey says an API key asked for the cancel (w1/m762),
	// Render's canceledWithApiKey.
	CanceledWithAPIKey bool
	// CancelUser is Render's canceledBy (w1/m762): the person who canceled
	// the deploy, as withPeople resolves canceledBy; nil until then, and for
	// a deploy no person canceled.
	CancelUser *core.UserRef
	// TriggerType and TriggerUserAgent are Render's triggerDetails.type and
	// userAgent (w1/m805): the trigger in Render's spelling, "api" for a
	// deploy an OAuth token opened (renderTriggerType), and the client that
	// sent it, "" for any type but "api". GraphQL only: Render's REST deploy
	// carries neither.
	TriggerType      string
	TriggerUserAgent string
}

func view(a *appv1alpha1.App, d store.Deploy) DeployView {
	// A linked service's deploy names the image, and its credential, of the
	// image source build it ships (w34-routine/640): Render leaves a deploy's
	// image out for Git-backed deploys only.
	ref := cmp.Or(d.Image, d.BuildImage)
	image, sha, credential := store.PublicImageRef(ref), d.ImageSHA, cmp.Or(d.RegistryCredentialName, d.BuildCredentialName)
	// Including a config-change or rollback deploy that reuses a built image;
	// the stored ref stays, because rollback runs it. Classify from the row's
	// recorded provenance so switching an image service to Git never strips
	// historical image.{ref,sha} (w36/m834 t004).
	if store.DeployGitBacked(d.Repo, d.Commit, d.Runtime, ref, core.DeploysBuilds(a)) {
		image = ""
	}
	// A built image has a digest and may have been built with a credential, but
	// Render reports no image object for a Git-backed deploy, so no surface
	// reports either.
	if image == "" {
		sha, credential = "", ""
	}
	hookStatus, hookFinishedAt := initialDeployHookRun(a, d)
	triggerType, triggerUserAgent := renderTriggerType(d), ""
	if triggerType == renderTriggerAPI {
		triggerUserAgent = d.TriggerUserAgent
	}
	return DeployView{
		ID:                          d.ID,
		ServiceID:                   d.AppID,
		Status:                      d.Status,
		Image:                       image,
		ImageSHA:                    sha,
		RegistryCredentialName:      credential,
		Trigger:                     d.Trigger,
		RollbackOf:                  d.RollbackOf,
		CommitID:                    d.Commit,
		CommitMessage:               d.CommitMessage,
		BuildID:                     d.BuildID,
		Repo:                        d.Repo,
		Runtime:                     d.Runtime,
		CommitAuthorAt:              d.CommitAuthorAt,
		CreatedAt:                   d.CreatedAt,
		UpdatedAt:                   d.UpdatedAt,
		StartedAt:                   d.StartedAt,
		FinishedAt:                  d.FinishedAt,
		PreDeployStatus:             d.PreDeployStatus,
		InitialDeployHookStatus:     hookStatus,
		InitialDeployHookFinishedAt: hookFinishedAt,
		FailureReason:               d.FailureReason,
		CancelReason:                d.CancelReason,
		StallReason:                 d.StallReason,
		ClearCache:                  d.ClearCache,
		BlueprintID:                 ids.BlueprintPublicID(d.BlueprintID),
		BlueprintSyncID:             ids.BlueprintSyncPublicID(d.BlueprintSyncID),
		FreePlanTransition:          d.FreePlanTransition,
		TimedOutSeconds:             d.End.TimedOutSeconds,
		ReservedPort:                reservedPort(d),
		triggeredBy:                 d.TriggeredBy,
		canceledBy:                  d.CanceledBy.Subject,
		CanceledWithAPIKey:          d.CanceledBy.APIKey,
		TriggerType:                 triggerType,
		TriggerUserAgent:            triggerUserAgent,
	}
}

// reservedPort is the reserved port d's own reasons say its instance serves
// HTTP on: the open deploy's stall, else the failed deploy's verdict.
func reservedPort(d store.Deploy) int32 {
	if port := appv1alpha1.ReservedPortListener(d.StallReason); port > 0 {
		return port
	}
	return appv1alpha1.ReservedPortListener(d.FailureReason)
}

// initialDeployHookRun is the App's latest initialDeployHook run when it ran
// for d: the hook starts only once d's release is live, so only a deploy that
// went live under the run's release generation carries it.
func initialDeployHookRun(a *appv1alpha1.App, d store.Deploy) (status string, finishedAt *time.Time) {
	if a == nil || a.Status.InitialDeployHook == nil || d.Generation <= 0 {
		return "", nil
	}
	run := a.Status.InitialDeployHook
	if run.Generation != d.Generation || (d.Status != store.DeployLive && d.Status != store.DeployDeactivated) {
		return "", nil
	}
	// A running hook records no end, so its FinishedAt does not parse.
	if at, err := time.Parse(time.RFC3339, run.FinishedAt); err == nil {
		finishedAt = &at
	}
	return store.PreDeployRowStatus(run.Status), finishedAt
}

// Service lists and triggers deploys for store-managed Apps. Embeds
// *core.Base for the auth gate and GetApp (App-name lookup + tenant gate) —
// the same fetch every other feature service shares.
type Service struct {
	*core.Base
	Store DeployStore
	// Emails and UserIDs name the people who triggered and canceled a deploy
	// (GraphQL's triggerDetails.user, w1/m756, and canceledBy, w1/m762) as
	// the events feed names its people; nil leaves them null.
	Emails  core.EmailLookup
	UserIDs core.UserIDLookup
	// Kick asks the store reconciler for an early pass (store.Reconciler.Kick).
	// A deploy verb calls it after it opens or cancels a release, so the row's
	// started time and status follow within a second instead of at the next
	// 30-second resync (w8/270). nil leaves the rows to the resync.
	Kick func()
	// DeploySavedChange runs a deploy of saved configuration that waited for
	// the deploy in flight: an environment "Save and deploy" (w4/667), an
	// environment group's (w34-routine/646) or a setting's (w34-routine/649).
	// It is rollout.Tracker.DeploySavedChange; nil closes such a deploy unrun.
	DeploySavedChange func(ctx context.Context, a *appv1alpha1.App, trigger string, req store.DeferredRequest) error
	// Commits resolves the triggering ref to the exact commit a
	// build-from-git deploy runs (w9/001) — github.Service's
	// DeployCommitSource. nil ⇒ deploy rows open with no commit metadata.
	Commits CommitResolver
	// DeployHookBaseURL is BEX_API_PUBLIC_URL (for example
	// "https://api.bex.co"). It prefixes the secret trigger path returned by the
	// authenticated REST/GraphQL/MCP management surfaces. Empty keeps the path
	// relative, which is useful for local tests but not a copy-ready CI URL.
	DeployHookBaseURL string
	// DeployHookLimiter is the token-keyed limiter for the unauthenticated deploy
	// hook endpoint. It is deliberately separate from api.RateLimiter, whose
	// buckets are keyed by authenticated caller. Nil uses the fixed v1 default.
	DeployHookLimiter *DeployHookRateLimiter
	// ServiceDeployRate is Render's deploy row, ten a minute per service, keyed
	// by srv- id (w8/410): a hook call spends its service's bucket, the one the
	// REST update, deploy, resume and suspend routes spend. Nil when the API
	// limiter is off (BEX_RATE_LIMIT=0); the per-token bucket still applies.
	ServiceDeployRate *core.KeyedRateLimiter[string]
	// RateLimitNow supplies the current time for ServiceDeployRate; nil => time.Now.
	RateLimitNow func() time.Time
	// BuildNamespace is BEX_BUILD_NAMESPACE — the namespace Cancel looks for a
	// repo-backed App's in-flight build Job in (lego/operator's own build
	// namespace, must match so the Job identity resolves); empty falls back to
	// the App's own namespace, the operator's own default (w2/m10).
	BuildNamespace string
	// KpackNamespace is BEX_KPACK_BUILD_NAMESPACE, where Cancel looks for a
	// buildpack release's kpack Image; "" is in BuildNamespace.
	KpackNamespace string
	// triggerLocks is withTriggerLock's in-process fallback (app id →
	// *sync.Mutex) for a store without advisory locks.
	triggerLocks sync.Map
	// CloneSecrets refreshes a repo-backed App's private-clone credential at
	// trigger time (apps.Service's reconciler bridge, wired in the composition
	// root). GitHub App installation tokens live ONE HOUR — a manual trigger or
	// deploy hook changes the release identity and makes the operator rebuild
	// with the PREVIOUS deploy's token, which git surfaces as the misleading
	// "could not read Username" (its 401-then-prompt fallback). Found live on
	// prod 2026-07-17 (agentmarketcap-1: every trigger=api build failed at
	// clone while webhook-triggered siblings built fine). nil ⇒ no refresh
	// (GitHub integration off), prior behavior.
	CloneSecrets store.CloneSecreter
	// PullSecrets resolves the pending image/Dockerfile credential at trigger
	// time. Source-save validation is deliberately read-only so it cannot replace
	// the active release's deterministic pull Secret before this point.
	PullSecrets PullSecretPreparer
	// EnvironmentKeys authorizes reading a service's env var keys and secret
	// file names, as its Environment page does (secrets.EnvironmentKeysAccess):
	// RollbackComparison names them (w1/m646). nil leaves can_view_activity the
	// only gate.
	EnvironmentKeys func(ctx context.Context, service string) error
	// EnvGroupIDsByName is the acting workspace's env groups, name to id
	// (envgroups.Service's GroupIDsByName). RollbackComparison names a
	// rollback's linked groups and counts the deleted ones with it; nil counts
	// every recorded group as surviving, named by its id.
	EnvGroupIDsByName func(ctx context.Context) (map[string]string, error)
	// CheckBuildSourceLinks and LinkBuildSource are apps.Service's batch
	// ceiling check (BuildSourceLinksCheck) and its update-service
	// buildSourceId link (LinkBuildSource, with the command the service has),
	// which LinkServices links through (w2/m914):
	// deploys must not import apps. nil answers LinkServices unavailable.
	// serviceIDs are canonical public ids: LinkServices resolves each
	// requested spelling first, so the check counts the same linked set the
	// single link's gate counts.
	CheckBuildSourceLinks func(ctx context.Context, carrier *appv1alpha1.App, serviceIDs []string) (map[string]bool, error)
	LinkBuildSource       func(ctx context.Context, serviceID, buildSourceID string) error
}

// deployWorkspace resolves the workspace whose GitHub connection owns this
// App's clone token — the App's own tenant label first (the deploy hook
// carries no caller identity), then the caller's tenant, then the
// single-workspace default; the same precedence as apps.Service's
// deployWorkspace, duplicated because deploys must not import apps.

// openRelease is the one critical section every deploy trigger shares —
// Trigger (API, deploy hook, restart) and Rollback (w8/m46). Near-simultaneous
// triggers used to interleave: each wrote the row image, computed its release
// generation from its OWN earlier read, and merge-patched the CR without a
// resourceVersion, so the newest trigger could lose, both could close
// canceled, and a deploy row could record another caller's image. Now, per
// app:
//
//   - one trigger at a time (a Postgres advisory lock when the store provides
//     one, so bex-api replicas agree; an in-process lock otherwise);
//   - the App is re-read under the lock, so the release generation derives
//     from the newest accepted trigger, never a stale pre-lock copy;
//   - rowWrite (the projector-owned row image) runs before the CR patch, and
//     the patch carries an optimistic lock, re-read and re-applied on conflict;
//   - the deploy row opens inside the same section with the generation the
//     patch produced, so rows are ordered like releases and the newest one is
//     the release the CR names — the reconciler's superseded-row close then
//     cancels every earlier open row by that ordering. open's ctx carries the
//     release the patched App reports adopted (store.WithAdoptedRelease), so
//     the row waits behind a waiting deploy the operator already runs
//     (w8/396).
//
// a is updated in place with the patched CR.
func (s *Service) openRelease(ctx context.Context, a *appv1alpha1.App, appID string, rowWrite func(context.Context) error,
	mutate func(ctx context.Context, a *appv1alpha1.App, release int64) error, open func(ctx context.Context, release int64) (store.Deploy, error)) (store.Deploy, error) {
	var d store.Deploy
	err := s.withTriggerLock(ctx, appID, func(ctx context.Context) error {
		// Deleted and recreated under its name while the trigger waited for
		// the lock, the App there is another service's (w5/157).
		if err := core.RereadApp(ctx, s.Client, a); err != nil {
			return err
		}
		// Deleted while the trigger waited for the lock (w8/023).
		if err := core.NotFoundIfDeleting(a); err != nil {
			return err
		}
		// A deferred deploy is checked under the lock, before the App
		// changes: another replica may have run it already (w5/m284).
		if id := store.DeferredDeployID(ctx); id != "" {
			if checker, ok := s.Store.(deferredDeployChecker); ok {
				if err := checker.CheckDeferredDeploy(ctx, id, appID); err != nil {
					return err
				}
			}
		}
		// An awaiting-build deploy is likewise checked before mutating the App
		// CR so a concurrent cancel or fan-out retry never double-releases it.
		if id := store.AwaitingBuildDeployID(ctx); id != "" {
			if checker, ok := s.Store.(buildAwaitingDeployStore); ok {
				if err := checker.CheckAwaitingBuildDeploy(ctx, id, appID); err != nil {
					return err
				}
			}
		}
		if rowWrite != nil {
			if err := rowWrite(ctx); err != nil {
				return err
			}
		}
		var previous int64
		if err := rollout.PatchAppLocked(ctx, s.Client, a, func(a *appv1alpha1.App) error {
			previous = a.Generation
			return mutate(ctx, a, previous+1)
		}); err != nil {
			return err
		}
		var err error
		d, err = open(store.WithReleasePlan(store.WithAdoptedRelease(ctx, a), a), patchedGeneration(previous, a.Generation))
		return err
	})
	if err == nil {
		s.kickReconciler()
	}
	return d, err
}

// kickReconciler is Service.Kick when one is wired.
func (s *Service) kickReconciler() {
	if s.Kick != nil {
		s.Kick()
	}
}

// withTriggerLock runs fn holding the per-app trigger lock. A hand-applied App
// (no row id) still serializes in-process on its object name.
func (s *Service) withTriggerLock(ctx context.Context, appID string, fn func(context.Context) error) error {
	if locker, ok := s.Store.(store.AppLocker); ok && appID != "" {
		return locker.WithAppAdvisoryLock(ctx, appID, fn)
	}
	mu, _ := s.triggerLocks.LoadOrStore(appID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	return fn(ctx)
}

// appStoreID resolves an already-fetched App CR to its control-plane row id
// (the bex.co/app-id label store.Reconciler stamps) — the key deploy rows are
// stored under. Empty for a hand-applied App: it never had a row, so it never
// has deploy history.
func appStoreID(a *appv1alpha1.App) string { return a.Labels[store.LabelAppID] }

// errUnknownDeployMode and errUnknownClearCache refuse a value outside
// Render's DeployMode and clearCache enums in the words REST's request gate
// answers for an enum parameter, its values in the pinned OpenAPI's order
// (render-public-api-1.json), so GraphQL and MCP refuse what REST refuses
// instead of running a full build and deploy (w37/m978). Neither repeats the
// value sent (w22/m1214).
var (
	errUnknownDeployMode = fmt.Errorf("%w: deployMode must be one of deploy_only|build_and_deploy", core.ErrBadRequest)
	errUnknownClearCache = fmt.Errorf("%w: clearCache must be one of clear|do_not_clear", core.ErrBadRequest)
)

// renderListedDeployStatuses are Render's deploy statuses in the order its
// list's refusal names them, which is not the pinned OpenAPI's.
var renderListedDeployStatuses = []string{"created", "build_in_progress", "update_in_progress", "live", "deactivated", "build_failed", "update_failed", "canceled", "pre_deploy_in_progress", "pre_deploy_failed", "queued"}

// errUnknownDeployStatus is Render's refusal of a deploy status it does not
// know, a blank or padded one and one in another case included (read live
// 2026-12-25, w6/422): 400 `invalid deploy status: <v>. valid statuses are
// [created build_in_progress …]`, the first such status named. It repeats the
// status only when it is made of an id's characters (core.IDCharacters,
// ADR006), where Render repeats it as sent. Every surface refuses so, where
// GraphQL and MCP used to list nothing (w37/m978).
func errUnknownDeployStatus(status string) error {
	return core.BadRequestSentence("invalid deploy status" + core.RepeatedID(": ", status) +
		". valid statuses are [" + strings.Join(renderListedDeployStatuses, " ") + "]")
}

// ListFilter is the neutral shape the REST/GraphQL/MCP adapters translate
// Render's status, exclusive created/updated/finished time bounds, keyset
// cursor, and limit params into. A zero limit (absent) is bounded by the
// store at core.MaxPageLimit, as are values above it (codex-security
// round-6 #7).
type ListFilter struct {
	Statuses       []string
	CreatedBefore  time.Time
	CreatedAfter   time.Time
	UpdatedBefore  time.Time
	UpdatedAfter   time.Time
	FinishedBefore time.Time
	FinishedAfter  time.Time
	Cursor         string
	// After is the position a REST cursor carries, which another service's
	// deploy cursor names too (w6/m1165); Cursor is a deploy of this service.
	After core.KeysetCursor
	Limit int
}

// FilterOf builds a ListFilter from the params in the string form every
// adapter has them in (a query value, a GraphQL argument, an MCP tool field)
// — one translator for all three surfaces, the events.FilterOf precedent, so
// a REST call and a tool call with the same params cannot page differently.
// Unlike events' permissive reading, a malformed value is core.ErrBadRequest
// (400): events falls back to its default window, but deploys has none —
// silently dropping a bound (or turning a negative limit into "absent",
// which the store reads <=0 as) would return the default page as if it were
// the filtered one. A limit is 0 (absent, the store's page), Render's 1-100,
// or the first 1000 a zero limit reads (core.ZeroFirstThousand, w6/m1164),
// and every status is one of Render's: a status outside them would answer an
// empty list as if no deploy had it (w37/m978).
func FilterOf(statuses []string, createdBefore, createdAfter, updatedBefore, updatedAfter, finishedBefore, finishedAfter *string, cursor string, limit int) (ListFilter, error) {
	// A time that does not parse is judged first, in Render's filter parser's
	// words (core.FilterFieldTimes, w6/417), and a cursor no list issued
	// before the status and the limit, as REST's gate judges them (w6/m1165):
	// a deploy's cursor is its dep- id.
	times, err := core.FilterFieldTimes.ParseArgs(
		[]string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter", "finishedBefore", "finishedAfter"},
		[]*string{createdBefore, createdAfter, updatedBefore, updatedAfter, finishedBefore, finishedAfter})
	if err != nil {
		return ListFilter{}, err
	}
	if err := core.CheckBareCursor(cursor, nil, ids.Deploy); err != nil {
		return ListFilter{}, err
	}
	if err := core.ZeroFirstThousand.CheckPageLimit(limit); err != nil {
		return ListFilter{}, err
	}
	known := store.DeployStatuses()
	if i := slices.IndexFunc(statuses, func(status string) bool { return !slices.Contains(known, status) }); i >= 0 {
		return ListFilter{}, errUnknownDeployStatus(statuses[i])
	}
	// A window that ends before it starts holds no deploy, and Render lists
	// none for it (read live 2026-12-25 and 2026-12-27, w6/m1173).
	return ListFilter{Statuses: statuses, Cursor: cursor, Limit: limit,
		CreatedBefore: times[0], CreatedAfter: times[1], UpdatedBefore: times[2], UpdatedAfter: times[3],
		FinishedBefore: times[4], FinishedAfter: times[5]}, nil
}

// List returns a service's deploy history, newest first (Render's
// list_deploys / GET .../deploys), narrowed by filter (w2/m31) — a zero
// ListFilter returns the newest core.MaxPageLimit page (cursor for the
// rest). A hand-applied App has no history: an empty list, not an error.
func (s *Service) List(ctx context.Context, service string, filter ListFilter) ([]DeployView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, service)
	if err != nil {
		return nil, err
	}
	return s.listFetched(ctx, a, filter)
}

// listFetched is List for an App the caller already authorized, which
// AuthorizeApp returns only while no delete was accepted (w3/m81).
func (s *Service) listFetched(ctx context.Context, a *appv1alpha1.App, filter ListFilter) ([]DeployView, error) {
	if s.Store == nil {
		return nil, core.ErrDeploysUnavailable
	}
	appID := appStoreID(a)
	if appID == "" {
		return []DeployView{}, nil
	}
	deploys, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{
		Statuses:       filter.Statuses,
		CreatedBefore:  filter.CreatedBefore,
		CreatedAfter:   filter.CreatedAfter,
		UpdatedBefore:  filter.UpdatedBefore,
		UpdatedAfter:   filter.UpdatedAfter,
		FinishedBefore: filter.FinishedBefore,
		FinishedAfter:  filter.FinishedAfter,
		Cursor:         filter.Cursor,
		After:          filter.After,
		Limit:          filter.Limit,
	})
	if err != nil {
		return nil, err
	}
	// A read that cannot learn where the builds came from, or which settings
	// are stored, still answers: each row is judged on its own record, and the
	// verb decides.
	origins, _ := s.buildOrigins(ctx, a, deploys...)
	records, _ := s.releaseRecords(ctx, a, deploys...)
	out := make([]DeployView, len(deploys))
	// A static site reads each row's retained publication from the cluster,
	// up to a zero limit's 1000 rows (core.ZeroFirstThousand), so the reads
	// run a few at a time rather than one after another.
	var rows errgroup.Group
	rows.SetLimit(restoreViewReads)
	for i, d := range deploys {
		rows.Go(func() error {
			out[i] = s.restoreView(ctx, a, d, origins, records)
			return nil
		})
	}
	_ = rows.Wait()
	return out, nil
}

// restoreViewReads is how many rows' static publications a list reads at once.
const restoreViewReads = 8

// restoreView is view with whether d can still be rolled back to, as the verb
// judges it: its build (restoreRefusal, and a static site's retained
// publication) and its settings (settingsNotStored).
func (s *Service) restoreView(ctx context.Context, a *appv1alpha1.App, d store.Deploy, origins map[string]store.BuildOrigin, records map[int64]bool) DeployView {
	v := view(a, d)
	v.SettingsGone = settingsGone(a, d, records)
	v.BuildGone = !BuildStored(a, d) || freeBuildExpired(a, d, origins, s.Now()) || s.staticPublicationGone(ctx, a, d)
	v.RuntimeChanged = otherRuntime(a, d, origins) != ""
	return v
}

// Get fetches one deploy by dep-… id, scoped to service (Render's
// get_deploy / GET .../deploys/{deployId}). A deployId belonging to a
// different service, or a hand-applied service with no history at all, is
// core.ErrNotFound — the same "not yours" shape GetApp's tenant gate uses,
// never a cross-app leak through the id alone.
func (s *Service) Get(ctx context.Context, service, deployID string) (DeployView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, service)
	if err != nil {
		return DeployView{}, err
	}
	return s.getFetched(ctx, a, deployID)
}

// getFetched is Get for an App the caller already authorized.
func (s *Service) getFetched(ctx context.Context, a *appv1alpha1.App, deployID string) (DeployView, error) {
	if s.Store == nil {
		return DeployView{}, core.ErrDeploysUnavailable
	}
	appID := appStoreID(a)
	if appID == "" {
		return DeployView{}, core.NotFound("deploy")
	}
	d, err := s.Store.GetDeploy(ctx, appID, deployID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return DeployView{}, core.NotFound("deploy")
		}
		return DeployView{}, err
	}
	origins, _ := s.buildOrigins(ctx, a, d)
	records, _ := s.releaseRecords(ctx, a, d)
	return s.restoreView(ctx, a, d, origins, records), nil
}

// TriggerParams carries the optional body fields of Render's CreateDeploy
// request (commitId, clearCache, deployMode, imageUrl) that bex can honestly honor.
// Zero value = default behavior (Branch HEAD, full build-and-deploy).
type TriggerParams struct {
	// CommitID pins the build to a specific Git ref instead of Branch HEAD.
	// Rejected for image-backed and cron_job services. Internal restarts retain
	// the live release's commit without accepting a caller-chosen ref.
	CommitID string
	// DeployMode selects the deploy strategy. "deploy_only" deploys the commit
	// of the service's newest deploy, on a stored build of it when there is one
	// (for repo-backed services and static sites, deployNewestCommit, w7/124;
	// for build-source-linked services via the
	// source's current build, and for image-backed services by re-pulling the
	// saved image, w4/m991, w35/m1087). Empty or "build_and_deploy" is the
	// normal full-rebuild path. As on Render, "deploy_only" refuses CommitID,
	// ImageURL and ClearCache "clear" (w8/377), and BuildID refuses any
	// DeployMode.
	DeployMode string
	// ImageURL overrides the image for this deploy (Render's imageUrl). Only
	// accepted for image-backed services; rejected with ErrBadRequest for
	// repo-backed ones (the origin-safety rule: a git-sourced service must be
	// rebuilt from source — swapping its image at trigger time would silently
	// divorce the running container from the committed source and is always a
	// mistake, not an oversight). For an image-backed service it must keep the
	// configured registry host, repository and image name — only the tag or
	// digest changes (Render's contract, w8/042).
	ImageURL string
	// ClearCache is Render's "clear" | "do_not_clear" string enum (its
	// dashboard's "Clear build cache and deploy"). When the operator's per-App
	// layer cache is enabled (BEX_BUILD_CACHE=s3 in production, w9/m492, or
	// registry), "clear" stamps a release-scoped reset on the App so that
	// generation purges and rebuilds without importing prior layers and still
	// exports a fresh cache (w7/m88). With
	// the gate off, both values remain behavioral no-ops (ephemeral BuildKit
	// Jobs already start empty). Empty = omitted = do_not_clear.
	ClearCache string
	// restart marks a Restart's trigger: CommitID is the live deploy's commit,
	// not a caller-chosen ref. Unexported, so no surface can set it.
	restart bool
	// pushed marks CommitID as a git push's, on the deploy of a save that took
	// the place of the push's (store.DeferredRequest.Pushed).
	pushed bool
	// BuildID deploys this build of the service's build source (Render's
	// buildId) instead of the source's current build.
	BuildID string
	// DisableAutoDeploy turns auto-deploy off in the release write that pins
	// CommitID, as Render's dashboard "Deploy a specific commit" and a deploy
	// hook's ref do (w4/m431). Render's API and CLI keep auto-deploy, so REST
	// and MCP never set it. Refused without a CommitID.
	DisableAutoDeploy bool
	// build is the build a build-source fan-out ships, resolved once for
	// every linked service; nil resolves it per deploy (BuildID or current).
	build *sourceBuild
	// newest is what a deploy_only trigger builds when no build of the newest
	// deploy's commit is stored; nil for any other trigger.
	newest *newestCommit
	// firstBuild marks a fan-out that completes a linked service's first
	// deploy, which waits for this very build (BuildSucceeded), so the
	// fan-out never waits behind it.
	firstBuild bool
	// autoDeploy marks a deploy nobody asked for (a build-source fan-out): it
	// runs only while the service's auto-deploy is on, decided under the
	// trigger lock, so one that raced a rollback, which turns auto-deploy off,
	// leaves the rollback in place (w34-routine/665).
	autoDeploy bool
	// invalid is an argument an adapter could not read (an unknown clearCache
	// or deployMode, a blank commitId, imageUrl or buildId): the trigger
	// refuses it once the caller is authorized, so a caller with no access
	// reads that refusal and its denied audit row, never how to shape the
	// call (w22/m1212).
	invalid error
	// resume marks the deploy a Resume opens (Service.ResumeDeploy, w5/m773): it
	// is the resume's own App change, run in the release write, which also
	// marks the release as the resume's and leaves the App suspended until
	// its deploy is live. ResumeDeploy checked that nothing is in flight, so it
	// never waits.
	resume func(*appv1alpha1.App)
}

// paramsAsSent is the commit, image and build a REST, GraphQL or MCP caller
// named for a deploy, nil where it left one out. A blank one is refused once
// the caller is authorized: read as left out, it deployed the branch's newest
// commit or the saved image, which nobody asked for (w34-routine/581). What
// Render's REST answers to one is unread (ADR018 § Deploys, Trigger a deploy).
func paramsAsSent(commitID, imageURL, buildID *string) TriggerParams {
	return TriggerParams{
		CommitID: ptr.Deref(commitID, ""), ImageURL: ptr.Deref(imageURL, ""), BuildID: ptr.Deref(buildID, ""),
		invalid: cmp.Or(
			core.BlankArgument(commitID, "commitId must name the commit to deploy; leave it out to deploy the newest commit on the service's branch"),
			core.BlankArgument(imageURL, "imageUrl must name the image to deploy; leave it out to deploy the service's saved image"),
			core.BlankArgument(buildID, "buildId must name the build to deploy; leave it out to deploy the build source's current build"),
		),
	}
}

// Trigger starts a fresh deploy (Render's POST .../deploys): bumps
// spec.RestartedAt to create a new release identity/generation — triggering the
// operator to rebuild/restart — then opens a dep-… row (trigger "api") stamped
// with that generation so Cancel can later find the right build Job.
//
// p.CommitID, if non-empty, sets spec.BuildCommit so the operator checks out
// that ref instead of Branch HEAD. A trigger without a commitId resolves the
// branch head and pins that SHA (or "" when it cannot be resolved), so each
// trigger builds exactly one commit. Pinning alone does not turn autoDeploy
// off: Render's API says commitId "does not disable autodeploys". The
// dashboard's "Deploy a specific commit" and a deploy hook's ref do, through
// p.DisableAutoDeploy in the same write (w4/m431). Restart pins the live
// commit instead of the branch head.
//
// p.DeployMode "deploy_only" deploys no newer code than the service's newest
// deploy did:
//   - repo-backed service, static sites included: runs the commit of its newest
//     deploy, with no build step when a build of it is stored
//     (deployNewestCommit, w4/m991, w7/124); a service that never went live is
//     refused with ErrBadRequest.
//   - build-source-linked service: accepted (it builds nothing itself; it
//     ships the source's current build, as every deploy of it does).
//   - image-backed service: accepted (nothing to build regardless of mode).
//   - with commitId, imageUrl or clearCache "clear": rejected with
//     ErrBadRequest on any service, as Render's contract says (w8/377).
//
// Suspended services refuse the trigger: there is nothing to roll.
// TriggerManual is Trigger as the dashboard's Manual Deploy action fires
// it (w4/413): the row records Render's "manual" cause, not "api", so the
// deploy list and the events feed can tell a click from an API call.
func (s *Service) TriggerManual(ctx context.Context, service string, p TriggerParams) (DeployView, error) {
	return s.trigger(ctx, service, p, store.TriggerManual)
}

func (s *Service) Trigger(ctx context.Context, service string, p TriggerParams) (DeployView, error) {
	return s.trigger(ctx, service, p, store.TriggerAPI)
}

func (s *Service) trigger(ctx context.Context, service string, p TriggerParams, trigger string) (DeployView, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
		return DeployView{}, err
	}
	// Every deploy Render's Manual Deploy menu and API offer (the latest
	// commit, a chosen commit, a chosen build, another tag or digest of the
	// configured image, a cleared build cache) is Render's "Trigger service
	// deploys", which its role table gives a Contributor
	// (render.com/docs/team-members, read 2026-11-23), so each is can_operate
	// (w9/m622). Until then a chosen commit, image or build needed can_create
	// (w1/m68, codex round-5 F2). What a deploy may name stays bounded by the
	// service's saved configuration, which only can_create changes: its
	// repository, its image (validateTrigger's same-image rule) and its build
	// source.
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, service)
	if err != nil {
		return DeployView{}, err
	}
	if p.invalid != nil {
		return DeployView{}, p.invalid
	}
	// Only now, with the caller authorized, does the call spend the
	// service's deploy row, keyed by its srv- id so every spelling and
	// surface shares one ten-a-minute budget (core.SettleDeployRowSpend,
	// w37/m980).
	now := time.Now()
	if s.RateLimitNow != nil {
		now = s.RateLimitNow()
	}
	if err := core.SettleDeployRowSpend(ctx, s.ServiceDeployRate, now, core.AppPublicID(a)); err != nil {
		return DeployView{}, err
	}
	// Validation first, in triggerFetched's own order (deleting, then
	// validateTrigger): an unknown deployMode, a suspended service, a
	// commitId on an image-backed service and the like are refusals on
	// their own merits, never masked by the billing refusal a valid
	// trigger meets below. Both checks are pure reads of the fetched App,
	// so triggerFetched re-judging them on the same App cannot diverge.
	if err := core.NotFoundIfDeleting(a); err != nil {
		return DeployView{}, err
	}
	if err := s.validateTrigger(service, a, p); err != nil {
		return DeployView{}, err
	}
	// A deploy of a chosen image or commit is not one of the actions Render
	// restricts in a protected environment, so it asks for no phrase (w8/187).
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return DeployView{}, err
	}
	return s.triggerFetched(ctx, service, a, p, trigger)
}

// Rebuild is a full rebuild from the latest commit, recorded as the
// configuration change that asked for it: an environment save's "Save,
// rebuild, and deploy" for a service or an environment group (w4/347). Manual
// Deploy keeps Trigger's api cause; this one reads as config_change, so REST
// reports service_updated and events carry envUpdated, not manual, as for any
// other configuration-forced rollout (w6/m51). Its authorization is
// can_operate, like every Trigger.
func (s *Service) Rebuild(ctx context.Context, service string) (DeployView, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
		return DeployView{}, err
	}
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, service)
	if err != nil {
		return DeployView{}, err
	}
	// Validation first, as in trigger: a suspended service's rebuild is
	// refused on its own merits, never masked by the billing gate.
	if err := core.NotFoundIfDeleting(a); err != nil {
		return DeployView{}, err
	}
	if err := s.validateTrigger(service, a, TriggerParams{}); err != nil {
		return DeployView{}, err
	}
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return DeployView{}, err
	}
	return s.triggerFetched(ctx, service, a, TriggerParams{}, store.TriggerConfigChange)
}

// ResumeDeploy opens the deploy a user's Resume brings a suspended service back
// through (w5/m773), as Render's does: "Most services come back through a new
// deploy, which for a service built from a Git repo builds the latest commit
// on its branch, so the code that comes back can be newer than what was running
// when it was suspended. Such a service is not serving again until that deploy
// is live" (render-oss/render-mcp-server@e293e857, resume_service). It is a
// deploy as Trigger opens one, recorded as service_resumed with the caller: a
// repo-backed service builds its branch head, an image-backed one deploys its
// saved image reference again, a linked one ships its build source's current
// build, and the changes saved while it was suspended ship with it. resume is
// the resume's own App change, which rides the release write. The App stays
// suspended, marked with the release (AnnotationResumeReleaseGeneration), so
// the operator rolls that release out behind the suspended answer and the
// control plane lifts the suspension once its deploy is live; a deploy that
// fails or is canceled leaves the service suspended.
//
// "" with opened false and a nil error opens nothing, and the caller resumes
// the service at once: it is not store-managed, or its repository has no
// commits to deploy (w4/m995). A deploy of this service's
// resume already in flight is answered as its id with opened false: a
// repeated Resume changes nothing. Any other deploy in flight does not bring
// the service back (w37/m977): the suspension ended its rollout, or ends it
// once the control plane's next pass cancels it, so the resume opens its own
// release beside it, which replaces it.
func (s *Service) ResumeDeploy(ctx context.Context, service string, a *appv1alpha1.App, resume func(*appv1alpha1.App)) (deployID string, opened bool, err error) {
	appID := appStoreID(a)
	if s.Store == nil || appID == "" {
		return "", false, nil
	}
	if pending, ok := a.ResumeRollingRelease(); ok {
		open, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses(), Limit: 1})
		if err != nil {
			return "", false, err
		}
		if len(open) > 0 && open[0].Generation == pending {
			return open[0].ID, false, nil
		}
	}
	d, err := s.triggerFetched(ctx, service, a, TriggerParams{resume: resume}, store.TriggerServiceResumed)
	if errors.Is(err, core.ErrRepoEmpty) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return d.ID, true, nil
}

// Restart selects the live release's artifact and configuration without changing
// saved settings; a static site's is its retained publication, re-served with
// no build (w32/049). For a legacy repo deploy with no resolved artifact, or a
// static release with no retained publication, it retains the existing
// commit-pinned rebuild fallback; this cannot promise historical configuration
// that was never recorded.
//
// Authorization is can_operate, like every Trigger, so a Contributor
// restarts. REST, GraphQL (restartServer), MCP and the dashboard all restart
// through this verb.
//
// server_restarted is recorded once the restart was accepted, whether it runs
// now or waits for the deploy in flight (w8/379): every refusal below comes
// after authorization, and a refused restart used to land in the feed and
// fire the webhook as one.
func (s *Service) Restart(ctx context.Context, service string) (DeployView, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, service)
	if err != nil {
		return DeployView{}, err
	}
	d, err := s.restart(ctx, service, a)
	if err != nil {
		return DeployView{}, err
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbDeploysRestart)
	return d, nil
}

func (s *Service) restart(ctx context.Context, service string, a *appv1alpha1.App) (DeployView, error) {
	// Render: "Restart the service with the provided ID. Not supported for
	// cron jobs." A cron job has no running instance to restart; this used to
	// answer 200 and open a live deploy row while nothing ran (w8/040). The
	// type refusal is a 400 on its own merits, so it answers before the
	// billing gate a restartable service meets below.
	if a.Spec.Type == appv1alpha1.TypeCronJob {
		return DeployView{}, fmt.Errorf("%w: restart is not supported for cron jobs; trigger a run instead", core.ErrBadRequest)
	}
	// The suspended/unmanaged refusals validateTrigger judges for a restart
	// are pure reads of the fetched App, and every path below re-judges them
	// before any write (deferRestart, restartSelectedRelease, then
	// triggerFetched): answer them on their own merits before the billing
	// gate a valid restart meets, never masked by it.
	if err := s.validateTrigger(service, a, TriggerParams{restart: true}); err != nil {
		return DeployView{}, err
	}
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return DeployView{}, err
	}
	if d, deferred, err := s.deferRestart(ctx, service, a); deferred || err != nil {
		return d, err
	}
	return s.restartNow(ctx, service, a)
}

// restartNow restarts the release serving now: Restart's path once no deploy
// is in flight, and the deferred-deploy worker's when one has settled.
func (s *Service) restartNow(ctx context.Context, service string, a *appv1alpha1.App) (DeployView, error) {
	if selected, err := s.restartSelectedRelease(ctx, service, a); selected != nil || err != nil {
		if err != nil {
			return DeployView{}, err
		}
		return *selected, nil
	}
	// Every source type needs a live release: without one, an image service
	// would deploy its saved image, never deployed before (w8/379).
	commit, err := s.liveCommit(ctx, service, a)
	if err != nil {
		return DeployView{}, err
	}
	p := TriggerParams{restart: true}
	if a.Spec.Repo != "" {
		p.CommitID = commit
	}
	return s.triggerFetched(ctx, service, a, p, store.TriggerRestart)
}

// liveCommit is the commit a service's live release was built from. A service
// with no live deploy — its first deploy is still in flight, or every deploy
// failed — has no running release to restart, so it is refused rather than
// silently deploying the branch head or the saved image. A live deploy whose
// commit was never resolved (no GitHub connection) falls back to
// spec.buildCommit, the ref the last build was pinned to; empty means that
// build used the branch head, which is then all a restart can rebuild.
func (s *Service) liveCommit(ctx context.Context, service string, a *appv1alpha1.App) (string, error) {
	if s.Store == nil {
		return "", core.ErrDeploysUnavailable
	}
	appID := appStoreID(a)
	if appID == "" {
		return "", fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, service)
	}
	live, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive}, Limit: 1})
	if err != nil {
		return "", err
	}
	if len(live) == 0 {
		return "", fmt.Errorf("%w: service %q has no live deploy to restart; deploy it first", core.ErrConflict, service)
	}
	if live[0].Commit != "" {
		return live[0].Commit, nil
	}
	return a.Spec.BuildCommit, nil
}

// validateTrigger holds every reason a trigger is refused before anything is
// mutated. The checks are order-insensitive and read only the App spec and the
// caller's params, so a rejection can never leave a half-applied deploy.
func (s *Service) validateTrigger(service string, a *appv1alpha1.App, p TriggerParams) error {
	if s.Store == nil {
		return core.ErrDeploysUnavailable
	}
	// deployMode and clearCache are enum-validated first, as REST's request
	// gate refuses them before anything else, and here so GraphQL and MCP
	// refuse a typo identically instead of running a full build and deploy
	// (w37/m978). "clear" stamps a release-scoped cache reset; anything else
	// (including omission) leaves prior-cache import intact for that
	// generation (w7/m88).
	if p.DeployMode != "" && p.DeployMode != "deploy_only" && p.DeployMode != "build_and_deploy" {
		return errUnknownDeployMode
	}
	if p.ClearCache != "" {
		if _, err := clearCacheArg(p.ClearCache); err != nil {
			return err
		}
	}
	if a.Spec.Suspended && p.resume == nil {
		// A deploy that applies a paid plan saved on a service its Free plan
		// alone holds lifts that hold (w6/m609). A restart lifts nothing: it
		// runs the Free release again, so it names that deploy as the way
		// back, as Render restores such a service only "by moving it to any
		// paid compute plan" (render.com/docs/free, w5/m929).
		if !core.DeployLiftsFreePlanSuspension(a) {
			return fmt.Errorf("%w: service %q is suspended", core.ErrConflict, service)
		}
		if p.restart {
			plan, _ := tiers.Compute.ByID(a.Spec.Tier)
			return fmt.Errorf("%w: service %q is suspended; deploy it to apply its saved %s plan and run it again",
				core.ErrConflict, service, plan.RenderPlan)
		}
	}
	if appStoreID(a) == "" {
		return fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, service)
	}
	if p.DisableAutoDeploy && p.CommitID == "" {
		return fmt.Errorf("%w: disableAutoDeploy needs a commitId: only a deploy of a specific commit turns auto-deploy off", core.ErrBadRequest)
	}
	if p.BuildID != "" {
		if a.Spec.BuildSource == nil {
			return fmt.Errorf("%w: buildId is only for a service linked to a build source; service %q is not", core.ErrBadRequest, service)
		}
		if p.CommitID != "" || p.ImageURL != "" || p.DeployMode != "" {
			return fmt.Errorf("%w: buildId cannot be combined with commitId, imageUrl or deployMode", core.ErrBadRequest)
		}
	}
	// A service linked to a build source has both Spec.Repo and Spec.Image
	// empty; it deploys only builds from its linked build source (optionally
	// naming buildId), never an ad-hoc imageUrl or commitId. It builds nothing
	// itself, so deploy_only is the deploy it already makes (w4/m991).
	if a.Spec.BuildSource != nil {
		if p.ImageURL != "" {
			return fmt.Errorf("%w: imageUrl is not supported for services linked to a build source; use buildId instead", core.ErrBadRequest)
		}
		if p.CommitID != "" && !p.restart {
			return fmt.Errorf("%w: commitId is not supported for services linked to a build source; build the commit on the build source and deploy with buildId", core.ErrBadRequest)
		}
	}
	// Render's create-deploy contract: "deploy_only cannot be combined with
	// commitId, imageUrl, or clearCache, as those are build related fields"
	// (w8/377). clearCache defaults to do_not_clear there, so only an explicit
	// clear is a mix; the pinned CLI sends do_not_clear on every create.
	if p.DeployMode == "deploy_only" && (p.CommitID != "" || p.ImageURL != "" || p.ClearCache == "clear") {
		return fmt.Errorf("%w: deployMode \"deploy_only\" cannot be combined with commitId, imageUrl, or clearCache, "+
			"as those are build related fields", core.ErrBadRequest)
	}
	// imageUrl is rejected for repo-backed services: bex rebuilds from source on
	// every trigger; swapping the image would silently divorce the running
	// container from the committed code. For an image-backed service it may only
	// pick another tag or digest of the configured image (below).
	if p.ImageURL != "" && a.Spec.Repo != "" {
		return fmt.Errorf("%w: imageUrl is not supported for repo-backed services — "+
			"bex rebuilds from source on every trigger; use commitId to pin a ref instead", core.ErrBadRequest)
	}
	if p.CommitID != "" && !p.restart && a.Spec.Repo == "" && a.Spec.Image != "" {
		return fmt.Errorf("%w: commitId is not supported for image-backed services — "+
			"deploy an image tag or digest with imageUrl", core.ErrBadRequest)
	}
	// Validate grammar and registry policy before creating a deploy or changing
	// the App, retaining the specific reason so the caller can correct the input.
	if p.ImageURL != "" {
		if err := store.ValidateImage(p.ImageURL); err != nil {
			return fmt.Errorf("%w: imageUrl: %v", core.ErrBadRequest, err)
		}
		if err := sameImageRepository(a.Spec.Image, p.ImageURL); err != nil {
			return err
		}
	}
	// commitId is the second caller field that becomes a git ref: when commit
	// resolution fails (guaranteed for an option-shaped value — GitHub cannot
	// resolve "--upload-pack=..." to a commit), the raw value is written to
	// spec.buildCommit and reaches the clone phase's `git fetch origin "$REF"`
	// argv, where a leading dash is parsed as a git OPTION (codex-security
	// 2026-08 F5). Branch already passes this exact validator; commitId must
	// too, so a ref can never be read as a git flag — the invariant refRE
	// states verbatim.
	if p.CommitID != "" && !store.ValidGitRef(p.CommitID) {
		return fmt.Errorf("%w: commitId must be a git ref (no whitespace, shell metacharacters, or leading dash)", core.ErrBadRequest)
	}
	// commitId is meaningless for a cron_job: a cron runs on a schedule, not
	// per-commit. Reject early rather than silently ignoring the field. A
	// restart's commit is the running one, not caller input, so it is exempt.
	if p.CommitID != "" && !p.restart && a.Spec.Type == appv1alpha1.TypeCronJob {
		return fmt.Errorf("%w: commitId is not supported for cron_job services", core.ErrBadRequest)
	}
	return nil
}

// UnknownDeployModeError and UnknownClearCacheError are every surface's
// refusal of a deployMode or clearCache string outside Render's enums: REST's
// request gate answers them in place of its own "invalid request body at
// /<field>", so REST, GraphQL and MCP refuse a typo in the same words
// (w37/m978). clearCacheArg answers the second for any string too. Neither
// repeats the value, which may be a secret pasted into the wrong field
// (w22/m1214).
func UnknownDeployModeError() error { return errUnknownDeployMode }

func UnknownClearCacheError() error { return errUnknownClearCache }

// clearCacheArg is a trigger's clearCache: Render's MCP boolean, or its REST
// clear|do_not_clear, with anything else refused, an explicit "" from GraphQL
// or MCP included, as REST's request gate refuses it, rather than read as
// omitted (w37/m978). validateTrigger refuses with the same words, and MCP
// trigger_deploy's beforeWorkspace check reads it too, so a call that names
// no workspace refuses exactly what a workspace-bound call refuses, as
// Render's handler refuses clearCache before it reads the workspace
// (pkg/deploy/tools.go triggerDeploy, w37/m971).
func clearCacheArg(raw any) (string, error) {
	if v, ok := raw.(string); ok && v != "clear" && v != "do_not_clear" {
		return "", errUnknownClearCache
	}
	return mcputil.BoolOrEnum("clearCache", raw, "clear", "do_not_clear")
}

// deployModeArg is a GraphQL or MCP call's deployMode: omitted (nil) is the
// trigger's build_and_deploy, and an explicit "" is refused, as REST's request
// gate refuses it, rather than read as omitted (w37/m978). validateTrigger
// refuses any other value outside Render's enum.
func deployModeArg(v *string) (string, error) {
	if v == nil {
		return "", nil
	}
	if *v == "" {
		return "", errUnknownDeployMode
	}
	return *v, nil
}

// sameImageRepository is Render's imageUrl origin rule (w8/042): "host,
// repository, and image name all must match the currently configured image
// for the service". A deploy may change only the tag or digest; switching
// repositories is a saved-settings change (PATCH image.imagePath), which is
// authenticated and audited. This also bounds the unauthenticated deploy hook
// to new versions of the user's own image instead of any public image run
// with the service's environment and secret files.
func sameImageRepository(configured, requested string) error {
	if configured == "" {
		return fmt.Errorf("%w: imageUrl is only supported for image-backed services with a configured image", core.ErrBadRequest)
	}
	want, err := store.ImageRepository(configured)
	if err != nil {
		// A saved image the parser rejects predates validation; refuse rather
		// than let it disable the rule.
		return fmt.Errorf("%w: imageUrl cannot be checked against the service's configured image; fix the image in settings first", core.ErrBadRequest)
	}
	// The refusals name the service's own image and never the caller's,
	// which may carry a secret pasted into the wrong field (w22/m1214).
	got, err := store.ImageRepository(requested)
	if err != nil {
		return fmt.Errorf("%w: imageUrl must be an image reference (host/repository with a tag or digest)", core.ErrBadRequest)
	}
	if got != want {
		return fmt.Errorf("%w: imageUrl must use the service's configured image %s; "+
			"only the tag or digest can change per deploy — change the image in settings to switch repositories",
			core.ErrBadRequest, want)
	}
	return nil
}

// commitNotFoundCode is the coded 404 for a deploy of a commit its
// repository does not have (w8/280).
const commitNotFoundCode = "commit_not_found"

// redeployHint is how a rollback refusal says to bring target back, in the
// terms of target's own source (QA round 161 on w8/262): a deploy built from a
// commit deploys that commit again, one that ran an image deploys that image
// again, and a linked service's deploys come from builds of its build source.
func redeployHint(a *appv1alpha1.App, target store.Deploy, capital bool) string {
	hint := "deploy its image again"
	switch {
	case a.Spec.BuildSource != nil:
		hint = "build its commit again in the build source"
	case target.Commit != "", a.Spec.Repo != "" && target.Image == "":
		hint = "deploy its commit again"
	}
	if capital {
		return "D" + hint[1:]
	}
	return hint
}

// triggerFetched is the one deploy-trigger implementation shared by the
// authenticated Trigger verb and the secret-URL deploy hook. The caller owns
// the authentication boundary and supplies an already-resolved App; everything
// after that boundary (validation, CR patch, deploy-history row) is identical.
func (s *Service) triggerFetched(ctx context.Context, service string, a *appv1alpha1.App, p TriggerParams, trigger string) (DeployView, error) {
	// A service being deleted is absent to writes as it is to reads (w8/023):
	// the trigger used to reach its secrets, CR and store row mid-teardown and
	// surface whatever failed first as a 500.
	if err := core.NotFoundIfDeleting(a); err != nil {
		return DeployView{}, err
	}
	if err := s.validateTrigger(service, a, p); err != nil {
		return DeployView{}, err
	}
	// deploy_only on a service built from its repository deploys its newest
	// deploy's commit, not the branch's (w4/m991, w7/124).
	if p.DeployMode == "deploy_only" && a.Spec.Repo != "" && !p.restart {
		return s.deployNewestCommit(ctx, a, trigger)
	}
	return s.openTriggered(ctx, a, p, trigger)
}

// openTriggered is triggerFetched past its refusals: it opens the deploy p asks
// for, or records it as waiting.
func (s *Service) openTriggered(ctx context.Context, a *appv1alpha1.App, p TriggerParams, trigger string) (DeployView, error) {
	commit, err := s.triggerFetchedCommit(ctx, a, p, trigger)
	if err != nil {
		return DeployView{}, err
	}
	appID := appStoreID(a)
	if p.BuildID != "" {
		ctx = store.WithChosenBuild(ctx)
	}
	// A service linked to a build source ships the source's current build
	// (Render: a deploy picks up the latest build, ADR097); a restart re-runs
	// the build it is serving.
	build := p.build
	if build == nil && !p.restart {
		var err error
		if build, err = s.linkedBuild(ctx, a, p.BuildID); err != nil {
			return DeployView{}, err
		}
	}
	// Deploy-hook URLs are unauthenticated; git paths use TriggerNewCommit
	// elsewhere. Manual/API (and any other authenticated Trigger) stamps the
	// person behind the request (w4/072): an API key's creator when it has
	// one (core.ActingSubject, w1/m805).
	triggeredBy := ""
	if trigger != store.TriggerDeployHook {
		triggeredBy = s.ActingSubject(ctx)
	}
	// Render's Wait (w4/652): an image override selects its own release,
	// which would override the release in flight, so it waits behind it; so
	// does any deploy behind a selected release in flight, which the operator
	// pins only once it adopted it (w4/661), and any deploy behind one the
	// operator has not adopted yet (w8/387). A build-source fan-out ships one
	// build to every linked service at once and writes through behind an
	// adopted selection, which the operator holds; behind a deploy it has not
	// adopted, the fan-out waits too and then ships the build it named
	// (w8/390).
	if !p.restart && !p.firstBuild && p.resume == nil && p.newest == nil {
		req := store.DeferredRequest{ImageURL: p.ImageURL, CommitID: p.CommitID, BuildID: p.BuildID, BuildDeployScope: store.BuildDeployScopeFrom(ctx), DeployMode: p.DeployMode, ClearCache: p.ClearCache,
			DisableAutoDeploy: p.DisableAutoDeploy, Rebuild: trigger == store.TriggerConfigChange, ShipsCode: true, Pushed: p.pushed || trigger == store.TriggerNewCommit}
		waits := func(ctx context.Context, a *appv1alpha1.App) (bool, error) {
			if p.ImageURL != "" || a.ActiveReleaseConfig() != nil {
				return true, nil
			}
			return s.deployAheadUnadopted(ctx, a)
		}
		if p.build != nil {
			req = store.DeferredRequest{BuildID: p.build.id, ShipsCode: true}
			waits = s.deployAheadUnadopted
		}
		if p.autoDeploy {
			waits = whileAutoDeployOn(waits)
		}
		if a.Spec.Repo != "" {
			ctx = store.WithDeployRuntime(ctx, core.EffectiveRuntime(a.Spec, a.Spec.Type))
		}
		d, deferred, err := s.deferDeploy(ctx, a, store.Deploy{Trigger: trigger, Image: p.ImageURL, TriggeredBy: triggeredBy}, req, waits)
		if deferred || err != nil {
			return d, err
		}
	}
	cloneSecret, pullSecret, err := s.triggerFetchedCredentials(ctx, a)
	if err != nil {
		return DeployView{}, err
	}
	// A linked service builds nothing: its deploy reports the build's commit,
	// as Render's does.
	if build != nil && build.commit.Hash != "" {
		commit = build.commit
	}
	rowWrite := func(ctx context.Context) error {
		if p.autoDeploy {
			if err := rollout.RequireAutoDeploy(a); err != nil {
				return err
			}
		}
		// Rollback temporarily points a repo-backed service at the selected
		// deploy's resolved image so that exact artifact can run without
		// rebuilding it. A subsequent source deploy must leave that override
		// behind; otherwise spec.image wins over the freshly built artifact
		// forever and, once registry retention removes the old tag, every later
		// deploy fails ErrImagePull. Clear the row first because the
		// control-plane projector owns spec.image.
		if a.Spec.Repo != "" {
			if err := s.Store.SetAppImage(ctx, appID, ""); err != nil {
				return fmt.Errorf("clear rollback image override: %w", err)
			}
		}
		if build != nil {
			return s.selectLinkedBuild(ctx, appID, core.BuildSourceIDOf(a), build.link.Image, build.fanout && store.AwaitingBuildDeployID(ctx) == "")
		}
		return nil
	}
	// A service its Free plan suspended (spent Free instance hours, or a Free
	// web service's high egress, w5/m777), with a paid plan saved for this
	// deploy, runs again on that plan with it (w6/m609). Decided once: the
	// store write below may reach the App before the release write re-reads it.
	// A resume's deploy lifts its suspension once live instead.
	lift := p.resume == nil && core.DeployLiftsFreePlanSuspension(a)
	if lift {
		writeRow := rowWrite
		rowWrite = func(ctx context.Context) error {
			if err := s.Store.SetAppSuspended(ctx, appID, false); err != nil {
				return err
			}
			return writeRow(ctx)
		}
	}
	if p.newest != nil {
		writeRow := rowWrite
		rowWrite = func(ctx context.Context) error {
			if err := s.requireStillNewest(ctx, a, *p.newest); err != nil {
				return err
			}
			return writeRow(ctx)
		}
	}
	// The trigger auto-deploy was on with, read under the lock from the App
	// the release write changes; "" when this write leaves auto-deploy alone.
	disabledTrigger := ""
	d, err := s.openRelease(ctx, a, appID, rowWrite, func(_ context.Context, a *appv1alpha1.App, release int64) error {
		if lift {
			a.LiftSuspension(core.FreePlanHolds()...)
		}
		resourcemeta.StampRelease(a, release, s.Now())
		stampClearCacheRelease(a, release, p.ClearCache)
		// A deploy the empty-repository check let through ends the wait
		// (w4/m995).
		delete(a.Annotations, appv1alpha1.AnnotationRepoEmpty)
		disabledTrigger = ""
		if p.DisableAutoDeploy {
			disabledTrigger = disableAutoDeployWithReason(a, core.AutoDeployReasonManualDeploy)
		}
		// Env-group links an Auto-Deploy-off service was waiting on ship here,
		// and its group refs adopt creation order (w4/m355); staged save-only
		// env/file projection references activate into spec on the same release.
		rollout.PrepareGroupRefsForRelease(a)
		rollout.ActivatePendingProjectionReferences(a)
		a.Spec.ReleaseConfig = nil
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339Nano)
		if a.Spec.Repo != "" {
			a.Spec.Image = ""
		}
		// A freshly minted clone credential rides the same patch as the bump;
		// "" (public/unconnected repo, or GitHub off) leaves the field alone.
		if cloneSecret != "" {
			a.Spec.CloneSecret = cloneSecret
		}
		a.Spec.ExternalRegistryPullSecret = pullSecret
		if build != nil {
			a.Spec.BuildSource = build.link
		}
		// Always write BuildCommit — when the commit resolver succeeds the
		// immutable SHA becomes the build input so the clone job can verify it
		// via EXPECTED_COMMIT (finding-1 TOCTOU). Otherwise the original ref
		// is preserved for best-effort provenance (w9/001) and the operator
		// fetches HEAD without verification. A trigger without commitId resets
		// to "" so Branch HEAD is always the default.
		if commit.Hash != "" {
			a.Spec.BuildCommit = commit.Hash
		} else {
			a.Spec.BuildCommit = p.CommitID
		}
		// A deploy override selects runtime input without changing the saved
		// image that the projector and subsequent config changes use.
		if p.ImageURL != "" {
			a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: release, Image: p.ImageURL}
		}
		if p.resume != nil {
			p.resume(a)
			a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = strconv.FormatInt(release, 10)
		}
		return nil
	}, func(ctx context.Context, release int64) (store.Deploy, error) {
		image := a.Spec.Image
		if p.ImageURL != "" {
			image = p.ImageURL
		}
		if build != nil {
			commit.BuildID = build.id
		}
		if a.Spec.Repo != "" {
			ctx = store.WithDeployRuntime(ctx, core.EffectiveRuntime(a.Spec, a.Spec.Type))
		}
		return s.Store.CreateDeploy(ctx, appID, trigger, image, release, commit, triggeredBy, p.ClearCache == "clear")
	})
	if err != nil {
		return DeployView{}, err
	}
	if disabledTrigger != "" {
		s.recordAutoDeployDisabled(ctx, a, disabledTrigger, core.AutoDeployReasonManualDeploy)
	}
	if lift {
		// The billing suspender the deploy lifted (w5/m776).
		store.RecordPlatformSuspenders(ctx, s.Store, appID, []string{core.SuspenderBilling}, core.AppSuspenders(a), s.Now())
	}
	return view(a, d), nil
}

// triggerFetchedCommit resolves the commit a trigger deploys, refuses an empty
// repository or a commitId the repository lacks, and marks whether the caller
// chose it.
func (s *Service) triggerFetchedCommit(ctx context.Context, a *appv1alpha1.App, p TriggerParams, trigger string) (store.CommitInfo, error) {
	// Resolve the triggering ref to its exact commit BEFORE anything is
	// written (w9/001): best-effort provenance, so a GitHub hiccup never
	// blocks a deploy. A commit the caller named that the repository answers
	// it does not have is refused here instead of opening a deploy whose build
	// fails at checkout (w8/280): Render's deploy hook answers 404, "The
	// commit SHA specified in the ref query parameter was not found in the
	// service's linked repository". A restart's commit is the running one.
	if p.newest != nil && p.newest.commit.Hash != "" {
		return p.newest.commit, nil // its deploy resolved it already
	}
	commit, err := s.lookupCommit(ctx, a, p.CommitID)
	// No commit resolved: a repository that has none is refused (w4/m995). A
	// restart runs the live release again, so it is not asked.
	if commit.Hash == "" && !p.restart && core.AppRepoEmpty(ctx, s.Commits, a.Labels[core.LabelTenant], a) {
		return store.CommitInfo{}, core.ErrRepoEmpty
	}
	if err != nil && p.CommitID != "" && !p.restart && p.newest == nil {
		repository := "the service's linked repository"
		if core.IsBuildSource(a) {
			repository = "the build source's repository"
		}
		// The refusal names the field, not the commit sent (w22/m1214).
		return store.CommitInfo{}, core.NewNotFoundError(commitNotFoundCode,
			"commitId names no commit in "+repository, map[string]any{"field": "commitId"})
	}
	// A Restart keeps the running commit, a push that waited brings its own, and
	// the branch by name is its latest commit: nobody chose any of them.
	commit.Chosen = p.CommitID != "" && !p.restart && !p.pushed && trigger != store.TriggerNewCommit &&
		p.CommitID != cmp.Or(a.Spec.Branch, appv1alpha1.DefaultBranch)
	return commit, nil
}

// triggerFetchedCredentials refreshes the clone and registry pull secrets the
// triggered release runs with.
func (s *Service) triggerFetchedCredentials(ctx context.Context, a *appv1alpha1.App) (string, string, error) {
	// Refresh the private-repo clone credential BEFORE the generation bump: the
	// build this trigger starts must never run with the previous deploy's
	// expired installation token. A mint failure fails the trigger loudly —
	// same rule as the create path (clonesecret.go): a private repo must never
	// silently fall back to a stale or absent credential.
	cloneSecret := ""
	if s.CloneSecrets != nil && a.Spec.Repo != "" {
		name, err := s.CloneSecrets.EnsureCloneSecret(ctx, a.Namespace, a.Name, s.AppWorkspace(ctx, a), a.Spec.Repo, core.GitHubRepoID(a))
		if err != nil {
			return "", "", err
		}
		cloneSecret = name
	}
	pullSecret := a.Spec.ExternalRegistryPullSecret
	if s.PullSecrets != nil {
		name, err := s.PullSecrets.EnsurePullSecret(ctx, a)
		if err != nil {
			return "", "", err
		}
		pullSecret = name
	}
	return cloneSecret, pullSecret, nil
}

// patchedGeneration returns the generation the spec patch initiated. A real
// API server returns the incremented metadata.generation on Patch; controller-
// runtime's fake client does not, so the monotonic fallback keeps unit tests
// and off-cluster adapters aligned with Kubernetes semantics.
func patchedGeneration(before, after int64) int64 {
	return max(after, before+1)
}

// stampClearCacheRelease binds Render's clearCache=clear to the release being
// opened. Omission and do_not_clear remove any prior marker so a later normal
// deploy cannot inherit a stale reset (w7/m88).
func stampClearCacheRelease(a *appv1alpha1.App, generation int64, clearCache string) {
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	if clearCache == "clear" {
		a.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration] = strconv.FormatInt(generation, 10)
		return
	}
	delete(a.Annotations, appv1alpha1.AnnotationClearCacheReleaseGeneration)
}

// lookupCommit resolves the ref a trigger will build — the explicit
// commitId, else the App's branch (the operator's own default-"main"
// fallback, app_controller.go) — to its exact commit via the App's OWN
// workspace's GitHub connection or anonymous public lookup. core.LabelTenant
// selects the connection (the apps.deployWorkspace precedent), including for
// identity-less deploy hooks. Best-effort by design (w9/001): an image-backed
// App, a missing resolver, or any resolution failure returns the zero
// CommitInfo — the deploy row simply carries no commit metadata, mirroring
// the "omitted, not faked" contract the views hold. The one error is
// store.ErrCommitNotFound, the host's answer that the repository has no such
// commit (w8/280).
func (s *Service) lookupCommit(ctx context.Context, a *appv1alpha1.App, ref string) (store.CommitInfo, error) {
	if s.Commits == nil || a.Spec.Repo == "" {
		return store.CommitInfo{}, nil
	}
	if ref == "" {
		ref = a.Spec.Branch
	}
	if ref == "" {
		ref = appv1alpha1.DefaultBranch
	}
	workspace := a.Labels[core.LabelTenant]
	if workspace == "" {
		if t, ok := s.Tenant(ctx); ok && t != "" {
			workspace = t
		} else {
			workspace = core.DefaultTenant
		}
	}
	commit, ok, err := s.Commits.ResolveCommit(ctx, workspace, a.Spec.Repo, ref)
	if errors.Is(err, store.ErrCommitNotFound) {
		return store.CommitInfo{}, err
	}
	if err != nil || !ok {
		return store.CommitInfo{}, nil
	}
	return commit, nil
}

// Cancel kills a still-open deploy (Render's POST .../deploys/{id}/cancel,
// w2/m10). store.CancelUnservedRelease ends its release — the canceled-release stamp
// the operator settles from, then a best-effort stop of a repo-backed build —
// keyed by the deploy row's OWN stored Generation rather than the App's
// current one: a later, unrelated spec write (a scale, an env change, another
// trigger) bumps metadata.generation independently of this deploy, and would
// otherwise name the wrong release and build. It then closes the row canceled
// with the same CAS-guarded CloseDeploy the reconciler's write-back uses —
// whichever of Cancel and a genuinely-converging rollout gets there first
// wins, so a race can never leave the row half-canceled. A deploy that already
// reached any terminal status is past the cancelable window: Render's 409,
// never a silent no-op. So is one whose release already serves
// (store.ErrReleaseServes, w8/265): the deploy is live, and the reconciler
// closes its row so. Whichever write closes the row records who asked for the
// cancel in the same statement (w1/m762), and only when it wins.
func (s *Service) Cancel(ctx context.Context, service, deployID string) (DeployView, error) {
	return s.cancel(ctx, service, deployID, true)
}

// cancel is Cancel's body. A client's cancel of a cron job's deploy is refused
// (refuseCron); the platform's own cleanup of a build it opened is not a client
// asking (abortTriggeredBuild).
func (s *Service) cancel(ctx context.Context, service, deployID string, refuseCron bool) (DeployView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, service)
	if err != nil {
		return DeployView{}, err
	}
	// Render's pinned cancel operation: "Not supported for cron jobs." The
	// refusal comes before the row is read, so the deploy keeps running. Render
	// publishes no error code for it; 400 is unverified (w4/m994).
	if refuseCron && a.Spec.Type == appv1alpha1.TypeCronJob {
		return DeployView{}, fmt.Errorf("%w: canceling a deploy is not supported for cron jobs", core.ErrBadRequest)
	}
	by := s.cancelerFrom(ctx)
	// Whatever the cancel ended, the row behind it is the next to move.
	defer s.kickReconciler()
	if s.Store == nil {
		return DeployView{}, core.ErrDeploysUnavailable
	}
	appID := appStoreID(a)
	if appID == "" {
		return DeployView{}, core.NotFound("deploy")
	}
	d, err := s.Store.GetDeploy(ctx, appID, deployID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return DeployView{}, core.NotFound("deploy")
		}
		return DeployView{}, err
	}
	if d.FinishedAt != nil {
		return DeployView{}, fmt.Errorf("%w: deploy %q is already %s", core.ErrConflict, deployID, d.Status)
	}
	// A deferred deploy has no release yet (w5/m284, w4/652): closing its row
	// is the whole cancel, unless the worker promoted it meanwhile.
	if q, ok := s.Store.(DeferredDeployQueue); ok && d.Deferred {
		won, err := q.CancelDeferredDeploy(ctx, deployID, "", by)
		if err != nil {
			return DeployView{}, err
		}
		if won {
			if d, err = s.Store.GetDeploy(ctx, appID, deployID); err != nil {
				return DeployView{}, err
			}
			return view(a, d), nil
		}
		if d, err = s.Store.GetDeploy(ctx, appID, deployID); err != nil {
			return DeployView{}, err
		}
		if d.FinishedAt != nil {
			return DeployView{}, fmt.Errorf("%w: deploy %q is already %s", core.ErrConflict, deployID, d.Status)
		}
	}
	// A deploy waiting on its build source build also has no release yet
	// (w4/m596 t002): closing its row cancels it before fan-out promotes it.
	if q, ok := s.Store.(buildAwaitingDeployStore); ok && d.AwaitingBuild {
		won, err := q.CancelAwaitingBuildDeploy(ctx, deployID, "", by)
		if err != nil {
			return DeployView{}, err
		}
		if won {
			if d, err = s.Store.GetDeploy(ctx, appID, deployID); err != nil {
				return DeployView{}, err
			}
			return view(a, d), nil
		}
		if d, err = s.Store.GetDeploy(ctx, appID, deployID); err != nil {
			return DeployView{}, err
		}
		if d.FinishedAt != nil {
			return DeployView{}, fmt.Errorf("%w: deploy %q is already %s", core.ErrConflict, deployID, d.Status)
		}
	}
	if !d.Deferred && !d.AwaitingBuild {
		survivor, err := s.cancelSurvivor(ctx, a, appID, d)
		if err != nil {
			return DeployView{}, err
		}
		if err := store.CancelUnservedRelease(ctx, s.Client, a, d.Generation, survivor, s.BuildNamespace, s.KpackNamespace); err != nil {
			// Too late: its release took traffic, so the deploy is live, and
			// the reconciler kicked on return closes the row so (w8/265).
			if errors.Is(err, store.ErrReleaseServes) {
				return DeployView{}, fmt.Errorf("%w: deploy %q is already live", core.ErrConflict, deployID)
			}
			return DeployView{}, err
		}
	}
	won, err := s.Store.CancelDeploy(ctx, deployID, by)
	if err != nil {
		return DeployView{}, err
	}
	if !won {
		return DeployView{}, fmt.Errorf("%w: deploy %q is already terminal", core.ErrConflict, deployID)
	}
	if a.Spec.Repo != "" && !store.StaticRestoreRelease(a, d.Generation) {
		// CloseDeploy just made this row terminal, so the reconciler's own
		// recordDeploy pass will never observe it open again and its usual
		// build_started/build_ended emission (recordLifecycleFacts) is now
		// unreachable for this deploy. Derive the same facts directly from d,
		// the row exactly as it stood before the cancel (w6/m128), so a build
		// that started also ends in the feed. Best-effort like every other
		// lifecycle fact write: logged, not fatal — Cancel's own terminal state
		// already landed regardless.
		for _, fact := range store.CanceledBuildLifecycleFacts(d) {
			if _, err := s.Store.InsertServiceEventFact(ctx, fact); err != nil {
				log.Printf("deploys: record cancel build lifecycle fact %s: %v", fact.SourceKey, err)
			}
		}
	}
	d, err = s.Store.GetDeploy(ctx, appID, deployID)
	if err != nil {
		return DeployView{}, err
	}
	return view(a, d), nil
}

// cancelerFrom is the caller who asked for a cancel: the person behind it
// (core.ActingSubject: an API key's creator, w1/m805) and whether it asked
// with an API key, the zero canceler for a caller with no subject. The key
// flag is the OAuth token, not the machine class: a person's personal token
// asks with a key too (MethodOAuth2 with a human subject), so their cancel
// still reads "via API", while a dashboard session does not. A key with no
// recorded creator records its own client, which withPeople names nobody for.
func (s *Service) cancelerFrom(ctx context.Context) store.DeployCanceler {
	id, _ := core.IdentityFrom(ctx)
	if id.Subject == "" {
		return store.DeployCanceler{}
	}
	return store.DeployCanceler{Subject: s.ActingSubject(ctx), APIKey: id.Method == core.MethodOAuth2}
}

// cancelSurvivor is the older open deploy a cancel of d leaves running, or nil.
// A deploy waiting in the latest-pending slot has nothing of its own in flight
// (ADR060 §D1a), so canceling it ends it alone and the deploy ahead of it
// carries on (w8/m117). That holds only when the pending deploy brought no
// more than a source to build: the release ahead rolls out with the saved
// settings, so a canceled configuration change or blueprint sync must not ride
// along with it. The deploy ahead must be a source build too — one selecting a
// recorded image (a rollback or restart) runs a release configuration the
// pending deploy has since replaced — unless the operator already adopted that
// selection: it then holds the release on its adopted view while newer deploys
// wait (w4/661), so a cancel of the one waiting leaves it to finish too (w4/666).
// A saved-image service qualifies on the same terms: neither deploy selected an
// image of its own, so both requested the saved spec, and the operator rolls the
// survivor again under its own generation (redispatchSurvivor).
func (s *Service) cancelSurvivor(ctx context.Context, a *appv1alpha1.App, appID string, d store.Deploy) (*store.Deploy, error) {
	// A saved-image or build-source-linked service records its configured image
	// on standard deploy rows, so a row "selects an image of its own" only when
	// it differs from that (w8/m117, w36/m834).
	savedImage := a.Spec.Image
	if a.Spec.BuildSource != nil {
		savedImage = a.Spec.BuildSource.Image
	}
	selectsImage := func(row store.Deploy) bool {
		return (row.Image != "" && !store.SameImageRef(row.Image, savedImage)) || store.StaticRestoreRelease(a, row.Generation)
	}
	if (a.Spec.Repo == "" && a.Spec.Image == "" && a.Spec.BuildSource == nil) || !d.OverlapPending || selectsImage(d) || !sourceOnly(d) {
		return nil, nil
	}
	open, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	if err != nil {
		return nil, err
	}
	// One deploy executes at a time, ahead of the pending one (prepareDeployCreate).
	for i, o := range open {
		if o.OverlapPending || o.Generation <= 0 || o.Generation >= d.Generation {
			continue
		}
		if selectsImage(o) && !store.SelectionAdopted(a, o.Generation) {
			return nil, nil
		}
		return &open[i], nil
	}
	return nil, nil
}

// sourceOnly reports whether an open deploy changes nothing but the source to
// build.
func sourceOnly(row store.Deploy) bool {
	return slices.Contains(sourceOnlyTriggers, row.Trigger)
}

// sourceOnlyTriggers open deploys that change nothing but the source to build.
// Manual joins api: the dashboard's Manual Deploy takes the same params, and a
// manual row that overrides the image is still excluded by selectsImage above —
// as is any restart that re-runs a selected release. What stays out is what
// changes saved settings or restores an artifact: config and settings changes,
// blueprint syncs, resumes, and rollbacks. A manual deploy of a specific commit
// also turns auto-deploy off, but that write already landed in the App either
// way — refusing the survivor does not revert it, it only kills the deploy
// ahead too — so it is no reason to leave manual out. Restart joins for its
// commit-pinned fallback only: a selected restart carries its image and is
// excluded above, while the fallback rebuilds the live commit from source like
// any other trigger here. Both causes postdate the survivor fix (w8/m117) as
// trigger strings (manual split out in w4/413); the allowlist never caught up,
// so canceling a queued Manual Deploy or commit-pinned Restart ended the
// in-flight deploy it was waiting behind.
var sourceOnlyTriggers = []string{store.TriggerAPI, store.TriggerManual, store.TriggerDeployHook, store.TriggerNewCommit, store.TriggerDeployedByRender, store.TriggerRestart}

// Rollback creates a fresh deploy restoring a previously-live deploy's exact
// image (Render's POST .../rollback {deployId}, w2/m10) — never a history
// rewrite: the new row's own lifecycle (open -> live/failed) converges
// through the same reconciler write-back every other deploy uses. Only a
// deploy that itself reached live is a valid target — ResolvedImage is the
// only field trustworthy enough to restore blind (an in-progress, failed, or
// canceled deploy never has one). Selects historical runtime configuration
// without overwriting the saved settings used by subsequent standard deploys.
//
// Authorization is can_operate, Render's "Trigger rollbacks", which its role
// table gives a Contributor (render.com/docs/team-members, read 2026-11-23;
// w9/m622). deployID can only name one of the service's own deploys that went
// live, so a rollback restores an artifact and configuration the service
// already ran. Before w9/m622 it was can_create (codex round-16 #2/#5). It
// produces a deploy write, so it shares Trigger's RequireBillingMutation gate.
//
// Every rollback it accepts turns auto-deploy off, on every surface (w41/004):
// "A successfully triggered rollback disables automatic deploys for your
// service, even if the rollback deploy fails" (render.com/docs/rollbacks, read
// 2026-12-21). A refused one leaves it as it was. There stays exactly ONE
// exported rollback verb: the audit verb is derived from the first exported
// method on the stack (core.callerVerb), so a second entry point would rename
// every rollback's audit event and un-map it from the events feed — the
// regression ADR018 records for apps.writeThroughStore.
func (s *Service) Rollback(ctx context.Context, service, deployID string) (DeployView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanOperate, service)
	if err != nil {
		return DeployView{}, err
	}
	// The head of rollbackFetched's own ladder, in its own order, before
	// the billing gate: a suspended or unmanaged service's rollback is
	// refused on its own merits under enforcement too, as the capability
	// projection's suspended-else-billing ladder already reads. All three
	// are pure reads of the fetched App, so the fetched helper re-judging
	// them cannot diverge; the target scan stays behind the gate with it.
	if s.Store == nil {
		return DeployView{}, core.ErrDeploysUnavailable
	}
	if a.Spec.Suspended {
		return DeployView{}, fmt.Errorf("%w: service %q is suspended", core.ErrConflict, service)
	}
	if appStoreID(a) == "" {
		return DeployView{}, fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, service)
	}
	if err := s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); err != nil {
		return DeployView{}, err
	}
	return s.rollbackFetched(ctx, service, a, deployID)
}

// rollbackFetched is Rollback past its authorization: the verb itself, and the
// deferred-deploy worker's run of a Rollback that waited (w4/652).
func (s *Service) rollbackFetched(ctx context.Context, service string, a *appv1alpha1.App, deployID string) (DeployView, error) {
	if s.Store == nil {
		return DeployView{}, core.ErrDeploysUnavailable
	}
	if a.Spec.Suspended {
		return DeployView{}, fmt.Errorf("%w: service %q is suspended", core.ErrConflict, service)
	}
	appID := appStoreID(a)
	if appID == "" {
		return DeployView{}, fmt.Errorf("%w: service %q is not store-managed", core.ErrBadRequest, service)
	}
	target, err := s.Store.GetDeploy(ctx, appID, deployID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return DeployView{}, core.NotFound("deploy")
		}
		return DeployView{}, err
	}
	if !RollbackEligible(a, target) {
		return DeployView{}, fmt.Errorf("%w: deploy %q never went live — nothing to roll back to", core.ErrConflict, deployID)
	}
	// Rolling back to the currently-live deploy WHEN it is already what is
	// running is a no-op: it changes nothing but still patches RestartedAt + a
	// new generation, so it silently restarts the service and creates a
	// redundant deploy (w4/051 — the dashboard detail page offered it, the list
	// did not). Reject it on every surface. This is narrower than "reject any
	// live target": a deploy stays DeployLive until a NEWER one goes live (a
	// failed deploy never deactivates it), so after a failed rollout the spec
	// can drift off the still-live last-good deploy — rolling back to it then
	// restores it and is a legitimate recovery
	// (TestRollbackRestoresPreviousLiveImage), which RollbackActionable keeps.
	// Shared with the capability projection (rollbackChangesRelease) so the answer
	// deployActions gives and the answer this verb gives cannot drift (w4/110).
	changes, err := s.rollbackChangesRelease(ctx, a, target)
	if err != nil {
		return DeployView{}, err
	}
	if !changes {
		return DeployView{}, fmt.Errorf("%w: deploy %q is already live — nothing to roll back to", core.ErrConflict, deployID)
	}
	// Refused here, before any row or patch, a build it cannot restore: the
	// pull of an evicted build would fail minutes later with the service
	// already mid-rollout (w8/m156), and a Free web service's expired build
	// or one built for another runtime is no target on Render (w41/m5).
	origins, err := s.buildOrigins(ctx, a, target)
	if err != nil {
		return DeployView{}, err
	}
	if err := restoreRefusal(a, target, origins, s.Now()); err != nil {
		return DeployView{}, err
	}
	// A static site restores the target's retained publication, built or
	// published straight from its repository (w4/m197): today's saved publish
	// directory and build command take no part, and a target with no recorded
	// publication is refused here, before any rollback row exists.
	var selected *appv1alpha1.ReleaseConfigReference
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		selected, err = s.staticReleaseSelection(ctx, a, target)
	} else {
		selected, err = s.targetReleaseConfig(ctx, a, target, false)
	}
	if err != nil {
		return DeployView{}, err
	}
	// Render's Wait (w4/652): a rollback is "a new deploy using the target
	// deploy's build artifact", so it waits behind the deploy in flight, and
	// turns auto-deploy off as it is recorded (w4/m992).
	if d, deferred, err := s.deferDeploy(ctx, a, store.Deploy{Trigger: store.TriggerRollback, Image: rollbackRowImage(target, selected.Image), ResolvedImage: selected.Image, RollbackOf: target.ID, TriggeredBy: s.ActingSubject(ctx)},
		store.DeferredRequest{DisableAutoDeploy: true}, alwaysWaits); deferred || err != nil {
		return d, err
	}
	// Its credential is refreshed only for a rollback that runs now; one that
	// waits selects again when it runs.
	refreshed := refreshedCredentials{}
	if err := s.refreshRegistryBinding(ctx, a, selected, refreshed); err != nil {
		return DeployView{}, err
	}
	// The release runs the plan and runtime saved on the App its write
	// changes, so the target is judged again on that App, read under the
	// trigger lock: a Free plan or another runtime saved since the check above
	// cannot take an expired or mismatched build onto the service. A save that
	// lands after the write is held for the next deploy, and the operator runs
	// this release on the spec it was requested with (w22/m787, w5/m930).
	d, err := s.openSelectedRelease(ctx, a, func(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
		return target, selected, restoreRefusal(a, target, origins, s.Now())
	}, selectedOpening{rowTrigger: store.TriggerRollback, refreshed: refreshed})
	if err != nil {
		return DeployView{}, err
	}
	return view(a, d), nil
}
