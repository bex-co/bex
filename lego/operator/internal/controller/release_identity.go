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
	"fmt"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The AppSpec deploy-semantics policy — which fields are artifact identity,
// which are release identity, and which are purely operational — lives in the
// CRD contract module (appv1alpha1.AppSpecIdentityClasses) so bex-api gates its
// deploy-history writes on the same table this fingerprint is built from
// (w6/m51). These aliases keep the operator's own spelling.
const (
	identityArtifact = appv1alpha1.IdentityArtifact
	identityRelease  = appv1alpha1.IdentityRelease
)

var appSpecIdentityClasses = appv1alpha1.AppSpecIdentityClasses

type appReleaseIdentity struct {
	artifact string
	release  string
}

// The fingerprints themselves live in the contract module too
// (release_fingerprint.go), since bex-api compares them as well.
const (
	releaseIdentityVersion       = appv1alpha1.ReleaseIdentityVersion
	legacyReleaseIdentityVersion = appv1alpha1.LegacyReleaseIdentityVersion
	buildSettingsIdentityVersion = appv1alpha1.BuildSettingsIdentityVersion
)

var (
	legacyReleaseFingerprint    = appv1alpha1.LegacyReleaseFingerprint
	commandReleaseFingerprint   = appv1alpha1.CommandReleaseFingerprint
	cacheProfileFingerprint     = appv1alpha1.CacheProfileFingerprint
	releaseSettingsFingerprint  = appv1alpha1.ReleaseSettingsFingerprint
	buildSettingsFingerprint    = appv1alpha1.BuildSettingsFingerprint
	selectedSettingsFingerprint = appv1alpha1.SelectedSettingsFingerprint
	recordedSettingsMatch       = appv1alpha1.RecordedSettingsMatch
)

func desiredAppReleaseIdentity(spec appv1alpha1.AppSpec) appReleaseIdentity {
	return releaseIdentityWith(spec, releaseIdentityVersion, "")
}

func releaseIdentityWith(spec appv1alpha1.AppSpec, version, cacheProfile string) appReleaseIdentity {
	artifact, release := appv1alpha1.ReleaseIdentityWith(spec, version, cacheProfile)
	return appReleaseIdentity{artifact: artifact, release: release}
}

// adoptOlderReleaseIdentity rebases a status fingerprint an older operator
// computed onto today's, in memory: a release-v1 one
// (adoptLegacyReleaseIdentity), then one with the edge-cache profile in it
// (adoptCacheProfileReleaseIdentity).
func (r *AppReconciler) adoptOlderReleaseIdentity(ctx context.Context, app *appv1alpha1.App) error {
	if err := r.adoptLegacyReleaseIdentity(ctx, app); err != nil {
		return err
	}
	if err := r.adoptCacheProfileReleaseIdentity(ctx, app); err != nil {
		return err
	}
	return r.adoptCronCommandReleaseIdentity(ctx, app)
}

// adoptCronCommandReleaseIdentity rebases a status fingerprint an operator
// before w10/m866 computed for a native cron with its command in it
// (commandReleaseFingerprint) onto today's, in memory like
// adoptCacheProfileReleaseIdentity, so the operator release that makes the
// command operational opens no release and snapshots no saved-only value for
// a cron that has one. The fingerprint is matched against the saved spec, and
// else against the spec its release was adopted with, which covers a
// release-relevant save still waiting for a deploy (pendingReleaseView) or a
// release held through its build; that record is read once per fingerprint.
// Anything that matches neither is left to normal classification.
func (r *AppReconciler) adoptCronCommandReleaseIdentity(ctx context.Context, app *appv1alpha1.App) error {
	fp := app.Status.ReleaseFingerprint
	if !appv1alpha1.CronCommandOperational(app.Spec) || !strings.HasPrefix(fp, releaseIdentityVersion+":") {
		return nil
	}
	desired := desiredAppReleaseIdentity(app.Spec).release
	if fp == desired {
		return nil
	}
	if app.Spec.Command != "" && fp == commandReleaseFingerprint(app.Spec, "") {
		app.Status.ReleaseFingerprint = desired
		return nil
	}
	if app.Status.ReleaseGeneration <= 0 {
		return nil
	}
	if checked, ok := r.cronCommandRecordChecked.Load(app.UID); ok && checked == fp {
		return nil
	}
	adopted, err := r.adoptedReleaseSpec(ctx, app, app.Status.ReleaseGeneration)
	if err != nil {
		return err
	}
	if adopted != nil && adopted.Command != "" && appv1alpha1.CronCommandOperational(*adopted) &&
		fp == commandReleaseFingerprint(*adopted, "") {
		app.Status.ReleaseFingerprint = desiredAppReleaseIdentity(*adopted).release
	}
	r.cronCommandRecordChecked.Store(app.UID, app.Status.ReleaseFingerprint)
	return nil
}

