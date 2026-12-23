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
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cnpgDefaultMonitoringQueries is the entry CNPG's admission webhook puts at
// the head of a Cluster's spec.monitoring.customQueriesConfigMap unless
// default queries are disabled, as every production Cluster carries it.
var cnpgDefaultMonitoringQueries = map[string]any{"name": "cnpg-default-monitoring", "key": postgresMonitoringKey}

// admitCNPGCluster applies the webhook's defaults to a Cluster on its way to
// the API server, on create and on every update: that monitoring entry, and
// archive_mode by the Cluster's role, which the webhook sets whatever the
// write asked for (on for a primary, always for a replica cluster, as every
// production Cluster carries it).
func admitCNPGCluster(obj client.Object) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok || u.GroupVersionKind() != cnpgClusterGVK {
		return
	}
	archiveMode := "on"
	if replica, _, _ := unstructured.NestedBool(u.Object, "spec", "replica", "enabled"); replica {
		archiveMode = "always"
	}
	if err := unstructured.SetNestedField(u.Object, archiveMode, "spec", "postgresql", "parameters", paramArchiveMode); err != nil {
		panic(err)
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

// w22/124: a read replica copied archive_mode on from its primary's live
// spec, where CNPG's webhook had put it, and the webhook puts always in a
// replica cluster's spec whatever a write asks for. So every pass updated
// each replica Cluster for the webhook to undo, and while CNPG bootstrapped
// one, rewriting its status several times a second, production logged about
// 250 lost write races (409) for a new Database with two read replicas. An
// unchanged Database now leaves its replica Clusters alone through their
// bootstrap.
func TestAnUnchangedDatabaseWritesNoReadReplicaClusterWhileCNPGBootstrapsIt(t *testing.T) {
	ctx := context.Background()
	withBexOperands(t, map[string]string{})
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-replicas", Namespace: "default", UID: "uid-dpg-replicas", Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{Name: "replicas", Plan: "basic-1gb", Version: "18", StorageGB: 10,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reports"}, {Name: "reports-2"}}},
	}
	replicaUpdates := map[string]int{}
	r, cl, req := newDatabaseReconciler(t, db, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			admitCNPGCluster(obj)
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if u, ok := obj.(*unstructured.Unstructured); ok && u.GroupVersionKind() == cnpgClusterGVK && u.GetName() != db.Name {
				replicaUpdates[u.GetName()]++
			}
			admitCNPGCluster(obj)
			return c.Update(ctx, obj, opts...)
		},
	})
	reconcileDB(t, r, cl, req)
	// The replicas are cloned once the primary serves.
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 18)
	reconcileDB(t, r, cl, req)

	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	for _, replica := range db.Spec.ReadReplicas {
		key := reconcile.Request{NamespacedName: types.NamespacedName{Namespace: db.Namespace, Name: appv1alpha1.ReadReplicaClusterName(db.Name, replica.IDKey())}}
		if err := cl.Get(ctx, key.NamespacedName, cluster); err != nil {
			t.Fatalf("replica %s: %v", replica.Name, err)
		}
		if mode, _, _ := unstructured.NestedString(cluster.Object, "spec", "postgresql", "parameters", paramArchiveMode); mode != "always" {
			t.Fatalf("replica %s's archive_mode = %q, want the webhook's always", replica.Name, mode)
		}
		// CNPG's status while pg_basebackup clones the replica, while its
		// instance starts, and once it streams.
		for _, frame := range []struct {
			phase string
			ready int64
		}{
			{"Setting up primary", 0},
			{"Waiting for the instances to become active", 0},
			{"Cluster in healthy state", 1},
		} {
			setClusterStatus(t, cl, key, frame.phase, frame.ready, 18)
			if err := cl.Get(ctx, key.NamespacedName, cluster); err != nil {
				t.Fatal(err)
			}
			observed := cluster.GetResourceVersion()
			for pass := 1; pass <= 2; pass++ {
				clear(replicaUpdates)
				reconcileDB(t, r, cl, req)
				if len(replicaUpdates) != 0 {
					t.Errorf("replica %s %q, pass %d: replica Cluster updates %v, want none: the Database did not change", replica.Name, frame.phase, pass, replicaUpdates)
				}
				if err := cl.Get(ctx, key.NamespacedName, cluster); err != nil {
					t.Fatal(err)
				}
				if cluster.GetResourceVersion() != observed {
					t.Errorf("replica %s %q, pass %d: Cluster resourceVersion %s, want %s", replica.Name, frame.phase, pass, cluster.GetResourceVersion(), observed)
				}
			}
		}
	}

	// A real change still reaches each replica, once, and the webhook's
	// archive_mode stays.
	var current appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &current); err != nil {
		t.Fatal(err)
	}
	current.Spec.Plan = "1c-2g"
	if err := cl.Update(ctx, &current); err != nil {
		t.Fatal(err)
	}
	clear(replicaUpdates)
	reconcileDB(t, r, cl, req)
	for _, replica := range db.Spec.ReadReplicas {
		name := appv1alpha1.ReadReplicaClusterName(db.Name, replica.IDKey())
		if replicaUpdates[name] != 1 {
			t.Errorf("plan change: replica %s took %d update(s), want 1", replica.Name, replicaUpdates[name])
		}
		if err := cl.Get(ctx, types.NamespacedName{Namespace: db.Namespace, Name: name}, cluster); err != nil {
			t.Fatal(err)
		}
		if mode, _, _ := unstructured.NestedString(cluster.Object, "spec", "postgresql", "parameters", paramArchiveMode); mode != "always" {
			t.Errorf("replica %s's archive_mode after the plan change = %q, want always", replica.Name, mode)
		}
	}
	clear(replicaUpdates)
	reconcileDB(t, r, cl, req)
	if len(replicaUpdates) != 0 {
		t.Errorf("the pass after the plan change: replica Cluster updates %v, want none", replicaUpdates)
	}
}
