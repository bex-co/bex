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
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Saved configuration has its own App-only queue. A Save-only notification must
// never dispatch runtime work, and Secret watches would require a new informer
// and broader access. Startup replay and serving-revision changes also compare
// the last served record; a candidate's snapshots are not proof it is live.
func (r *AppReconciler) setupSavedConfigurationStatus(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("app-config-status").
		For(&appv1alpha1.App{}, builder.WithPredicates(savedConfigurationPredicate{})).
		Complete(requeueConflicts(reconcile.Func(r.reconcileSavedConfigurationStatus)))
}

type savedConfigurationPredicate struct{ predicate.Funcs }

func (savedConfigurationPredicate) Update(e event.UpdateEvent) bool {
	old, oldOK := e.ObjectOld.(*appv1alpha1.App)
	next, nextOK := e.ObjectNew.(*appv1alpha1.App)
	if !oldOK || !nextOK {
		return false
	}
	if old.Generation != next.Generation || old.Status.ActiveRevision != next.Status.ActiveRevision ||
		old.Status.Phase != next.Status.Phase ||
		old.Status.ReleaseGeneration != next.Status.ReleaseGeneration ||
		old.Status.ConfigSnapshotGeneration != next.Status.ConfigSnapshotGeneration {
		return true
	}
	for _, key := range []string{appv1alpha1.AnnotationSavedConfigRevision,
		appv1alpha1.PendingEnvSecretAnnotation, appv1alpha1.PendingFilesSecretAnnotation,
		appv1alpha1.AnnotationCanceledReleaseGeneration, appv1alpha1.AnnotationSurvivingReleaseGeneration,
		// A staged env-group link or unlink is a saved change the next release
		// ships (w4/536).
		appv1alpha1.AnnotationPendingGroupLinks,
		// A deploy request stamps its release here, sometimes with no spec
		// change; it starts carrying the saved settings at once (w4/529).
		appv1alpha1.AnnotationReleaseGeneration} {
		if old.Annotations[key] != next.Annotations[key] {
			return true
		}
	}
	return false
}

func (r *AppReconciler) reconcileSavedConfigurationStatus(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	app := &appv1alpha1.App{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !app.DeletionTimestamp.IsZero() || !r.canonicalNamespace(app) || r.Mode != ModeKubernetes {
		return ctrl.Result{}, nil
	}
	// An env-group link or unlink staged on an Auto-Deploy-off service waits
	// for the owner's next deploy, which folds it in and drops the annotation
	// (w4/m239). Until then the service runs the old set, so it is a saved
	// change not yet live (w4/536); no release carries it while it is staged.
	staged := app.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != ""
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		different := staged || staticSaveWaits(app)
		if !different {
			// Its variables, secret files and group values are in Secrets, which
			// no settings fingerprint covers. A read that fails leaves what is
			// recorded.
			var err error
			if different, err = app.StaticValuesWait(staticReleaseEndedUnpublished(app), r.secretReader(ctx, app)); err != nil {
				return ctrl.Result{}, err
			}
		}
		return savedConfigurationRecheck(app, different),
			r.recordUndeployedChanges(ctx, app, different, false, undeployedChangesReason(nil, different, false))
	}
	different, imageOnly, served, compareErr := r.servingConfiguration(ctx, app)
	applying := false
	if different && compareErr == nil {
		applying, compareErr = r.inFlightCarriesSavedConfiguration(ctx, app)
	}
	if staged {
		different, imageOnly, applying = true, false, false
	}
	reason := undeployedChangesReason(servingSelection(ctx, app, served), different, imageOnly)
	// Behind an image override nothing saved waits, so the deploy in progress
	// applies nothing: another override runs its own image (w34-routine/648).
	applying = applying && reason != appv1alpha1.UndeployedReasonImageOverride
	if err := r.recordUndeployedChanges(ctx, app, different, applying, reason); err != nil {
		return ctrl.Result{}, err
	}
	return savedConfigurationRecheck(app, different), compareErr
}

