import { Link } from "@tanstack/react-router";
import type { Translate } from "@/common/hooks/use-translations";
import { isViewerEmail } from "@/common/hooks/use-viewer-email";
import { formatDuration } from "@/common/lib/format/format-duration";
import { LocalDateTimeWithZone } from "@/common/components/local-time";
import { Button } from "@/common/components/ui/button";
import {
  byMember,
  suspenderTriggerRows,
} from "@/features/metrics/components/event-detail-helpers";
import type {
  EventTimelineDetailRow,
  EventTimelineDetails,
} from "@/features/metrics/components/event-timeline-panel";
import type { DatabaseEventView } from "@/features/metrics/hooks/use-database-events";
import { isDatabaseOomEvent } from "@/features/metrics/lib/chart-events";

const BACKUP_FAILURE_REASON_KEYS = {
  RETRIES_EXHAUSTED: "metrics.eventDetailBackupRetriesExhausted",
  TIMED_OUT: "metrics.eventDetailBackupTimedOut",
} as const;

type BackupFailureReasonKey =
  (typeof BACKUP_FAILURE_REASON_KEYS)[keyof typeof BACKUP_FAILURE_REASON_KEYS];

function backupFailureReasonKey(
  reason: string | null | undefined,
): BackupFailureReasonKey | undefined {
  if (!reason || !Object.hasOwn(BACKUP_FAILURE_REASON_KEYS, reason)) {
    return undefined;
  }
  return BACKUP_FAILURE_REASON_KEYS[
    reason as keyof typeof BACKUP_FAILURE_REASON_KEYS
  ];
}

type ActorTriggerVerb = "restarted" | "started" | "changed";

const ACTOR_TRIGGER_KEYS = {
  restarted: {
    byYou: "metrics.eventDetailRestartedByYou",
    byMember: "metrics.eventDetailRestartedBy",
  },
  started: {
    byYou: "metrics.eventDetailStartedByYou",
    byMember: "metrics.eventDetailStartedBy",
  },
  changed: {
    byYou: "metrics.eventDetailChangedByYou",
    byMember: "metrics.eventDetailChangedBy",
  },
} as const;

function actorTriggerRow(
  verb: ActorTriggerVerb,
  email: string,
  viewerEmail: string | null,
  t: Translate,
): EventTimelineDetailRow {
  const keys = ACTOR_TRIGGER_KEYS[verb];
  return {
    label: t("metrics.eventDetailTrigger"),
    value: isViewerEmail(email, viewerEmail)
      ? t(keys.byYou)
      : byMember(email, (values) => t(keys.byMember, values)),
  };
}

/** Render's `ye` (`events-loaded-tracking-*.js`): valid timestamp with year > 1. */
function isValidRestoreTargetTime(
  iso: string | null | undefined,
): iso is string {
  if (typeof iso !== "string" || iso === "") return false;
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return false;
  const d = new Date(ms);
  return d.getUTCFullYear() > 1 && d.getFullYear() > 1;
}

/**
 * A Postgres event's actions and details in its Metrics timeline, as
 * Render's (`Se` in `events-loaded-tracking-*.js`, read 2026-12-11 and
 * 2026-12-14; w37/m1007, w37/m1013, w37/m1014, w37/m1114): a plan change's
 * From and To with "Update compute plan" when it moved to the current plan;
 * an outage's out-of-memory reason; who restarted it, started its upgrade, or
 * changed HA (or "bex" for a system HA change); a backup or PITR checkpoint's
 * starter, duration, and failure reason; a failover's new primary; the WAL
 * archive failure's note; a restore's source database link and target time;
 * and a suspend's or resume's Trigger. Every other emitted type has none, as
 * on Render.
 */
