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
	"errors"
	"fmt"
	"slices"
	"strconv"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/types/k8sname"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Retained static publications (w4/m197; docs/ADR029-static-sites.md §The
// shape). Every revision a static_site publishes stays in the object store
// under its own immutable prefix until the App is deleted, but for one that has
// lost its record when its workspace gets a publishing key (StaticMoves); its
// record is kept while the workspace plan keeps its build
// (gcReleaseConfigSnapshots). A rollback
// restores the target's prefix by copying it into the new revision, so it neither
// re-extracts the target's image through today's saved publish directory nor
// rebuilds from today's build command. The per-generation record below is what
// lets bex-api name that prefix — and refuse, before dispatch, a target whose
// publication was never recorded.

// staticRestoreSelection is the rollback's retained-publication selection for
// the release being reconciled, or nil when this release publishes normally.
func staticRestoreSelection(app *appv1alpha1.App) *appv1alpha1.ReleaseConfigReference {
	if ref := app.ActiveReleaseConfig(); ref != nil && ref.StaticPrefix != "" {
		return ref
	}
	return nil
}

// restoresServedPublication reports a release that restores the publication
// serving now: a static site's Restart (w32/049). It copies the served files,
// so the served release's settings stay the ones served.
func restoresServedPublication(app *appv1alpha1.App) bool {
	ref := staticRestoreSelection(app)
	return ref != nil && releaseHasServed(app) &&
		samePublication(app, ref.StaticPrefix, servedStaticPrefix(app))
}

// restoredPublicationAdopted reports that the adopted release restores a
// retained publication (a static Rollback or Restart). Its deploy request
// consumed the pending-save marker, but not the saved settings it never
// published.
func restoredPublicationAdopted(app *appv1alpha1.App) bool {
	ref := staticRestoreSelection(app)
	return ref != nil && ref.Generation == app.Status.ReleaseGeneration
}

// staticPublicationSettingsKey holds, in a publication record, the settings
// fingerprint (releaseSettingsFingerprint) of the release that publication
// was released with (w32/055). Only the operator reads it.
const staticPublicationSettingsKey = "settings"

// carryRestoredPublicationSettings gives a static Rollback the operator just
// adopted the settings of the publication it restores, which that
// publication's record holds (w32/055). The copy publishes none of the saved
// settings, so a save that differs from the target's still waits for a
// deploy (staticSaveWaits), as Render's next standard deploy applies the
// current configuration (render.com/docs/rollbacks). A record written before
// w32/055 holds none; the rollback then carries the settings serving when it
// was requested, so a save that was waiting keeps waiting. A Restart already
// carries the served settings (prepareAppReleaseDecision).
func (r *AppReconciler) carryRestoredPublicationSettings(ctx context.Context, app *appv1alpha1.App) error {
	if !restoredPublicationAdopted(app) || restoresServedPublication(app) {
		return nil
	}
	rec, err := r.restoredPublicationRecord(ctx, app)
	if err != nil {
		return fmt.Errorf("read the restored publication's settings: %w", err)
	}
	settings := app.Status.ServedSettingsFingerprint
	if rec != nil && len(rec.Data[staticPublicationSettingsKey]) > 0 {
		settings = string(rec.Data[staticPublicationSettingsKey])
	}
	if settings != "" {
		app.Status.ReleaseSettingsFingerprint = settings
	}
	return nil
}

// restoredPublicationRecord is the record of the publication the release being
// reconciled restores: that of the generation its prefix's rev-N segment
// names, as bex-api selected it. nil when the release restores none, or that
// record is gone, is not this App's or names another prefix.
func (r *AppReconciler) restoredPublicationRecord(ctx context.Context, app *appv1alpha1.App) (*corev1.Secret, error) {
	ref := staticRestoreSelection(app)
	if ref == nil {
		return nil, nil
	}
	generation, ok := appv1alpha1.StaticPrefixGeneration(ref.StaticPrefix)
	if !ok {
		return nil, nil
	}
	rec := &corev1.Secret{}
	err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.StaticPublicationRecordName(app.Name, generation)}, rec)
	if apierrors.IsNotFound(err) || err == nil && !recordsPublication(rec, app, ref.StaticPrefix) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// restoredBuild is the generation whose build the release being reconciled
