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
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
)

// noNodeComing is a pod the cluster autoscaler adds no node for.
func noNodeComing(*corev1.Pod) bool { return false }

// w6/080: a pod that never starts — unschedulable, or stuck creating its
// container — is named on the rollout instead of the bare progress deadline,
// and only once it has been stuck long enough not to be ordinary progress.
func TestPendingPodMessage(t *testing.T) {
	now := time.Date(2026, 10, 20, 7, 0, 0, 0, time.UTC)
	const scheduler = "0/3 nodes are available: 1 Insufficient cpu, 1 Insufficient memory, 2 node(s) had untolerated taint {bex.co/pool: platform}. preemption: 0/3 nodes are available"
	unschedulable := func(since time.Duration) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(now.Add(-since))},
			Status: corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{
				Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable,
				Message: scheduler, LastTransitionTime: metav1.NewTime(now.Add(-since)),
			}}},
		}
	}
	// Created 20 minutes ago, placed `since` ago: the stall clock starts at
	// placement, not creation, so time spent waiting for a node is not
	// counted as a slow container start.
	creating := func(since time.Duration) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(now.Add(-20 * time.Minute))},
			Status: corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{
				Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(now.Add(-since)),
			}}, ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}},
			}}},
		}
	}
	terminating := unschedulable(10 * time.Minute)
	terminating.DeletionTimestamp = &metav1.Time{Time: now}

	for _, tc := range []struct {
		name   string
		pod    corev1.Pod
		reason string
	}{
		{"unschedulable past the grace", unschedulable(2 * time.Minute), appv1alpha1.ReasonUnschedulable},
		{"unschedulable within a scheduling retry", unschedulable(30 * time.Second), ""},
		{"creating for a long time", creating(6 * time.Minute), appv1alpha1.ReasonContainerCreating},
		{"creating normally after a long queue", creating(2 * time.Minute), ""},
		{"terminating", terminating, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reason, msg := pendingPodMessage([]corev1.Pod{tc.pod}, now, noNodeComing)
			if reason != tc.reason || (reason == "") != (msg == "") {
				t.Fatalf("reason=%q msg=%q, want reason %q", reason, msg, tc.reason)
			}
		})
	}

	_, msg := pendingPodMessage([]corev1.Pod{unschedulable(2 * time.Minute)}, now, noNodeComing)
	if !strings.Contains(msg, "not enough cpu, memory free") || strings.Contains(msg, "taint") || strings.Contains(msg, "bex.co/pool") {
		t.Fatalf("unschedulable message must keep the resource verdict and drop platform layout: %q", msg)
	}
	if final := appv1alpha1.TerminalStallText(msg); strings.Contains(final, unschedulableWaiting) || !strings.Contains(final, unschedulableFailed) {
		t.Fatalf("the failed deploy's record still promises a start: %q", final)
	}
}

// A pod scheduled (or reaped) just before the deadline leaves nothing for the
// settle-time scan; the last recorded pending diagnosis must still reach the
// failed deploy instead of the bare progress deadline.
func TestLastStallDiagnosisKeepsPendingReasons(t *testing.T) {
	for _, reason := range []string{appv1alpha1.ReasonUnschedulable, appv1alpha1.ReasonContainerCreating, appv1alpha1.ReasonCreateContainerError} {
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Generation: 3}}
		app.Status.Conditions = []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: "m", ObservedGeneration: 3,
		}}
		if got, msg := lastStallDiagnosis(app); got != reason || msg != "m" {
			t.Errorf("%s: lastStallDiagnosis = %q %q", reason, got, msg)
		}
	}
}

// scaleUpEvent is an event the cluster autoscaler records on a pending pod,
// last seen ago.
func scaleUpEvent(name, reason string, uid types.UID, ago time.Duration, now time.Time) corev1.Event {
	return corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: name, Namespace: "tea-a"},
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "tea-a", Name: "web-1", UID: uid},
		Reason:         reason, Source: corev1.EventSource{Component: "cluster-autoscaler"},
		FirstTimestamp: metav1.NewTime(now.Add(-ago)), LastTimestamp: metav1.NewTime(now.Add(-ago)),
	}
}

