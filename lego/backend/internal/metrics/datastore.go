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

package metrics

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	k8sresource "k8s.io/apimachinery/pkg/api/resource"
)

// datastore.go is the managed-datastore (Database/KeyValue) sibling of the
// App-scoped Metrics verb (service.go): disk usage applies to both managed
// Postgres and Key Value instances (w1/m17, w1/m14 — both back onto a PVC);
// active-connections and replication-lag are Postgres-only (CNPG). metrics
// can't import internal/postgres or internal/keyvalue (features never import
// each other), so it resolves the Database/KeyValue CR by name through
// core.Base's AuthorizeDatabase/AuthorizeKeyValue (w6/m17) — the single
// authorize-and-fetch seam internal/postgres and internal/keyvalue's own verbs
// use, promoted onto the shared kernel (core.Base.AuthorizeApp's sibling) once
// a third caller needed it, rather than a second copy of the same logic.

// Datastore kinds a DatastoreMetricQuery can target.
const (
	DatastoreDatabase = "database"
	DatastoreKeyValue = "keyvalue"
	// DatastoreService reads a SERVICE's attached persistent disk (ADR082 D6),
	// not a managed datastore. It rides this verb rather than the App-metrics
	// verb because what it reads is a PVC — the same kubelet volume-stats
	// series, the same used/capacity pair, the same "there is no
	// metrics-server fallback" story. The App-metrics verb answers questions
	// about a workload (cpu, memory, instances) from a different source
	// entirely; a disk is not one of those questions. Only disk/disk_capacity
	// are valid here.
	DatastoreService = "service"
)

// Datastore metric ids (w3/m10) — bex extensions, no Render equivalent.
const (
	// MetricDisk/MetricDiskCapacity are the used/capacity bytes of a managed
	// datastore's backing PVC (Database or KeyValue). Capacity is a slow-moving
	// config-shaped value, reported the same way cpu_limit/memory_limit are.
	MetricDisk         = "disk"
	MetricDiskCapacity = "disk_capacity"
	// MetricDBConnections is a managed Postgres instance's live active-connection
	// count (CNPG's cnpg_backends_total, summed across states).
	MetricDBConnections = "db_connections"
	// MetricReplicationLag is a managed Postgres instance's replication lag in
	// seconds behind its primary (CNPG's cnpg_pg_replication_lag). Gated on
	// Database.status.highAvailabilityEnabled || len(Database.spec.readReplicas) > 0
	// — omitted (not a fake zero) for a lone primary with no standby or read
	// replicas, and constrained in PromQL to recovery pods
	// (cnpg_pg_replication_in_recovery == 1) so the primary pod's 0 is excluded.
	MetricReplicationLag = "replication_lag"
	// MetricKVMemory/MetricKVConnections are a managed Key Value (Valkey)
	// instance's used-memory bytes and connected-client count (w5/011, the
	// redis_exporter sidecar the operator attaches). KeyValue-only — the
	// datastore siblings of the App metrics MEMORY/instance_count, distinct ids
	// so they can't be requested on a Postgres resource.
	MetricKVMemory      = "kv_memory"
	MetricKVConnections = "kv_connections"
)

// Render's database-activity and disk graphs (w7/m430,
// docs/render-artifacts/metrics-page.md § Database activity and disk graphs).
// Each value is a per-bucket sum, so a series adds up to the window's total.
// The two-series graphs label each series `direction`: read or write, Render's
// own words for both the network and the disk. Render publishes none of these
// on its REST API, so their REST and MCP names are bex extensions.
const (
	// MetricNetworkActivity is a Postgres instance's bytes received (read)
	// and sent (write) on its pod network (cAdvisor).
	MetricNetworkActivity = "network_activity"
	// MetricTransactionVolume is a Postgres instance's committed plus rolled
	// back transactions in its tenant databases (CNPG's pg_stat_database).
	MetricTransactionVolume = "transaction_volume"
	// MetricLockDelayedQueries counts a Postgres instance's lock waits of one
	// second or longer that ended with the lock granted (log_lock_waits lines
	// in the log store).
	MetricLockDelayedQueries = "lock_delayed_queries"
	// MetricDiskActivity is the bytes read and written on a resource's data
	// volume; MetricDiskOperations is the read and write operations on it
	// (cAdvisor's per-container block I/O).
	MetricDiskActivity   = "disk_activity"
	MetricDiskOperations = "disk_operations"
)

