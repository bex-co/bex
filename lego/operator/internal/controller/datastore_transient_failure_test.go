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
	"context"
	"errors"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refusalCase is one answer the API server gives the operator's write.
type refusalCase struct {
	name    string
	refusal func(schema.GroupResource, string) error
	// verdict: the datastore records a failure. Otherwise the error is only
	// returned, and controller-runtime requeues the pass.
	verdict bool
}

func writeRefusals() []refusalCase {
	return []refusalCase{
		{name: "lost write race", refusal: func(gr schema.GroupResource, name string) error {
			return apierrors.NewConflict(gr, name, errors.New("the object has been modified; please apply your changes to the latest version and try again"))
		}},
		{name: "server timeout", refusal: func(gr schema.GroupResource, _ string) error { return apierrors.NewServerTimeout(gr, "update", 1) }},
		{name: "too many requests", refusal: func(schema.GroupResource, string) error { return apierrors.NewTooManyRequests("busy", 1) }},
		{name: "service unavailable", refusal: func(schema.GroupResource, string) error { return apierrors.NewServiceUnavailable("unavailable") }},
		{name: "forbidden", verdict: true, refusal: func(gr schema.GroupResource, name string) error {
			return apierrors.NewForbidden(gr, name, errors.New("denied"))
		}},
	}
}

// refuseOnce answers the first armed write matching match with the refusal,
// counting the writes it refused.
type refuseOnce struct {
	armed   error
	refused int
}

func (o *refuseOnce) update(match func(client.Object) bool) interceptor.Funcs {
	return interceptor.Funcs{Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
		if o.armed != nil && match(obj) {
			err := o.armed
			o.armed, o.refused = nil, o.refused+1
			return err
		}
		return c.Update(ctx, obj, opts...)
	}}
}

// w3-routine/233: while CNPG bootstraps a new Cluster it writes the Cluster
// constantly, so the operator's update of it lost the optimistic-concurrency
// race (409) on pass after pass, and dbFail recorded each loss as Failed /
// ClusterFailed: every new Postgres read "unavailable — The database cluster
// rejected its configuration" for about 40 s of its creation, then Available
// on its own. A transient API error now only requeues the pass, and the
// database keeps its phase: a new one stays creating, a served one available.
// A refusal (Forbidden) still records the failure.
func TestATransientClusterWriteErrorIsNoDatabaseFailure(t *testing.T) {
	clusters := schema.GroupResource{Group: cnpgClusterGVK.Group, Resource: "clusters"}
	for _, served := range []bool{false, true} {
		for _, tc := range writeRefusals() {
			name := tc.name + "/creating"
			if served {
				name = tc.name + "/served"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				db := &appv1alpha1.Database{
					ObjectMeta: metav1.ObjectMeta{Name: "dpg-race", Namespace: "default", UID: "uid-dpg-race", Finalizers: []string{dbFinalizer}},
					Spec:       appv1alpha1.DatabaseSpec{Name: "orders"},
				}
				refuse := &refuseOnce{}
				r, cl, req := newDatabaseReconciler(t, db, refuse.update(func(obj client.Object) bool {
					u, ok := obj.(*unstructured.Unstructured)
					return ok && u.GroupVersionKind() == cnpgClusterGVK
				}))
				before := reconcileDB(t, r, cl, req)
				if before.Status.Phase != appv1alpha1.DBPhaseProvisioning {
					t.Fatalf("first pass: phase %q, want Provisioning", before.Status.Phase)
				}
				if served {
					setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 0)
					if before = reconcileDB(t, r, cl, req); before.Status.Phase != appv1alpha1.DBPhaseReady || !before.Status.Provisioned {
						t.Fatalf("served: phase %q provisioned %v, want Ready", before.Status.Phase, before.Status.Provisioned)
					}
				}

				// CNPG wrote the Cluster, so this pass updates it, and loses.
				cluster := &unstructured.Unstructured{}
				cluster.SetGroupVersionKind(cnpgClusterGVK)
				if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
					t.Fatal(err)
				}
				if err := unstructured.SetNestedField(cluster.Object, int64(3), "spec", "instances"); err != nil {
					t.Fatal(err)
				}
				if err := cl.Update(ctx, cluster); err != nil {
					t.Fatal(err)
				}
				refuse.armed = tc.refusal(clusters, db.Name)
				_, err := r.Reconcile(ctx, req)
				if refuse.refused != 1 {
					t.Fatalf("the pass made %d refused Cluster writes, want 1", refuse.refused)
				}
				if err == nil {
					t.Fatal("the refused pass returned no error, so nothing requeues it")
				}
				var got appv1alpha1.Database
				if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
					t.Fatal(err)
				}
				if tc.verdict {
					if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonClusterFailed {
						t.Fatalf("refused: phase %q Ready %s, want Failed False/%s", got.Status.Phase, readyReason(got), appv1alpha1.ReasonClusterFailed)
					}
				} else if got.Status.Phase != before.Status.Phase || readyReason(got) != readyReason(before) || got.Status.Provisioned != before.Status.Provisioned {
					t.Fatalf("transient: phase %q Ready %s provisioned %v, want it kept at %q %s %v",
						got.Status.Phase, readyReason(got), got.Status.Provisioned,
						before.Status.Phase, readyReason(before), before.Status.Provisioned)
				}

				setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 0)
				if after := reconcileDB(t, r, cl, req); after.Status.Phase != appv1alpha1.DBPhaseReady || !after.Status.Provisioned {
					t.Fatalf("next pass: phase %q provisioned %v, want Ready", after.Status.Phase, after.Status.Provisioned)
				}
			})
		}
	}
}