// adoptCacheProfileReleaseIdentity rebases a status fingerprint an operator
// before w3/m486 computed with the edge-cache profile in it
// (cacheProfileFingerprint) onto today's, in memory like
// adoptLegacyReleaseIdentity, so the operator release that drops the profile
// from the fingerprint opens no release and rolls no caching service. The
// fingerprint is matched against the saved spec, which covers a profile saved
// since, and else against the spec its release was adopted with, which covers
// a release-relevant save still waiting for a deploy (pendingReleaseView) or a
// release held through its rollout. Only a saved caching profile can have had
// one in its release, short of a profile save held with another change, so
// only such an App reads the record, and once per fingerprint. Anything that
// matches neither is left to normal classification.
func (r *AppReconciler) adoptCacheProfileReleaseIdentity(ctx context.Context, app *appv1alpha1.App) error {
	fp := app.Status.ReleaseFingerprint
	desired := desiredAppReleaseIdentity(app.Spec).release
	if !strings.HasPrefix(fp, releaseIdentityVersion+":") || fp == desired {
		return nil
	}
	if cacheProfileFingerprint(fp, app.Spec) {
		app.Status.ReleaseFingerprint = desired
		return nil
	}
	if app.Spec.CacheProfile == "" || app.Status.ReleaseGeneration <= 0 {
		return nil
	}
	if checked, ok := r.cacheProfileRecordChecked.Load(app.UID); ok && checked == fp {
		return nil
	}
	adopted, err := r.adoptedReleaseSpec(ctx, app, app.Status.ReleaseGeneration)
	if err != nil {
		return err
	}
	if adopted != nil && cacheProfileFingerprint(fp, *adopted) {
		app.Status.ReleaseFingerprint = desiredAppReleaseIdentity(*adopted).release
	}
	r.cacheProfileRecordChecked.Store(app.UID, app.Status.ReleaseFingerprint)
	return nil
}

// adoptLegacyReleaseIdentity rebases a release-v1 status fingerprint onto
// release-v2 in memory, before prepareAppReleaseDecision classifies the spec,
// whenever the release that fingerprint names is the one spec still describes.
// That keeps an operator upgrade from rolling the fleet: adopted Apps keep
// their pods, release generation, revision and deploy history.
//
// A v1 fingerprint equal to spec's legacy fingerprint proves every input
// identical except the empty/"/" fold, so any other path adopts outright. For
// an empty or "/" path the fold is resolved by evidence, never assumed:
//
//   - a backend release stamp newer than the release generation is a release
//     the backend opened (SpecRollsRelease already told TCP from "/") that v1
//     could not see — the owed TCP <-> HTTP-root switch. It is not adopted, so
//     it advances to that stamped generation and closes its own row;
//   - an active rollback selector runs its recorded path, and any later path
//     edit restamps past it, so the saved path is the one fingerprinted;
//   - otherwise the path the release generation actually applied — its release
//     record, else the owned Deployment's probe at that revision — must equal
//     spec's. A different applied mode (a direct CR edit) is a real change.
//
// With no applied template at all (a static site, or a release still building)
// nothing served under that generation can differ from spec, and the backend
// owes nothing newer, so the generation is kept. A non-v1 fingerprint, any
// other changed input, and a canceled latest release (whose branch never reads
// the fingerprint) are left to normal classification.
func (r *AppReconciler) adoptLegacyReleaseIdentity(ctx context.Context, app *appv1alpha1.App) error {
	fp := app.Status.ReleaseFingerprint
	if !strings.HasPrefix(fp, legacyReleaseIdentityVersion+":") || canceledReleaseIsLatest(app) ||
		fp != legacyReleaseFingerprint(app.Spec) {
		return nil
	}
	if path := app.Spec.HealthCheckPath; path == "" || path == "/" {
		if releaseUnadopted(app) {
			return nil
		}
		if app.ActiveReleaseConfig() == nil {
			applied, err := r.appliedHealthCheckPath(ctx, app)
			if err != nil {
				return err
			}
			if applied != nil && *applied != path {
				return nil
			}
		}
	}
	app.Status.ReleaseFingerprint = desiredAppReleaseIdentity(app.Spec).release
	return nil
}

// appliedHealthCheckPath is the health path the current release generation
// was applied with: its release record's (rewritten on every apply), else the
// owned Deployment template's probe when that template is this revision's.
// nil means no template was applied under this generation. Unlike
// liveConfigurationRecord it never errors on an unowned or foreign-revision
// workload: missing evidence must defer to classification, not stall reconcile.
func (r *AppReconciler) appliedHealthCheckPath(ctx context.Context, app *appv1alpha1.App) (*string, error) {
	gen := app.Status.ReleaseGeneration
	if gen <= 0 {
		return nil, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, gen)
	if err == nil {
		return rec.spec.HealthCheckPath, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, err
	}
	dep := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKeyFromObject(app), dep); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if !metav1.IsControlledBy(dep, app) || dep.Spec.Template.Labels[labelRevision] != releaseRevision(app) {
		return nil, nil
	}
	for _, c := range dep.Spec.Template.Spec.Containers {
		if c.Name == appContainerName {
			return probedHealthCheckPath(c), nil
		}
	}
	return nil, nil
}

