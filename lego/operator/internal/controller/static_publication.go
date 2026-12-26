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
	"slices"
	"strconv"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/types/k8sname"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Retained static publications (w4/m197; docs/ADR029-static-sites.md
// §Rollback). Every revision a static_site publishes stays in the object store
// under its own immutable prefix until the App is deleted; its record follows
// the release-record retention window (gcReleaseConfigSnapshots). A rollback restores
// the target's prefix by copying it into the new revision, so it neither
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
		ref.StaticPrefix == identity.ServedStaticPrefix(app.Status.StaticPrefix, app.Name, app.Status.ActiveRevision)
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
	settings, err := r.restoredPublicationSettings(ctx, app, staticRestoreSelection(app).StaticPrefix)
	if err != nil {
		return fmt.Errorf("read the restored publication's settings: %w", err)
	}
	if settings == "" {
		settings = app.Status.ServedSettingsFingerprint
	}
	if settings != "" {
		app.Status.ReleaseSettingsFingerprint = settings
	}
	return nil
}

// restoredPublicationSettings is the settings fingerprint recorded with the
// publication at prefix: the record of the generation its rev-N segment
// names, as bex-api selected it. "" when that record is gone, is not this
// App's, names another prefix, or predates w32/055.
func (r *AppReconciler) restoredPublicationSettings(ctx context.Context, app *appv1alpha1.App, prefix string) (string, error) {
	generation, ok := appv1alpha1.StaticPrefixGeneration(prefix)
	if !ok {
		return "", nil
	}
	rec := &corev1.Secret{}
	err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.StaticPublicationRecordName(app.Name, generation)}, rec)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !recordsPublication(rec, app, prefix) {
		return "", nil
	}
	return string(rec.Data[staticPublicationSettingsKey]), nil
}

// recordsPublication reports whether rec is app's own record of the
// publication at prefix, never a same-name predecessor's leftover.
func recordsPublication(rec *corev1.Secret, app *appv1alpha1.App, prefix string) bool {
	return metav1.IsControlledBy(rec, app) && string(rec.Data[appv1alpha1.StaticPublicationPrefixKey]) == prefix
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
		prefix := identity.ServedStaticPrefix(app.Status.StaticPrefix, app.Name, app.Status.ActiveRevision)
		if err := r.writeStaticPublicationRecord(ctx, app, served, prefix, app.Status.ServedSettingsFingerprint, false); err != nil {
			return err
		}
	}
	if err := r.writeStaticPublicationRecord(ctx, app, releaseGeneration(app), appIdentity(app).StaticPrefix(rev), app.Status.ReleaseSettingsFingerprint, true); err != nil {
		return err
	}
	// Like the runtime path, an expired-record sweep failure never fails a
	// publish that already succeeded; the next publish sweeps again.
	if err := r.gcReleaseConfigSnapshots(ctx, app); err != nil {
		logf.FromContext(ctx).Error(err, "gc static publication records", "app", app.Name)
	}
	return nil
}

// writeStaticPublicationRecord stores prefix, and the settings it was released
// with when known, as generation's publication. A backfill never replaces an
// existing record: it only adds the settings to one of this App's that names
// the same prefix and was written without them (before w32/055). The release
// that just published always states its own prefix.
func (r *AppReconciler) writeStaticPublicationRecord(ctx context.Context, app *appv1alpha1.App, generation int64, prefix, settings string, overwrite bool) error {
	if !appv1alpha1.ValidStaticPublicationPrefix(prefix) {
		return nil // e.g. a pre-revision "latest" publish: nothing restorable to name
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
		rec.Labels[appv1alpha1.ReleaseSnapshotOfLabel] = k8sname.Fit(app.Name + "-static")
		rec.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel] = strconv.FormatInt(generation, 10)
		rec.Data = map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: []byte(prefix)}
		if settings != "" {
			rec.Data[staticPublicationSettingsKey] = []byte(settings)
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
	var records corev1.SecretList
	if err := r.uncachedSecretClient().List(ctx, &records, client.InNamespace(app.Namespace),
		client.MatchingLabels{appv1alpha1.ReleaseSnapshotOfLabel: k8sname.Fit(app.Name + "-static")}); err != nil {
		return fmt.Errorf("list static publication records: %w", err)
	}
	traced := slices.ContainsFunc(records.Items, func(rec corev1.Secret) bool { return metav1.IsControlledBy(&rec, app) })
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
