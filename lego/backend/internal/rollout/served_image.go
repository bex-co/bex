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

package rollout

import (
	"context"
	"errors"
	"log"
	"slices"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// SelectServedImage makes the configuration-only release a's locked patch
// opens rerun the image a prebuilt-image service is serving (w4/m418), as
// Restart does: Render's "Save and deploy" "deploys your service's existing
// build" (render.com/docs/configure-environment-variables), and only a
// standard deploy pulls the saved reference again (the dashboard's "Deploy
// latest reference", render.com/docs/deploying-an-image). It selects the
// digest the live deploy pulled (selectLiveImage), so neither a per-deploy
// imageUrl / imgURL override (w4/414), nor a rollback or Restart that runs an
// older digest of the saved tag, nor the saved tag's own digest gives way to
// an image pushed to the tag since (w41/014).
//
// It selects nothing when the saved image already names that digest, nor for
// a service with no live release, unknown deploy history, a suspended service
// (its change is held, not stamped), or anything that is not a prebuilt image.
func (t *Tracker) SelectServedImage(ctx context.Context, a *appv1alpha1.App) error {
	if !runsPrebuiltImage(a) || a.Spec.Suspended {
		return nil
	}
	live, err := t.ServedRelease(ctx, a)
	if errors.Is(err, ErrNoDeployHistory) {
		return nil
	}
	if err != nil {
		return err
	}
	selectLiveImage(a, live)
	return nil
}

// keepSelectedImage makes the release a settings write opens (a plan change, a
// Settings save that deploys, a container-policy migration) keep the image the
// release in force runs when that release runs a selected image rather than the
// saved one: an imageUrl / imgURL override, a Restart or rollback, or a
// configuration-only release that kept one (w6/159). Those leave spec.image
// alone (w4/414), so without a selection a plan change after an override rolled
// the service back to the tag it was created with. A settings change redeploys
// what is live, as Restart and an environment "Save and deploy" (w4/m418) do.
//
// It applies to a prebuilt-image service and to one linked to a build source.
// The operator reruns the artifact a linked service has whether or not the
// release selects it, so there the selection is what tells the deploy row which
// build runs (w34-routine/643): the link still names the one a rollback undid.
//
// The selection is the digest the live deploy pulled when the selected
// release serves, so a rollback's older digest of the saved tag stays until
// the next standard deploy (w41/014), and the selected image itself while that
// release is still rolling, so a plan change behind an override in flight runs
// after it on the same image. A selected release that ended without serving, or
// that this one ends and does not take over (rollingRelease), leaves the live
// deploy's digest, as SelectServedImage would. before.ran is the deploy whose
// image it is.
//
// A standard deploy in force selected nothing, and neither does this write, so
// a saved change held for the next deploy (w8/m135), a new image included,
// ships with the settings release as before. A standard deploy that was
// canceled with no save held since is the exception (keepLiveBuild). Nor do a selection of the saved
// image however spelled (an imageUrl deploy of it, w34-routine/382) that serves
// or still rolls out, a write that changes the image or link itself, a link
// held for the next deploy (linkHeld), a save-only, held or suspended write
// (nothing rolls), and unknown history.
//
// An environment write that selected nothing itself, such as one variable or
// file set, pulls the saved image or link as a standard deploy does. Under
// Override it too runs the build of a rollback it cancels (rollingRelease).
//
// A change that waited (Snapshot.runs) reruns the build serving now, on any
// service (SelectServedBuild), or ships the code of the deploy it waited for
// when that failed (shipFailedCode); one that has to build is chooseBuild's.
func (t *Tracker) keepSelectedImage(ctx context.Context, trigger string, before *Snapshot, a *appv1alpha1.App) error {
	if before.runs != nil {
		if before.runs.SavedChange != store.SavedChangeReruns {
			return nil
		}
		if shipped, err := t.shipFailedCode(ctx, before, a); err != nil || shipped {
			return err
		}
		err := t.SelectServedBuild(ctx, a)
		if err == nil && rerunsArtifact(*before, a) {
			before.ran, err = t.ServedRelease(ctx, a)
		}
		return err
	}
	pulls := trigger == store.TriggerConfigChange && !rerunsArtifact(*before, a)
	if (trigger != store.TriggerSettingsChange && !pulls) || before.saveOnly || before.held || !(runsPrebuiltImage(a) || runsLinkedBuild(a)) || a.Spec.Suspended ||
		changesArtifactSource(before.spec, a.Spec) || !appv1alpha1.SpecRollsRelease(before.spec, a.Spec) {
		return nil
	}
	ref := before.selected
	if pulls && (ref == nil || !overrides(a)) {
		return nil
	}
	if ref == nil {
		return t.keepLiveBuild(ctx, before, a)
	}
	if ref.Image == "" {
		return nil
	}
	lister, appID := t.history(a)
	if lister == nil {
		return nil
	}
	if held, err := t.linkHeld(ctx, lister, appID, a); err != nil || held {
		return err
	}
	ran, rolling, err := t.selectedRelease(ctx, lister, appID, a, ref)
	if err != nil {
		return err
	}
	if pulls && !rolling {
		return nil
	}
	if store.SameImageRef(ref.Image, a.Spec.Image) && (rolling || (ran != nil && ran.Generation == ref.Generation)) {
		return nil
	}
	if rolling {
		SelectReleaseImage(a, ref.Image)
	} else {
		selectLiveImage(a, ran)
	}
	before.ran = ran
	return nil
}

// keepLiveBuild makes the release a's change opens run the live deploy's build,
// at the digest it pulled, when the release in force is a standard deploy
// that was canceled (Snapshot.canceled, w6/m1170). That deploy selected
// nothing, so without a selection the release would run its build: the
// artifact the operator made for it, its commit pinned in spec.buildCommit, its
// saved image or the build its link names. It never served, so whatever is
// saved next runs the build that was live, as an environment save does
// (SelectServedBuild), and its deploy names that build (before.ran).
//
// A deploy still in flight decides instead, and so does unknown history. A save
// held for the next deploy ships with the release, which then runs what the
// spec names, as after any standard deploy: one on a prebuilt image or a link
// is seen here, before Stamp, and one on a service built from its own
// repository makes the release build (savedChange), which never reaches here.
func (t *Tracker) keepLiveBuild(ctx context.Context, before *Snapshot, a *appv1alpha1.App) error {
	if before.selected != nil || !before.canceled || holdsSave(a, nil) {
		return nil
	}
	if inFlight, err := t.deployInFlight(ctx, a); err != nil || inFlight {
		return err
	}
	live, err := t.ServedRelease(ctx, a)
	if errors.Is(err, ErrNoDeployHistory) {
		return nil
	}
	if err != nil || live == nil {
		return err
	}
	selectLiveImage(a, live)
	before.ran = live
	return nil
}

// selectedRelease is the deploy whose image a runs while its release in force
// selects one (ref): that release's own deploy, rolling while it is open, else
// the live one, nil when there is none. Under Override the release being
// written ends the one that rolls out, so that is the live one too, except
// for a release a save takes over (rollingRelease).
func (t *Tracker) selectedRelease(ctx context.Context, lister DeployLister, appID string, a *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) (ran *store.Deploy, rolling bool, err error) {
	live, err := t.ServedRelease(ctx, a)
	if err != nil || (live != nil && live.Generation == ref.Generation) {
		return live, false, err
	}
	open, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	if err != nil {
		return nil, false, err
	}
	if d := rollingRelease(open, a, ref); d != nil {
		return d, true, nil
	}
	return live, false, nil
}

// rollingRelease is the open deploy among rows whose release selects ref, when
// a release written to a now runs that deploy's build or waits for it, else
// nil. Under Override the new release cancels it, and takes over only a
// rollback or a deploy_only in progress, or a saved change in progress, which
// can have taken one over itself: its code is what the customer asked for last
// (w7/127, w7/130). An image deploy or a Restart it cancels leaves the live
// build (w6/445).
func rollingRelease(rows []store.Deploy, a *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) *store.Deploy {
	i := slices.IndexFunc(rows, func(d store.Deploy) bool {
		return d.Generation == ref.Generation && store.IsOpenDeployStatus(d.Status)
	})
	if i < 0 {
		return nil
	}
	if d := rows[i]; overrides(a) && (!inProgress(d) || (d.RollbackOf == "" && !isSavedChange(d) && !redeploysBuild(d, a))) {
		return nil
	}
	return &rows[i]
}

// redeploysBuild reports whether d, a deploy of a whose release selects its
// image, is a deploy_only: on a service built from its own repository no other
// deploy that someone triggers selects one, and an image deploy is refused.
func redeploysBuild(d store.Deploy, a *appv1alpha1.App) bool {
	return buildsOwnRepo(a) && slices.Contains([]string{store.TriggerAPI, store.TriggerManual, store.TriggerDeployHook}, d.Trigger)
}

// isSavedChange reports whether d deployed a saved setting, environment or
// environment group.
func isSavedChange(d store.Deploy) bool {
	return d.Trigger == store.TriggerSettingsChange || d.Trigger == store.TriggerConfigChange
}

// changesArtifactSource reports whether a write from before to after changes
// the image or build source link itself.
func changesArtifactSource(before, after appv1alpha1.AppSpec) bool {
	return after.Image != before.Image || !ptr.Equal(after.BuildSource, before.BuildSource)
}

// buildsOwnRepo reports whether a is built from its own repository.
func buildsOwnRepo(a *appv1alpha1.App) bool { return a.Spec.Repo != "" && a.Spec.Image == "" }

// runsPrebuiltImage reports whether a runs a prebuilt image: the services a
// served-image selection applies to.
func runsPrebuiltImage(a *appv1alpha1.App) bool {
	return a != nil && a.Spec.Image != "" && a.Spec.Repo == "" && a.Spec.Type != appv1alpha1.TypeStaticSite
}

// runsLinkedBuild reports whether a runs a build of the build source it is
// linked to.
func runsLinkedBuild(a *appv1alpha1.App) bool {
	return a.Spec.BuildSource != nil && a.Spec.Repo == "" && a.Spec.Image == ""
}

// linkHeld reports whether the build source link of a waits for the next
// deploy: a holds a save, and no deploy has shipped the build the link names
// since the last one that took the saved configuration. The settings release
// ships such a link, as it does a repository saved the same way (chooseBuild).
func (t *Tracker) linkHeld(ctx context.Context, lister DeployLister, appID string, a *appv1alpha1.App) (bool, error) {
	if !runsLinkedBuild(a) || !holdsSave(a, nil) {
		return false, nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{})
	if err != nil {
		return false, err
	}
	linked := LinkedBuild(ctx, t.Store, appID, a, a.Spec.BuildSource.Image).BuildID
	keeps := []string{store.TriggerRollback, store.TriggerRestart, store.TriggerSettingsChange, store.TriggerConfigChange}
	for _, d := range rows { // the newest first
		switch {
		case linked != "" && d.BuildID == linked:
			return false, nil
		case !slices.Contains(keeps, d.Trigger):
			return true, nil
		}
	}
	return true, nil
}

// selectLiveImage selects for a's release the image the live deploy runs, at
// the digest it pulled: its resolved reference when that names a digest, else
// that reference's repository at its recorded image.sha, and the reference as
// written when it recorded no digest (a configured-port release before
// w4/754). It selects nothing when the saved image already names that,
// however either is spelled (store.SameImageRef), or there is no live deploy. A tag is never judged by how the row or the
// operator's image source spell it: a rollback's row names its target's tag
// and runs an older digest of it (w41/006), and a tag the registry re-points
// since the deploy names another image (w41/014).
func selectLiveImage(a *appv1alpha1.App, live *store.Deploy) {
	if live == nil {
		return
	}
	if image := store.PinDigest(live.ResolvedImage, live.PulledDigest()); !store.SameImageRef(image, a.Spec.Image) {
		SelectReleaseImage(a, image)
	}
}

// ErrNoLiveBuild reports a source-built service with no live release: there is
// no build for a configuration-only release to rerun.
var ErrNoLiveBuild = errors.New("rollout: no live build to rerun")

// ServedArtifact is the image a configuration-only "deploy" reruns: the current
// build with the new values, never a source build (w4/m180, ADR013). Empty
// means nothing serving to rerun: a static site (its environment is build-time
// only, so its deploy rebuilds), unknown history, or a prebuilt image with no
// live release, which deploys its saved image. A source-built service with no
// live release answers ErrNoLiveBuild.
func (t *Tracker) ServedArtifact(ctx context.Context, a *appv1alpha1.App) (string, error) {
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		return "", nil
	}
	live, err := t.ServedRelease(ctx, a)
	if errors.Is(err, ErrNoDeployHistory) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if live == nil && a.Spec.Image == "" {
		return "", ErrNoLiveBuild
	}
	if live == nil {
		return "", nil
	}
	return live.ResolvedImage, nil
}

