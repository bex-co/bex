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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/types/k8sname"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// runtimeConfigRecord keeps the selected input description beside the template
// that consumed it. The record for the NEW release owns its own copied Secrets,
// so retaining a rollback never depends on the target surviving later GC.
type runtimeConfigRecord struct {
	spec     appv1alpha1.ReleaseRecordSpec
	template corev1.PodTemplateSpec
	// adopted, when set, is written as the release's adopted spec
	// (ReleaseRecordAdoptedSpecKey). Reads leave it nil; writes without it keep
	// the stored one, or store adoptedIfAbsent when there is none.
	adopted         *appv1alpha1.AppSpec
	adoptedIfAbsent *appv1alpha1.AppSpec
	// selected marks the record of a release that runs the image of the
	// release it selects (a Restart or rollback) or of the served release (a
	// rerun of the served build, w32/060): its spec carries that release's
	// build settings, which writeRuntimeConfigRecord keeps.
	selected bool
	// storedAdopted is the adopted spec a read found, still encoded, nil
	// when the record has none. Writes never read it.
	storedAdopted []byte
}

func (r *AppReconciler) readReleaseRecordSecret(ctx context.Context, app *appv1alpha1.App, generation int64) (*corev1.Secret, error) {
	rec := &corev1.Secret{}
	err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.ReleaseRecordName(app.Name, generation)}, rec)
	return rec, err
}

func (r *AppReconciler) readRuntimeConfigRecord(ctx context.Context, app *appv1alpha1.App, generation int64) (*runtimeConfigRecord, error) {
	rec, err := r.readReleaseRecordSecret(ctx, app, generation)
	if err != nil {
		return nil, err
	}
	result := &runtimeConfigRecord{}
	if err := json.Unmarshal(rec.Data[appv1alpha1.ReleaseRecordSpecKey], &result.spec); err != nil {
		return nil, fmt.Errorf("decode release %d configuration: %w", generation, err)
	}
	if err := json.Unmarshal(rec.Data[appv1alpha1.ReleaseRecordPodTemplateKey], &result.template); err != nil {
		return nil, fmt.Errorf("decode release %d template: %w", generation, err)
	}
	result.storedAdopted = rec.Data[appv1alpha1.ReleaseRecordAdoptedSpecKey]
	return result, nil
}

// specFromTemplate recovers the record's spec from the pod template generation
// ran with: its variables, its Secret sources' names, its health check path and
// a cron's command. liveConfigurationRecord reads it when the serving release's
// record is missing, which recordReleasePodTemplate writes after the template.
func (rec *runtimeConfigRecord) specFromTemplate(app *appv1alpha1.App, generation int64) {
	if app.Spec.Type == appv1alpha1.TypeCronJob {
		rec.spec.Command = new("")
	}
	for _, c := range rec.template.Spec.Containers {
		if c.Name != appContainerName {
			continue
		}
		for _, env := range c.Env {
			if env.Name == portEnvName {
				continue
			}
			v := appv1alpha1.EnvVar{Name: env.Name, Value: env.Value}
			if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
				ref := env.ValueFrom.SecretKeyRef
				v.ValueFrom = &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: ref.Name, Key: ref.Key}}
			}
			rec.spec.Env = append(rec.spec.Env, v)
		}
		for _, from := range c.EnvFrom {
			if from.SecretRef == nil {
				continue
			}
			source := historicalSourceName(app, from.SecretRef.Name, generation)
			if strings.HasPrefix(source, app.Name+"-") {
				rec.spec.EnvFromSecret = source
			} else {
				rec.spec.EnvFromSecrets = append(rec.spec.EnvFromSecrets, source)
			}
		}
		rec.spec.HealthCheckPath = probedHealthCheckPath(c)
		if app.Spec.Type == appv1alpha1.TypeCronJob && len(c.Command) == 3 && c.Command[1] == "-c" {
			rec.spec.Command = new(c.Command[2])
		}
	}
	for _, volume := range rec.template.Spec.Volumes {
		if volume.Name != secretFilesVolumeName || volume.Projected == nil {
			continue
		}
		for _, from := range volume.Projected.Sources {
			if from.Secret != nil {
				rec.spec.FilesFromSecrets = append(rec.spec.FilesFromSecrets, historicalSourceName(app, from.Secret.Name, generation))
			}
		}
	}
	rec.spec.Version = 1
}

