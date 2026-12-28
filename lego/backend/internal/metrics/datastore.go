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
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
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
	// MetricReplicationLag is each read replica's replication lag in seconds
	// behind its primary (CNPG's cnpg_pg_replication_lag), one series per
	// replica labelled LabelReplica with its key. Render charts read replicas
	// only: a Postgres without one answers no series (not a fake zero), and
	// the HA standby never has one (w6/m871).
	MetricReplicationLag = "replication_lag"

	// MetricReplicationApplyLag estimates apply acknowledgement delay after
	// the replica flushes WAL, from the primary's replication telemetry.
	MetricReplicationApplyLag = "replication_apply_lag"
	// MetricKVMemory/MetricKVConnections are a managed Key Value (Valkey)
	// instance's used-memory bytes and connected-client count (w5/011, the
	// redis_exporter sidecar the operator attaches). KeyValue-only — the
	// datastore siblings of the App metrics MEMORY/instance_count, distinct ids
	// so they can't be requested on a Postgres resource.
	MetricKVMemory      = "kv_memory"
	MetricKVConnections = "kv_connections"
	// MetricMemoryRSS and MetricMemoryCache split a datastore container's
	// memory as Render's Postgres and Key Value Memory charts do, beside the
	// working set (memory): its resident set size (Render's MEMORY_RSS) and
	// its page cache (MEMORY_CACHE), from cAdvisor (w6/m871).
	MetricMemoryRSS   = "memory_rss"
	MetricMemoryCache = "memory_cache"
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
	// in the log store). MetricLockDelayedSeconds adds up how long those same
	// waits lasted, in seconds: Render's Lock-Delayed Queries stacks the two,
	// "Queries delayed" and "Total time delayed (s)" (w2/104).
	MetricLockDelayedQueries = "lock_delayed_queries"
	MetricLockDelayedSeconds = "lock_delayed_seconds"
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
	Cluster    string // one CNPG cluster of a Postgres: its own or one read replica's (postgresTarget)
	Start, End time.Time
	Resolution time.Duration
}

// DBConnectionsSource reads a Postgres instance's active-connection history
// (CNPG's postgres_exporter, cnpg_backends_total). nil => db_connections
// reports core.ErrMetricsUnavailable.
type DBConnectionsSource func(ctx context.Context, req DBConnectionsRequest) ([]MetricSeries, error)

// ReplicationLagRequest is the backend-neutral replication-lag ask for a
// managed Postgres's read replicas.
type ReplicationLagRequest struct {
	Namespace string
	// Clusters are the read replicas' CNPG clusters to read: every replica's
	// on a Postgres's read, the one replica's on a replica's (w6/m871).
	Clusters []string
	// Primary identifies the sender for apply lag; replay lag reads the replicas.
	Primary    string
	Start, End time.Time
	Resolution time.Duration
}

// ReplicationLagSource reads the read replicas' replication-lag history
// (CNPG's cnpg_pg_replication_lag). nil => replication_lag reports
// core.ErrMetricsUnavailable (only called when the Postgres has at least one
// read replica).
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
	Metric     string // cpu | memory | cpu_limit | memory_limit | instance_count
	Start, End time.Time
	Resolution time.Duration
}

// DatastoreResourceSource returns per-instance resource series for a datastore
// in the App metrics' units (cores, bytes), and for instance_count the one
// series of how many of its instances run, 0 while none does.
type DatastoreResourceSource func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error)

// LabelReplica names the read replica a replication_lag series is the lag of
// (w6/m871) by its key, its id's suffix (core.ReadReplicaID): Render labels
// each lag line by its replica.
const LabelReplica = "replica"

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
	// AggregationMethod is REST's aggregationMethod on one of Render's
	// datastore paths, as sent (MetricQuery.AggregationMethod), which only
	// the REST adapter reads (restAggregation).
	AggregationMethod string
	// Percentage reports cpu/memory (including Key Value's kv_memory and the
	// memory_rss/memory_cache split, w6/m871) as 0..100 of each instance's own
	// trustworthy limit from DatastoreResource over the same window
	// (w34/m589).
	Percentage bool
	// restAnswer marks a read whose answer is Render's REST one
	// (MetricQuery.restAnswer). It answers a one-instance Postgres's series by
	// its resource (byResource), where GraphQL keeps each Pod's INSTANCE,
	// which names the dashboard's lines, and bex's own REST paths and
	// get_datastore_metrics agree with it (w6/389). It alone reads a
	// datastore's instance count (w6/455).
	restAnswer bool
}

// datastoreLimitMetric returns the DatastoreResource limit metric paired with a
// percentage-eligible datastore usage metric.
func datastoreLimitMetric(metric string) (string, bool) {
	switch metric {
	case MetricCPU:
		return MetricCPULimit, true
	case MetricMemory, MetricKVMemory, MetricMemoryRSS, MetricMemoryCache:
		return MetricMemoryLimit, true
	default:
		return "", false
	}
}

// errUnknownDatastoreKind refuses a `kind` that names no datastore by the
// kinds it accepts, never the one sent (w22/m1214).
var errUnknownDatastoreKind = fmt.Errorf("%w: kind must be one of %s|%s|%s", core.ErrBadRequest, DatastoreDatabase, DatastoreKeyValue, DatastoreService)

