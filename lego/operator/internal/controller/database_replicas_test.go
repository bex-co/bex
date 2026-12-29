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
	"reflect"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const replicaDB = "dpg-d4replicastest000000"

// replicaPrimary is a live primary Cluster of a basic-1gb Database, projected
// by cnpgClusterSpec, running PostgreSQL major with ready instances.
func replicaPrimary(t *testing.T, db *appv1alpha1.Database, ready int64, major int64) *unstructured.Unstructured {
	t.Helper()
	plan, _ := resolvePlan(db.Spec)
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 10, version: "18", dbname: "app", owner: "app",
		highAvailability: db.Spec.HighAvailability, serverAltDNSNames: databaseServerAltDNSNames(db, "db.example")})
	cluster := &unstructured.Unstructured{Object: map[string]any{"spec": spec, "status": map[string]any{
		"readyInstances": ready, "phase": "Cluster in healthy state",
		"pgDataImageInfo": map[string]any{"majorVersion": major},
	}}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName(db.Name)
	cluster.SetNamespace(db.Namespace)
	return cluster
}

func replicaFixture(t *testing.T, db *appv1alpha1.Database) (*DatabaseReconciler, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgPoolerGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
	}
	withStatus := &unstructured.Unstructured{}
	withStatus.SetGroupVersionKind(cnpgClusterGVK)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).WithStatusSubresource(withStatus).Build()
	return &DatabaseReconciler{Client: cl, Scheme: scheme, DBDomain: "db.example"}, cl
}

func liveObject(t *testing.T, cl client.Client, gvk schema.GroupVersionKind, namespace, name string) (*unstructured.Unstructured, bool) {
	t.Helper()
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(gvk)
	err := cl.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, o)
	if apierrors.IsNotFound(err) {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return o, true
}

// TestReadReplicaClusterSpec (w6/m467): a replica is one instance of its own
// that streams from the primary, with the primary's image, plan, storage and
// settings, its own Service, and a certificate that chains to the root its
// clients already trust for the primary.
func TestReadReplicaClusterSpec(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Public: true, Pooler: true, HighAvailability: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	primary, _, _ := unstructured.NestedMap(replicaPrimary(t, db, 2, 18).Object, "spec")
	monitoring := map[string]any{"customQueriesConfigMap": []any{map[string]any{"name": db.Name + "-monitoring", cnpgSelectorKey: postgresMonitoringKey}}}
	primary["monitoring"] = monitoring
	public := readReplicaPublicNames(db, "db.example", "a")
	if want := []string{replicaDB + "-ro-a.db.example", replicaDB + "-rp-a.db.example"}; !reflect.DeepEqual(public, want) {
		t.Fatalf("replica public names = %v, want %v", public, want)
	}
	spec := readReplicaClusterSpec(db, "a", primary, public)

	for _, tc := range []struct {
		path []string
		want any
	}{
		{[]string{"instances"}, int64(1)},
		{[]string{"enablePDB"}, false},
		{[]string{"replica", "enabled"}, true},
		{[]string{"replica", "source"}, readReplicaSourceName},
		{[]string{"bootstrap", "pg_basebackup", "source"}, readReplicaSourceName},
		{[]string{"priorityClassName"}, appv1alpha1.DatastorePriorityClassName},
		{[]string{"imageName"}, primary["imageName"]},
		{[]string{"storage"}, primary["storage"]},
		{[]string{"resources"}, primary["resources"]},
		{[]string{"monitoring"}, monitoring},
		{[]string{"postgresql", "parameters", "max_connections"}, "103"},
		{[]string{"certificates", "serverCASecret"}, replicaDB + "-ca"},
		{[]string{"certificates", "serverAltDNSNames"}, stringsAsAny(public)},
	} {
		got, _, _ := unstructured.NestedFieldNoCopy(spec, tc.path...)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v = %#v, want %#v", tc.path, got, tc.want)
		}
	}
	if _, has := spec["plugins"]; has {
		t.Error("replica spec carries the primary's WAL archiver")
	}
	if _, has, _ := unstructured.NestedFieldNoCopy(spec, "managed", "roles"); has {
		t.Error("replica spec carries the primary's managed roles, which a replica cannot apply")
	}
	if _, has, _ := unstructured.NestedFieldNoCopy(spec, "affinity", "enablePodAntiAffinity"); has {
		t.Error("replica spec carries the primary's HA affinity")
	}
	away, _, _ := unstructured.NestedSlice(spec, "affinity", "additionalPodAntiAffinity", "preferredDuringSchedulingIgnoredDuringExecution")
	if len(away) != 1 {
		t.Fatalf("replica anti-affinity = %v", away)
	}
	if got, _, _ := unstructured.NestedString(away[0].(map[string]any), "podAffinityTerm", "labelSelector", "matchLabels", cnpgClusterLabel); got != replicaDB {
		t.Errorf("replica prefers a node away from %q, want the primary's %q", got, replicaDB)
	}
	preload, _, _ := unstructured.NestedFieldNoCopy(spec, "postgresql", "shared_preload_libraries")
	if want, _, _ := unstructured.NestedFieldNoCopy(primary, "postgresql", "shared_preload_libraries"); !reflect.DeepEqual(preload, want) {
		t.Errorf("shared_preload_libraries = %v, want the primary's %v", preload, want)
	}
	sources, _, _ := unstructured.NestedSlice(spec, "externalClusters")
	wantSource := map[string]any{
		"name": readReplicaSourceName,
		"connectionParameters": map[string]any{
			"host": replicaDB + "-rw.tea-a.svc", "user": "streaming_replica", "dbname": "postgres", "sslmode": "verify-ca",
			"application_name": appv1alpha1.ReadReplicaClusterName(replicaDB, "a"),
		},
		"sslKey":      map[string]any{"name": replicaDB + "-replication", "key": "tls.key"},
		"sslCert":     map[string]any{"name": replicaDB + "-replication", "key": "tls.crt"},
		"sslRootCert": map[string]any{"name": replicaDB + "-ca", "key": "ca.crt"},
	}
	if len(sources) != 1 || !reflect.DeepEqual(sources[0], wantSource) {
		t.Errorf("externalClusters = %#v, want %#v", sources, wantSource)
	}
	services, _, _ := unstructured.NestedSlice(spec, "managed", "services", "additional")
	if len(services) != 1 {
		t.Fatalf("additional services = %v", services)
	}
	service := services[0].(map[string]any)
	name, _, _ := unstructured.NestedString(service, "serviceTemplate", "metadata", "name")
	if service["selectorType"] != "rw" || name != replicaDB+"-ro-a" {
		t.Errorf("replica Service = %v, want %s on the designated primary", service, replicaDB+"-ro-a")
	}

	// A public database's issued certificate names every replica, so the
	// replica serves it, and streams verifying that certificate's root.
	if err := unstructured.SetNestedField(primary, map[string]any{
		"serverTLSSecret": databasePublicTLSName(db), "serverCASecret": databasePublicCAName(db),
	}, "certificates"); err != nil {
		t.Fatal(err)
	}
	spec = readReplicaClusterSpec(db, "a", primary, public)
	if got := spec["certificates"]; !reflect.DeepEqual(got, map[string]any{
		"serverTLSSecret": databasePublicTLSName(db), "serverCASecret": databasePublicCAName(db),
	}) {
		t.Errorf("certificates with an issued certificate = %v", got)
	}
	if got, _, _ := unstructured.NestedString(spec, "externalClusters"); got != "" {
		t.Fatal("externalClusters is not a list")
	}
	sources, _, _ = unstructured.NestedSlice(spec, "externalClusters")
	if root, _, _ := unstructured.NestedString(sources[0].(map[string]any), "sslRootCert", "name"); root != databasePublicCAName(db) {
		t.Errorf("streaming verifies %q, want the issued certificate's root %q", root, databasePublicCAName(db))
	}
}

