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

package deploys

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// RollbackEligible reports whether a deploy row is a valid rollback target —
// the exact predicate Rollback enforces: only a deploy that itself reached
// live (or was deactivated from live) carries an artifact trustworthy enough
// to restore blind. Shared by the verb and the capability projection (ADR087,
// w6/m136) so the projection cannot drift from enforcement.
//
// The artifact is the deploy's ResolvedImage, or, for a static site published
// straight from its repository with no build image (ADR029), the commit it
// published (directStaticTarget). Before w4/m141 no such static deploy was
// ever eligible, so rollback on a no-build static site could never happen.
// A static target is restored from its retained publication (w4/m197), which
// the verb and the projection additionally require (Service.restorableRollbackTarget).
func RollbackEligible(a *appv1alpha1.App, d store.Deploy) bool {
	if d.Status != store.DeployLive && d.Status != store.DeployDeactivated {
		return false
	}
	return d.ResolvedImage != "" || directStaticTarget(a, d)
}

// directStaticTarget reports whether d is a static site's publish straight
// from its repository: no build image, only the commit it published.
func directStaticTarget(a *appv1alpha1.App, d store.Deploy) bool {
	return d.ResolvedImage == "" && d.Commit != "" &&
		a.Spec.Type == appv1alpha1.TypeStaticSite && a.Spec.Repo != ""
}

// RollbackActionable checks the target against the App. rollbackChangesRelease
// also checks the history after a cancel. Rolling back to the release already
// running would restart the service and add a redundant deploy (w4/051).
//
// The projection used RollbackEligible alone, so a freshly created service —
// whose only deploy is its live first one — was told `rollback: allowed` with
// no precondition, and every possible target answered 409 (w4/110). The
// dashboard was not misled because it gates the control a second way; the
// exposure was to a client binding an affordance straight to the capability
// response, which is what that query is for.
//
// "Already what is running" is decided by release, never by how an image
// reference is spelled (w8/261): a live deploy's ResolvedImage is the
// digest-pinned reference the operator ran, while the App holds the caller's
// spelling (a tag in spec.image, the string an image override sent).
//
//   - With a selected runtime, the selection names the release: the live deploy
//     of that generation is the one running. Saved settings intentionally
//     differ after a rollback, so they are not compared.
//   - Without one, the live deploy is still a recovery when a newer release
//     was asked for and is not live (a failed configuration-only release), or
//     when the saved image has moved off the one this deploy was created from
//     (a failed release left spec.image drifted).
//   - A row from before deploys recorded their release (generation 0) cannot
//     be judged that way and keeps the comparison of references it always had.
func RollbackActionable(a *appv1alpha1.App, d store.Deploy) bool {
	if !RollbackEligible(a, d) {
		return false
	}
	if d.Status != store.DeployLive {
		return true
	}
	if selected := a.ActiveReleaseConfig(); selected != nil {
		return d.Generation != selected.Generation
	}
	if d.Generation > 0 {
		if requested, _ := strconv.ParseInt(a.Annotations[appv1alpha1.AnnotationReleaseGeneration], 10, 64); requested > d.Generation {
			return true
		}
	}
	if directStaticTarget(a, d) {
		// An unknown pin ("" — a trigger without a commitId resets it, and
		// no rollback, restart or source change re-stamps it) proves no
		// drift when no newer release was requested, so the live deploy is
		// already what is running: fail closed, like the image and repo
		// arms below.
		return a.Spec.BuildCommit != "" && d.Commit != a.Spec.BuildCommit
	}
	if d.Generation <= 0 {
		return !store.SameImageRef(d.ResolvedImage, a.Spec.Image)
	}
	// d.Image is the saved image the deploy was created from; a repository
	// build is created from an empty one and keeps it.
	return !store.SameImageRef(a.Spec.Image, d.Image) && !store.SameImageRef(a.Spec.Image, d.ResolvedImage)
}