// metricNamed is how a refusal names a read's metric: by its id when it is
// one bex reads, and not at all otherwise, as an unknown value may be a secret
// pasted into the wrong field (w22/m1214).
func metricNamed(metric string) string {
	if isDatastoreMetric(metric) || isAppMetric(metric) {
		return fmt.Sprintf("metric %q", metric)
	}
	return "this metric"
}

// datastoreMetricIDs are the metrics DatastoreMetrics reads, for one kind or
// another (datastoreKindMetric), in the order get_datastore_metrics lists them.
var datastoreMetricIDs = []string{
	MetricDisk, MetricDiskCapacity,
	MetricDBConnections, MetricReplicationLag, MetricReplicationApplyLag,
	MetricDatabaseSize, MetricDatabaseIndexesSize,
	MetricDatabaseTransactionExhaustion, MetricDatabaseTransactionExhaustionLimit,
	MetricDatabaseReplicationSlotActive, MetricDatabaseReplicationSlotLag, MetricDatabaseReplicationSlotRetainedWAL,
	MetricDatabaseLoad,
	MetricKVMemory, MetricKVConnections,
	MetricCPU, MetricMemory, MetricMemoryRSS, MetricMemoryCache, MetricCPULimit, MetricMemoryLimit,
	MetricNetworkActivity, MetricTransactionVolume, MetricLockDelayedQueries, MetricLockDelayedSeconds,
	MetricDiskActivity, MetricDiskOperations,
	MetricBandwidth,
}

func isDatastoreMetric(metric string) bool {
	return slices.Contains(datastoreMetricIDs, metric)
}

func isPostgresOnlyMetric(metric string) bool {
	switch metric {
	case MetricDBConnections, MetricReplicationLag, MetricReplicationApplyLag, MetricNetworkActivity, MetricTransactionVolume, MetricLockDelayedQueries, MetricLockDelayedSeconds:
		return true
	default:
		return isPostgresGaugeMetric(metric)
	}
}

// normalized is MetricQuery.normalized for a datastore read.
func (q DatastoreMetricQuery) normalized(now time.Time) DatastoreMetricQuery {
	q.Start, q.End = defaultWindow(now, q.Start, q.End)
	return q
}

// pvcPattern anchors a regex matching every PVC ordinal a resource's workload
// can own: CNPG names a cluster's PVCs "<cluster>-<n>" (per-instance, HA-ready),
// so a Postgres's resource here is one CNPG cluster, its own or one read
// replica's (postgresTarget); the KeyValue StatefulSet's volumeClaimTemplate is
// named "data", so its PVCs are "data-<name>-<n>" (single instance today, per
// lego/types/tiers).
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
		return `^` + name + `-\d+$`
	}
}