type appReleaseDecision struct {
	desired         appReleaseIdentity
	artifactChanged bool
	releaseChanged  bool
	canceled        bool
	// abandoned is the release in flight that a canceled decision settled
	// below when it is not the canceled release itself, or 0.
	abandoned     int64
	sourcePending bool
	// pinned keeps the release in flight on its own identity; with a view
	// (heldReleaseView) the rest of the pass runs on it.
	pinned bool
	// requested is the view of a release adopted on the spec it was requested
	// with (adoptRequestedRelease); the rest of the pass runs on it.
	requested *appv1alpha1.AppSpec
}

// releaseInFlight reports whether a source, saved-image or selected release is
// still on its way to serving (ADR060 §D1a, Render's Wait overlap policy): it
// builds, or runs its pre-deploy step and rollout without having served yet.
// While true, prepareAppReleaseDecision pins the release identity so a newer
// trigger cannot abandon it, and its rollout is recorded in
// status.activeRevision before the newer release counts (w8/m119; a prebuilt
// image since w4/635; a Rollback, Restart or image override since w4/661; a
// no-build static site's publish since w8/392). A release that settles failed,
// parks asleep, or whose own deploy is canceled leaves this state; one a newer
// trigger reaches before it was adopted never entered it. A release its App's
// suspension ended (endedBySuspend) never pins, and neither does a selected one
// judged on a spec that no longer carries its selection: only its adopted view
// (heldReleaseView) can render it.
func releaseInFlight(app *appv1alpha1.App) bool {
	// Render's Override policy (w4/653): the newest release replaces the one
	// in flight at once, so nothing is held.
	if app.Labels[appv1alpha1.LabelOverlappingDeployPolicy] == appv1alpha1.OverlappingDeployPolicyOverride {
		return false
	}
	if selected := app.Status.SelectedReleaseGeneration; !pinnableRelease(app) || (selected != 0 && selected == app.Status.ReleaseGeneration && !selectedRelease(app)) {
		return false
	}
	if canceled, ok := canceledReleaseGeneration(app); ok && canceled == app.Status.ReleaseGeneration {
		return false
	}
	switch app.Status.Phase {
	case appv1alpha1.PhaseBuilding:
		return true
	case appv1alpha1.PhaseDeploying:
		return app.Status.ReleaseGeneration > successfulReleaseGeneration(app)
	}
	return false
}

// heldRelease reports a release the latest-pending slot (releaseInFlight) or a
// cancel's survivor (survivorInFlight) holds through its rollout after the saved
// spec moved on to another release. It must keep rendering and recording its
// own settings, captured when it was adopted (recordAdoptedRelease), not the
// newer saved ones (w8/m120). A pass on the release's view (w8/m121) already
// renders them, so this is the fallback for a held release without one: adopted
// before its spec was recorded, or with a disk remounted since.
func heldRelease(app *appv1alpha1.App) bool {
	if app.Status.ReleaseFingerprint == "" || (!releaseInFlight(app) && !survivorInFlight(app)) {
		return false
	}
	return app.Status.ReleaseFingerprint != desiredAppReleaseIdentity(app.Spec).release
}

// releaseSourceFixed reports that the release in flight no longer reads the
// saved source: its build has started (the Job checked out its own source) or
// its artifact is built and it is rolling out.
func releaseSourceFixed(app *appv1alpha1.App) bool {
	if app.Status.Phase == appv1alpha1.PhaseDeploying {
		return true
	}
	run := app.Status.BuildRun
	return run != nil && run.Generation == app.Status.ReleaseGeneration && run.StartedAt != ""
}

// endedBySuspend reports that the App's suspension ended its release: any
// release of a suspended App but the one its Resume opened, which builds and
// rolls out like any deploy's while the App still reads suspended (w5/m773). A
// release that was in flight at the suspend stays ended while the Resume's is
// requested: the Resume's replaces it (w37/m977).
func endedBySuspend(app *appv1alpha1.App) bool {
	resume, resuming := app.ResumeRollingRelease()
	return app.Spec.Suspended && (!resuming || app.Status.ReleaseGeneration != resume)
}

// pinnableRelease reports whether the App's release is one a pin can carry
// through: a source build, a saved prebuilt image, a build-source-linked
// release, or a selected release, whose build and runtime come from its
// adopted spec and the pinned fingerprints alone.
func pinnableRelease(app *appv1alpha1.App) bool {
	return pinnableSourceRelease(app) || savedImageRelease(app) || buildSourceRelease(app) || selectedRelease(app)
}