// probedHealthCheckPath reads the health-check path a container was projected
// with back from its readiness probe (healthCheckHandler's inverse): "" for the
// TCP or any-open-port check, the GET path for HTTP, and nil when it carries
// no probe at all.
func probedHealthCheckPath(c corev1.Container) *string {
	switch {
	case c.ReadinessProbe == nil:
		return nil
	case c.ReadinessProbe.HTTPGet != nil:
		return new(c.ReadinessProbe.HTTPGet.Path)
	case c.ReadinessProbe.Exec != nil:
		if path, _, _, ok := healthProbeExecArgs(c.ReadinessProbe.Exec); ok {
			return new(path)
		}
		if healthProbeChecksOpenPort(c.ReadinessProbe.Exec) {
			return new("") // Render's default check, as the TCP probe (w4/m350)
		}
		return nil
	case c.ReadinessProbe.TCPSocket != nil:
		return new("")
	}
	return nil
}

// historicalSourceName also handles the pre-scoping group snapshots retained by
// legacy Apps. New records store the exact source membership directly.
func historicalSourceName(app *appv1alpha1.App, name string, generation int64) string {
	source := strings.TrimSuffix(name, appv1alpha1.ReleaseSnapshotSuffix+strconv.FormatInt(generation, 10))
	if source != app.Name+"-env" && source != app.Name+"-files" {
		source = strings.TrimPrefix(source, app.Name+"-")
	}
	return source
}

func (r *AppReconciler) ensureSelectedReleaseConfig(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) error {
	rec, err := r.readRuntimeConfigRecord(ctx, app, ref.Generation)
	if apierrors.IsNotFound(err) {
		rec, err = r.readRuntimeConfigRecord(ctx, app, ref.SourceGeneration)
		if err != nil {
			return fmt.Errorf("read selected release %d: %w", ref.SourceGeneration, err)
		}
		if err := r.copySelectedSources(ctx, app, ref, rec); err != nil {
			return err
		}
		// A Restart or rollback reads the store's connection strings as they
		// are now, as its pods did when they named the store's Secret.
		if err := r.copyKeyValueLinks(ctx, app, rec.spec.Env, ref.Generation); err != nil {
			return err
		}
		// The selection's recorded settings, as bex-api read them: the port
		// and pre-deploy step this pass already serves from (App.RuntimeSpec).
		rec.spec.Runtime = ref.Runtime
		// And the registry binding it pulls with (w8/m529), so a Restart of
		// this release reads it back from this release's own record.
		rec.spec.Registry = ref.Registry
		// The selection's own spec, for its pin to render once a newer deploy
		// clears it from the saved spec (heldReleaseView, w4/661).
		if desiredAppReleaseIdentity(app.Spec).release == app.Status.ReleaseFingerprint {
			rec.adoptedIfAbsent = &app.Spec
		}
		// And it runs the selected release's image, built from that release's
		// build settings, not the saved ones (w32/058).
		rec.selected = true
		if err := r.writeRuntimeConfigRecord(ctx, app, ref.Generation, rec); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	// The persisted record is the commit point. On retry its copies are reused;
	// changed saved/group values cannot rewrite an already selected release.
	app.Status.ConfigSnapshotGeneration = ref.Generation
	effectiveApp := rec.projectRuntimeApp(app)
	for _, source := range releaseConfigSources(effectiveApp) {
		if _, err := r.readMaterializedConfiguration(ctx, effectiveApp, source); err != nil {
			return err
		}
	}
	return updateStatusIfChanged(ctx, r.Client, app)
}

// Compare values as well as source names: saved Secret contents can change
// without changing any App spec field. Every selected copy must still exist;
// an optional envFrom must not turn a missing snapshot into a silent empty env.
func (r *AppReconciler) savedConfigurationDiffers(ctx context.Context, saved, runtime *appv1alpha1.App) (bool, error) {
	different := !equality.Semantic.DeepEqual(releaseRecordSpec(saved), releaseRecordSpec(runtime))
	for _, source := range releaseConfigSources(runtime) {
		snapshot, err := r.readMaterializedConfiguration(ctx, runtime, source)
		if err != nil {
			return false, err
		}
		current := &corev1.Secret{}
		err = r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: saved.Namespace, Name: source}, current)
		if err != nil && !apierrors.IsNotFound(err) {
			return false, err
		}
		if !maps.EqualFunc(snapshot.Data, current.Data, bytes.Equal) {
			different = true
		}
	}
	return different, nil
}