// instancePods is a regexp for a datastore's numbered instance Pods,
// "<name>-<n>": one CNPG cluster's (a Postgres's own primary and HA standby, or
// one read replica's, w6/m871) or a Key Value's StatefulSet's.
func instancePods(name string) string {
	return egressquery.RegexEscape(name) + `-[0-9]+`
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
// postgresContainerToPlanMemory does the same for a Postgres: a 256 MB plan's
// container runs 512Mi so it holds the plan's 100 connections beside bex's
// own overhead (w6/m1156), and its memory_limit reads the plan's 256 MiB, as
// Render's API reads 268,435,460 bytes for a basic_256mb.
var (
	keyValuePlanMemoryBytes       map[string]int64
	keyValueContainerToPlanMemory map[float64]float64
	postgresContainerToPlanMemory map[float64]float64
)

func init() {
	keyValuePlanMemoryBytes = make(map[string]int64, len(tiers.Valkey.IDs()))
	keyValueContainerToPlanMemory = make(map[float64]float64)
	for _, id := range tiers.Valkey.IDs() {
		t := tiers.Valkey.Resolve(id)
		pq := k8sresource.MustParse(t.Memory)
		keyValuePlanMemoryBytes[t.ID] = pq.Value()
		addContainerToPlanMemory(keyValueContainerToPlanMemory, t.ServerMemory(), t.Memory)
	}
	postgresContainerToPlanMemory = make(map[float64]float64)
	for _, id := range tiers.Postgres.IDs() {
		t := tiers.Postgres.Resolve(id)
		addContainerToPlanMemory(postgresContainerToPlanMemory, t.ServerMemory(), t.Memory)
	}
}

// addContainerToPlanMemory records a plan whose container is larger than its
// RAM, in bytes, the unit kube-state-metrics reports a limit in.
func addContainerToPlanMemory(m map[float64]float64, container, plan string) {
	if container == plan {
		return
	}
	cq, pq := k8sresource.MustParse(container), k8sresource.MustParse(plan)
	m[float64(cq.Value())] = float64(pq.Value())
}

func (s *Service) readDatastoreResource(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
	if s.DatastoreResource == nil {
		return nil, core.ErrMetricsUnavailable
	}
	series, err := s.DatastoreResource(ctx, req)
	if err != nil {
		return nil, err
	}
	if req.Metric == MetricMemoryLimit {
		switch req.Kind {
		case DatastoreKeyValue:
			normalizeMemoryLimits(series, keyValueContainerToPlanMemory)
		case DatastoreDatabase:
			normalizeMemoryLimits(series, postgresContainerToPlanMemory)
		}
	}
	return series, nil
}

// normalizeMemoryLimits rewrites each container-limit sample containerToPlan
// knows to its plan's RAM. Usage series are never rewritten: they stay the
// container's own reading.
func normalizeMemoryLimits(series []MetricSeries, containerToPlan map[float64]float64) {
	if len(containerToPlan) == 0 {
		return
	}
	for i := range series {
		pts := series[i].Points
		var copied bool
		for j, p := range pts {
			planBytes, ok := containerToPlan[p.Value]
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
	_, _, err := s.authorizeDatastoreResourceID(ctx, kind, resource)
	return err
}

// authorizeDatastoreResourceID mirrors DatastoreMetrics' authorization
// switch (including the service branch answering against the App with no
// deleting check, and the unknown-kind bare-authorize fallback) and answers
// the id resource resolves to (a service's own, whichever form of its name
// resource is) and the workspace that holds it. It names
// AuditVerbDatastoreMetrics through the ...As entry points so the recorded
// verb matches DatastoreMetrics.
func (s *Service) authorizeDatastoreResourceID(ctx context.Context, kind, resource string) (id, workspace string, err error) {
	switch kind {
	case DatastoreDatabase:
		db, err := s.AuthorizeDatabaseAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, postgresName(resource))
		if err != nil {
			return "", "", err
		}
		if _, err := postgresTargetOf(db, resource); err != nil {
			return "", "", err
		}
		return resource, db.Labels[core.LabelTenant], nil
	case DatastoreKeyValue:
		kv, err := s.AuthorizeKeyValueAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
		if err != nil {
			return "", "", err
		}
		if err := core.NotFoundIfDeleting(kv); err != nil {
			return "", "", err
		}
		return resource, kv.Labels[core.LabelTenant], nil
	case DatastoreService:
		app, err := s.AuthorizeAppAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
		if err != nil {
			return "", "", err
		}
		return core.AppPublicID(app), app.Labels[core.LabelTenant], nil
	default:
		if err := s.AuthorizeAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity); err != nil {
			return "", "", err
		}
		return resource, "", nil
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
	return s.datastoreMetrics(ctx, q, true)
}

// datastoreMetricsInWindow is DatastoreMetrics past the requested window's
// check and cap, as metricsInWindow is Metrics'. Its authorization names
// AuditVerbDatastoreMetrics, whichever path reached it.
func (s *Service) datastoreMetricsInWindow(ctx context.Context, q DatastoreMetricQuery) ([]MetricSeries, error) {
	return s.datastoreMetrics(ctx, q, false)
}

func (s *Service) datastoreMetrics(ctx context.Context, q DatastoreMetricQuery, capWindow bool) ([]MetricSeries, error) {
	t, err := s.openDatastoreTarget(ctx, &q, capWindow)
	if err != nil {
		return nil, err
	}
	q = q.normalized(s.Now())
	if q.Resolution, err = checkReadWindow(q.Metric, q.Start, q.End, q.Resolution); err != nil {
		return nil, err
	}
	if !isDatastoreMetric(q.Metric) && !(q.restAnswer && q.Metric == MetricInstanceCount) {
		// The resource named is the one authorized above, by its own id.
		return nil, fmt.Errorf("%w: %s is not served for %s %s", core.ErrBadRequest, metricNamed(q.Metric), datastoreNoun(q.Kind), t.resourceID)
	}
	limitMetric, canPercentage := datastoreLimitMetric(q.Metric)
	if q.Percentage && !canPercentage {
		return nil, errPercentageNotApplicable
	}
	// Only a valid query reaches the answers with nothing to read: a service
	// with no disk (the Disk tab asks for the graph before it knows whether
	// one exists, so its absence is an empty series, not a 4xx) and a window
	// the plan keeps nothing of (w34-routine/153).
	if t.noDisk {
		return nil, nil
	}
	// The workspace plan's window floors the read, as it does Metrics (w7/m427).
	start, kept, err := s.withinRetention(ctx, t.workspaceID, q.Start, q.End, q.Resolution)
	if err != nil || !kept {
		return nil, err
	}
	q.Start = start
	if q.Metric == MetricDiskCapacity {
		// Logical/billed capacity — the size the plan provisions and the user is
		// billed for, NOT kubelet_volume_stats_capacity_bytes (the physical PVC,
		// a fixed Hetzner floor that made an 81%-full 1 GB database read 8% full).
		// Config-shaped, so it needs no Prometheus source; the ops-side
		// PersistentVolumeFillingUp alert keeps evaluating the physical series.
		return logicalDiskCapacitySeries(t.resourceID, t.logicalDiskGB, s.Now()), nil
	}

	// A percentage's limit read goes out with its usage read, as a service's
	// does (resourceMetricRange, w22/m1222/t003).
	var limits *pendingRead[[]MetricSeries]
	if q.Percentage && (!t.kvInMemory || limitMetric != MetricMemoryLimit) {
		limits = startRead(ctx, func(ctx context.Context) ([]MetricSeries, error) {
			return s.readDatastoreResource(ctx, DatastoreResourceRequest{
				Kind: q.Kind, Namespace: t.namespace, Resource: t.resource, Container: t.container, Metric: limitMetric,
				Start: q.Start, End: q.End, Resolution: q.Resolution,
			})
		})
		defer limits.abandon()
	}
	series, err := s.readDatastoreSeries(ctx, q, t)
	if err != nil {
		return nil, err
	}
	if q.Percentage && len(series) > 0 {
		var limitLookup func(pod, ts string) (float64, bool)
		if limits == nil {
			limit := float64(t.kvInMemoryLimitBytes)
			limitLookup = func(_, _ string) (float64, bool) { return limit, limit > 0 }
		} else {
			limitSeries, limitErr := limits.wait()
			if limitErr != nil {
				return nil, limitErr
			}
			limitLookup = steppedLimitLookup(limitSeries)
		}
		// Normalize while labels still carry the raw pod name (the limit
		// timelines' key); projection to public instance ids happens after.
		series = normalizeUsageToPercentage(series, limitLookup)
	}
	if !unlabeledPostgresGauge(q.Metric) {
		setLabelOnEach(series, LabelResource, t.resourceID)
		projectInstanceLabels(t.resourceID, series)
		// Replication lag names each replica by its host instead.
		if q.restAnswer && t.pg.oneInstance() && !isReplicationLagMetric(q.Metric) {
			series = byResource(series)
		}
	}
	return series, nil
}

// datastoreTarget is what a datastore metrics read measures, resolved from
// the resource it authorized.
type datastoreTarget struct {
	// pg is a Postgres read's target: the Postgres or one of its read
	// replicas (w6/m871). Zero for every other kind.
	pg postgresTarget
	// namespace is the datastore's OWN namespace, which every request must
	// carry because Prometheus series are namespace-labeled (ADR043 D8).
	// Querying the shared one for a migrated datastore returns an empty series
	// rather than an error — the same silent-empty failure the App-side
	// metrics path already had to fix.
	namespace string
	// resource is the resolved CR's metadata.name, which every matcher is
	// built from: the same silent-empty class applies to the RESOURCE half of
	// the matchers (w5/m71). The caller's raw input only AUTHORIZES the read,
	// so the identity the query authorizes is the identity it measures, and a
	// target that forgets to set it measures "".
	resource string
	// resourceID is the canonical public identifier stamped onto every returned
	// series' `resource` label and used to derive public `instance` IDs
	// (db.Name / kv.Name for datastores, appResourceID for a service's disk).
	resourceID string
	// logicalDiskGB is the datastore's billed/provisioned disk size (GB), resolved
	// from the CR the same way Details "Storage" is, so disk_capacity matches it
	// instead of the physical PVC floor.
	logicalDiskGB int32
	// kvInMemory is true for an in-memory Key Value (Free since w4/m726): it
	// has no PVC (disk reads answer empty without querying Prometheus) and its
	// memory limit is its 25 MiB plan RAM, not the 64 MiB container (w5/m855).
	kvInMemory           bool
	kvInMemoryLimitBytes int64
	// container is the datastore's own container, for its resource series.
	container string
	// workspaceID is the resource's own workspace, whose plan floors the read
	// (w7/m427).
	workspaceID string
	// created is when the datastore was made: its instance count, 0 while none
	// of its instances runs, starts there.
	created time.Time
	// notBefore drops a same-named earlier service's pods from its disk I/O,
	// as it does from the service's CPU and memory (w8/m124).
	notBefore time.Time
	// noDisk is a service without a disk, which has nothing to read.
	noDisk bool
}

// openDatastoreTarget authorizes the resource q names as q.Kind and resolves
// what a read of it measures, then caps q's window when capWindow is set and
// sets q.Metric to what that kind measures for it, or refuses a metric the
// kind does not have (datastoreKindMetric).
func (s *Service) openDatastoreTarget(ctx context.Context, q *DatastoreMetricQuery, capWindow bool) (datastoreTarget, error) {
	var (
		t   datastoreTarget
		err error
	)
	switch q.Kind {
	case DatastoreDatabase:
		t, err = s.databaseTarget(ctx, q.Resource)
	case DatastoreKeyValue:
		t, err = s.keyValueTarget(ctx, q.Resource)
	case DatastoreService:
		t, err = s.serviceDiskTarget(ctx, q.Resource)
	default:
		// An unknown kind names no resource to authorize against (there is no
		// AuthorizeDatabase/AuthorizeKeyValue call to make) — fall back to a
		// bare Authorize against the caller's own workspace so a malformed
		// request still 403s before revealing the kind was invalid.
		if err = s.AuthorizeAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity); err == nil {
			err = errUnknownDatastoreKind
		}
	}
	if err != nil {
		return datastoreTarget{}, err
	}
	if capWindow {
		if q.Start, err = s.capStart(q.Start, q.End); err != nil {
			return datastoreTarget{}, err
		}
	}
	if q.Metric, err = datastoreKindMetric(q.Kind, q.Metric); err != nil {
		return datastoreTarget{}, err
	}
	return t, nil
}

// databaseTarget authorizes the Postgres resource names, or the Postgres
// whose read replica it names, and measures one CNPG cluster: the
// Postgres's own, or the read replica's its id names (w6/m871).
func (s *Service) databaseTarget(ctx context.Context, resource string) (datastoreTarget, error) {
	db, err := s.AuthorizeDatabaseAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, postgresName(resource))
	if err != nil {
		return datastoreTarget{}, err
	}
	pg, err := postgresTargetOf(db, resource)
	if err != nil {
		return datastoreTarget{}, err
	}
	return datastoreTarget{
		pg:            pg,
		namespace:     db.Namespace,
		resource:      pg.cluster,
		resourceID:    pg.id,
		workspaceID:   db.Labels[core.LabelTenant],
		created:       core.CreatedAt(db),
		container:     postgresContainer,
		logicalDiskGB: tiers.Postgres.EffectiveStorageGB(db.Spec.Plan, db.Spec.StorageGB, db.Status.AllocatedStorageGB),
	}, nil
}

