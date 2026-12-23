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
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/json"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/types/tiers"
	"github.com/bex-co/bex/lego/types/tiers/connlimit"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cnpgClusterGVK is the CloudNativePG Cluster type. We project onto it via
// unstructured so the operator needn't vendor CNPG's Go API (and stays decoupled
// from its version).
var cnpgClusterGVK = schema.GroupVersionKind{Group: cnpgGroup, Version: "v1", Kind: "Cluster"}

// cnpgScheduledBackupGVK / cnpgPoolerGVK are the CloudNativePG resources the
// Database projects for durability (a daily base backup) and connection pooling
// (a PgBouncer instance). Projected via unstructured like the Cluster.
var cnpgScheduledBackupGVK = schema.GroupVersionKind{Group: cnpgGroup, Version: "v1", Kind: "ScheduledBackup"}
var cnpgBackupGVK = schema.GroupVersionKind{Group: cnpgGroup, Version: "v1", Kind: "Backup"}
var cnpgPoolerGVK = schema.GroupVersionKind{Group: cnpgGroup, Version: "v1", Kind: "Pooler"}

// barmanCloudObjectStoreGVK is the Barman Cloud plugin's ObjectStore — a NAMESPACED
// object the Cluster references by name. Projected via unstructured like the
// CNPG resources above, so the operator needn't vendor the plugin's Go API.
// (Named barmanCloud* rather than barman* to match barmanCloudPlugin above AND
// to stay clear of the retired in-tree CNPG field name that
// scripts/platform-deprecations-validate.sh greps for — this is the plugin's
// ObjectStore CRD, an entirely different thing that merely reads alike.)
var barmanCloudObjectStoreGVK = schema.GroupVersionKind{Group: "barmancloud.cnpg.io", Version: "v1", Kind: "ObjectStore"}

const (
	// componentDatabase is the app.bex.co/component value every tenant
	// Cluster's inheritedMetadata carries onto its instances and claims; the
	// platform's own CNPG clusters never set it.
	componentDatabase = "database"
	// pgPort is the Postgres listen + Service port.
	pgPort = 5432
	// hibernationAnnotation / restartAnnotation are the CNPG cluster annotations
	// the lifecycle verbs map onto: declarative hibernation (suspend/resume) and
	// a manual rolling restart (verb-as-timestamp).
	hibernationAnnotation = "cnpg.io/hibernation"
	restartAnnotation     = "kubectl.kubernetes.io/restartedAt"
	// recoverySource is the externalClusters entry name a restore-to-new Database
	// references from its bootstrap.recovery.
	recoverySource = "source"
	// bootstrapDatabase and bootstrapOwner name a Cluster's application
	// database and its owner, in bootstrap.initdb and bootstrap.recovery alike.
	bootstrapDatabase = "database"
	bootstrapOwner    = "owner"
	// backupSchedule is the daily base-backup cron (CNPG's 6-field form:
	// sec min hour dom mon dow) — 03:00 UTC.
	backupSchedule = "0 0 3 * * *"
	// barmanCloudPluginName is CNPG's stable plugin identifier. The namespaced
	// ObjectStore is installed by GitOps before the operator starts projecting
	// plugin-backed tenant databases.
	barmanCloudPluginName       = "barman-cloud.cloudnative-pg.io"
	tenantBackupObjectStoreName = "bex-tenant-postgres"
	// logicalExportRetention matches Render's documented logical-backup window.
	logicalExportRetention = 7 * 24 * time.Hour
	// logicalExportClientVersion is the pg_dump used when a Database's major
	// is not known: no spec.version and none observed yet. Such a Database was
	// created unversioned, so it runs the default major, never a newer one.
	logicalExportClientVersion = appv1alpha1.DefaultPostgresVersion
	logicalExportLabel         = "app.bex.co/export"
	logicalExportDBLabel       = "app.bex.co/database"
	logicalExportPollInterval  = 5 * time.Second
	// dbFinalizer is the finalizer stamped on every Database so the controller can
	// purge barman object-store backups after the CNPG Cluster is gone (w7/m12).
	// Decision: delete S3 backups on Database deletion (30d retention via CNPG's own
	// policy would not run once the Cluster is gone; explicit purge avoids unbounded
	// storage accumulation and prevents inadvertent restore from a deleted tenant's data).
	dbFinalizer                = "app.bex.co/db-finalizer"
	annotDBBackupPurgeComplete = "app.bex.co/backup-purge-complete"
	// Render's external Postgres TLS contract (render.com/docs/postgresql-creating-connecting
	// § TLS handshake errors, w6/m723): accept TLS 1.2 or higher with Render's three
	// ECDHE-RSA AEAD suites, plus their ECDHE-ECDSA counterparts so a database still
	// serving CNPG's private-CA ECDSA P-256 certificate admits the same TLS 1.2 clients.
	// TLS 1.3 keeps OpenSSL's three AEAD suites unchanged. Both parameters reload
	// without restarting PostgreSQL, and client_tls_ciphers reloads PgBouncer.
	postgresTLSMinProtocol = "TLSv1.2"
	postgresTLSMaxProtocol = "TLSv1.3"
	postgresTLSCiphers     = "ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-CHACHA20-POLY1305:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-ECDSA-AES256-GCM-SHA384"
)

func postgresTLSParameter(name string) bool {
	return name == "ssl_min_protocol_version" || name == "ssl_max_protocol_version" || name == "ssl_ciphers"
}

// BackupStore is the non-secret object-store contract shared by the GitOps
// Barman Cloud ObjectStore, logical exports, and finalizer purge jobs. The
// physical Cluster projection references the namespaced ObjectStore by name;
// exports and purge jobs still need these coordinates directly. All three
// fields must be set for the controller to enable either path.
type BackupStore struct {
	// DestinationPath is the S3 URL prefix, e.g. "s3://bex-tfstate/postgres".
	// CNPG namespaces each cluster under it by serverName.
	DestinationPath string
	// EndpointURL is the S3-compatible endpoint, e.g.
	// "https://s3.eu-central-2.wasabisys.com".
	EndpointURL string
	// S3Secret is a Secret (Database's namespace) with AWS_ACCESS_KEY_ID and
	// AWS_SECRET_ACCESS_KEY keys.
	S3Secret string
	// AgePublicKey, when non-empty, enables ADR050 Tier A client-side age
	// encryption of the snapshot before upload. It is the recipient public key
	// (safe to inline — the private half stays out-of-band in .env/CI); empty ⇒
	// plain upload, byte-identical to pre-ADR050. Only the KeyValue backup path
	// consumes it today; the Barman-backed Postgres archives use provider SSE
	// (ADR050 Tier B) instead, so this field does not gate configured().
	AgePublicKey string
}

// configured reports whether every field needed to project backups is present.
func (b BackupStore) configured() bool {
	return b.DestinationPath != "" && b.EndpointURL != "" && b.S3Secret != ""
}

// resolvePlan returns the plan (defaulting per the shared catalog — free)
// and the effective storage size in GB (never below the plan floor — storage
// only grows). The ladder is lego/types/tiers' postgres family, the Database
// sibling of the compute ladder resourcesForTier reads.
func resolvePlan(spec appv1alpha1.DatabaseSpec) (tiers.PostgresTier, int32) {
	plan := tiers.Postgres.Resolve(spec.Plan)
	return plan, growOnlyStorage(spec.StorageGB, plan.StorageGB)
}

func cnpgStorageGB(cluster *unstructured.Unstructured) int32 {
	size, found, err := unstructured.NestedString(cluster.Object, "spec", "storage", "size")
	if err != nil || !found {
		return 0
	}
	return storageQuantityGB(size)
}

func (r *DatabaseReconciler) databaseStorageIntent(
	ctx context.Context,
	db *appv1alpha1.Database,
	cluster *unstructured.Unstructured,
	desiredGB int32,
) (int32, ctrl.Result, bool, error) {
	if err := r.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); err != nil && !apierrors.IsNotFound(err) {
		result, failErr := r.dbFail(ctx, db, appv1alpha1.ReasonClusterReadFailed, err)
		return 0, result, true, failErr
	}
	currentGB, effectiveGB, shrink := growOnlyIntent(
		db.Status.AllocatedStorageGB, db.Status.ObservedStorageGB, db.Spec.StorageGB, desiredGB,
		cnpgStorageGB(cluster))
	if shrink {
		return 0, ctrl.Result{}, true, r.rejectDatabaseStorageShrink(ctx, db, currentGB, db.Spec.StorageGB)
	}
	return effectiveGB, ctrl.Result{}, false, nil
}

// growVolumes grows every live claim of the Database below storageGB, the
// primary Cluster's and each read replica's, before the Cluster asks
// CloudNativePG for that size. A bounded claim's filesystem bound is raised
// first (w6/m729), so the node grows the mounted filesystem to it the moment
// the claim is expanded; with the Secret behind, the node would refuse and
// retry until DatastoreVolumeKeyReconciler caught up.
//
// CloudNativePG grows claims from the Cluster's size itself, but not while an
// instance has stopped for lack of WAL space: ensureNoFailoverOnFullDisk
// (CloudNativePG 1.30.1) returns before the claims' resize, so a database
// whose WAL filled its disk never took the increase that rescues it, and the
// Cluster read "Not enough disk space" for good (w6/199). Nor does it while
// a hibernated Cluster is suspended. The size is the one the Cluster asks
// for (cnpgClusterSpec), so CNPG finds each claim already at it. A claim
// that cannot grow yet (unbound, a class without expansion, the namespace's
// storage quota) is left to CNPG and the next pass.
func (r *DatabaseReconciler) growVolumes(ctx context.Context, db *appv1alpha1.Database, storageGB int32) error {
	clusters := map[string]bool{db.Name: true}
	for _, replica := range db.Spec.ReadReplicas {
		clusters[appv1alpha1.ReadReplicaClusterName(db.Name, replica.IDKey())] = true
	}
	var claims corev1.PersistentVolumeClaimList
	if err := r.List(ctx, &claims, client.InNamespace(db.Namespace),
		client.MatchingLabels{appv1alpha1.LabelComponent: componentDatabase}); err != nil {
		return fmt.Errorf("list the database's volumes: %w", err)
	}
	for i := range claims.Items {
		pvc := &claims.Items[i]
		if !clusters[pvc.Labels[cnpgClusterLabel]] || !pvc.DeletionTimestamp.IsZero() ||
			pvcRequestedStorageGB(pvc) >= storageGB {
			continue
		}
		bounded, err := boundedClaim(ctx, r.Client, pvc)
		if err != nil {
			return err
		}
		if bounded {
			if err := ensureDatastoreVolumeKey(ctx, r.secretClient(), pvc, storageGB); err != nil {
				return fmt.Errorf("raise volume %s to %d GB: %w", pvc.Name, storageGB, err)
			}
		}
		outcome, err := expandPVCTo(ctx, r.Client, pvc, storageGB)
		if err != nil {
			return fmt.Errorf("grow volume %s to %d GB: %w", pvc.Name, storageGB, err)
		}
		if outcome == pvcExpanded {
			logf.FromContext(ctx).Info("grew a database volume", "pvc", pvc.Name, "sizeGB", storageGB)
		}
	}
	return nil
}

// clusterStorageClass is the class a Cluster's next claims take: a new
// Cluster takes the Postgres class. An existing Cluster on another class
// keeps it while the Postgres class is a separate one (w6/m729): its live
// volumes are whole-volume, about 10 GB whatever the database's size, and a
// standby or read replica bounded at that size could not hold a copy of a
// primary already past it. w4/m714 t005 moves such a database's volumes onto
// the Postgres class, one switchover each. Without a separate Postgres class
// a changed class reaches existing Clusters' new claims, as w4/m714 needed.
func clusterStorageClass(live *unstructured.Unstructured, postgres, datastore string) string {
	if postgres == datastore || live.GetResourceVersion() == "" {
		return postgres
	}
	if class, _, _ := unstructured.NestedString(live.Object, "spec", "storage", "storageClass"); class != "" {
		return class
	}
	return postgres
}

// clusterParams bundles the inputs the CNPG Cluster projection needs beyond the
// plan — kept as a struct so the growing set (backup, recovery, users, HA) stays
// readable and the projection remains a pure, unit-testable function.
type clusterParams struct {
	// name is the Database's, and so the Cluster's, name.
	name      string
	plan      tiers.PostgresTier
	storageGB int32
	// storageClass is the class the Cluster's new claims take
	// (postgresStorageClass, then clusterStorageClass).
	storageClass string
	version      string
	// runningVersion is the major the Database recorded the cluster runs
	// (status.currentVersion), and creating says the Cluster does not exist
	// yet. They pick an unversioned Database's image; runningVersion also
	// stands in for dataVersion until the Cluster reports one.
	runningVersion string
	// dataVersion is the major CNPG reports the data directory holds
	// (status.pgDataImageInfo.majorVersion). It moves to an upgrade's target
	// as soon as pg_upgrade succeeds, before the target's instance starts,
	// while runningVersion waits for that instance to be ready. Empty until
	// the Cluster reports it.
	dataVersion  string
	creating     bool
	currentImage string
	dbname       string
	owner        string
	// namespace is the Database's own namespace. It scopes the archive identity
	// a recovery reads from — see databaseArchiveBase.
	namespace string
	// monitoringConfigMap holds the extra exporter queries owned by this Database.
	monitoringConfigMap string
	// store is the object-store contract when the controller has one (nil => not
	// configured). It gates both this cluster's own plugin and a recovery read.
	// A cluster loads the WAL-archiver plugin when the plan opts in (plan.Backup)
	// and store is set — derived, not passed.
	store *BackupStore
	// backupServerName isolates physical archives by PostgreSQL major. CNPG
	// resets the system ID/timeline during pg_upgrade, so reusing one archive
	// prefix across majors can corrupt PITR history.
	backupServerName string
	// recovery, when non-nil (with store set), bootstraps the cluster by restoring
	// a source Database's backups instead of a fresh initdb.
	recovery *appv1alpha1.DatabaseRecovery
	// users are additional managed login roles (spec.managed.roles).
	users []appv1alpha1.DatabaseUser
	// deletedUsers are removed roles projected as retired NOLOGIN roles with a
	// NULL password so their credentials stop authenticating (codex #8, w4/m179).
	deletedUsers []string
	// highAvailability, when true, provisions a replicated cluster (≥2 instances,
	// primary + standby) with pod anti-affinity. Render's enableHighAvailability.
	highAvailability bool
	// parameters are additional postgresql.conf key-value overrides from
	// Database.spec.parameters. Merged on top of the built-in defaults;
	// shared_preload_libraries is always forced to include pg_stat_statements,
	// and max_connections is always the plan's.
	parameters map[string]string
	// serverAltDNSNames are public SNI names that CNPG must include in its
	// generated server certificate. Without these SANs, verify-full clients
	// would fail closed even when they trust the cluster's server CA.
	serverAltDNSNames []string
	// serverTLSSecret/serverCASecret, when set, replace CNPG's generated server
	// certificate with the issued publicly trusted one (w2/m245). CNPG rejects
	// serverAltDNSNames alongside them, so they supersede it.
	serverTLSSecret string
	serverCASecret  string
	// logicalReplication is Database.spec.logicalReplication: its publisher
	// role gets REPLICATION and the cluster bounds the WAL a slot may retain
	// (database_publication.go); its subscriber role joins
	// pg_create_subscription, and its 13-15 subscriptions' publishers are
	// externalClusters (database_subscription.go). nil projects none of it.
	logicalReplication *appv1alpha1.DatabaseLogicalReplication
	// datadog is the Database's Datadog monitoring, which adds the agent's
	// monitor role; datadogRetired keeps that role as absent once it is off
	// (datadogRole).
	datadog        *appv1alpha1.DatabaseDatadog
	datadogRetired bool
	// holdLogicalWorkers runs a recovered copy with no logical replication
	// worker, so the subscriptions its source's backup carried do not start
	// (holdsRecoveredSubscriptions).
	holdLogicalWorkers bool
	// pooled is Database.spec.pooler: the private host then serves PgBouncer
	// on Render's port 6432 beside the primary's 5432 (pooledDirectPort).
	pooled bool
}

func versionedBackupServerName(name, version string) string {
	if version == "" {
		return name
	}
	return fmt.Sprintf("%s-pg%s", name, version)
}

// dbArchiveMajors are the PostgreSQL majors a per-major archive generation can
// carry. Deleting a Database must clear every generation it ever wrote, not only
// the one it happens to be archiving into now.
var dbArchiveMajors = []string{"13", "14", "15", "16", "17", "18", "19"}

// databaseArchiveBase is a Database's UNVERSIONED barman archive identity: the
// prefix under the shared destination that its WAL and base backups live in,
// before any per-major "-pgNN" suffix.
//
// In the legacy shared apps namespace the identity stays the bare CR name, byte
// for byte — that is where every pre-ADR043 database already archives, and
// moving it would strand its history. Everywhere else it is namespace-scoped,
// because a Database name is unique only within its workspace: two namespaces
// holding the same name would otherwise share one prefix. That is not a
// cosmetic collision. barman refuses to archive into an occupied prefix
// ("Expected empty archive"), so the second database silently never backs up,
// and the delete-time purge — which walks prefixes, not objects — would erase
// the surviving database's archive along with the deleted one's (w7/040).
// Extends ADR074's workspace-scoped artifact identity to the Postgres archive.
func databaseArchiveBase(namespace, name string) string {
	if namespace == "" || namespace == defaultAppsNamespace {
		return name
	}
	return namespace + "-" + name
}

func databaseBackupServerNames(db *appv1alpha1.Database) (current, target string) {
	base := databaseArchiveBase(db.Namespace, db.Name)
	current = db.Status.BackupServerName
	if current == "" {
		current = base
	}
	target = current
	if db.Spec.Version != "" && db.Status.CurrentVersion != "" && db.Spec.Version != db.Status.CurrentVersion {
		target = versionedBackupServerName(base, db.Spec.Version)
	}
	return current, target
}

// databaseArchivePrefixes lists every archive prefix a Database may own, so the
// delete-time purge clears its own history and nothing else's: the generation it
// is archiving into right now (the status pin, which is authoritative even when
// it predates the current derivation), every per-major generation of its
// archive base, and its logical exports (logicalExportObjectKey): on Render a
// deleted database's backups and exports go with it (w5/222). Order is stable
// and the result is deduplicated.
func databaseArchivePrefixes(db *appv1alpha1.Database) []string {
	base := databaseArchiveBase(db.Namespace, db.Name)
	prefixes := make([]string, 0, len(dbArchiveMajors)+3)
	seen := make(map[string]bool, len(dbArchiveMajors)+3)
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		prefixes = append(prefixes, p)
	}
	add(base)
	for _, major := range dbArchiveMajors {
		add(versionedBackupServerName(base, major))
	}
	add(db.Status.BackupServerName)
	if base != "" { // an empty base would name every database's exports
		add(logicalExportsPrefix + "/" + base)
	}
	return prefixes
}

// databaseHasArchive reports whether the backup store may hold anything of
// this Database's. A downgrade to Free turns BackupsEnabled off but leaves the
// archive it wrote, and the status pin and export records with it, so those
// count too; a database that never had backups or exports has nothing to purge.
func databaseHasArchive(db *appv1alpha1.Database) bool {
	return db.Status.BackupsEnabled || db.Status.BackupServerName != "" || len(db.Status.Exports) > 0
}

