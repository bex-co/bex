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
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// containerReasonOOMKilled is the reason a container's terminated state carries
// when the kernel killed it for exceeding its memory limit.
const containerReasonOOMKilled = "OOMKilled"

// Exit statuses a container gets when it is stopped from outside: SIGKILL and
// SIGTERM. The kubelet ends a container that way for a failed liveness check,
// a rollout or a drain, none of which is the application exiting, so they are
// not recorded as its exits. An out-of-memory kill also reports 137 and is
// told apart by its reason, and a restart for a failed health check by the
// kubelet's event (InstanceExit.Unhealthy, w5/m816).
const (
	exitStatusSIGKILL = 137
	exitStatusSIGTERM = 143
)

// instanceExitMaxAge is how old an exit may be when it is first seen. A pod
// keeps its last termination for as long as it lives, so without the bound
// the first pass of an operator that learns to read it would record crashes
// from days ago as if they had just happened. A pod's status change wakes
// the reconcile within seconds, so a fresh exit is never this old.
const instanceExitMaxAge = 10 * time.Minute

// recordInstanceExits notes how the serving release's instances last exited
// (status.instanceExits, w8/m158). Render: "An Instance Failed event occurs
// when your service's application exits unexpectedly… the event might include
// an exit code." A crashed or memory-killed process restarts in place within
// seconds, so bex-api's sampling of the Ready condition usually never saw it,
// and when it did it could only say a health check failed. The pod carries the
// cause: the app container's last termination.
//
// Only the release that is serving is read, and only what happened after its
// rollout settled. A release whose rollout is failing reports its exit through
// status.rolloutFailure (recordRolloutExit) and its deploy, and one that
// crashed once while starting and then came up never took the service down:
// the previous release served until it was Ready. A service with a disk is the
// exception, since its rollout stops the old instance first, and bex-api names
// that outage by status.rolloutFailure too (recordCrashingRollout).
func (r *AppReconciler) recordInstanceExits(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) {
	if dep == nil || dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 || app.Status.ActiveRevision == "" {
		return
	}
	settled, ok := rolloutSettledAt(dep)
	if !ok {
		return
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return
	}
	now := time.Now()
	r.unreadyRuns.note(pods.Items, app.Status.ActiveRevision, now)
	killed := func(pod *corev1.Pod, cs corev1.ContainerStatus, t *corev1.ContainerStateTerminated, restarts int32) healthCheckKill {
		return r.healthCheckRestart(ctx, pod, cs, t, restarts, now)
	}
	app.Status.InstanceExits = withInstanceExits(&r.unreadyRuns, killed, app.Status.InstanceExits, pods.Items, app.Status.ActiveRevision, settled, now)
}

// rolloutSettledAt is when dep's current rollout completed: the time
// Kubernetes marked its new ReplicaSet available. ok is false while a rollout
// is still in progress, when no exit is the served release's to report.
func rolloutSettledAt(dep *appsv1.Deployment) (time.Time, bool) {
	c := deploymentCondition(dep, appsv1.DeploymentProgressing)
	if c == nil || c.Reason != reasonNewReplicaSetAvailable {
		return time.Time{}, false
	}
	if !c.LastUpdateTime.IsZero() {
		return c.LastUpdateTime.Time, true
	}
	return c.LastTransitionTime.Time, true
}

// instanceExitUnreadySlack is how much earlier than its process's exit an
// instance must have stopped being ready for the exit to count as following
// the outage rather than causing it. A process that dies takes readiness with
// it in the same instant, and the two times are recorded to the second.
const instanceExitUnreadySlack = 3 * time.Second

// unreadyBefore reports whether pod had already stopped being ready before
// its process exited at finished (InstanceExit.AfterUnready). A pod that is
// ready again no longer says when it was not, so it answers from what
// unreadyRuns saw while the process still ran; with nothing seen, false: the
// exit is then taken as the cause. The answer is recorded with the exit the
// first time it is seen.
func unreadyBefore(runs *unreadyRuns, pod *corev1.Pod, restarts int32, finished time.Time) bool {
	before := finished.Add(-instanceExitUnreadySlack)
	if since, ok := runs.since(pod, restarts); ok && since.Before(before) {
		return true
	}
	c := podReadyCondition(pod)
	return c != nil && c.Status != corev1.ConditionTrue && c.LastTransitionTime.Time.Before(before)
}

