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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m729: a managed Postgres's filesystem is the storage size it was sold,
// as on Render ("Free Render Postgres databases have a fixed storage capacity
// of 1 GB"; "If your database exceeds its storage limit, it becomes
// unhealthy"), not the 10 GB Hetzner volume under it.

const testBoundedClass = "hcloud-volumes-luks-bounded"

// boundedStorageClass is the class deploy/gitops/base/disk-bounded-storageclass.yaml
// installs, as the operator reads it: only its boundedFilesystem parameter
// tells a bounded class from the whole-volume one.
func boundedStorageClass() *storagev1.StorageClass {
	return &storagev1.StorageClass{
		ObjectMeta:  metav1.ObjectMeta{Name: testBoundedClass},
		Provisioner: "csi.hetzner.cloud",
		Parameters:  map[string]string{"csi.storage.k8s.io/fstype": "ext4", filesystemModeKey: filesystemMode},
	}
}

func wholeVolumeStorageClass() *storagev1.StorageClass {
	return &storagev1.StorageClass{
		ObjectMeta:  metav1.ObjectMeta{Name: testLUKSClass},
		Provisioner: "csi.hetzner.cloud",
		Parameters:  map[string]string{"csi.storage.k8s.io/fstype": "ext4"},
	}
}

func sizedClaim(pvc *corev1.PersistentVolumeClaim, sizeGB int32) *corev1.PersistentVolumeClaim {
	pvc.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(storageGi(sizeGB))}
	return pvc
}

func boundBytes(t *testing.T, secret *corev1.Secret) int64 {
	t.Helper()
	if secret == nil || len(secret.Data[filesystemBytesKey]) == 0 {
		return 0
	}
	if mode := string(secret.Data[filesystemModeKey]); mode != filesystemMode {
		t.Fatalf("bound mode = %q, want %q", mode, filesystemMode)
	}
	value, err := strconv.ParseInt(string(secret.Data[filesystemBytesKey]), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// Every claim CloudNativePG makes for a database on the bounded class (the
// primary, a standby or replacement with a higher serial, a read replica's
// instance) gets its passphrase and its bound in one write, so the CSI node,
// which refuses a bounded volume without its size, never meets the Secret
// half-written. The bound is the claim's admitted request.
func TestVolumeKeyBoundsEveryBoundedPostgresClaim(t *testing.T) {
	primary := sizedClaim(cnpgClaim("dpg-h", "1", testBoundedClass), 1)
	standby := sizedClaim(cnpgClaim("dpg-h", "2", testBoundedClass), 1)
	grown := sizedClaim(cnpgClaim("dpg-i", "3", testBoundedClass), 10)
	replica := sizedClaim(cnpgClaim(appv1alpha1.ReadReplicaClusterName("dpg-i", "r1"), "1", testBoundedClass), 10)
	incomplete := 0
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).
		WithObjects(boundedStorageClass(), primary, standby, grown, replica).
		WithInterceptorFuncs(interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if s, ok := obj.(*corev1.Secret); ok && len(s.Data[filesystemBytesKey]) == 0 {
				incomplete++
			}
			return c.Create(ctx, obj, opts...)
		}}).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass, PostgresStorageClass: testBoundedClass}
	for _, tc := range []struct {
		pvc  *corev1.PersistentVolumeClaim
		want int64
	}{{primary, 1 << 30}, {standby, 1 << 30}, {grown, 10 << 30}, {replica, 10 << 30}} {
		if err := reconcileVolumeKey(t, r, tc.pvc); err != nil {
			t.Fatalf("%s: %v", tc.pvc.Name, err)
		}
		secret, ok := volumeKeySecret(t, real, tc.pvc.Name)
		if !ok || secret.StringData[luksPassphraseKey] == "" {
			t.Fatalf("%s has no passphrase", tc.pvc.Name)
		}
		if got := boundBytes(t, secret); got != tc.want {
			t.Fatalf("%s bound = %d bytes, want %d", tc.pvc.Name, got, tc.want)
		}
	}
	if incomplete != 0 {
		t.Fatalf("%d Secrets were created without their bound", incomplete)
	}
}