// keyValueTarget authorizes the Key Value resource names; a deleting one is
// absent.
func (s *Service) keyValueTarget(ctx context.Context, resource string) (datastoreTarget, error) {
	kv, err := s.AuthorizeKeyValueAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
	if err != nil {
		return datastoreTarget{}, err
	}
	if err := core.NotFoundIfDeleting(kv); err != nil {
		return datastoreTarget{}, err
	}
	t := datastoreTarget{
		namespace:     kv.Namespace,
		resource:      kv.Name,
		resourceID:    kv.Name,
		workspaceID:   kv.Labels[core.LabelTenant],
		created:       core.CreatedAt(kv),
		container:     keyValueContainer,
		logicalDiskGB: tiers.Valkey.EffectiveStorageGB(kv.Spec.Plan, kv.Spec.StorageGB, kv.Status.AllocatedStorageGB),
	}
	if t.logicalDiskGB == 0 {
		t.kvInMemory = true
		t.kvInMemoryLimitBytes = keyValuePlanMemoryBytes[tiers.Valkey.Resolve(kv.Spec.Plan).ID]
	}
	return t, nil
}

// serviceDiskTarget authorizes the service whose disk resource names. A
// service disk is read against the SERVICE — the App CR is the resource that
// owns the claim, so can_view_activity on the app is the whole authorization
// story (there is no separate disk object in the cluster to gate on).
func (s *Service) serviceDiskTarget(ctx context.Context, resource string) (datastoreTarget, error) {
	app, err := s.AuthorizeAppAs(ctx, AuditVerbDatastoreMetrics, core.RelCanViewActivity, resource)
	if err != nil {
		return datastoreTarget{}, err
	}
	t := datastoreTarget{
		namespace:   app.Namespace,
		resource:    app.Name,
		resourceID:  appResourceID(app, resource),
		workspaceID: app.Labels[core.LabelTenant],
		notBefore:   core.CreatedAt(app),
		noDisk:      app.Spec.Disk == nil,
	}
	// A service disk shares the datastore split: its logical/billed size is
	// spec.disk.sizeGB — the size the user asked for, grow-only by the CRD's
	// own rule and never grown by the platform — while its PVC sits on the
	// fixed Hetzner floor. Report the requested size, matching the Disk tab
	// and the meter (w8/215). status.disk.allocatedSizeGB is deliberately not
	// consulted: an operator before w8/215 folded the physical 10 GB volume
	// into it, so a 1 GB disk created then would read 10 GB.
	if app.Spec.Disk != nil {
		t.logicalDiskGB = app.Spec.Disk.SizeGB
	}
	return t, nil
}

