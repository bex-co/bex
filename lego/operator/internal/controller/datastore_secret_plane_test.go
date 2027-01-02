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
	"maps"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// datastore_secret_plane_test.go guards ADR043 D8.2 (w7/m77/t012).
//
// A Database/KeyValue now lives in its workspace's own `<ws>` namespace, but the
// manager's Secret informer covers exactly one namespace
// (NamespacedSecretCacheOptions) and CANNOT be widened: the operator's
// ClusterRole deliberately omits cluster-wide Secrets (w7/m7), so a cluster-wide
// Secret list would fail and stop the whole shared cache — App controller
// included — from starting. Datastore Secret access therefore has to run on the
// uncached client, the same escape hatch the App path uses.
//
// The regression this pins is silent and only reproduces in production: with a
// cached client the reads simply do not see a tenant namespace. So the test
// hands the reconciler two DISTINCT clients and checks which one the Secrets
// landed in — a call site reverted to r.Client fails here immediately.

func datastoreSecretScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})
	return scheme
}

func TestKeyValueCredentialsUseTheUncachedSecretClient(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	// A tenant namespace, i.e. NOT the one the manager's Secret informer covers.
	const ns = "tea-secretplane"

	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name: "red-plane", Namespace: ns,
			Labels: map[string]string{labelWorkspace: ns}, // canonical tenant namespace
		},
		Spec: appv1alpha1.KeyValueSpec{Plan: "free"},
	}
	cached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	uncached := fake.NewClientBuilder().WithScheme(scheme).Build()

	r := &KeyValueReconciler{Client: cached, Scheme: scheme, SecretClient: uncached}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "red-plane", Namespace: ns}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	for _, name := range []string{"red-plane", "red-plane-auth"} {
		var onUncached corev1.Secret
		if err := uncached.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &onUncached); err != nil {
			t.Errorf("Secret %q was not written through SecretClient: %v — a tenant-namespace Secret written on the cached client is invisible to the operator in production", name, err)
		}
		var onCached corev1.Secret
		if err := cached.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &onCached); !apierrors.IsNotFound(err) {
			t.Errorf("Secret %q reached the CACHED client (err=%v); the Secret plane must not depend on the manager cache", name, err)
		}
	}
}

func TestPoolerSecretUsesTheUncachedSecretClient(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	const ns = "tea-secretplane"

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-plane", Namespace: ns},
		Status:     appv1alpha1.DatabaseStatus{PoolerHost: "dpg-plane-pooler." + ns + ".svc"},
	}
	// CNPG's application Secret — the source the pooler Secret projects from. It
	// lives beside the Database, so it too is only reachable uncached.
	source := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-plane-app", Namespace: ns},
		Data: map[string][]byte{
			"username": []byte("app"),
			"password": []byte("pw"),
			"dbname":   []byte("appdb"),
		},
	}
	cached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	uncached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(source).Build()

	r := &DatabaseReconciler{Client: cached, Scheme: scheme, SecretClient: uncached}
	ctx := context.Background()

	ok, err := r.reconcilePoolerConnectionSecret(ctx, db)
	if err != nil || !ok {
		t.Fatalf("reconcilePoolerConnectionSecret: ok=%v err=%v — the CNPG source Secret was not found on the uncached client", ok, err)
	}

	var projected corev1.Secret
	if err := uncached.Get(ctx, client.ObjectKey{Namespace: ns, Name: "dpg-plane-pooler-app"}, &projected); err != nil {
		t.Fatalf("pooler Secret was not written through SecretClient: %v", err)
	}
	if len(projected.Data["uri"]) == 0 {
		t.Error("pooler Secret carries no uri")
	}
	var onCached corev1.Secret
	if err := cached.Get(ctx, client.ObjectKey{Namespace: ns, Name: "dpg-plane-pooler-app"}, &onCached); !apierrors.IsNotFound(err) {
		t.Errorf("pooler Secret reached the CACHED client (err=%v)", err)
	}

	// Delete follows the same plane, or a workspace teardown would leave the
	// projected credential behind in a namespace the operator cannot see.
	if err := r.deletePoolerConnectionSecret(ctx, db); err != nil {
		t.Fatalf("deletePoolerConnectionSecret: %v", err)
	}
	if err := uncached.Get(ctx, client.ObjectKey{Namespace: ns, Name: "dpg-plane-pooler-app"}, &projected); !apierrors.IsNotFound(err) {
		t.Errorf("pooler Secret survived delete on the uncached client (err=%v)", err)
	}
}

