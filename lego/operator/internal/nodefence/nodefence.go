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

// Package nodefence brings back the services of a node that failed outright
// (w10/m779, ADR004 § A node that fails outright).
//
// When a node stops answering, Kubernetes evicts its pods but cannot finish
// deleting them: the kubelet that would confirm their end is gone. A
// Deployment starts a replacement anyway, but a StatefulSet (Key Value, Zot)
// and CNPG wait for the old pod to be gone, and every ReadWriteOnce volume
// stays attached to the dead node, so a disk-backed service's replacement
// waits on it too. That lasts until CAPI deletes the Node, 13 to 16 minutes
// in production.
//
// Kubernetes' answer is non-graceful node shutdown: once a node carries the
// node.kubernetes.io/out-of-service taint, it deletes the node's pods and
// detaches its volumes at once. That is only safe when the node's server is
// really off; a server that still runs keeps writing to volumes another node
// now mounts. So the fence powers the server off through its infrastructure
// provider, confirms with the provider that it is off, and only then taints
// the node. It never taints a node whose power-off it has not confirmed. It
// lifts the taint once the node is Ready again.
//
// It also stamps a Machine whose node has been Ready with JoinedLabel, so the
// MachineHealthChecks can give a joining node its 600 s and a joined node
// that lost Ready about two minutes (infra/clusterapi/overlays/hetzner-caph).
// And it labels the servers of the edge pool's Machines EdgeLabel=true, the
// servers the edge load balancer targets (infra/terraform/main.tf, w37/m1150).
//
// It runs as its own identity in the CAPI namespace, so the kubelet mounts the
// provider credential and the identity needs no Secret rights. An admission
// policy confines its writes to the taint and the label
// (deploy/gitops/base/node-fence-admission.yaml).
package nodefence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	"github.com/bex-co/bex/lego/operator/internal/capi"
)

const (
	// OutOfServiceValue is the taint's value; Kubernetes reads only its key
	// and effect.
	OutOfServiceValue = "nodeshutdown"
	// FencedAtAnnotation marks a node the fence tainted, with the time, so the
	// fence lifts only its own taint.
	FencedAtAnnotation = "node-fence.bex.co/fenced-at"
	// JoinedLabel marks a Machine whose node has been Ready at least once.
	JoinedLabel = "bex.co/node-joined"
	// poolLabel is the Machine label naming its pool, CAPI's nodepool.
	poolLabel = "nodepool"
	// EdgeLabel is the Hetzner server label the edge load balancer's target
	// selects, with the value true.
	EdgeLabel = "bex.co/edge"

	// DefaultUnreachableFor is how long a node stays unreachable before the
	// fence powers it off. The node lifecycle controller marks a node
	// unreachable after 50 s without a heartbeat, so the server has been
	// silent for about 80 s by then.
	DefaultUnreachableFor = 30 * time.Second
	// DefaultMaxUnreachable is the most nodes that may be unreachable at once
	// for the fence to act. More looks like the control plane losing the
	// nodes rather than the nodes failing, and powering them off would turn a
	// network fault into an outage.
	DefaultMaxUnreachable = 2

	// recheck paces a node on its way to a power-off.
	recheck = 2 * time.Second
	// refusedRecheck paces a node the fence refuses to act on.
	refusedRecheck = 15 * time.Second
	// maxRateLimitWait bounds the wait a provider's rate limit asks for.
	maxRateLimitWait = 5 * time.Minute
	// labelRetry paces a server label write that failed other than on the
	// rate limit.
	labelRetry = time.Minute
)

// Provider powers off the servers behind nodes, says whether they are off,
// and labels them.
type Provider interface {
	// ServerID is the provider's name for the server behind a node's
	// providerID, false when the providerID is not this provider's.
	ServerID(providerID string) (string, bool)
	// PowerOff asks the provider to cut the server's power.
	PowerOff(ctx context.Context, server string) error
	// PoweredOff is true only when the provider reports the server off.
	PoweredOff(ctx context.Context, server string) (bool, error)
	// Check proves the credential works before a node needs it.
	Check(ctx context.Context) error
	// LabelServer adds key=value to the server's labels, keeping the others,
	// and reports whether it wrote.
	LabelServer(ctx context.Context, server, key, value string) (bool, error)
}

