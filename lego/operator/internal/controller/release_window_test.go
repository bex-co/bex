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
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// These tests pin w5/m817. Render: "Whenever all of the new instances are
// passing their health checks at the same time, Render considers the deploy
// successful. If this condition is not met within 15 minutes, Render cancels
// the deploy" (render.com/docs/health-checks). Kubernetes'
// progressDeadlineSeconds restarts on every pod that becomes ready, so a
// release whose instances each take minutes to start rolls a quarter at a time
// with Progressing=True ReplicaSetUpdated throughout and never reaches
// ProgressDeadlineExceeded. bex-api's 18-minute gate then closed its deploy
// update_failed while the rollout carried on until the release served.

// statusRollingSlowly is a rollout the deployment controller still sees making
// progress: some of the new release's instances are ready, the rest are not,
// and Progressing reads ReplicaSetUpdated, not ProgressDeadlineExceeded.
func statusRollingSlowly(replicas, updated, ready int32) appsv1.DeploymentStatus {
	return appsv1.DeploymentStatus{
		Replicas: replicas, UpdatedReplicas: updated, ReadyReplicas: ready, AvailableReplicas: ready,
		UnavailableReplicas: replicas - ready,
		Conditions: []appsv1.DeploymentCondition{
			{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionTrue, Reason: "ReplicaSetUpdated"},
			{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue, Reason: "MinimumReplicasAvailable"},
		},
	}
}

// startRolloutAt moves the recorded start of the release in flight's rollout
// to at, as if its serving template had first been written then.
func startRolloutAt(t *testing.T, cl client.Client, nn types.NamespacedName, at time.Time) {
	t.Helper()
	live := liveApp(t, cl, nn)
	rec := live.Status.ReleaseRollout
	if rec == nil || rec.Generation != releaseGeneration(&live) {
		t.Fatalf("setup: releaseRollout = %+v, want the record of release %d", rec, releaseGeneration(&live))
	}
	rec.StartedAt = metav1.NewMicroTime(at)
	if err := cl.Status().Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
}

// pastReleaseWindow is a rollout start Render's 15-minute window, counted from
// it, has passed.
func pastReleaseWindow() time.Time {
	return time.Now().Add(-time.Duration(rolloutBudgetSeconds)*time.Second - time.Minute)
}

// t001's timeline, then the fix: a release that keeps making progress is not
// timed out by Kubernetes, so before w5/m817 it rolled on past the window.
// Now, 15 minutes after its rollout began with not every instance healthy,
// the served release's template goes back and the verdict is recorded for
// bex-api to close the deploy with.
func TestSlowRolloutPastTheReleaseWindowRestoresTheServedRelease(t *testing.T) {
	app := activeApp("tea-m817")
	r, cl, nn := lifecycleFixture(t, app)
	served := rollFailingReleaseTwo(t, r, cl, nn)

	// Within the window the rollout carries on, however slow.
	setDeploymentStatus(t, cl, nn, statusRollingSlowly(2, 1, 1))
	startRolloutAt(t, cl, nn, time.Now().Add(-10*time.Minute))
	reconcileTwice(t, r, nn)
	if got := deploymentTemplateRevision(t, cl, nn); got != "rev-2" {
		t.Fatalf("template revision within the window = %q, want release 2 still rolling", got)
	}
	if rollout := meta.FindStatusCondition(liveApp(t, cl, nn).Status.Conditions, appv1alpha1.ConditionRollout); rollout != nil && rollout.ObservedGeneration == 2 {
		t.Fatalf("Rollout = %+v within the window, want no verdict for release 2 yet", rollout)
	}

	// Past it, still progressing, the release is abandoned.
	startRolloutAt(t, cl, nn, pastReleaseWindow())
	reconcileTwice(t, r, nn)
	assertServedReleaseHeld(t, cl, nn, served, "past the release window")
	live := liveApp(t, cl, nn)
	rollout := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionRollout)
	if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.ObservedGeneration != 2 {
		t.Fatalf("Rollout = %+v, want release 2's failed verdict for bex-api", rollout)
	}
	if live.Status.ActiveRevision == "rev-2" {
		t.Fatal("activeRevision = rev-2, want the abandoned release never recorded as serving")
	}

	// The restored release rolls out again, and the abandoned one never comes back.
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	if got := appPhase(t, cl, nn); got != appv1alpha1.PhaseRunning {
		t.Fatalf("phase = %q, want Running on the served release", got)
	}
	assertServedReleaseHeld(t, cl, nn, served, "after the served release rolled back")
}

