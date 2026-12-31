import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createBrowserHistory,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouterHistory,
} from "@tanstack/react-router";

import { installPageScrollReset, pageHasPlace } from "../scroll-reset";

// A resource layout's page scroller stays mounted across its pages, as
// ServiceDetailLayout's does across a service's Events feed and a deploy.
function renderPages(
  history: RouterHistory = createMemoryHistory({
    initialEntries: ["/events"],
  }),
) {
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
    component: () => (
      <>
        <p>Events</p>
        <section id="latest" />
      </>
    ),
  });
  const deploy = createRoute({
    getParentRoute: () => root,
    path: "/deploys/$deployId",
    // A reader still scrolling the last page while this one loads.
    loader: () => {
      window.bexReaderScrolled = true;
    },
    component: () => <p>Deploy</p>,
  });
  const router = createRouter({
    routeTree: root.addChildren([events, deploy]),
    history,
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
    delete window.bexReaderScrolled;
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

  // The section a URL's hash names places a page the reader goes to, once
  // (w3-routine/350).
  describe("with a section in the URL", () => {
    const toSection = vi.fn();
    let router: ReturnType<typeof renderPages>;

    async function openAt(href: string) {
      window.history.replaceState(null, "", href);
      router = renderPages(createBrowserHistory());
      const scroller = await screen.findByTestId("scroller");
      await screen.findByText("Events");
      return scroller;
    }

    beforeEach(() => {
      toSection.mockReset();
      vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(
        toSection,
      );
    });

    afterEach(() => {
      router.history.destroy();
      window.history.replaceState(null, "", "/");
    });

    it("scrolls to it as the page opens, and not once the reader has scrolled", async () => {
      await openAt("/events#latest");
      expect(toSection).toHaveBeenCalled();
      cleanup();
      router.history.destroy();
      toSection.mockReset();

      window.bexReaderScrolled = true;
      await openAt("/events#latest");
      expect(toSection).not.toHaveBeenCalled();
    });

    it("leaves the page where a section link that replaces the address puts it", async () => {
      vi.stubGlobal("ResizeObserver", GrowingContent);
      const scroller = await openAt("/events");
      scrollTo(scroller, 500);

      await settle(router, () => {
        window.history.replaceState(window.history.state, "", "#latest");
        scrollTo(scroller, 2936);
      });
      act(() => GrowingContent.grow());
      expect(router.state.location.hash).toBe("latest");
      expect(scroller.scrollTop).toBe(2936);
      expect(toSection).not.toHaveBeenCalled();
    });

    it("leaves the page where it is when it loads again in place", async () => {
      const scroller = await openAt("/events#latest");
      scrollTo(scroller, 120);
      toSection.mockReset();

      await settle(router, () => router.invalidate());
      expect(scroller.scrollTop).toBe(120);
      expect(toSection).not.toHaveBeenCalled();
    });

    it("scrolls to it again when its link is pressed again", async () => {
      await openAt("/events#latest");
      toSection.mockReset();
      window.bexReaderScrolled = true;

      await settle(router, () => router.navigate({ href: "/events#latest" }));
      expect(toSection).toHaveBeenCalledTimes(1);
      expect(pageHasPlace()).toBe(false);
    });

    it("leaves a page Back returned to where the reader left it, at the top too", async () => {
      vi.stubGlobal("ResizeObserver", GrowingContent);
      const scroller = await openAt("/events#latest");
      scrollTo(scroller, 0);

      await settle(router, () => router.navigate({ href: "/deploys/dep-1" }));
      // The scroll while it loaded was the last page's.
      expect(pageHasPlace()).toBe(false);

      await settle(router, () => router.history.back());
      expect(pageHasPlace()).toBe(true);
      scroller.scrollTop = 900;
      act(() => GrowingContent.grow());
      expect(scroller.scrollTop).toBe(0);

      await settle(router, () => router.navigate({ href: "/deploys/dep-2" }));
      expect(pageHasPlace()).toBe(false);
    });
  });
});
