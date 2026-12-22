export interface ServiceEventGroup {
  key: string;
  types: string[];
}

// Render-shaped presentation order for every service-event type bex can emit.
// The first five groups mirror Render's Events filter; bex-only configuration
// facts remain available under Configuration instead of becoming unfilterable.
//
// This catalog governs GROUPING AND LABELS ONLY, never visibility (w6/m122). The
// Events tab renders whatever the API returns and uses this to decide how a row
// is titled and where its checkbox sits, so a type added to the backend
// vocabulary before it is added here degrades to a generic label rather than
// disappearing. `backend-vocabulary.test.ts` still fails the build on that gap —
// fail-open is the runtime behaviour, not permission to drift.
//
// The four disk_* types sit under Configuration rather than in a group of their
// own: all four come from apps.AddDisk / apps.UpdateDisk / apps.DeleteDisk /
// apps.RestoreDiskSnapshot — accepted user intent against the service's own
// settings, exactly like every other member of this group — and the 2026-07-18
// Render filter capture (docs/render-artifacts/service-events.md) has no disk
// group to mirror, so inventing a disk group would diverge from the rule that
// the first five groups track Render and Configuration holds the rest.
export const SERVICE_EVENT_GROUPS: ServiceEventGroup[] = [
  {
    key: "deploy",
    types: [
      "deploy_started",
      "deploy_ended",
      "zero_downtime_redeploy_started",
      "zero_downtime_redeploy_ended",
      "build_started",
      "build_ended",
      "pre_deploy_started",
      "pre_deploy_ended",
      "initial_deploy_hook_started",
      "initial_deploy_hook_ended",
      "image_pull_failed",
      "artifact_fetch_failed",
      "pipeline_minutes_exhausted",
      "cron_job_run_started",
      "cron_job_run_ended",
      "job_started",
      "job_run_ended",
      "job_canceled",
    ],
  },
  {
    key: "serviceStatus",
    types: [
      "suspender_removed",
      "suspender_added",
      "server_failed",
      "server_hardware_failure",
      "server_restarted",
      "service_resumed",
      "service_suspended",
      "service_hibernated",
      "service_woken",
      "server_available",
      "service_disk_usage_high",
      "service_disk_usage_recovered",
    ],
  },
  {
    key: "scaling",
    types: [
      "autoscaling_started",
      "autoscaling_ended",
      "autoscaling_config_changed",
      "instance_count_changed",
      "branch_changed",
      "branch_deleted",
      "commit_ignored",
      "plan_changed",
    ],
  },
  {
    key: "maintenanceMode",
    types: ["maintenance_mode_enabled", "maintenance_mode_uri_updated"],
  },
  // Render's Events filter has an Edge Cache group of its own (w9/m345).
  {
    key: "edgeCache",
    types: ["edge_cache_enabled", "edge_cache_disabled", "edge_cache_purged"],
  },
  {
    key: "configuration",
    types: [
      "env_vars_changed",
      "service_environment_changed",
      "service_moved",
      "env_group_linked",
      "env_group_unlinked",
      "auto_deploy_enabled",
      "auto_deploy_disabled",
      "auto_deploy_changed",
      "idle_timeout_changed",
      "root_directory_changed",
      "dockerfile_path_changed",
      "docker_context_changed",
      "port_changed",
      "build_filter_changed",
      "commands_changed",
      "source_changed",
      "artifact_source_changed",
      "display_name_changed",
      "pre_deploy_command_changed",
      "max_shutdown_delay_changed",
      "publish_path_changed",
      "routes_changed",
      "headers_changed",
      "custom_domain_added",
      "custom_domain_removed",
      "custom_domain_verified",
      "disk_created",
      "disk_updated",
      "disk_deleted",
      "disk_snapshot_restored",
      "deploy_hook_regenerated",
      "notify_on_fail_changed",
      "subdomain_policy_changed",
      "ip_allow_list_changed",
    ],
  },
];

export const SERVICE_EVENT_TYPES = [
  ...new Set(SERVICE_EVENT_GROUPS.flatMap((group) => group.types)),
];

