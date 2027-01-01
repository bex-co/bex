import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  RELOAD_WAITS,
  resetReloadForTests,
} from "@/common/lib/preload-error-reload";
import ErrorPage from "../error-page";
import NotFoundPage from "../not-found-page";

describe("route error retry", () => {
  it("retries a failed beforeLoad and preserves the cold destination", async () => {
    const beforeLoad = vi
      .fn()
      .mockRejectedValueOnce(new Error("Memberships unavailable"))
      .mockResolvedValue({});
    const root = createRootRoute({ component: Outlet });
    const destination = createRoute({
      getParentRoute: () => root,
      path: "/agents",
      beforeLoad,
      component: () => <div>Recovered destination</div>,
    });
    const href = "/agents?archived=all#history";
    const router = createRouter({
      routeTree: root.addChildren([destination]),
      history: createMemoryHistory({ initialEntries: [href] }),
      defaultErrorComponent: ErrorPage,
      defaultPendingMinMs: 0,
    });
    // React and the router report the intentional boundary failure.
    const report = vi.spyOn(console, "error").mockImplementation(() => {});
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      render(<RouterProvider router={router} />);
      expect(await screen.findByText("Memberships unavailable")).toBeVisible();
      expect(beforeLoad).toHaveBeenCalledOnce();

      fireEvent.click(screen.getByRole("button", { name: "Try again" }));

      await waitFor(() => expect(beforeLoad).toHaveBeenCalledTimes(2));
      expect(await screen.findByText("Recovered destination")).toBeVisible();
      expect(router.state.location.href).toBe(href);
    } finally {
      report.mockRestore();
      warn.mockRestore();
    }
  });
});

const href = "/project/prj-1?env=evm-1&q=api#environments";

/** Renders href through a route whose beforeLoad always throws thrown. */
function renderFailing(thrown: unknown, asRootError = false) {
  const beforeLoad = vi.fn().mockRejectedValue(thrown);
  const root = createRootRoute({
    component: Outlet,
    ...(asRootError ? { errorComponent: ErrorPage } : {}),
  });
  const destination = createRoute({
    getParentRoute: () => root,
    path: "/project/$projectId",
    beforeLoad,
    component: () => <div>Project</div>,
  });
  const router = createRouter({
    routeTree: root.addChildren([destination]),
    history: createMemoryHistory({ initialEntries: [href] }),
    ...(asRootError ? {} : { defaultErrorComponent: ErrorPage }),
    defaultPendingMinMs: 0,
  });
  render(<RouterProvider router={router} />);
  return { beforeLoad, router };
}

// w4/269: after a deploy, an open tab's lazy route chunk URL answers with HTML.
// Try again re-ran the route inside the same document, re-importing the same
// dead URL forever; only a fresh document at the same href recovers.
describe("route error retry after a bundle update", () => {
  const reload = vi.fn();
  beforeEach(() => {
    resetReloadForTests();
    // This build has had its unasked reloads, unless a test says otherwise.
    sessionStorage.setItem(
      "bex:preload-error-reload:dev",
      String(RELOAD_WAITS.length),
    );
    // React and the router report the intentional boundary failure.
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.stubGlobal("location", { ...window.location, reload });
  });
  afterEach(() => {
    sessionStorage.clear();
    reload.mockReset();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it.each([
    "Failed to fetch dynamically imported module: https://dashboard.bex.co/_assets/project-sidebar-D2ai0shz.js",
    "error loading dynamically imported module: https://dashboard.bex.co/_assets/project-sidebar-D2ai0shz.js",
    "Importing a module script failed.",
  ])("reloads the document once for %s", async (message) => {
    const { beforeLoad, router } = renderFailing(new TypeError(message));
    expect(await screen.findByText(message)).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Try again" }));

    expect(reload).toHaveBeenCalledOnce();
    expect(beforeLoad).toHaveBeenCalledOnce();
    expect(router.state.location.href).toBe(href);
  });

  // The page is already gone, so nothing typed on it is lost (w39/m4). What
  // comes after the first reload is in preload-error-reload.test.tsx.
  it("reloads by itself, and shows no error meanwhile", async () => {
    sessionStorage.clear();
    renderFailing(
      new TypeError(
        "Failed to fetch dynamically imported module: /_assets/x.js",
      ),
    );
    await waitFor(() => expect(reload).toHaveBeenCalledOnce());
    expect(screen.getByRole("status", { name: "Loading…" })).toBeVisible();
    expect(screen.queryByTestId("error-page")).toBeNull();
  });

  it("does the same from the root route's error registration", async () => {
    const message =
      "Failed to fetch dynamically imported module: /_assets/x.js";
    renderFailing(new TypeError(message), true);
    expect(await screen.findByText(message)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it.each([
    new TypeError("Failed to fetch"),
    new TypeError("Cannot read properties of undefined"),
    new Error("Invalid search params"),
  ])("keeps the in-place retry for $message", async (error) => {
    const { beforeLoad, router } = renderFailing(error);
    expect(await screen.findByText(error.message)).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Try again" }));

    await waitFor(() => expect(beforeLoad).toHaveBeenCalledTimes(2));
    expect(reload).not.toHaveBeenCalled();
    expect(router.state.location.href).toBe(href);
  });
});

// A route may throw anything. The page shows a thrown object's own message
// and falls back to the generic one, rather than rendering nothing.
describe("route error message", () => {
  beforeEach(() => {
    // React and the router report the intentional boundary failure.
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each([
    [
      "an Error's message",
      new Error("Memberships unavailable"),
      "Memberships unavailable",
    ],
    [
      "a plain object's message",
      { message: "Quota exceeded" },
      "Quota exceeded",
    ],
    [
      "the generic message for a thrown string",
      "boom",
      "Something went wrong.",
    ],
    [
      "the generic message for an object without one",
      { status: 503 },
      "Something went wrong.",
    ],
    [
      "the generic message for a non-string message",
      { message: 42 },
      "Something went wrong.",
    ],
  ])("shows %s", async (_, thrown, shown) => {
    renderFailing(thrown);
    expect(await screen.findByText(shown)).toBeVisible();
    expect(screen.getByRole("button", { name: "Try again" })).toBeVisible();
  });
});

describe("the ways out of a lost page", () => {
  it.each([
    ["error", "/lost"],
    ["not-found", "/nowhere"],
  ])(
    "spaces the %s page's icons by the button's own gap alone",
    async (_, path) => {
      const root = createRootRoute({ component: Outlet });
      const lost = createRoute({
        getParentRoute: () => root,
        path: "/lost",
        beforeLoad: () => {
          throw new Error("Memberships unavailable");
        },
      });
      const router = createRouter({
        routeTree: root.addChildren([lost]),
        history: createMemoryHistory({ initialEntries: [path] }),
        defaultErrorComponent: ErrorPage,
        defaultNotFoundComponent: NotFoundPage,
        defaultPendingMinMs: 0,
      });
      // React and the router report the intentional boundary failure.
      vi.spyOn(console, "error").mockImplementation(() => {});
      vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        render(<RouterProvider router={router} />);
        const home = await screen.findByRole("link", { name: "Go home" });
        const back = screen.getByRole("button", { name: "Go back" });
        for (const way of [home, back]) {
          expect(way).toHaveClass("gap-2");
          expect(way.querySelector("svg")?.getAttribute("class")).not.toMatch(
            /\bm[lrx]-/,
          );
        }
      } finally {
        vi.restoreAllMocks();
      }
    },
  );
});
