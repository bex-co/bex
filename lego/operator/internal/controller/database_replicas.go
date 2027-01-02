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
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Read replicas (w6/m467, ADR009 § Per-replica readers and pools).
//
// Each named replica is a one-instance CNPG replica cluster
// (appv1alpha1.ReadReplicaClusterName) that streams from the primary's -rw
// Service, with a CNPG-managed Service "<db>-ro-<key>" on its designated
// primary and, when the database is pooled, a CNPG Pooler "<db>-rp-<key>"
// sized like the primary's. So each replica has its own instance, URLs and
// pool of max_connections - 10, as each Render replica does, and none is ever
// the primary's failover target: the primary Cluster holds only the HA
// standby. Adding or removing a replica creates or deletes its own objects
// and touches neither the primary Cluster nor another replica. Every object
// and status entry takes the replica's key
// (appv1alpha1.DatabaseReadReplica.IDKey), so a rename, which changes only
// its name, moves nothing (w6/m1160).
const (
	// labelReadReplicaOf marks a replica cluster and its Pooler with the
	// Database they serve, so a removed replica's objects are found and
	// deleted.
	labelReadReplicaOf = "app.bex.co/read-replica-of"
	// annotationReplicaMajor records the PostgreSQL major a replica cluster
	// was cloned at. A physical standby cannot cross a major, so a replica
	// left behind by the primary's upgrade is cloned again.
	annotationReplicaMajor = "app.bex.co/postgres-major"
	// readReplicaSourceName names the primary in a replica cluster's
	// externalClusters, bootstrap and replica stanzas.
	readReplicaSourceName = "primary"
	// paramArchiveMode is PostgreSQL's archive_mode, which CloudNativePG's
	// defaulting webhook sets in every Cluster's spec by its role, whatever
	// a write asks for: on for a primary, always for a replica cluster.
	paramArchiveMode = "archive_mode"
)

// readReplicasProvisioned reports whether a Database's declared replicas get
// instances: a plan with the CPU for them, a count within its limit, and
// storage within the replica bounds. A legacy declaration outside that policy
// keeps its names but provisions nothing.
func readReplicasProvisioned(plan tiers.PostgresTier, storageGB int32, replicas int) bool {
	return replicas > 0 && replicas <= plan.MaxReadReplicas() &&
		storageGB >= tiers.PostgresReadReplicaMinStorageGB &&
		storageGB <= tiers.Postgres.MaxStorageGB(plan.ID)
}

// readReplicaState is what one reconcile resolved about a Database's replicas.
type readReplicaState struct {
	// provisioned: the declared replicas get instances.
	provisioned bool
	// ready: every declared replica that should have an instance has a ready
	// one (true when none should).
	ready bool
	// sync holds the evaluated replication state per replica key when
	// ReadReplicaSyncReader is wired.
	sync map[string]readReplicaSyncState
	// requeue is the soonest re-probe interval needed for read-replica sync
	// monitoring; zero when no probing is scheduled.
	requeue time.Duration
	// pooledHosts holds the keys of the replicas whose direct Service serves
	// their PgBouncer on appv1alpha1.PoolerPort (reconcilePooledHost).
	pooledHosts map[string]bool
}

// readReplicaSource is what a replica cluster copies from its primary.
type readReplicaSource struct {
	// settled: the primary serves (a ready instance) and runs the major its
	// spec names, so a replica cloned from it now starts. A primary that is
	// provisioning, hibernated or mid-upgrade leaves its replicas as they are.
	settled bool
	// major is the PostgreSQL major the primary's data runs.
	major string
	// spec is the primary Cluster's live spec.
	spec map[string]any
	// workersBefore is the max_worker_processes the primary's spec ran before
	// this pass (clusterWorkerProcesses), which no replica goes below
	// (replicaWorkerProcesses).
	workersBefore int
}

