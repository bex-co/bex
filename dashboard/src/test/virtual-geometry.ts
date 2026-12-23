import { afterEach, beforeEach } from "vitest";

// Scoped jsdom layout-geometry harness for @tanstack/react-virtual tests.
//
// jsdom performs no layout: every element reports `offsetWidth`/`offsetHeight`
// and `clientWidth`/`clientHeight` of 0. @tanstack/react-virtual measures the
// scroll viewport through `clientHeight` (virtual-core's `getRect`; it read
// `offsetHeight` before 3.22) and each row through `offsetHeight` (its default
// `measureElement`), so a virtualizer under jsdom sees a 0-height viewport,
// computes an empty visible range, and renders nothing — which is exactly why
// the w9/m63 virtualization attempt was reverted as unverifiable.
//
// This helper synthesizes just enough geometry for the virtualizer to compute a
// real visible window: the scroll viewport (marked `data-log-viewport`) gets a
// fixed offset and client size, and each measured row (marked `data-index`)
// gets a fixed row `offsetHeight`. It is deliberately SCOPED — it redefines the
// `HTMLElement.prototype` offset getters and the `Element.prototype` client
// getters only between the `beforeEach`/`afterEach` of the file that calls
// `setupVirtualGeometry()`, and restores the original descriptors afterward —
// so it can never perturb the other ~2,100 dashboard tests the way a global
// stub in `src/test/setup.ts` would.

const VIEWPORT_HEIGHT = 520;
const VIEWPORT_WIDTH = 800;
const ROW_HEIGHT = 24;

/** Viewport height the harness reports. */
export const VIRTUAL_VIEWPORT_HEIGHT = VIEWPORT_HEIGHT;

function syntheticHeight(
  el: HTMLElement,
  rowHeight: (row: HTMLElement) => number,
): number {
  if (el.hasAttribute("data-log-viewport")) return VIEWPORT_HEIGHT;
  if (el.hasAttribute("data-index")) return rowHeight(el);
  return 0;
}

function syntheticWidth(el: HTMLElement): number {
  if (el.hasAttribute("data-log-viewport") || el.hasAttribute("data-index")) {
    return VIEWPORT_WIDTH;
  }
  return 0;
}

// A borderless, scrollbar-free viewport: its client box is its offset box.
function syntheticClientSize(el: Element, size: number): number {
  return el.hasAttribute("data-log-viewport") ? size : 0;
}

/**
 * Install the synthetic geometry for the current test file. Call once at the top
 * of a `describe` block; it wires its own `beforeEach`/`afterEach`.
 */
export function setupVirtualGeometry({
  rowHeight = () => ROW_HEIGHT,
}: {
  /** A row's height, for tests whose rows reflow (wrapped vs one line). */
  rowHeight?: (row: HTMLElement) => number;
} = {}): void {
  const getters: [object, string, (this: HTMLElement) => number][] = [
    [
      HTMLElement.prototype,
      "offsetHeight",
      function () {
        return syntheticHeight(this, rowHeight);
      },
    ],
    [
      HTMLElement.prototype,
      "offsetWidth",
      function () {
        return syntheticWidth(this);
      },
    ],
    [
      Element.prototype,
      "clientHeight",
      function () {
        return syntheticClientSize(this, VIEWPORT_HEIGHT);
      },
    ],
    [
      Element.prototype,
      "clientWidth",
      function () {
        return syntheticClientSize(this, VIEWPORT_WIDTH);
      },
    ],
  ];
  let originals: (PropertyDescriptor | undefined)[] = [];

  beforeEach(() => {
    originals = getters.map(([proto, prop]) =>
      Object.getOwnPropertyDescriptor(proto, prop),
    );
    for (const [proto, prop, get] of getters) {
      Object.defineProperty(proto, prop, { configurable: true, get });
    }
  });

  afterEach(() => {
    getters.forEach(([proto, prop], i) => restore(proto, prop, originals[i]));
  });
}

function restore(
  proto: object,
  prop: string,
  descriptor: PropertyDescriptor | undefined,
) {
  if (descriptor) {
    Object.defineProperty(proto, prop, descriptor);
  } else {
    delete (proto as Record<string, unknown>)[prop];
  }
}

/**
 * Drive a scroll event on the viewport with an explicit scroll geometry — for
 * the pin/follow tests, which assert the "distance from bottom" math rather than
 * the virtualized window. Sets the three scroll properties on the specific node
 * (not the prototype) and dispatches a native `scroll` event.
 */
export function scrollViewport(
  viewport: HTMLElement,
  { scrollTop, scrollHeight, clientHeight }: ScrollGeometry,
): void {
  defineScrollProp(viewport, "scrollHeight", scrollHeight);
  defineScrollProp(viewport, "clientHeight", clientHeight);
  viewport.scrollTop = scrollTop;
  viewport.dispatchEvent(new Event("scroll"));
}

/**
 * Scroll the viewport to the bottom of `scrollHeight`, the newest line of an
 * ascending log list. A browser opens the list there; jsdom has no layout to
 * scroll it to, and the list leaves its newest line only on a scroll toward
 * the older lines (w3/102), so a test of a reader scrolling away starts here.
 */
export function scrollViewportToBottom(
  viewport: HTMLElement,
  scrollHeight: number,
): void {
  scrollViewport(viewport, {
    scrollTop: scrollHeight - VIEWPORT_HEIGHT,
    scrollHeight,
    clientHeight: VIEWPORT_HEIGHT,
  });
}

interface ScrollGeometry {
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
}

function defineScrollProp(el: HTMLElement, prop: string, value: number): void {
  Object.defineProperty(el, prop, {
    configurable: true,
    value,
  });
}
