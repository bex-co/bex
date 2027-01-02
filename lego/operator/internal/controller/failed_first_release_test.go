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
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m179: a failed first release stops at zero instead of restarting until the
// service is deleted (w8/039).

// statusDrainedComplete is what the deployment controller reports once a
// Deployment is scaled to zero: every (zero) replica is updated and available,
// so the rollout reads complete — the shape that must never mark the release
// Running.
var statusDrainedComplete = appsv1.DeploymentStatus{
	Conditions: []appsv1.DeploymentCondition{
		{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionTrue, Reason: "NewReplicaSetAvailable"},
		{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue, Reason: "MinimumReplicasAvailable"},
	},
}

func firstReleaseApp(serviceType, tier string) *appv1alpha1.App {
	app := activeApp(defaultAppsNamespace)
	app.Spec.Type, app.Spec.Tier = serviceType, tier
	app.Spec.Expose = serviceType == appv1alpha1.TypeWebService
	return app
}

// stopFailedFirstRelease rolls the fixture's first release, lets it pass its
// progress deadline with no ready pod, and runs the passes that settle it and
// stop it.
func stopFailedFirstRelease(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName) {
	t.Helper()
	reconcileTwice(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("setup: first rollout replicas = %d, want 1", got)
	}
	setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(0, time.Now().Add(-time.Minute)))
	reconcileOnce(t, r, nn)
	if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseFailed {
		t.Fatalf("setup: settled phase = %q, want Failed", got)
	}
	reconcileOnce(t, r, nn)
}

func assertStoppedFailed(t *testing.T, cl client.Client, nn types.NamespacedName) {
	t.Helper()
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("replicas = %d, want 0: a failed first release must stop, not restart until deleted", got)
	}
	live := liveApp(t, cl, nn)
	if live.Status.Phase != appv1alpha1.PhaseFailed || live.Status.ActiveRevision != "" {
		t.Fatalf("phase %q activeRevision %q, want Failed and never served", live.Status.Phase, live.Status.ActiveRevision)
	}
	ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Status != "False" || ready.Reason != reasonProgressDeadlineExceeded || ready.ObservedGeneration != live.Generation {
		t.Fatalf("Ready = %+v, want the recorded failure for the current generation", ready)
	}
}

func TestFailedFirstReleaseStopsAtZero(t *testing.T) {
	for _, tc := range []struct{ name, serviceType, tier string }{
		{"private service", appv1alpha1.TypePrivateService, ""},
		{"background worker", appv1alpha1.TypeBackgroundWorker, ""},
		{"paid web service", appv1alpha1.TypeWebService, "starter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, nn := lifecycleFixture(t, firstReleaseApp(tc.serviceType, tc.tier))
			stopFailedFirstRelease(t, r, cl, nn)
			assertStoppedFailed(t, cl, nn)

			// The drained Deployment now reads as a complete rollout. Reporting it
			// would mark a release that never served Running.
			setDeploymentStatus(t, cl, nn, statusDrainedComplete)
			reconcileTwice(t, r, nn)
			assertStoppedFailed(t, cl, nn)
		})
	}
}

// A free web service goes idle while failed; the stop keeps it Failed rather
// than parking it as Hibernated, which would read as a healthy sleep.
func TestFailedFirstReleaseOfAFreeServiceStaysFailed(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypeWebService, "free"))
	stopFailedFirstRelease(t, r, cl, nn)
	stampLastActiveAt(t, cl, nn, time.Now().Add(-time.Hour))
	setDeploymentStatus(t, cl, nn, statusDrainedComplete)
	reconcileTwice(t, r, nn)
	assertStoppedFailed(t, cl, nn)
}

// A newer release moves the release generation past the verdict and rolls.
func TestNewerReleaseRollsAStoppedFirstRelease(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypePrivateService, ""), withInterceptor(deploymentGenerations))
	stopFailedFirstRelease(t, r, cl, nn)
	setDeploymentStatus(t, cl, nn, statusRolloutFailedAt(0, time.Now().Add(-time.Minute)))

	deployImageAt(t, cl, nn, "nginx:2", 2)
	// The pass that writes the new template reads the old rollout's verdict:
	// the deployment controller has not observed the new generation yet.
	reconcileOnce(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("replicas = %d after a new deploy, want 1", got)
	}
	if got := appPhase(t, cl, nn); got == appv1alpha1.PhaseFailed {
		t.Fatalf("phase stayed Failed after a new deploy rolled")
	}
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	if live := liveApp(t, cl, nn); live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ActiveRevision == "" {
		t.Fatalf("phase %q activeRevision %q, want the new release Running", live.Status.Phase, live.Status.ActiveRevision)
	}
}

