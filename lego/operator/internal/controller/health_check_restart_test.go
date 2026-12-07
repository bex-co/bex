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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// health_check_restart_test.go is w5/m816 t001. The kubelet restarting an
// instance that had been serving, because its health check kept failing, is
// recorded with its cause and status, 137 and 143 included; the platform
// stopping a container for any other reason still is not.

// livenessKilledPod is web-a of rev-9 whose run started at started, went
// unready at unready, and was ended at at with code, as the kubelet leaves it
// once the replacement process runs and is not ready yet.
func livenessKilledPod(code int32, started, unready, at time.Time) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ws-a", Name: "web-a", UID: "uid-a", Labels: map[string]string{labelRevision: "rev-9"}},
		Status: corev1.PodStatus{
			Phase:      corev1.PodRunning,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(unready)}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, RestartCount: 1,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(at.Add(time.Second))}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: code, Reason: "Error", StartedAt: metav1.NewTime(started), FinishedAt: metav1.NewTime(at),
				}},
			}},
		},
	}
}

// killedAs answers every exit with kill, counting the questions.
func killedAs(kill healthCheckKill, asked *int) killedForHealth {
	return func(*corev1.Pod, corev1.ContainerStatus, *corev1.ContainerStateTerminated, int32) healthCheckKill {
		*asked++
		return kill
	}
}

func TestInstanceExitsRecordAHealthCheckRestart(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	started, unready := at.Add(-time.Hour), at.Add(-105*time.Second) // 45 s to the kill, 60 s of drain
	settled := started.Add(-time.Minute)
	killed := healthCheckKill{killed: true, result: "HTTP health check failed with status code 500", final: true}
	for _, code := range []int32{137, 143, 0, 2} {
		var asked int
		got := withInstanceExits(nil, killedAs(killed, &asked), nil, []corev1.Pod{livenessKilledPod(code, started, unready, at)}, "rev-9", settled, at.Add(5*time.Second))
		if len(got) != 1 || !got[0].Unhealthy || got[0].ExitCode != code || got[0].RestartCount != 1 ||
			got[0].HealthCheckResult != killed.result || !got[0].AfterUnready {
			t.Errorf("exit %d: exits = %+v, want one health-check restart keeping its status and the check's result", code, got)
		}
	}

	// The same exit without the kill on record is the platform's stop of a
	// container (137, 143) or a process that exited after the outage.
	var asked int
	for code, want := range map[int32]int{137: 0, 143: 0, 2: 1} {
		got := withInstanceExits(nil, killedAs(healthCheckKill{final: true}, &asked), nil, []corev1.Pod{livenessKilledPod(code, started, unready, at)}, "rev-9", settled, at.Add(15*time.Second))
		if len(got) != want || want == 1 && (got[0].Unhealthy || !got[0].AfterUnready) {
			t.Errorf("exit %d with no kill on record: exits = %+v, want %d plain exit(s)", code, got, want)
		}
	}
}

// An answer that can still change keeps an exit that followed the outage out
// of status for now: recorded as a plain exit, it would stay one. A crash that
// caused its outage is recorded at once, before bex-api samples the outage
// (w8/m158 t009).
func TestInstanceExitsWaitForTheKillToBeRecorded(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	started := at.Add(-time.Hour)
	settled := started.Add(-time.Minute)
	var asked int
	pending := killedAs(healthCheckKill{}, &asked)
	if got := withInstanceExits(nil, pending, nil, []corev1.Pod{livenessKilledPod(0, started, at.Add(-105*time.Second), at)}, "rev-9", settled, at.Add(2*time.Second)); len(got) != 0 {
		t.Errorf("an exit after the outage with the kill unknown yet = %+v, want it left for a later pass", got)
	}
	crash := livenessKilledPod(3, started, at, at)
	if got := withInstanceExits(nil, pending, nil, []corev1.Pod{crash}, "rev-9", settled, at.Add(2*time.Second)); len(got) != 1 || got[0].Unhealthy || got[0].AfterUnready {
		t.Errorf("a crash with the kill unknown yet = %+v, want it recorded as its outage's cause", got)
	}
}

