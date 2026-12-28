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

package nodefence

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/capi"
)

const (
	capiNS = "bex-capi"
	dead   = "tenant-a"
	server = "1234"
)

// lost is when the node lifecycle controller last heard from the dead node.
var lost = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	s.AddKnownTypeWithName(capi.MachineGVK, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(capi.MachineGVK.GroupVersion().WithKind("MachineList"), &unstructured.UnstructuredList{})
	return s
}

// machine is a covered Machine running node on hcloud server id.
func machine(name, node, id string, opts ...func(*unstructured.Unstructured)) *unstructured.Unstructured {
	m := capi.NewMachine()
	m.SetNamespace(capiNS)
	m.SetName(name)
	m.SetLabels(map[string]string{"nodepool": "bex-tenant-0"})
	_ = unstructured.SetNestedField(m.Object, "hcloud://"+id, "spec", "providerID")
	_ = unstructured.SetNestedField(m.Object, node, "status", "nodeRef", "name")
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// reachable is a Ready node; silent one the node lifecycle controller
// gave up on at lost.
func reachable(name, id string) *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{"bex.co/pool": "tenant"}},
		Spec:       corev1.NodeSpec{ProviderID: "hcloud://" + id},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{
			Type: corev1.NodeReady, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(lost.Add(-time.Hour)),
		}}},
	}
}

// untainted is node without the node lifecycle controller's taints.
func untainted(node *corev1.Node) *corev1.Node {
	node.Spec.Taints = nil
	return node
}

func silent(name, id string) *corev1.Node {
	n := reachable(name, id)
	n.Status.Conditions[0] = corev1.NodeCondition{Type: corev1.NodeReady, Status: corev1.ConditionUnknown, LastTransitionTime: metav1.NewTime(lost)}
	n.Spec.Taints = []corev1.Taint{
		{Key: corev1.TaintNodeUnreachable, Effect: corev1.TaintEffectNoSchedule},
		{Key: corev1.TaintNodeUnreachable, Effect: corev1.TaintEffectNoExecute},
	}
	return n
}

// fakeProvider is a provider whose servers go off as told.
type fakeProvider struct {
	off       map[string]bool
	offErr    error
	powerErr  error
	powerOffs []string
	// obeys turns a server off when it is asked to power it off.
	obeys bool
}

func (p *fakeProvider) ServerID(providerID string) (string, bool) {
	return (&HCloud{}).ServerID(providerID)
}

func (p *fakeProvider) PowerOff(_ context.Context, s string) error {
	p.powerOffs = append(p.powerOffs, s)
	if p.powerErr != nil {
		return p.powerErr
	}
	if p.obeys {
		p.off[s] = true
	}
	return nil
}

func (p *fakeProvider) PoweredOff(_ context.Context, s string) (bool, error) {
	return p.off[s], p.offErr
}

func (p *fakeProvider) Check(context.Context) error { return p.offErr }

func (p *fakeProvider) LabelServer(context.Context, string, string, string) (bool, error) {
	return false, errors.New("fakeProvider labels no server")
}

type fixture struct {
	r   *Reconciler
	p   *fakeProvider
	now time.Time
}

// newFixture is a fence over machines and nodes, each node with its kubelet's
// Lease, at the moment the dead node went unreachable.
func newFixture(t *testing.T, machines []client.Object, nodes ...client.Object) *fixture {
	t.Helper()
	s := testScheme(t)
	objs := slices.Clone(nodes)
	for _, n := range nodes {
		objs = append(objs, &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Namespace: corev1.NamespaceNodeLease, Name: n.GetName()}})
	}
	workload := fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
	f := &fixture{p: &fakeProvider{off: map[string]bool{}, obeys: true}, now: lost}
	f.r = &Reconciler{
		Machines:         fake.NewClientBuilder().WithScheme(s).WithObjects(machines...).Build(),
		MachineNamespace: capiNS,
		MachineSelector:  labels.SelectorFromSet(labels.Set{"nodepool": "bex-tenant-0"}),
		Nodes:            workload, Live: workload, NodeSelector: labels.Everything(),
		Provider: f.p, UnreachableFor: DefaultUnreachableFor, MaxUnreachable: DefaultMaxUnreachable,
		Now: func() time.Time { return f.now },
	}
	return f
}

