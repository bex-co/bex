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
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cnpgDefaultMonitoringQueries is the entry CNPG's admission webhook puts at
// the head of a Cluster's spec.monitoring.customQueriesConfigMap unless
// default queries are disabled, as every production Cluster carries it.
var cnpgDefaultMonitoringQueries = map[string]any{"name": "cnpg-default-monitoring", "key": postgresMonitoringKey}

// admitCNPGCluster applies that webhook default to a Cluster on its way to
// the API server, on create and on every update.
func admitCNPGCluster(obj client.Object) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok || u.GroupVersionKind() != cnpgClusterGVK {
		return
	}
	if disabled, _, _ := unstructured.NestedBool(u.Object, "spec", "monitoring", "disableDefaultQueries"); disabled {
		return
	}
	queries, _, _ := unstructured.NestedSlice(u.Object, "spec", "monitoring", "customQueriesConfigMap")
	for _, entry := range queries {
		if entry.(map[string]any)["name"] == cnpgDefaultMonitoringQueries["name"] {
			return
		}
	}
	queries = append([]any{cnpgDefaultMonitoringQueries}, queries...)
	if err := unstructured.SetNestedSlice(u.Object, queries, "spec", "monitoring", "customQueriesConfigMap"); err != nil {
		panic(err)
	}
}

// w3-routine/236: the operator projected spec.monitoring.customQueriesConfigMap
// as its own entry alone, so every pass found CNPG's default entry in the way
// and updated the Cluster, which the webhook then put back. The write changed
// nothing, but while CNPG bootstraps a new Cluster it rewrites the Cluster's
// status several times a second, each write a pass of this reconciler, and
// production logged about 120 lost write races (409) per new Free Postgres in
// its first 90 s. An unchanged Database now leaves its Cluster alone through
// CNPG's bootstrap phases.
func TestAnUnchangedDatabaseWritesNoClusterWhileCNPGBootstrapsIt(t *testing.T) {
	ctx := context.Background()
	withBexOperands(t, map[string]string{})
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-bootstrap", Namespace: "default", UID: "uid-dpg-bootstrap", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Name: "bootstrap", Plan: "free", Version: "18"},
	}
	clusterUpdates := 0
	r, cl, req := newDatabaseReconciler(t, db, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			admitCNPGCluster(obj)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if u, ok := obj.(*unstructured.Unstructured); ok && u.GroupVersionKind() == cnpgClusterGVK {
				clusterUpdates++
			}
			admitCNPGCluster(obj)
			return c.Update(ctx, obj, opts...)
		},
	})
	reconcileDB(t, r, cl, req)
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	queries, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
	if len(queries) != 2 || !reflect.DeepEqual(queries[0], cnpgDefaultMonitoringQueries) || queries[1].(map[string]any)["name"] != db.Name+"-monitoring" {
		t.Fatalf("created Cluster's customQueriesConfigMap = %v, want CNPG's default then %s-monitoring", queries, db.Name)
	}

	// CNPG's status while it runs initdb, then while the new instance starts,
	// then once it is healthy (the bootstrap production saw, 2026-12-11).
	for _, frame := range []struct {
		phase string
		ready int64
	}{
		{"Setting up primary", 0},
		{"Waiting for the instances to become active", 0},
		{"Cluster in healthy state", 1},
	} {
		setClusterStatus(t, cl, req, frame.phase, frame.ready, 18)
		if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
			t.Fatal(err)
		}
		observed := cluster.GetResourceVersion()
		for pass := 1; pass <= 2; pass++ {
			clusterUpdates = 0
			reconcileDB(t, r, cl, req)
			if clusterUpdates != 0 {
				t.Errorf("%q, pass %d: %d Cluster update(s), want none: the Database did not change", frame.phase, pass, clusterUpdates)
			}
			if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
				t.Fatal(err)
			}
			if cluster.GetResourceVersion() != observed {
				t.Errorf("%q, pass %d: Cluster resourceVersion %s, want %s", frame.phase, pass, cluster.GetResourceVersion(), observed)
			}
		}
	}

	// A real change still writes the Cluster, once, and CNPG's default entry
	// survives it.
	var current appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &current); err != nil {
		t.Fatal(err)
	}
	current.Spec.Plan = "basic-1gb"
	if err := cl.Update(ctx, &current); err != nil {
		t.Fatal(err)
	}
	clusterUpdates = 0
	reconcileDB(t, r, cl, req)
	if clusterUpdates != 1 {
		t.Fatalf("plan change: %d Cluster update(s), want 1", clusterUpdates)
	}
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	queries, _, _ = unstructured.NestedSlice(cluster.Object, "spec", "monitoring", "customQueriesConfigMap")
	if len(queries) != 2 || !reflect.DeepEqual(queries[0], cnpgDefaultMonitoringQueries) {
		t.Errorf("after the plan change customQueriesConfigMap = %v, want CNPG's default kept first", queries)
	}
	clusterUpdates = 0
	reconcileDB(t, r, cl, req)
	if clusterUpdates != 0 {
		t.Errorf("the pass after the plan change: %d Cluster update(s), want none", clusterUpdates)
	}
}
