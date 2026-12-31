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
 *
 * The section a URL's hash names places a page the reader goes to, and no
 * other (`pageHasPlace`). Loading the page again in place (`invalidate()`), or
 * replacing its address as a section link does, moves nothing: the router
 * would put back the offset it had and scroll to the hash (w3-routine/350).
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
  /** Unset until the document's first page has loaded. */
  fromLocation?: RouterLocation;
  toLocation: RouterLocation;
  pathChanged: boolean;
}

/** Structural, like telemetry-router.ts's `RenderedRouter`, so this module
 *  does not type itself against the app's router. */
interface ScrollResetRouter {
  subscribe(
    eventType:
      "onBeforeNavigate" | "onBeforeRouteMount" | "onResolved" | "onRendered",
    fn: (event: RouterChange) => void,
  ): unknown;
  /** Set while a link or `navigate()` starts its load, and not for
   *  `invalidate()` or a replaced address. */
  _pendingLocation?: unknown;
  options: {
    scrollRestoration?: boolean | ((opts: never) => boolean);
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

/** Back or Forward returned the reader to the page on screen. */
let returned = false;

/**
 * Whether the page on screen has its place already, so the section its URL
 * names must not be scrolled to: the reader scrolled, pressed or typed on it
 * (ReaderScrollScript notes that, from before the page hydrates), or Back
 * returned it to where they left it.
 */
export function pageHasPlace(): boolean {
  return returned || window.bexReaderScrolled === true;
}

/**
 * Watches the size of everything the page scrolls. A resource's page draws its
 * header beside its content, not around it, so the scroller's first child is
 * not the content on every page.
 */
export function observeContent(
  scroller: Element,
  onResize: () => void,
): ResizeObserver {
  const observer = new ResizeObserver(onResize);
  for (const child of scroller.children) observer.observe(child);
  return observer;
}

/** Runs `place` now and each time the scroller's content changes size, until
 *  the reader scrolls, presses or types, or `ms` pass. Returns what stops it. */
export function holdPlace(
  scroller: Element,
  place: () => void,
  ms: number,
): () => void {
  const done = new AbortController();
  // An observer's first report is the size the content already has.
  const observer = observeContent(scroller, place);
  const timer = setTimeout(() => done.abort(), ms);
  done.signal.addEventListener("abort", () => {
    observer.disconnect();
    clearTimeout(timer);
  });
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
  let firstRendered = false;
  // The page stays as it is: the document's first load, the page loaded again
  // in place, or its address replaced.
  let stays = true;

  const arrive = ({ fromLocation, toLocation }: RouterChange) => {
    if (stays) return;
    window.bexReaderScrolled = false;
    const key = entryKey(toLocation);
    returned =
      key !== (fromLocation && entryKey(fromLocation)) && leftAt.has(key);
  };

  router.subscribe("onBeforeNavigate", (event) => {
    const from = event.fromLocation && entryKey(event.fromLocation);
    const sameEntry = from === undefined || from === entryKey(event.toLocation);
    stays = sameEntry && !router._pendingLocation;
    if (stays) return;
    stopRestore();
    const scroller = pageScroller();
    if (!sameEntry && scroller) leftAt.set(from, scroller.scrollTop);
    arrive(event);
  });
  // Again as the new page mounts: a scroll since was the last page's.
  router.subscribe("onBeforeRouteMount", arrive);
  // Emitted just before the `onRendered` whose handler applies the router's
  // scroll reset, with the same navigation's change info.
  router.subscribe("onResolved", (event) => {
    pathChanged = event.pathChanged;
  });
  // Subscribed after the router's own handler, so this runs once it has
  // restored or reset.
  router.subscribe("onRendered", (event) => {
    firstRendered = true;
    if (stays || !returned) return;
    const top = leftAt.get(entryKey(event.toLocation));
    const scroller = pageScroller();
    if (top === undefined || !scroller) return;
    stopRestore = holdPlace(
      scroller,
      () => {
        scroller.scrollTop = top;
      },
      RESTORE_HOLD_MS,
    );
  });
  // Both are read on every render, and kept by RouterProvider's `update`,
  // which spreads the router's options.
  router.options.scrollRestoration = () =>
    !stays || (!firstRendered && !pageHasPlace());
  router.options.scrollToTopSelectors = [
    "window",
    () => (pathChanged ? pageScroller() : null),
  ];
}
