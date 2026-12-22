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
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestDatabaseDisplayNameDoesNotAffectDataPlaneIdentity is the rename safety
// invariant. spec.name is API/display metadata only; every CNPG object,
// credential, route, backup path, and connection host remains derived from
// immutable metadata.name, while the database/user pair comes from immutable
// create-time fields (or their metadata-name defaults). Reconcile therefore
// updates no data-plane identity when only spec.name changes.
func TestDatabaseDisplayNameDoesNotAffectDataPlaneIdentity(t *testing.T) {
	before := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-c185th5c2rvvnhbfiltg", Namespace: "tenant-a"},
		Spec: appv1alpha1.DatabaseSpec{
			Name:             "orders-old",
			DatabaseName:     "orders_data",
			DatabaseUser:     "orders_owner",
			Plan:             "basic-1gb",
			Public:           true,
			Pooler:           true,
			HighAvailability: true,
		},
	}
	after := before.DeepCopy()
	after.Spec.Name = "orders-new"

	identity := func(db *appv1alpha1.Database) map[string]any {
		plan, storageGB := resolvePlan(db.Spec)
		dbname := db.Spec.EffectiveDatabaseName(db.Name)
		owner := db.Spec.EffectiveDatabaseUser(db.Name)
		return map[string]any{
			"cluster":         db.Name,
			"clusterSpec":     cnpgClusterSpec(clusterParams{plan: plan, storageGB: storageGB, dbname: dbname, owner: owner, highAvailability: db.Spec.HighAvailability}),
			"database":        dbname,
			"owner":           owner,
			"host":            db.Name + "-rw." + db.Namespace + ".svc",
			"secret":          db.Name + "-app",
			"scheduledBackup": db.Name + "-backup",
			"pooler":          db.Name + "-pooler",
			"publicRoute":     db.Name + "-pg",
			"poolRoute":       db.Name + "-pool",
			"backupServer":    db.Name,
		}
	}

	if !reflect.DeepEqual(identity(before), identity(after)) {
		t.Fatalf("spec.name changed a data-plane identity:\nbefore=%v\nafter=%v", identity(before), identity(after))
	}
}

func TestDatabaseServerAltDNSNames(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders"},
		Spec: appv1alpha1.DatabaseSpec{
			Public:       true,
			Pooler:       true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "analytics"}},
		},
	}
	// Each replica has its own direct and pooled names (w6/m467), and its
	// replica cluster serves this same certificate on a public database.
	want := []string{"dpg-orders.db.example", "dpg-orders-pool.db.example", "dpg-orders-ro-analytics.db.example", "dpg-orders-rp-analytics.db.example"}
	if got := databaseServerAltDNSNames(db, "db.example"); !reflect.DeepEqual(got, want) {
		t.Fatalf("server alt DNS names = %v, want %v", got, want)
	}
	// A replica's pooler has a name only while the database is pooled.
	unpooled := db.DeepCopy()
	unpooled.Spec.Pooler = false
	if got, want := databaseServerAltDNSNames(unpooled, "db.example"), []string{"dpg-orders.db.example", "dpg-orders-ro-analytics.db.example"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unpooled server alt DNS names = %v, want %v", got, want)
	}
	noReplicas := db.DeepCopy()
	noReplicas.Spec.ReadReplicas = nil
	if got, want := databaseServerAltDNSNames(noReplicas, "db.example"), []string{"dpg-orders.db.example", "dpg-orders-pool.db.example"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("replica-less server alt DNS names = %v, want %v", got, want)
	}
	if got := cnpgClusterSpec(clusterParams{serverAltDNSNames: want})["certificates"]; got == nil {
		t.Fatal("public CNPG cluster omitted serverAltDNSNames")
	}
	if got := databaseServerAltDNSNames(db, ""); got != nil {
		t.Fatalf("empty domain produced public names %v", got)
	}
}

var testStore = BackupStore{
	DestinationPath: "s3://bex-tfstate/postgres",
	EndpointURL:     "https://s3.eu-central-2.wasabisys.com",
	S3Secret:        "pg-backup-s3",
}

func TestPoolerConnectionSecretProjectsCNPGCredentials(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tenant-a"},
		Status:     appv1alpha1.DatabaseStatus{PoolerHost: "dpg-orders-pooler.tenant-a.svc"},
	}
	source := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders-app", Namespace: "tenant-a"},
		Data: map[string][]byte{
			"username": []byte("orders_user"), "password": []byte("secret"), "dbname": []byte("orders"),
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, source).Build()
	r := &DatabaseReconciler{Client: cl, Scheme: scheme}
	ready, err := r.reconcilePoolerConnectionSecret(context.Background(), db)
	if err != nil || !ready {
		t.Fatalf("reconcilePoolerConnectionSecret = ready %v err %v", ready, err)
	}
	pooled := &corev1.Secret{}
	if err := cl.Get(context.Background(), types.NamespacedName{Name: "dpg-orders-pooler-app", Namespace: "tenant-a"}, pooled); err != nil {
		t.Fatalf("pooler Secret: %v", err)
	}
	if got, want := string(pooled.Data["uri"]), "postgresql://orders_user:secret@dpg-orders-pooler.tenant-a.svc:6432/orders"; got != want {
		t.Errorf("pooler URI = %q, want %q", got, want)
	}
}

