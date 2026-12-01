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
	"maps"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	testLUKSClass = "hcloud-volumes-luks"
	volumeKeyNS   = "tea-volumekey"
)

func volumeKeyScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := storagev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

// cnpgClaim is a claim as CloudNativePG makes it for a tenant Cluster: named
// <cluster>-<serial>, labelled with its cluster and, through the Database
// controller's inheritedMetadata, the database component.
func cnpgClaim(cluster, serial, class string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: cluster + "-" + serial, Namespace: volumeKeyNS, UID: types.UID("uid-" + cluster + "-" + serial),
			Labels: map[string]string{cnpgClusterLabel: cluster, appv1alpha1.LabelComponent: componentDatabase},
		},
		Spec: corev1.PersistentVolumeClaimSpec{StorageClassName: new(class)},
	}
}

func keyValueClaim(kv, class string) *corev1.PersistentVolumeClaim {
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name: keyValuePVCName(kv), Namespace: volumeKeyNS, UID: types.UID("uid-" + kv),
			Labels: map[string]string{labelKeyValue: kv},
		},
		Spec: corev1.PersistentVolumeClaimSpec{StorageClassName: new(class)},
	}
}

func reconcileVolumeKey(t *testing.T, r *DatastoreVolumeKeyReconciler, pvc *corev1.PersistentVolumeClaim) error {
	t.Helper()
	_, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(pvc)})
	return err
}

func volumeKeySecret(t *testing.T, c client.Client, claim string) (*corev1.Secret, bool) {
	t.Helper()
	secret := &corev1.Secret{}
	err := c.Get(context.Background(), client.ObjectKey{Namespace: volumeKeyNS, Name: claim + "-luks"}, secret)
	if apierrors.IsNotFound(err) {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return secret, true
}

// Every claim CNPG makes for a Database, including the ones it adds later
// with a higher serial (an HA standby, a replacement, a read replica's
// instance), gets its own passphrase, owned by the claim alone, through the
// uncached client: the tenant namespace is outside the Secret informer.
func TestVolumeKeyMintsOnePassphrasePerPostgresClaim(t *testing.T) {
	primary := cnpgClaim("dpg-a", "1", testLUKSClass)
	standby := cnpgClaim("dpg-a", "2", testLUKSClass)
	replacement := cnpgClaim("dpg-a", "3", testLUKSClass)
	replica := cnpgClaim(appv1alpha1.ReadReplicaClusterName("dpg-a", "r1"), "1", testLUKSClass)
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(primary, standby, replacement, replica).Build()
	r := &DatastoreVolumeKeyReconciler{
		Client:       namespaceScopedClient{Client: real, allowed: "default"},
		SecretClient: real,
		StorageClass: testLUKSClass,
	}
	seen := map[string]bool{}
	for _, pvc := range []*corev1.PersistentVolumeClaim{primary, standby, replacement, replica} {
		if err := reconcileVolumeKey(t, r, pvc); err != nil {
			t.Fatalf("%s: %v", pvc.Name, err)
		}
		secret, ok := volumeKeySecret(t, real, pvc.Name)
		if !ok {
			t.Fatalf("%s has no passphrase Secret; its instance could never mount", pvc.Name)
		}
		passphrase := secret.StringData[luksPassphraseKey]
		if len(passphrase) < 40 {
			t.Fatalf("%s passphrase is %d characters, want 32 random bytes", pvc.Name, len(passphrase))
		}
		if seen[passphrase] {
			t.Fatalf("%s shares a passphrase with another volume", pvc.Name)
		}
		seen[passphrase] = true
		if len(secret.OwnerReferences) != 1 || secret.OwnerReferences[0].UID != pvc.UID ||
			secret.OwnerReferences[0].Kind != "PersistentVolumeClaim" {
			t.Fatalf("%s Secret owners = %+v, want only its claim, so it is collected after the claim and never before", pvc.Name, secret.OwnerReferences)
		}
		if ref := secret.OwnerReferences[0]; ref.Controller != nil || ref.BlockOwnerDeletion != nil {
			t.Fatalf("%s Secret claims to control or block its claim: %+v", pvc.Name, ref)
		}
	}
}

// The passphrase is the only thing that unlocks the volume: a later
// reconcile, and one after the Secret lost its owner, never replaces it.
func TestVolumeKeyNeverRewritesAPassphrase(t *testing.T) {
	pvc := cnpgClaim("dpg-b", "1", testLUKSClass)
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(pvc).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass}
	if err := reconcileVolumeKey(t, r, pvc); err != nil {
		t.Fatal(err)
	}
	first, _ := volumeKeySecret(t, real, pvc.Name)
	passphrase := first.StringData[luksPassphraseKey]
	first.OwnerReferences = nil
	if err := real.Update(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := reconcileVolumeKey(t, r, pvc); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := volumeKeySecret(t, real, pvc.Name)
	if after.StringData[luksPassphraseKey] != passphrase {
		t.Fatal("a later reconcile rewrote the passphrase; that locks the tenant out of their own database")
	}
	if len(after.OwnerReferences) != 1 || after.OwnerReferences[0].UID != pvc.UID {
		t.Fatalf("owners = %+v, want the claim restored", after.OwnerReferences)
	}
}

// A Secret that exists without a passphrase fails closed: the volume must
// not be formatted on a key nobody chose, and the Secret is not overwritten.
func TestVolumeKeyRefusesASecretWithoutPassphrase(t *testing.T) {
	pvc := cnpgClaim("dpg-c", "1", testLUKSClass)
	broken := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: volumeLUKSSecretName(pvc.Name), Namespace: volumeKeyNS}}
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(pvc, broken).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass}
	if err := reconcileVolumeKey(t, r, pvc); err == nil {
		t.Fatal("accepted a passphrase Secret with no passphrase")
	}
	after, _ := volumeKeySecret(t, real, pvc.Name)
	if len(after.Data) != 0 || len(after.StringData) != 0 || len(after.OwnerReferences) != 0 {
		t.Fatalf("the damaged Secret was changed: %+v", after)
	}
}