// A cancel leaves both the requested generation and any image selection in
// place. The operator restores the serving release's image and configuration,
// so neither proves a rollback would change anything (w8-routine/271).
func (s *Service) rollbackChangesRelease(ctx context.Context, a *appv1alpha1.App, d store.Deploy) (bool, error) {
	if !RollbackActionable(a, d) {
		return false, nil
	}
	if d.Status != store.DeployLive || d.Generation <= 0 {
		return true, nil
	}
	canceled, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationCanceledReleaseGeneration)
	requested, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	if canceled <= d.Generation || canceled != requested || a.Status.ReleaseGeneration > canceled {
		return true, nil
	}
	if survivor, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationSurvivingReleaseGeneration); survivor > d.Generation {
		return true, nil
	}
	// A canceled request can leave another deploy running or follow a
	// failed deploy. Either still makes the live target a recovery. Filter
	// before limiting so any number of cancellations can follow it.
	statuses := slices.DeleteFunc(store.DeployStatuses(), func(status string) bool { return status == store.DeployCanceled })
	rows, err := s.Store.ListDeploys(ctx, appStoreID(a), store.DeployFilter{Statuses: statuses, Limit: 1})
	if err != nil {
		return false, err
	}
	return len(rows) > 0 && rows[0].ID != d.ID, nil
}

// BuildStored reports whether the build deploy d ran on can still be pulled
// (w8/m156). Render: "You can only roll back to a particular deploy if its
// build artifact is still available." The in-cluster registry keeps a bounded
// history, and the operator publishes what it holds for the App's own
// repository (status.storedImages); a build that is not listed is gone, and a
// rollback to it used to be accepted and then fail at the pull minutes later.
//
// Everything the listing does not cover counts as stored, so nothing is
// refused on a guess:
//   - no listing yet;
//   - a deploy made after the listing was read (its generation is newer), or
//     with no generation to compare: a reading says nothing about later builds,
//     so it stays safe however stale it is;
//   - the build that is serving right now, whatever the listing says;
//   - an image the registry was never asked to keep (an external image,
//     another repository's build source);
//   - a deploy with no image of its own, or one recorded by tag alone, which
//     names no manifest to look for.
func BuildStored(a *appv1alpha1.App, d store.Deploy) bool {
	if !a.Status.StoredImages.Dropped(d.ResolvedImage, d.Generation) || servesBuild(a, d) {
		return true
	}
	theirs, err := store.ImageRepository(d.ResolvedImage)
	if err != nil {
		return true
	}
	own, err := store.ImageRepository(a.Status.Image)
	return err != nil || own != theirs
}

// freeBuildLifetime is how long a Free web service keeps a build it replaced.
// Render (render.com/docs/rollbacks § Build retention, read 2026-12-21): "a
// build artifact for a free web service expires 7 days after it's created,
// _unless_ it's the service's current live build artifact. This behavior is
// independent of the build retention limit." It replaced w8/262's limit of
// the two most recent previous deploys, which render.com/docs/free no longer
// states (w41/m5).
const freeBuildLifetime = 7 * 24 * time.Hour

// freeRollbackLimited reports whether a's builds expire as a Free web
// service's do: a web service whose instances run Free (App.RunningTier) or
// whose saved plan is Free. A rollback stamps a release, which runs the saved
// plan, so a saved Free plan is the one an expired target would run on; and
// while a paid plan saved on a Free service waits for its deploy, the service
// is still a Free one (w6/m609). Either plan being Free limits it, w6/m795's
// convention for a plan change waiting for its deploy (w5/m930).
func freeRollbackLimited(a *appv1alpha1.App) bool {
	return core.FreeWebService(a.Spec.Type, a.Spec.Tier) || core.FreeWebService(a.Spec.Type, a.RunningTier())
}

// builtOnFree reports whether d's build is a Free web service's whatever a's
// plans are now: the first deploy that ran it ran the Free plan (origins),
// or, for a build with no recorded origin, d itself did (w41/016). A plan no
// deploy recorded (a row from before w5/m930) is not Free, so nothing is
// refused on a guess.
func builtOnFree(a *appv1alpha1.App, d store.Deploy, origins map[string]store.BuildOrigin) bool {
	plan := d.Plan
	if origin, ok := origins[d.PulledDigest()]; ok {
		plan = origin.Plan
	}
	return plan != "" && core.FreeWebService(a.Spec.Type, plan)
}

// servesBuild reports whether d ran the build a serves right now.
func servesBuild(a *appv1alpha1.App, d store.Deploy) bool {
	serving := a.Status.ImageDigest
	return serving != nil && serving.Digest != "" &&
		(d.ImageSHA == serving.Digest || strings.HasSuffix(d.ResolvedImage, "@"+serving.Digest))
}

// buildOriginReader is the store's read of where each of a service's builds
// came from (store.PGStore.BuildOrigins, w41/m5). A store without it leaves
// each deploy to its own record: its creation for its build's age, and its
// own runtime.
type buildOriginReader interface {
	BuildOrigins(ctx context.Context, appID string, digests []string) (map[string]store.BuildOrigin, error)
}