// TestSecretClientFallsBackToTheCachedClient pins the nil-SecretClient contract
// the existing tests and embedders rely on: without one wired, behavior is
// exactly as before. Otherwise every test constructing a bare reconciler would
// silently start writing Secrets nowhere.
func TestSecretClientFallsBackToTheCachedClient(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()

	if got := (&KeyValueReconciler{Client: cl}).secretClient(); got != cl {
		t.Error("KeyValueReconciler.secretClient() did not fall back to the cached client")
	}
	if got := (&DatabaseReconciler{Client: cl}).secretClient(); got != cl {
		t.Error("DatabaseReconciler.secretClient() did not fall back to the cached client")
	}
}

// --- ADR043 D8.4: per-tenant backup transport (w7/m77/t004) ---

// TestTenantBackupStoreProjectsCredentialAndObjectStore pins that a Database in
// a tenant namespace gets both halves of the backup transport there.
//
// Both are namespaced and GitOps installs exactly one of each, so without this
// projection the Cluster comes up referencing a barmanObjectName that does not
// resolve — and CNPG reports that as "backups not configured" rather than as an
// error, i.e. a Postgres that looks healthy and archives nothing.
func TestTenantBackupStoreProjectsCredentialAndObjectStore(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	scheme.AddKnownTypeWithName(barmanCloudObjectStoreGVK, &unstructured.Unstructured{})
	const src, tenant = "default", "tea-backup"

	sourceStore := &unstructured.Unstructured{}
	sourceStore.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	sourceStore.SetName(tenantBackupObjectStoreName)
	sourceStore.SetNamespace(src)
	if err := unstructured.SetNestedMap(sourceStore.Object, map[string]any{
		"configuration":   map[string]any{"destinationPath": "s3://bex-tfstate/postgres"},
		"retentionPolicy": "30d",
	}, "spec"); err != nil {
		t.Fatal(err)
	}
	credential := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "bex-db-backup-s3", Namespace: src},
		Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("k"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sourceStore).Build()
	secretCl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(credential).Build()
	r := &DatabaseReconciler{
		Client: cl, Scheme: scheme, SecretClient: secretCl, BackupSourceNamespace: src,
		Backup: BackupStore{
			DestinationPath: "s3://bex-tfstate/postgres",
			EndpointURL:     "https://s3.example.test",
			S3Secret:        "bex-db-backup-s3",
		},
	}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-bk", Namespace: tenant}}
	ctx := context.Background()
	if _, err := r.reconcileTenantBackupStore(ctx, db); err != nil {
		t.Fatalf("reconcileTenantBackupStore: %v", err)
	}

	var projectedSecret corev1.Secret
	if err := secretCl.Get(ctx, client.ObjectKey{Namespace: tenant, Name: "bex-db-backup-s3"}, &projectedSecret); err != nil {
		t.Fatalf("credential not projected into the tenant namespace: %v", err)
	}
	if string(projectedSecret.Data["AWS_ACCESS_KEY_ID"]) != "k" {
		t.Error("projected credential lost its data")
	}

	projectedStore := &unstructured.Unstructured{}
	projectedStore.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	if err := cl.Get(ctx, client.ObjectKey{Namespace: tenant, Name: tenantBackupObjectStoreName}, projectedStore); err != nil {
		t.Fatalf("ObjectStore not projected into the tenant namespace: %v", err)
	}
	// The spec is copied, not rebuilt from env — retention and destination stay
	// single-sourced in GitOps. A rebuilt spec would be a second place for the
	// backup policy to drift, discovered only at restore time.
	retention, _, _ := unstructured.NestedString(projectedStore.Object, "spec", "retentionPolicy")
	if retention != "30d" {
		t.Errorf("projected ObjectStore retentionPolicy = %q, want the source's 30d", retention)
	}
	// Defaults on the tenant copy must not cause another spec PUT, while a
	// source policy withdrawal must still propagate. Count both secret and
	// ObjectStore writes so the entire backup projection has to converge.
	if err := unstructured.SetNestedField(projectedStore.Object, int64(2), "spec", "configuration", "wal", "maxParallel"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, projectedStore); err != nil {
		t.Fatal(err)
	}
	recorder := &writeRecorder{Client: cl}
	secretRecorder := &writeRecorder{Client: secretCl}
	r.Client, r.SecretClient = recorder, secretRecorder
	if _, err := r.reconcileTenantBackupStore(ctx, db); err != nil {
		t.Fatal(err)
	}
	if len(recorder.writes) != 0 || len(secretRecorder.writes) != 0 {
		t.Fatalf("redundant backup projection writes: %v %v", recorder.writes, secretRecorder.writes)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(sourceStore), sourceStore); err != nil {
		t.Fatal(err)
	}
	unstructured.RemoveNestedField(sourceStore.Object, "spec", "retentionPolicy")
	if err := cl.Update(ctx, sourceStore); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reconcileTenantBackupStore(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(projectedStore), projectedStore); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := unstructured.NestedFieldNoCopy(projectedStore.Object, "spec", "retentionPolicy"); found {
		t.Fatal("withdrawn source retention policy lingered in tenant ObjectStore")
	}
	// No ownerReference: the store is shared by every Database in the namespace,
	// so binding it to one would delete it when that one goes away and silently
	// break every sibling's archiving.
	if len(projectedStore.GetOwnerReferences()) != 0 {
		t.Errorf("projected ObjectStore carries ownerReferences %+v; it is namespace-shared and must outlive any single Database",
			projectedStore.GetOwnerReferences())
	}
	projectedSecret.Annotations = map[string]string{tenantBackupOwner: tenant}
	projectedSecret.Data[backupAccessKey] = []byte("workspace-key")
	if err := secretCl.Update(ctx, &projectedSecret); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reconcileTenantBackupStore(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := secretCl.Get(ctx, client.ObjectKeyFromObject(&projectedSecret), &projectedSecret); err != nil {
		t.Fatal(err)
	}
	if string(projectedSecret.Data[backupAccessKey]) != "workspace-key" {
		t.Fatal("a normal datastore reconcile replaced a workspace backup key with the shared key")
	}
}

