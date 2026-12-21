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
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m265: a Render credential (ownerPrivileges) joins the owner role so it can
// use every object the owner created, and a tombstoned owner keeps its role
// and objects but loses its login — Render's "deleted" original user.
func TestManagedRolesRotateTheDefaultCredential(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	// "first" was an earlier default, since deleted; "second" and "third" are
	// later rotations. Each joins the owner, every retired login and every
	// earlier credential, so tables a former default created stay reachable.
	users := []appv1alpha1.DatabaseUser{
		{Name: "second", SecretName: "s1", OwnerPrivileges: true},
		{Name: "reporting", SecretName: "s2"},
		{Name: "third", SecretName: "s3", OwnerPrivileges: true},
	}
	roles := managedRoleIndex(t, cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user",
		users: users, deletedUsers: []string{"d_user", "first"}}))

	for name, want := range map[string][]any{
		"second": {"d_user", "first"},
		"third":  {"d_user", "first", "second"},
	} {
		if got, _ := roles[name]["inRoles"].([]any); !slices.Equal(got, want) {
			t.Errorf("%s inRoles = %v, want %v", name, roles[name]["inRoles"], want)
		}
	}
	if _, has := roles["reporting"]["inRoles"]; has {
		t.Errorf("an auxiliary user must not inherit the owner: %v", roles["reporting"])
	}
	if !isRetiredRole(roles["first"]) {
		t.Errorf("retired credential = %v", roles["first"])
	}
	owner := roles["d_user"]
	if owner["ensure"] != "present" || owner["login"] != false || owner["disablePassword"] != true {
		t.Errorf("retired owner = %v, want ensure:present login:false disablePassword:true", owner)
	}
	if got := owner["inRoles"].([]any); len(got) != 1 || got[0] != "pg_monitor" {
		t.Errorf("retired owner inRoles = %v, want [pg_monitor]", got)
	}
}

// w5/m384 t003: a credential delete ends the retired login's open sessions
// from bex-api's connection, which is the default credential's, with no
// privilege of its own. PostgreSQL lets a role terminate the backends of a
// role whose privileges it has, so the projection must keep the default a
// member, directly or through another role, of every login it retires.
func TestTheDefaultCredentialHasTheRetiredLoginsPrivileges(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-256mb"})
	for _, tc := range []struct {
		name    string
		def     string
		users   []appv1alpha1.DatabaseUser
		deleted []string
	}{
		{name: "never rotated", def: "d_user",
			users:   []appv1alpha1.DatabaseUser{{Name: "reporting", SecretName: "s1"}},
			deleted: []string{"old_reader", "other"}},
		{name: "rotated once, owner retired", def: "cred1",
			users:   []appv1alpha1.DatabaseUser{{Name: "cred1", SecretName: "s1", OwnerPrivileges: true}, {Name: "reporting", SecretName: "s2"}},
			deleted: []string{"d_user", "old_reader"}},
		{name: "rotated twice, the first default retired", def: "cred2",
			users:   []appv1alpha1.DatabaseUser{{Name: "cred2", SecretName: "s2", OwnerPrivileges: true}},
			deleted: []string{"cred1", "d_user", "old_reader"}},
		{name: "rotated twice, the owner kept", def: "cred2",
			users:   []appv1alpha1.DatabaseUser{{Name: "cred1", SecretName: "s1", OwnerPrivileges: true}, {Name: "cred2", SecretName: "s2", OwnerPrivileges: true}},
			deleted: []string{"old_reader"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			roles := managedRoleIndex(t, cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user",
				users: tc.users, deletedUsers: tc.deleted}))
			held := map[string]bool{}
			for next := []string{tc.def}; len(next) > 0; next = next[1:] {
				groups, _ := roles[next[0]]["inRoles"].([]any)
				for _, g := range groups {
					if name := g.(string); !held[name] {
						held[name] = true
						next = append(next, name)
					}
				}
			}
			for _, retired := range tc.deleted {
				if !isRetiredRole(roles[retired]) {
					t.Errorf("%s = %v, want it retired", retired, roles[retired])
				}
				if !held[retired] {
					t.Errorf("the default %s does not hold %s's privileges (it holds %v), so it cannot end its sessions", tc.def, retired, held)
				}
			}
		})
	}
}

