import { Link } from "@tanstack/react-router";
import { TriangleAlert } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatBytes } from "@/common/lib/format/format-bytes";
import { formatDuration } from "@/common/lib/format/format-duration";
import { UserAvatar } from "@/features/avatars/components/avatar";
import type { SandboxEventRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";
import {
  LIFECYCLE_LABEL,
  snapshotFailureKey,
  SOURCE_LABEL,
  TRIGGER_LABEL,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import { TimelineEventRow } from "./event-row";
import { DetailRow, IdWithCopy, SnapshotStatusBadge } from "./parts";

type LifecycleEvent = Extract<
  SandboxEventRow,
  { __typename: "SandboxLifecycleEvent" }
>;
type SnapshotEvent = Extract<
  SandboxEventRow,
  { __typename: "SandboxSnapshotEvent" }
>;

/**
 * A lifecycle event and its card, as Render's drawer lays it out
 * (w8-routine/m992): Trigger, then By (the person, "via" the source, or the
 * source alone), then the API key; a created card shows its Source first
 * and every other card its Duration last.
 */
export function SandboxLifecycleEventRow({
  event,
  startedAt,
  open,
  onToggle,
}: {
  event: LifecycleEvent;
  startedAt: string | null;
  open: boolean;
  onToggle: () => void;
}) {
  const { t, i18n } = useTranslations();
  const labelKey = event.resumed
    ? "sandboxGroupPages.eventResumed"
    : LIFECYCLE_LABEL[event.lifecycleType];
  const trigger = event.trigger ? TRIGGER_LABEL[event.trigger] : undefined;
  const source = event.source ? SOURCE_LABEL[event.source] : undefined;
  const email = event.user?.email ?? event.userEmail;
  const hasDetails =
    event.creationSource ||
    trigger ||
    source ||
    email ||
    event.apiKeyId ||
    event.durationSeconds != null;
  return (
    <TimelineEventRow
      event={event}
      startedAt={startedAt}
      open={open}
      onToggle={onToggle}
      renderDetails={
        hasDetails
          ? () => (
              <dl className="group/event-card min-w-0 divide-y rounded-md border px-3">
                {event.creationSource && (
                  <DetailRow label={t("sandboxGroupPages.eventSource")}>
                    <code>{event.creationSource}</code>
                  </DetailRow>
                )}
                {trigger && (
                  <DetailRow label={t("sandboxGroupPages.detailTrigger")}>
                    {t(trigger)}
                  </DetailRow>
                )}
                {(email || source) && (
                  <DetailRow label={t("sandboxGroupPages.eventBy")}>
                    {email ? (
                      <span className="inline-flex max-w-full min-w-0 flex-wrap items-center justify-end gap-x-1">
                        <span className="inline-flex min-w-0 items-center gap-2">
                          <UserAvatar
                            email={email}
                            imageURL={event.user?.avatarDownload?.url}
                            size="small"
                          />
                          <EmailText className="min-w-0 break-all">
                            {email}
                          </EmailText>
                        </span>
                        {source && (
                          <span className="text-muted-foreground">
                            {t("sandboxGroupPages.eventVia", {
                              source: t(source),
                            })}
                          </span>
                        )}
                      </span>
                    ) : (
                      source && t(source)
                    )}
                  </DetailRow>
                )}
                {event.apiKeyId && (
                  <DetailRow label={t("sandboxGroupPages.eventApiKey")}>
                    <code>{event.apiKeyId}</code>
                  </DetailRow>
                )}
                {event.durationSeconds != null && (
                  <DetailRow label={t("sandboxGroupPages.detailDuration")}>
                    {formatDuration(
                      event.durationSeconds * 1000,
                      i18n.language,
                    )}
                  </DetailRow>
                )}
              </dl>
            )
          : undefined
      }
    >
      <span className="font-medium">
        {labelKey ? t(labelKey) : event.label}
      </span>
    </TimelineEventRow>
  );
}

export function SandboxSnapshotEventRow({
  event,
  groupId,
  startedAt,
  open,
  onToggle,
}: {
  event: SnapshotEvent;
  groupId: string;
  startedAt: string | null;
  open: boolean;
  onToggle: () => void;
}) {
  const { t, i18n } = useTranslations();
  const snapshot = event.snapshot;
  const duration =
    snapshot.requestedAt && snapshot.capturedAt
      ? Date.parse(snapshot.capturedAt) - Date.parse(snapshot.requestedAt)
      : NaN;
  return (
    <TimelineEventRow
      event={event}
      startedAt={startedAt}
      open={open}
      onToggle={onToggle}
      renderDetails={() => (
        <div className="group/event-card min-w-0 rounded-md border p-3">
          {snapshot.status === "failed" && (
            <Alert
              variant="destructive"
              className="bg-destructive/10 mb-2 px-2.5 py-2.5"
            >
              <TriangleAlert aria-hidden="true" />
              <AlertDescription>
                {t(snapshotFailureKey(snapshot.failureCode))}
              </AlertDescription>
            </Alert>
          )}
          <dl className="divide-y">
            {Number.isFinite(duration) && duration >= 0 && (
              <DetailRow label={t("sandboxGroupPages.detailDuration")}>
                {formatDuration(duration, i18n.language)}
              </DetailRow>
            )}
            <DetailRow label={t("sandboxGroupPages.detailType")}>
              {t(
                snapshot.kind === "runtime"
                  ? "sandboxGroupPages.kindRuntime"
                  : "sandboxGroupPages.kindFilesystem",
              )}
            </DetailRow>
            {snapshot.sizeBytes != null && (
              <DetailRow label={t("sandboxGroupPages.colSize")}>
                {formatBytes(snapshot.sizeBytes, 1)}
              </DetailRow>
            )}
            <DetailRow label={t("sandboxGroupPages.eventSnapshotId")}>
              <IdWithCopy
                id={snapshot.id}
                label={t("sandboxGroupPages.copySnapshotId")}
                revealOnCard
              />
            </DetailRow>
          </dl>
          {/* The drawer's way to a snapshot, as Render's `onViewSnapshot`,
              which a failed capture does not offer (w8-routine/503). */}
          {snapshot.status !== "failed" && (
            <div className="mt-2 flex justify-end">
              <Button asChild variant="outline" size="sm">
                <Link
                  to="/sandbox-groups/$sandboxGroupId/snapshots"
                  params={{ sandboxGroupId: groupId }}
                  search={{ snapshot: snapshot.id }}
                >
                  {t("sandboxGroupPages.viewSnapshot")}
                </Link>
              </Button>
            </div>
          )}
        </div>
      )}
    >
      <span className="font-medium">
        {t("sandboxGroupPages.eventSnapshot")}
      </span>{" "}
      <SnapshotStatusBadge status={snapshot.status} />
    </TimelineEventRow>
  );
}