// TestTenantBackupStoreIsNoOpInTheSourceNamespace pins the byte-identical
// pre-D8 path: a Database already beside the originals needs no projection, and
// a single-namespace deployment (BackupSourceNamespace empty) must not start
// writing objects it never wrote before.
func TestTenantBackupStoreIsNoOpInTheSourceNamespace(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	scheme.AddKnownTypeWithName(barmanCloudObjectStoreGVK, &unstructured.Unstructured{})
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	r := &DatabaseReconciler{
		Client: cl, Scheme: scheme, SecretClient: cl,
		Backup: BackupStore{DestinationPath: "s3://x", EndpointURL: "https://e", S3Secret: "sec"},
	}
	ctx := context.Background()

	// Source namespace unset (single-namespace deployment).
	if _, err := r.reconcileTenantBackupStore(ctx, &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "default"},
	}); err != nil {
		t.Fatalf("unset BackupSourceNamespace must be a no-op, got: %v", err)
	}
	// Source namespace equal to the Database's own.
	r.BackupSourceNamespace = "default"
	if _, err := r.reconcileTenantBackupStore(ctx, &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-b", Namespace: "default"},
	}); err != nil {
		t.Fatalf("same-namespace Database must be a no-op, got: %v", err)
	}
	var secrets corev1.SecretList
	if err := cl.List(ctx, &secrets); err != nil {
		t.Fatal(err)
	}
	if len(secrets.Items) != 0 {
		t.Errorf("no-op path wrote %d Secrets", len(secrets.Items))
	}
}

// TestKeyValueTenantBackupCredentialProjected is the KeyValue half: its backup
// CronJob mounts the credential by name from its own namespace, so without the
// projection every nightly run fails at mount time — a backup that is scheduled
// forever and never produces a snapshot.
func TestKeyValueTenantBackupCredentialProjected(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	const src, tenant = "default", "tea-backup"

	// scripts/backup-s3-credentials.sh labels the source too.
	credential := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "bex-kv-backup-s3", Namespace: src,
			Labels: map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount}},
		Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("k")},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	secretCl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(credential).Build()
	r := &KeyValueReconciler{
		Client: cl, Scheme: scheme, SecretClient: secretCl, BackupSourceNamespace: src,
		Backup: BackupStore{DestinationPath: "s3://x", EndpointURL: "https://e", S3Secret: "bex-kv-backup-s3"},
	}
	ctx := context.Background()
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-bk", Namespace: tenant}}
	if _, err := r.reconcileTenantBackupCredential(ctx, kv); err != nil {
		t.Fatalf("reconcileTenantBackupCredential: %v", err)
	}
	var projected corev1.Secret
	if err := secretCl.Get(ctx, client.ObjectKey{Namespace: tenant, Name: "bex-kv-backup-s3"}, &projected); err != nil {
		t.Fatalf("KeyValue backup credential not projected: %v", err)
	}
	if string(projected.Data["AWS_ACCESS_KEY_ID"]) != "k" {
		t.Fatalf("the projected credential holds %q, want the source's key", projected.Data)
	}
}

