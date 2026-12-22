import { isViewerEmail } from "@/common/hooks/use-viewer-email";
import {
  isImageDigest,
  parseDockerImageRef,
} from "@/common/lib/utils/docker-image";
import { shortImageDigest } from "@/features/deploys/lib/deploy-presentation";
import type { ServiceEventView } from "@/features/events/hooks/use-service-events";
import type { DatabaseEventView } from "@/features/metrics/hooks/use-database-events";
import {
  maintenanceModeTitleKey,
  serviceEventHasExplicitLabel,
  serviceEventLabelKey,
} from "@/features/events/service-event-catalog";

// Chart event markers (Render-parity): service events overlaid on every
// metrics chart as a vertical dashed line + an icon badge in a strip above
// the plot, captured live from Render's dashboard (uPlot `.u-over` overlay:
// one full-height dashed line per event x, one 24px icon per event in a
// 30px strip, nearby events collapsed into a count badge).

/** How a marker renders: Render's start/success/failure/neutral treatments. */
export type ChartEventKind = "start" | "success" | "failure" | "info";

/** The closed set of marker label keys — keeps t() calls type-checked. */
export type ChartEventLabelKey =
  | "metrics.eventDeployStarted"
  | "metrics.eventDeployStartedFor"
  | "metrics.eventDeployLiveFor"
  | "metrics.eventDeployLive"
  | "metrics.eventDeployFailedFor"
  | "metrics.eventDeployFailed"
  | "metrics.eventDeployCanceledFor"
  | "metrics.eventDeployCanceled"
  | "metrics.eventDeployEnded"
  | "metrics.eventServerFailedFor"
  | "metrics.eventCommitIgnoredFor"
  | "metrics.eventMaintenanceModeEnabled"
  | "metrics.eventMaintenanceModeDisabled"
  | "metrics.eventInitialDeployHookSucceeded"
  | "metrics.eventInitialDeployHookFailed"
  | "metrics.eventInitialDeployHookCanceled"
  | "metrics.eventBuildStarted"
  | "metrics.eventBuildEnded"
  | "metrics.eventPreDeployStarted"
  | "metrics.eventPreDeployEnded"
  | "metrics.eventJobRunEnded"
  | "metrics.eventBranchDeleted"
  | "metrics.eventServerRestarted"
  | "metrics.eventSuspendedByYou"
  | "metrics.eventSuspendedByTeamMember"
  | "metrics.eventSuspendedByPlatform"
  | "metrics.eventResumedByYou"
  | "metrics.eventResumedByTeamMember"
  | "metrics.eventResumedByPlatform"
  | "metrics.eventManuallyScaledInstances"
  | "metrics.eventAutoscalingStarted"
  | "metrics.eventAutoscalingStartingUp"
  | "metrics.eventAutoscalingStartingDown"
  | "metrics.eventAutoscalingEnded"
  | "metrics.eventAutoscalingScaledUp"
  | "metrics.eventAutoscalingScaledDown"
  | "metrics.eventAutoscalingChanged"
  | "metrics.eventAutoscalingDisabled"
  | "metrics.eventPlanChanged"
  | "metrics.eventsChanged"
  | DatabaseEventLabelKey;

/** A Postgres's marker titles, Render's (w37/m969). */
export type DatabaseEventLabelKey =
  | "metrics.eventDatabaseCreated"
  | "metrics.eventDatabaseAvailable"
  | "metrics.eventDatabaseUnavailable"
  | "metrics.eventDatabaseUnavailableOom"
  | "metrics.eventDatabaseRestarted"
  | "metrics.eventDatabaseBackupStarted"
  | "metrics.eventDatabaseBackupCompleted"
  | "metrics.eventDatabaseBackupFailed"
  | "metrics.eventDatabaseRestored"
  | "metrics.eventDatabaseRestoreFailed"
  | "metrics.eventDatabaseWalArchiveFailed"
  | "metrics.eventDatabasePitrCheckpointStarted"
  | "metrics.eventDatabasePitrCheckpointCompleted"
  | "metrics.eventDatabasePitrCheckpointFailed"
  | "metrics.eventDatabaseUpgradeStarted"
  | "metrics.eventDatabaseUpgradeSucceeded"
  | "metrics.eventDatabaseUpgradeFailed"
  | "metrics.eventDatabaseHaStatusChanged"
  | "metrics.eventDatabaseFailoverStarted"
  | "metrics.eventDatabaseFailoverCompleted"
  | "metrics.eventDatabaseReadReplicasChanged"
  | "metrics.eventDatabaseReadReplicaStale"
  | "metrics.eventDatabasePlanChanged"
  | "metrics.eventDatabaseDiskSizeChanged"
  | "metrics.eventDatabaseDiskAutoscalingEnabled"
  | "metrics.eventDatabaseDiskAutoscalingDisabled"
  | "metrics.eventDatabaseDiskAutoscalingChanged"
  | "metrics.eventDatabaseConnectionPoolEnabled"
  | "metrics.eventDatabaseConnectionPoolDisabled"
  | "metrics.eventDatabaseConnectionPoolToggled"
  | "metrics.eventDatabaseCredentialsCreated"
  | "metrics.eventDatabaseCredentialsDeleted"
  | "metrics.eventDatabaseChanged";