// Reconciler fences unreachable nodes, stamps joined Machines and labels the
// edge pool's servers. Machines and Nodes are one cluster in production (CAPI
// manages its own cluster) and two in the local mock.
type Reconciler struct {
	// Machines reads and stamps the CAPI Machines in MachineNamespace.
	Machines         client.Client
	MachineNamespace string
	// MachineSelector picks the pools the fence covers. A node is covered only
	// when such a Machine names it and carries its providerID, so a node
	// object alone can never point the fence at a server.
	MachineSelector labels.Selector
	// Nodes is the workload cluster's cached client. Live reads it past the
	// cache: every decision to power off or taint is re-read, and so are node
	// Leases. Only a node's own kubelet renews its Lease, so a Lease that does
	// not change proves a node silent where its status, which other identities
	// can write, cannot.
	Nodes client.Client
	Live  client.Reader
	// NodeSelector narrows the covered nodes further (the local drill's).
	NodeSelector   labels.Selector
	Provider       Provider
	UnreachableFor time.Duration
	MaxUnreachable int
	// EdgePool is the pool whose servers the fence labels EdgeLabel=true:
	// the pool that runs the edge pods. Empty labels none.
	EdgePool string
	Now      func() time.Time

	mu      sync.Mutex
	watches map[string]*watch
	// edge is the fence's record of each EdgePool Machine's server label.
	edge map[string]edgeServer
}

// edgeServer is the providerID of an EdgePool Machine's server, and whether
// the fence's last label write to it succeeded.
type edgeServer struct {
	providerID string
	labelled   bool
}

// watch is the fence's own record of one unreachable node.
type watch struct {
	// deadline is UnreachableFor after the fence first saw the node unreachable
	// with its Lease at leaseVersion. A renewed Lease starts the wait again.
	deadline     time.Time
	leaseVersion string
	// awaiting is when the fence decided to power the server off, zero before;
	// requested is its last power-off request.
	awaiting, requested time.Time
}

// SetupWithManager reconciles Nodes from nodes, a cache of the workload
// cluster, and Machines through mgr, whose cache is scoped to the Machines'
// namespace.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager, nodes cache.Cache) error {
	// A healthy node's updates (its status, every few minutes) concern neither
	// controller.
	fenceable := predicate.TypedFuncs[*corev1.Node]{UpdateFunc: func(e event.TypedUpdateEvent[*corev1.Node]) bool {
		return fenceMayAct(e.ObjectOld) || fenceMayAct(e.ObjectNew)
	}}
	joining := predicate.TypedFuncs[*corev1.Node]{UpdateFunc: func(e event.TypedUpdateEvent[*corev1.Node]) bool {
		return ready(e.ObjectOld) != ready(e.ObjectNew) || !labels.Equals(e.ObjectOld.Labels, e.ObjectNew.Labels)
	}}
	if err := ctrl.NewControllerManagedBy(mgr).Named("node-fence").
		WatchesRawSource(source.Kind(nodes, &corev1.Node{}, &handler.TypedEnqueueRequestForObject[*corev1.Node]{}, fenceable)).
		Complete(reconcile.Func(r.ReconcileNode)); err != nil {
		return err
	}
	if err := ctrl.NewControllerManagedBy(mgr).Named("node-fence-joined").For(capi.NewMachine()).
		WatchesRawSource(source.Kind(nodes, &corev1.Node{}, handler.TypedEnqueueRequestsFromMapFunc(r.unjoinedMachinesOf), joining)).
		Complete(reconcile.Func(r.ReconcileMachine)); err != nil {
		return err
	}
	return mgr.Add(&censusLoop{r: r})
}