// waitedOut sights the dead node and lets its unreachable time pass with its
// Lease unchanged.
func (f *fixture) waitedOut(t *testing.T) {
	t.Helper()
	if res := f.reconcile(t); res.RequeueAfter != DefaultUnreachableFor {
		t.Fatalf("first sighting requeues after %v, want %v", res.RequeueAfter, DefaultUnreachableFor)
	}
	if len(f.p.powerOffs) != 0 {
		t.Fatal("powered off on the first sighting")
	}
	f.now = f.now.Add(DefaultUnreachableFor)
}

// renew is the dead node's kubelet renewing its Lease: it still runs.
func (f *fixture) renew(t *testing.T) {
	t.Helper()
	lease := &coordinationv1.Lease{}
	if err := f.r.Live.Get(context.Background(), client.ObjectKey{Namespace: corev1.NamespaceNodeLease, Name: dead}, lease); err != nil {
		t.Fatal(err)
	}
	renewed := metav1.NewMicroTime(f.now)
	lease.Spec.RenewTime = &renewed
	if err := f.r.Nodes.Update(context.Background(), lease); err != nil {
		t.Fatal(err)
	}
}

// fleet is the dead node and two healthy ones beside it, each with its Machine.
func fleet(t *testing.T, deadNode *corev1.Node) *fixture {
	t.Helper()
	return newFixture(t,
		[]client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3")},
		deadNode, reachable("tenant-b", "2"), reachable("tenant-c", "3"))
}

// reconcile reconciles the dead node.
func (f *fixture) reconcile(t *testing.T) ctrl.Result {
	t.Helper()
	res, err := f.r.ReconcileNode(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: dead}})
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	return res
}

// deadNode reads the dead node back.
func (f *fixture) deadNode(t *testing.T) *corev1.Node {
	t.Helper()
	var n corev1.Node
	if err := f.r.Nodes.Get(context.Background(), client.ObjectKey{Name: dead}, &n); err != nil {
		t.Fatal(err)
	}
	return &n
}

func outOfServiceTaint(n *corev1.Node) *corev1.Taint {
	i := slices.IndexFunc(n.Spec.Taints, isOutOfService)
	if i < 0 {
		return nil
	}
	return &n.Spec.Taints[i]
}

func TestFenceConfirmsThePowerOffBeforeTheTaint(t *testing.T) {
	f := fleet(t, silent(dead, server))
	f.waitedOut(t)

	// The first pass asks for the power-off and taints nothing: the provider
	// has not yet said the server is off.
	f.p.obeys = false
	if res := f.reconcile(t); res.RequeueAfter != recheck {
		t.Fatalf("requeue = %v, want %v while the power-off is unconfirmed", res.RequeueAfter, recheck)
	}
	if want := []string{server}; !slices.Equal(f.p.powerOffs, want) {
		t.Fatalf("power-offs = %v, want %v", f.p.powerOffs, want)
	}
	if outOfServiceTaint(f.deadNode(t)) != nil {
		t.Fatal("tainted before the provider confirmed the server off")
	}

	// Once the provider reports it off, the next pass taints.
	f.p.off[server] = true
	f.now = f.now.Add(recheck)
	f.reconcile(t)
	n := f.deadNode(t)
	taint := outOfServiceTaint(n)
	if taint == nil || taint.Value != OutOfServiceValue || taint.Effect != corev1.TaintEffectNoExecute {
		t.Fatalf("taint = %+v, want %s=%s:NoExecute", taint, corev1.TaintNodeOutOfService, OutOfServiceValue)
	}
	if n.Annotations[FencedAtAnnotation] != f.now.UTC().Format(time.RFC3339) {
		t.Fatalf("fenced-at = %q", n.Annotations[FencedAtAnnotation])
	}
	if len(n.Spec.Taints) != 3 {
		t.Fatalf("taints = %+v, want the two unreachable taints kept beside the new one", n.Spec.Taints)
	}
	if len(f.p.powerOffs) != 1 {
		t.Fatalf("power-offs = %v, want the one request", f.p.powerOffs)
	}
}

