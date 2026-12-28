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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// SettleSavedChange sets on a, the App a save just left, the undeployed-changes
// status the operator is about to record for it. The status a carries is from
// before the save, so an answer read from it says that nothing waits for a
// deploy, or that the deploy in progress applies the save (w34-routine/658).
//
// It decides only while a holds a save for the next deploy
// (core.HoldForNextDeploy). Any other status stands: a save that no deploy
// applies (a cron job's schedule) leaves it. Before a release of a has served,
// the save is compared with the one a builds or tried last (App.UnservedRelease,
// w34-routine/660), and nothing waits while the first release still takes the
// save up.
//
// The comparison is the operator's (reconcileSavedConfigurationStatus), on the
// same records. The save has landed, so it reads as waiting where they do not
// tell: a read that fails, which is logged, or a release whose record is gone
// or predates the settings fingerprints. The operator can still find such a
// release to run what is saved. Only a static site's values claim nothing
// without a record (App.StaticValuesWait).
func (t *Tracker) SettleSavedChange(ctx context.Context, cl client.Reader, a *appv1alpha1.App) {
	if !holdsSave(a, nil) {
		return
	}
	served := comparedRelease(a)
	var reason string
	var applying bool
	var err error
	switch {
	case served == 0: // the first release takes the save up
	case a.Spec.Type == appv1alpha1.TypeStaticSite:
		reason, err = t.compareSavedStatic(ctx, cl, a, served)
	default:
		reason, applying, err = t.compareSaved(ctx, cl, a, served)
	}
	if err != nil {
		log.Printf("rollout: compare what %s/%s saved with what it runs: %v", a.Namespace, a.Name, err)
	}
	a.Status.UndeployedChanges = reason != ""
	a.Status.UndeployedChangesReason, a.Status.UndeployedChangesApplying = reason, applying
}

// comparedRelease is the generation of the release what a saved is compared with:
// the one it serves, else the first one that has not served, 0 when there is none.
func comparedRelease(a *appv1alpha1.App) int64 {
	if served, serves := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision); serves {
		return served
	}
	return a.UnservedRelease()
}

// SettleOpenedChange is SettleSavedChange for a save that opened a deploy: that
// deploy applies whatever a's saved configuration changes, so it reads as
// undeployed and applying until the operator records the same. The status a
// carries still tells one thing no record may: that the release a serves runs an
// earlier configuration.
//
// Nothing waits behind the first release of a, which takes the save up, or on a
// static site, whose status compares with the release requested last.
func (t *Tracker) SettleOpenedChange(ctx context.Context, cl client.Reader, a *appv1alpha1.App) {
	served := comparedRelease(a)
	var reason string
	if served != 0 && a.Spec.Type != appv1alpha1.TypeStaticSite {
		var err error
		if reason, err = t.savedReason(ctx, cl, a, served); err != nil {
			log.Printf("rollout: compare what %s/%s saved with what it runs: %v", a.Namespace, a.Name, err)
		}
		if reason == appv1alpha1.UndeployedReasonSaved && a.Status.UndeployedChangesReason == appv1alpha1.UndeployedReasonHistoricalRelease {
			reason = appv1alpha1.UndeployedReasonHistoricalRelease
		}
	}
	a.Status.UndeployedChanges, a.Status.UndeployedChangesReason = reason != "", reason
	// Behind an image override nothing saved waits.
	a.Status.UndeployedChangesApplying = reason != "" && reason != appv1alpha1.UndeployedReasonImageOverride
}

// compareSaved is savedReason, and whether the deploy in progress applies what a
// saved.
func (t *Tracker) compareSaved(ctx context.Context, cl client.Reader, a *appv1alpha1.App, served int64) (reason string, applying bool, err error) {
	reason, err = t.savedReason(ctx, cl, a, served)
	if err != nil || reason == "" || reason == appv1alpha1.UndeployedReasonImageOverride {
		return reason, false, err
	}
	ahead, err := t.releaseAhead(ctx, a, served)
	if err != nil || ahead == 0 {
		return reason, false, err
	}
	next, err := releaseRecord(ctx, cl, a, ahead)
	if err != nil {
		return reason, false, err
	}
	if next.historical() || (next.selection != nil && next.selection.PreserveGroupValues) {
		return reason, false, nil // it runs a recorded configuration
	}
	applying, err = next.runsSaved(ctx, cl, a)
	return reason, applying, err
}

