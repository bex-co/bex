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
	"fmt"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/apiserverhandoff"
	"github.com/bex-co/bex/lego/operator/internal/capi"
)

const (
	// HandoffHookAnnotation is drain-guard's CAPI pre-terminate hook on the
	// control-plane Machines (w9/m1192). KCP removes a deleting Machine's etcd
	// member in its own pre-terminate hook, and only once every other
	// pre-terminate hook is gone (Kubernetes 1.31 and later), so this one runs
	// first: drain-guard has the node's API server stopped while its etcd
	// member still serves, and its clients reconnect to the others.
	HandoffHookAnnotation = "pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff"

	// DefaultHandoffMaxHold bounds the wait for a stopped API server from
	// drain-guard's request: the kubelet notices the moved manifest within
	// seconds and the API server drains in-flight requests for at most a
	// minute. A request that keeps failing is tried for as long. Past it the
	// hook goes anyway, and the etcd member with it, as before drain-guard
	// held it.
	DefaultHandoffMaxHold = 2 * time.Minute

	// DefaultHandoffSettle is how long the hook stays after the API server
	// left the kubernetes Service: its clients reconnect as it closes their
	// connections, and the settle covers one that notices only at its next
	// request (a kubelet renews its lease every 10 s).
	DefaultHandoffSettle = 10 * time.Second

	// deletingCondition and waitingForPreTerminateHook are CAPI's v1beta2
	// Machine condition and reason for a deletion that has drained the node
	// and now waits for the pre-terminate hooks.
	deletingCondition          = "Deleting"
	waitingForPreTerminateHook = "WaitingForPreTerminateHook"

	// kubernetesService is the Service whose endpoints are the API servers;
	// each one removes its own address as it shuts down.
	kubernetesService = "kubernetes"
)

// HandoffReconciler holds a pre-terminate hook on the control-plane Machines
// and, when one is deleted, has its node's kube-apiserver stopped before KCP
// removes the node's etcd member (w9/m1192, internal/apiserverhandoff).
type HandoffReconciler struct {
	Machines client.Client
	Workload client.Client
	// Selector picks the control-plane Machines that get the hook. A deleting
	// Machine that already carries the hook is held whether or not it still
	// matches.
	Selector labels.Selector
	MaxHold  time.Duration
	Settle   time.Duration
	Now      func() time.Time

	mu sync.Mutex
	// waitingSince is when each Machine was first seen waiting for its
	// pre-terminate hooks, which Cluster API does not record: its Deleting
	// condition keeps the time the deletion began. leftAt is when each
	// Machine's API server was first seen out of the kubernetes Service.
	// Memory only: a restart waits MaxHold, or the settle, again.
	waitingSince map[types.UID]time.Time
	leftAt       map[types.UID]time.Time
}

// SetupWithManager watches Machines through mgr, whose cache must be scoped to
// the Machines' namespace.
func (r *HandoffReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).Named("apiserver-handoff").For(capi.NewMachine()).Complete(r)
}

func (r *HandoffReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	m := capi.NewMachine()
	if err := r.Machines.Get(ctx, req.NamespacedName, m); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	_, hooked := m.GetAnnotations()[HandoffHookAnnotation]
	if m.GetDeletionTimestamp() != nil {
		if !hooked {
			r.forget(m.GetUID())
			return ctrl.Result{}, nil
		}
		res, err := r.handOff(ctx, m)
		return paced(logf.FromContext(ctx).WithValues("machine", m.GetName()), "handing the API server's clients over", res, err)
	}
	if guarded := r.Selector.Matches(labels.Set(m.GetLabels())); guarded != hooked {
		return ctrl.Result{}, setMachineHook(ctx, r.Machines, m, HandoffHookAnnotation, guarded)
	}
	return ctrl.Result{}, nil
}