var _ buildOriginReader = (*store.PGStore)(nil)

// buildOrigins reads the origin of each build rows ran, which the rollback
// rules read where a row cannot answer for itself: a build's age counts from
// the first deploy that ran it and its plan is that deploy's
// (freeBuildExpired), and a deploy that recorded no runtime takes its build's
// (builtRuntime). It is read whatever the App's plan, so the verb's second
// judgment, on the App under the trigger lock, has it too, and so does a
// paid service judging a build it made on Free. nil when no row ran a
// recorded digest.
func (s *Service) buildOrigins(ctx context.Context, a *appv1alpha1.App, rows ...store.Deploy) (map[string]store.BuildOrigin, error) {
	reader, ok := s.Store.(buildOriginReader)
	if !ok || appStoreID(a) == "" {
		return nil, nil
	}
	var digests []string
	seen := map[string]bool{}
	for _, d := range rows {
		if digest := d.PulledDigest(); digest != "" && !seen[digest] {
			seen[digest] = true
			digests = append(digests, digest)
		}
	}
	if len(digests) == 0 {
		return nil, nil
	}
	return reader.BuildOrigins(ctx, appStoreID(a), digests)
}

// freeBuildExpired reports whether d is a replaced deploy whose build expired
// as a Free web service's, freeBuildLifetime after it was made: no rollback
// target, however few deploys sit between, while one built since is, however
// deep it sits (w41/m5). That holds while either of a's plans is Free
// (freeRollbackLimited), and for a build made on Free whatever plan a moved
// to since (builtOnFree, w41/016): Render's expired build does not come back
// with a paid plan. The age counts from the build's creation, the first
// deploy that ran its digest (origins), so a configuration-only deploy, a
// restart or a rollback that reused an older build carries that build's age;
// a deploy whose build has no recorded origin counts from its own creation,
// which no earlier origin can postdate. The build serving now never expires.
func freeBuildExpired(a *appv1alpha1.App, d store.Deploy, origins map[string]store.BuildOrigin, now time.Time) bool {
	if d.Status != store.DeployDeactivated || servesBuild(a, d) {
		return false
	}
	if !freeRollbackLimited(a) && !builtOnFree(a, d, origins) {
		return false
	}
	built := d.CreatedAt
	if origin, ok := origins[d.PulledDigest()]; ok && origin.FirstDeployedAt.Before(built) {
		built = origin.FirstDeployedAt
	}
	return !now.Before(built.Add(freeBuildLifetime))
}

// builtRuntime is the runtime d's build was made with: the deploy's own
// record, else the one its build's first deploy recorded (origins); "" when
// neither recorded one. A deploy that reuses a build (a configuration-only
// deploy, a restart, a rollback) records none of its own.
func builtRuntime(d store.Deploy, origins map[string]store.BuildOrigin) string {
	if d.Runtime != "" {
		return d.Runtime
	}
	return origins[d.PulledDigest()].Runtime
}

// otherRuntime is the runtime d was built for when it is not a's current one,
// "" when they match or either is unknown. Render's rollback eligibility:
// "The service's current runtime (Node.js, Docker, etc.) matches the runtime
// used by the target deploy" (render.com/docs/rollbacks, read 2026-12-21;
// w41/m5). Nothing is refused on a guess: a deploy whose build recorded no
// runtime is a target, as BuildStored keeps what its listing does not cover.
func otherRuntime(a *appv1alpha1.App, d store.Deploy, origins map[string]store.BuildOrigin) string {
	built, current := builtRuntime(d, origins), core.EffectiveRuntime(a.Spec, a.Spec.Type)
	if current == "" || strings.EqualFold(built, current) {
		return ""
	}
	return built // "" when the build recorded none
}

// runtimeNames are the runtimes as Render's dashboard names them (its runtime
// picker, and bex's: dashboard/src/features/services/lib/runtime.ts).
var runtimeNames = map[string]string{
	"docker": "Docker", "elixir": "Elixir", "go": "Go", "image": "Image",
	"node": "Node", "python": "Python 3", "ruby": "Ruby", "rust": "Rust",
}

// runtimeName is runtime as Render names it, else as recorded.
func runtimeName(runtime string) string {
	if name, ok := runtimeNames[strings.ToLower(runtime)]; ok {
		return name
	}
	return runtime
}