// w22/m1231/t005: while the cluster autoscaler adds a node for an
// unschedulable instance (an overflow node, ADR053 § Overflow onto cpx), the
// instance is waiting for that node. Telling the user no node has room and
// to choose a smaller plan would send them to change a plan that fits.
func TestPendingPodWaitingForANewNode(t *testing.T) {
	now := time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "tea-a", UID: "uid-1"}}
	for _, tc := range []struct {
		name   string
		events []corev1.Event
		want   bool
	}{
		{"no autoscaler event", nil, false},
		{"a scale-up triggered a minute ago", []corev1.Event{scaleUpEvent("a", eventTriggeredScaleUp, "uid-1", time.Minute, now)}, true},
		{"no node group can take it", []corev1.Event{scaleUpEvent("a", eventNotTriggerScaleUp, "uid-1", time.Minute, now)}, false},
		{"a scale-up that failed since: the pool backs off", []corev1.Event{
			scaleUpEvent("a", eventTriggeredScaleUp, "uid-1", 8*time.Minute, now),
			scaleUpEvent("b", eventNotTriggerScaleUp, "uid-1", time.Minute, now),
		}, false},
		{"a new scale-up after an earlier refusal", []corev1.Event{
			scaleUpEvent("a", eventNotTriggerScaleUp, "uid-1", 8*time.Minute, now),
			scaleUpEvent("b", eventTriggeredScaleUp, "uid-1", time.Minute, now),
		}, true},
		{"a scale-up older than a node's provision time", []corev1.Event{scaleUpEvent("a", eventTriggeredScaleUp, "uid-1", 20*time.Minute, now)}, false},
		{"an earlier pod of the same name", []corev1.Event{scaleUpEvent("a", eventTriggeredScaleUp, "uid-0", time.Minute, now)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scaleUpTriggered(tc.events, pod, now); got != tc.want {
				t.Fatalf("scaleUpTriggered = %v, want %v", got, tc.want)
			}
		})
	}

	// The diagnosis the deploy shows, and the outcome a failed deploy keeps.
	unschedulable := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-1", Namespace: "tea-a", UID: "uid-1", Labels: map[string]string{labelApp: "web"}},
		Status: corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable,
			Message:            "0/12 nodes are available: 8 Insufficient cpu, 4 node(s) had untolerated taint {bex.co/overflow: true}",
			LastTransitionTime: metav1.NewTime(time.Now().Add(-2 * time.Minute)),
		}}},
	}
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: "web"}}}}
	for _, triggered := range []bool{true, false} {
		objects := []client.Object{unschedulable.DeepCopy()}
		if triggered {
			e := scaleUpEvent("web-1.scaleup", eventTriggeredScaleUp, "uid-1", time.Minute, time.Now())
			objects = append(objects, &e)
		}
		cl := fake.NewClientBuilder().WithObjects(objects...).
			WithIndex(&corev1.Event{}, "involvedObject.name", func(o client.Object) []string { return []string{o.(*corev1.Event).InvolvedObject.Name} }).
			Build()
		r := &AppReconciler{Client: cl, APIReader: cl}
		reason, msg := r.stuckPodMessage(t.Context(), &appv1alpha1.App{}, dep, 8080)
		if reason != appv1alpha1.ReasonUnschedulable {
			t.Fatalf("triggered=%v: reason %q, want %q", triggered, reason, appv1alpha1.ReasonUnschedulable)
		}
		if triggered != strings.Contains(msg, "a new node is being added") || triggered == strings.Contains(msg, "choose a smaller compute plan") ||
			strings.Contains(msg, "bex.co/") {
			t.Fatalf("triggered=%v: message %q", triggered, msg)
		}
		if final := appv1alpha1.TerminalStallText(msg); strings.Contains(final, unschedulableWaiting) || !strings.Contains(final, unschedulableFailed) {
			t.Fatalf("triggered=%v: the failed deploy's record still promises a start: %q", triggered, final)
		}
	}
}

