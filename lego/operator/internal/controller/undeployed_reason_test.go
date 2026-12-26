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
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestUndeployedChangesReason is w4/414: the reason names the actual cause —
// a per-deploy image override is not a saved change, a rollback keeps the
// historical meaning, and any genuine saved difference wins as saved.
func TestUndeployedChangesReason(t *testing.T) {
	appWithRef := func(ref *appv1alpha1.ReleaseConfigReference) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
			Spec:       appv1alpha1.AppSpec{Image: "img:v1", ReleaseConfig: ref},
			Status:     appv1alpha1.AppStatus{ReleaseGeneration: 3},
		}
	}
	override := &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: "img:v2"}
	rollback := &appv1alpha1.ReleaseConfigReference{Generation: 3, SourceGeneration: 1, Image: "img:v0"}

	for _, tc := range []struct {
		name      string
		app       *appv1alpha1.App
		different bool
		imageOnly bool
		want      string
	}{
		{"no difference", appWithRef(override), false, false, ""},
		{"override only", appWithRef(override), true, true, appv1alpha1.UndeployedReasonImageOverride},
		{"override plus a saved change", appWithRef(override), true, false, appv1alpha1.UndeployedReasonSaved},
		{"rollback to an older image", appWithRef(rollback), true, true, appv1alpha1.UndeployedReasonHistoricalRelease},
		{"plain saved change", appWithRef(nil), true, false, appv1alpha1.UndeployedReasonSaved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := undeployedChangesReason(tc.app, tc.different, tc.imageOnly); got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// w34-routine/648: while an image deploy rolls out over another one, nothing
// saved is on its way, so the service page goes on naming the image that runs
// and does not say that saved changes go live. A setting saved with it does.
func TestAnImageDeployOverAnotherAppliesNoSavedChange(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: snapshotTestNS, UID: "web-uid", Generation: 3, Labels: map[string]string{labelWorkspace: snapshotTestNS},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}},
		Spec: appv1alpha1.AppSpec{Image: "img:v1", Port: 3000, Replicas: 1,
			ReleaseConfig: &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: "img:v9"}},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-2", ReleaseGeneration: 3, SelectedReleaseGeneration: 3, ConfigSnapshotGeneration: 2},
	}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithStatusSubresource(app).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	for release, image := range map[int64]string{2: "img:v8", 3: "img:v9"} {
		served := app.DeepCopy()
		served.Status.ReleaseGeneration = release
		dep := &appsv1.Deployment{}
		applyDeploymentSpec(dep, served, deploymentParams{image: image, port: 3000, replicas: 1})
		if err := r.recordReleasePodTemplate(ctx, served, dep.Spec.Template); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when, reason string, applying bool) {
		t.Helper()
		key := client.ObjectKeyFromObject(app)
		if _, err := r.reconcileSavedConfigurationStatus(ctx, ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
		if err := cl.Get(ctx, key, app); err != nil {
			t.Fatal(err)
		}
		if got, want := savedConfigurationStatusOf(&app.Status), (savedConfigurationStatus{true, applying, reason}); got != want {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	check("an image deploy over another", appv1alpha1.UndeployedReasonImageOverride, false)

	app.Spec.ReleaseConfig = nil
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: app.Namespace, Name: appv1alpha1.ReleaseRecordName(app.Name, 3)}}); err != nil {
		t.Fatal(err)
	}
	check("a standard deploy over an image deploy", appv1alpha1.UndeployedReasonSaved, true)
}
