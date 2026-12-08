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
	"slices"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func inFlightPendingScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func adoptedInFlightApp() *appv1alpha1.App {
	app := nativeEnvApp("web", nil, "")
	app.Spec.Repo = "https://github.com/bex-co/hello"
	app.Spec.Branch = "main"
	app.Spec.Builder = "dockerfile"
	app.Spec.Port = 3000
	app.Spec.PreDeployCommand = "echo migrate"
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ReleaseGeneration = 1
	app.Status.ReleaseFingerprint = desiredAppReleaseIdentity(app.Spec).release
	return app
}

// w3-routine/219: an App adopted without env vars or secret files must keep
// building and running pre-deploy cleanly when a first env var or secret file
// is staged and a newer release is queued behind it. Before the fix,
// withViewedRelease left the newer PendingEnvSecretAnnotation on app while
// inFlightRelease set ConfigSnapshotGeneration=1, making snapshotOrSource
// require a non-existent <app>-env-r1 Secret and aborting the healthy build.
func TestHeldInFlightReleaseIgnoresPostAdoptionPendingSecrets(t *testing.T) {
	ctx := context.Background()
	app := adoptedInFlightApp()
	scheme := inFlightPendingScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, Mode: ModeKubernetes}

	if err := r.recordAdoptedRelease(ctx, app); err != nil {
		t.Fatalf("recordAdoptedRelease: %v", err)
	}
	adoptedView := *app.Spec.DeepCopy()

	// Later "Save, rebuild, and deploy" creates web-env/web-files, stages
	// pending annotations, and queues gen 2 while gen 1 is still building.
	for _, s := range []*corev1.Secret{
		envSecret("default", "web-env", map[string]string{"QA_REPRO_VAR": "repro-value", "BP_JVM_VERSION": "21"}),
		envSecret("default", "web-files", map[string]string{"cert.pem": "new-cert"}),
	} {
		if err := cl.Create(ctx, s); err != nil {
			t.Fatalf("create %s: %v", s.Name, err)
		}
	}
	app.Annotations = map[string]string{
		appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
		appv1alpha1.PendingFilesSecretAnnotation: "web-files",
	}
	app.Spec.RestartedAt = "2026-12-08T08:10:57Z"

	viewCtx := withViewedRelease(ctx, app, adoptedView)

	release, err := r.inFlightRelease(viewCtx, app)
	if err != nil {
		t.Fatalf("inFlightRelease: %v", err)
	}
	if release.Status.ConfigSnapshotGeneration != 1 {
		t.Fatalf("ConfigSnapshotGeneration = %d, want 1", release.Status.ConfigSnapshotGeneration)
	}
	if sources := envFromSources(release); len(sources) != 0 {
		t.Fatalf("envFromSources(inFlightRelease) = %+v, want none", sources)
	}
	if files := secretFileSources(release); len(files) != 0 {
		t.Fatalf("secretFileSources(inFlightRelease) = %v, want none", files)
	}

	name, rev, err := r.projectNativeBuildEnv(viewCtx, app, "bex-build", nil, nil)
	if err != nil {
		t.Fatalf("projectNativeBuildEnv failed on held release: %v", err)
	}
	if name != "" || rev != build.NativeEnvNoneRevision {
		t.Fatalf("projectNativeBuildEnv = (%q, %q), want (%q, %q)", name, rev, "", build.NativeEnvNoneRevision)
	}

	fileNames, fileData, err := r.projectNativeBuildFiles(viewCtx, app, "bex-build")
	if err != nil {
		t.Fatalf("projectNativeBuildFiles: %v", err)
	}
	if len(fileNames) != 0 || len(fileData) != 0 {
		t.Fatalf("projectNativeBuildFiles = (%v, %v), want empty", fileNames, fileData)
	}

	bpEnv, err := r.projectBuildpackBuildEnv(viewCtx, app, nil)
	if err != nil {
		t.Fatalf("projectBuildpackBuildEnv: %v", err)
	}
	if len(bpEnv) != 0 {
		t.Fatalf("projectBuildpackBuildEnv = %+v, want empty", bpEnv)
	}

	if _, _, err := r.reconcilePreDeploy(viewCtx, app, "registry.example/web:gen-1", 3000); err != nil {
		t.Fatalf("reconcilePreDeploy: %v", err)
	}
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs); err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs.Items) != 1 {
		t.Fatalf("expected 1 pre-deploy job, got %d", len(jobs.Items))
	}
	podSpec := jobs.Items[0].Spec.Template.Spec
	if len(podSpec.Containers[0].EnvFrom) != 0 {
		t.Fatalf("pre-deploy EnvFrom = %+v, want none", podSpec.Containers[0].EnvFrom)
	}
	if len(podSpec.Volumes) != 0 {
		t.Fatalf("pre-deploy Volumes = %+v, want none", podSpec.Volumes)
	}
}