// savedReason is why the configuration a saved differs from the one its release
// at generation served runs, or was to run when none has served, "" when it does
// not. With an error it answers that the save waits.
func (t *Tracker) savedReason(ctx context.Context, cl client.Reader, a *appv1alpha1.App, served int64) (reason string, err error) {
	reason = appv1alpha1.UndeployedReasonSaved
	live, err := releaseRecord(ctx, cl, a, served)
	if err != nil {
		return reason, err
	}
	if live.historical() {
		reason = appv1alpha1.UndeployedReasonHistoricalRelease
	}
	same, err := live.runsSaved(ctx, cl, a)
	if err != nil || !same {
		return reason, err
	}
	// Only the image can still differ: one deploy's override of the saved one,
	// behind which nothing saved waits, or a rollback's.
	image, err := t.overridingImage(ctx, a, live)
	switch {
	case err != nil:
		return reason, err
	case image == "":
		return "", nil
	case !live.historical():
		return appv1alpha1.UndeployedReasonImageOverride, nil
	}
	return reason, nil
}

// compareSavedStatic is savedReason for a static site, which no deploy in
// progress reads as applying. Its status names the settings to compare with
// (staticSaveWaits in the operator): those of the release requested last, or of
// the one it serves once that one ended without publishing. It does not name
// those of a release requested over a failed first one until the operator takes
// that release up. Its values are compared by the rule both sides share
// (App.StaticValuesWait).
func (t *Tracker) compareSavedStatic(ctx context.Context, cl client.Reader, a *appv1alpha1.App, served int64) (reason string, err error) {
	reason = appv1alpha1.UndeployedReasonSaved
	if adopted := a.Status.ReleaseGeneration; adopted > 0 && served > adopted {
		return reason, nil
	}
	ahead, err := t.releaseAhead(ctx, a, served)
	if err == nil && ahead == 0 {
		// A release canceled while it waited leaves the one ahead of it running.
		survivor, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationSurvivingReleaseGeneration)
		ahead, err = t.openAhead(ctx, a, survivor, served)
	}
	if err != nil {
		return reason, err
	}
	settings := a.Status.ReleaseSettingsFingerprint
	if ahead == 0 && a.Status.ServedSettingsFingerprint != "" {
		settings = a.Status.ServedSettingsFingerprint
	}
	if settings != appv1alpha1.ReleaseSettingsFingerprint(a.Spec) || a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		return reason, nil
	}
	if waits, err := a.StaticValuesWait(ahead == 0, SecretReader(ctx, cl, a)); waits || err != nil {
		return reason, err
	}
	return "", nil
}

// releaseAhead is the release requested last on a while its deploy is open, 0
// when that one ended or serves (served).
func (t *Tracker) releaseAhead(ctx context.Context, a *appv1alpha1.App, served int64) (int64, error) {
	stamped, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	return t.openAhead(ctx, a, stamped, served)
}

// openAhead is generation, a release of a later than served, while its deploy
// is open, else 0.
func (t *Tracker) openAhead(ctx context.Context, a *appv1alpha1.App, generation, served int64) (int64, error) {
	lister, appID := t.history(a)
	if generation <= served || lister == nil {
		return 0, nil
	}
	open, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: store.OpenDeployStatuses()})
	if err != nil || !slices.ContainsFunc(open, func(d store.Deploy) bool { return d.Generation == generation }) {
		return 0, err
	}
	return generation, nil
}

