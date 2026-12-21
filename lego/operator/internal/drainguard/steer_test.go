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
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	// The pool mid-roll: doomed and oldNode are of the outgoing MachineSet,
	// newNode of the current one.
	oldNode = "tenant-old"
	newNode = "tenant-new"
)

// named is a Machine of MachineDeployment pool.
func named(name, pool string) func(*unstructured.Unstructured) {
	return func(m *unstructured.Unstructured) {
		m.SetName(name)
		m.SetUID(types.UID("uid-" + name))
		l := m.GetLabels()
		l[machineDeploymentLabel] = pool
		m.SetLabels(l)
	}
}

// outdated marks node as Cluster API does the nodes of an outgoing MachineSet.
func outdated(n *corev1.Node) *corev1.Node {
	n.Spec.Taints = append(n.Spec.Taints, corev1.Taint{Key: OutdatedRevisionTaint, Effect: corev1.TaintEffectPreferNoSchedule})
	return n
}

func cordonedNode(n *corev1.Node) *corev1.Node {
	n.Spec.Unschedulable = true
	return n
}

// pendingPod is an App's replacement the scheduler found no node for, created
// at created.
func pendingPod(name string, created time.Time) *corev1.Pod {
	p := pod("web", name, "", false)
	p.CreationTimestamp = metav1.NewTime(created)
	p.Status.Phase = corev1.PodPending
	p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse,
		Reason: corev1.PodReasonUnschedulable, LastTransitionTime: metav1.NewTime(created)}}
	return p
}

// midRoll is a pool of three nodes, two of them outgoing, whose doomed Machine
// is being deleted.
func midRoll(t *testing.T, objs ...client.Object) *fixture {
	t.Helper()
	return midRollWith(t, interceptor.Funcs{}, objs...)
}

func midRollWith(t *testing.T, funcs interceptor.Funcs, objs ...client.Object) *fixture {
	t.Helper()
	return newPoolFixture(t, funcs,
		[]client.Object{
			machine(doomed, named(machName, "tenant-0"), withHook, deleting),
			machine(oldNode, named("m-old", "tenant-0"), withHook),
			machine(newNode, named("m-new", "tenant-0"), withHook),
		},
		append([]client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), node(newNode, true)}, objs...)...)
}

func (f *fixture) reconcileMachine(t *testing.T, name string) ctrl.Result {
	t.Helper()
	res, err := f.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: name}})
	if err != nil {
		t.Fatalf("reconcile %s: %v", name, err)
	}
	return res
}

// leaving is the nodes that carry LeavingTaint, sorted.
func (f *fixture) leaving(t *testing.T) []string {
	t.Helper()
	var nodes corev1.NodeList
	if err := f.r.Workload.List(context.Background(), &nodes); err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := range nodes.Items {
		for _, taint := range nodes.Items[i].Spec.Taints {
			if taint.Key != LeavingTaint {
				continue
			}
			if taint.Effect != corev1.TaintEffectNoSchedule || taint.Value != "" {
				t.Fatalf("node %s has %+v, want a bare NoSchedule taint", nodes.Items[i].Name, taint)
			}
			out = append(out, nodes.Items[i].Name)
		}
	}
	slices.Sort(out)
	return out
}

func (f *fixture) wantLeaving(t *testing.T, want ...string) {
	t.Helper()
	if got := f.leaving(t); !slices.Equal(got, want) {
		t.Fatalf("nodes marked leaving = %v, want %v", got, want)
	}
}

// finishDeletion takes the doomed Machine away, as its drain's end does.
func (f *fixture) finishDeletion(t *testing.T) {
	t.Helper()
	m := f.machine(t)
	m.SetFinalizers(nil)
	if err := f.r.Machines.Update(context.Background(), m); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) updateNode(t *testing.T, name string, change func(*corev1.Node)) {
	t.Helper()
	var n corev1.Node
	if err := f.r.Workload.Get(context.Background(), types.NamespacedName{Name: name}, &n); err != nil {
		t.Fatal(err)
	}
	change(&n)
	if err := f.r.Workload.Update(context.Background(), &n); err != nil {
		t.Fatal(err)
	}
}

