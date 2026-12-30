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
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m103: a first deploy whose Deployment hits ProgressDeadlineExceeded must
// leave Deploying — the deploy row already reads Failed while the service
// header used to contradict it forever.

func progressDeadlineDep(name string) *appsv1.Deployment {
	one := int32(1)
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", UID: "uid-dep"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &one,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": name, labelRevision: "rev-1"}},
			},
		},
		Status: appsv1.DeploymentStatus{
			Conditions: []appsv1.DeploymentCondition{{
				Type:   appsv1.DeploymentProgressing,
				Status: corev1.ConditionFalse,
				Reason: "ProgressDeadlineExceeded",
			}},
		},
	}
}

// servedReplicaSet is the ReplicaSet dep still retains for a served release: what
// a failed rollout over it is restored from when the release has no record.
func servedReplicaSet(dep *appsv1.Deployment, revision string) *appsv1.ReplicaSet {
	controller := true
	labels := map[string]string{"app": dep.Name, labelRevision: revision}
	return &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: dep.Name + "-served", Namespace: dep.Namespace, Labels: labels,
			OwnerReferences: []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "Deployment", Name: dep.Name, UID: dep.UID, Controller: &controller}},
		},
		Spec: appsv1.ReplicaSetSpec{Selector: dep.Spec.Selector, Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}}},
	}
}

func rolloutFailScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return scheme
}

func TestFirstDeployRolloutDeadlineSettlesFailedCrashLoop(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "registry.example/app:bad"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}
	dep := progressDeadlineDep(app.Name)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web-0", Namespace: "default",
			Labels: map[string]string{"app": "web", labelRevision: "rev-1"},
		},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name: "app",
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "CrashLoopBackOff", Message: "back-off restarting failed container",
			}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 127}},
		}}},
	}
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
		WithObjects(app, dep, pod).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
		t.Fatalf("reportRolloutProgress: %v", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.Phase != appv1alpha1.PhaseFailed {
		t.Fatalf("phase = %q, want %q — first-deploy crash-loop past the rollout budget", stored.Status.Phase, appv1alpha1.PhaseFailed)
	}
	ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
	// The deadline stops the release, so the diagnosis says so (w8/386).
	if ready == nil || ready.Reason != "CrashLoopBackOff" || !strings.Contains(ready.Message, "last exit code 127") ||
		!strings.Contains(ready.Message, appv1alpha1.CrashStallFailed) || strings.Contains(ready.Message, "restarting") {
		t.Fatalf("Ready = %+v, want CrashLoopBackOff diagnosis preserved for the deploy row as stopped", ready)
	}
	// w8/m146: the deadline and the container's exit are both on record.
	if f := stored.Status.RolloutFailure; f == nil || f.TimedOutSeconds != rolloutBudgetSeconds || f.ExitCode == nil || *f.ExitCode != 127 {
		t.Fatalf("rolloutFailure = %+v, want the %ds budget and exit 127", f, rolloutBudgetSeconds)
	}
}

func TestFirstDeployRolloutDeadlineSettlesFailedImagePull(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: "docker.io/traefik/whoami:v0-does-not-exist"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}
	dep := progressDeadlineDep(app.Name)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web-0", Namespace: "default",
			Labels: map[string]string{"app": "web", labelRevision: "rev-1"},
		},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name: "app",
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ImagePullBackOff", Message: `Back-off pulling image "docker.io/traefik/whoami:v0-does-not-exist"`,
			}},
		}}},
	}
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
		WithObjects(app, dep, pod).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
		t.Fatalf("reportRolloutProgress: %v", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.Phase != appv1alpha1.PhaseFailed {
		t.Fatalf("phase = %q, want %q — unpullable first image must settle Failed (18m observer class)", stored.Status.Phase, appv1alpha1.PhaseFailed)
	}
	ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Reason != "ImagePullBackOff" || !strings.Contains(ready.Message, "image pull failed") {
		t.Fatalf("Ready = %+v, want ImagePullBackOff diagnosis unchanged", ready)
	}
}