func TestDefaultConnectionDataSwapsTheCredentialEverywhere(t *testing.T) {
	source := map[string][]byte{
		"username":      []byte("d_user"),
		"user":          []byte("d_user"),
		"password":      []byte("ownerpw"),
		"dbname":        []byte("d"),
		"host":          []byte("dpg-x-rw"),
		"port":          []byte("5432"),
		"uri":           []byte("postgresql://d_user:ownerpw@dpg-x-rw.ws.svc:5432/d"),
		"fqdn-uri":      []byte("postgresql://d_user:ownerpw@dpg-x-rw.ws.svc.cluster.local:5432/d"),
		"jdbc-uri":      []byte("jdbc:postgresql://dpg-x-rw.ws.svc:5432/d?password=ownerpw&user=d_user"),
		"fqdn-jdbc-uri": []byte("jdbc:postgresql://dpg-x-rw.ws.svc.cluster.local:5432/d?password=ownerpw&user=d_user"),
		"pgpass":        []byte("dpg-x-rw:5432:d:d_user:ownerpw\n"),
		"unknown":       []byte("prefix-ownerpw"),
	}
	out, err := defaultConnectionData(source, "rotated", "n:ew/pw")
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range out {
		if strings.Contains(string(value), "ownerpw") || strings.Contains(string(value), "d_user") {
			t.Errorf("%s still carries the owner credential: %q", key, value)
		}
	}
	if _, has := out["unknown"]; has {
		t.Errorf("an unknown key carrying the owner password must be dropped")
	}
	want := map[string]string{
		"username": "rotated",
		"password": "n:ew/pw",
		"dbname":   "d",
		"host":     "dpg-x-rw",
		"uri":      "postgresql://rotated:n%3Aew%2Fpw@dpg-x-rw.ws.svc:5432/d",
		"jdbc-uri": "jdbc:postgresql://dpg-x-rw.ws.svc:5432/d?password=n%3Aew%2Fpw&user=rotated",
		"pgpass":   "dpg-x-rw:5432:d:rotated:n:ew/pw\n",
	}
	for key, w := range want {
		if string(out[key]) != w {
			t.Errorf("%s = %q, want %q", key, out[key], w)
		}
	}
}

func TestDatabaseIDFromSecretName(t *testing.T) {
	for in, want := range map[string]string{
		"dpg-a-app": "dpg-a", "dpg-a-default-app": "dpg-a", "dpg-a-pooler-app": "dpg-a",
		"dpg-a-default-0f3c9e-app": "dpg-a", "dpg-a-pooler-0f3c9e-app": "dpg-a",
	} {
		if got, ok := appv1alpha1.DatabaseIDFromSecretName(in); !ok || got != want {
			t.Errorf("%s → %q,%v want %q", in, got, ok, want)
		}
	}
	if _, ok := appv1alpha1.DatabaseIDFromSecretName("red-a"); ok {
		t.Error("a Key Value Secret names no Database")
	}
}

func cnpgClusterWithManagedRoles(reconciled []string, passwordRVs map[string]string) *unstructured.Unstructured {
	reconciledAny := make([]any, len(reconciled))
	for i, role := range reconciled {
		reconciledAny[i] = role
	}
	passwordStatus := make(map[string]any, len(passwordRVs))
	for role, rv := range passwordRVs {
		entry := map[string]any{"transactionID": int64(1)}
		if rv != "" {
			entry["resourceVersion"] = rv
		}
		passwordStatus[role] = entry
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"status": map[string]any{
			"managedRolesStatus": map[string]any{
				"byStatus": map[string]any{
					"reconciled": reconciledAny,
				},
				"passwordStatus": passwordStatus,
			},
		},
	}}
}