func readReplicaSourceOf(db *appv1alpha1.Database, primary *unstructured.Unstructured) readReplicaSource {
	spec, _, _ := unstructured.NestedMap(primary.Object, "spec")
	ready, _, _ := unstructured.NestedInt64(primary.Object, "status", "readyInstances")
	phase, _, _ := unstructured.NestedString(primary.Object, "status", "phase")
	src := readReplicaSource{spec: spec, major: clusterDataMajor(primary)}
	src.settled = ready > 0 && src.major != "" && !db.Spec.Suspended &&
		!(cnpgClusterState{phase: phase}).majorUpgradeRunning() &&
		!appv1alpha1.MajorUpgradePending(db.Spec.Version, src.major)
	return src
}

// readReplicaPublicNames are the public SNI names the replica keyed key
// serves: its direct host and, when pooled, its PgBouncer's.
func readReplicaPublicNames(db *appv1alpha1.Database, domain, key string) []string {
	if !db.Spec.Public || domain == "" {
		return nil
	}
	names := []string{appv1alpha1.ReadReplicaServiceName(db.Name, key) + "." + domain}
	if db.Spec.Pooler {
		names = append(names, appv1alpha1.ReadReplicaPoolerName(db.Name, key)+"."+domain)
	}
	return names
}

// readReplicaBasebackup clones the primary and names the application database
// and owner the copy holds: the primary's own, from initdb or, for a restored
// database, recovery. Left out, CNPG defaults both to `app`, which no bex
// primary has. A replica creates neither, but its metrics exporter connects to
// the application database for every default query, so each failed with
// `database "app" does not exist` and a replica reported no replication lag,
// connections or transactions (w6/m871).
func readReplicaBasebackup(primary map[string]any) map[string]any {
	basebackup := map[string]any{"source": readReplicaSourceName}
	for _, method := range []string{"initdb", "recovery"} {
		for _, key := range []string{bootstrapDatabase, bootstrapOwner} {
			if name, _, _ := unstructured.NestedString(primary, "bootstrap", method, key); name != "" {
				basebackup[key] = name
			}
		}
	}
	return basebackup
}

