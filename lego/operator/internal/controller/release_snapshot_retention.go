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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/k8sname"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// release_snapshot_retention.go decides how long a release's record and
// configuration copies are kept (docs/ADR004-app-deployment.md §Per-release
// configuration snapshots, w34-routine/653).
//
// A rollback runs its target's commands, variables and secret files, which only
// the record and copies hold: bex-api refuses a target that has none. Render
// offers a target for as long as its build artifact, or its image's digest, can
// be retrieved, however many deploys lie between (render.com/docs/rollbacks
// § Rollback eligibility, read 2026-12-26). So the records follow the builds.
// They also hold values the customer may have removed since, so nothing is kept
// that no rollback reads.
//
// A static site's rollback copies the files its target published, which stay in
// the object store for as long as their record does, so that record is all it
// reads. Its builds are counted here, by those records, as the registry
// counts another service's (publicationsPastPlan, w34-routine/654).
const (
	// releaseSnapshotRetention is how many recent release generations keep
	// everything, whatever became of them: a cancel, a failed rollout, a Restart
	// and the registry's own listing all lag the newest release.
	releaseSnapshotRetention = 20

	// retainedReleaseLimit is how many releases one App keeps records of. A
	// configuration-only deploy makes a release and no build, and a prebuilt
	// image is never seen to leave its registry, so the builds alone bound
	// nothing.
	retainedReleaseLimit = 100

	// olderReleaseBytes is how much the releases older than
	// releaseSnapshotRetention may hold together, per App. A release can carry
	// 1.5 MiB of its own variables and files, and etcd holds a few GiB for the
	// whole cluster; an ordinary release takes 5 to 10 KiB.
	olderReleaseBytes = 4 << 20

	// snapshotBytesAnnotation is the size of a copy's or record's data,
	// snapshotImageAnnotation the image a record's release ran ("" until its
	// template was applied), and snapshotServedAnnotation marks the record of a
	// release that went live, the only kind a rollback targets.
	// snapshotBuildAnnotation is on the publication record of a static Rollback
	// or Restart: the generation whose build it copied. With them the collector
	// decides from metadata and never reads a value.
	snapshotBytesAnnotation  = "app.bex.co/config-snapshot-bytes"
	snapshotImageAnnotation  = "app.bex.co/config-snapshot-image"
	snapshotServedAnnotation = "app.bex.co/config-snapshot-served"
	snapshotBuildAnnotation  = "app.bex.co/config-snapshot-build"
)

// rollbackRecordName is the record a rollback to app's release at generation
// reads, which bex-api offers it by: a static site's publication, any other
// service's configuration.
func rollbackRecordName(app *appv1alpha1.App, generation int64) string {
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		return appv1alpha1.StaticPublicationRecordName(app.Name, generation)
	}
	return appv1alpha1.ReleaseRecordName(app.Name, generation)
}

// stampSnapshotSize records the size of s's data on it.
func stampSnapshotSize(s *corev1.Secret) {
	size := 0
	for k, v := range s.Data {
		size += len(k) + len(v)
	}
	metav1.SetMetaDataAnnotation(&s.ObjectMeta, snapshotBytesAnnotation, strconv.Itoa(size))
}

// releaseSnapshots is what one release of an App left on the cluster, as
// metadata: its record (rollbackRecordName), nil when it has none, and
// everything else that carries its generation.
type releaseSnapshots struct {
	generation int64
	record     *corev1.Secret
	copies     []*corev1.Secret
}

// build is the generation whose build the release ran: its own, but for a
// static Rollback or Restart, which copied another's.
func (s releaseSnapshots) build() int64 {
	if build, err := strconv.ParseInt(s.record.Annotations[snapshotBuildAnnotation], 10, 64); err == nil {
		return build
	}
	return s.generation
}

// reclaimReleaseSnapshots runs gcReleaseConfigSnapshots once a pass has its
// release in place. A failure is logged, not returned: an old copy left behind
// must not fail a release that is otherwise healthy, and the next pass retries.
func (r *AppReconciler) reclaimReleaseSnapshots(ctx context.Context, app *appv1alpha1.App) {
	if err := r.gcReleaseConfigSnapshots(ctx, app); err != nil {
		logf.FromContext(ctx).Error(err, "reclaiming release config snapshots", "app", app.Name)
	}
}

