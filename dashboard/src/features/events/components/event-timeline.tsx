import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  CircleDot,
  ScrollText,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Card,
  CardContent,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatShortDateTime } from "@/common/lib/format";
import { cn } from "@/common/lib/utils/utils.ts";
import { useServiceBase } from "@/features/services/lib/service-base";
import { RelativeAge } from "@/common/components/relative-time";
import {
  useServiceEvents,
  type ServiceEventView,
} from "@/features/events/hooks/use-service-events";
import {
  filterTimelineEvents,
  type EventTimelineFilter,
} from "@/features/events/lib/timeline";
import {
  chartEventLabel,
  toChartEventMarkers,
} from "@/features/metrics/lib/chart-events";

// The category filter lives in the Metrics toolbar (Render's filter-events
// control, w5/m42) — the timeline itself just renders whatever the filter
// admits, so it stays a pure presentation of the selected range.
//
// An event is selected from the timeline or from its badge on a chart
// (w37/006), as on Render's ServiceMetrics: the timeline then shows that one
// event, with a way back to the list and Previous and Next through it.
export function EventTimeline({
  serviceId,
  startTime,
  endTime,
  filter = "all",
  selectedTime,
  onSelectEvent,
}: {
  serviceId: string;
  startTime: string;
  endTime: string;
  filter?: EventTimelineFilter;
  /** Epoch ms of the page's selected event, if one is selected. */
  selectedTime?: number;
  /** Selects an event, or with none returns to the list. */
  onSelectEvent: (event: ServiceEventView | undefined) => void;
}) {
  const { t } = useTranslations();
  const { events, loading, error } = useServiceEvents(serviceId, {
    limit: 100,
    startTime,
    endTime,
    autoPaginate: true,
  });
  // Each event's title and time, as its badge on the charts names it.
  const markers = useMemo(
    () =>
      new Map(
        toChartEventMarkers(events, startTime, endTime).map((m) => [m.id, m]),
      ),
    [events, startTime, endTime],
  );
  const title = (event: ServiceEventView) => {
    const marker = markers.get(event.id);
    return marker ? chartEventLabel(marker, t) : t("metrics.eventsChanged");
  };
  const visible = filterTimelineEvents(events, startTime, endTime, filter);
  const selected =
    selectedTime === undefined
      ? undefined
      : events.find((event) => markers.get(event.id)?.time === selectedTime);

  // The event Back returned from: focused and marked in the list for a
  // second, as Render's.
  const [returnedTo, setReturnedTo] = useState<string>();
  const items = useRef(new Map<string, HTMLButtonElement>());
  useEffect(() => {
    if (!returnedTo || selected) return;
    const item = items.current.get(returnedTo);
    item?.focus();
    item?.scrollIntoView?.({ block: "nearest", inline: "center" });
    const timer = setTimeout(() => setReturnedTo(undefined), 1000);
    return () => clearTimeout(timer);
  }, [returnedTo, selected]);

  if (selected) {
    // Newest first, the selected event among them even where the category
    // filter hides it from the list.
    const time = (event: ServiceEventView) => markers.get(event.id)?.time ?? 0;
    const ordered = [
      ...visible,
      ...(visible.includes(selected) ? [] : [selected]),
    ].sort((a, b) => time(b) - time(a));
    const index = ordered.indexOf(selected);
    return (
      <SelectedEvent
        serviceId={serviceId}
        event={selected}
        title={title(selected)}
        ordered={ordered}
        older={ordered[index + 1]}
        newer={ordered[index - 1]}
        onSelectEvent={onSelectEvent}
        onBack={() => {
          setReturnedTo(selected.id);
          onSelectEvent(undefined);
        }}
      />
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("metrics.eventsTitle")}</CardTitle>
      </CardHeader>
      <CardContent>
        {loading && events.length === 0 ? (
          <div
            className="space-y-2"
            role="status"
            aria-label={t("metrics.eventsLoading")}
          >
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex items-center gap-2">
                <Skeleton className="size-4 shrink-0 rounded-full" />
                <Skeleton className="h-3 w-40" />
              </div>
            ))}
          </div>
        ) : error ? (
          <div className="flex min-h-20 items-center justify-center gap-2 text-sm text-muted-foreground">
            <AlertCircle className="size-4" />
            {t("metrics.eventsError")}
          </div>
        ) : visible.length === 0 ? (
          <div className="min-h-20 py-4 text-center" role="status">
            <p className="text-sm font-medium">
              {t("metrics.eventsEmptyTitle")}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {t("metrics.eventsEmptyBody")}
            </p>
          </div>
        ) : (
          <ol
            className="flex gap-3 overflow-x-auto pb-1"
            aria-label={t("metrics.eventsTitle")}
          >
            {visible.map((event) => (
              <li key={event.id}>
                <button
                  type="button"
                  ref={(node) => {
                    if (node) items.current.set(event.id, node);
                    else items.current.delete(event.id);
                  }}
                  onClick={() => onSelectEvent(event)}
                  className={cn(
                    "block min-w-40 rounded-md border p-3 text-left hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    returnedTo === event.id && "bg-muted/30",
                  )}
                >
                  <span className="flex items-center gap-2">
                    <CircleDot className="size-3.5 text-primary" />
                    <span className="truncate text-sm font-medium">
                      {title(event)}
                    </span>
                  </span>
                  {event.timestamp ? (
                    <RelativeAge
                      value={event.timestamp}
                      className="mt-1 block text-xs text-muted-foreground"
                    />
                  ) : null}
                </button>
              </li>
            ))}
          </ol>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * The timeline showing one event, as Render's: Back to the list (focused when
 * it opens), the event's title and time, its deploy's logs for a deploy's
 * event, and Previous (older) and Next (newer). Escape goes back, ← or p and
 * → or n step, Home and End jump to the newest and the oldest.
 */
