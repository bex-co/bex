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

// Package capi reads the Cluster API Machines and the Nodes they run, for the
// platform identities that act on node lifecycles (drain-guard, node-fence).
// Machines are read unstructured: the operator does not import CAPI's types.
package capi

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// MachineGVK is the CAPI Machine. v1beta2 is the storage version from CAPI
// v1.11; status.nodeRef.name reads the same in v1beta1.
var MachineGVK = schema.GroupVersionKind{Group: "cluster.x-k8s.io", Version: "v1beta2", Kind: "Machine"}

// NewMachine is an empty Machine to read into.
func NewMachine() *unstructured.Unstructured {
	m := &unstructured.Unstructured{}
	m.SetGroupVersionKind(MachineGVK)
	return m
}

// NewMachineList is an empty Machine list to list into.
func NewMachineList() *unstructured.UnstructuredList {
	l := &unstructured.UnstructuredList{}
	l.SetGroupVersionKind(MachineGVK.GroupVersion().WithKind("MachineList"))
	return l
}

// NodeOf is the node a Machine runs, or "" before it has one.
func NodeOf(m *unstructured.Unstructured) string {
	name, _, _ := unstructured.NestedString(m.Object, "status", "nodeRef", "name")
	return name
}

// ReadyStatus is the node's Ready condition status, "" when it has none.
func ReadyStatus(node *corev1.Node) corev1.ConditionStatus {
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status
		}
	}
	return ""
}