func (r *AppReconciler) readMaterializedConfiguration(ctx context.Context, app *appv1alpha1.App, source string) (*corev1.Secret, error) {
	snapshot := &corev1.Secret{}
	if err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: snapshotOrSource(app, source)}, snapshot); err != nil {
		return nil, fmt.Errorf("read materialized configuration %s: %w", source, err)
	}
	return snapshot, nil
}

func (r *AppReconciler) copySelectedSources(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference, rec *runtimeConfigRecord) error {
	var err error
	rec.spec.EnvFromSecrets, err = r.copySelectedSourceList(ctx, app, ref, rec, rec.spec.EnvFromSecrets)
	if err != nil {
		return err
	}
	if rec.spec.EnvFromSecret != "" {
		if _, err := r.copySelectedSource(ctx, app, ref, rec, rec.spec.EnvFromSecret); err != nil {
			return err
		}
	}
	rec.spec.FilesFromSecrets, err = r.copySelectedSourceList(ctx, app, ref, rec, rec.spec.FilesFromSecrets)
	return err
}

func (r *AppReconciler) copySelectedSourceList(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference, rec *runtimeConfigRecord, sources []string) ([]string, error) {
	out := make([]string, 0, len(sources))
	for _, source := range sources {
		exists, err := r.copySelectedSource(ctx, app, ref, rec, source)
		if err != nil {
			return nil, err
		}
		if exists {
			out = append(out, source)
		}
	}
	return out, nil
}

func (r *AppReconciler) copySelectedSource(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference, rec *runtimeConfigRecord, source string) (bool, error) {
	destination := appv1alpha1.AppReleaseSnapshotName(app.Name, source, ref.Generation)
	existing := &corev1.Secret{}
	err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: destination}, existing)
	if err == nil {
		return true, nil
	}
	if !apierrors.IsNotFound(err) {
		return false, err
	}
	name := selectedSourceName(app, ref, rec, source)
	selected := &corev1.Secret{}
	if err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, selected); err != nil {
		// Rollback uses current values from the target's surviving associations.
		// A restart uses its exact snapshots even if the shared source was deleted.
		if apierrors.IsNotFound(err) && !ref.PreserveGroupValues && !strings.HasPrefix(source, app.Name+"-") {
			return false, nil
		}
		return false, fmt.Errorf("read selected configuration %s: %w", name, err)
	}
	if err := r.createReleaseSnapshot(ctx, app, source, ref.Generation, selected); err != nil {
		return false, err
	}
	return true, nil
}

// createReleaseSnapshot writes app's copy of src, read as source, for release
// gen, keeping a copy that already exists.
func (r *AppReconciler) createReleaseSnapshot(ctx context.Context, app *appv1alpha1.App, source string, gen int64, src *corev1.Secret) error {
	if err := r.refuseReleaseCopy(source, src); err != nil {
		return err
	}
	snapshot := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.AppReleaseSnapshotName(app.Name, source, gen), Namespace: app.Namespace,
		Labels: map[string]string{appv1alpha1.ReleaseSnapshotOfLabel: k8sname.Fit(source), appv1alpha1.ReleaseSnapshotGenerationLabel: strconv.FormatInt(gen, 10)}}, Type: src.Type, Data: src.DeepCopy().Data}
	stampSnapshotSize(snapshot)
	if err := controllerutil.SetControllerReference(app, snapshot, r.Scheme); err != nil {
		return err
	}
	if err := r.uncachedSecretClient().Create(ctx, snapshot); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