// savedConfigurationRecheck compares app again in a minute when a Secret can
// move the answer. A failed save can restore projected Secrets without ever
// changing the App resourceVersion, and a value changed in a linked environment
// group writes no App at all. No workload work is queued.
func savedConfigurationRecheck(app *appv1alpha1.App, different bool) ctrl.Result {
	if len(releaseConfigSources(app)) > 0 || different || app.Annotations[appv1alpha1.AnnotationSavedConfigRevision] != "" {
		return ctrl.Result{RequeueAfter: time.Minute}
	}
	return ctrl.Result{}
}

// secretReader reads Secrets of app's namespace for what lego/types compares.
func (r *AppReconciler) secretReader(ctx context.Context, app *appv1alpha1.App) appv1alpha1.SecretReader {
	return func(name string) (map[string][]byte, error) {
		s := &corev1.Secret{}
		if err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, s); err != nil {
			return nil, client.IgnoreNotFound(err)
		}
		if s.Data == nil {
			s.Data = map[string][]byte{}
		}
		return s.Data, nil
	}
}

// staticSaveWaits reports a static site whose saved settings would publish a
// different release than its current one, saved without a deploy (a Render
// Update Service PATCH) after that release was requested: the publish
// directory or root directory saved during its first build, for one (w8/m460).
// A save that nets out to the release's own settings waits for nothing. bex-api
// stamps a rebuild on every root or publish directory save, so the settings are
// compared without the stamps (releaseSettingsFingerprint): a set-and-clear
// nets out too, as it does for a web service's record (w8/339). A release an
// older operator dispatched has no settings fingerprint and compares its whole
// identity. Only a release-v2 fingerprint can be compared. A release that
// restores a retained publication published none of the saved settings, so a
// save still waits after its request consumed the pending marker: a Restart
// keeps the served settings fingerprint (w32/049), and a Rollback carries the
// restored publication's, so saved settings that differ from the target's
// wait for the next deploy (w32/055).
//
// Before any release has published, a save is compared with the first release's
// settings from the moment that release no longer takes it up, and with those of
// the last one tried once that ended (App.UnservedRelease, w34-routine/660).
//
// A release that ended without publishing (its build or publication failed,
// or its deploy was canceled) served none of the settings it was dispatched
// with either, and its request consumed the marker too. Until the next deploy,
// the saved settings are compared with the publication still serving
// (status.servedSettingsFingerprint), as a web service's are with its serving
// release's record: a saved change that never went live still waits, and one
// reverted to the live settings waits for nothing (w32/053). A publication an
// older operator recorded has no served settings and keeps the comparison
// below.
//
// It compares the settings alone. The values a build reads, variables, secret
// files and environment groups', are App.StaticValuesWait's (w34-routine/662).
func staticSaveWaits(app *appv1alpha1.App) bool {
	if !releaseHasServed(app) {
		missed := app.UnservedRelease()
		if missed == 0 || !savedChangeHeld(app) {
			return false
		}
		// The status names the settings of the release adopted last. It has none
		// for one that was canceled before that, nor for one just requested over
		// a failed one, and the save landed after either.
		settings, adopted := app.Status.ReleaseSettingsFingerprint, app.Status.ReleaseGeneration
		return settings == "" || (adopted > 0 && missed > adopted) || savedSettingsDiffer(app.Spec, settings)
	}
	if served := app.Status.ServedSettingsFingerprint; served != "" && staticReleaseEndedUnpublished(app) {
		return savedSettingsDiffer(app.Spec, served)
	}
	if !sourceUpdatePending(app) && !restoredPublicationAdopted(app) {
		return false
	}
	if settings := app.Status.ReleaseSettingsFingerprint; settings != "" {
		return savedSettingsDiffer(app.Spec, settings)
	}
	fp := app.Status.ReleaseFingerprint
	return strings.HasPrefix(fp, releaseIdentityVersion+":") && desiredAppReleaseIdentity(app.Spec).release != fp
}