// restoreRefusal is why target's build cannot be restored on a, nil when it
// can: the registry no longer holds it (BuildStored, w8/m156), it is a Free
// web service's expired build (freeBuildExpired), or it was built for another
// runtime (otherRuntime). The verb refuses with it before dispatch and again
// under the trigger lock, and the projection counts no target it refuses, so
// the two cannot drift (w4/110). Every refusal is a 409, as the verb's other
// target refusals are.
func restoreRefusal(a *appv1alpha1.App, target store.Deploy, origins map[string]store.BuildOrigin, now time.Time) error {
	gone := func(kept string) error {
		return fmt.Errorf("%w: the build of deploy %q (%s) is no longer stored — %s. %s instead",
			core.ErrConflict, target.ID, store.PublicImageRef(target.ResolvedImage), kept, redeployHint(a, target, true))
	}
	if !BuildStored(a, target) {
		return gone("only a service's recent builds are kept")
	}
	if freeBuildExpired(a, target, origins, now) {
		return gone("a Free web service's builds are kept for 7 days")
	}
	if built := otherRuntime(a, target, origins); built != "" {
		return fmt.Errorf("%w: deploy %q was built for %s, and the service's runtime is now %s — a rollback needs a deploy built for the current runtime. %s instead",
			core.ErrConflict, target.ID, runtimeName(built), runtimeName(core.EffectiveRuntime(a.Spec, a.Spec.Type)), redeployHint(a, target, true))
	}
	return nil
}

// restorableRollbackTarget is rollbackChangesRelease plus the refusals the verb
// makes before dispatch: a build it can no longer restore (restoreRefusal),
// settings no longer stored (settingsNotStored), and a static-site target whose
// publication was never recorded, which has nothing retained to restore
// (w4/m197). Unreadable evidence is not a target either; the verb surfaces that
// error itself. origins and records are buildOrigins and releaseRecords over
// the rows the caller judges.
func (s *Service) restorableRollbackTarget(ctx context.Context, a *appv1alpha1.App, d store.Deploy, origins map[string]store.BuildOrigin, records map[int64]bool) bool {
	changes, err := s.rollbackChangesRelease(ctx, a, d)
	if err != nil || !changes || restoreRefusal(a, d, origins, s.Now()) != nil || settingsGone(a, d, records) {
		return false
	}
	if a.Spec.Type != appv1alpha1.TypeStaticSite {
		return true
	}
	prefix, err := s.retainedStaticPublication(ctx, a, d)
	return err == nil && prefix != ""
}

// staticPublicationGone reports whether a static site's deploy has no
// retained publication to restore (w4/m197) — the verb's refusal, which
// restorableRollbackTarget already folds into the service-wide projection.
// List/Get fold it into BuildGone too, so the per-row buildAvailable the
// dashboard and mobile offer Rollback from cannot disagree with the verb:
// a row with no publication reads gone, like a registry build no longer
// stored. Only a definite absence counts: an unreadable record keeps the
// row available and the verb decides, as List treats unreadable build
// origins. A store without a client cannot read the record at all.
func (s *Service) staticPublicationGone(ctx context.Context, a *appv1alpha1.App, d store.Deploy) bool {
	if a.Spec.Type != appv1alpha1.TypeStaticSite || s.Client == nil {
		return false
	}
	prefix, err := s.retainedStaticPublication(ctx, a, d)
	return err == nil && prefix == ""
}

// eligibilityScanLimit bounds the projection's deploy-history scan. The verb
// validates the exact NAMED target; the projection only answers "is there
// anything to act on", so a recent-history page is the honest cost bound — a
// target older than this reads as no_eligible_rollback_target, matching what
// a client paging recent history would offer anyway.
const eligibilityScanLimit = 20