func selectedSourceName(app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference, rec *runtimeConfigRecord, source string) string {
	if !ref.PreserveGroupValues && !strings.HasPrefix(source, app.Name+"-") {
		return source
	}
	// The recorded references are authoritative for legacy unscoped copies.
	for _, c := range rec.template.Spec.Containers {
		for _, from := range c.EnvFrom {
			if from.SecretRef != nil && historicalSourceName(app, from.SecretRef.Name, ref.SourceGeneration) == source {
				return from.SecretRef.Name
			}
		}
	}
	for _, volume := range rec.template.Spec.Volumes {
		if volume.Name != secretFilesVolumeName || volume.Projected == nil {
			continue
		}
		for _, from := range volume.Projected.Sources {
			if from.Secret != nil && historicalSourceName(app, from.Secret.Name, ref.SourceGeneration) == source {
				return from.Secret.Name
			}
		}
	}
	return appv1alpha1.AppReleaseSnapshotName(app.Name, source, ref.SourceGeneration)
}

func (r *AppReconciler) selectedRuntimeApp(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, error) {
	runtime, _, err := r.selectedRuntimeAppFrom(ctx, app)
	return runtime, err
}

// selectedRuntimeAppFrom is selectedRuntimeApp with the record it projects
// (runtimeRecord): nil when the pass renders the saved spec.
func (r *AppReconciler) selectedRuntimeAppFrom(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, *runtimeConfigRecord, error) {
	rec, err := r.runtimeRecord(ctx, app)
	if err != nil {
		return nil, nil, err
	}
	if rec == nil {
		runtime, err := r.retainReleaseSources(ctx, app)
		return runtime, nil, err
	}
	return rec.projectRuntimeApp(app), rec, nil
}

// runtimeRecord is the record this pass renders the release from: a held
// release's adoption record, or a selected release's (Restart, rollback,
// environment reuse). nil renders the saved spec.
func (r *AppReconciler) runtimeRecord(ctx context.Context, app *appv1alpha1.App) (*runtimeConfigRecord, error) {
	if rec, err := r.heldReleaseRecord(ctx, app); err != nil || rec != nil {
		return rec, err
	}
	ref := app.ActiveReleaseConfig()
	if ref == nil || ref.SourceGeneration == 0 || canceledOverServed(app) {
		return nil, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, ref.Generation)
	if apierrors.IsNotFound(err) && selectionHaltedBeforeDispatch(app) {
		// The selection never reached its commit point: its image read was
		// refused or waits on the registry (a rollback to a tag, w4/m432). The
		// held serving release renders as a refused override's does (w32/m419).
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read materialized release %d: %w", ref.Generation, err)
	}
	return rec, nil
}

// selectionHaltedBeforeDispatch reports that the current release stopped at
// its image metadata read, before ensureSelectedReleaseConfig ran: a recorded
// refusal (imageReadFailureRecorded) or a registry wait (imageRegistryWait).
func selectionHaltedBeforeDispatch(app *appv1alpha1.App) bool {
	if imageReadFailureRecorded(app) {
		return true
	}
	return registryWaitReady(app) != nil
}

// heldReleaseRecord is the record a held release (heldRelease) renders from:
// the settings captured when it was adopted. It is nil for any other release,
// and for a held one adopted before those records existed, which keeps
// projecting the saved spec.
func (r *AppReconciler) heldReleaseRecord(ctx context.Context, app *appv1alpha1.App) (*runtimeConfigRecord, error) {
	if !heldRelease(app) {
		return nil, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, app.Status.ReleaseGeneration)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read held release %d: %w", app.Status.ReleaseGeneration, err)
	}
	return rec, nil
}