// fenceMayAct is a node the fence may fence, or must lift.
func fenceMayAct(node *corev1.Node) bool {
	_, ours := node.Annotations[FencedAtAnnotation]
	return ours || unreachable(node) || outOfService(node)
}

// ReconcileNode fences an unreachable covered node, or lifts the fence from
// one that is Ready again.
func (r *Reconciler) ReconcileNode(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx).WithValues("node", req.Name)
	ctx = logf.IntoContext(ctx, log)
	var node corev1.Node
	if err := r.Nodes.Get(ctx, req.NamespacedName, &node); err != nil {
		if apierrors.IsNotFound(err) {
			r.settle(req.Name)
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}
	if _, ours := node.Annotations[FencedAtAnnotation]; ours && ready(&node) {
		return ctrl.Result{}, r.lift(ctx, &node)
	}
	if outOfService(&node) || !r.NodeSelector.Matches(labels.Set(node.Labels)) || !unreachable(&node) {
		r.settle(node.Name)
		return ctrl.Result{}, nil
	}
	res, err := r.fence(ctx, &node)
	if err != nil {
		// A failing API must not slow the fence down to controller-runtime's
		// growing backoff, nor speed it up past the provider's rate limit.
		log.Error(err, "fencing the node")
		return ctrl.Result{RequeueAfter: r.retryAfter(node.Name, err)}, nil
	}
	return res, nil
}

// fence powers off the server of a node silent past UnreachableFor and, once
// the provider confirms it is off, marks the node out of service.
func (r *Reconciler) fence(ctx context.Context, node *corev1.Node) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	machines, err := r.listMachines(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	machine := firstLive(machinesNaming(machines, node.Name))
	if machine == nil {
		// Not a node of a covered pool: the control plane, the sandbox pool,
		// or a node no Machine names.
		return ctrl.Result{}, nil
	}
	if pid, _, _ := unstructured.NestedString(machine.Object, "spec", "providerID"); pid == "" || pid != node.Spec.ProviderID {
		return r.refuse(ctx, "provider_id_mismatch", "the node's providerID is not its Machine's", "machine", machine.GetName())
	}
	server, ok := r.Provider.ServerID(node.Spec.ProviderID)
	if !ok {
		return r.refuse(ctx, "unknown_provider", "the node's server is not this provider's", "providerID", node.Spec.ProviderID)
	}
	c, err := r.census(ctx, machines)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !c.mayFence(r.MaxUnreachable) {
		return r.refuse(ctx, "too_many_unreachable", "too many nodes are unreachable to tell a failed node from a lost control plane",
			"unreachable", c.unreachable, "covered", c.covered)
	}

	// Act only on what the API server says now, not on the cache.
	var live corev1.Node
	if err := r.Live.Get(ctx, client.ObjectKeyFromObject(node), &live); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !unreachable(&live) || outOfService(&live) || live.Spec.ProviderID != node.Spec.ProviderID {
		r.settle(live.Name)
		return ctrl.Result{RequeueAfter: recheck}, nil
	}
	// The wait counts from the fence's own first sighting, and only while the
	// node's kubelet leaves its Lease alone: a forged status, with any
	// lastTransitionTime, never outlasts a live kubelet's next renewal.
	var lease coordinationv1.Lease
	if err := r.Live.Get(ctx, client.ObjectKey{Namespace: corev1.NamespaceNodeLease, Name: live.Name}, &lease); err != nil {
		if apierrors.IsNotFound(err) {
			return r.refuse(ctx, "no_lease", "the node has no Lease to prove it silent")
		}
		return ctrl.Result{}, err
	}
	if wait := r.sighted(live.Name, lease.ResourceVersion); wait > 0 {
		return ctrl.Result{RequeueAfter: wait}, nil
	}

	elapsed := r.await(live.Name)
	off, err := r.Provider.PoweredOff(ctx, server)
	if err != nil {
		powerOffCheckFailures.Inc()
		return ctrl.Result{}, fmt.Errorf("ask %s whether it is off: %w", server, err)
	}
	if off {
		return ctrl.Result{}, r.taint(ctx, &live)
	}
	if r.dueForPowerOff(live.Name) {
		if err := r.Provider.PowerOff(ctx, server); err != nil {
			powerOffs.WithLabelValues("failed").Inc()
			return ctrl.Result{}, fmt.Errorf("power off %s: %w", server, err)
		}
		powerOffs.WithLabelValues("requested").Inc()
		log.Info("powering off the unreachable node's server", "server", server, "machine", machine.GetName())
	}
	return ctrl.Result{RequeueAfter: pace(elapsed)}, nil
}

