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
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// instance_exits_test.go is w8/m158 t001. A running service's process that
// exits or is killed for memory restarts in place within seconds. Nothing
// recorded why: the event, when there was one, said a health check failed.

func exitedPod(name, revision string, restarts int32, t *corev1.ContainerStateTerminated) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{labelRevision: revision}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name: appContainerName, RestartCount: restarts,
			LastTerminationState: corev1.ContainerState{Terminated: t},
		}}},
	}
}

func terminated(code int32, reason string, at time.Time) *corev1.ContainerStateTerminated {
	return &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason, FinishedAt: metav1.NewTime(at)}
}

func TestInstanceExitsRecordTheCauseOfEachRestart(t *testing.T) {
	at := time.Date(2026, 11, 11, 13, 5, 14, 0, time.UTC)
	settled := at.Add(-time.Hour) // the release has been serving for an hour
	pods := []corev1.Pod{
		exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at)),
		exitedPod("web-b", "rev-9", 2, terminated(137, "OOMKilled", at.Add(90*time.Second))),
		exitedPod("web-c", "rev-9", 1, terminated(0, "Completed", at.Add(3*time.Minute))),
	}
	got := withInstanceExits(nil, nil, nil, pods, "rev-9", settled, at.Add(4*time.Minute))
	want := []appv1alpha1.InstanceExit{
		{Instance: "web-c", RestartCount: 1, ExitCode: 0, FinishedAt: metav1.NewTime(at.Add(3 * time.Minute))},
		{Instance: "web-b", RestartCount: 2, ExitCode: 137, OOMKilled: true, FinishedAt: metav1.NewTime(at.Add(90 * time.Second))},
		{Instance: "web-a", RestartCount: 1, ExitCode: 3, FinishedAt: metav1.NewTime(at)},
	}
	if len(got) != len(want) {
		t.Fatalf("exits = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Instance != want[i].Instance || got[i].RestartCount != want[i].RestartCount || got[i].ExitCode != want[i].ExitCode ||
			got[i].OOMKilled != want[i].OOMKilled || !got[i].FinishedAt.Equal(&want[i].FinishedAt) {
			t.Errorf("exit %d = %+v, want %+v (newest first)", i, got[i], want[i])
		}
	}

	// The same pods on a later pass add nothing and leave the slice alone, so
	// an unchanged status is not rewritten.
	again := withInstanceExits(nil, nil, got, pods, "rev-9", settled, at.Add(6*time.Minute))
	if len(again) != len(got) || &again[0] != &got[0] {
		t.Errorf("an unchanged pass rebuilt the list: %+v", again)
	}
	// The same instance crashing again is a new exit.
	pods[0] = exitedPod("web-a", "rev-9", 2, terminated(7, "Error", at.Add(5*time.Minute)))
	next := withInstanceExits(nil, nil, got, pods, "rev-9", settled, at.Add(6*time.Minute))
	if len(next) != 4 || next[0].Instance != "web-a" || next[0].RestartCount != 2 || next[0].ExitCode != 7 {
		t.Errorf("a second crash of web-a = %+v, want it first of four", next)
	}
}

func TestInstanceExitsLeaveOutWhatIsNotTheApplicationExiting(t *testing.T) {
	at := time.Date(2026, 11, 11, 13, 5, 14, 0, time.UTC)
	settled := at.Add(-30 * time.Second) // the rollout completed half a minute before
	for name, pod := range map[string]corev1.Pod{
		// The kubelet stopping a container (a failed liveness check, a drain).
		"killed with SIGKILL":  exitedPod("web-a", "rev-9", 1, terminated(137, "Error", at)),
		"stopped with SIGTERM": exitedPod("web-a", "rev-9", 1, terminated(143, "Error", at)),
		// A pod of another release: a rollout reports through rolloutFailure.
		"another release": exitedPod("web-a", "rev-10", 1, terminated(3, "Error", at)),
		// A crash while the release was still rolling out: it came up after,
		// and the previous release served until then.
		"a start-up crash of the rollout": exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at.Add(-time.Minute))),
		// An exit from long before this pass: the pod has carried it since.
		"an old exit": exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at.Add(-time.Hour))),
		// A container that has not restarted has not exited.
		"never restarted": exitedPod("web-a", "rev-9", 0, nil),
		// Another container of the pod.
		"a sidecar": func() corev1.Pod {
			p := exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at))
			p.Status.ContainerStatuses[0].Name = "edge-cache"
			return p
		}(),
	} {
		if got := withInstanceExits(nil, nil, nil, []corev1.Pod{pod}, "rev-9", settled, at.Add(time.Minute)); len(got) != 0 {
			t.Errorf("%s: recorded %+v", name, got)
		}
	}
}