// Only a run that had been serving is asked about: a run that never became
// ready is still the outage an earlier run began (and a new instance of a
// scale-up that never became ready is no serving instance, w4/664). A memory
// kill is a memory kill.
func TestInstanceExitsAskOnlyAboutARunThatServed(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	settled := at.Add(-2 * time.Hour)
	killed := healthCheckKill{killed: true, final: true}
	for name, pod := range map[string]corev1.Pod{
		// Unready since before the run started: a replacement that never
		// became ready, or a new instance.
		"never ready": livenessKilledPod(137, at.Add(-3*time.Minute), at.Add(-10*time.Minute), at),
		// Unready from the second it started: the pod's first Ready=False.
		"unready since it started": livenessKilledPod(137, at.Add(-3*time.Minute), at.Add(-3*time.Minute), at),
		"killed for memory": func() corev1.Pod {
			p := livenessKilledPod(137, at.Add(-time.Hour), at.Add(-time.Minute), at)
			p.Status.ContainerStatuses[0].LastTerminationState.Terminated.Reason = containerReasonOOMKilled
			return p
		}(),
	} {
		var asked int
		got := withInstanceExits(nil, killedAs(killed, &asked), nil, []corev1.Pod{pod}, "rev-9", settled, at.Add(5*time.Second))
		if asked != 0 || len(got) == 1 && got[0].Unhealthy {
			t.Errorf("%s: asked %d time(s), exits = %+v, want no health-check restart", name, asked, got)
		}
	}

	// What the passes during the run saw decides, once the pod is ready
	// again; with nothing seen, the run is taken as one that served.
	pod := livenessKilledPod(143, at.Add(-time.Hour), at.Add(-time.Minute), at)
	pod.Status.Conditions[0] = corev1.PodCondition{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(at.Add(8 * time.Second))}
	var asked int
	if got := withInstanceExits(nil, killedAs(killed, &asked), nil, []corev1.Pod{pod}, "rev-9", settled, at.Add(10*time.Second)); len(got) != 1 || !got[0].Unhealthy {
		t.Errorf("ready again, nothing seen: exits = %+v, want the health-check restart", got)
	}
	var runs unreadyRuns
	neverReady := pod.DeepCopy()
	neverReady.Status.Conditions[0] = corev1.PodCondition{Type: corev1.PodReady, Status: corev1.ConditionFalse, LastTransitionTime: metav1.NewTime(at.Add(-2 * time.Hour))}
	neverReady.Status.ContainerStatuses[0] = corev1.ContainerStatus{Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	runs.note([]corev1.Pod{*neverReady}, "rev-9", at.Add(-30*time.Second))
	asked = 0
	if got := withInstanceExits(&runs, killedAs(killed, &asked), nil, []corev1.Pod{pod}, "rev-9", settled, at.Add(10*time.Second)); asked != 0 || len(got) != 0 {
		t.Errorf("ready again after a run seen never ready: asked %d, exits = %+v, want none", asked, got)
	}
}

// A pod the platform stops, for a rollout, a drain, a scale-down or a
// suspend, is deleted rather than restarted, and its exit is never asked
// about.
func TestInstanceExitsNeverAskAboutAPodThePlatformStopped(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	deleting := livenessKilledPod(143, at.Add(-time.Hour), at.Add(-time.Minute), at)
	deleting.DeletionTimestamp = &metav1.Time{Time: at.Add(-time.Minute)}
	oldRelease := livenessKilledPod(143, at.Add(-time.Hour), at.Add(-time.Minute), at)
	oldRelease.Labels[labelRevision] = "rev-8"
	var asked int
	killed := killedAs(healthCheckKill{killed: true, final: true}, &asked)
	if got := withInstanceExits(nil, killed, nil, []corev1.Pod{deleting, oldRelease}, "rev-9", at.Add(-2*time.Hour), at.Add(5*time.Second)); asked != 0 || len(got) != 0 {
		t.Errorf("asked %d time(s), exits = %+v, want none", asked, got)
	}
}

func TestLivenessKillOfReadsTheKubeletsEvents(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	pod := livenessKilledPod(137, at.Add(-time.Hour), at.Add(-105*time.Second), at)
	pod.Spec.Containers = []corev1.Container{{Name: appContainerName, LivenessProbe: &corev1.Probe{ProbeHandler: healthProbeExecHandler("/healthz", 10000, ""), TimeoutSeconds: 5}}}
	cs := pod.Status.ContainerStatuses[0]
	term := cs.LastTerminationState.Terminated
	event := func(reason, message string, last time.Time) corev1.Event {
		return corev1.Event{
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: pod.Name, UID: pod.UID, FieldPath: "spec.containers{" + appContainerName + "}"},
			Reason:         reason, Message: message,
			FirstTimestamp: metav1.NewTime(last.Add(-time.Hour)), LastTimestamp: metav1.NewTime(last),
		}
	}
	kill := event(killingEventReason, "Container app failed liveness probe, will be restarted", at.Add(-60*time.Second))
	kill.FirstTimestamp = kill.LastTimestamp
	unhealthy := event(unhealthyEventReason, "Liveness probe failed: health-probe: HTTP health check failed with status code 500", at.Add(-61*time.Second))
	older := event(unhealthyEventReason, "Readiness probe failed: health-probe: HTTP health check failed with status code 503", at.Add(-90*time.Second))

	got := livenessKillOf([]corev1.Event{older, kill, unhealthy}, &pod, cs, term)
	if !got.killed || got.result != "HTTP health check failed with status code 500" {
		t.Fatalf("kill = %+v, want killed with the newest check's result", got)
	}
	// The same kill repeated keeps its first and latest times: either dates it.
	repeated := kill
	repeated.FirstTimestamp, repeated.LastTimestamp, repeated.Count = metav1.NewTime(at.Add(-60*time.Second)), metav1.NewTime(at.Add(time.Hour)), 2
	if got := livenessKillOf([]corev1.Event{repeated}, &pod, cs, term); !got.killed || got.result != "" {
		t.Errorf("a repeated kill first seen in this run = %+v, want killed with no result", got)
	}

	for name, e := range map[string]corev1.Event{
		"a rollout, drain or scale-down": event(killingEventReason, "Stopping container app", at.Add(-60*time.Second)),
		"the startup check":              event(killingEventReason, "Container app failed startup probe, will be restarted", at.Add(-60*time.Second)),
		"another container":              event(killingEventReason, "Container edge-cache failed liveness probe, will be restarted", at.Add(-60*time.Second)),
		"an earlier run's kill": func() corev1.Event {
			e := kill
			e.FirstTimestamp, e.LastTimestamp = metav1.NewTime(at.Add(-2*time.Hour)), metav1.NewTime(at.Add(-2*time.Hour))
			return e
		}(),
		"another pod of the same name": func() corev1.Event {
			e := kill
			e.InvolvedObject.UID = types.UID("uid-old")
			return e
		}(),
		"a failed check, no kill": unhealthy,
	} {
		if got := livenessKillOf([]corev1.Event{e}, &pod, cs, term); got.killed {
			t.Errorf("%s: read as a health-check restart", name)
		}
	}
}

func TestHealthCheckKillsForgetWhatIsPastRecording(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 2, 0, 0, time.UTC)
	var kills healthCheckKills
	old, fresh := unreadyRun{pod: "ws-a/web-a", restarts: 1}, unreadyRun{pod: "ws-a/web-a", restarts: 2}
	kills.store(old, healthCheckKill{killed: true, final: true, finished: at}, at)
	kills.store(fresh, healthCheckKill{final: true, finished: at.Add(instanceExitMaxAge)}, at.Add(instanceExitMaxAge+time.Second))
	if _, ok := kills.load(old); ok {
		t.Error("an answer about an exit past recording was kept")
	}
	if got, ok := kills.load(fresh); !ok || !got.final {
		t.Errorf("the fresh answer = %+v (kept %v), want it kept", got, ok)
	}
}