// TestReadReplicaNamesThePrimarysDatabase (w6/m871): a replica's bootstrap
// names the application database and owner its copy of the primary holds, so
// its metrics exporter connects to a database that exists. Left out, CNPG
// defaulted both to `app` and every default query failed on the replica, so
// it reported no replication lag.
func TestReadReplicaNamesThePrimarysDatabase(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	plan, _ := resolvePlan(db.Spec)
	for _, tc := range []struct {
		name    string
		primary clusterParams
	}{
		{"initdb", clusterParams{plan: plan, storageGB: 10, dbname: "dpg_x", owner: "dpg_x_user"}},
		{"restored", clusterParams{plan: plan, storageGB: 10, dbname: "dpg_x", owner: "dpg_x_user",
			store: &testStore, recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := readReplicaClusterSpec(db, "a", cnpgClusterSpec(tc.primary), nil)
			got, _, _ := unstructured.NestedMap(spec, "bootstrap", "pg_basebackup")
			want := map[string]any{"source": readReplicaSourceName, bootstrapDatabase: "dpg_x", bootstrapOwner: "dpg_x_user"}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("bootstrap.pg_basebackup = %v, want %v", got, want)
			}
		})
	}
}

// TestReadReplicaSourceSettles: a replica is cloned only from a primary that
// serves and runs the major its spec names.
func TestReadReplicaSourceSettles(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ready     int64
		major     int64
		phase     string
		version   string
		suspended bool
		want      bool
	}{
		{"serving", 1, 18, "Cluster in healthy state", "18", false, true},
		{"provisioning", 0, 18, "Setting up primary", "18", false, false},
		{"major unknown", 1, 0, "Cluster in healthy state", "", false, false},
		{"upgrade running", 1, 17, "Upgrading Postgres major version", "18", false, false},
		{"upgrade accepted, not started", 1, 17, "Cluster in healthy state", "18", false, false},
		// pg_upgrade succeeded and the primary already carries the target's
		// settings (pendingUpgradeSource), but its instance is not up yet.
		{"upgraded, target instance starting", 0, 18, "Waiting for the instances to become active", "18", false, false},
		{"upgraded, target instance ready", 1, 18, "Waiting for the instances to become active", "18", false, true},
		{"suspended", 1, 18, "Cluster in healthy state", "18", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Version: tc.version, Suspended: tc.suspended}}
			primary := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{
				"readyInstances": tc.ready, "phase": tc.phase, "pgDataImageInfo": map[string]any{"majorVersion": tc.major},
			}}}
			if got := readReplicaSourceOf(db, primary); got.settled != tc.want {
				t.Fatalf("settled = %v, want %v", got.settled, tc.want)
			}
		})
	}
}