// selectedRelease reports that the App's adopted release is the one its
// spec.releaseConfig selects (a Rollback, a Restart, an image override, an
// environment save reusing the served build, or a static site's retained
// publication restore): its image, publication prefix and settings come from
// that selection, which the adopted view keeps once a newer deploy clears it
// from the saved spec (w4/661, w32/101). A suspended release has no rollout
// to hold.
func selectedRelease(app *appv1alpha1.App) bool {
	ref := app.ActiveReleaseConfig()
	return ref != nil && ref.Generation == app.Status.ReleaseGeneration && !endedBySuspend(app)
}

// pinnableSourceRelease reports whether the App's release is a source build a
// pin can carry through. A no-build static site's publish is one too: its
// publish Job clones the commit and publishes the directory of the release's
// adopted view, so a newer deploy waits for it as for a build (w8/392).
func pinnableSourceRelease(app *appv1alpha1.App) bool {
	return app.ActiveReleaseConfig() == nil && app.Spec.Repo != "" && app.Spec.Image == "" && !endedBySuspend(app)
}

// pinnedReleaseDecision keeps the release in flight on its own identity, with
// its artifact still to resolve when it has not built yet.
func pinnedReleaseDecision(app *appv1alpha1.App) appReleaseDecision {
	pinned := appReleaseIdentity{
		artifact: app.Status.ReleaseArtifactFingerprint,
		release:  app.Status.ReleaseFingerprint,
	}
	return appReleaseDecision{desired: pinned, artifactChanged: app.Status.ArtifactFingerprint != pinned.artifact, pinned: true}
}

// prepareAppReleaseDecision mutates only operator-owned status. Missing or
// changed fingerprints always request normal artifact/release reconciliation;
// every retained App has been normalized to the canonical status shape.
//
// view is the release in flight's adopted view (heldReleaseView), or nil. Its
// pinnability is judged on what it was adopted with, so a later switch of the
// saved source to a prebuilt image still lets a repo-backed release finish.
func prepareAppReleaseDecision(app *appv1alpha1.App, view *appv1alpha1.AppSpec) appReleaseDecision {
	// held judges only the release in flight's own spec; status and annotations
	// are app's.
	held := app
	if view != nil {
		viewed := *app
		viewed.Spec = *view
		held = &viewed
	}
	if survivorInFlight(held) {
		app.Status.PendingReleaseGeneration = 0
		// A saved-image or build-source survivor still rolling out keeps its pin
		// (w4/635, w36/m834); one the canceled request replaced before it was
		// adopted rolls again.
		if (savedImageRelease(held) || buildSourceRelease(held)) && !releaseInFlight(held) {
			return redispatchSurvivor(app)
		}
		return pinnedReleaseDecision(app)
	}
	if latestRequestCanceled(app) {
		// Cancel deletes the deterministic build artifact, but reconciliation is
		// level-triggered. Keep the last successful generation active so this
		// pass cannot recreate the canceled build or falsely promote its release.
		inFlight := app.Status.ReleaseGeneration
		app.Status.ReleaseGeneration = successfulReleaseGeneration(app)
		app.Status.PendingReleaseGeneration = 0
		decision := appReleaseDecision{canceled: true}
		if canceled, _ := canceledReleaseGeneration(app); inFlight > app.Status.ReleaseGeneration && inFlight != canceled {
			decision.abandoned = inFlight
		}
		return decision
	}
	if sourceUpdatePending(app) {
		// A release stamped before the save, which the operator had not
		// adopted when the save landed, runs on the spec it was requested
		// with, which bex-api recorded with the save (w22/m787).
		requested := requestedReleaseView(app)
		// A release in flight keeps building and rolling its own source; the
		// saved source waits for a deploy behind it (w8/124). It reads that
		// source from its adopted view (w8/m121), or, adopted before views were
		// recorded, only once it is fixed — its build has started, or its
		// artifact is built — since an undispatched build would read the saved
		// source.
		if releaseInFlight(held) && (view != nil || releaseSourceFixed(app)) {
			if requested != nil {
				// The requested release waits in the latest-pending slot, owed
				// once the release in flight settles: a settle pass writes
				// only status, which wakes no reconcile on its own.
				owePendingRelease(app)
			}
			return pinnedReleaseDecision(app)
		}
		if requested != nil {
			return adoptRequestedRelease(app, *requested)
		}
		// The release settled. A newer generation the pending slot coalesced
		// while it ran is the save itself, which only a deploy consumes, so it
		// is owed nothing: left there it requeued the settled release every
		// second until the next deploy (w8/m460). A release stamped before the
		// save with no record of its spec, written before w22/m787, is held
		// with the save until the next deploy.
		app.Status.PendingReleaseGeneration = 0
		pinned := appReleaseIdentity{
			artifact: app.Status.ArtifactFingerprint,
			release:  app.Status.ReleaseFingerprint,
		}
		return appReleaseDecision{desired: pinned, sourcePending: true}
	}
	desired := desiredAppReleaseIdentity(app.Spec)

	// ADR060 §D1a run-to-completion + latest-pending slot: while a source release
	// is in flight and the spec has since moved to a newer release, do NOT
	// advance. Pin the release identity to it so releaseBuildRevision stays on its
	// revision (EnsureBuild observes it, never starts a second Job), so the
	// completing build records its artifact under its OWN fingerprint — not the
	// coalesced newer spec's, which would make the next generation falsely reuse
	// this image — and so its rollout is recorded served. The newer spec is the
	// implicit pending slot, picked up on the next reconcile once this release
	// serves or settles (releaseInFlight). This replaces ADR034's
	// cancel-the-running-build newest-wins, which livelocked under sustained
	// pushes.
	if app.Status.ReleaseFingerprint != desired.release && releaseInFlight(held) {
		owePendingRelease(app)
		return pinnedReleaseDecision(app)
	}
	return adoptRelease(app, desired)
}