func TestManagedRoleReconciled(t *testing.T) {
	if managedRoleReconciled(nil, "rotated", "10") {
		t.Fatal("nil cluster must not report role reconciled")
	}
	if managedRoleReconciled(&unstructured.Unstructured{Object: map[string]any{}}, "rotated", "10") {
		t.Fatal("empty cluster status must not report role reconciled")
	}
	// Present only in pending-reconciliation.
	pending := &unstructured.Unstructured{Object: map[string]any{
		"status": map[string]any{
			"managedRolesStatus": map[string]any{
				"byStatus": map[string]any{
					"pending-reconciliation": []any{"rotated"},
					"reconciled":             []any{"owner"},
				},
			},
		},
	}}
	if managedRoleReconciled(pending, "rotated", "10") {
		t.Fatal("pending role must not report reconciled")
	}
	// Reconciled list contains the role, but passwordStatus still holds a stale or empty RV
	// (e.g. a retired NOLOGIN role re-issued with a new Secret before CNPG reconciles).
	if managedRoleReconciled(cnpgClusterWithManagedRoles([]string{"rotated"}, map[string]string{"rotated": ""}), "rotated", "10") {
		t.Fatal("empty passwordStatus.resourceVersion must not match non-empty Secret RV")
	}
	if managedRoleReconciled(cnpgClusterWithManagedRoles([]string{"rotated"}, map[string]string{"rotated": "9"}), "rotated", "10") {
		t.Fatal("stale passwordStatus.resourceVersion must not match newer Secret RV")
	}
	if !managedRoleReconciled(cnpgClusterWithManagedRoles([]string{"rotated"}, map[string]string{"rotated": "10"}), "rotated", "10") {
		t.Fatal("reconciled role with matching passwordStatus.resourceVersion must report reconciled")
	}
	if !managedRoleReconciled(cnpgClusterWithManagedRoles([]string{"rotated"}, nil), "rotated", "") {
		t.Fatal("reconciled role with empty Secret RV must report reconciled")
	}
}

func assertDefaultSecretMissing(t *testing.T, cl client.Client, ns, name string) {
	t.Helper()
	var got corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &got); !apierrors.IsNotFound(err) {
		t.Fatalf("Secret %s/%s unexpectedly exists: err=%v", ns, name, err)
	}
}

func assertDefaultSecretCreds(t *testing.T, cl client.Client, ns, name, wantUser, wantPass, wantURI string) {
	t.Helper()
	var got corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &got); err != nil {
		t.Fatal(err)
	}
	if string(got.Data["username"]) != wantUser || string(got.Data["password"]) != wantPass {
		t.Fatalf("Secret %s = user:%q pass:%q, want %q/%q", name, got.Data["username"], got.Data["password"], wantUser, wantPass)
	}
	if wantURI != "" && string(got.Data["uri"]) != wantURI {
		t.Fatalf("Secret %s uri = %q, want %q", name, got.Data["uri"], wantURI)
	}
}

// assertPoolerURIPrefix reconciles the pooler Secret of db's current
// credential, which must be named wantName, and checks its uri.
func assertPoolerURIPrefix(t *testing.T, r *DatabaseReconciler, cl client.Client, db *appv1alpha1.Database, wantName, wantPrefix string) {
	t.Helper()
	ctx := context.Background()
	if ok, err := r.reconcilePoolerConnectionSecret(ctx, db); err != nil || !ok {
		t.Fatalf("pooler reconcile: ok=%v err=%v", ok, err)
	}
	if got := db.CurrentPoolerSecretName(); got != wantName {
		t.Fatalf("current pooler Secret = %s, want %s", got, wantName)
	}
	assertPoolerSecretURIPrefix(t, cl, db.Namespace, wantName, wantPrefix)
}

func assertPoolerSecretURIPrefix(t *testing.T, cl client.Client, ns, name, wantPrefix string) {
	t.Helper()
	var pooler corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &pooler); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pooler.Data["uri"]), wantPrefix) {
		t.Fatalf("pooler %s uri = %s, want prefix %s", name, pooler.Data["uri"], wantPrefix)
	}
}

