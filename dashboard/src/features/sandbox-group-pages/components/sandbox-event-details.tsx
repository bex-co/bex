import { Link } from "@tanstack/react-router";
import { TriangleAlert } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { EmailText } from "@/common/components/email-address";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { formatBytes } from "@/common/lib/format/format-bytes";
import { formatDuration } from "@/common/lib/format/format-duration";
import { UserAvatar } from "@/features/avatars/components/avatar";
import type { SandboxEventRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";
import {
  snapshotFailureKey,
  SOURCE_LABEL,
  TRIGGER_LABEL,
  type MessageKey,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import {
  timelineLabelText,
  type LifecycleCard,
  type TimelineRow,
} from "@/features/sandbox-group-pages/lib/sandbox-timeline";
import { TimelineEventRow } from "./event-row";
import { EventCard, type EventCardRow } from "./event-card";
import { IdWithCopy, SnapshotStatusBadge } from "./parts";

type LifecycleEvent = Extract<
  SandboxEventRow,
  { __typename: "SandboxLifecycleEvent" }
>;
type SnapshotEvent = Extract<
  SandboxEventRow,
  { __typename: "SandboxSnapshotEvent" }
>;

export function SandboxLifecycleEventRow({
  event,
  card,
  startedAt,
  previous,
  open,
  onToggle,
}: {
  event: LifecycleEvent;
  card: LifecycleCard;
  startedAt: string | null;
  previous?: string;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslations();
  return (
    <TimelineEventRow
      event={{ outcome: card.outcome, timestamp: event.timestamp }}
      startedAt={startedAt}
      previous={previous}
      open={open}
      onToggle={onToggle}
      renderDetails={() => <LifecycleEventCard event={event} card={card} />}
    >
      <span className="font-medium">{timelineLabelText(card.title, t)}</span>
    </TimelineEventRow>
  );
}

/**
 * A lifecycle event's card, as Render's drawer lays it out (`mpe`,
 * w8-routine/m992, w8-routine/m994): Trigger, By (the person, "via" the
 * source, or the source alone) and the API key, with the fold's Duration or
 * failure rows first on a created card, before its Source, and after them on
 * every other, and Time last (w8-routine/m996).
 */
function LifecycleEventCard({
  event,
  card,
}: {
  event: LifecycleEvent;
  card: LifecycleCard;
}) {
  const { t, i18n } = useTranslations();
  const trigger = event.trigger ? TRIGGER_LABEL[event.trigger] : undefined;
  const source = event.source ? SOURCE_LABEL[event.source] : undefined;
  const email = event.user?.email ?? event.userEmail;
  const foldRows = card.rows.map((row) => timelineRow(row, t, i18n.language));
  const actorRows: EventCardRow[] = [];
  if (trigger) {
    actorRows.push({
      label: t("sandboxGroupPages.detailTrigger"),
      value: t(trigger),
    });
  }
  if (email || source) {
    actorRows.push({
      label: t("sandboxGroupPages.eventBy"),
      value: email ? (
        <span className="inline-flex max-w-full min-w-0 flex-wrap items-center justify-end gap-x-1">
          <span className="inline-flex min-w-0 items-center gap-2">
            <UserAvatar
              email={email}
              imageURL={event.user?.avatarDownload?.url}
              size="small"
            />
            <EmailText className="truncate" title={email}>
              {email}
            </EmailText>
          </span>
          {source && (
            <span className="text-muted-foreground">
              {t("sandboxGroupPages.eventVia", { source: t(source) })}
            </span>
          )}
        </span>
      ) : (
        source && t(source)
      ),
    });
  }
  if (event.apiKeyId) {
    actorRows.push({
      label: t("sandboxGroupPages.eventApiKey"),
      value: <code>{event.apiKeyId}</code>,
    });
  }
  const rows =
    event.lifecycleType === "CREATED"
      ? [
          ...foldRows,
          ...(event.creationSource
            ? [
                {
                  label: t("sandboxGroupPages.eventSource"),
                  value: <code>{event.creationSource}</code>,
                },
              ]
            : []),
          ...actorRows,
        ]
      : [...actorRows, ...foldRows];
  return <EventCard rows={rows} timestamp={event.timestamp} />;
}

const ROW_LABEL: Record<TimelineRow["kind"], MessageKey> = {
  duration: "sandboxGroupPages.detailDuration",
  ranFor: "sandboxGroupPages.eventRanFor",
  failedAttempts: "sandboxGroupPages.eventFailedAttempts",
  error: "sandboxGroupPages.detailError",
  trigger: "sandboxGroupPages.detailTrigger",
};

/** One of the rows a fold puts on its card. */
function timelineRow(
  row: TimelineRow,
  t: Translate,
  language: string,
): EventCardRow {
  let value: string;
  switch (row.kind) {
    case "duration":
    case "ranFor":
      value = formatDuration(row.ms, language);
      break;
    case "failedAttempts":
      value = row.count.toLocaleString(language);
      break;
    default:
      value = timelineLabelText(row.value, t);
  }
  return { label: t(ROW_LABEL[row.kind]), value };
}

export function SandboxSnapshotEventRow({
  event,
  groupId,
  startedAt,
  previous,
  open,
  onToggle,
}: {
  event: SnapshotEvent;
  groupId: string;
  startedAt: string | null;
  previous?: string;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslations();
  return (
    <TimelineEventRow
      event={event}
      startedAt={startedAt}
      previous={previous}
      open={open}
      onToggle={onToggle}
      renderDetails={() => (
        <SnapshotEventCard event={event} groupId={groupId} />
      )}
    >
      <span className="font-medium">
        {t("sandboxGroupPages.eventSnapshot")}
      </span>{" "}
      <SnapshotStatusBadge status={event.snapshot.status} />
    </TimelineEventRow>
  );
}

/**
 * A snapshot event's card, as Render's (`upe`): a failed capture's reason
 * above it, then Duration, Type, Size, Snapshot ID and Time, and View
 * snapshot, which a failed capture does not offer (w8-routine/503).
 */
function SnapshotEventCard({
  event,
  groupId,
}: {
  event: SnapshotEvent;
  groupId: string;
}) {
  const { t, i18n } = useTranslations();
  const snapshot = event.snapshot;
  const failed = snapshot.status === "failed";
  const duration =
    snapshot.requestedAt && snapshot.capturedAt
      ? Date.parse(snapshot.capturedAt) - Date.parse(snapshot.requestedAt)
      : NaN;
  const rows: EventCardRow[] = [];
  if (Number.isFinite(duration) && duration >= 0) {
    rows.push({
      label: t("sandboxGroupPages.detailDuration"),
      value: formatDuration(duration, i18n.language),
    });
  }
  rows.push({
    label: t("sandboxGroupPages.detailType"),
    value: t(
      snapshot.kind === "runtime"
        ? "sandboxGroupPages.kindRuntime"
        : "sandboxGroupPages.kindFilesystem",
    ),
  });
  if (snapshot.sizeBytes != null) {
    rows.push({
      label: t("sandboxGroupPages.colSize"),
      value: formatBytes(snapshot.sizeBytes, 1),
    });
  }
  rows.push({
    label: t("sandboxGroupPages.eventSnapshotId"),
    value: (
      <IdWithCopy
        id={snapshot.id}
        label={t("sandboxGroupPages.copySnapshotId")}
        revealOnCard
      />
    ),
  });
  return (
    <EventCard
      notice={
        failed ? (
          <Alert
            variant="destructive"
            className="bg-destructive/10 px-2.5 py-2.5"
          >
            <TriangleAlert aria-hidden="true" />
            <AlertDescription>
              {t(snapshotFailureKey(snapshot.failureCode))}
            </AlertDescription>
          </Alert>
        ) : undefined
      }
      rows={rows}
      action={
        failed ? undefined : (
          <Button asChild variant="outline" size="sm" className="self-start">
            <Link
              to="/sandbox-groups/$sandboxGroupId/snapshots"
              params={{ sandboxGroupId: groupId }}
              search={{ snapshot: snapshot.id }}
            >
              {t("sandboxGroupPages.viewSnapshot")}
            </Link>
          </Button>
        )
      }
      timestamp={event.timestamp}
    />
  );
}