// barmanCloudPlugin builds the CNPG-I reference used for both a Cluster's WAL
// archiver and a recovery externalCluster. serverName keeps each database and
// PostgreSQL-major generation in its existing isolated archive prefix.
func barmanCloudPlugin(serverName string, walArchiver bool) map[string]any {
	parameters := map[string]any{"barmanObjectName": tenantBackupObjectStoreName}
	if serverName != "" {
		parameters["serverName"] = serverName
	}
	plugin := map[string]any{
		"name":       barmanCloudPluginName,
		"parameters": parameters,
	}
	if walArchiver {
		plugin["isWALArchiver"] = true
	}
	return plugin
}

// canonicalNamespace reports whether obj lives in a namespace the reconciler is
// allowed to act on: the shared/bootstrap apps namespace ("default") or its own
// per-workspace namespace (namespace == workspace label). Any other namespace is
// a confused-deputy / cross-tenant write (codex #11). Shared by the Database and
// KeyValue reconcilers.
//
// DELIBERATELY looser than the App reconciler's twin (which refuses a labeled
// object in the bootstrap namespace, codex-security 2026-08 F11): Database and
// KeyValue CRs are still legitimately created labeled in the shared namespace
// (cmd/api logs it: "Databases/KeyValues stay in <appsNS>"), and the ADR043 D8
// cutover runbook leaves labeled twins there between its Steps 5 and 9. No
// shared-sink identity (Zot repo, htpasswd user, static prefix) is derived
// from a Database/KeyValue label, so the forged-identity class F11 closes for
// Apps does not exist here.
func canonicalNamespace(objMeta *metav1.ObjectMeta) bool {
	if objMeta.Namespace == defaultAppsNamespace {
		return true
	}
	ws := objMeta.Labels[labelWorkspace]
	return ws != "" && objMeta.Namespace == ws
}

// insightsMonitorRole is the PostgreSQL predefined role that makes the database
// owner able to read the activity the Insights surface is built to display.
//
// pg_stat_activity.query and pg_stat_statements.query are masked as
// `<insufficient privilege>` for every backend owned by a DIFFERENT role unless
// the caller holds pg_monitor (or is superuser). The insights path dials the
// tenant database as the owner (insights.go runInsight → the `-app` Secret's
// uri), so without this grant Active processes and Top queries render nothing
// but mask literals — w4/m115, observed live 2026-09-19 as 34 masked cells.
//
// pg_monitor is read-only by construction: it is the union of pg_read_all_stats,
// pg_read_all_settings and pg_read_all_data-adjacent *stat* visibility. It
// confers no DDL/DML power, and the insights connection keeps its own read-only
// envelope (read-only transaction + statement timeout) regardless.
const insightsMonitorRole = "pg_monitor"

// managedRoles projects the database owner plus any additional Database users
// onto CNPG spec.managed.roles.
//
// The owner is always projected, ensure:present, as a member of pg_monitor —
// declarative, so it converges on EXISTING databases at the next reconcile and
// needs no separate backfill. It deliberately carries no passwordSecret: CNPG
// only assigns a NULL password to roles it CREATES without one, and the owner
// always already exists (bootstrap.initdb creates it, or a restored base backup
// carries it), so the tenant's live credentials are left untouched. Naming the
// CNPG-generated `-app` Secret here would instead make the projection depend on
// a Secret the recovery bootstrap path does not always produce.
//
// Additional users are login roles ensured present, each with its password read
// from the referenced Secret (created by bex-api). DeletedUsers are retired, not
// dropped: ensure:present with login:false and a NULL password (codex #8,
// w4/m179). CNPG executes ensure:absent as a bare DROP ROLE, which PostgreSQL
// refuses while any grant or owned object references the role, leaving the
// login valid. ALTER ROLE ... NOLOGIN PASSWORD NULL never depends on the role's
// objects, and keeping the role preserves the tenant's tables and grants.
//
// The owner and every credential with owner privileges (Render's default
// users) may create databases, as Render documents: "Run `CREATE DATABASE
// <name>` … Use your instance's same internal and external URLs to connect,
// except substitute your new database's name as the final component"
// (render.com/docs/postgresql-creating-connecting § Adding multiple databases
// to a single instance, read 2026-11-11; w8/m155). A managed role's omitted
// attribute is false, so without `createdb` each of them was NOCREATEDB, and
// CNPG undid a manual ALTER ROLE. A role attribute is not inherited through
// membership, hence each default credential carries it itself. A retired
// login and an auxiliary user do not: neither is a default user.
//
// Note: CNPG revokes memberships not listed in inRoles, so the owner's role
// memberships are bex-owned from here on (ADR009). Returns nil only when there
// is nothing at all to project.
func managedRoles(owner string, users []appv1alpha1.DatabaseUser, deletedUsers []string) []any {
	// A reserved role (appv1alpha1.ReservedPostgresRole) is never projected,
	// present or absent: CNPG refuses to manage it and the whole
	// reconcile fails, which is how one add-user wedged a database even after
	// the user was deleted (w4/m170). bex-api refuses new ones; this heals the
	// specs that already carry one.
	if appv1alpha1.ReservedPostgresRole(owner) {
		owner = ""
	}
	users = slices.DeleteFunc(slices.Clone(users), func(u appv1alpha1.DatabaseUser) bool {
		return appv1alpha1.ReservedPostgresRole(u.Name)
	})
	deletedUsers = slices.DeleteFunc(slices.Clone(deletedUsers), appv1alpha1.ReservedPostgresRole)
	if owner == "" && len(users) == 0 && len(deletedUsers) == 0 {
		return nil
	}
	// Order matters for CloudNativePG role convergence (w5/m1056):
	//   1. Retired non-owner logins first (login:false, disablePassword:true, no
	//      inRoles) — creates roles absent at an earlier PITR targetTime and
	//      revokes any memberships they held in the backup before another role
	//      joins them, avoiding circular-membership errors.
	//   2. Create-time owner second — inherits pg_monitor plus retired non-owner
	//      logins when owner is the sole active default credential (no active
	//      owner-privileged user), or pg_monitor alone once rotated/retired.
	//   3. Active additional users last — each owner-privileged credential joins
	//      owner, every retired non-owner login, and every earlier owner-privileged
	//      credential, so every dependency already exists and the graph is strictly
	//      acyclic at any PITR targetTime.
	hasOwnerPrivUser := slices.ContainsFunc(users, func(u appv1alpha1.DatabaseUser) bool { return u.OwnerPrivileges })
	retired, ownerRetired := retiredNonOwnerRoles(owner, users, deletedUsers)

	roles := make([]any, 0, len(users)+len(retired)+1)
	for _, name := range retired {
		roles = append(roles, map[string]any{
			"name": name, cnpgEnsure: cnpgPresent, "login": false, "disablePassword": true,
		})
	}
	present := make(map[string]struct{}, len(users)+1)
	if owner != "" {
		present[owner] = struct{}{}
		roles = append(roles, ownerManagedRole(owner, ownerRetired, hasOwnerPrivUser, retired))
	}
	// A credential with owner privileges also joins every earlier one and every
	// retired login: whichever credential ran a migration owns its tables, and
	// the next default must keep reaching them after that one is deleted.
	// Joining only earlier credentials keeps the membership graph acyclic.
	inherited := make([]any, 0, 1+len(retired)+len(users))
	if owner != "" {
		inherited = append(inherited, owner)
	}
	for _, name := range retired {
		inherited = append(inherited, name)
	}
	for _, u := range users {
		if _, dup := present[u.Name]; dup {
			continue
		}
		present[u.Name] = struct{}{}
		role := map[string]any{"name": u.Name, cnpgEnsure: cnpgPresent, "login": true}
		if u.SecretName != "" {
			role["passwordSecret"] = map[string]any{"name": u.SecretName}
		}
		if u.OwnerPrivileges {
			role["createdb"] = true
			if len(inherited) > 0 {
				role["inRoles"] = slices.Clone(inherited)
			}
			inherited = append(inherited, u.Name)
		}
		roles = append(roles, role)
	}
	return roles
}

// retiredNonOwnerRoles is deletedUsers without the owner, blanks and
// duplicates, and whether the owner itself is retired. An active role wins over
// a stale same-name tombstone left by older API versions, avoiding
// contradictory managed-role entries during recreation.
func retiredNonOwnerRoles(owner string, users []appv1alpha1.DatabaseUser, deletedUsers []string) (retired []string, ownerRetired bool) {
	skip := make(map[string]struct{}, len(users)+len(deletedUsers))
	for _, u := range users {
		skip[u.Name] = struct{}{}
	}
	for _, name := range deletedUsers {
		if name == "" {
			continue
		}
		if name == owner {
			ownerRetired = true
			continue
		}
		if _, ok := skip[name]; ok {
			continue
		}
		skip[name] = struct{}{}
		retired = append(retired, name)
	}
	return retired, ownerRetired
}

// ownerManagedRole is the create-time owner's role. While it is still the
// only default credential it joins the retired logins, so it keeps reaching
// the tables they own.
func ownerManagedRole(owner string, ownerRetired, hasOwnerPrivUser bool, retired []string) map[string]any {
	inRoles := []any{insightsMonitorRole}
	if !ownerRetired && !hasOwnerPrivUser {
		for _, name := range retired {
			inRoles = append(inRoles, name)
		}
	}
	role := map[string]any{
		"name":     owner,
		cnpgEnsure: cnpgPresent,
		"login":    true,
		"createdb": true,
		"inRoles":  inRoles,
	}
	// A tombstoned owner is Render's "deleted" original user: retired like
	// any other login, but kept, with everything it owns.
	if ownerRetired {
		role["login"], role["disablePassword"] = false, true
		delete(role, "createdb")
	}
	return role
}

// conditionReservedRolesIgnored records which reserved roles managedRoles left
// out of the Cluster, so a skipped user is visible rather than silently absent.
const conditionReservedRolesIgnored = "ReservedRolesIgnored"

func noteReservedRoles(db *appv1alpha1.Database, owner string) {
	names := append([]string{owner}, db.Spec.DeletedUsers...)
	for _, u := range db.Spec.Users {
		names = append(names, u.Name)
	}
	reserved := slices.DeleteFunc(names, func(n string) bool { return !appv1alpha1.ReservedPostgresRole(n) })
	if len(reserved) == 0 {
		meta.RemoveStatusCondition(&db.Status.Conditions, conditionReservedRolesIgnored)
		return
	}
	slices.Sort(reserved)
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: conditionReservedRolesIgnored, Status: metav1.ConditionTrue, Reason: "ReservedByPostgreSQL",
		Message:            "not managed, reserved by PostgreSQL: " + strings.Join(slices.Compact(reserved), ", "),
		ObservedGeneration: db.Generation,
	})
}

// paramStatementTracking is pg_stat_statements' choice of which statements it
// records. A pg_stat_statements.* parameter is also CloudNativePG's switch to
// preload the library and create the extension in every database, matched by
// a case-sensitive prefix (ManagedExtension.IsUsed), so every Cluster carries
// it under this spelling.
const paramStatementTracking = "pg_stat_statements.track"

// cnpgClusterSpec builds the CloudNativePG Cluster .spec for a Database. Pure
// (no client) so the plan->Cluster projection is unit-testable. When p.recovery
// is set (with a backup store), the cluster bootstraps through the Barman Cloud
// plugin from a source Database's backups — a NEW instance, never in place.
// HA adds the one standby and sets pod anti-affinity to spread the primary and
// standby across nodes; read replicas are clusters of their own
// (readReplicaClusterSpec).
func cnpgClusterSpec(p clusterParams) map[string]any {
	instances := databaseInstanceCount(p.plan, p.highAvailability)
	spec := map[string]any{
		"instances": instances,
		"storage": map[string]any{
			"size": fmt.Sprintf("%dGi", p.storageGB),
			// CloudNativePG 1.30 builds a claim's class only when it creates
			// the claim and reconciles only the size of existing ones, so a
			// changed class reaches a new standby, replacement or replica
			// and every live volume stays where it is (w4/m714). Which
			// existing Clusters take one is clusterStorageClass's rule.
			"storageClass": datastoreStorageClass(p.storageClass),
		},
		// Above the plan's RAM on the 256 MB plans, so they hold the plan's
		// connections beside bex's own overhead (w6/m1156); PostgreSQL's
		// settings stay on the RAM (pgExtensionParameters), and a running
		// Cluster keeps its RAM until its Pods roll anyway (holdContainerMemory).
		"resources": postgresResources(p.plan.CPU, p.plan.ServerMemory()),
		// Every instance Pod CNPG generates runs under the datastore class, so
		// the workspace compute quota does not charge it (w2/m247). An existing
		// Cluster may withhold it until its Pods roll anyway (clusterPodsRoll).
		"priorityClassName": appv1alpha1.DatastorePriorityClassName,
		// A deleted instance ends its open sessions after this, so a pooled
		// primary hands over within Render's 30 s (w6/288).
		"smartShutdownTimeout": smartShutdownTimeoutSeconds,
	}
	// A single-instance Cluster gets no PodDisruptionBudget. CNPG's default
	// per-primary PDB allows zero disruptions, so it blocks every node drain
	// while protecting nothing: the lone instance moves with the same brief
	// downtime either way. After the 2026-08-09 rotation three such pods
	// pinned an autoscaled node for six days (ADR060 D8; w7/m90). Clusters with
	// standbys keep CNPG's default so a reader survives a drain. A lone
	// instance also gets a readiness check load cannot time out
	// (singleInstanceReadiness). Omitting the keys restores CNPG's defaults when
	// a Cluster grows from one instance. A Cluster with a standby waits before
	// an unplanned failover, as Render's does (haFailoverDelaySeconds).
	if instances == 1 {
		spec["enablePDB"] = false
		spec["probes"] = map[string]any{"readiness": singleInstanceReadiness()}
	} else {
		spec["failoverDelay"] = haFailoverDelaySeconds
	}
	// Pod anti-affinity: primary and standbys MUST land on distinct nodes so a
	// single node failure never takes out every instance. CNPG's default type is
	// "preferred", which lets the scheduler co-locate the pair when capacity is
	// short; Render's HA puts the standby on separate hardware, so the rule is
	// "required": a standby with no free node stays Pending (and the autoscaler
	// adds one) instead of silently sharing the primary's node (w2/m171).
	if p.highAvailability {
		spec["affinity"] = map[string]any{
			"enablePodAntiAffinity": true,
			"podAntiAffinityType":   "required",
			"topologyKey":           "kubernetes.io/hostname",
		}
	}
	image, bexOperand, settingsMajor := clusterOperand(p)
	if image != "" {
		spec["imageName"] = image
	}
	// Bootstrap: restore-to-new (PITR) when recovery is requested and a store is
	// available; otherwise a fresh, empty database.
	if p.recovery != nil && p.store != nil {
		// The restore names its application database and owner, the source's
		// pair that the archive holds, as initdb does below. Left out, CNPG
		// defaults both to `app`: it creates an empty `app` database and role
		// and writes the "-app" Secret, which connection info reads, for them
		// (w34/007). Named, CNPG finds both restored and creates neither, and
		// its instance manager sets the owner's password to the Secret's.
		rec := map[string]any{"source": recoverySource, bootstrapDatabase: p.dbname, bootstrapOwner: p.owner}
		if p.recovery.TargetTime != "" {
			rec["recoveryTarget"] = map[string]any{"targetTime": p.recovery.TargetTime}
		}
		spec["bootstrap"] = map[string]any{"recovery": rec}
		// serverName is what selects the source's archive prefix in the shared
		// destination. SourceBackupServerName is OPTIONAL — it exists only to pin
		// a specific PostgreSQL-major generation — so defaulting to it alone left
		// the parameter unset on every ordinary restore, and the barman plugin
		// then looks under the NEW cluster's own name, where nothing has ever been
		// written. Recovery failed with "no target backup found" for every managed
		// Postgres (w7/039). SourceDatabase is the source Database's CR name, which
		// IS its serverName (Database.status.backupServerName), so it is the
		// correct default.
		//
		// The default is the source's archive BASE, not its bare CR name: outside
		// the legacy apps namespace a Database archives under a namespace-scoped
		// prefix (w7/040), and the source always lives in this Database's own
		// namespace.
		sourceServerName := p.recovery.SourceBackupServerName
		if sourceServerName == "" {
			sourceServerName = databaseArchiveBase(p.namespace, p.recovery.SourceDatabase)
		}
		spec["externalClusters"] = []any{map[string]any{
			"name":   recoverySource,
			"plugin": barmanCloudPlugin(sourceServerName, false),
		}}
	} else {
		initdb := map[string]any{
			bootstrapDatabase: p.dbname,
			bootstrapOwner:    p.owner,
			// Create pg_stat_statements so top-queries introspection works
			// without a manual CREATE EXTENSION after provisioning.
			"postInitSQL": []any{"CREATE EXTENSION IF NOT EXISTS pg_stat_statements"},
		}
		maps.Copy(initdb, renderInitdb)
		spec["bootstrap"] = map[string]any{"initdb": initdb}
	}
	// Always load pg_stat_statements so the insights endpoints have it available.
	// Merge user-supplied parameters on top; shared_preload_libraries is forced
	// to include pg_stat_statements regardless of any user value. It rides CNPG's
	// dedicated spec.postgresql.shared_preload_libraries field — inside
	// `parameters` it is a "fixed configuration parameter" the admission webhook
	// rejects outright.
	// The logging, planner and memory settings Render's configuration file
	// runs (logParameters, w6/312; plannerParameters, w6/310), its worker
	// counts (workerParameters, w6/311) and its keepalives, standby delays and
	// time zone (sessionParameters, w6/313) sit under the tenant's parameters,
	// so a legacy declared value of any spelling wins. Every image takes them:
	// they are PostgreSQL's own, and every major takes them. They reload, so
	// an existing database adopts them without a restart, except
	// max_worker_processes, which a running Cluster keeps until a restart it
	// takes anyway (holdRestartParameter).
	defaults := plannerParameters(p.plan)
	maps.Copy(defaults, workerParameters())
	maps.Copy(defaults, logParameters())
	maps.Copy(defaults, sessionParameters())
	// pg_stat_statements records top-level statements, PostgreSQL's default
	// and Render's (w6/314): Query Insights lists what a client sends, and a
	// statement a function or procedure runs counts toward the call that ran
	// it, not as a row of its own. A tenant's legacy declared value of any
	// spelling wins, written as paramStatementTracking; the keys are sorted
	// so two spellings resolve the same way on every reconcile.
	pgParams := map[string]any{paramStatementTracking: "top"}
	for _, k := range slices.Sorted(maps.Keys(p.parameters)) {
		name := strings.ToLower(strings.TrimSpace(k))
		switch {
		case name == paramStatementTracking:
			pgParams[paramStatementTracking] = p.parameters[k]
		case name != "shared_preload_libraries" && name != paramMaxConnections && name != paramMaxReplicationSlots && !postgresTLSParameter(name) && !managedExtensionParameter(name) && !walParameter(name) && !logicalReplicationParameter(p, name):
			pgParams[k] = p.parameters[k]
			delete(defaults, name)
		}
	}
	maps.Copy(pgParams, defaults)
	// Platform TLS floor and suites (ADR009 §3, w6/m723): reloadable on existing
	// clusters; any legacy declared spelling is dropped above.
	pgParams["ssl_min_protocol_version"] = postgresTLSMinProtocol
	pgParams["ssl_max_protocol_version"] = postgresTLSMaxProtocol
	pgParams["ssl_ciphers"] = postgresTLSCiphers
	// max_connections is the plan's server figure, its connection limit plus
	// PostgreSQL's three superuser-reserved slots, as Render's configuration
	// file runs 103 on a 100-connection plan (tiers ServerMaxConnections,
	// w6/m1152), so a tenant holds the plan's limit. It is the platform's
	// (w6/134): a legacy declared value of any spelling is dropped above.
	// PgBouncer's pool (maxConnections - 10) and the SNI proxies' route
	// admission stay on the plan's limit. Changing it needs a PostgreSQL
	// restart, which CNPG takes by itself once it is written, so a running
	// Cluster keeps its figure until a restart it takes anyway
	// (holdRestartParameter).
	pgParams[paramMaxConnections] = strconv.Itoa(int(p.plan.ServerMaxConnections()))
	// max_replication_slots is Render's 10, or CloudNativePG's 32 where the
	// tenant's subscriptions set the count (replicationSlotsParameter). It is
	// the platform's too, a legacy declared value of any spelling dropped
	// above, and a running Cluster keeps its figure until a restart it takes
	// anyway (holdRestartParameter).
	pgParams[paramMaxReplicationSlots] = replicationSlotsParameter(p)
	// The WAL the database keeps follows its storage (walSizeParameters,
	// w6/m735), so a 1 GB database is not half WAL. A legacy declared value
	// of any spelling is dropped above; all three reload, and a storage
	// increase moves them on the reconcile that writes the new size.
	maps.Copy(pgParams, walSizeParameters(p.storageGB))
	// lz4 WAL compression (walCompressionParameters, w6/293) follows the
	// major whose settings the Cluster carries, as the operand's do: a 13 or
	// 14 data directory waiting on an in-place upgrade keeps it off, since the
	// old server CNPG's upgrade Job starts refuses lz4, and the target's
	// settings take it once pg_upgrade has moved the data directory. A legacy
	// declared value of any spelling is dropped above.
	maps.Copy(pgParams, walCompressionParameters(settingsMajor))
	// A publisher's replication slots may hold back at most a share of the
	// disk (slotWALKeepSize); the merge above drops a legacy declared value of
	// any spelling while it publishes. It is reloadable, and without a
	// publisher bex withdraws its value.
	if p.logicalReplication.Publishes() {
		pgParams[paramMaxSlotWALKeepSize] = slotWALKeepSize(p.storageGB)
	}
	slotSyncHBA := logicalSlotSync(p, spec, pgParams)
	if p.holdLogicalWorkers {
		pgParams[paramMaxLogicalReplicationWorkers] = "0"
	}
	preload := []any{"pg_stat_statements"}
	// A bex operand's extension allowlist (ADR092 D3) is only projected with
	// the image that carries it: on any other image these libraries do not
	// exist and the server would not start. While a major upgrade is pending
	// that is the source's operand, not the target image's (pendingUpgradeSource).
	if bexOperand {
		extension, libraries := operandExtensionSettings(p, settingsMajor)
		maps.Copy(pgParams, extension)
		preload = append(preload, libraries...)
	}
	postgresql := map[string]any{
		"parameters":               pgParams,
		"shared_preload_libraries": preload,
	}
	if slotSyncHBA != nil {
		postgresql["pg_hba"] = slotSyncHBA
	}
	spec["postgresql"] = postgresql
	if p.serverTLSSecret != "" {
		spec["certificates"] = map[string]any{
			"serverTLSSecret": p.serverTLSSecret,
			"serverCASecret":  p.serverCASecret,
		}
	} else if len(p.serverAltDNSNames) > 0 {
		spec["certificates"] = map[string]any{"serverAltDNSNames": stringsAsAny(p.serverAltDNSNames)}
	}
	// Durability: load the Barman Cloud plugin as the sole WAL archiver when the
	// plan opts in and the object-store contract is configured. Retention and S3
	// transport live on the namespaced ObjectStore; ScheduledBackup pins daily
	// base backups below.
	if p.plan.Backup && p.store != nil {
		spec["plugins"] = []any{barmanCloudPlugin(p.backupServerName, true)}
	}
	managed := map[string]any{"services": primaryServices(appv1alpha1.DatabasePrivateHost(p.name), p.pooled)}
	if roles := withDatadogRole(managedRoles(p.owner, p.users, p.deletedUsers), p); roles != nil {
		if lr := p.logicalReplication; lr != nil {
			markPublisherRole(roles, lr.PublisherRole)
			if lr.SubscriberRole != "" && hasPgCreateSubscription(p) {
				markSubscriberRole(roles, lr.SubscriberRole)
			}
		}
		managed["roles"] = roles
	}
	spec["managed"] = managed
	// The 13-15 subscriptions' publishers join a recovered database's source
	// rather than replace it: the bootstrap stanza still names that entry.
	if entries := subscriptionExternalClusters(p.logicalReplication, p.name); len(entries) > 0 {
		existing, _ := spec["externalClusters"].([]any)
		spec["externalClusters"] = append(existing, entries...)
	}
	return spec
}