func TestLastTenantDatastoreRemovesOnlyItsProjectedBackupResources(t *testing.T) {
	ctx := context.Background()
	scheme := datastoreSecretScheme(t)
	scheme.AddKnownTypeWithName(barmanCloudObjectStoreGVK, &unstructured.Unstructured{})
	const tenant = "tea-backup-cleanup"
	objectMeta := func(name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: tenant, UID: types.UID(name),
			Labels: map[string]string{labelWorkspace: tenant}}
	}
	db := &appv1alpha1.Database{ObjectMeta: objectMeta("dpg-first")}
	sibling := &appv1alpha1.Database{ObjectMeta: objectMeta("dpg-sibling")}
	kv := &appv1alpha1.KeyValue{ObjectMeta: objectMeta("red-backup")}
	const dbSecretName, kvSecretName = "bex-db-backup-s3", "bex-kv-backup-s3"
	dbSecret := &corev1.Secret{ObjectMeta: objectMeta(dbSecretName)}
	kvSecret := &corev1.Secret{ObjectMeta: objectMeta(kvSecretName)}
	exportSecret := &corev1.Secret{ObjectMeta: objectMeta(TenantExportSecretName)}
	for _, secret := range []*corev1.Secret{dbSecret, kvSecret, exportSecret} {
		secret.Labels[appv1alpha1.LabelProtectedFromTenantMount] = appv1alpha1.ProtectedFromTenantMount
	}
	store := &unstructured.Unstructured{}
	store.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	store.SetNamespace(tenant)
	store.SetName(tenantBackupObjectStoreName)
	// The sources carry the label too and outlive every projected copy.
	dbSource, kvSource := dbSecret.DeepCopy(), kvSecret.DeepCopy()
	dbSource.Namespace, kvSource.Namespace = "default", "default"
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, sibling, kv, dbSecret, kvSecret, exportSecret, dbSource, kvSource, store).Build()
	databases := &DatabaseReconciler{Client: cl, BackupSourceNamespace: "default",
		Backup: BackupStore{DestinationPath: "s3://example/postgres", EndpointURL: "https://s3.example.test", S3Secret: dbSecretName}}
	keyValues := &KeyValueReconciler{Client: cl, BackupSourceNamespace: "default",
		Backup: BackupStore{DestinationPath: "s3://example/keyvalue", EndpointURL: "https://s3.example.test", S3Secret: kvSecretName}}
	assertPresent := func(object client.Object, want bool) {
		t.Helper()
		err := cl.Get(ctx, client.ObjectKeyFromObject(object), object)
		if (want && err != nil) || (!want && !apierrors.IsNotFound(err)) {
			t.Fatalf("%s presence want %t, got %v", object.GetName(), want, err)
		}
	}

	if err := databases.deleteLastTenantBackupStore(ctx, db); err != nil {
		t.Fatal(err)
	}
	assertPresent(dbSecret, true)
	assertPresent(exportSecret, true)
	assertPresent(store, true)
	if err := cl.Delete(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := databases.deleteLastTenantBackupStore(ctx, sibling); err != nil {
		t.Fatal(err)
	}
	assertPresent(dbSecret, false)
	assertPresent(exportSecret, false)
	assertPresent(store, false)
	assertPresent(kvSecret, true)
	if err := keyValues.deleteLastTenantKeyValueBackupCredential(ctx, kv); err != nil {
		t.Fatal(err)
	}
	assertPresent(kvSecret, false)
	assertPresent(dbSource, true)
	assertPresent(kvSource, true)
}

// --- Workspace backup keys: a tenant namespace never receives the shared key ---

// mintWorkspaceKey writes a workspace key into the projected Secret the way
// TenantBackupCredentials does.
func mintWorkspaceKey(t *testing.T, cl client.Client, namespace, name string) {
	t.Helper()
	var secret corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, &secret); err != nil {
		t.Fatal(err)
	}
	if err := (&TenantBackupCredentials{Client: cl}).projectKey(context.Background(),
		backupIAMUser{name: namespace, secrets: []corev1.Secret{secret}}, "workspace-key", "workspace-secret", "", false); err != nil {
		t.Fatal(err)
	}
}

// kicked drains the minter's kick queue: each workspace once, as the minter
// takes it, however many of its Secrets wait.
func kicked(minter *TenantBackupCredentials) []string {
	var workspaces []string
	for queue := minter.kickQueue(); len(queue) > 0; {
		if workspace := <-queue; !slices.Contains(workspaces, workspace) {
			workspaces = append(workspaces, workspace)
		}
	}
	return workspaces
}