// gcReleaseConfigSnapshots deletes what no longer serves a release or a
// rollback. It keeps, of app's releases:
//
//   - every one of the last releaseSnapshotRetention generations, and every one
//     from the served release on, which a failed or canceled rollout goes back
//     to however far behind it is (w1/m152, w1/m172, w1/123);
//   - the one the current selection copies, until its own copies are written;
//   - of the older ones, newest first, those a rollback can still target
//     (rollbackReaches), within retainedReleaseLimit and olderReleaseBytes. Of
//     these only what a rollback reads is kept: the record and the service's own
//     variables and files. A rollback takes an environment group's and a Key
//     Value's values as they are now (copySelectedSource, copyKeyValueLinks).
//
// Of a static site's releases it also deletes, however recent, those of builds
// past the plan's count (publicationsPastPlan).
//
// It never deletes the current generation's copies, so the serving template's
// references always resolve. A release's record goes first: bex-api offers a
// target by its record, so a pass that stops halfway never leaves one offered
// without its values.
//
// It works from the App alone, so a pass that finds what decided the last
// collection unchanged reads nothing.
func (r *AppReconciler) gcReleaseConfigSnapshots(ctx context.Context, app *appv1alpha1.App) error {
	gen, served := app.Status.ReleaseGeneration, successfulReleaseGeneration(app)
	if gen <= 0 {
		return nil
	}
	var selected int64
	if ref := app.Spec.ReleaseConfig; ref != nil {
		selected = ref.SourceGeneration
		if ref.StaticPrefix != "" {
			selected, _ = appv1alpha1.StaticPrefixGeneration(ref.StaticPrefix)
		}
	}
	state := fmt.Sprint(gen, served, selected, app.Status.StoredImages, app.Labels[appv1alpha1.LabelKeptBuilds])
	if last, ok := r.snapshotsCollected.Load(app.UID); ok && last == state {
		return nil
	}
	if err := r.markServedRecord(ctx, app, served); err != nil {
		return err
	}
	cutoff := gen - releaseSnapshotRetention
	if served > 0 && served < gen && cutoff >= served {
		cutoff = served - 1
	}
	done, err := r.collectReleaseSnapshots(ctx, app, cutoff, selected)
	if done && err == nil {
		r.snapshotsCollected.Store(app.UID, state)
	}
	return err
}

// collectReleaseSnapshots applies gcReleaseConfigSnapshots' rule to the releases
// up to cutoff, and to a static site's before the served one. It is not done
// while another App holds a copy it shares.
func (r *AppReconciler) collectReleaseSnapshots(ctx context.Context, app *appv1alpha1.App, cutoff, selected int64) (done bool, err error) {
	static := app.Spec.Type == appv1alpha1.TypeStaticSite
	if cutoff <= 0 && !static {
		return true, nil
	}
	releases, err := r.listReleaseSnapshots(ctx, app)
	if err != nil {
		return false, err
	}
	past, err := r.publicationsPastPlan(ctx, app, releases)
	if err != nil {
		return false, err
	}
	done = true
	kept, room, full := 0, olderReleaseBytes, false
	for _, release := range releases {
		if release.generation == selected || release.generation > cutoff && !past[release.generation] {
			kept++
			continue
		}
		expired := release.all()
		if !full && !past[release.generation] {
			size, unread, err := r.retainedForRollback(ctx, app, release)
			if err != nil {
				return false, err
			}
			switch {
			case size == 0: // no rollback reaches it
			case kept >= retainedReleaseLimit || size > room && !static:
				full = true
			case size > room:
				// The rollback needs the record alone. The build's variables are
				// read by the comparison before it (bex-api's RollbackComparison)
				// and, while a copy of the build serves, by App.StaticValuesWait,
				// which claims nothing without them.
				kept++
				expired = release.copies
			default:
				kept++
				room -= size
				expired = unread
			}
		}
		for _, s := range expired {
			gone, err := r.releaseSnapshot(ctx, app, s)
			if err != nil {
				return false, err
			}
			done = done && gone
		}
	}
	return done, nil
}