// A server the provider never reports off is never tainted, however long the
// fence keeps asking: tainting a server that may still run would let two
// nodes write one volume.
func TestUnconfirmedPowerOffNeverTaints(t *testing.T) {
	for name, p := range map[string]*fakeProvider{
		"never off":            {off: map[string]bool{}},
		"state unreadable":     {off: map[string]bool{server: true}, offErr: errors.New("HTTP 503")},
		"power-off refused":    {off: map[string]bool{}, powerErr: errors.New("HTTP 423 locked")},
		"refused, then unread": {off: map[string]bool{}, powerErr: errors.New("HTTP 500"), offErr: errors.New("HTTP 500")},
	} {
		t.Run(name, func(t *testing.T) {
			f := fleet(t, silent(dead, server))
			f.p = p
			f.r.Provider = p
			f.waitedOut(t)
			for range 200 {
				f.reconcile(t)
				f.now = f.now.Add(recheck)
			}
			if taint := outOfServiceTaint(f.deadNode(t)); taint != nil {
				t.Fatalf("tainted %+v without a confirmed power-off", taint)
			}
			if _, marked := f.deadNode(t).Annotations[FencedAtAnnotation]; marked {
				t.Fatal("marked fenced without a confirmed power-off")
			}
			if p.offErr == nil && len(p.powerOffs) < 2 {
				t.Fatalf("power-offs = %d, want the request repeated while unconfirmed", len(p.powerOffs))
			}
		})
	}
}

// A server the provider never reports off is checked ever less often, so it
// cannot use up the project's API rate limit: every 2 s for 30 s, every 10 s
// until two minutes, then every minute; the power-off is asked again every
// 15 s, then every minute.
func TestAnUnconfirmedPowerOffBacksOff(t *testing.T) {
	f := fleet(t, silent(dead, server))
	f.p.obeys = false
	f.waitedOut(t)
	start := f.now
	for _, step := range []struct {
		at        time.Duration
		requeue   time.Duration
		powerOffs int
	}{
		{0, recheck, 1},
		{14 * time.Second, recheck, 1},
		{15 * time.Second, recheck, 2},
		{40 * time.Second, 10 * time.Second, 3},
		{2 * time.Minute, time.Minute, 4},
		{2*time.Minute + 50*time.Second, time.Minute, 4},
		{3 * time.Minute, time.Minute, 5},
	} {
		f.now = start.Add(step.at)
		if res := f.reconcile(t); res.RequeueAfter != step.requeue || len(f.p.powerOffs) != step.powerOffs {
			t.Fatalf("at +%v: requeue %v and %d power-offs, want %v and %d",
				step.at, res.RequeueAfter, len(f.p.powerOffs), step.requeue, step.powerOffs)
		}
	}
	if outOfServiceTaint(f.deadNode(t)) != nil {
		t.Fatal("tainted without a confirmed power-off")
	}
}

// A node's status is not proof it is silent: other identities can write it,
// with any lastTransitionTime. Only its own kubelet renews its Lease, so a
// renewal starts the wait again, and the fence powers off only a node whose
// Lease stayed unchanged for the whole wait.
func TestARenewedLeaseRestartsTheWait(t *testing.T) {
	forged := silent(dead, server)
	forged.Status.Conditions[0].LastTransitionTime = metav1.NewTime(lost.Add(-time.Hour))
	f := fleet(t, forged)
	f.waitedOut(t)
	f.renew(t)
	if res := f.reconcile(t); res.RequeueAfter != DefaultUnreachableFor || len(f.p.powerOffs) != 0 {
		t.Fatalf("after a renewal: requeue %v and %d power-offs, want a fresh %v wait and none",
			res.RequeueAfter, len(f.p.powerOffs), DefaultUnreachableFor)
	}
	f.now = f.now.Add(DefaultUnreachableFor - time.Second)
	if res := f.reconcile(t); res.RequeueAfter != time.Second || len(f.p.powerOffs) != 0 {
		t.Fatalf("before the new wait ends: requeue %v and %d power-offs", res.RequeueAfter, len(f.p.powerOffs))
	}
	f.now = f.now.Add(time.Second)
	f.reconcile(t)
	if len(f.p.powerOffs) != 1 {
		t.Fatalf("power-offs = %d once the Lease stayed unchanged for the wait, want 1", len(f.p.powerOffs))
	}
}