// SelectServedBuild makes the configuration-only release a's locked patch
// opens rerun the build a serves now (ServedArtifact) with the new
// configuration instead of building: an environment "Save and deploy"
// (w4/m180) and every environment-group write that deploys (w4/708). A
// prebuilt image reruns the image it serves only when that is not its saved
// one (SelectServedImage). A suspended service selects nothing: its change is
// held for the next deploy, not stamped.
func (t *Tracker) SelectServedBuild(ctx context.Context, a *appv1alpha1.App) error {
	if a.Spec.Suspended {
		return nil
	}
	if a.Spec.Image != "" {
		return t.SelectServedImage(ctx, a)
	}
	image, err := t.ServedArtifact(ctx, a)
	if err != nil || image == "" {
		return err
	}
	SelectReleaseImage(a, image)
	return nil
}

// SelectSavedBuild makes the release a's locked patch opens for a save that
// builds nothing, a service's environment "Save and deploy" or an environment
// group's change, run the code the service is on its way to (w7/m1097).
//
// That is the build a serves now (SelectServedBuild, with its ErrNoLiveBuild),
// unless the save takes the place of a deploy in progress or of a release
// waiting behind one: rerunning the live build would put the older code back
// over a push's, so it runs what that release runs (selectImageAhead).
func (t *Tracker) SelectSavedBuild(ctx context.Context, a *appv1alpha1.App) error {
	busy, err := t.deployInFlight(ctx, a)
	if err != nil {
		return err
	}
	if busy {
		selectImageAhead(a)
		return nil
	}
	return t.SelectServedBuild(ctx, a)
}