func TestRolloutDeadlineOverPriorReleaseStaysRunning(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
		Spec:       appv1alpha1.AppSpec{Image: "registry.example/app:bad"},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, Image: "registry.example/app:bad",
			ActiveRevision: "rev-2", ObservedGeneration: 2,
		},
	}
	dep := progressDeadlineDep(app.Name)
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
		WithObjects(app, dep).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
		t.Fatalf("reportRolloutProgress: %v", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.Phase != appv1alpha1.PhaseRunning {
		t.Fatalf("phase = %q, want %q — prior release keeps serving (w6/m124 control for rollouts)", stored.Status.Phase, appv1alpha1.PhaseRunning)
	}
	ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Status != metav1.ConditionTrue || ready.Reason != appv1alpha1.ReasonPriorReleaseServing {
		t.Fatalf("Ready = %+v, want True/PriorReleaseServing", ready)
	}
}

func TestRolloutDeadlineOverParkedPriorReleaseStaysHibernated(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
		Spec:       appv1alpha1.AppSpec{Image: "registry.example/app:bad"},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-2", ObservedGeneration: 2,
		},
	}
	zero := int32(0)
	dep := progressDeadlineDep(app.Name)
	dep.Spec.Replicas = &zero
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
		WithObjects(app, dep).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	if _, err := r.reportRolloutProgress(ctx, app, dep, 0, 3000, "waiting"); err != nil {
		t.Fatalf("reportRolloutProgress: %v", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.Phase != appv1alpha1.PhaseHibernated {
		t.Fatalf("phase = %q, want %q — parked prior release must not become Running", stored.Status.Phase, appv1alpha1.PhaseHibernated)
	}
}

func TestProgressDeadlineExceededHelper(t *testing.T) {
	if progressDeadlineExceeded(&appv1alpha1.App{}, nil) != nil {
		t.Fatal("nil dep must be false")
	}
	dep := progressDeadlineDep("x")
	if progressDeadlineExceeded(&appv1alpha1.App{}, dep) == nil {
		t.Fatal("want true for ProgressDeadlineExceeded")
	}
	dep.Status.Conditions[0].Status = corev1.ConditionTrue
	if progressDeadlineExceeded(&appv1alpha1.App{}, dep) != nil {
		t.Fatal("Progressing=True must not settle")
	}

	// w1/m179: a new template the controller has not observed yet still carries
	// the previous rollout's verdict, which says nothing about the new release.
	stale := progressDeadlineDep("x")
	stale.Generation, stale.Status.ObservedGeneration = 3, 2
	if progressDeadlineExceeded(&appv1alpha1.App{}, stale) != nil {
		t.Fatal("a verdict observed for an older template must not settle the new one")
	}
	stale.Status.ObservedGeneration = 3
	if progressDeadlineExceeded(&appv1alpha1.App{}, stale) == nil {
		t.Fatal("the verdict counts once the controller observed the current template")
	}
}

// w8/m44: over a release that had served, the failed rollout's diagnosis was
// dropped — Ready (rightly) describes the serving release, so the deploy row
// waited out bex-api's gate and closed "did not become healthy … check the
// service logs" 18 minutes in, for an image that was never pulled (and, sweep
// 39, for w4/m112's failing health check). The diagnosis now rides
// ConditionRollout, attributed to the failed release generation, and the Ready
// message names it.
func TestRolloutDeadlineOverPriorReleaseKeepsTheDiagnosis(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		state      corev1.ContainerState
		ready      bool
		wantReason string
		wantMsg    string
		wantCode   string // the deploy reason template the message parses as (w4/591)
	}{
		"image pull": {
			state: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
				Reason: "ImagePullBackOff", Message: `Back-off pulling image "docker.io/x/y:does-not-exist-999"`,
			}},
			wantReason: "ImagePullBackOff", wantMsg: "image pull failed: the image of this release could not be downloaded or unpacked",
		},
		"nothing diagnosed": {
			state:      corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			ready:      true,
			wantReason: "ProgressDeadlineExceeded", wantMsg: "Rollout did not become healthy within the progress deadline",
			wantCode: appv1alpha1.DeployReasonRolloutDeadline,
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
				Spec:       appv1alpha1.AppSpec{Image: "docker.io/x/y:does-not-exist-999"},
				Status: appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-2", ObservedGeneration: 2,
					ReleaseGeneration: 3,
				},
			}
			dep := progressDeadlineDep(app.Name)
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "web-3", Namespace: "default",
					Labels: map[string]string{"app": "web", labelRevision: "rev-3"}},
				Status: corev1.PodStatus{
					ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: tc.state, Ready: tc.ready}},
				},
			}
			if tc.ready {
				pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
			}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
				WithObjects(app, dep, pod, servedReplicaSet(dep, "rev-2")).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

			if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
				t.Fatalf("reportRolloutProgress: %v", err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Status.Phase != appv1alpha1.PhaseRunning {
				t.Fatalf("phase = %q, want Running — the prior release keeps serving", stored.Status.Phase)
			}
			rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout)
			if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.Reason != tc.wantReason ||
				!strings.HasPrefix(rollout.Message, tc.wantMsg) || rollout.ObservedGeneration != 3 {
				t.Fatalf("Rollout = %+v, want False/%s %q at release generation 3", rollout, tc.wantReason, tc.wantMsg)
			}
			if code, _, _ := appv1alpha1.ParseDeployReason(rollout.Message); tc.wantCode != "" && code != tc.wantCode {
				t.Fatalf("Rollout message %q parses as %q, want %s", rollout.Message, code, tc.wantCode)
			}
			ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
			if ready == nil || ready.Reason != appv1alpha1.ReasonPriorReleaseServing ||
				!strings.HasPrefix(ready.Message, "the latest rollout failed: "+tc.wantMsg) {
				t.Fatalf("Ready = %+v, want the diagnosis in the prior-release message", ready)
			}
		})
	}
}