// overridingImage is the image prebuilt-image service a runs in place of the
// one it saved, "" when it runs that one: live's record names the reference its
// digest came from, and otherwise the App or the deploy history tells.
func (t *Tracker) overridingImage(ctx context.Context, a *appv1alpha1.App, live recordedRelease) (string, error) {
	if source := live.spec.ImageSource; source != "" && store.SameImageRef(source, a.Spec.Image) {
		return "", nil
	}
	if image, ok := ServingImage(a); ok {
		return image, nil
	}
	images, err := t.RunningImages(ctx, []*appv1alpha1.App{a})
	return images[store.ManagedAppID(a.Labels)], err
}

// holdsProjection reports whether a holds an environment group's link or
// unlink, or a first environment or secret file, that the next release takes up
// (PrepareGroupRefsForRelease, ActivatePendingProjectionReferences).
func holdsProjection(a *appv1alpha1.App) bool {
	return a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" ||
		a.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" || a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != ""
}

// recordedRelease is what the operator recorded of one release of an App.
type recordedRelease struct {
	generation int64
	spec       appv1alpha1.ReleaseRecordSpec
	// selection is the image or earlier release it runs, nil when it runs what
	// its spec names.
	selection *appv1alpha1.ReleaseConfigReference
}

// releaseRecord reads the record of a's release at generation. One that is
// gone, or not written yet, names no settings.
func releaseRecord(ctx context.Context, cl client.Reader, a *appv1alpha1.App, generation int64) (recordedRelease, error) {
	r := recordedRelease{generation: generation}
	data, err := SecretData(ctx, cl, a, appv1alpha1.ReleaseRecordName(a.Name, generation))
	if err != nil {
		return r, err
	}
	if r.spec, err = appv1alpha1.DecodeReleaseRecord(data, generation); err != nil {
		return r, err
	}
	var adopted appv1alpha1.AppSpec
	if raw := data[appv1alpha1.ReleaseRecordAdoptedSpecKey]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &adopted); err != nil {
			return r, fmt.Errorf("decode the adopted spec of generation %d: %w", generation, err)
		}
	}
	for _, ref := range []*appv1alpha1.ReleaseConfigReference{a.Spec.ReleaseConfig, adopted.ReleaseConfig} {
		if ref != nil && ref.Generation == generation && ref.Image != "" {
			r.selection = ref
			break
		}
	}
	return r, nil
}

// historical reports that the release, a Restart or a rollback, runs what an
// earlier one recorded.
func (r recordedRelease) historical() bool {
	return r.selection != nil && r.selection.SourceGeneration > 0
}

// runsSaved reports whether the release runs the configuration a saved: its
// settings, and the variables and secret files as they are now.
func (r recordedRelease) runsSaved(ctx context.Context, cl client.Reader, a *appv1alpha1.App) (bool, error) {
	if r.spec.SettingsFingerprint == "" || !appv1alpha1.RecordedSettingsMatch(r.spec, a.Spec) || holdsProjection(a) {
		return false, nil
	}
	if r.historical() && r.spec.BuildSettingsFingerprint == "" {
		return false, nil // the fingerprint names what was saved then, not what it runs
	}
	for _, source := range appv1alpha1.ReleaseConfigSources(a) {
		saved, err := SecretData(ctx, cl, a, source)
		if err != nil {
			return false, err
		}
		read, err := SecretData(ctx, cl, a, appv1alpha1.AppReleaseSnapshotName(a.Name, source, r.generation))
		if err != nil || read == nil || !maps.EqualFunc(saved, read, bytes.Equal) {
			return false, err
		}
	}
	return true, nil
}

// SecretReader is SecretData for what lego/types compares of a.
func SecretReader(ctx context.Context, cl client.Reader, a *appv1alpha1.App) appv1alpha1.SecretReader {
	return func(name string) (map[string][]byte, error) { return SecretData(ctx, cl, a, name) }
}

// SecretData is a Secret's data in a's namespace, nil when it does not exist.
func SecretData(ctx context.Context, cl client.Reader, a *appv1alpha1.App, name string) (map[string][]byte, error) {
	s := &corev1.Secret{}
	err := cl.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: name}, s)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if s.Data == nil {
		return map[string][]byte{}, nil
	}
	return s.Data, nil
}
