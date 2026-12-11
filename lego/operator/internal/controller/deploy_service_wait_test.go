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
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/189: a Blueprint service whose environment references sibling services of
// the same sync via fromService (like langfuse reading langfuse-clickhouse and
// langfuse-minio, or temporal-worker reading temporal-history) must wait for
// every referenced sibling's first deploy to go live before starting its own
// release.
func TestDeployServiceWaitHoldsImageServiceUntilDependenciesAreLive(t *testing.T) {
	ctx := context.Background()
	const (
		ws          = "tea-langfuselangfuselang"
		consumerID  = "srv-langfuse"
		firstDepID  = "srv-clickhouse"
		secondDepID = "srv-minio"
	)
	consumer := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: consumerID, Namespace: ws, UID: "uid-langfuse", Generation: 1,
			Labels: map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "1",
				appv1alpha1.AnnotationWaitForServices:   firstDepID + "," + secondDepID,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "docker.io/langfuse/langfuse:4",
			Type:  appv1alpha1.TypeWebService,
			Port:  3000,
		},
	}
	firstDep := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: firstDepID, Namespace: ws, Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "clickhouse:25.12", Type: appv1alpha1.TypePrivateService, Port: 8123},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}
	secondDep := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: secondDepID, Namespace: ws, Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "minio:latest", Type: appv1alpha1.TypeWebService, Port: 9000},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhasePending},
	}

	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(consumer, firstDep, secondDep).
		WithObjects(consumer, firstDep, secondDep).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: consumerID}}
	depKey := client.ObjectKey{Namespace: ws, Name: consumerID}

	// Pass 1 stamps the finalizer; pass 2 hits deployServiceGate waiting on firstDep.
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("finalizer pass: %v", err)
	}
	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("reconcile while first dependency deploying: %v", err)
	}
	if res.RequeueAfter != deployDatastoreWaitRequeue {
		t.Fatalf("requeue = %v, want %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	if err := cl.Get(ctx, depKey, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Deployment created while first dependency is not live: err = %v", err)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	wantFirstMsg := "Waiting for linked service " + firstDepID + " to go live"
	if got.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != appv1alpha1.ReasonServicePending || ready.Message != wantFirstMsg {
		t.Fatalf("status = phase %q ready %+v, want Deploying/%s %q", got.Status.Phase, ready, appv1alpha1.ReasonServicePending, wantFirstMsg)
	}
	requireReleaseHeldWithoutStart(t, &got)

	// First dependency goes live while second is still pending -> still held, now naming secondDep.
	firstDep.Status.Phase = appv1alpha1.PhaseRunning
	firstDep.Status.ActiveRevision = "rev-1"
	if err := cl.Status().Update(ctx, firstDep); err != nil {
		t.Fatal(err)
	}
	res, err = r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("reconcile while second dependency pending: %v", err)
	}
	if res.RequeueAfter != deployDatastoreWaitRequeue {
		t.Fatalf("requeue while second dependency pending = %v, want %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	if err := cl.Get(ctx, depKey, &appsv1.Deployment{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Deployment created while second dependency is not live: err = %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready = meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	wantSecondMsg := "Waiting for linked service " + secondDepID + " to go live"
	if ready == nil || ready.Reason != appv1alpha1.ReasonServicePending || ready.Message != wantSecondMsg {
		t.Fatalf("ready = %+v, want %s / %q", ready, appv1alpha1.ReasonServicePending, wantSecondMsg)
	}

	// Second dependency goes live -> Deployment is now created and rollout starts.
	secondDep.Status.Phase = appv1alpha1.PhaseRunning
	secondDep.Status.ActiveRevision = "rev-1"
	if err := cl.Status().Update(ctx, secondDep); err != nil {
		t.Fatal(err)
	}
	left := time.Now()
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("reconcile after dependencies live: %v", err)
	}
	var dep appsv1.Deployment
	if err := cl.Get(ctx, depKey, &dep); err != nil {
		t.Fatalf("expected Deployment once dependencies are live: %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	requireReleaseStartedSince(t, &got, left)
}

// w6/189: a source-built Blueprint service (such as temporal-worker waiting on
// temporal-history) holds before starting its build while its referenced
// sibling has not served yet, and proceeds once the sibling goes live.
func TestSourceBuildWaitsForLinkedServiceBeforeBuilding(t *testing.T) {
	ctx := context.Background()
	const (
		ws        = "tea-temporaltemporaltemp"
		workerID  = "srv-temporal-worker"
		historyID = "srv-temporal-history"
	)
	worker := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: workerID, Namespace: ws, UID: "uid-worker", Generation: 1,
			Labels: map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "1",
				appv1alpha1.AnnotationWaitForServices:   historyID,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Repo:    "https://github.com/render-examples/temporal",
			Builder: build.BuilderDockerfile,
			Type:    appv1alpha1.TypePrivateService,
		},
	}
	history := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: historyID, Namespace: ws, Generation: 1},
		Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/render-examples/temporal", Type: appv1alpha1.TypePrivateService},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding},
	}

	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(worker, history).
		WithObjects(worker, history).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	_, _, wait, err := r.prepareSourceBuildEnv(ctx, worker, ws, build.BuilderDockerfile)
	if err != nil {
		t.Fatalf("prepareSourceBuildEnv while history building: %v", err)
	}
	wantWait := "Waiting for linked service " + historyID + " to go live before building"
	if wait != wantWait {
		t.Fatalf("wait = %q, want %q", wait, wantWait)
	}

	// Buildpack builds also honor linked-service ordering.
	_, _, bpWait, err := r.prepareSourceBuildEnv(ctx, worker, ws, build.BuilderBuildpack)
	if err != nil {
		t.Fatalf("prepareSourceBuildEnv(buildpack) while history building: %v", err)
	}
	if bpWait != wantWait {
		t.Fatalf("buildpack wait = %q, want %q", bpWait, wantWait)
	}

	// Once history goes live, wait clears.
	history.Status.Phase = appv1alpha1.PhaseRunning
	history.Status.ActiveRevision = "rev-1"
	if err := cl.Status().Update(ctx, history); err != nil {
		t.Fatal(err)
	}
	_, _, wait, err = r.prepareSourceBuildEnv(ctx, worker, ws, build.BuilderDockerfile)
	if err != nil {
		t.Fatalf("prepareSourceBuildEnv after history live: %v", err)
	}
	if wait != "" {
		t.Fatalf("wait after history live = %q, want empty", wait)
	}
}