func TestPermanentPullFailureSettlesBeforeRolloutDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, reason, message, revision string
		age                             time.Duration
		failed                          bool
	}{
		{"missing tag", "ErrImagePull", "rpc error: code = NotFound desc = manifest missing", "rev-1", 91 * time.Second, true},
		{"manifest unknown", "ImagePullBackOff", "manifest unknown", "rev-1", 91 * time.Second, true},
		{"unauthorized", "ErrImagePull", "unauthorized: authentication required", "rev-1", 91 * time.Second, true},
		{"docker hub missing repository", "ImagePullBackOff", "Back-off pulling image \"docker.io/library/qa532-no-such-image-zzz:latest\": ErrImagePull: failed to pull and unpack image \"docker.io/library/qa532-no-such-image-zzz:latest\": failed to resolve reference \"docker.io/library/qa532-no-such-image-zzz:latest\": pull access denied, repository does not exist or may require authorization: server message: insufficient_scope: authorization failed", "rev-1", 91 * time.Second, true}, // w8/131
		{"invalid image name", "InvalidImageName", "invalid reference format: repository name must be lowercase", "rev-1", 0, true},
		{"grace", "ErrImagePull", "rpc error: code = NotFound", "rev-1", 60 * time.Second, false}, // well inside the grace: a loaded runner adds seconds
		{"timeout", "ErrImagePull", "dial tcp: i/o timeout", "rev-1", 10 * time.Minute, false},
		{"registry unavailable", "ErrImagePull", "503 Service Unavailable", "rev-1", 10 * time.Minute, false},
		{"rate limit", "ImagePullBackOff", "429 Too Many Requests", "rev-1", 10 * time.Minute, false},
		{"slow pull", "ContainerCreating", "", "rev-1", 10 * time.Minute, false},
		{"old revision", "ErrImagePull", "rpc error: code = NotFound", "old", 10 * time.Minute, false},
		{"old invalid image", "InvalidImageName", "invalid reference format", "old", 10 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "old", ReleaseGeneration: 3}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			image := "example.org/web:missing"
			if tc.reason == "InvalidImageName" {
				image = "example.org/Web:latest"
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default",
				Labels: map[string]string{"app": "web", labelRevision: tc.revision}, CreationTimestamp: metav1.NewTime(time.Now().Add(-tc.age))},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", Image: image,
					State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: tc.reason, Message: tc.message}}}}}}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod, servedReplicaSet(dep, "old")).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			result, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting")
			if err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout)
			if !tc.failed {
				if rollout != nil && rollout.Status == metav1.ConditionFalse {
					t.Fatalf("transient/irrelevant pull failed rollout: %+v", rollout)
				}
				if result.RequeueAfter == 0 || stored.Status.Phase != appv1alpha1.PhaseDeploying {
					t.Fatalf("did not preserve rollout budget: %+v %+v", result, stored.Status)
				}
				if ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady); ready != nil && ready.Reason == "InvalidImageName" {
					t.Fatalf("stale malformed image diagnosed the current revision: %+v", ready)
				}
				return
			}
			wantReason := "ImagePullBackOff"
			if tc.reason == "InvalidImageName" {
				wantReason = tc.reason
			}
			if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.Reason != wantReason || rollout.ObservedGeneration != 3 || !strings.Contains(rollout.Message, image) {
				t.Fatalf("missing image failure: %+v", rollout)
			}
			if stored.Status.Phase != appv1alpha1.PhaseRunning || stored.Status.ActiveRevision != "old" {
				t.Fatalf("prior release changed: %+v", stored.Status)
			}
			var unchanged appsv1.Deployment
			if err := cl.Get(ctx, client.ObjectKeyFromObject(dep), &unchanged); err != nil {
				t.Fatal(err)
			}
			if *unchanged.Spec.Replicas != 1 {
				t.Fatal("scaled down serving release")
			}
		})
	}
}