// owePendingRelease coalesces the requested release into the latest-pending
// slot behind the release in flight (ADR060 §D1a).
func owePendingRelease(app *appv1alpha1.App) {
	if pending := requestedReleaseGeneration(app); pending > app.Status.PendingReleaseGeneration {
		// A genuinely newer generation coalesced into the pending slot. Meter it
		// once per new pending generation — the tripwire that separates a
		// supersede (expected) from a user Cancel (canceled) in the SLIs.
		recordBuildOutcome(buildOutcomeSuperseded)
		app.Status.PendingReleaseGeneration = pending
	}
}

// requestedReleaseView is the release bex-api stamped and the operator has not
// adopted, viewed through the spec bex-api recorded it was requested with
// (AnnotationRequestedRelease, w22/m787) and the saved spec's operational
// fields, as releaseView keeps them. It is nil when the record names another
// release or does not parse, and on a suspended service, which deploys
// nothing but the release its Resume opened (parkedBySuspend).
func requestedReleaseView(app *appv1alpha1.App) *appv1alpha1.AppSpec {
	if !releaseUnadopted(app) || parkedBySuspend(app) {
		return nil
	}
	rec, err := appv1alpha1.RequestedReleaseOf(app)
	if stamped, _ := stampedReleaseGeneration(app); err != nil || rec == nil || rec.Generation != stamped {
		return nil
	}
	view := releaseView(app.Spec, rec.Spec)
	return &view
}

// adoptRequestedRelease adopts the release requestedReleaseView names, as
// adoptRelease adopts the saved spec's, on the spec it was requested
// with: a save held for the next deploy landed before the operator adopted it
// (w22/m787). The pass then runs on that view (decision.requested), so the
// release builds, records and runs its own settings, and from the next pass
// the adopted view carries it as any release in flight (w8/m121) while the
// save keeps waiting.
func adoptRequestedRelease(app *appv1alpha1.App, view appv1alpha1.AppSpec) appReleaseDecision {
	decision := onSpec(app, view, func(viewed *appv1alpha1.App) appReleaseDecision {
		return adoptRelease(viewed, desiredAppReleaseIdentity(view))
	})
	decision.requested = &view
	return decision
}

// onSpec runs f on app with spec in place of its saved spec, and keeps the
// status f writes: a decision on a view mutates only operator-owned status,
// never the saved spec.
func onSpec[T any](app *appv1alpha1.App, spec appv1alpha1.AppSpec, f func(*appv1alpha1.App) T) T {
	viewed := *app
	viewed.Spec = spec
	out := f(&viewed)
	app.Status = viewed.Status
	return out
}

// adoptRelease adopts the release app's spec requests, whose identity is
// desired, when it is not the current one.
func adoptRelease(app *appv1alpha1.App, desired appReleaseIdentity) appReleaseDecision {
	app.Status.PendingReleaseGeneration = 0

	artifactChanged := app.Status.ArtifactFingerprint != desired.artifact
	releaseChanged := app.Status.ReleaseFingerprint != desired.release
	if releaseChanged {
		app.Status.ReleaseFingerprint = desired.release
		// Pin the artifact fingerprint of the release being dispatched, so a push
		// that coalesces mid-build (above) can label the running build's resolved
		// artifact correctly (ADR060 §D1a).
		app.Status.ReleaseArtifactFingerprint = desired.artifact
		// And its saved settings, which a static site's saved-change status
		// compares a later save with (staticSaveWaits). A static Restart
		// re-serves the served publication, so it carries the served settings:
		// a save it did not deploy still waits (w32/049), and so does one a
		// failed release dispatched before it (w32/053). A static Rollback
		// carries the restored publication's, which decideRelease then reads
		// from its record (carryRestoredPublicationSettings, w32/055).
		if !restoresServedPublication(app) {
			app.Status.ReleaseSettingsFingerprint = releaseSettingsFingerprint(app.Spec)
		} else if served := app.Status.ServedSettingsFingerprint; served != "" {
			app.Status.ReleaseSettingsFingerprint = served
		}
		app.Status.ReleaseGeneration = requestedReleaseGeneration(app)
		if app.ActiveReleaseConfig() != nil {
			app.Status.SelectedReleaseGeneration = app.Status.ReleaseGeneration
		}
	}
	if app.Status.ReleaseGeneration == 0 {
		app.Status.ReleaseGeneration = app.Generation
	}
	return appReleaseDecision{
		desired:         desired,
		artifactChanged: artifactChanged,
		releaseChanged:  releaseChanged,
	}
}

