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
	"regexp"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
)

// A health-check restart (w5/m816). Render: "If an instance fails consecutive
// health checks for 60 seconds, Render automatically restarts the instance.
// In this case, Render notifies you according to your settings." The kubelet
// does that through the liveness probe, and its container status says only
// that the process exited, often with 137 or 143, the statuses of a container
// the platform stopped. What says why is the kubelet's Killing event on the
// pod: "Container app failed liveness probe, will be restarted". The pod's
// events are listed once per exit of a run that had been serving, through the
// API reader (health_check_result.go says why), and the answer is kept.

// killingEventReason is the kubelet's event reason for a container it stops.
const killingEventReason = "Killing"

// livenessKillMessage is the kubelet's Killing message for a container whose
// liveness check failed, with the container's name.
var livenessKillMessage = regexp.MustCompile(`^(?:\(combined from similar events\): )?Container (\S+) failed liveness probe`)

// healthCheckKill is what a pod's events say about one exit of its app
// container.
type healthCheckKill struct {
	// killed is true when the kubelet restarted the container because its
	// liveness check failed.
	killed bool
	// result is what the failing check last got back, in Render's words; ""
	// when no event carried one.
	result string
	// final is true when the answer will not change: the kill was seen, or
	// the events were read long enough after the exit for a kill to be
	// recorded (healthCheckReadRetry).
	final bool
	// finished is when the exit happened, for forgetting it.
	finished time.Time
}

// killedForHealth answers healthCheckKill for the app container cs of pod
// whose run ended at t, recorded under restarts. A nil one knows of no kill.
type killedForHealth func(pod *corev1.Pod, cs corev1.ContainerStatus, t *corev1.ContainerStateTerminated, restarts int32) healthCheckKill

// healthCheckKills keeps each final answer, by run, until the exit is past
// recording (instanceExitMaxAge).
type healthCheckKills struct {
	m sync.Map // unreadyRun -> healthCheckKill
}

func (k *healthCheckKills) load(run unreadyRun) (healthCheckKill, bool) {
	v, ok := k.m.Load(run)
	if !ok {
		return healthCheckKill{}, false
	}
	return v.(healthCheckKill), true
}

func (k *healthCheckKills) store(run unreadyRun, kill healthCheckKill, now time.Time) {
	k.m.Store(run, kill)
	k.m.Range(func(key, value any) bool {
		if now.Sub(value.(healthCheckKill).finished) > instanceExitMaxAge {
			k.m.Delete(key)
		}
		return true
	})
}

// healthCheckRestart lists pod's events, once per exit unless the first read
// came too soon after it, and answers whether the kubelet restarted cs in the
// run that ended at t because its health check failed. With no API reader it
// knows of none.
func (r *AppReconciler) healthCheckRestart(ctx context.Context, pod *corev1.Pod, cs corev1.ContainerStatus, t *corev1.ContainerStateTerminated, restarts int32, now time.Time) healthCheckKill {
	run := runOf(pod, restarts)
	if kill, ok := r.healthCheckKills.load(run); ok {
		return kill
	}
	if r.APIReader == nil {
		return healthCheckKill{final: true}
	}
	var events corev1.EventList
	if err := r.APIReader.List(ctx, &events, client.InNamespace(pod.Namespace),
		client.MatchingFields{"involvedObject.name": pod.Name}); err != nil {
		logf.FromContext(ctx).V(1).Info("listing an instance's events failed",
			"pod", pod.Name, "error", err.Error())
		return healthCheckKill{}
	}
	kill := livenessKillOf(events.Items, pod, cs, t)
	kill.final = kill.killed || now.Sub(t.FinishedAt.Time) >= healthCheckReadRetry
	kill.finished = t.FinishedAt.Time
	if kill.final {
		r.healthCheckKills.store(run, kill, now)
	}
	return kill
}

// livenessKillOf reads events, all of pod's, for a liveness kill of cs during
// the run that ended at t, and what the failing check last got back.
func livenessKillOf(events []corev1.Event, pod *corev1.Pod, cs corev1.ContainerStatus, t *corev1.ContainerStateTerminated) healthCheckKill {
	container := "spec.containers{" + cs.Name + "}"
	for _, e := range events {
		m := livenessKillMessage.FindStringSubmatch(e.Message)
		if e.Reason != killingEventReason || m == nil || m[1] != cs.Name ||
			e.InvolvedObject.UID != "" && e.InvolvedObject.UID != pod.UID ||
			e.InvolvedObject.FieldPath != "" && e.InvolvedObject.FieldPath != container ||
			!seenDuring(e, t.StartedAt.Time, t.FinishedAt.Time) {
			continue
		}
		stall := &probeStall{pod: pod, status: cs, probe: livenessProbeOf(pod, cs.Name)}
		return healthCheckKill{killed: true, result: newestHealthCheckResult(events, stall)}
	}
	return healthCheckKill{}
}

// seenDuring reports whether e happened between from and to, inclusive. A
// repeated event keeps its first and its latest time.
func seenDuring(e corev1.Event, from, to time.Time) bool {
	for _, at := range []time.Time{e.FirstTimestamp.Time, eventLastSeen(e)} {
		if !at.IsZero() && !at.Before(from) && !at.After(to) {
			return true
		}
	}
	return false
}

// livenessProbeOf is the liveness probe of pod's container name; an empty
// probe when it has none, which words a result as a TCP check's.
func livenessProbeOf(pod *corev1.Pod, name string) *corev1.Probe {
	for _, c := range pod.Spec.Containers {
		if c.Name == name && c.LivenessProbe != nil {
			return c.LivenessProbe
		}
	}
	return &corev1.Probe{}
}