func podReadyCondition(pod *corev1.Pod) *corev1.PodCondition {
	for i := range pod.Status.Conditions {
		if pod.Status.Conditions[i].Type == corev1.PodReady {
			return &pod.Status.Conditions[i]
		}
	}
	return nil
}

// unreadyRuns remembers when each running app container's instance stopped
// being ready, by pod and the restart count its exit will be recorded under
// (w4/m353 t006). The pod's own Ready condition says so only until the
// instance is ready again. A health-check restart is a liveness kill about
// 45 s after readiness failed, and its replacement process is ready a few
// seconds later: an exit first read after that, or whose first reading's
// status write was lost, was taken as the cause of the outage and recorded
// as a second Instance Failed. The outage itself is seen on the passes its
// readiness change wakes, long before the kill. Held in memory: after an
// operator restart, an exit falls back to the pod's condition alone.
type unreadyRuns struct {
	m sync.Map // unreadyRun -> unreadySeen
}

type unreadyRun struct {
	pod      string // namespace/name
	restarts int32
}

type unreadySeen struct {
	since, last time.Time
}

func runOf(pod *corev1.Pod, restarts int32) unreadyRun {
	return unreadyRun{pod: pod.Namespace + "/" + pod.Name, restarts: restarts}
}

// note records the revision's running, not-ready instances and forgets one
// that is ready again within the same run, so a later crash of a recovered
// instance still counts as its cause. Entries not seen for instanceExitMaxAge
// are dropped: their exit is past recording too.
func (u *unreadyRuns) note(pods []corev1.Pod, revision string, now time.Time) {
	for i := range pods {
		pod := &pods[i]
		if pod.Labels[labelRevision] != revision || !pod.DeletionTimestamp.IsZero() {
			continue
		}
		ready := podReadyCondition(pod)
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name != appContainerName || cs.State.Running == nil || ready == nil {
				continue
			}
			run := runOf(pod, cs.RestartCount+1)
			if ready.Status == corev1.ConditionTrue {
				u.m.Delete(run)
				continue
			}
			seen := unreadySeen{since: ready.LastTransitionTime.Time, last: now}
			if prev, ok := u.m.Load(run); ok && prev.(unreadySeen).since.Before(seen.since) {
				seen.since = prev.(unreadySeen).since
			}
			u.m.Store(run, seen)
		}
	}
	u.m.Range(func(key, value any) bool {
		if now.Sub(value.(unreadySeen).last) > instanceExitMaxAge {
			u.m.Delete(key)
		}
		return true
	})
}

// since is when the run of pod whose exit is recorded under restarts was
// seen to stop being ready. A nil u has seen nothing.
func (u *unreadyRuns) since(pod *corev1.Pod, restarts int32) (time.Time, bool) {
	if u == nil {
		return time.Time{}, false
	}
	v, ok := u.m.Load(runOf(pod, restarts))
	if !ok {
		return time.Time{}, false
	}
	return v.(unreadySeen).since, true
}

// lastExit is the app container's latest exit and the restart count it is
// recorded under: the count of the run that follows it. A container that has
// just stopped, or is waiting out its restart back-off, has not been
// restarted yet, so its exit is the one the next run will carry, one more
// than the count now; a container running again shows the exit that preceded
// it as its last termination, under the count it has. Read before the
// restart, an exit is in status on the same write that drops readiness: a
// first crash waits a 10 s back-off with a restart count of 0, and read only
// after it the exit reached bex-api after the outage it caused, which then got
// an event of its own too (w8/m158 t009).
//
// A waiting container is the one that exited (its back-off) only when the
// status still names the exited container; a new container created but not
// yet started is already counted, and its last termination keeps the count
// it has.
func lastExit(cs corev1.ContainerStatus) (*corev1.ContainerStateTerminated, int32) {
	switch {
	case cs.State.Terminated != nil:
		return cs.State.Terminated, cs.RestartCount + 1
	case cs.State.Waiting != nil && cs.LastTerminationState.Terminated != nil:
		t := cs.LastTerminationState.Terminated
		if t.ContainerID != "" && t.ContainerID == cs.ContainerID {
			return t, cs.RestartCount + 1
		}
		return t, cs.RestartCount
	}
	return cs.LastTerminationState.Terminated, cs.RestartCount
}

