/** bex's page on log streams, where Render links its own. */
export const LOG_STREAMS_DOCS = "https://bex.co/docs/platform/log-streams";

/** The anchor Render gives a datastore's Log Stream section, as a service's. */
export const DATASTORE_LOG_STREAM_ANCHOR = "service-log-stream";

/** A read replica's section anchor on its Postgres's Info page. */
export function replicaLogStreamAnchor(replicaId: string): string {
  return `${DATASTORE_LOG_STREAM_ANCHOR}-${replicaId}`;
}