// The 2026-12-14 shape: a disk service moved off a draining node landed on
// another old one and went down twice. The outgoing nodes take no pod from
// before the hold is released until the Machine is gone, since the drain that
// follows the release is what moves such a service.
func TestTheOutgoingNodesTakeNoPodWhileOneDrains(t *testing.T) {
	f := midRoll(t, pulledAhead(deployment("db", 1, appsv1.RecreateDeploymentStrategyType)), pod("db", "db-0", doomed, true))

	if res := f.reconcile(t); res.RequeueAfter != recheck {
		t.Fatalf("requeue = %v, want %v until the Machine is gone", res.RequeueAfter, recheck)
	}
	if f.hooked(t) {
		t.Fatal("held for a disk service")
	}
	f.wantLeaving(t, doomed, oldNode)

	// The drain runs: the hook is gone, the Machine is not.
	if res := f.reconcile(t); res.RequeueAfter != recheck {
		t.Fatalf("requeue = %v during the drain, want %v", res.RequeueAfter, recheck)
	}
	f.wantLeaving(t, doomed, oldNode)

	f.finishDeletion(t)
	if res := f.reconcile(t); res.RequeueAfter != 0 {
		t.Fatalf("still requeuing (%v) after the Machine was gone", res.RequeueAfter)
	}
	f.wantLeaving(t)
}

// The taint is on the outgoing nodes before the first replacement starts.
func TestTheOutgoingNodesAreMarkedBeforeAnyReplacementStarts(t *testing.T) {
	var marked []string
	var f *fixture
	f = midRollWith(t, interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		if _, ok := obj.(*appsv1.Deployment); ok {
			marked = f.leaving(t)
		}
		return c.Patch(ctx, obj, patch, opts...)
	}}, webOnDoomed()...)
	f.reconcile(t)
	if !slices.Equal(marked, []string{doomed, oldNode}) {
		t.Fatalf("nodes marked when the replacement started = %v, want %v", marked, []string{doomed, oldNode})
	}
}

// A rolled-back rollout: Cluster API moves its own mark to the nodes the
// rollback removes, and drain-guard's follows at the next look, then goes with
// the drain in progress.
func TestARolledBackRolloutLeavesNoMark(t *testing.T) {
	f := midRoll(t, webOnDoomed()...)
	f.reconcile(t)
	f.wantLeaving(t, doomed, oldNode)
	for _, name := range []string{doomed, oldNode} {
		f.updateNode(t, name, func(n *corev1.Node) { n.Spec.Taints = withoutTaint(n.Spec.Taints, OutdatedRevisionTaint) })
	}
	f.updateNode(t, newNode, func(n *corev1.Node) { outdated(n) })
	f.reconcile(t)
	f.wantLeaving(t, newNode)
	f.finishDeletion(t)
	f.reconcile(t)
	f.wantLeaving(t)
}

// A drain-guard that stopped mid-drain finds the taint again when it starts,
// though no Machine is being deleted any more.
func TestARestartRemovesAMarkLeftBehind(t *testing.T) {
	left := outdated(node(oldNode, true))
	left.Spec.Taints = append(left.Spec.Taints, corev1.Taint{Key: LeavingTaint, Effect: corev1.TaintEffectNoSchedule})
	f := newPoolFixture(t, interceptor.Funcs{},
		[]client.Object{machine(oldNode, named("m-old", "tenant-0"), withHook), machine(newNode, named("m-new", "tenant-0"), withHook)},
		left, node(newNode, true))
	f.reconcileMachine(t, "m-new")
	f.wantLeaving(t)
	f.updateNode(t, oldNode, func(n *corev1.Node) {
		if !hasTaint(n, OutdatedRevisionTaint) {
			t.Fatal("removed Cluster API's own taint")
		}
	})
}

// Marking the outgoing nodes would leave replacements nowhere to go, or mark a
// node nothing will drain.
func TestNothingIsMarkedWithoutANodeToMoveTo(t *testing.T) {
	pool := func(opts ...func(*unstructured.Unstructured)) []client.Object {
		return []client.Object{
			machine(doomed, named(machName, "tenant-0"), withHook, deleting),
			machine(oldNode, named("m-old", "tenant-0"), withHook),
			machine(newNode, append([]func(*unstructured.Unstructured){named("m-new", "tenant-0"), withHook}, opts...)...),
		}
	}
	cases := []struct {
		name     string
		machines []client.Object
		nodes    []client.Object
	}{
		{"one Machine replaced outside a roll", pool(), []client.Object{node(doomed, true), node(oldNode, true), node(newNode, true)}},
		{"every node is outgoing", pool(), []client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), outdated(node(newNode, true))}},
		{"the new node is not Ready", pool(), []client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), node(newNode, false)}},
		{"the new node is cordoned", pool(), []client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), cordonedNode(node(newNode, true))}},
		{"the new node is another pool's", pool(named("m-new", "tenant-xl")), []client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), node(newNode, true)}},
		{"the new node has no guarded Machine", pool(unguarded), []client.Object{outdated(node(doomed, true)), outdated(node(oldNode, true)), node(newNode, true)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPoolFixture(t, interceptor.Funcs{}, tc.machines, tc.nodes...)
			f.reconcile(t)
			f.wantLeaving(t)
		})
	}
}