// TestEachReadReplicaHasItsOwnClusterAndPooler (w6/m467): two pooled replicas
// get two replica clusters and two PgBouncers, each pool max_connections - 10
// on its own replica; a plan change rewrites both pools without rolling
// either; removing one replica leaves the other's objects untouched; turning
// pooling off removes the replicas' poolers.
func TestEachReadReplicaHasItsOwnClusterAndPooler(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, Pooler: true, HighAvailability: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 2, 18)
	plan, _ := resolvePlan(db.Spec)
	reconcile := func(plan tiers.PostgresTier) readReplicaState {
		t.Helper()
		state, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10)
		if err != nil {
			t.Fatal(err)
		}
		r.updateExternalAddressStatus(db, state)
		return state
	}

	if state := reconcile(plan); !state.provisioned || state.ready {
		t.Fatalf("state = %+v, want provisioned replicas not ready yet", state)
	}
	clusters := map[string]*unstructured.Unstructured{}
	for _, name := range []string{"a", "b"} {
		clusters[name] = assertOwnReplicaObjects(t, cl, db, name)
	}
	for i, status := range db.Status.ReadReplicaStatuses {
		name := db.Spec.ReadReplicas[i].Name
		if status.InternalHost != appv1alpha1.ReadReplicaServiceName(db.Name, name)+".tea-a.svc" ||
			status.PoolerHost != appv1alpha1.ReadReplicaPoolerName(db.Name, name)+".tea-a.svc" {
			t.Errorf("replica %s status = %+v, want its own hosts", name, status)
		}
	}

	// Ready once each replica's own instance is.
	for _, cluster := range clusters {
		if err := unstructured.SetNestedField(cluster.Object, int64(1), "status", "readyInstances"); err != nil {
			t.Fatal(err)
		}
		if err := cl.Status().Update(ctx, cluster); err != nil {
			t.Fatal(err)
		}
	}
	if state := reconcile(plan); !state.ready {
		t.Fatal("ready replica clusters did not make the replicas ready")
	}
	// A pass with nothing to change writes nothing.
	versions := map[string]string{}
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgPoolerGVK} {
		for _, name := range []string{appv1alpha1.ReadReplicaClusterName(db.Name, "a"), appv1alpha1.ReadReplicaPoolerName(db.Name, "a")} {
			if live, ok := liveObject(t, cl, gvk, db.Namespace, name); ok {
				versions[gvk.Kind+"/"+name] = live.GetResourceVersion()
			}
		}
	}
	reconcile(plan)
	for key, version := range versions {
		kind, name, _ := strings.Cut(key, "/")
		live, _ := liveObject(t, cl, cnpgClusterGVK.GroupVersion().WithKind(kind), db.Namespace, name)
		if live.GetResourceVersion() != version {
			t.Errorf("an unchanged pass rewrote %s", key)
		}
	}

	// A plan with another connection limit (w6/m332's 200) rewrites both
	// pools and only their parameters: the pod templates, whose change would
	// roll PgBouncer, stay.
	templates := map[string]any{}
	for _, name := range []string{"a", "b"} {
		pooler, _ := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, name))
		templates[name], _, _ = unstructured.NestedMap(pooler.Object, "spec", "template")
	}
	bigger := plan
	bigger.MaxConnections = 200
	reconcile(bigger)
	for _, name := range []string{"a", "b"} {
		pooler, _ := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, name))
		if got, _, _ := unstructured.NestedString(pooler.Object, "spec", "pgbouncer", "parameters", "max_db_connections"); got != "190" {
			t.Errorf("replica %s pool after the plan change = %q, want 190", name, got)
		}
		if after, _, _ := unstructured.NestedMap(pooler.Object, "spec", "template"); !reflect.DeepEqual(templates[name], after) {
			t.Errorf("a plan change rewrote replica %s's pooler template, which would roll PgBouncer", name)
		}
	}

	// Removing a leaves b's cluster and pooler exactly as they were.
	bCluster, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, appv1alpha1.ReadReplicaClusterName(db.Name, "b"))
	bPooler, _ := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, "b"))
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "b"}}
	reconcile(bigger)
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, appv1alpha1.ReadReplicaClusterName(db.Name, "a")); ok {
		t.Error("removed replica a kept its cluster")
	}
	if _, ok := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, "a")); ok {
		t.Error("removed replica a kept its pooler")
	}
	for gvk, before := range map[schema.GroupVersionKind]*unstructured.Unstructured{cnpgClusterGVK: bCluster, cnpgPoolerGVK: bPooler} {
		after, ok := liveObject(t, cl, gvk, db.Namespace, before.GetName())
		if !ok || after.GetResourceVersion() != before.GetResourceVersion() {
			t.Errorf("removing replica a touched b's %s", gvk.Kind)
		}
	}

	// Pooling off removes the replica's pooler, not its instance.
	db.Spec.Pooler = false
	reconcile(bigger)
	if _, ok := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, bPooler.GetName()); ok {
		t.Error("an unpooled database kept replica b's pooler")
	}
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, bCluster.GetName()); !ok {
		t.Error("turning pooling off removed replica b's instance")
	}

	// Removing the last replica removes what it created.
	db.Spec.ReadReplicas = nil
	reconcile(bigger)
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, bCluster.GetName()); ok {
		t.Error("removing the last replica kept its cluster")
	}
	if len(db.Status.ReadReplicaStatuses) != 0 {
		t.Errorf("statuses after removing every replica = %v", db.Status.ReadReplicaStatuses)
	}
}