// A target service that has already served (even if later redeploying or
// hibernated), failed, was canceled, is suspended, or was deleted never blocks
// a consumer; neither does a self-reference or an already-settled consumer.
func TestDeployServiceWaitNonBlockingCases(t *testing.T) {
	ctx := context.Background()
	const ws = "tea-nonblocksvcnonblocks"

	baseConsumer := func() *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-consumer", Namespace: ws, UID: "uid-c", Generation: 1,
				Annotations: map[string]string{
					appv1alpha1.AnnotationReleaseGeneration: "1",
					appv1alpha1.AnnotationWaitForServices:   "srv-target",
				},
			},
			Spec: appv1alpha1.AppSpec{Image: "app:1", Type: appv1alpha1.TypeWebService, Port: 3000},
		}
	}

	cases := []struct {
		name     string
		consumer func(*appv1alpha1.App)
		target   *appv1alpha1.App
	}{
		{
			name: "target already served and now redeploying",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 2},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-1"},
			},
		},
		{
			name: "target already served and hibernated",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseHibernated, ActiveRevision: "rev-1"},
			},
		},
		{
			name: "target suspended",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Spec:       appv1alpha1.AppSpec{Suspended: true},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhasePending},
			},
		},
		{
			name: "target failed first deploy",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseFailed},
			},
		},
		{
			name: "target rollout condition failed on first deploy",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Status: appv1alpha1.AppStatus{
					Phase:             appv1alpha1.PhaseDeploying,
					ReleaseGeneration: 1,
					Conditions: []metav1.Condition{{
						Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse,
						Reason: "RolloutFailed", ObservedGeneration: 1,
					}},
				},
			},
		},
		{
			name: "target first deploy canceled",
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "srv-target", Namespace: ws, Generation: 1,
					Annotations: map[string]string{
						appv1alpha1.AnnotationReleaseGeneration:         "1",
						appv1alpha1.AnnotationCanceledReleaseGeneration: "1",
					},
				},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 1},
			},
		},
		{
			name:   "target deleted (NotFound)",
			target: nil,
		},
		{
			name: "self-reference ignored",
			consumer: func(a *appv1alpha1.App) {
				a.Annotations[appv1alpha1.AnnotationWaitForServices] = "srv-consumer"
			},
		},
		{
			name: "consumer suspended",
			consumer: func(a *appv1alpha1.App) {
				a.Spec.Suspended = true
			},
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
			},
		},
		{
			name: "consumer already serving current release",
			consumer: func(a *appv1alpha1.App) {
				a.Status.ActiveRevision = "rev-1"
				a.Status.ReleaseGeneration = 1
				a.Status.Image = "app:1"
			},
			target: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "srv-target", Namespace: ws, Generation: 1},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := baseConsumer()
			if tc.consumer != nil {
				tc.consumer(app)
			}
			objs := []client.Object{app}
			if tc.target != nil {
				objs = append(objs, tc.target)
			}
			cl := fake.NewClientBuilder().
				WithScheme(reachScheme(t)).
				WithStatusSubresource(objs...).
				WithObjects(objs...).
				Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			_, halted, err := r.deployServiceGate(ctx, app)
			if err != nil {
				t.Fatalf("deployServiceGate: %v", err)
			}
			if halted {
				t.Fatalf("expected deployServiceGate not to hold (%s)", tc.name)
			}
		})
	}
}