func TestResolvePlan(t *testing.T) {
	// known plan (from the shared lego/types/tiers postgres family)
	if p, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"}); p.Memory != "1Gi" || gb != 5 {
		t.Errorf("basic-1gb => mem %q storage %d, want 1Gi/5", p.Memory, gb)
	}
	// unknown plan falls back to free
	if p, _ := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "nonsense"}); p.Memory != "256Mi" {
		t.Errorf("unknown plan should default to free (256Mi), got %q", p.Memory)
	}
	// storage only grows: a request below the plan floor is raised to the floor
	if _, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 2}); gb != 5 {
		t.Errorf("storage below plan floor should be raised to 5, got %d", gb)
	}
	// a larger request is honored
	if _, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free", StorageGB: 10}); gb != 10 {
		t.Errorf("larger storage request should be honored, got %d", gb)
	}
}

// TestDatabasePlanChangeProducesNewResources confirms that updating spec.plan
// causes the reconciler to project a CNPG Cluster spec with different resource
// requests — the "plan change resizes pods on next reconcile" contract. The
// reconciler calls cnpgClusterSpec on every reconcile loop (CreateOrUpdate
// always mutates cluster.Object["spec"]), so a plan diff in spec flows through
// in one reconcile without any special handling.
func TestDatabasePlanChangeProducesNewResources(t *testing.T) {
	freePlan, freeGB := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	bigPlan, bigGB := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})

	freeSpec := cnpgClusterSpec(clusterParams{plan: freePlan, storageGB: freeGB, dbname: "d", owner: "d_user"})
	bigSpec := cnpgClusterSpec(clusterParams{plan: bigPlan, storageGB: bigGB, dbname: "d", owner: "d_user"})

	freeReq := freeSpec["resources"].(map[string]any)["requests"].(map[string]any)
	bigReq := bigSpec["resources"].(map[string]any)["requests"].(map[string]any)

	if freeReq["memory"] == bigReq["memory"] {
		t.Errorf("free and basic-1gb plans must produce different memory requests; both = %v", freeReq["memory"])
	}
	if bigReq["memory"] != "1Gi" {
		t.Errorf("basic-1gb memory request = %v, want 1Gi", bigReq["memory"])
	}
	if freeReq["memory"] != "512Mi" {
		t.Errorf("free memory request = %v, want its 512Mi container (w6/m1156)", freeReq["memory"])
	}
}

func TestCnpgClusterSpec(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "my_db", owner: "my_db_user"})

	if spec["instances"] != int64(1) {
		t.Errorf("free instances = %v, want 1", spec["instances"])
	}
	storage := spec["storage"].(map[string]any)
	if storage["size"] != "1Gi" || storage["storageClass"] != defaultDatastoreStorageClass {
		t.Errorf("storage = %v", storage)
	}
	req := spec["resources"].(map[string]any)["requests"].(map[string]any)
	lim := spec["resources"].(map[string]any)["limits"].(map[string]any)
	if req["cpu"] != "100m" || req["memory"] != "512Mi" || lim["cpu"] != "100m" || lim["memory"] != "512Mi" {
		t.Errorf("resources requests=%v limits=%v (want Guaranteed 100m/512Mi, the free plan's container)", req, lim)
	}
	initdb := spec["bootstrap"].(map[string]any)["initdb"].(map[string]any)
	if initdb["database"] != "my_db" || initdb["owner"] != "my_db_user" {
		t.Errorf("initdb = %v, want database=my_db owner=my_db_user", initdb)
	}
	if _, hasImage := spec["imageName"]; hasImage {
		t.Errorf("no version => no imageName override, got %v", spec["imageName"])
	}

	// version pins the image: the major's serving image, the bex operand
	// once adopted (ADR092 D1), else the upstream pin.
	withVer := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "16", dbname: "d", owner: "d_user"})
	if want, _ := cnpgOperandImage("16"); withVer["imageName"] != want || want == "" {
		t.Errorf("version image = %v", withVer["imageName"])
	}
}

func TestCnpgClusterSpecBackup(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})

	// Backups off => no plugin or legacy backup block.
	off := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user"})
	if _, has := off["backup"]; has {
		t.Error("no store => no legacy backup block")
	}
	if _, has := off["plugins"]; has {
		t.Error("no store => no backup plugin")
	}

	// Backups on => the Barman Cloud plugin is the sole WAL archiver. Transport,
	// credentials, and retention stay on the GitOps-managed ObjectStore.
	on := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", store: &testStore, backupServerName: "d-pg16"})
	if _, has := on["backup"]; has {
		t.Fatalf("plugin-backed cluster must not project spec.backup: %v", on["backup"])
	}
	plugins := on["plugins"].([]any)
	if len(plugins) != 1 {
		t.Fatalf("plugins = %v, want exactly one", plugins)
	}
	plugin := plugins[0].(map[string]any)
	if plugin["name"] != barmanCloudPluginName || plugin["isWALArchiver"] != true {
		t.Errorf("backup plugin = %v", plugin)
	}
	parameters := plugin["parameters"].(map[string]any)
	if parameters["barmanObjectName"] != tenantBackupObjectStoreName || parameters["serverName"] != "d-pg16" {
		t.Errorf("backup plugin parameters = %v", parameters)
	}
	// initdb bootstrap when not recovering.
	if _, has := on["bootstrap"].(map[string]any)["initdb"]; !has {
		t.Error("non-recovery cluster should bootstrap via initdb")
	}

	// A configured store must not change a plan whose durability bit is off.
	free, freeGB := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	freeWithoutStore := cnpgClusterSpec(clusterParams{plan: free, storageGB: freeGB, dbname: "d", owner: "d_user"})
	freeWithStore := cnpgClusterSpec(clusterParams{plan: free, storageGB: freeGB, dbname: "d", owner: "d_user", store: &testStore})
	if !reflect.DeepEqual(freeWithoutStore, freeWithStore) {
		t.Fatalf("backup-disabled plan changed when store configured:\nwithout=%v\nwith=%v", freeWithoutStore, freeWithStore)
	}
}

