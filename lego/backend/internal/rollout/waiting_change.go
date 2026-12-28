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
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A saved change runs the build the service runs once the deploy ahead of it
// has ended, and one that has to build builds that build's commit
// (w34-routine/649). A rollback or an image deploy still in progress leaves
// open which build that is: its own when it goes live, else the one still
// live. So the change is saved and its deploy waits for that one, at the row
// level, as an environment "Save and deploy" and an environment group's deploy
// do (DeferServedBuild), and chooses its build when it runs.

// waitsForOutcome decides whether the change a carries has to wait for the
// deploy in progress, and records what its deploy then runs (Snapshot.waits).
//
// It waits only behind a release that selected another build than the live one.
// Behind a Restart the build is the same however that ends. A deploy of the
// saved source (a push, a manual deploy, a Blueprint sync) selects nothing: the
// change ships with that code even when that deploy fails, since it may be what
// that code needs. A release already written to the App that waits there is the
// one a new release takes the place of (selectionInForce). A change that ships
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
	if !replacesCode {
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
	before.waits = &store.DeferredRequest{ServedBuild: true, SavedChange: change.And(waiting.SavedChange)}
	before.held = true
	return nil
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
// deploy and start the new one", render.com/docs/deploys). The build a
// rollback, an image deploy or a Restart in progress selected then never
// serves, so a save there runs what one made after its cancel runs: the build
// that was live (w6/445).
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
// DeferServedBuild): on the build serving now, or on a build of the commit it
// was made from when req has to build. Under store.WithDeferredDeploy the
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