// scheduledBackupSpec builds a CNPG ScheduledBackup .spec: a daily base backup
// of the cluster to object storage (WAL archiving from the Cluster's plugin is
// what actually enables PITR; this pins recovery windows down).
func scheduledBackupSpec(clusterName string) map[string]any {
	return map[string]any{
		"schedule":             backupSchedule,
		"backupOwnerReference": "self",
		"immediate":            true,
		cnpgClusterRef:         map[string]any{"name": clusterName},
		"method":               "plugin",
		"pluginConfiguration":  map[string]any{"name": barmanCloudPluginName},
	}
}

func onDemandBackupSpec(clusterName string) map[string]any {
	return map[string]any{
		cnpgClusterRef:        map[string]any{"name": clusterName},
		"method":              "plugin",
		"pluginConfiguration": map[string]any{"name": barmanCloudPluginName},
	}
}

// cnpgReadWrite is CNPG's read-write Service type, as a Pooler's type and a
// managed Service's selector: a cluster's primary, or a replica cluster's
// designated primary.
const cnpgReadWrite = "rw"

// poolerName is the primary's CNPG Pooler, and so the Service, behind its
// pooled URL. Each read replica's is appv1alpha1.ReadReplicaPoolerName.
func poolerName(db string) string { return appv1alpha1.DatabasePoolerName(db) }

// legacyReplicaPoolerName is the one PgBouncer w6/m458 shared among a
// database's replicas, fronting the primary Cluster's -ro Service. Each
// replica has its own since w6/m467, and the reconcile deletes it.
func legacyReplicaPoolerName(db string) string { return db + "-pooler-ro" }

// poolerSpec builds a CNPG Pooler .spec: a single-instance PgBouncer in
// transaction mode fronting the read-write Service of clusterName (the
// primary, or a read replica cluster's designated primary, which is read
// only), with Render's settings for the plan (pgbouncerParameters). CNPG
// creates a Service named after the Pooler that the pooled URLs target. Its
// template adds appv1alpha1.PoolerPort onto PgBouncer's named container port.
// CNPG adds its default `pgbouncer`/5432 port unless the template already
// names one `pgbouncer`, so the Service serves both.
func poolerSpec(clusterName string, plan tiers.PostgresTier) map[string]any {
	return map[string]any{
		cnpgClusterRef: map[string]any{"name": clusterName},
		"instances":    int64(1),
		"type":         cnpgReadWrite,
		"pgbouncer":    map[string]any{"poolMode": "transaction", "parameters": pgbouncerParameters(plan)},
		"template":     poolerTemplate(),
		"serviceTemplate": map[string]any{"spec": map[string]any{"ports": []any{
			map[string]any{"name": "pgbouncer-pooled", "port": int64(appv1alpha1.PoolerPort), "protocol": "TCP", "targetPort": "pgbouncer"},
		}}},
	}
}

// pgbouncerParameters are Render's managed PgBouncer settings
// (render.com/docs/postgresql-connection-pooling, read 2026-11-17, w6/m458)
// plus the TLS 1.2 cipher suites matching PostgreSQL (w6/m723; CNPG v1.30.1
// does not admit client_tls_protocols, so the floor stays PgBouncer's default
// "secure", which accepts TLS 1.2 and TLS 1.3 and refuses TLS 1.0/1.1):
// 30,000 clients on few server connections, a pool of the plan's
// max_connections minus the 10 Render reserves, an idle client closed after a
// day, and a failed server login retried after 2 s. Every one is reloadable:
// CNPG rewrites pgbouncer.ini and issues RELOAD, so a plan change resizes the
// pool without dropping a client.
func pgbouncerParameters(plan tiers.PostgresTier) map[string]any {
	pool := strconv.Itoa(int(plan.PoolerPoolSize()))
	return map[string]any{
		"max_client_conn":     strconv.Itoa(connlimit.PostgresPoolerMaxClientConn),
		"default_pool_size":   pool,
		"max_db_connections":  pool,
		"client_idle_timeout": "86400",
		"server_login_retry":  "2",
		"client_tls_ciphers":  postgresTLSCiphers,
	}
}

// cidrMiddlewareSpec is the flat-CIDR variant every inbound-IP layer renders
// on App HTTP ingress: the service's own rules, the environment layer
// (spec.environmentIPAllowList, w4/m28) and the workspace layer
// (spec.workspaceIPAllowList, w9/m388).
func cidrMiddlewareSpec(cidrs []string) map[string]any {
	return map[string]any{"ipAllowList": map[string]any{"sourceRange": stringsAsAny(cidrs)}}
}

// stringsAsAny converts a string list to the []any an unstructured spec holds.
func stringsAsAny(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// deleteOptionalObject best-effort deletes an optional owned object (a Traefik
// route/middleware, a CNPG ScheduledBackup/Pooler), treating NotFound and
// NoMatch (the CRD not installed — e.g. envtest or a cluster without that
// operator) as "nothing to delete". Shared by the Database and KeyValue cleanup.
func deleteOptionalObject(ctx context.Context, c client.Client, o *unstructured.Unstructured) error {
	// Existence check first (w7/m84). An optional object is absent on every
	// steady-state pass of the owner that might have had one, so a blind Delete
	// is a per-reconcile, per-owner API round trip that deletes nothing — three
	// of them per App, for the Traefik middlewares alone.
	//
	// Through the manager's client the check is a cache read, unstructured
	// included (ManagerClientOptions, w22/m1132), so an absent object costs no
	// request at all. A cache that has not yet seen an object created moments
	// ago skips its delete until a later pass. uncachedUnstructuredKinds and an
	// uncached client still pay a 404 GET, which at least stays off the API
	// server's mutating flow and out of the write audit stream.
	//
	// Spelled out rather than delegated to deleteAndWait because only this path
	// must also treat NoMatch (the CRD absent) as "nothing to delete". Callers
	// holding an object they just LISTED know it exists and must call
	// deleteTolerantly directly instead, or the check is pure waste.
	if err := c.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return nil
		}
		return err
	}
	return deleteTolerantly(ctx, c, o)
}

// deleteTolerantly deletes o, treating "already gone" and "CRD not installed" as
// success.
func deleteTolerantly(ctx context.Context, c client.Client, o client.Object) error {
	if err := c.Delete(ctx, o); err != nil && !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err) {
		return err
	}
	return nil
}

// DatabaseReconciler projects a Database into a CloudNativePG Cluster and
// surfaces the connection info. Optionally exposes an external SNI endpoint via
// Traefik, off-cluster backups (Barman Cloud plugin + ScheduledBackup), a
// PgBouncer Pooler, and an IP-allowlist middleware. It is a thin executor —
// CNPG does the actual Postgres lifecycle.
type DatabaseReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Recorder emits a Kubernetes Event for every automatic storage increase.
	// Nil is allowed in tests and disables Event emission only.
	Recorder record.EventRecorder
	// DiskUsageReader reads the fullest CNPG PVC's kubelet usage sample. Nil
	// leaves the field round-trippable but disables the automatic control loop.
	DiskUsageReader DatabaseDiskUsageReader
	// WALArchiveStallReader detects a WAL archive that hangs instead of
	// failing, which CNPG still reports as ContinuousArchiving=True (w5/175).
	// Nil mirrors CNPG's condition alone.
	WALArchiveStallReader WALArchiveStallReader
	// WALArchiveLastArchivedReader reads the last successful WAL archival time
	// when WALArchiving becomes False (w37/m1014). Nil leaves
	// status.walArchiveCoverageEnd unset unless a stall sample supplies it.
	WALArchiveLastArchivedReader WALArchiveLastArchivedReader
	// ReadReplicaSyncReader probes each ready read replica's CNPG instance
	// manager (/pg/status) to detect stopped streaming (w4/m511). Nil skips
	// sync probing in unit tests that do not run a status server.
	ReadReplicaSyncReader ReadReplicaSyncReader
	// ReadReplicaStaleAfter overrides readReplicaStaleAfter (2 minutes) in
	// tests. Zero uses the package default.
	ReadReplicaStaleAfter time.Duration
	// DBDomain is the wildcard base for external endpoints, e.g. "db.bex.co".
	// Empty => Public databases get no external route.
	DBDomain string
	// PublicCertIssuer is the cert-manager ClusterIssuer (BEX_DB_CLUSTER_ISSUER)
	// that issues each public Database a publicly trusted server certificate
	// (database_public_tls.go). Empty => public endpoints keep CNPG's generated
	// certificate, verified against the cluster's own CA.
	PublicCertIssuer string
	// PublicCertRoots are the roots an issued public certificate must chain to.
	// Nil uses the system pool; tests inject their own CA.
	PublicCertRoots *x509.CertPool
	// Backup is the object-store target for backups + PITR. Unset (any field
	// empty) => backups are disabled for every plan (recovery unavailable).
	Backup BackupStore
	// ExportRetention overrides the seven-day logical-export retention in tests.
	// Zero uses logicalExportRetention.
	ExportRetention time.Duration
	// Now is a test clock. Nil uses time.Now.
	Now func() time.Time
	// BackupSourceNamespace holds the GitOps-installed ObjectStore + S3
	// credential that tenant namespaces are projected from (ADR043 D8.4). It is
	// the shared apps namespace (BEX_APPS_NAMESPACE). Empty disables projection,
	// which is correct for a single-namespace deployment: the Database is
	// already beside the originals.
	BackupSourceNamespace string
	// WorkspaceBackupKeys, when set, requires each workspace's own backup key
	// (BEX_TENANT_BACKUP_KEYS=workspace): the shared key is never projected,
	// and a datastore's backups wait for this minter instead.
	WorkspaceBackupKeys *TenantBackupCredentials
	// StorageClass is BEX_DATASTORE_STORAGE_CLASS (empty is
	// datastoreStorageClass's default): production's whole-volume LUKS class,
	// whose passphrases DatastoreVolumeKeyReconciler mints (w4/m714). A
	// Cluster made on it keeps it while PostgresStorageClass names another
	// (clusterStorageClass).
	StorageClass string
	// PostgresStorageClass is BEX_POSTGRES_STORAGE_CLASS, the class a new
	// Cluster's instances claim (postgresStorageClass; empty is StorageClass).
	// Production names the bounded LUKS class, so a database's filesystem is
	// its storage size (w6/m729).
	PostgresStorageClass string
	// SecretClient reads and writes this Database's derived Secrets. It must be
	// an UNCACHED client — see KeyValueReconciler.SecretClient for why the
	// manager's Secret informer cannot simply be widened. Nil falls back to the
	// cached client.
	SecretClient client.Client
	// ConfigMapClient accesses monitoring ConfigMaps without a cluster-wide
	// informer. Only the tenant and shared apps namespaces grant these writes.
	ConfigMapClient client.Client
	// EndpointReader reads the primary Service's EndpointSlices on demand at
	// a recovery's first Ready transition, without starting another informer.
	EndpointReader client.Reader
	// FinalizerOverrunAfter overrides finalizerOverrunAfter — the window past
	// which a still-running Database finalization is surfaced as DeletionStalled
	// (w8/012). Zero uses the package default; tests set a tiny duration.
	FinalizerOverrunAfter time.Duration
}

// secretClient prefers the uncached reader for tenant-namespace Secret access
// — the same escape hatch the App path uses (AppReconciler.buildPlaneClient) —
// falling back to the cached client when no uncached one is wired.
func (r *DatabaseReconciler) secretClient() client.Client {
	return cmp.Or(r.SecretClient, r.Client)
}

// +kubebuilder:rbac:groups=app.bex.co,resources=databases,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=app.bex.co,resources=databases/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=app.bex.co,resources=databases/finalizers,verbs=update
// The direct host's PgBouncer EndpointSlice is written and read back without
// an informer (reconcilePooledHost, w6/m1095).
// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;create;update;delete
// +kubebuilder:rbac:groups=postgresql.cnpg.io,resources=clusters;backups;scheduledbackups;poolers;databases;publications;subscriptions,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=postgresql.cnpg.io,resources=clusters/status,verbs=patch
// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims,verbs=get;list;watch;patch
// reconcileTenantBackupStore reads the GitOps-installed ObjectStore in the apps
// namespace and projects it into each tenant namespace (ADR043 D8.4). Without
// this grant the read fails closed and EVERY backup-enabled Database created in
// a tenant namespace lands in phase Failed with BackupStoreUnavailable — which
// is what production did until w7/m77/t007's rehearsal reproduced it.
// Least privilege (w7/m7): no list/watch, because the manager's client reads
// ObjectStores direct (uncachedUnstructuredKinds). The finalizer only deletes
// the named tenant store, which is shared by every Database in the namespace.
// +kubebuilder:rbac:groups=barmancloud.cnpg.io,resources=objectstores,verbs=get;create;update;patch
// +kubebuilder:rbac:groups=barmancloud.cnpg.io,resources=objectstores,resourceNames=bex-tenant-postgres,verbs=delete
// +kubebuilder:rbac:groups=traefik.io,resources=ingressroutetcps;middlewaretcps,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=cert-manager.io,resources=certificates,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;delete
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch;update
// +kubebuilder:rbac:groups="",resources=resourcequotas,verbs=get;list;watch
// Secrets access is namespace-scoped to the apps namespace via deploy/gitops/base/operator-apps-rbac.yaml.

// upsertOwned creates-or-updates an owned unstructured object (gvk/name in the
// owner's namespace), applying spec and stamping an owner reference so the
// object is garbage-collected with its owner. Shared by the Database and
// KeyValue reconcilers.
func upsertOwned(ctx context.Context, c client.Client, scheme *runtime.Scheme, owner client.Object, gvk schema.GroupVersionKind, name string, spec map[string]any) error {
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(gvk)
	o.SetName(name)
	o.SetNamespace(owner.GetNamespace())
	return upsertOwnedObject(ctx, c, scheme, owner, o, spec)
}

// upsertOwnedObject is upsertOwned for a caller holding o (its GVK, name and
// namespace set), which is left holding the live object afterwards.
func upsertOwnedObject(ctx context.Context, c client.Client, scheme *runtime.Scheme, owner client.Object, o *unstructured.Unstructured, spec map[string]any) error {
	_, err := controllerutil.CreateOrUpdate(ctx, c, o, func() error {
		if err := projectUnstructuredSpec(o, spec); err != nil {
			return err
		}
		return controllerutil.SetControllerReference(owner, o, scheme)
	})
	return lostCreateRace(err)
}

