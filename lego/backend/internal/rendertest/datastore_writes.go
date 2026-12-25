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

package rendertest

import (
	"context"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

// DatastorePatches makes a fake client count the patches that change a
// Postgres's or Key Value's spec in metadata.generation, as the API server
// does. The status of a datastore compares that with what its operator has
// seen, so on the fake client alone every one reads as seen (w34-routine/638).
func DatastorePatches() interceptor.Funcs {
	return interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if datastoreSpec(obj) == nil {
				return c.Patch(ctx, obj, patch, opts...)
			}
			before := obj.DeepCopyObject().(client.Object)
			if err := c.Get(ctx, client.ObjectKeyFromObject(obj), before); err != nil {
				return err
			}
			if err := c.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			if apiequality.Semantic.DeepEqual(datastoreSpec(before), datastoreSpec(obj)) {
				return nil
			}
			obj.SetGeneration(before.GetGeneration() + 1)
			return c.Update(ctx, obj)
		},
	}
}

// DatastoreServes makes a Postgres or Key Value Ready, its operator having seen
// all of its generations.
func DatastoreServes(obj client.Object) {
	ready := []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue,
		Reason: appv1alpha1.ReasonProvisioned, ObservedGeneration: obj.GetGeneration(),
	}}
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		o.Status.Phase, o.Status.Provisioned, o.Status.Conditions = appv1alpha1.DBPhaseReady, true, ready
	case *appv1alpha1.KeyValue:
		o.Status.Phase, o.Status.Conditions = appv1alpha1.KVPhaseReady, ready
	}
}

func datastoreSpec(obj client.Object) any {
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		return o.Spec
	case *appv1alpha1.KeyValue:
		return o.Spec
	}
	return nil
}
