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

package drainguard

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var sandboxTaint = corev1.Taint{Key: "bex.co/sandbox", Value: "true", Effect: corev1.TaintEffectNoSchedule}

// sandboxMachine is machine in the sandbox pool.
func sandboxMachine(node string, opts ...func(*unstructured.Unstructured)) *unstructured.Unstructured {
	return machine(node, append([]func(*unstructured.Unstructured){func(m *unstructured.Unstructured) {
		m.SetLabels(map[string]string{"nodepool": "bex-sandbox"})
	}}, opts...)...)
}

// sandboxNode is node as the sandbox pool registers it.
func sandboxNode(name string, ready bool) *corev1.Node {
	n := node(name, ready)
	n.Labels = map[string]string{"bex.co/pool": "sandbox"}
	n.Spec.Taints = []corev1.Taint{sandboxTaint}
	return n
}

// sandboxPod is a sandbox's pod, as deploy/opensandbox/batchsandbox-template.yaml
// shapes it.
func sandboxPod(name, onNode string, phase corev1.PodPhase) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: tenantNS + "-sandbox", Name: name,
			Labels: map[string]string{appv1alpha1.LabelRegime: appv1alpha1.RegimeSandbox}},
		Spec: corev1.PodSpec{
			NodeName:     onNode,
			NodeSelector: map[string]string{"bex.co/pool": "sandbox"},
			Tolerations:  []corev1.Toleration{{Key: sandboxTaint.Key, Operator: corev1.TolerationOpEqual, Value: sandboxTaint.Value, Effect: sandboxTaint.Effect}},
		},
		Status: corev1.PodStatus{Phase: phase},
	}
}

// sandboxRoll is the pool mid-roll: the doomed Machine is being deleted and its
// replacement runs on spare.
func sandboxRoll(t *testing.T, objs ...client.Object) *fixture {
	t.Helper()
	return newPoolFixture(t, interceptor.Funcs{},
		[]client.Object{
			sandboxMachine(doomed, named(machName, "bex-sandbox"), withHook, deleting),
			sandboxMachine(spare, named("m-new", "bex-sandbox"), withHook),
		},
		append([]client.Object{outdated(sandboxNode(doomed, true)), sandboxNode(spare, true)}, objs...)...)
}

// wantHeld reconciles and wants the hook kept and the doomed node cordoned or
// not.
func (f *fixture) wantHeld(t *testing.T, cordoned bool) {
	t.Helper()
	if res := f.reconcile(t); res.RequeueAfter != sandboxRecheck || !f.hooked(t) {
		t.Fatalf("requeue=%v hooked=%v, want the drain held", res.RequeueAfter, f.hooked(t))
	}
	if got := f.cordoned(t); got != cordoned {
		t.Fatalf("cordoned = %v, want %v", got, cordoned)
	}
}

func (f *fixture) wantReleased(t *testing.T) {
	t.Helper()
	if res := f.reconcile(t); res.RequeueAfter != 0 || f.hooked(t) {
		t.Fatalf("requeue=%v hooked=%v, want the drain released", res.RequeueAfter, f.hooked(t))
	}
}