// Another pool's roll is its own: its outgoing nodes still take pods.
func TestOnlyTheDrainingPoolIsMarked(t *testing.T) {
	f := newPoolFixture(t, interceptor.Funcs{}, []client.Object{
		machine(doomed, named(machName, "tenant-0"), withHook, deleting),
		machine(newNode, named("m-new", "tenant-0"), withHook),
		machine("xl-old", named("m-xl-old", "tenant-xl"), withHook),
		machine("xl-new", named("m-xl-new", "tenant-xl"), withHook),
	}, outdated(node(doomed, true)), node(newNode, true), outdated(node("xl-old", true)), node("xl-new", true))
	f.reconcile(t)
	f.wantLeaving(t, doomed)
}

// Steering is a preference with teeth, not a trap: once a pod has been
// unschedulable for strandedAfter, the leaving nodes take pods again until the
// drain ends, and the next drain steers anew.
func TestAStrandedPodReopensTheLeavingNodes(t *testing.T) {
	before := testutil.ToFloat64(steeringRelaxedTotal)
	f := midRoll(t, webOnDoomed()...)
	f.reconcile(t)
	f.wantLeaving(t, doomed, oldNode)

	if err := f.r.Workload.Create(context.Background(), pendingPod("web-new", f.now)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(strandedAfter - time.Second)
	f.reconcile(t)
	f.wantLeaving(t, doomed, oldNode)

	f.now = f.now.Add(time.Second)
	f.reconcile(t)
	f.wantLeaving(t)

	// Placed on the old node, the pod is stranded no more; marking the nodes
	// again would strand the next one.
	if err := f.r.Workload.Delete(context.Background(), pendingPod("web-new", f.now)); err != nil {
		t.Fatal(err)
	}
	f.reconcile(t)
	f.wantLeaving(t)
	if got := testutil.ToFloat64(steeringRelaxedTotal) - before; got != 1 {
		t.Fatalf("steering relaxed %v times, want once", got)
	}
}

// Pods that wait for a reason of their own do not end the steering.
func TestAPodTheTaintDoesNotStrandKeepsTheNodesMarked(t *testing.T) {
	created := deletedAt.Add(time.Second)
	cases := map[string]func(*corev1.Pod){
		"the headroom placeholder":           func(p *corev1.Pod) { p.Spec.Priority = new(int32(-1)) },
		"pending since before the drain":     func(p *corev1.Pod) { p.CreationTimestamp = metav1.NewTime(deletedAt.Add(-time.Minute)) },
		"granted a node by preemption":       func(p *corev1.Pod) { p.Status.NominatedNodeName = newNode },
		"for another pool":                   func(p *corev1.Pod) { p.Spec.NodeSelector = map[string]string{"bex.co/pool": "build"} },
		"bound, its image still pulling":     func(p *corev1.Pod) { p.Spec.NodeName = newNode },
		"not looked at by the scheduler yet": func(p *corev1.Pod) { p.Status.Conditions = nil },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			p := pendingPod("other", created)
			change(p)
			f := midRoll(t, append(webOnDoomed(), p)...)
			f.reconcile(t)
			f.reconcile(t)
			f.wantLeaving(t, doomed, oldNode)
		})
	}
}

// A node the taint cannot be put on (an admission policy older than the
// binary, say) must not stop the hand-over.
func TestAFailureToMarkANodeStillHandsOver(t *testing.T) {
	f := midRollWith(t, interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		if n, ok := obj.(*corev1.Node); ok && hasTaint(n, LeavingTaint) {
			return errors.New("denied")
		}
		return c.Patch(ctx, obj, patch, opts...)
	}}, webOnDoomed()...)
	f.reconcile(t)
	if got := f.evacuatedFrom(t); got != doomed {
		t.Fatalf("evacuated-from = %q, want %q", got, doomed)
	}
	if !f.hooked(t) || !f.cordoned(t) {
		t.Fatalf("hooked=%v cordoned=%v, want the hold as before", f.hooked(t), f.cordoned(t))
	}
}

// datastorePod is a Ready Postgres or Key Value pod, by the label that marks it.
func datastorePod(name, label string) *corev1.Pod {
	p := pod("", name, doomed, true)
	p.Labels = map[string]string{label: name}
	p.OwnerReferences[0].Kind = "StatefulSet"
	return p
}