// w8/039: kubelet's startup-probe kill lands seconds before the progress
// deadline, so the settle-time scan sees a freshly restarted container that
// has not had a probe period to fail. The diagnosis Ready already carried for
// this generation must survive to the terminal, not the generic line.
func TestRolloutDeadlineKeepsProbeDiagnosisAcrossLateRestart(t *testing.T) {
	const probeMsg = "The container is running but its startup health check has not succeeded, so the rollout is waiting: a TCP connect to port 3000."
	// w4/202: the failed deploy states the outcome, not the in-flight wait.
	const terminalMsg = "The container is running but its startup health check never succeeded within the rollout window, so the deploy failed: a TCP connect to port 3000."
	restartedPod := func() *corev1.Pod {
		notStarted := false
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: "web-0", Namespace: "default",
				Labels: map[string]string{"app": "web", labelRevision: "rev-1"},
			},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name: "app",
				StartupProbe: &corev1.Probe{
					ProbeHandler:  corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(3000)}},
					PeriodSeconds: 10, TimeoutSeconds: 1, FailureThreshold: 90,
				},
			}}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
				Name: "app", Started: &notStarted, RestartCount: 1,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{
					StartedAt: metav1.NewTime(time.Now().Add(-3 * time.Second)),
				}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137}},
			}}},
		}
	}
	settle := func(t *testing.T, app *appv1alpha1.App) appv1alpha1.App {
		t.Helper()
		ctx := context.Background()
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).
			WithObjects(app, progressDeadlineDep(app.Name), restartedPod()).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
		if _, err := r.reportRolloutProgress(ctx, app, progressDeadlineDep(app.Name), 1, 3000, "waiting"); err != nil {
			t.Fatalf("reportRolloutProgress: %v", err)
		}
		var stored appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
			t.Fatal(err)
		}
		return stored
	}
	diagnosed := func(gen int64) []metav1.Condition {
		return []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonHealthCheckFailing,
			Message: probeMsg, ObservedGeneration: gen, LastTransitionTime: metav1.Now(),
		}}
	}

	t.Run("first release", func(t *testing.T) {
		stored := settle(t, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
			Spec:       appv1alpha1.AppSpec{Image: "docker.io/traefik/whoami:v1.10"},
			Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, Conditions: diagnosed(1)},
		})
		ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
		if stored.Status.Phase != appv1alpha1.PhaseFailed || ready == nil || ready.Reason != reasonHealthCheckFailing || ready.Message != terminalMsg {
			t.Fatalf("phase = %q, Ready = %+v; want Failed with the probe diagnosis", stored.Status.Phase, ready)
		}
	})
	t.Run("over prior release", func(t *testing.T) {
		stored := settle(t, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
			Spec:       appv1alpha1.AppSpec{Image: "docker.io/traefik/whoami:v1.10"},
			Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-0",
				ObservedGeneration: 2, Conditions: diagnosed(3)},
		})
		rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout)
		if rollout == nil || rollout.Reason != reasonHealthCheckFailing || rollout.Message != terminalMsg {
			t.Fatalf("Rollout = %+v; want the probe diagnosis carried to the failed deploy", rollout)
		}
	})
	t.Run("stale generation diagnosis is not reused", func(t *testing.T) {
		stored := settle(t, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 2},
			Spec:       appv1alpha1.AppSpec{Image: "docker.io/traefik/whoami:v1.10"},
			Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, Conditions: diagnosed(1)},
		})
		ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady)
		if ready == nil || ready.Reason != "ProgressDeadlineExceeded" {
			t.Fatalf("Ready = %+v; want the generic deadline line", ready)
		}
	})
}