func TestANodeWithoutALeaseIsNotPoweredOff(t *testing.T) {
	f := fleet(t, silent(dead, server))
	if err := f.r.Nodes.Delete(context.Background(), &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{Namespace: corev1.NamespaceNodeLease, Name: dead},
	}); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		f.reconcile(t)
		f.now = f.now.Add(refusedRecheck)
	}
	if len(f.p.powerOffs) != 0 {
		t.Fatal("powered off a node with no Lease to prove it silent")
	}
}

// The alert reads the gauge: a node whose very first power-state read fails
// is already awaiting its power-off.
func TestAwaitingIsCountedBeforeTheFirstRead(t *testing.T) {
	f := fleet(t, silent(dead, server))
	f.p.offErr = errors.New("HTTP 401 unauthorized")
	f.waitedOut(t)
	f.reconcile(t)
	if got := testutil.ToFloat64(awaitingPowerOff); got != 1 {
		t.Fatalf("awaiting gauge = %v, want 1", got)
	}
	f.p.offErr = nil
	f.p.off[server] = true
	f.reconcile(t)
	if got := testutil.ToFloat64(awaitingPowerOff); got != 0 {
		t.Fatalf("awaiting gauge = %v after the fence, want 0", got)
	}
}

func TestARateLimitIsWaitedOut(t *testing.T) {
	f := fleet(t, silent(dead, server))
	f.waitedOut(t)
	f.p.offErr = &RateLimitedError{Reset: f.now.Add(3 * time.Minute)}
	if res := f.reconcile(t); res.RequeueAfter != 3*time.Minute {
		t.Fatalf("requeue = %v, want the 3m until the limit resets", res.RequeueAfter)
	}
	f.p.offErr = &RateLimitedError{Reset: f.now.Add(time.Hour)}
	if res := f.reconcile(t); res.RequeueAfter != maxRateLimitWait {
		t.Fatalf("requeue = %v, want the %v cap", res.RequeueAfter, maxRateLimitWait)
	}
}

func TestFenceLeavesAloneWhatItMustNotPowerOff(t *testing.T) {
	notReady := reachable(dead, server)
	notReady.Status.Conditions[0].Status = corev1.ConditionFalse
	notReady.Status.Conditions[0].LastTransitionTime = metav1.NewTime(lost)
	notReady.Spec.Taints = []corev1.Taint{{Key: corev1.TaintNodeNotReady, Effect: corev1.TaintEffectNoExecute}}
	alreadyOut := silent(dead, server)
	alreadyOut.Spec.Taints = append(alreadyOut.Spec.Taints, corev1.Taint{Key: corev1.TaintNodeOutOfService, Value: "nodeshutdown", Effect: corev1.TaintEffectNoExecute})
	otherDocker := silent(dead, server)
	otherDocker.Spec.ProviderID = "docker:////" + dead

	cases := map[string]struct {
		machines []client.Object
		node     *corev1.Node
		selector labels.Selector
	}{
		// Its kubelet still answers and stops its own pods.
		"a NotReady node whose kubelet reports it": {node: notReady},
		"a node already out of service":            {node: alreadyOut},
		"a node of an uncovered pool": {
			machines: []client.Object{machine("m-a", dead, server, func(m *unstructured.Unstructured) {
				m.SetLabels(map[string]string{"nodepool": "bex-sandbox"})
			})},
			node: silent(dead, server),
		},
		"a control-plane node no covered Machine names": {machines: []client.Object{}, node: silent(dead, server)},
		"a deleting Machine's node": {
			machines: []client.Object{machine("m-a", dead, server, func(m *unstructured.Unstructured) {
				ts := metav1.NewTime(lost)
				m.SetDeletionTimestamp(&ts)
				m.SetFinalizers([]string{"machine.cluster.x-k8s.io"})
			})},
			node: silent(dead, server),
		},
		// A node object can never name a server its Machine does not.
		"a node whose providerID is not its Machine's": {
			machines: []client.Object{machine("m-a", dead, "999")},
			node:     silent(dead, server),
		},
		"a server of another provider": {
			machines: []client.Object{machine("m-a", dead, server, func(m *unstructured.Unstructured) {
				_ = unstructured.SetNestedField(m.Object, "docker:////"+dead, "spec", "providerID")
			})},
			node: otherDocker,
		},
		"a node outside the node selector": {node: silent(dead, server), selector: labels.SelectorFromSet(labels.Set{"bex.co/drill": "node-loss"})},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			machines := tc.machines
			if machines == nil {
				machines = []client.Object{machine("m-a", dead, server)}
			}
			machines = append(machines, machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3"))
			f := newFixture(t, machines, tc.node, reachable("tenant-b", "2"), reachable("tenant-c", "3"))
			if tc.selector != nil {
				f.r.NodeSelector = tc.selector
			}
			for range 3 {
				f.reconcile(t)
				f.now = f.now.Add(DefaultUnreachableFor)
			}
			if len(f.p.powerOffs) != 0 {
				t.Fatalf("powered off %v", f.p.powerOffs)
			}
			if n := f.deadNode(t); n.Annotations[FencedAtAnnotation] != "" {
				t.Fatal("marked fenced")
			}
		})
	}
}