/** A badge's icon where its kind does not pick one (Render's). */
export type ChartEventIcon =
  "check" | "warning" | "close" | "info" | "pause" | "resume" | "allowed";

export interface ChartEventMarker {
  id: string;
  /** Epoch ms of the event. */
  time: number;
  kind: ChartEventKind;
  /** i18n key for the badge tooltip label (metrics.event*). */
  labelKey: ChartEventLabelKey;
  /** Interpolation params for labelKey (e.g. the commit short id). */
  labelParams?: Record<string, string>;
  /**
   * The Events tab's translated label for a catalogued type the marker has no
   * dedicated wording for (w21/017); wins over `fallbackLabel`.
   */
  typeLabelKey?: string;
  /** Humanized event type, shown when labelKey is the generic fallback. */
  fallbackLabel?: string;
  /** Deploy behind this event, when there is one — the badge links to it. */
  deployId?: string;
  /** The badge's icon; absent, the kind picks it. */
  icon?: ChartEventIcon;
}

// deploy_ended's wire deployStatus is Render's outcome enum — exactly
// "succeeded" | "canceled" | "failed" (store.RenderDeployStatus). The raw
// internal statuses are accepted too, defensively.
const SUCCEEDED_DEPLOY_STATUSES = new Set(["succeeded", "live"]);
const FAILED_DEPLOY_STATUSES = new Set([
  "failed",
  "build_failed",
  "pre_deploy_failed",
  "update_failed",
]);

/**
 * Maps the service-event feed to chart markers for the current window.
 * Same window semantics as filterTimelineEvents; events without a parseable
 * timestamp never mark a chart. viewerEmail tells the viewer's own suspend or
 * resume ("by you") from a teammate's (w37/032).
 */
export function toChartEventMarkers(
  events: ServiceEventView[],
  startTime: string,
  endTime: string,
  viewerEmail: string | null = null,
): ChartEventMarker[] {
  return markersInWindow(events, startTime, endTime, (event) => ({
    deployId: event.details?.deployId || undefined,
    ...describeEvent(event, viewerEmail),
  }));
}

/** The window's events as markers, oldest first; describe gives each's look. */
function markersInWindow<E extends { id: string; timestamp?: string | null }>(
  events: readonly E[],
  startTime: string,
  endTime: string,
  describe: (event: E) => Omit<ChartEventMarker, "id" | "time">,
  timeOf: (event: E) => string | null | undefined = (event) => event.timestamp,
): ChartEventMarker[] {
  const start = Date.parse(startTime);
  const end = Date.parse(endTime);
  const markers: ChartEventMarker[] = [];
  for (const event of events) {
    const time = Date.parse(timeOf(event) ?? "");
    if (!Number.isFinite(time) || time < start || time > end) continue;
    markers.push({ id: event.id, time, ...describe(event) });
  }
  return markers.sort((a, b) => a.time - b.time);
}

const INITIAL_DEPLOY_HOOK_STATUS_KEYS: Readonly<
  Record<string, ChartEventLabelKey>
> = {
  succeeded: "metrics.eventInitialDeployHookSucceeded",
  failed: "metrics.eventInitialDeployHookFailed",
  canceled: "metrics.eventInitialDeployHookCanceled",
};

type DescribedEvent = Pick<
  ChartEventMarker,
  | "kind"
  | "labelKey"
  | "labelParams"
  | "fallbackLabel"
  | "typeLabelKey"
  | "icon"
