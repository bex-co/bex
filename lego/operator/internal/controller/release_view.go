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

package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// releaseView is saved with every release and artifact input taken from
// adopted: what a release held through its rollout builds and runs once the
// saved spec has moved on to a newer release. Operational fields (replicas,
// suspend, autoscaling, domains, the clone Secret) keep following the saved
// spec. So does Disk, whose lifecycle (attach, detach, PVC cleanup) must never
// follow an older release; a remount since adoption fails heldReleaseView's
// identity check instead. So does a native cron's command, which each run
// reads (appv1alpha1.CronCommandOperational, w10/m866).
func releaseView(saved, adopted appv1alpha1.AppSpec) appv1alpha1.AppSpec {
	view := saved
	to, from := reflect.ValueOf(&view).Elem(), reflect.ValueOf(adopted)
	for i := range to.NumField() {
		if appSpecIdentityClasses[to.Type().Field(i).Name] != appv1alpha1.IdentityOperational {
			to.Field(i).Set(from.Field(i))
		}
	}
	view.Disk = saved.Disk
	if appv1alpha1.CronCommandOperational(saved) && appv1alpha1.CronCommandOperational(adopted) {
		view.Command = saved.Command
	}
	return view
}

// decideRelease takes the pass's release decision (prepareAppReleaseDecision)
// over the release in flight's view, which it also returns, or the view of a
// release it adopted on the spec it was requested with (w22/m787). A static
// Rollback it adopts then carries its restored publication's settings, which
// only that publication's record holds (carryRestoredPublicationSettings,
// w32/055).
func (r *AppReconciler) decideRelease(ctx context.Context, app *appv1alpha1.App) (appReleaseDecision, *appv1alpha1.AppSpec, error) {
	readopt, err := r.heldReleaseReadsSavedSpec(ctx, app)
	if err != nil {
		return appReleaseDecision{}, nil, err
	}
	if readopt {
		decision := readoptHeldRelease(app)
		return decision, nil, r.carryRestoredPublicationSettings(ctx, app)
	}
	view, err := r.heldReleaseView(ctx, app)
	if err != nil {
		return appReleaseDecision{}, nil, err
	}
	if releaseUnadopted(app) && sourceUpdatePending(app) {
		if _, err := appv1alpha1.RequestedReleaseOf(app); err != nil {
			logf.FromContext(ctx).Error(err, "read the spec a release was requested with; holding it with the saved change until the next deploy", "app", app.Name)
		}
	}
	decision := prepareAppReleaseDecision(app, view)
	if !decision.releaseChanged {
		return decision, view, nil
	}
	if decision.requested == nil {
		return decision, view, r.carryRestoredPublicationSettings(ctx, app)
	}
	err = onSpec(app, *decision.requested, func(requested *appv1alpha1.App) error {
		return r.carryRestoredPublicationSettings(ctx, requested)
	})
	return decision, decision.requested, err
}

// heldReleaseReadsSavedSpec reports a release held at its gate before any of
// it ran (appv1alpha1.App.ReleaseHeldBeforeDispatch) whose saved spec moved
// since it was adopted while no newer deploy was requested and no save waits
// for one: the address bex-api rewrites into a release that waited for a
// Blueprint service's first port (w22/m1225), or an edit of the App itself.
// Pinned to what it was adopted with, as a release in flight is, it would run
// the old address, and the saved spec would roll after it as a release no
// deploy recorded. A source build whose Job exists already read its
// environment, though the status that says it is held is only cleared on the
// pass that sees the Job: it keeps its pin.
func (r *AppReconciler) heldReleaseReadsSavedSpec(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if !app.ReleaseHeldBeforeDispatch() || app.Status.ReleaseFingerprint == "" ||
		app.Status.ReleaseFingerprint == desiredAppReleaseIdentity(app.Spec).release || survivorInFlight(app) {
		return false, nil
	}
	if app.Status.Phase != appv1alpha1.PhaseBuilding {
		return true, nil
	}
	started, err := build.ReleaseBuildStarted(ctx, r.buildPlaneClient(), r.buildNamespaces(app.Namespace), app.Name, string(app.UID), releaseBuildRevision(app))
	if err != nil {
		return false, fmt.Errorf("finding the held release's build: %w", err)
	}
	return !started, nil
}

// readoptHeldRelease adopts the saved spec as the held release, at the
// generation it was requested with (ReleaseHeldBeforeDispatch holds only that
// one): it is still the one deploy its row records.
func readoptHeldRelease(app *appv1alpha1.App) appReleaseDecision {
	// adoptRelease takes the stamped generation only above the one in flight.
	app.Status.ReleaseGeneration = 0
	return adoptRelease(app, desiredAppReleaseIdentity(app.Spec))
}

// heldReleaseView is the spec the release in flight was adopted with, viewed
// through the saved spec's operational fields, when the saved spec has since
// moved on to another release. It is nil when no release is in flight, when
// the saved spec is still the release's own, and for a release adopted before
// its spec was recorded, which keeps reading the saved spec (w8/124, m120). A
// selected release in flight (Rollback, Restart, an image override) has one
// too, carrying its selection (w4/661). It is nil when the saved spec selects
// a newer release: that overrides the release in flight rather than waiting
// behind it. bex-api writes a Rollback, Restart or image override only once
// nothing is in flight (w5/m284, w4/652), so that is a direct CR edit or an
// environment save that reuses the served build. A settings change behind a
// selected release in flight waits, as one that selects nothing does: it
// selects that release's image, to run after it (w34-routine/643).
func (r *AppReconciler) heldReleaseView(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.AppSpec, error) {
	if app.Status.Phase != appv1alpha1.PhaseBuilding && app.Status.Phase != appv1alpha1.PhaseDeploying {
		return nil, nil
	}
	newer := app.ActiveReleaseConfig()
	selects := newer != nil && newer.Generation != app.Status.ReleaseGeneration
	if selects && (newer.SourceGeneration > 0 || newer.StaticPrefix != "") {
		return nil, nil
	}
	view, err := r.pendingReleaseView(ctx, app)
	if err != nil || view == nil || !selects {
		return view, err
	}
	if ref := view.ReleaseConfig; ref == nil || ref.Generation != app.Status.ReleaseGeneration || ref.Image != newer.Image {
		return nil, nil
	}
	return view, nil
}

