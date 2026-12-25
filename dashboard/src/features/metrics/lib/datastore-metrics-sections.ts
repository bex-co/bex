/**
 * What `DatastoreMetricsPanel` draws for a Postgres or a Key Value, top to
 * bottom. Their loading frames draw this one list too (w27/011, w27/012).
 */
export const DATASTORE_METRICS_SECTIONS = [
  "stream-banner",
  "datastore-metrics",
  "network-metrics",
  "stream-footer",
] as const;