// TestProjectionNeverCopiesSharedBytes: with workspace keys required, a new
// projection holds no key and asks the minter for one; a shared copy from
// before is neither spread nor stripped; a workspace key is kept.
func TestProjectionNeverCopiesSharedBytes(t *testing.T) {
	const src, tenant, name = "default", "tea-00000000000000000002", "backup-s3"
	shared := map[string][]byte{backupAccessKey: []byte("shared-key"), backupSecretKey: []byte("shared-secret")}
	scheme := datastoreSecretScheme(t)
	scheme.AddKnownTypeWithName(barmanCloudObjectStoreGVK, &unstructured.Unstructured{})
	sourceStore := &unstructured.Unstructured{}
	sourceStore.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	sourceStore.SetNamespace(src)
	sourceStore.SetName(tenantBackupObjectStoreName)
	if err := unstructured.SetNestedField(sourceStore.Object, "30d", "spec", "retentionPolicy"); err != nil {
		t.Fatal(err)
	}
	store := BackupStore{DestinationPath: "s3://x", EndpointURL: "https://e", S3Secret: name}

	for _, kind := range []string{datastoreKindDatabase, datastoreKindKeyValue} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sourceStore.DeepCopy(),
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name}, Data: shared}).Build()
			minter := &TenantBackupCredentials{}
			var conditions *[]metav1.Condition
			project := func() backupKey {
				t.Helper()
				var key backupKey
				var err error
				if kind == datastoreKindDatabase {
					db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: tenant}}
					key, err = (&DatabaseReconciler{Client: cl, SecretClient: cl, BackupSourceNamespace: src,
						Backup: store, WorkspaceBackupKeys: minter}).reconcileTenantBackupStore(ctx, db)
					conditions = &db.Status.Conditions
				} else {
					kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-a", Namespace: tenant}}
					key, err = (&KeyValueReconciler{Client: cl, SecretClient: cl, BackupSourceNamespace: src,
						Backup: store, WorkspaceBackupKeys: minter}).reconcileTenantBackupCredential(ctx, kv)
					conditions = &kv.Status.Conditions
				}
				if err != nil {
					t.Fatal(err)
				}
				return key
			}
			projected := func() corev1.Secret {
				t.Helper()
				var secret corev1.Secret
				if err := cl.Get(ctx, client.ObjectKey{Namespace: tenant, Name: name}, &secret); err != nil {
					t.Fatal(err)
				}
				return secret
			}

			if key := project(); key != backupKeyPending {
				t.Fatalf("a new projection holds %v, want backupKeyPending", key)
			}
			secret := projected()
			if len(secret.Data) != 0 {
				t.Fatalf("a new projection carries data %v; the shared key must never enter %s", slices.Collect(maps.Keys(secret.Data)), tenant)
			}
			if secret.Labels[execution.LabelProtectedFromTenantMount] != execution.ProtectedFromTenantMount {
				t.Fatal("the projected Secret lost its protected-from-tenant-mount label")
			}
			if c := meta.FindStatusCondition(*conditions, conditionWorkspaceBackupCredential); c == nil ||
				c.Status != metav1.ConditionFalse || c.Reason != reasonWorkspaceKeyPending {
				t.Fatalf("condition %+v, want False/%s", c, reasonWorkspaceKeyPending)
			}
			if got := kicked(minter); !slices.Equal(got, []string{tenant}) {
				t.Fatalf("kicked %v, want [%s]", got, tenant)
			}
			// The shared key is not needed, so its absence changes nothing.
			if err := cl.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name}}); err != nil {
				t.Fatal(err)
			}
			if key := project(); key != backupKeyPending {
				t.Fatalf("still unminted: %v, want backupKeyPending", key)
			}
			if got := kicked(minter); !slices.Equal(got, []string{tenant}) {
				t.Fatalf("each waiting pass kicks again: kicked %v, want [%s]", got, tenant)
			}

			mintWorkspaceKey(t, cl, tenant, name)
			if kind == datastoreKindDatabase {
				// The exports' Secret waits beside it, ahead of the first export.
				mintWorkspaceKey(t, cl, tenant, TenantExportSecretName)
			}
			if key := project(); key != backupKeyWorkspace {
				t.Fatalf("after minting: %v, want backupKeyWorkspace", key)
			}
			if string(projected().Data[backupAccessKey]) != "workspace-key" {
				t.Fatal("a datastore reconcile replaced the workspace key")
			}
			if got := kicked(minter); len(got) != 0 {
				t.Fatalf("a datastore holding its key kicked the minter for %v", got)
			}

			// A copy of the shared key from before workspace keys were required
			// keeps a running datastore archiving until the minter replaces it.
			legacy := projected()
			legacy.Annotations = nil
			legacy.Data = shared
			if err := cl.Update(ctx, &legacy); err != nil {
				t.Fatal(err)
			}
			if key := project(); key != backupKeyShared {
				t.Fatalf("a shared copy from before reads %v, want backupKeyShared", key)
			}
			if string(projected().Data[backupAccessKey]) != "shared-key" {
				t.Fatal("the projection stripped a running datastore's key")
			}
		})
	}
}

