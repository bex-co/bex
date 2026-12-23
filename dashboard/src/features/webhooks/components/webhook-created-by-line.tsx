import type { ReactNode } from "react";
import { SkeletonSpan } from "@/common/components/ui/skeleton";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";

/**
 * The webhook header's "Created by \<creator> on \<date>" line (w1/m756), in
 * each language's word order, or "Created on \<date>" when no creator is
 * recorded. "Created by" and the creator keep one line, the email cut short
 * when it must be, and only the date wraps below it: one row where there is
 * room, two on a phone, whatever the email's length, so the route's frame can
 * hold the line's height. `frame` draws the same line invisibly under one
 * skeleton bar.
 */
export function WebhookCreatedByLine({
  creator,
  date,
  frame = false,
}: {
  creator?: ReactNode;
  date: string;
  frame?: boolean;
}) {
  const { t } = useTranslations();
  const hidden = frame && "invisible";
  const [before, after] = creator
    ? aroundPlaceholder(
        t("webhooks.createdByOn", { creator: PLACEHOLDER_SENTINEL, date }),
      )
    : ["", t("webhooks.createdOn", { date })];
  return (
    <span
      className={cn(
        // Render's 8 px either side of the creator (its Avatar's mx-2).
        "flex min-w-0 flex-wrap items-center gap-x-2",
        frame && "relative",
      )}
      data-testid={frame ? undefined : "webhook-provenance"}
    >
      {creator ? (
        <span
          className={cn("flex max-w-full min-w-0 items-center gap-x-2", hidden)}
        >
          {/* The words keep their spaces, for a copy and a screen reader; a
              flex item drops them at its edges, and the gaps space it. */}
          {before.trim() ? <span className="shrink-0">{before}</span> : null}
          {creator}
        </span>
      ) : null}
      {after.trim() ? (
        <span className={hidden || undefined}>{after}</span>
      ) : null}
      {frame ? <SkeletonSpan /> : null}
    </span>
  );
}

/**
 * A creator of typical width for a line drawn as a frame: a 20 px avatar's
 * room and a sample email. The frame's words are invisible, so the line only
 * needs to wrap as a typical ready one does.
 */
export function WebhookCreatorFrame() {
  return (
    <span className="flex min-w-0 items-center gap-1">
      <span className="size-5 shrink-0" />
      <EmailText className="truncate">someone@example.com</EmailText>
    </span>
  );
}