// w4/454: a start command that exits during startup settles the deploy once the
// kubelet's own CrashLoopBackOff verdict is in (two restarts), not after the
// whole progress deadline. A pod that ever served, a running-but-unready pod,
// too few restarts and an old revision's pod keep the deadline path.
func TestPermanentStartupCrashSettlesBeforeRolloutDeadline(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	neverReady := []corev1.PodCondition{
		{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: sched},
		{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(sched.Add(2 * time.Second))},
	}
	wasReady := []corev1.PodCondition{
		{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: sched},
		{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(sched.Add(90 * time.Second))},
	}
	crash := func(restarts int32) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: "app", RestartCount: restarts,
			State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 3}}}
	}
	running := corev1.ContainerStatus{Name: "app", RestartCount: 3,
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	for _, tc := range []struct {
		name       string
		status     corev1.ContainerStatus
		conds      []corev1.PodCondition
		revision   string
		wantFailed bool
	}{
		{"crash loop never ready", crash(2), neverReady, "rev-1", true},
		{"too few restarts", crash(1), neverReady, "rev-1", false},
		{"was ready once", crash(5), wasReady, "rev-1", false},
		{"running but unready", running, neverReady, "rev-1", false},
		{"old revision", crash(5), neverReady, "old", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "old", ReleaseGeneration: 3}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default",
				Labels: map[string]string{"app": "web", labelRevision: tc.revision}},
				Status: corev1.PodStatus{Conditions: tc.conds, ContainerStatuses: []corev1.ContainerStatus{tc.status}}}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod, servedReplicaSet(dep, "old")).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			result, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting")
			if err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout)
			if !tc.wantFailed {
				if rollout != nil && rollout.Status == metav1.ConditionFalse {
					t.Fatalf("settled early: %+v", rollout)
				}
				if result.RequeueAfter == 0 || stored.Status.Phase != appv1alpha1.PhaseDeploying {
					t.Fatalf("did not keep the rollout budget: %+v %+v", result, stored.Status)
				}
				return
			}
			if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.Reason != "CrashLoopBackOff" ||
				!strings.Contains(rollout.Message, "last exit code 3") || rollout.ObservedGeneration != 3 ||
				!strings.Contains(rollout.Message, appv1alpha1.CrashStallFailed) || strings.Contains(rollout.Message, "restarting") {
				t.Fatalf("crash not settled as stopped: %+v", rollout)
			}
			// w8/m146: the structured exit rides with the verdict, release-attributed.
			if f := stored.Status.RolloutFailure; f == nil || f.ExitCode == nil || *f.ExitCode != 3 || f.OOMKilled || f.TimedOutSeconds != 0 || f.Generation != 3 {
				t.Fatalf("rolloutFailure = %+v, want exit 3 before any deadline for release 3", f)
			}
			if stored.Status.Phase != appv1alpha1.PhaseRunning || stored.Status.ActiveRevision != "old" {
				t.Fatalf("prior release changed: %+v", stored.Status)
			}
		})
	}
}

// w8/383: a first deploy whose start command exits 0 settles like any startup
// crash and records exit 0, the cause deploy_ended reports as Render's
// earlyExit. A non-zero exit in another pod of the release still wins.
func TestStartupCleanExitRecordsExitZero(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	neverReady := []corev1.PodCondition{
		{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: sched},
		{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(sched.Add(2 * time.Second))},
	}
	crashPod := func(name string, code int32, reason string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default",
			Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
			Status: corev1.PodStatus{Conditions: neverReady, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 2,
				State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason}}}}}}
	}
	// w8/386: the reason says the instance stopped, and only a clean exit gets
	// Render's early-exit guidance in place of the port-bind hint.
	const earlyExit = "Container exited shortly after start and its instance has stopped (last exit code 0):" +
		` the process exited "successfully" but early. A service runs continuously and must not exit until it receives SIGTERM;` +
		" use a cron job for a task that ends when its work is done. Check the service logs for why it ended." +
		" The server must keep listening on $PORT (3000) until it receives SIGTERM."
	const crashed = "Container exited shortly after start and its instance has stopped (last exit code 1)" +
		" — check the service logs for the crash output. If the crash is a port bind: the process must listen on $PORT (3000)."
	for _, tc := range []struct {
		name   string
		pods   []client.Object
		want   int32
		reason string
	}{
		{"exit 0", []client.Object{crashPod("web-a", 0, "Completed")}, 0, earlyExit},
		{"exit 0 beside exit 1", []client.Object{crashPod("web-a", 0, "Completed"), crashPod("web-b", 1, "Error")}, 1, crashed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
				Spec:   appv1alpha1.AppSpec{Image: "docker.io/library/busybox:1.36"},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 1}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(append(tc.pods, app, dep)...).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Status.Phase != appv1alpha1.PhaseFailed {
				t.Fatalf("phase = %q, want Failed before any deadline", stored.Status.Phase)
			}
			if f := stored.Status.RolloutFailure; f == nil || f.ExitCode == nil || *f.ExitCode != tc.want ||
				f.OOMKilled || f.TimedOutSeconds != 0 || f.Generation != 1 {
				t.Fatalf("rolloutFailure = %+v, want exit %d before any deadline for release 1", f, tc.want)
			}
			if rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout); rollout == nil || rollout.Message != tc.reason {
				t.Fatalf("Rollout = %+v, want the message %q", rollout, tc.reason)
			}
		})
	}
}

