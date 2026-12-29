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
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/apiserverhandoff"
)

const (
	cpNode = "cp-old"
	cpIP   = "10.10.0.5"
)

// controlPlane makes the Machine a control-plane one, as KCP labels it.
func controlPlane(m *unstructured.Unstructured) {
	m.SetLabels(map[string]string{"cluster.x-k8s.io/control-plane": "", "cluster.x-k8s.io/cluster-name": "bex"})
}

func withHandoffHook(m *unstructured.Unstructured) {
	m.SetAnnotations(map[string]string{HandoffHookAnnotation: hookOwner, "pre-terminate.delete.hook.machine.cluster.x-k8s.io/kcp-cleanup": ""})
}

// deletingStage sets the Machine's v1beta2 Deleting condition to reason.
func deletingStage(reason string) func(*unstructured.Unstructured) {
	return func(m *unstructured.Unstructured) {
		deleting(m)
		_ = unstructured.SetNestedSlice(m.Object, []any{
			map[string]any{"type": "Ready", "status": "False", "reason": "Deleting"},
			map[string]any{"type": deletingCondition, "status": "True", "reason": reason},
		}, "status", "conditions")
	}
}

// cpNodeObj is the leaving control-plane node: Ready and cordoned by the drain.
func cpNodeObj(ready bool, annotations map[string]string) *corev1.Node {
	n := node(cpNode, ready)
	n.Spec.Unschedulable = true
	n.Annotations = annotations
	n.Status.Addresses = []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: cpIP}, {Type: corev1.NodeHostName, Address: cpNode}}
	return n
}

// apiEndpoints is the kubernetes Service's EndpointSlice listing addrs.
func apiEndpoints(addrs ...string) *discoveryv1.EndpointSlice {
	s := &discoveryv1.EndpointSlice{
		ObjectMeta:  metav1.ObjectMeta{Namespace: metav1.NamespaceDefault, Name: kubernetesService, Labels: map[string]string{discoveryv1.LabelServiceName: kubernetesService}},
		AddressType: discoveryv1.AddressTypeIPv4,
	}
	for _, a := range addrs {
		s.Endpoints = append(s.Endpoints, discoveryv1.Endpoint{Addresses: []string{a}})
	}
	return s
}

type handoffFixture struct {
	r   *HandoffReconciler
	now time.Time
}

func newHandoffFixture(t *testing.T, m *unstructured.Unstructured, objs ...client.Object) *handoffFixture {
	t.Helper()
	s := testScheme(t)
	f := &handoffFixture{now: deletedAt.Add(time.Minute)}
	f.r = &HandoffReconciler{
		Machines: fake.NewClientBuilder().WithScheme(s).WithObjects(m).Build(),
		Workload: fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build(),
		Selector: labels.SelectorFromSet(labels.Set{"cluster.x-k8s.io/control-plane": ""}),
		MaxHold:  DefaultHandoffMaxHold, Settle: DefaultHandoffSettle,
		Now: func() time.Time { return f.now },
	}
	return f
}

func (f *handoffFixture) reconcile(t *testing.T) ctrl.Result {
	t.Helper()
	res, err := f.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: machName}})
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	return res
}

func (f *handoffFixture) hooked(t *testing.T) bool {
	t.Helper()
	m := machineFrom(t, f.r.Machines)
	_, ok := m.GetAnnotations()[HandoffHookAnnotation]
	return ok
}

func machineFrom(t *testing.T, c client.Client) *unstructured.Unstructured {
	t.Helper()
	m := machine("")
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: capiNS, Name: machName}, m); err != nil {
		t.Fatal(err)
	}
	return m
}

func (f *handoffFixture) asked(t *testing.T) string {
	t.Helper()
	var n corev1.Node
	if err := f.r.Workload.Get(context.Background(), types.NamespacedName{Name: cpNode}, &n); err != nil {
		t.Fatal(err)
	}
	return n.Annotations[apiserverhandoff.StopAnnotation]
}

func TestControlPlaneMachineGetsTheHandoffHook(t *testing.T) {
	f := newHandoffFixture(t, machine(cpNode, controlPlane))
	f.reconcile(t)
	if !f.hooked(t) {
		t.Fatal("a control-plane Machine has no pre-terminate hand-off hook")
	}
	worker := newHandoffFixture(t, machine(doomed))
	worker.reconcile(t)
	if worker.hooked(t) {
		t.Fatal("a worker Machine got the control-plane hand-off hook")
	}
}