// lostCreateRace returns the AlreadyExists a CreateOrUpdate meets as the
// Conflict it is. CreateOrUpdate creates only after its read found nothing, so
// AlreadyExists means that read was behind: an informer cache that has not yet
// seen an object an earlier pass created (ManagerClientOptions, w22/m1132), or
// another writer that got there first. Either way the next pass reads the
// object and updates it. Every failure path already retries a Conflict without
// recording it (AppReconciler.fail, transientAPIError), where AlreadyExists
// would fail an App's open deploy over a cache a few milliseconds behind.
func lostCreateRace(err error) error {
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	var resource schema.GroupResource
	var name string
	if status, ok := errors.AsType[*apierrors.StatusError](err); ok && status.ErrStatus.Details != nil {
		details := status.ErrStatus.Details
		resource, name = schema.GroupResource{Group: details.Group, Resource: details.Kind}, details.Name
	}
	return apierrors.NewConflict(resource, name, err)
}

// stampFinalizer adds the finalizer so deletion goes through the reconciler's
// teardown path, reporting whether the caller must return now. The finalizer
// update doesn't bump generation, so the requeue re-runs this reconcile against
// the stamped object. Shared by the App, Database, and KeyValue reconcilers.
func stampFinalizer(ctx context.Context, c client.Client, obj client.Object, finalizer string) (ctrl.Result, bool, error) {
	if !controllerutil.AddFinalizer(obj, finalizer) {
		return ctrl.Result{}, false, nil
	}
	if err := c.Update(ctx, obj); err != nil {
		return ctrl.Result{}, true, err
	}
	return ctrl.Result{RequeueAfter: settleRequeue}, true, nil
}

// deleteOwned best-effort removes an owned optional object by gvk/name in the
// owner's namespace.
func deleteOwned(ctx context.Context, c client.Client, owner client.Object, gvk schema.GroupVersionKind, name string) error {
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(gvk)
	o.SetName(name)
	o.SetNamespace(owner.GetNamespace())
	return deleteOptionalObject(ctx, c, o)
}

func (r *DatabaseReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var db appv1alpha1.Database
	if err := r.Get(ctx, req.NamespacedName, &db); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Deletion: the CNPG Cluster, ScheduledBackup, and Pooler are owned by the
	// Database and garbage-collected via owner refs.
	// The finalizer waits for the Cluster to be fully gone before purging S3
	// backups so we don't race with in-flight WAL archiving (w7/m12).
	if !db.DeletionTimestamp.IsZero() {
		return r.handleDBDeletion(ctx, req, &db)
	}
	// codex #11: refuse a Database outside its canonical tenant namespace before
	// adding a finalizer or creating dependent resources. A compromised bex-api
	// ServiceAccount has cluster-wide Database CRUD; without this guard it could
	// place a Database in a platform or foreign-tenant namespace and drive the
	// operator as a confused deputy (the same threat the App admission policy closes).
	if !canonicalNamespace(&db.ObjectMeta) {
		logf.FromContext(ctx).Info("refusing Database outside a canonical tenant namespace (codex #11)",
			"namespace", db.Namespace, "name", db.Name)
		return ctrl.Result{}, nil
	}
	if res, done, err := stampFinalizer(ctx, r.Client, &db, dbFinalizer); done {
		return res, err
	}
	// A recovery whose restore failed is terminal until deleted (ADR009
	// § Recovery statuses, w36/m840): short-circuit before provisioning PVCs,
	// Poolers, read replicas, exports, or settleSuspended so mutations cannot
	// erase ReasonRecoveryFailed or create billable sub-resources.
	if restore, failed := recordedRecoveryFailure(&db); failed {
		return r.settleRecoveryRestore(ctx, &db, restore, 0)
	}

	diskRequeue, err := r.applyDiskUsage(ctx, &db)
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonDiskAutoscalingFailed, err)
	}

	plan, storageGB := resolvePlan(db.Spec)
	dbname := db.Spec.EffectiveDatabaseName(db.Name)
	owner := db.Spec.EffectiveDatabaseUser(db.Name)

	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName(db.Name)
	cluster.SetNamespace(db.Namespace)
	storageGB, result, done, err := r.databaseStorageIntent(ctx, &db, cluster, storageGB)
	if done || err != nil {
		return result, err
	}

	backups, reason, err := r.prepareBackups(ctx, &db, plan, cluster)
	if err != nil {
		return r.dbFail(ctx, &db, reason, err)
	}
	if backups.keyPending {
		// No Cluster archives through a credential with no key in it: a new
		// paid Database, or one turning paid, waits the few seconds the
		// minter takes. The condition records the wait.
		if err := updateStatusIfChanged(ctx, r.Client, &db); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: backupKeyRequeue}, nil
	}

	if err := r.growVolumes(ctx, &db, storageGB); err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
	}
	noteReservedRoles(&db, owner)
	// The owner's password, Render's 32 characters, before CloudNativePG
	// would generate its own for the Cluster created below.
	if cluster.GetResourceVersion() == "" {
		if err := r.ensureApplicationSecret(ctx, &db, dbname, owner); err != nil {
			return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
		}
	}
	publicNames := databaseServerAltDNSNames(&db, r.DBDomain)
	publicTLS := r.preparePublicTLS(ctx, &db, cluster, publicNames)
	serverTLSSecret, serverCASecret := "", ""
	if publicTLS.wired {
		serverTLSSecret, serverCASecret = databasePublicTLSName(&db), databasePublicCAName(&db)
	}
	monitoring, monitoringRequeue := r.preparePostgresMonitoring(ctx, &db, cluster)
	// The Datadog agent's Secret comes before the Cluster that names it. A
	// failure only delays the monitoring: the database itself goes on.
	if err := r.reconcileDatadogAgentSecret(ctx, &db, cluster); err != nil {
		logf.FromContext(ctx).Error(err, "reconciling the Datadog agent's Secret", "name", db.Name)
		monitoringRequeue = soonerRequeue(monitoringRequeue, settleRequeue)
	}
	// The primary's max_worker_processes before this pass: its read replicas
	// never go below it, since a lower figure written now reaches the primary
	// only with the restart it starts (replicaWorkerProcesses).
	primaryWorkers := clusterWorkerProcesses(cluster)
	preloadHeld, err := r.reconcileCluster(ctx, &db, cluster, clusterParams{
		name: db.Name, plan: plan, storageGB: storageGB, storageClass: postgresStorageClass(r.PostgresStorageClass, r.StorageClass),
		version: db.Spec.Version, runningVersion: db.Status.CurrentVersion, dbname: dbname, owner: owner, store: backups.store, namespace: db.Namespace,
		backupServerName: backups.targetServerName,
		recovery:         db.Spec.Recovery, users: db.Spec.Users,
		deletedUsers:        db.Spec.DeletedUsers,
		highAvailability:    db.Spec.HighAvailability,
		parameters:          db.Spec.Parameters,
		serverAltDNSNames:   publicNames,
		serverTLSSecret:     serverTLSSecret,
		serverCASecret:      serverCASecret,
		logicalReplication:  db.Spec.LogicalReplication,
		monitoringConfigMap: monitoring,
		pooled:              db.Spec.Pooler,
	})
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
	}
	tlsRequeue, err := r.settlePublicTLS(ctx, &db, cluster, publicTLS)
	if err != nil {
		return ctrl.Result{}, err
	}
	r.reconcileApplicationDatabase(ctx, &db, cluster, dbname, owner)
	r.reconcileLogicalReplication(ctx, &db, dbname)
	if err := reconcileEnvironmentPeerPolicy(ctx, r.Client, r.Scheme, &db, db.Labels[labelNetworkIsolation], "-environment-ingress", map[string]string{cnpgClusterLabel: db.Name}, &metav1.LabelSelector{MatchLabels: map[string]string{logicalExportDBLabel: db.Name}}); err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonNetworkPolicyFailed, err)
	}

	// CNPG's Secret first: a default credential's own Secret copies its host.
	internalHost := r.databaseInternalHost(ctx, &db)
	if err := r.reconcileApplicationSecretHost(ctx, &db, internalHost); err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
	}
	connectionSecret, err := r.reconcileDefaultConnectionSecret(ctx, &db, cluster)
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
	}
	r.stampConnectionStatus(&db, internalHost, storageGB, backups, connectionSecret)

	if reason, err := r.reconcileScheduledBackup(ctx, &db, backups.enabled); err != nil {
		return r.dbFail(ctx, &db, reason, err)
	}
	r.stampLastBackupStatus(ctx, &db, backups.enabled)

	// --- logical exports: pg_dump directory archive -> object store ---
	exportRequeue, err := r.reconcileExports(ctx, &db, backups.storeConfigured)
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonExportFailed, err)
	}

	// --- PgBouncer Pooler when requested ---
	// Never return early when poolerRequeue is true (<db>-app Secret absent):
	// recovery failure detection (recoveryRestore), replica reconciliation,
	// and status persistence must still run so a failed pooled PITR recovery
	// transitions to recovery_failed instead of wedging in recovery_in_progress
	// (w5/m1057 t002). Readiness holds off Ready while poolerRequeue is true.
	poolerRequeue, err := r.reconcilePooler(ctx, &db, cluster)
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonPoolerFailed, err)
	}
	var poolerDelay time.Duration
	if poolerRequeue {
		poolerDelay = settleRequeue
	}

	// --- read replicas: a replica cluster and PgBouncer each ---
	replicas, err := r.reconcileReadReplicas(ctx, &db, cluster, primaryWorkers, plan, storageGB)
	if err != nil {
		return r.dbFail(ctx, &db, appv1alpha1.ReasonClusterFailed, err)
	}

	// --- external SNI endpoint status (rw + pooler + read replicas) ---
	r.updateExternalAddressStatus(&db, replicas)
	applyReadReplicaSyncStatus(&db, replicas.sync)

	if db.Spec.Suspended {
		return r.settleSuspended(ctx, &db, soonerRequeue(exportRequeue, tlsRequeue, preloadRequeue(preloadHeld), monitoringRequeue, poolerDelay, backups.storeRetry))
	}

	// The primary and any HA standby. Read the accepted intent so readiness
	// cannot use a different capacity calculation. Each read replica's own
	// instance is in replicas.ready.
	desiredInstances, _, _ := unstructured.NestedInt64(cluster.Object, "spec", "instances")

	requeue := soonerRequeue(exportRequeue, diskRequeue, tlsRequeue, r.walArchiveStallRequeue(backups.enabled), replicas.requeue,
		preloadRequeue(preloadHeld), monitoringRequeue, backups.storeRetry)
	if pooledHostsPending(&db) {
		requeue = soonerRequeue(requeue, pooledHostRequeue)
	}
	if connectionSecret == "" {
		// Nothing watches Secrets, and CNPG may still be reconciling the new
		// default role: poll as a fallback alongside the Cluster watch.
		requeue = soonerRequeue(requeue, defaultCredentialRequeue)
	}
	return r.reconcileDatabaseReadiness(ctx, &db, cluster, desiredInstances, replicas.ready, poolerRequeue, backups, requeue)
}

// databaseServerAltDNSNames returns every public SNI name of the Database:
// the primary's, its pooler's, and each read replica's direct and pooled
// names (readReplicaPublicNames). The primary's certificate names them all,
// and a public database's replica clusters serve that same issued
// certificate. With CNPG's generated certificate the server CA remains the
// trust root, and the names make hostname verification match the external
// SNI contract.
func databaseServerAltDNSNames(db *appv1alpha1.Database, domain string) []string {
	if db == nil || !db.Spec.Public || domain == "" {
		return nil
	}
	names := []string{fmt.Sprintf("%s.%s", db.Name, domain)}
	if db.Spec.Pooler {
		names = append(names, fmt.Sprintf("%s-pool.%s", db.Name, domain))
	}
	for _, replica := range db.Spec.ReadReplicas {
		names = append(names, readReplicaPublicNames(db, domain, replica.IDKey())...)
	}
	return names
}

// databaseBackupIntent is what one reconcile resolved about this Database's
// backups: whether a store exists at all, whether this cluster gets its own
// backups, and the Barman server names it reads from and writes to.
type databaseBackupIntent struct {
	store             *BackupStore
	storeConfigured   bool
	enabled           bool
	currentServerName string
	targetServerName  string
	// keyPending holds the Database until its workspace's backup key exists
	// (projectBackupCredentialScope).
	keyPending bool
	// storeRetry paces the next projection of a store that could not be
	// projected again while the Cluster archives through the copy projected
	// before (conditionBackupStore); 0 otherwise.
	storeRetry time.Duration
}

// conditionBackupStore is False while a serving Database's backup store
// cannot be projected again. The Cluster keeps archiving through the copy
// already in its namespace, so Ready keeps following the Cluster, as Render's
// status follows the instance (w6/304). WALArchiving reports whether that
// copy still archives.
const conditionBackupStore = "BackupStore"

// backupStoreRetryRequeue paces the next projection attempt of a Database
// that serves through a stale backup store copy.
const backupStoreRetryRequeue = time.Minute

// prepareBackups resolves the Database's backup intent and projects the Barman
// ObjectStore into its namespace when backups are on. A non-empty reason
// accompanies an error and names the status the caller should fail with.
//
// Backups (and so recovery/PITR) require the store to be configured; whether
// this cluster gets its OWN backups additionally needs the plan to opt in.
// Restoring to a new instance without a store is a hard error (nothing to
// restore from) — fail loudly rather than silently init an empty db.
func (r *DatabaseReconciler) prepareBackups(ctx context.Context, db *appv1alpha1.Database, plan tiers.PostgresTier, cluster *unstructured.Unstructured) (databaseBackupIntent, string, error) {
	intent := databaseBackupIntent{storeConfigured: r.Backup.configured()}
	if intent.storeConfigured {
		intent.store = &r.Backup
	}
	intent.enabled = plan.Backup && intent.storeConfigured
	intent.currentServerName, intent.targetServerName = databaseBackupServerNames(db)
	if db.Spec.Recovery != nil && !intent.storeConfigured {
		return intent, appv1alpha1.ReasonRecoveryUnavailable, fmt.Errorf("recovery requested but no backup store is configured")
	}
	meta.RemoveStatusCondition(&db.Status.Conditions, conditionBackupStore)
	// The Barman ObjectStore and its S3 credential are namespaced, and GitOps
	// installs exactly one of each in the shared apps namespace. A Database in a
	// tenant namespace (ADR043 D8.4) therefore needs both projected there before
	// the Cluster below can reference them by name. Failing loudly beats a
	// Cluster that comes up with a dangling barmanObjectName and silently
	// archives nothing.
	if intent.enabled {
		key, err := r.reconcileTenantBackupStore(ctx, db)
		if err != nil {
			// A Cluster that already archives names the copy an earlier
			// pass projected, so it is not dangling: the database serves
			// and archives on, and is not failed for a refresh.
			if transientAPIError(err) || !clusterArchives(cluster) {
				return intent, appv1alpha1.ReasonBackupStoreUnavailable, err
			}
			logf.FromContext(ctx).Error(err, "projecting the backup store; the Cluster archives through its earlier copy", "name", db.Name)
			meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
				Type: conditionBackupStore, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonBackupStoreUnavailable,
				Message: err.Error(), ObservedGeneration: db.Generation,
			})
			intent.storeRetry = backupStoreRetryRequeue
			return intent, "", nil
		}
		intent.keyPending = key == backupKeyPending
	}
	return intent, "", nil
}

// clusterArchives reports whether the live Cluster already archives its WAL
// through the Barman Cloud plugin, so the ObjectStore it names was projected
// into its namespace before.
func clusterArchives(cluster *unstructured.Unstructured) bool {
	if cluster.GetResourceVersion() == "" {
		return false
	}
	plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins")
	for _, plugin := range plugins {
		if p, ok := plugin.(map[string]any); ok && p["name"] == barmanCloudPluginName && p["isWALArchiver"] == true {
			return true
		}
	}
	return false
}

// reconcileCluster projects the Database onto its CNPG Cluster (same name, same
// namespace). The caller owns cluster because the readiness gate reads it back.
// preloadHeld reports that the Cluster's connection preload waits for its
// instances to run a bex operand (holdConnectionPreload).
func (r *DatabaseReconciler) reconcileCluster(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, params clusterParams) (preloadHeld bool, err error) {
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, cluster, func() error {
		params.creating = cluster.GetResourceVersion() == ""
		params.storageClass = clusterStorageClass(cluster, datastoreStorageClass(params.storageClass), datastoreStorageClass(r.StorageClass))
		params.currentImage, _, _ = unstructured.NestedString(cluster.Object, "spec", "imageName")
		params.dataVersion = clusterDataMajor(cluster)
		params.holdLogicalWorkers = holdsRecoveredSubscriptions(db, cluster, params.creating)
		if !appv1alpha1.OwnsDatadogRole(db) {
			params.datadog = db.Spec.Datadog
		}
		params.datadogRetired = db.Spec.Datadog == nil && clusterManagesDatadogRole(cluster) && !appv1alpha1.OwnsDatadogRole(db)
		spec := cnpgClusterSpec(params)
		if params.monitoringConfigMap != "" {
			spec["monitoring"] = map[string]any{
				// Leave enough time for a fresh observation between the 30 s
				// load scrapes, while sharing the exporter cache with other scrapes.
				"metricsQueriesTTL": "25s",
				"customQueriesConfigMap": []any{map[string]any{
					"name":          params.monitoringConfigMap,
					cnpgSelectorKey: postgresMonitoringKey,
				}},
			}
		}
		keepRecoveryApplication(cluster, spec)
		if !params.creating {
			keepInitdb(cluster, spec)
		}
		if !params.creating && params.version == "" && params.runningVersion == "" {
			if configuration, err := unobservedOperandPostgresql(cluster); err != nil {
				return err
			} else if configuration != nil {
				spec["postgresql"] = configuration
			}
		}
		held, err := r.holdConnectionPreload(ctx, cluster, spec)
		if err != nil {
			return err
		}
		preloadHeld = held
		projected, memoryHeld := holdContainerMemory(cluster, spec, params.plan)
		if !clusterPodsRoll(cluster, spec, db.Spec.Suspended, db.Spec.RestartedAt) {
			if !carriesDatastorePriority(cluster) {
				delete(spec, "priorityClassName")
			}
			holdReadinessTiming(cluster, spec)
			holdRestartParameter(cluster, spec, paramMaxConnections, 0, 0)
			holdRestartParameter(cluster, spec, paramMaxWorkerProcesses, cnpgWorkerProcesses, 0)
			holdRestartParameter(cluster, spec, paramMaxReplicationSlots, cnpgReplicationSlots, 0)
		} else if memoryHeld {
			spec["resources"] = projected
		}
		// Mark CNPG-managed pods as tenant databases so the node log shipper can
		// exclude platform/auth CNPG clusters. Propagate workspace identity through
		// the same bounded inheritedMetadata label map for NetworkPolicy selection.
		inheritedLabels := map[string]any{appv1alpha1.LabelComponent: componentDatabase}
		if ws := db.Labels[labelWorkspace]; ws != "" {
			inheritedLabels[labelWorkspace] = ws
		}
		if env := db.Labels[labelEnvironment]; env != "" {
			inheritedLabels[labelEnvironment] = env
		}
		// CNPG relabels live pods from inheritedMetadata without a rollout, so
		// toggling an environment's isolation never restarts the database.
		if env := db.Labels[labelNetworkIsolation]; env != "" {
			inheritedLabels[labelNetworkIsolation] = env
		}
		// Every pod of the database carries its region, as metadata (w4/m712;
		// no policy selects it since w10/m1020). CNPG carries it onto the
		// instances and their Jobs, read replicas copy it
		// (readReplicaClusterSpec), and the Poolers get it themselves
		// (upsertPooler).
		if region := regionOf(db); region != "" {
			inheritedLabels[labelRegion] = region
		}
		inherited := map[string]any{"labels": inheritedLabels}
		if db.Spec.Datadog != nil {
			annotations := map[string]any{}
			datadogInheritedMetadata(db, db.Name, params.plan, inheritedLabels, annotations)
			inherited["annotations"] = annotations
		}
		spec["inheritedMetadata"] = inherited
		if err := projectUnstructuredSpec(cluster, spec); err != nil {
			return err
		}
		setLifecycleAnnotations(cluster, db.Spec.Suspended, db.Spec.RestartedAt)
		return controllerutil.SetControllerReference(db, cluster, r.Scheme)
	})
	return preloadHeld, err
}