// w3-routine/219 sibling leak: a pure "Save only" adding the first env var or
// secret file while gen 1 is in PhaseBuilding (no spec change, viewedRelease ==
// false) must neither fail gen 1 nor leak the newly staged Secret into gen 1's
// build env, build files, buildpack env, pre-deploy step, or PORT resolution.
func TestSaveOnlyPendingSecretsDoNotLeakIntoInFlightBuild(t *testing.T) {
	ctx := context.Background()
	app := adoptedInFlightApp()
	scheme := inFlightPendingScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, Mode: ModeKubernetes}

	if err := r.recordAdoptedRelease(ctx, app); err != nil {
		t.Fatalf("recordAdoptedRelease: %v", err)
	}

	// Pure "Save only": spec unchanged (viewedRelease == false), pending annotations added.
	for _, s := range []*corev1.Secret{
		envSecret("default", "web-env", map[string]string{
			"LEAKED":         "secret-value",
			"BP_JVM_VERSION": "21",
			"PORT":           "9090",
		}),
		envSecret("default", "web-files", map[string]string{"leaked.pem": "secret-file"}),
	} {
		if err := cl.Create(ctx, s); err != nil {
			t.Fatalf("create %s: %v", s.Name, err)
		}
	}
	app.Annotations = map[string]string{
		appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
		appv1alpha1.PendingFilesSecretAnnotation: "web-files",
	}

	name, rev, err := r.projectNativeBuildEnv(ctx, app, "bex-build", nil, nil)
	if err != nil {
		t.Fatalf("projectNativeBuildEnv: %v", err)
	}
	if name != "" || rev != build.NativeEnvNoneRevision {
		t.Fatalf("save-only env leaked into build: (%q, %q)", name, rev)
	}

	fileNames, fileData, err := r.projectNativeBuildFiles(ctx, app, "bex-build")
	if err != nil {
		t.Fatalf("projectNativeBuildFiles: %v", err)
	}
	if len(fileNames) != 0 || len(fileData) != 0 {
		t.Fatalf("save-only files leaked into build: (%v, %v)", fileNames, fileData)
	}

	bpEnv, err := r.projectBuildpackBuildEnv(ctx, app, nil)
	if err != nil {
		t.Fatalf("projectBuildpackBuildEnv: %v", err)
	}
	if len(bpEnv) != 0 {
		t.Fatalf("save-only BP_* leaked into buildpack build: %+v", bpEnv)
	}

	port, err := r.envPort(ctx, app, 3000)
	if err != nil {
		t.Fatalf("envPort: %v", err)
	}
	if port != 3000 {
		t.Fatalf("save-only PORT leaked into in-flight release: got %d, want 3000", port)
	}

	if _, _, err := r.reconcilePreDeploy(ctx, app, "registry.example/web:gen-1", 3000); err != nil {
		t.Fatalf("reconcilePreDeploy: %v", err)
	}
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs); err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs.Items) != 1 {
		t.Fatalf("expected 1 pre-deploy job, got %d", len(jobs.Items))
	}
	podSpec := jobs.Items[0].Spec.Template.Spec
	if len(podSpec.Containers[0].EnvFrom) != 0 || len(podSpec.Volumes) != 0 {
		t.Fatalf("save-only sources leaked into pre-deploy job: envFrom=%+v volumes=%+v",
			podSpec.Containers[0].EnvFrom, podSpec.Volumes)
	}
}

