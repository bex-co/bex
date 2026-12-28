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
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func databaseStorageFixture(t *testing.T, db *appv1alpha1.Database, clusterGB int32) *DatabaseReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, gvk := range []schema.GroupVersionKind{
		cnpgClusterGVK, cnpgScheduledBackupGVK, cnpgBackupGVK, cnpgPoolerGVK,
	} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
	}
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
		"metadata": map[string]any{"name": db.Name, "namespace": db.Namespace},
		"spec":     map[string]any{"storage": map[string]any{"size": storageGi(clusterGB)}},
	}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, cluster).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	return &DatabaseReconciler{Client: cl, Scheme: scheme}
}

func storageGi(gb int32) string { return fmt.Sprintf("%dGi", gb) }

func TestDatabaseStorageIsMonotonicAcrossPlanChanges(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "grow-only-db", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free"},
		Status: appv1alpha1.DatabaseStatus{
			AllocatedStorageGB: 5, ObservedStorageGB: 0,
		},
	}
	r := databaseStorageFixture(t, db, 5)
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(context.Background(), req.NamespacedName, got); err != nil {
		t.Fatal(err)
	}
	if size, _, _ := unstructured.NestedString(got.Object, "spec", "storage", "size"); size != "5Gi" {
		t.Fatalf("plan downgrade projected %q, want retained 5Gi", size)
	}

	current := &appv1alpha1.Database{}
	if err := r.Get(context.Background(), req.NamespacedName, current); err != nil {
		t.Fatal(err)
	}
	current.Spec.StorageGB = 10
	if err := r.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(context.Background(), req.NamespacedName, got); err != nil {
		t.Fatal(err)
	}
	if size, _, _ := unstructured.NestedString(got.Object, "spec", "storage", "size"); size != "10Gi" {
		t.Fatalf("explicit grow projected %q, want 10Gi", size)
	}
}

// Storage is billed by its size and never shrinks, so only its owner's own
// increase, or disk autoscaling, may grow it (w3-routine/298). Every shape a
// database already has on the cluster keeps its Cluster, claim, bound, spec and
// recorded size through a reconcile, which is what a deploy of the operator
// runs, and through a move to every plan; then the owner's increase grows it.
func TestOnlyAnIncreaseResizesADatabase(t *testing.T) {
	for _, tc := range []struct {
		name, plan                string
		spec, observed, allocated int32
		sizeGB                    int32
	}{
		{"created with no size at 1 GB", "basic-256mb", 0, 0, 1, 1},
		{"created with no size at 5 GB", "basic-1gb", 0, 0, 5, 5},
		{"created with no size at 10 GB", "1c-2g", 0, 0, 10, 10},
		{"Free", "free", 0, 0, 1, 1},
		{"created at 1 GB", "basic-256mb", 1, 1, 1, 1},
		{"created at 5 GB", "basic-1gb", 5, 5, 5, 5},
		{"asked for 1 GB and raised to the plan's 10", "1c-2g", 1, 1, 10, 10},
		{"raised to 10 GB, then moved to a small plan", "basic-256mb", 1, 1, 10, 10},
		{"autoscaled", "basic-1gb", 20, 20, 20, 20},
		{"no size recorded yet beside its Cluster", "basic-256mb", 0, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-kept", Namespace: "default", Finalizers: []string{dbFinalizer}},
				Spec:       appv1alpha1.DatabaseSpec{Plan: tc.plan, StorageGB: tc.spec},
				Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: tc.allocated, ObservedStorageGB: tc.observed},
			}
			r := databaseStorageFixture(t, db, tc.sizeGB)
			r.SecretClient = r.Client
			r.StorageClass, r.PostgresStorageClass = testLUKSClass, testBoundedClass
			pvc := boundClaim(sizedClaim(cnpgClaim(db.Name, "1", testBoundedClass), tc.sizeGB))
			pvc.Namespace = db.Namespace
			for _, obj := range []client.Object{expandable(boundedStorageClass()), pvc} {
				if err := r.Create(ctx, obj); err != nil {
					t.Fatal(err)
				}
			}
			if err := ensureDatastoreVolumeKey(ctx, r.Client, pvc, tc.sizeGB); err != nil {
				t.Fatal(err)
			}
			key := client.ObjectKeyFromObject(db)
			reconcileTo := func(step string, wantSpec, wantGB int32) {
				t.Helper()
				live := reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: key})
				if live.Spec.StorageGB != wantSpec || live.Status.AllocatedStorageGB != wantGB || live.Status.Phase == appv1alpha1.DBPhaseFailed {
					t.Errorf("%s: spec %d GB, recorded %d GB, phase %s; want %d and %d", step, live.Spec.StorageGB, live.Status.AllocatedStorageGB, live.Status.Phase, wantSpec, wantGB)
				}
				cluster := &unstructured.Unstructured{}
				cluster.SetGroupVersionKind(cnpgClusterGVK)
				if err := r.Get(ctx, key, cluster); err != nil {
					t.Fatal(err)
				}
				if got := cnpgStorageGB(cluster); got != wantGB {
					t.Errorf("%s: the Cluster asks for %d GB, want %d", step, got, wantGB)
				}
				// The storage meter reads the claim's request.
				if got := claimRequest(t, r.Client, pvc); got != storageGi(wantGB) {
					t.Errorf("%s: the claim asks for %s, want %d GB", step, got, wantGB)
				}
				secret := &corev1.Secret{}
				if err := r.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: volumeLUKSSecretName(pvc.Name)}, secret); err != nil {
					t.Fatal(err)
				}
				if got := boundBytes(t, secret); got != int64(wantGB)<<30 {
					t.Errorf("%s: the filesystem's bound is %d bytes, want %d GB", step, got, wantGB)
				}
			}
			update := func(mutate func(*appv1alpha1.Database)) {
				t.Helper()
				live := &appv1alpha1.Database{}
				if err := r.Get(ctx, key, live); err != nil {
					t.Fatal(err)
				}
				mutate(live)
				if err := r.Update(ctx, live); err != nil {
					t.Fatal(err)
				}
			}

			reconcileTo("a reconcile", tc.spec, tc.sizeGB)
			for _, plan := range tiers.Postgres.IDs() {
				update(func(d *appv1alpha1.Database) { d.Spec.Plan = plan })
				reconcileTo("moved to "+plan, tc.spec, tc.sizeGB)
			}
			update(func(d *appv1alpha1.Database) { d.Spec.StorageGB = 25 })
			reconcileTo("increased by its owner", 25, 25)
		})
	}
}