// TestDatabaseWaitsForItsWorkspaceBackupKey: a new paid Database creates no
// Cluster until its workspace's key exists, and records why, then starts with
// the backup store once it does.
func TestDatabaseWaitsForItsWorkspaceBackupKey(t *testing.T) {
	withBexOperands(t, map[string]string{})
	ctx := context.Background()
	const src, tenant, name = "default", "tea-00000000000000000003", "bex-db-backup-s3"
	scheme := datastoreSecretScheme(t)
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgDatabaseGVK, cnpgBackupGVK, cnpgScheduledBackupGVK, cnpgPoolerGVK, barmanCloudObjectStoreGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
	}
	sourceStore := &unstructured.Unstructured{}
	sourceStore.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	sourceStore.SetNamespace(src)
	sourceStore.SetName(tenantBackupObjectStoreName)
	if err := unstructured.SetNestedField(sourceStore.Object, "30d", "spec", "retentionPolicy"); err != nil {
		t.Fatal(err)
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-wait", Namespace: tenant, UID: "uid-dpg-wait",
			Labels: map[string]string{labelWorkspace: tenant}, Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{Name: "wait", Plan: "basic-256mb"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, sourceStore,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name},
			Data: map[string][]byte{backupAccessKey: []byte("shared-key"), backupSecretKey: []byte("shared-secret")}}).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	minter := &TenantBackupCredentials{}
	r := &DatabaseReconciler{Client: cl, Scheme: scheme, SecretClient: cl, BackupSourceNamespace: src,
		Backup:              BackupStore{DestinationPath: "s3://x/postgres", EndpointURL: "https://e", S3Secret: name},
		WorkspaceBackupKeys: minter, s3HTTP: &archiveStore{}}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)

	result, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.RequeueAfter != backupKeyRequeue {
		t.Fatalf("a Database waiting for its key requeues after %v, want %v", result.RequeueAfter, backupKeyRequeue)
	}
	if err := cl.Get(ctx, req.NamespacedName, cluster); !apierrors.IsNotFound(err) {
		t.Fatalf("a Cluster was created before the workspace key existed: %v", err)
	}
	var got appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	if c := meta.FindStatusCondition(got.Status.Conditions, conditionWorkspaceBackupCredential); c == nil || c.Reason != reasonWorkspaceKeyPending {
		t.Fatalf("the wait is not recorded: %+v", c)
	}
	if got.Status.Phase == appv1alpha1.DBPhaseFailed {
		t.Fatal("waiting for a key failed the Database")
	}
	if !slices.Contains(kicked(minter), tenant) {
		t.Fatal("the waiting Database did not kick the minter")
	}

	mintWorkspaceKey(t, cl, tenant, name)
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatalf("no Cluster once the key exists: %v", err)
	}
	plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins")
	if !strings.Contains(fmt.Sprint(plugins), tenantBackupObjectStoreName) {
		t.Fatalf("the Cluster does not archive to %s: plugins %v", tenantBackupObjectStoreName, plugins)
	}
}