func TestCnpgClusterSpecRecovery(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	rec := &appv1alpha1.DatabaseRecovery{SourceDatabase: "src", SourceBackupServerName: "src-pg16", TargetTime: "2026-07-09T10:00:00Z"}
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", store: &testStore, recovery: rec})

	boot := spec["bootstrap"].(map[string]any)
	if _, has := boot["initdb"]; has {
		t.Error("recovery cluster must not initdb")
	}
	recovery := boot["recovery"].(map[string]any)
	if recovery["source"] != recoverySource {
		t.Errorf("recovery.source = %v", recovery["source"])
	}
	// The restored database and its owner, as initdb names them; CNPG's
	// default is an empty `app` (w34/007).
	if recovery["database"] != "d" || recovery["owner"] != "d_user" {
		t.Errorf("recovery application database = %v/%v, want d/d_user", recovery["database"], recovery["owner"])
	}
	if recovery["recoveryTarget"].(map[string]any)["targetTime"] != rec.TargetTime {
		t.Errorf("recoveryTarget = %v", recovery["recoveryTarget"])
	}
	// externalClusters reads the source's exact archive generation through the
	// same shared namespaced ObjectStore.
	ext := spec["externalClusters"].([]any)[0].(map[string]any)
	if ext["name"] != recoverySource {
		t.Errorf("externalCluster name = %v", ext["name"])
	}
	plugin := ext["plugin"].(map[string]any)
	if plugin["name"] != barmanCloudPluginName {
		t.Errorf("recovery plugin = %v", plugin)
	}
	parameters := plugin["parameters"].(map[string]any)
	if parameters["barmanObjectName"] != tenantBackupObjectStoreName || parameters["serverName"] != "src-pg16" {
		t.Errorf("recovery plugin parameters = %v", parameters)
	}
	if _, has := plugin["isWALArchiver"]; has {
		t.Errorf("external recovery plugin must not be marked WAL archiver: %v", plugin)
	}
	withoutGeneration := barmanCloudPlugin("", false)["parameters"].(map[string]any)
	if _, has := withoutGeneration["serverName"]; has {
		t.Errorf("empty legacy recovery serverName must use the plugin default: %v", withoutGeneration)
	}
}

func TestCnpgClusterSpecManagedRoles(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	users := []appv1alpha1.DatabaseUser{{Name: "reporting", SecretName: "d-user-reporting"}}
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", users: users})

	roles := managedRoleIndex(t, spec)
	role, ok := roles["reporting"]
	if !ok {
		t.Fatalf("reporting role missing: %v", roles)
	}
	if role["ensure"] != "present" || role["login"] != true {
		t.Errorf("managed role = %v", role)
	}
	if role["passwordSecret"].(map[string]any)["name"] != "d-user-reporting" {
		t.Errorf("passwordSecret = %v", role["passwordSecret"])
	}

	// The owner is always projected as a pg_monitor member so the Insights
	// surface can read its own activity instead of 34 `<insufficient privilege>`
	// cells (w4/m115). Declarative => it converges on existing databases too.
	// No users at all still produces the owner's managed block.
	bare := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user"})
	for _, in := range []map[string]map[string]any{roles, managedRoleIndex(t, bare)} {
		owner, has := in["d_user"]
		if !has {
			t.Fatalf("owner role missing from managed roles: %v", in)
		}
		if owner["ensure"] != "present" || owner["login"] != true {
			t.Errorf("owner role = %v", owner)
		}
		if got := owner["inRoles"].([]any); len(got) != 1 || got[0] != "pg_monitor" {
			t.Errorf("owner inRoles = %v, want [pg_monitor]", got)
		}
		// Naming a passwordSecret would make the projection depend on a Secret
		// the recovery bootstrap does not always create; CNPG leaves an existing
		// role's password alone when none is given.
		if _, has := owner["passwordSecret"]; has {
			t.Errorf("owner role must not carry a passwordSecret: %v", owner)
		}
	}

	// A deleted user is retired, not dropped (codex #8/#2, w4/m179) — even with
	// no remaining present users the managed block carries it.
	retiredSpec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", deletedUsers: []string{"reporting"}})
	retired, ok := managedRoleIndex(t, retiredSpec)["reporting"]
	if !ok {
		t.Fatalf("deleted user => retired role missing: %v", retiredSpec["managed"])
	}
	if !isRetiredRole(retired) {
		t.Errorf("tombstone role = %v, want ensure:present login:false disablePassword:true, no passwordSecret", retired)
	}

	// Active intent wins over a stale same-name tombstone from an older API.
	overlap := cnpgClusterSpec(clusterParams{
		plan: plan, storageGB: gb, dbname: "d", owner: "d_user",
		users: users, deletedUsers: []string{"reporting"},
	})
	overlapRoles := overlap["managed"].(map[string]any)["roles"].([]any)
	if len(overlapRoles) != 2 {
		t.Fatalf("owner + active role expected, got %v", overlapRoles)
	}
	if managedRoleIndex(t, overlap)["reporting"]["ensure"] != "present" {
		t.Fatalf("active role did not override stale tombstone: %v", overlapRoles)
	}
}