func (f *fixture) endSandbox(t *testing.T, name string) {
	t.Helper()
	p := sandboxPod(name, "", "")
	if err := f.r.Workload.Get(context.Background(), client.ObjectKeyFromObject(p), p); err != nil {
		t.Fatal(err)
	}
	p.Status.Phase = corev1.PodSucceeded
	if err := f.r.Workload.Status().Update(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

func TestASandboxMachineGetsTheHook(t *testing.T) {
	f := newFixture(t, sandboxMachine(doomed))
	f.reconcile(t)
	if !f.hooked(t) {
		t.Fatal("a Machine of the sandbox pool has no pre-drain hook")
	}
}

// The fault: Cluster API drained the old sandbox node at once, and every
// sandbox there ended mid-turn. The hold outlasts the serving pools' bound, and
// takes in a sandbox that started while the replacement was being created.
func TestASandboxNodeIsDrainedOnlyOnceItsSandboxesEnded(t *testing.T) {
	f := sandboxRoll(t,
		sandboxPod("turn", doomed, corev1.PodRunning),
		sandboxPod("started-during-the-surge", doomed, corev1.PodPending),
		sandboxPod("on-the-new-node", spare, corev1.PodRunning))
	f.wantHeld(t, true)
	f.now = deletedAt.Add(DefaultMaxHold + time.Hour)
	f.wantHeld(t, true)
	f.endSandbox(t, "turn")
	f.wantHeld(t, true)
	f.endSandbox(t, "started-during-the-surge")
	f.wantReleased(t)
}

// A cordon does not stop a sandbox the scheduler had already placed, so the
// hold looks once more after it.
func TestASandboxPlacedJustBeforeTheCordonHolds(t *testing.T) {
	f := sandboxRoll(t)
	f.wantHeld(t, true)
	if err := f.r.Workload.Create(context.Background(), sandboxPod("just-placed", doomed, corev1.PodPending)); err != nil {
		t.Fatal(err)
	}
	f.wantHeld(t, true)
	f.endSandbox(t, "just-placed")
	f.wantReleased(t)
}

// Cordoning the pool's only node would leave new sandboxes nowhere to run for
// hours: until another node takes them, the old one stays open.
func TestASandboxNodeStaysOpenUntilAnotherTakesSandboxes(t *testing.T) {
	proving := corev1.Taint{Key: "bex.co/proving", Value: "true", Effect: corev1.TaintEffectNoSchedule}
	cases := []struct {
		name    string
		machine client.Object
		node    *corev1.Node
	}{
		{"deleted by hand, so its MachineSet makes no other", nil, nil},
		{"the replacement has no node yet", sandboxMachine("", named("m-new", "bex-sandbox")), nil},
		{"the replacement's node is not registered", sandboxMachine(spare, named("m-new", "bex-sandbox")), nil},
		{"the replacement is not Ready", sandboxMachine(spare, named("m-new", "bex-sandbox")), sandboxNode(spare, false)},
		{"the replacement is cordoned", sandboxMachine(spare, named("m-new", "bex-sandbox")), cordonedNode(sandboxNode(spare, true))},
		{"the replacement is still being checked", sandboxMachine(spare, named("m-new", "bex-sandbox")), func() *corev1.Node {
			n := sandboxNode(spare, true)
			n.Spec.Taints = append(n.Spec.Taints, proving)
			return n
		}()},
		{"the other node is being deleted too", sandboxMachine(spare, named("m-new", "bex-sandbox"), deleting), sandboxNode(spare, true)},
		{"the other node is another pool's", machine(spare, named("m-new", "tenant-0")), node(spare, true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			machines := []client.Object{sandboxMachine(doomed, named(machName, "bex-sandbox"), withHook, deleting)}
			if tc.machine != nil {
				machines = append(machines, tc.machine)
			}
			objs := []client.Object{sandboxNode(doomed, true), sandboxPod("turn", doomed, corev1.PodRunning)}
			if tc.node != nil {
				objs = append(objs, tc.node)
			}
			f := newPoolFixture(t, interceptor.Funcs{}, machines, objs...)
			f.wantHeld(t, false)
			if got := <-f.events.Events; !strings.Contains(got, "still takes new sandboxes") {
				t.Errorf("event %q does not say that the node is still open", got)
			}

			// A node that takes sandboxes joins: the old one closes.
			if err := f.r.Machines.Create(context.Background(), sandboxMachine("sandbox-c", named("m-c", "bex-sandbox"))); err != nil {
				t.Fatal(err)
			}
			if err := f.r.Workload.Create(context.Background(), sandboxNode("sandbox-c", true)); err != nil {
				t.Fatal(err)
			}
			f.wantHeld(t, true)
			f.endSandbox(t, "turn")
			f.wantReleased(t)
		})
	}
}

// With no other node and no sandbox running there is nothing to wait for.
func TestAnEmptySandboxNodeWithoutAReplacementIsReleasedAtOnce(t *testing.T) {
	f := newFixture(t, sandboxMachine(doomed, withHook, deleting), sandboxNode(doomed, true))
	f.wantReleased(t)
}

// What has ended, or never was a sandbox, does not hold the node; nor does
// anything once the node cannot run it.
func TestSandboxNodeReleasesWithoutHolding(t *testing.T) {
	cordoned := func() client.Object { return cordonedNode(sandboxNode(doomed, true)) }
	cases := []struct {
		name string
		objs []client.Object
	}{
		{"finished sandboxes", []client.Object{cordoned(), sandboxPod("done", doomed, corev1.PodSucceeded), sandboxPod("failed", doomed, corev1.PodFailed)}},
		// ADR042 D5: gVisor never ends the pod of a sandbox deleted while paused.
		{"a deleted sandbox whose paused container keeps its pod", []client.Object{cordoned(), deletingPod(sandboxPod("paused", doomed, corev1.PodRunning))}},
		{"a sandbox resumed on the new node", []client.Object{cordoned(), sandboxNode(spare, true), sandboxPod("resumed", spare, corev1.PodRunning)}},
		{"only the node's own agents", []client.Object{cordoned(), &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "cni"}, Spec: corev1.PodSpec{NodeName: doomed}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}}},
		{"node not Ready", []client.Object{sandboxNode(doomed, false), sandboxPod("turn", doomed, corev1.PodRunning)}},
		{"node gone", []client.Object{sandboxPod("turn", doomed, corev1.PodRunning)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newFixture(t, sandboxMachine(doomed, withHook, deleting), tc.objs...).wantReleased(t)
		})
	}
}

