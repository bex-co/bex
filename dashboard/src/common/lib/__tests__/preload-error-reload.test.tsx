import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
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
  RELOAD_WAITS,
  reloadWithinBound,
  resetReloadForTests,
} from "@/common/lib/preload-error-reload";
import ErrorPage from "@/common/root-route/error-page";

const reload = vi.fn();
const GONE = "Failed to fetch dynamically imported module: /_assets/gone.js";

beforeEach(() => {
  sessionStorage.clear();
  resetReloadForTests();
  reload.mockReset();
  vi.stubGlobal("location", { ...window.location, reload });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function preloadError(target: EventTarget) {
  const event = new Event("vite:preloadError", { cancelable: true });
  target.dispatchEvent(event);
  return event;
}

/** window, whose listeners go when `signal` aborts. */
function windowUntil(signal: AbortSignal) {
  return {
    addEventListener: (
      type: string,
      listener: EventListener,
      options?: AddEventListenerOptions,
    ) => window.addEventListener(type, listener, { ...options, signal }),
  } as Window;
}

describe("reloadWithinBound (w4/651)", () => {
  beforeEach(() => vi.useFakeTimers());

  /** How long after a missed chunk a new document of `build` reloads; undefined
   * when it never does. */
  function reloadsAfter(build: string, stillWanted = () => true) {
    vi.stubEnv("VITE_BEX_BUILD_ID", build);
    resetReloadForTests();
    reload.mockReset();
    const missed = Date.now();
    let at: number | undefined;
    reload.mockImplementation(() => (at = Date.now() - missed));
    reloadWithinBound(stillWanted);
    vi.runAllTimers();
    expect(reload.mock.calls.length).toBeLessThan(2);
    return at;
  }

  it("reloads once for each wait, never again, and a newer build starts afresh", () => {
    for (const build of ["build-a", "build-b"]) {
      expect(RELOAD_WAITS.map(() => reloadsAfter(build))).toEqual(RELOAD_WAITS);
      expect(reloadsAfter(build)).toBeUndefined();
    }
  });

  it("stops when two builds answer in turn", () => {
    const reloads = Array.from({ length: 50 }, (_, i) =>
      reloadsAfter(i % 2 ? "build-a" : "build-b"),
    ).filter((at) => at !== undefined);
    expect(reloads).toHaveLength(2 * RELOAD_WAITS.length);
  });

  it("reloads a document once, however many of its chunks are missing", () => {
    reloadsAfter("build-a");
    resetReloadForTests();
    reload.mockReset();
    reloadWithinBound(() => true);
    vi.advanceTimersByTime(500);
    reloadWithinBound(() => true);
    vi.advanceTimersByTime(500);
    expect(reload).toHaveBeenCalledOnce();
    // The next document is on its way.
    reloadWithinBound(() => true);
    vi.runAllTimers();
    expect(reload).toHaveBeenCalledOnce();
    expect(reloadsAfter("build-a")).toBe(RELOAD_WAITS[2]);
  });

  it("drops a reload that nobody wants once its wait is over, and keeps it for later", () => {
    reloadsAfter("build-a");
    expect(reloadsAfter("build-a", () => false)).toBeUndefined();
    // In the same document, and with the same wait: none was used.
    reloadWithinBound(() => true);
    vi.advanceTimersByTime(RELOAD_WAITS[1] - 1);
    expect(reload).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(reload).toHaveBeenCalledOnce();
  });

  it.each(["getItem", "setItem"] as const)(
    "never reloads where %s is refused, as nothing would count it",
    (refused) => {
      vi.spyOn(Storage.prototype, refused).mockImplementation(() => {
        throw new DOMException("denied", "SecurityError");
      });
      reloadWithinBound(() => true);
      vi.runAllTimers();
      expect(reload).not.toHaveBeenCalled();
    },
  );
});

describe("a failed chunk, by when it fails (w39/m4)", () => {
  /** A tab at `pathname`, of a build that has reloaded it `used` times. */
  function tabAt(pathname: string, resolved?: string, used = 0) {
    sessionStorage.setItem("bex:preload-error-reload:dev", String(used));
    const tab = new EventTarget();
    const state = {
      location: { pathname },
      resolvedLocation: resolved ? { pathname: resolved } : undefined,
    };
    installPreloadErrorReload({ state }, tab as Window);
    return { tab, state };
  }

  it("reloads while the first page is loading, whatever the mouse does", () => {
    const { tab } = tabAt("/services");
    tab.dispatchEvent(new Event("mouseover"));
    preloadError(tab);
    expect(reload).toHaveBeenCalledOnce();
  });

  it("reloads a loaded page nobody has touched, whose own panel failed", () => {
    const { tab } = tabAt("/d", "/d");
    preloadError(tab);
    expect(reload).toHaveBeenCalledOnce();
  });

  it.each(["mouseover", "touchstart", "keydown", "focusin"])(
    "leaves a page alone once a %s shows it is in use",
    (input) => {
      const { tab } = tabAt("/d", "/d");
      tab.dispatchEvent(new Event(input));
      preloadError(tab);
      expect(reload).not.toHaveBeenCalled();
    },
  );

  it("reloads after a wait only a page that is still loading then", () => {
    vi.useFakeTimers();
    const { tab, state } = tabAt("/services", undefined, 1);
    preloadError(tab);
    vi.advanceTimersByTime(999);
    expect(reload).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(reload).toHaveBeenCalledOnce();

    reload.mockReset();
    resetReloadForTests();
    preloadError(tab);
    state.resolvedLocation = state.location;
    vi.runAllTimers();
    expect(reload).not.toHaveBeenCalled();
  });

  it("leaves the event uncancelled, so the importer still sees the error", () => {
    const { tab } = tabAt("/d", "/d");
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
    throw new TypeError(GONE);
  });

  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
    reloads = [];
    listeners = new AbortController();
    importer.mockClear();
  });
  afterEach(() => listeners.abort());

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
    sessionStorage.setItem(`tanstack_router_reload:${GONE}`, "1");
    reload.mockImplementation(() => reloads.push(tab.state.location.pathname));
    installPreloadErrorReload(tab, windowUntil(listeners.signal));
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
      // Nor is one of the build's reloads spent on it.
      expect(sessionStorage.getItem("bex:preload-error-reload:dev")).toBeNull();

      await userEvent.click(link);
      expect(await screen.findByText("Error page")).toBeInTheDocument();
      expect(reloads).toEqual(["/gone"]);
    },
  );
});