// A grow CNPG applied to the claim raises the bound; a stale pass that reads
// a smaller request never lowers it, and a Secret minted before the bound
// existed gains it without losing its passphrase.
func TestVolumeKeyRaisesAndNeverLowersTheBound(t *testing.T) {
	pvc := sizedClaim(cnpgClaim("dpg-j", "1", testBoundedClass), 5)
	early := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: volumeLUKSSecretName(pvc.Name), Namespace: volumeKeyNS},
		StringData: map[string]string{luksPassphraseKey: "kept"},
	}
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(boundedStorageClass(), pvc, early).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, PostgresStorageClass: testBoundedClass}
	ctx := context.Background()
	check := func(want int64) {
		t.Helper()
		if err := reconcileVolumeKey(t, r, pvc); err != nil {
			t.Fatal(err)
		}
		secret, _ := volumeKeySecret(t, real, pvc.Name)
		if got := boundBytes(t, secret); got != want {
			t.Fatalf("bound = %d, want %d", got, want)
		}
		if secret.StringData[luksPassphraseKey] != "kept" {
			t.Fatal("raising the bound replaced the passphrase")
		}
	}
	check(5 << 30)

	pvc.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("10Gi")
	if err := real.Update(ctx, pvc); err != nil {
		t.Fatal(err)
	}
	check(10 << 30)

	before, _ := volumeKeySecret(t, real, pvc.Name)
	pvc.Spec.Resources.Requests[corev1.ResourceStorage] = resource.MustParse("5Gi")
	check(10 << 30)
	after, _ := volumeKeySecret(t, real, pvc.Name)
	if after.ResourceVersion != before.ResourceVersion {
		t.Fatal("a stale pass rewrote a bound it did not change")
	}
}

// Only a class that asks for a bound gets one. Key Value is sold by memory
// and stays on the whole-volume class, so its claims never carry a size, and
// neither does a Postgres claim made on the whole-volume class before the
// Postgres class existed. A Key Value claim on the bounded class is not a
// datastore claim at all.
func TestVolumeKeyBoundsOnlyBoundedPostgresClaims(t *testing.T) {
	kv := sizedClaim(keyValueClaim("red-c", testLUKSClass), 1)
	prePin := sizedClaim(cnpgClaim("dpg-k", "1", testLUKSClass), 5)
	kvBounded := sizedClaim(keyValueClaim("red-d", testBoundedClass), 1)
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).
		WithObjects(boundedStorageClass(), wholeVolumeStorageClass(), kv, prePin, kvBounded).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass, PostgresStorageClass: testBoundedClass}
	for _, pvc := range []*corev1.PersistentVolumeClaim{kv, prePin} {
		if err := reconcileVolumeKey(t, r, pvc); err != nil {
			t.Fatalf("%s: %v", pvc.Name, err)
		}
		secret, ok := volumeKeySecret(t, real, pvc.Name)
		if !ok {
			t.Fatalf("%s lost its passphrase", pvc.Name)
		}
		if len(secret.Data[filesystemModeKey]) != 0 || len(secret.Data[filesystemBytesKey]) != 0 {
			t.Fatalf("%s on the whole-volume class got a filesystem bound", pvc.Name)
		}
	}
	if r.encrypts(kvBounded) {
		t.Fatal("a Key Value claim on the Postgres class passed the gate")
	}
}

// A new Cluster takes the Postgres class. An existing one on the whole-volume
// class keeps it while the Postgres class is separate, so a pre-pin
// database's next standby or read replica is never bounded below a primary
// that may hold more than its size; without a separate Postgres class the
// w4/m714 rule stands and a changed class reaches existing Clusters.
func TestClusterStorageClass(t *testing.T) {
	existing := func(class string) *unstructured.Unstructured {
		live := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"storage": map[string]any{"storageClass": class}}}}
		live.SetResourceVersion("7")
		return live
	}
	for _, tc := range []struct {
		name                string
		live                *unstructured.Unstructured
		postgres, datastore string
		want                string
	}{
		{"new Cluster", &unstructured.Unstructured{Object: map[string]any{}}, testBoundedClass, testLUKSClass, testBoundedClass},
		{"pre-pin Cluster keeps the whole-volume class", existing(testLUKSClass), testBoundedClass, testLUKSClass, testLUKSClass},
		{"pre-m714 Cluster keeps its class", existing(defaultDatastoreStorageClass), testBoundedClass, testLUKSClass, defaultDatastoreStorageClass},
		{"bounded Cluster stays bounded", existing(testBoundedClass), testBoundedClass, testLUKSClass, testBoundedClass},
		{"no separate Postgres class: m714's flip", existing(defaultDatastoreStorageClass), testLUKSClass, testLUKSClass, testLUKSClass},
		{"no separate Postgres class: rollback", existing(testBoundedClass), testLUKSClass, testLUKSClass, testLUKSClass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := clusterStorageClass(tc.live, tc.postgres, tc.datastore); got != tc.want {
				t.Fatalf("class = %q, want %q", got, tc.want)
			}
		})
	}
}