// When many nodes go unreachable together, the control plane has more likely
// lost them than they all failed; the fence then powers none of them off.
func TestTooManyUnreachableHoldsTheFence(t *testing.T) {
	cases := map[string]struct {
		nodes    []client.Object
		machines []client.Object
		fences   bool
	}{
		"one of three": {
			nodes:    []client.Object{silent(dead, server), reachable("tenant-b", "2"), reachable("tenant-c", "3")},
			machines: []client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3")},
			fences:   true,
		},
		"one of two": {
			nodes:    []client.Object{silent(dead, server), reachable("tenant-b", "2")},
			machines: []client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2")},
			fences:   true,
		},
		// The node lifecycle controller stops tainting once most of a zone
		// is down; an untainted Unknown node still counts.
		"one tainted of three Unknown": {
			nodes:    []client.Object{silent(dead, server), untainted(silent("tenant-b", "2")), untainted(silent("tenant-c", "3"))},
			machines: []client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3")},
		},
		"two of three": {
			nodes:    []client.Object{silent(dead, server), silent("tenant-b", "2"), reachable("tenant-c", "3")},
			machines: []client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3")},
		},
		"the only one": {
			nodes:    []client.Object{silent(dead, server)},
			machines: []client.Object{machine("m-a", dead, server)},
		},
		"three of eight": {
			nodes: []client.Object{silent(dead, server), silent("tenant-b", "2"), silent("tenant-c", "3"),
				reachable("t4", "4"), reachable("t5", "5"), reachable("t6", "6"), reachable("t7", "7"), reachable("t8", "8")},
			machines: []client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), machine("m-c", "tenant-c", "3"),
				machine("m4", "t4", "4"), machine("m5", "t5", "5"), machine("m6", "t6", "6"), machine("m7", "t7", "7"), machine("m8", "t8", "8")},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, tc.machines, tc.nodes...)
			for range 3 {
				f.reconcile(t)
				f.now = f.now.Add(DefaultUnreachableFor)
			}
			if got := len(f.p.powerOffs) > 0; got != tc.fences {
				t.Fatalf("powered off = %v, want %v", got, tc.fences)
			}
		})
	}
}

// The cache may lag the API server: a node that answers again by the time the
// fence acts is not powered off.
func TestFenceActsOnlyOnTheLiveNode(t *testing.T) {
	f := fleet(t, silent(dead, server))
	live := fake.NewClientBuilder().WithScheme(testScheme(t)).
		WithObjects(reachable(dead, server), reachable("tenant-b", "2"), reachable("tenant-c", "3")).Build()
	f.r.Live = live
	for range 3 {
		f.reconcile(t)
		f.now = f.now.Add(DefaultUnreachableFor)
	}
	if len(f.p.powerOffs) != 0 {
		t.Fatalf("powered off %v on a stale cache", f.p.powerOffs)
	}
}

func TestFenceLiftsOnceTheNodeIsReady(t *testing.T) {
	back := reachable(dead, server)
	back.Annotations = map[string]string{FencedAtAnnotation: lost.Format(time.RFC3339), "keep": "me"}
	back.Spec.Taints = []corev1.Taint{
		{Key: "other", Effect: corev1.TaintEffectNoSchedule},
		{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute},
	}
	f := fleet(t, back)
	f.reconcile(t)
	n := f.deadNode(t)
	if outOfServiceTaint(n) != nil {
		t.Fatal("the fence stayed on a Ready node")
	}
	if _, marked := n.Annotations[FencedAtAnnotation]; marked || n.Annotations["keep"] != "me" {
		t.Fatalf("annotations = %v, want only the mark gone", n.Annotations)
	}
	if len(n.Spec.Taints) != 1 || n.Spec.Taints[0].Key != "other" {
		t.Fatalf("taints = %+v, want the other taint kept", n.Spec.Taints)
	}
	if len(f.p.powerOffs) != 0 {
		t.Fatal("powered off a Ready node")
	}
}

