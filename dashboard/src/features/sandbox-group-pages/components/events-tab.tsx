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
import {
  cardHolds,
  foldTimeline,
} from "@/features/sandbox-group-pages/lib/sandbox-timeline";
import {
  FIRST_LATENCY_MS,
  nextLatency,
  pageSizer,
  readAheadPx,
  ROW_PX,
  scrolledTo,
  velocityAt,
  type ScrollMotion,
} from "@/features/sandbox-group-pages/lib/read-ahead";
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
// after 150 ms and for 200 ms at least. Further down they load ahead of the
// reader (lib/read-ahead.ts), at most 4 pages between two presses of a key,
// a button or the screen (`Dpe`, `BV`).
const AT_END_PX = 20;
const LOAD_EARLIER_PX = 20;
const NEAR_TOP_PX = 50;
const SPINNER_DELAY_MS = 150;
const SPINNER_MIN_MS = 200;
const PAGES_PER_PRESS = 4;
const PRESSES = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
// Render's `Ope` and `kpe`: an event the URL focuses that is not loaded
// pages back 100 events at a time, at most 10 pages for it (w8-routine/520).
const FOCUS_PAGE_SIZE = 100;
const FOCUS_PAGES = 10;

interface EventsTabProps {
  sandbox: SandboxRow;
  events: SandboxEvents;
  placeRef: RefObject<EventsPanelPlace | undefined>;
  /** Expanded event ids. */
  openEvents: ReadonlySet<string>;
  onToggleEvent: (id: string) => void;
  /** Opens the Logs tab on a command's run; absent without logs access. */
  onViewLogs?: (range: LogRange) => void;
  /** The event the URL's `?event=` focuses, a failed snapshot's View in
   *  timeline (w8-routine/520). */
  focusedEventId?: string;
}

/**
 * The drawer's Events tab (w8-routine/m996): the folded cards oldest first,
 * as Render's drawer draws them, in a panel of the tab's own (the tab panel
 * itself, a keyboard stop named by its tab) that opens at its end, so the
 * newest card is at the bottom where the reader lands, and loads the page
 * before the oldest card when it is scrolled to its top. An event the URL
 * focuses is paged back for and scrolled to the panel's middle once loaded
 * (w8-routine/520).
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
  focusedEventId,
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
    focusedEventId
      ? {
          id: focusedEventId,
          at: cards.findIndex((card) => cardHolds(card, focusedEventId)),
        }
      : undefined,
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

/** The event the URL focuses, and the index of the card that holds it, -1
 *  while no loaded card does. */
interface PanelFocus {
  id: string;
  at: number;
}

/**
 * The Events panel's scrolling, as Render's: it opens at its end, or where
 * the reader left it; a newer card keeps a reader at the end there; an
 * earlier page loads within 20 px of the top, or while the cards do not
 * fill the panel, and ahead of a reader scrolling toward the top, sized to
 * how fast they go. Any other change at either end, a page landing above
 * or the oldest cards cut as newer ones land (w8-routine/519), leaves the
 * cards in view where they are. An event the URL focuses pages back until
 * it is loaded, and its card then scrolls to the panel's middle
 * (w8-routine/520). The panel is the element around `bodyRef`'s, read as
 * the cards mount.
 */