// DiskUsageRequest is the backend-neutral disk-USED ask for a managed datastore's
// backing PVC(s). Capacity no longer routes here (w4/m91): disk_capacity reports
// the datastore's logical/billed size, computed from its spec, not the physical
// PVC — so this source serves only the used series (kubelet_volume_stats_used_bytes).
type DiskUsageRequest struct {
	Namespace  string
	Resource   string // Database or KeyValue name (the "resource" label)
	PVCPattern string // regex matching the resource's PVC name(s)
	Start, End time.Time
	Resolution time.Duration
}

// DiskUsageSource reads PVC used-bytes history (kubelet volume stats). nil =>
// disk reports core.ErrMetricsUnavailable — there is no metrics-server fallback
// for PVC stats (unlike cpu/memory). disk_capacity does NOT depend on this
// source (w4/m91): it is a config-shaped logical value like cpu_limit.
type DiskUsageSource func(ctx context.Context, req DiskUsageRequest) ([]MetricSeries, error)

// DBConnectionsRequest is the backend-neutral active-connections ask for one
// managed Postgres instance.
type DBConnectionsRequest struct {
	Namespace  string
	Cluster    string // the Database name: its primary CNPG cluster's, which names its replica clusters too
	Start, End time.Time
	Resolution time.Duration
}

// DBConnectionsSource reads a Postgres instance's active-connection history
// (CNPG's postgres_exporter, cnpg_backends_total). nil => db_connections
// reports core.ErrMetricsUnavailable.
type DBConnectionsSource func(ctx context.Context, req DBConnectionsRequest) ([]MetricSeries, error)

// ReplicationLagRequest is the backend-neutral replication-lag ask for one
// managed Postgres instance.
type ReplicationLagRequest struct {
	Namespace  string
	Cluster    string
	Start, End time.Time
	Resolution time.Duration
}

// ReplicationLagSource reads a Postgres instance's replication-lag history
// (CNPG's cnpg_pg_replication_lag). nil => replication_lag reports
// core.ErrMetricsUnavailable (only called when HighAvailabilityEnabled is true
// or at least one read replica is configured).
type ReplicationLagSource func(ctx context.Context, req ReplicationLagRequest) ([]MetricSeries, error)

// KeyValueStatsRequest is the backend-neutral memory/connections ask for one
// managed Key Value (Valkey) instance.
type KeyValueStatsRequest struct {
	Namespace  string
	Resource   string // the KeyValue name
	Dimension  string // "memory" | "connections"
	Start, End time.Time
	Resolution time.Duration
}

// KeyValueStatsSource reads a Valkey instance's used-memory / connected-clients
// history (the operator's redis_exporter sidecar, scraped by Prometheus's
// valkey-instances job). nil => kv_memory/kv_connections report
// core.ErrMetricsUnavailable.
type KeyValueStatsSource func(ctx context.Context, req KeyValueStatsRequest) ([]MetricSeries, error)

// DatastoreResourceRequest asks for one datastore's own container — never its
// sidecars — over cAdvisor (cpu, memory) or kube-state-metrics (cpu_limit,
// memory_limit), the series Render scopes to a Postgres or Key Value resource
// (w1/m180). Pods are the datastore's numbered instances (<resource>-<n>).
type DatastoreResourceRequest struct {
	Kind       string // DatastoreDatabase | DatastoreKeyValue
	Namespace  string
	Resource   string
	Container  string
	Metric     string // cpu | memory | cpu_limit | memory_limit
	Start, End time.Time
	Resolution time.Duration
	// CPUAggregation is MetricQuery.CPUAggregation, set only for cpu.
	CPUAggregation string
}

// DatastoreResourceSource returns per-instance resource series for a datastore
// in the App metrics' units (cores, bytes).
type DatastoreResourceSource func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error)

// The datastore's own container in each instance pod: CNPG names Postgres's
// "postgres"; the operator's Valkey StatefulSet names it "valkey" beside its
// "metrics" exporter sidecar.
const (
	postgresContainer = "postgres"
	keyValueContainer = "valkey"
)

