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
	"maps"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/capi"
	"github.com/bex-co/bex/lego/operator/internal/placement"
)

// Steering (w9/m1194). A roll of a pool replaces its nodes one at a time, so
// for most of it the old nodes outnumber the new ones, and a service moved onto
// an old one goes down (or is handed over) again when that one drains. Cluster
// API marks every node of an outgoing MachineSet with a PreferNoSchedule taint,
// but that is only a score: the headroom placeholder
// (deploy/gitops/base/tenant-headroom.yaml) takes a slot on each new node, and
// the scheduler puts a pod on an old node with room before it preempts the
// placeholder for it.
//
// So while a Machine of the pool is being deleted, its hold and its drain
// alike, drain-guard makes that mark a NoSchedule one. What leaves the node
// then goes to a node that survives the roll, over the placeholder if need be.
// A pod that fits on no surviving node must not wait: once one has been
// unschedulable for strandedAfter, the taint comes off for the rest of that
// drain and Cluster API's preference alone steers.
const (
	// LeavingTaint is drain-guard's NoSchedule taint on the outgoing nodes of
	// a pool while one of them drains.
	LeavingTaint = "drain-guard.bex.co/leaving"

	// OutdatedRevisionTaint is Cluster API's PreferNoSchedule taint on the
	// node of a Machine whose MachineSet is not its MachineDeployment's
	// current one (clusterv1.NodeOutdatedRevisionTaint). Cluster API takes it
	// off when the rollout is rolled back.
	OutdatedRevisionTaint = "node.cluster.x-k8s.io/outdated-revision"

	// machineDeploymentLabel names a Machine's MachineDeployment.
	machineDeploymentLabel = "cluster.x-k8s.io/deployment-name"

	// strandedAfter is how long a pod may stay unschedulable before the
	// leaving nodes take pods again. A pod that preempts the placeholder is
	// bound within a second or two.
	strandedAfter = 10 * time.Second

	// podPhaseField is the pod field selector for a pod's phase.
	podPhaseField = "status.phase"
)

// steer brings LeavingTaint to exactly the nodes that should carry it, and
// reports whether any does. A node carries it while it is of an outgoing
// MachineSet of a guarded pool, a Machine of its MachineDeployment is being
// deleted, a node of that MachineDeployment survives the roll and takes pods,
// and no pod has been stranded by it during this drain.
func (r *Reconciler) steer(ctx context.Context) (bool, error) {
	machines := capi.NewMachineList()
	if err := r.Machines.List(ctx, machines); err != nil {
		return false, fmt.Errorf("list Machines: %w", err)
	}
	var nodes corev1.NodeList
	if err := r.Workload.List(ctx, &nodes); err != nil {
		return false, fmt.Errorf("list nodes: %w", err)
	}
	byName := make(map[string]*corev1.Node, len(nodes.Items))
	for i := range nodes.Items {
		byName[nodes.Items[i].Name] = &nodes.Items[i]
	}

	pools := map[string]*leavingPool{}
	deploymentOf := make(map[string]string, len(machines.Items)) // by node
	// Of every pool, for r.holding remembers the sandbox pool's Machines too.
	deleting := map[types.UID]bool{}
	for i := range machines.Items {
		m := &machines.Items[i]
		if m.GetDeletionTimestamp() != nil {
			deleting[m.GetUID()] = true
		}
		name := m.GetLabels()[machineDeploymentLabel]
		if name == "" || !r.Selector.Matches(labels.Set(m.GetLabels())) {
			continue
		}
		pool := pools[name]
		if pool == nil {
			pool = &leavingPool{}
			pools[name] = pool
		}
		node := byName[capi.NodeOf(m)]
		if node != nil {
			deploymentOf[node.Name] = name
		}
		switch {
		case m.GetDeletionTimestamp() != nil:
			pool.draining = append(pool.draining, m)
		case node != nil && !hasTaint(node, OutdatedRevisionTaint) && !node.Spec.Unschedulable && nodeReady(node):
			pool.survivor = true
		}
	}
	gone := func(uid types.UID, _ bool) bool { return !deleting[uid] }
	maps.DeleteFunc(r.relaxed, gone)
	maps.DeleteFunc(r.holding, gone)

	// Whether a pod is stranded is settled for a pool before any of its nodes
	// changes: a cordoned node strands nobody, and the others may.
	var pending *corev1.PodList // read once, when first needed
	for i := range nodes.Items {
		node := &nodes.Items[i]
		pool := pools[deploymentOf[node.Name]]
		if pool == nil || !pool.steers() || !hasTaint(node, LeavingTaint) || r.isRelaxed(pool.draining) {
			continue
		}
		if pending == nil {
			pending = &corev1.PodList{}
			if err := r.Workload.List(ctx, pending, client.MatchingFields{podPhaseField: string(corev1.PodPending)}); err != nil {
				return true, fmt.Errorf("list pending pods: %w", err)
			}
		}
		if pod := r.stranded(node, pool.draining, pending.Items); pod != "" {
			r.relax(ctx, pool.draining, pod)
		}
	}
	active := false
	for i := range nodes.Items {
		node := &nodes.Items[i]
		pool := pools[deploymentOf[node.Name]]
		leaving := pool != nil && pool.steers() && hasTaint(node, OutdatedRevisionTaint) && !r.isRelaxed(pool.draining)
		if leaving != hasTaint(node, LeavingTaint) {
			if err := r.setLeaving(ctx, node, leaving); err != nil {
				return true, err
			}
		}
		active = active || leaving
	}
	return active, nil
}