// datastoreKindMetric is the metric a read of kind measures when asked for
// metric, or the refusal of a metric kind does not have.
func datastoreKindMetric(kind, metric string) (string, error) {
	switch kind {
	case DatastoreDatabase:
		if metric == MetricKVMemory || metric == MetricKVConnections {
			return "", fmt.Errorf("%w: metric %q is key-value-only, not valid for a database resource", core.ErrBadRequest, metric)
		}
	case DatastoreKeyValue:
		// A Key Value's memory is its dataset's used memory (redis_exporter),
		// the series its Memory chart has always shown (w8/061).
		if metric == MetricMemory {
			return MetricKVMemory, nil
		}
		// Render's Key Value Metrics page has Disk Activity and none of the
		// database-activity graphs.
		if isPostgresOnlyMetric(metric) {
			return "", fmt.Errorf("%w: metric %q is Postgres-only, not valid for a key-value resource", core.ErrBadRequest, metric)
		}
		if metric == MetricDiskOperations {
			return "", fmt.Errorf("%w: metric %q is not valid for a key-value resource; its disk graph is disk_activity", core.ErrBadRequest, metric)
		}
	case DatastoreService:
		// Every other datastore metric describes a datastore process. A
		// service has none — its cpu/memory/instances live on the App-metrics
		// verb — so anything but its disk's series is a caller error, named
		// rather than silently answered with an empty series.
		switch metric {
		case MetricDisk, MetricDiskCapacity, MetricDiskActivity, MetricDiskOperations:
		default:
			return "", fmt.Errorf("%w: %s is not valid for a service resource; only disk, disk_capacity, disk_activity and disk_operations are", core.ErrBadRequest, metricNamed(metric))
		}
	}
	return metric, nil
}