// The hold ends at its own bound, and says which sandboxes the drain ends.
func TestTheSandboxHoldIsBounded(t *testing.T) {
	timeouts, left := releasesTotal.WithLabelValues(releaseTimeout), leftToDrainTotal.WithLabelValues(leftSandbox)
	beforeTimeouts, beforeLeft := testutil.ToFloat64(timeouts), testutil.ToFloat64(left)
	f := sandboxRoll(t, sandboxPod("endless", doomed, corev1.PodRunning), sandboxPod("done", doomed, corev1.PodSucceeded))
	f.now = deletedAt.Add(DefaultSandboxMaxHold - time.Second)
	f.wantHeld(t, true)
	<-f.events.Events // DrainHeld
	f.now = deletedAt.Add(DefaultSandboxMaxHold)
	f.wantReleased(t)
	if got := testutil.ToFloat64(timeouts) - beforeTimeouts; got != 1 {
		t.Errorf("timeouts counted = %v, want 1: BexDrainGuardHoldTimedOut reads it", got)
	}
	if got := testutil.ToFloat64(left) - beforeLeft; got != 1 {
		t.Errorf("sandboxes left to the drain = %v, want 1", got)
	}
	want := "Warning DrainReleased released the drain after 6h0m0s (timeout): the hold reached its bound waiting for " + tenantNS + "-sandbox/endless"
	if got := <-f.events.Events; !strings.HasPrefix(got, want) {
		t.Errorf("event %q, want %q...", got, want)
	}
}

// Steering forgets the holds of Machines that are gone. It must not forget a
// sandbox Machine's, or each pass of the hold announces it.
func TestASandboxHoldIsAnnouncedOnce(t *testing.T) {
	before := testutil.ToFloat64(holdsTotal)
	f := sandboxRoll(t, sandboxPod("turn", doomed, corev1.PodRunning))
	for range 3 {
		f.wantHeld(t, true)
	}
	if got := testutil.ToFloat64(holdsTotal) - before; got != 1 {
		t.Fatalf("holds counted = %v, want 1", got)
	}
	// The pool is not steered: LeavingTaint would close the old node on its own.
	f.wantLeaving(t)
}