// Only datastore claims on the datastore class get a Secret: a live volume
// left on the plain class, the platform's own CNPG clusters, a service disk
// and a claim being deleted are not this reconciler's.
func TestVolumeKeyLeavesOtherClaimsAlone(t *testing.T) {
	plain := cnpgClaim("dpg-d", "1", defaultDatastoreStorageClass)
	platform := cnpgClaim("bex-postgres", "1", testLUKSClass)
	delete(platform.Labels, appv1alpha1.LabelComponent)
	disk := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: diskPVCName("srv-x"), Namespace: volumeKeyNS, Labels: map[string]string{labelApp: "srv-x"}},
		Spec:       corev1.PersistentVolumeClaimSpec{StorageClassName: new(testLUKSClass)},
	}
	noClass := cnpgClaim("dpg-e", "1", "")
	noClass.Spec.StorageClassName = nil
	deleting := cnpgClaim("dpg-f", "1", testLUKSClass)
	deleting.Finalizers = []string{"kubernetes.io/pvc-protection"}
	deleting.DeletionTimestamp = new(metav1.Now())
	claims := []*corev1.PersistentVolumeClaim{plain, platform, disk, noClass, deleting}
	builder := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t))
	for _, pvc := range claims {
		builder = builder.WithObjects(pvc)
	}
	real := builder.Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass}
	for _, pvc := range claims {
		if err := reconcileVolumeKey(t, r, pvc); err != nil {
			t.Fatalf("%s: %v", pvc.Name, err)
		}
		if _, ok := volumeKeySecret(t, real, pvc.Name); ok {
			t.Fatalf("%s got a datastore passphrase Secret", pvc.Name)
		}
	}
}

// With BEX_DATASTORE_STORAGE_CLASS unset (dev-N, the CAPD mock), claims on
// the default class are the datastore's, so the path runs there too.
func TestVolumeKeyDefaultClass(t *testing.T) {
	pvc := keyValueClaim("red-a", defaultDatastoreStorageClass)
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(pvc).Build()
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real}
	if err := reconcileVolumeKey(t, r, pvc); err != nil {
		t.Fatal(err)
	}
	if _, ok := volumeKeySecret(t, real, pvc.Name); !ok {
		t.Fatal("a Key Value claim on the default datastore class got no passphrase")
	}
}