function SelectedEvent({
  serviceId,
  event,
  title,
  ordered,
  older,
  newer,
  onSelectEvent,
  onBack,
}: {
  serviceId: string;
  event: ServiceEventView;
  title: string;
  /** The events Home and End reach, newest first. */
  ordered: ServiceEventView[];
  older: ServiceEventView | undefined;
  newer: ServiceEventView | undefined;
  onSelectEvent: (event: ServiceEventView) => void;
  onBack: () => void;
}) {
  const { t, i18n } = useTranslations();
  const base = useServiceBase();
  const back = useRef<HTMLButtonElement>(null);
  useEffect(() => back.current?.focus(), []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey) return;
      if (e.target instanceof Element && e.target.closest(KEYS_ELSEWHERE)) {
        return;
      }
      const to =
        e.key === "ArrowLeft" || e.key === "p"
          ? older
          : e.key === "ArrowRight" || e.key === "n"
            ? newer
            : e.key === "Home"
              ? ordered[0]
              : e.key === "End"
                ? ordered.at(-1)
                : undefined;
      if (e.key === "Escape") onBack();
      else if (to) onSelectEvent(to);
      else return;
      e.preventDefault();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [older, newer, ordered, onBack, onSelectEvent]);

  const deployId = event.details?.deployId;
  return (
    <Card>
      <CardHeader>
        <div>
          <Button
            ref={back}
            variant="ghost"
            size="icon-sm"
            aria-label={t("metrics.eventTimelineBack")}
            onClick={onBack}
          >
            <ArrowLeft />
          </Button>
        </div>
        <CardTitle>{title}</CardTitle>
        {event.timestamp ? (
          <time
            dateTime={event.timestamp}
            className="text-xs text-muted-foreground"
          >
            {formatShortDateTime(event.timestamp, i18n.language)}
          </time>
        ) : null}
      </CardHeader>
      {deployId ? (
        <CardContent>
          <Button asChild variant="outline" size="sm">
            <Link
              to={`${base}/$serviceId/deploys/$deployId`}
              params={{ serviceId, deployId }}
              target="_blank"
            >
              <ScrollText />
              {t("metrics.eventTimelineViewDeployLogs")}
            </Link>
          </Button>
        </CardContent>
      ) : null}
      <CardFooter className="justify-between border-t">
        <Button
          variant="ghost"
          size="sm"
          disabled={!older}
          onClick={() => older && onSelectEvent(older)}
        >
          <ArrowLeft />
          {t("metrics.eventTimelinePrevious")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={!newer}
          onClick={() => newer && onSelectEvent(newer)}
        >
          {t("metrics.eventTimelineNext")}
          <ArrowRight />
        </Button>
      </CardFooter>
    </Card>
  );
}

/** Where a key belongs to what has focus, not to the timeline. */
const KEYS_ELSEWHERE =
  'input, textarea, select, [contenteditable="true"], [role="menu"], [role="listbox"], [role="dialog"]';