export function databaseEventDetails(
  event: DatabaseEventView,
  {
    t,
    language,
    viewerEmail,
    databaseId,
    plan,
  }: {
    t: Translate;
    language?: string;
    viewerEmail: string | null;
    databaseId: string;
    /** The database's plan now, which a plan change may have moved it to. */
    plan?: string | null;
  },
): EventTimelineDetails {
  const details = event.details;
  switch (event.type) {
    case "plan_changed":
      return {
        actions:
          details?.planTo && details.planTo === plan ? (
            <Button asChild variant="outline" size="sm">
              <Link
                to="/databases/$databaseId/plan"
                params={{ databaseId }}
                target="_blank"
              >
                {t("metrics.eventDetailUpdatePlan")}
              </Link>
            </Button>
          ) : undefined,
        details: [
          { label: t("metrics.eventDetailFrom"), value: details?.planFrom },
          { label: t("metrics.eventDetailTo"), value: details?.planTo },
        ],
      };
    case "postgres_unavailable":
      return isDatabaseOomEvent(details)
        ? {
            details: [
              {
                label: t("metrics.eventDetailReason"),
                value: t("metrics.eventDetailDatabaseOom"),
              },
            ],
          }
        : {};
    case "postgres_restarted":
    case "postgres_upgrade_started": {
      const email = details?.user?.email;
      if (!email) return {};
      const verb =
        event.type === "postgres_restarted" ? "restarted" : "started";
      return {
        details: [actorTriggerRow(verb, email, viewerEmail, t)],
      };
    }
    case "postgres_ha_status_changed": {
      const email = details?.user?.email;
      if (email) {
        return {
          details: [actorTriggerRow("changed", email, viewerEmail, t)],
        };
      }
      if (details?.system) {
        return {
          details: [
            {
              label: t("metrics.eventDetailTrigger"),
              value: t("metrics.eventDetailSystemTrigger"),
            },
          ],
        };
      }
      return {};
    }
    case "postgres_backup_started":
    case "postgres_backup_completed":
    case "postgres_backup_failed":
    case "postgres_pitr_checkpoint_completed":
    case "postgres_pitr_checkpoint_failed": {
      const rows: EventTimelineDetailRow[] = [];
      const isBackup = event.type.startsWith("postgres_backup_");
      const isStarted = event.type === "postgres_backup_started";
      const isFailed = event.type.endsWith("_failed");
      const email = isBackup ? details?.user?.email : undefined;
      if (email) {
        rows.push(actorTriggerRow("started", email, viewerEmail, t));
      }
      if (
        !isStarted &&
        typeof details?.runtimeInSeconds === "number" &&
        details.runtimeInSeconds > 0
      ) {
        rows.push({
          label: t("metrics.eventDetailDuration"),
          value: formatDuration(details.runtimeInSeconds * 1000, language),
        });
      }
      const reasonKey = isFailed
        ? backupFailureReasonKey(details?.backupFailureReason)
        : undefined;
      if (reasonKey) {
        rows.push({
          label: t("metrics.eventDetailReason"),
          value: t(reasonKey),
        });
      }
      return rows.length > 0 ? { details: rows } : {};
    }
    case "postgres_restore_succeeded": {
      const rows: EventTimelineDetailRow[] = [];
      if (details?.sourceDatabaseId) {
        rows.push({
          label: t("metrics.eventDetailSourceDatabase"),
          value: (
            <Link
              to="/databases/$databaseId"
              params={{ databaseId: details.sourceDatabaseId }}
              target="_blank"
              rel="noreferrer"
              className="underline underline-offset-2"
            >
              {details.sourceDatabaseId}
            </Link>
          ),
        });
      }
      if (isValidRestoreTargetTime(details?.targetTime)) {
        rows.push({
          label: t("metrics.eventDetailRestoredTo"),
          value: <LocalDateTimeWithZone value={details.targetTime} />,
        });
      }
      return rows.length > 0 ? { details: rows } : {};
    }
    // Render's Trigger rows: billing's, and the member who acted, by email
    // even when it is the viewer. An admin (storage-full) suspension has none.
    case "suspender_added":
    case "suspender_removed":
      return {
        details: suspenderTriggerRows(event.type, details, t),
      };
    case "postgres_cluster_leader_changed":
      return details?.leaderId
        ? {
            details: [
              {
                label: t("metrics.eventDetailNewPrimary"),
                value: (
                  <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs">
                    {details.leaderId}
                  </code>
                ),
              },
            ],
          }
        : {};
    case "postgres_wal_archive_failed":
      return {
        details: [
          {
            label: t("metrics.eventDetailAbout"),
            value: t("metrics.eventDetailWalArchiveFailed"),
          },
        ],
      };
    default:
      return {};
  }
}