// keepRecoveryApplication keeps the application database and owner a live
// Cluster was restored with. CNPG writes the "-app" Secret for that owner once
// and never rewrites its data, and its instance manager refuses a Secret that
// names another user ("wrong username"), which would fail every credential
// refresh after it. So a copy restored before w34/007, on CNPG's default
// `app`, stays there; none was on production when the fix shipped.
func keepRecoveryApplication(live *unstructured.Unstructured, spec map[string]any) {
	bootstrap, _ := spec["bootstrap"].(map[string]any)
	recovery, _ := bootstrap["recovery"].(map[string]any)
	if recovery == nil {
		return
	}
	for _, key := range []string{bootstrapDatabase, bootstrapOwner} {
		if accepted, _, _ := unstructured.NestedString(live.Object, "spec", "bootstrap", "recovery", key); accepted != "" {
			recovery[key] = accepted
		}
	}
}

// renderInitdb is what initdb fixes for a new cluster's lifetime, as on
// Render:
//   - The collation and character type: en_US.UTF8 for every database,
//     template0 and template1 included (docs/render-artifacts/postgres-locale.md,
//     w8-routine/m983). CloudNativePG's webhook defaults both keys to C when
//     they are absent. libc stays the provider, and lc_messages, lc_monetary,
//     lc_numeric and lc_time stay C, from initdb's environment.
//   - Data checksums, which Render's reference database runs with
//     (docs/render-artifacts/postgres-wal-settings.md, w6/294). CloudNativePG
//     passes --data-checksums to a 13-17 initdb and nothing to an 18 or later
//     one, where initdb turns them on by default. An in-place major upgrade
//     keeps the source's state (CloudNativePG's upgrade Job reads it from
//     pg_control), so the choice is made once, here.
var renderInitdb = map[string]any{"localeCollate": "en_US.UTF8", "localeCType": "en_US.UTF8", "dataChecksums": true}

// keepInitdb keeps what a live Cluster was initialized with, which initdb
// fixes for the cluster's lifetime: a Cluster made before renderInitdb keeps
// the C its webhook recorded, and one admitted without a key never gains it,
// so a database made without data checksums keeps a Cluster that says so.
// CloudNativePG reads bootstrap only when it creates the cluster, so this
// keeps the record true and leaves an existing Cluster's spec as it is. A
// restore or a read replica has no initdb: it copies its source's data
// directory, and with it the source's locale and checksums.
func keepInitdb(live *unstructured.Unstructured, spec map[string]any) {
	bootstrap, _ := spec["bootstrap"].(map[string]any)
	initdb, _ := bootstrap["initdb"].(map[string]any)
	if initdb == nil {
		return
	}
	for key := range renderInitdb {
		if accepted, found, _ := unstructured.NestedFieldCopy(live.Object, "spec", "bootstrap", "initdb", key); found {
			initdb[key] = accepted
		} else {
			delete(initdb, key)
		}
	}
}

// An older bex image may be absent from the refreshed pin map. Preserve its
// declared extension profile until its running major is observed. Prefer the
// prior owned input: copying webhook defaults would turn them into new intent
// and cause a write on an otherwise redundant reconcile. Ordinary upstream
// configurations must still gain the platform's pg_stat_statements defaults.
func unobservedOperandPostgresql(cluster *unstructured.Unstructured) (map[string]any, error) {
	source, _, err := unstructured.NestedMap(cluster.Object, "spec")
	if err != nil {
		return nil, err
	}
	if previous := cluster.GetAnnotations()[annotationProjectedSpec]; previous != "" {
		source = nil
		if err := json.Unmarshal([]byte(previous), &source); err != nil {
			return nil, fmt.Errorf("decoding previous operand projection: %w", err)
		}
	}
	configuration, _, err := unstructured.NestedMap(source, "postgresql")
	if err != nil {
		return nil, err
	}
	parameters, _, err := unstructured.NestedStringMap(configuration, "parameters")
	if err != nil {
		return nil, err
	}
	preload, _, err := unstructured.NestedStringSlice(configuration, "shared_preload_libraries")
	if err != nil {
		return nil, err
	}
	// Not local_preload_libraries: a projection whose instances had not yet
	// rolled onto the operand held it back (holdConnectionPreload).
	if parameters["extwlist.custom_path"] != "/usr/share/bex/extwlist" ||
		parameters["timescaledb.license"] != "apache" || !slices.Contains(preload, "timescaledb") {
		return nil, nil
	}
	return configuration, nil
}

// stampConnectionStatus records how consumers reach this Database and what its
// backups resolved to. Secret "<cluster>-app" (username/password/dbname/host/
// port/uri) is the operator's (ensureApplicationSecret), or CNPG's on a
// database created before w22/078, and CNPG makes Service "<cluster>-rw".
// host is the private host (databaseInternalHost), which the internal
// Database URL bex-api answers names.
//
// connectionSecret is the Secret now current for the default credential; empty
// keeps the previous value, so a rotation never briefly hands consumers the
// owner again.
func (r *DatabaseReconciler) stampConnectionStatus(db *appv1alpha1.Database, host string, storageGB int32, backups databaseBackupIntent, connectionSecret string) {
	db.Status.Host = host
	db.Status.Port = pgPort
	// When a brand-new database specifies a non-owner defaultUser (e.g. PITR
	// recovery of a rotated source, w5/m1056), keep status.secretName empty
	// rather than pointing consumers at the retired owner's "-app" Secret until
	// CNPG reconciles defaultUser and its own connection Secret is written.
	if connectionSecret != "" {
		db.Status.SecretName = connectionSecret
	} else if db.Status.SecretName == "" && (db.Status.Provisioned || db.Spec.DefaultUser == "") {
		db.Status.SecretName = appv1alpha1.ApplicationSecretName(db.Name)
	}
	db.Status.AllocatedStorageGB = storageGB
	db.Status.ObservedStorageGB = db.Spec.StorageGB
	db.Status.ObservedGeneration = db.Generation
	db.Status.BackupsEnabled = backups.enabled
	if backups.enabled && db.Status.BackupServerName == "" {
		db.Status.BackupServerName = backups.currentServerName
	}
	if backups.storeConfigured {
		db.Status.BackupEndpointURL = r.Backup.EndpointURL
		db.Status.BackupS3SecretName = r.Backup.S3Secret
	} else {
		db.Status.BackupEndpointURL = ""
		db.Status.BackupS3SecretName = ""
	}
}

// cnpgScheduledBackupLabel is the label CNPG stamps on a Backup a
// ScheduledBackup created, naming that ScheduledBackup. Its mere presence is
// what separates a nightly run from an on-demand one.
const cnpgScheduledBackupLabel = "cnpg.io/scheduledBackupName"

// stampLastBackupStatus projects the newest TERMINAL CNPG Backup of this
// database onto status.lastBackup (w3/m82 t002).
//
// The control plane needs "a backup finished, and how it went" to be a durable
// event, and it must learn that without reading CNPG resources itself — the
// backend never talks to the mechanism layer, only to the App/Database CR
// contract. So the operator, which already watches these objects, summarises
// the outcome here. Only non-secret fields cross: a name, a phase, two
// timestamps, and CNPG's own error string. Object-store coordinates and
// credentials deliberately stay behind.
//
// Best effort by construction: a listing failure (including the CNPG CRDs not
// being installed at all, as in envtest) leaves the previous value alone rather
// than failing a reconcile whose real work — the running database — succeeded.
//
// Gated on backupEnabled because a plan with no backups configured has no
// Backup objects to find. The List reads the manager's cache
// (ManagerClientOptions), so it costs the API server nothing per reconcile.
func (r *DatabaseReconciler) stampLastBackupStatus(ctx context.Context, db *appv1alpha1.Database, backupEnabled bool) {
	if !backupEnabled {
		db.Status.ActiveBackup = nil
		return
	}
	backupList := &unstructured.UnstructuredList{}
	backupList.SetGroupVersionKind(cnpgBackupGVK)
	if err := r.List(ctx, backupList, client.InNamespace(db.Namespace)); err != nil {
		if !meta.IsNoMatchError(err) {
			logf.FromContext(ctx).V(1).Info("listing CNPG backups failed", "database", db.Name, "error", err)
		}
		return
	}
	var newest *appv1alpha1.DatabaseLastBackupStatus
	var newestAt time.Time
	var active *appv1alpha1.DatabaseActiveBackupStatus
	var activeAt time.Time
	for i := range backupList.Items {
		backup := &backupList.Items[i]
		cluster, _, _ := unstructured.NestedString(backup.Object, "spec", "cluster", "name")
		if cluster != db.Name {
			continue
		}
		summary, at, ok := terminalBackupSummary(backup)
		if !ok {
			if running, startedAt, isRunning := runningBackupSummary(backup); isRunning &&
				(active == nil || startedAt.After(activeAt) || (startedAt.Equal(activeAt) && running.Name > active.Name)) {
				active, activeAt = &running, startedAt
			}
			continue
		}
		// Ties break on name so the choice is stable across passes: two backups
		// can share a stop time, and a status that flaps between them would
		// re-emit the same edge forever.
		if newest == nil || at.After(newestAt) || (at.Equal(newestAt) && summary.Name > newest.Name) {
			newest, newestAt = &summary, at
		}
	}
	if newest != nil {
		db.Status.LastBackup = newest
	}
	db.Status.ActiveBackup = active
}

// runningBackupSummary names a CNPG Backup that has started and not finished,
// ordered by its start: CNPG's running phase, or any non-terminal phase that
// already recorded startedAt.
func runningBackupSummary(backup *unstructured.Unstructured) (appv1alpha1.DatabaseActiveBackupStatus, time.Time, bool) {
	phase, _, _ := unstructured.NestedString(backup.Object, "status", "phase")
	startedAt, _, _ := unstructured.NestedString(backup.Object, "status", "startedAt")
	if !strings.EqualFold(phase, "running") && startedAt == "" {
		return appv1alpha1.DatabaseActiveBackupStatus{}, time.Time{}, false
	}
	at := backup.GetCreationTimestamp().Time
	if parsed, err := time.Parse(time.RFC3339, startedAt); err == nil {
		at = parsed
	}
	return appv1alpha1.DatabaseActiveBackupStatus{Name: backup.GetName(), StartedAt: startedAt}, at, true
}

// terminalBackupSummary reduces one CNPG Backup to the closed summary
// status.lastBackup carries, plus the time to order it by. ok is false while
// the backup is still running (or has a phase this operator does not treat as
// terminal): an in-flight backup is not an outcome to report.
func terminalBackupSummary(backup *unstructured.Unstructured) (appv1alpha1.DatabaseLastBackupStatus, time.Time, bool) {
	phase, _, _ := unstructured.NestedString(backup.Object, "status", "phase")
	var summaryPhase string
	switch strings.ToLower(phase) {
	case "completed":
		summaryPhase = "completed"
	case "failed", "walarchivingfailing":
		// walArchivingFailing is CNPG's verdict that the backup cannot finish
		// because WAL is not reaching the object store.
		summaryPhase = "failed"
	default:
		return appv1alpha1.DatabaseLastBackupStatus{}, time.Time{}, false
	}
	startedAt, _, _ := unstructured.NestedString(backup.Object, "status", "startedAt")
	stoppedAt, _, _ := unstructured.NestedString(backup.Object, "status", "stoppedAt")
	backupError, _, _ := unstructured.NestedString(backup.Object, "status", "error")
	_, scheduled := backup.GetLabels()[cnpgScheduledBackupLabel]
	if !scheduled {
		for _, owner := range backup.GetOwnerReferences() {
			if owner.Kind == "ScheduledBackup" {
				scheduled = true
				break
			}
		}
	}
	// Order by when the backup ENDED, falling back to when it started and then
	// to creation: a failed backup can stop without ever recording a stop time.
	at := backup.GetCreationTimestamp().Time
	if parsed, err := time.Parse(time.RFC3339, startedAt); err == nil {
		at = parsed
	}
	if parsed, err := time.Parse(time.RFC3339, stoppedAt); err == nil {
		at = parsed
	}
	return appv1alpha1.DatabaseLastBackupStatus{
		Name:        backup.GetName(),
		Phase:       summaryPhase,
		StartedAt:   startedAt,
		CompletedAt: stoppedAt,
		Error:       backupError,
		Scheduled:   scheduled,
	}, at, true
}

// reconcileScheduledBackup converges the daily base backup on the plan's
// intent. A non-empty reason accompanies an error.
func (r *DatabaseReconciler) reconcileScheduledBackup(ctx context.Context, db *appv1alpha1.Database, backupEnabled bool) (string, error) {
	if backupEnabled {
		if err := upsertOwned(ctx, r.Client, r.Scheme, db, cnpgScheduledBackupGVK, db.Name+"-backup", scheduledBackupSpec(db.Name)); err != nil {
			return appv1alpha1.ReasonScheduledBackupFailed, err
		}
		return "", nil
	}
	if err := deleteOwned(ctx, r.Client, db, cnpgScheduledBackupGVK, db.Name+"-backup"); err != nil {
		return appv1alpha1.ReasonScheduledBackupCleanupFailed, err
	}
	return "", nil
}

// settleSuspended reports a hibernated Database Ready immediately — CNPG stops
// compute, so waiting on readyInstances would never converge (mirrors the
// KeyValue suspend path).
func (r *DatabaseReconciler) settleSuspended(ctx context.Context, db *appv1alpha1.Database, exportRequeue time.Duration) (ctrl.Result, error) {
	// Suspension does not complete the first-serving latch: a database
	// suspended before it ever served still needs its first Ready, with its
	// managed extensions, after resume (w4/m223).
	db.Status.Phase = appv1alpha1.DBPhaseReady
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reasonSuspended,
		Message: "postgres suspended (hibernated; PVC and config kept)", ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	if exportRequeue > 0 {
		return ctrl.Result{RequeueAfter: exportRequeue}, nil
	}
	return ctrl.Result{}, nil
}

// reconcilePooler creates/removes the primary's CNPG Pooler and its derived
// connection Secret. Its boolean result means the source Secret is not ready
// yet and reconciliation should retry. cluster is the live CNPG Cluster, whose
// datastore class the Pooler follows (poolerAdoptsDatastorePriority). Each
// read replica's Pooler is reconcileReadReplicas'.
func (r *DatabaseReconciler) reconcilePooler(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured) (bool, error) {
	// Only a database whose replicas that pooler served can still have it.
	legacyHost := fmt.Sprintf("%s.%s.svc", legacyReplicaPoolerName(db.Name), db.Namespace)
	if slices.ContainsFunc(db.Status.ReadReplicaStatuses, func(s appv1alpha1.DatabaseReadReplicaStatus) bool { return s.PoolerHost == legacyHost }) {
		if err := deleteOwned(ctx, r.Client, db, cnpgPoolerGVK, legacyReplicaPoolerName(db.Name)); err != nil {
			return false, fmt.Errorf("remove shared read replica pooler: %w", err)
		}
	}
	if !db.Spec.Pooler {
		if err := r.removePooler(ctx, db); err != nil {
			return false, err
		}
		if db.Status.PoolerHost != "" {
			if err := r.removePooledHost(ctx, db, appv1alpha1.DatabasePrivateHost(db.Name)); err != nil {
				return false, fmt.Errorf("remove PgBouncer from the private host: %w", err)
			}
		}
		db.Status.PoolerHost = ""
		return false, nil
	}
	digest, err := r.servedCertificateDigest(ctx, db.Namespace, cluster)
	if err != nil {
		return false, fmt.Errorf("read served certificate: %w", err)
	}
	plan, _ := resolvePlan(db.Spec)
	if err := r.upsertPooler(ctx, db, cluster, poolerName(db.Name), plan, digest, nil); err != nil {
		return false, fmt.Errorf("create pooler: %w", err)
	}
	// The private host on 6432 once it serves PgBouncer, as on Render; the
	// Pooler's own Service until then (w6/m1095).
	served, err := r.reconcilePooledHost(ctx, db, db.Name, appv1alpha1.DatabasePrivateHost(db.Name), poolerName(db.Name))
	if err != nil {
		return false, fmt.Errorf("serve PgBouncer on the private host: %w", err)
	}
	db.Status.PoolerHost = fmt.Sprintf("%s.%s.svc", poolerName(db.Name), db.Namespace)
	if served {
		db.Status.PoolerHost = appv1alpha1.DatabasePrivateHost(db.Name)
	}
	ready, err := r.reconcilePoolerConnectionSecret(ctx, db)
	if err != nil {
		return false, fmt.Errorf("project pooler credentials: %w", err)
	}
	return !ready, nil
}

// upsertPooler creates or updates the Database's CNPG Pooler name, fronting
// cluster, with labels. Its template follows the cluster's datastore class and
// the certificate it serves (digest; "" for CNPG's own), so only those roll
// PgBouncer. Its pods carry the database's region (holdPoolerRegion,
// relabelPoolerPods).
func (r *DatabaseReconciler) upsertPooler(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, name string, plan tiers.PostgresTier, digest string, labels map[string]string) error {
	pooler := &unstructured.Unstructured{}
	pooler.SetGroupVersionKind(cnpgPoolerGVK)
	pooler.SetName(name)
	pooler.SetNamespace(db.Namespace)
	region := regionOf(db)
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, pooler, func() error {
		spec := poolerSpec(cluster.GetName(), plan)
		if !poolerAdoptsDatastorePriority(pooler, cluster) {
			delete(spec, "template")
		}
		if digest != "" {
			stampPoolerCertificate(spec, pooler, digest)
		}
		holdPoolerRegion(spec, pooler, region)
		if err := projectUnstructuredSpec(pooler, spec); err != nil {
			return err
		}
		for key, value := range labels {
			pooler.SetLabels(withEntry(pooler.GetLabels(), key, value))
		}
		return controllerutil.SetControllerReference(db, pooler, r.Scheme)
	})
	if err != nil {
		return err
	}
	return relabelPoolerPods(ctx, r.Client, db.Namespace, name, region)
}

// cnpgPoolerNameLabel is CloudNativePG's label on a Pooler's PgBouncer pods.
const cnpgPoolerNameLabel = "cnpg.io/poolerName"

// holdPoolerRegion puts region on the PgBouncer pod template of a new
// Pooler, or of one whose template carries it already: PgBouncer is one of the
// database's pods, so it carries the database's region (w4/m712; metadata
// only since w10/m1020). An existing Pooler without it keeps its template,
// since a template change rolls PgBouncer: relabelPoolerPods gives its
// running pods the label in place instead.
func holdPoolerRegion(spec map[string]any, live *unstructured.Unstructured, region string) {
	if region == "" {
		return
	}
	held, _, _ := unstructured.NestedString(live.Object, "spec", "template", "metadata", "labels", labelRegion)
	if live.GetResourceVersion() != "" && held != region {
		return
	}
	template, ok := spec["template"].(map[string]any)
	if !ok {
		template, _, _ = unstructured.NestedMap(live.Object, "spec", "template")
		if template == nil {
			template = map[string]any{}
		}
		spec["template"] = template
	}
	_ = unstructured.SetNestedField(template, region, "metadata", "labels", labelRegion)
}