const LABEL_KEYS: Record<string, string> = {
  deploy_started: "services.eventsTypeDeployStarted",
  deploy_ended: "services.eventsTypeDeployFinished",
  zero_downtime_redeploy_started:
    "services.eventsTypeZeroDowntimeRedeployStarted",
  zero_downtime_redeploy_ended: "services.eventsTypeZeroDowntimeRedeployEnded",
  build_started: "services.eventsTypeBuildStarted",
  build_ended: "services.eventsTypeBuildEnded",
  pre_deploy_started: "services.eventsTypePreDeployStarted",
  pre_deploy_ended: "services.eventsTypePreDeployEnded",
  initial_deploy_hook_started: "services.eventsTypeInitialDeployHookStarted",
  initial_deploy_hook_ended: "services.eventsTypeInitialDeployHookEnded",
  image_pull_failed: "services.eventsTypeImagePullFailed",
  artifact_fetch_failed: "services.eventsTypeArtifactFetchFailed",
  artifact_source_changed: "services.eventsTypeArtifactSourceChanged",
  pipeline_minutes_exhausted: "services.eventsTypePipelineMinutesExhausted",
  cron_job_run_started: "services.eventsTypeCronRunStarted",
  cron_job_run_ended: "services.eventsTypeCronRunFinished",
  job_started: "services.eventsTypeJobStarted",
  job_run_ended: "services.eventsTypeJobRunEnded",
  job_canceled: "services.eventsTypeJobCanceled",
  suspender_added: "services.eventsTypeSuspended",
  suspender_removed: "services.eventsTypeResumed",
  server_failed: "services.eventsTypeInstanceFailed",
  server_hardware_failure: "services.eventsTypeHardwareFailure",
  server_restarted: "services.eventsTypeRestarted",
  service_suspended: "services.eventsTypeServiceSuspended",
  service_resumed: "services.eventsTypeServiceResumed",
  service_hibernated: "services.eventsTypeServiceHibernated",
  service_woken: "services.eventsTypeServiceWoken",
  server_available: "services.eventsTypeServiceRecovered",
  service_disk_usage_high: "services.eventsTypeDiskUsageHigh",
  service_disk_usage_recovered: "services.eventsTypeDiskUsageRecovered",
  autoscaling_started: "services.eventsTypeAutoscalingStarted",
  autoscaling_ended: "services.eventsTypeAutoscalingEnded",
  autoscaling_config_changed: "services.eventsTypeAutoscalingChanged",
  instance_count_changed: "services.eventsTypeInstanceCountChanged",
  branch_changed: "services.eventsTypeBranchChanged",
  branch_deleted: "services.eventsTypeBranchDeleted",
  commit_ignored: "services.eventsTypeCommitIgnored",
  plan_changed: "services.eventsTypePlanChanged",
  maintenance_mode_enabled: "services.eventsTypeMaintenanceModeChanged",
  maintenance_mode_uri_updated: "services.eventsTypeMaintenanceModeUriUpdated",
  edge_cache_enabled: "services.eventsTypeEdgeCacheEnabled",
  edge_cache_disabled: "services.eventsTypeEdgeCacheDisabled",
  edge_cache_purged: "services.eventsTypeEdgeCachePurged",
  env_vars_changed: "services.eventsTypeEnvVarsChanged",
  service_environment_changed: "services.eventsTypeEnvironmentChanged",
  // A project/environment reassignment (w6/m134) — NOT the env-var fact the
  // similarly named type above records.
  service_moved: "services.eventsTypeServiceMoved",
  env_group_linked: "services.eventsTypeEnvGroupLinked",
  env_group_unlinked: "services.eventsTypeEnvGroupUnlinked",
  auto_deploy_enabled: "services.eventsTypeAutoDeployChanged",
  auto_deploy_disabled: "services.eventsTypeAutoDeployChanged",
  auto_deploy_changed: "services.eventsTypeAutoDeployChanged",
  idle_timeout_changed: "services.eventsTypeIdleTimeoutChanged",
  display_name_changed: "services.eventsTypeDisplayNameChanged",
  custom_domain_added: "services.eventsTypeCustomDomainAdded",
  custom_domain_removed: "services.eventsTypeCustomDomainRemoved",
  custom_domain_verified: "services.eventsTypeCustomDomainVerified",
  disk_created: "services.eventsTypeDiskCreated",
  disk_updated: "services.eventsTypeDiskUpdated",
  disk_deleted: "services.eventsTypeDiskDeleted",
  disk_snapshot_restored: "services.eventsTypeDiskSnapshotRestored",
  notify_on_fail_changed: "services.eventsTypeNotificationsChanged",
  subdomain_policy_changed: "services.eventsTypeSubdomainPolicyChanged",
  publish_path_changed: "services.eventsTypeStaticSiteChanged",
  routes_changed: "services.eventsTypeStaticSiteChanged",
  headers_changed: "services.eventsTypeStaticSiteChanged",
  root_directory_changed: "services.eventsTypeBuildSettingsChanged",
  dockerfile_path_changed: "services.eventsTypeBuildSettingsChanged",
  docker_context_changed: "services.eventsTypeBuildSettingsChanged",
  // Its own label rather than the build-settings bucket: a port change moves
  // where the platform routes and health-checks, and it rolls the pods — the
  // one config change a reader diagnosing "my service answers nothing" most
  // needs to spot in the feed (w4/m121).
  port_changed: "services.eventsTypePortChanged",
  build_filter_changed: "services.eventsTypeBuildSettingsChanged",
  commands_changed: "services.eventsTypeBuildSettingsChanged",
  source_changed: "services.eventsTypeBuildSettingsChanged",
  pre_deploy_command_changed: "services.eventsTypeBuildSettingsChanged",
  max_shutdown_delay_changed: "services.eventsTypeBuildSettingsChanged",
  deploy_hook_regenerated: "services.eventsTypeBuildSettingsChanged",
  ip_allow_list_changed: "services.eventsTypeServiceChanged",
};