// assertOwnReplicaObjects checks that replica name has its own cluster,
// Service and PgBouncer, owned and labelled by db, and returns the cluster.
func assertOwnReplicaObjects(t *testing.T, cl client.Client, db *appv1alpha1.Database, name string) *unstructured.Unstructured {
	t.Helper()
	cluster, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, appv1alpha1.ReadReplicaClusterName(db.Name, name))
	if !ok {
		t.Fatalf("replica %s has no cluster", name)
	}
	if !metav1.IsControlledBy(cluster, db) || cluster.GetLabels()[labelReadReplicaOf] != db.Name ||
		cluster.GetAnnotations()[annotationReplicaMajor] != "18" || cluster.GetAnnotations()[annotationSkipArchiveCheck] != skipArchiveCheckEnabled {
		t.Errorf("replica %s cluster metadata = %v %v %v", name, cluster.GetOwnerReferences(), cluster.GetLabels(), cluster.GetAnnotations())
	}
	service, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "managed", "services", "additional")
	if got, _, _ := unstructured.NestedString(service[0].(map[string]any), "serviceTemplate", "metadata", "name"); got != appv1alpha1.ReadReplicaServiceName(db.Name, name) {
		t.Errorf("replica %s Service = %q", name, got)
	}
	pooler, ok := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, name))
	if !ok {
		t.Fatalf("pooled replica %s has no pooler", name)
	}
	if got, _, _ := unstructured.NestedString(pooler.Object, "spec", "cluster", "name"); got != cluster.GetName() {
		t.Errorf("replica %s pooler fronts %q, want its own cluster %q", name, got, cluster.GetName())
	}
	if got, _, _ := unstructured.NestedString(pooler.Object, "spec", "pgbouncer", "parameters", "default_pool_size"); got != "90" {
		t.Errorf("replica %s pool = %q, want basic-1gb's 100 - 10", name, got)
	}
	if !metav1.IsControlledBy(pooler, db) || pooler.GetLabels()[labelReadReplicaOf] != db.Name {
		t.Errorf("replica %s pooler metadata = %v %v", name, pooler.GetOwnerReferences(), pooler.GetLabels())
	}
	return cluster
}

// TestOrphanedReadReplicaObjectsArePrunedDespiteStaleStatus (w5/m1058): a
// pass that created a replica and then lost its status write leaves no status
// for it. Removing that replica still deletes its cluster and PgBouncer, by
// label, whatever the saved statuses say.
func TestOrphanedReadReplicaObjectsArePrunedDespiteStaleStatus(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, Pooler: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 1, 18)
	plan, _ := resolvePlan(db.Spec)
	// The pass that clones both replicas never records them (its status
	// write lost to the user's next edit), so the saved statuses stay as
	// the pass before b was added left them.
	if _, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		assertOwnReplicaObjects(t, cl, db, name)
	}
	gone := func(name string) bool {
		t.Helper()
		_, cluster := liveObject(t, cl, cnpgClusterGVK, db.Namespace, appv1alpha1.ReadReplicaClusterName(db.Name, name))
		_, pooler := liveObject(t, cl, cnpgPoolerGVK, db.Namespace, appv1alpha1.ReadReplicaPoolerName(db.Name, name))
		return !cluster && !pooler
	}

	// b is removed; the statuses already name exactly what the spec asks for.
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "a"}}
	db.Status.ReadReplicaStatuses = []appv1alpha1.DatabaseReadReplicaStatus{{Name: "a",
		InternalHost: appv1alpha1.ReadReplicaServiceName(db.Name, "a") + ".tea-a.svc",
		PoolerHost:   appv1alpha1.ReadReplicaPoolerName(db.Name, "a") + ".tea-a.svc"}}
	if _, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	if !gone("b") {
		t.Fatal("removed replica b kept its cluster or pooler, billing on")
	}
	assertOwnReplicaObjects(t, cl, db, "a")

	// The last one goes with no replicas left in spec or status at all.
	db.Spec.ReadReplicas = nil
	db.Status.ReadReplicaStatuses = nil
	if _, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	if !gone("a") {
		t.Fatal("removing the last replica with no saved status kept its cluster or pooler")
	}
}

