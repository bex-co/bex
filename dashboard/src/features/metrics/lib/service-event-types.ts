import type { EventPickerItem } from "@/features/metrics/lib/event-picker";

// A service's Metrics events picker (w37/020): Render's list of service event
// types (`event-timeline-utils-*.js` `C`, read 2026-12-13), each with its
// group (or null for Render's three ungrouped types), its startCase'd label,
// the search keywords Render gives it (`eventKeywords-*.js`) and the bex
// wire event types it reads (`serviceEvents`' `type` filter).

/** Render's picker groups, in its order (`R`, with ungrouped between scaling and maintenance). */
export const SERVICE_METRICS_EVENT_GROUPS = [
  "deploy",
  "serviceStatus",
  "scaling",
  "maintenance",
  "maintenanceMode",
  "edgeCache",
] as const;

export type ServiceMetricsEventGroup =
  (typeof SERVICE_METRICS_EVENT_GROUPS)[number];

export interface ServiceMetricsEventType extends EventPickerItem {
  group: ServiceMetricsEventGroup | null;
  /**
   * The bex event types this Render type reads (`serviceEvents`' `type`).
   * Empty where bex emits none: Render's platform maintenance runs
   * (`MaintenanceStarted`, `MaintenanceEnded`), a signed-off managed-infra
   * non-goal (docs/ADR018/platform-events-integrations.md).
   */
  bexTypes: readonly string[];
}

const type = (
  id: string,
  group: ServiceMetricsEventGroup | null,
  bexTypes: readonly string[],
  keywords: readonly string[] = [],
): ServiceMetricsEventType => ({
  id,
  group,
  labelKey: `metrics.serviceEventType.${id}`,
  bexTypes,
  keywords,
});

const CDN = ["CDN"];

/**
 * Render's 27 service Metrics event types in its menu's exact order: by group
 * priority (`R`: Deploy 1, Service Status 2, Scaling 3, ungrouped 4,
 * Maintenance 5, Maintenance Mode 6, Edge Cache 7), then by the label without
 * its status word, then by that word's rank (`z`, `I`, `L`), read off its
 * English labels.
 */
export const SERVICE_METRICS_EVENT_TYPES: readonly ServiceMetricsEventType[] = [
  type("DeployStarted", "deploy", ["deploy_started"], ["rollback"]),
  type(
    "DeployEnded",
    "deploy",
    ["deploy_ended"],
    ["canceled", "cancelled", "failed", "live", "succeeded"],
  ),
  type("InitialDeployHookStarted", "deploy", ["initial_deploy_hook_started"]),
  type("InitialDeployHookEnded", "deploy", ["initial_deploy_hook_ended"]),
  type(
    "SuspenderRemoved",
    "serviceStatus",
    ["suspender_removed"],
    ["unpaused"],
  ),
  type(
    "SuspenderAdded",
    "serviceStatus",
    ["suspender_added"],
    ["paused", "stopped"],
  ),
  type("DiskSnapshotRestored", "serviceStatus", ["disk_snapshot_restored"]),
  type(
    "ServerFailed",
    "serviceStatus",
    ["server_failed"],
    ["crashed", "OOM", "out of memory", "evicted"],
  ),
  type("ServiceResumed", "serviceStatus", ["service_resumed"]),
  type("ServiceSuspended", "serviceStatus", ["service_suspended"]),
  type("ServerAvailable", "serviceStatus", ["server_available"]),
  type("AutoscalingStarted", "scaling", ["autoscaling_started"], ["scale"]),
  type("AutoscalingEnded", "scaling", ["autoscaling_ended"], ["scale"]),
  type("AutoscalingConfigChanged", "scaling", ["autoscaling_config_changed"]),
  type(
    "ExtraInstancesChanged",
    "scaling",
    ["instance_count_changed"],
    ["scale"],
  ),
  type("BranchDeleted", null, ["branch_deleted"]),
  type("CommitIgnored", null, ["commit_ignored"]),
  type("PlanChanged", null, ["plan_changed"], ["instance type"]),
  type("MaintenanceStarted", "maintenance", []),
  type("MaintenanceEnded", "maintenance", []),
  type("SystemRedeployStarted", "maintenance", [
    "zero_downtime_redeploy_started",
  ]),
  type("SystemRedeployEnded", "maintenance", ["zero_downtime_redeploy_ended"]),
  type("MaintenanceModeEnabled", "maintenanceMode", [
    "maintenance_mode_enabled",
  ]),
  type("MaintenanceModeURIUpdated", "maintenanceMode", [
    "maintenance_mode_uri_updated",
  ]),
  type("EdgeCacheEnabled", "edgeCache", ["edge_cache_enabled"], CDN),
  type("EdgeCacheDisabled", "edgeCache", ["edge_cache_disabled"], CDN),
  type("EdgeCachePurged", "edgeCache", ["edge_cache_purged"], CDN),
];