// releaseHasServed reports whether any release has actually served. markRunning
// is the only writer of ActiveRevision and writes it only once a release serves,
// so status.image alone is not proof: a first release that crash-loops stamps
// the image before the readiness gate and never serves. The failure, cancel,
// rollout and pre-deploy paths all decide "there is a prior release to keep"
// from this (w1/m160, from w1/101).
func releaseHasServed(app *appv1alpha1.App) bool {
	return app.Status.ActiveRevision != ""
}

func canceledReleaseGeneration(app *appv1alpha1.App) (int64, bool) {
	return appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationCanceledReleaseGeneration)
}

// canceledReleaseIsLatest reports that the newest release requested is the one
// the backend canceled. The backend's own release stamp naming it is enough
// while no later release has been adopted: a suspend that ended a rollout
// (w5/m114) has already bumped metadata.generation past the release by the
// time the stamp lands, and requestedReleaseGeneration — which falls back to
// metadata.generation once the release is adopted — would read that
// operational write as a newer release and roll the canceled one. A newer
// deploy restamps the release generation, and a release adopted past the
// marker through a write that does not restamp it (a direct CR edit) is newer
// too: neither is canceled.
//
// While the release a cancel left running is still in flight
// (survivorInFlight), the cancel is not settling yet and this is false.
func canceledReleaseIsLatest(app *appv1alpha1.App) bool {
	return latestRequestCanceled(app) && !survivorInFlight(app)
}

func latestRequestCanceled(app *appv1alpha1.App) bool {
	generation, ok := canceledReleaseGeneration(app)
	if !ok {
		return false
	}
	stamped, ok := stampedReleaseGeneration(app)
	return (ok && generation == stamped && app.Status.ReleaseGeneration <= generation) ||
		generation == requestedReleaseGeneration(app)
}

// survivorInFlight reports that the canceled latest release was only the
// pending slot behind an older release still in flight, the one bex-api named
// when it stamped the cancel (w8/m117). A cancel ends one deploy, so that
// release runs to completion — on its pinned identity (ADR060 §D1a), or, a
// saved image replaced before it was adopted, rolled again (below) — or
// stays settled as a failed generation; once it serves, the cancel settles on
// it. bex-api removes the name when that release is ended too (a suspend, or a
// cancel of its own deploy), and a release the pin could not carry ends with
// the cancel as before. A selected release in flight is carried on its adopted
// view like any pinned release (w4/666).
//
// A saved-image release the newer request reached before it was adopted was
// replaced then; for one the cancel names, the survivor is still in flight
// until it serves, and prepareAppReleaseDecision rolls it again
// (redispatchSurvivor).
func survivorInFlight(app *appv1alpha1.App) bool {
	survivor, ok := survivingReleaseGeneration(app)
	if !ok || !latestRequestCanceled(app) {
		return false
	}
	canceled, _ := canceledReleaseGeneration(app)
	if survivor >= canceled || survivor <= successfulReleaseGeneration(app) {
		return false
	}
	if survivor == app.Status.SelectedReleaseGeneration {
		// A selected release (a Rollback, Restart or image override) runs only
		// on its adopted view, which carries its selection (w4/661); bex-api
		// names one only once the operator adopted it (w4/666). Without the
		// view the saved spec would roll in its name, so the cancel ends it.
		return survivor == app.Status.ReleaseGeneration && app.Status.ReleaseFingerprint != "" && selectedRelease(app)
	}
	if savedImageRelease(app) || buildSourceRelease(app) {
		return true
	}
	return survivor == app.Status.ReleaseGeneration && app.Status.ReleaseFingerprint != "" && pinnableSourceRelease(app)
}

// savedImageRelease reports a release of the saved prebuilt image: no build, and
// no selected (Rollback, Restart, deploy --image) release configuration.
func savedImageRelease(app *appv1alpha1.App) bool {
	return app.ActiveReleaseConfig() == nil && app.Spec.Image != "" && app.Spec.Repo == "" && !endedBySuspend(app)
}