// Suspend parks as usual; resume has no successful release to bring back, so
// the service returns to its stopped Failed state rather than restarting the
// failed pod.
func TestSuspendAndResumeKeepAStoppedFirstReleaseStopped(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypePrivateService, ""))
	stopFailedFirstRelease(t, r, cl, nn)

	setSuspendedAt(t, cl, nn, true, 2)
	reconcileTwice(t, r, nn)
	// A suspend parks as every suspend does: the shared parked phase.
	if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseHibernated || deploymentReplicas(t, cl, nn) != 0 {
		t.Fatalf("phase = %q replicas %d while suspended, want the parked Hibernated at zero", got, deploymentReplicas(t, cl, nn))
	}
	setSuspendedAt(t, cl, nn, false, 3)
	reconcileTwice(t, r, nn)
	assertStoppedFailed(t, cl, nn)
}

// stopsFirstRelease decides from the Deployment the settle saw: only the
// current release, with no ready pod, of a service nothing served.
func TestStopsFirstReleaseOnlyForTheCurrentUnreadyRelease(t *testing.T) {
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{ReleaseGeneration: 2}}
	current := progressDeadlineDep("web")
	current.Spec.Template.Labels[labelRevision] = "rev-2"
	if !stopsFirstRelease(app, current) {
		t.Fatal("a never-served current release with no ready pod must stop")
	}

	stale := current.DeepCopy()
	stale.Spec.Template.Labels[labelRevision] = "rev-1"
	if stopsFirstRelease(app, stale) {
		t.Fatal("a cached Deployment still on the previous release must not stop the new one")
	}
	partly := current.DeepCopy()
	partly.Status.ReadyReplicas = 1
	if stopsFirstRelease(app, partly) {
		t.Fatal("a release with a ready pod serves something; stopping it would take that away")
	}
	served := app.DeepCopy()
	served.Status.ActiveRevision = "rev-1"
	if stopsFirstRelease(served, current) {
		t.Fatal("over a served release the w1/m172 hold applies, not the stop")
	}
}

// w4/m351: every early settle of a first release records the release-scoped
// verdict that stops it, as the deadline does: a startup crash, and a
// permanent pull failure (t002 decision (a): on Render a failed deploy is
// final, so a pull that clears later must not serve under the failed row).
func TestEarlySettleStopsAFirstRelease(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	for _, tc := range []struct {
		name, reason string
		pod          corev1.PodStatus
	}{
		{"permanent pull failure", imagePullBackOff, corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", Image: "example.org/web:1",
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: "manifest unknown"}}}}}},
		{"startup crash", crashLoopBackOff, crashLoopPodStatus(sched, crashSettleRestarts)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 1}}
			dep := progressDeadlineDep("web")
			dep.Status.Conditions = nil
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default",
				Labels: map[string]string{"app": "web", labelRevision: "rev-1"}, CreationTimestamp: sched}, Status: tc.pod}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod).WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			if _, err := r.reportRolloutProgress(ctx, app, dep, 1, 3000, "waiting"); err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Status.Phase != appv1alpha1.PhaseFailed {
				t.Fatalf("phase = %q, want the early settle reported", stored.Status.Phase)
			}
			if !failedFirstRelease(&stored) {
				t.Fatalf("the early settle left the release running: Rollout = %+v", meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout))
			}
			if rollout := meta.FindStatusCondition(stored.Status.Conditions, appv1alpha1.ConditionRollout); rollout.Reason != tc.reason {
				t.Fatalf("Rollout reason = %q, want %q", rollout.Reason, tc.reason)
			}
		})
	}
}

// crashLoopPodStatus is a never-Ready pod scheduled at sched whose app
// container is in CrashLoopBackOff after restarts restarts (exit code 3).
func crashLoopPodStatus(sched metav1.Time, restarts int32) corev1.PodStatus {
	return corev1.PodStatus{
		Conditions: []corev1.PodCondition{
			{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: sched},
			{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(sched.Add(2 * time.Second))},
		},
		ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: restarts,
			State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: crashLoopBackOff}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 3}}}},
	}
}