// withInstanceExits adds the exits the pods of revision show to recorded and
// returns the newest appv1alpha1.MaxInstanceExits, newest first. An exit from
// before since, the time the release's rollout settled, is a start-up crash
// of the rollout and is left out. It returns recorded itself when the pods
// show nothing new, so an unchanged status is not rewritten.
func withInstanceExits(runs *unreadyRuns, killed killedForHealth, recorded []appv1alpha1.InstanceExit, pods []corev1.Pod, revision string, since, now time.Time) []appv1alpha1.InstanceExit {
	var found []appv1alpha1.InstanceExit
	for i := range pods {
		pod := &pods[i]
		// A pod being deleted (a scale-in, a drain, a rollout) is stopped by
		// the platform, and its process's answer to SIGTERM, often 0, is not
		// the application exiting.
		if pod.Labels[labelRevision] != revision || !pod.DeletionTimestamp.IsZero() {
			continue
		}
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Name != appContainerName {
				continue
			}
			exit, ok := instanceExit(runs, killed, pod, cs, since, now)
			// The same exit is never recorded under two counts: it is known by
			// its instance and either its count or its finish time.
			if !ok || slices.ContainsFunc(recorded, func(e appv1alpha1.InstanceExit) bool {
				return e.Instance == exit.Instance && (e.RestartCount == exit.RestartCount || e.FinishedAt.Equal(&exit.FinishedAt))
			}) {
				continue
			}
			found = append(found, exit)
		}
	}
	if len(found) == 0 {
		return recorded
	}
	all := append(found, recorded...)
	// A total order, so exits that finished in the same second keep the same
	// places from pass to pass and the kept set does not flip at the bound.
	slices.SortFunc(all, func(a, b appv1alpha1.InstanceExit) int {
		return cmp.Or(
			b.FinishedAt.Compare(a.FinishedAt.Time),
			cmp.Compare(a.Instance, b.Instance),
			cmp.Compare(b.RestartCount, a.RestartCount),
		)
	})
	if len(all) > appv1alpha1.MaxInstanceExits {
		all = all[:appv1alpha1.MaxInstanceExits]
	}
	return all
}

// instanceExit is how the app container cs of pod last ended, when that is
// the serving release's to report: an exit since the release settled, or the
// pod's eviction (w10/m780). A pod that finished any other way is stopped by
// the platform, and the kubelet does not restart it, so its container stays
// Terminated with its answer to SIGTERM.
//
// An exit of a run that had been serving is asked of killed, which reads the
// pod's events, whether the kubelet restarted it for a failed health check
// (w5/m816); such an exit is recorded whatever its status. One that followed
// the outage while killed cannot tell yet waits for a later pass: recorded
// as a plain exit, it would stay one. An exit of a run that never became
// ready is the outage an earlier run began, never its own restart.
func instanceExit(runs *unreadyRuns, killed killedForHealth, pod *corev1.Pod, cs corev1.ContainerStatus, since, now time.Time) (appv1alpha1.InstanceExit, bool) {
	if podEvicted(pod) {
		return instanceEviction(runs, pod, cs, since, now)
	}
	if pod.Status.Phase == corev1.PodFailed || pod.Status.Phase == corev1.PodSucceeded {
		return appv1alpha1.InstanceExit{}, false
	}
	t, restarts := lastExit(cs)
	if t == nil || restarts <= 0 || t.FinishedAt.Time.Before(since) || now.Sub(t.FinishedAt.Time) > instanceExitMaxAge {
		return appv1alpha1.InstanceExit{}, false
	}
	exit := appv1alpha1.InstanceExit{
		Instance: pod.Name, RestartCount: restarts, ExitCode: t.ExitCode, OOMKilled: t.Reason == containerReasonOOMKilled,
		FinishedAt: t.FinishedAt, AfterUnready: unreadyBefore(runs, pod, restarts, t.FinishedAt.Time),
	}
	if !exit.OOMKilled && killed != nil && servedInRun(runs, pod, restarts, t.StartedAt.Time) {
		switch kill := killed(pod, cs, t, restarts); {
		case kill.killed:
			exit.Unhealthy, exit.HealthCheckResult = true, kill.result
			return exit, true
		case !kill.final && exit.AfterUnready:
			return appv1alpha1.InstanceExit{}, false
		}
	}
	if !exit.OOMKilled && (t.ExitCode == exitStatusSIGKILL || t.ExitCode == exitStatusSIGTERM) {
		return appv1alpha1.InstanceExit{}, false
	}
	return exit, true
}

