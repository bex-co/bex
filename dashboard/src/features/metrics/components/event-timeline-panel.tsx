import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  PanelRightClose,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  formatDateLong,
  formatMediumDateTime,
  formatShortDateTime,
  formatTimeToMinute,
} from "@/common/lib/format";
import { cn } from "@/common/lib/utils/utils";
import { ChartEventStatusIcon } from "@/features/metrics/components/chart-event-markers";
import { useEventStepKeys } from "@/features/metrics/hooks/use-event-step-keys";
import {
  chartEventLabel,
  type ChartEventMarker,
} from "@/features/metrics/lib/chart-events";

/**
 * How many events Render's Metrics event timeline loads at most (`Ae` in
 * `events-loaded-tracking-*.js`, shared by services and datastores).
 */
export const MAX_EVENT_TIMELINE_EVENTS = 2000;

/** One detail entry under a selected event; omit `label` for unlabelled body rows. */
export interface EventTimelineDetailRow {
  label?: string | null;
  value: ReactNode;
}

/** What a selected event shows under its title: its actions and details. */
export interface EventTimelineDetails {
  actions?: ReactNode;
  details?: readonly EventTimelineDetailRow[];
}

/**
 * Render's event timeline on a Metrics page (`ke`, `le` and `Ce` in
 * `events-loaded-tracking-*.js`, read 2026-12-11; w37/m1007, w37/m1064): a
 * 320-pixel panel headed "Event timeline" listing the window's events newest
 * first under a heading per day, each row its time, its title and, for a
 * success or a failure, its status icon. A row's click selects its event,
 * which then fills the panel: Back, its title and time, its actions and
 * details, and Previous and Next. Hovering a row names its event to the
 * charts; leaving the panel clears it.
 *
 * It lists markers, so a page lays it over whichever events it reads (a
 * Postgres's Metrics since w37/m1007; a service's Metrics since w37/m1064).
 */