// putReleasePod stores (or replaces) the one pod of nn's current template,
// scheduled three minutes ago, with status.
func putReleasePod(t *testing.T, cl client.Client, nn types.NamespacedName, status corev1.PodStatus) {
	t.Helper()
	ctx := context.Background()
	dep := liveDeployment(t, cl, nn)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: nn.Name + "-pod", Namespace: nn.Namespace,
		Labels: dep.Spec.Template.Labels, CreationTimestamp: metav1.NewTime(time.Now().Add(-3 * time.Minute))}}
	_ = cl.Delete(ctx, pod)
	pod.Status = status
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
}

// w4/m351: a first release whose start command crash-loops is stopped in the
// pass after the startup-crash settle fails it, well before the progress
// deadline, and a restart that would have succeeded never serves under the
// failed deploy. Web, private and worker services share the path (w4/454).
func TestStartupCrashStopsAFirstReleaseBeforeTheDeadline(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	for _, tc := range []struct{ name, serviceType, tier string }{
		{"private service", appv1alpha1.TypePrivateService, ""},
		{"background worker", appv1alpha1.TypeBackgroundWorker, ""},
		{"paid web service", appv1alpha1.TypeWebService, "starter"},
		{"free web service", appv1alpha1.TypeWebService, "free"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, nn := lifecycleFixture(t, firstReleaseApp(tc.serviceType, tc.tier))
			reconcileTwice(t, r, nn)
			putReleasePod(t, cl, nn, crashLoopPodStatus(sched, crashSettleRestarts))
			setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-time.Minute), ""))
			reconcileOnce(t, r, nn)
			live := liveApp(t, cl, nn)
			if live.Status.Phase != appv1alpha1.PhaseFailed || !failedFirstRelease(&live) {
				t.Fatalf("phase %q Rollout %+v, want the crash settled and the release stopped", live.Status.Phase,
					meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionRollout))
			}
			reconcileOnce(t, r, nn)
			if got := deploymentReplicas(t, cl, nn); got != 0 {
				t.Fatalf("replicas = %d after the crash settle, want 0: the failed release must not keep restarting", got)
			}

			// The crash clears on a later restart: the pod turns Ready before the
			// drain lands. The failed release still never serves.
			putReleasePod(t, cl, nn, corev1.PodStatus{Phase: corev1.PodRunning,
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}})
			setDeploymentStatus(t, cl, nn, statusRolledOut)
			reconcileTwice(t, r, nn)
			live = liveApp(t, cl, nn)
			if got := deploymentReplicas(t, cl, nn); got != 0 || live.Status.Phase != appv1alpha1.PhaseFailed || live.Status.ActiveRevision != "" {
				t.Fatalf("replicas %d phase %q activeRevision %q, want the failed release stopped and never served",
					got, live.Status.Phase, live.Status.ActiveRevision)
			}
			ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
			if ready == nil || ready.Reason != crashLoopBackOff || !strings.Contains(ready.Message, "last exit code 3") ||
				!strings.Contains(ready.Message, appv1alpha1.CrashStallFailed) {
				t.Fatalf("Ready = %+v, want the crash diagnosis kept, saying the instance stopped (w8/386)", ready)
			}
		})
	}
}

// runAsAsked runs one pass over nn, then only the passes that a result asks
// for, as the controller does when no event arrives. It fails when they never
// stop asking.
func runAsAsked(t *testing.T, r *AppReconciler, nn types.NamespacedName) {
	t.Helper()
	for range 5 {
		res, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn})
		if err != nil {
			t.Fatalf("reconcile: %v", err)
		}
		if res.IsZero() {
			return
		}
	}
	t.Fatal("the App still asks for another pass after 5")
}

