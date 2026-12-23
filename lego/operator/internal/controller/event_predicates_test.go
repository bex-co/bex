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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

// bootstrappingCluster is a primary Cluster as CNPG writes it while its new
// instance starts (production, 2026-12-23).
func bootstrappingCluster() *unstructured.Unstructured {
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"instances": int64(1), "imageName": "operand:18"},
		"status": map[string]any{
			"phase":          "Waiting for the instances to become active",
			"phaseReason":    "Some instances are not yet active. Please wait.",
			"readyInstances": int64(0),
			"instanceNames":  []any{"dpg-new-1"},
			"conditions":     []any{map[string]any{"type": "Ready", "status": "False", "reason": "ClusterIsNotReady"}},
		},
	}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName("dpg-new")
	cluster.SetNamespace("tea-a")
	cluster.SetResourceVersion("100")
	cluster.SetGeneration(1)
	cluster.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "manager", Operation: metav1.ManagedFieldsOperationUpdate, Subresource: "status"}})
	return cluster
}

// w22/124: CNPG flips a starting instance's status.phaseReason between its
// message and "" several times a second, 1,267 of a new Database's 1,342
// Cluster updates on production, and each started a Database pass. No pass
// reads phaseReason, so those updates start none, nor does a write that
// changed nothing. Every update a pass can act on still starts one.
func TestOnlyAClusterUpdateAPassCanActOnStartsAPass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*unstructured.Unstructured)
		want   bool
	}{
		{"a resync", func(c *unstructured.Unstructured) { c.SetResourceVersion("100") }, false},
		{"phaseReason cleared", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["phaseReason"] = ""
		}, false},
		{"phaseReason dropped", func(c *unstructured.Unstructured) {
			delete(c.Object["status"].(map[string]any), "phaseReason")
		}, false},
		{"a write that changed nothing", func(c *unstructured.Unstructured) {
			c.SetManagedFields(append(c.GetManagedFields(), metav1.ManagedFieldsEntry{Manager: "manager", Operation: metav1.ManagedFieldsOperationUpdate}))
		}, false},
		{"the instance ready", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["readyInstances"] = int64(1)
		}, true},
		{"the phase", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["phase"] = "Cluster in healthy state"
		}, true},
		{"the phase and its reason", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["phase"] = "Cluster in healthy state"
			c.Object["status"].(map[string]any)["phaseReason"] = ""
		}, true},
		{"a condition", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["conditions"] = []any{map[string]any{"type": "Ready", "status": "True", "reason": "ClusterIsReady"}}
		}, true},
		{"a status field the pass reads, added", func(c *unstructured.Unstructured) {
			c.Object["status"].(map[string]any)["currentPrimary"] = "dpg-new-1"
		}, true},
		{"the spec", func(c *unstructured.Unstructured) {
			c.Object["spec"].(map[string]any)["imageName"] = "operand:18.1"
			c.SetGeneration(2)
		}, true},
		{"an annotation", func(c *unstructured.Unstructured) {
			c.SetAnnotations(map[string]string{hibernationAnnotation: "on"})
		}, true},
		{"deletion", func(c *unstructured.Unstructured) {
			now := metav1.Now()
			c.SetDeletionTimestamp(&now)
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := bootstrappingCluster()
			after := bootstrappingCluster()
			after.SetResourceVersion("101")
			tc.change(after)
			if got := (cnpgClusterChangedPredicate{}).Update(event.UpdateEvent{ObjectOld: before, ObjectNew: after}); got != tc.want {
				t.Errorf("Update = %v, want %v", got, tc.want)
			}
			if before.Object["status"].(map[string]any)["phaseReason"] != "Some instances are not yet active. Please wait." || len(before.GetManagedFields()) != 1 {
				t.Error("comparing changed the old object")
			}
		})
	}
	p := cnpgClusterChangedPredicate{}
	if !p.Create(event.CreateEvent{Object: bootstrappingCluster()}) || !p.Delete(event.DeleteEvent{Object: bootstrappingCluster()}) {
		t.Error("a Cluster's create or delete starts no pass")
	}
}