// isRetiredRole reports whether a managed role is the NOLOGIN, NULL-password
// retirement managedRoles projects for a deletion tombstone.
func isRetiredRole(r map[string]any) bool {
	_, hasSecret := r["passwordSecret"]
	return r["ensure"] == "present" && r["login"] == false && r["disablePassword"] == true && !hasSecret
}

// w4/m170: a reserved role (appv1alpha1.ReservedPostgresRole) is never
// projected — not as a user, not as a deletion tombstone — because CNPG refuses
// it and the whole reconcile fails. A spec that already carries one (an
// add-user of "postgres", then its delete) heals on the next reconcile.
func TestManagedRolesNeverProjectReservedRoles(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	// Every well-formed role in the shared table is declared as a user and
	// tombstoned once: the reserved ones must never be projected either way.
	var users []appv1alpha1.DatabaseUser
	var deleted []string
	reserved := map[string]bool{}
	for i, row := range postgresIdentifierVectors(t) {
		if !row.Valid || row.Repeat > 0 {
			continue
		}
		users = append(users, appv1alpha1.DatabaseUser{Name: row.Name, SecretName: fmt.Sprintf("s%d", i)})
		deleted = append(deleted, "gone_"+row.Name) // an ordinary role whatever row.Name is
		if row.ReservedRole {
			reserved[row.Name] = true
			deleted = append(deleted, row.Name)
		}
	}
	if len(reserved) < 5 || len(users)-len(reserved) < 5 {
		t.Fatalf("the shared table has %d reserved and %d ordinary roles; too few to mean anything", len(reserved), len(users)-len(reserved))
	}
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user",
		users: users, deletedUsers: deleted})
	roles := managedRoleIndex(t, spec)
	for _, u := range users {
		switch r, ok := roles[u.Name]; {
		case reserved[u.Name] && ok:
			t.Errorf("reserved role %q projected: %v", u.Name, r)
		case !reserved[u.Name] && r["ensure"] != "present":
			t.Errorf("role %q = %v, want ensure:present", u.Name, r)
		}
	}
	for _, name := range deleted {
		if strings.HasPrefix(name, "gone_") && !isRetiredRole(roles[name]) {
			t.Errorf("tombstoned role %q = %v, want a retired role", name, roles[name])
		}
	}
	extra := appv1alpha1.DatabaseUser{Name: "qa_extra", SecretName: "s4"}
	// Nothing left to manage but reserved names: no managed roles at all.
	only := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "postgres", deletedUsers: []string{"postgres"}})
	if m, ok := only["managed"].(map[string]any)["roles"]; ok {
		t.Errorf("only reserved roles => managed roles %v, want none", m)
	}

	db := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Users: []appv1alpha1.DatabaseUser{
		{Name: "postgres", SecretName: "s1"}, {Name: "pg_monitor_x", SecretName: "s2"}, {Name: "cnpg_reader", SecretName: "s3"}, extra,
	}, DeletedUsers: []string{"postgres"}}}
	noteReservedRoles(db, "d_user")
	c := apimeta.FindStatusCondition(db.Status.Conditions, conditionReservedRolesIgnored)
	if c == nil || c.Message != "not managed, reserved by PostgreSQL: cnpg_reader, pg_monitor_x, postgres" {
		t.Fatalf("reserved-roles condition = %+v", c)
	}
	db.Spec.Users, db.Spec.DeletedUsers = []appv1alpha1.DatabaseUser{extra}, nil
	noteReservedRoles(db, "d_user")
	if apimeta.FindStatusCondition(db.Status.Conditions, conditionReservedRolesIgnored) != nil {
		t.Fatal("the condition must clear once no reserved role remains")
	}
}

// postgresIdentifierRow is one row of the shared table of Postgres
// identifiers (lego/types/v1alpha1/testdata/postgres-identifiers.json), which
// the types test and the dashboard read too (w5/m118).
type postgresIdentifierRow struct {
	Name         string `json:"name"`
	Repeat       int    `json:"repeat"`
	Valid        bool   `json:"valid"`
	ReservedRole bool   `json:"reservedRole"`
}