// TestServingDatabaseStaysAvailableWhenItsBackupStoreCannotBeProjected: a
// paid Database whose Cluster already archives stays Ready, so bex-api reads
// it `available` as Render does, when its backup store cannot be projected
// again (w6/304: four serving, archiving databases read `unavailable` with
// BackupStoreUnavailable). Its Cluster keeps archiving through the copy, the
// failure is on BackupStore and retried, and a projection that works again
// clears it. A new Database still fails and gets no Cluster.
func TestServingDatabaseStaysAvailableWhenItsBackupStoreCannotBeProjected(t *testing.T) {
	ctx := context.Background()
	const src, tenant, name = "default", "tea-00000000000000000005", "bex-db-backup-s3"
	scheme := datastoreSecretScheme(t)
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgDatabaseGVK, cnpgBackupGVK, cnpgScheduledBackupGVK, cnpgPoolerGVK, barmanCloudObjectStoreGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
	}
	newSourceStore := func() *unstructured.Unstructured {
		store := &unstructured.Unstructured{}
		store.SetGroupVersionKind(barmanCloudObjectStoreGVK)
		store.SetNamespace(src)
		store.SetName(tenantBackupObjectStoreName)
		if err := unstructured.SetNestedField(store.Object, "30d", "spec", "retentionPolicy"); err != nil {
			t.Fatal(err)
		}
		return store
	}
	newDatabase := func(id string) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: tenant, UID: types.UID("uid-" + id),
				Labels: map[string]string{labelWorkspace: tenant}, Finalizers: []string{dbFinalizer}},
			Spec: appv1alpha1.DatabaseSpec{Name: id, Plan: "basic-256mb"},
		}
	}
	setup := func(db *appv1alpha1.Database, objs ...client.Object) (*DatabaseReconciler, client.Client, reconcile.Request) {
		credential := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name},
			Data: map[string][]byte{backupAccessKey: []byte("shared-key"), backupSecretKey: []byte("shared-secret")}}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(objs, db, credential)...).
			WithStatusSubresource(&appv1alpha1.Database{}).Build()
		r := &DatabaseReconciler{Client: cl, Scheme: scheme, SecretClient: cl, BackupSourceNamespace: src,
			Backup: BackupStore{DestinationPath: "s3://x/postgres", EndpointURL: "https://e", S3Secret: name},
			s3HTTP: &archiveStore{}}
		return r, cl, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)}
	}

	t.Run("a serving database", func(t *testing.T) {
		source := newSourceStore()
		r, cl, req := setup(newDatabase("dpg-serving"), source)
		reconcileDB(t, r, cl, req)
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 0)
		if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseReady {
			t.Fatalf("a healthy Cluster's Database reads %q before the store fails, want Ready", got.Status.Phase)
		}

		if err := cl.Delete(ctx, source); err != nil {
			t.Fatal(err)
		}
		result, err := r.Reconcile(ctx, req)
		if err != nil {
			t.Fatalf("a serving database's reconcile failed on its backup store: %v", err)
		}
		var got appv1alpha1.Database
		if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
			t.Fatal(err)
		}
		if got.Status.Phase != appv1alpha1.DBPhaseReady || readyReason(got) != "True/"+appv1alpha1.ReasonProvisioned {
			t.Fatalf("a serving database reads phase %q Ready %s once its backup store cannot be projected, want Ready/Provisioned",
				got.Status.Phase, readyReason(got))
		}
		c := meta.FindStatusCondition(got.Status.Conditions, conditionBackupStore)
		if c == nil || c.Status != metav1.ConditionFalse || c.Reason != appv1alpha1.ReasonBackupStoreUnavailable {
			t.Fatalf("the store failure is not recorded: %+v", c)
		}
		if !got.Status.BackupsEnabled {
			t.Error("a database archiving through its projected store reads BackupsEnabled false")
		}
		if result.RequeueAfter <= 0 || result.RequeueAfter > backupStoreRetryRequeue {
			t.Errorf("the projection is retried after %v, want within %v", result.RequeueAfter, backupStoreRetryRequeue)
		}
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
			t.Fatal(err)
		}
		if clusterArchive(cluster) == "" {
			t.Fatal("the Cluster stopped archiving because its store could not be projected again")
		}

		if err := cl.Create(ctx, newSourceStore()); err != nil {
			t.Fatal(err)
		}
		if got := reconcileDB(t, r, cl, req); meta.FindStatusCondition(got.Status.Conditions, conditionBackupStore) != nil {
			t.Fatal("BackupStore stayed False after the projection worked again")
		}
	})

	t.Run("a new database", func(t *testing.T) {
		r, cl, req := setup(newDatabase("dpg-new"))
		if _, err := r.Reconcile(ctx, req); err == nil {
			t.Fatal("a new database with no backup store to project reconciled cleanly")
		}
		var got appv1alpha1.Database
		if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
			t.Fatal(err)
		}
		if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonBackupStoreUnavailable {
			t.Fatalf("a new database reads phase %q Ready %s, want Failed/BackupStoreUnavailable", got.Status.Phase, readyReason(got))
		}
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		if err := cl.Get(ctx, req.NamespacedName, cluster); !apierrors.IsNotFound(err) {
			t.Fatalf("a Cluster was created with no backup store projected: %v", err)
		}
	})
}

// TestPendingKeyValueServesWhileItsBackupWaits: only a Key Value's backup
// waits for its workspace's key; the store itself is provisioned at once.
func TestPendingKeyValueServesWhileItsBackupWaits(t *testing.T) {
	ctx := context.Background()
	const src, tenant, name = "default", "tea-00000000000000000004", "bex-kv-backup-s3"
	scheme := keyValueBackupTestScheme(t)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-wait", Namespace: tenant, UID: "kv-wait-uid",
			Labels: map[string]string{labelWorkspace: tenant}},
		Spec: appv1alpha1.KeyValueSpec{Name: "wait", Plan: "starter"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name},
			Data: map[string][]byte{backupAccessKey: []byte("shared-key"), backupSecretKey: []byte("shared-secret")}}).
		WithStatusSubresource(&appv1alpha1.KeyValue{}, &appsv1.StatefulSet{}).Build()
	minter := &TenantBackupCredentials{}
	backup := testKeyValueBackupStore
	backup.S3Secret = name
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, SecretClient: cl, BackupSourceNamespace: src,
		Backup: backup, WorkspaceBackupKeys: minter}
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(kv)}
	cronKey := client.ObjectKey{Namespace: tenant, Name: keyValueBackupName(kv.Name)}

	var result reconcile.Result
	for range 2 { // the first pass stamps the finalizer
		var err error
		if result, err = r.Reconcile(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	if err := cl.Get(ctx, req.NamespacedName, &appsv1.StatefulSet{}); err != nil {
		t.Fatalf("a Key Value waiting for its backup key was not provisioned: %v", err)
	}
	if err := cl.Get(ctx, cronKey, &batchv1.CronJob{}); !apierrors.IsNotFound(err) {
		t.Fatalf("a backup CronJob exists before the workspace key: %v", err)
	}
	if result.RequeueAfter == 0 || result.RequeueAfter > backupKeyRequeue {
		t.Fatalf("a Key Value waiting for its backup key requeues after %v, want within %v", result.RequeueAfter, backupKeyRequeue)
	}
	if err := cl.Get(ctx, req.NamespacedName, kv); err != nil {
		t.Fatal(err)
	}
	if c := meta.FindStatusCondition(kv.Status.Conditions, conditionWorkspaceBackupCredential); c == nil || c.Reason != reasonWorkspaceKeyPending {
		t.Fatalf("the wait is not recorded: %+v", c)
	}
	if !slices.Contains(kicked(minter), tenant) {
		t.Fatal("the waiting Key Value did not kick the minter")
	}

	mintWorkspaceKey(t, cl, tenant, name)
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, cronKey, &batchv1.CronJob{}); err != nil {
		t.Fatalf("no backup CronJob once the key exists: %v", err)
	}
}