// deployInFlight reports whether a release written to a now comes after a
// deploy that is executing, or one already written to a that waits. Rerunning
// the build serving now would then roll the older build back over that deploy's
// (w4/667). A deploy that only waits at the row level has released nothing,
// and the new one replaces it. So it does, under Override, an image deploy or a
// Restart in progress, whose build then never serves, but not a rollback, whose
// build the new release takes over (rollingRelease). Unknown history reports
// none.
func (t *Tracker) deployInFlight(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	if ref := selectionInForce(a); overrides(a) && ref != nil {
		lister, appID := t.history(a)
		if lister == nil {
			return false, nil
		}
		_, rolling, err := t.selectedRelease(ctx, lister, appID, a, ref)
		return rolling, err
	}
	executing, released, err := t.deploysAhead(ctx, a)
	return executing || released, err
}

// releaseWaits reports whether a release already written to a, such as a git
// push's or a Blueprint sync's, waits behind the deploy in flight. A deploy
// that waits at the row level instead (DeferServedBuild) replaces that
// release's row, and then runs the build the deploy in flight left: the push
// would never ship.
func (t *Tracker) releaseWaits(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	executing, released, err := t.deploysAhead(ctx, a)
	return executing && released, err
}

// deploysAhead reads a's open deploys: whether one is executing, and whether
// one waits in the latest-pending slot with its release written to a.
func (t *Tracker) deploysAhead(ctx context.Context, a *appv1alpha1.App) (executing, released bool, err error) {
	lister, appID := t.history(a)
	if lister == nil {
		return false, false, nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	for _, d := range rows {
		switch {
		case inProgress(d):
			executing = true
		case !d.AwaitingBuild && d.Generation > 0:
			released = true
		}
	}
	return executing, released, err
}

// inProgress reports whether d, an open deploy, executes: it waits neither for
// the deploy ahead of it nor for a build source's build.
func inProgress(d store.Deploy) bool { return !d.AwaitingBuild && !d.OverlapPending }

// selectImageAhead makes the release a's locked patch opens run what the
// release last stamped on a runs: the image that one selects (a rollback, a
// Restart, an image override), or what the spec names when it selects none. It
// is for a release that takes the place of a deploy in flight or waiting
// rather than following it. A static site selects nothing: only a build puts
// a changed environment into its files.
func selectImageAhead(a *appv1alpha1.App) {
	if ref := selectionInForce(a); ref != nil && ref.Image != "" && !a.Spec.Suspended && a.Spec.Type != appv1alpha1.TypeStaticSite {
		SelectReleaseImage(a, ref.Image)
	}
}

// selectionInForce is the selection of the release last stamped on a, nil when
// that one runs what the spec names. App.ActiveReleaseConfig also answers the
// selection of a release still running while a newer one, stamped, waits behind
// it: a write now takes the waiting one's place, and runs what that one would.
func selectionInForce(a *appv1alpha1.App) *appv1alpha1.ReleaseConfigReference {
	ref := a.ActiveReleaseConfig()
	if stamped, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration); ref == nil || stamped > ref.Generation {
		return nil
	}
	return ref
}

