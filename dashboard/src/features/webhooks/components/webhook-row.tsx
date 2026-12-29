import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import { Switch } from "@/common/components/ui/switch";
import { useTranslations } from "@/common/hooks/use-translations";
import { WebhookLatestBadge } from "@/features/webhooks/components/webhook-latest-badge";
import { WebhookEventChips } from "@/features/webhooks/components/webhook-event-chips";
import { WebhooksTableRow } from "@/features/webhooks/components/webhooks-table";
import { disabledReasonText } from "@/features/webhooks/lib/disabled-reason";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import { RelativeAge } from "@/common/components/relative-time";
import { LocalDateTime } from "@/common/components/local-time";
import { useLocalDateTime } from "@/common/hooks/use-local-date";

export interface WebhookRowProps {
  entry: WebhookEndpointView;
  onToggle: (id: string, name: string, enabled: boolean) => Promise<boolean>;
  /** True while this row's toggle is in flight. */
  toggling: boolean;
  canManage: boolean;
}

/**
 * One Webhooks row: name + URL linking to the endpoint's page, subscribed
 * events, and the enable/disable switch (an auto-disabled endpoint shows its
 * reason and re-arms from here). Delivery history and delete moved to the
 * /webhook/$webhookId page (w1/m49/t004–t005) — Render's rows are links too.
 */
export function WebhookRow({
  entry,
  onToggle,
  toggling,
  canManage,
}: WebhookRowProps) {
  const { t } = useTranslations();
  const disabledReason = disabledReasonText(entry.disabledReason, t);
  const exactLatest = useLocalDateTime(entry.latestSentAt);

  return (
    <WebhooksTableRow
      endpoint={
        <Link
          to="/webhook/$webhookId"
          params={{ webhookId: entry.id }}
          className="block"
        >
          <div className="truncate font-medium hover:underline @max-2xl:whitespace-normal">
            {entry.name}
          </div>
          <div className="text-muted-foreground truncate font-mono text-xs @max-2xl:break-all @max-2xl:whitespace-normal">
            {entry.url}
          </div>
        </Link>
      }
      events={<WebhookEventChips eventTypes={entry.eventTypes} preview={3} />}
      latest={
        <>
          <WebhookLatestBadge entry={entry} />
          {entry.latestSentAt ? (
            <time
              dateTime={entry.latestSentAt}
              title={exactLatest ?? entry.latestSentAt}
              className="text-muted-foreground flex flex-col text-xs"
            >
              <RelativeAge value={entry.latestSentAt} as="span" />
              <LocalDateTime
                value={entry.latestSentAt}
                as="span"
                fallback={entry.latestSentAt}
              />
            </time>
          ) : null}
        </>
      }
      enabled={
        <>
          {canManage ? (
            <Switch
              checked={entry.enabled}
              disabled={toggling}
              onCheckedChange={(v) => void onToggle(entry.id, entry.name, v)}
              aria-label={t("webhooks.toggle")}
            />
          ) : (
            <Badge variant={entry.enabled ? "success" : "secondary"}>
              {entry.enabled
                ? t("webhooks.enabledBadge")
                : t("webhooks.disabledBadge")}
            </Badge>
          )}
          {!entry.enabled && disabledReason ? (
            <span
              className="text-muted-foreground max-w-[10rem] truncate text-xs @max-2xl:max-w-none @max-2xl:whitespace-normal"
              title={disabledReason}
            >
              {disabledReason}
            </span>
          ) : null}
        </>
      }
      actions={
        <Button size="icon" variant="ghost" asChild>
          <Link
            to="/webhook/$webhookId"
            params={{ webhookId: entry.id }}
            aria-label={t("webhooks.view")}
          >
            <ChevronRight />
          </Link>
        </Button>
      }
    />
  );
}