export function EventTimelinePanel({
  markers,
  selectedMarker,
  loading,
  error = false,
  loadedFrom,
  quiet,
  emptyStateEnd,
  selectedTime,
  onSelect,
  onHover,
  details,
  overlay = false,
  onClose,
}: {
  /** The window's events, in any order. */
  markers: readonly ChartEventMarker[];
  /**
   * Fallback marker when `selectedTime` names an event hidden from `markers`
   * by a local filter (e.g. the service category filter): the selected view
   * still opens on it and steps through the visible list.
   */
  selectedMarker?: ChartEventMarker;
  /** Nothing is read yet: the panel shows Render's skeleton. */
  loading: boolean;
  /** The event read failed with no loaded events to show. */
  error?: boolean;
  /** Epoch ms of the oldest loaded event while older ones are unread. */
  loadedFrom?: number;
  /** The empty list's line ("It’s been quiet for last 12 hours."). */
  quiet: string;
  /** What follows it, such as "Reset filters" while nothing is picked. */
  emptyStateEnd?: ReactNode;
  selectedTime?: number;
  /** Selects an event, or with none returns to the list. */
  onSelect: (marker: ChartEventMarker | undefined) => void;
  onHover?: (marker: ChartEventMarker | undefined) => void;
  details?: (marker: ChartEventMarker) => EventTimelineDetails;
  /** Shown as the small screen's overlay, with a button closing it. */
  overlay?: boolean;
  onClose?: () => void;
}) {
  const { t, i18n } = useTranslations();
  // Newest first, an instant's events in the order they came.
  const ordered = useMemo(
    () => [...markers].sort((a, b) => b.time - a.time),
    [markers],
  );
  const days = useMemo(() => {
    const byDay = new Map<string, ChartEventMarker[]>();
    for (const marker of ordered) {
      const day = new Date(marker.time).toDateString();
      const markersOfDay = byDay.get(day);
      if (markersOfDay) markersOfDay.push(marker);
      else byDay.set(day, [marker]);
    }
    return [...byDay.values()];
  }, [ordered]);
  const { selected, stepOrdered, stepIndex } = useMemo(() => {
    if (selectedTime === undefined) {
      return { selected: undefined, stepOrdered: ordered, stepIndex: -1 };
    }
    const found = ordered.findIndex((marker) => marker.time === selectedTime);
    if (found >= 0) {
      return {
        selected: ordered[found],
        stepOrdered: ordered,
        stepIndex: found,
      };
    }
    if (selectedMarker && selectedMarker.time === selectedTime) {
      const merged = [...ordered, selectedMarker].sort(
        (a, b) => b.time - a.time,
      );
      return {
        selected: selectedMarker,
        stepOrdered: merged,
        stepIndex: merged.indexOf(selectedMarker),
      };
    }
    return { selected: undefined, stepOrdered: ordered, stepIndex: -1 };
  }, [ordered, selectedMarker, selectedTime]);

  // The event Back returned from: focused and marked in the list for a
  // second, as Render's.
  const [returnedTo, setReturnedTo] = useState<string>();
  const rows = useRef(new Map<string, HTMLButtonElement>());
  useEffect(() => {
    if (!returnedTo || selected) return;
    const row = rows.current.get(returnedTo);
    row?.focus();
    row?.scrollIntoView?.({ block: "center" });
    const timer = setTimeout(() => setReturnedTo(undefined), 1000);
    return () => clearTimeout(timer);
  }, [returnedTo, selected]);
  const back = useCallback(() => {
    if (selected) setReturnedTo(selected.id);
    onSelect(undefined);
  }, [selected, onSelect]);

  // Escape closes the overlay while it lists the events, as Render's.
  useEffect(() => {
    if (!overlay || !onClose || selected) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented) onClose();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [overlay, onClose, selected]);

  const close = overlay && onClose && (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={t("metrics.eventTimelineCollapse")}
      onClick={onClose}
    >
      <PanelRightClose />
    </Button>
  );

  return (
    <section
      aria-label={t("metrics.eventsTitle")}
      className={cn(
        "flex w-[320px] flex-col overflow-hidden rounded-md border bg-background",
        selected
          ? "h-[calc(100vh-12rem)]"
          : "max-h-[calc(100vh-12rem)] min-h-[220px]",
        overlay && "h-full max-h-full w-full shadow-lg",
      )}
      onMouseLeave={() => onHover?.(undefined)}
    >
      {selected ? (
        <SelectedEvent
          marker={selected}
          title={chartEventLabel(selected, t)}
          time={formatShortDateTime(selected.time, i18n.language)}
          details={details?.(selected)}
          ordered={stepOrdered}
          older={stepOrdered[stepIndex + 1]}
          newer={stepOrdered[stepIndex - 1]}
          onSelect={onSelect}
          onBack={back}
          close={close}
        />
      ) : (
        <>
          <div className="flex h-14 shrink-0 items-center justify-between border-b px-4">
            <h3 className="text-base font-semibold">
              {t("metrics.eventsTitle")}
            </h3>
            {close}
          </div>
          <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
            {ordered.length > 0 ? (
              <>
                {days.map((day) => (
                  <div key={day[0].time}>
                    <h4 className="sticky top-0 z-[1] border-b bg-background px-4 py-2 text-sm font-medium">
                      {formatDateLong(
                        new Date(day[0].time).toISOString(),
                        i18n.language,
                      )}
                    </h4>
                    <ol>
                      {day.map((marker) => (
                        <li
                          key={marker.id}
                          className="border-b last:border-b-0"
                        >
                          <button
                            type="button"
                            ref={(node) => {
                              if (node) rows.current.set(marker.id, node);
                              else rows.current.delete(marker.id);
                            }}
                            onClick={() => onSelect(marker)}
                            onMouseOver={() => onHover?.(marker)}
                            onFocus={() => onHover?.(marker)}
                            className={cn(
                              "relative flex w-full gap-2 px-4 py-2 text-left text-sm font-medium hover:bg-muted/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
                              (marker.kind === "success" ||
                                marker.kind === "failure") &&
                                "pr-8",
                              returnedTo === marker.id && "bg-muted/40",
                            )}
                          >
                            <time
                              dateTime={new Date(marker.time).toISOString()}
                              className="min-w-16 shrink-0 text-muted-foreground"
                            >
                              {formatTimeToMinute(marker.time, i18n.language)}
                            </time>
                            <span>{chartEventLabel(marker, t)}</span>
                            <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center">
                              <ChartEventStatusIcon marker={marker} />
                            </span>
                          </button>
                        </li>
                      ))}
                    </ol>
                  </div>
                ))}
                {loadedFrom !== undefined && (
                  <p className="px-4 py-4 text-center text-xs text-muted-foreground">
                    {t("metrics.eventTimelineBeforeNotLoaded", {
                      time: formatMediumDateTime(loadedFrom, i18n.language),
                    })}
                  </p>
                )}
              </>
            ) : loading ? (
              <div role="status" aria-label={t("metrics.eventsLoading")}>
                <div className="flex h-9 items-center border-b px-4 py-2">
                  <Skeleton className="h-4 w-32" />
                </div>
                {[0, 1, 2].map((i) => (
                  <div
                    key={i}
                    className="flex items-center gap-4 border-b px-4 py-2.5"
                  >
                    <Skeleton className="h-4 w-16" />
                    <Skeleton className="h-4 w-full" />
                  </div>
                ))}
              </div>
            ) : error ? (
              <div
                role="alert"
                className="my-auto flex items-center justify-center gap-2 px-4 py-8 text-sm text-muted-foreground"
              >
                <AlertCircle className="size-4 shrink-0" aria-hidden="true" />
                <span>{t("metrics.eventsError")}</span>
              </div>
            ) : loadedFrom === undefined ? (
              <div
                role="status"
                className="my-auto flex flex-col items-center px-4 py-8 text-center"
              >
                <strong className="text-sm font-medium">
                  {t("metrics.eventsEmptyTitle")}
                </strong>
                <span className="text-xs text-muted-foreground">{quiet}</span>
                {emptyStateEnd}
              </div>
            ) : (
              <div
                role="status"
                className="my-auto flex flex-col items-center gap-2 px-4 py-8 text-center"
              >
                <strong className="text-sm font-medium">
                  {t("metrics.eventTimelineOlderNotLoaded")}
                </strong>
                <span className="text-xs text-muted-foreground">
                  {t("metrics.eventTimelineLoadedFrom", {
                    time: formatMediumDateTime(loadedFrom, i18n.language),
                  })}
                </span>
              </div>
            )}
          </div>
        </>
      )}
    </section>
  );
}