// Every hold and release is counted by reason, with what it leaves for the
// drain to take down, and is an Event on its Machine.
func TestReleasesAreRecordedByReason(t *testing.T) {
	stateful := func() []client.Object {
		return []client.Object{
			pulledAhead(deployment("db", 1, appsv1.RecreateDeploymentStrategyType)), pod("db", "db-0", doomed, true),
			datastorePod("pg-1", cnpgClusterLabel), datastorePod("kv-0", keyValueLabel),
			// Not what a drain takes down: a pod already going, and one of a Job.
			deletingPod(datastorePod("pg-2", cnpgClusterLabel)),
			withComponent(jobPod("db", "db-backup", doomed), "disk-backup"),
		}
	}
	cases := []struct {
		name        string
		reason      string
		m           *unstructured.Unstructured
		at          time.Duration
		objs        []client.Object
		disks, data float64
		events      []string
	}{
		{"ready", releaseReady, machine(doomed, withHook, deleting), 5 * time.Second, append(stateful(), node(doomed, true)), 1, 2,
			[]string{"Normal DrainHeld", "Normal DrainReleased released the drain after 5s (ready)"}},
		{"timeout", releaseTimeout, machine(doomed, withHook, deleting), DefaultMaxHold, append(append(stateful(), webOnDoomed()...), node(doomed, true)), 1, 2,
			[]string{"Warning DrainReleased released the drain after 10m0s (timeout): the hold reached its bound waiting for " + tenantNS + "/web"}},
		{"node not Ready", releaseNodeNotReady, machine(doomed, withHook, deleting), time.Second, append(stateful(), node(doomed, false)), 0, 0,
			[]string{"Normal DrainReleased released the drain after 1s (node_not_ready)"}},
		{"node gone", releaseNoNode, machine(doomed, withHook, deleting), time.Second, nil, 0, 0,
			[]string{"Normal DrainReleased released the drain after 1s (no_node)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			read := func() [3]float64 {
				return [3]float64{testutil.ToFloat64(releasesTotal.WithLabelValues(tc.reason)),
					testutil.ToFloat64(leftToDrainTotal.WithLabelValues(leftDiskService)), testutil.ToFloat64(leftToDrainTotal.WithLabelValues(leftDatastore))}
			}
			before := read()
			f := newFixture(t, tc.m, tc.objs...)
			f.now = deletedAt.Add(tc.at)
			f.reconcile(t)
			after := read()
			for i, want := range [3]float64{1, tc.disks, tc.data} {
				if got := after[i] - before[i]; got != want {
					t.Errorf("release, disk service and datastore counts moved by %v at %d, want %v", got, i, want)
				}
			}
			for _, want := range tc.events {
				select {
				case got := <-f.events.Events:
					if !strings.HasPrefix(got, want) {
						t.Errorf("event %q, want %q...", got, want)
					}
				default:
					t.Errorf("no event %q", want)
				}
			}
		})
	}
}

// A hold is counted and announced once, however many passes it takes.
func TestAHoldIsAnnouncedOnce(t *testing.T) {
	before := testutil.ToFloat64(holdsTotal)
	f := newFixture(t, machine(doomed, withHook, deleting), append(webOnDoomed(), node(doomed, true))...)
	f.reconcile(t)
	f.reconcile(t)
	if got := testutil.ToFloat64(holdsTotal) - before; got != 1 {
		t.Fatalf("holds counted = %v, want 1", got)
	}
	if got := len(f.events.Events); got != 1 {
		t.Fatalf("%d events, want one", got)
	}
}

// A release Cluster API has not taken yet is not one.
func TestAFailedReleaseIsNotCounted(t *testing.T) {
	before := testutil.ToFloat64(releasesTotal.WithLabelValues(releaseReady))
	f := newFixture(t, machine(doomed, withHook, deleting), node(doomed, true))
	working := f.r.Machines
	f.r.Machines = interceptor.NewClient(working.(client.WithWatch), interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("apiserver unavailable")
		}})
	f.reconcile(t)
	if got := testutil.ToFloat64(releasesTotal.WithLabelValues(releaseReady)) - before; got != 0 {
		t.Fatalf("counted %v releases while the hook stayed", got)
	}
	f.r.Machines = working
	f.reconcile(t)
	if got := testutil.ToFloat64(releasesTotal.WithLabelValues(releaseReady)) - before; got != 1 {
		t.Fatalf("counted %v releases, want 1", got)
	}
}