// projectRuntimeApp is app running the release rec records. A native cron
// keeps its saved command, which each run reads whatever release serves
// (appv1alpha1.CronCommandOperational, w10/m866): a Restart or rollback
// brings back the build, environment and start command of the release it
// selects, and a command edit still reaches the next run. The instance count
// and autoscaling stay the saved ones: Render's rollback "Uses the service's
// current saved configuration" for both (render.com/docs/rollbacks, read
// 2026-12-21, w41/005).
func (rec *runtimeConfigRecord) projectRuntimeApp(app *appv1alpha1.App) *appv1alpha1.App {
	effectiveApp := app.DeepCopy()
	effectiveApp.Spec.StartCommand = rec.spec.StartCommand
	if rec.spec.Command != nil && !appv1alpha1.CronCommandOperational(app.Spec) {
		effectiveApp.Spec.Command = *rec.spec.Command
	}
	if rec.spec.HealthCheckPath != nil {
		effectiveApp.Spec.HealthCheckPath = *rec.spec.HealthCheckPath
	}
	effectiveApp.Spec.Env = rec.spec.Env
	rec.spec.Runtime.ApplyTo(&effectiveApp.Spec)
	rec.spec.Registry.ApplyTo(&effectiveApp.Spec)
	rec.applySources(effectiveApp)
	return effectiveApp
}

// selectedRuntime is selectedRuntimeApp for the two command projections, plus
// the launch recorded for the artifact this release runs when that artifact can
// predate the saved source: a selected release (Restart, rollback, environment
// reuse), or the served artifact a staged source switch keeps running. A native
// artifact rolled back after a switch to an image keeps its baked launch, and an
// image one after a switch back to Git its shell launch (w4/m202).
func (r *AppReconciler) selectedRuntime(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, launchMode, error) {
	if rec, err := r.runtimeRecord(ctx, app); err != nil || rec != nil {
		if err != nil {
			return nil, launchUnknown, err
		}
		return rec.projectRuntimeApp(app), rec.launch(app), nil
	}
	// A held release on its view runs its own new artifact, not the served one
	// a staged source switch keeps (w8/m121).
	runtime, err := r.retainReleaseSources(ctx, app)
	if err != nil || !sourceUpdatePending(app) || canceledOverServed(app) || heldReleaseViewed(ctx, app) {
		return runtime, launchUnknown, err
	}
	launch, err := r.servedLaunch(ctx, app)
	if err != nil {
		return nil, launchUnknown, err
	}
	return runtime, launch, nil
}

// servedLaunch is the launch the served release's record shows: launchUnknown
// when nothing has served or its record is gone.
func (r *AppReconciler) servedLaunch(ctx context.Context, app *appv1alpha1.App) (launchMode, error) {
	rec, err := r.servedRecord(ctx, app)
	if err != nil || rec == nil {
		return launchUnknown, err
	}
	return rec.launch(app), nil
}

// servedRecord is the served release's record: nil when nothing has served or
// its record is gone.
func (r *AppReconciler) servedRecord(ctx context.Context, app *appv1alpha1.App) (*runtimeConfigRecord, error) {
	served := successfulReleaseGeneration(app)
	if served <= 0 {
		return nil, nil
	}
	rec, err := r.readRuntimeConfigRecord(ctx, app, served)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read served release %d: %w", served, err)
	}
	return rec, nil
}

// selectedLaunch is selectedRuntime with the launch a Deployment or CronJob
// projects: a release with no recorded launch that deploys its build source's
// current native build starts as launchNativeArgs (w2/m254 t017), and so does
// one that reruns a native service's served build (servedBuildRerunLaunch).
func (r *AppReconciler) selectedLaunch(ctx context.Context, app *appv1alpha1.App) (*appv1alpha1.App, launchMode, error) {
	runtime, launch, err := r.selectedRuntime(ctx, app)
	if err != nil || launch != launchUnknown {
		return runtime, launch, err
	}
	if r.linkedToNativeSource(ctx, app) {
		return runtime, launchNativeArgs, nil
	}
	launch, err = r.servedBuildRerunLaunch(ctx, app)
	return runtime, launch, err
}

// servedBuildRerun is the selection of a release that reruns a repo-backed
// service's served build with its saved settings: the image-only selection an
// environment "Save and deploy" or an environment group's deploy writes
// (w4/m180, w4/708). nil for any other release.
func servedBuildRerun(app *appv1alpha1.App) *appv1alpha1.ReleaseConfigReference {
	ref := app.ActiveReleaseConfig()
	if ref == nil || ref.SourceGeneration != 0 || ref.Image == "" || ref.StaticPrefix != "" ||
		app.Spec.Repo == "" || canceledOverServed(app) {
		return nil
	}
	return ref
}