// The same router, guard and error page, in one document after another.
describe("a page whose chunk is missed while a rollout's two pods answer", () => {
  let listeners = new AbortController();
  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });
  afterEach(() => listeners.abort());

  const pass = (ms: number) =>
    act(async () => {
      await vi.advanceTimersByTimeAsync(ms);
    });

  /** Opens /page as a new document; `found`: the pod asked has its chunk. */
  async function openDocument(found: boolean) {
    listeners.abort();
    cleanup();
    listeners = new AbortController();
    resetReloadForTests();
    reload.mockReset();
    const root = createRootRoute({
      component: () => (
        <>
          <input aria-label="Search" />
          <Link to={"/other" as string}>Other</Link>
          <Outlet />
        </>
      ),
    });
    const router = createRouter({
      routeTree: root.addChildren([
        createRoute({
          getParentRoute: () => root,
          path: "/page",
          component: lazyRouteComponent(async () => {
            if (found) return { default: () => <p>The page</p> };
            preloadError(window);
            throw new TypeError(GONE);
          }),
        }),
        createRoute({
          getParentRoute: () => root,
          path: "/other",
          component: () => <p>Another page</p>,
        }),
      ]),
      history: createMemoryHistory({ initialEntries: ["/page"] }),
      defaultErrorComponent: ErrorPage,
      defaultPendingMinMs: 0,
    });
    installPreloadErrorReload(router, windowUntil(listeners.signal));
    render(<RouterProvider router={router} />);
    await pass(0);
  }

  const errorPage = () => screen.queryByTestId("error-page");

  it("opens once the third document finds the chunk that two missed", async () => {
    await openDocument(false);
    expect(reload).toHaveBeenCalled();

    await openDocument(false);
    expect(screen.getByRole("status", { name: "Loading…" })).toBeVisible();
    expect(errorPage()).toBeNull();
    await pass(RELOAD_WAITS[1] - 1);
    expect(reload).not.toHaveBeenCalled();
    await pass(1);
    expect(reload).toHaveBeenCalledOnce();
    expect(errorPage()).toBeNull();

    await openDocument(true);
    expect(screen.getByText("The page")).toBeVisible();
    await pass(60_000);
    expect(reload).not.toHaveBeenCalled();
  });

  it("stops at the error page after the last try for a chunk that is gone for good", async () => {
    for (const wait of RELOAD_WAITS) {
      await openDocument(false);
      await pass(wait);
      expect(reload).toHaveBeenCalled();
      expect(errorPage()).toBeNull();
    }
    for (let visit = 0; visit < 3; visit++) {
      await openDocument(false);
      expect(errorPage()).toBeVisible();
      await pass(60_000);
      expect(reload).not.toHaveBeenCalled();
    }
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it("does not reload under someone who types beside the lost page", async () => {
    await openDocument(false);
    await openDocument(false);
    screen.getByRole("textbox", { name: "Search" }).focus();
    await pass(RELOAD_WAITS[1]);
    expect(reload).not.toHaveBeenCalled();
    // A reload that does not come leaves no page loading for ever.
    await pass(10_000);
    expect(errorPage()).toBeVisible();
    expect(reload).not.toHaveBeenCalled();
  });

  it("does not reload the page someone went on to", async () => {
    await openDocument(false);
    await openDocument(false);
    fireEvent.click(screen.getByRole("link", { name: "Other" }));
    await pass(0);
    expect(screen.getByText("Another page")).toBeVisible();
    await pass(60_000);
    expect(reload).not.toHaveBeenCalled();
  });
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