// taint marks a node whose server is confirmed off out of service.
func (r *Reconciler) taint(ctx context.Context, node *corev1.Node) error {
	now := metav1.NewTime(r.now())
	if err := r.patchNode(ctx, node, func(n *corev1.Node) {
		n.Spec.Taints = append(n.Spec.Taints, corev1.Taint{
			Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute, TimeAdded: &now,
		})
		metav1.SetMetaDataAnnotation(&n.ObjectMeta, FencedAtAnnotation, now.UTC().Format(time.RFC3339))
	}); err != nil {
		return fmt.Errorf("mark %s out of service: %w", node.Name, err)
	}
	r.settle(node.Name)
	fenced.Inc()
	logf.FromContext(ctx).Info("the server is off; marked the node out of service so its pods and volumes move")
	return nil
}

// lift removes the fence's taint and mark from a node that is Ready again.
func (r *Reconciler) lift(ctx context.Context, node *corev1.Node) error {
	if err := r.patchNode(ctx, node, func(n *corev1.Node) {
		n.Spec.Taints = slices.DeleteFunc(n.Spec.Taints, isOutOfService)
		delete(n.Annotations, FencedAtAnnotation)
	}); err != nil {
		return fmt.Errorf("lift the fence from %s: %w", node.Name, err)
	}
	lifted.Inc()
	logf.FromContext(ctx).Info("the node is Ready again; lifted the fence")
	return nil
}