// reusedBuild is the image of an earlier release's build that a release of a
// repo-backed service runs because it changes no build input and selects no
// image: a Settings save of a health check path or a shutdown delay. "" for
// any other release. One that built its own image is told by the image's tag,
// so the passes of most services read no other release's record.
func reusedBuild(app *appv1alpha1.App) string {
	image := app.Status.ArtifactImage
	if app.ActiveReleaseConfig() != nil || app.Spec.Repo == "" || app.Spec.Image != "" || app.Spec.Type == appv1alpha1.TypeStaticSite ||
		canceledOverServed(app) || app.Status.ArtifactFingerprint != app.Status.ReleaseArtifactFingerprint {
		return ""
	}
	if _, _, tag, _, _ := registry.ParseImageRef(image); tag == appv1alpha1.BuildRevision(app.Status.ReleaseGeneration) {
		return ""
	}
	return image
}

// servedBuildRecord is the served release's record when the current release
// runs that release's build: it selects it (servedBuildRerun) or reuses it
// (reusedBuild). nil for any other release.
func (r *AppReconciler) servedBuildRecord(ctx context.Context, app *appv1alpha1.App) (*runtimeConfigRecord, error) {
	image := reusedBuild(app)
	if ref := servedBuildRerun(app); ref != nil && ref.Generation == app.Status.ReleaseGeneration {
		image = ref.Image
	}
	if image == "" {
		return nil, nil
	}
	rec, err := r.servedRecord(ctx, app)
	if err != nil || rec == nil || appContainerImage(rec.template) != image {
		return nil, err
	}
	return rec, nil
}

// rerunBuildSettings is the build settings of the image the current release
// runs when that is the served release's build (servedBuildRecord): the ones
// the served release's record names. Render's "Save and deploy" deploys the
// existing build, so a build command, branch or root directory saved since
// that build applies at the next deploy that builds
// (render.com/docs/configure-environment-variables). The rerun's own record
// carries them once written, and so does a release that runs the same build
// after it (w34-routine/642). ok is false for any other release, and for a
// served record that names no build settings or only an older form of them:
// the release then names the saved ones, as before (w32/060).
func (r *AppReconciler) rerunBuildSettings(ctx context.Context, app *appv1alpha1.App) (built string, ok bool, err error) {
	rec, err := r.servedBuildRecord(ctx, app)
	if err != nil || rec == nil || !strings.HasPrefix(rec.spec.BuildSettingsFingerprint, buildSettingsIdentityVersion+":") {
		return "", false, err
	}
	return rec.spec.BuildSettingsFingerprint, true, nil
}

// servedBuildRerunLaunch is the launch of a release that reruns a native
// service's served build with its saved settings (servedBuildRerun). That
// image's CMD is the start command it was built with, so the release passes
// its own start command to the image's entrypoint (launchNativeArgs), as a
// build source's image does. Render's "Save and deploy" redeploys the existing
// build, which runs the saved start command (w32/048).
//
// A release that reuses that build with no selection (reusedBuild) runs the
// same image, so it passes its start command too when the served release did,
// or ran another one (w34-routine/642).
//
// Two releases keep their launch. One already rendered keeps the launch its
// record shows, so an operator upgrade re-templates no running release. And
// only an artifact the served release ran with a native launch qualifies: a
// Docker image still served after a staged switch to a native runtime keeps
// the builder's decision. launchUnknown otherwise.
func (r *AppReconciler) servedBuildRerunLaunch(ctx context.Context, app *appv1alpha1.App) (launchMode, error) {
	if effectiveBuilder(app.Spec) != build.BuilderNative {
		return launchUnknown, nil
	}
	ref := servedBuildRerun(app)
	if ref == nil {
		return r.reusedBuildLaunch(ctx, app)
	}
	if launch, rendered, err := r.renderedLaunch(ctx, app, ref.Generation); err != nil || rendered {
		return launch, err
	}
	launch, err := r.servedLaunch(ctx, app)
	if err != nil || (launch != launchImage && launch != launchNativeArgs) {
		return launchUnknown, err
	}
	return launchNativeArgs, nil
}