// TestARenamedReadReplicaKeepsEveryObject (w6/m1160): a replica renamed from
// "a" to "b" keeps "a" as its key, and reconciles to the very objects it had
// as "a": the same cluster, Service, Pooler, certificate names, Datadog id
// and status entry, none of them rewritten, so no instance restarts. A
// replica declared with no key reconciles as its name always did.
func TestARenamedReadReplicaKeepsEveryObject(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, Pooler: true, Public: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "c"}}},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 1, 18)
	if err := unstructured.SetNestedField(primary.Object, db.Name, "spec", "inheritedMetadata", "annotations", appv1alpha1.AnnotationDatadogDatabaseID); err != nil {
		t.Fatal(err)
	}
	plan, _ := resolvePlan(db.Spec)
	reconcile := func() {
		t.Helper()
		state, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10)
		if err != nil {
			t.Fatal(err)
		}
		r.updateExternalAddressStatus(db, state)
	}
	reconcile()
	for _, name := range []string{"a", "c"} {
		cluster := assertOwnReplicaObjects(t, cl, db, name)
		if err := unstructured.SetNestedField(cluster.Object, int64(1), "status", "readyInstances"); err != nil {
			t.Fatal(err)
		}
		if err := cl.Status().Update(ctx, cluster); err != nil {
			t.Fatal(err)
		}
	}
	reconcile()
	snapshot := func() map[string]string {
		t.Helper()
		versions := map[string]string{}
		for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgPoolerGVK} {
			items, err := r.listReadReplicaObjects(ctx, db, gvk)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range items {
				versions[gvk.Kind+"/"+item.GetName()] = item.GetResourceVersion()
			}
		}
		return versions
	}
	before := snapshot()
	statuses := slices.Clone(db.Status.ReadReplicaStatuses)
	altNames := databaseServerAltDNSNames(db, r.DBDomain)

	db.Spec.ReadReplicas[0] = appv1alpha1.DatabaseReadReplica{Name: "b", Key: "a"}
	reconcile()
	if after := snapshot(); !reflect.DeepEqual(before, after) {
		t.Errorf("renaming replica a to b changed its objects:\nbefore %v\nafter  %v", before, after)
	}
	if !reflect.DeepEqual(db.Status.ReadReplicaStatuses, statuses) {
		t.Errorf("statuses after the rename = %+v, want the key's %+v", db.Status.ReadReplicaStatuses, statuses)
	}
	if got := databaseServerAltDNSNames(db, r.DBDomain); !reflect.DeepEqual(got, altNames) {
		t.Errorf("certificate names after the rename = %v, want %v", got, altNames)
	}
	cluster := assertOwnReplicaObjects(t, cl, db, "a")
	if got, _, _ := unstructured.NestedString(cluster.Object, "spec", "inheritedMetadata", "annotations", appv1alpha1.AnnotationDatadogDatabaseID); got != appv1alpha1.ReadReplicaID(db.Name, "a") {
		t.Errorf("renamed replica's Datadog id = %q, want its key's %q", got, appv1alpha1.ReadReplicaID(db.Name, "a"))
	}
	if got, _, _ := unstructured.NestedStringSlice(cluster.Object, "spec", "certificates", "serverAltDNSNames"); !slices.Contains(got, appv1alpha1.ReadReplicaServiceName(db.Name, "a")+".db.example") {
		t.Errorf("renamed replica's certificate names = %v, want its key's host", got)
	}
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, appv1alpha1.ReadReplicaClusterName(db.Name, "b")); ok {
		t.Error("the rename created a cluster for the new name")
	}
}

