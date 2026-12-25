import {
  Fragment,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import { Loader2 } from "lucide-react";
import { TabsContent } from "@/common/components/ui/tabs";
import { fromBottom } from "@/common/lib/scroll-distance";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useTranslations } from "@/common/hooks/use-translations";
import { ReturnButton } from "@/features/logs/components/log-list-buttons";
import type { LogRange } from "@/features/logs/lib/log-range";
import type {
  SandboxEvents,
  SandboxRow,
} from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import { foldTimeline } from "@/features/sandbox-group-pages/lib/sandbox-timeline";
import { timelineDayStarts } from "@/features/sandbox-group-pages/lib/sandbox-view";
import { EventsFrame } from "./drawer-frames";
import { TIMELINE_LIST, TimelineDateDivider } from "./event-row";
import { ExecutionEvent } from "./execution-event";
import {
  SandboxLifecycleEventRow,
  SandboxSnapshotEventRow,
} from "./sandbox-event-details";

/** Where the reader left the Events panel, which the drawer keeps while
 *  another tab shows, as Render's keeps its scroll position. */
export interface EventsPanelPlace {
  top: number;
  atEnd: boolean;
}

// Render's Events panel (`Ufe` and the hook `Ape`, bundle of 2026-12-25,
// docs/render-artifacts/sandbox-groups.md § Lifecycle events: the fold): a
// reader within 20 px of its end is at the end, earlier events load within
// 20 px of its top, and while they load a spinner shows within 50 px of it,
// after 150 ms and for 200 ms at least.
const AT_END_PX = 20;
const LOAD_EARLIER_PX = 20;
const NEAR_TOP_PX = 50;
const SPINNER_DELAY_MS = 150;
const SPINNER_MIN_MS = 200;

interface EventsTabProps {
  sandbox: SandboxRow;
  events: SandboxEvents;
  placeRef: RefObject<EventsPanelPlace | undefined>;
  /** Expanded event ids. */
  openEvents: ReadonlySet<string>;
  onToggleEvent: (id: string) => void;
  /** Opens the Logs tab on a command's run; absent without logs access. */
  onViewLogs?: (range: LogRange) => void;
}

/**
 * The drawer's Events tab (w8-routine/m996): the folded cards oldest first,
 * as Render's drawer draws them, in a panel of the tab's own (the tab panel
 * itself, a keyboard stop named by its tab) that opens at its end, so the
 * newest card is at the bottom where the reader lands, and loads the page
 * before the oldest card when it is scrolled to its top.
 */
export function EventsTab(props: EventsTabProps) {
  const { t } = useTranslations();
  const { events } = props;
  return (
    <TabsContent
      value="events"
      className="relative min-h-0 overflow-y-auto px-4 [overflow-anchor:none] focus-visible:-outline-offset-2"
    >
      {events.loading ? (
        <EventsFrame />
      ) : events.error ? (
        <p className="pt-4 text-sm">{t("sandboxGroupPages.loadEventsError")}</p>
      ) : events.events.length === 0 ? (
        <p className="text-muted-foreground pt-4 text-sm">
          {t("sandboxGroupPages.noEvents")}
        </p>
      ) : (
        <EventCards {...props} />
      )}
    </TabsContent>
  );
}

/**
 * The panel's cards, mounted while the tab shows them: the tab panel stays
 * in the page while another tab shows, without its cards, so each mount
 * places the reader again.
 */
function EventCards({
  sandbox,
  events,
  placeRef,
  openEvents,
  onToggleEvent,
  onViewLogs,
}: EventsTabProps) {
  const { t } = useTranslations();
  const hydrated = useIsHydrated();
  const { group } = useSandboxGroupDetail();
  const startedAt = sandbox.createdAt ?? sandbox.startedAt;
  // Every loaded page at once, so a start that an earlier page brings folds
  // into the end already shown (w8-routine/m994).
  const cards = useMemo(
    () => foldTimeline(events.events, sandbox.createdAt),
    [events.events, sandbox.createdAt],
  );
  const dayStarts = useMemo(
    () =>
      timelineDayStarts(
        cards.map((card) => card.event.timestamp),
        hydrated,
      ),
    [cards, hydrated],
  );
  const { bodyRef, toEnd, awayFromEnd, spinning } = useEventsPanel(
    {
      first: cards[0]?.event.id,
      last: cards.at(-1)?.event.id,
      days: dayStarts.filter(Boolean).length,
    },
    events,
    placeRef,
  );
  return (
    <div ref={bodyRef}>
      {/* The panel's top inset, faded as on Render, where the spinner shows
          while an earlier page loads. */}
      <div className="from-background pointer-events-none sticky top-0 z-20 flex h-6 justify-center bg-linear-to-b to-transparent">
        {spinning ? (
          <span
            role="status"
            aria-label={t("sandboxGroupPages.loadingEarlierEvents")}
            className="flex items-center"
          >
            <Loader2
              aria-hidden="true"
              className="text-muted-foreground size-4 animate-spin"
            />
          </span>
        ) : null}
      </div>
      <ol className={TIMELINE_LIST}>
        {cards.map(({ event, lifecycle }, index) => {
          const row = {
            startedAt,
            previous: cards[index - 1]?.event.timestamp,
            open: openEvents.has(event.id),
            onToggle: () => onToggleEvent(event.id),
          };
          return (
            <Fragment key={event.id}>
              {dayStarts[index] && (
                <TimelineDateDivider instant={event.timestamp} />
              )}
              {event.__typename === "SandboxExecutionEvent" && (
                <ExecutionEvent
                  {...row}
                  event={event}
                  onViewLogs={onViewLogs}
                />
              )}
              {event.__typename === "SandboxLifecycleEvent" && lifecycle && (
                <SandboxLifecycleEventRow
                  {...row}
                  event={event}
                  card={lifecycle}
                />
              )}
              {event.__typename === "SandboxSnapshotEvent" && (
                <SandboxSnapshotEventRow
                  {...row}
                  event={event}
                  groupId={group.id}
                />
              )}
            </Fragment>
          );
        })}
      </ol>
      {/* Render's room under the newest card, clear of Return to Bottom. */}
      <div aria-hidden="true" className="h-14" />
      {awayFromEnd ? (
        <div className="sticky bottom-0 z-20 h-0">
          <ReturnButton descending={false} onClick={toEnd} />
        </div>
      ) : null}
    </div>
  );
}