// ActionCapabilities projects the deploy verbs' decisions for ONE service in
// the acting workspace (ADR087, w6/m136): deploy, cancel and rollback are
// can_operate, the relation each verb checks (a rollback since w9/m622,
// Render's "Trigger rollbacks"). Preconditions come from
// the same predicates the verbs enforce: Trigger/Rollback share the
// suspended + billing gates, a deploy of a linked service then needs its build
// source's build, Cancel needs an open deploy, Rollback an eligible target
// (RollbackEligible). Read-only and non-auditing beyond its own can_view gate;
// the verbs re-run every guard at dispatch.
func (s *Service) ActionCapabilities(ctx context.Context, service string) ([]core.ActionDecision, error) {
	ctx, err := s.ScopeActionTarget(ctx, service, s.ServiceWorkspace)
	if err != nil {
		return nil, err
	}
	a, err := s.AuthorizeApp(ctx, core.RelCanView, service)
	if err != nil {
		return nil, err
	}
	if err := s.RequireResourceInActingWorkspace(ctx, a.Labels, core.ErrServiceNotFound); err != nil {
		return nil, err
	}
	// The binding above proved the resource lives in the acting workspace —
	// probe its own workspace object directly. Preconditions are computed
	// only for an allowed decision: a viewer's projection pays no deploy-row
	// scan or billing read for actions it will never enable.
	object := core.WorkspaceObject(s.WorkspaceOrDefault(ctx))
	keyGrant := s.KeyGrantIntersector(ctx)
	operate := s.CanDecisionOn(ctx, core.RelCanOperate, object)
	deployRun := keyGrant(operate, core.KeyDeploysRun)
	rollback := keyGrant(operate, core.KeyDeploysRollback)
	deployPre, cancelPre, rollbackPre := "", "", ""
	if deployRun.Allowed() || rollback.Allowed() {
		deployPre, cancelPre, rollbackPre = s.deployPreconditions(ctx, a)
	}
	return []core.ActionDecision{
		core.DecideAction(core.ActionDeploy, deployRun, deployPre),
		core.DecideAction(core.ActionCancelDeploy, deployRun, cancelPre),
		core.DecideAction(core.ActionRollback, rollback, rollbackPre),
	}, nil
}

// deployPreconditions computes the three verbs' blocking conditions in one
// pass. Guard order mirrors the verbs: store-less / unmanaged services have
// no deploy machinery at all (unavailable, like ErrDeploysUnavailable);
// Trigger and Rollback refuse a suspended service and share the billing gate
// (one shared gate precondition — the two ladders are identical until the
// deploy's build source and rollback's eligibility scan); Cancel is exempt
// from both (canceling must stay possible under dunning).
func (s *Service) deployPreconditions(ctx context.Context, a *appv1alpha1.App) (deployPre, cancelPre, rollbackPre string) {
	if s.Store == nil || appStoreID(a) == "" {
		return core.PrecondUnavailable, core.PrecondUnavailable, core.PrecondUnavailable
	}
	gatePre := "" // suspended, else billing — shared by deploy and rollback
	if a.Spec.Suspended {
		gatePre = core.PrecondSuspended
	} else {
		gatePre = s.BillingPreconditionFor(ctx, a.Labels[core.LabelTenant])
	}
	deployPre, rollbackPre = gatePre, gatePre
	// A deploy that applies a paid plan saved on a service its Free plan
	// suspended lifts that suspension (validateTrigger, w6/m609, w5/m777).
	if core.DeployLiftsFreePlanSuspension(a) {
		deployPre = s.BillingPreconditionFor(ctx, a.Labels[core.LabelTenant])
	}
	if deployPre == "" {
		deployPre = s.BuildSourcePrecondition(ctx, a)
	}
	rows, err := s.Store.ListDeploys(ctx, appStoreID(a), store.DeployFilter{Limit: eligibilityScanLimit})
	if err != nil {
		cancelPre = core.PrecondUnavailable
		if rollbackPre == "" {
			rollbackPre = core.PrecondUnavailable
		}
		return deployPre, cancelPre, rollbackPre
	}
	cancelPre = core.PrecondNoActiveDeploy
	if a.Spec.Type == appv1alpha1.TypeCronJob {
		// Cancel refuses a cron job's deploy outright (Service.Cancel, w4/m994).
		// The rows stay for the rollback scan below: Rollback traces no cron
		// refusal, so a cron job's eligible target still clears rollbackPre.
		cancelPre = core.PrecondUnavailable
	} else {
		for _, d := range rows {
			if d.FinishedAt == nil {
				cancelPre = ""
				break
			}
		}
	}
	if rollbackPre == "" {
		rollbackPre = core.PrecondNoEligibleRollbackTarget
		// Unreadable origins or records leave each row to its own record, as
		// the reads do; the verb surfaces the error itself.
		origins, _ := s.buildOrigins(ctx, a, rows...)
		records, _ := s.releaseRecords(ctx, a, rows...)
		for _, d := range rows {
			// The projection shares the verb's live-target refusal (w4/110).
			if s.restorableRollbackTarget(ctx, a, d, origins, records) {
				rollbackPre = ""
				break
			}
		}
	}
	// A rollback is not one of the actions Render restricts in a protected
	// environment, and none asks for a typed phrase (w8/187), so protection adds
	// no precondition here.
	return deployPre, cancelPre, rollbackPre
}