// TestReadReplicasWaitForASettledPrimary: no replica is cloned from a primary
// that is not serving, and an existing replica keeps its spec while the
// primary is away, but hibernates with the Database.
func TestReadReplicasWaitForASettledPrimary(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}},
	}
	r, cl := replicaFixture(t, db)
	plan, _ := resolvePlan(db.Spec)
	name := appv1alpha1.ReadReplicaClusterName(db.Name, "a")

	state, err := r.reconcileReadReplicas(ctx, db, replicaPrimary(t, db, 0, 0), 0, plan, 10)
	if err != nil {
		t.Fatal(err)
	}
	if state.ready {
		t.Error("replicas reported ready before any was cloned")
	}
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name); ok {
		t.Fatal("a replica was cloned from a primary that is not serving")
	}

	if _, err := r.reconcileReadReplicas(ctx, db, replicaPrimary(t, db, 1, 18), 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	before, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name)
	if !ok {
		t.Fatal("no replica once the primary served")
	}
	beforeSpec, _, _ := unstructured.NestedMap(before.Object, "spec")

	db.Spec.Suspended = true
	hibernated := replicaPrimary(t, db, 0, 18)
	if err := unstructured.SetNestedField(hibernated.Object, "postgres:19-is-not-here", "spec", "imageName"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reconcileReadReplicas(ctx, db, hibernated, 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	after, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name)
	if after.GetAnnotations()[hibernationAnnotation] != "on" {
		t.Error("a suspended database's replica did not hibernate")
	}
	if afterSpec, _, _ := unstructured.NestedMap(after.Object, "spec"); !reflect.DeepEqual(beforeSpec, afterSpec) {
		t.Error("a replica followed a primary that is not serving")
	}
}

// TestReadReplicaIsClonedAgainAfterAMajorUpgrade: a physical standby cannot
// cross a major, so a replica cloned at the primary's previous major is
// deleted and cloned again from the upgraded primary.
func TestReadReplicaIsClonedAgainAfterAMajorUpgrade(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10, ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}},
	}
	r, cl := replicaFixture(t, db)
	plan, _ := resolvePlan(db.Spec)
	name := appv1alpha1.ReadReplicaClusterName(db.Name, "a")
	if _, err := r.reconcileReadReplicas(ctx, db, replicaPrimary(t, db, 1, 17), 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	upgraded := replicaPrimary(t, db, 1, 18)
	if state, err := r.reconcileReadReplicas(ctx, db, upgraded, 0, plan, 10); err != nil || state.ready {
		t.Fatalf("state = %+v, err = %v; want the stale replica not ready", state, err)
	}
	if _, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name); ok {
		t.Fatal("a replica cloned at 17 survived the primary's upgrade to 18")
	}
	if _, err := r.reconcileReadReplicas(ctx, db, upgraded, 0, plan, 10); err != nil {
		t.Fatal(err)
	}
	cluster, ok := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name)
	if !ok || cluster.GetAnnotations()[annotationReplicaMajor] != "18" {
		t.Fatalf("replica was not cloned again at 18: %v", cluster)
	}
}

// TestSwitchoverTargetsTheHAStandby (w6/m467): the primary Cluster holds only
// the primary and its HA standby, so a planned failover promotes the standby,
// never a replica, whose instance is a cluster of its own.
func TestSwitchoverTargetsTheHAStandby(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-4gb", StorageGB: 10, HighAvailability: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 2, 18)
	if got := primary.Object["spec"].(map[string]any)["instances"]; got != int64(2) {
		t.Fatalf("primary Cluster instances = %v, want the primary and its HA standby", got)
	}
	// The Cluster waits before an unplanned failover (w6/m1094), and the
	// planned one below still names its target on this pass: CNPG's delay
	// holds back only its own election of a new primary.
	if got := primary.Object["spec"].(map[string]any)["failoverDelay"]; got != haFailoverDelaySeconds {
		t.Fatalf("primary Cluster failoverDelay = %v, want %d", got, haFailoverDelaySeconds)
	}
	if err := unstructured.SetNestedField(primary.Object, replicaDB+"-1", "status", "currentPrimary"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedStringSlice(primary.Object, []string{replicaDB + "-1", replicaDB + "-2"}, "status", "instanceNames"); err != nil {
		t.Fatal(err)
	}
	status := primary.Object["status"]
	if err := cl.Create(ctx, primary); err != nil {
		t.Fatal(err)
	}
	primary.Object["status"] = status
	if err := cl.Status().Update(ctx, primary); err != nil {
		t.Fatal(err)
	}
	dispatched, err := r.triggerCNPGSwitchover(ctx, primary)
	if err != nil || !dispatched {
		t.Fatalf("triggerCNPGSwitchover = (%v, %v), want (true, nil)", dispatched, err)
	}
	live, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, db.Name)
	if got, _, _ := unstructured.NestedString(live.Object, "status", "targetPrimary"); got != replicaDB+"-2" {
		t.Fatalf("switchover targets %q, want the HA standby %s-2", got, replicaDB)
	}
}