// DatastoreMetricQuery is the resolved request for the DatastoreMetrics verb —
// the Database/KeyValue-scoped sibling of MetricQuery.
type DatastoreMetricQuery struct {
	Kind       string // DatastoreDatabase | DatastoreKeyValue | DatastoreService
	Resource   string // Database, KeyValue, or service name
	Metric     string
	Start, End time.Time
	Resolution time.Duration
	// CPUAggregation is Render's cpu interval aggregation (MetricQuery.
	// CPUAggregation) on Render's own App-metric paths for a datastore id.
	CPUAggregation string
	// Percentage reports cpu/memory (including Key Value's kv_memory) as 0..100
	// of each instance's own trustworthy limit from DatastoreResource over the
	// same window (w34/m589).
	Percentage bool
}

// datastoreLimitMetric returns the DatastoreResource limit metric paired with a
// percentage-eligible datastore usage metric.
func datastoreLimitMetric(metric string) (string, bool) {
	switch metric {
	case MetricCPU:
		return MetricCPULimit, true
	case MetricMemory, MetricKVMemory:
		return MetricMemoryLimit, true
	default:
		return "", false
	}
}

func isDatastoreMetric(metric string) bool {
	switch metric {
	case MetricDiskCapacity, MetricDisk, MetricDBConnections, MetricReplicationLag,
		MetricKVMemory, MetricKVConnections,
		MetricNetworkActivity, MetricTransactionVolume, MetricDiskActivity, MetricDiskOperations,
		MetricLockDelayedQueries,
		MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit,
		MetricBandwidth:
		return true
	default:
		return false
	}
}

func (q DatastoreMetricQuery) normalized(now time.Time) DatastoreMetricQuery {
	if q.End.IsZero() {
		q.End = now
	}
	if q.Start.IsZero() {
		q.Start = q.End.Add(-defaultMetricSpan)
	}
	if q.Resolution <= 0 {
		q.Resolution = defaultResolution
	}
	return q
}

// pvcPattern anchors a regex matching every PVC ordinal a resource's workload
// can own: CNPG names a Database's PVCs "<name>-<n>" (per-instance, HA-ready);
// the KeyValue StatefulSet's volumeClaimTemplate is named "data", so its PVCs
// are "data-<name>-<n>" (single instance today, per lego/types/tiers).
//
// A service's disk is the odd one out and has no ordinal: a service has at most
// one disk and cannot scale past one instance while it holds one (ADR082 D2),
// so the claim is a single name. That name is DERIVED, not spelled here —
// appv1alpha1.DiskPVCName is the same function the operator creates the claim
// with, so a long app name's truncated-plus-digest claim is matched rather than
// silently missed. QuoteMeta still applies: the result is going into a regex.
// ServiceDiskPVCPattern matches a service's disk volume by its App name.
func ServiceDiskPVCPattern(appName string) string { return pvcPattern(DatastoreService, appName) }

func pvcPattern(kind, resource string) string {
	name := regexp.QuoteMeta(resource)
	switch kind {
	case DatastoreKeyValue:
		return `^data-` + name + `-\d+$`
	case DatastoreService:
		return `^` + regexp.QuoteMeta(appv1alpha1.DiskPVCName(resource)) + `$`
	default:
		return `^` + appv1alpha1.DatabaseClustersPattern(resource) + `-\d+$`
	}
}

// instancePods is a regexp for a datastore's numbered instance Pods,
// "<cluster>-<n>": those of every CNPG cluster of a Postgres, its primary's
// and each read replica's own (w6/m467), or a Key Value's StatefulSet's.
func instancePods(kind, resource string) string {
	if kind == DatastoreDatabase {
		return appv1alpha1.DatabaseClustersPattern(resource) + `-[0-9]+`
	}
	return egressquery.RegexEscape(resource) + `-[0-9]+`
}

// bytesPerGiB converts a logical StorageGB — which the operator provisions as a
// binary "<n>Gi" volume (database_controller.go / keyvalue_controller.go) — into
// bytes, so the reported capacity matches the volume the plan actually sizes.
const bytesPerGiB = BytesPerGiB

// BytesPerGiB converts a logical size in GB, provisioned as "<n>Gi", to bytes.
const BytesPerGiB = 1 << 30