// savedSettingsDiffer reports whether spec's saved settings differ from a
// recorded settings fingerprint. Only a release-v2 fingerprint can be compared.
func savedSettingsDiffer(spec appv1alpha1.AppSpec, settings string) bool {
	return strings.HasPrefix(settings, releaseIdentityVersion+":") && releaseSettingsFingerprint(spec) != settings
}

// staticReleaseEndedUnpublished reports that the newest release a deploy
// requested ended without publishing, so the served site still serves the
// publication before it: its deploy was canceled, or the operator adopted it
// and its build or its publication failed. A newer deploy already requested is
// on its way, not ended, unless it was canceled and left the adopted one
// running (survivorInFlight). Only verdicts recorded for the adopted release
// count, so a failure an earlier release left behind never condemns a later one.
func staticReleaseEndedUnpublished(app *appv1alpha1.App) bool {
	if canceledReleaseIsLatest(app) {
		return true
	}
	release := app.Status.ReleaseGeneration
	if releaseUnadopted(app) && !latestRequestCanceled(app) || release <= successfulReleaseGeneration(app) {
		return false
	}
	if app.Status.Phase == appv1alpha1.PhaseFailed || terminalBuildFailureRecorded(app) {
		return true
	}
	c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout)
	return c != nil && c.Status == metav1.ConditionFalse && c.ObservedGeneration == release
}

// savedConfigurationStatus is the part of an App's status the app-config-status
// controller owns. It writes the fields together (recordUndeployedChanges), and
// a runtime status write retried over a newer App keeps all of them from that
// App (updateStatusRetrying, setNotReadyCondition). A retry that kept only the
// flag put back the reason read before a save: false with saved, or true with
// none (w32/057). A field the controller adds here is kept by both retries too.
type savedConfigurationStatus struct {
	different, applying bool
	reason              string
}

func savedConfigurationStatusOf(status *appv1alpha1.AppStatus) savedConfigurationStatus {
	return savedConfigurationStatus{status.UndeployedChanges, status.UndeployedChangesApplying, status.UndeployedChangesReason}
}

func (s savedConfigurationStatus) applyTo(status *appv1alpha1.AppStatus) {
	status.UndeployedChanges, status.UndeployedChangesApplying, status.UndeployedChangesReason = s.different, s.applying, s.reason
}

// recordUndeployedChanges writes the saved-configuration status when it moved.
// A concurrent save or serving-revision change invalidates the comparison, so
// only these fields are patched and a conflict retries the complete read.
func (r *AppReconciler) recordUndeployedChanges(ctx context.Context, app *appv1alpha1.App, different, applying bool, reason string) error {
	recorded := savedConfigurationStatus{different: different, applying: applying, reason: reason}
	if savedConfigurationStatusOf(&app.Status) == recorded {
		return nil
	}
	return r.patchAppStatus(ctx, app, recorded.applyTo)
}

// inFlightCarriesSavedConfiguration reports whether a release newer than the
// serving one is still rolling with the saved configuration (w4/m184). A
// Restart or rollback selects a recorded configuration, and a canceled release
// carries nothing; neither applies the saved changes. A normal release that has
// not dispatched yet has no record, but it snapshots the saved values when it
// does, so it carries them.
//
// A release the operator adopted runs what it was adopted with. A change
// written since moved metadata.generation past it: a save held for the next
// deploy, which it does not carry, or a rename, which leaves it carrying what
// it did (w34-routine/658).
func (r *AppReconciler) inFlightCarriesSavedConfiguration(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	pending := requestedReleaseGeneration(app)
	if stamped, ok := stampedReleaseGeneration(app); ok && stamped == app.Status.ReleaseGeneration {
		pending = stamped
	}
	if !releaseRequestedOrRolling(app, pending) || canceledReleaseIsLatest(app) ||
		pending <= successfulReleaseGeneration(app) || requestedReleaseFailed(app, pending) {
		return false, nil
	}
	// A release stamped before a save held for the next deploy runs the spec
	// it was requested with, not the save (w22/m787).
	if savedChangeHeld(app) && requestedReleaseView(app) != nil {
		return false, nil
	}
	if ref := app.ActiveReleaseConfig(); ref != nil && (ref.SourceGeneration > 0 || ref.PreserveGroupValues) {
		return false, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, pending)
	if apierrors.IsNotFound(err) {
		return !savedChangeHeld(app), nil
	}
	if err != nil {
		return false, err
	}
	differs, err := r.adoptedConfigurationDiffers(ctx, app, rec, pending)
	return !differs && err == nil, err
}