// pendingReleaseView is the spec the current release was adopted with, viewed
// through the saved spec's operational fields, while a saved release-relevant
// change waits for a deploy (sourceUpdatePending): Update Source, a Render
// Update Service PATCH, a write held on a suspended service (w8/m135). The
// release keeps rendering — template, Service, probes, shutdown delay — the
// settings it runs, so the save rolls nothing; the next deploy adopts the
// saved spec. nil when the saved spec is still the release's own, and for a
// release with no recorded spec, which keeps projecting the saved spec as it
// did before. heldReleaseView is the same view for a release in flight.
func (r *AppReconciler) pendingReleaseView(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.AppSpec, error) {
	gen := app.Status.ReleaseGeneration
	if gen <= 0 || app.Status.ReleaseFingerprint == "" || desiredAppReleaseIdentity(app.Spec).release == app.Status.ReleaseFingerprint {
		return nil, nil
	}
	adopted, err := r.adoptedReleaseSpec(ctx, app, gen)
	if err != nil || adopted == nil {
		return nil, err
	}
	view := releaseView(app.Spec, *adopted)
	if desiredAppReleaseIdentity(view).release != app.Status.ReleaseFingerprint {
		return nil, nil
	}
	return &view, nil
}

// adoptedReleaseSpec reads the spec recordAdoptedRelease stored for
// generation, or nil when its record has none.
func (r *AppReconciler) adoptedReleaseSpec(ctx context.Context, app *appv1alpha1.App, generation int64) (*appv1alpha1.AppSpec, error) {
	rec, err := r.readReleaseRecordSecret(ctx, app, generation)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, ok := rec.Data[appv1alpha1.ReleaseRecordAdoptedSpecKey]
	if !ok {
		return nil, nil
	}
	spec := &appv1alpha1.AppSpec{}
	if err := json.Unmarshal(raw, spec); err != nil {
		// Unreadable, it gives no view: the release keeps the m120 fallback
		// rather than failing every pass, suspend and scale included.
		logf.FromContext(ctx).Error(err, "decode a release's adopted spec; running it without its view", "app", app.Name, "generation", generation)
		return nil, nil
	}
	return spec, nil
}

type viewedReleaseKey struct{}

// viewedReleaseMark is a pass running one App's release on its view: a held
// release in flight (withViewedRelease), or the current release while a saved
// change waits for a deploy (withPendingReleaseView).
type viewedReleaseMark struct {
	app  client.ObjectKey
	spec appv1alpha1.AppSpec
	// pending marks the pendingReleaseView: the release already runs its
	// artifact, so it keeps the served launch a staged source switch reads.
	pending bool
}

// withViewedRelease runs the rest of the pass on app's held release view:
// app.Spec becomes the view, the release's own steps read its adoption
// snapshots (inFlightRelease), and keepReleaseView re-applies the view after a
// status write decodes the stored spec back into app.
func withViewedRelease(ctx context.Context, app *appv1alpha1.App, view appv1alpha1.AppSpec) context.Context {
	return withReleaseView(ctx, app, view, false)
}

// withPendingReleaseView runs the rest of the pass on the current release's
// pendingReleaseView, as withViewedRelease does for a held release.
func withPendingReleaseView(ctx context.Context, app *appv1alpha1.App, view appv1alpha1.AppSpec) context.Context {
	return withReleaseView(ctx, app, view, true)
}

func withReleaseView(ctx context.Context, app *appv1alpha1.App, view appv1alpha1.AppSpec, pending bool) context.Context {
	app.Spec = view
	return context.WithValue(ctx, viewedReleaseKey{}, &viewedReleaseMark{app: client.ObjectKeyFromObject(app), spec: *view.DeepCopy(), pending: pending})
}

func viewedReleaseOf(ctx context.Context, app *appv1alpha1.App) *viewedReleaseMark {
	mark, _ := ctx.Value(viewedReleaseKey{}).(*viewedReleaseMark)
	if mark == nil || mark.app != client.ObjectKeyFromObject(app) {
		return nil
	}
	return mark
}

func viewedRelease(ctx context.Context, app *appv1alpha1.App) bool {
	return viewedReleaseOf(ctx, app) != nil
}

// heldReleaseViewed reports a pass on a held release's view (withViewedRelease).
func heldReleaseViewed(ctx context.Context, app *appv1alpha1.App) bool {
	mark := viewedReleaseOf(ctx, app)
	return mark != nil && !mark.pending
}

// keepReleaseView re-applies a viewed pass's spec to obj after a status write
// or re-read replaced it with the stored, saved spec.
func keepReleaseView(ctx context.Context, obj client.Object) {
	if app, ok := obj.(*appv1alpha1.App); ok {
		if mark := viewedReleaseOf(ctx, app); mark != nil {
			app.Spec = *mark.spec.DeepCopy()
		}
	}
}
