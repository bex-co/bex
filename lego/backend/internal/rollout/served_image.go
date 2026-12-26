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
	"cmp"
	"context"
	"errors"
	"slices"

	"k8s.io/utils/ptr"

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
// after it on the same image. A selected release that ended without serving
// leaves the live deploy's digest, as SelectServedImage would. before.ran is
// the deploy whose image it is.
//
// A standard deploy in force selected nothing, and neither does this write, so
// a saved change held for the next deploy (w8/m135), a new image included,
// ships with the settings release as before. Nor do a selection of the saved
// image however spelled (an imageUrl deploy of it, w34-routine/382), a write
// that changes the image or link itself, a link held for the next deploy
// (linkHeld), a save-only or suspended write (nothing rolls), and unknown
// history.
func (t *Tracker) keepSelectedImage(ctx context.Context, trigger string, before *Snapshot, a *appv1alpha1.App) error {
	if trigger != store.TriggerSettingsChange || before.saveOnly || !(runsPrebuiltImage(a) || runsLinkedBuild(a)) || a.Spec.Suspended ||
		a.Spec.Image != before.spec.Image || !ptr.Equal(a.Spec.BuildSource, before.spec.BuildSource) {
		return nil
	}
	ref := a.ActiveReleaseConfig()
	if ref == nil || ref.Image == "" || store.SameImageRef(ref.Image, a.Spec.Image) || !appv1alpha1.SpecRollsRelease(before.spec, a.Spec) {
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
	if rolling {
		SelectReleaseImage(a, ref.Image)
	} else {
		selectLiveImage(a, ran)
	}
	before.ran = ran
	return nil
}

// selectedRelease is the deploy whose image a runs while its release in force
// selects one (ref): that release's own deploy, rolling while it is open, else
// the live one, nil when there is none.
func (t *Tracker) selectedRelease(ctx context.Context, lister DeployLister, appID string, a *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) (ran *store.Deploy, rolling bool, err error) {
	live, err := t.ServedRelease(ctx, a)
	if err != nil || (live != nil && live.Generation == ref.Generation) {
		return live, false, err
	}
	open, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	if err != nil {
		return nil, false, err
	}
	for i, d := range open {
		if d.Generation == ref.Generation {
			return &open[i], true, nil
		}
	}
	return live, false, nil
}

// ReplacedBuild names the two builds a standard deploy of a, a service linked
// to a build source, moves it between: the one it runs, which its release in
// force selected (a rollback, or a settings change that kept one), and the one
// its link names, as the deploy's row will. Both are "" when the deploy leaves
// it on its build (a Restart of it), when nothing is selected, and when either
// build is unknown.
func (t *Tracker) ReplacedBuild(ctx context.Context, a *appv1alpha1.App) (running, linked string, err error) {
	lister, appID := t.history(a)
	if lister == nil || !runsLinkedBuild(a) {
		return "", "", nil
	}
	ref := a.ActiveReleaseConfig()
	if ref == nil || ref.Image == "" {
		return "", "", nil
	}
	ran, _, err := t.selectedRelease(ctx, lister, appID, a, ref)
	if err != nil || ran == nil {
		return "", "", err
	}
	running = ran.BuildID
	if running == "" { // recorded before deploys named their build
		running = LinkedBuild(ctx, t.Store, appID, a, cmp.Or(ran.ResolvedImage, ref.Image)).BuildID
	}
	linked = LinkedBuild(ctx, t.Store, appID, a, a.Spec.BuildSource.Image).BuildID
	if running == "" || linked == "" || running == linked {
		return "", "", nil
	}
	return running, linked, nil
}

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
	if !runsLinkedBuild(a) || !holdsSave(a) {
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

// DeployInFlight reports whether a deploy of a is executing or queued. A
// release opened behind it runs after it, on whatever that deploy leaves
// serving, so selecting the build serving now would roll the older build back
// over it (w4/667). Unknown history reports none.
func (t *Tracker) DeployInFlight(ctx context.Context, a *appv1alpha1.App) (bool, error) {
	lister, appID := t.history(a)
	if lister == nil {
		return false, nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses(), Limit: 1})
	return len(rows) > 0, err
}

// SelectReleaseImage selects image as the runtime image of the release a's
// patch opens: bound to metadata.generation+1, the generation Stamp records,
// so a later deploy expires it.
func SelectReleaseImage(a *appv1alpha1.App, image string) {
	a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: a.Generation + 1, Image: image}
}