// A Key Value's Secret is minted before its claim, owned by the KeyValue.
// Once the claim exists it becomes an owner too, so the Secret outlives the
// claim even when the KeyValue is deleted first, and its passphrase stays.
func TestVolumeKeyAddsTheClaimToAPreMintedKeyValueSecret(t *testing.T) {
	scheme := volumeKeyScheme(t)
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-b", Namespace: volumeKeyNS, UID: "uid-kv"}}
	real := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).Build()
	kr := &KeyValueReconciler{Client: real, SecretClient: real, Scheme: scheme}
	starter, _ := tiers.Valkey.ByID("starter")
	existing := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "red-old", Namespace: volumeKeyNS, CreationTimestamp: metav1.Now()}}
	if err := kr.ensureKeyValueVolumeKey(context.Background(), kv, existing, starter); err != nil {
		t.Fatal(err)
	}
	if _, ok := volumeKeySecret(t, real, keyValuePVCName(kv.Name)); ok {
		t.Fatal("minted a passphrase for an existing StatefulSet, whose claim template keeps its class")
	}
	stub := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
	// An in-memory Free store makes no claim, so it needs no passphrase (w4/m726).
	if err := kr.ensureKeyValueVolumeKey(context.Background(), kv, stub, tiers.Valkey.ForStore("free", 0)); err != nil {
		t.Fatal(err)
	}
	if _, ok := volumeKeySecret(t, real, keyValuePVCName(kv.Name)); ok {
		t.Fatal("minted a passphrase for an in-memory Free store, which has no claim")
	}
	if err := kr.ensureKeyValueVolumeKey(context.Background(), kv, stub, starter); err != nil {
		t.Fatal(err)
	}
	minted, ok := volumeKeySecret(t, real, keyValuePVCName(kv.Name))
	if !ok {
		t.Fatal("no passphrase before the StatefulSet exists; its pod would mount before the Secret")
	}
	if !metav1.IsControlledBy(minted, kv) {
		t.Fatalf("pre-minted Secret owners = %+v, want the KeyValue", minted.OwnerReferences)
	}
	passphrase := minted.StringData[luksPassphraseKey]

	pvc := keyValueClaim(kv.Name, testLUKSClass)
	if err := real.Create(context.Background(), pvc); err != nil {
		t.Fatal(err)
	}
	r := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass}
	if err := reconcileVolumeKey(t, r, pvc); err != nil {
		t.Fatal(err)
	}
	after, _ := volumeKeySecret(t, real, pvc.Name)
	if after.StringData[luksPassphraseKey] != passphrase {
		t.Fatal("the claim's reconcile replaced the Key Value's passphrase")
	}
	uids := map[types.UID]bool{}
	for _, ref := range after.OwnerReferences {
		uids[ref.UID] = true
	}
	if len(after.OwnerReferences) != 2 || !uids[kv.UID] || !uids[pvc.UID] {
		t.Fatalf("owners = %+v, want the KeyValue and the claim", after.OwnerReferences)
	}
}

// Every Cluster a Database projects names the datastore class: a new
// database, an HA pair, a restore to a new database, a point-in-time
// recovery, and the read replicas, which copy the primary's storage. Unset,
// the class is hcloud-volumes, as before.
func TestEveryClusterSpecNamesTheDatastoreClass(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-4gb"})
	base := clusterParams{name: "dpg-g", plan: plan, storageGB: gb, dbname: "d", owner: "d_user", namespace: volumeKeyNS, storageClass: testLUKSClass}
	ha, restore, pitr, unset := base, base, base, base
	ha.highAvailability = true
	restore.store, restore.recovery = &testStore, &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src"}
	pitr.store, pitr.recovery = &testStore, &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src", TargetTime: "2026-11-27T10:00:00Z"}
	unset.storageClass = ""
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-g", Namespace: volumeKeyNS}}
	for _, tc := range []struct {
		name     string
		params   clusterParams
		recovers bool
		want     string
	}{
		{"new", base, false, testLUKSClass},
		{"high availability", ha, false, testLUKSClass},
		{"restore to a new database", restore, true, testLUKSClass},
		{"point-in-time recovery", pitr, true, testLUKSClass},
		{"class unset", unset, false, defaultDatastoreStorageClass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := cnpgClusterSpec(tc.params)
			if _, recovers := spec["bootstrap"].(map[string]any)["recovery"]; recovers != tc.recovers {
				t.Fatalf("bootstrap = %v, want recovery %t", spec["bootstrap"], tc.recovers)
			}
			if got := spec["storage"].(map[string]any)["storageClass"]; got != tc.want {
				t.Fatalf("primary Cluster storageClass = %v, want %s", got, tc.want)
			}
			replica := readReplicaClusterSpec(db, "r1", spec, nil)
			if got := replica["storage"].(map[string]any)["storageClass"]; got != tc.want {
				t.Fatalf("read replica storageClass = %v, want %s", got, tc.want)
			}
		})
	}
}