// readDatastoreSeries reads metric q.Metric of t from its source, as
// datastoreMetrics hands it a valid query in the plan's window. A source
// that is not configured answers core.ErrMetricsUnavailable (lock waits,
// read from logs, core.ErrLogStoreUnavailable), and a read with nothing to
// measure answers no series without querying.
func (s *Service) readDatastoreSeries(ctx context.Context, q DatastoreMetricQuery, t datastoreTarget) ([]MetricSeries, error) {
	switch q.Metric {
	case MetricDisk:
		// An in-memory Key Value has no PVC; answer empty without querying
		// Prometheus, matching a diskless service (w5/m855).
		if t.kvInMemory {
			return nil, nil
		}
		// Disk USED stays kubelet-backed — it was always accurate; only the
		// capacity denominator was wrong.
		if s.DiskUsage == nil {
			return nil, core.ErrMetricsUnavailable
		}
		return s.DiskUsage(ctx, DiskUsageRequest{
			Namespace:  t.namespace,
			Resource:   t.resource,
			PVCPattern: pvcPattern(q.Kind, t.resource),
			Start:      q.Start,
			End:        q.End,
			Resolution: q.Resolution,
		})
	case MetricDBConnections:
		if s.DBConnections == nil {
			return nil, core.ErrMetricsUnavailable
		}
		return s.DBConnections(ctx, DBConnectionsRequest{
			Namespace: t.namespace, Cluster: t.resource, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricDatabaseSize, MetricDatabaseIndexesSize, MetricDatabaseTransactionExhaustion, MetricDatabaseTransactionExhaustionLimit,
		MetricDatabaseReplicationSlotActive, MetricDatabaseReplicationSlotLag, MetricDatabaseReplicationSlotRetainedWAL, MetricDatabaseLoad:
		if t.pg.replica != "" && isPostgresSlotMetric(q.Metric) {
			return nil, nil
		}
		if s.PostgresGauges == nil {
			return nil, core.ErrMetricsUnavailable
		}
		return s.PostgresGauges(ctx, PostgresGaugeRequest{
			Namespace: t.namespace, Cluster: t.resource, ReadReplica: t.pg.replica != "", Metric: q.Metric,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricReplicationLag, MetricReplicationApplyLag:
		// Read replicas only, as Render's chart (w6/m871): a Postgres without
		// one answers empty (nil) rather than querying Prometheus, and the HA
		// standby, which shares the primary's cluster, has no line.
		replicas := t.pg.lagReplicas()
		if len(replicas) == 0 {
			return nil, nil
		}
		if s.ReplicationLag == nil {
			return nil, core.ErrMetricsUnavailable
		}
		request := ReplicationLagRequest{
			Namespace: t.namespace, Clusters: slices.Sorted(maps.Keys(replicas)), Start: q.Start, End: q.End, Resolution: q.Resolution,
		}
		if q.Metric == MetricReplicationApplyLag {
			request.Primary = t.pg.db.Name
		}
		series, err := s.ReplicationLag(ctx, request)
		labelReplicas(series, replicas)
		return series, err
	case MetricKVMemory, MetricKVConnections:
		if s.KeyValueStats == nil {
			return nil, core.ErrMetricsUnavailable
		}
		if q.Percentage && !t.kvInMemory && s.DatastoreResource == nil {
			return nil, core.ErrMetricsUnavailable
		}
		dimension := "memory"
		if q.Metric == MetricKVConnections {
			dimension = "connections"
		}
		return s.KeyValueStats(ctx, KeyValueStatsRequest{
			Namespace: t.namespace, Resource: t.resource, Dimension: dimension,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricNetworkActivity, MetricTransactionVolume, MetricDiskActivity, MetricDiskOperations:
		if t.kvInMemory && q.Metric == MetricDiskActivity {
			return nil, nil
		}
		if s.DatastoreActivity == nil {
			return nil, core.ErrMetricsUnavailable
		}
		return s.DatastoreActivity(ctx, DatastoreActivityRequest{
			Kind: q.Kind, Namespace: t.namespace, Resource: t.resource, NotBefore: t.notBefore, Metric: q.Metric,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricBandwidth:
		// The egress its public proxy served, read from the counter billing
		// meters (egressquery.Datastore), on the request source's bandwidth
		// read, so the chart and the bill agree (w6/m868). A read replica's
		// is its own, and a Postgres's counts its replicas', as its bill does
		// (w6/261).
		if s.RequestMetrics == nil {
			return nil, core.ErrMetricsUnavailable
		}
		series, err := s.RequestMetrics(ctx, RequestMetricsRequest{
			Namespace: t.namespace, App: t.resource, AppID: t.resourceID, DatastoreKind: egressKindOf(q.Kind),
			Metric: MetricBandwidth, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
		for i := range series {
			series[i].Unit = unitBytes
		}
		return series, err
	case MetricLockDelayedQueries, MetricLockDelayedSeconds:
		// Read from log lines, so they need the log store as a host or path
		// filter does (w5/m58), and say so rather than reading as zero.
		if s.LockWaits == nil {
			return nil, core.ErrLogStoreUnavailable
		}
		return s.LockWaits(ctx, LockWaitsRequest{
			Namespace: t.namespace, Database: t.resource, Metric: q.Metric, Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
	case MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit, MetricMemoryRSS, MetricMemoryCache, MetricInstanceCount:
		if t.kvInMemory && q.Metric == MetricMemoryLimit {
			return logicalMemoryLimitSeries(t.resource, t.kvInMemoryLimitBytes, s.Now()), nil
		}
		series, err := s.readDatastoreResource(ctx, DatastoreResourceRequest{
			Kind: q.Kind, Namespace: t.namespace, Resource: t.resource, Container: t.container, Metric: q.Metric,
			Start: q.Start, End: q.End, Resolution: q.Resolution,
		})
		if q.Metric == MetricInstanceCount {
			series = dropPointsBefore(series, t.created)
		}
		return series, err
	}
	return nil, nil
}

// postgresTarget is what a metrics read of a Postgres's id, or of one of its
// read replicas' ids (core.ReadReplicaID), measures (w6/m871). Each read
// replica is its own one-instance CNPG cluster (w6/m467), and Render gives
// each its own metrics, so a Postgres's read measures its own cluster (the
// primary and the HA standby) and a replica's read measures the replica's.
type postgresTarget struct {
	db *appv1alpha1.Database
	// id is the public id the series carry: the Postgres's or the replica's.
	id string
	// cluster is the CNPG cluster measured, the Pods' and volumes' prefix.
	cluster string
	// replica is the read replica's key; "" on the Postgres's own read.
	replica string
}

// lagReplicas are the read replicas whose lag a read of t charts, by their
// CNPG clusters: each of the Postgres's on its own read, the replica itself
// on a replica's. Nil for a Postgres without one, and for any other kind.
func (t postgresTarget) lagReplicas() map[string]string {
	if t.replica != "" {
		return map[string]string{t.cluster: t.replica}
	}
	if t.db == nil || len(t.db.Spec.ReadReplicas) == 0 {
		return nil
	}
	replicas := make(map[string]string, len(t.db.Spec.ReadReplicas))
	for _, r := range t.db.Spec.ReadReplicas {
		replicas[appv1alpha1.ReadReplicaClusterName(t.db.Name, r.IDKey())] = r.IDKey()
	}
	return replicas
}

// oneInstance reports whether t measures one instance: a read replica's
// cluster, or a Postgres without high availability. Its Pods over a window
// follow one another, as a new instance replaces the last. A Postgres with
// high availability on, as asked or as running, runs a primary and a standby
// side by side; nil (any other kind) is not a Postgres.
func (t postgresTarget) oneInstance() bool {
	switch {
	case t.db == nil:
		return false
	case t.replica != "":
		return true
	}
	return !t.db.Spec.HighAvailability && !t.db.Status.HighAvailabilityEnabled
}

// byResource is a one-instance Postgres's series as Render's REST and MCP
// answer a Postgres's (read live 2026-12-24, w6/389): labelled without an
// instance, one series for each set of the other labels, its resource alone
// on cpu, memory, disk-usage and active-connections. Pods that follow one
// another (a replaced instance) make one series, the greatest of their
// values at a timestamp both have a point.
func byResource(series []MetricSeries) []MetricSeries {
	var (
		keys   []string
		groups = map[string][]MetricSeries{}
	)
	for _, ser := range series {
		delete(ser.Labels, "instance")
		key := labelKey(ser.Labels)
		if _, seen := groups[key]; !seen {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], ser)
	}
	out := make([]MetricSeries, 0, len(keys))
	for _, key := range keys {
		group := groups[key]
		if len(group) == 1 {
			out = append(out, group[0])
			continue
		}
		merged := aggregateReplicasAtTimestamps("", replicaAggregateMax, group)[0]
		merged.Labels = group[0].Labels
		out = append(out, merged)
	}
	return out
}

// labelKey is labels as one comparable string, the same for the same labels
// in any order.
func labelKey(labels map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(labels)) {
		b.WriteString(k)
		b.WriteByte(0)
		b.WriteString(labels[k])
		b.WriteByte(0)
	}
	return b.String()
}

// postgresName is the Postgres a metrics read of resource authorizes: the
// one resource names, or whose read replica's id it is. A Postgres owns its
// replicas, so reading one is reading the Postgres (w6/m871).
func postgresName(resource string) string {
	if primary, _, isReplica := core.SplitReadReplicaID(resource); isReplica {
		return primary
	}
	return resource
}

// postgresTargetOf is what a read of resource measures on db, the
// Postgres its caller authorized under postgresName(resource). A deleting
// Postgres, and a replica it does not have, are absent.
func postgresTargetOf(db *appv1alpha1.Database, resource string) (postgresTarget, error) {
	if err := core.NotFoundIfDeleting(db); err != nil {
		return postgresTarget{}, err
	}
	_, replica, isReplica := core.SplitReadReplicaID(resource)
	if !isReplica {
		return postgresTarget{db: db, id: db.Name, cluster: db.Name}, nil
	}
	if !core.HasReadReplica(db, replica) {
		return postgresTarget{}, core.NotFound("read replica")
	}
	return postgresTarget{
		db:      db,
		id:      core.ReadReplicaID(db.Name, replica),
		cluster: appv1alpha1.ReadReplicaClusterName(db.Name, replica),
		replica: replica,
	}, nil
}

// labelReplicas names each replication-lag series by its read replica
// (LabelReplica), keyed by the replica's CNPG cluster: an instance Pod is
// "<cluster>-<n>" (w6/m871).
func labelReplicas(series []MetricSeries, clusters map[string]string) {
	for i := range series {
		if cluster := series[i].Labels[LabelReplica]; cluster != "" {
			series[i].SetLabel(LabelReplica, clusters[cluster])
			continue
		}
		pod := series[i].Labels["instance"]
		if cut := strings.LastIndexByte(pod, '-'); cut > 0 {
			if name, ok := clusters[pod[:cut]]; ok {
				series[i].SetLabel(LabelReplica, name)
			}
		}
	}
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

// activeConnections reads Render's active_connections for one resource — the
// MCP get_metrics and GraphQL path, which names Render's metric type rather
// than a REST route. Connection counts have no limit denominator, so
// percentage is refused exactly as DatastoreMetrics refuses it for every
// non cpu/memory metric; instance selection and replica aggregation apply to
// the per-instance series identically to a service's, with unresolved
// selectors narrowing to empty rather than broadening. A service answers no
// series (activeConnectionsMetric).
func (s *Service) activeConnections(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	kind := datastoreKindFor(resource)
	// Authorization before window and kind/percentage validation, so a
	// denied caller leaves its row. get_metrics has already answered a
	// refusal that holds for every resource (argumentsBeforeResource).
	if err := s.authorizeDatastoreResource(ctx, kind, resource); err != nil {
		return nil, err
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		return nil, err
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	metric, err := activeConnectionsMetric(kind, resource)
	if err != nil {
		return nil, err
	}
	q.Metric = renderActiveConnections
	if _, err := checkMetricArgs(q); err != nil {
		return nil, err
	}
	if metric == "" {
		return nil, s.checkEmptyDatastoreRead(DatastoreMetricQuery{Kind: kind, Start: q.Start, End: q.End, Resolution: q.Resolution})
	}
	series, err := s.DatastoreMetrics(ctx, DatastoreMetricQuery{
		Kind: kind, Resource: resource, Metric: metric,
		Start: q.Start, End: q.End, Resolution: q.Resolution, restAnswer: q.restAnswer,
	})
	if err != nil {
		return nil, err
	}
	q.App, q.Metric = resource, metric
	return applyInstanceSelection(q, series, nil)
}

// datastoreAppMetric answers one of Render's App-metric paths (cpu, memory,
// *-limit, instance-count, http-*, bandwidth) for a datastore id (w8/061,
// w34/m589). Render scopes them to Postgres and Key Value too. DatastoreMetrics
// serves cpu, memory and their limits (w1/m180; Key Value memory is its
// kv_memory series), normalizes percentage requests against each instance's
// limit history from DatastoreResource before public instance-id projection,
// and refuses every other pair by name after authorizing the resource, so it
// is never mistaken for a missing id. A read that answers as Render's REST
// (MetricQuery.restAnswer) refuses none of them: its instance-count reads the
// datastore's instances, and the rest answer no series (noDatastoreSeriesOf).
// Instance filtering and replica aggregation apply to its per-instance series
// identically to a service's.
func (s *Service) datastoreAppMetric(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	return s.datastoreAppMetricRead(ctx, q, resource, true)
}

// datastoreAppMetricInWindow is datastoreAppMetric past the window's check and
// BEX_MAX_QUERY_HOURS cap, as metricsInWindow is Metrics': graphQLBandwidth
// reads a datastore's egress over a window it has already checked and capped.
func (s *Service) datastoreAppMetricInWindow(ctx context.Context, q MetricQuery, resource string) ([]MetricSeries, error) {
	return s.datastoreAppMetricRead(ctx, q, resource, false)
}

// noDatastoreSeriesOf reports whether metric is one Render's REST answers a
// Postgres `[]` for, running or suspended: its requests, its response times
// and its autoscaling targets (read live 2026-12-27, w6/455). bex answers a
// Key Value alike, which the account read has none of.
func noDatastoreSeriesOf(metric string) bool {
	switch metric {
	case MetricHTTPRequests, MetricHTTPLatency, MetricCPUTarget, MetricMemoryTarget:
		return true
	}
	return false
}

func (s *Service) datastoreAppMetricRead(ctx context.Context, q MetricQuery, resource string, capWindow bool) ([]MetricSeries, error) {
	kind := datastoreKindFor(resource)
	// Authorization before window and filter validation, like Metrics
	// authorizes the App before judging its window or filters, so a denied
	// caller leaves its row. The REST and MCP reads have already answered a
	// refusal that holds for every resource (argumentsBeforeResource).
	_, workspace, err := s.authorizeDatastoreResourceID(ctx, kind, resource)
	if err != nil {
		return nil, err
	}
	if q.restAnswer && noDatastoreSeriesOf(q.Metric) {
		return nil, s.checkEmptyMetricRead(ctx, workspace, q)
	}
	if capWindow {
		if q.Start, err = s.capStart(q.Start, q.End); err != nil {
			return nil, err
		}
	}
	if err := checkQuantileRange(q); err != nil {
		return nil, err
	}
	if !isAppMetric(q.Metric) {
		return nil, unknownMetricError{}
	}
	// No datastore metric has a per-request status axis, so any statusCode
	// filter is refused before any store — like the service read's refusal.
	// Validation lives here (not in DatastoreMetrics) because StatusCodes are
	// dropped when building the DatastoreMetricQuery below. Host/path and
	// aggregateBy are judged here too, for the same reason: a refused
	// filter must never cost a backend read or mask into a backend error.
	statusCodes, err := normalizeStatusCodeFilters(q.StatusCodes)
	if err != nil {
		return nil, err
	}
	if len(statusCodes) > 0 || q.statusCodeMatchesNone {
		return nil, fmt.Errorf("%w: statusCode filters apply only to http_requests and http_latency", core.ErrBadRequest)
	}
	if len(q.Hosts) > 0 || len(q.Paths) > 0 {
		return nil, fmt.Errorf("%w: host/path filters apply only to http_requests and http_latency", core.ErrBadRequest)
	}
	if err := checkGroupBy(q.Metric, q.GroupBy); err != nil {
		return nil, err
	}
	if err := checkInstanceFilter(q.Metric, q.Instances); err != nil {
		return nil, err
	}
	if err := checkInstanceBytes(q.Instances); err != nil {
		return nil, err
	}
	series, err := s.datastoreMetricsInWindow(ctx, DatastoreMetricQuery{
		Kind: kind, Resource: resource, Metric: q.Metric,
		Start: q.Start, End: q.End, Resolution: q.Resolution,
		Percentage: q.Percentage, restAnswer: q.restAnswer,
	})
	if err != nil {
		return nil, err
	}
	q.App = resource
	return applyInstanceSelection(q, series, nil)
}