>;

/** A lifecycle-step fact's status (w7/m66) → a marker kind for its color. */
function lifecycleKind(status: string): ChartEventKind {
  if (status === "succeeded") return "success";
  if (status === "failed") return "failure";
  return "info"; // canceled / unknown
}

/**
 * Short identifier for a deploy event's dynamic title (Render's `P`, w37/033,
 * w37/m1121): the 7-character commit SHA when present, else the first 7 hex
 * digits of the digest the image resolved to (`imageSha`), else those of a
 * digest-pinned image reference (or bare digest). A deploy with none returns
 * "" so callers fall back to the plain deploy title.
 */
function deployShortRef(details: ServiceEventView["details"]): string {
  const commit = details?.commitId?.trim();
  if (commit) return commit.slice(0, 7);
  const resolved = shortImageDigest(details?.imageSha);
  if (resolved) return resolved;
  const image = details?.image?.trim();
  if (!image) return "";
  const parsed = parseDockerImageRef(image);
  if (parsed?.digest) return shortImageDigest(parsed.digest);
  if (isImageDigest(image)) return shortImageDigest(image);
  return "";
}

/** A deploy event's look: uses the `for {commit}` title when a short ref exists. */
function describeDeployEvent(
  kind: ChartEventKind,
  commit: string,
  withRef: ChartEventLabelKey,
  plain: ChartEventLabelKey,
  icon?: ChartEventIcon,
): DescribedEvent {
  return {
    kind,
    ...(icon ? { icon } : {}),
    ...(commit
      ? { labelKey: withRef, labelParams: { commit } }
      : { labelKey: plain }),
  };
}

/** Direction of an autoscaling transition when both distinct counts are recorded. */
function autoscalingDirection(
  details: ServiceEventView["details"],
): "up" | "down" | null {
  const from =
    details?.fromInstances ?? details?.fromCount ?? details?.instanceCountFrom;
  const to =
    details?.toInstances ?? details?.toCount ?? details?.instanceCountTo;
  if (from == null || to == null || from === to) return null;
  return to > from ? "up" : "down";
}

/**
 * Whether an `autoscaling_config_changed` event turned autoscaling off:
 * `apps.DeleteAutoscaling` records prior bounds with null target bounds,
 * whereas pre-migration rows carry neither side and keep the neutral title.
 */
function isAutoscalingDisabled(details: ServiceEventView["details"]): boolean {
  return (
    details?.autoscalingMinTo == null &&
    details?.autoscalingMaxTo == null &&
    (details?.autoscalingMinFrom != null || details?.autoscalingMaxFrom != null)
  );
}