func postgresIdentifierVectors(t *testing.T) []postgresIdentifierRow {
	t.Helper()
	raw, err := os.ReadFile("../../../types/v1alpha1/testdata/postgres-identifiers.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []postgresIdentifierRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// managedRoleIndex keys a projected spec's managed roles by name so assertions
// don't depend on slice position.
func managedRoleIndex(t *testing.T, spec map[string]any) map[string]map[string]any {
	t.Helper()
	managed, ok := spec["managed"].(map[string]any)
	if !ok {
		t.Fatalf("spec has no managed block: %v", spec["managed"])
	}
	out := map[string]map[string]any{}
	for _, r := range managed["roles"].([]any) {
		role := r.(map[string]any)
		out[role["name"].(string)] = role
	}
	return out
}

func TestScheduledBackupSpec(t *testing.T) {
	sb := scheduledBackupSpec("mydb")
	if sb["schedule"] != backupSchedule || sb["method"] != "plugin" {
		t.Errorf("scheduledBackup = %v", sb)
	}
	if sb["cluster"].(map[string]any)["name"] != "mydb" {
		t.Errorf("scheduledBackup cluster = %v", sb["cluster"])
	}
	if sb["pluginConfiguration"].(map[string]any)["name"] != barmanCloudPluginName {
		t.Errorf("scheduledBackup plugin = %v", sb["pluginConfiguration"])
	}
	onDemand := onDemandBackupSpec("mydb")
	if onDemand["method"] != "plugin" || onDemand["pluginConfiguration"].(map[string]any)["name"] != barmanCloudPluginName {
		t.Errorf("on-demand backup = %v", onDemand)
	}
}

func TestDatabaseRecoveryRequiresCompleteBackupStore(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "restore-db", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{
			Plan: "free",
			Recovery: &appv1alpha1.DatabaseRecovery{
				SourceDatabase:         "source-db",
				SourceBackupServerName: "source-db-pg16",
			},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	r := &DatabaseReconciler{
		Client: cl,
		Scheme: scheme,
		Backup: BackupStore{DestinationPath: testStore.DestinationPath, EndpointURL: testStore.EndpointURL},
	}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err == nil || !strings.Contains(err.Error(), "no backup store is configured") {
		t.Fatalf("incomplete backup store recovery error = %v", err)
	}
	if err := cl.Get(context.Background(), req.NamespacedName, db); err != nil {
		t.Fatal(err)
	}
	if db.Status.Phase != appv1alpha1.DBPhaseFailed || len(db.Status.Conditions) == 0 || db.Status.Conditions[0].Reason != "RecoveryUnavailable" {
		t.Fatalf("recovery failure status = phase %q conditions %v", db.Status.Phase, db.Status.Conditions)
	}
}

func TestVersionedBackupServerName(t *testing.T) {
	if got := versionedBackupServerName("orders", "17"); got != "orders-pg17" {
		t.Errorf("versioned serverName = %q", got)
	}
	if got := versionedBackupServerName("orders", ""); got != "orders" {
		t.Errorf("legacy serverName = %q", got)
	}
}

func TestPoolerSpec(t *testing.T) {
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	p := poolerSpec("mydb", plan)
	if p["cluster"].(map[string]any)["name"] != "mydb" || p["type"] != "rw" {
		t.Errorf("pooler = %v", p)
	}
	if p["pgbouncer"].(map[string]any)["poolMode"] != "transaction" {
		t.Errorf("poolMode = %v", p["pgbouncer"])
	}
	// A replica's pooler fronts its replica cluster's read-write Service, the
	// designated primary, which is read only, with the primary's settings.
	replica := appv1alpha1.ReadReplicaClusterName("mydb", "analytics")
	if replicas := poolerSpec(replica, plan); replicas["type"] != "rw" || replicas["cluster"].(map[string]any)["name"] != replica ||
		!reflect.DeepEqual(replicas["pgbouncer"], p["pgbouncer"]) {
		t.Errorf("read replica pooler = %v, want type rw on %s with the primary's settings", replicas, replica)
	}
	// The extra port must not be named `pgbouncer`: CNPG would then drop its
	// default 5432 port, and every pooled URI already handed out would stop
	// connecting.
	ports := p["serviceTemplate"].(map[string]any)["spec"].(map[string]any)["ports"].([]any)
	want := []any{map[string]any{"name": "pgbouncer-pooled", "port": int64(6432), "protocol": "TCP", "targetPort": "pgbouncer"}}
	if !reflect.DeepEqual(ports, want) {
		t.Errorf("serviceTemplate ports = %v, want %v", ports, want)
	}
}

func TestCnpgClusterSpecHA(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})

	// HA off => instances stays at plan default (1 for free).
	noHA := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", highAvailability: false})
	if noHA["instances"] != int64(1) {
		t.Errorf("HA off: instances = %v, want 1", noHA["instances"])
	}
	if _, has := noHA["affinity"]; has {
		t.Error("HA off: affinity must not be set")
	}
	// A lone instance installs no PDB: CNPG's zero-disruption default would pin
	// autoscaled nodes while protecting nothing (ADR060 D8, w7/m90).
	if noHA["enablePDB"] != false {
		t.Errorf("HA off: enablePDB = %v, want false", noHA["enablePDB"])
	}
	// A lone instance checks readiness with a query the kubelet bounds, not
	// pg_isready's fixed 3s, so load alone does not take it off -rw (w8/298).
	readiness, _, _ := unstructured.NestedMap(noHA, "probes", "readiness")
	if readiness["type"] != cnpgProbeQuery || readiness["timeoutSeconds"] != singleInstanceReadinessTimeoutSeconds {
		t.Errorf("HA off: readiness = %v, want the query strategy with a %ds timeout", readiness, singleInstanceReadinessTimeoutSeconds)
	}

	// HA on => instances raised to 2 and REQUIRED anti-affinity set: CNPG's
	// default "preferred" type would let the pair share one node (w2/m171).
	ha := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", highAvailability: true})
	if ha["instances"] != int64(2) {
		t.Errorf("HA on: instances = %v, want 2", ha["instances"])
	}
	aff := ha["affinity"].(map[string]any)
	if aff["enablePodAntiAffinity"] != true || aff["podAntiAffinityType"] != "required" || aff["topologyKey"] != "kubernetes.io/hostname" {
		t.Errorf("HA on: affinity = %v, want enablePodAntiAffinity=true podAntiAffinityType=required topologyKey=kubernetes.io/hostname", aff)
	}
	// HA keeps CNPG's default disruption protection: the key is absent so the
	// projection withdraws a prior single-instance `false` on growth.
	if v, has := ha["enablePDB"]; has {
		t.Errorf("HA on: enablePDB = %v, want key absent (CNPG default)", v)
	}
	if v, has := ha["probes"]; has {
		t.Errorf("HA on: probes = %v, want key absent (CNPG defaults)", v)
	}

	// HA on a plan that already has >1 instances keeps the higher count.
	bigPlan, bigGB := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	bigHA := cnpgClusterSpec(clusterParams{plan: bigPlan, storageGB: bigGB, dbname: "d", owner: "d_user", highAvailability: true})
	if bigHA["instances"].(int64) < 2 {
		t.Errorf("HA on basic-1gb: instances = %v, want >= 2", bigHA["instances"])
	}
}

func TestSetLifecycleAnnotations(t *testing.T) {
	// Suspend + restart set both annotations.
	c := &unstructured.Unstructured{}
	setLifecycleAnnotations(c, true, "2026-07-09T10:00:00Z")
	anns := c.GetAnnotations()
	if anns[hibernationAnnotation] != "on" || anns[restartAnnotation] != "2026-07-09T10:00:00Z" {
		t.Errorf("annotations = %v", anns)
	}
	// Resume removes the hibernation annotation, keeps a prior restart stamp.
	setLifecycleAnnotations(c, false, "2026-07-09T10:00:00Z")
	anns = c.GetAnnotations()
	if _, has := anns[hibernationAnnotation]; has {
		t.Error("resume must remove the hibernation annotation")
	}
}

// TestCNPGWorkspaceLabelPropagated verifies that the workspace label is carried
// into CNPG pod templates via inheritedMetadata so same-workspace NetworkPolicy
// selectors reach the database. This is the invariant the w7/m33 policy split
// depends on: CNPG pods must keep the workspace label (for intra-workspace
// allow) but be excluded from the node/metadata egress deny by cnpg.io/cluster
// (which is set by CNPG itself on every managed pod, not by the operator).
func TestCNPGWorkspaceLabelPropagated(t *testing.T) {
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
	}

	const ws = "tea-testworkspace0001"
	const env = "env-testenvironment0001"
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: "dpg-wstest", Namespace: "default",
			Labels:      map[string]string{labelWorkspace: ws, labelEnvironment: env, labelNetworkIsolation: env},
			Annotations: map[string]string{appv1alpha1.AnnotationRegion: "oregon"},
		},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(db).WithStatusSubresource(&appv1alpha1.Database{}).Build()
	r := &DatabaseReconciler{Client: cl, Scheme: scheme}

	ctx := context.Background()
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	// First reconcile stamps the finalizer and requeues.
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	// Second reconcile reaches the CNPG Cluster CreateOrUpdate.
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}

	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatalf("CNPG Cluster not found: %v", err)
	}
	meta, _, _ := unstructured.NestedMap(cluster.Object, "spec", "inheritedMetadata", "labels")
	if got := meta[labelWorkspace]; got != ws {
		t.Errorf("inheritedMetadata.labels[%q] = %q, want %q — workspace label must be propagated to CNPG pods so same-workspace NetworkPolicy selectors work", labelWorkspace, got, ws)
	}
	if got := meta[labelEnvironment]; got != env {
		t.Errorf("inheritedMetadata.labels[%q] = %q, want %q — environment identity must reach CNPG pods for protected-environment NetworkPolicy selectors", labelEnvironment, got, env)
	}
	if got := meta["app.bex.co/component"]; got != "database" {
		t.Errorf("inheritedMetadata.labels[app.bex.co/component] = %q, want database — the log shipper must distinguish tenant databases from platform CNPG clusters", got)
	}
	// w4/m712: the database's pods carry its region (metadata only since
	// w10/m1020), and CNPG relabels running instances from inheritedMetadata
	// without a restart.
	if got := meta[labelRegion]; got != "oregon" {
		t.Errorf("inheritedMetadata.labels[%q] = %q, want oregon — an oregon database's pods must carry its region", labelRegion, got)
	}
	// w8/m136: an isolated environment's database leaves allow-same-namespace.
	if got := meta[labelNetworkIsolation]; got != env {
		t.Errorf("inheritedMetadata.labels[%q] = %q, want %q — an isolated environment's database must carry the isolation label", labelNetworkIsolation, got, env)
	}
	np := &networkingv1.NetworkPolicy{}
	if err := cl.Get(ctx, types.NamespacedName{Name: db.Name + "-environment-ingress", Namespace: db.Namespace}, np); err != nil {
		t.Fatalf("isolated database has no peer policy: %v", err)
	}
	if got := np.Spec.PodSelector.MatchLabels; len(got) != 1 || got[cnpgClusterLabel] != db.Name {
		t.Errorf("peer policy selects %v, want only this database's own pods (a shared selector would admit another environment's Apps to it)", got)
	}
	if peers := np.Spec.Ingress[0].From; len(peers) != 3 || peers[0].PodSelector.MatchLabels[labelNetworkIsolation] != env || peers[1].PodSelector.MatchLabels[labelEnvironment] != env || peers[2].PodSelector.MatchLabels[logicalExportDBLabel] != db.Name {
		t.Errorf("peers = %+v, want the environment's Apps and this database's export Jobs", peers)
	}
}