// A new database runs the size its create named on any plan, as Render sells
// it ("1 GB or any multiple of 5 GB"), and the plan's when it named none.
func TestANewDatabaseRunsTheSizeItsCreateNamed(t *testing.T) {
	for _, id := range tiers.Postgres.IDs() {
		for _, named := range []int32{0, 1} {
			want := named
			if named == 0 {
				want = tiers.Postgres.Resolve(id).StorageGB
			}
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-new", Namespace: "default", Finalizers: []string{dbFinalizer}},
				Spec:       appv1alpha1.DatabaseSpec{Plan: id, StorageGB: named},
			}
			r := databaseStorageFixture(t, db, 1)
			cluster := &unstructured.Unstructured{}
			cluster.SetGroupVersionKind(cnpgClusterGVK)
			cluster.SetName(db.Name)
			cluster.SetNamespace(db.Namespace)
			if err := r.Delete(context.Background(), cluster); err != nil {
				t.Fatal(err)
			}
			live := reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)})
			if err := r.Get(context.Background(), client.ObjectKeyFromObject(db), cluster); err != nil {
				t.Fatal(err)
			}
			if got := cnpgStorageGB(cluster); got != want || live.Status.AllocatedStorageGB != want {
				t.Errorf("%s created with diskSizeGB %d: Cluster %d GB, recorded %d GB, want %d", id, named, got, live.Status.AllocatedStorageGB, want)
			}
		}
	}
}

// Disk autoscaling grows a database from its own size: 1 GB on a larger plan
// goes to 5 GB, Render's next step, not to 15 from the plan's 10.
func TestDiskAutoscalingGrowsFromTheDatabasesOwnSize(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-small", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "1c-2g", DiskAutoscaling: true},
		Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: 1},
	}
	r := databaseStorageFixture(t, db, 1)
	r.Recorder = record.NewFakeRecorder(10)
	r.DiskUsageReader = func(context.Context, string, string) (DatabaseDiskUsage, error) {
		return DatabaseDiskUsage{PVC: "dpg-small-1", UsedBytes: 95, CapacityBytes: 100}, nil
	}
	if _, err := r.applyDiskUsage(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(context.Background(), client.ObjectKeyFromObject(db), db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.StorageGB != 5 {
		t.Errorf("a full 1 GB database on 1c-2g grew to %d GB, want 5", db.Spec.StorageGB)
	}
}

func TestDatabaseStorageShrinkIsRejectedBeforeCNPGMutation(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "no-shrink-db", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free", StorageGB: 5},
		Status: appv1alpha1.DatabaseStatus{
			AllocatedStorageGB: 10, ObservedStorageGB: 10,
		},
	}
	r := databaseStorageFixture(t, db, 10)
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(context.Background(), req.NamespacedName, got); err != nil {
		t.Fatal(err)
	}
	if size, _, _ := unstructured.NestedString(got.Object, "spec", "storage", "size"); size != "10Gi" {
		t.Fatalf("rejected shrink mutated CNPG storage to %q", size)
	}
	current := &appv1alpha1.Database{}
	if err := r.Get(context.Background(), req.NamespacedName, current); err != nil {
		t.Fatal(err)
	}
	condition := metaReadyCondition(current.Status.Conditions)
	if current.Status.Phase != appv1alpha1.DBPhaseFailed || condition == nil || condition.Reason != appv1alpha1.ReasonStorageShrinkRejected {
		t.Fatalf("shrink status = phase %q condition %+v", current.Status.Phase, condition)
	}
}