// logicalDiskCapacitySeries builds the config-shaped disk_capacity series from a
// datastore's logical (billed/autoscaled) storage size — the value the user is
// billed for and that Details "Storage" + the autoscaling section show, NOT the
// physical PVC floor (kubelet_volume_stats_capacity_bytes, a fixed 10 GiB on
// Hetzner regardless of the logical size). Reported the same single-current-point
// way cpu_limit/memory_limit are (service.go), so it needs no Prometheus source.
// storageGB <= 0 (a datastore whose plan/spec/status resolve to no size) yields
// an empty series rather than a fake zero, matching resourceLimitMetric.
func logicalDiskCapacitySeries(resource string, storageGB int32, now time.Time) []MetricSeries {
	if storageGB <= 0 {
		return nil
	}
	return []MetricSeries{{
		Labels: map[string]string{"resource": resource},
		Unit:   unitBytes,
		Points: []MetricPoint{{Timestamp: now.UTC().Format(time.RFC3339), Value: float64(storageGB) * bytesPerGiB}},
	}}
}

// logicalMemoryLimitSeries builds the config-shaped memory_limit series for an
// in-memory Key Value (w5/m855): its plan RAM (25 MiB, the --maxmemory budget
// Valkey enforces), not the 64 MiB container limit kube-state-metrics reports.
// Labels carry the StatefulSet pod name (<resource>-0) so projectInstanceLabels
// and instance selection behave identically to a container-sourced series.
func logicalMemoryLimitSeries(resource string, memoryBytes int64, now time.Time) []MetricSeries {
	if memoryBytes <= 0 {
		return nil
	}
	return []MetricSeries{{
		Labels: map[string]string{LabelResource: resource, "instance": resource + "-0"},
		Unit:   unitBytes,
		Points: []MetricPoint{{Timestamp: now.UTC().Format(time.RFC3339), Value: float64(memoryBytes)}},
	}}
}

// keyValuePlanMemoryBytes and keyValueContainerToPlanMemory are built once from
// tiers.Valkey so DatastoreMetrics never parses quantities per request.
// keyValueContainerToPlanMemory maps any Valkey tier's intentionally oversized
// container memory (Free's 64Mi) back to its logical plan RAM (25Mi), so a
// paid store upgraded from an in-memory Free plan within the query window
// reports accurate pre-upgrade limits and percentages.
var (
	keyValuePlanMemoryBytes       map[string]int64
	keyValueContainerToPlanMemory map[float64]float64
)

func init() {
	keyValuePlanMemoryBytes = make(map[string]int64, len(tiers.Valkey.IDs()))
	keyValueContainerToPlanMemory = make(map[float64]float64)
	for _, id := range tiers.Valkey.IDs() {
		t := tiers.Valkey.Resolve(id)
		pq := k8sresource.MustParse(t.Memory)
		keyValuePlanMemoryBytes[t.ID] = pq.Value()
		if t.ContainerMemory == "" || t.ContainerMemory == t.Memory {
			continue
		}
		cq := k8sresource.MustParse(t.ContainerMemory)
		keyValueContainerToPlanMemory[float64(cq.Value())] = float64(pq.Value())
	}
}

func (s *Service) readDatastoreResource(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
	if s.DatastoreResource == nil {
		return nil, core.ErrMetricsUnavailable
	}
	series, err := s.DatastoreResource(ctx, req)
	if err != nil {
		return nil, err
	}
	if req.Kind == DatastoreKeyValue && req.Metric == MetricMemoryLimit {
		normalizeKeyValueMemoryLimits(series)
	}
	return series, nil
}

func normalizeKeyValueMemoryLimits(series []MetricSeries) {
	if len(keyValueContainerToPlanMemory) == 0 {
		return
	}
	for i := range series {
		pts := series[i].Points
		var copied bool
		for j, p := range pts {
			planBytes, ok := keyValueContainerToPlanMemory[p.Value]
			if !ok {
				continue
			}
			if !copied {
				pts = append([]MetricPoint(nil), pts...)
				series[i].Points = pts
				copied = true
			}
			pts[j].Value = planBytes
		}
	}
}