// restores, "" when it publishes a build of its own: what the restored
// publication's record names, which may itself be a copy, else that
// publication's own generation.
func (r *AppReconciler) restoredBuild(ctx context.Context, app *appv1alpha1.App) (string, error) {
	ref := staticRestoreSelection(app)
	if ref == nil {
		return "", nil
	}
	rec, err := r.restoredPublicationRecord(ctx, app)
	if err != nil {
		return "", err
	}
	if rec != nil && rec.Annotations[snapshotBuildAnnotation] != "" {
		return rec.Annotations[snapshotBuildAnnotation], nil
	}
	generation, _ := appv1alpha1.StaticPrefixGeneration(ref.StaticPrefix)
	return strconv.FormatInt(generation, 10), nil
}

// recordsPublication reports whether rec is app's own record of the
// publication at prefix, wherever it has been moved since, never a same-name
// predecessor's leftover.
func recordsPublication(rec *corev1.Secret, app *appv1alpha1.App, prefix string) bool {
	return metav1.IsControlledBy(rec, app) && samePublication(app, string(rec.Data[appv1alpha1.StaticPublicationPrefixKey]), prefix)
}

// errPublicationGone is a restore of a publication that no record names any more,
// where only a recorded one is moved within reach of the key (StaticMoves).
var errPublicationGone = errors.New("the deploy being restored is no longer retained, so there is nothing to restore")

// restoreSource is the prefix a release that restores ref's publication copies:
// where its record says it is now, which for one from before workspace keys may
// no longer be where the selection found it (StaticMoves). Nothing is ever moved
// out of the workspace's own root.
func (r *AppReconciler) restoreSource(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) (string, error) {
	keyed := r.StaticPublishKeys != nil
	if appIdentity(app).InOwnStatic(ref.StaticPrefix) || !keyed && staticLayoutOf(app).state == staticLayoutShared {
		return ref.StaticPrefix, nil
	}
	rec, err := r.restoredPublicationRecord(ctx, app)
	switch {
	case err != nil:
		return "", err
	case rec != nil:
		return string(rec.Data[appv1alpha1.StaticPublicationPrefixKey]), nil
	case keyed:
		return "", errPublicationGone
	}
	return ref.StaticPrefix, nil
}

// staticAwaitsMove reports whether the revision of app at prefix lies where the
// key its Jobs hold does not reach, until StaticMoves has moved it.
func (r *AppReconciler) staticAwaitsMove(app *appv1alpha1.App, prefix string) bool {
	return r.StaticPublishKeys != nil && !appIdentity(app).InOwnStatic(prefix)
}

// recordStaticPublications records where the just-published revision lives,
// and backfills the outgoing served revision when it predates these records:
// its prefix is exactly what the static-server serves, so it is known rather
// than guessed. Each record also keeps the settings its publication was
// released with: the just-published release's, and the outgoing one's served
// settings. Records are written before status adopts the new revision; a
// failed write is retried by the next pass, which re-observes the completed
// publish Job without re-uploading.
func (r *AppReconciler) recordStaticPublications(ctx context.Context, app *appv1alpha1.App, rev string) error {
	if served, ok := appv1alpha1.RevisionGeneration(app.Status.ActiveRevision); ok && app.Status.ActiveRevision != rev {
		prefix := servedStaticPrefix(app)
		if err := r.writeStaticPublicationRecord(ctx, app, served, prefix, app.Status.ServedSettingsFingerprint, false); err != nil {
			return err
		}
	}
	return r.writeStaticPublicationRecord(ctx, app, releaseGeneration(app), r.publishedStaticPrefix(app, rev), app.Status.ReleaseSettingsFingerprint, true)
}

// staticPublicationsOf is the ReleaseSnapshotOfLabel value of app's publication
// records.
func staticPublicationsOf(app *appv1alpha1.App) string {
	return k8sname.Fit(app.Name + "-static")
}

// staticPublicationRecords are app's own publication records, never a same-name
// predecessor's.
func staticPublicationRecords(ctx context.Context, cl client.Reader, app *appv1alpha1.App) ([]corev1.Secret, error) {
	var records corev1.SecretList
	if err := cl.List(ctx, &records, client.InNamespace(app.Namespace),
		client.MatchingLabels{appv1alpha1.ReleaseSnapshotOfLabel: staticPublicationsOf(app)}); err != nil {
		return nil, fmt.Errorf("list static publication records: %w", err)
	}
	return slices.DeleteFunc(records.Items, func(rec corev1.Secret) bool { return !metav1.IsControlledBy(&rec, app) }), nil
}