// readReplicaClusterSpec is the CNPG Cluster .spec of the replica keyed key:
// a single instance with the primary's image, plan, storage,
// shutdown timeout, PostgreSQL settings and labels, cloned with
// pg_basebackup and streaming from the primary's -rw Service as
// streaming_replica, with the primary's replication client certificate,
// verifying the primary's server CA (CNPG's own replication uses verify-ca:
// database_public_tls.go).
//
// Its server certificate chains to the root clients already trust for the
// primary: a public database's issued certificate, which names every replica
// (databaseServerAltDNSNames), or else one CNPG signs with the primary's own
// CA, the one bex-api serves (serverCACertificate), naming the replica's
// public hosts. Its direct Service is CNPG's, on the designated primary.
func readReplicaClusterSpec(db *appv1alpha1.Database, key string, primary map[string]any, publicNames []string) map[string]any {
	certificates, serverCA := readReplicaCertificates(db, primary, publicNames)
	replication := db.Name + "-replication"
	connection := libpqParameters(clusterServiceHost(db), "streaming_replica", "postgres", "verify-ca")
	// The external replica's sender reports this name in pg_stat_replication.
	connection["application_name"] = appv1alpha1.ReadReplicaClusterName(db.Name, key)
	spec := map[string]any{
		"instances": int64(1),
		// One instance: no disruption budget, and a readiness check load
		// cannot time out, as a single-instance primary (cnpgClusterSpec).
		"enablePDB":         false,
		"probes":            map[string]any{"readiness": singleInstanceReadiness()},
		"priorityClassName": appv1alpha1.DatastorePriorityClassName,
		"certificates":      certificates,
		"bootstrap":         map[string]any{"pg_basebackup": readReplicaBasebackup(primary)},
		"replica":           map[string]any{"enabled": true, "source": readReplicaSourceName},
		"externalClusters": []any{map[string]any{
			"name":                 readReplicaSourceName,
			"connectionParameters": connection,
			"sslKey":               map[string]any{"name": replication, "key": corev1.TLSPrivateKeyKey},
			"sslCert":              map[string]any{"name": replication, "key": corev1.TLSCertKey},
			"sslRootCert":          map[string]any{"name": serverCA, "key": "ca.crt"},
		}},
		// Away from the primary's node where there is room, so a replica's
		// reads do not take the primary's CPU.
		"affinity": map[string]any{"additionalPodAntiAffinity": map[string]any{
			"preferredDuringSchedulingIgnoredDuringExecution": []any{map[string]any{
				"weight": int64(100),
				"podAffinityTerm": map[string]any{
					"labelSelector": map[string]any{"matchLabels": map[string]any{cnpgClusterLabel: db.Name}},
					"topologyKey":   corev1.LabelHostname,
				},
			}},
		}},
		"managed": map[string]any{"services": readWriteServices(appv1alpha1.ReadReplicaServiceName(db.Name, key), db.Spec.Pooler)},
	}
	for _, key := range []string{"imageName", "storage", "resources", "inheritedMetadata", "monitoring", "smartShutdownTimeout", "stopDelay"} {
		if value, ok := primary[key]; ok {
			spec[key] = runtime.DeepCopyJSONValue(value)
		}
	}
	// A replica's agent reports under the replica's own id (w6/m1097).
	if annotations, ok, _ := unstructured.NestedMap(spec, "inheritedMetadata", "annotations"); ok && annotations[appv1alpha1.AnnotationDatadogDatabaseID] != nil {
		annotations[appv1alpha1.AnnotationDatadogDatabaseID] = appv1alpha1.ReadReplicaID(db.Name, key)
		_ = unstructured.SetNestedMap(spec, annotations, "inheritedMetadata", "annotations")
	}
	// A hot standby needs the primary's settings: max_connections and its
	// siblings no lower, and the same preloaded libraries for the same image.
	// pg_failover_slots stays with the primary's own standby: a replica is no
	// failover target, so it copies no logical slot (syncsSlotsWithModule).
	// archive_mode stays CloudNativePG's: the primary's spec carries the on
	// its webhook wrote there, and copying it made every pass write the
	// replica for the webhook to put always back. While CloudNativePG
	// bootstrapped a replica those writes lost about 250 races (w22/124).
	postgresql := map[string]any{}
	for _, key := range []string{"parameters", "shared_preload_libraries"} {
		if value, ok, _ := unstructured.NestedFieldCopy(primary, "postgresql", key); ok {
			postgresql[key] = value
		}
	}
	if parameters, ok := postgresql["parameters"].(map[string]any); ok {
		maps.DeleteFunc(parameters, func(name string, _ any) bool {
			name = strings.ToLower(name)
			return failoverSlotsParameter(name) || name == paramArchiveMode
		})
	}
	if len(postgresql) > 0 {
		spec["postgresql"] = postgresql
	}
	return spec
}

// readReplicaCertificates is a replica cluster's certificates stanza and the
// CA its replication verifies the primary against: the primary's issued
// public certificate while the primary serves it, or else one CNPG signs
// with the primary's own CA, naming the replica's public hosts.
func readReplicaCertificates(db *appv1alpha1.Database, primary map[string]any, publicNames []string) (certificates map[string]any, serverCA string) {
	if tlsSecret, _, _ := unstructured.NestedString(primary, "certificates", "serverTLSSecret"); tlsSecret != "" {
		serverCA, _, _ = unstructured.NestedString(primary, "certificates", "serverCASecret")
		return map[string]any{"serverTLSSecret": tlsSecret, "serverCASecret": serverCA}, serverCA
	}
	serverCA = db.Name + "-ca"
	certificates = map[string]any{"serverCASecret": serverCA}
	if len(publicNames) > 0 {
		certificates["serverAltDNSNames"] = stringsAsAny(publicNames)
	}
	return certificates, serverCA
}

// withdrawReplicaPublicTLS moves an unsettled replica's spec off the public
// certificate its primary no longer serves. Everything else in the spec waits
// for a settled primary, but the public Secrets are deleted only once no
// cluster names them (settlePublicTLS), and a suspended database can stay
// unsettled for weeks.
func withdrawReplicaPublicTLS(db *appv1alpha1.Database, spec, primary map[string]any, publicNames []string) {
	if served, _, _ := unstructured.NestedString(spec, "certificates", "serverTLSSecret"); served != databasePublicTLSName(db) {
		return
	}
	if tlsSecret, _, _ := unstructured.NestedString(primary, "certificates", "serverTLSSecret"); tlsSecret != "" {
		return
	}
	certificates, serverCA := readReplicaCertificates(db, primary, publicNames)
	spec["certificates"] = certificates
	sources, _ := spec["externalClusters"].([]any)
	for _, raw := range sources {
		if source, ok := raw.(map[string]any); ok && source["name"] == readReplicaSourceName {
			_ = unstructured.SetNestedField(source, serverCA, "sslRootCert", "name")
		}
	}
}

