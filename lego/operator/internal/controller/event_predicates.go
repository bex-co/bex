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
	"maps"
	"slices"

	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

// generationDeletionOrFinalizerPredicate filters status and unrelated metadata
// noise while admitting every primary-resource update that can change the
// controller's lifecycle: desired generation, deletion timestamp, or finalizers.
// Deletion and finalizer writes do not advance metadata.generation.
type generationDeletionOrFinalizerPredicate struct {
	predicate.GenerationChangedPredicate
}

func (p generationDeletionOrFinalizerPredicate) Update(e event.UpdateEvent) bool {
	if p.GenerationChangedPredicate.Update(e) {
		return true
	}
	if e.ObjectOld == nil || e.ObjectNew == nil {
		return false
	}
	return !e.ObjectNew.GetDeletionTimestamp().IsZero() ||
		!slices.Equal(e.ObjectOld.GetFinalizers(), e.ObjectNew.GetFinalizers())
}

// cnpgClusterChangedPredicate admits the CloudNativePG Cluster events a
// Database pass can act on: every create and delete, and every update that
// changes more than resourceVersion, managedFields and status.phaseReason,
// which no pass reads. Status updates still pass: CloudNativePG reports
// readiness, failover and upgrade progress through status alone. While a new
// instance starts, CloudNativePG flips phaseReason between "Some instances
// are not yet active. Please wait." and "" several times a second, and each
// flip started a pass: 1,267 of the 1,342 Cluster updates of a new Database
// with two read replicas on production (w22/124).
type cnpgClusterChangedPredicate struct {
	predicate.Funcs
}

func (cnpgClusterChangedPredicate) Update(e event.UpdateEvent) bool {
	before, ok := e.ObjectOld.(*unstructured.Unstructured)
	after, ok2 := e.ObjectNew.(*unstructured.Unstructured)
	if !ok || !ok2 {
		return true
	}
	return !equality.Semantic.DeepEqual(clusterReadView(before), clusterReadView(after))
}

// clusterReadView is a Cluster's object without the fields no Database pass
// reads. It shares the object's values, so it is only for comparing.
func clusterReadView(cluster *unstructured.Unstructured) map[string]any {
	view := maps.Clone(cluster.Object)
	if metadata, ok := view["metadata"].(map[string]any); ok {
		metadata = maps.Clone(metadata)
		delete(metadata, "resourceVersion")
		delete(metadata, "managedFields")
		view["metadata"] = metadata
	}
	if status, ok := view["status"].(map[string]any); ok {
		status = maps.Clone(status)
		delete(status, "phaseReason")
		view["status"] = status
	}
	return view
}
