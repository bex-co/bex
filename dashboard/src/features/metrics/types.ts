// bex-api's metric ids (operator/internal/api/metrics.go) — REST's
// `/v1/metrics/{segment}` path segment. GraphQL instead sends Render's
// uppercase `name` enum (RENDER_METRIC_NAMES below) inside a MetricsQueryInput.
export const METRIC_IDS = [
  "cpu",
  "memory",
  "cpu_limit",
  "memory_limit",
  "instance_count",
  "http_requests",
  "http_latency",
  "bandwidth",
  // bex extensions (w3/m10): the App's configured autoscale-target utilization
  // (w1/m20), alongside current cpu/memory usage. No Render equivalent.
  "cpu_target",
  "memory_target",
] as const;

export type MetricId = (typeof METRIC_IDS)[number];

// Mirrors operator/internal/api/graphql.go's renderMetricNames — the GraphQL
// `metrics(query: { name })` value for each bex metric id, captured live from
// Render's dashboard traffic.
export const RENDER_METRIC_NAMES: Record<MetricId, string> = {
  cpu: "CPU",
  memory: "MEMORY",
  cpu_limit: "CPU_LIMIT",
  memory_limit: "MEMORY_LIMIT",
  instance_count: "INSTANCES",
  http_requests: "HTTP_REQUESTS",
  http_latency: "HTTP_LATENCY",
  bandwidth: "BANDWIDTH",
  cpu_target: "CPU_TARGET",
  memory_target: "MEMORY_TARGET",
};

// Datastore metric ids (w3/m10) — the Database/KeyValue-scoped sibling of
// MetricId. All bex extensions (no Render equivalent): mirrors
// lego/backend/internal/metrics/datastore.go's Metric* constants.
export const DATASTORE_METRIC_IDS = [
  "disk",
  "disk_capacity",
  "db_connections",
  "replication_lag",
  "replication_apply_lag",
  "kv_connections",
  // The datastore's own container (w1/m180). A Key Value's memory is its
  // used-memory series (bex-api resolves MEMORY per kind).
  "cpu",
  "cpu_limit",
  "memory",
  "memory_limit",
  // The Memory chart's other two lines beside the working set (w6/m871):
  // the container's resident set and page cache.
  "memory_rss",
  "memory_cache",
  // Render's database-activity and disk graphs (w7/m430): per-bucket bytes or
  // counts; network and the disk graphs carry a `direction` (read | write).
  // Lock-Delayed Queries stacks its count with the seconds those queries
  // waited (w2/104).
  "network_activity",
  "transaction_volume",
  "lock_delayed_queries",
  "lock_delayed_seconds",
  "database_size",
  "database_indexes_size",
  "database_transaction_exhaustion",
  "database_transaction_exhaustion_limit",
  "database_replication_slot_lag",
  "database_replication_slot_retained_wal",
  "disk_activity",
  "disk_operations",
] as const;

export type DatastoreMetricId = (typeof DATASTORE_METRIC_IDS)[number];

// "service" reads the persistent disk attached to a service (ADR082 D6) —
// only its disk graphs (`disk`, `disk_capacity`, `disk_activity`,
// `disk_operations`) apply to it, since a service has no datastore process. It
// rides the datastore verb because what it measures is a PVC.
export type DatastoreKind = "database" | "keyvalue" | "service";

// Mirrors lego/backend/internal/metrics/graphql.go's datastoreMetricNames.
export const RENDER_DATASTORE_METRIC_NAMES: Record<DatastoreMetricId, string> =
  {
    disk: "DISK",
    disk_capacity: "DISK_CAPACITY",
    db_connections: "DB_CONNECTIONS",
    replication_lag: "REPLICATION_LAG",
    replication_apply_lag: "DATABASE_REPLICATION_APPLY_LAG",
    kv_connections: "CONNECTIONS",
    cpu: "CPU",
    cpu_limit: "CPU_LIMIT",
    memory: "MEMORY",
    memory_limit: "MEMORY_LIMIT",
    memory_rss: "MEMORY_RSS",
    memory_cache: "MEMORY_CACHE",
    network_activity: "NETWORK_ACTIVITY",
    transaction_volume: "TRANSACTION_VOLUME",
    lock_delayed_queries: "LOCK_DELAYED_QUERIES",
    lock_delayed_seconds: "LOCK_DELAYED_SECONDS",
    database_size: "DATABASE_SIZE",
    database_indexes_size: "DATABASE_INDEXES_SIZE",
    database_transaction_exhaustion: "DATABASE_TRANSACTION_EXHAUSTION",
    database_transaction_exhaustion_limit:
      "DATABASE_TRANSACTION_EXHAUSTION_LIMIT",
    database_replication_slot_lag: "DATABASE_REPLICATION_SLOT_LAG",
    database_replication_slot_retained_wal:
      "DATABASE_REPLICATION_SLOT_RETAINED_WAL",
    disk_activity: "DISK_ACTIVITY",
    disk_operations: "DISK_OPERATIONS",
  };

// A metric point with guaranteed (non-null) fields — what charts consume.
// bex-api's GraphQL schema marks every field nullable (Apollo codegen default),
// but a well-formed series never actually omits timestamp/value; this is the
// boundary where we assert that and hand components a clean shape.
export interface ChartPoint {
  timestamp: string;
  value: number;
}

export interface ChartSeries {
  unit: string;
  /**
   * Render's {field, value} labels, keyed by field. GraphQL names them by
   * Render's MetricQueryFilter enum (`RESOURCE`, `INSTANCE`, `HOST`, `METHOD`,
   * `STATUS_CODE`); `quantile`, `aggregate`, `direction` and
   * `degraded_sources` are Bex extensions (w3/087).
   */
  labels: Record<string, string>;
  points: ChartPoint[];
}
