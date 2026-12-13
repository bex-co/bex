import { Link } from "@tanstack/react-router";
import type { Translate } from "@/common/hooks/use-translations";
import { isViewerEmail } from "@/common/hooks/use-viewer-email";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { Button } from "@/common/components/ui/button";
import { UserAvatar } from "@/features/avatars/components/avatar";
import type { EventTimelineDetails } from "@/features/metrics/components/event-timeline-panel";
import type { DatabaseEventView } from "@/features/metrics/hooks/use-database-events";
import { isDatabaseOomEvent } from "@/features/metrics/lib/chart-events";

/**
 * A Postgres event's actions and details in its Metrics timeline, as
 * Render's (`Se` in `events-loaded-tracking-*.js`, read 2026-12-11;
 * w37/m1007), for what bex's event records: a plan change's From and To,
 * with "Update compute plan" when it moved to the current plan; an outage's
 * out-of-memory reason; who restarted it or started its upgrade; a
 * failover's new primary; the WAL archive failure's note; and a suspend's or
 * resume's Trigger, billing or the member who acted (w37/m1013). Render's
 * other details (an HA change's or a backup's trigger, a backup's duration
 * and reason, a restore's source and time, the parameter overrides' diff)
 * name what bex's events do not record yet, and every other type has none,
 * as on Render.
 */
export function databaseEventDetails(
  event: DatabaseEventView,
  {
    t,
    viewerEmail,
    databaseId,
    plan,
  }: {
    t: Translate;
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
      const restarted = event.type === "postgres_restarted";
      return {
        details: [
          {
            label: t("metrics.eventDetailTrigger"),
            value: isViewerEmail(email, viewerEmail)
              ? t(
                  restarted
                    ? "metrics.eventDetailRestartedByYou"
                    : "metrics.eventDetailStartedByYou",
                )
              : byMember(email, (values) =>
                  t(
                    restarted
                      ? "metrics.eventDetailRestartedBy"
                      : "metrics.eventDetailStartedBy",
                    values,
                  ),
                ),
          },
        ],
      };
    }
    // Render's Trigger rows: billing's, and the member who acted, by email
    // even when it is the viewer. An admin (storage-full) suspension has none.
    case "suspender_added":
    case "suspender_removed": {
      const added = event.type === "suspender_added";
      const email = (added ? details?.suspendedByUser : details?.resumedByUser)
        ?.email;
      const triggers = [
        details?.actor === "billing" &&
          t(
            added
              ? "metrics.eventDetailBilling"
              : "metrics.eventDetailBillingSuspensionResolved",
          ),
        email &&
          byMember(email, (values) =>
            t(
              added
                ? "metrics.eventDetailManuallySuspendedBy"
                : "metrics.eventDetailManuallyResumedBy",
              values,
            ),
          ),
      ];
      return {
        details: triggers
          .filter((value) => value)
          .map((value) => ({ label: t("metrics.eventDetailTrigger"), value })),
      };
    }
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

/** Render's "<verb> by <avatar> <email>" Trigger for a member. */
function byMember(
  email: string,
  phrase: (values: Record<string, string>) => string,
) {
  return (
    <span className="inline-flex flex-wrap items-center">
      {withNodes(
        {
          user: (
            <span className="ml-1 inline-flex items-center gap-1">
              <UserAvatar email={email} size="mini" />
              {email}
            </span>
          ),
        },
        phrase,
      )}
    </span>
  );
}