// A container the runtime cannot create, for example because the image sets a
// USER that it does not have, never crash-loops and never pulls badly, so its
// deploy timed out with no cause. The rollout names it, as cron runs and one-off
// jobs do, once it has outlasted what a new node takes to get its seccomp
// profile, and keeps the deadline it had.
func TestRolloutNamesAContainerThatCannotBeCreated(t *testing.T) {
	const kubelet = `failed to create containerd container: cannot load seccomp profile "/var/lib/kubelet/seccomp/profiles/p.json"`
	const want = "The image was pulled, but its container could not be created. " + predeploy.UncreatedContainerAdvice + "."
	for _, tc := range []struct {
		name string
		// placed is how long ago the pod got its node, 0 for not known.
		placed time.Duration
		change func(*corev1.Pod)
		named  bool
	}{
		{name: "it outlasts a new node's setup", placed: containerCreatingStallAfter + time.Minute, named: true},
		{name: "a node that may not have its seccomp profile yet", placed: containerCreatingStallAfter - time.Minute},
		{name: "not known to be placed"},
		{name: "an earlier release's pod", placed: time.Hour, change: func(p *corev1.Pod) { p.Labels[labelRevision] = "old" }},
		{name: "another container", placed: time.Hour, change: func(p *corev1.Pod) { p.Status.ContainerStatuses[0].Name = "sidecar" }},
		{name: "a pod being deleted", placed: time.Hour, change: func(p *corev1.Pod) {
			p.DeletionTimestamp = &metav1.Time{Time: time.Now()}
			p.Finalizers = []string{"test.bex.co/hold"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 1}}
			dep := progressDeadlineDep(app.Name)
			deadline := dep.Status.Conditions
			dep.Status.Conditions = nil
			// Created long before it was placed: the wait for a node is not the
			// container's.
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "web-new", Namespace: "default", CreationTimestamp: metav1.NewTime(time.Now().Add(-2 * time.Hour)),
					Labels: map[string]string{"app": "web", labelRevision: "rev-1"}},
				Status: corev1.PodStatus{Phase: corev1.PodPending, ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CreateContainerError", Message: kubelet}},
				}}},
			}
			if tc.placed > 0 {
				pod.Status.Conditions = []corev1.PodCondition{{
					Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(time.Now().Add(-tc.placed)),
				}}
			}
			if tc.change != nil {
				tc.change(pod)
			}
			cl := fake.NewClientBuilder().WithScheme(rolloutFailScheme(t)).WithObjects(app, dep, pod).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
			ready := func(phase appv1alpha1.AppPhase) *metav1.Condition {
				t.Helper()
				if _, err := r.reportRolloutProgress(t.Context(), app, dep, 1, 3000, "waiting"); err != nil {
					t.Fatal(err)
				}
				if app.Status.Phase != phase {
					t.Fatalf("phase = %q, want %q", app.Status.Phase, phase)
				}
				return meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
			}

			inFlight := ready(appv1alpha1.PhaseDeploying)
			if !tc.named {
				if inFlight.Reason != reasonRolloutProgressing || inFlight.Message != "waiting" {
					t.Fatalf("a rollout with nothing to report reads %s: %q", inFlight.Reason, inFlight.Message)
				}
				return
			}
			if inFlight.Reason != appv1alpha1.ReasonCreateContainerError || inFlight.Message != want {
				t.Fatalf("in flight = %s: %q, want %q", inFlight.Reason, inFlight.Message, want)
			}
			dep.Status.Conditions = deadline
			if failed := ready(appv1alpha1.PhaseFailed); failed.Reason != appv1alpha1.ReasonCreateContainerError || failed.Message != want {
				t.Fatalf("at the deadline = %s: %q, want %q", failed.Reason, failed.Message, want)
			}
		})
	}
}