// relabelPoolerPods gives the running PgBouncer pods of the Pooler name the
// database's region in place, the one label a Pooler's pods take from the
// Database: they carry neither environment label.
func relabelPoolerPods(ctx context.Context, cl client.Client, namespace, name, region string) error {
	if region == "" {
		return nil
	}
	var pods corev1.PodList
	if err := cl.List(ctx, &pods, client.InNamespace(namespace), client.MatchingLabels{cnpgPoolerNameLabel: name}); err != nil {
		return err
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		owner := metav1.GetControllerOf(pod)
		if owner == nil || owner.Kind != kindReplicaSet || !pod.DeletionTimestamp.IsZero() || pod.Labels[labelRegion] == region {
			continue
		}
		patch := client.MergeFrom(pod.DeepCopy())
		pod.Labels = withEntry(pod.Labels, labelRegion, region)
		if err := client.IgnoreNotFound(cl.Patch(ctx, pod, patch)); err != nil {
			return err
		}
	}
	return nil
}

// reconcilePoolerConnectionSecret projects the default credential
// (status.secretName: CNPG's rotating application Secret, or the default
// credential's own Secret after a w5/m265 rotation) into a second Secret whose
// URI targets the owned PgBouncer Service, one per credential like the direct
// one (CurrentPoolerSecretName, w8-routine/440). A Blueprint
// fromDatabase.connectionPoolString can therefore remain a normal SecretKeyRef
// rather than injecting a password-bearing URL into an App spec, and a
// rotation re-points it on the next sync. The source Secret is never mutated.
func (r *DatabaseReconciler) reconcilePoolerConnectionSecret(ctx context.Context, db *appv1alpha1.Database) (bool, error) {
	source, ok, err := r.optionalSecret(ctx, db.Namespace, db.CurrentConnectionSecretName())
	if !ok || err != nil {
		return false, err
	}
	username, password, databaseName := source.Data["username"], source.Data["password"], source.Data["dbname"]
	if len(username) == 0 || len(password) == 0 || len(databaseName) == 0 {
		return false, fmt.Errorf("connection Secret %q lacks username, password, or dbname", source.Name)
	}
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: db.CurrentPoolerSecretName(), Namespace: db.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.secretClient(), target, func() error {
		target.Type = corev1.SecretTypeOpaque
		target.Data = map[string][]byte{
			"uri": fmt.Appendf(nil, "postgresql://%s:%s@%s:%d/%s", username, password, db.Status.PoolerHost, appv1alpha1.PoolerPort, databaseName),
		}
		return controllerutil.SetControllerReference(db, target, r.Scheme)
	})
	return err == nil, err
}

// reconcileTenantBackupStore projects the backup transport into a Database's own
// namespace: the S3 credential Secret and the Barman Cloud ObjectStore the
// Cluster references by name (ADR043 D8.4).
//
// Both are namespaced, and GitOps installs exactly one of each — it cannot
// enumerate namespaces created at workspace-create time. The operator owns this
// because it already owns the whole backup contract (the BEX_DB_BACKUP_* env is
// its own); giving it to the namespace reconciler would split one contract
// across two processes with two config sources.
//
// The ObjectStore spec is COPIED from the GitOps original rather than rebuilt
// from env, so destination, retention, compression, and SSE stay single-sourced
// in Git. Rebuilding it here would create a second place for the backup policy
// to drift, and the drift would only be discovered at restore time.
//
// A no-op when the Database is already in the source namespace (the pre-D8
// topology and single-namespace deployments), so those stay byte-identical.
//
// It reports the key the credential holds. backupKeyPending means the
// Database's backups must wait for the workspace's own key.
func (r *DatabaseReconciler) reconcileTenantBackupStore(ctx context.Context, db *appv1alpha1.Database) (backupKey, error) {
	src := r.BackupSourceNamespace
	if src == "" || src == db.Namespace {
		return backupKeyShared, nil
	}

	// Tenant App pods cannot mount this credential. CNPG instances do have
	// Kubernetes API access to it through the Barman plugin's ServiceAccount
	// grant, so the source credential must be scoped to the backup store.
	key, err := projectBackupCredentialScope(ctx, r.secretClient(), src, db.Namespace, r.Backup.S3Secret, r.WorkspaceBackupKeys)
	if err != nil {
		return key, err
	}
	meta.SetStatusCondition(&db.Status.Conditions, backupCredentialCondition(key, db.Generation))

	// The ObjectStore, spec copied verbatim from the GitOps original.
	source := &unstructured.Unstructured{}
	source.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	if err := r.Get(ctx, client.ObjectKey{Namespace: src, Name: tenantBackupObjectStoreName}, source); err != nil {
		return key, fmt.Errorf("reading ObjectStore %s/%s: %w", src, tenantBackupObjectStoreName, err)
	}
	spec, found, err := unstructured.NestedMap(source.Object, "spec")
	if err != nil || !found {
		return key, fmt.Errorf("ObjectStore %s/%s has no usable spec", src, tenantBackupObjectStoreName)
	}
	target := &unstructured.Unstructured{}
	target.SetGroupVersionKind(barmanCloudObjectStoreGVK)
	target.SetName(tenantBackupObjectStoreName)
	target.SetNamespace(db.Namespace)
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, target, func() error {
		// Namespace-scoped and shared by every Database in this namespace, so it
		// is deliberately NOT owned by any one of them — an ownerReference would
		// delete the store the moment its first Database went away and silently
		// break every sibling's archiving.
		return projectUnstructuredSpec(target, spec)
	}); err != nil {
		return key, fmt.Errorf("projecting ObjectStore into %s: %w", db.Namespace, err)
	}
	return key, nil
}

// projectBackupCredential copies the platform's S3 backup credential from the
// source namespace into a datastore's own namespace (ADR043 D8.4). Shared by the
// Database and KeyValue reconcilers, which need the identical copy for different
// consumers (the Barman ObjectStore vs. the RDB CronJob).
func projectBackupCredential(ctx context.Context, cl client.Client, srcNS, dstNS, name string) error {
	_, err := projectBackupCredentialScope(ctx, cl, srcNS, dstNS, name, nil)
	return err
}

// projectBackupCredentialScope places the datastore backup Secret in dstNS and
// reports the key it holds. TenantBackupCredentials writes the workspace's own
// key into it.
//
// With a minter (workspace keys required), the shared key never enters dstNS:
// a new Secret holds no key, and the minter is kicked to mint the workspace's
// at once. A shared copy from before workspace keys were required stays until
// the minter replaces it, so a running datastore keeps archiving meanwhile.
// Without one, the shared key serves until the minter's next pass replaces it.
func projectBackupCredentialScope(
	ctx context.Context, cl client.Client, srcNS, dstNS, name string, minter *TenantBackupCredentials,
) (backupKey, error) {
	var credential corev1.Secret
	if minter == nil {
		if err := cl.Get(ctx, client.ObjectKey{Namespace: srcNS, Name: name}, &credential); err != nil {
			return backupKeyShared, fmt.Errorf("reading backup credential %s/%s: %w", srcNS, name, err)
		}
	}
	projected := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: dstNS}}
	key := backupKeyShared
	if _, err := controllerutil.CreateOrUpdate(ctx, cl, projected, func() error {
		// codex F1: mark the backup credential so the App reconcile refuses to
		// wire it into any co-located tenant pod (EnvFrom/volume/env by name).
		if projected.Labels == nil {
			projected.Labels = map[string]string{}
		}
		projected.Labels[execution.LabelProtectedFromTenantMount] = execution.ProtectedFromTenantMount
		held := len(projected.Data[backupAccessKey]) != 0 && len(projected.Data[backupSecretKey]) != 0
		switch {
		case held && projected.Annotations[tenantBackupOwner] == dstNS:
			key = backupKeyWorkspace
		case minter != nil && !held:
			key = backupKeyPending
		case minter == nil:
			projected.Type = credential.Type
			projected.Data = credential.Data
		}
		return nil
	}); err != nil {
		return backupKeyShared, fmt.Errorf("projecting backup credential into %s: %w", dstNS, err)
	}
	if key == backupKeyPending {
		minter.Kick(dstNS)
	}
	return key, nil
}

func deleteProjectedBackupCredential(ctx context.Context, cl client.Client, namespace, name string) error {
	credential := &corev1.Secret{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, credential); err != nil {
		return client.IgnoreNotFound(err)
	}
	if credential.Labels[execution.LabelProtectedFromTenantMount] != execution.ProtectedFromTenantMount {
		return nil
	}
	return client.IgnoreNotFound(cl.Delete(ctx, credential, client.Preconditions{
		UID: &credential.UID, ResourceVersion: &credential.ResourceVersion,
	}))
}

// removePooler deletes the primary's Pooler and its connection Secret from a
// Database that no longer asks for PgBouncer.
//
// The Secret is read only while the Database may still have it. A pass
// creates it after the Pooler and after naming status.poolerHost, so a
// Database with neither has none, and on every pass of a Database that never
// had a pooler the uncached read was a GET answered 404: about one per pass,
// up to 2 a second while CloudNativePG bootstraps a Cluster (w22/119). The
// Pooler read is the manager's cache. The Secret goes before the Pooler, so a
// pass that fails between the two leaves the Pooler as the record that the
// Secret may remain; status.poolerHost is that record when a Pooler went first.
func (r *DatabaseReconciler) removePooler(ctx context.Context, db *appv1alpha1.Database) error {
	pooler := &unstructured.Unstructured{}
	pooler.SetGroupVersionKind(cnpgPoolerGVK)
	pooler.SetName(poolerName(db.Name))
	pooler.SetNamespace(db.Namespace)
	err := r.Get(ctx, client.ObjectKeyFromObject(pooler), pooler)
	hasPooler := err == nil
	if !hasPooler && !apierrors.IsNotFound(err) && !meta.IsNoMatchError(err) {
		return fmt.Errorf("remove pooler: %w", err)
	}
	if hasPooler || db.Status.PoolerHost != "" {
		if err := r.deletePoolerConnectionSecret(ctx, db); err != nil {
			return fmt.Errorf("remove pooler credentials: %w", err)
		}
	}
	if !hasPooler {
		return nil
	}
	if err := deleteTolerantly(ctx, r.Client, pooler); err != nil {
		return fmt.Errorf("remove pooler: %w", err)
	}
	return nil
}

func (r *DatabaseReconciler) deletePoolerConnectionSecret(ctx context.Context, db *appv1alpha1.Database) error {
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: db.CurrentPoolerSecretName(), Namespace: db.Namespace}}
	// Existence check first, as deleteOptionalObject does (w7/m84): on the
	// deliberately uncached secretClient() it is a read in place of a write.
	_, err := deleteAndWait(ctx, r.secretClient(), secret)
	return err
}

// reconcileDatabaseReadiness maps CNPG's status-only lifecycle onto the public
// Database phase and performs the one-time post-upgrade backup transition.
func (r *DatabaseReconciler) reconcileDatabaseReadiness(
	ctx context.Context,
	db *appv1alpha1.Database,
	cluster *unstructured.Unstructured,
	desiredInstances int64,
	replicasReady bool,
	poolerSecretPending bool,
	backups databaseBackupIntent,
	exportRequeue time.Duration,
) (ctrl.Result, error) {
	previousVersion := db.Status.CurrentVersion
	clusterState := r.readClusterStatus(ctx, db, cluster, backups.enabled)
	observed := clusterState.currentVersion
	// Record initial observation, unchanged major (to keep CurrentMinorVersion
	// fresh), or a failed major upgrade (whose revert needs the cluster's own
	// version, w5/110). A newly observed upgraded major is deferred until the
	// primary is healthy (!restarting) and startPostUpgradeBackup has succeeded:
	// advancing status.currentVersion earlier lets databaseBackupServerNames
	// revert to the pre-upgrade Barman prefix and makes startPostUpgradeBackup
	// skip forever on retry (w4/m215, w5/m1057).
	if observed != "" && (previousVersion == "" || observed == previousVersion || clusterState.majorUpgradeFailed()) {
		db.Status.CurrentVersion = observed
		db.Status.CurrentMinorVersion = clusterDataMinor(cluster, observed)
	}

	// CNPG's offline pg_upgrade deliberately takes every instance down. Surface
	// its own phase before consulting readyInstances so an upgrade is never
	// mislabeled as ordinary provisioning (or, worse, left Ready from the prior
	// generation). A failed upgrade is likewise an honest terminal status with
	// CNPG's phase/condition message retained for operators and API clients.
	if clusterState.majorUpgradeFailed() {
		return r.settleMajorUpgradeFailed(ctx, db, clusterState.message)
	}
	if clusterState.majorUpgradeRunning() {
		return r.settleMajorUpgradeRunning(ctx, db, clusterState.message)
	}

	// An accepted major upgrade stays Upgrading until CNPG reports the target
	// PGDATA major and the upgraded primary is healthy (!restarting): before
	// CNPG announces the upgrade the old major's instances are still healthy
	// (w4/m215), and once pg_upgrade writes the target PGDATA its instances may
	// still be starting or rolling for a concurrent restart/resource change.
	upgradePending := appv1alpha1.MajorUpgradePending(db.Spec.Version, db.Status.CurrentVersion)
	if upgradePending && (observed == "" || appv1alpha1.MajorUpgradePending(db.Spec.Version, observed) || clusterState.ready < desiredInstances) {
		return r.settleMajorUpgradePending(ctx, db, observed, 5*time.Second)
	}

	// A recovery is restoring until CloudNativePG's restore Job succeeds,
	// and a failed restore is a failed recovery, never `creating` (w6/m731).
	if restore := r.recoveryRestore(ctx, db, cluster, clusterState); restore.state != restoreSettled {
		return r.settleRecoveryRestore(ctx, db, restore, exportRequeue)
	}
	if clusterState.failoverPending {
		exportRequeue = soonerRequeue(exportRequeue, settleRequeue)
	}

	restarting := r.restartPending(ctx, db, cluster, desiredInstances) ||
		r.resourcesPending(ctx, db, cluster, desiredInstances)
	primaryHealthy := clusterState.ready >= desiredInstances && !restarting
	if upgradePending && !primaryHealthy {
		return r.settleMajorUpgradePending(ctx, db, observed, 3*time.Second)
	}
	// Ready also waits for every read replica's instance, but the primary's
	// one-shot transitions do not: the version adopted below is not offered
	// again, and an upgrade re-clones the replicas after it.
	healthy := primaryHealthy && replicasReady
	// Before advancing CurrentVersion and before any extensions hold: queue the
	// post-upgrade base backup on the target Barman prefix first so a transient
	// failure leaves CurrentVersion at previousVersion, keeping the target
	// prefix on the Cluster and retrying the backup cleanly on the next pass.
	if primaryHealthy && observed != "" && observed != previousVersion {
		if backups.enabled {
			if err := r.startPostUpgradeBackup(ctx, db, previousVersion, observed, backups.targetServerName); err != nil {
				return r.dbFail(ctx, db, appv1alpha1.ReasonPostUpgradeBackupFailed, err)
			}
		}
		db.Status.CurrentVersion = observed
		db.Status.CurrentMinorVersion = clusterDataMinor(cluster, observed)
	}
	return r.settleDatabaseHealth(ctx, db, databaseReadinessState{
		restarting:     restarting,
		healthy:        healthy,
		primaryHealthy: primaryHealthy,
	}, poolerSecretPending, exportRequeue)
}

// settleDatabaseHealth settles a Database past its upgrade and restore
// phases: Ready once nothing else holds it, otherwise the reason it waits.
func (r *DatabaseReconciler) settleDatabaseHealth(
	ctx context.Context,
	db *appv1alpha1.Database,
	st databaseReadinessState,
	poolerSecretPending bool,
	exportRequeue time.Duration,
) (ctrl.Result, error) {
	extensionsHeld, extensionsFailure := firstReadyHeldForExtensions(db)
	if st.primaryHealthy && extensionsFailure != "" {
		return r.failFirstReady(ctx, db, extensionsFailure, exportRequeue)
	}
	// Before a database with a non-owner defaultUser (such as a recovery of a
	// rotated source, w5/m1056) first reports Ready/available, wait until CNPG
	// reconciles that role and status.secretName names its connection Secret.
	// Established databases (Status.Provisioned == true) stay Ready on the
	// previous working credential during live rotations.
	st.defaultCredentialHeld = !db.Status.Provisioned && db.Spec.DefaultUser != "" && db.Status.SecretName != db.ConnectionSecretName()
	if st.healthy && !extensionsHeld && !st.defaultCredentialHeld {
		if poolerSecretPending {
			// CNPG creates source credentials after accepting its bootstrap
			// spec. Hold off Ready until the derived pooler Secret exists;
			// consumers can never observe a plaintext pooler URL in a Blueprint.
			return r.settleDatabaseProvisioning(ctx, db, string(appv1alpha1.DBPhaseProvisioning),
				"waiting for CloudNativePG pooler credentials", soonerRequeue(settleRequeue, exportRequeue))
		}
		return r.settleDatabaseReady(ctx, db, exportRequeue)
	}

	reason, message, requeue := pendingReadiness(st)
	if poolerSecretPending {
		requeue = soonerRequeue(requeue, settleRequeue)
	}
	return r.settleDatabaseProvisioning(ctx, db, reason, message, soonerRequeue(requeue, exportRequeue))
}

type databaseReadinessState struct {
	restarting            bool
	healthy               bool
	primaryHealthy        bool
	defaultCredentialHeld bool
}

// pendingReadiness is the Ready condition's reason and message, and the
// requeue, of a Database not Ready yet.
func pendingReadiness(st databaseReadinessState) (reason, message string, requeue time.Duration) {
	switch {
	case st.restarting:
		// Nothing watches the CNPG Pods for this reconciler, so poll the
		// rollout closely: Ready returns within seconds of the last instance.
		return "Restarting", "waiting for CloudNativePG to restart every instance", 3 * time.Second
	case st.healthy && st.defaultCredentialHeld:
		// Waiting for CNPG to reconcile spec.defaultUser into PostgreSQL and
		// write its connection Secret before the database first reports Ready.
		return string(appv1alpha1.DBPhaseProvisioning), "waiting for CloudNativePG to reconcile the default credential", defaultCredentialRequeue
	case st.healthy:
		// Only the managed extensions hold a healthy cluster here; the
		// watched child reconciles as soon as CNPG reports.
		return reasonInitializingExtensions, "waiting for CloudNativePG to install vector in the application database", 10 * time.Second
	case st.primaryHealthy:
		// The replica clusters are owned, so each one's readiness requeues
		// this Database as CNPG reports it.
		return string(appv1alpha1.DBPhaseProvisioning), "waiting for CloudNativePG to start every read replica", 10 * time.Second
	}
	return string(appv1alpha1.DBPhaseProvisioning), "waiting for CloudNativePG", 10 * time.Second
}

// CloudNativePG's labels on the instance Pods of a Cluster. The instance
// role is replica on an HA standby, and moves at each failover.
const (
	cnpgClusterLabel      = "cnpg.io/cluster"
	cnpgPodRoleLabel      = "cnpg.io/podRole"
	cnpgPodRoleInstance   = "instance"
	cnpgInstanceRoleLabel = "cnpg.io/instanceRole"
	cnpgReplicaRole       = "replica"
)