/** The panel's first and last cards, and how many day dividers it draws. */
interface PanelCards {
  first?: string;
  last?: string;
  days: number;
}

/**
 * The Events panel's scrolling, as Render's: it opens at its end, or where
 * the reader left it; a newer card keeps a reader at the end there and
 * leaves every other reader's cards where they are; an earlier page loads
 * within 20 px of the top, or while the cards do not fill the panel, and
 * lands above the cards in view without moving them. The panel is the
 * element around `bodyRef`'s, read as the cards mount.
 */
function useEventsPanel(
  { first: firstKey, last: lastKey, days }: PanelCards,
  events: SandboxEvents,
  placeRef: RefObject<EventsPanelPlace | undefined>,
) {
  const bodyRef = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLElement | null>(null);
  const [awayFromEnd, setAwayFromEnd] = useState(false);
  const [nearTop, setNearTop] = useState(false);
  const atEnd = useRef(true);
  // The panel's height when it last laid out, so that a page landing above
  // keeps the cards' distance from the end; the cards it last asked for an
  // earlier page under.
  const height = useRef(0);
  const askedUnder = useRef<string | undefined>(undefined);
  const note = useCallback(
    (el: HTMLElement) => {
      atEnd.current = fromBottom(el) <= AT_END_PX;
      placeRef.current = { top: el.scrollTop, atEnd: atEnd.current };
      return atEnd.current;
    },
    [placeRef],
  );

  // Where the panel opens: at its end, or where the reader left it.
  useLayoutEffect(() => {
    const el = bodyRef.current?.parentElement ?? null;
    panel.current = el;
    if (!el) return;
    const left = placeRef.current;
    el.scrollTop = left && !left.atEnd ? left.top : el.scrollHeight;
    setAwayFromEnd(!note(el));
  }, [note, placeRef]);

  // A newer card, or the dividers the reader's zone draws once hydrated,
  // keep a reader at the end there; a page that lands above leaves the
  // cards in view where they were.
  const shown = useRef<PanelCards>({ first: firstKey, last: lastKey, days });
  useLayoutEffect(() => {
    const el = panel.current;
    const before = shown.current;
    shown.current = { first: firstKey, last: lastKey, days };
    if (!el) return;
    if ((before.last !== lastKey || before.days !== days) && atEnd.current) {
      el.scrollTop = el.scrollHeight;
    } else if (before.first !== firstKey) {
      el.scrollTop += el.scrollHeight - height.current;
    }
    note(el);
  }, [days, firstKey, lastKey, note]);
  useLayoutEffect(() => {
    const el = panel.current;
    if (el) height.current = el.scrollHeight;
  });

  // Cards that do not fill the panel leave nothing to scroll: the next page
  // loads at once, once for each set of cards, so a page that failed is read
  // again only on a scroll to the top, as on Render.
  const { hasMore, loadingEarlier, loadEarlier } = events;
  useEffect(() => {
    const el = panel.current;
    const cards = `${firstKey} ${lastKey}`;
    if (!el || !hasMore || loadingEarlier || askedUnder.current === cards)
      return;
    if (el.scrollHeight > el.clientHeight) return;
    askedUnder.current = cards;
    void loadEarlier();
  }, [firstKey, hasMore, lastKey, loadEarlier, loadingEarlier]);

  useEffect(() => {
    const el = panel.current;
    if (!el) return;
    const onScroll = () => {
      setAwayFromEnd(!note(el));
      setNearTop(el.scrollTop <= NEAR_TOP_PX);
      if (el.scrollTop <= LOAD_EARLIER_PX && hasMore && !loadingEarlier)
        void loadEarlier();
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  }, [hasMore, loadEarlier, loadingEarlier, note]);

  const toEnd = () => {
    const el = panel.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    note(el);
    setAwayFromEnd(false);
  };

  return {
    bodyRef,
    toEnd,
    awayFromEnd,
    spinning: useShownAfter(loadingEarlier && nearTop),
  };
}

/** `on`, shown once it has held for SPINNER_DELAY_MS and then for at least
 *  SPINNER_MIN_MS, so a fast page draws no spinner and a slow one no
 *  flicker. */
function useShownAfter(on: boolean) {
  const [shown, setShown] = useState(false);
  const since = useRef(0);
  useEffect(() => {
    if (on === shown) return;
    const wait = on
      ? SPINNER_DELAY_MS
      : Math.max(0, since.current + SPINNER_MIN_MS - Date.now());
    const timer = setTimeout(() => {
      since.current = Date.now();
      setShown(on);
    }, wait);
    return () => clearTimeout(timer);
  }, [on, shown]);
  return shown;
}