func TestFenceKeepsItsTaintWhileTheNodeIsDown(t *testing.T) {
	down := silent(dead, server)
	down.Annotations = map[string]string{FencedAtAnnotation: lost.Format(time.RFC3339)}
	down.Spec.Taints = append(down.Spec.Taints, corev1.Taint{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute})
	f := fleet(t, down)
	for range 3 {
		f.reconcile(t)
		f.now = f.now.Add(DefaultUnreachableFor)
	}
	if outOfServiceTaint(f.deadNode(t)) == nil {
		t.Fatal("lifted the fence from a node that is still down")
	}
	if len(f.p.powerOffs) != 0 {
		t.Fatal("powered off a node that is already fenced")
	}
}

// A taint someone else put on is theirs to lift.
func TestFenceLeavesAnotherOutOfServiceTaint(t *testing.T) {
	theirs := reachable(dead, server)
	theirs.Spec.Taints = []corev1.Taint{{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute}}
	f := fleet(t, theirs)
	f.reconcile(t)
	if outOfServiceTaint(f.deadNode(t)) == nil {
		t.Fatal("lifted a taint the fence did not put on")
	}
}

func TestJoinedLabelOnceTheNodeIsReady(t *testing.T) {
	notYet := reachable("tenant-b", "2")
	notYet.Status.Conditions[0].Status = corev1.ConditionFalse
	sandbox := machine("m-s", "tenant-s", "9", func(m *unstructured.Unstructured) {
		m.SetLabels(map[string]string{"nodepool": "bex-sandbox"})
	})
	f := newFixture(t,
		[]client.Object{machine("m-a", dead, server), machine("m-b", "tenant-b", "2"), sandbox, machine("m-n", "", "")},
		reachable(dead, server), notYet, reachable("tenant-s", "9"))
	for _, name := range []string{"m-a", "m-b", "m-s", "m-n"} {
		if _, err := f.r.ReconcileMachine(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: name}}); err != nil {
			t.Fatalf("reconcile %s: %v", name, err)
		}
	}
	for name, want := range map[string]bool{"m-a": true, "m-b": false, "m-s": false, "m-n": false} {
		m := capi.NewMachine()
		if err := f.r.Machines.Get(context.Background(), client.ObjectKey{Namespace: capiNS, Name: name}, m); err != nil {
			t.Fatal(err)
		}
		if got := m.GetLabels()[JoinedLabel] == "true"; got != want {
			t.Errorf("%s joined = %v, want %v", name, got, want)
		}
		if m.GetLabels()["nodepool"] == "" {
			t.Errorf("%s lost its nodepool label", name)
		}
	}
}

// Only a node the fence may fence or must lift wakes it: a healthy node's
// status updates do not.
func TestFenceMayAct(t *testing.T) {
	fencedBack := reachable(dead, server)
	fencedBack.Annotations = map[string]string{FencedAtAnnotation: lost.Format(time.RFC3339)}
	notReady := reachable(dead, server)
	notReady.Status.Conditions[0].Status = corev1.ConditionFalse
	for name, tc := range map[string]struct {
		node *corev1.Node
		want bool
	}{
		"healthy":                        {reachable(dead, server), false},
		"NotReady by its own kubelet":    {notReady, false},
		"unreachable":                    {silent(dead, server), true},
		"fenced and Ready again":         {fencedBack, true},
		"Unknown before the taint lands": {untainted(silent(dead, server)), false},
	} {
		if got := fenceMayAct(tc.node); got != tc.want {
			t.Errorf("%s: fenceMayAct = %v, want %v", name, got, tc.want)
		}
	}
}

func TestUnjoinedMachinesOf(t *testing.T) {
	stamped := machine("m-j", dead, server, func(m *unstructured.Unstructured) {
		m.SetLabels(map[string]string{"nodepool": "bex-tenant-0", JoinedLabel: "true"})
	})
	f := newFixture(t, []client.Object{machine("m-a", dead, server), stamped, machine("m-b", "tenant-b", "2")},
		reachable(dead, server), reachable("tenant-b", "2"))
	reqs := f.r.unjoinedMachinesOf(context.Background(), reachable(dead, server))
	if len(reqs) != 1 || reqs[0].Name != "m-a" {
		t.Fatalf("requests = %v, want only the unstamped m-a", reqs)
	}
}