/**
 * The timeline showing one event, as Render's (`Ce`): Back (focused as it
 * opens), the event's title and time, its actions and details, and Previous
 * (older) and Next (newer), with Render's keys.
 */
function SelectedEvent({
  marker,
  title,
  time,
  details,
  ordered,
  older,
  newer,
  onSelect,
  onBack,
  close,
}: {
  marker: ChartEventMarker;
  title: string;
  time: string;
  details: EventTimelineDetails | undefined;
  ordered: readonly ChartEventMarker[];
  older: ChartEventMarker | undefined;
  newer: ChartEventMarker | undefined;
  onSelect: (marker: ChartEventMarker) => void;
  onBack: () => void;
  close: ReactNode;
}) {
  const { t } = useTranslations();
  const backRef = useRef<HTMLButtonElement>(null);
  useEffect(() => backRef.current?.focus(), []);
  useEventStepKeys({ ordered, older, newer, onSelect, onBack });
  const rows = details?.details ?? [];

  return (
    <>
      <header className="flex flex-col gap-2 border-b p-4">
        <div className="flex items-center justify-between">
          <Button
            ref={backRef}
            variant="ghost"
            size="icon-sm"
            aria-label={t("metrics.eventTimelineBack")}
            onClick={onBack}
          >
            <ArrowLeft />
          </Button>
          {close}
        </div>
        <h3 className="text-base font-semibold">{title}</h3>
        <time
          dateTime={new Date(marker.time).toISOString()}
          className="text-xs text-muted-foreground"
        >
          {time}
        </time>
      </header>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        {details?.actions ? (
          <div className="flex flex-wrap gap-2">{details.actions}</div>
        ) : null}
        {rows.length > 0 ? (
          <div className="flex flex-col gap-4 text-sm">
            {rows.map((row, index) =>
              row.label ? (
                <dl key={index} className="flex flex-col gap-1">
                  <dt className="text-xs text-muted-foreground">{row.label}</dt>
                  <dd className="break-words">{row.value}</dd>
                </dl>
              ) : (
                <div key={index} className="break-words">
                  {row.value}
                </div>
              ),
            )}
          </div>
        ) : null}
      </div>
      <footer className="mt-auto flex items-center justify-between border-t px-3 py-2">
        <Button
          variant="ghost"
          size="sm"
          disabled={!older}
          onClick={() => older && onSelect(older)}
        >
          <ArrowLeft />
          {t("metrics.eventTimelinePrevious")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={!newer}
          onClick={() => newer && onSelect(newer)}
        >
          {t("metrics.eventTimelineNext")}
          <ArrowRight />
        </Button>
      </footer>
    </>
  );
}