// buildSourceRelease reports a release of a service linked to a build source:
// no build of its own, and no selected (Rollback, Restart) release
// configuration. A TypeBuildSource carrier uses Spec.Repo or Spec.Image rather
// than Spec.BuildSource and is unaffected.
func buildSourceRelease(app *appv1alpha1.App) bool {
	return app.ActiveReleaseConfig() == nil && app.Spec.BuildSource != nil && app.Spec.Repo == "" && app.Spec.Image == "" && !endedBySuspend(app)
}

// redispatchSurvivor makes the cancel's surviving saved-image release the one in
// flight again (survivorInFlight): the canceled request had replaced it, and the
// saved spec is what both requested (bex-api names an image survivor only when
// the canceled deploy selected nothing of its own). The rollout runs as the
// survivor's generation, so its deploy row is adopted and reaches its own
// terminal state (w8/m117).
func redispatchSurvivor(app *appv1alpha1.App) appReleaseDecision {
	survivor, _ := survivingReleaseGeneration(app)
	desired := desiredAppReleaseIdentity(app.Spec)
	releaseChanged := app.Status.ReleaseGeneration != survivor || app.Status.ReleaseFingerprint != desired.release
	if releaseChanged {
		app.Status.ReleaseFingerprint = desired.release
		app.Status.ReleaseArtifactFingerprint = desired.artifact
		app.Status.ReleaseSettingsFingerprint = releaseSettingsFingerprint(app.Spec)
		app.Status.ReleaseGeneration = survivor
	}
	return appReleaseDecision{
		desired:         desired,
		artifactChanged: app.Status.ArtifactFingerprint != desired.artifact,
		releaseChanged:  releaseChanged,
	}
}

// survivingReleaseGeneration is the release a cancel left running
// (AnnotationSurvivingReleaseGeneration); ok is false when there is none.
func survivingReleaseGeneration(app *appv1alpha1.App) (int64, bool) {
	return appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationSurvivingReleaseGeneration)
}

// stampedReleaseGeneration is the release generation the backend's deploy
// verbs last stamped; ok is false when the annotation is absent or not a
// positive integer, the same rule the backend's own readers apply.
func stampedReleaseGeneration(app *appv1alpha1.App) (int64, bool) {
	return appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationReleaseGeneration)
}

// releaseUnadopted reports a release bex-api has stamped that the operator has
// not adopted into status.releaseGeneration yet.
func releaseUnadopted(app *appv1alpha1.App) bool {
	stamped, ok := stampedReleaseGeneration(app)
	return ok && stamped > app.Status.ReleaseGeneration
}

func successfulReleaseGeneration(app *appv1alpha1.App) int64 {
	if generation, ok := appv1alpha1.RevisionGeneration(app.Status.ActiveRevision); ok {
		return generation
	}
	// Modern reconciliation records fingerprints before an image becomes ready.
	// Without an active revision, that image is only an attempt, never a success.
	// Preserve the historical fallback for unfingerprinted legacy status and
	// for older, non-rev active revision names that still prove a served release.
	legacy := app.Status.ReleaseFingerprint == "" &&
		app.Status.ArtifactFingerprint == "" && app.Status.ReleaseArtifactFingerprint == ""
	if !releaseHasServed(app) && !legacy {
		return 0
	}
	if app.Status.Image != "" && app.Status.ObservedGeneration > 0 {
		return app.Status.ObservedGeneration
	}
	return 0
}

// reusableArtifactImage selects the resolved artifact independently from the
// active release image. A candidate that has passed its build may wait across
// several pre-deploy reconciles while Status.Image intentionally remains the
// previous healthy release.
func reusableArtifactImage(app *appv1alpha1.App, decision appReleaseDecision) (string, bool) {
	if ref := app.ActiveReleaseConfig(); ref != nil {
		return ref.Image, true
	}
	if decision.sourcePending && app.Status.Image != "" {
		return app.Status.Image, true
	}
	if app.Spec.Image != "" && app.Spec.BuildSource == nil {
		return app.Spec.Image, true
	}
	if app.Status.ArtifactImage != "" && !decision.artifactChanged {
		return app.Status.ArtifactImage, true
	}
	// A suspended App reuses the release it served instead of building, unless
	// its Resume opened this release, which builds as any deploy does (w5/m773).
	if parkedBySuspend(app) && app.Status.Image != "" {
		return app.Status.Image, false
	}
	return "", false
}

// sourceUpdatePending is true only while the latest configured source has not
// been followed by a real deploy request. Operational generations (scale,
// notification settings, etc.) do not consume it: deploy verbs alone advance
// AnnotationReleaseGeneration to the pending generation or newer.
func sourceUpdatePending(app *appv1alpha1.App) bool {
	pending, ok := appv1alpha1.GenerationAnnotation(app, appv1alpha1.AnnotationPendingSourceGeneration)
	if !ok {
		return false
	}
	release, _ := stampedReleaseGeneration(app)
	return release < pending && !firstReleaseReadsSavedSource(app, release)
}