// The Key Value sibling of the rule above: kvFail records a refused
// StatefulSet write as Failed / StatefulSetFailed, and a transient one only
// requeues, with a creating store still creating and a serving one available.
func TestATransientStatefulSetWriteErrorIsNoKeyValueFailure(t *testing.T) {
	statefulSets := schema.GroupResource{Group: "apps", Resource: "statefulsets"}
	for _, served := range []bool{false, true} {
		for _, tc := range writeRefusals() {
			name := tc.name + "/creating"
			if served {
				name = tc.name + "/served"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				kv := &appv1alpha1.KeyValue{
					ObjectMeta: metav1.ObjectMeta{Name: "red-race", Namespace: "default", UID: "uid-red-race"},
					Spec:       appv1alpha1.KeyValueSpec{Plan: "starter"},
				}
				refuse := &refuseOnce{}
				cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(kv).
					WithStatusSubresource(&appv1alpha1.KeyValue{}).
					WithInterceptorFuncs(refuse.update(func(obj client.Object) bool {
						_, ok := obj.(*appsv1.StatefulSet)
						return ok
					})).Build()
				r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme()}
				nn := types.NamespacedName{Name: kv.Name, Namespace: kv.Namespace}
				req := reconcile.Request{NamespacedName: nn}
				for range 2 {
					if _, err := r.Reconcile(ctx, req); err != nil {
						t.Fatal(err)
					}
				}
				if err := cl.Get(ctx, nn, kv); err != nil {
					t.Fatal(err)
				}
				if kv.Status.Phase != appv1alpha1.KVPhaseProvisioning {
					t.Fatalf("new store: phase %q, want Provisioning", kv.Status.Phase)
				}
				if served {
					kv.Status.Phase = appv1alpha1.KVPhaseReady
					meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionReady,
						Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: kv.Generation})
					if err := cl.Status().Update(ctx, kv); err != nil {
						t.Fatal(err)
					}
				}
				before := kv.Status.DeepCopy()

				// The StatefulSet controller wrote the StatefulSet, so this
				// pass updates it, and loses.
				sts := &appsv1.StatefulSet{}
				if err := cl.Get(ctx, nn, sts); err != nil {
					t.Fatal(err)
				}
				sts.Spec.Replicas = ptr.To[int32](3)
				if err := cl.Update(ctx, sts); err != nil {
					t.Fatal(err)
				}
				refuse.armed = tc.refusal(statefulSets, kv.Name)
				_, err := r.Reconcile(ctx, req)
				if refuse.refused != 1 {
					t.Fatalf("the pass made %d refused StatefulSet writes, want 1", refuse.refused)
				}
				if err == nil {
					t.Fatal("the refused pass returned no error, so nothing requeues it")
				}
				var got appv1alpha1.KeyValue
				if err := cl.Get(ctx, nn, &got); err != nil {
					t.Fatal(err)
				}
				ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
				if tc.verdict {
					if got.Status.Phase != appv1alpha1.KVPhaseFailed || ready == nil || ready.Reason != appv1alpha1.ReasonStatefulSetFailed {
						t.Fatalf("refused: phase %q Ready %+v, want Failed %s", got.Status.Phase, ready, appv1alpha1.ReasonStatefulSetFailed)
					}
					return
				}
				was := meta.FindStatusCondition(before.Conditions, appv1alpha1.ConditionReady)
				if got.Status.Phase != before.Phase || ready == nil || was == nil || ready.Status != was.Status || ready.Reason != was.Reason {
					t.Fatalf("transient: phase %q Ready %+v, want it kept at %q %+v", got.Status.Phase, ready, before.Phase, was)
				}
			})
		}
	}
}