// TestLegacyDatabaseGainsPgStatStatements proves a pre-insights CNPG Cluster
// converges through an ordinary Database reconcile. CloudNativePG treats a
// pg_stat_statements.* parameter as the managed-extension switch: it adds the
// preload library, rolls PostgreSQL when required, and runs CREATE EXTENSION
// IF NOT EXISTS in every connectable database. A second reconcile must retain
// the same spec so the backfill cannot cause restart churn.
func TestLegacyDatabaseGainsPgStatStatements(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	for _, gvk := range []schema.GroupVersionKind{
		cnpgClusterGVK, cnpgScheduledBackupGVK, cnpgBackupGVK, cnpgPoolerGVK,
	} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
	}

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "legacy-insights", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free"},
	}
	legacy := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata": map[string]any{
			"name": "legacy-insights", "namespace": "default",
		},
		"spec": map[string]any{
			"instances": int64(1),
			"postgresql": map[string]any{
				"parameters": map[string]any{"work_mem": "4MB"},
			},
		},
	}}
	legacy.SetGroupVersionKind(cnpgClusterGVK)

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, legacy).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	r := &DatabaseReconciler{Client: cl, Scheme: scheme}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}

	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(context.Background(), req.NamespacedName, got); err != nil {
		t.Fatal(err)
	}
	params, _, _ := unstructured.NestedStringMap(got.Object, "spec", "postgresql", "parameters")
	preload, _, _ := unstructured.NestedStringSlice(got.Object, "spec", "postgresql", "shared_preload_libraries")
	if params[paramStatementTracking] != "top" || !reflect.DeepEqual(preload, []string{"pg_stat_statements"}) {
		t.Fatalf("legacy cluster did not gain managed pg_stat_statements config: params=%v preload=%v", params, preload)
	}
	firstSpec, _, _ := unstructured.NestedMap(got.Object, "spec")

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	again := &unstructured.Unstructured{}
	again.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(context.Background(), req.NamespacedName, again); err != nil {
		t.Fatal(err)
	}
	secondSpec, _, _ := unstructured.NestedMap(again.Object, "spec")
	if !reflect.DeepEqual(firstSpec, secondSpec) {
		t.Fatalf("pg_stat_statements backfill is not idempotent:\nfirst=%v\nsecond=%v", firstSpec, secondSpec)
	}
}