// AuditVerbDatastoreMetrics is the verb datastore reads record. It is spelled
// exactly as callerVerb derives it from the exported DatastoreMetrics verb:
// the App-metric helper below reaches its authorization through handler
// closures (REST/GraphQL/MCP), where callerVerb would record the closure's
// name, so it names this verb through the ...As entry points instead (w21/093).
const AuditVerbDatastoreMetrics = "metrics.DatastoreMetrics"

// authorizeDatastoreResource authorizes the datastore (or service-disk)
// resource without reading any metric series, so datastoreAppMetric can judge
// authorization before filter validation like metricsInWindow judges the App
// before judging its filters.
func (s *Service) authorizeDatastoreResource(ctx context.Context, kind, resource string) error {
	_, _, err := s.authorizeDatastoreResourceRegion(ctx, kind, resource)
	return err
}

// authorizeDatastoreResourceRegion mirrors DatastoreMetrics' authorization
// switch (including the service branch answering against the App with no
// deleting check, and the unknown-kind bare-authorize fallback) and returns
// the resource's Render region plus regional=false for regionless apps
// (global static sites, image-backed Build Sources). It names
// AuditVerbDatastoreMetrics through the ...As entry points so the recorded
// verb matches DatastoreMetrics.
func (s *Service) authorizeDatastoreResourceRegion(ctx context.Context, kind, resource string) (string, bool, error) {
	switch kind {
	case DatastoreDatabase:
		db, err := s.AuthorizeDatabaseAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
		if err != nil {
			return "", false, err
		}
		if err := core.NotFoundIfDeleting(db); err != nil {
			return "", false, err
		}
		return resourcemeta.ResourceRegion(db), true, nil
	case DatastoreKeyValue:
		kv, err := s.AuthorizeKeyValueAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
		if err != nil {
			return "", false, err
		}
		if err := core.NotFoundIfDeleting(kv); err != nil {
			return "", false, err
		}
		return resourcemeta.ResourceRegion(kv), true, nil
	case DatastoreService:
		app, err := s.AuthorizeAppAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
		if err != nil {
			return "", false, err
		}
		if core.IsRegionlessApp(app) {
			return "", false, nil
		}
		return resourcemeta.ResourceRegion(app), true, nil
	default:
		return "", false, s.AuthorizeAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity)
	}
}

// DatastoreMetrics is the disk/db_connections/replication_lag/kv/cpu/memory
// read, plus Render's database-activity and disk graphs (w7/m430) and a
// Postgres's or Key Value's outbound bandwidth (w6/m868) — the
// Database/KeyValue-scoped sibling of Metrics. It fails with core.ErrNotFound
// for an unknown resource, core.ErrForbidden for a metric the resource kind
// doesn't support (e.g. db_connections on a KeyValue), and returns
// Render-shaped series.
func (s *Service) DatastoreMetrics(ctx context.Context, q DatastoreMetricQuery) ([]MetricSeries, error) {
	// Same order as Metrics: window first, then authorization.
	if err := s.checkWindow(q.Start, q.End); err != nil {
		return nil, err
	}
	return s.datastoreMetricsInWindow(ctx, q)
}