// edgeFixture is a fence whose edge pool is bex-platform, over a fake Hetzner
// API holding servers 42 (a platform Machine's) and 43 (a tenant Machine's,
// whose Node claims the platform pool), each with CAPH's labels.
func edgeFixture(t *testing.T, machines ...client.Object) (*fixture, *fakeHetzner) {
	t.Helper()
	claims := reachable("tenant-x", "43")
	claims.Labels = map[string]string{"bex.co/pool": "platform"}
	f := newFixture(t, machines, reachable("platform-a", "42"), claims)
	api, h := newFakeHetzner(t, map[string]map[string]string{
		"42": caphLabels("m-platform"),
		"43": caphLabels("m-tenant"),
	})
	f.r.Provider = h
	f.r.EdgePool = "bex-platform"
	return f, api
}

// platformMachine is the bex-platform Machine m-platform, running node on
// hcloud server id.
func platformMachine(node, id string) *unstructured.Unstructured {
	return machine("m-platform", node, id, func(m *unstructured.Unstructured) {
		m.SetLabels(map[string]string{"nodepool": "bex-platform"})
	})
}

func (f *fixture) reconcileMachine(t *testing.T, name string) ctrl.Result {
	t.Helper()
	res, err := f.r.ReconcileMachine(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: name}})
	if err != nil {
		t.Fatalf("reconcile %s: %v", name, err)
	}
	return res
}

// The edge load balancer targets the servers labelled bex.co/edge=true, so
// only a platform Machine's server gets it, with CAPH's labels kept. The pool
// is the Machine's: a tenant node that labels its own Node bex.co/pool=platform
// does not make its server a target.
func TestEdgeLabelOnlyOnThePlatformPoolsServers(t *testing.T) {
	f, api := edgeFixture(t, platformMachine("platform-a", "42"), machine("m-tenant", "tenant-x", "43"))
	before := testutil.ToFloat64(edgeLabels.WithLabelValues("labelled"))
	for _, name := range []string{"m-platform", "m-tenant"} {
		if res := f.reconcileMachine(t, name); res.RequeueAfter != 0 {
			t.Fatalf("%s requeues after %v", name, res.RequeueAfter)
		}
	}
	want := caphLabels("m-platform")
	want[EdgeLabel] = "true"
	if !maps.Equal(api.labels["42"], want) {
		t.Fatalf("platform server labels = %v, want %v", api.labels["42"], want)
	}
	if !maps.Equal(api.labels["43"], caphLabels("m-tenant")) {
		t.Fatalf("tenant server labels = %v, want CAPH's alone", api.labels["43"])
	}
	if slices.ContainsFunc(api.calls, func(c string) bool { return strings.HasSuffix(c, " 43") }) {
		t.Fatalf("calls = %v: the fence asked about the tenant server", api.calls)
	}
	if got := testutil.ToFloat64(edgeLabels.WithLabelValues("labelled")) - before; got != 1 {
		t.Fatalf("labelled counter rose by %v, want 1", got)
	}
	// Every later pass, a resync included, leaves Hetzner alone.
	calls := len(api.calls)
	for range 3 {
		f.reconcileMachine(t, "m-platform")
	}
	if len(api.calls) != calls {
		t.Fatalf("calls = %v: the fence asked again about a server it labelled", api.calls[calls:])
	}
}