// patchNode applies change to node in a patch that carries its
// resourceVersion: a node that changed since the read is read and judged
// again.
func (r *Reconciler) patchNode(ctx context.Context, node *corev1.Node, change func(*corev1.Node)) error {
	before := node.DeepCopy()
	change(node)
	return r.Nodes.Patch(ctx, node, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
}

func (r *Reconciler) refuse(ctx context.Context, reason, msg string, keysAndValues ...any) (ctrl.Result, error) {
	refusals.WithLabelValues(reason).Inc()
	logf.FromContext(ctx).Info("not fencing: "+msg, keysAndValues...)
	return ctrl.Result{RequeueAfter: refusedRecheck}, nil
}

// ReconcileMachine labels an EdgePool Machine's server and stamps JoinedLabel
// on a covered Machine once its node is Ready.
func (r *Reconciler) ReconcileMachine(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	m := capi.NewMachine()
	if err := r.Machines.Get(ctx, req.NamespacedName, m); err != nil {
		if apierrors.IsNotFound(err) {
			r.forgetEdge(req.Name)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if m.GetDeletionTimestamp() != nil {
		r.forgetEdge(m.GetName())
		return ctrl.Result{}, nil
	}
	retry := r.labelEdge(ctx, m)
	if err := r.stampJoined(ctx, m); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: retry}, nil
}

// stampJoined stamps JoinedLabel on a covered Machine whose node is Ready. The
// label is never removed: a Machine's node joins once.
func (r *Reconciler) stampJoined(ctx context.Context, m *unstructured.Unstructured) error {
	if joined(m) || !r.MachineSelector.Matches(labels.Set(m.GetLabels())) {
		return nil
	}
	name := capi.NodeOf(m)
	if name == "" {
		return nil
	}
	var node corev1.Node
	if err := r.Nodes.Get(ctx, client.ObjectKey{Name: name}, &node); err != nil {
		return client.IgnoreNotFound(err)
	}
	if !ready(&node) || !r.NodeSelector.Matches(labels.Set(node.Labels)) {
		return nil
	}
	patch := []byte(`{"metadata":{"labels":{"` + JoinedLabel + `":"true"}}}`)
	if err := r.Machines.Patch(ctx, m, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return client.IgnoreNotFound(err)
	}
	machinesJoined.Inc()
	logf.FromContext(ctx).Info("the Machine's node joined", "machine", m.GetName(), "node", name)
	return nil
}

// labelEdge labels the server of an EdgePool Machine EdgeLabel=true and
// returns when to try again after a failed write, zero when none is due.
//
// The pool and the server are the Machine's, which CAPI and CAPH set. A
// kubelet may label its own Node bex.co/pool=platform, but nothing it writes
// makes its server an edge target. The fence asks Hetzner once per Machine
// and providerID, and again only after a failure: the API budget is the
// project's, shared with CAPH, the CCM and the CSI driver.
func (r *Reconciler) labelEdge(ctx context.Context, m *unstructured.Unstructured) time.Duration {
	if r.EdgePool == "" || m.GetLabels()[poolLabel] != r.EdgePool {
		return 0
	}
	// CAPI sets the providerID once CAPH has created the server, and that
	// update brings the Machine back here.
	pid, _, _ := unstructured.NestedString(m.Object, "spec", "providerID")
	if pid == "" || r.edgeLabelled(m.GetName(), pid) {
		return 0
	}
	log := logf.FromContext(ctx).WithValues("machine", m.GetName())
	server, ok := r.Provider.ServerID(pid)
	if !ok {
		// No call can mend it, so no retry: the gauge shows it.
		r.recordEdge(m.GetName(), pid, false)
		edgeLabels.WithLabelValues("failed").Inc()
		log.Info("not labelling the edge server: it is not this provider's", "providerID", pid)
		return 0
	}
	wrote, err := r.Provider.LabelServer(ctx, server, EdgeLabel, "true")
	r.recordEdge(m.GetName(), pid, err == nil)
	if err != nil {
		edgeLabels.WithLabelValues("failed").Inc()
		log.Error(err, "labelling the edge server", "server", server)
		if wait, limited := r.rateLimitWait(err); limited {
			return wait
		}
		return labelRetry
	}
	if wrote {
		edgeLabels.WithLabelValues("labelled").Inc()
		log.Info("labelled the server an edge target", "server", server, "label", EdgeLabel+"=true")
	}
	return 0
}

// edgeLabelled is true when the fence labelled machine's server, providerID.
func (r *Reconciler) edgeLabelled(machine, providerID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.edge[machine]
	return ok && e.labelled && e.providerID == providerID
}

func (r *Reconciler) recordEdge(machine, providerID string, labelled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.edge == nil {
		r.edge = map[string]edgeServer{}
	}
	r.edge[machine] = edgeServer{providerID: providerID, labelled: labelled}
	r.edgeGauge()
}

// forgetEdge forgets a Machine that is gone or going.
func (r *Reconciler) forgetEdge(machine string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.edge[machine]; ok {
		delete(r.edge, machine)
		r.edgeGauge()
	}
}

// edgeGauge counts the EdgePool servers whose last label write failed; r.mu
// is held.
func (r *Reconciler) edgeGauge() {
	n := 0
	for _, e := range r.edge {
		if !e.labelled {
			n++
		}
	}
	edgeUnlabelled.Set(float64(n))
}

// unjoinedMachinesOf maps a node event to the covered Machines that name it
// and are not stamped yet.
func (r *Reconciler) unjoinedMachinesOf(ctx context.Context, node *corev1.Node) []reconcile.Request {
	machines, err := r.listMachines(ctx)
	if err != nil {
		logf.FromContext(ctx).Error(err, "list Machines")
		return nil
	}
	var reqs []reconcile.Request
	for _, m := range machinesNaming(machines, node.Name) {
		if !joined(m) {
			reqs = append(reqs, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(m)})
		}
	}
	return reqs
}

func (r *Reconciler) listMachines(ctx context.Context) ([]unstructured.Unstructured, error) {
	list := capi.NewMachineList()
	if err := r.Machines.List(ctx, list, client.InNamespace(r.MachineNamespace),
		client.MatchingLabelsSelector{Selector: r.MachineSelector}); err != nil {
		return nil, fmt.Errorf("list covered Machines: %w", err)
	}
	return list.Items, nil
}

// machinesNaming is the Machines whose node is node.
func machinesNaming(machines []unstructured.Unstructured, node string) []*unstructured.Unstructured {
	var out []*unstructured.Unstructured
	for i := range machines {
		if capi.NodeOf(&machines[i]) == node {
			out = append(out, &machines[i])
		}
	}
	return out
}

// firstLive is the first Machine not being deleted, or nil.
func firstLive(machines []*unstructured.Unstructured) *unstructured.Unstructured {
	for _, m := range machines {
		if m.GetDeletionTimestamp() == nil {
			return m
		}
	}
	return nil
}

func joined(m *unstructured.Unstructured) bool {
	_, ok := m.GetLabels()[JoinedLabel]
	return ok
}

// headcount is the covered nodes the fence sees, by pool, and how many of
// them are unreachable.
type headcount struct {
	covered, unreachable int
	byPool               map[string]int
}

// mayFence holds the fence back when the unreachable nodes are too many, or
// more than half the covered ones: then it is likelier that the control plane
// lost them than that they all failed.
func (c headcount) mayFence(maxUnreachable int) bool {
	return c.unreachable <= maxUnreachable && 2*c.unreachable <= c.covered
}

func (r *Reconciler) census(ctx context.Context, machines []unstructured.Unstructured) (headcount, error) {
	c := headcount{byPool: map[string]int{}}
	for i := range machines {
		name := capi.NodeOf(&machines[i])
		if name == "" {
			continue
		}
		var node corev1.Node
		if err := r.Nodes.Get(ctx, client.ObjectKey{Name: name}, &node); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return headcount{}, err
		}
		if !r.NodeSelector.Matches(labels.Set(node.Labels)) {
			continue
		}
		c.covered++
		c.byPool[machines[i].GetLabels()[poolLabel]]++
		// Ready Unknown, tainted or not: the node lifecycle controller stops
		// tainting once most of a zone is down, which is when the count
		// matters most.
		if capi.ReadyStatus(&node) == corev1.ConditionUnknown {
			c.unreachable++
		}
	}
	return c, nil
}

