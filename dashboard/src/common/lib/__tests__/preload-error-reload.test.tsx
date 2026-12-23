import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Link,
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  lazyRouteComponent,
} from "@tanstack/react-router";
import {
  installPreloadErrorReload,
  isStaleChunkError,
  PRELOAD_RELOAD_KEY,
  reloadOncePerBuild,
} from "@/common/lib/preload-error-reload";

function preloadError(target: EventTarget) {
  const event = new Event("vite:preloadError", { cancelable: true });
  target.dispatchEvent(event);
  return event;
}

describe("reloadOncePerBuild (w4/651)", () => {
  beforeEach(() => sessionStorage.clear());

  it("reloads once per build id, and a new build re-arms it", () => {
    const reload = vi.fn();
    reloadOncePerBuild(sessionStorage, reload, "build-a");
    expect(reload).toHaveBeenCalledTimes(1);
    expect(sessionStorage.getItem(PRELOAD_RELOAD_KEY)).toBe("build-a");

    // The reloaded document is the same build: a second failure stays put.
    reloadOncePerBuild(sessionStorage, reload, "build-a");
    expect(reload).toHaveBeenCalledTimes(1);

    // A document from a newer build may reload once more.
    reloadOncePerBuild(sessionStorage, reload, "build-b");
    expect(reload).toHaveBeenCalledTimes(2);
    expect(sessionStorage.getItem(PRELOAD_RELOAD_KEY)).toBe("build-b");
  });
});

describe("a failed chunk, by when it fails (w39/m4)", () => {
  const at = (pathname: string, resolved?: string) => ({
    state: {
      location: { pathname },
      resolvedLocation: resolved ? { pathname: resolved } : undefined,
    },
  });

  it("reloads while the first page is loading, whatever the mouse does", () => {
    const tab = new EventTarget();
    const reload = vi.fn();
    installPreloadErrorReload(at("/services"), tab as Window, reload);
    tab.dispatchEvent(new Event("mouseover"));
    preloadError(tab);
    expect(reload).toHaveBeenCalledOnce();
  });

  it("reloads a loaded page nobody has touched, whose own panel failed", () => {
    const tab = new EventTarget();
    const reload = vi.fn();
    installPreloadErrorReload(at("/d", "/d"), tab as Window, reload);
    preloadError(tab);
    expect(reload).toHaveBeenCalledOnce();
  });

  it.each(["mouseover", "touchstart", "keydown", "focusin"])(
    "leaves a page alone once a %s shows it is in use",
    (input) => {
      const tab = new EventTarget();
      const reload = vi.fn();
      installPreloadErrorReload(at("/d", "/d"), tab as Window, reload);
      tab.dispatchEvent(new Event(input));
      preloadError(tab);
      expect(reload).not.toHaveBeenCalled();
    },
  );

  it("leaves the event uncancelled, so the importer still sees the error", () => {
    const tab = new EventTarget();
    installPreloadErrorReload(at("/d", "/d"), tab as Window, vi.fn());
    expect(preloadError(tab).defaultPrevented).toBe(false);
  });
});

// The dashboard's router settings and TanStack's own route chunks, with an
// importer that fails as Vite's wrapper does.
describe("a link whose chunk went with an older deploy (w39/m4)", () => {
  let listeners = new AbortController();
  let reloads: string[] = [];
  const importer = vi.fn(async (): Promise<Record<string, () => null>> => {
    preloadError(window);
    throw new TypeError(
      "Failed to fetch dynamically imported module: /_assets/gone.js",
    );
  });

  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
    reloads = [];
    listeners = new AbortController();
    importer.mockClear();
    sessionStorage.clear();
  });
  afterEach(() => {
    listeners.abort();
    vi.restoreAllMocks();
  });

  async function openTab() {
    const root = createRootRoute({ component: Outlet });
    const tab = createRouter({
      routeTree: root.addChildren([
        createRoute({
          getParentRoute: () => root,
          path: "/",
          component: () => (
            <>
              <input aria-label="Name" />
              <Link to={"/gone" as string}>Gone</Link>
            </>
          ),
        }),
        createRoute({
          getParentRoute: () => root,
          path: "/gone",
          component: lazyRouteComponent(importer),
        }),
      ]),
      history: createMemoryHistory({ initialEntries: ["/"] }),
      defaultPreload: "intent",
      defaultPreloadDelay: 0,
      defaultErrorComponent: () => <p>Error page</p>,
    });
    // TanStack's own reload, once per message, is spent.
    sessionStorage.setItem(
      "tanstack_router_reload:Failed to fetch dynamically imported module: /_assets/gone.js",
      "1",
    );
    installPreloadErrorReload(
      tab,
      {
        addEventListener: (
          type: string,
          listener: EventListener,
          options?: AddEventListenerOptions,
        ) =>
          window.addEventListener(type, listener, {
            ...options,
            signal: listeners.signal,
          }),
      } as Window,
      () =>
        reloadOncePerBuild(
          sessionStorage,
          () => reloads.push(tab.state.location.pathname),
          "build-a",
        ),
    );
    await act(async () => {
      render(<RouterProvider router={tab} />);
    });
    return screen.getByRole("link", { name: "Gone" });
  }

  it.each<[string, (link: HTMLElement) => unknown]>([
    ["hover", (link) => userEvent.hover(link)],
    ["keyboard focus", () => userEvent.tab()],
    ["touch", (link) => fireEvent.touchStart(link)],
  ])(
    "a %s keeps the page and its text; the click then reloads once, there",
    async (_, reach) => {
      const link = await openTab();
      const name = screen.getByRole("textbox", { name: "Name" });
      await userEvent.type(name, "half-typed");
      await act(async () => {
        await reach(link);
      });
      await vi.waitFor(() => expect(importer).toHaveBeenCalled());
      expect(reloads).toEqual([]);
      expect(name).toHaveValue("half-typed");
      // Nor is the build's one reload spent on it.
      expect(sessionStorage.getItem(PRELOAD_RELOAD_KEY)).toBeNull();

      await userEvent.click(link);
      expect(await screen.findByText("Error page")).toBeInTheDocument();
      expect(reloads).toEqual(["/gone"]);
    },
  );
});

describe("isStaleChunkError", () => {
  it.each([
    "Failed to fetch dynamically imported module: https://x/_assets/a.js",
    "error loading dynamically imported module: https://x/_assets/a.js",
    "Importing a module script failed.",
    "Unable to preload CSS for /_assets/a.css",
  ])("knows %s", (message) => {
    expect(isStaleChunkError(new TypeError(message))).toBe(true);
  });

  it.each([new TypeError("Failed to fetch"), "boom", null, { message: 42 }])(
    "does not take %s for one",
    (error) => {
      expect(isStaleChunkError(error)).toBe(false);
    },
  );
});