// leavingPool is one MachineDeployment as steer reads it.
type leavingPool struct {
	// draining is its Machines being deleted.
	draining []*unstructured.Unstructured
	// survivor reports a node the roll keeps that takes pods.
	survivor bool
}

func (p *leavingPool) steers() bool { return p.survivor && len(p.draining) > 0 }

func (r *Reconciler) isRelaxed(draining []*unstructured.Unstructured) bool {
	return slices.ContainsFunc(draining, func(m *unstructured.Unstructured) bool { return r.relaxed[m.GetUID()] })
}

func (r *Reconciler) relax(ctx context.Context, draining []*unstructured.Unstructured, pod string) {
	if r.relaxed == nil {
		r.relaxed = map[types.UID]bool{}
	}
	for _, m := range draining {
		r.relaxed[m.GetUID()] = true
	}
	steeringRelaxedTotal.Inc()
	logf.FromContext(ctx).Info("no surviving node has room; the leaving nodes take pods again until this drain ends", "pod", pod)
}

// stranded names a pod of pending that has been unschedulable for strandedAfter
// since draining's first deletion and that node would take but for LeavingTaint,
// "" when there is none. The placeholder (a negative priority) may wait, and so
// does a pod already granted a node by preemption.
func (r *Reconciler) stranded(node *corev1.Node, draining []*unstructured.Unstructured, pending []corev1.Pod) string {
	since := draining[0].GetDeletionTimestamp().Time
	for _, m := range draining[1:] {
		if at := m.GetDeletionTimestamp().Time; at.Before(since) {
			since = at
		}
	}
	open := node.DeepCopy()
	open.Spec.Taints = withoutTaint(open.Spec.Taints, LeavingTaint)
	for i := range pending {
		pod := &pending[i]
		if pod.Spec.NodeName != "" || pod.DeletionTimestamp != nil || pod.Status.NominatedNodeName != "" ||
			(pod.Spec.Priority != nil && *pod.Spec.Priority < 0) || pod.CreationTimestamp.Time.Before(since) ||
			!placement.NodeTakes(open, pod.Spec.Tolerations) || !placement.NodeMatches(open, &pod.Spec) {
			continue
		}
		if slices.ContainsFunc(pod.Status.Conditions, func(c corev1.PodCondition) bool {
			return c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == corev1.PodReasonUnschedulable &&
				r.now().Sub(c.LastTransitionTime.Time) >= strandedAfter
		}) {
			return pod.Namespace + "/" + pod.Name
		}
	}
	return ""
}

// setLeaving adds or removes LeavingTaint on node. The patch names the
// resourceVersion it read: Cluster API and the kubelet write a node's taints
// too.
func (r *Reconciler) setLeaving(ctx context.Context, node *corev1.Node, on bool) error {
	before := node.DeepCopy()
	node.Spec.Taints = withoutTaint(node.Spec.Taints, LeavingTaint)
	if on {
		node.Spec.Taints = append(node.Spec.Taints, corev1.Taint{Key: LeavingTaint, Effect: corev1.TaintEffectNoSchedule})
	}
	if err := r.Workload.Patch(ctx, node, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{})); err != nil {
		return client.IgnoreNotFound(fmt.Errorf("mark node %s leaving=%t: %w", node.Name, on, err))
	}
	logf.FromContext(ctx).Info("marked a node of the outgoing MachineSet", "node", node.Name, "leaving", on)
	return nil
}

func hasTaint(node *corev1.Node, key string) bool {
	return slices.ContainsFunc(node.Spec.Taints, func(t corev1.Taint) bool { return t.Key == key })
}

func withoutTaint(taints []corev1.Taint, key string) []corev1.Taint {
	return slices.DeleteFunc(slices.Clone(taints), func(t corev1.Taint) bool { return t.Key == key })
}
