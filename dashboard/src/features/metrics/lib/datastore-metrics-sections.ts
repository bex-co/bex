/**
 * What `DatastoreMetricsPanel` draws for a Postgres or a Key Value, top to
 * bottom. A Postgres's loading frame draws this one list too (w27/011).
 */
export const DATASTORE_METRICS_SECTIONS = [
  "stream-banner",
  "datastore-metrics",
  "network-metrics",
  "stream-footer",
] as const;