// reconcileReadReplicas creates, updates and deletes the Database's replica
// clusters and their Poolers. primary is the live primary Cluster, and
// primaryWorkers the max_worker_processes its spec ran before this pass.
func (r *DatabaseReconciler) reconcileReadReplicas(ctx context.Context, db *appv1alpha1.Database, primary *unstructured.Unstructured, primaryWorkers int, plan tiers.PostgresTier, storageGB int32) (readReplicaState, error) {
	state := readReplicaState{provisioned: readReplicasProvisioned(plan, storageGB, len(db.Spec.ReadReplicas)), ready: true}
	clusters, poolers := map[string]bool{}, map[string]bool{}
	if state.provisioned {
		src := readReplicaSourceOf(db, primary)
		src.workersBefore = primaryWorkers
		previousByKey := make(map[string]*appv1alpha1.DatabaseReadReplicaStatus, len(db.Status.ReadReplicaStatuses))
		for i := range db.Status.ReadReplicaStatuses {
			previousByKey[db.Status.ReadReplicaStatuses[i].Name] = &db.Status.ReadReplicaStatuses[i]
		}
		if r.ReadReplicaSyncReader != nil {
			state.sync = make(map[string]readReplicaSyncState, len(db.Spec.ReadReplicas))
		}
		// A public database's replicas serve the primary's one certificate.
		digests := map[string]string{}
		for _, replica := range db.Spec.ReadReplicas {
			key := replica.IDKey()
			cluster, ready, preloadHeld, err := r.reconcileReadReplicaCluster(ctx, db, replica, src)
			if err != nil {
				return state, fmt.Errorf("read replica %q: %w", key, err)
			}
			clusters[cluster.GetName()] = true
			state.ready = state.ready && ready
			state.requeue = soonerRequeue(state.requeue, preloadRequeue(preloadHeld))
			if r.ReadReplicaSyncReader != nil {
				syncState, req := evaluateReadReplicaSync(
					ctx, db.Name, key,
					previousByKey[key],
					db.Spec.Suspended, src.settled, ready,
					r.databaseNow(), r.readReplicaStaleThreshold(),
					func() (ReadReplicaSyncSample, error) {
						return r.ReadReplicaSyncReader(ctx, db, key, cluster)
					},
				)
				state.sync[key] = syncState
				state.requeue = soonerRequeue(state.requeue, req)
			}
			service := appv1alpha1.ReadReplicaServiceName(db.Name, key)
			if !db.Spec.Pooler {
				if previous := previousByKey[key]; previous != nil && previous.PoolerHost != "" {
					if err := r.removePooledHost(ctx, db, service); err != nil {
						return state, fmt.Errorf("read replica %q: remove PgBouncer from its host: %w", key, err)
					}
				}
				continue
			}
			name := appv1alpha1.ReadReplicaPoolerName(db.Name, key)
			poolers[name] = true
			if cluster.GetResourceVersion() == "" {
				continue // not cloned yet: its PgBouncer follows it
			}
			served, _, _ := unstructured.NestedString(cluster.Object, "spec", "certificates", "serverTLSSecret")
			digest, read := digests[served]
			if !read {
				if digest, err = r.servedCertificateDigest(ctx, db.Namespace, cluster); err != nil {
					return state, fmt.Errorf("read replica %q: read served certificate: %w", key, err)
				}
				digests[served] = digest
			}
			if err := r.upsertPooler(ctx, db, cluster, name, plan, digest, map[string]string{labelReadReplicaOf: db.Name}); err != nil {
				return state, fmt.Errorf("read replica %q: pooler: %w", key, err)
			}
			onHost, err := r.reconcilePooledHost(ctx, db, cluster.GetName(), service, name)
			if err != nil {
				return state, fmt.Errorf("read replica %q: serve PgBouncer on its host: %w", key, err)
			}
			if onHost {
				if state.pooledHosts == nil {
					state.pooledHosts = map[string]bool{}
				}
				state.pooledHosts[key] = true
			}
		}
	}
	// Remove what no declared replica owns any more, found by label and not
	// through the saved statuses: a pass whose status write was lost after it
	// created a replica left no status for it.
	if err := r.pruneReadReplicaObjects(ctx, db, cnpgPoolerGVK, poolers); err != nil {
		return state, fmt.Errorf("remove read replica pooler: %w", err)
	}
	if err := r.pruneReadReplicaObjects(ctx, db, cnpgClusterGVK, clusters); err != nil {
		return state, fmt.Errorf("remove read replica: %w", err)
	}
	return state, nil
}