// adoptedConfigurationDiffers reports whether the saved configuration differs
// from the one the release at gen, whose record is rec, was adopted with: the
// settings outside the record's selected fields, as servingConfiguration
// compares them, or the values it selects.
func (r *AppReconciler) adoptedConfigurationDiffers(ctx context.Context, app *appv1alpha1.App, rec *runtimeConfigRecord, gen int64) (bool, error) {
	if rec.spec.SettingsFingerprint != "" && !recordedSettingsMatch(rec.spec, app.Spec) {
		return true, nil
	}
	runtime := rec.projectRuntimeApp(app)
	runtime.Status.ConfigSnapshotGeneration = gen
	return r.savedConfigurationDiffers(ctx, app, runtime)
}

// releaseRequestedOrRolling reports whether pending is a deploy that is on its
// way: rolling (Deploying a release other than the active one), or requested
// and not yet dispatched — still queued behind the operator, or building
// (w4/529). The deploy stamps its release generation at request time, so a
// stamp equal to pending is the request itself; a Save only stamps no
// release. The active release starting after a wake or a resume reads
// Deploying too, but applies nothing new (w4/m327).
func releaseRequestedOrRolling(app *appv1alpha1.App, pending int64) bool {
	if app.Status.Phase == appv1alpha1.PhaseDeploying && releaseRevision(app) != app.Status.ActiveRevision {
		return true
	}
	stamped, ok := stampedReleaseGeneration(app)
	return ok && stamped == pending && app.Status.Phase != appv1alpha1.PhaseFailed
}

// requestedReleaseFailed reports whether the pending release already ended in
// a failure — its rollout verdict, its pre-deploy step, its build verdict, or a
// failed step the prior release serves through — so it carries nothing live
// (w4/m184).
func requestedReleaseFailed(app *appv1alpha1.App, pending int64) bool {
	if app.Status.Phase == appv1alpha1.PhaseFailed {
		return true
	}
	// A build that failed over a PARKED release leaves no PriorReleaseServing
	// Ready: settlePriorRelease writes AutoHibernated or Suspended there, the
	// same reasons a plain sleeping service carries, so only the durable build
	// verdict tells the two apart (w21/041). The verdict is stamped with the
	// release generation that built, so an earlier release's failure never
	// condemns the deploy that follows it.
	if releaseGeneration(app) == pending && terminalBuildFailureRecorded(app) {
		return true
	}
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionRollout); c != nil &&
		c.Status == metav1.ConditionFalse && c.ObservedGeneration == pending {
		return true
	}
	if c := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady); c != nil &&
		c.Reason == reasonPriorReleaseServing {
		return true
	}
	pd := app.Status.PreDeploy
	return pd != nil && pd.Status == appv1alpha1.PreDeployFailed && pd.Generation == pending
}

// savedChangePending reports whether a saved configuration change is still
// waiting to serve, independent of what any runtime record proves.
func savedChangePending(app *appv1alpha1.App) bool {
	return app.Status.UndeployedChanges || app.Annotations[appv1alpha1.AnnotationSavedConfigRevision] != ""
}