// TestClusterSpecTracksTopLevelStatements: w6/314. Every tenant Postgres, on
// any image and on a read replica, runs pg_stat_statements.track = top,
// PostgreSQL's default and Render's, where it ran all, which listed each
// statement a function ran as a Top Queries row of its own. A tenant's legacy
// declared value of any spelling wins, under the one spelling CloudNativePG's
// managed-extension switch matches, with no second entry beside it.
func TestClusterSpecTracksTopLevelStatements(t *testing.T) {
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{"18": "ghcr.io/bex-co/bex-operator:18.7-postgres-abc@sha256:0123"})
			}
			if _, _, params := clusterPostgresql(t, "18", nil); params[paramStatementTracking] != "top" {
				t.Errorf("%s = %v, want Render's top", paramStatementTracking, params[paramStatementTracking])
			}
			for _, declared := range []string{paramStatementTracking, " PG_Stat_Statements.Track "} {
				_, _, params := clusterPostgresql(t, "18", map[string]string{declared: "all", "work_mem": "8MB"})
				var spellings []string
				for name := range params {
					if strings.EqualFold(strings.TrimSpace(name), paramStatementTracking) {
						spellings = append(spellings, name)
					}
				}
				if params[paramStatementTracking] != "all" || len(spellings) != 1 || params["work_mem"] != "8MB" {
					t.Errorf("declared %q=all: parameters = %v, want the tenant's all as %s alone and work_mem kept", declared, params, paramStatementTracking)
				}
			}
		})
	}
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	primary := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, version: "18", dbname: "app", owner: "app"})
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	if replica, _, _ := unstructured.NestedStringMap(readReplicaClusterSpec(db, "a", primary, nil), "postgresql", "parameters"); replica[paramStatementTracking] != "top" {
		t.Errorf("read replica: %s = %q, want top", paramStatementTracking, replica[paramStatementTracking])
	}
}