// CAPI sets a Machine's providerID once CAPH has created its server. Until
// then there is no server to label, and the Machine's update brings it back.
func TestEdgeLabelWaitsForTheProviderID(t *testing.T) {
	early := platformMachine("", "")
	unstructured.RemoveNestedField(early.Object, "spec", "providerID")
	f, api := edgeFixture(t, early)
	failed := testutil.ToFloat64(edgeLabels.WithLabelValues("failed"))
	if res := f.reconcileMachine(t, "m-platform"); res.RequeueAfter != 0 || len(api.calls) != 0 {
		t.Fatalf("requeue %v and calls %v for a Machine without a server", res.RequeueAfter, api.calls)
	}
	if testutil.ToFloat64(edgeLabels.WithLabelValues("failed")) != failed || testutil.ToFloat64(edgeUnlabelled) != 0 {
		t.Fatal("a Machine without a server yet counted as a failed label")
	}
	m := capi.NewMachine()
	if err := f.r.Machines.Get(context.Background(), client.ObjectKey{Namespace: capiNS, Name: "m-platform"}, m); err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedField(m.Object, "hcloud://42", "spec", "providerID")
	if err := f.r.Machines.Update(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	f.reconcileMachine(t, "m-platform")
	if api.labels["42"][EdgeLabel] != "true" {
		t.Fatalf("server labels = %v once the Machine named it", api.labels["42"])
	}
}

// A failed write is retried until it lands, waiting out a 429 as the
// power-off does, and counted while it fails: the edge load balancer does not
// target a platform server without the label.
func TestEdgeLabelRetriesAFailedWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		id     string
		refuse string
		status int
		retry  time.Duration
	}{
		"the write refused with 403":   {id: "42", refuse: "PUT 42", status: http.StatusForbidden, retry: labelRetry},
		"the write refused with 429":   {id: "42", refuse: "PUT 42", status: http.StatusTooManyRequests, retry: 3 * time.Minute},
		"the read refused with 429":    {id: "42", refuse: "GET 42", status: http.StatusTooManyRequests, retry: 3 * time.Minute},
		"a server Hetzner cannot find": {id: "99", retry: labelRetry},
	} {
		t.Run(name, func(t *testing.T) {
			f, api := edgeFixture(t, platformMachine("platform-a", tc.id))
			api.reset = f.now.Add(3 * time.Minute)
			if tc.refuse != "" {
				api.refuse[tc.refuse] = tc.status
			}
			failed := testutil.ToFloat64(edgeLabels.WithLabelValues("failed"))
			for range 2 {
				if res := f.reconcileMachine(t, "m-platform"); res.RequeueAfter != tc.retry {
					t.Fatalf("requeue = %v, want %v", res.RequeueAfter, tc.retry)
				}
			}
			if got := testutil.ToFloat64(edgeLabels.WithLabelValues("failed")) - failed; got != 2 {
				t.Fatalf("failed counter rose by %v, want 2: each try asks again", got)
			}
			if got := testutil.ToFloat64(edgeUnlabelled); got != 1 {
				t.Fatalf("unlabelled gauge = %v, want 1", got)
			}
			if api.labels["42"][EdgeLabel] != "" {
				t.Fatalf("server labels = %v after a refused write", api.labels["42"])
			}
			// The refusal ends, or the Machine's server turns up.
			delete(api.refuse, tc.refuse)
			api.labels[tc.id] = caphLabels("m-platform")
			if res := f.reconcileMachine(t, "m-platform"); res.RequeueAfter != 0 {
				t.Fatalf("requeue = %v once the write landed", res.RequeueAfter)
			}
			if api.labels[tc.id][EdgeLabel] != "true" {
				t.Fatalf("server labels = %v once the write landed", api.labels[tc.id])
			}
			if got := testutil.ToFloat64(edgeUnlabelled); got != 0 {
				t.Fatalf("unlabelled gauge = %v once the write landed, want 0", got)
			}
		})
	}
}

// A Machine that is gone or going is no longer counted, and its server is
// left alone.
func TestEdgeLabelForgetsADeletedMachine(t *testing.T) {
	f, api := edgeFixture(t, platformMachine("platform-a", "99"))
	f.reconcileMachine(t, "m-platform")
	if got := testutil.ToFloat64(edgeUnlabelled); got != 1 {
		t.Fatalf("unlabelled gauge = %v, want 1", got)
	}
	m := capi.NewMachine()
	if err := f.r.Machines.Get(context.Background(), client.ObjectKey{Namespace: capiNS, Name: "m-platform"}, m); err != nil {
		t.Fatal(err)
	}
	if err := f.r.Machines.Delete(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	calls := len(api.calls)
	f.reconcileMachine(t, "m-platform")
	if got := testutil.ToFloat64(edgeUnlabelled); got != 0 || len(api.calls) != calls {
		t.Fatalf("unlabelled gauge = %v and calls %v after the Machine went", got, api.calls[calls:])
	}
}