// savedChangeHeld reports whether a saved change waits for the next deploy: one
// the pass holds (sourceUpdatePending), or one that missed the first release of
// a service (App.UnservedRelease). The pass does not hold that one while the
// release builds. It keeps the release on what it was adopted with instead
// (releaseInFlight).
func savedChangeHeld(app *appv1alpha1.App) bool {
	pending, _ := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationPendingSourceGeneration)
	stamped, _ := stampedReleaseGeneration(app)
	return sourceUpdatePending(app) || (pending > stamped && app.UnservedRelease() > 0)
}

// unservedConfigurationDiffers is servingConfiguration's answer for a service
// that has never served a release (w34-routine/660): whether a saved change
// missed the release being built, or the last one tried. The operator recorded
// that release as it adopted it. A change with no such record to compare still
// waits. Nothing does while the first release takes up what is saved, but for an
// environment save, which this cannot tell from one it missed.
func (r *AppReconciler) unservedConfigurationDiffers(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	missed := app.UnservedRelease()
	if missed == 0 {
		return app.Annotations[appv1alpha1.AnnotationSavedConfigRevision] != "", nil
	}
	if !savedChangeHeld(app) && !savedChangePending(app) {
		return false, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, missed)
	if err != nil {
		return true, client.IgnoreNotFound(err)
	}
	differs, err := r.adoptedConfigurationDiffers(ctx, app, rec, missed)
	return differs || err != nil, err
}

// servingConfiguration reports whether the serving release's configuration
// differs from the saved one, whether the container image is the ONLY
// difference (w4/414's image_override reason), and the serving release's
// record it compared, nil when it read none.
func (r *AppReconciler) servingConfiguration(ctx context.Context, app *appv1alpha1.App) (different, imageOnly bool, rec *runtimeConfigRecord, err error) {
	gen := successfulReleaseGeneration(app)
	if !releaseHasServed(app) {
		different, err = r.unservedConfigurationDiffers(ctx, app)
		return different, false, nil, err
	}
	if gen <= 0 {
		return savedChangePending(app), false, nil, nil
	}
	rec, err = r.readRuntimeConfigRecord(ctx, app, gen)
	if apierrors.IsNotFound(err) {
		// A legacy/missing record cannot prove equality. Do not snapshot today's
		// mutable values and mislabel them as the values the old release consumed.
		return savedChangePending(app) || canceledOverServed(app) || app.ActiveReleaseConfig() != nil, false, nil, nil
	}
	if err != nil {
		return true, false, nil, err
	}
	if app.Status.ConfigSnapshotGeneration == 0 && len(releaseConfigSources(app)) > 0 {
		return savedChangePending(app), false, rec, nil
	}
	runtime := rec.projectRuntimeApp(app)
	runtime.Status.ConfigSnapshotGeneration = gen
	var compareErr error
	different, compareErr = r.savedConfigurationDiffers(ctx, app, runtime)
	if compareErr != nil {
		return true, false, rec, compareErr // unavailable evidence is never evidence of equality
	}
	savedDiffers := different
	imageDiffers := false
	if app.Spec.Repo == "" {
		for _, container := range rec.template.Spec.Containers {
			if container.Name == appContainerName && !servesSavedImage(app, container.Image, rec.spec.ImageSource) {
				imageDiffers = true
				different = true
			}
		}
	}
	// Settings outside the record's selected fields — plan, build settings,
	// and the port, shutdown delay and pre-deploy command a record written
	// before w4/m433 lacks — differ when the served record's settings
	// fingerprint does not name the saved ones: a cancel retains them, and a
	// Render Update Service PATCH saves them without deploying (w8/m135). A
	// cancel of an identical redeploy leaves nothing pending (w4/m165). A
	// record without a fingerprint cannot prove equality after a cancel, and
	// otherwise predates both and keeps today's answer. Behind an image
	// override they count too: a plan saved over one waits, and the image is not
	// the only difference (w34-routine/658).
	settingsDiffer := false
	if !savedDiffers && (rec.spec.SettingsFingerprint != "" || (!imageDiffers && canceledOverServed(app))) {
		settingsDiffer = !recordedSettingsMatch(rec.spec, app.Spec)
		different = different || settingsDiffer
	}
	// A service linked to a build source takes no image override: bex-api
	// refuses one, so an image that differs is a saved link waiting to deploy.
	imageOnly = different && imageDiffers && !savedDiffers && !settingsDiffer && app.Spec.BuildSource == nil
	return different, imageOnly, rec, nil
}