// TestARunningClusterTracksTopLevelStatementsWithoutARoll: w6/314. A Cluster
// that ran all takes top on its next reconcile with its image and container
// kept: the setting reloads, so the operator rollout restarts no database.
func TestARunningClusterTracksTopLevelStatementsWithoutARoll(t *testing.T) {
	withBexOperands(t, map[string]string{"17": memoryTestOperand})
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "17"},
	}
	cl, project := clusterReconcileHarness(t, db)
	plan, gb := resolvePlan(db.Spec)
	p := clusterParams{plan: plan, storageGB: gb, version: "17", dbname: "app", owner: "app", namespace: db.Namespace}
	live := project(p)
	_ = unstructured.SetNestedField(live.Object, postgresResources("100m", "256Mi"), "spec", "resources")
	_ = unstructured.SetNestedField(live.Object, "all", "spec", "postgresql", "parameters", paramStatementTracking)
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	got := project(p)
	if tracking, _, _ := unstructured.NestedString(got.Object, "spec", "postgresql", "parameters", paramStatementTracking); tracking != "top" {
		t.Errorf("the running Cluster runs %s = %q, want top", paramStatementTracking, tracking)
	}
	if _, memory := clusterMemory(t, got.Object["spec"].(map[string]any)); memory != "256Mi" {
		t.Errorf("the Cluster runs %s, want the 256Mi it ran: the setting rolled its Pods", memory)
	}
	if image, _, _ := unstructured.NestedString(got.Object, "spec", "imageName"); image != memoryTestOperand {
		t.Errorf("imageName = %q, want %q kept", image, memoryTestOperand)
	}
}

func TestDatabasePublicFrontDoorStatus(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "orders", Namespace: "default"},
		Spec: appv1alpha1.DatabaseSpec{
			Public: true, Pooler: true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "analytics"}},
		},
		Status: appv1alpha1.DatabaseStatus{
			Host:                "orders-rw.default.svc",
			Port:                5432,
			SecretName:          "orders-app",
			PoolerHost:          "orders-pooler.default.svc",
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{{Name: "retired"}},
		},
	}
	r := &DatabaseReconciler{DBDomain: "db.example.test"}
	r.updateExternalAddressStatus(db, readReplicaState{provisioned: true})
	if db.Status.ExternalHost != "orders.db.example.test" || db.Status.PoolerExternalHost != "orders-pool.db.example.test" ||
		db.Status.ReservedExternalHost != db.Status.ExternalHost {
		t.Fatalf("public status hosts = %q / %q, reserved %q", db.Status.ExternalHost, db.Status.PoolerExternalHost, db.Status.ReservedExternalHost)
	}
	// The replica's own instance and its own PgBouncer, inside and outside
	// (w6/m467): never the primary Cluster's shared -ro Service.
	wantReplica := appv1alpha1.DatabaseReadReplicaStatus{
		Name: "analytics", InternalHost: "orders-ro-analytics.default.svc", ExternalHost: "orders-ro-analytics.db.example.test",
		PoolerHost: "orders-rp-analytics.default.svc", PoolerExternalHost: "orders-rp-analytics.db.example.test",
	}
	if got := db.Status.ReadReplicaStatuses; len(got) != 1 || got[0] != wantReplica {
		t.Fatalf("read replica status = %#v, want %#v", got, wantReplica)
	}
	// A declaration outside replica eligibility keeps its name, with no host:
	// nothing would answer one.
	unprovisioned := db.DeepCopy()
	r.updateExternalAddressStatus(unprovisioned, readReplicaState{})
	if got := unprovisioned.Status.ReadReplicaStatuses; len(got) != 1 || got[0] != (appv1alpha1.DatabaseReadReplicaStatus{Name: "analytics"}) {
		t.Fatalf("unprovisioned read replica status = %#v, want its name alone", got)
	}
	before := db.DeepCopy()
	db.Spec.Public = false
	db.Spec.IPAllowList = nil
	r.updateExternalAddressStatus(db, readReplicaState{provisioned: true})
	if db.Status.ExternalHost != "" || db.Status.PoolerExternalHost != "" || db.Status.ReadReplicaStatuses[0].ExternalHost != "" ||
		db.Status.ReadReplicaStatuses[0].PoolerExternalHost != "" {
		t.Fatal("external disable retained a primary, pooler or replica hostname")
	}
	// A private database keeps its reserved host, which its connection info
	// names as Render's does (w9/140); nothing routes it.
	if db.Status.ReservedExternalHost != "orders.db.example.test" {
		t.Fatalf("private reserved host = %q, want the public one", db.Status.ReservedExternalHost)
	}
	if db.Status.Host != before.Status.Host || db.Status.Port != before.Status.Port || db.Status.SecretName != before.Status.SecretName ||
		db.Status.PoolerHost != before.Status.PoolerHost || db.Status.ReadReplicaStatuses[0].InternalHost != before.Status.ReadReplicaStatuses[0].InternalHost ||
		db.Status.ReadReplicaStatuses[0].PoolerHost != before.Status.ReadReplicaStatuses[0].PoolerHost {
		t.Fatal("external disable changed internal connection information")
	}
	// Turning pooling off withdraws the replicas' pooled hosts with the primary's.
	db.Spec.Public, db.Spec.Pooler = true, false
	r.updateExternalAddressStatus(db, readReplicaState{provisioned: true})
	if got := db.Status.ReadReplicaStatuses[0]; got.PoolerHost != "" || got.PoolerExternalHost != "" || got.ExternalHost == "" {
		t.Fatalf("unpooled read replica status = %#v, want its direct hosts only", got)
	}
	// A platform with no database domain reserves no host, public or not.
	noDomain := &DatabaseReconciler{}
	for _, public := range []bool{true, false} {
		db.Spec.Public = public
		noDomain.updateExternalAddressStatus(db, readReplicaState{provisioned: true})
		if db.Status.ReservedExternalHost != "" || db.Status.ExternalHost != "" {
			t.Fatalf("public=%v with no domain: reserved %q, external %q", public, db.Status.ReservedExternalHost, db.Status.ExternalHost)
		}
	}
}