// effectiveReplicaRestartedAt returns the newer of the primary-wide
// Database.spec.restartedAt and a per-replica DatabaseReadReplica.restartedAt
// timestamp (w5/m1055). Only the targeted replica's CNPG Cluster receives its
// per-replica restart stamp while primary-wide restarts still reach every
// replica once newer.
func effectiveReplicaRestartedAt(primaryAt, replicaAt string) string {
	if replicaAt == "" {
		return primaryAt
	}
	if primaryAt == "" {
		return replicaAt
	}
	// RFC3339 parsing accepts the RFC3339Nano stamps bex-api writes. An
	// unparsable stamp loses to a parsable one.
	pt, pErr := time.Parse(time.RFC3339, primaryAt)
	rt, rErr := time.Parse(time.RFC3339, replicaAt)
	if pErr == nil && (rErr != nil || !rt.After(pt)) {
		return primaryAt
	}
	return replicaAt
}

// reconcileReadReplicaCluster converges one replica cluster and reports it
// and whether its instance is ready. Its spec follows the primary only while
// the primary is settled, so a new replica is cloned from a primary that is
// up, and an upgrade in flight never reaches the replicas. Once the primary
// runs a major the replica was not cloned at, the replica is deleted and
// cloned again on a later pass. Hibernation follows the Database's at all
// times; restarts apply the newer of Database.spec.restartedAt and
// replica.RestartedAt. The primary's connection preload reaches a replica
// only once the replica's own instance runs a bex operand: preloadHeld
// reports that it waits (holdConnectionPreload). The plan's max_connections
// reaches a replica with a restart it takes anyway (replicaServerConnections),
// and a lower max_worker_processes only once its primary runs it
// (replicaWorkerProcesses). Its primary's max_replication_slots reaches it
// with a restart it takes anyway.
func (r *DatabaseReconciler) reconcileReadReplicaCluster(ctx context.Context, db *appv1alpha1.Database, replica appv1alpha1.DatabaseReadReplica, src readReplicaSource) (cluster *unstructured.Unstructured, ready, preloadHeld bool, err error) {
	cluster = &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName(appv1alpha1.ReadReplicaClusterName(db.Name, replica.IDKey()))
	cluster.SetNamespace(db.Namespace)
	exists := true
	if err := r.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); apierrors.IsNotFound(err) {
		exists = false
	} else if err != nil {
		return cluster, false, false, err
	}
	switch {
	case exists && !cluster.GetDeletionTimestamp().IsZero():
		return cluster, false, false, nil
	case exists && src.settled && cluster.GetAnnotations()[annotationReplicaMajor] != src.major:
		return cluster, false, false, deleteTolerantly(ctx, r.Client, cluster)
	case !exists && !src.settled:
		return cluster, false, false, nil
	}
	// The cluster is loaded already, so write it directly rather than through
	// CreateOrUpdate, which would read it again.
	live := cluster.DeepCopy()
	server := tiers.Postgres.Resolve(db.Spec.Plan).ServerMaxConnections()
	restartedAt := effectiveReplicaRestartedAt(db.Spec.RestartedAt, replica.RestartedAt)
	if src.settled {
		spec := readReplicaClusterSpec(db, replica.IDKey(), src.spec, readReplicaPublicNames(db, r.DBDomain, replica.IDKey()))
		restarts := clusterPodsRoll(cluster, spec, db.Spec.Suspended, restartedAt)
		replicaServerConnections(cluster, spec, server, restarts)
		replicaWorkerProcesses(cluster, spec, src.workersBefore, restarts)
		if !restarts {
			holdRestartParameter(cluster, spec, paramMaxReplicationSlots, cnpgReplicationSlots, 0)
			holdStopDelay(cluster, spec)
		}
		if preloadHeld, err = r.holdConnectionPreload(ctx, cluster, spec); err != nil {
			return cluster, false, false, err
		}
		if err := projectUnstructuredSpec(cluster, spec); err != nil {
			return cluster, false, false, err
		}
		cluster.SetAnnotations(withEntry(cluster.GetAnnotations(), annotationReplicaMajor, src.major))
	} else if spec, ok := cluster.Object["spec"].(map[string]any); ok {
		if clusterPodsRoll(cluster, spec, db.Spec.Suspended, restartedAt) {
			// Hibernating, resuming or restarting with an unsettled primary:
			// the replica's instance starts from this spec while its primary
			// resumes on the plan's figure, so it takes that figure now. Its
			// max_worker_processes stays its own, which is never below the
			// plan's figure its primary resumes on.
			replicaServerConnections(cluster, spec, server, true)
		}
		withdrawReplicaPublicTLS(db, spec, src.spec, readReplicaPublicNames(db, r.DBDomain, replica.IDKey()))
	}
	setLifecycleAnnotations(cluster, db.Spec.Suspended, restartedAt)
	settleArchiveCheck(cluster, "")
	cluster.SetLabels(withEntry(cluster.GetLabels(), labelReadReplicaOf, db.Name))
	if err := controllerutil.SetControllerReference(db, cluster, r.Scheme); err != nil {
		return cluster, false, false, err
	}
	switch {
	case !exists:
		err = r.Create(ctx, cluster)
	case !equality.Semantic.DeepEqual(live.Object, cluster.Object):
		err = r.Update(ctx, cluster)
	}
	if err != nil {
		return cluster, false, false, err
	}
	instances, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
	return cluster, instances > 0, preloadHeld, nil
}