// --- ADR043 D8: the pre-deploy Job resolves linked datastore Secrets in place ---

// TestPreDeployResolvesLinkedDatastoreSecretsInPlace pins that a pre-deploy
// command can resolve the datastore link its App declares.
//
// A pre-deploy step is most often a database migration, so DATABASE_URL is
// exactly what it needs. The Job runs in the App's OWN namespace (ADR043 D8
// co-location), where the whole-Secret sources (envFromSecrets) and the
// per-variable secretKeyRefs a Blueprint's fromDatabase/fromService link
// injects all resolve natively — the earlier design ran the Job in
// BEX_BUILD_NAMESPACE and mirrored every referenced Secret across, which both
// left the Job unable to REACH the database (the tenant default-deny admits
// nothing from the build namespace) and turned a missing mirror into a
// CreateContainerConfigError with no reason attached. Co-location deletes the
// whole class: references render unchanged and nothing is copied anywhere.
func TestPreDeployResolvesLinkedDatastoreSecretsInPlace(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	const appNS, buildNS = "tea-predeploy", "bex-build"

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "forum", Namespace: appNS, Generation: 1, UID: "uid-1",
			Labels: map[string]string{labelWorkspace: "tea-ws"},
		},
		Spec: appv1alpha1.AppSpec{
			Image:            "zot.svc:5000/forum:gen-1",
			PreDeployCommand: "migrate",
			EnvFromSecrets:   []string{"evg-shared-env"},
			Env: []appv1alpha1.EnvVar{
				{Name: "PLAIN", Value: "literal"},
				{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{
					SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-forum-app", Key: "uri"},
				}},
				{Name: "REDIS_URL", ValueFrom: &appv1alpha1.EnvVarSource{
					SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "red-forum", Key: "uri"},
				}},
			},
		},
	}
	secretNames := []string{"evg-shared-env", "dpg-forum-app", "red-forum"}
	objs := make([]client.Object, 0, len(secretNames)+1)
	objs = append(objs, app)
	for _, name := range secretNames {
		objs = append(objs, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: appNS},
			Data:       map[string][]byte{"k": []byte(name)},
		})
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme, BuildNamespace: buildNS}
	ctx := context.Background()

	if _, _, err := r.reconcilePreDeploy(ctx, app, "zot.svc:5000/forum:gen-1", 3000); err != nil {
		t.Fatalf("reconcilePreDeploy: %v", err)
	}

	// The Job lands beside the App with the link references rendered unchanged —
	// they resolve in ITS namespace, which is the App's.
	var job batchv1.Job
	jobNN := client.ObjectKey{Namespace: appNS, Name: predeploy.JobName("forum", "gen-1")}
	if err := cl.Get(ctx, jobNN, &job); err != nil {
		t.Fatalf("pre-deploy Job not co-located with the App: %v", err)
	}
	container := job.Spec.Template.Spec.Containers[0]
	var gotRefs []string
	for _, e := range container.Env {
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			gotRefs = append(gotRefs, e.ValueFrom.SecretKeyRef.Name)
		}
	}
	if len(container.EnvFrom) != 1 || container.EnvFrom[0].SecretRef.Name != "evg-shared-env" {
		t.Errorf("envFrom not rendered unchanged: %v", container.EnvFrom)
	}
	if len(gotRefs) != 2 || gotRefs[0] != "dpg-forum-app" || gotRefs[1] != "red-forum" {
		t.Errorf("secretKeyRefs not rendered unchanged: %v", gotRefs)
	}

	// Nothing is mirrored into the build namespace anymore.
	var mirrored corev1.SecretList
	if err := cl.List(ctx, &mirrored, client.InNamespace(buildNS)); err != nil {
		t.Fatal(err)
	}
	if len(mirrored.Items) != 0 {
		t.Errorf("%d Secrets copied into the build namespace; co-location makes the mirror unnecessary", len(mirrored.Items))
	}
}
