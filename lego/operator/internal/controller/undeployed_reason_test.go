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
			if got := undeployedChangesReason(tc.app.ActiveReleaseConfig(), tc.different, tc.imageOnly); got != tc.want {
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

// w6/m1170: the reason is the serving release's. A rollback that was canceled
// or failed, or a standard deploy canceled over an override, never served, so
// a change saved since reads saved, and an earlier image override still
// serving reads image_override, though the App still names the deploy that
// ended. Before, they read historical_release after a rollback, and saved
// after the standard deploy.
func TestTheUndeployedReasonIsTheServingRelease(t *testing.T) {
	ctx := context.Background()
	rollback := &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: "img:v0"}
	override := &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: "img:v8"}
	command := func(s *appv1alpha1.AppSpec) { s.StartCommand = "./other" }
	for _, tc := range []struct {
		name     string
		serving  *appv1alpha1.ReleaseConfigReference // release 3's own selection
		ended    *appv1alpha1.ReleaseConfigReference // release 4's, which never served
		canceled bool                                // release 4 was canceled, else it failed
		saved    func(*appv1alpha1.AppSpec)          // a change saved since
		want     string
	}{
		{name: "a change saved after a canceled rollback", ended: rollback, canceled: true, saved: command, want: appv1alpha1.UndeployedReasonSaved},
		{name: "a change saved after a failed rollback", ended: rollback, saved: command, want: appv1alpha1.UndeployedReasonSaved},
		{name: "an override that still serves after a canceled rollback", serving: override, ended: rollback, canceled: true, want: appv1alpha1.UndeployedReasonImageOverride},
		{name: "an override that still serves after a failed rollback", serving: override, ended: rollback, want: appv1alpha1.UndeployedReasonImageOverride},
		{name: "an override that still serves after a canceled standard deploy", serving: override, canceled: true, want: appv1alpha1.UndeployedReasonImageOverride},
		// w34-routine/658: the release's own record of the values it runs has no plan.
		{name: "an override and a plan saved after a canceled rollback", serving: override, ended: rollback, canceled: true,
			saved: func(s *appv1alpha1.AppSpec) { s.Tier = "pro" }, want: appv1alpha1.UndeployedReasonSaved},
		{name: "an override and a change saved after a canceled rollback", serving: override, ended: rollback, canceled: true, saved: command, want: appv1alpha1.UndeployedReasonSaved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: snapshotTestNS, UID: "web-uid", Generation: 3, Labels: map[string]string{labelWorkspace: snapshotTestNS},
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}},
				Spec:   appv1alpha1.AppSpec{Image: "img:v1", Port: 3000, Replicas: 1, StartCommand: "./serve", ReleaseConfig: tc.serving},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-3", ReleaseGeneration: 3, ConfigSnapshotGeneration: 3},
			}
			image := "img:v1"
			if tc.serving != nil {
				app.Status.SelectedReleaseGeneration, image = 3, tc.serving.Image
			}
			cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithStatusSubresource(app).WithObjects(app).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			// Release 3 is adopted and served.
			if err := r.recordAdoptedRelease(ctx, app); err != nil {
				t.Fatal(err)
			}
			dep := &appsv1.Deployment{}
			applyDeploymentSpec(dep, app, deploymentParams{image: image, port: 3000, replicas: 1})
			if err := r.recordReleasePodTemplate(ctx, app, dep.Spec.Template); err != nil {
				t.Fatal(err)
			}
			// Then release 4 is requested and ends without serving.
			key := client.ObjectKeyFromObject(app)
			if err := cl.Get(ctx, key, app); err != nil {
				t.Fatal(err)
			}
			app.Generation = 4
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "4"
			if tc.canceled {
				app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "4"
			}
			app.Spec.ReleaseConfig = tc.ended
			if tc.saved != nil {
				tc.saved(&app.Spec)
			}
			if err := cl.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			if !tc.canceled {
				app.Status.Phase, app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration = appv1alpha1.PhaseFailed, 4, 4
				if err := cl.Status().Update(ctx, app); err != nil {
					t.Fatal(err)
				}
			}
			app = reconcileSavedConfiguration(t, r, app, true)
			if got, want := savedConfigurationStatusOf(&app.Status), (savedConfigurationStatus{true, false, tc.want}); got != want {
				t.Errorf("%+v, want %+v", got, want)
			}
		})
	}
}
