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
	"fmt"
	"slices"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A saved change runs the build the service runs once the deploy ahead of it
// has ended, and one that has to build builds that build's commit
// (w34-routine/649). A deploy still in progress leaves open which build that
// is: its own when it goes live, else the one still live, except that a setting
// ships the code of a standard deploy that failed (w7/118). So the change is saved and its deploy waits for that one, at the row
// level, as an environment "Save and deploy" and an environment group's deploy
// do (DeferServedBuild), and chooses its build when it runs.

// waitsForOutcome decides whether the change a carries has to wait for the
// deploy in progress, and records what its deploy then runs (Snapshot.waits).
//
// It waits behind a release that selected another build than the live one.
// Behind a Restart the build is the same however that ends. It waits too behind
// a deploy of the saved source (a push, a manual deploy, a Blueprint sync),
// which selects nothing (standardOpen): the change ships that code when that
// deploy goes live or fails, since it may be what that code needs, and not when
// it is canceled (Tracker.shipFailedCode). A release already written to the App
// that waits there is the one a new release takes the place of
// (selectionInForce), so the change releases at once. A change that ships
// a saved source of its own, or a source held for the next deploy, runs that
// source whatever is ahead. Under Render's Override policy the new release
// replaces the one in progress, whose outcome is known then (overrides).
//
// It also waits when the deploy that waits already ships code, such as a git
// push made before the operator adopted the deploy ahead: released, the save
// would cancel that push, and in its place it ships the push's code (w7/m1097).
func (t *Tracker) waitsForOutcome(ctx context.Context, trigger string, before *Snapshot, a *appv1alpha1.App) error {
	lister, appID := t.history(a)
	if lister == nil || before.runs != nil || before.saveOnly || before.held || before.heldOnEmptyRepo(a) ||
		a.Spec.Suspended || !appv1alpha1.SpecRollsRelease(before.spec, a.Spec) || rerunsArtifact(*before, a) || changesArtifactSource(before.spec, a.Spec) {
		return nil
	}
	deferrer, ok := t.Store.(deployDeferrer)
	if !ok {
		return nil
	}
	saves := trigger == store.TriggerSettingsChange || trigger == store.TriggerConfigChange
	if !saves && before.selected == nil {
		return nil
	}
	waiting, err := deferrer.WaitingRequest(ctx, appID)
	if err != nil {
		return err
	}
	replacesCode := saves && waiting.ShipsCode && a.Spec.Repo == before.spec.Repo && a.Spec.Branch == before.spec.Branch
	shipsFailed := false
	switch {
	case replacesCode:
	case before.selected == nil:
		if shipsFailed, err = t.standardOpen(ctx, a, &waiting); err != nil || !shipsFailed {
			return err
		}
	default:
		if open, err := t.outcomeOpen(ctx, lister, appID, before, a); err != nil || !open {
			return err
		}
	}
	var change store.SavedChange
	if buildsOwnRepo(a) {
		held := holdsSave(a, &waiting)
		if held && a.Spec.BuildCommit == "" {
			return nil // another repository or branch, whose head it builds
		}
		change = savedChange(trigger, held, before.spec, a)
	} else if !replacesCode { // a deploy of code ships a held link itself
		if held, err := t.linkHeld(ctx, lister, appID, a); err != nil || held {
			return err
		}
	}
	before.waits = &store.DeferredRequest{ServedBuild: true, SavedChange: change.And(waiting.SavedChange), ShipsFailed: shipsFailed}
	before.held = true
	return nil
}

// standardOpen reports whether a deploy that selected nothing is in progress for
// a, over a live build that a change runs if that deploy is canceled. A release
// that waits behind it on the App ships its own code, whose place the change
// takes, and with nothing live there is no other build to run. A saved image
// held for the next deploy ships with the change however the deploy ahead ends;
// own is the waiting deploy the change replaces, whose own save is not one.
func (t *Tracker) standardOpen(ctx context.Context, a *appv1alpha1.App, own *store.DeferredRequest) (bool, error) {
	if overrides(a) || (runsPrebuiltImage(a) && holdsSave(a, own)) {
		return false, nil
	}
	executing, released, err := t.deploysAhead(ctx, a)
	if err != nil || !executing || released {
		return false, err
	}
	live, err := t.ServedRelease(ctx, a)
	return live != nil, err
}

