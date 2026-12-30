import { Fragment, useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  ChevronDown,
  ChevronUp,
  ExternalLink,
  Inbox,
  Loader2,
  RotateCw,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { cn } from "@/common/lib/utils/utils";
import { ClearFilters } from "@/common/components/clear-filters";
import { LoadMore } from "@/common/components/load-more";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { PanelCenteredState } from "@/common/components/panel-states";
import { useTranslations } from "@/common/hooks/use-translations";
import { LocalDateTime } from "@/common/components/local-time";
import { useLocalDateTime } from "@/common/hooks/use-local-date";
import { config } from "@/config/config";
import { RelativeAge } from "@/common/components/relative-time";
import {
  WebhookDeliveriesFrame,
  WebhookDeliveriesTable,
  WebhookDeliveryCells,
  WebhookDeliveryEvidence,
} from "@/features/webhooks/components/webhook-deliveries-table";
import { useWebhookDeliveries } from "@/features/webhooks/hooks/use-webhook-deliveries";
import { useResendWebhookDelivery } from "@/features/webhooks/hooks/use-resend-webhook-delivery";
import { eventLabelKey } from "@/features/webhooks/event-catalog";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { isBlockedDestinationError } from "@/features/webhooks/lib/unreachable-destination";
import { useServices } from "@/features/services/hooks/use-services";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import type {
  WebhookDeliveryStatus,
  WebhookDeliveryView,
} from "@/features/webhooks/types";

/**
 * Resolves a delivery's subject against the workspace's live services, so the
 * table can link a name that still exists and mark one that no longer does.
 *
 * `ready` is the fail-open guard: while the service list is loading or errored
 * nothing is called deleted, because "absent from a list we don't have" is not
 * evidence of a deletion.
 */
interface ServiceIndex {
  byID: Map<string, ServiceView>;
  ready: boolean;
}

type DeliveryFilter = "all" | "successful" | "failed";

function toAPITime(value: string): string | undefined {
  if (!value) return undefined;
  const parsed = new Date(value);
  return Number.isNaN(parsed.valueOf()) ? undefined : parsed.toISOString();
}

export function WebhookDeliveriesCard({
  endpointId,
  endpointEnabled,
}: {
  endpointId: string;
  endpointEnabled: boolean;
}) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const { canManage, denied } = useCapabilities();
  const canResend = endpointEnabled && canManage;
  // A delivery's source event is a service event, which bex-api refuses to a
  // role that may not view service activity (a Billing member, w9/m621): its
  // name is then plain text, not a link to a 403.
  const eventLinked = !denied("can_view_activity");
  const tabs = useRef<HTMLDivElement>(null);
  const rows = useRef<HTMLTableSectionElement>(null);
  const [filter, setFilter] = useState<DeliveryFilter>("all");
  const [sentAfter, setSentAfter] = useState("");
  const [sentBefore, setSentBefore] = useState("");
  const {
    deliveries,
    loading,
    loadingMore,
    error,
    hasMore,
    loadMore,
    refresh,
  } = useWebhookDeliveries(endpointId, {
    status:
      filter === "successful"
        ? "delivered"
        : filter === "failed"
          ? "failed"
          : undefined,
    sentAfter: toAPITime(sentAfter),
    sentBefore: toAPITime(sentBefore),
  });
  const { resend, resendingAttemptId } = useResendWebhookDelivery();
  // Secondary consumer of the workspace's service list: it only decides how to
  // render a delivery's recorded subject, so it must not add a second poll
  // timer beside whichever page is already polling it.
  const {
    services,
    loading: servicesLoading,
    error: servicesError,
  } = useServices({ poll: false });
  const serviceIndex = useMemo<ServiceIndex>(
    () => ({
      byID: new Map(services.map((service) => [service.id, service])),
      ready: !servicesLoading && servicesError === undefined,
    }),
    [services, servicesError, servicesLoading],
  );

  const filtered = filter !== "all" || sentAfter !== "" || sentBefore !== "";
  function clearFilters() {
    setFilter("all");
    setSentAfter("");
    setSentBefore("");
  }

  async function handleResend(attemptId: string) {
    const queued = await resend(endpointId, attemptId);
    if (queued) await refresh();
    return queued;
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("webhooks.recentDeliveries")}</CardTitle>
        <CardDescription>{t("webhooks.recentDeliveriesHint")}</CardDescription>
        <CardAction>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("webhooks.refresh")}
            onClick={() => void refresh()}
          >
            <RotateCw />
          </Button>
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-4">
        <Tabs
          value={filter}
          onValueChange={(v) => setFilter(v as DeliveryFilter)}
        >
          <TabsList ref={tabs}>
            {/* The tabs filter the list below and own no panel (an
                aria-controls to a missing id is invalid ARIA). */}
            <TabsTrigger value="all" aria-controls={undefined}>
              {t("webhooks.filterAll")}
            </TabsTrigger>
            <TabsTrigger value="successful" aria-controls={undefined}>
              {t("webhooks.filterSuccessful")}
            </TabsTrigger>
            <TabsTrigger value="failed" aria-controls={undefined}>
              {t("webhooks.filterFailed")}
            </TabsTrigger>
          </TabsList>
        </Tabs>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <Label htmlFor="webhook-sent-after">
              {t("webhooks.sentAfter")}
            </Label>
            <Input
              id="webhook-sent-after"
              type="datetime-local"
              value={sentAfter}
              onChange={(event) => setSentAfter(event.target.value)}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="webhook-sent-before">
              {t("webhooks.sentBefore")}
            </Label>
            <Input
              id="webhook-sent-before"
              type="datetime-local"
              value={sentBefore}
              onChange={(event) => setSentBefore(event.target.value)}
            />
          </div>
        </div>
        {error && deliveries.length === 0 ? (
          <PanelCenteredState
            icon={<Inbox />}
            title={t("webhooks.historyErrorTitle")}
            body={t("webhooks.historyErrorBody")}
          />
        ) : loading ? (
          <WebhookDeliveriesFrame />
        ) : deliveries.length === 0 && filtered ? (
          // A status tab or date range narrowed an existing history to nothing:
          // that is not "no deliveries yet", and the fix is not a deploy
          // (w4/146).
          <div className="space-y-3 text-center">
            <PanelCenteredState
              icon={<Inbox />}
              title={t(
                filter === "successful"
                  ? "webhooks.historyFilteredEmptySuccessfulTitle"
                  : filter === "failed"
                    ? "webhooks.historyFilteredEmptyFailedTitle"
                    : "webhooks.historyFilteredEmptyRangeTitle",
              )}
              body={t("webhooks.historyFilteredEmptyBody")}
            />
            <ClearFilters
              first={() => tabs.current?.querySelector("button")}
              onClear={clearFilters}
            >
              {t("webhooks.historyClearFilters")}
            </ClearFilters>
          </div>
        ) : deliveries.length === 0 ? (
          <PanelCenteredState
            icon={<Inbox />}
            title={t("webhooks.historyEmptyTitle")}
            body={t("webhooks.historyEmptyBody")}
          />
        ) : (
          <div className="space-y-3">
            <WebhookDeliveriesTable rows={rows}>
              {deliveries.map((d) => (
                <DeliveryRow
                  key={d.id}
                  delivery={d}
                  serviceIndex={serviceIndex}
                  ownerId={currentWorkspaceId}
                  eventLinked={eventLinked}
                  endpointEnabled={endpointEnabled}
                  canResend={canResend}
                  resending={resendingAttemptId === d.id}
                  onResend={handleResend}
                />
              ))}
            </WebhookDeliveriesTable>
            {hasMore ? (
              <LoadMore list={rows} loading={loadingMore} onLoad={loadMore}>
                {t("webhooks.loadMore")}
              </LoadMore>
            ) : null}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function statusVariant(
  status: WebhookDeliveryStatus,
): "success" | "destructive" | "secondary" {
  switch (status) {
    case "delivered":
      return "success";
    case "failed":
      return "destructive";
    default:
      return "secondary";
  }
}

/** A service's name or id: cut short in the table, whole once it stacks. */
const SERVICE_LINE_CLASS = "block truncate @max-3xl:whitespace-normal";

/**
 * A delivery's subject: the name this very attempt recorded, linked to the
 * service when it still exists.
 *
 * The name comes from the server (parsed out of the delivered payload), never
 * from a live lookup — that is what keeps a renamed service's older attempts
 * honest about what the receiver was actually told, and what leaves a deleted
 * service with a name at all. The live service list is consulted only to
 * decide whether the row can still be linked, and only a `srv-` or `crn-`
 * subject can be: a datastore subject (`dpg-…`, …) is never in that list, so it
 * renders plainly rather than being mislabeled deleted.
 */
function DeliveryServiceCell({
  delivery,
  serviceIndex,
}: {
  delivery: WebhookDeliveryView;
  serviceIndex: ServiceIndex;
}) {
  const { t } = useTranslations();
  const service = delivery.serviceId
    ? serviceIndex.byID.get(delivery.serviceId)
    : undefined;
  const recorded = delivery.serviceName || service?.name;
  const name = recorded ? shownName(recorded, delivery.serviceId) : "";
  const deleted =
    serviceIndex.ready &&
    service === undefined &&
    (delivery.serviceId.startsWith("srv-") ||
      delivery.serviceId.startsWith("crn-"));

  if (!name && !delivery.serviceId) return <>—</>;

  if (!name) {
    // No recorded name (an attempt from before the payload carried one): the
    // id is the only label there is, so it is the primary text.
    return (
      <span className={cn(SERVICE_LINE_CLASS, "font-mono text-sm")}>
        {delivery.serviceId}
      </span>
    );
  }

  return (
    <span className="block" title={delivery.serviceId || undefined}>
      {service ? (
        <Link
          to={
            serviceBaseForType(service.type) === "/static"
              ? "/static/$serviceId"
              : "/services/$serviceId"
          }
          params={{ serviceId: delivery.serviceId }}
          className={cn(
            SERVICE_LINE_CLASS,
            "underline-offset-2 hover:underline",
          )}
        >
          {name}
        </Link>
      ) : (
        <span className={SERVICE_LINE_CLASS}>
          {name}
          {deleted ? (
            <span className="text-muted-foreground ml-1 text-xs">
              {t("webhooks.serviceDeleted")}
            </span>
          ) : null}
        </span>
      )}
      {delivery.serviceId && delivery.serviceId !== name ? (
        <span
          className={cn(
            SERVICE_LINE_CLASS,
            "text-muted-foreground font-mono text-xs",
          )}
        >
          {delivery.serviceId}
        </span>
      ) : null}
    </span>
  );
}

function DeliveryRow({
  delivery,
  serviceIndex,
  ownerId,
  eventLinked,
  endpointEnabled,
  canResend,
  resending,
  onResend,
}: {
  delivery: WebhookDeliveryView;
  serviceIndex: ServiceIndex;
  ownerId: string | null;
  eventLinked: boolean;
  endpointEnabled: boolean;
  canResend: boolean;
  resending: boolean;
  onResend: (attemptId: string) => Promise<boolean>;
}) {
  const { t } = useTranslations();
  const [expanded, setExpanded] = useState(false);
  const [resendOpen, setResendOpen] = useState(false);
  const labelKey = eventLabelKey(delivery.eventType);
  const eventLabel = labelKey ? t(labelKey) : delivery.eventType;
  const evidenceId = `webhook-attempt-${delivery.id}`;
  const evidence =
    delivery.requestBody || delivery.responseBody || delivery.transportError;
  const nextAttemptAt = useLocalDateTime(delivery.nextAttemptAt);
  const answered = delivery.statusCode > 0;
  // An answer outside 2xx is stored with an error that only repeats its status.
  // A 2xx that still failed (its body broke off) has no other cause to show.
  const refused =
    answered && (delivery.statusCode < 200 || delivery.statusCode > 299);
  const shownError = refused ? "" : delivery.transportError;
  let resultSummary = t("webhooks.noResponseEvidence");
  if (delivery.status === "pending") {
    resultSummary = t("webhooks.status.pending");
  } else if (answered) {
    resultSummary = t("webhooks.httpStatus", { status: delivery.statusCode });
  } else if (delivery.transportError) {
    // A destination bex refuses to dial is not a flaky network: say so in the
    // row instead of only behind the click (w21/046).
    resultSummary = isBlockedDestinationError(delivery.transportError)
      ? t("webhooks.destinationBlocked")
      : t("webhooks.transportError");
  }
  const eventURL =
    delivery.eventId && ownerId && eventLinked
      ? `${config.apiBaseUrl}/v1/events/${encodeURIComponent(delivery.eventId)}?ownerId=${encodeURIComponent(ownerId)}`
      : "";

  async function confirmResend() {
    const queued = await onResend(delivery.id);
    if (queued) setResendOpen(false);
  }

  return (
    <Fragment>
      <WebhookDeliveryCells
        event={
          eventURL ? (
            <a
              href={eventURL}
              target="_blank"
              rel="noreferrer"
              className="inline-flex max-w-full items-center gap-1 underline-offset-2 hover:underline"
              aria-label={t("webhooks.openSourceEvent", {
                label: eventLabel,
                id: delivery.eventId,
              })}
            >
              <span className="min-w-0">{eventLabel}</span>
              <ExternalLink className="size-3 shrink-0" aria-hidden="true" />
            </a>
          ) : (
            eventLabel
          )
        }
        service={
          <DeliveryServiceCell
            delivery={delivery}
            serviceIndex={serviceIndex}
          />
        }
        status={
          <Badge variant={statusVariant(delivery.status)}>
            {t(`webhooks.status.${delivery.status}`)}
          </Badge>
        }
        attempt={delivery.attemptNumber}
        response={
          evidence ? (
            <Button
              variant="ghost"
              size="sm"
              className="h-7 px-2 @max-3xl:-ml-2 @max-3xl:h-auto @max-3xl:min-h-7 @max-3xl:text-left @max-3xl:whitespace-normal"
              onClick={() => setExpanded((value) => !value)}
              aria-expanded={expanded}
              aria-controls={evidenceId}
            >
              {resultSummary}
              {expanded ? <ChevronUp /> : <ChevronDown />}
            </Button>
          ) : (
            resultSummary
          )
        }
        when={
          delivery.sentAt ? (
            <time dateTime={delivery.sentAt} className="flex flex-col">
              <RelativeAge value={delivery.sentAt} as="span" />
              <LocalDateTime
                value={delivery.sentAt}
                as="span"
                className="text-xs"
                fallback={delivery.sentAt}
              />
            </time>
          ) : (
            "—"
          )
        }
        actions={
          canResend && delivery.status === "failed" ? (
            <ConfirmDialog
              open={resendOpen}
              onOpenChange={setResendOpen}
              trigger={
                <Button variant="outline" size="sm" disabled={resending}>
                  {resending ? <Loader2 className="animate-spin" /> : null}
                  {t(resending ? "webhooks.resending" : "webhooks.resend")}
                </Button>
              }
              title={t("webhooks.resendConfirmTitle")}
              description={t("webhooks.resendConfirmBody")}
              cancelLabel={t("webhooks.resendCancel")}
              confirmLabel={
                <>
                  {resending ? <Loader2 className="animate-spin" /> : null}
                  {t(resending ? "webhooks.resending" : "webhooks.resend")}
                </>
              }
              // Re-sending a delivery is the primary action, not a destructive one.
              destructive={false}
              pending={resending}
              onConfirm={() => void confirmResend()}
            />
          ) : null
        }
      />
      {expanded ? (
        <WebhookDeliveryEvidence id={evidenceId}>
          <EvidencePanel
            title={t("webhooks.requestPayload")}
            body={delivery.requestBody}
            empty={t("webhooks.noRequestEvidence")}
          />
          {/* As on Render, an answer without a body has no response section:
              the row already gives its status. */}
          {answered && !delivery.responseBody && !shownError ? null : (
            <EvidencePanel
              title={t("webhooks.endpointResponse")}
              body={delivery.responseBody}
              error={shownError}
              empty={t("webhooks.noResponseEvidence")}
            />
          )}
          <div className="text-muted-foreground space-y-1 text-xs @2xl:col-span-2">
            <p>
              {t("webhooks.attemptIdentity", {
                attemptId: delivery.id,
                eventId: delivery.eventId,
              })}
            </p>
            <p>
              {t("webhooks.parentDeliveryStatus", {
                status: t(`webhooks.status.${delivery.parentStatus}`),
              })}
            </p>
            {delivery.nextAttemptAt ? (
              <p>
                {/* A disabled endpoint is sent nothing: its retry keeps a
                    time that passes unused, so no time is shown. */}
                {endpointEnabled
                  ? t("webhooks.retryScheduled", {
                      date: nextAttemptAt ?? delivery.nextAttemptAt,
                    })
                  : t("webhooks.retryPaused")}
              </p>
            ) : null}
          </div>
        </WebhookDeliveryEvidence>
      ) : null}
    </Fragment>
  );
}

function EvidencePanel({
  title,
  body,
  error,
  empty,
}: {
  title: string;
  body: string;
  error?: string;
  empty: string;
}) {
  return (
    <section
      className="space-y-2 @2xl:only-of-type:col-span-2"
      aria-label={title}
    >
      <h3 className="text-sm font-medium">{title}</h3>
      {body ? (
        <pre className="bg-muted max-h-64 overflow-auto rounded-md p-3 text-xs whitespace-pre-wrap break-words">
          {body}
        </pre>
      ) : error ? null : (
        <p className="text-muted-foreground text-sm">{empty}</p>
      )}
      {error ? (
        <p className="text-destructive text-sm" role="alert">
          {error}
        </p>
      ) : null}
    </section>
  );
}