// writeStaticPublicationRecord stores prefix, and the settings it was released
// with when known, as generation's publication. A backfill never replaces an
// existing record: it only adds the settings to one of this App's that names
// the same prefix and was written without them (before w32/055). The release
// that just published always states its own prefix, and the build it copied.
func (r *AppReconciler) writeStaticPublicationRecord(ctx context.Context, app *appv1alpha1.App, generation int64, prefix, settings string, overwrite bool) error {
	if !appv1alpha1.ValidStaticPublicationPrefix(prefix) {
		return nil // e.g. a pre-revision "latest" publish: nothing restorable to name
	}
	build := ""
	if overwrite {
		var err error
		if build, err = r.restoredBuild(ctx, app); err != nil {
			return fmt.Errorf("read the restored publication's build: %w", err)
		}
	}
	rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.StaticPublicationRecordName(app.Name, generation), Namespace: app.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.uncachedSecretClient(), rec, func() error {
		if !overwrite && rec.ResourceVersion != "" {
			if settings != "" && len(rec.Data[staticPublicationSettingsKey]) == 0 && recordsPublication(rec, app, prefix) {
				rec.Data[staticPublicationSettingsKey] = []byte(settings)
			}
			return nil
		}
		if rec.Labels == nil {
			rec.Labels = map[string]string{}
		}
		rec.Labels[appv1alpha1.ReleaseSnapshotOfLabel] = staticPublicationsOf(app)
		rec.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel] = strconv.FormatInt(generation, 10)
		rec.Data = map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: []byte(prefix)}
		if settings != "" {
			rec.Data[staticPublicationSettingsKey] = []byte(settings)
		}
		if overwrite { // a backfilled one is described as an earlier operator's (describeSnapshot)
			stampSnapshotSize(rec)
		}
		if build != "" {
			metav1.SetMetaDataAnnotation(&rec.ObjectMeta, snapshotBuildAnnotation, build)
		}
		return controllerutil.SetControllerReference(app, rec, r.Scheme)
	})
	return err
}

// markStaticPublishDispatched persists annotStaticPublishDispatched before a
// publish Job may upload content.
func (r *AppReconciler) markStaticPublishDispatched(ctx context.Context, app *appv1alpha1.App) error {
	if app.Annotations[annotStaticPublishDispatched] != "" {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotStaticPublishDispatched, string(app.UID))
	})
}

// staticPublishRecorded reports whether app's own object carries publish
// evidence: the dispatch marker, or a served/recorded revision.
func staticPublishRecorded(app *appv1alpha1.App) bool {
	return app.Annotations[annotStaticPublishDispatched] != "" ||
		app.Status.ActiveRevision != "" || app.Status.StaticPrefix != ""
}

// latchStaticPublishEvidence runs first in a static_site's deletion, before
// execution cleanup reaps its Jobs. An App without the dispatch marker (e.g.
// one an operator predating it published) may still have left traces: a
// publish Job in the build namespace or a retained-publication record. Either
// latches the marker onto the App, so a purge that cannot run yet keeps
// failing closed on every later pass after those traces are gone (w2/076).
func (r *AppReconciler) latchStaticPublishEvidence(ctx context.Context, app *appv1alpha1.App, buildNamespace string, cl client.Client) error {
	if app.Spec.Type != appv1alpha1.TypeStaticSite || staticPublishRecorded(app) {
		return nil
	}
	records, err := staticPublicationRecords(ctx, r.uncachedSecretClient(), app)
	if err != nil {
		return err
	}
	traced := len(records) > 0
	if !traced {
		selector := client.MatchingLabels{execution.LabelApp: app.Name, execution.LabelComponent: publish.Component}
		if app.UID != "" {
			selector[execution.LabelAppUID] = string(app.UID)
		}
		var jobs batchv1.JobList
		if err := cl.List(ctx, &jobs, client.InNamespace(buildNamespace), selector); err != nil {
			return fmt.Errorf("list publish Jobs: %w", err)
		}
		traced = len(jobs.Items) > 0
	}
	if !traced {
		return nil
	}
	if err := r.markStaticPublishDispatched(ctx, app); err != nil {
		return fmt.Errorf("record static publish evidence: %w", err)
	}
	return nil
}