// The 2026-12-11 fix: the leaving node's API server is asked to stop once the
// Machine waits for its pre-terminate hooks, and the hook (and with it KCP's
// etcd-member removal) waits until that API server has left the kubernetes
// Service and its clients have had the settle to reconnect.
func TestHandoffStopsTheAPIServerBeforeTheEtcdMemberGoes(t *testing.T) {
	f := newHandoffFixture(t, machine(cpNode, controlPlane, withHandoffHook, deletingStage("DrainingNode")),
		cpNodeObj(true, nil), apiEndpoints(cpIP, "10.10.0.6", "10.10.0.7"))

	// Draining: not yet.
	if res := f.reconcile(t); res.RequeueAfter == 0 || !f.hooked(t) || f.asked(t) != "" {
		t.Fatalf("while draining: requeue=%v hooked=%v asked=%q; want the hook held and no request yet", res.RequeueAfter, f.hooked(t), f.asked(t))
	}

	// The drain is done: ask, and hold while the API server still serves.
	m := machineFrom(t, f.r.Machines)
	deletingStage(waitingForPreTerminateHook)(m)
	if err := f.r.Machines.Update(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if res := f.reconcile(t); res.RequeueAfter == 0 || !f.hooked(t) {
		t.Fatalf("while the API server serves: requeue=%v hooked=%v; want the hook held", res.RequeueAfter, f.hooked(t))
	}
	if got, want := f.asked(t), f.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("stop request = %q, want %q", got, want)
	}

	// The API server left the Service: hold for the settle, then release.
	if err := f.r.Workload.Update(context.Background(), apiEndpointsFrom(t, f.r.Workload, "10.10.0.6", "10.10.0.7")); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(3 * time.Second)
	if res := f.reconcile(t); res.RequeueAfter != DefaultHandoffSettle || !f.hooked(t) {
		t.Fatalf("just stopped: requeue=%v hooked=%v; want the hook held for the settle", res.RequeueAfter, f.hooked(t))
	}
	f.now = f.now.Add(DefaultHandoffSettle)
	if res := f.reconcile(t); res.RequeueAfter != 0 || f.hooked(t) {
		t.Fatalf("after the settle: requeue=%v hooked=%v; want the hook released", res.RequeueAfter, f.hooked(t))
	}
}

// apiEndpointsFrom is the stored kubernetes EndpointSlice, rewritten to addrs.
func apiEndpointsFrom(t *testing.T, c client.Client, addrs ...string) *discoveryv1.EndpointSlice {
	t.Helper()
	var s discoveryv1.EndpointSlice
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: metav1.NamespaceDefault, Name: kubernetesService}, &s); err != nil {
		t.Fatal(err)
	}
	s.Endpoints = apiEndpoints(addrs...).Endpoints
	return &s
}

// Every way the hand-off cannot help releases the hook at once, so a roll or
// a remediation is never held for nothing; an API server that never stops is
// released at the bound.
func TestHandoffReleases(t *testing.T) {
	waiting := deletingStage(waitingForPreTerminateHook)
	for _, tc := range []struct {
		name  string
		m     *unstructured.Unstructured
		objs  []client.Object
		after time.Duration // since the request
	}{
		{"no node", machine("", controlPlane, withHandoffHook, waiting), nil, 0},
		{"node gone", machine(cpNode, controlPlane, withHandoffHook, waiting), []client.Object{apiEndpoints(cpIP)}, 0},
		{"node not Ready (a remediation)", machine(cpNode, controlPlane, withHandoffHook, waiting), []client.Object{cpNodeObj(false, nil), apiEndpoints(cpIP)}, 0},
		{"the API server never stopped", machine(cpNode, controlPlane, withHandoffHook, waiting),
			[]client.Object{cpNodeObj(true, map[string]string{apiserverhandoff.StopAnnotation: deletedAt.Add(time.Minute).Format(time.RFC3339)}), apiEndpoints(cpIP)}, DefaultHandoffMaxHold},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHandoffFixture(t, tc.m, tc.objs...)
			f.now = f.now.Add(tc.after)
			if res := f.reconcile(t); res.RequeueAfter != 0 || f.hooked(t) {
				t.Fatalf("requeue=%v hooked=%v, want the hook released", res.RequeueAfter, f.hooked(t))
			}
		})
	}

	// One second short of the bound it still holds.
	f := newHandoffFixture(t, machine(cpNode, controlPlane, withHandoffHook, waiting),
		cpNodeObj(true, map[string]string{apiserverhandoff.StopAnnotation: deletedAt.Add(time.Minute).Format(time.RFC3339)}), apiEndpoints(cpIP))
	f.now = f.now.Add(DefaultHandoffMaxHold - time.Second)
	if res := f.reconcile(t); res.RequeueAfter == 0 || !f.hooked(t) {
		t.Fatalf("inside the bound: requeue=%v hooked=%v, want the hook held", res.RequeueAfter, f.hooked(t))
	}
}

