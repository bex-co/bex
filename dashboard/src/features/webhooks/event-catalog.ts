// Presentation metadata for the outbound-webhook event vocabulary (w1/m49).
// The vocabulary itself is SERVED by bex-api (`webhookEventTypes`) and never
// hardcoded; this catalog only maps each served key to a human label and a
// Render-shaped group for the picker (docs/render-artifacts/webhooks-ui.md).
// Grouping/labels are presentation, so they live dashboard-side per ADR006's
// thin-adapter rule — a key the backend serves that this catalog doesn't know
// yet degrades to its raw key under the "Other" group, never hidden or thrown.

/** i18n suffixes: group `webhooks.group.<key>`, event `webhooks.event.<type>`. */
const GROUPS: Record<string, string[]> = {
  cronJobRun: ["cron_job_run_started", "cron_job_run_ended"],
  deploy: [
    "build_started",
    "build_ended",
    "deploy_started",
    "deploy_ended",
    "zero_downtime_redeploy_started",
    "zero_downtime_redeploy_ended",
    "image_pull_failed",
    "artifact_fetch_failed",
    "artifact_source_changed",
    "pipeline_minutes_exhausted",
    "pre_deploy_started",
    "pre_deploy_ended",
    "commit_ignored",
  ],
  autoDeploy: ["auto_deploy_enabled", "auto_deploy_disabled"],
  serviceAvailability: [
    "server_failed",
    "server_hardware_failure",
    "server_available",
    "server_restarted",
  ],
  scaling: [
    "autoscaling_started",
    "autoscaling_ended",
    "autoscaling_config_changed",
    "instance_count_changed",
    "plan_changed",
    "branch_changed",
  ],
  maintenance: ["maintenance_started", "maintenance_ended"],
  maintenanceMode: ["maintenance_mode_enabled", "maintenance_mode_uri_updated"],
  disk: [
    "disk_created",
    "disk_updated",
    "disk_deleted",
    "disk_snapshot_restored",
  ],
  postgres: [
    "postgres_created",
    "postgres_restarted",
    "postgres_available",
    "postgres_unavailable",
    "postgres_credentials_created",
    "postgres_credentials_deleted",
    "postgres_ha_status_changed",
    "postgres_cluster_leader_changed",
    "postgres_connection_pool_changed",
    "postgres_connection_pool_enabled_changed",
    "postgres_disk_size_changed",
    "postgres_disk_autoscaling_enabled_changed",
    "postgres_read_replicas_changed",
    "postgres_read_replica_stale",
    "postgres_backup_started",
    "postgres_backup_completed",
    "postgres_backup_failed",
    "postgres_pitr_checkpoint_started",
    "postgres_pitr_checkpoint_completed",
    "postgres_pitr_checkpoint_failed",
    "postgres_wal_archive_failed",
    "postgres_restore_succeeded",
    "postgres_restore_failed",
    "postgres_upgrade_started",
    "postgres_upgrade_succeeded",
    "postgres_upgrade_failed",
  ],
  keyValue: [
    "key_value_available",
    "key_value_unhealthy",
    "key_value_config_restart",
  ],
  suspension: [
    "service_suspended",
    "service_resumed",
    "service_hibernated",
    "service_woken",
  ],
  agentSession: [
    "agent_session_turn_succeeded",
    "agent_session_turn_failed",
    "agent_session_needs_input",
  ],
};

/** Keys Render lists as bare rows (no group); bex-native singles join here too. */
const SINGLES = new Set<string>([
  "branch_deleted",
  "job_run_ended",
  "service_moved",
  "workflow_version_ended",
]);

/**
 * Types the API accepts that Render's dashboard picker leaves out
 * (docs/render-artifacts/webhooks-api.md, w9/m345). They keep their labels, so
 * a subscription made through the API reads by name on the webhook's pages,
 * but the picker never offers them.
 */
const API_ONLY = new Set<string>([
  "edge_cache_enabled",
  "edge_cache_disabled",
  "edge_cache_purged",
]);

/** The picker's vocabulary: the served types minus the API-only ones. */
export function pickerEventTypes(served: string[]): string[] {
  return served.filter((type) => !API_ONLY.has(type));
}

/**
 * The picker's vocabulary when editing an existing webhook: the offered
 * emitted types plus any stored never-firing Render type (w4/709), while
 * keeping API-only types out of the picker as Render does (w9/m345).
 */
export function editablePickerEventTypes(
  pickerTypes: string[],
  stored: string[],
): string[] {
  const offered = new Set(pickerTypes);
  const extras = stored.filter(
    (type) => !offered.has(type) && !API_ONLY.has(type),
  );
  return extras.length === 0 ? pickerTypes : [...pickerTypes, ...extras];
}

const EVENT_GROUP: ReadonlyMap<string, string> = new Map(
  Object.entries(GROUPS).flatMap(([group, events]) =>
    events.map((eventType): [string, string] => [eventType, group]),
  ),
);

const KNOWN = new Set([...EVENT_GROUP.keys(), ...SINGLES, ...API_ONLY]);

/** Human-label translation key for a known event; unknown future keys remain raw. */
export function eventLabelKey(type: string): string | null {
  return KNOWN.has(type) ? `webhooks.event.${type}` : null;
}

export interface CatalogEvent {
  type: string;
  /** i18n key for the human label, or null for unknown keys (render `type` raw). */
  labelKey: string | null;
}

export interface CatalogEntry {
  /** null = a bare single row; otherwise the group's i18n suffix. */
  groupKey: string | null;
  events: CatalogEvent[];
}

function toEvent(type: string): CatalogEvent {
  return {
    type,
    labelKey: eventLabelKey(type),
  };
}

/**
 * Arrange the served vocabulary into the picker's tree: known groups (only
 * those with at least one served event), known singles, then an "other"
 * group for anything the catalog hasn't met. Entry order and in-group order
 * follow the catalog, not the server, so the tree is stable as the
 * vocabulary grows; unknown keys sort alphabetically.
 */
export function catalogEntries(served: string[]): CatalogEntry[] {
  const servedSet = new Set(served);
  const entries: CatalogEntry[] = [];

  for (const [groupKey, events] of Object.entries(GROUPS)) {
    const present = events.filter((e) => servedSet.has(e));
    if (present.length > 0) {
      entries.push({ groupKey, events: present.map(toEvent) });
    }
  }
  for (const single of [...SINGLES].sort()) {
    if (servedSet.has(single)) {
      entries.push({ groupKey: null, events: [toEvent(single)] });
    }
  }
  const unknown = served.filter((e) => !KNOWN.has(e)).sort();
  if (unknown.length > 0) {
    entries.push({ groupKey: "other", events: unknown.map(toEvent) });
  }
  return entries;
}