// restartRolloutBound caps how long a requested restart holds the Database
// non-Ready, so a CNPG that never acts on the annotation cannot wedge it.
const restartRolloutBound = 10 * time.Minute

// settleMajorUpgradeFailed reverts spec.version to the observed source major
// and records a terminal major-version upgrade failure on Database.status.
func (r *DatabaseReconciler) settleMajorUpgradeFailed(ctx context.Context, db *appv1alpha1.Database, message string) (ctrl.Result, error) {
	// CNPG leaves the failed target image in desired state and requires an
	// explicit revert. Patch a copy under the read resourceVersion so the
	// server's object does not overwrite the in-memory status (w5/110).
	if db.Status.CurrentVersion != "" && db.Spec.Version != db.Status.CurrentVersion {
		patched := db.DeepCopy()
		patched.Spec.Version = db.Status.CurrentVersion
		if err := r.Patch(ctx, patched, client.MergeFromWithOptions(db, client.MergeFromWithOptimisticLock{})); err != nil {
			return ctrl.Result{}, err
		}
		db.ObjectMeta, db.Spec.Version = patched.ObjectMeta, patched.Spec.Version
	}
	db.Status.Phase = appv1alpha1.DBPhaseFailed
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonMajorVersionUpgradeFailed,
		Message: message, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

// settleMajorUpgradeRunning records CNPG's active offline pg_upgrade phase on
// Database.status and polls closely until it finishes.
func (r *DatabaseReconciler) settleMajorUpgradeRunning(ctx context.Context, db *appv1alpha1.Database, message string) (ctrl.Result, error) {
	db.Status.Phase = appv1alpha1.DBPhaseUpgrading
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonMajorVersionUpgrade,
		Message: message, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
}

// settleMajorUpgradePending keeps the Database in DBPhaseUpgrading while an
// accepted major-version upgrade has not yet brought up healthy target
// instances.
func (r *DatabaseReconciler) settleMajorUpgradePending(ctx context.Context, db *appv1alpha1.Database, observed string, requeue time.Duration) (ctrl.Result, error) {
	db.Status.Phase = appv1alpha1.DBPhaseUpgrading
	message := fmt.Sprintf("waiting for CloudNativePG to start the upgrade from PostgreSQL %s to %s", db.Status.CurrentVersion, db.Spec.Version)
	if observed != "" && !appv1alpha1.MajorUpgradePending(db.Spec.Version, observed) {
		message = fmt.Sprintf("waiting for upgraded PostgreSQL %s instances to become ready", observed)
	}
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonMajorVersionUpgrade,
		Message: message, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

// clusterOperand resolves a Cluster's serving image, whether its extension
// settings are a bex operand's, and the major whose server settings it
// carries: the data directory's while a major upgrade is pending. The CRD
// enum is closed and every permitted major has a reviewed multi-arch digest
// (an adopted bex operand, else the upstream pin). A mutable major tag would
// let a registry retag silently replace the tenant's database runtime.
func clusterOperand(p clusterParams) (image string, bexOperand bool, settingsMajor string) {
	if p.version != "" {
		image, bexOperand = cnpgOperandImage(p.version)
		if source, pending := pendingUpgradeSource(p); pending {
			_, bexOperand = cnpgOperandImage(source)
			return image, bexOperand, source
		}
		return image, bexOperand, p.version
	}
	image, settingsMajor = unversionedOperandImage(p.runningVersion, p.creating)
	if image != "" || p.creating {
		return image, image != "", settingsMajor
	}
	// Omitting imageName withdraws a previously projected pin and can cause
	// admission to choose a different major. Preserve live intent until this
	// major's reviewed operand can actually be selected.
	if major := adoptedOperandMajor(p.currentImage); major != "" {
		return p.currentImage, true, major
	}
	return p.currentImage, false, settingsMajor
}

// pendingUpgradeSource is the major a versioned Database's data directory
// still holds while its major upgrade is pending, and whether one is. The
// Cluster then carries that major's operand extension settings with the
// target's image (w3/m702). CNPG's major-upgrade Job starts the old server
// with no options, so it reads the custom.conf the source's instance manager
// rewrote from the Cluster when the target image landed: the target's
// settings there named a library the source does not carry (pg_duckdb before
// 16) or a parameter its server does not know (output_plugin_libraries on
// 13), and pg_upgrade could not start it. The data directory's major moves to
// the target as soon as pg_upgrade succeeds, before CNPG creates the target's
// instance, so the projection is the target's own by the time that instance
// writes its configuration and no extra restart follows. A failed run returns
// spec.version to the source, which is then the projection anyway.
func pendingUpgradeSource(p clusterParams) (string, bool) {
	source := cmp.Or(p.dataVersion, p.runningVersion)
	return source, appv1alpha1.MajorUpgradePending(p.version, source)
}

// clusterDataMajor is the major CNPG reports a Cluster's data directory
// holds (status.pgDataImageInfo.majorVersion), or "" before it reports one.
func clusterDataMajor(cluster *unstructured.Unstructured) string {
	if major, _, _ := unstructured.NestedInt64(cluster.Object, "status", "pgDataImageInfo", "majorVersion"); major > 0 {
		return strconv.FormatInt(major, 10)
	}
	return ""
}

// clusterDataMinor reads CNPG's observed PGDATA image, never the desired
// operand pin. Both upstream and bex tags start with major.minor and may
// carry a build suffix and digest. A bare major supplies no minor.
func clusterDataMinor(cluster *unstructured.Unstructured, major string) string {
	image, _, _ := unstructured.NestedString(cluster.Object, "status", "pgDataImageInfo", "image")
	ref, _, _ := strings.Cut(image, "@")
	tag := ref[strings.LastIndexByte(ref, ':')+1:]
	version, _, _ := strings.Cut(tag, "-")
	minor, ok := strings.CutPrefix(version, major+".")
	if !ok || minor == "" || strings.Trim(minor, "0123456789") != "" {
		return ""
	}
	return minor
}

// restartPending reports whether a manual restart (spec.restartedAt) has not yet
// rolled through every instance. CNPG restarts each instance Pod whose
// restartAnnotation differs from the Cluster's and stamps the new value on the
// Pod it brings back, but readyInstances stays at full strength until CNPG
// starts. Reading Ready in that gap published `available` for a restart that
// had not happened yet, and a client that re-read once saw no restart at all
// (w4/m137 t010).
func (r *DatabaseReconciler) restartPending(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, desiredInstances int64) bool {
	want := db.Spec.RestartedAt
	if want == "" || cluster.GetAnnotations()[restartAnnotation] != want {
		return false
	}
	if at, err := time.Parse(time.RFC3339Nano, want); err != nil || r.databaseNow().Sub(at) > restartRolloutBound {
		return false
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{
		cnpgClusterLabel: cluster.GetName(), cnpgPodRoleLabel: cnpgPodRoleInstance,
	}); err != nil {
		logf.FromContext(ctx).Error(err, "list CloudNativePG instances for restart", "name", db.Name)
		return false
	}
	var restarted int64
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.DeletionTimestamp == nil && pod.Annotations[restartAnnotation] == want && podReady(pod) {
			restarted++
		}
	}
	return restarted < desiredInstances
}

// resourcesPending reports whether a plan or resource change written to the
// Cluster has not yet rolled through every instance (w4/450). CNPG restarts
// each instance Pod to apply new resources, but until it starts, the old Pods
// are still ready at full strength, so the pass that patched the Cluster
// published the new generation Ready: `available` before the restart that
// followed. An instance counts once it is ready with the Cluster's requests and
// limits on its postgres container. Pods are only listed when the Cluster
// carries resources, and a list error or an empty list never holds Ready.
func (r *DatabaseReconciler) resourcesPending(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, desiredInstances int64) bool {
	want, ok := clusterResources(cluster)
	if !ok || desiredInstances <= 0 {
		return false
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{
		cnpgClusterLabel: cluster.GetName(), cnpgPodRoleLabel: cnpgPodRoleInstance,
	}); err != nil {
		logf.FromContext(ctx).Error(err, "list CloudNativePG instances for resources", "name", db.Name)
		return false
	}
	if len(pods.Items) == 0 {
		// No instance to judge: readyInstances alone decides, as before.
		return false
	}
	var applied int64
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.DeletionTimestamp == nil && podReady(pod) && postgresResourcesMatch(pod, want) {
			applied++
		}
	}
	return applied < desiredInstances
}

// clusterResources reads the Cluster's spec.resources as Kubernetes
// requirements; ok is false when it carries none or they do not parse.
func clusterResources(cluster *unstructured.Unstructured) (corev1.ResourceRequirements, bool) {
	raw, found, err := unstructured.NestedMap(cluster.Object, "spec", "resources")
	if err != nil || !found {
		return corev1.ResourceRequirements{}, false
	}
	var out corev1.ResourceRequirements
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(raw, &out); err != nil {
		return corev1.ResourceRequirements{}, false
	}
	return out, len(out.Requests) > 0 || len(out.Limits) > 0
}

// postgresResourcesMatch reports whether pod's postgres container carries
// want's requests and limits (by quantity, so "1Gi" equals "1024Mi"). Only the
// Cluster's own keys are compared: a live instance also carries an
// ephemeral-storage request and limit the Cluster never sets.
func postgresResourcesMatch(pod *corev1.Pod, want corev1.ResourceRequirements) bool {
	c := postgresContainer(pod)
	return c != nil && sameQuantities(c.Resources.Requests, want.Requests) && sameQuantities(c.Resources.Limits, want.Limits)
}

// postgresContainer is a CloudNativePG instance Pod's postgres container, or
// nil when it has none.
func postgresContainer(pod *corev1.Pod) *corev1.Container {
	for i := range pod.Spec.Containers {
		if pod.Spec.Containers[i].Name == "postgres" {
			return &pod.Spec.Containers[i]
		}
	}
	return nil
}

func sameQuantities(have, want corev1.ResourceList) bool {
	for name, q := range want {
		got, ok := have[name]
		if !ok || got.Cmp(q) != 0 {
			return false
		}
	}
	return true
}

func soonerRequeue(candidates ...time.Duration) time.Duration {
	var best time.Duration
	for _, d := range candidates {
		if d > 0 && (best == 0 || d < best) {
			best = d
		}
	}
	return best
}

// setLifecycleAnnotations maps the Database lifecycle intent onto CNPG's cluster
// annotations: declarative hibernation (suspend/resume) and a manual rolling
// restart (verb-as-timestamp). Preserves any other annotations already present.
func setLifecycleAnnotations(cluster *unstructured.Unstructured, suspended bool, restartedAt string) {
	anns := cluster.GetAnnotations()
	if anns == nil {
		anns = map[string]string{}
	}
	if suspended {
		anns[hibernationAnnotation] = "on"
	} else {
		delete(anns, hibernationAnnotation)
	}
	if restartedAt != "" {
		anns[restartAnnotation] = restartedAt
	}
	// An empty annotations map is dropped on serialization, so the stored object
	// carries no annotations key at all. Setting one anyway makes the projection
	// differ from what was fetched, and CreateOrUpdate PUTs on every pass for a
	// map with nothing in it (w7/m84).
	if len(anns) == 0 {
		anns = nil
	}
	cluster.SetAnnotations(anns)
}

// readClusterStatus reads the CNPG cluster's status, updates HA-related Database
// status fields (CurrentPrimary, HighAvailabilityEnabled, LastFailoverAt) and
// triggers a switchover if spec.failoverAt has advanced. Returns readyInstances.
type cnpgClusterState struct {
	ready          int64
	phase          string
	message        string
	currentVersion string
	// upgradeJobFailed reports CNPG's major-upgrade Job as Failed while the
	// cluster phase still reads as a running upgrade (w4/m215).
	upgradeJobFailed bool
	// failoverPending is true when spec.failoverAt has not been dispatched yet
	// (no ready standby, transient status patch error, or upgrade active) so
	// reconciliation requeues rather than silently dropping the request.
	failoverPending bool
}

func (s cnpgClusterState) majorUpgradeRunning() bool {
	phase := strings.ToLower(s.phase)
	return strings.Contains(phase, "upgrad") && strings.Contains(phase, "postgres") && !strings.Contains(phase, "fail") &&
		!s.upgradeJobFailed
}

func (s cnpgClusterState) majorUpgradeFailed() bool {
	phase := strings.ToLower(s.phase)
	return s.upgradeJobFailed ||
		strings.Contains(phase, "upgrad") && strings.Contains(phase, "postgres") && strings.Contains(phase, "fail")
}

// failedMajorUpgradeJob reports whether CNPG's major-upgrade Job for cluster has
// failed, with a message for the Database's Ready condition. CloudNativePG
// 1.30 does not move the cluster to a failed phase when pg_upgrade refuses: the
// Job reaches Failed (backoff limit) while the phase stays "Upgrading Postgres
// major version" and CNPG logs "Major upgrade job not completed" forever.
// Measured on a CNPG 1.30.1 kind cluster with a reg* column, 2026-10-31
// (w4/m215). Reverting the image to the source major, which the failed branch
// does, deletes the Job and restarts the original server with its data.
func (r *DatabaseReconciler) failedMajorUpgradeJob(ctx context.Context, cluster *unstructured.Unstructured) (bool, string) {
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{
		cnpgClusterLabel: cluster.GetName(), cnpgJobRoleLabel: "major-upgrade",
	}); err != nil {
		return false, ""
	}
	for _, job := range jobs.Items {
		for _, c := range job.Status.Conditions {
			if c.Type == batchv1.JobFailed && c.Status == corev1.ConditionTrue {
				return true, "the PostgreSQL major-version upgrade failed (pg_upgrade did not complete: " + c.Message +
					"); the database is returned to its previous version. Check the database logs for pg_upgrade's reason."
			}
		}
	}
	return false, ""
}

// cnpgConditionMessage returns the most useful condition message CNPG exposes,
// falling back to its phase. This keeps a failed pg_upgrade's reason visible on
// Database.status without coupling the operator to CNPG's Go API.
func cnpgConditionMessage(cluster *unstructured.Unstructured, fallback string) string {
	conditions, found, _ := unstructured.NestedSlice(cluster.Object, "status", "conditions")
	if found {
		for _, raw := range conditions {
			condition, ok := raw.(map[string]any)
			if !ok || condition["status"] != "False" {
				continue
			}
			if message, ok := condition["message"].(string); ok && message != "" {
				return message
			}
		}
	}
	return fallback
}

func (r *DatabaseReconciler) readClusterStatus(
	ctx context.Context,
	db *appv1alpha1.Database,
	cluster *unstructured.Unstructured,
	backupEnabled bool,
) cnpgClusterState {
	if err := r.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); err != nil {
		db.Status.HighAvailabilityEnabled = false
		return cnpgClusterState{}
	}
	r.stampLastOOMKilledAt(ctx, db, cluster)
	r.stampWALArchiving(ctx, db, cluster, backupEnabled)
	ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
	phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase")
	state := cnpgClusterState{ready: ready, phase: phase, message: cnpgConditionMessage(cluster, phase), currentVersion: clusterDataMajor(cluster)}
	if state.majorUpgradeRunning() {
		if failed, message := r.failedMajorUpgradeJob(ctx, cluster); failed {
			state.upgradeJobFailed, state.message = true, message
		}
	}
	stampPrimaryStatus(db, cluster)
	// HighAvailabilityEnabled: HA is on in spec AND the cluster has ≥2 ready instances.
	db.Status.HighAvailabilityEnabled = db.Spec.HighAvailability && ready >= 2
	// Trigger a CNPG switchover when spec.failoverAt has advanced and HA is on.
	// Patches cluster.status.targetPrimary to a ready non-primary instance so
	// CNPG promotes it (the planned-switchover path — docs/render-artifacts/postgres-ha.md).
	// Never dispatch during an active/pending major upgrade, and only stamp
	// LastFailoverAt once triggerCNPGSwitchover succeeds so transient standby
	// unavailability or patch failures retry cleanly (w5/m1057 t003).
	if db.Spec.HighAvailability && db.Spec.FailoverAt != "" && db.Spec.FailoverAt != db.Status.LastFailoverAt {
		dispatched := false
		if !state.majorUpgradeRunning() && !state.majorUpgradeFailed() && !db.IsUpgrading() {
			var err error
			dispatched, err = r.triggerCNPGSwitchover(ctx, cluster)
			if err != nil {
				logf.FromContext(ctx).Info("failover: status patch failed; will retry", "database", db.Name, "err", err)
			}
		}
		if dispatched {
			db.Status.LastFailoverAt = db.Spec.FailoverAt
		} else {
			state.failoverPending = true
		}
	}
	return state
}

// stampLastOOMKilledAt projects the most recent out-of-memory kill of any
// postgres container in cluster's instance Pods onto status.lastOOMKilledAt
// (w37/m1014). Monotonic so a replaced or restarted pod never erases the cause
// before the control plane's two-pass outage debounce confirms the outage.
func (r *DatabaseReconciler) stampLastOOMKilledAt(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{
		cnpgClusterLabel: cluster.GetName(), cnpgPodRoleLabel: cnpgPodRoleInstance,
	}); err != nil {
		logf.FromContext(ctx).V(1).Info("list CloudNativePG instances for OOM status failed", "database", db.Name, "error", err)
		return
	}
	latest := latestPostgresOOMKilledAt(pods.Items)
	if latest.IsZero() {
		return
	}
	if prev, err := time.Parse(time.RFC3339, db.Status.LastOOMKilledAt); err == nil && !latest.After(prev) {
		return
	}
	db.Status.LastOOMKilledAt = latest.UTC().Format(time.RFC3339)
}

// latestPostgresOOMKilledAt returns the newest OOMKilled termination finish
// time across every postgres container of pods, truncated to whole seconds UTC,
// or zero when none is observed.
func latestPostgresOOMKilledAt(pods []corev1.Pod) time.Time {
	var latest time.Time
	for i := range pods {
		for _, cs := range pods[i].Status.ContainerStatuses {
			if cs.Name != "postgres" {
				continue
			}
			for _, term := range []*corev1.ContainerStateTerminated{cs.State.Terminated, cs.LastTerminationState.Terminated} {
				if term == nil || term.Reason != containerReasonOOMKilled || term.FinishedAt.IsZero() {
					continue
				}
				at := term.FinishedAt.UTC().Truncate(time.Second)
				if at.After(latest) {
					latest = at
				}
			}
		}
	}
	return latest
}

// stampPrimaryStatus projects CNPG's primary and its promotion time onto the
// Database. The control plane turns a change of primary into Render's
// postgres_cluster_leader_changed and orders concurrent observations by the
// promotion time (w2/m171). A field CNPG has not reported keeps its last
// value, so a partial status read never blanks a known primary.
func stampPrimaryStatus(db *appv1alpha1.Database, cluster *unstructured.Unstructured) {
	if cp, found, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary"); found {
		db.Status.CurrentPrimary = cp
	}
	if ts, found, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimaryTimestamp"); found {
		db.Status.CurrentPrimaryTimestamp = ts
	}
}