export function serviceEventLabelKey(type: string): string {
  return LABEL_KEYS[type] ?? "services.eventsTypeServiceChanged";
}

/**
 * A Maintenance Mode toggle's title by which way it went, Render's dynamic
 * title (`P`, w37/033), shared by the Events row and the Metrics timeline
 * (w3-routine/254). Null for a toggle recorded before its `enabled` was kept
 * (w3-routine/m317): that row keeps the catalog title.
 */
export function maintenanceModeTitleKey(enabled: boolean | null | undefined) {
  if (enabled === true) return "metrics.eventMaintenanceModeEnabled" as const;
  if (enabled === false) return "metrics.eventMaintenanceModeDisabled" as const;
  return null;
}

// The feed row shares one title across each of these clusters on purpose (the
// row's detail line names the field), but a filter checkbox has no detail
// line: eight "Build and deploy settings changed" options cannot be told apart
// or selected by name (w4/223). The filter alone uses these specific labels.
const FILTER_LABEL_KEYS: Record<string, string> = {
  auto_deploy_enabled: "services.eventsFilterType.autoDeployEnabled",
  auto_deploy_disabled: "services.eventsFilterType.autoDeployDisabled",
  auto_deploy_changed: "services.eventsFilterType.autoDeployChanged",
  publish_path_changed: "services.eventsFilterType.publishPathChanged",
  routes_changed: "services.eventsFilterType.routesChanged",
  headers_changed: "services.eventsFilterType.headersChanged",
  root_directory_changed: "services.eventsFilterType.rootDirectoryChanged",
  dockerfile_path_changed: "services.eventsFilterType.dockerfilePathChanged",
  docker_context_changed: "services.eventsFilterType.dockerContextChanged",
  build_filter_changed: "services.eventsFilterType.buildFilterChanged",
  commands_changed: "services.eventsFilterType.commandsChanged",
  source_changed: "services.eventsFilterType.sourceChanged",
  pre_deploy_command_changed:
    "services.eventsFilterType.preDeployCommandChanged",
  max_shutdown_delay_changed:
    "services.eventsFilterType.maxShutdownDelayChanged",
  deploy_hook_regenerated: "services.eventsFilterType.deployHookRegenerated",
};

export function serviceEventFilterLabelKey(type: string): string {
  return FILTER_LABEL_KEYS[type] ?? serviceEventLabelKey(type);
}

// serviceEventHasExplicitLabel distinguishes "catalogued, and deliberately shown
// under the generic label" (ip_allow_list_changed) from "not catalogued at all",
// which serviceEventLabelKey's return value cannot: both yield
// services.eventsTypeServiceChanged. Only the drift guard needs the difference.
export function serviceEventHasExplicitLabel(type: string): boolean {
  return Object.hasOwn(LABEL_KEYS, type);
}

/** Every catalogued type, for membership checks. */
export const CATALOG_TYPES: ReadonlySet<string> = new Set(SERVICE_EVENT_TYPES);