// When an existing serving App is updated by a Blueprint sync to depend on a
// newly created sibling service, deployServiceGate keeps the prior release's
// Deployment untouched while waiting for the new sibling to go live.
func TestDeployServiceWaitPreservesServingReleaseWhileNewSiblingStarts(t *testing.T) {
	ctx := context.Background()
	const (
		ws          = "tea-preservesvcpreserves"
		consumerID  = "srv-web"
		newTargetID = "srv-api"
	)
	one := int32(1)
	priorRev := "rev-1"
	consumer := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: consumerID, Namespace: ws, UID: "uid-web", Generation: 2,
			Finalizers: []string{finalizer},
			Labels:     map[string]string{labelWorkspace: ws},
			Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "2",
				appv1alpha1.AnnotationWaitForServices:   newTargetID,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "web:v2",
			Type:  appv1alpha1.TypeWebService,
			Port:  3000,
		},
		Status: appv1alpha1.AppStatus{
			Phase:             appv1alpha1.PhaseRunning,
			Image:             "web:v1",
			ActiveRevision:    priorRev,
			ReleaseGeneration: 1,
		},
	}
	priorDep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: consumerID, Namespace: ws},
		Spec: appsv1.DeploymentSpec{
			Replicas: &one,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: consumerID}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelApp: consumerID, labelRevision: priorRev}},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{Name: "app", Image: "web:v1"}},
				},
			},
		},
		Status: appsv1.DeploymentStatus{Replicas: 1, ReadyReplicas: 1},
	}
	priorSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: consumerID, Namespace: ws},
		Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3000}}},
	}
	target := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: newTargetID, Namespace: ws, Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "api:v1", Type: appv1alpha1.TypePrivateService, Port: 8080},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}

	cl := fake.NewClientBuilder().
		WithScheme(reachScheme(t)).
		WithStatusSubresource(consumer, target, priorDep).
		WithObjects(consumer, priorDep, priorSvc, target).
		Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: ws, Name: consumerID}}

	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("reconcile while target deploying: %v", err)
	}
	if res.RequeueAfter == 0 || res.RequeueAfter > deployDatastoreWaitRequeue {
		t.Fatalf("RequeueAfter = %v, want <= %v", res.RequeueAfter, deployDatastoreWaitRequeue)
	}
	var dep appsv1.Deployment
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ws, Name: consumerID}, &dep); err != nil {
		t.Fatal(err)
	}
	if got := dep.Spec.Template.Spec.Containers[0].Image; got != "web:v1" {
		t.Fatalf("Deployment image = %q, want prior serving release web:v1 untouched", got)
	}
	var got appv1alpha1.App
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
	if got.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Reason != appv1alpha1.ReasonServicePending {
		t.Fatalf("status = phase %q ready %+v, want Deploying/%s", got.Status.Phase, ready, appv1alpha1.ReasonServicePending)
	}
}