func TestInstanceExitsKeepTheNewestTen(t *testing.T) {
	at := time.Date(2026, 11, 11, 13, 0, 0, 0, time.UTC)
	var recorded []appv1alpha1.InstanceExit
	for i := range 14 {
		pod := exitedPod("web-a", "rev-9", int32(i+1), terminated(1, "Error", at.Add(time.Duration(i)*time.Minute)))
		recorded = withInstanceExits(nil, nil, recorded, []corev1.Pod{pod}, "rev-9", at.Add(-time.Hour), at.Add(time.Duration(i)*time.Minute))
	}
	if len(recorded) != appv1alpha1.MaxInstanceExits {
		t.Fatalf("kept %d exits, want %d", len(recorded), appv1alpha1.MaxInstanceExits)
	}
	if recorded[0].RestartCount != 14 || recorded[len(recorded)-1].RestartCount != 5 {
		t.Errorf("kept restarts %s, want 14 down to 5", fmt.Sprint(recorded[0].RestartCount, "..", recorded[len(recorded)-1].RestartCount))
	}
}

// A rollout that is still in progress has no settled time, and nothing is the
// served release's to report until it has.
func TestRolloutSettledAtIsTheTimeTheNewReplicaSetBecameAvailable(t *testing.T) {
	done := metav1.NewTime(time.Date(2026, 11, 11, 13, 0, 0, 0, time.UTC))
	dep := &appsv1.Deployment{}
	if _, ok := rolloutSettledAt(dep); ok {
		t.Error("a Deployment with no Progressing condition reads as settled")
	}
	dep.Status.Conditions = []appsv1.DeploymentCondition{{Type: appsv1.DeploymentProgressing, Reason: "ReplicaSetUpdated", LastUpdateTime: done}}
	if _, ok := rolloutSettledAt(dep); ok {
		t.Error("a rollout in progress reads as settled")
	}
	dep.Status.Conditions[0].Reason = reasonNewReplicaSetAvailable
	if at, ok := rolloutSettledAt(dep); !ok || !at.Equal(done.Time) {
		t.Errorf("settled at %v (ok %v), want %v", at, ok, done.Time)
	}
}

// An exit that follows the outage is recorded as such, so bex-api writes no
// event for it: the kubelet restarting an instance that kept failing its
// health check, and every exit of a crash loop after its first. The mark is
// decided the first time the exit is seen and kept.
func TestInstanceExitsMarkAnExitThatFollowedTheOutage(t *testing.T) {
	at := time.Date(2026, 11, 11, 13, 5, 14, 0, time.UTC)
	settled := at.Add(-time.Hour)
	unreadySince := func(p corev1.Pod, since time.Time) corev1.Pod {
		p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(since)}}
		return p
	}
	for name, tc := range map[string]struct {
		pod  corev1.Pod
		want bool
	}{
		// The process died and took readiness with it in the same second.
		"a crash": {unreadySince(exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at)), at), false},
		// Two minutes of failed checks, then the platform restarted it.
		"a health-check restart": {unreadySince(exitedPod("web-a", "rev-9", 1, terminated(0, "Completed", at)), at.Add(-2*time.Minute)), true},
		// The second exit of a loop: unready since the first.
		"a crash loop's second exit": {unreadySince(exitedPod("web-a", "rev-9", 2, terminated(3, "Error", at)), at.Add(-20*time.Second)), true},
		// Seen only once it is ready again: taken as the cause.
		"already recovered": {func() corev1.Pod {
			p := exitedPod("web-a", "rev-9", 1, terminated(3, "Error", at))
			p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(at.Add(10 * time.Second))}}
			return p
		}(), false},
	} {
		got := withInstanceExits(nil, nil, nil, []corev1.Pod{tc.pod}, "rev-9", settled, at.Add(30*time.Second))
		if len(got) != 1 || got[0].AfterUnready != tc.want {
			t.Errorf("%s: exits = %+v, want one with afterUnready %v", name, got, tc.want)
			continue
		}
		// The mark does not change when the pod recovers and the exit is seen again.
		recovered := tc.pod
		recovered.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(at.Add(time.Minute))}}
		if again := withInstanceExits(nil, nil, got, []corev1.Pod{recovered}, "rev-9", settled, at.Add(2*time.Minute)); len(again) != 1 || again[0].AfterUnready != tc.want {
			t.Errorf("%s: the mark changed once the pod recovered: %+v", name, again)
		}
	}
}