// Control: when PendingEnvSecretAnnotation / PendingFilesSecretAnnotation were
// already present BEFORE gen 1 was adopted, recordAdoptedRelease snapshotted
// <app>-env-r1 and <app>-files-r1 and recorded them on rec-1. Even when a newer
// release later activates Spec.EnvFromSecret / Spec.FilesFromSecrets and clears
// the pending annotations, gen 1's held view must keep reading its own -r1
// snapshots at build and runtime.
func TestHeldReleaseAdoptedWithPendingSecretsKeepsItsSnapshots(t *testing.T) {
	ctx := context.Background()
	app := adoptedInFlightApp()
	app.Annotations = map[string]string{
		appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
		appv1alpha1.PendingFilesSecretAnnotation: "web-files",
	}
	scheme := inFlightPendingScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithObjects(
		app,
		envSecret("default", "web-env", map[string]string{"FOO": "gen1"}),
		envSecret("default", "web-files", map[string]string{"cert.pem": "gen1-cert"}),
	).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, Mode: ModeKubernetes}

	if err := r.recordAdoptedRelease(ctx, app); err != nil {
		t.Fatalf("recordAdoptedRelease: %v", err)
	}
	adoptedView := *app.Spec.DeepCopy()

	// Gen 2 mutates the live Secrets, promotes the pending refs to spec, and
	// clears both pending annotations while gen 1 is still building.
	for name, data := range map[string]map[string][]byte{
		"web-env":   {"FOO": []byte("gen2")},
		"web-files": {"cert.pem": []byte("gen2-cert")},
	} {
		var s corev1.Secret
		if err := cl.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &s); err != nil {
			t.Fatalf("get %s: %v", name, err)
		}
		s.Data = data
		if err := cl.Update(ctx, &s); err != nil {
			t.Fatalf("update %s: %v", name, err)
		}
	}
	app.Spec.EnvFromSecret = "web-env"
	app.Spec.FilesFromSecrets = []string{"web-files"}
	app.Spec.RestartedAt = "2026-12-08T08:11:00Z"
	app.Annotations = nil

	viewCtx := withViewedRelease(ctx, app, adoptedView)

	envName, _, err := r.projectNativeBuildEnv(viewCtx, app, "bex-build", nil, nil)
	if err != nil {
		t.Fatalf("projectNativeBuildEnv: %v", err)
	}
	merged := readSecret(t, cl, "bex-build", envName)
	if got := string(merged.Data["FOO"]); got != "gen1" {
		t.Fatalf("build env FOO = %q, want %q from web-env-r1", got, "gen1")
	}

	_, fileData, err := r.projectNativeBuildFiles(viewCtx, app, "bex-build")
	if err != nil {
		t.Fatalf("projectNativeBuildFiles: %v", err)
	}
	if got := string(fileData["cert.pem"]); got != "gen1-cert" {
		t.Fatalf("build file cert.pem = %q, want %q from web-files-r1", got, "gen1-cert")
	}

	// Runtime projection retains gen 1's adopted sources too even though the
	// pending annotations were already cleared by gen 2.
	retained, err := r.retainReleaseSources(viewCtx, app)
	if err != nil {
		t.Fatalf("retainReleaseSources: %v", err)
	}
	if retained.Spec.EnvFromSecret != "web-env" || !slices.Equal(retained.Spec.FilesFromSecrets, []string{"web-files"}) {
		t.Fatalf("retainReleaseSources sources = env:%q files:%v, want web-env / [web-files]",
			retained.Spec.EnvFromSecret, retained.Spec.FilesFromSecrets)
	}
}

// Control: protected Secret references in PendingEnvSecretAnnotation /
// PendingFilesSecretAnnotation are still rejected even while a held release is
// active on its viewed spec.
func TestRejectProtectedPendingSecretRefsDuringHeldReleaseView(t *testing.T) {
	ctx := context.Background()
	for _, annot := range []string{
		appv1alpha1.PendingEnvSecretAnnotation,
		appv1alpha1.PendingFilesSecretAnnotation,
	} {
		t.Run(annot, func(t *testing.T) {
			app := adoptedInFlightApp()
			protected := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "bex-tenant-postgres",
					Namespace: "default",
					Labels:    map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
				},
			}
			scheme := inFlightPendingScheme(t)
			cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).WithObjects(app, protected).Build()
			r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, Mode: ModeKubernetes}
			if err := r.recordAdoptedRelease(ctx, app); err != nil {
				t.Fatalf("recordAdoptedRelease: %v", err)
			}
			adoptedView := *app.Spec.DeepCopy()
			app.Annotations = map[string]string{annot: "bex-tenant-postgres"}
			app.Spec.RestartedAt = "2026-12-08T08:11:00Z"

			viewCtx := withViewedRelease(ctx, app, adoptedView)
			if err := r.rejectProtectedSecretRefs(viewCtx, app); err == nil {
				t.Fatalf("rejectProtectedSecretRefs(%s=bex-tenant-postgres) = nil, want rejection", annot)
			}
		})
	}
}