// publicationsPastPlan is the releases, by generation, of a static site's builds
// that its workspace plan no longer keeps for a rollback: past the count
// bex-api labels the App with, besides the build that serves
// (render.com/docs/rollbacks § Build retention, read 2026-12-26: "5 + current
// live build" on Hobby, 15 on Pro and 30 on Scale, "for each service"). A
// Rollback or Restart copies a build and is none of its own, and a build
// counts from the last release that ran it, as in the registry
// (registry.SupersededLiveTags). Nothing is past a plan that is not known.
func (r *AppReconciler) publicationsPastPlan(ctx context.Context, app *appv1alpha1.App, releases []releaseSnapshots) (map[int64]bool, error) {
	limit, known := registry.KeptBuilds(app)
	if app.Spec.Type != appv1alpha1.TypeStaticSite || !known {
		return nil, nil
	}
	served, builds, past := successfulReleaseGeneration(app), map[int64]bool{}, map[int64]bool{}
	serving := served
	for _, release := range releases {
		if release.record == nil || release.generation > served {
			continue
		}
		if err := r.describeSnapshot(ctx, app, release.record); err != nil {
			return nil, err
		}
		build := release.build()
		switch {
		case release.generation == served:
			serving = build
		case build == serving || builds[build] || !r.rollbackReaches(app, release):
		case len(builds) < limit:
			builds[build] = true
		default:
			past[release.generation] = true
		}
	}
	return past, nil
}

// all is the release's Secrets, its record first.
func (s releaseSnapshots) all() []*corev1.Secret {
	if s.record == nil {
		return s.copies
	}
	return append([]*corev1.Secret{s.record}, s.copies...)
}

// retainedForRollback is the size of what a rollback to an older release reads,
// 0 when none can target it, and the Secrets no rollback to it reads.
func (r *AppReconciler) retainedForRollback(ctx context.Context, app *appv1alpha1.App, release releaseSnapshots) (size int, unread []*corev1.Secret, err error) {
	if release.record == nil {
		return 0, nil, nil
	}
	if err := r.describeSnapshot(ctx, app, release.record); err != nil {
		return 0, nil, err
	}
	if !r.rollbackReaches(app, release) {
		return 0, nil, nil
	}
	size = snapshotSize(release.record)
	copied := release.build() != release.generation
	for _, s := range release.copies {
		// Of a release that copied a publication only its configuration record is
		// read, for the build it names (App.StaticBuildGeneration).
		if !ownSourceSnapshot(app, s, release.generation) || copied && s.Name != appv1alpha1.ReleaseRecordName(app.Name, release.generation) {
			unread = append(unread, s)
			continue
		}
		if err := r.describeSnapshot(ctx, app, s); err != nil {
			return 0, nil, err
		}
		size += snapshotSize(s)
	}
	return size, unread, nil
}

// rollbackReaches reports whether a rollback may still target release: it went
// live, and its build is not one of the App's own that the registry dropped
// (as deploys.BuildStored refuses one). A prebuilt image and another service's
// build count as held: nothing here sees them go. A static site's files are in
// the object store for as long as their record is.
func (r *AppReconciler) rollbackReaches(app *appv1alpha1.App, release releaseSnapshots) bool {
	if release.record.Annotations[snapshotServedAnnotation] == "" {
		return false
	}
	if app.Spec.Type == appv1alpha1.TypeStaticSite {
		return true
	}
	image := release.record.Annotations[snapshotImageAnnotation]
	if image == "" {
		return false
	}
	_, own := r.ownImageReference(app, image)
	return !own || !app.Status.StoredImages.Dropped(image, release.generation)
}