// savedImage is the image a service that builds nothing itself saved: its own,
// or the build its build source link selects (ADR097).
func savedImage(app *appv1alpha1.App) string {
	if link := app.Spec.BuildSource; link != nil {
		return link.Image
	}
	return app.Spec.Image
}

// servesSavedImage reports whether a served container image is the saved one.
// An image-port service runs the digest its saved tag resolved to (w4/m243),
// which counts as the saved image when the serving network records that
// digest as resolved from the saved tag (w4/m243 t014), however either is
// spelled (sameExternalImage). An override resolves from another reference and
// still differs. A tag the registry re-points is not a saved change: Render
// re-pulls a tag on each deploy.
func servesSavedImage(app *appv1alpha1.App, served, recordedSource string) bool {
	saved := savedImage(app)
	if sameExternalImage(served, saved) {
		return true
	}
	// A Git build source's build runs as a copy under the same digest in the
	// linked service's own repository (verifiedLinkedImage, w34-routine/596).
	if digest := imageDigestFromRef(saved); app.Spec.BuildSource != nil && digest != "" && digest == imageDigestFromRef(served) {
		return true
	}
	// A rollback or Restart serves a release's digest as written; its record
	// keeps the tag that digest was resolved from (w4/531).
	if recordedSource != "" && sameExternalImage(recordedSource, saved) {
		return true
	}
	if verified := app.Status.VerifiedImage; verified != nil && verified.Image == served && sameExternalImage(verified.Source, saved) {
		return true
	}
	if !app.Spec.HasImagePorts() {
		return false
	}
	// The candidate network counts too: a first release is recorded as the
	// active revision once its pods are Ready (w4/405), a few seconds before
	// the serving network is promoted, and the served digest was already
	// resolved from exactly the saved tag. Without it a new service reported
	// "saved changes aren't live yet" for that window (w4/456).
	for _, network := range []*appv1alpha1.ImageNetworkStatus{app.Status.ServingNetwork, app.Status.ImageNetwork} {
		if network != nil && network.Image == served && sameExternalImage(network.Source, saved) {
			return true
		}
	}
	return false
}

// undeployedChangesReason names why the serving release differs from the
// saved configuration (w4/414), from that release's selection (servingSelection),
// which a static site has none of: it only ever reads saved.
// A historical selection (rollback or restart, SourceGeneration set) keeps
// today's meaning; a trigger image override (SourceGeneration 0 with an Image)
// whose image is the only difference is its own reason, because the saved
// image never changed — a standard deploy returning to it is a fact to state,
// not a correction to urge. Anything else is a saved change.
func undeployedChangesReason(serving *appv1alpha1.ReleaseConfigReference, different, imageOnly bool) string {
	if !different {
		return ""
	}
	if serving != nil && serving.Image != "" {
		if serving.SourceGeneration > 0 {
			return appv1alpha1.UndeployedReasonHistoricalRelease
		}
		if imageOnly {
			return appv1alpha1.UndeployedReasonImageOverride
		}
	}
	return appv1alpha1.UndeployedReasonSaved
}

