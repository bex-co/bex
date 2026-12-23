import {
  memo,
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
import { useStableHandler } from "@/common/hooks/use-stable-handler";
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
 * How many rows the list mounts at first, and adds each time the reader
 * nears its end (w36/m1150): 2,000 rows of buttons is a slow mount and a
 * slow re-render on every poll, and a reader seldom scrolls past the first.
 */
export const EVENT_TIMELINE_ROWS = 100;

/** How near the list's end, in pixels, a scroll mounts the next rows. */
const MORE_ROWS_WITHIN = 600;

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
  /** Nothing is read yet: the panel shows Render's skeleton. */
  loading: boolean;
  /** The last event read failed; the markers are the ones loaded before. */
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
  const [rowLimit, setRowLimit] = useState(EVENT_TIMELINE_ROWS);
  const shown = Math.min(rowLimit, ordered.length);
  const days = useMemo(() => {
    const byDay = new Map<string, ChartEventMarker[]>();
    for (const marker of ordered.slice(0, shown)) {
      const day = new Date(marker.time).toDateString();
      const markersOfDay = byDay.get(day);
      if (markersOfDay) markersOfDay.push(marker);
      else byDay.set(day, [marker]);
    }
    return [...byDay.values()];
  }, [ordered, shown]);
  const showMore = useCallback(
    () =>
      setRowLimit((limit) =>
        limit < ordered.length ? limit + EVENT_TIMELINE_ROWS : limit,
      ),
    [ordered.length],
  );
  // The rows are memoized, so a poll or the next hundred rows re-render only
  // the rows whose event changed; their handlers keep one identity.
  const selectRow = useStableHandler((marker: ChartEventMarker) =>
    onSelect(marker),
  );
  const hoverRow = useStableHandler((marker: ChartEventMarker) =>
    onHover?.(marker),
  );
  const focusRow = useStableHandler((marker: ChartEventMarker) => {
    onHover?.(marker);
    // A keyboard reader tabbing toward the end gets the next rows before
    // reaching it.
    if (ordered.indexOf(marker) >= shown - EVENT_TIMELINE_ROWS / 2) showMore();
  });
  const selectedIndex =
    selectedTime === undefined
      ? -1
      : ordered.findIndex((marker) => marker.time === selectedTime);
  const selected = selectedIndex >= 0 ? ordered[selectedIndex] : undefined;

  // The event Back returned from: focused and marked in the list for a
  // second, as Render's.
  const [returnedTo, setReturnedTo] = useState<string>();
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!returnedTo || selected) return;
    const row = Array.from(
      list.current?.querySelectorAll<HTMLButtonElement>("[data-event-id]") ??
        [],
    ).find((button) => button.dataset.eventId === returnedTo);
    row?.focus();
    row?.scrollIntoView?.({ block: "center" });
    const timer = setTimeout(() => setReturnedTo(undefined), 1000);
    return () => clearTimeout(timer);
  }, [returnedTo, selected]);
  const back = useCallback(() => {
    if (selected) {
      setReturnedTo(selected.id);
      // The list mounts as far as the event Back returns to.
      setRowLimit((limit) =>
        Math.max(
          limit,
          Math.ceil((selectedIndex + 1) / EVENT_TIMELINE_ROWS) *
            EVENT_TIMELINE_ROWS,
        ),
      );
    }
    onSelect(undefined);
  }, [selected, selectedIndex, onSelect]);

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
          ordered={ordered}
          older={ordered[selectedIndex + 1]}
          newer={ordered[selectedIndex - 1]}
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
          <div
            ref={list}
            className="flex min-h-0 flex-1 flex-col overflow-y-auto"
            onScroll={(e) => {
              const el = e.currentTarget;
              if (
                shown < ordered.length &&
                el.scrollHeight - el.scrollTop - el.clientHeight <
                  MORE_ROWS_WITHIN
              )
                showMore();
            }}
          >
            {ordered.length > 0 ? (
              <>
                {error && (
                  <p
                    role="status"
                    className="px-4 py-2 text-xs text-muted-foreground"
                  >
                    {t("metrics.refreshStale")}
                  </p>
                )}
                {days.map((day) => (
                  <div key={new Date(day[0].time).toDateString()}>
                    <h4 className="sticky top-0 z-[1] border-b bg-background px-4 py-2 text-sm font-medium">
                      {formatDateLong(
                        new Date(day[0].time).toISOString(),
                        i18n.language,
                      )}
                    </h4>
                    <ol>
                      {day.map((marker) => (
                        <EventRow
                          key={marker.id}
                          marker={marker}
                          returned={returnedTo === marker.id}
                          onSelect={selectRow}
                          onHover={hoverRow}
                          onFocus={focusRow}
                        />
                      ))}
                    </ol>
                  </div>
                ))}
                {loadedFrom !== undefined && shown === ordered.length && (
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

/** One event's row in the list: its time, its title and its status icon. */
const EventRow = memo(function EventRow({
  marker,
  returned,
  onSelect,
  onHover,
  onFocus,
}: {
  marker: ChartEventMarker;
  /** The event Back returned from, marked for a second. */
  returned: boolean;
  onSelect: (marker: ChartEventMarker) => void;
  onHover: (marker: ChartEventMarker) => void;
  onFocus: (marker: ChartEventMarker) => void;
}) {
  const { t, i18n } = useTranslations();
  return (
    <li className="border-b last:border-b-0">
      <button
        type="button"
        data-event-id={marker.id}
        onClick={() => onSelect(marker)}
        onMouseOver={() => onHover(marker)}
        onFocus={() => onFocus(marker)}
        className={cn(
          "relative flex w-full gap-2 px-4 py-2 text-left text-sm font-medium hover:bg-muted/40 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
          (marker.kind === "success" || marker.kind === "failure") && "pr-8",
          returned && "bg-muted/40",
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
  );
});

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