// w4/m353 t006: round 394 recorded a health-check restart as an outage and
// then a second server_failed {nonZeroExit: 2}: whoami's answer to the
// liveness SIGTERM, first read after the replacement process was Ready again,
// when the pod no longer says it had been unready. The passes during the
// outage saw the instance running and unready, and that decides the exit.
// The same instance recovering in place and crashing later is still the cause.
func TestInstanceExitsRememberAnOutageTheRestartedPodNoLongerShows(t *testing.T) {
	flip := time.Date(2026, 11, 15, 5, 37, 4, 0, time.UTC)
	settled := flip.Add(-time.Hour)
	pod := func(restarts int32, state corev1.ContainerState, ready corev1.ConditionStatus, since time.Time, last *corev1.ContainerStateTerminated) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Namespace: "ws-a", Name: "web-a", Labels: map[string]string{labelRevision: "rev-9"}},
			Status: corev1.PodStatus{
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: ready, LastTransitionTime: metav1.NewTime(since)}},
				ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, RestartCount: restarts, State: state,
					LastTerminationState: corev1.ContainerState{Terminated: last},
				}},
			},
		}
	}
	running := corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(settled)}}
	unready := flip.Add(13 * time.Second) // readiness pulls it after 15 s of failures
	kill := terminated(2, "Error", flip.Add(65*time.Second))
	restarted := corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(kill.FinishedAt.Add(2 * time.Second))}}
	readyAgain := pod(1, restarted, corev1.ConditionTrue, kill.FinishedAt.Add(7*time.Second), kill)

	var runs unreadyRuns
	outage := pod(0, running, corev1.ConditionFalse, unready, nil)
	runs.note([]corev1.Pod{outage}, "rev-9", unready.Add(time.Second))
	runs.note([]corev1.Pod{outage}, "rev-9", unready.Add(40*time.Second))
	runs.note([]corev1.Pod{readyAgain}, "rev-9", kill.FinishedAt.Add(8*time.Second))
	got := withInstanceExits(&runs, nil, nil, []corev1.Pod{readyAgain}, "rev-9", settled, kill.FinishedAt.Add(8*time.Second))
	if len(got) != 1 || !got[0].AfterUnready || got[0].RestartCount != 1 || got[0].ExitCode != 2 {
		t.Fatalf("exits = %+v, want the liveness kill under restart count 1 marked afterUnready", got)
	}
	// Without the outage's passes, the pod alone takes the exit as the cause:
	// what produced the extra event.
	if got := withInstanceExits(nil, nil, nil, []corev1.Pod{readyAgain}, "rev-9", settled, kill.FinishedAt.Add(8*time.Second)); len(got) != 1 || got[0].AfterUnready {
		t.Fatalf("setup: exits without a memory = %+v, want the exit taken as the cause", got)
	}

	// The replacement is ready, so its run starts with nothing remembered: a
	// crash of the healthy instance is its own failure (w8/m158, w4/608).
	crash := terminated(3, "Error", kill.FinishedAt.Add(10*time.Minute))
	crashed := pod(2, restarted, corev1.ConditionFalse, crash.FinishedAt.Time, crash)
	if got := withInstanceExits(&runs, nil, nil, []corev1.Pod{crashed}, "rev-9", settled, crash.FinishedAt.Add(time.Second)); len(got) != 1 || got[0].AfterUnready {
		t.Errorf("a later crash of the healthy replacement = %+v, want its own failure", got)
	}

	// An instance that was unready for a while, recovered within the same run
	// and crashed later is the cause of that crash too.
	var flapped unreadyRuns
	flapped.note([]corev1.Pod{outage}, "rev-9", unready.Add(time.Second))
	flapped.note([]corev1.Pod{pod(0, running, corev1.ConditionTrue, unready.Add(20*time.Second), nil)}, "rev-9", unready.Add(21*time.Second))
	later := terminated(3, "Error", unready.Add(5*time.Minute))
	if got := withInstanceExits(&flapped, nil, nil, []corev1.Pod{pod(1, restarted, corev1.ConditionTrue, later.FinishedAt.Add(5*time.Second), later)}, "rev-9", settled, later.FinishedAt.Add(6*time.Second)); len(got) != 1 || got[0].AfterUnready {
		t.Errorf("a crash after the instance recovered = %+v, want its own failure", got)
	}

	// What is not seen again for instanceExitMaxAge is forgotten.
	var stale unreadyRuns
	stale.note([]corev1.Pod{outage}, "rev-9", unready)
	stale.note(nil, "rev-9", unready.Add(instanceExitMaxAge+time.Second))
	if _, ok := stale.since(&outage, 1); ok {
		t.Error("an entry not seen for instanceExitMaxAge was kept")
	}
}

