import type { ReactNode } from "react";
import type { Translate } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { UserAvatar } from "@/features/avatars/components/avatar";
import type { EventTimelineDetailRow } from "@/features/metrics/components/event-timeline-panel";
import { EmailText } from "@/common/components/email-address";

export interface EventDetailUser {
  email?: string | null;
  avatarDownload?: { url?: string | null } | null;
}

export interface SuspenderEventDetails {
  actor?: string | null;
  suspendedByUser?: EventDetailUser | null;
  resumedByUser?: EventDetailUser | null;
}

/** Render's "<verb> by <avatar> <email>" Trigger for a member. */
export function byMember(
  email: string,
  phrase: (values: Record<string, string>) => string,
  imageURL?: string | null,
): ReactNode {
  return (
    <span className="inline-flex flex-wrap items-center">
      {withNodes(
        {
          user: (
            <span className="ml-1 inline-flex items-center gap-1">
              <UserAvatar email={email} imageURL={imageURL} size="mini" />
              <EmailText>{email}</EmailText>
            </span>
          ),
        },
        phrase,
      )}
    </span>
  );
}

function normalizeSuspenderActor(actor: string | null | undefined): string {
  return (actor ?? "").trim().toLowerCase().replaceAll(" ", "_");
}

/**
 * Render's Trigger rows for `suspender_added` and `suspender_removed`, shared
 * by both services (`ve`) and Postgres databases (`Se` in
 * `events-loaded-tracking-*.js`). One Trigger row is emitted per matching
 * actor and per human user (by email even when the user is the viewer); an
 * `admin` or bare `user` actor without a user object emits none.
 */
export function suspenderTriggerRows(
  eventType: "suspender_added" | "suspender_removed",
  details: SuspenderEventDetails | null | undefined,
  t: Translate,
): EventTimelineDetailRow[] {
  const actor = normalizeSuspenderActor(details?.actor);
  const triggers: ReactNode[] = [];

  if (eventType === "suspender_added") {
    if (actor === "parent_service") {
      triggers.push(t("metrics.eventDetailSuspenderParentService"));
    }
    if (actor === "billing") {
      triggers.push(t("metrics.eventDetailBilling"));
    }
    if (actor === "monthly_quota_exceeded") {
      triggers.push(t("metrics.eventDetailSuspenderMonthlyQuota"));
    }
    if (actor === "stuck_crashlooping") {
      triggers.push(t("metrics.eventDetailSuspenderStuckCrashlooping"));
    }
    if (actor === "free_tier_high_egress") {
      triggers.push(t("metrics.eventDetailSuspenderFreeTierEgress"));
    }
    const email = details?.suspendedByUser?.email;
    if (email) {
      triggers.push(
        byMember(
          email,
          (values) => t("metrics.eventDetailManuallySuspendedBy", values),
          details.suspendedByUser?.avatarDownload?.url,
        ),
      );
    }
  } else {
    if (actor === "billing") {
      triggers.push(t("metrics.eventDetailBillingSuspensionResolved"));
    }
    const email = details?.resumedByUser?.email;
    if (email) {
      triggers.push(
        byMember(
          email,
          (values) => t("metrics.eventDetailManuallyResumedBy", values),
          details.resumedByUser?.avatarDownload?.url,
        ),
      );
    }
  }

  return triggers.map((value) => ({
    label: t("metrics.eventDetailTrigger"),
    value,
  }));
}