// markServedRecord marks the record of the release that serves. Every release
// passes here while it does, before a newer one replaces it. A release with no
// record has nothing to mark.
func (r *AppReconciler) markServedRecord(ctx context.Context, app *appv1alpha1.App, served int64) error {
	if served <= 0 {
		return nil
	}
	rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: rollbackRecordName(app, served), Namespace: app.Namespace}}
	patch := client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"metadata":{"annotations":{%q:"true"}}}`, snapshotServedAnnotation))
	return client.IgnoreNotFound(r.uncachedSecretClient().Patch(ctx, rec, patch))
}

// listReleaseSnapshots is app's releases that left anything on the cluster,
// newest first.
func (r *AppReconciler) listReleaseSnapshots(ctx context.Context, app *appv1alpha1.App) ([]releaseSnapshots, error) {
	var list metav1.PartialObjectMetadataList
	list.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("SecretList"))
	if err := r.uncachedSecretClient().List(ctx, &list, client.InNamespace(app.Namespace),
		client.HasLabels{appv1alpha1.ReleaseSnapshotGenerationLabel}); err != nil {
		return nil, err
	}
	byGeneration := map[int64]*releaseSnapshots{}
	for i := range list.Items {
		s := &corev1.Secret{ObjectMeta: list.Items[i].ObjectMeta}
		at, err := strconv.ParseInt(s.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel], 10, 64)
		if err != nil || !ownedByApp(s, app) {
			continue
		}
		release := byGeneration[at]
		if release == nil {
			release = &releaseSnapshots{generation: at}
			byGeneration[at] = release
		}
		if s.Name == rollbackRecordName(app, at) {
			release.record = s
		} else {
			release.copies = append(release.copies, s)
		}
	}
	releases := make([]releaseSnapshots, 0, len(byGeneration))
	for _, release := range byGeneration {
		releases = append(releases, *release)
	}
	slices.SortFunc(releases, func(a, b releaseSnapshots) int { return cmp.Compare(b.generation, a.generation) })
	return releases, nil
}

// ownSourceSnapshot reports whether s copies one of the service's own sources
// (`<app>-env`, `<app>-files`) at gen. One separator after the App's name, such
// a copy's name goes on with the source's own part, where a shared source's goes
// on with the whole source (AppReleaseSnapshotName). The label tells the two
// apart.
func ownSourceSnapshot(app *appv1alpha1.App, s *corev1.Secret, gen int64) bool {
	source := strings.TrimSuffix(s.Name, appv1alpha1.ReleaseSnapshotSuffix+strconv.FormatInt(gen, 10))
	own, ok := strings.CutPrefix(source, app.Name)
	return ok && own != "" && s.Labels[appv1alpha1.ReleaseSnapshotOfLabel] == k8sname.Fit(app.Name+"-"+own[1:])
}

// snapshotSize is the size describeSnapshot or its writer stamped on s, never
// zero, so a kept release always counts.
func snapshotSize(s *corev1.Secret) int {
	size, _ := strconv.Atoi(s.Annotations[snapshotBytesAnnotation])
	return max(size, 1)
}

// describeSnapshot gives s, a Secret written before the annotations were, the
// ones its writer gives it now, reading it once. Whether such a record's
// release went live was not kept, so it counts as one that did. A record that
// does not decode, or is from before records held the pre-deploy command
// (w4/m433), gets none of a target's: bex-api accepts no rollback to it.
func (r *AppReconciler) describeSnapshot(ctx context.Context, app *appv1alpha1.App, s *corev1.Secret) error {
	if _, described := s.Annotations[snapshotBytesAnnotation]; described {
		return nil
	}
	if err := r.uncachedSecretClient().Get(ctx, client.ObjectKeyFromObject(s), s); err != nil {
		return err
	}
	base := s.DeepCopy()
	stampSnapshotSize(s)
	if s.Labels[appv1alpha1.ReleaseSnapshotOfLabel] == staticPublicationsOf(app) {
		metav1.SetMetaDataAnnotation(&s.ObjectMeta, snapshotServedAnnotation, "true")
	}
	if s.Labels[appv1alpha1.ReleaseSnapshotOfLabel] == appv1alpha1.ReleaseRecordOf(app.Name) {
		var tmpl corev1.PodTemplateSpec
		var spec appv1alpha1.ReleaseRecordSpec
		err := errors.Join(json.Unmarshal(s.Data[appv1alpha1.ReleaseRecordPodTemplateKey], &tmpl), json.Unmarshal(s.Data[appv1alpha1.ReleaseRecordSpecKey], &spec))
		if err == nil && spec.Runtime != nil {
			metav1.SetMetaDataAnnotation(&s.ObjectMeta, snapshotImageAnnotation, appContainerImage(tmpl))
			metav1.SetMetaDataAnnotation(&s.ObjectMeta, snapshotServedAnnotation, "true")
		}
	}
	return r.uncachedSecretClient().Patch(ctx, s, client.MergeFrom(base))
}

// releaseSnapshot gives up app's hold on an expired snapshot, and reports
// whether that settles it. A snapshot app does not control, or that another
// owner still holds, is never deleted from under them: app only drops its
// reference, and the controller deletes it once nobody else holds it.
func (r *AppReconciler) releaseSnapshot(ctx context.Context, app *appv1alpha1.App, s *corev1.Secret) (bool, error) {
	refs := slices.DeleteFunc(slices.Clone(s.OwnerReferences), func(o metav1.OwnerReference) bool { return o.UID == app.UID })
	switch {
	case !metav1.IsControlledBy(s, app):
		base := s.DeepCopy()
		s.OwnerReferences = refs
		patch := client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})
		return true, client.IgnoreNotFound(r.uncachedSecretClient().Patch(ctx, s, patch))
	case len(refs) > 0:
		return false, nil // still read by a co-owner; it drops its reference when it expires
	}
	return true, client.IgnoreNotFound(r.uncachedSecretClient().Delete(ctx, s))
}