// A first crash waits out a 10 s back-off with a restart count of 0, and the
// exit used to be read only once the container ran again: after bex-api had
// already recorded the outage it caused as a failed health check (w8/m158
// t009). Read before the restart, the exit carries the count the next run
// will have, so the restart itself adds nothing.
func TestInstanceExitsReadAnExitBeforeTheRestart(t *testing.T) {
	at := time.Date(2026, 11, 12, 7, 33, 48, 0, time.UTC)
	settled := at.Add(-time.Hour)
	pod := func(cs corev1.ContainerStatus) corev1.Pod {
		cs.Name = appContainerName
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "web-a", Labels: map[string]string{labelRevision: "rev-9"}},
			Status:     corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{cs}},
		}
	}
	crash := terminated(3, "Error", at)

	crash.ContainerID = "containerd://first"
	waiting := pod(corev1.ContainerStatus{
		RestartCount:         0,
		ContainerID:          "containerd://first",
		State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		LastTerminationState: corev1.ContainerState{Terminated: crash},
	})
	got := withInstanceExits(nil, nil, nil, []corev1.Pod{waiting}, "rev-9", settled, at.Add(2*time.Second))
	if len(got) != 1 || got[0].RestartCount != 1 || got[0].ExitCode != 3 || !got[0].FinishedAt.Equal(&crash.FinishedAt) {
		t.Fatalf("exits in back-off = %+v, want the exit under restart count 1", got)
	}

	running := pod(corev1.ContainerStatus{
		RestartCount:         1,
		ContainerID:          "containerd://second",
		State:                corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(at.Add(10 * time.Second))}},
		LastTerminationState: corev1.ContainerState{Terminated: crash},
	})
	again := withInstanceExits(nil, nil, got, []corev1.Pod{running}, "rev-9", settled, at.Add(15*time.Second))
	if len(again) != 1 || &again[0] != &got[0] {
		t.Errorf("the restart recorded the same exit again: %+v", again)
	}

	// A container that has just stopped, before any back-off: the same count.
	stopped := pod(corev1.ContainerStatus{RestartCount: 0, ContainerID: "containerd://first", State: corev1.ContainerState{Terminated: crash}})
	if got := withInstanceExits(nil, nil, nil, []corev1.Pod{stopped}, "rev-9", settled, at.Add(time.Second)); len(got) != 1 || got[0].RestartCount != 1 {
		t.Errorf("exits of a just-stopped container = %+v, want the exit under restart count 1", got)
	}
	// A later crash of a container that has run since: one more.
	second := terminated(3, "Error", at.Add(time.Minute))
	second.ContainerID = "containerd://second"
	if got := withInstanceExits(nil, nil, again, []corev1.Pod{pod(corev1.ContainerStatus{
		RestartCount:         1,
		ContainerID:          "containerd://second",
		State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		LastTerminationState: corev1.ContainerState{Terminated: second},
	})}, "rev-9", settled, at.Add(time.Minute+time.Second)); len(got) != 2 || got[0].RestartCount != 2 {
		t.Errorf("exits after a second crash = %+v, want the new exit under restart count 2 on top", got)
	}

	// A new container created but not yet started after the restart is already
	// counted: its last termination keeps the count it has.
	created := pod(corev1.ContainerStatus{
		RestartCount:         1,
		ContainerID:          "containerd://second",
		State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{}},
		LastTerminationState: corev1.ContainerState{Terminated: crash},
	})
	if got := withInstanceExits(nil, nil, nil, []corev1.Pod{created}, "rev-9", settled, at.Add(5*time.Second)); len(got) != 1 || got[0].RestartCount != 1 {
		t.Errorf("exits of a created, not yet started container = %+v, want the exit under restart count 1", got)
	}
	// Recorded under one count, the same exit read under another is known by
	// its finish time.
	if got := withInstanceExits(nil, nil, []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 7, ExitCode: 3, FinishedAt: crash.FinishedAt}},
		[]corev1.Pod{running}, "rev-9", settled, at.Add(15*time.Second)); len(got) != 1 {
		t.Errorf("the same exit under another count was recorded again: %+v", got)
	}

	// A container waiting to start for the first time has no exit.
	creating := pod(corev1.ContainerStatus{State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}}})
	if got := withInstanceExits(nil, nil, nil, []corev1.Pod{creating}, "rev-9", settled, at); len(got) != 0 {
		t.Errorf("exits of a container that never ran = %+v, want none", got)
	}
}

