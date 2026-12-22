import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { useTranslations } from "@/common/hooks/use-translations";
import { useLocalDate } from "@/common/hooks/use-local-date";
import { formatDateLong } from "@/common/lib/format";
import type { WorkspaceSubject } from "@/common/hooks/use-workspace-subject-label";
import { SubjectAvatar } from "@/features/avatars/components/avatar";
import {
  WebhookCreatedByLine,
  WebhookCreatorFrame,
} from "@/features/webhooks/components/webhook-created-by-line";
import { WebhookEventChips } from "@/features/webhooks/components/webhook-event-chips";
import { disabledReasonText } from "@/features/webhooks/lib/disabled-reason";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import { safeHttpHref } from "@/common/lib/external-url";

/**
 * The /webhook/$webhookId header, Render's shape
 * (docs/render-artifacts/webhooks-ui.md): kicker, name + enabled badge, id +
 * copy, URL + copy, subscribed-event chips with a show-more expander, and the
 * provenance line (createdBy comes from the API), the creator drawn with their
 * avatar as Render's is (w1/m756).
 */
export function WebhookDetailHeader({
  endpoint,
  creator,
}: {
  endpoint: WebhookEndpointView;
  /** The stored creator resolved through the roster; without it the line
   *  names the stored value, with no avatar. */
  creator?: WorkspaceSubject;
}) {
  const { t, i18n } = useTranslations();
  // Deferred to a post-hydration client render — the SSR container's UTC
  // clock must never be frozen on screen (w6/m107). Until then the line
  // holds its place, invisible, with the creation's UTC calendar day: the
  // same words on the server and in the browser, about as wide (w1/m756).
  const createdDate = useLocalDate(endpoint.createdAt);
  const heldDate = createdDate
    ? null
    : formatDateLong(utcCalendarDay(endpoint.createdAt), i18n.language);
  const createdBy = endpoint.createdBy
    ? (creator ?? { label: endpoint.createdBy, member: null, pending: false })
    : null;

  const endpointHref = safeHttpHref(endpoint.url);
  return (
    <div className="space-y-3 border-b px-4 py-4 sm:px-6">
      <div className="flex min-w-0 items-center gap-3">
        <Button variant="ghost" size="icon" asChild>
          <Link to="/webhooks" aria-label={t("webhooks.backToList")}>
            <ArrowLeft />
          </Link>
        </Button>
        <div className="min-w-0">
          <p className="text-muted-foreground text-xs">
            {t("webhooks.detailKicker")}
          </p>
          <div className="flex items-center gap-2">
            <h1 className="truncate text-xl font-semibold">{endpoint.name}</h1>
            <Link
              to="/webhook/$webhookId/settings"
              params={{ webhookId: endpoint.id }}
              aria-label={`${t("webhooks.settingsStatus")}: ${
                endpoint.enabled
                  ? t("webhooks.enabledBadge")
                  : t("webhooks.disabledBadge")
              }`}
            >
              <Badge
                variant={endpoint.enabled ? "success" : "secondary"}
                title={
                  endpoint.enabled
                    ? undefined
                    : (disabledReasonText(endpoint.disabledReason, t) ??
                      undefined)
                }
              >
                {endpoint.enabled
                  ? t("webhooks.enabledBadge")
                  : t("webhooks.disabledBadge")}
              </Badge>
            </Link>
          </div>
        </div>
      </div>
      <div className="text-muted-foreground flex flex-wrap items-center gap-x-6 gap-y-2 pl-12 text-sm">
        <span className="flex items-center gap-1">
          {t("webhooks.idLabel")}{" "}
          <code className="font-mono text-xs">{endpoint.id}</code>
          <CopyTooltipButton
            value={endpoint.id}
            label={t("webhooks.copyId")}
            layout="standalone"
            side="bottom"
            errorText={t("webhooks.copyError")}
          />
        </span>
        <span className="flex min-w-0 items-center gap-1">
          {endpointHref ? (
            <a
              href={endpointHref}
              target="_blank"
              rel="noreferrer"
              className="truncate font-mono text-xs underline-offset-2 hover:underline"
            >
              {endpoint.url}
            </a>
          ) : (
            <span className="truncate font-mono text-xs">{endpoint.url}</span>
          )}
          <CopyTooltipButton
            value={endpoint.url}
            label={t("webhooks.copyUrl")}
            layout="standalone"
            side="bottom"
            errorText={t("webhooks.copyError")}
          />
        </span>
        {createdDate || heldDate ? (
          <WebhookCreatedByLine
            creator={
              !createdBy ? undefined : createdDate ? (
                <WebhookCreator creator={createdBy} />
              ) : (
                <WebhookCreatorFrame />
              )
            }
            date={createdDate ?? heldDate ?? ""}
            frame={!createdDate}
          />
        ) : null}
      </div>
      <div className="pl-12">
        <WebhookEventChips
          eventTypes={endpoint.eventTypes}
          preview={5}
          className="items-center"
        />
      </div>
    </div>
  );
}

/**
 * Who created the webhook, as Render's header draws them: their avatar at
 * `small` (20 px) before their email.
 */
function WebhookCreator({ creator }: { creator: WorkspaceSubject }) {
  const email = creator.member?.email;
  return (
    <span className="flex min-w-0 items-center gap-1 text-foreground">
      <SubjectAvatar subject={creator} size="small" />
      <span className="truncate" title={email ?? undefined}>
        {creator.label}
      </span>
    </span>
  );
}

/** An RFC3339 instant's calendar day in UTC at noon, zone-less, so every
 *  zone reads the same day; null for anything else. */
function utcCalendarDay(value: string | null | undefined): string | null {
  const date = value ? new Date(value) : null;
  return date && !Number.isNaN(date.getTime())
    ? `${date.toISOString().slice(0, 10)}T12:00:00`
    : null;
}