// A hand-off that cannot even make its request holds the Machine no longer than
// MaxHold from when it began to wait, and the release names the error. A release
// that fails is tried again at once, not after another MaxHold.
func TestHandoffReleasesWhenTheRequestKeepsFailing(t *testing.T) {
	refused := errors.New("refused by the test")
	for name, fails := range map[string]interceptor.Funcs{
		"the stop request": {Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return refused
		}},
		"reading the node": {Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.Node); ok {
				return refused
			}
			return c.Get(ctx, key, obj, opts...)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHandoffFixture(t, machine(cpNode, controlPlane, withHandoffHook, deletingStage("DrainingNode")))
			f.r.Workload = fake.NewClientBuilder().WithScheme(testScheme(t)).
				WithObjects(cpNodeObj(true, nil), apiEndpoints(cpIP)).WithInterceptorFuncs(fails).Build()
			var logged strings.Builder
			ctx := logf.IntoContext(context.Background(), funcr.New(func(_, args string) { logged.WriteString(args + "\n") }, funcr.Options{}))
			reconcile := func() {
				t.Helper()
				if _, err := f.r.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: machName}}); err != nil {
					t.Fatalf("reconcile: %v", err)
				}
			}

			// A drain longer than the bound uses none of it.
			reconcile()
			f.now = f.now.Add(2 * DefaultHandoffMaxHold)
			m := machineFrom(t, f.r.Machines)
			deletingStage(waitingForPreTerminateHook)(m)
			if err := f.r.Machines.Update(ctx, m); err != nil {
				t.Fatal(err)
			}
			reconcile()
			f.now = f.now.Add(DefaultHandoffMaxHold - time.Second)
			reconcile()
			if !f.hooked(t) {
				t.Fatal("released inside the bound, want the request tried again")
			}

			f.now = f.now.Add(time.Second)
			machines := f.r.Machines
			f.r.Machines = interceptor.NewClient(machines.(client.WithWatch), interceptor.Funcs{
				Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
					return errors.New("the release failed")
				}})
			reconcile()
			f.r.Machines = machines
			f.now = f.now.Add(recheck)
			reconcile()
			if f.hooked(t) {
				t.Fatalf("still held %s after the Machine began to wait, want the hook released", DefaultHandoffMaxHold+recheck)
			}
			if _, released, ok := strings.Cut(logged.String(), "releasing the pre-terminate hook: "); !ok || !strings.Contains(released, refused.Error()) {
				t.Fatalf("the release does not name the error:\n%s", logged.String())
			}
		})
	}
}

// A request that succeeds late still gives the API server MaxHold to stop.
func TestHandoffBoundRunsFromALateRequest(t *testing.T) {
	f := newHandoffFixture(t, machine(cpNode, controlPlane, withHandoffHook, deletingStage(waitingForPreTerminateHook)))
	works := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(cpNodeObj(true, nil), apiEndpoints(cpIP)).Build()
	f.r.Workload = interceptor.NewClient(works, interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("refused by the test")
		}})
	f.reconcile(t)
	f.r.Workload = works
	f.now = f.now.Add(DefaultHandoffMaxHold - time.Second)
	f.reconcile(t)
	f.now = f.now.Add(DefaultHandoffMaxHold - time.Second)
	if f.reconcile(t); !f.hooked(t) {
		t.Fatal("released before the API server had MaxHold from the request")
	}
	f.now = f.now.Add(time.Second)
	if f.reconcile(t); f.hooked(t) {
		t.Fatal("still held MaxHold after the request")
	}
}

// A deleting Machine without the hook (a worker, or one deleted before
// drain-guard hooked it) is not drain-guard's to hold.
func TestHandoffLeavesUnhookedMachinesAlone(t *testing.T) {
	f := newHandoffFixture(t, machine(cpNode, controlPlane, deletingStage(waitingForPreTerminateHook)), cpNodeObj(true, nil), apiEndpoints(cpIP))
	if res := f.reconcile(t); res.RequeueAfter != 0 || f.hooked(t) || f.asked(t) != "" {
		t.Fatalf("requeue=%v hooked=%v asked=%q, want nothing done", res.RequeueAfter, f.hooked(t), f.asked(t))
	}
}