// deployDeferrer is the deploy store's waiting-deploy capability
// (*store.PGStore); without it a deploy of saved configuration opens at once.
type deployDeferrer interface {
	CreateDeferredDeploy(ctx context.Context, d store.Deploy, req store.DeferredRequest) (store.Deploy, bool, error)
	CancelDeferredDeploy(ctx context.Context, id, reason string, by store.DeployCanceler) (bool, error)
	WaitingRequest(ctx context.Context, appID string) (store.DeferredRequest, error)
}

// DeferServedBuild opens a deploy of a's saved configuration on the build it
// serves (an environment "Save and deploy", an environment group's deploy) as
// one waiting for the deploy in flight, and answers its id, which it also
// gives WithOpenedDeploy. Under Render's Wait the deploy in progress finishes
// first, and the saved configuration then runs on the build it leaves serving:
// selecting the build serving at save time would replace the deploy in flight,
// or roll the older build back over it (w4/667, w34-routine/646). The build is
// selected when the deploy runs (DeploySavedChange), as a waiting Rollback is
// opened (w4/652).
//
// It replaces the deploy waiting before it. keeps carries over what that one
// had to do, so a build setting it was to build still ships; without it, the
// setting stays saved for the next deploy, as an environment "Save and deploy"
// leaves one (w32/060). A setting that waits for a standard deploy is always
// carried, since it ships with that deploy's code (DeferredRequest.ShipsFailed). In place of a waiting deploy of code, such as a git
// push's, it ships that code with everything saved
// (store.PGStore.CreateDeferredDeploy, w7/m1097).
//
// It answers "" when the caller's own write decides (SelectSavedBuild): nothing
// is in flight, a release already written to a waits behind the deploy in
// flight (releaseWaits), the workspace's policy is Override (w4/653), a has no live release to rerun (a
// source-built one with ErrNoLiveBuild), it is suspended, or billing
// enforcement stops the deploy, which that write refuses or holds.
func (t *Tracker) DeferServedBuild(ctx context.Context, a *appv1alpha1.App, trigger string, keeps bool) (string, error) {
	lister, appID := t.history(a)
	if lister == nil || a.Spec.Suspended {
		return "", nil
	}
	deferrer, ok := t.Store.(deployDeferrer)
	if !ok {
		return "", nil
	}
	if image, err := t.ServedArtifact(ctx, a); err != nil || image == "" {
		return "", err
	}
	if waits, err := t.releaseWaits(ctx, a); err != nil || waits {
		return "", err
	}
	if t.RequireBillingMutation != nil {
		if err := t.RequireBillingMutation(ctx, a.Labels[core.LabelTenant]); errors.Is(err, core.ErrBillingEnforced) {
			return "", nil
		} else if err != nil {
			return "", err
		}
	}
	req := store.DeferredRequest{ServedBuild: true}
	waiting, err := deferrer.WaitingRequest(ctx, appID)
	if err != nil {
		return "", err
	}
	req.ShipsFailed = waiting.ShipsFailed
	if keeps || waiting.ShipsFailed || waiting.SavedChange == store.SavedChangeReruns {
		req.SavedChange, req.HeldAt = waiting.SavedChange, waiting.HeldAt
	}
	d, err := t.openWaiting(ctx, deferrer, a, appID, trigger, req)
	return d.ID, err
}