// boundWriteRecorder records the order of the reconcile's writes to the volume
// passphrase Secrets, the claims and the Cluster.
type boundWriteRecorder struct {
	client.Client
	writes *[]string
}

func (w boundWriteRecorder) record(obj client.Object) {
	switch o := obj.(type) {
	case *corev1.Secret:
		if strings.HasSuffix(o.Name, appv1alpha1.DiskLUKSSecretSuffix) {
			*w.writes = append(*w.writes, "secret "+o.Name+" "+string(o.Data[filesystemBytesKey]))
		}
	case *corev1.PersistentVolumeClaim:
		size := o.Spec.Resources.Requests[corev1.ResourceStorage]
		*w.writes = append(*w.writes, "claim "+o.Name+" "+size.String())
	case *unstructured.Unstructured:
		if o.GetKind() == "Cluster" {
			size, _, _ := unstructured.NestedString(o.Object, "spec", "storage", "size")
			*w.writes = append(*w.writes, "cluster "+o.GetName()+" "+size)
		}
	}
}

func (w boundWriteRecorder) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	w.record(obj)
	return w.Client.Update(ctx, obj, opts...)
}

func (w boundWriteRecorder) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	w.record(obj)
	return w.Client.Patch(ctx, obj, patch, opts...)
}

// expandable is a class as production installs it: both Postgres classes
// allow volume expansion (deploy/gitops/base).
func expandable(class *storagev1.StorageClass) *storagev1.StorageClass {
	class.AllowVolumeExpansion = new(true)
	return class
}

// boundClaim is a claim the provisioner has bound, as every claim of a
// running database is.
func boundClaim(pvc *corev1.PersistentVolumeClaim) *corev1.PersistentVolumeClaim {
	pvc.Status.Phase = corev1.ClaimBound
	return pvc
}

// storageGrowFixture is a Database at 5 GB whose primary Cluster asks for
// clusterGB, with an HA standby and a read replica on the bounded class, a
// claim made on the whole-volume class, and another database's claim, all
// at 5 GiB with their bounds written as DatastoreVolumeKeyReconciler writes
// them. Its client records every write.
func storageGrowFixture(t *testing.T, clusterGB int32) (*DatabaseReconciler, *appv1alpha1.Database, map[string]*corev1.PersistentVolumeClaim, *[]string) {
	t.Helper()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-grow", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 10, HighAvailability: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}},
		Status: appv1alpha1.DatabaseStatus{AllocatedStorageGB: clusterGB, ObservedStorageGB: clusterGB},
	}
	r := databaseStorageFixture(t, db, clusterGB)
	ctx := context.Background()
	replicaCluster := appv1alpha1.ReadReplicaClusterName(db.Name, "a")
	claims := map[string]*corev1.PersistentVolumeClaim{
		"primary":     sizedClaim(cnpgClaim(db.Name, "1", testBoundedClass), 5),
		"standby":     sizedClaim(cnpgClaim(db.Name, "2", testBoundedClass), 5),
		"replica":     sizedClaim(cnpgClaim(replicaCluster, "1", testBoundedClass), 5),
		"wholeVolume": sizedClaim(cnpgClaim(db.Name, "3", testLUKSClass), 5),
		"other":       sizedClaim(cnpgClaim("dpg-grow-other", "1", testBoundedClass), 5),
	}
	for _, obj := range []client.Object{expandable(boundedStorageClass()), expandable(wholeVolumeStorageClass())} {
		if err := r.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
	}
	for _, pvc := range claims {
		pvc.Namespace = db.Namespace
		if err := r.Create(ctx, boundClaim(pvc)); err != nil {
			t.Fatal(err)
		}
		boundGB := int32(0)
		if *pvc.Spec.StorageClassName == testBoundedClass {
			boundGB = 5
		}
		if err := ensureDatastoreVolumeKey(ctx, r.Client, pvc, boundGB); err != nil {
			t.Fatal(err)
		}
	}
	var writes []string
	recorder := boundWriteRecorder{Client: r.Client, writes: &writes}
	r.Client, r.SecretClient = recorder, recorder
	r.StorageClass, r.PostgresStorageClass = testLUKSClass, testBoundedClass
	r.Recorder = record.NewFakeRecorder(10)
	return r, db, claims, &writes
}

