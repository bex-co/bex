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
	"testing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// assertAcyclicManagedRoles verifies that every inRoles dependency in the
// projected spec.managed.roles list either refers to a built-in role
// (pg_monitor) or an earlier entry in the slice — guaranteeing both zero
// forward references (for PITR targetTimes before a role existed) and a
// strictly acyclic PostgreSQL role membership graph.
func assertAcyclicManagedRoles(t *testing.T, spec map[string]any) map[string]map[string]any {
	t.Helper()
	managed, _ := spec["managed"].(map[string]any)
	rawRoles, _ := managed["roles"].([]any)
	seen := map[string]bool{insightsMonitorRole: true}
	byName := make(map[string]map[string]any, len(rawRoles))
	for i, item := range rawRoles {
		role, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("role[%d] has unexpected type %T", i, item)
		}
		name, _ := role["name"].(string)
		if _, dup := byName[name]; dup {
			t.Fatalf("duplicate managed role %q in %v", name, rawRoles)
		}
		if inRoles, ok := role["inRoles"].([]any); ok {
			for _, dep := range inRoles {
				depName, _ := dep.(string)
				if !seen[depName] {
					t.Errorf("role %q (index %d) references %q before it is declared (cycle or forward ref) in %v", name, i, depName, rawRoles)
				}
			}
		}
		seen[name] = true
		byName[name] = role
	}
	return byName
}

// w5/m1056: managedRoles emits retired non-owner logins first (NOLOGIN, NULL
// password, no inRoles), then the create-time owner, then active additional
// users. That topological ordering keeps every PITR recovery (unrotated,
// single-rotated, multi-rotated, with duplicates in deletedUsers) strictly
// acyclic and gives the active default access to every table owned by owner
// and retired credentials.
func TestManagedRolesTopologicalOrderForRotatedRecovery(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-256mb"})
	rec := &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src", TargetTime: "2026-12-10T00:00:00Z"}

	t.Run("multi-rotated recovery retires owner and prior logins before active default", func(t *testing.T) {
		spec := cnpgClusterSpec(clusterParams{
			plan: plan, storageGB: gb, dbname: "orders_db", owner: "orders_owner",
			store: &testStore, recovery: rec,
			users:        []appv1alpha1.DatabaseUser{{Name: "cred3", SecretName: "dpg-copy-user-3", OwnerPrivileges: true}},
			deletedUsers: []string{"orders_owner", "cred1", "cred2", "reporting", "cred1"},
		})
		roles := assertAcyclicManagedRoles(t, spec)
		if len(roles) != 5 {
			t.Fatalf("role count = %d (%v), want 5 deduplicated roles", len(roles), roles)
		}
		for _, retired := range []string{"cred1", "cred2", "reporting"} {
			r := roles[retired]
			if !isRetiredRole(r) {
				t.Errorf("retired role %q = %v, want NOLOGIN + disablePassword", retired, r)
			}
			if _, hasInRoles := r["inRoles"]; hasInRoles {
				t.Errorf("retired role %q must clear inRoles, got %v", retired, r["inRoles"])
			}
		}
		owner := roles["orders_owner"]
		if !isRetiredRole(owner) {
			t.Errorf("retired owner = %v, want NOLOGIN + disablePassword", owner)
		}
		if got, _ := owner["inRoles"].([]any); !slices.Equal(got, []any{insightsMonitorRole}) {
			t.Errorf("retired owner inRoles = %v, want [%s]", owner["inRoles"], insightsMonitorRole)
		}
		def := roles["cred3"]
		if def["login"] != true || def["createdb"] != true {
			t.Errorf("active default = %v, want login:true createdb:true", def)
		}
		wantInRoles := []any{"orders_owner", "cred1", "cred2", "reporting"}
		if got, _ := def["inRoles"].([]any); !slices.Equal(got, wantInRoles) {
			t.Errorf("active default inRoles = %v, want %v", def["inRoles"], wantInRoles)
		}
	})

	t.Run("unrotated default inherits retired non-owner roles acyclically", func(t *testing.T) {
		spec := cnpgClusterSpec(clusterParams{
			plan: plan, storageGB: gb, dbname: "orders_db", owner: "orders_owner",
			store: &testStore, recovery: rec,
			deletedUsers: []string{"old_rot", "reporting", "old_rot"},
		})
		roles := assertAcyclicManagedRoles(t, spec)
		if len(roles) != 3 {
			t.Fatalf("role count = %d (%v), want 3", len(roles), roles)
		}
		owner := roles["orders_owner"]
		if owner["login"] != true || owner["createdb"] != true {
			t.Errorf("active owner = %v, want login:true createdb:true", owner)
		}
		wantInRoles := []any{insightsMonitorRole, "old_rot", "reporting"}
		if got, _ := owner["inRoles"].([]any); !slices.Equal(got, wantInRoles) {
			t.Errorf("active owner inRoles = %v, want %v", owner["inRoles"], wantInRoles)
		}
		for _, retired := range []string{"old_rot", "reporting"} {
			if !isRetiredRole(roles[retired]) {
				t.Errorf("retired role %q = %v", retired, roles[retired])
			}
			if _, hasInRoles := roles[retired]["inRoles"]; hasInRoles {
				t.Errorf("retired role %q must have no inRoles: %v", retired, roles[retired])
			}
		}
	})
}