// TestFailoverSwitchoverPreservesRetryabilityAndSkipsDuringUpgrade (w5/m1057 t003):
// readClusterStatus never stamps LastFailoverAt when no standby is ready, when
// a major upgrade is active/pending, or when Cluster Status().Patch fails; it
// requeues and stamps LastFailoverAt only once switchover dispatch succeeds.
func TestFailoverSwitchoverPreservesRetryabilityAndSkipsDuringUpgrade(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgBackupGVK, cnpgScheduledBackupGVK, cnpgPoolerGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
	}
	withStatus := &unstructured.Unstructured{}
	withStatus.SetGroupVersionKind(cnpgClusterGVK)

	const failoverAt = "2026-12-13T12:00:00.123456789Z"
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-ha-fo", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{
			Plan:             "1c-2g",
			Version:          "16",
			HighAvailability: true,
			FailoverAt:       failoverAt,
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:          appv1alpha1.DBPhaseReady,
			CurrentVersion: "16",
			Provisioned:    true,
		},
	}
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": db.Name, "namespace": db.Namespace},
		"spec":       map[string]any{"instances": int64(2)},
		"status": map[string]any{
			"phase":           "Cluster in healthy state",
			"readyInstances":  int64(1), // standby exists in instanceNames but is not ready yet
			"currentPrimary":  "dpg-ha-fo-1",
			"instanceNames":   []any{"dpg-ha-fo-1", "dpg-ha-fo-2"},
			"pgDataImageInfo": map[string]any{"majorVersion": int64(16)},
		},
	}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)

	failClusterPatch := false
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(db, cluster).
		WithStatusSubresource(&appv1alpha1.Database{}, withStatus).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourcePatch: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				if failClusterPatch && subResourceName == "status" && obj.GetObjectKind().GroupVersionKind() == cnpgClusterGVK {
					return errors.New("transient apiserver error")
				}
				return c.SubResource(subResourceName).Patch(ctx, obj, patch, opts...)
			},
		}).Build()
	r := &DatabaseReconciler{Client: cl, Scheme: scheme}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	readDB := func() appv1alpha1.Database {
		t.Helper()
		var got appv1alpha1.Database
		must(cl.Get(ctx, req.NamespacedName, &got))
		return got
	}
	updateClusterStatus := func(field string, val any) {
		t.Helper()
		live, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, db.Name)
		must(unstructured.SetNestedField(live.Object, val, "status", field))
		must(cl.Status().Update(ctx, live))
	}
	setSpecVersion := func(ver string) {
		t.Helper()
		got := readDB()
		got.Spec.Version = ver
		must(cl.Update(ctx, &got))
	}
	assertNotDispatched := func(label string, wantRequeue bool) {
		t.Helper()
		res, err := r.Reconcile(ctx, req)
		must(err)
		if wantRequeue && res.RequeueAfter != settleRequeue {
			t.Fatalf("%s requeue = %v, want %v", label, res.RequeueAfter, settleRequeue)
		}
		if got := readDB(); got.Status.LastFailoverAt != "" {
			t.Fatalf("%s stamped LastFailoverAt = %q, want empty", label, got.Status.LastFailoverAt)
		}
		live, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, db.Name)
		if tp, _, _ := unstructured.NestedString(live.Object, "status", "targetPrimary"); tp != "" {
			t.Fatalf("%s patched targetPrimary = %q, want empty", label, tp)
		}
	}

	// 1. Standby not ready (readyInstances=1 even with 2 instanceNames):
	// LastFailoverAt stays empty, targetPrimary untouched, reconcile requeues.
	assertNotDispatched("no ready standby", true)

	// 2. Standby becomes ready (readyInstances=2), but a pending or active
	// major upgrade suppresses switchover without stamping LastFailoverAt.
	updateClusterStatus("readyInstances", int64(2))
	setSpecVersion("17")
	assertNotDispatched("pending upgrade", false)

	updateClusterStatus("phase", "Upgrading Postgres major version")
	assertNotDispatched("active upgrade", false)
	updateClusterStatus("phase", "Cluster in healthy state")

	// 3. Upgrade cleared, but Cluster Status().Patch fails transiently:
	// LastFailoverAt stays empty and reconcile requeues to retry.
	setSpecVersion("16")
	failClusterPatch = true
	assertNotDispatched("patch failure", true)

	// 4. Patch succeeds on retry: targetPrimary is patched to dpg-ha-fo-2 and
	// LastFailoverAt records the exact RFC3339Nano FailoverAt.
	failClusterPatch = false
	_, err := r.Reconcile(ctx, req)
	must(err)
	if got := readDB(); got.Status.LastFailoverAt != failoverAt {
		t.Fatalf("after switchover: LastFailoverAt = %q, want %q", got.Status.LastFailoverAt, failoverAt)
	}
	live, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, db.Name)
	if tp, _, _ := unstructured.NestedString(live.Object, "status", "targetPrimary"); tp != "dpg-ha-fo-2" {
		t.Fatalf("targetPrimary = %q, want dpg-ha-fo-2", tp)
	}
}