// Render's GraphQL ServiceEvent union names for the types its Events page
// writes into `?et=` (from Render's `ServiceEvent` possibleTypes and
// `serviceEventsPicker`, verified 2026-11-29). Types absent from Render's
// GraphQL union keep bex's snake_case wire type in `?et=` (w3/160).
const RENDER_EVENT_TYPE_BY_BEX: Readonly<Record<string, string>> = {
  artifact_fetch_failed: "ArtifactFetchFailed",
  artifact_source_changed: "ArtifactSourceChanged",
  autoscaling_config_changed: "AutoscalingConfigChanged",
  autoscaling_ended: "AutoscalingEnded",
  autoscaling_started: "AutoscalingStarted",
  branch_deleted: "BranchDeleted",
  build_ended: "BuildEnded",
  build_started: "BuildStarted",
  commit_ignored: "CommitIgnored",
  cron_job_run_ended: "CronJobRunEnded",
  cron_job_run_started: "CronJobRunStarted",
  deploy_ended: "DeployEnded",
  deploy_started: "DeployStarted",
  disk_snapshot_restored: "DiskSnapshotRestored",
  edge_cache_disabled: "EdgeCacheDisabled",
  edge_cache_enabled: "EdgeCacheEnabled",
  edge_cache_purged: "EdgeCachePurged",
  image_pull_failed: "ImagePullFailed",
  initial_deploy_hook_ended: "InitialDeployHookEnded",
  initial_deploy_hook_started: "InitialDeployHookStarted",
  instance_count_changed: "ExtraInstancesChanged",
  maintenance_mode_enabled: "MaintenanceModeEnabled",
  maintenance_mode_uri_updated: "MaintenanceModeURIUpdated",
  pipeline_minutes_exhausted: "PipelineMinutesExhausted",
  plan_changed: "PlanChanged",
  pre_deploy_ended: "PreDeployEnded",
  pre_deploy_started: "PreDeployStarted",
  server_available: "ServerAvailable",
  server_failed: "ServerFailed",
  server_hardware_failure: "ServerHardwareFailure",
  server_restarted: "ServerRestarted",
  service_disk_usage_high: "ServiceDiskUsageHigh",
  service_disk_usage_recovered: "ServiceDiskUsageRecovered",
  service_resumed: "ServiceResumed",
  service_suspended: "ServiceSuspended",
  suspender_added: "SuspenderAdded",
  suspender_removed: "SuspenderRemoved",
};

const BEX_EVENT_TYPE_BY_RENDER: Readonly<Record<string, string>> =
  Object.fromEntries(
    Object.entries(RENDER_EVENT_TYPE_BY_BEX).map(([bex, render]) => [
      render,
      bex,
    ]),
  );

/** A bex wire type in Render's `?et=` spelling, or its snake_case where Render has none. */
export function renderEventType(type: string): string {
  return Object.hasOwn(RENDER_EVENT_TYPE_BY_BEX, type)
    ? RENDER_EVENT_TYPE_BY_BEX[type]
    : type;
}

/** The longest catalogued type: a name's camelCase spelling is never longer. */
const LONGEST_TYPE = Math.max(
  ...SERVICE_EVENT_TYPES.map((type) => type.length),
);

/** A Render event type name (or bex's own) as bex's wire type. */
function bexEventType(name: string): string {
  if (Object.hasOwn(BEX_EVENT_TYPE_BY_RENDER, name)) {
    return BEX_EVENT_TYPE_BY_RENDER[name];
  }
  // A name longer than every catalogued type names none of them, so it is
  // never converted, and the conversion's work stays bounded by that length.
  if (name.length > LONGEST_TYPE) return name;
  return name
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1_$2")
    .toLowerCase();
}

/**
 * The types the Events filter hides for Render's `?et=` (w3/m707): its
 * Events page keeps the types it shows in the URL, comma-separated by their
 * GraphQL names (`et=DeployEnded,ServerFailed`; Render's
 * `serviceEventsPicker`), so a link opens filtered to them. Every catalogued
 * type the value does not name is hidden; a value naming no type bex has
 * hides none, and the feed shows everything, as with no filter.
 */
export function eventTypesHiddenBy(value: string | undefined): Set<string> {
  const shown = new Set(
    (value ?? "")
      .split(",")
      .map((name) => bexEventType(name.trim()))
      .filter((type) => CATALOG_TYPES.has(type)),
  );
  return shown.size === 0
    ? new Set()
    : new Set(SERVICE_EVENT_TYPES.filter((type) => !shown.has(type)));
}

/**
 * Render's `?et=` value for the Events filter's hidden set (w3/160): the
 * shown catalogued types in Render's GraphQL spelling (bex's snake_case
 * where Render has no name), comma-separated. Choosing every type or none
 * removes the key (`undefined`), matching Render's `serviceEventsPicker`.
 */
export function eventTypesQueryFor(
  hidden: ReadonlySet<string>,
): string | undefined {
  if (hidden.size === 0) return undefined;
  const shown = SERVICE_EVENT_TYPES.filter((type) => !hidden.has(type));
  if (shown.length === 0 || shown.length === SERVICE_EVENT_TYPES.length) {
    return undefined;
  }
  return shown.map(renderEventType).join(",");
}

/** The Events tab's search (w3/m707, w3/160): Render's `et`, the event types
 *  shown by the filter (`eventTypesHiddenBy` / `eventTypesQueryFor`). */
export function parseEventsSearch(search: Record<string, unknown>): {
  et?: string;
} {
  return {
    et:
      typeof search.et === "string" && search.et.trim() !== ""
        ? search.et
        : undefined,
  };
}