func setClusterManagedRolesStatus(
	t *testing.T,
	cl client.Client,
	key client.ObjectKey,
	reconciled []any,
	passwordStatus map[string]any,
) {
	t.Helper()
	ctx := context.Background()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, key, cluster); err != nil {
		t.Fatal(err)
	}
	status := map[string]any{
		"byStatus": map[string]any{"reconciled": reconciled},
	}
	if passwordStatus != nil {
		status["passwordStatus"] = passwordStatus
	}
	if err := unstructured.SetNestedMap(cluster.Object, status, "status", "managedRolesStatus"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}
}

// w5/m265 + w34-routine/036 + w8-routine/440: a rotation projects the default
// user's credentials into that credential's own Secret, and status.secretName
// moves only once CNPG has reconciled that role (and its password Secret
// revision) into PostgreSQL. A later rotation writes another Secret and never
// rewrites the earlier one, so a fromDatabase reference to it changes name
// (the next Blueprint sync plans it) and a service not synced yet keeps its
// login.
func TestDefaultConnectionSecretFollowsTheRotation(t *testing.T) {
	scheme := datastoreSecretScheme(t)
	const ns = "tea-rotate"
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-r", Namespace: ns}}
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "rotated", SecretName: "dpg-r-user-1", OwnerPrivileges: true}}
	db.Spec.DefaultUser = "rotated"
	db.Status.SecretName = "dpg-r-app"
	db.Status.PoolerHost = "dpg-r-pooler." + ns + ".svc"
	app := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-r-app", Namespace: ns}, Data: map[string][]byte{
		"username": []byte("dpg_r_user"), "password": []byte("ownerpw"), "dbname": []byte("d"),
		"uri": []byte("postgresql://dpg_r_user:ownerpw@dpg-r-rw." + ns + ".svc:5432/d"),
	}}
	userSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-r-user-1", Namespace: ns},
		Data: map[string][]byte{"username": []byte("rotated"), "password": []byte("newpw")}}
	uncached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Scheme: scheme, SecretClient: uncached}
	ctx := context.Background()

	// 1. Missing user Secret: keep the previous status.secretName.
	unreconciledCluster := cnpgClusterWithManagedRoles([]string{"dpg_r_user"}, nil)
	current, err := r.reconcileDefaultConnectionSecret(ctx, db, unreconciledCluster)
	if err != nil || current != "" {
		t.Fatalf("missing user Secret: current=%q err=%v", current, err)
	}
	db.Status.SecretName = "dpg-r-default-app"
	r.stampConnectionStatus(db, clusterServiceHost(db), 1, databaseBackupIntent{}, current)
	if db.Status.SecretName != "dpg-r-default-app" {
		t.Fatalf("status.secretName = %q, want the previous value kept", db.Status.SecretName)
	}

	// 2. First rotation (owner -> rotated): userSecret exists, but CNPG has not
	// reconciled "rotated" yet. Keep dpg-r-app, leave rotated's Secret uncreated.
	db.Status.SecretName = "dpg-r-app"
	if err := uncached.Create(ctx, userSecret); err != nil {
		t.Fatal(err)
	}
	current, err = r.reconcileDefaultConnectionSecret(ctx, db, unreconciledCluster)
	if err != nil || current != "" {
		t.Fatalf("unreconciled first rotation: current=%q err=%v, want empty", current, err)
	}
	r.stampConnectionStatus(db, clusterServiceHost(db), 1, databaseBackupIntent{}, current)
	if db.Status.SecretName != "dpg-r-app" {
		t.Fatalf("status.secretName = %q, want dpg-r-app kept while CNPG reconciles", db.Status.SecretName)
	}
	assertDefaultSecretMissing(t, uncached, ns, "dpg-r-default-1-app")
	assertPoolerURIPrefix(t, r, uncached, db, "dpg-r-pooler-app", "postgresql://dpg_r_user:ownerpw@dpg-r-pooler.")

	// Reconciled name with a mismatched password Secret RV still holds back cutover.
	staleRVCluster := cnpgClusterWithManagedRoles([]string{"dpg_r_user", "rotated"}, map[string]string{"rotated": "stale-rv"})
	if current, err = r.reconcileDefaultConnectionSecret(ctx, db, staleRVCluster); err != nil || current != "" {
		t.Fatalf("stale password RV: current=%q err=%v, want empty", current, err)
	}
	assertDefaultSecretMissing(t, uncached, ns, "dpg-r-default-1-app")

	// 3. Once CNPG reconciles "rotated" with userSecret's RV, cut over to its
	// own Secret.
	reconciled1 := cnpgClusterWithManagedRoles(
		[]string{"dpg_r_user", "rotated"},
		map[string]string{"rotated": userSecret.ResourceVersion},
	)
	if current, err = r.reconcileDefaultConnectionSecret(ctx, db, reconciled1); err != nil || current != "dpg-r-default-1-app" {
		t.Fatalf("reconciled first rotation: current=%q err=%v", current, err)
	}
	r.stampConnectionStatus(db, clusterServiceHost(db), 1, databaseBackupIntent{}, current)
	if db.Status.SecretName != "dpg-r-default-1-app" || db.ConnectionSecretName() != db.Status.SecretName {
		t.Fatalf("status.secretName = %q, ConnectionSecretName %q", db.Status.SecretName, db.ConnectionSecretName())
	}
	assertDefaultSecretCreds(t, uncached, ns, "dpg-r-default-1-app", "rotated", "newpw",
		"postgresql://rotated:newpw@dpg-r-rw."+ns+".svc:5432/d")
	assertPoolerURIPrefix(t, r, uncached, db, "dpg-r-pooler-1-app", "postgresql://rotated:newpw@dpg-r-pooler.")
	assertPoolerSecretURIPrefix(t, uncached, ns, "dpg-r-pooler-app", "postgresql://dpg_r_user:ownerpw@dpg-r-pooler.")

	// 4. Second rotation (rotated -> rotated2): keep rotated's Secret current
	// until CNPG reconciles rotated2.
	userSecret2 := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-r-user-2", Namespace: ns},
		Data: map[string][]byte{"username": []byte("rotated2"), "password": []byte("newpw2")}}
	if err := uncached.Create(ctx, userSecret2); err != nil {
		t.Fatal(err)
	}
	db.Spec.Users = append(db.Spec.Users, appv1alpha1.DatabaseUser{Name: "rotated2", SecretName: "dpg-r-user-2", OwnerPrivileges: true})
	db.Spec.DefaultUser = "rotated2"

	if current, err = r.reconcileDefaultConnectionSecret(ctx, db, reconciled1); err != nil || current != "" {
		t.Fatalf("unreconciled second rotation: current=%q err=%v, want empty", current, err)
	}
	r.stampConnectionStatus(db, clusterServiceHost(db), 1, databaseBackupIntent{}, current)
	if db.Status.SecretName != "dpg-r-default-1-app" {
		t.Fatalf("status.secretName = %q, want dpg-r-default-1-app kept", db.Status.SecretName)
	}
	assertDefaultSecretMissing(t, uncached, ns, "dpg-r-default-2-app")
	assertPoolerURIPrefix(t, r, uncached, db, "dpg-r-pooler-1-app", "postgresql://rotated:newpw@dpg-r-pooler.")

	// 5. Once CNPG reconciles rotated2, cut over to rotated2's own Secrets. The
	// first rotation's stay as they were: a service still referencing them
	// keeps rotated's login until a sync re-points it.
	reconciled2 := cnpgClusterWithManagedRoles(
		[]string{"dpg_r_user", "rotated", "rotated2"},
		map[string]string{"rotated": userSecret.ResourceVersion, "rotated2": userSecret2.ResourceVersion},
	)
	if current, err = r.reconcileDefaultConnectionSecret(ctx, db, reconciled2); err != nil || current != "dpg-r-default-2-app" {
		t.Fatalf("reconciled second rotation: current=%q err=%v", current, err)
	}
	r.stampConnectionStatus(db, clusterServiceHost(db), 1, databaseBackupIntent{}, current)
	assertDefaultSecretCreds(t, uncached, ns, "dpg-r-default-2-app", "rotated2", "newpw2",
		"postgresql://rotated2:newpw2@dpg-r-rw."+ns+".svc:5432/d")
	assertPoolerURIPrefix(t, r, uncached, db, "dpg-r-pooler-2-app", "postgresql://rotated2:newpw2@dpg-r-pooler.")
	assertDefaultSecretCreds(t, uncached, ns, "dpg-r-default-1-app", "rotated", "newpw",
		"postgresql://rotated:newpw@dpg-r-rw."+ns+".svc:5432/d")
	assertPoolerSecretURIPrefix(t, uncached, ns, "dpg-r-pooler-1-app", "postgresql://rotated:newpw@dpg-r-pooler.")

	// 6. Clearing spec.defaultUser returns to CNPG's Secret.
	db.Spec.DefaultUser = ""
	if current, err = r.reconcileDefaultConnectionSecret(ctx, db, unreconciledCluster); err != nil || current != "dpg-r-app" {
		t.Fatalf("clear: current=%q err=%v", current, err)
	}
}