// A pod the platform stops (a scale-in, a drain, a rollout) or that finished
// some other way is not restarted, so its container stays Terminated with its
// answer to SIGTERM. That is not the application exiting (review of w8/m158
// t009). An eviction is recorded as one (TestInstanceExitsRecordAnEviction).
func TestInstanceExitsLeaveOutAPodThePlatformStopped(t *testing.T) {
	at := time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC)
	settled := at.Add(-time.Hour)
	stopped := func(name string) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{labelRevision: "rev-9"}},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, ContainerID: "containerd://x",
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed", ContainerID: "containerd://x", FinishedAt: metav1.NewTime(at)}},
			}}},
		}
	}
	deleting := stopped("web-scaled-in")
	deleting.DeletionTimestamp = &metav1.Time{Time: at.Add(-30 * time.Second)}
	// A graceful node shutdown fails the pod with reason Terminated.
	shutdown := stopped("web-node-shutdown")
	shutdown.Status.Phase, shutdown.Status.Reason = corev1.PodFailed, "Terminated"
	succeeded := stopped("web-succeeded")
	succeeded.Status.Phase = corev1.PodSucceeded
	// An evicted pod the platform is already deleting is a drain's.
	evictedDeleting := evictedPod("web-evicted-deleting", "rev-9", at)
	evictedDeleting.DeletionTimestamp = &metav1.Time{Time: at}
	if got := withInstanceExits(nil, nil, nil, []corev1.Pod{deleting, shutdown, succeeded, evictedDeleting}, "rev-9", settled, at.Add(time.Second)); len(got) != 0 {
		t.Errorf("exits = %+v, want none from pods the platform stopped", got)
	}
}

// evictedPod is a pod the kubelet evicted for writing past its
// ephemeral-storage limit at at, as a v1.36 kubelet left it on the mock
// cluster (w10/m780): Failed with reason Evicted and the message, no
// DisruptionTarget condition, the app container killed at at, and Ready
// False two seconds later.
func evictedPod(name, revision string, at time.Time) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{labelRevision: revision}},
		Status: corev1.PodStatus{
			Phase:   corev1.PodFailed,
			Reason:  "Evicted",
			Message: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi. ",
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse, Reason: "PodFailed",
				LastTransitionTime: metav1.NewTime(at.Add(2 * time.Second))}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, ContainerID: "containerd://9572",
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: 137, Reason: "Error", ContainerID: "containerd://9572", FinishedAt: metav1.NewTime(at)}},
			}},
		},
	}
}