// w3-routine/365: the settle writes status only, which the App watch ignores,
// so the pass that stops the release came with the next pod event: the kubelet
// starting the failed command once more. Every settle now asks for that pass,
// and once the release is stopped nothing asks for another.
func TestFailedFirstReleaseIsStoppedWithNoFurtherEvent(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	unpullable := corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", Image: "example.org/web:1",
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: "manifest unknown"}}}}}
	// A command that exits at once: the kubelet reports the exit, and the
	// back-off only as it starts the command again.
	exitedAgain := crashLoopPodStatus(sched, crashSettleRestarts)
	exitedAgain.ContainerStatuses[0].State = corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 4}}
	unavailable := statusUnavailableSince(time.Now().Add(-time.Minute), "")
	for _, settle := range []struct {
		name string
		pod  corev1.PodStatus
		dep  appsv1.DeploymentStatus
		exit int32 // the exit the deploy names, 0 for none
	}{
		{"startup crash", crashLoopPodStatus(sched, crashSettleRestarts), unavailable, 3},
		{"startup crash before the kubelet names its back-off", exitedAgain, unavailable, 4},
		{"image that cannot be pulled", unpullable, unavailable, 0},
		{"deadline", corev1.PodStatus{Phase: corev1.PodRunning}, statusRolloutFailedAt(0, time.Now().Add(-time.Minute)), 0},
	} {
		for _, service := range []struct{ name, serviceType, tier string }{
			{"private service", appv1alpha1.TypePrivateService, ""},
			{"background worker", appv1alpha1.TypeBackgroundWorker, ""},
			{"free web service", appv1alpha1.TypeWebService, "free"},
		} {
			t.Run(settle.name+"/"+service.name, func(t *testing.T) {
				r, cl, nn := lifecycleFixture(t, firstReleaseApp(service.serviceType, service.tier))
				reconcileTwice(t, r, nn)
				putReleasePod(t, cl, nn, settle.pod)
				setDeploymentStatus(t, cl, nn, settle.dep)

				runAsAsked(t, r, nn)

				live := liveApp(t, cl, nn)
				if got := deploymentReplicas(t, cl, nn); got != 0 || live.Status.Phase != appv1alpha1.PhaseFailed || !failedFirstRelease(&live) {
					t.Fatalf("replicas %d phase %q, want the failed release stopped before its pod starts again", got, live.Status.Phase)
				}
				var exit int32
				if f := live.Status.RolloutFailure; f != nil {
					exit = ptr.Deref(f.ExitCode, 0)
				}
				if exit != settle.exit {
					t.Fatalf("the deploy names exit %d, want the last run's %d", exit, settle.exit)
				}
			})
		}
	}
}

// w3-routine/365: a newer release that waited for a failed first one takes its
// place only once that one has stopped. A rolling update keeps the old instance
// until a new one is ready, so the failed command kept starting beside the new
// one, and through its whole build.
func TestWaitingReleaseRollsOnceTheFailedFirstReleaseHasStopped(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypePrivateService, ""), withInterceptor(deploymentGenerations))
	reconcileTwice(t, r, nn)
	deployImageAt(t, cl, nn, "nginx:2", 2)
	putReleasePod(t, cl, nn, crashLoopPodStatus(metav1.NewTime(time.Now().Add(-3*time.Minute)), crashSettleRestarts))
	setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-time.Minute), ""))

	pass := func(when, revision string, replicas int32, release int64) {
		t.Helper()
		res, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn})
		if err != nil {
			t.Fatal(err)
		}
		if res.RequeueAfter <= 0 {
			t.Fatalf("%s: nothing asks for the next pass", when)
		}
		if got, gen := deploymentTemplateRevision(t, cl, nn), liveApp(t, cl, nn).Status.ReleaseGeneration; got != revision ||
			gen != release || deploymentReplicas(t, cl, nn) != replicas {
			t.Fatalf("%s: template %s at %d replicas with release %d current, want %s at %d with %d",
				when, got, deploymentReplicas(t, cl, nn), gen, revision, replicas, release)
		}
	}
	pass("the settle", "rev-1", 1, 1)
	pass("the stop", "rev-1", 0, 1)
	pass("before the deployment controller has scaled it down", "rev-1", 0, 1)
	setDeploymentStatus(t, cl, nn, statusDrained)
	unadopted := liveApp(t, cl, nn).Status
	pass("once it has", "rev-2", 1, 2)
	if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseDeploying {
		t.Fatalf("phase = %q, want the waiting release Deploying", got)
	}

	// A pass that still reads the App from before the adoption leaves the
	// newer release's instance alone.
	live := liveApp(t, cl, nn)
	live.Status = unadopted
	if err := cl.Status().Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	pass("a stale read of the App", "rev-2", 1, 2)
}