// w4/630: a service the kernel kills for its memory limit while starting
// settles as Render's "Out of memory", naming its compute plan's limit and
// the exit code, with no port-bind hint and no pointer at logs it never wrote.
func TestStartupOutOfMemorySettlesAsOutOfMemory(t *testing.T) {
	ctx := context.Background()
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 3},
		Spec:   appv1alpha1.AppSpec{Tier: tierFree},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "old", ReleaseGeneration: 3}}
	dep := progressDeadlineDep("web")
	dep.Status.Conditions = nil
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default",
		Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Resources: resourcesForTier(tierFree)}}},
		Status: corev1.PodStatus{
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: sched},
				{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(sched.Add(2 * time.Second))},
			},
			ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 2,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: 137, Reason: "OOMKilled"}}}},
		}}
	cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod, servedReplicaSet(dep, "old")).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}

	want := "The instance ran out of memory during startup (512Mi limit on its compute plan; exit code 137) — reduce memory use or choose a larger compute plan"
	if _, msg := r.stuckPodMessage(ctx, app, dep, 3000); msg != want {
		t.Fatalf("in-flight diagnosis = %q, want %q", msg, want)
	}
	if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
		t.Fatal(err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout)
	if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.Message != want {
		t.Fatalf("terminal reason = %+v, want %q", rollout, want)
	}
	if code, _, ok := appv1alpha1.ParseDeployReason(rollout.Message); !ok || code != appv1alpha1.DeployReasonStartupOutOfMemory {
		t.Fatalf("%q parses as %q (ok=%v)", rollout.Message, code, ok)
	}
	if f := stored.Status.RolloutFailure; f == nil || !f.OOMKilled || f.ExitCode == nil || *f.ExitCode != 137 {
		t.Fatalf("rolloutFailure = %+v, want an OOM kill with exit 137", f)
	}
}

// w3-routine/289: the status whose Ready says a rolling release crash-loops
// carries its exit, before the crash settles the rollout: a service with a disk
// is down from then on, and bex-api names that outage by it. A running service's
// own crash is its instance's exit, not a rollout's, and a release that comes
// up after a crash failed no rollout.
func TestACrashingRolloutRecordsItsExitBeforeItSettles(t *testing.T) {
	crashed := func(code int32, reason string) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: appContainerName, RestartCount: crashSettleRestarts - 1,
			State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: crashLoopBackOff}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason, FinishedAt: metav1.Now()}}}
	}
	for _, tc := range []struct {
		name   string
		active string // the served revision; the pod and the release are rev-1
		status corev1.ContainerStatus
		want   *appv1alpha1.RolloutFailureStatus
		ready  string
	}{
		{"exit with a status", "rev-0", crashed(7, "Error"), &appv1alpha1.RolloutFailureStatus{Generation: 1, ExitCode: new(int32(7))}, crashLoopBackOff},
		{"exit with 0", "rev-0", crashed(0, "Completed"), &appv1alpha1.RolloutFailureStatus{Generation: 1, ExitCode: new(int32(0))}, crashLoopBackOff},
		{"memory kill", "rev-0", crashed(137, containerReasonOOMKilled), &appv1alpha1.RolloutFailureStatus{Generation: 1, ExitCode: new(int32(137)), OOMKilled: true}, crashLoopBackOff},
		{"image cannot be pulled", "rev-0", corev1.ContainerStatus{Name: appContainerName,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: imagePullBackOff}}}, nil, imagePullBackOff},
		{"the served release crashes", "rev-1", crashed(7, "Error"), nil, crashLoopBackOff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ActiveRevision: tc.active, ReleaseGeneration: 1}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default", CreationTimestamp: metav1.Now(),
				Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{tc.status}}}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if ready := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionReady); ready == nil || ready.Reason != tc.ready ||
				meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout) != nil {
				t.Fatalf("conditions = %+v, want Ready %s and no rollout verdict yet", stored.Status.Conditions, tc.ready)
			}
			if !reflect.DeepEqual(stored.Status.RolloutFailure, tc.want) {
				t.Fatalf("rolloutFailure = %+v, want %+v", stored.Status.RolloutFailure, tc.want)
			}
			if tc.want == nil {
				return
			}
			if _, err := r.settleReady(ctx, &stored, dep, "Deployed", "1/1 replicas ready"); err != nil {
				t.Fatal(err)
			}
			if stored.Status.RolloutFailure != nil {
				t.Fatalf("rolloutFailure = %+v after the release served, want none", stored.Status.RolloutFailure)
			}
		})
	}
}

