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

// Package placement answers which nodes the scheduler would let a pod onto, for
// the controllers that act before the scheduler does: the disk holder, the
// disk pre-pull and drain-guard. It reads a node's taints and a pod's node
// selector and required node affinity, never its free room.
package placement

import (
	"slices"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
)

// NodeNameField is the node field a node affinity term names a node by: the
// Node's own name, which a hostname label can differ from.
const NodeNameField = "metadata.name"

// NodeTakes reports a node that admits a new pod with tolerations: not
// cordoned or being deleted, and no NoSchedule or NoExecute taint the pod
// does not tolerate (not-ready, the cluster-autoscaler's
// ToBeDeletedByClusterAutoscaler, a pool the pod is not for).
func NodeTakes(node *corev1.Node, tolerations []corev1.Toleration) bool {
	if node.Spec.Unschedulable || !node.DeletionTimestamp.IsZero() {
		return false
	}
	for i := range node.Spec.Taints {
		taint := &node.Spec.Taints[i]
		if taint.Effect == corev1.TaintEffectPreferNoSchedule {
			continue
		}
		if !slices.ContainsFunc(tolerations, func(t corev1.Toleration) bool { return t.ToleratesTaint(logr.Discard(), taint, false) }) {
			return false
		}
	}
	return true
}

// NodeMatches reports a node that satisfies spec's node selector and
// required node affinity: the serving pool a tier names (PlaceOnServingPool).
func NodeMatches(node *corev1.Node, spec *corev1.PodSpec) bool {
	for key, value := range spec.NodeSelector {
		if got, ok := node.Labels[key]; !ok || got != value {
			return false
		}
	}
	if spec.Affinity == nil || spec.Affinity.NodeAffinity == nil || spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return true
	}
	return slices.ContainsFunc(spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms,
		func(term corev1.NodeSelectorTerm) bool { return nodeMatchesTerm(node, term) })
}

// nodeMatchesTerm is one ORed node selector term, as the scheduler reads it:
// every requirement holds, and an empty term matches no node.
func nodeMatchesTerm(node *corev1.Node, term corev1.NodeSelectorTerm) bool {
	if len(term.MatchExpressions) == 0 && len(term.MatchFields) == 0 {
		return false
	}
	for _, req := range term.MatchExpressions {
		value, ok := node.Labels[req.Key]
		if !requirementHolds(req, value, ok) {
			return false
		}
	}
	for _, req := range term.MatchFields {
		if req.Key != NodeNameField || !requirementHolds(req, node.Name, true) {
			return false
		}
	}
	return true
}

// requirementHolds is one node selector requirement on a value that is
// present or not. Gt and Lt, which no bex template uses, hold for no node.
func requirementHolds(req corev1.NodeSelectorRequirement, value string, present bool) bool {
	switch req.Operator {
	case corev1.NodeSelectorOpIn:
		return present && slices.Contains(req.Values, value)
	case corev1.NodeSelectorOpNotIn:
		return !present || !slices.Contains(req.Values, value)
	case corev1.NodeSelectorOpExists:
		return present
	case corev1.NodeSelectorOpDoesNotExist:
		return !present
	}
	return false
}