// w10/m780: an evicted instance of the serving release is recorded once, as
// its eviction with the kubelet's message, never as its process's SIGKILL.
func TestInstanceExitsRecordAnEviction(t *testing.T) {
	at := time.Date(2026, 12, 5, 6, 11, 54, 0, time.UTC)
	settled := at.Add(-time.Hour)
	pods := []corev1.Pod{evictedPod("web-a", "rev-9", at)}
	got := withInstanceExits(nil, nil, nil, pods, "rev-9", settled, at.Add(10*time.Second))
	want := appv1alpha1.InstanceExit{
		Instance: "web-a", RestartCount: 1, Evicted: true,
		EvictionMessage: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.",
		FinishedAt:      metav1.NewTime(at),
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("exits = %+v, want only %+v", got, want)
	}
	// Seen again on every later pass while the evicted pod waits for garbage
	// collection, it adds nothing and leaves the slice alone.
	if again := withInstanceExits(nil, nil, got, pods, "rev-9", settled, at.Add(time.Minute)); len(again) != 1 || &again[0] != &got[0] {
		t.Errorf("a later pass changed the record: %+v", again)
	}
	// A pod that crashed before it was evicted keeps both: the crash under
	// the count it restarted with, the eviction under the next.
	crashed := evictedPod("web-b", "rev-9", at)
	crashed.Status.ContainerStatuses[0].RestartCount = 1
	crashed.Status.ContainerStatuses[0].LastTerminationState.Terminated = terminated(3, "Error", at.Add(-2*time.Minute))
	both := withInstanceExits(nil, nil, nil, []corev1.Pod{crashed}, "rev-9", settled, at.Add(10*time.Second))
	if len(both) != 1 || both[0].RestartCount != 2 || !both[0].Evicted {
		t.Errorf("crashed then evicted = %+v, want the eviction under restart count 2", both)
	}

	for name, pod := range map[string]corev1.Pod{
		// A pod of another release: a rollout reports through rolloutFailure.
		"another release": evictedPod("web-a", "rev-10", at),
		// An eviction while the release was still rolling out.
		"during the rollout": evictedPod("web-a", "rev-9", settled.Add(-time.Minute)),
		// An evicted pod from long ago, first read by a new operator.
		"an old eviction": evictedPod("web-a", "rev-9", at.Add(-time.Hour+time.Minute)),
	} {
		if got := withInstanceExits(nil, nil, nil, []corev1.Pod{pod}, "rev-9", settled, at.Add(10*time.Second)); len(got) != 0 {
			t.Errorf("%s: recorded %+v", name, got)
		}
	}
}

// A node-pressure eviction is dated by the DisruptionTarget condition the
// kubelet sets when it decides, and one whose container left no finish time
// by when the pod stopped being ready.
func TestInstanceExitsDateAnEviction(t *testing.T) {
	at := time.Date(2026, 12, 5, 6, 11, 54, 0, time.UTC)
	pressure := evictedPod("web-a", "rev-9", at)
	pressure.Status.Message = "The node was low on resource: memory. Threshold quantity: 100Mi, available: 80Mi. "
	pressure.Status.Conditions = append(pressure.Status.Conditions, corev1.PodCondition{Type: corev1.DisruptionTarget,
		Status: corev1.ConditionTrue, Reason: "TerminationByKubelet", LastTransitionTime: metav1.NewTime(at.Add(-5 * time.Second))})
	unknown := evictedPod("web-b", "rev-9", at)
	unknown.Status.ContainerStatuses[0].State.Terminated = &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "ContainerStatusUnknown"}
	undated := evictedPod("web-c", "rev-9", at)
	undated.Status.Conditions = nil
	undated.Status.ContainerStatuses[0].State.Terminated = &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "ContainerStatusUnknown"}

	got := withInstanceExits(nil, nil, nil, []corev1.Pod{pressure, unknown, undated}, "rev-9", at.Add(-time.Hour), at.Add(10*time.Second))
	if len(got) != 2 || got[0].Instance != "web-b" || !got[0].FinishedAt.Time.Equal(at.Add(2*time.Second)) ||
		got[1].Instance != "web-a" || !got[1].FinishedAt.Time.Equal(at.Add(-5*time.Second)) {
		t.Fatalf("exits = %+v, want web-b at its Ready transition and web-a at its DisruptionTarget, and no undated one", got)
	}
}