// w3-routine/289: the exit is recorded on every pass while the release
// crash-loops, and the cache lists pods in no fixed order: two instances that
// exited differently must read as the same one's exit whatever the order.
func TestRecordRolloutExitNamesTheSamePodWhateverTheListOrder(t *testing.T) {
	crashed := func(name string, code int32) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: appContainerName,
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code}}}}}}
	}
	for _, reversed := range []bool{false, true} {
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1}}
		cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(crashed("web-a", 1), crashed("web-b", 2)).
			WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				err := c.List(ctx, list, opts...)
				if pods, ok := list.(*corev1.PodList); ok && reversed {
					slices.Reverse(pods.Items)
				}
				return err
			}}).Build()
		(&AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}).recordRolloutExit(context.Background(), app, progressDeadlineDep("web"))
		if f := app.Status.RolloutFailure; f == nil || f.ExitCode == nil || *f.ExitCode != 1 {
			t.Fatalf("reversed %v: rolloutFailure = %+v, want web-a's exit 1", reversed, f)
		}
	}
}

// w10/m780: a release whose pod the kubelet evicted while it rolled out
// records the eviction and the kubelet's message, never the SIGKILL its
// process got (exit 137, which read as Render's nonZeroExit). A non-zero exit
// of another pod of the release still wins, as it wins over a clean exit. What
// an earlier pass recorded of the same release gives way to the newer cause.
func TestRecordRolloutExitRecordsAnEviction(t *testing.T) {
	at := time.Now().Add(-time.Minute)
	evicted := func(name string) *corev1.Pod {
		p := evictedPod(name, "rev-1", at)
		p.Namespace, p.Labels["app"] = "default", "web"
		return &p
	}
	crashed := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-c", Namespace: "default",
		Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: appContainerName, RestartCount: 2,
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 3, Reason: "Error"}}}}}}
	eviction := appv1alpha1.RolloutFailureStatus{Generation: 2, Evicted: true,
		EvictionMessage: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi."}
	exit := appv1alpha1.RolloutFailureStatus{Generation: 2, ExitCode: new(int32(3))}
	for _, tc := range []struct {
		name     string
		pods     []client.Object
		recorded *appv1alpha1.RolloutFailureStatus
		want     appv1alpha1.RolloutFailureStatus
	}{
		{"evicted", []client.Object{evicted("web-a")}, nil, eviction},
		{"evicted beside a crash", []client.Object{evicted("web-a"), crashed}, nil, exit},
		{"evicted after a crash", []client.Object{evicted("web-a")}, exit.DeepCopy(), eviction},
		{"a crash after an eviction", []client.Object{crashed}, eviction.DeepCopy(), exit},
		{"no exit to read keeps the record", nil, exit.DeepCopy(), exit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 2},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 2}}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(tc.pods...).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			app.Status.RolloutFailure = tc.recorded
			r.recordRolloutExit(context.Background(), app, progressDeadlineDep("web"))
			got := app.Status.RolloutFailure
			if got == nil || got.Generation != tc.want.Generation || got.Evicted != tc.want.Evicted ||
				got.EvictionMessage != tc.want.EvictionMessage || (got.ExitCode == nil) != (tc.want.ExitCode == nil) ||
				got.ExitCode != nil && *got.ExitCode != *tc.want.ExitCode || got.OOMKilled {
				t.Fatalf("rolloutFailure = %+v, want %+v", got, tc.want)
			}
		})
	}
}