/** The kind + label for one event — the timeline's taxonomy, Render's styling. */
function describeEvent(
  event: ServiceEventView,
  viewerEmail: string | null,
): DescribedEvent {
  const type = event.type ?? "";
  switch (type) {
    case "deploy_started":
      return describeDeployEvent(
        "start",
        deployShortRef(event.details),
        "metrics.eventDeployStartedFor",
        "metrics.eventDeployStarted",
      );
    case "zero_downtime_redeploy_started":
      return {
        kind: "start",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "zero_downtime_redeploy_ended":
      return {
        kind: "success",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "server_failed": {
      const instance = event.details?.instanceId?.trim().slice(-5);
      return instance
        ? {
            kind: "failure",
            icon: "warning",
            labelKey: "metrics.eventServerFailedFor",
            labelParams: { instance },
          }
        : {
            kind: "failure",
            icon: "warning",
            labelKey: "metrics.eventsChanged",
            typeLabelKey: serviceEventLabelKey(type),
          };
    }
    case "server_available":
      return {
        kind: "success",
        icon: "check",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "artifact_fetch_failed":
      return {
        kind: "failure",
        icon: "warning",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "initial_deploy_hook_started":
      return {
        kind: "start",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "initial_deploy_hook_ended": {
      const status = (event.details?.status ?? "").trim().toLowerCase();
      const labelKey = Object.hasOwn(INITIAL_DEPLOY_HOOK_STATUS_KEYS, status)
        ? INITIAL_DEPLOY_HOOK_STATUS_KEYS[status]
        : undefined;
      return labelKey
        ? { kind: "info", labelKey }
        : {
            kind: "info",
            labelKey: "metrics.eventsChanged",
            typeLabelKey: serviceEventLabelKey(type),
          };
    }
    case "commit_ignored": {
      const commit = event.details?.commitId?.trim().slice(0, 7);
      return commit
        ? {
            kind: "info",
            labelKey: "metrics.eventCommitIgnoredFor",
            labelParams: { commit },
          }
        : {
            kind: "info",
            labelKey: "metrics.eventsChanged",
            typeLabelKey: serviceEventLabelKey(type),
          };
    }
    case "maintenance_mode_enabled": {
      const labelKey = maintenanceModeTitleKey(
        event.details?.maintenanceEnabled,
      );
      return labelKey
        ? { kind: "info", labelKey }
        : {
            kind: "info",
            labelKey: "metrics.eventsChanged",
            typeLabelKey: serviceEventLabelKey(type),
          };
    }
    case "edge_cache_enabled":
      return {
        kind: "success",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "build_started":
      return { kind: "start", labelKey: "metrics.eventBuildStarted" };
    case "pre_deploy_started":
      return { kind: "start", labelKey: "metrics.eventPreDeployStarted" };
    case "build_ended":
      return {
        kind: lifecycleKind(event.details?.status ?? ""),
        labelKey: "metrics.eventBuildEnded",
      };
    case "pre_deploy_ended":
      return {
        kind: lifecycleKind(event.details?.status ?? ""),
        labelKey: "metrics.eventPreDeployEnded",
      };
    case "job_run_ended":
      return {
        kind: lifecycleKind(event.details?.status ?? ""),
        labelKey: "metrics.eventJobRunEnded",
      };
    case "branch_deleted":
      return { kind: "info", labelKey: "metrics.eventBranchDeleted" };
    case "deploy_ended": {
      const status = event.details?.deployStatus ?? "";
      const commit = deployShortRef(event.details);
      if (SUCCEEDED_DEPLOY_STATUSES.has(status)) {
        return describeDeployEvent(
          "success",
          commit,
          "metrics.eventDeployLiveFor",
          "metrics.eventDeployLive",
        );
      }
      if (FAILED_DEPLOY_STATUSES.has(status)) {
        return describeDeployEvent(
          "failure",
          commit,
          "metrics.eventDeployFailedFor",
          "metrics.eventDeployFailed",
          "close",
        );
      }
      if (status === "canceled") {
        return describeDeployEvent(
          "info",
          commit,
          "metrics.eventDeployCanceledFor",
          "metrics.eventDeployCanceled",
          "close",
        );
      }
      return { kind: "info", labelKey: "metrics.eventDeployEnded" };
    }
    case "server_restarted":
      return { kind: "info", labelKey: "metrics.eventServerRestarted" };
    case "suspender_added":
    case "suspender_removed":
      return describeSuspenderEvent(type, event.details, viewerEmail);
    case "service_resumed":
      return {
        kind: "info",
        icon: "resume",
        labelKey: "metrics.eventsChanged",
        typeLabelKey: serviceEventLabelKey(type),
      };
    case "instance_count_changed":
      return { kind: "info", labelKey: "metrics.eventManuallyScaledInstances" };
    case "autoscaling_started": {
      const direction = autoscalingDirection(event.details);
      return {
        kind: "start",
        labelKey:
          direction === "up"
            ? "metrics.eventAutoscalingStartingUp"
            : direction === "down"
              ? "metrics.eventAutoscalingStartingDown"
              : "metrics.eventAutoscalingStarted",
      };
    }
    case "autoscaling_ended": {
      const direction = autoscalingDirection(event.details);
      return {
        kind: "success",
        labelKey:
          direction === "up"
            ? "metrics.eventAutoscalingScaledUp"
            : direction === "down"
              ? "metrics.eventAutoscalingScaledDown"
              : "metrics.eventAutoscalingEnded",
      };
    }
    case "autoscaling_config_changed":
      return {
        kind: "info",
        labelKey: isAutoscalingDisabled(event.details)
          ? "metrics.eventAutoscalingDisabled"
          : "metrics.eventAutoscalingChanged",
      };
    case "plan_changed":
      return { kind: "info", labelKey: "metrics.eventPlanChanged" };
    default:
      if (type && serviceEventHasExplicitLabel(type)) {
        return {
          kind: "info",
          labelKey: "metrics.eventsChanged",
          typeLabelKey: serviceEventLabelKey(type),
        };
      }
      return {
        kind: "info",
        labelKey: "metrics.eventsChanged",
        fallbackLabel: type ? type.replaceAll("_", " ") : undefined,
      };
  }
}

/**
 * The time a Postgres event sits at on the charts and in the event timeline, as
 * Render's `D` (`event-timeline-utils-*.js`, w37/m1014): a WAL archive failure
 * sits at its `coverageEnd` (when archive coverage stopped advancing), falling
 * back to its `timestamp` when unobserved; every other event sits at its
 * `timestamp`.
 */
export function databaseEventTime(
  event: Pick<DatabaseEventView, "type" | "timestamp" | "details">,
): string | null | undefined {
  if (event.type === "postgres_wal_archive_failed") {
    const coverageEnd = event.details?.coverageEnd;
    if (coverageEnd && Number.isFinite(Date.parse(coverageEnd))) {
      return coverageEnd;
    }
  }
  return event.timestamp;
}

/**
 * Maps a Postgres's events (w37/m969) to chart markers for the window, as
 * toChartEventMarkers maps a service's, with Render's title and badge status
 * for each type (docs/render-artifacts/metrics-page.md, Postgres event
 * markers). Places a WAL archive failure at its coverage end when recorded
 * (databaseEventTime, w37/m1014), so both the charts and the event timeline
 * order, group by day and time it there. viewerEmail tells the viewer's own
 * suspend or resume ("by you") from a teammate's (w37/m1013).
 */
export function toDatabaseEventMarkers(
  events: readonly DatabaseEventView[],
  startTime: string,
  endTime: string,
  viewerEmail: string | null = null,
): ChartEventMarker[] {
  return markersInWindow(
    events,
    startTime,
    endTime,
    (event) => describeDatabaseEvent(event, viewerEmail),
    databaseEventTime,
  );
}

type DatabaseMarkerLook = Pick<
  ChartEventMarker,
  "kind" | "labelKey" | "fallbackLabel" | "icon"
>;

// Render's status for each type (event-timeline-utils' status switch):
// success, outlined (started), critical and neutral are the markers' success,
// start, failure and info. Its icon switch gives a success a check, an outage
// or a WAL archive failure a warning, another failure a cross, and the rest
// the info icon.
const DATABASE_EVENT_LOOKS: Record<string, DatabaseMarkerLook> = {
  postgres_created: { kind: "info", labelKey: "metrics.eventDatabaseCreated" },
  postgres_available: {
    kind: "success",
    labelKey: "metrics.eventDatabaseAvailable",
    icon: "check",
  },
  postgres_unavailable: {
    kind: "failure",
    labelKey: "metrics.eventDatabaseUnavailable",
    icon: "warning",
  },
  postgres_restarted: {
    kind: "info",
    labelKey: "metrics.eventDatabaseRestarted",
  },
  postgres_backup_started: {
    kind: "start",
    labelKey: "metrics.eventDatabaseBackupStarted",
    icon: "info",
  },
  postgres_backup_completed: {
    kind: "success",
    labelKey: "metrics.eventDatabaseBackupCompleted",
    icon: "check",
  },
  postgres_backup_failed: {
    kind: "failure",
    labelKey: "metrics.eventDatabaseBackupFailed",
    icon: "close",
  },
  postgres_restore_succeeded: {
    kind: "success",
    labelKey: "metrics.eventDatabaseRestored",
    icon: "check",
  },
  postgres_restore_failed: {
    kind: "failure",
    labelKey: "metrics.eventDatabaseRestoreFailed",
    icon: "close",
  },
  postgres_wal_archive_failed: {
    kind: "failure",
    labelKey: "metrics.eventDatabaseWalArchiveFailed",
    icon: "warning",
  },
  postgres_pitr_checkpoint_started: {
    kind: "start",
    labelKey: "metrics.eventDatabasePitrCheckpointStarted",
    icon: "info",
  },
  postgres_pitr_checkpoint_completed: {
    kind: "success",
    labelKey: "metrics.eventDatabasePitrCheckpointCompleted",
    icon: "check",
  },
  postgres_pitr_checkpoint_failed: {
    kind: "failure",
    labelKey: "metrics.eventDatabasePitrCheckpointFailed",
    icon: "close",
  },
  postgres_upgrade_started: {
    kind: "start",
    labelKey: "metrics.eventDatabaseUpgradeStarted",
    icon: "info",
  },
  postgres_upgrade_succeeded: {
    kind: "success",
    labelKey: "metrics.eventDatabaseUpgradeSucceeded",
    icon: "check",
  },
  postgres_upgrade_failed: {
    kind: "failure",
    labelKey: "metrics.eventDatabaseUpgradeFailed",
    icon: "close",
  },
  postgres_ha_status_changed: {
    kind: "info",
    labelKey: "metrics.eventDatabaseHaStatusChanged",
  },
  postgres_read_replicas_changed: {
    kind: "info",
    labelKey: "metrics.eventDatabaseReadReplicasChanged",
  },
  postgres_read_replica_stale: {
    kind: "info",
    labelKey: "metrics.eventDatabaseReadReplicaStale",
  },
  plan_changed: { kind: "info", labelKey: "metrics.eventDatabasePlanChanged" },
  postgres_disk_size_changed: {
    kind: "info",
    labelKey: "metrics.eventDatabaseDiskSizeChanged",
  },
  postgres_credentials_created: {
    kind: "info",
    labelKey: "metrics.eventDatabaseCredentialsCreated",
  },
  postgres_credentials_deleted: {
    kind: "info",
    labelKey: "metrics.eventDatabaseCredentialsDeleted",
  },
};

/** Which of three titles a toggle reads, by the value it set. */
function toggled(
  enabled: boolean | null | undefined,
  on: DatabaseEventLabelKey,
  off: DatabaseEventLabelKey,
  unknown: DatabaseEventLabelKey,
): DatabaseMarkerLook {
  return {
    kind: "info",
    labelKey: enabled == null ? unknown : enabled ? on : off,
  };
}

type SuspenderDetails = {
  actor?: string | null;
  suspendedByUser?: { email?: string | null } | null;
  resumedByUser?: { email?: string | null } | null;
};

/**
 * A suspend's or a resume's title, as Render's `P` words it (w37/m1013,
 * w37/032): its owner's by you or by team member, the platform's (any other
 * actor, or a person-less one) by bex, which is Render's "by Render".
 */
function suspenderTitle(
  actor: string,
  email: string | null | undefined,
  viewerEmail: string | null,
  titles: Record<"you" | "teamMember" | "platform", ChartEventLabelKey>,
): ChartEventLabelKey {
  const trimmedEmail = email?.trim();
  if (actor !== "user" || !trimmedEmail) return titles.platform;
  return isViewerEmail(trimmedEmail, viewerEmail)
    ? titles.you
    : titles.teamMember;
}

/**
 * Shared title and icon rule for `suspender_added` and `suspender_removed` on
 * both services and Postgres databases (Render's `P` and `A`, w37/m1013,
 * w37/032): neutral kind, pause for a suspend, allowed for billing's lifting,
 * and resume for any other resume.
 */
function describeSuspenderEvent(
  type: "suspender_added" | "suspender_removed",
  details: SuspenderDetails | null | undefined,
  viewerEmail: string | null,
): Pick<ChartEventMarker, "kind" | "icon" | "labelKey"> {
  const actor = (details?.actor ?? "").trim().toLowerCase();
  if (type === "suspender_added") {
    return {
      kind: "info",
      icon: "pause",
      labelKey: suspenderTitle(
        actor,
        details?.suspendedByUser?.email,
        viewerEmail,
        {
          you: "metrics.eventSuspendedByYou",
          teamMember: "metrics.eventSuspendedByTeamMember",
          platform: "metrics.eventSuspendedByPlatform",
        },
      ),
    };
  }
  // Render's badge says a billing suspension's end is allowed again.
  return {
    kind: "info",
    icon: actor === "billing" ? "allowed" : "resume",
    labelKey: suspenderTitle(
      actor,
      details?.resumedByUser?.email,
      viewerEmail,
      {
        you: "metrics.eventResumedByYou",
        teamMember: "metrics.eventResumedByTeamMember",
        platform: "metrics.eventResumedByPlatform",
      },
    ),
  };
}

/** Reports whether a Postgres unavailable event's details mark an OOM kill. */
export function isDatabaseOomEvent(
  details: DatabaseEventView["details"],
): boolean {
  return Boolean(details?.oom || details?.reasonCode === "oom_killed");
}

/** One Postgres event's look: Render's title, status and icon. */
function describeDatabaseEvent(
  event: DatabaseEventView,
  viewerEmail: string | null,
): DatabaseMarkerLook {
  const type = event.type ?? "";
  const details = event.details;
  switch (type) {
    case "suspender_added":
    case "suspender_removed":
      return describeSuspenderEvent(type, details, viewerEmail);
    case "postgres_unavailable":
      // Render titles an outage the instance ran out of memory in apart.
      return isDatabaseOomEvent(details)
        ? {
            ...DATABASE_EVENT_LOOKS[type],
            labelKey: "metrics.eventDatabaseUnavailableOom",
          }
        : DATABASE_EVENT_LOOKS[type];
    case "postgres_cluster_leader_changed":
      // A failover with its new leader has completed; one without, started.
      return details?.leaderId
        ? {
            kind: "success",
            labelKey: "metrics.eventDatabaseFailoverCompleted",
            icon: "info",
          }
        : {
            kind: "start",
            labelKey: "metrics.eventDatabaseFailoverStarted",
            icon: "info",
          };
    case "postgres_ha_status_changed":
      // Render titles it by its message when it has one.
      return {
        ...DATABASE_EVENT_LOOKS[type],
        fallbackLabel: details?.message || undefined,
      };
    case "postgres_connection_pool_enabled_changed":
      return toggled(
        details?.enabled,
        "metrics.eventDatabaseConnectionPoolEnabled",
        "metrics.eventDatabaseConnectionPoolDisabled",
        "metrics.eventDatabaseConnectionPoolToggled",
      );
    case "postgres_disk_autoscaling_enabled_changed":
      return toggled(
        details?.enabled,
        "metrics.eventDatabaseDiskAutoscalingEnabled",
        "metrics.eventDatabaseDiskAutoscalingDisabled",
        "metrics.eventDatabaseDiskAutoscalingChanged",
      );
  }
  return (
    DATABASE_EVENT_LOOKS[type] ?? {
      kind: "info",
      labelKey: "metrics.eventDatabaseChanged",
      fallbackLabel: type ? type.replaceAll("_", " ") : undefined,
    }
  );
}

/** Markers sharing one x position on a chart (Render's "2" count badge). */
export interface MarkerCluster {
  /** viewBox x of the cluster's line + badge. */
  x: number;
  markers: ChartEventMarker[];
}

/**
 * Groups markers whose chart-x positions would overlap into one cluster —
 * Render collapses overlapping event icons into a count badge. xForT is the
 * chart's own time→x mapping so lines land exactly on the plotted samples'
 * scale; x is clamped into [minX, maxX] (an event just past the newest
 * sample still marks the plot edge instead of vanishing).
 */
export function clusterMarkers(
  markers: ChartEventMarker[],
  xForT: (t: number) => number,
  minX: number,
  maxX: number,
  threshold = 20,
): MarkerCluster[] {
  const placed = markers
    .map((m) => ({ m, x: Math.min(maxX, Math.max(minX, xForT(m.time))) }))
    .sort((a, b) => a.x - b.x);
  const clusters: { xs: number[]; markers: ChartEventMarker[] }[] = [];
  for (const { m, x } of placed) {
    const last = clusters[clusters.length - 1];
    if (last && x - last.xs[0] <= threshold) {
      last.xs.push(x);
      last.markers.push(m);
    } else {
      clusters.push({ xs: [x], markers: [m] });
    }
  }
  return clusters.map((c) => ({
    x: c.xs.reduce((sum, x) => sum + x, 0) / c.xs.length,
    markers: c.markers,
  }));
}

/**
 * A marker's title, as its badge and the event timeline name the event: the
 * Events tab's label for a catalogued type, the humanized type for an
 * uncatalogued one, else the marker's own wording.
 */
export function chartEventLabel(
  marker: ChartEventMarker,
  t: (
    key:
      | ChartEventMarker["labelKey"]
      | NonNullable<ChartEventMarker["typeLabelKey"]>,
    params?: Record<string, string>,
  ) => string,
): string {
  if (marker.typeLabelKey) return t(marker.typeLabelKey);
  if (marker.fallbackLabel) return marker.fallbackLabel;
  return t(marker.labelKey, marker.labelParams);
}