// openWaiting opens a deploy of a that waits for the deploy in flight and then
// runs req. The zero Deploy means that nothing is in flight.
func (t *Tracker) openWaiting(ctx context.Context, deferrer deployDeferrer, a *appv1alpha1.App, appID, trigger string, req store.DeferredRequest) (store.Deploy, error) {
	// A waiting deploy the operator already adopted is in flight: this one
	// waits behind it rather than replacing it (w8/396, w8/397).
	d, deferred, err := deferrer.CreateDeferredDeploy(store.WithAdoptedRelease(ctx, a),
		store.Deploy{AppID: appID, Trigger: trigger, TriggeredBy: core.ActingSubject(ctx, t.KeyCreators)}, req)
	if err != nil || !deferred {
		return store.Deploy{}, err
	}
	reportOpened(ctx, d)
	return d, nil
}

// CancelServedBuild closes the waiting deploy id, which DeferServedBuild
// opened for a change that then did not land. A failure is logged: the deploy
// then reruns the build serving with nothing new.
func (t *Tracker) CancelServedBuild(ctx context.Context, id string) {
	if _, err := t.Store.(deployDeferrer).CancelDeferredDeploy(ctx, id, "", store.DeployCanceler{}); err != nil {
		log.Printf("rollout: cancel the waiting deploy %s of a change that did not land: %v", id, err)
	}
}

// SelectReleaseImage selects image as the runtime image of the release a's
// patch opens: bound to metadata.generation+1, the generation Stamp records,
// so a later deploy expires it.
func SelectReleaseImage(a *appv1alpha1.App, image string) {
	a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: a.Generation + 1, Image: image}
}