func claimRequest(t *testing.T, c client.Client, pvc *corev1.PersistentVolumeClaim) string {
	t.Helper()
	live := &corev1.PersistentVolumeClaim{}
	if err := c.Get(context.Background(), client.ObjectKeyFromObject(pvc), live); err != nil {
		t.Fatal(err)
	}
	size := live.Spec.Resources.Requests[corev1.ResourceStorage]
	return size.String()
}

// A storage increase grows every live claim of the database, the primary's,
// the HA standby's, each read replica's and one on the whole-volume class,
// before the Cluster asks CloudNativePG for the size, and raises each bounded
// claim's bound before its claim, so the node grows each mounted filesystem
// the moment its claim is expanded. Another database's claims are left alone.
func TestStorageIncreaseGrowsTheBoundThenTheClaimThenTheCluster(t *testing.T) {
	r, db, claims, writes := storageGrowFixture(t, 5)
	reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)})

	at := func(write string) int {
		t.Helper()
		i := slices.Index(*writes, write)
		if i < 0 {
			t.Fatalf("no %q among the writes %q", write, *writes)
		}
		return i
	}
	clusterAt := at("cluster " + db.Name + " 10Gi")
	for _, name := range []string{"primary", "standby", "replica", "wholeVolume"} {
		pvc := claims[name]
		claimAt := at("claim " + pvc.Name + " 10Gi")
		if claimAt > clusterAt {
			t.Fatalf("the %s claim grew after the Cluster (writes %q)", name, *writes)
		}
		if name == "wholeVolume" {
			continue
		}
		if boundAt := at("secret " + volumeLUKSSecretName(pvc.Name) + " 10737418240"); boundAt > claimAt {
			t.Fatalf("the %s claim grew before its bound (writes %q)", name, *writes)
		}
	}
	for _, name := range []string{"wholeVolume", "other"} {
		secret := &corev1.Secret{}
		if err := r.Get(context.Background(), client.ObjectKey{Namespace: db.Namespace, Name: volumeLUKSSecretName(claims[name].Name)}, secret); err != nil {
			t.Fatal(err)
		}
		if got := boundBytes(t, secret); name == "other" && got != 5<<30 || name == "wholeVolume" && got != 0 {
			t.Fatalf("%s claim's bound = %d, want it untouched", name, got)
		}
	}
	if got := claimRequest(t, r.Client, claims["other"]); got != "5Gi" {
		t.Fatalf("another database's claim = %s, want it untouched at 5Gi", got)
	}

	// A converged pass writes no bound and no claim.
	*writes = (*writes)[:0]
	reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)})
	for _, write := range *writes {
		if strings.HasPrefix(write, "secret ") || strings.HasPrefix(write, "claim ") {
			t.Fatalf("a converged pass wrote %q", write)
		}
	}
}

// w6/199: once a database's WAL fills its disk, CloudNativePG's instance
// manager will not start PostgreSQL, and its operator skips the claims'
// resize (ensureNoFailoverOnFullDisk, CloudNativePG 1.30.1), so an increase
// the Cluster already asks for never reached them. On production the Cluster
// read 5Gi and the claim 1Gi six minutes after the increase. The Database
// controller grows them itself, bound first, though the Cluster's size has
// not changed in this pass.
func TestAClaimBelowTheClusterGrowsWhenCloudNativePGDoesNot(t *testing.T) {
	r, db, claims, writes := storageGrowFixture(t, 10)
	reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)})
	for _, write := range *writes {
		if strings.HasPrefix(write, "cluster ") && !strings.HasSuffix(write, " 10Gi") {
			t.Fatalf("the Cluster's size moved: %q", write)
		}
	}
	for _, name := range []string{"primary", "standby", "replica", "wholeVolume"} {
		if got := claimRequest(t, r.Client, claims[name]); got != "10Gi" {
			t.Fatalf("the %s claim = %s, want 10Gi", name, got)
		}
	}
	secret := &corev1.Secret{}
	if err := r.Get(context.Background(), client.ObjectKey{Namespace: db.Namespace, Name: volumeLUKSSecretName(claims["primary"].Name)}, secret); err != nil {
		t.Fatal(err)
	}
	if got := boundBytes(t, secret); got != 10<<30 {
		t.Fatalf("the primary's bound = %d, want 10 GiB", got)
	}
	if got := claimRequest(t, r.Client, claims["other"]); got != "5Gi" {
		t.Fatalf("another database's claim = %s, want it untouched at 5Gi", got)
	}
}