// servingSelection is the selection of the release that serves, whose record
// is served, nil when it runs what its spec names: the selection of the release
// requested last while that one serves, or before any has, and otherwise the
// one the serving release was adopted with, in its record's adopted spec. A
// rollback, Restart or image deploy that was canceled, failed or still rolls
// out leaves its selection on the App, and so does a standard deploy's over
// the selection it ends, and neither says what runs (w6/m1170, as
// w34-routine/648's servingImage). A serving record that is missing or
// predates its adopted spec keeps the requested selection, as before.
func servingSelection(ctx context.Context, app *appv1alpha1.App, served *runtimeConfigRecord) *appv1alpha1.ReleaseConfigReference {
	requested := app.ActiveReleaseConfig()
	gen := successfulReleaseGeneration(app)
	stamped, _ := stampedReleaseGeneration(app)
	if served == nil || len(served.storedAdopted) == 0 || stamped <= gen || (requested != nil && requested.Generation == gen) {
		return requested
	}
	var adopted appv1alpha1.AppSpec
	if err := json.Unmarshal(served.storedAdopted, &adopted); err != nil {
		logf.FromContext(ctx).Error(err, "decode the serving release's adopted spec; reading the requested selection", "app", app.Name, "generation", gen)
		return requested
	}
	if ref := adopted.ReleaseConfig; ref != nil && ref.Generation == gen {
		return ref
	}
	return nil
}

// retainReleaseSources freezes Secret source membership to the release's
// recorded sources: a newly staged first source never enters the current
// release during an unrelated health/scale/restart or deploy reconciliation,
// and a viewed release whose pre-adoption pending annotation was later cleared
// by a newer release keeps its adopted sources. Operational settings still
// converge normally.
func (r *AppReconciler) retainReleaseSources(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, error) {
	hasPending := app.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" || app.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != ""
	if !hasPending && !viewedRelease(ctx, app) {
		return app, nil
	}
	if r.Client == nil {
		return app, nil
	}
	gen := app.Status.ReleaseGeneration
	rec, err := r.readRuntimeConfigRecord(ctx, app, gen)
	if apierrors.IsNotFound(err) {
		if !hasPending {
			return app, nil
		}
		rec, err = r.liveConfigurationRecord(ctx, app, gen)
	}
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return app, nil // the new release has not projected its inputs yet
	}
	runtime := app.DeepCopy()
	rec.applySources(runtime)
	return runtime, nil
}

// Missing release records may recover source NAMES from the owned live template,
// never historical values from mutable Secrets. This keeps lazy migration from
// rolling a legacy service, including a previously consumed pending reference.
func (r *AppReconciler) liveConfigurationRecord(ctx context.Context, app *appv1alpha1.App, gen int64) (*runtimeConfigRecord, error) {
	var template corev1.PodTemplateSpec
	var workload client.Object
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		// New cron releases persist their record before writing the template.
		if !releaseHasServed(app) || gen != successfulReleaseGeneration(app) {
			return nil, nil
		}
		cj := &batchv1.CronJob{}
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, cj); err != nil {
			return nil, err
		}
		template, workload = cj.Spec.JobTemplate.Spec.Template, cj
	} else {
		dep := &appsv1.Deployment{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), dep); err != nil {
			if apierrors.IsNotFound(err) && (!releaseHasServed(app) || gen != successfulReleaseGeneration(app)) {
				return nil, nil
			}
			return nil, err
		}
		template, workload = dep.Spec.Template, dep
	}
	if !metav1.IsControlledBy(workload, app) {
		return nil, fmt.Errorf("serving configuration has no owned workload")
	}
	if app.Spec.Type != appv1alpha1.TypeCronJob && template.Labels[labelRevision] != releaseRevision(app) {
		if gen != successfulReleaseGeneration(app) {
			return nil, nil // prior template, before the new release is applied
		}
		if template.Labels[labelRevision] != "" {
			return nil, fmt.Errorf("serving configuration record is missing and workload belongs to another release")
		}
	}
	rec := &runtimeConfigRecord{template: template}
	rec.specFromTemplate(app, gen)
	return rec, nil
}