// datastoreMetricsInWindow is DatastoreMetrics past the BEX_MAX_QUERY_HOURS
// check, as metricsInWindow is Metrics'. Its authorization names
// AuditVerbDatastoreMetrics, whichever path reached it.
func (s *Service) datastoreMetricsInWindow(ctx context.Context, q DatastoreMetricQuery) ([]MetricSeries, error) {
	var hasReplication bool
	// Prometheus series are namespace-labeled, so every request below must carry
	// the datastore's OWN namespace (ADR043 D8). Querying the shared one for a
	// migrated datastore returns an empty series rather than an error — the same
	// silent-empty failure the App-side metrics path already had to fix.
	var namespace string
	// The same silent-empty class applies to the RESOURCE half of the matchers
	// (w5/m71): the caller's raw input only AUTHORIZES the read — every matcher
	// below is built from the resolved CR's metadata.name, so the identity the
	// query authorizes is the identity it measures. `var` (not := q.Resource)
	// keeps that structural: a branch that forgets the assignment measures "".
	var resource string
	// resourceID is the canonical public identifier stamped onto every returned
	// series' `resource` label and used to derive public `instance` IDs
	// (db.Name / kv.Name for datastores, appResourceID for a service's disk).
	var resourceID string
	// logicalDiskGB is the datastore's billed/provisioned disk size (GB), resolved
	// from the CR the same way Details "Storage" is, so disk_capacity matches it
	// instead of the physical PVC floor. Set per kind alongside namespace/resource.
	var logicalDiskGB int32
	// kvInMemory is true for an in-memory Key Value (Free since w4/m726): it
	// has no PVC (disk reads answer empty without querying Prometheus) and its
	// memory limit is its 25 MiB plan RAM, not the 64 MiB container (w5/m855).
	var kvInMemory bool
	var kvInMemoryLimitBytes int64
	// container is the datastore's own container, for its resource series.
	var container string
	// workspaceID is the resource's own workspace, whose plan floors the read
	// (w7/m427).
	var workspaceID string
	// notBefore drops a same-named earlier service's pods from its disk I/O,
	// as it does from the service's CPU and memory (w8/m124).
	var notBefore time.Time
	switch q.Kind {
	case DatastoreDatabase:
		db, err := s.AuthorizeDatabaseAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, q.Resource)
		if err != nil {
			return nil, err
		}
		if err := core.NotFoundIfDeleting(db); err != nil {
			return nil, err
		}
		namespace = db.Namespace
		resource = db.Name
		resourceID = db.Name
		workspaceID = db.Labels[core.LabelTenant]
		container = postgresContainer
		hasReplication = db.Status.HighAvailabilityEnabled || len(db.Spec.ReadReplicas) > 0
		logicalDiskGB = tiers.Postgres.EffectiveStorageGB(db.Spec.Plan, db.Spec.StorageGB, db.Status.AllocatedStorageGB)
		if q.Metric == MetricKVMemory || q.Metric == MetricKVConnections {
			return nil, fmt.Errorf("%w: metric %q is key-value-only, not valid for a database resource", core.ErrBadRequest, q.Metric)
		}
	case DatastoreKeyValue:
		kv, err := s.AuthorizeKeyValueAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, q.Resource)
		if err != nil {
			return nil, err
		}
		if err := core.NotFoundIfDeleting(kv); err != nil {
			return nil, err
		}
		namespace = kv.Namespace
		resource = kv.Name
		resourceID = kv.Name
		workspaceID = kv.Labels[core.LabelTenant]
		container = keyValueContainer
		logicalDiskGB = tiers.Valkey.EffectiveStorageGB(kv.Spec.Plan, kv.Spec.StorageGB, kv.Status.AllocatedStorageGB)
		if logicalDiskGB == 0 {
			kvInMemory = true
			kvInMemoryLimitBytes = keyValuePlanMemoryBytes[tiers.Valkey.Resolve(kv.Spec.Plan).ID]
		}
		// A Key Value's memory is its dataset's used memory (redis_exporter),
		// the series its Memory chart has always shown (w8/061).
		if q.Metric == MetricMemory {
			q.Metric = MetricKVMemory
		}
		// Render's Key Value Metrics page has Disk Activity and none of the
		// database-activity graphs.
		switch q.Metric {
		case MetricDBConnections, MetricReplicationLag, MetricNetworkActivity, MetricTransactionVolume, MetricLockDelayedQueries:
			return nil, fmt.Errorf("%w: metric %q is Postgres-only, not valid for a key-value resource", core.ErrBadRequest, q.Metric)
		case MetricDiskOperations:
			return nil, fmt.Errorf("%w: metric %q is not valid for a key-value resource; its disk graph is disk_activity", core.ErrBadRequest, q.Metric)
		}
	case DatastoreService:
		// A service disk is read against the SERVICE — the App CR is the
		// resource that owns the claim, so can_view_activity on the app is the
		// whole authorization story (there is no separate disk object in the
		// cluster to gate on).
		app, err := s.AuthorizeAppAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, q.Resource)
		if err != nil {
			return nil, err
		}
		namespace = app.Namespace
		resource = app.Name
		resourceID = appResourceID(app, q.Resource)
		workspaceID = app.Labels[core.LabelTenant]
		notBefore = core.AppNotBefore(app)
		// Every other datastore metric describes a datastore process. A
		// service has none — its cpu/memory/instances live on the App-metrics
		// verb — so anything but its disk's series is a caller error, named
		// rather than silently answered with an empty series.
		switch q.Metric {
		case MetricDisk, MetricDiskCapacity, MetricDiskActivity, MetricDiskOperations:
		default:
			return nil, fmt.Errorf("%w: metric %q is not valid for a service resource; only disk, disk_capacity, disk_activity and disk_operations are", core.ErrBadRequest, q.Metric)
		}
		// A service without a disk has no claim to measure. Report absence as
		// an empty series, not an error: the Disk tab asks for the graph
		// before it knows whether one exists, and a 4xx there would render as
		// a failure rather than "no disk yet".
		if app.Spec.Disk == nil {
			return nil, nil
		}
		// A service disk shares the datastore split: its logical/billed size is
		// spec.disk.sizeGB — the size the user asked for, grow-only by the CRD's
		// own rule and never grown by the platform — while its PVC sits on the
		// fixed Hetzner floor. Report the requested size, matching the Disk tab
		// and the meter (w8/215). status.disk.allocatedSizeGB is deliberately not
		// consulted: an operator before w8/215 folded the physical 10 GB volume
		// into it, so a 1 GB disk created then would read 10 GB.
		logicalDiskGB = app.Spec.Disk.SizeGB
	default:
		// An unknown kind names no resource to authorize against (there is no
		// AuthorizeDatabase/AuthorizeKeyValue call to make) — fall back to a
		// bare Authorize against the caller's own workspace so a malformed
		// request still 403s before revealing the kind was invalid.
		if err := s.AuthorizeAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: unknown datastore kind %q", core.ErrBadRequest, q.Kind)
	}

	q = q.normalized(s.Now())
	if q.Metric == MetricBandwidth {
		if err := checkBandwidthGranularity(q.Start, q.End, q.Resolution); err != nil {
			return nil, err
		}
	}
	if err := checkPointBudget(q.Start, q.End, q.Resolution); err != nil {
		return nil, err
	}
	// The workspace plan's window floors the read, as it does Metrics (w7/m427).
	start, kept, err := s.withinRetention(ctx, workspaceID, q.Start, q.End, q.Resolution)
	if err != nil || !kept {
		return nil, err
	}
	q.Start = start

	if !isDatastoreMetric(q.Metric) {
		return nil, fmt.Errorf("%w: metric %q is not served for %s %s", core.ErrBadRequest, q.Metric, datastoreNoun(q.Kind), q.Resource)
	}
	limitMetric, canPercentage := datastoreLimitMetric(q.Metric)
	if q.Percentage && !canPercentage {
		return nil, fmt.Errorf("%w: percentage applies only to cpu and memory metrics", core.ErrBadRequest)
	}
	var series []MetricSeries
	switch q.Metric {
	case MetricDiskCapacity:
		// Logical/billed capacity — the size the plan provisions and the user is
		// billed for, NOT kubelet_volume_stats_capacity_bytes (the physical PVC,
		// a fixed Hetzner floor that made an 81%-full 1 GB database read 8% full).
		// Config-shaped, so it needs no Prometheus source; the ops-side
		// PersistentVolumeFillingUp alert keeps evaluating the physical series.
		return logicalDiskCapacitySeries(resourceID, logicalDiskGB, s.Now()), nil
	case MetricDisk:
		// An in-memory Key Value has no PVC; answer empty without querying
		// Prometheus, matching a diskless service (w5/m855).
		if kvInMemory {
			return nil, nil
		}
		// Disk USED stays kubelet-backed — it was always accurate; only the
		// capacity denominator was wrong.
		if s.DiskUsage == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err = s.DiskUsage(ctx, DiskUsageRequest{
			Namespace:  namespace,
			Resource:   resource,
			PVCPattern: pvcPattern(q.Kind, resource),
			Start:      q.Start,
			End:        q.End,
			Resolution: q.Resolution,
		})
	case MetricDBConnections:
		if s.DBConnections == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err = s.DBConnections(ctx, DBConnectionsRequest{
			Namespace: namespace, Cluster: resource, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricReplicationLag:
		// Gated on HA or configured read replicas (w34/011): a lone non-HA
		// primary has no standby or read replica, so return empty (nil) rather
		// than querying Prometheus. When HA or read replicas exist, the source
		// filters to cnpg_pg_replication_in_recovery == 1 so the primary pod's
		// own 0 is never emitted alongside standby/replica lag.
		if !hasReplication {
			return nil, nil
		}
		if s.ReplicationLag == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err = s.ReplicationLag(ctx, ReplicationLagRequest{
			Namespace: namespace, Cluster: resource, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricKVMemory, MetricKVConnections:
		if s.KeyValueStats == nil {
			return nil, core.ErrMetricsUnavailable
		}
		if q.Percentage && !kvInMemory && s.DatastoreResource == nil {
			return nil, core.ErrMetricsUnavailable
		}
		dimension := "memory"
		if q.Metric == MetricKVConnections {
			dimension = "connections"
		}
		series, err = s.KeyValueStats(ctx, KeyValueStatsRequest{
			Namespace: namespace, Resource: resource, Dimension: dimension,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricNetworkActivity, MetricTransactionVolume, MetricDiskActivity, MetricDiskOperations:
		if kvInMemory && q.Metric == MetricDiskActivity {
			return nil, nil
		}
		if s.DatastoreActivity == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err = s.DatastoreActivity(ctx, DatastoreActivityRequest{
			Kind: q.Kind, Namespace: namespace, Resource: resource, NotBefore: notBefore, Metric: q.Metric,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricBandwidth:
		// The egress its public proxy served, read from the counter billing
		// meters (egressquery.Datastore), on the request source's bandwidth
		// read, so the chart and the bill agree (w6/m868).
		if s.RequestMetrics == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err = s.RequestMetrics(ctx, RequestMetricsRequest{
			Namespace: namespace, App: resource, AppID: resourceID, DatastoreKind: egressKindOf(q.Kind),
			Metric: MetricBandwidth, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
		for i := range series {
			series[i].Unit = unitBytes
		}
	case MetricLockDelayedQueries:
		// Counted from log lines, so it needs the log store as a host or path
		// filter does (w5/m58), and says so rather than reading as zero.
		if s.LockWaits == nil {
			return nil, core.ErrLogStoreUnavailable
		}
		series, err = s.LockWaits(ctx, LockWaitsRequest{
			Namespace: namespace, Database: resource, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit:
		if kvInMemory && q.Metric == MetricMemoryLimit {
			series = logicalMemoryLimitSeries(resource, kvInMemoryLimitBytes, s.Now())
		} else {
			series, err = s.readDatastoreResource(ctx, DatastoreResourceRequest{
				Kind: q.Kind, Namespace: namespace, Resource: resource, Container: container, Metric: q.Metric,
				Start: q.Start, End: q.End, Resolution: q.Resolution,
				CPUAggregation: cpuAggregationFor(q.Metric, q.CPUAggregation),
			})
		}
	}
	if err != nil {
		return nil, err
	}
	if q.Percentage && len(series) > 0 {
		var limitLookup func(pod, ts string) (float64, bool)
		if kvInMemory && limitMetric == MetricMemoryLimit {
			limit := float64(kvInMemoryLimitBytes)
			limitLookup = func(_, _ string) (float64, bool) { return limit, limit > 0 }
		} else {
			limits, limitErr := s.readDatastoreResource(ctx, DatastoreResourceRequest{
				Kind: q.Kind, Namespace: namespace, Resource: resource, Container: container, Metric: limitMetric,
				Start: q.Start, End: q.End, Resolution: q.Resolution,
			})
			if limitErr != nil {
				return nil, limitErr
			}
			limitLookup = steppedLimitLookup(limits)
		}
		// Normalize while labels still carry the raw pod name (the limit
		// timelines' key); projection to public instance ids happens after.
		series = normalizeUsageToPercentage(series, limitLookup)
	}
	setLabelOnEach(series, LabelResource, resourceID)
	projectInstanceLabels(resourceID, series)
	return series, nil
}

// egressKindOf is the egress meter's resource kind for a datastore kind
// (egressquery.Datastore's, and usage rows').
func egressKindOf(kind string) string {
	if kind == DatastoreKeyValue {
		return store.ResourceKindKeyValue
	}
	return store.ResourceKindPostgres
}

func datastoreNoun(kind string) string {
	if kind == DatastoreKeyValue {
		return "Key Value"
	}
	return "Postgres"
}