// shipFailedCode makes the release of a change that waited (Snapshot.runs) ship
// the code of the standard deploy it waited for when that one failed, as a
// setting saved after it does (keepSelectedImage), and reports whether it did.
// A service built from its own repository reruns the build that deploy made, or
// builds its commit when it made none; any other takes what its spec names.
func (t *Tracker) shipFailedCode(ctx context.Context, before *Snapshot, a *appv1alpha1.App) (bool, error) {
	lister, appID := t.history(a)
	if !before.runs.ShipsFailed || before.selected != nil || lister == nil {
		return false, nil
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{})
	if err != nil {
		return false, err
	}
	stamped, ok := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	if !ok || !slices.ContainsFunc(rows, func(d store.Deploy) bool {
		return d.Generation == stamped && store.DeployFailureStatus(d.Status)
	}) {
		return false, nil
	}
	if !buildsOwnRepo(a) {
		return true, nil
	}
	if image := BuiltImage(a, stamped); image != "" {
		SelectReleaseImage(a, image)
		return true, nil
	}
	runs := *before.runs
	runs.SavedChange = store.SavedChangeBuilds
	before.runs = &runs
	return true, nil
}

// BuiltImage is the image that release generation of a, the one the operator
// took up last, built, whether or not it went live; "" when it built none.
func BuiltImage(a *appv1alpha1.App, generation int64) string {
	if st := a.Status; st.ReleaseGeneration == generation && st.ArtifactFingerprint == st.ReleaseArtifactFingerprint {
		return st.ArtifactImage
	}
	return ""
}

// outcomeOpen reports whether a rollback or an image deploy that still rolls
// out decides which build a runs next: its own, or the other one that is live.
func (t *Tracker) outcomeOpen(ctx context.Context, lister DeployLister, appID string, before *Snapshot, a *appv1alpha1.App) (bool, error) {
	if before.selected == nil || overrides(a) {
		return false, nil
	}
	ahead, rolling, err := t.selectedRelease(ctx, lister, appID, a, before.selected)
	if err != nil || !rolling || ahead.Trigger == store.TriggerRestart {
		return false, err
	}
	live, err := t.ServedRelease(ctx, a)
	return err == nil && (before.selected.StaticPrefix != "" || !runsImage(live, before.selected.Image)), err
}

// runsImage reports whether d, which may be nil, runs image, named as it
// resolved it or at the digest it pulled.
func runsImage(d *store.Deploy, image string) bool {
	return d != nil && (image == d.ResolvedImage || image == store.PinDigest(d.ResolvedImage, d.PulledDigest()))
}

// overrides reports whether a's workspace has Render's Override policy, where a
// new deploy cancels the one in progress ("Immediately cancel the in-progress
// deploy and start the new one", render.com/docs/deploys). A save that cancels a
// rollback runs the build it was bringing back, as Render's API does (w7/127,
// docs/render-artifacts/save-behind-a-push.md), and one that cancels a
// deploy_only runs its build (w7/130). The build an image deploy or a
// Restart in progress selected never serves, so a save there runs the build
// that was live (w6/445). rollingRelease tells them apart.
func overrides(a *appv1alpha1.App) bool {
	return a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] == appv1alpha1.OverlappingDeployPolicyOverride
}

// openOrWait opens the deploy the landed write owes: its release's (Open), or
// one that waits for the deploy in progress (waitsForOutcome). When that one
// ended while the change was being written, the change deploys at once. The
// change is saved by then, so a waiting deploy that cannot be recorded leaves
// it saved for the next deploy, and the error says that none opened.
func (t *Tracker) openOrWait(ctx context.Context, cl client.Client, before Snapshot, a *appv1alpha1.App, trigger string) error {
	if before.waits == nil {
		t.Open(ctx, before, a, trigger)
		return nil
	}
	ctx = withUpdatedProperty(ctx, trigger, before, a)
	d, err := t.openWaiting(ctx, t.Store.(deployDeferrer), a, before.appID, trigger, *before.waits)
	if err != nil {
		return fmt.Errorf("the change is saved, but its deploy could not be opened: %w", err)
	}
	if d.ID == "" {
		return t.DeploySavedChange(ctx, cl, a, trigger, *before.waits)
	}
	return nil
}

// DeploySavedChange releases a's saved configuration, staged group links
// included, for a deploy that waited for the one ahead (waitsForOutcome,
// DeferServedBuild): on the build serving now, on a build of the commit it
// was made from when req has to build, or on the code of the deploy ahead when
// that failed (shipFailedCode). Under store.WithDeferredDeploy the
// release takes the waiting row.
func (t *Tracker) DeploySavedChange(ctx context.Context, cl client.Client, a *appv1alpha1.App, trigger string, req store.DeferredRequest) error {
	err := t.patchLocked(ctx, cl, a, trigger, &req, func(a *appv1alpha1.App) error {
		if a.Spec.Suspended {
			return fmt.Errorf("%w: service %q is suspended", core.ErrConflict, core.DisplayedAppName(a))
		}
		// The configuration is saved already: this is what makes it a release.
		a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		return nil
	})
	if errors.Is(err, ErrNoLiveBuild) {
		return fmt.Errorf("%w: service %q has no live build to deploy", core.ErrConflict, core.DisplayedAppName(a))
	}
	return err
}