func (r *Reconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// sighted records the node unreachable with its Lease at leaseVersion and
// returns how much of UnreachableFor is left: all of it on the first sighting
// or after the Lease changed.
func (r *Reconciler) sighted(node, leaseVersion string) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.watches == nil {
		r.watches = map[string]*watch{}
	}
	now := r.now()
	w := r.watches[node]
	if w == nil || w.leaseVersion != leaseVersion {
		w = &watch{deadline: now.Add(r.UnreachableFor), leaseVersion: leaseVersion}
		r.watches[node] = w
		r.gauge()
	}
	return w.deadline.Sub(now)
}

// await marks a sighted node as waiting for its power-off and returns for how
// long it has been.
func (r *Reconciler) await(node string) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	now, w := r.now(), r.watches[node]
	if w.awaiting.IsZero() {
		w.awaiting = now
		r.gauge()
	}
	return now.Sub(w.awaiting)
}

// dueForPowerOff reports, and records, an awaited node's power-off request
// due now: at once, then every 15 s for two minutes, then every minute.
func (r *Reconciler) dueForPowerOff(node string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now, w := r.now(), r.watches[node]
	every := 15 * time.Second
	if now.Sub(w.awaiting) >= 2*time.Minute {
		every = time.Minute
	}
	if !w.requested.IsZero() && now.Sub(w.requested) < every {
		return false
	}
	w.requested = now
	return true
}