// A claim the database cannot grow yet, on a class without expansion or not
// yet bound, is left for CloudNativePG and a later pass: the increase still
// reaches the Cluster.
func TestAClaimThatCannotGrowLeavesTheIncreaseToTheCluster(t *testing.T) {
	r, db, claims, writes := storageGrowFixture(t, 5)
	ctx := context.Background()
	class := &storagev1.StorageClass{}
	if err := r.Get(ctx, client.ObjectKey{Name: testLUKSClass}, class); err != nil {
		t.Fatal(err)
	}
	class.AllowVolumeExpansion = new(false)
	if err := r.Update(ctx, class); err != nil {
		t.Fatal(err)
	}
	pending := claims["standby"]
	live := &corev1.PersistentVolumeClaim{}
	if err := r.Get(ctx, client.ObjectKeyFromObject(pending), live); err != nil {
		t.Fatal(err)
	}
	live.Status.Phase = corev1.ClaimPending
	if err := r.Status().Update(ctx, live); err != nil {
		t.Fatal(err)
	}
	*writes = (*writes)[:0]
	reconcileDB(t, r, r.Client, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)})
	if !slices.Contains(*writes, "cluster "+db.Name+" 10Gi") {
		t.Fatalf("the Cluster did not take the increase (writes %q)", *writes)
	}
	for name, want := range map[string]string{"primary": "10Gi", "standby": "5Gi", "wholeVolume": "5Gi"} {
		if got := claimRequest(t, r.Client, claims[name]); got != want {
			t.Fatalf("the %s claim = %s, want %s", name, got, want)
		}
	}
}

// Disk autoscaling grows a database when it is 90% full of its own size, as
// Render does, not of the volume under it. A 5 GB database made before the
// bounded class sits on a 10 GiB volume; a bounded one's kubelet capacity is
// a little under 5 GiB once ext4 has its metadata; a database at or above
// the provider floor behaves as before.
func TestDiskAutoscalingMeasuresTheDatabaseSize(t *testing.T) {
	const gib = int64(1) << 30
	for _, tc := range []struct {
		name           string
		storageGB      int32
		used, capacity int64
		wantGB         int32
		wantCapacity   int64
	}{
		{"5 GB on a 10 GiB volume at 4.6 GiB", 5, 46 * gib / 10, 10 * gib, 10, 5 * gib},
		{"5 GB on a 10 GiB volume at 4.4 GiB", 5, 44 * gib / 10, 10 * gib, 5, 0},
		{"5 GB bounded at 4.45 of 4.9 GiB", 5, 445 * gib / 100, 49 * gib / 10, 10, 49 * gib / 10},
		{"15 GB whole volume at 13.6 GiB", 15, 136 * gib / 10, 15 * gib, 25, 15 * gib},
		{"15 GB whole volume at 13.4 GiB", 15, 134 * gib / 10, 15 * gib, 15, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-measure", Namespace: "default"},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: tc.storageGB, DiskAutoscaling: true},
				Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: tc.storageGB},
			}
			r := databaseStorageFixture(t, db, tc.storageGB)
			r.Recorder = record.NewFakeRecorder(10)
			r.Now = func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }
			r.DiskUsageReader = func(context.Context, string, string) (DatabaseDiskUsage, error) {
				return DatabaseDiskUsage{PVC: "dpg-measure-1", UsedBytes: tc.used, CapacityBytes: tc.capacity}, nil
			}
			if _, err := r.applyDiskUsage(context.Background(), db); err != nil {
				t.Fatal(err)
			}
			if err := r.Get(context.Background(), client.ObjectKeyFromObject(db), db); err != nil {
				t.Fatal(err)
			}
			if db.Spec.StorageGB != tc.wantGB {
				t.Fatalf("storageGB = %d, want %d", db.Spec.StorageGB, tc.wantGB)
			}
			if tc.wantCapacity == 0 {
				return
			}
			if got := db.Annotations[annotDiskAutoscaleCapacity]; got != strconv.FormatInt(tc.wantCapacity, 10) {
				t.Fatalf("recorded capacity = %s, want the %d bytes the sample was measured against", got, tc.wantCapacity)
			}
		})
	}
}