/** Every type's id in Render's menu order. */
export const SERVICE_METRICS_EVENT_TYPE_IDS: readonly string[] =
  SERVICE_METRICS_EVENT_TYPES.map((t) => t.id);

/**
 * The four types Render's service Metrics opens on (`x` in
 * `event-timeline-utils-*.js`), in the picker's list order.
 */
export const DEFAULT_SERVICE_METRICS_EVENT_TYPES: readonly string[] = [
  "DeployStarted",
  "DeployEnded",
  "DiskSnapshotRestored",
  "ServerFailed",
];

const DEFAULT_SET = new Set(DEFAULT_SERVICE_METRICS_EVENT_TYPES);
const KNOWN = new Set(SERVICE_METRICS_EVENT_TYPE_IDS);

function isDefaultPick(ids: readonly string[]): boolean {
  return (
    ids.length === DEFAULT_SET.size && ids.every((id) => DEFAULT_SET.has(id))
  );
}

/**
 * The pick a URL's `et` names, as Render's service picker reads it
 * (`serviceEventsPicker-*.js` `S`): absent (or empty) is the four default
 * types; otherwise the ids it names that the list has, in the list's order,
 * so an `et` naming none of them picks nothing.
 */
export function serviceEventTypesFromParam(
  et: string | undefined,
): readonly string[] {
  if (!et) return DEFAULT_SERVICE_METRICS_EVENT_TYPES;
  const named = new Set(et.split(",").map((id) => id.trim()));
  return SERVICE_METRICS_EVENT_TYPE_IDS.filter((id) => named.has(id));
}

/**
 * The `et` a pick writes: the picked ids in list order, or nothing while the
 * pick equals the four defaults (Render drops `et` at its default) or none is
 * picked (Render's URL default is the empty list, so it drops `et` then too).
 * Picking all 27 writes all 27 ids because the default is four, not all.
 */
export function serviceEventTypesToParam(
  picked: readonly string[],
): string | undefined {
  const ids = SERVICE_METRICS_EVENT_TYPE_IDS.filter((id) =>
    picked.includes(id),
  );
  return ids.length === 0 || isDefaultPick(ids) ? undefined : ids.join(",");
}

/**
 * The `serviceEvents` read a pick asks for, as Render's `ServiceMetrics`
 * passes `include` on every non-empty pick: the picked types' bex wire names,
 * comma-joined and sorted. Always sends `type` even when all 27 are picked so
 * service events outside Render's Metrics picker (e.g. `env_vars_changed`) are
 * not returned. A pick naming no type bex emits (nothing picked, or only
 * `MaintenanceStarted`/`MaintenanceEnded`) skips the read instead of sending
 * an empty `type`, which bex reads as every event type.
 */
export function serviceEventsTypeFilter(picked: readonly string[]): {
  skip: boolean;
  type?: string;
} {
  const ids = picked.filter((id) => KNOWN.has(id));
  const bexTypes = [
    ...new Set(
      SERVICE_METRICS_EVENT_TYPES.filter((t) => ids.includes(t.id)).flatMap(
        (t) => t.bexTypes,
      ),
    ),
  ].sort();
  return bexTypes.length === 0
    ? { skip: true }
    : { skip: false, type: bexTypes.join(",") };
}
