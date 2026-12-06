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
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func assertRunningReplicas(t *testing.T, cl client.Client, app *appv1alpha1.App, want *int32) {
	t.Helper()
	var stored appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if want == nil {
		if stored.Status.RunningReplicas != nil {
			t.Fatalf("RunningReplicas = %d, want nil", *stored.Status.RunningReplicas)
		}
		return
	}
	if stored.Status.RunningReplicas == nil || *stored.Status.RunningReplicas != *want {
		t.Fatalf("RunningReplicas = %v, want %d", stored.Status.RunningReplicas, *want)
	}
}

func TestRunningReplicasAutoscaledWebService(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
		Spec: appv1alpha1.AppSpec{
			Type:     appv1alpha1.TypeWebService,
			Image:    "nginx:1",
			Port:     3000,
			Replicas: 1,
			Tier:     "starter",
			Autoscaling: &appv1alpha1.AutoscalingSpec{
				Enabled:          true,
				MinReplicas:      1,
				MaxReplicas:      6,
				TargetCPUPercent: new(int32(60)),
			},
		},
		Status: appv1alpha1.AppStatus{ReleaseGeneration: 1},
	}
	dep := settledDeployment(app, 4, "rev-1")
	dep.Generation = 2
	dep.Status.ObservedGeneration = 2
	dep.Status.UpdatedReplicas = 4
	dep.Status.AvailableReplicas = 4
	pods := []client.Object{
		app, dep,
		makeTestPod("web-1", map[string]string{labelApp: "web", labelRevision: "rev-1"}, true, false),
		makeTestPod("web-2", map[string]string{labelApp: "web", labelRevision: "rev-1"}, true, false),
		makeTestPod("web-3", map[string]string{labelApp: "web", labelRevision: "rev-1"}, true, false),
		makeTestPod("web-4", map[string]string{labelApp: "web", labelRevision: "rev-1"}, true, false),
	}
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
		WithObjects(pods...).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	_, halt, err := r.reportKubernetesRunning(ctx, app, dep, "nginx:1", nil, true, 4, 3000)
	if err != nil || halt {
		t.Fatalf("reportKubernetesRunning: halt=%v err=%v", halt, err)
	}
	assertRunningReplicas(t, cl, app, new(int32(4)))
	if app.Spec.Replicas != 1 {
		t.Fatalf("Spec.Replicas = %d, want 1", app.Spec.Replicas)
	}
}

func TestRunningReplicasParkedAndFailed(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		auto bool
	}{
		{"suspended", false},
		{"auto-hibernated", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2, Suspended: !tc.auto},
				Status:     appv1alpha1.AppStatus{RunningReplicas: new(int32(2))},
			}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
				WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			if _, err := r.parkKubernetes(ctx, app, "nginx:1", nil, tc.auto, false); err != nil {
				t.Fatalf("parkKubernetes: %v", err)
			}
			assertRunningReplicas(t, cl, app, new(int32(0)))
		})
	}

	t.Run("failed first release", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 2},
		}
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, err := r.holdFailedFirstRelease(ctx, app); err != nil {
			t.Fatalf("holdFailedFirstRelease: %v", err)
		}
		assertRunningReplicas(t, cl, app, new(int32(0)))
	})
}

func TestRunningReplicasWorkerAndHeldRelease(t *testing.T) {
	ctx := context.Background()

	t.Run("background worker running and suspended", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "worker", Namespace: "default", Generation: 1},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: "busybox:1", Replicas: 1},
			Status:     appv1alpha1.AppStatus{ReleaseGeneration: 1},
		}
		dep := settledDeployment(app, 3, "rev-1")
		dep.Generation = 1
		dep.Status.ObservedGeneration = 1
		dep.Status.UpdatedReplicas = 3
		dep.Status.AvailableReplicas = 3
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(
				app, dep,
				makeTestPod("w-1", map[string]string{labelApp: "worker", labelRevision: "rev-1"}, true, false),
				makeTestPod("w-2", map[string]string{labelApp: "worker", labelRevision: "rev-1"}, true, false),
				makeTestPod("w-3", map[string]string{labelApp: "worker", labelRevision: "rev-1"}, true, false),
			).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

		if _, err := r.reconcileWorkerStatus(ctx, app, "busybox:1", dep, 3); err != nil {
			t.Fatalf("reconcileWorkerStatus running: %v", err)
		}
		assertRunningReplicas(t, cl, app, new(int32(3)))

		var stored appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
			t.Fatal(err)
		}
		stored.Spec.Suspended = true
		if err := cl.Update(ctx, &stored); err != nil {
			t.Fatal(err)
		}
		if _, err := r.reconcileWorkerStatus(ctx, &stored, "busybox:1", dep, 0); err != nil {
			t.Fatalf("reconcileWorkerStatus suspended: %v", err)
		}
		assertRunningReplicas(t, cl, app, new(int32(0)))
	})

	t.Run("held release updates runningReplicas from serving prior deployment", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "held-worker", Namespace: "default", Generation: 2},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: "busybox:2", Replicas: 1},
			Status: appv1alpha1.AppStatus{
				Phase:           appv1alpha1.PhaseRunning,
				ActiveRevision:  "rev-1",
				Image:           "busybox:1",
				RunningReplicas: new(int32(1)),
			},
		}
		dep := settledDeployment(app, 3, "rev-1")
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(app, dep).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

		plan := replicaPlan{
			replicas: 3,
			prior:    &priorRelease{dep: dep},
		}
		if _, err := r.settleHeldRuntime(ctx, app, plan, "", 0); err != nil {
			t.Fatalf("settleHeldRuntime: %v", err)
		}
		assertRunningReplicas(t, cl, app, new(int32(3)))
	})
}

func TestRunningReplicasNonInstanceAndRolloutProgress(t *testing.T) {
	ctx := context.Background()

	t.Run("static_site, cron_job, and build_source leave RunningReplicas nil", func(t *testing.T) {
		for _, typ := range []string{appv1alpha1.TypeStaticSite, appv1alpha1.TypeCronJob, appv1alpha1.TypeBuildSource} {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "non-instance", Namespace: "default", Generation: 1},
				Spec:       appv1alpha1.AppSpec{Type: typ},
				Status:     appv1alpha1.AppStatus{RunningReplicas: new(int32(2))},
			}
			if !setRunningReplicas(app, 2) || app.Status.RunningReplicas != nil {
				t.Fatalf("%s: expected clearing stale RunningReplicas to nil", typ)
			}
			if setRunningReplicas(app, 0) {
				t.Fatalf("%s: expected second call to report no change", typ)
			}
		}

		site := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "default", Generation: 1},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Suspended: true},
		}
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(site).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, err := r.hibernated(ctx, site, "img:1", []string{"site.example.com"}, reasonSuspended, "suspended"); err != nil {
			t.Fatalf("static site hibernated: %v", err)
		}
		assertRunningReplicas(t, cl, site, nil)
	})

	t.Run("rollout progress stamps live ready replicas during scale-up", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Replicas: 1},
			Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1", ReleaseGeneration: 1},
		}
		dep := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 2},
			Spec: appsv1.DeploymentSpec{
				Replicas: new(int32(4)),
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: "web"}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: "web", labelRevision: "rev-1"}},
				},
			},
			Status: appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 4, ReadyReplicas: 2},
		}
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(app, dep).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, err := r.reportRolloutProgress(ctx, app, dep, 4, 3000, "scaling"); err != nil {
			t.Fatalf("reportRolloutProgress: %v", err)
		}
		assertRunningReplicas(t, cl, app, new(int32(2)))
	})
}