// TestPerReplicaRestartTargetsOnlyThatReplicaCluster (w5/m1055): stamping
// spec.readReplicas[i].restartedAt applies cnpg.io/restartedAt only to that
// replica's CNPG Cluster without modifying the primary or sibling replicas,
// while a newer Database.spec.restartedAt still reaches every replica.
func TestPerReplicaRestartTargetsOnlyThatReplicaCluster(t *testing.T) {
	ctx := context.Background()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a", UID: "db-uid"},
		Spec: appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", StorageGB: 10,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}},
		},
	}
	r, cl := replicaFixture(t, db)
	primary := replicaPrimary(t, db, 1, 18)
	plan, _ := resolvePlan(db.Spec)
	reconcile := func() {
		t.Helper()
		state, err := r.reconcileReadReplicas(ctx, db, primary, 0, plan, 10)
		if err != nil {
			t.Fatal(err)
		}
		r.updateExternalAddressStatus(db, state)
	}

	reconcile()
	nameA := appv1alpha1.ReadReplicaClusterName(db.Name, "a")
	nameB := appv1alpha1.ReadReplicaClusterName(db.Name, "b")
	bBefore, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameB)

	// Per-replica restart on a alone: only a gets cnpg.io/restartedAt.
	const t1 = "2026-12-12T10:00:00Z"
	db.Spec.ReadReplicas[0].RestartedAt = t1
	reconcile()
	aAfter, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameA)
	bAfter, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameB)
	if got := aAfter.GetAnnotations()[restartAnnotation]; got != t1 {
		t.Errorf("replica a restart annotation = %q, want %q", got, t1)
	}
	if got := bAfter.GetAnnotations()[restartAnnotation]; got != "" {
		t.Errorf("sibling replica b restart annotation = %q, want empty", got)
	}
	if bAfter.GetResourceVersion() != bBefore.GetResourceVersion() {
		t.Errorf("restarting replica a modified sibling replica b")
	}
	if got := primary.GetAnnotations()[restartAnnotation]; got != "" {
		t.Errorf("restarting replica a modified primary restart annotation: %q", got)
	}

	// Primary-wide restart newer than t1 reaches both replicas.
	const t2 = "2026-12-12T11:00:00Z"
	db.Spec.RestartedAt = t2
	reconcile()
	for _, name := range []string{nameA, nameB} {
		c, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, name)
		if got := c.GetAnnotations()[restartAnnotation]; got != t2 {
			t.Errorf("replica cluster %s restart annotation after primary restart = %q, want %q", name, got, t2)
		}
	}

	// A newer per-replica restart on a moves only a to t3; b stays on t2.
	const t3 = "2026-12-12T12:00:00Z"
	bAtT2, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameB)
	db.Spec.ReadReplicas[0].RestartedAt = t3
	reconcile()
	aAtT3, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameA)
	bAfterT3, _ := liveObject(t, cl, cnpgClusterGVK, db.Namespace, nameB)
	if got := aAtT3.GetAnnotations()[restartAnnotation]; got != t3 {
		t.Errorf("replica a restart annotation = %q, want %q", got, t3)
	}
	if got := bAfterT3.GetAnnotations()[restartAnnotation]; got != t2 || bAfterT3.GetResourceVersion() != bAtT2.GetResourceVersion() {
		t.Errorf("sibling replica b changed on replica a restart: ann=%q rv=%s vs %s", got, bAfterT3.GetResourceVersion(), bAtT2.GetResourceVersion())
	}
}

func TestEffectiveReplicaRestartedAt(t *testing.T) {
	const t1, t2 = "2026-12-12T10:00:00Z", "2026-12-12T11:00:00Z"
	for _, tc := range []struct {
		name, primary, replica, want string
	}{
		{"neither", "", "", ""},
		{"primary only", t1, "", t1},
		{"replica only", "", t1, t1},
		{"replica newer", t1, t2, t2},
		{"primary newer", t2, t1, t2},
		{"equal", t1, t1, t1},
		{"malformed primary", "bad", t1, t1},
		{"malformed replica", t1, "bad", t1},
		// Restart stamps are RFC3339Nano (w5/m1057): back-to-back restarts
		// within one second still order.
		{"sub-second replica newer", "2026-12-12T10:00:00.1Z", "2026-12-12T10:00:00.200000001Z", "2026-12-12T10:00:00.200000001Z"},
		{"sub-second primary newer", "2026-12-12T10:00:00.2Z", "2026-12-12T10:00:00.1Z", "2026-12-12T10:00:00.2Z"},
		{"whole second against its own fraction", "2026-12-12T10:00:00Z", "2026-12-12T10:00:00.000000001Z", "2026-12-12T10:00:00.000000001Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := effectiveReplicaRestartedAt(tc.primary, tc.replica); got != tc.want {
				t.Errorf("effectiveReplicaRestartedAt(%q, %q) = %q, want %q", tc.primary, tc.replica, got, tc.want)
			}
		})
	}
}