function useEventsPanel(
  { first: firstKey, last: lastKey, days }: PanelCards,
  events: SandboxEvents,
  placeRef: RefObject<EventsPanelPlace | undefined>,
  focus: PanelFocus | undefined,
) {
  const bodyRef = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLElement | null>(null);
  const [awayFromEnd, setAwayFromEnd] = useState(false);
  const [nearTop, setNearTop] = useState(false);
  const atEnd = useRef(true);
  // Where each card sat when the panel last laid out, so that a change at
  // either end keeps the card at the reader's top where it was.
  const laidOut = useRef<CardTop[]>([]);
  // How the reader scrolls, which sizes the pages; the last page's latency;
  // the pages asked since the reader last pressed; whether one is being
  // asked; and the oldest event a page failed under.
  const motion = useRef<ScrollMotion>({ top: 0, time: 0, velocity: 0 });
  const [sizer] = useState(pageSizer);
  const latency = useRef(FIRST_LATENCY_MS);
  const pagesSincePress = useRef(0);
  const asking = useRef(false);
  const failedUnder = useRef<string | undefined>(undefined);
  const note = useCallback(
    (el: HTMLElement) => {
      atEnd.current = fromBottom(el) <= AT_END_PX;
      placeRef.current = { top: el.scrollTop, atEnd: atEnd.current };
      return atEnd.current;
    },
    [placeRef],
  );
  /** `note`, after the panel scrolled itself: no move of the reader's. */
  const placed = useCallback(
    (el: HTMLElement) => {
      motion.current = { ...motion.current, top: el.scrollTop };
      return note(el);
    },
    [note],
  );

  // Where the panel opens: at its end, or where the reader left it.
  useLayoutEffect(() => {
    const el = bodyRef.current?.parentElement ?? null;
    panel.current = el;
    if (!el) return;
    const left = placeRef.current;
    el.scrollTop = left && !left.atEnd ? left.top : el.scrollHeight;
    setAwayFromEnd(!placed(el));
  }, [placed, placeRef]);

  // A newer card, or the dividers the reader's zone draws once hydrated,
  // keep a reader at the end there (Render's `mV`). Any other change at
  // either end leaves the card at the reader's top where it was, as
  // Render's list, anchored at its end, keeps it (TanStack Virtual's
  // `anchorTo: "end"`): a page that lands above, and a newer card that
  // lands at the end of a list cut to the most it keeps.
  const shown = useRef<PanelCards>({ first: firstKey, last: lastKey, days });
  useLayoutEffect(() => {
    const el = panel.current;
    const before = shown.current;
    shown.current = { first: firstKey, last: lastKey, days };
    if (!el) return;
    const newer = before.last !== lastKey || before.days !== days;
    if (newer && atEnd.current) {
      el.scrollTop = el.scrollHeight;
    } else if (newer || before.first !== firstKey) {
      keepTopCard(el, laidOut.current, motion.current.top);
    }
    placed(el);
  }, [days, firstKey, lastKey, placed]);
  // Render's `eV`: once a card holds the event the URL focuses, the panel
  // scrolls it to its middle, once for each event focused.
  const focusedId = focus?.id;
  const focusedAt = focus?.at ?? -1;
  const scrolledToFocus = useRef<string | undefined>(undefined);
  useLayoutEffect(() => {
    const el = panel.current;
    if (!el || !focusedId || scrolledToFocus.current === focusedId) return;
    const card = cardTops(bodyRef.current?.querySelector("ol"))[focusedAt];
    if (!card) return;
    scrolledToFocus.current = focusedId;
    el.scrollTop = card.top - (el.clientHeight - card.card.offsetHeight) / 2;
    setAwayFromEnd(!placed(el));
  }, [focusedAt, focusedId, placed]);
  useLayoutEffect(() => {
    laidOut.current = cardTops(bodyRef.current?.querySelector("ol"));
  });

  // Render's `z`: the page before the oldest event loads within 20 px of the
  // top or while the cards do not fill the panel, and further down once the
  // reader is within `readAheadPx` of the top, a few pages a press. One page
  // loads at a time, as large as the reader's scrolling asks.
  const { hasMore, loadingEarlier, loadEarlier } = events;
  const oldest = events.events.at(-1)?.id;
  /** Asks for the `size` events before the oldest loaded one (Render's
   *  `L`), timing the page and noting the oldest event one failed under. */
  const ask = useCallback(
    (size: number) => {
      const now = performance.now();
      asking.current = true;
      void (async () => {
        try {
          const landed = await loadEarlier(size);
          if (landed) {
            failedUnder.current = undefined;
            latency.current = nextLatency(
              latency.current,
              performance.now() - now,
            );
          } else if (landed === false) {
            failedUnder.current = oldest;
          }
        } finally {
          asking.current = false;
        }
      })();
    },
    [loadEarlier, oldest],
  );
  const readAhead = useCallback(() => {
    const el = panel.current;
    if (!el || !hasMore || loadingEarlier || asking.current) return;
    const now = performance.now();
    const top = el.scrollTop;
    if (top > LOAD_EARLIER_PX && el.scrollHeight > el.clientHeight) {
      if (pagesSincePress.current >= PAGES_PER_PRESS) return;
      const towardTop = Math.max(0, -velocityAt(motion.current, now));
      if (top > readAheadPx(towardTop, latency.current, el.clientHeight))
        return;
    }
    pagesSincePress.current += 1;
    ask(sizer.pageSize(top / ROW_PX, now));
  }, [ask, hasMore, loadingEarlier, sizer]);

  // The focused event's pages (FOCUS_PAGE_SIZE, FOCUS_PAGES) are no
  // reader's: they count toward no press, as Render's `Ope` pages do not.
  const focusPaging = useRef<{ id?: string; pages: number }>({ pages: 0 });
  const focusLoaded = focusedId
    ? events.events.some((event) => event.id === focusedId)
    : true;
  useEffect(() => {
    if (!focusedId || focusLoaded || !hasMore) return;
    if (loadingEarlier || asking.current) return;
    if (focusPaging.current.id !== focusedId)
      focusPaging.current = { id: focusedId, pages: 0 };
    if (focusPaging.current.pages >= FOCUS_PAGES) return;
    focusPaging.current.pages += 1;
    ask(FOCUS_PAGE_SIZE);
  }, [ask, focusLoaded, focusedId, hasMore, loadingEarlier, oldest]);

  // As a page lands, the panel asks again while its cards do not fill it or
  // the reader is reading ahead; not for the oldest event a page failed
  // under, which the next scroll near the top reads again, as on Render.
  useEffect(() => {
    const el = panel.current;
    if (!el || loadingEarlier || failedUnder.current === oldest) return;
    if (el.scrollHeight > el.clientHeight && pagesSincePress.current === 0)
      return;
    readAhead();
  }, [loadingEarlier, oldest, readAhead]);

  useEffect(() => {
    const el = panel.current;
    if (!el) return;
    const onScroll = () => {
      setAwayFromEnd(!note(el));
      setNearTop(el.scrollTop <= NEAR_TOP_PX);
      const now = performance.now();
      const was = motion.current;
      if (el.scrollTop !== was.top) {
        motion.current = scrolledTo(was, el.scrollTop, now);
        sizer.noteScroll((el.scrollTop - was.top) / ROW_PX, now);
      }
      readAhead();
    };
    const onPress = () => {
      pagesSincePress.current = 0;
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    for (const press of PRESSES)
      el.addEventListener(press, onPress, { passive: true });
    return () => {
      el.removeEventListener("scroll", onScroll);
      for (const press of PRESSES) el.removeEventListener(press, onPress);
    };
  }, [note, readAhead, sizer]);

  const toEnd = () => {
    const el = panel.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    placed(el);
    setAwayFromEnd(false);
  };

  return {
    bodyRef,
    toEnd,
    awayFromEnd,
    spinning: useShownAfter(loadingEarlier && nearTop),
  };
}

/** A card of the panel's and its top in the panel's scrolled content. */
interface CardTop {
  card: HTMLElement;
  top: number;
}

/** The list's cards, oldest first, and where each sits; the day dividers,
 *  which stick to the panel's top, are no place to keep. */
function cardTops(list: HTMLElement | null | undefined): CardTop[] {
  if (!list) return [];
  return Array.from(list.children)
    .filter(
      (card): card is HTMLElement =>
        card instanceof HTMLElement &&
        card.getAttribute("role") !== "presentation",
    )
    .map((card) => ({ card, top: list.offsetTop + card.offsetTop }));
}

/**
 * Scrolls the panel so the card that was at the reader's top, scrolled to
 * `top` as `before` laid out, is where it was, or the first card above a
 * reader in the panel's top inset. A card the list no longer draws leaves
 * the panel where it is, as Render's does.
 */
function keepTopCard(el: HTMLElement, before: CardTop[], top: number) {
  let kept = before[0];
  for (const card of before) if (card.top <= top) kept = card;
  const list = kept?.card.isConnected ? kept.card.parentElement : null;
  if (!kept || !list) return;
  el.scrollTop = list.offsetTop + kept.card.offsetTop + top - kept.top;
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