// handOff keeps a deleting control-plane Machine's hook until its node's API
// server has left the kubernetes Service and the settle has passed, then
// releases it.
func (r *HandoffReconciler) handOff(ctx context.Context, m *unstructured.Unstructured) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("machine", m.GetName())
	nodeName := capi.NodeOf(m)
	release := func(reason string, keysAndValues ...any) error {
		log.Info("releasing the pre-terminate hook: "+reason, keysAndValues...)
		return setMachineHook(ctx, r.Machines, m, HandoffHookAnnotation, false)
	}
	if nodeName == "" {
		return ctrl.Result{}, release("the Machine has no node")
	}
	log = log.WithValues("node", nodeName)
	if !waitingForPreTerminateHooks(m) {
		// Still draining: the node's kubelet may talk to this API server
		// alone, and a drain needs it to confirm the evictions.
		return ctrl.Result{RequeueAfter: recheck}, nil
	}
	waited := r.since(&r.waitingSince, m.GetUID())
	// notAsked retries a request that could not be made, within the bound.
	notAsked := func(err error) error {
		if waited < r.MaxHold {
			return err
		}
		return release("the API server could not be asked to stop within the bound: "+err.Error(), "held", waited.Round(time.Second).String())
	}
	var node corev1.Node
	if err := r.Workload.Get(ctx, client.ObjectKey{Name: nodeName}, &node); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, release("the node is gone")
		}
		return ctrl.Result{}, notAsked(fmt.Errorf("get node %s: %w", nodeName, err))
	}
	if !nodeReady(&node) {
		// A remediation of a dead control-plane node: nothing on it can stop
		// its API server, and its clients have already lost it.
		return ctrl.Result{}, release("the node is not Ready")
	}
	asked, err := r.ask(ctx, &node)
	if err != nil {
		return ctrl.Result{}, notAsked(err)
	}
	if held := r.now().Sub(asked); held >= r.MaxHold {
		return ctrl.Result{}, release("the API server did not stop within the bound", "held", held.Round(time.Second).String())
	}
	serving, err := r.serving(ctx, &node)
	if err != nil {
		return ctrl.Result{}, err
	}
	if serving {
		return ctrl.Result{RequeueAfter: recheck}, nil
	}
	if left := r.Settle - r.since(&r.leftAt, m.GetUID()); left > 0 {
		return ctrl.Result{RequeueAfter: left}, nil
	}
	return ctrl.Result{}, release("the API server has stopped and its clients have moved")
}

// ask records drain-guard's request on the node for its apiserver-handoff
// agent, once, and returns when it was made.
func (r *HandoffReconciler) ask(ctx context.Context, node *corev1.Node) (time.Time, error) {
	if v := node.Annotations[apiserverhandoff.StopAnnotation]; v != "" {
		if asked, err := time.Parse(time.RFC3339, v); err == nil {
			return asked, nil
		}
	}
	now := r.now().UTC().Truncate(time.Second)
	patch := []byte(`{"metadata":{"annotations":{"` + apiserverhandoff.StopAnnotation + `":"` + now.Format(time.RFC3339) + `"}}}`)
	if err := r.Workload.Patch(ctx, node, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return time.Time{}, fmt.Errorf("ask node %s to stop its API server: %w", node.Name, err)
	}
	logf.FromContext(ctx).Info("asked the node to stop its API server", "node", node.Name)
	return now, nil
}

// serving reports whether one of node's addresses is still an endpoint of the
// kubernetes Service.
func (r *HandoffReconciler) serving(ctx context.Context, node *corev1.Node) (bool, error) {
	var endpoints discoveryv1.EndpointSliceList
	if err := r.Workload.List(ctx, &endpoints, client.InNamespace(metav1.NamespaceDefault),
		client.MatchingLabels{discoveryv1.LabelServiceName: kubernetesService}); err != nil {
		return false, fmt.Errorf("list the kubernetes Service's endpoints: %w", err)
	}
	for _, s := range endpoints.Items {
		for _, e := range s.Endpoints {
			for _, addr := range e.Addresses {
				if slices.ContainsFunc(node.Status.Addresses, func(a corev1.NodeAddress) bool { return a.Address == addr }) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// since returns how long ago seen first held the Machine, adding it on the
// first call.
func (r *HandoffReconciler) since(seen *map[types.UID]time.Time, machine types.UID) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if *seen == nil {
		*seen = map[types.UID]time.Time{}
	}
	at, ok := (*seen)[machine]
	if !ok {
		at = now
		(*seen)[machine] = at
	}
	return now.Sub(at)
}

func (r *HandoffReconciler) forget(machine types.UID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.waitingSince, machine)
	delete(r.leftAt, machine)
}

func (r *HandoffReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// waitingForPreTerminateHooks reports a deleting Machine whose drain and
// volume detach are done and whose deletion now waits for the pre-terminate
// hooks.
func waitingForPreTerminateHooks(m *unstructured.Unstructured) bool {
	conditions, _, _ := unstructured.NestedSlice(m.Object, "status", "conditions")
	for _, c := range conditions {
		cond, ok := c.(map[string]any)
		if ok && cond["type"] == deletingCondition {
			return cond["status"] == string(metav1.ConditionTrue) && cond["reason"] == waitingForPreTerminateHook
		}
	}
	return false
}