// stampWALArchivingCondition mirrors CNPG's ContinuousArchiving onto the
// Database's WALArchiving condition for a backup-enabled database, so the
// control plane can tell a tenant that point-in-time recovery stopped
// advancing without reading CNPG itself. Removed when backups are off or CNPG
// has not reported, so a stale False can never outlive its cause.
func stampWALArchivingCondition(db *appv1alpha1.Database, cluster *unstructured.Unstructured, backupEnabled bool) {
	if backupEnabled {
		conditions, _, _ := unstructured.NestedSlice(cluster.Object, "status", "conditions")
		for _, raw := range conditions {
			c, ok := raw.(map[string]any)
			if !ok || c["type"] != "ContinuousArchiving" {
				continue
			}
			status, _ := c["status"].(string)
			if status != string(metav1.ConditionTrue) && status != string(metav1.ConditionFalse) {
				break
			}
			reason, _ := c["reason"].(string)
			if reason == "" {
				reason = "ContinuousArchiving" + status
			}
			message, _ := c["message"].(string)
			meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
				Type: appv1alpha1.ConditionWALArchiving, Status: metav1.ConditionStatus(status),
				Reason: reason, Message: message, ObservedGeneration: db.Generation,
			})
			return
		}
	}
	meta.RemoveStatusCondition(&db.Status.Conditions, appv1alpha1.ConditionWALArchiving)
}

// triggerCNPGSwitchover patches cluster.status.targetPrimary to a ready
// non-primary instance to initiate a CNPG planned switchover. Returns
// dispatched=true only when the status patch succeeds; when no ready standby is
// available yet it returns (false, nil) so the caller leaves LastFailoverAt
// untouched and requeues.
func (r *DatabaseReconciler) triggerCNPGSwitchover(ctx context.Context, cluster *unstructured.Unstructured) (bool, error) {
	ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
	if ready < 2 {
		return false, nil
	}
	currentPrimary, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
	if currentPrimary == "" {
		return false, nil
	}
	instanceNames, _, _ := unstructured.NestedStringSlice(cluster.Object, "status", "instanceNames")
	var target string
	for _, inst := range instanceNames {
		if inst != "" && inst != currentPrimary {
			target = inst
			break
		}
	}
	if target == "" {
		return false, nil
	}
	clusterPatch := cluster.DeepCopy()
	if err := unstructured.SetNestedField(clusterPatch.Object, target, "status", "targetPrimary"); err != nil {
		return false, err
	}
	if err := r.Status().Patch(ctx, clusterPatch, client.MergeFrom(cluster)); err != nil {
		return false, err
	}
	return true, nil
}

// updateExternalAddressStatus publishes status hostnames for the metered Postgres
// SNI proxy. The proxy watches the same Database CR and owns exact
// endpoint/allowlist routing; internal CNPG Services are never gated.
// Each read replica's hosts are its own Service and PgBouncer
// (appv1alpha1.ReadReplicaServiceName, ReadReplicaPoolerName), set once the
// replicas are provisioned; a declaration outside replica eligibility keeps
// its name with no host. A replica's pooled internal host is its own Service
// once that serves PgBouncer's port (w6/m1095).
func (r *DatabaseReconciler) updateExternalAddressStatus(db *appv1alpha1.Database, replicas readReplicaState) {
	public := db.Spec.Public && r.DBDomain != ""
	// Every database keeps its host, as every Render database answers an
	// external string (w9/140); only a public one is routed and certified.
	db.Status.ReservedExternalHost, db.Status.ExternalHost, db.Status.PoolerExternalHost = "", "", ""
	if r.DBDomain != "" {
		db.Status.ReservedExternalHost = fmt.Sprintf("%s.%s", db.Name, r.DBDomain)
	}
	if public {
		db.Status.ExternalHost = db.Status.ReservedExternalHost
		if db.Spec.Pooler {
			db.Status.PoolerExternalHost = fmt.Sprintf("%s-pool.%s", db.Name, r.DBDomain)
		}
	}

	newStatuses := make([]appv1alpha1.DatabaseReadReplicaStatus, 0, len(db.Spec.ReadReplicas))
	for _, rep := range db.Spec.ReadReplicas {
		key := rep.IDKey()
		status := appv1alpha1.DatabaseReadReplicaStatus{Name: key}
		if replicas.provisioned {
			service := appv1alpha1.ReadReplicaServiceName(db.Name, key)
			pooler := appv1alpha1.ReadReplicaPoolerName(db.Name, key)
			status.InternalHost = fmt.Sprintf("%s.%s.svc", service, db.Namespace)
			if db.Spec.Pooler {
				status.PoolerHost = fmt.Sprintf("%s.%s.svc", pooler, db.Namespace)
				if replicas.pooledHosts[key] {
					status.PoolerHost = status.InternalHost
				}
			}
			if public {
				status.ExternalHost = fmt.Sprintf("%s.%s", service, r.DBDomain)
				if db.Spec.Pooler {
					status.PoolerExternalHost = fmt.Sprintf("%s.%s", pooler, r.DBDomain)
				}
			}
		}
		newStatuses = append(newStatuses, status)
	}
	db.Status.ReadReplicaStatuses = newStatuses
}

// dbFail records err as the database's failure and returns it. A transient API
// error is no verdict (w3-routine/233): a write that lost a race with CNPG's own
// writes to the Cluster, constant while it bootstraps, or a busy API server.
// It is only returned, so the pass requeues with backoff and the database keeps
// the phase it had: a new one stays creating, a served one available.
func (r *DatabaseReconciler) dbFail(ctx context.Context, db *appv1alpha1.Database, reason string, err error) (ctrl.Result, error) {
	if transientAPIError(err) {
		return ctrl.Result{}, err
	}
	db.Status.Phase = appv1alpha1.DBPhaseFailed
	setNotReadyCondition(ctx, r.Client, db, &db.Status.Conditions, reason, err)
	return ctrl.Result{}, err
}

func (r *DatabaseReconciler) rejectDatabaseStorageShrink(ctx context.Context, db *appv1alpha1.Database, current, requested int32) error {
	db.Status.Phase = appv1alpha1.DBPhaseFailed
	db.Status.AllocatedStorageGB = current
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonStorageShrinkRejected,
		Message:            fmt.Sprintf("Postgres storage is grow-only: requested %d GB is below the allocated %d GB", requested, current),
		ObservedGeneration: db.Generation,
	})
	return updateStatusIfChanged(ctx, r.Client, db)
}

// SetupWithManager wires the controller. It owns the CNPG Cluster (unstructured)
// so deletes cascade and Cluster changes re-trigger reconcile.
func (r *DatabaseReconciler) SetupWithManager(mgr ctrl.Manager) error {
	owned := &unstructured.Unstructured{}
	owned.SetGroupVersionKind(cnpgClusterGVK)
	application := &unstructured.Unstructured{}
	application.SetGroupVersionKind(cnpgDatabaseGVK)
	publication := &unstructured.Unstructured{}
	publication.SetGroupVersionKind(cnpgPublicationGVK)
	subscription := &unstructured.Unstructured{}
	subscription.SetGroupVersionKind(cnpgSubscriptionGVK)
	return ctrl.NewControllerManagedBy(mgr).
		For(&appv1alpha1.Database{}, builder.WithPredicates(generationDeletionOrFinalizerPredicate{})).
		// CNPG reports readiness and major-upgrade progress through Cluster status
		// updates, which do not advance metadata.generation. Watch resourceVersion
		// so Database.status promptly reflects Upgrading, Failed, and Ready.
		Owns(owned, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		// CNPG's verdict on the application database (its extensions) is a
		// status update too; without this an existing Ready database would
		// report it only on an unrelated Cluster change.
		Owns(application, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		// The all-tables publication's and the 13-15 subscriptions' verdicts
		// likewise (w34/m541, w34/m542).
		Owns(publication, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		Owns(subscription, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		// Job status updates do not change metadata.generation, so use resource
		// version here; otherwise completed/failed exports would never settle.
		Owns(&batchv1.Job{}, builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})).
		// A PgBouncer Pod that starts, becomes ready or goes reaches the
		// private host's EndpointSlice at once (w6/m1095).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(poolerPodDatabase), builder.WithPredicates(poolerPodChanged())).
		Named("database").
		Complete(r)
}

// handleDBDeletion runs the finalizer teardown for a Database being deleted:
// waits for the CNPG Cluster to be fully gone (preventing a race with in-flight
// WAL archiving), then optionally dispatches an S3 backup purge Job and
// deletes the added users' password Secrets before removing the finalizer.
// Extracted from Reconcile to keep its cyclomatic complexity in check.
func (r *DatabaseReconciler) handleDBDeletion(ctx context.Context, req ctrl.Request, db *appv1alpha1.Database) (ctrl.Result, error) {
	if controllerutil.ContainsFinalizer(db, dbFinalizer) {
		// Wait for the CNPG Cluster to be gone before purging its S3 backups.
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		if err := r.Get(ctx, req.NamespacedName, cluster); err == nil {
			// Owner-ref garbage collection only removes the Cluster AFTER the
			// Database object is gone from storage, while this finalizer keeps
			// the Database around until the Cluster is gone — waiting here
			// without acting deadlocks the deletion. Delete the Cluster
			// explicitly (idempotent) and requeue until it is fully gone.
			if cluster.GetDeletionTimestamp() == nil {
				if err := r.Delete(ctx, cluster); err != nil && !apierrors.IsNotFound(err) {
					return ctrl.Result{}, err
				}
			}
			return r.dbDeletionPending(ctx, db, "waiting for CNPG Cluster deletion", 5*time.Second), nil
		} else if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		// The Cluster no longer serves the public certificate. Delete the
		// Certificate before its Secret, or cert-manager would order a fresh
		// one (against the Let's Encrypt budget) for a database being deleted;
		// the key pair has no owner reference for GC to follow.
		if r.PublicCertIssuer != "" || db.Status.ExternalCertificate != "" {
			if err := r.deletePublicCertificate(ctx, db); err != nil {
				return ctrl.Result{}, err
			}
			if err := r.deletePublicTLSSecrets(ctx, db); err != nil {
				return ctrl.Result{}, err
			}
		}
		// Cluster is gone: run and observe the persisted S3 purge Job, before
		// deleteLastTenantBackupStore removes the credential it runs with.
		if databaseHasArchive(db) && r.Backup.configured() {
			job := r.dbBackupPurgeJob(db)
			done, err := reconcileCleanupJob(ctx, r.Client, db, job, annotDBBackupPurgeComplete)
			if err != nil {
				if r.dbDeletionOverran(db) {
					r.recordDBDeletionStalled(ctx, db, "backup purge returned errors")
				}
				return ctrl.Result{}, err
			}
			if !done {
				return r.dbDeletionPending(ctx, db, "waiting for barman backup purge Job", settleRequeue), nil
			}
		} else if db.Status.BackupsEnabled {
			if r.dbDeletionOverran(db) {
				r.recordDBDeletionStalled(ctx, db, "backup purge configuration unavailable")
			}
			return ctrl.Result{}, fmt.Errorf("database backup purge configuration is unavailable")
		}
		if err := r.deleteUserSecrets(ctx, db); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.deleteLastTenantBackupStore(ctx, db); err != nil {
			return ctrl.Result{}, err
		}
		controllerutil.RemoveFinalizer(db, dbFinalizer)
		if err := r.Update(ctx, db); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, nil
}

func (r *DatabaseReconciler) deleteLastTenantBackupStore(ctx context.Context, db *appv1alpha1.Database) error {
	if !r.Backup.configured() || r.BackupSourceNamespace == "" || db.Namespace == r.BackupSourceNamespace ||
		!canonicalNamespace(&db.ObjectMeta) {
		return nil
	}
	cl := r.secretClient()
	var databases appv1alpha1.DatabaseList
	if err := cl.List(ctx, &databases, client.InNamespace(db.Namespace)); err != nil {
		return err
	}
	for _, sibling := range databases.Items {
		if sibling.UID != db.UID {
			return nil
		}
	}
	if err := deleteOwned(ctx, cl, db, barmanCloudObjectStoreGVK, tenantBackupObjectStoreName); err != nil {
		return err
	}
	return deleteProjectedBackupCredential(ctx, cl, db.Namespace, r.Backup.S3Secret)
}

// deleteUserSecrets removes the password Secrets of the logins bex-api added
// (spec.users): on Render nothing of a deleted database outlives it (w34/004).
// bex-api owner-references the ones it creates, but one written before that
// has no owner for garbage collection to follow. Only bex-api's user Secret
// names (<db>-user-…) are deleted, so spec.users cannot aim this at another
// Secret in the namespace.
func (r *DatabaseReconciler) deleteUserSecrets(ctx context.Context, db *appv1alpha1.Database) error {
	for _, u := range db.Spec.Users {
		if !strings.HasPrefix(u.SecretName, db.Name+"-user-") {
			continue
		}
		secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: u.SecretName, Namespace: db.Namespace}}
		if err := deleteTolerantly(ctx, r.secretClient(), secret); err != nil {
			return err
		}
	}
	return nil
}

func (r *DatabaseReconciler) dbDeletionOverran(db *appv1alpha1.Database) bool {
	if db.DeletionTimestamp.IsZero() {
		return false
	}
	return time.Since(db.DeletionTimestamp.Time) >= finalizerOverrunWindow(r.FinalizerOverrunAfter)
}

func (r *DatabaseReconciler) recordDBDeletionStalled(ctx context.Context, db *appv1alpha1.Database, blockedStep string) {
	changed := meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type:               conditionDeletionStalled,
		Status:             metav1.ConditionTrue,
		Reason:             reasonCleanupExceededDeadline,
		ObservedGeneration: db.Generation,
		Message: fmt.Sprintf("database finalization has not completed within %s of deletion (%s); the finalizer is retained so no backup data is orphaned, the resource stays absent from tenant reads and keeps counting against the workspace terminating quota until cleanup succeeds",
			finalizerOverrunWindow(r.FinalizerOverrunAfter), blockedStep),
	})
	if !changed {
		return
	}
	logf.FromContext(ctx).Error(nil, "Database finalization stalled past its bound; surfaced as DeletionStalled",
		"database", db.Name, "window", finalizerOverrunWindow(r.FinalizerOverrunAfter), "step", blockedStep)
	_ = updateStatusIfChanged(ctx, r.Client, db)
}

// dbDeletionPending requeues a still-running finalization. Past the overrun
// window it stamps DeletionStalled and backs off to childHealthRequeue (w8/012).
// inWindow is the tight requeue used while cleanup is still progressing normally
// (5s while waiting on the CNPG Cluster; settleRequeue for the purge Job).
func (r *DatabaseReconciler) dbDeletionPending(ctx context.Context, db *appv1alpha1.Database, step string, inWindow time.Duration) ctrl.Result {
	if r.dbDeletionOverran(db) {
		r.recordDBDeletionStalled(ctx, db, step)
		return ctrl.Result{RequeueAfter: childHealthRequeue}
	}
	return ctrl.Result{RequeueAfter: inWindow}
}

// dbBackupPurgeJob constructs the durable terminal Job that recursively deletes
// the database's own object-store prefixes (databaseArchivePrefixes): its
// barman archive base, every per-major generation of it, the generation it is
// currently archiving into, and its logical exports.
func (r *DatabaseReconciler) dbBackupPurgeJob(db *appv1alpha1.Database) *batchv1.Job {
	deadline := int64((15 * time.Minute) / time.Second)
	backoff := int32(3)
	base := strings.TrimRight(r.Backup.DestinationPath, "/")
	jobName := cleanupJobName(dbPurgeJobPrefix, db.Name, db.UID)
	labels := map[string]string{
		"app.bex.co/database":      db.Name,
		execution.LabelDatabaseUID: string(db.UID),
		execution.LabelComponent:   "database-backup-purge",
	}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: db.Namespace,
			Labels:    labels,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoff,
			ActiveDeadlineSeconds: &deadline,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					// No legacy Docker-link env vars (w4/m123) — the cron run — tenant code.
					EnableServiceLinks:           new(false),
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					// Not charged to the services' compute quota (datastore_priority.go).
					PriorityClassName: appv1alpha1.DatastorePriorityClassName,
					Containers: []corev1.Container{{
						Name:  "purge",
						Image: publish.DefaultAWSCLIImage,
						// Hardened like every other operator-authored container
						// that runs in a tenant hosting namespace (codex round-9
						// #13): the extended workload-admission grammar denies
						// added capabilities, privilege escalation, and non-
						// RuntimeDefault seccomp outside the build boundary.
						SecurityContext: execution.RestrictedContainerSecurityContext(),
						Command:         []string{shellBinary, "-ec"},
						Args: []string{
							`for prefix in ${PREFIXES}; do
  aws s3 rm "${DESTINATION}/${prefix}/" --recursive --endpoint-url "${ENDPOINT}"
done`,
						},
						Env: []corev1.EnvVar{
							{Name: "DESTINATION", Value: base},
							// Every generation this Database owns, and only those:
							// a bare CR name would also match a same-named database
							// in another workspace (w7/040). Namespace and object
							// names are DNS-1123, so the list is shell-word safe.
							{Name: "PREFIXES", Value: strings.Join(databaseArchivePrefixes(db), " ")},
							{Name: "ENDPOINT", Value: r.Backup.EndpointURL},
						},
						EnvFrom: []corev1.EnvFromSource{{
							SecretRef: &corev1.SecretEnvSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: r.Backup.S3Secret},
							},
						}},
					}},
				},
			},
		},
	}
	return job
}

// firstReadyHeldForExtensions reports whether a database that has never
// served must stay out of Ready for its managed extensions, and why their
// initial installation failed (w4/m223). A tenant takes the first Available as
// the moment a vector migration can run, and the healthy cluster arrives
// seconds before the CNPG Database child applies. A refused child write counts
// as a failure too, so a persistent refusal is named rather than an endless
// "creating". Once a database has served, the child is optional again, so a
// later extension or backfill problem never takes it out of service; the
// PostgreSQL-owned database CNPG cannot manage is exempt, and so is a database
// whose owner creates vector on demand, which has no condition (w21/m586).
// The condition is restamped or removed earlier in every non-suspended
// reconcile, so it is current.
func firstReadyHeldForExtensions(db *appv1alpha1.Database) (held bool, failure string) {
	extensions := meta.FindStatusCondition(db.Status.Conditions, conditionExtensionsReady)
	switch {
	case db.Status.Provisioned, extensions == nil, extensions.Reason == reasonReservedDatabaseName,
		extensions.Status == metav1.ConditionTrue:
		return false, ""
	case extensions.Status == metav1.ConditionFalse:
		return true, extensions.Message
	default:
		return true, ""
	}
}

// startPostUpgradeBackup starts a fresh base backup once an upgraded major is
// healthy: a major upgrade creates a new PostgreSQL system ID/timeline, so
// pre-upgrade backups cannot provide PITR into it.
func (r *DatabaseReconciler) startPostUpgradeBackup(ctx context.Context, db *appv1alpha1.Database, previousVersion, currentVersion, targetBackupServerName string) error {
	if previousVersion == "" || currentVersion == "" || previousVersion == currentVersion {
		return nil
	}
	name := fmt.Sprintf("%s-post-upgrade-pg%s", db.Name, currentVersion)
	if err := upsertOwned(ctx, r.Client, r.Scheme, db, cnpgBackupGVK, name, onDemandBackupSpec(db.Name)); err != nil {
		return err
	}
	db.Status.BackupServerName = targetBackupServerName
	return nil
}

// failFirstReady reports a new database whose managed extensions could not be
// installed as unavailable, and retries (w4/m223).
func (r *DatabaseReconciler) failFirstReady(ctx context.Context, db *appv1alpha1.Database, failure string, exportRequeue time.Duration) (ctrl.Result, error) {
	db.Status.Phase = appv1alpha1.DBPhaseFailed
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonExtensionsFailed,
		Message: failure, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{RequeueAfter: soonerRequeue(30*time.Second, exportRequeue)}, nil
}
