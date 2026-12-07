import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";

import { installPageScrollReset } from "../scroll-reset";

// A resource layout's page scroller stays mounted across its pages, as
// ServiceDetailLayout's does across a service's Events feed and a deploy.
function renderPages() {
  const root = createRootRoute({
    component: () => (
      <div data-page-scroll="" data-testid="scroller">
        <Outlet />
      </div>
    ),
  });
  const events = createRoute({
    getParentRoute: () => root,
    path: "/events",
    validateSearch: (search: Record<string, unknown>) => ({
      type: typeof search.type === "string" ? search.type : undefined,
    }),
    component: () => <p>Events</p>,
  });
  const deploy = createRoute({
    getParentRoute: () => root,
    path: "/deploys/$deployId",
    component: () => <p>Deploy</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([events, deploy]),
    history: createMemoryHistory({ initialEntries: ["/events"] }),
    scrollRestoration: true,
  });
  installPageScrollReset(router);
  render(<RouterProvider router={router} />);
  return router;
}

// jsdom neither lays out nor scrolls: an element keeps the offset it is
// given, and a scroll event says it moved, as a browser's would.
function scrollTo(scroller: HTMLElement, top: number) {
  scroller.scrollTop = top;
  fireEvent.scroll(scroller);
}

// Starts a navigation and waits for the router to render it. The test
// router's routes are not the app's registered ones, so it is driven by href.
async function settle(
  router: ReturnType<typeof renderPages>,
  navigate: () => unknown,
) {
  await act(async () => {
    const rendered = new Promise<void>((resolve) => {
      const stop = router.subscribe("onRendered", () => {
        stop();
        resolve();
      });
    });
    navigate();
    await rendered;
  });
}

// A scroller whose content is `max` px taller than it: an offset past that
// clamps, as a browser's does while a page's cards are still drawing.
function clampScroll(scroller: HTMLElement) {
  const content = { max: Infinity };
  let top = 0;
  Object.defineProperty(scroller, "scrollTop", {
    configurable: true,
    get: () => top,
    set: (next: number) => {
      top = Math.max(0, Math.min(next, content.max));
    },
  });
  return content;
}

// Stands in for the browser's ResizeObserver: `grow()` reports that the
// observed content changed size.
class GrowingContent {
  static live = new Set<GrowingContent>();
  constructor(private readonly callback: () => void) {}
  observe() {
    GrowingContent.live.add(this);
  }
  unobserve() {}
  disconnect() {
    GrowingContent.live.delete(this);
  }
  static grow() {
    for (const observer of [...GrowingContent.live]) observer.callback();
  }
}

describe("installPageScrollReset", () => {
  const elementScrollTo = Element.prototype.scrollTo;

  beforeEach(() => {
    Element.prototype.scrollTo = function (
      this: Element,
      options?: ScrollToOptions | number,
    ) {
      if (typeof options === "object") this.scrollTop = options.top ?? 0;
    } as typeof Element.prototype.scrollTo;
    vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  });

  afterEach(() => {
    Element.prototype.scrollTo = elementScrollTo;
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("opens a new page at the top of the page scroller, and Back restores the last one's place", async () => {
    const router = renderPages();
    const scroller = await screen.findByTestId("scroller");
    await screen.findByText("Events");
    scrollTo(scroller, 589);

    await settle(router, () => router.navigate({ href: "/deploys/dep-1" }));
    expect(screen.getByText("Deploy")).toBeInTheDocument();
    expect(scroller.scrollTop).toBe(0);

    scrollTo(scroller, 120);
    await settle(router, () => router.history.back());
    expect(screen.getByText("Events")).toBeInTheDocument();
    expect(scroller.scrollTop).toBe(589);

    await settle(router, () => router.history.forward());
    expect(screen.getByText("Deploy")).toBeInTheDocument();
    expect(scroller.scrollTop).toBe(120);
  });

  it("keeps restoring Back's offset while the page's content draws, until the reader scrolls", async () => {
    vi.stubGlobal("ResizeObserver", GrowingContent);
    const router = renderPages();
    const scroller = await screen.findByTestId("scroller");
    await screen.findByText("Events");
    const content = clampScroll(scroller);
    const openDeploy = () =>
      settle(router, () => router.navigate({ href: "/deploys/dep-1" }));
    const back = () => settle(router, () => router.history.back());

    scrollTo(scroller, 589);
    await openDeploy();
    expect(scroller.scrollTop).toBe(0);
    // Back renders the Events route before its feed has drawn.
    content.max = 100;
    await back();
    expect(scroller.scrollTop).toBe(100);
    content.max = 2000;
    act(() => GrowingContent.grow());
    expect(scroller.scrollTop).toBe(589);
    // A card that draws above the offset later moves it (scroll anchoring).
    scroller.scrollTop = 900;
    act(() => GrowingContent.grow());
    expect(scroller.scrollTop).toBe(589);

    await openDeploy();
    expect(GrowingContent.live.size).toBe(0);
    content.max = 100;
    await back();
    expect(scroller.scrollTop).toBe(100);
    fireEvent.wheel(window);
    content.max = 2000;
    act(() => GrowingContent.grow());
    expect(scroller.scrollTop).toBe(100);
  });

  it("keeps the page's place when only the search changes", async () => {
    const router = renderPages();
    const scroller = await screen.findByTestId("scroller");
    await screen.findByText("Events");
    scrollTo(scroller, 589);

    await settle(router, () =>
      router.navigate({ href: "/events?type=deploy" }),
    );
    expect(router.state.location.search).toEqual({ type: "deploy" });
    expect(scroller.scrollTop).toBe(589);
  });

  it("leaves the scroller alone for a navigation that passes resetScroll: false", async () => {
    const router = renderPages();
    const scroller = await screen.findByTestId("scroller");
    await screen.findByText("Events");
    scrollTo(scroller, 589);

    await settle(router, () =>
      router.navigate({ href: "/deploys/dep-1", resetScroll: false }),
    );
    expect(screen.getByText("Deploy")).toBeInTheDocument();
    expect(scroller.scrollTop).toBe(589);
  });
});