// withEntry is m with key set to value, allocating m when it is nil.
func withEntry(m map[string]string, key, value string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[key] = value
	return m
}

// pruneReadReplicaObjects deletes the Database's replica objects of gvk whose
// names keep does not hold.
func (r *DatabaseReconciler) pruneReadReplicaObjects(ctx context.Context, db *appv1alpha1.Database, gvk schema.GroupVersionKind, keep map[string]bool) error {
	items, err := r.listReadReplicaObjects(ctx, db, gvk)
	if err != nil {
		return err
	}
	for i := range items {
		if keep[items[i].GetName()] {
			continue
		}
		if err := deleteTolerantly(ctx, r.Client, &items[i]); err != nil {
			return err
		}
	}
	return nil
}

// listReadReplicaObjects lists the replica objects of gvk the Database
// controls, from the manager's cache.
func (r *DatabaseReconciler) listReadReplicaObjects(ctx context.Context, db *appv1alpha1.Database, gvk schema.GroupVersionKind) ([]unstructured.Unstructured, error) {
	return listControlledObjects(ctx, r.Client, db, gvk, client.MatchingLabels{labelReadReplicaOf: db.Name})
}

// libpqParameters is a CNPG externalClusters entry's connectionParameters:
// the libpq keywords CNPG writes into the connection string.
func libpqParameters(host, user, dbname, sslmode string) map[string]any {
	return map[string]any{pgKeyHost: host, "user": user, "dbname": dbname, "sslmode": sslmode}
}

// listControlledObjects lists the objects of gvk in db's namespace that
// match selector and that db controls. A kind whose CRD is not installed
// has none.
func listControlledObjects(ctx context.Context, c client.Client, db *appv1alpha1.Database, gvk schema.GroupVersionKind, selector client.MatchingLabels) ([]unstructured.Unstructured, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
	if err := c.List(ctx, list, client.InNamespace(db.Namespace), selector); err != nil {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return nil, nil
		}
		return nil, err
	}
	return slices.DeleteFunc(list.Items, func(item unstructured.Unstructured) bool { return !metav1.IsControlledBy(&item, db) }), nil
}