// reusedBuildLaunch is servedBuildRerunLaunch for a release that selects
// nothing.
func (r *AppReconciler) reusedBuildLaunch(ctx context.Context, app *appv1alpha1.App) (launchMode, error) {
	served, err := r.servedBuildRecord(ctx, app)
	if err != nil || served == nil {
		return launchUnknown, err
	}
	launch := served.launch(app)
	if launch != launchNativeArgs && (launch != launchImage || served.spec.StartCommand == app.Spec.StartCommand) {
		return launchUnknown, nil
	}
	launch, rendered, err := r.renderedLaunch(ctx, app, app.Status.ReleaseGeneration)
	if err != nil || (rendered && launch != launchNativeArgs) {
		return launchUnknown, err
	}
	return launchNativeArgs, nil
}

// renderedLaunch is the launch generation's own record shows. rendered is
// false until the release has a pod template.
func (r *AppReconciler) renderedLaunch(ctx context.Context, app *appv1alpha1.App, generation int64) (launch launchMode, rendered bool, err error) {
	own, err := r.readRuntimeConfigRecord(ctx, app, generation)
	if err != nil || appContainerImage(own.template) == "" {
		return launchUnknown, false, client.IgnoreNotFound(err)
	}
	return own.launch(app), true, nil
}

// launch reads how the release launched its StartCommand back from its recorded
// app container: through the shell, or by the artifact's own entrypoint.
// launchUnknown when the record cannot tell: no template, no StartCommand, or
// a command-less container running the saved prebuilt image, which operators
// before w4/m202, or before w1/301 for its pinned digest, also recorded for an
// image that kept native build settings.
// A cron Command that took precedence is read the same way (commandLaunch).
func (rec *runtimeConfigRecord) launch(app *appv1alpha1.App) launchMode {
	if rec.spec.Command != nil && *rec.spec.Command != "" {
		return rec.commandLaunch(*rec.spec.Command)
	}
	if rec.spec.StartCommand == "" {
		return launchUnknown
	}
	for _, c := range rec.template.Spec.Containers {
		if c.Name != appContainerName {
			continue
		}
		switch {
		case len(c.Command) == 0 && slices.Equal(c.Args, nativeStartArgs(rec.spec.StartCommand)):
			return launchNativeArgs
		case len(c.Command) == 0 && runsPrebuiltImage(app, c.Image):
			return launchUnknown
		case len(c.Command) == 0:
			return launchImage
		case shellLaunched(c.Command, rec.spec.StartCommand):
			return launchShell
		}
	}
	return launchUnknown
}

// commandLaunch is how the release's cron ran its own command: as arguments to
// a native image's entrypoint (w8/350) or through the shell, so a rollback
// across a runtime change runs that image as it ran. A record from before
// w8/350 shows the shell for a native image too, which still runs there.
func (rec *runtimeConfigRecord) commandLaunch(command string) launchMode {
	for _, c := range rec.template.Spec.Containers {
		switch {
		case c.Name != appContainerName:
		case len(c.Command) == 0 && slices.Equal(c.Args, nativeStartArgs(command)):
			return launchNativeArgs
		case shellLaunched(c.Command, command):
			return launchShell
		}
	}
	return launchUnknown
}

// shellLaunched reports whether argv runs command through the shell, as this
// operator or one before it launched it.
func shellLaunched(argv []string, command string) bool {
	return slices.Equal(argv, shellCommand(command)) ||
		slices.Equal(argv, rawShellCommand(command)) ||
		slices.Equal(argv, legacyShellCommand(command))
}

func (rec *runtimeConfigRecord) applySources(app *appv1alpha1.App) {
	app.Spec.EnvFromSecret = rec.spec.EnvFromSecret
	app.Spec.EnvFromSecrets = rec.spec.EnvFromSecrets
	app.Spec.FilesFromSecrets = rec.spec.FilesFromSecrets
	delete(app.Annotations, appv1alpha1.PendingEnvSecretAnnotation)
	delete(app.Annotations, appv1alpha1.PendingFilesSecretAnnotation)
}