// w5/m1056: a recovered rotated database (Provisioned == false, DefaultUser != "")
// must NOT report Ready/available or stamp the retired owner's "-app" Secret on
// status.secretName while CloudNativePG has not yet reconciled spec.defaultUser.
// Once CNPG reconciles defaultUser at its Secret's resourceVersion, Reconcile
// projects the default connection Secret, stamps status.secretName, and only
// then transitions to Ready (available).
func TestRecoveredRotatedDatabaseHoldsReadyUntilDefaultCredentialReconciled(t *testing.T) {
	ctx := context.Background()
	scheme := datastoreSecretScheme(t)
	for _, gvk := range []struct{ group, version, kind string }{
		{cnpgClusterGVK.Group, cnpgClusterGVK.Version, cnpgClusterGVK.Kind},
		{cnpgBackupGVK.Group, cnpgBackupGVK.Version, cnpgBackupGVK.Kind},
		{cnpgScheduledBackupGVK.Group, cnpgScheduledBackupGVK.Version, cnpgScheduledBackupGVK.Kind},
		{cnpgPoolerGVK.Group, cnpgPoolerGVK.Version, cnpgPoolerGVK.Kind},
		{cnpgDatabaseGVK.Group, cnpgDatabaseGVK.Version, cnpgDatabaseGVK.Kind},
		{barmanCloudObjectStoreGVK.Group, barmanCloudObjectStoreGVK.Version, barmanCloudObjectStoreGVK.Kind},
	} {
		scheme.AddKnownTypeWithName(cnpgClusterGVK.GroupVersion().WithKind(gvk.kind), &unstructured.Unstructured{})
		if gvk.group != cnpgClusterGVK.Group {
			scheme.AddKnownTypeWithName(barmanCloudObjectStoreGVK.GroupVersion().WithKind(gvk.kind), &unstructured.Unstructured{})
		}
	}

	const ns = "default"
	const dbName = "dpg-rec-rot"
	userSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: dbName + "-user-fresh", Namespace: ns, ResourceVersion: "42"},
		Type:       corev1.SecretTypeBasicAuth,
		Data:       map[string][]byte{"username": []byte("cred2"), "password": []byte("freshpw32chars")},
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: dbName, Namespace: ns, Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{
			Name:         "restored",
			Plan:         "free",
			Version:      "18",
			DatabaseName: "orders_db",
			DatabaseUser: "orders_owner",
			DefaultUser:  "cred2",
			Users: []appv1alpha1.DatabaseUser{
				{Name: "cred2", SecretName: userSecret.Name, OwnerPrivileges: true},
			},
			DeletedUsers: []string{"orders_owner", "cred1", "reporting"},
			Recovery:     &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src", TargetTime: "2026-12-10T00:00:00Z"},
		},
	}
	// Pre-create a restored primary Cluster whose restore Job already settled
	// (readyInstances: 1, healthy phase) but whose managedRolesStatus has NOT
	// yet reconciled cred2.
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": dbName, "namespace": ns},
		"spec": map[string]any{
			"instances": int64(1),
			"bootstrap": map[string]any{"recovery": map[string]any{
				"source": recoverySource, "database": "orders_db", "owner": "orders_owner",
			}},
		},
		"status": map[string]any{
			"phase":          "Cluster in healthy state",
			"readyInstances": int64(1),
			"managedRolesStatus": map[string]any{
				"byStatus": map[string]any{"reconciled": []any{"orders_owner"}},
			},
		},
	}}
	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: dbName + "-app", Namespace: ns},
		Type:       corev1.SecretTypeBasicAuth,
		Data: map[string][]byte{
			"username": []byte("orders_owner"),
			"password": []byte("retiredownerpw"),
			"dbname":   []byte("orders_db"),
			"uri":      []byte("postgresql://orders_owner:retiredownerpw@" + dbName + "-rw." + ns + ".svc:5432/orders_db"),
		},
	}
	appDB := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Database",
		"metadata":   map[string]any{"name": applicationDatabaseName(db), "namespace": ns},
		"status":     map[string]any{"applied": true},
	}}
	ready := true
	endpointSlice := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dbName + "-rw-slice",
			Namespace: ns,
			Labels:    map[string]string{discoveryv1.LabelServiceName: dbName + "-" + cnpgReadWrite},
		},
		AddressType: discoveryv1.AddressTypeIPv4,
		Endpoints:   []discoveryv1.Endpoint{{Addresses: []string{"10.0.0.1"}, Conditions: discoveryv1.EndpointConditions{Ready: &ready}}},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithStatusSubresource(&appv1alpha1.Database{}).
		WithObjects(db, cluster, appDB, appSecret, userSecret, endpointSlice).Build()
	r := &DatabaseReconciler{
		Client:       cl,
		SecretClient: cl,
		Scheme:       scheme,
		Backup:       testStore,
	}
	serveArchives(t, r)
	req := reconcile.Request{NamespacedName: client.ObjectKeyFromObject(db)}

	// Pass 1: primary is up, but CNPG has not reconciled cred2 yet.
	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatalf("pass 1 Reconcile: %v", err)
	}
	if res.RequeueAfter != defaultCredentialRequeue {
		t.Fatalf("pass 1 RequeueAfter = %v, want %v", res.RequeueAfter, defaultCredentialRequeue)
	}
	var got appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || got.Status.Provisioned {
		t.Fatalf("pass 1 phase=%q provisioned=%v, want Provisioning/false until cred2 reconciles", got.Status.Phase, got.Status.Provisioned)
	}
	if len(got.Status.Conditions) == 0 || got.Status.Conditions[0].Message != "waiting for CloudNativePG to reconcile the default credential" {
		t.Fatalf("pass 1 conditions = %+v, want Ready held for default credential", got.Status.Conditions)
	}
	if got.Status.SecretName != "" {
		t.Fatalf("pass 1 status.secretName = %q, want empty (must not expose retired -app Secret)", got.Status.SecretName)
	}
	assertDefaultSecretMissing(t, cl, ns, dbName+"-default-fresh-app")

	// Verify the projected Cluster keeps bootstrap.recovery.owner == orders_owner
	// and an acyclic managed.roles graph with cred2 active and others retired.
	liveCluster := &unstructured.Unstructured{}
	liveCluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, liveCluster); err != nil {
		t.Fatal(err)
	}
	specMap, _, _ := unstructured.NestedMap(liveCluster.Object, "spec")
	recOwner, _, _ := unstructured.NestedString(specMap, "bootstrap", "recovery", "owner")
	if recOwner != "orders_owner" {
		t.Fatalf("bootstrap.recovery.owner = %q, want orders_owner", recOwner)
	}
	assertAcyclicManagedRoles(t, specMap)

	// Pass 2: CNPG finishes reconciling cred2 with userSecret's ResourceVersion.
	var storedUser corev1.Secret
	if err := cl.Get(ctx, client.ObjectKeyFromObject(userSecret), &storedUser); err != nil {
		t.Fatal(err)
	}
	setClusterManagedRolesStatus(t, cl, req.NamespacedName, []any{"orders_owner", "cred1", "reporting", "cred2"}, map[string]any{
		"cred2": map[string]any{"resourceVersion": storedUser.ResourceVersion, "transactionID": int64(2)},
	})
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("pass 2 Reconcile: %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &got); err != nil {
		t.Fatal(err)
	}
	wantSecret := dbName + "-default-fresh-app"
	if got.Status.SecretName != wantSecret || got.Status.SecretName != got.ConnectionSecretName() {
		t.Fatalf("pass 2 status.secretName = %q, want %q", got.Status.SecretName, wantSecret)
	}
	if got.Status.Phase != appv1alpha1.DBPhaseReady || !got.Status.Provisioned {
		t.Fatalf("pass 2 phase=%q provisioned=%v conditions=%+v, want Ready/true", got.Status.Phase, got.Status.Provisioned, got.Status.Conditions)
	}
	assertDefaultSecretCreds(t, cl, ns, wantSecret, "cred2", "freshpw32chars", "")
}