// TestEveryProjectedClaimOpensTheKeyGate (w4/m714): the passphrase gate
// (DatastoreVolumeKeyReconciler.encrypts) must admit every claim the
// Database and KeyValue reconcilers project onto the datastore class. Each
// half is pinned alone — the class in
// TestEveryClusterSpecNamesTheDatastoreClass, the gate's refusals in
// TestVolumeKeyLeavesOtherClaimsAlone — but their agreement was not: a
// projected claim the gate refuses mounts never, failing only at pod start
// with no signal at plan or apply time. Every cell reads the class and the
// labels from a real projection, builds the claim CNPG or the StatefulSet
// controller would make for it, and runs the real gate and the real mint.
// A new cluster kind or claim template must extend this table.
func TestEveryProjectedClaimOpensTheKeyGate(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(cnpgClusterGVK, &unstructured.Unstructured{})

	// projectCluster runs the real Cluster projection and returns the live
	// spec exactly as the replica copier and CNPG read it.
	projectCluster := func(t *testing.T, db *appv1alpha1.Database, p clusterParams) map[string]any {
		t.Helper()
		// Production's shape (w6/m729): new Clusters on the bounded
		// Postgres class, Key Value on the whole-volume datastore class.
		p.storageClass = testBoundedClass
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build()
		r := &DatabaseReconciler{Client: cl, Scheme: scheme, StorageClass: testLUKSClass, PostgresStorageClass: testBoundedClass}
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		cluster.SetName(db.Name)
		cluster.SetNamespace(db.Namespace)
		if _, err := r.reconcileCluster(context.Background(), db, cluster, p); err != nil {
			t.Fatal(err)
		}
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(cnpgClusterGVK)
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(db), live); err != nil {
			t.Fatal(err)
		}
		spec, _, _ := unstructured.NestedMap(live.Object, "spec")
		return spec
	}

	// claimLabels are the labels the projected Cluster carries onto its
	// claims: CNPG propagates inheritedMetadata, and names the cluster.
	claimLabels := func(t *testing.T, spec map[string]any, cluster string) map[string]string {
		t.Helper()
		inherited, _, _ := unstructured.NestedStringMap(spec, "inheritedMetadata", "labels")
		if inherited[appv1alpha1.LabelComponent] != componentDatabase {
			t.Fatalf("projected Cluster %s carries component %q, want %q — the key gate would mint nothing for its claims",
				cluster, inherited[appv1alpha1.LabelComponent], componentDatabase)
		}
		labels := map[string]string{cnpgClusterLabel: cluster}
		maps.Copy(labels, inherited)
		return labels
	}

	type gateCell struct {
		name       string
		claim      string
		labels     map[string]string
		class      string
		secretName string
		// size is the claim's request: the Cluster's storage size CNPG
		// copies into it, or the claim template's.
		size string
	}
	var cells []gateCell

	// A new database: reconcileCluster projects the primary.
	{
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-gate", Namespace: volumeKeyNS},
			Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb"}}
		plan, gb := resolvePlan(db.Spec)
		spec := projectCluster(t, db, clusterParams{name: db.Name, plan: plan, storageGB: gb,
			dbname: "app", owner: "app", namespace: db.Namespace})
		class, _, _ := unstructured.NestedString(spec, "storage", "storageClass")
		size, _, _ := unstructured.NestedString(spec, "storage", "size")
		cells = append(cells, gateCell{name: "postgres primary", claim: db.Name + "-1",
			labels: claimLabels(t, spec, db.Name), class: class, secretName: volumeLUKSSecretName(db.Name + "-1"), size: size})

		// A read replica: copied from the live primary spec, exactly as
		// reconcileReadReplicas copies it — including the labels the key
		// gate needs, which the bare-spec fixture never carried.
		replica := readReplicaClusterSpec(db, "r1", spec, nil)
		replicaName := appv1alpha1.ReadReplicaClusterName(db.Name, "r1")
		replicaClass, _, _ := unstructured.NestedString(replica, "storage", "storageClass")
		replicaSize, _, _ := unstructured.NestedString(replica, "storage", "size")
		cells = append(cells, gateCell{name: "postgres read replica", claim: replicaName + "-1",
			labels: claimLabels(t, replica, replicaName), class: replicaClass,
			secretName: volumeLUKSSecretName(replicaName + "-1"), size: replicaSize})
	}

	// A restore to a new database: the recovered Cluster is a fresh
	// projection with its own claims.
	{
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-gate-restore", Namespace: volumeKeyNS},
			Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb",
				Recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-gate"}}}
		plan, gb := resolvePlan(db.Spec)
		spec := projectCluster(t, db, clusterParams{name: db.Name, plan: plan, storageGB: gb,
			dbname: "app", owner: "app", namespace: db.Namespace, store: &testStore, recovery: db.Spec.Recovery})
		class, _, _ := unstructured.NestedString(spec, "storage", "storageClass")
		size, _, _ := unstructured.NestedString(spec, "storage", "size")
		cells = append(cells, gateCell{name: "postgres restore", claim: db.Name + "-1",
			labels: claimLabels(t, spec, db.Name), class: class, secretName: volumeLUKSSecretName(db.Name + "-1"), size: size})
	}

	// A new Key Value: the claim template the StatefulSet is created with.
	// The pre-mint names its Secret from keyValuePVCName, so the template
	// must make exactly that claim on the datastore class with the labels
	// the gate needs.
	{
		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-gate", Namespace: volumeKeyNS},
			Spec: appv1alpha1.KeyValueSpec{Name: "red-gate", Plan: "starter"}}
		kvPlan, kvGB := resolveKVPlan(kv.Spec)
		intent := keyValueIntentFor(kv, kvPlan, kvGB, "kv.example.test", false, false)
		intent.storageClass = testLUKSClass
		sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
		writeKeyValueStatefulSet(sts, kv, intent)
		if len(sts.Spec.VolumeClaimTemplates) != 1 {
			t.Fatalf("KeyValue projects %d claim templates, want 1", len(sts.Spec.VolumeClaimTemplates))
		}
		template := sts.Spec.VolumeClaimTemplates[0]
		if want := keyValuePVCName(kv.Name); "data-"+sts.Name+"-0" != want {
			t.Fatalf("claim template makes %q, want %q — the pre-minted Secret would name the wrong claim",
				"data-"+sts.Name+"-0", want)
		}
		class := ""
		if template.Spec.StorageClassName != nil {
			class = *template.Spec.StorageClassName
		}
		size := template.Spec.Resources.Requests[corev1.ResourceStorage]
		cells = append(cells, gateCell{name: "keyvalue", claim: keyValuePVCName(kv.Name),
			labels: template.Labels, class: class, secretName: volumeLUKSSecretName(keyValuePVCName(kv.Name)), size: size.String()})
	}

	if len(cells) != 4 {
		t.Fatalf("gate matrix covers %d projections, want 4 — a new cluster kind must extend this table", len(cells))
	}
	real := fake.NewClientBuilder().WithScheme(volumeKeyScheme(t)).WithObjects(boundedStorageClass(), wholeVolumeStorageClass()).Build()
	gate := &DatastoreVolumeKeyReconciler{Client: real, SecretClient: real, StorageClass: testLUKSClass, PostgresStorageClass: testBoundedClass}
	seen := map[string]bool{}
	ran := 0
	for _, cell := range cells {
		pvc := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: cell.claim, Namespace: volumeKeyNS,
				UID: types.UID("uid-gate-" + cell.claim), Labels: cell.labels},
			Spec: corev1.PersistentVolumeClaimSpec{StorageClassName: &cell.class,
				Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(cell.size)}}},
		}
		if !gate.encrypts(pvc) {
			t.Fatalf("%s: the gate refuses claim %s (class %q labels %v) the projection makes",
				cell.name, cell.claim, cell.class, cell.labels)
		}
		if cell.secretName != volumeLUKSSecretName(cell.claim) {
			t.Fatalf("%s: Secret %q does not resolve from claim %q the way the CSI class templates it",
				cell.name, cell.secretName, cell.claim)
		}
		if err := real.Create(context.Background(), pvc); err != nil {
			t.Fatal(err)
		}
		if _, err := gate.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(pvc)}); err != nil {
			t.Fatalf("%s: mint failed: %v", cell.name, err)
		}
		secret, ok := volumeKeySecret(t, real, cell.claim)
		if !ok {
			t.Fatalf("%s: no passphrase minted for the projected claim", cell.name)
		}
		passphrase := secret.StringData[luksPassphraseKey]
		if len(passphrase) == 0 {
			t.Fatalf("%s: minted Secret carries no passphrase", cell.name)
		}
		if seen[passphrase] {
			t.Fatalf("%s shares a passphrase with another projection", cell.name)
		}
		seen[passphrase] = true
		// A Postgres claim lands on the bounded class with its request as
		// its bound; Key Value stays whole-volume, with none.
		wantBound := int64(0)
		if cell.name != "keyvalue" {
			if cell.class != testBoundedClass {
				t.Fatalf("%s: claim on %q, want the Postgres class %q", cell.name, cell.class, testBoundedClass)
			}
			wantBound = pvc.Spec.Resources.Requests.Storage().Value()
		} else if cell.class != testLUKSClass {
			t.Fatalf("keyvalue: claim on %q, want the whole-volume class %q", cell.class, testLUKSClass)
		}
		if got := boundBytes(t, secret); got != wantBound {
			t.Fatalf("%s: bound = %d bytes, want %d", cell.name, got, wantBound)
		}
		ran++
	}
	if ran != len(cells) {
		t.Fatalf("gate matrix ran %d of %d cells", ran, len(cells))
	}
}