// w34-routine/036: full Reconcile pass of a live credential rotation.
// bex-api creates the user Secret before patching spec.defaultUser; Reconcile
// must project the role into Cluster.spec.managed.roles while keeping
// status.secretName on the previous working credential (and scheduling a
// fallback requeue) until CNPG updates cluster.status.managedRolesStatus. Each
// credential gets its own Secret (w8-routine/440), and an earlier one stays
// after its login is deleted: a service or a rollback may still name it.
func TestDatabaseReconcileHoldsDefaultCredentialCutoverUntilCNPGReconcilesRole(t *testing.T) {
	ctx := context.Background()
	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upgrade-db-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("upgrade_db_user"),
			"password": []byte("ownerpw"),
			"dbname":   []byte("upgrade_db"),
			"uri":      []byte("postgresql://upgrade_db_user:ownerpw@upgrade-db-rw.default.svc:5432/upgrade_db"),
		},
	}
	userSecret1 := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upgrade-db-user-1", Namespace: "default"},
		Data:       map[string][]byte{"username": []byte("qa_rot_user"), "password": []byte("rotpw1")},
	}
	r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state", appSecret, userSecret1)
	r.Backup = BackupStore{}
	r.SecretClient = cl

	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Plan = "free"
	db.Spec.Version = "16"
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "qa_rot_user", SecretName: userSecret1.Name, OwnerPrivileges: true}}
	db.Spec.DefaultUser = "qa_rot_user"
	db.Status.SecretName = appSecret.Name
	db.Status.BackupsEnabled = false
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	if err := cl.Status().Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, int64(1), "status", "readyInstances"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}
	setClusterManagedRolesStatus(t, cl, req.NamespacedName, []any{"upgrade_db_user"}, nil)

	// Pass 1: Cluster spec receives qa_rot_user, but CNPG has not reconciled it yet.
	res, err := r.Reconcile(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter != defaultCredentialRequeue {
		t.Fatalf("unreconciled rotation RequeueAfter = %v, want %v", res.RequeueAfter, defaultCredentialRequeue)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.SecretName != appSecret.Name {
		t.Fatalf("status.secretName = %q, want %q kept before CNPG reconciles", db.Status.SecretName, appSecret.Name)
	}
	assertDefaultSecretMissing(t, cl, "default", "upgrade-db-default-1-app")
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	specMap, _, _ := unstructured.NestedMap(cluster.Object, "spec")
	if _, projected := managedRoleIndex(t, specMap)["qa_rot_user"]; !projected {
		t.Fatalf("Cluster.spec.managed.roles missing qa_rot_user after reconcile: %v", specMap["managed"])
	}

	// Pass 2: CNPG reconciles qa_rot_user -> Reconcile cuts over default-app and status.secretName.
	var storedUser1 corev1.Secret
	if err := cl.Get(ctx, client.ObjectKeyFromObject(userSecret1), &storedUser1); err != nil {
		t.Fatal(err)
	}
	setClusterManagedRolesStatus(t, cl, req.NamespacedName, []any{"upgrade_db_user", "qa_rot_user"}, map[string]any{
		"qa_rot_user": map[string]any{"resourceVersion": storedUser1.ResourceVersion, "transactionID": int64(10)},
	})
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.SecretName != "upgrade-db-default-1-app" {
		t.Fatalf("status.secretName = %q, want upgrade-db-default-1-app after CNPG reconciled", db.Status.SecretName)
	}
	assertDefaultSecretCreds(t, cl, "default", "upgrade-db-default-1-app", "qa_rot_user", "rotpw1", "")

	// Pass 3: Second rotation keeps status.secretName on qa_rot_user's Secret
	// until CNPG reconciles qa_rot_user2.
	userSecret2 := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "upgrade-db-user-2", Namespace: "default"},
		Data:       map[string][]byte{"username": []byte("qa_rot_user2"), "password": []byte("rotpw2")},
	}
	if err := cl.Create(ctx, userSecret2); err != nil {
		t.Fatal(err)
	}
	db.Spec.Users = append(db.Spec.Users, appv1alpha1.DatabaseUser{Name: "qa_rot_user2", SecretName: userSecret2.Name, OwnerPrivileges: true})
	db.Spec.DefaultUser = "qa_rot_user2"
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	if res, err = r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter != defaultCredentialRequeue {
		t.Fatalf("unreconciled second rotation RequeueAfter = %v, want %v", res.RequeueAfter, defaultCredentialRequeue)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.SecretName != "upgrade-db-default-1-app" {
		t.Fatalf("status.secretName = %q, want upgrade-db-default-1-app kept", db.Status.SecretName)
	}
	assertDefaultSecretMissing(t, cl, "default", "upgrade-db-default-2-app")

	// Pass 4: CNPG reconciles qa_rot_user2 -> Reconcile writes its own Secret
	// and leaves qa_rot_user's as it was.
	var storedUser2 corev1.Secret
	if err := cl.Get(ctx, client.ObjectKeyFromObject(userSecret2), &storedUser2); err != nil {
		t.Fatal(err)
	}
	setClusterManagedRolesStatus(t, cl, req.NamespacedName, []any{"upgrade_db_user", "qa_rot_user", "qa_rot_user2"}, map[string]any{
		"qa_rot_user":  map[string]any{"resourceVersion": storedUser1.ResourceVersion, "transactionID": int64(10)},
		"qa_rot_user2": map[string]any{"resourceVersion": storedUser2.ResourceVersion, "transactionID": int64(11)},
	})
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.SecretName != "upgrade-db-default-2-app" {
		t.Fatalf("status.secretName = %q, want upgrade-db-default-2-app", db.Status.SecretName)
	}
	assertDefaultSecretCreds(t, cl, "default", "upgrade-db-default-2-app", "qa_rot_user2", "rotpw2", "")
	assertDefaultSecretCreds(t, cl, "default", "upgrade-db-default-1-app", "qa_rot_user", "rotpw1", "")

	// Pass 5: deleting qa_rot_user keeps its Secret, so a service still
	// naming it fails to log in, as Render's literal value would, rather than
	// failing to start.
	db.Spec.Users = db.Spec.Users[1:]
	db.Spec.DeletedUsers = append(db.Spec.DeletedUsers, "qa_rot_user")
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	assertDefaultSecretCreds(t, cl, "default", "upgrade-db-default-1-app", "qa_rot_user", "rotpw1", "")
	assertDefaultSecretCreds(t, cl, "default", "upgrade-db-default-2-app", "qa_rot_user2", "rotpw2", "")
}