// servedInRun reports whether pod's run that started at started, whose exit is
// recorded under restarts, had been ready: it stopped being ready only after
// it started. A run that never became ready was unready since an earlier run,
// or since the pod started. Readiness needs a passing check and is lost only
// after three failing ones, so a run that served went unready well after
// instanceExitUnreadySlack. With nothing seen (the pod is ready again and the
// operator has restarted since), true.
func servedInRun(runs *unreadyRuns, pod *corev1.Pod, restarts int32, started time.Time) bool {
	after := started.Add(instanceExitUnreadySlack)
	if since, ok := runs.since(pod, restarts); ok {
		return since.After(after)
	}
	if c := podReadyCondition(pod); c != nil && c.Status != corev1.ConditionTrue {
		return c.LastTransitionTime.After(after)
	}
	return true
}

// podReasonEvicted is the reason the kubelet gives a pod it evicted: for
// writing past its ephemeral-storage limit, or to relieve its node's memory
// or disk pressure. The pod is Failed and is replaced, never restarted.
const podReasonEvicted = "Evicted"

// podEvicted reports whether the kubelet evicted pod.
func podEvicted(pod *corev1.Pod) bool {
	return pod.Status.Phase == corev1.PodFailed && pod.Status.Reason == podReasonEvicted
}

// instanceEviction is pod's eviction as an instance's end (w10/m780).
// Render's Instance Failed event says an instance was evicted and why; the
// kubelet's message on the pod says why. It counts as the run that ended,
// so it is known by the restart count the next run would have had, and its
// process's exit status, the kubelet's SIGKILL, is not recorded.
func instanceEviction(runs *unreadyRuns, pod *corev1.Pod, cs corev1.ContainerStatus, since, now time.Time) (appv1alpha1.InstanceExit, bool) {
	at := evictedAt(pod, cs)
	if at.IsZero() || at.Before(since) || now.Sub(at) > instanceExitMaxAge {
		return appv1alpha1.InstanceExit{}, false
	}
	restarts := cs.RestartCount + 1
	return appv1alpha1.InstanceExit{
		Instance: pod.Name, RestartCount: restarts, Evicted: true, EvictionMessage: evictionMessage(pod),
		FinishedAt: metav1.NewTime(at), AfterUnready: unreadyBefore(runs, pod, restarts, at),
	}, true
}

// evictionMessage is the kubelet's message on an evicted pod, bounded for
// status.
func evictionMessage(pod *corev1.Pod) string {
	return appv1alpha1.BoundEvictionMessage(strings.TrimSpace(pod.Status.Message))
}

// evictedAt is when pod was evicted: the DisruptionTarget condition the
// kubelet sets before a node-pressure eviction, else the kill of the app
// container cs (an ephemeral-storage eviction sets no condition), else when
// the pod stopped being ready. Zero when nothing dates it.
func evictedAt(pod *corev1.Pod, cs corev1.ContainerStatus) time.Time {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue && !c.LastTransitionTime.IsZero() {
			return c.LastTransitionTime.Time
		}
	}
	if t := cs.State.Terminated; t != nil && !t.FinishedAt.IsZero() {
		return t.FinishedAt.Time
	}
	if c := podReadyCondition(pod); c != nil && c.Status != corev1.ConditionTrue {
		return c.LastTransitionTime.Time
	}
	return time.Time{}
}