// A release that has every instance healthy within the window goes live: the
// window adds no verdict to a rollout that finished in time, even when its
// status is read after 15 minutes.
func TestRolloutCompletedWithinTheReleaseWindowGoesLive(t *testing.T) {
	app := activeApp("tea-m817")
	r, cl, nn := lifecycleFixture(t, app)
	rollFailingReleaseTwo(t, r, cl, nn)

	startRolloutAt(t, cl, nn, time.Now().Add(-10*time.Minute))
	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	startRolloutAt(t, cl, nn, pastReleaseWindow())
	reconcileTwice(t, r, nn)

	live := liveApp(t, cl, nn)
	if live.Status.ActiveRevision != "rev-2" || live.Status.Phase != appv1alpha1.PhaseRunning {
		t.Fatalf("phase %q activeRevision %q, want release 2 live", live.Status.Phase, live.Status.ActiveRevision)
	}
	if got := deploymentTemplateRevision(t, cl, nn); got != "rev-2" {
		t.Fatalf("template revision = %q, want release 2 kept", got)
	}
}

// A first release with some instances ready past the window stops: Render
// cancels the entire deploy, and one left rolling would finish and serve under
// a deploy that reads failed.
func TestPartlyReadyFirstReleasePastTheWindowStopsFailed(t *testing.T) {
	r, cl, nn := lifecycleFixture(t, firstReleaseApp(appv1alpha1.TypeWebService, "starter"))
	reconcileTwice(t, r, nn)
	setDeploymentStatus(t, cl, nn, statusRollingSlowly(2, 2, 1))
	startRolloutAt(t, cl, nn, pastReleaseWindow())
	reconcileTwice(t, r, nn)
	reconcileTwice(t, r, nn)
	assertStoppedFailed(t, cl, nn)
}

func TestReleaseWindowPassed(t *testing.T) {
	now := time.Now()
	four := int32(4)
	shape := func(change func(*appv1alpha1.App, *appsv1.Deployment)) (*appv1alpha1.App, *appsv1.Deployment) {
		app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 2, ActiveRevision: "rev-1",
			ReleaseRollout: &appv1alpha1.ReleaseRolloutStatus{Generation: 2, StartedAt: metav1.NewMicroTime(now.Add(-16 * time.Minute))},
		}}
		dep := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Generation: 3},
			Spec: appsv1.DeploymentSpec{
				Replicas: &four,
				Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: "rev-2"}}},
			},
			Status: statusRollingSlowly(5, 2, 4),
		}
		dep.Status.ObservedGeneration = 3
		if change != nil {
			change(app, dep)
		}
		return app, dep
	}

	app, dep := shape(nil)
	c := releaseWindowPassed(app, dep, now)
	if c == nil || c.Reason != reasonProgressDeadlineExceeded || c.Status != corev1.ConditionFalse {
		t.Fatalf("verdict = %+v, want ProgressDeadlineExceeded past the window", c)
	}
	if want := now.Add(-time.Minute); !c.LastTransitionTime.Time.Equal(want) {
		t.Errorf("verdict time = %v, want the window's end %v", c.LastTransitionTime.Time, want)
	}

	for name, change := range map[string]func(*appv1alpha1.App, *appsv1.Deployment){
		"within the window": func(a *appv1alpha1.App, _ *appsv1.Deployment) {
			a.Status.ReleaseRollout.StartedAt = metav1.NewMicroTime(now.Add(-14 * time.Minute))
		},
		"release already serves": func(a *appv1alpha1.App, _ *appsv1.Deployment) { a.Status.ActiveRevision = "rev-2" },
		"no rollout record":      func(a *appv1alpha1.App, _ *appsv1.Deployment) { a.Status.ReleaseRollout = nil },
		"an older release's record": func(a *appv1alpha1.App, _ *appsv1.Deployment) {
			a.Status.ReleaseRollout.Generation = 1
		},
		"Deployment carries the served template": func(_ *appv1alpha1.App, d *appsv1.Deployment) {
			d.Spec.Template.Labels[labelRevision] = "rev-1"
		},
		"rollout completed": func(_ *appv1alpha1.App, d *appsv1.Deployment) {
			d.Status.Conditions[0].Reason = reasonNewReplicaSetAvailable
		},
		"template not observed yet": func(_ *appv1alpha1.App, d *appsv1.Deployment) { d.Status.ObservedGeneration = 2 },
		"parked": func(_ *appv1alpha1.App, d *appsv1.Deployment) {
			zero := int32(0)
			d.Spec.Replicas = &zero
		},
	} {
		app, dep := shape(change)
		if c := releaseWindowPassed(app, dep, now); c != nil {
			t.Errorf("%s: verdict = %+v, want none", name, c)
		}
	}
}
