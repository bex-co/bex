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
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func rollbackRebaseScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

func nativeRollbackApp(targetImage string, rollbackGen, sourceGen int64, builder, runtimeName string, rebaseFlag bool) *appv1alpha1.App {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web",
			Namespace: "default",
			Labels:    map[string]string{"app.bex.co/workspace": "tea-w1"},
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "3",
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:         appv1alpha1.TypeWebService,
			Repo:         "https://github.com/example/app",
			Builder:      builder,
			Runtime:      runtimeName,
			BuildCommand: "npm ci",
			StartCommand: "npm start",
			ReleaseConfig: &appv1alpha1.ReleaseConfigReference{
				Generation:       rollbackGen,
				SourceGeneration: sourceGen,
				Image:            targetImage,
				RebaseNativeBase: rebaseFlag,
			},
		},
		Status: appv1alpha1.AppStatus{
			ReleaseGeneration:         rollbackGen,
			SelectedReleaseGeneration: rollbackGen,
		},
	}
	return app
}

func TestResolveDeployImageNativeRollbackRebasesIdempotentlyWithoutBuildJob(t *testing.T) {
	scheme := rollbackRebaseScheme(t)
	host := "zot.local:5000"
	oldDigest := "sha256:" + strings.Repeat("1", 64)
	newDigest := "sha256:" + strings.Repeat("2", 64)
	targetImage := host + "/tea-w1/web:gen-1@" + oldDigest
	rebasedImage := host + "/tea-w1/web:gen-3@" + newDigest

	app := nativeRollbackApp(targetImage, 3, 1, build.BuilderNative, "node", true)
	adopted, _ := json.Marshal(appv1alpha1.AppSpec{
		Repo:         "https://github.com/example/app",
		Builder:      build.BuilderNative,
		Runtime:      "node",
		StartCommand: "node old.js",
	})
	recSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      appv1alpha1.ReleaseRecordName(app.Name, 1),
			Namespace: app.Namespace,
		},
		Data: map[string][]byte{
			appv1alpha1.ReleaseRecordAdoptedSpecKey: adopted,
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, recSecret).WithStatusSubresource(app).Build()

	var calls atomic.Int32
	r := &AppReconciler{
		Client:     cl,
		Scheme:     scheme,
		Mode:       ModeKubernetes,
		Registry:   host,
		HTTPClient: &http.Client{},
		nativeRollbackRebase: func(_ context.Context, opts build.RebaseNativeOptions) build.RebaseNativeResult {
			calls.Add(1)
			if opts.TargetImage != targetImage || opts.DestTag != "gen-3" {
				t.Errorf("unexpected rebase opts: %+v", opts)
			}
			return build.RebaseNativeResult{
				Image:   rebasedImage,
				Digest:  newDigest,
				Applied: true,
				Reason:  build.RebaseReasonRebased,
				Note:    "Using current Node 24.22.3 runtime base for rollback",
			}
		},
	}

	decision := appReleaseDecision{desired: desiredAppReleaseIdentity(app.Spec)}
	got1, _, halted, err := r.resolveDeployImage(context.Background(), app, decision, 10000)
	if err != nil || halted {
		t.Fatalf("pass 1: err=%v halted=%v", err, halted)
	}
	if got1 != rebasedImage {
		t.Fatalf("pass 1 image = %q, want %q", got1, rebasedImage)
	}
	if app.Status.RollbackRuntime == nil || app.Status.RollbackRuntime.Generation != 3 ||
		app.Status.RollbackRuntime.Message != "Using current Node 24.22.3 runtime base for rollback" {
		t.Fatalf("unexpected RollbackRuntime: %+v", app.Status.RollbackRuntime)
	}

	// Pass 2 on the same rollback generation must reuse Status.ArtifactImage without rebasing again.
	got2, _, halted, err := r.resolveDeployImage(context.Background(), app, decision, 10000)
	if err != nil || halted {
		t.Fatalf("pass 2: err=%v halted=%v", err, halted)
	}
	if got2 != rebasedImage {
		t.Fatalf("pass 2 image = %q, want %q", got2, rebasedImage)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected exactly 1 rebase call across 2 reconcile passes, got %d", calls.Load())
	}

	// No build Job may ever be created for a rollback.
	var jobs batchv1.JobList
	if err := cl.List(context.Background(), &jobs, client.InNamespace(app.Namespace)); err != nil {
		t.Fatal(err)
	}
	if len(jobs.Items) != 0 {
		t.Fatalf("rollback must not create a build Job, found %d", len(jobs.Items))
	}
}