// retryAfter paces a pass that failed on node: as long as the provider's rate
// limit asks (up to five minutes), else as an unconfirmed power-off.
func (r *Reconciler) retryAfter(node string, err error) time.Duration {
	if wait, limited := r.rateLimitWait(err); limited {
		return wait
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if w := r.watches[node]; w != nil && !w.awaiting.IsZero() {
		return pace(r.now().Sub(w.awaiting))
	}
	return recheck
}

// rateLimitWait is how long a call the provider refused on its rate limit
// waits: until the limit resets, within recheck and maxRateLimitWait. It is
// false for any other error.
func (r *Reconciler) rateLimitWait(err error) (time.Duration, bool) {
	limited, ok := errors.AsType[*RateLimitedError](err)
	if !ok {
		return 0, false
	}
	return min(max(limited.Reset.Sub(r.now()), recheck), maxRateLimitWait), true
}

// settle forgets a node: it is fenced, reachable or gone.
func (r *Reconciler) settle(node string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.watches[node]; ok {
		delete(r.watches, node)
		r.gauge()
	}
}

// gauge counts the nodes awaiting a power-off; r.mu is held.
func (r *Reconciler) gauge() {
	n := 0
	for _, w := range r.watches {
		if !w.awaiting.IsZero() {
			n++
		}
	}
	awaitingPowerOff.Set(float64(n))
}

// pace is how often an awaited power-off is checked: every 2 s at first, when
// it is most likely to have landed, then every 10 s, and every minute after
// two, so that a server the provider never reports off cannot use up the
// project's API rate limit that CAPH, the CCM and the CSI driver share.
func pace(elapsed time.Duration) time.Duration {
	switch {
	case elapsed < 30*time.Second:
		return recheck
	case elapsed < 2*time.Minute:
		return 10 * time.Second
	}
	return time.Minute
}

// censusLoop refreshes the gauges that show which pools the fence watches,
// and every ten minutes whether the provider takes its credential, so a
// broken token shows before a node fails rather than when it does.
type censusLoop struct{ r *Reconciler }

func (c *censusLoop) Start(ctx context.Context) error {
	log := logf.FromContext(ctx)
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	var checked time.Time
	pools := map[string]bool{}
	for {
		if h, err := c.count(ctx); err != nil {
			log.Error(err, "count the covered nodes")
		} else {
			for pool := range pools {
				if _, still := h.byPool[pool]; !still {
					watchedNodes.DeleteLabelValues(pool)
					delete(pools, pool)
				}
			}
			for pool, n := range h.byPool {
				watchedNodes.WithLabelValues(pool).Set(float64(n))
				pools[pool] = true
			}
			unreachableNodes.Set(float64(h.unreachable))
		}
		if time.Since(checked) >= 10*time.Minute {
			checked = time.Now()
			if err := c.r.Provider.Check(ctx); err != nil {
				providerReachable.Set(0)
				log.Error(err, "the provider refused the fence's credential")
			} else {
				providerReachable.Set(1)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func (c *censusLoop) count(ctx context.Context) (headcount, error) {
	machines, err := c.r.listMachines(ctx)
	if err != nil {
		return headcount{}, err
	}
	return c.r.census(ctx, machines)
}

// unreachable is a node the node lifecycle controller marks unreachable:
// Ready Unknown under its NoExecute taint. A node whose kubelet reports
// NotReady itself is not; its kubelet still stops its pods.
func unreachable(node *corev1.Node) bool {
	return capi.ReadyStatus(node) == corev1.ConditionUnknown && slices.ContainsFunc(node.Spec.Taints, func(t corev1.Taint) bool {
		return t.Key == corev1.TaintNodeUnreachable && t.Effect == corev1.TaintEffectNoExecute
	})
}

func ready(node *corev1.Node) bool { return capi.ReadyStatus(node) == corev1.ConditionTrue }

func outOfService(node *corev1.Node) bool {
	return slices.ContainsFunc(node.Spec.Taints, isOutOfService)
}

func isOutOfService(t corev1.Taint) bool { return t.Key == corev1.TaintNodeOutOfService }
