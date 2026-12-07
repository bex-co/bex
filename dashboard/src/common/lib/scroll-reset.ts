/**
 * A new page opens at its top, and Back returns to where the reader was
 * (w1/239).
 *
 * A page scrolls in its `[data-page-scroll]` element, not in the window, and
 * a resource's layout (a service's, a database's, a sandbox group's, a
 * blueprint's) keeps that one element mounted across its pages. The router's
 * scroll restoration resets only the window on a new navigation and carries
 * every other scrolled element's offset over to the next page, so a deploy
 * opened from far down a service's Events feed opened scrolled past its title.
 *
 * This adds the page scroller to the elements a new navigation scrolls to the
 * top, when the path changes. A search- or hash-only change (a filter, a
 * section link) keeps its place, and a navigation that passes
 * `resetScroll: false` leaves every scroller where it is.
 *
 * Back and Forward restore the offset the router saved for that history
 * entry, but the router applies it as soon as the route renders, before the
 * page's cards have drawn: Settings was 1,133 px tall then and 6,357 px a
 * frame later, so its 5,505 px came back as 281, and a card that drew above
 * an offset already reached pushed 3,000 to 3,656. The offset the page had
 * when it was left is applied again each time its content changes size,
 * until the reader scrolls, the next navigation starts, or the page has had
 * RESTORE_HOLD_MS to draw.
 */

const PAGE_SCROLL_SELECTOR = "[data-page-scroll]";

/** How long Back keeps restoring while the page's content draws. */
const RESTORE_HOLD_MS = 2000;

/** Input that means the reader is scrolling, which ends a restore. */
const READER_SCROLL_EVENTS = [
  "wheel",
  "touchstart",
  "pointerdown",
  "keydown",
] as const;

interface RouterLocation {
  href: string;
  state: { __TSR_key?: string };
}

interface RouterChange {
  fromLocation?: RouterLocation;
  toLocation: RouterLocation;
  pathChanged: boolean;
}

/** Structural, like telemetry-router.ts's `RenderedRouter`, so this module
 *  does not type itself against the app's router. */
interface ScrollResetRouter {
  subscribe(
    eventType: "onBeforeNavigate" | "onResolved" | "onRendered",
    fn: (event: RouterChange) => void,
  ): unknown;
  options: {
    scrollToTopSelectors?: Array<string | (() => Element | null | undefined)>;
  };
}

/** The router's own key for a history entry's saved offsets
 *  (`defaultGetScrollRestorationKey`). */
function entryKey(location: RouterLocation): string {
  return location.state.__TSR_key || location.href;
}

function pageScroller(): Element | null {
  return document.querySelector(PAGE_SCROLL_SELECTOR);
}

/** Sets `top` again each time the scroller's content changes size. Returns
 *  what stops it. */
function holdOffset(scroller: Element, top: number): () => void {
  const done = new AbortController();
  const observer = new ResizeObserver(() => {
    scroller.scrollTop = top;
  });
  const timer = setTimeout(() => done.abort(), RESTORE_HOLD_MS);
  done.signal.addEventListener("abort", () => {
    observer.disconnect();
    clearTimeout(timer);
  });
  for (const child of scroller.children) observer.observe(child);
  for (const type of READER_SCROLL_EVENTS) {
    window.addEventListener(type, () => done.abort(), {
      capture: true,
      passive: true,
      signal: done.signal,
    });
  }
  return () => done.abort();
}

export function installPageScrollReset(router: ScrollResetRouter): void {
  if (typeof document === "undefined") return;
  let pathChanged = false;
  let stopRestore = () => {};
  const leftAt = new Map<string, number>();

  router.subscribe("onBeforeNavigate", (event) => {
    stopRestore();
    const scroller = pageScroller();
    if (event.fromLocation && scroller) {
      leftAt.set(entryKey(event.fromLocation), scroller.scrollTop);
    }
  });
  // Emitted just before the `onRendered` whose handler applies the router's
  // scroll reset, with the same navigation's change info.
  router.subscribe("onResolved", (event) => {
    pathChanged = event.pathChanged;
  });
  // Subscribed after the router's own handler, so this runs once it has
  // restored or reset. A new entry was never left, so only Back and Forward
  // find an offset here.
  router.subscribe("onRendered", (event) => {
    const top = leftAt.get(entryKey(event.toLocation));
    const scroller = pageScroller();
    if (top && scroller) stopRestore = holdOffset(scroller, top);
  });
  // Read on every render, and kept by RouterProvider's `update`, which
  // spreads the router's options.
  router.options.scrollToTopSelectors = [
    "window",
    () => (pathChanged ? pageScroller() : null),
  ];
}