// firstReleaseReadsSavedSource reports the first release of a service that has
// been requested (the creation's own deploy stamped it) but whose source is not
// fixed yet: it has served nothing and its build has not started. A Render-shaped
// save made in that window is the very deploy the save was waiting for. Holding
// it kept the App from ever dispatching its first release (no build, no phase,
// the first deploy row left "created" until another deploy was requested,
// w21/051), because a never-served service has no active release to keep
// rendering. Once the build starts the release is pinned to its own source
// (releaseInFlight), and a service that served or failed keeps the contract: a
// save waits for the next deploy (w32/003 for the failed one). With no deploy
// requested at all (release 0) Update Source still waits for one.
func firstReleaseReadsSavedSource(app *appv1alpha1.App, release int64) bool {
	return release > 0 && app.Status.Image == "" && app.Status.ActiveRevision == "" &&
		!releaseSourceFixed(app) && app.Status.Phase != appv1alpha1.PhaseFailed
}

// requestedReleaseGeneration consumes the identity stamped by backend deploy
// verbs when it is newer than the active release. This closes the race where an
// operational mutation (for example scale 1 -> 2) advances metadata.generation
// after the deploy request but before this first reconcile. A stale annotation
// never masks a later direct CR release edit.
// pendingReleaseOwed reports a newer generation coalesced into the pending
// slot while the current release ran (ADR060 §D1a): once that release settles,
// the next reconcile must pick it up.
func pendingReleaseOwed(app *appv1alpha1.App) bool {
	return app.Status.PendingReleaseGeneration > app.Status.ReleaseGeneration
}

func requestedReleaseGeneration(app *appv1alpha1.App) int64 {
	if generation, ok := stampedReleaseGeneration(app); ok && generation > app.Status.ReleaseGeneration {
		return generation
	}
	return app.Generation
}

func activeRevisionGeneration(app *appv1alpha1.App) int64 {
	if generation, ok := appv1alpha1.RevisionGeneration(app.Status.ActiveRevision); ok {
		return generation
	}
	if app.Status.ObservedGeneration > 0 {
		return app.Status.ObservedGeneration
	}
	return app.Generation
}

func releaseGeneration(app *appv1alpha1.App) int64 {
	if app.Status.ReleaseGeneration > 0 {
		return app.Status.ReleaseGeneration
	}
	return activeRevisionGeneration(app)
}

func releaseRevision(app *appv1alpha1.App) string {
	return fmt.Sprintf("rev-%d", releaseGeneration(app))
}

func releaseBuildRevision(app *appv1alpha1.App) string {
	return appv1alpha1.BuildRevision(releaseGeneration(app))
}

// clearCacheApplies is true when this App's current release generation is the
// one stamped for a clear-cache rebuild. A marker for any other generation must
// not skip import — that would clear an unrelated deploy (w7/m88).
func clearCacheApplies(app *appv1alpha1.App) bool {
	raw := app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration]
	clearGen, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || clearGen <= 0 {
		return false
	}
	return clearGen == releaseGeneration(app)
}

// stampReleaseStart records when a release generation was dispatched (w4/449):
// only when this pass moved ReleaseGeneration forward past before, the value
// it held going in. A cancel's revert to the last successful release and a
// survivor's redispatch move it backward and keep the record they had, so no
// generation is ever given a start the operator did not see it begin.
func stampReleaseStart(app *appv1alpha1.App, before int64, now time.Time) {
	gen := app.Status.ReleaseGeneration
	if gen <= before {
		return
	}
	if rs := app.Status.ReleaseStart; rs != nil && rs.Generation >= gen {
		return
	}
	app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{
		Generation: gen,
		StartedAt:  now.UTC().Format(time.RFC3339),
	}
}

// holdReleaseStart withdraws the start of the current release while a
// pre-dispatch gate holds it for a linked datastore or service (w22/073): it
// has not started, and its deploy must not read as started when the wait
// began. The record keeps its generation with no time, which bex-api reads as
// no start, until startHeldRelease stamps the moment the release leaves the
// wait. It reports whether it changed the record.
func holdReleaseStart(app *appv1alpha1.App) bool {
	rs := app.Status.ReleaseStart
	if rs == nil || rs.Generation != releaseGeneration(app) || rs.StartedAt == "" {
		return false
	}
	app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{Generation: rs.Generation}
	return true
}

// startHeldRelease stamps the start of a release that holdReleaseStart held,
// once every pre-dispatch gate has let it through (w22/073). A release that was
// never held keeps the start stampReleaseStart gave it.
func startHeldRelease(app *appv1alpha1.App, now time.Time) {
	rs := app.Status.ReleaseStart
	if rs == nil || rs.Generation != releaseGeneration(app) || rs.StartedAt != "" {
		return
	}
	app.Status.ReleaseStart = &appv1alpha1.ReleaseStart{Generation: rs.Generation, StartedAt: now.UTC().Format(time.RFC3339)}
}