// A failed deploy is final: its instance stops for the next release though it
// turned ready since the verdict, where a canceled one's would stay.
func TestFailedFirstReleaseThatTurnedReadyStillStops(t *testing.T) {
	r, cl, nn := replacedFirstRelease(t, appv1alpha1.TypePrivateService, "")
	deployImageAt(t, cl, nn, "nginx:2", 2)
	putReleasePod(t, cl, nn, crashLoopPodStatus(metav1.NewTime(time.Now().Add(-3*time.Minute)), crashSettleRestarts))
	requirePass(t, r, cl, nn, "the settle", "rev-1", 1, 1)
	putReleasePod(t, cl, nn, instanceReady)
	requirePass(t, r, cl, nn, "the stop", "rev-1", 0, 1)
}

// The settle's own floor still holds for a first release: a crash with fewer
// than crashSettleRestarts restarts, and a pod that was once Ready before it
// crashed, keep their deadline budget and keep running.
func TestUnsettledCrashKeepsAFirstReleaseRolling(t *testing.T) {
	sched := metav1.NewTime(time.Now().Add(-3 * time.Minute))
	wasReady := crashLoopPodStatus(sched, 5)
	wasReady.Conditions[1].LastTransitionTime = metav1.NewTime(sched.Add(90 * time.Second))
	startedAgain := crashLoopPodStatus(sched, crashSettleRestarts)
	startedAgain.ContainerStatuses[0].State = corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
	for _, tc := range []struct {
		name   string
		status corev1.PodStatus
	}{
		{"too few restarts", crashLoopPodStatus(sched, crashSettleRestarts-1)},
		{"was ready once", wasReady},
		{"its last run has not exited", startedAgain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypePrivateService, ""))
			reconcileTwice(t, r, nn)
			putReleasePod(t, cl, nn, tc.status)
			setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-time.Minute), ""))
			reconcileTwice(t, r, nn)
			live := liveApp(t, cl, nn)
			if got := deploymentReplicas(t, cl, nn); got != 1 || live.Status.Phase != appv1alpha1.PhaseDeploying || failedFirstRelease(&live) {
				t.Fatalf("replicas %d phase %q, want the rollout still in progress", got, live.Status.Phase)
			}
		})
	}
}

// A newer release rolls a crash-stopped first release, as it does a
// deadline-stopped one.
func TestNewerReleaseRollsACrashStoppedFirstRelease(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypePrivateService, ""))
	reconcileTwice(t, r, nn)
	putReleasePod(t, cl, nn, crashLoopPodStatus(metav1.NewTime(time.Now().Add(-3*time.Minute)), crashSettleRestarts))
	setDeploymentStatus(t, cl, nn, statusUnavailableSince(time.Now().Add(-time.Minute), ""))
	reconcileTwice(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("setup: replicas = %d, want the crash-settled release stopped", got)
	}

	deployImageAt(t, cl, nn, "nginx:2", 2)
	reconcileOnce(t, r, nn)
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("replicas = %d after a new deploy, want 1", got)
	}
	if got := appPhase(t, cl, nn); got == appv1alpha1.PhaseFailed {
		t.Fatalf("phase stayed Failed after a new deploy rolled")
	}
}

// w1/132: a cancel over a rolling first release stops its pods too — nothing
// served, so the canceled release is all that would run — and a newer deploy
// rolls again.
func TestCanceledFirstReleaseStopsItsRollout(t *testing.T) {
	for _, service := range releaseServices {
		t.Run(service.name, func(t *testing.T) {
			r, cl, nn := replacedFirstRelease(t, service.serviceType, service.tier)
			cancelReleaseAt(t, cl, nn, 1)
			reconcileOnce(t, r, nn)
			if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseCanceled {
				t.Fatalf("phase = %q, want Canceled", got)
			}
			if got := deploymentReplicas(t, cl, nn); got != 0 {
				t.Fatalf("replicas = %d after the cancel, want 0: the canceled first release must not keep running", got)
			}

			setDeploymentStatus(t, cl, nn, statusDrained)
			deployImageAt(t, cl, nn, "nginx:2", 2)
			reconcileOnce(t, r, nn)
			if got := deploymentReplicas(t, cl, nn); got != 1 {
				t.Fatalf("replicas = %d after a new deploy, want 1", got)
			}
		})
	}
}