func TestResolveDeployImageSkipsRebaseForNonNativeAndNonRollback(t *testing.T) {
	scheme := rollbackRebaseScheme(t)
	host := "zot.local:5000"
	digest := "sha256:" + strings.Repeat("a", 64)
	ownImage := host + "/tea-w1/web:gen-1@" + digest
	externalImage := "docker.io/library/nginx@" + digest

	dockerAdopted, _ := json.Marshal(appv1alpha1.AppSpec{
		Repo:    "https://github.com/example/app",
		Builder: build.BuilderDockerfile,
	})

	for _, tc := range []struct {
		name        string
		image       string
		builder     string
		runtimeName string
		rebaseFlag  bool
		adoptedSpec []byte
	}{
		{
			name:        "docker rollback stays byte-for-byte unchanged",
			image:       ownImage,
			builder:     build.BuilderDockerfile,
			runtimeName: "",
			rebaseFlag:  true,
		},
		{
			name:        "native service rolling back to historical docker deploy stays unchanged",
			image:       ownImage,
			builder:     build.BuilderNative,
			runtimeName: "node",
			rebaseFlag:  true,
			adoptedSpec: dockerAdopted,
		},
		{
			name:        "image-backed rollback stays byte-for-byte unchanged",
			image:       externalImage,
			builder:     "",
			runtimeName: "",
			rebaseFlag:  true,
		},
		{
			name:        "restart or deploy_only leaves RebaseNativeBase false and skips rebase",
			image:       ownImage,
			builder:     build.BuilderNative,
			runtimeName: "node",
			rebaseFlag:  false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := nativeRollbackApp(tc.image, 3, 1, tc.builder, tc.runtimeName, tc.rebaseFlag)
			objs := []client.Object{app}
			if len(tc.adoptedSpec) > 0 {
				objs = append(objs, &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      appv1alpha1.ReleaseRecordName(app.Name, 1),
						Namespace: app.Namespace,
					},
					Data: map[string][]byte{appv1alpha1.ReleaseRecordAdoptedSpecKey: tc.adoptedSpec},
				})
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).WithStatusSubresource(app).Build()

			var registryHits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				registryHits.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer srv.Close()

			var rebaseCalls atomic.Int32
			r := &AppReconciler{
				Client:     cl,
				Scheme:     scheme,
				Mode:       ModeKubernetes,
				Registry:   host,
				HTTPClient: srv.Client(),
				nativeRollbackRebase: func(_ context.Context, _ build.RebaseNativeOptions) build.RebaseNativeResult {
					rebaseCalls.Add(1)
					return build.RebaseNativeResult{}
				},
			}
			decision := appReleaseDecision{desired: desiredAppReleaseIdentity(app.Spec)}
			got, _, halted, err := r.resolveDeployImage(context.Background(), app, decision, 10000)
			if err != nil || halted {
				t.Fatalf("resolveDeployImage: err=%v halted=%v", err, halted)
			}
			if got != tc.image {
				t.Fatalf("image = %q, want %q unchanged", got, tc.image)
			}
			if app.Status.RollbackRuntime != nil {
				t.Fatalf("expected nil RollbackRuntime, got %+v", app.Status.RollbackRuntime)
			}
			if rebaseCalls.Load() != 0 || registryHits.Load() != 0 {
				t.Fatalf("expected zero rebase/registry calls, got rebase=%d registry=%d", rebaseCalls.Load(), registryHits.Load())
			}
		})
	}
}

func TestResolveDeployImageSigningEnabledFallsBackWithClearNote(t *testing.T) {
	scheme := rollbackRebaseScheme(t)
	host := "zot.local:5000"
	targetImage := host + "/tea-w1/web:gen-1@sha256:" + strings.Repeat("b", 64)
	app := nativeRollbackApp(targetImage, 3, 1, build.BuilderNative, "node", true)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()

	r := &AppReconciler{
		Client:              cl,
		Scheme:              scheme,
		Mode:                ModeKubernetes,
		Registry:            host,
		HTTPClient:          &http.Client{},
		TenantSignKeySecret: "cosign-key",
	}
	decision := appReleaseDecision{desired: desiredAppReleaseIdentity(app.Spec)}
	got, _, halted, err := r.resolveDeployImage(context.Background(), app, decision, 10000)
	if err != nil || halted {
		t.Fatalf("resolveDeployImage: err=%v halted=%v", err, halted)
	}
	if got != targetImage {
		t.Fatalf("signed rollback must keep target image %q, got %q", targetImage, got)
	}
	if app.Status.RollbackRuntime == nil || !strings.Contains(app.Status.RollbackRuntime.Message, "image signing is enabled") {
		t.Fatalf("unexpected signing fallback note: %+v", app.Status.RollbackRuntime)
	}
}