func releaseRecordSpec(app *appv1alpha1.App) appv1alpha1.ReleaseRecordSpec {
	files := slices.Clone(app.Spec.FilesFromSecrets)
	if name := app.Annotations[appv1alpha1.PendingFilesSecretAnnotation]; name != "" && !slices.Contains(files, name) {
		files = append(files, name)
	}
	return appv1alpha1.ReleaseRecordSpec{Version: 1, StartCommand: app.Spec.StartCommand, Command: new(app.Spec.Command),
		HealthCheckPath: new(app.Spec.HealthCheckPath), Env: app.Spec.Env,
		EnvFromSecret: runtimeEnvSecret(app), EnvFromSecrets: app.Spec.EnvFromSecrets, FilesFromSecrets: files,
		Runtime: app.Spec.RuntimeSettings(), Registry: app.Spec.RegistryBinding()}
}

// releaseRuntimeSpec is the spec this pass serves its port from: the
// selected release's recorded settings for a Restart or rollback
// (App.RuntimeSpec, w4/m433), the saved spec for any other release. A cancel
// settling back onto the served release restores that release's own template
// and keeps the saved port it always used.
func releaseRuntimeSpec(app *appv1alpha1.App) appv1alpha1.AppSpec {
	if canceledOverServed(app) {
		return app.Spec
	}
	return app.RuntimeSpec()
}

// writeRuntimeConfigRecord stores record for generation, stamped with the saved
// settings (settings and build settings fingerprints) app holds as it is
// written. A selected record keeps the build settings of the image it runs,
// and its settings fingerprint names them with its own recorded settings and
// the saved plan and disk (selectedSettingsFingerprint, w32/058, w32/060). One
// whose target's record predates build settings knows none, and names the
// saved settings, as before.
func (r *AppReconciler) writeRuntimeConfigRecord(ctx context.Context, app *appv1alpha1.App, generation int64, record *runtimeConfigRecord) error {
	switch built := record.spec.BuildSettingsFingerprint; {
	case !record.selected:
		record.spec.SettingsFingerprint = releaseSettingsFingerprint(app.Spec)
		record.spec.BuildSettingsFingerprint = buildSettingsFingerprint(app.Spec)
	case built != "":
		record.spec.SettingsFingerprint = selectedSettingsFingerprint(record.projectRuntimeApp(app).Spec, built)
	default:
		record.spec.SettingsFingerprint = releaseSettingsFingerprint(app.Spec)
	}
	return r.persistRuntimeConfigRecord(ctx, app, generation, record)
}

// persistRuntimeConfigRecord stores record for generation with the stamps it
// already carries.
func (r *AppReconciler) persistRuntimeConfigRecord(ctx context.Context, app *appv1alpha1.App, generation int64, record *runtimeConfigRecord) error {
	raw, err := json.Marshal(record.template)
	if err != nil {
		return err
	}
	spec, err := json.Marshal(record.spec)
	if err != nil {
		return err
	}
	var adopted []byte
	if record.adopted != nil {
		if adopted, err = json.Marshal(record.adopted); err != nil {
			return err
		}
	}
	rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(app.Name, generation), Namespace: app.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.uncachedSecretClient(), rec, func() error {
		if rec.Labels == nil {
			rec.Labels = map[string]string{}
		}
		rec.Labels[appv1alpha1.ReleaseSnapshotOfLabel] = appv1alpha1.ReleaseRecordOf(app.Name)
		rec.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel] = strconv.FormatInt(generation, 10)
		data := map[string][]byte{appv1alpha1.ReleaseRecordPodTemplateKey: raw, appv1alpha1.ReleaseRecordSpecKey: spec}
		if adopted == nil {
			adopted = rec.Data[appv1alpha1.ReleaseRecordAdoptedSpecKey]
		}
		if adopted == nil && record.adoptedIfAbsent != nil {
			var err error
			if adopted, err = json.Marshal(record.adoptedIfAbsent); err != nil {
				return err
			}
		}
		if adopted != nil {
			data[appv1alpha1.ReleaseRecordAdoptedSpecKey] = adopted
		}
		rec.Data = data
		stampSnapshotSize(rec)
		metav1.SetMetaDataAnnotation(&rec.ObjectMeta, snapshotImageAnnotation, appContainerImage(record.template))
		return controllerutil.SetControllerReference(app, rec, r.Scheme)
	})
	return err
}
