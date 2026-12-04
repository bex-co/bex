import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { routeTree } from "@/routeTree.gen";
import { Route as PservAlias } from "../pserv.$";
import { Route as WebAlias } from "../web.$";
import { Route as WorkerAlias } from "../worker.$";
import { Route as InstanceRoute } from "../services.$serviceId.shell.$instance";
import { Route as ShellRoute } from "../services.$serviceId.shell";

// w1/m691: Render's two Shell URLs, `/shell` and `/shell/:instanceId`, over
// the real Shell routes and aliases. The page is a stub that says which
// instance it was given and counts its mounts.

vi.mock("@/features/services/components/non-static-route", () => ({
  NonStaticRoute: ({ children }: { children: ReactNode }) => children,
}));

const page = vi.hoisted(() => ({ mounts: 0 }));
vi.mock("@/features/services/components/service-shell-page", async () => {
  const { useEffect } = await import("react");
  return {
    ServiceShellPage: ({
      serviceId,
      instance,
      onInstanceChange,
      maximized,
      onMaximizedChange,
    }: {
      serviceId: string;
      instance: string | undefined;
      onInstanceChange: (instance: string | undefined) => void;
      maximized: boolean;
      onMaximizedChange: (maximized: boolean) => void;
    }) => {
      useEffect(() => {
        page.mounts++;
      }, []);
      return (
        <>
          <p>
            {serviceId} on {instance ?? "its own pick"}
          </p>
          <output>{maximized ? "maximized" : "in the page"}</output>
          <button onClick={() => onInstanceChange("other")}>several</button>
          <button onClick={() => onInstanceChange(undefined)}>one</button>
          <button onClick={() => onMaximizedChange(!maximized)}>toggle</button>
        </>
      );
    },
  };
});

async function open(
  href: string,
  {
    pending = false,
    sessionRead,
  }: { pending?: boolean; sessionRead?: () => Promise<void> } = {},
) {
  // `sessionRead` stands in for the root's `beforeLoad`, which reads the
  // session on every navigation.
  const root = createRootRoute({ component: Outlet, beforeLoad: sessionRead });
  const alias = (path: string, from: unknown) =>
    createRoute({
      getParentRoute: () => root,
      path,
      beforeLoad: (from as AnyRoute).options.beforeLoad as never,
    }) as unknown as AnyRoute;
  const service = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId",
    component: Outlet,
  }) as unknown as AnyRoute;
  const { validateSearch, beforeLoad, component, pendingComponent } =
    ShellRoute.options as unknown as AnyRoute["options"];
  const shell = createRoute({
    getParentRoute: () => service,
    path: "shell",
    validateSearch: validateSearch as never,
    beforeLoad: beforeLoad as never,
    // The route's loading frame, drawn as its page to look at it.
    component: (pending ? pendingComponent : component) as never,
  }) as unknown as AnyRoute;
  const instance = createRoute({
    getParentRoute: () => shell,
    path: "$instance",
    component: InstanceRoute.options.component,
  }) as unknown as AnyRoute;
  const router = createRouter({
    routeTree: root.addChildren([
      alias("/web/$", WebAlias),
      alias("/worker/$", WorkerAlias),
      alias("/pserv/$", PservAlias),
      service.addChildren([shell.addChildren([instance])]),
    ]),
    history: createMemoryHistory({
      initialEntries: ["/before", href],
      initialIndex: 1,
    }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  page.mounts = 0;
});

describe("a service's Shell URLs", () => {
  it("is a page of its own, over the service's sub-path landing", () => {
    const router = createRouter({
      routeTree,
      history: createMemoryHistory({ initialEntries: ["/"] }),
      context: { client: {} as never },
    });
    const leaf = (path: string) => router.matchRoutes(path).at(-1)?.routeId;
    expect(leaf("/services/srv-a/shell/lqtnn")).toBe(
      "/services/$serviceId/shell/$instance",
    );
    expect(leaf("/services/srv-a/shell")).toBe("/services/$serviceId/shell");
    expect(leaf("/services/srv-a/shell/a/b")).toBe("/services/$serviceId/$");
  });

  it.each([
    ["/services/srv-a/shell", "srv-a on its own pick"],
    ["/services/srv-a/shell/lqtnn", "srv-a on lqtnn"],
    ["/services/srv-a/shell/srv-a-lqtnn", "srv-a on srv-a-lqtnn"],
    ["/web/srv-a/shell/lqtnn", "srv-a on lqtnn"],
    ["/worker/srv-a/shell/lqtnn", "srv-a on lqtnn"],
    ["/pserv/srv-a/shell/lqtnn", "srv-a on lqtnn"],
  ])("opens %s: %s", async (href, text) => {
    const router = await open(href);
    expect(await screen.findByText(text)).toBeVisible();
    expect(router.state.location.pathname).toMatch(/^\/services\/srv-a\/shell/);
  });

  // Links from before w1/m691, w3/m528's `?instance=<instance id>`.
  it.each([
    ["?instance=srv-a-lqtnn", "/services/srv-a/shell/lqtnn", {}],
    ["?instance=lqtnn", "/services/srv-a/shell/lqtnn", {}],
    // Another service's id stays whole, so it names none of srv-a's.
    ["?instance=srv-b-lqtnn", "/services/srv-a/shell/srv-b-lqtnn", {}],
    // The path already names one.
    ["/other?instance=srv-a-lqtnn", "/services/srv-a/shell/other", {}],
    ["?instance=srv-a-lqtnn&x=1#end", "/services/srv-a/shell/lqtnn", { x: 1 }],
    // Render's maximized terminal stays maximized (w1/m763).
    [
      "?instance=lqtnn&mode=maximize",
      "/services/srv-a/shell/lqtnn",
      { mode: "maximize" },
    ],
  ])("moves %s into the path", async (rest, pathname, search) => {
    const router = await open(`/services/srv-a/shell${rest}`);
    expect(router.state.location.pathname).toBe(pathname);
    expect(router.state.location.search).toEqual(search);
    expect(router.state.location.hash).toBe(rest.includes("#") ? "end" : "");
    // Replaced, so Back leaves the Shell.
    router.history.back();
    await waitFor(() =>
      expect(router.history.location.pathname).toBe("/before"),
    );
  });

  // A remount would end the open session.
  it("follows the instance with its page still mounted, adding no history", async () => {
    const router = await open("/services/srv-a/shell?x=1#end");
    const { length } = router.history;
    for (const [button, text, pathname] of [
      ["several", "srv-a on other", "/services/srv-a/shell/other"],
      ["one", "srv-a on its own pick", "/services/srv-a/shell"],
    ] as const) {
      await userEvent.click(
        await screen.findByRole("button", { name: button }),
      );
      expect(await screen.findByText(text)).toBeVisible();
      expect(router.state.location.pathname).toBe(pathname);
      expect(router.state.location.search).toEqual({ x: 1 });
      expect(router.state.location.hash).toBe("end");
    }
    expect(page.mounts).toBe(1);
    expect(router.history.length).toBe(length);
  });

  // w1/m763: Render's Maximize keeps `?mode=maximize`, set and removed with
  // a replace, so the page and its session stay.
  it.each([
    ["/services/srv-a/shell?x=1#end", "/services/srv-a/shell"],
    ["/services/srv-a/shell/lqtnn?x=1#end", "/services/srv-a/shell/lqtnn"],
  ])(
    "maximizes %s in the URL with a replace, and minimizes it",
    async (href, pathname) => {
      const router = await open(href);
      const { length } = router.history;
      expect(await screen.findByText("in the page")).toBeVisible();
      await userEvent.click(screen.getByRole("button", { name: "toggle" }));
      expect(await screen.findByText("maximized")).toBeVisible();
      expect(router.state.location.pathname).toBe(pathname);
      expect(router.state.location.search).toEqual({ x: 1, mode: "maximize" });
      expect(router.state.location.hash).toBe("end");
      await userEvent.click(screen.getByRole("button", { name: "toggle" }));
      expect(await screen.findByText("in the page")).toBeVisible();
      expect(router.state.location.search).toEqual({ x: 1 });
      expect(router.state.location.hash).toBe("end");
      expect(page.mounts).toBe(1);
      expect(router.history.length).toBe(length);
    },
  );

  // The root's `beforeLoad` reads the Kratos session on every navigation,
  // a round trip whenever its one-minute memo has lapsed, and the route's
  // match waits for it: on production the box moved 250 to 640 ms after the
  // click and the URL (w1/m763 t005). Render's toggle is a state change.
  it("maximizes and minimizes at once, while the navigation's checks still wait", async () => {
    const session = { read: Promise.resolve() };
    const router = await open("/services/srv-a/shell?x=1#end", {
      sessionRead: () => session.read,
    });
    const { length } = router.history;
    expect(await screen.findByText("in the page")).toBeVisible();
    let answer = () => {};
    session.read = new Promise<void>((resolve) => (answer = resolve));

    await userEvent.click(screen.getByRole("button", { name: "toggle" }));
    expect(screen.getByText("maximized")).toBeVisible();
    expect(router.history.location.search).toBe("?x=1&mode=maximize");
    expect(router.state.status).toBe("pending");

    await userEvent.click(screen.getByRole("button", { name: "toggle" }));
    expect(screen.getByText("in the page")).toBeVisible();
    expect(router.history.location.search).toBe("?x=1");

    answer();
    await waitFor(() => expect(router.state.status).toBe("idle"));
    expect(screen.getByText("in the page")).toBeVisible();
    expect(router.state.location.search).toEqual({ x: 1 });
    expect(router.state.location.hash).toBe("end");
    expect(page.mounts).toBe(1);
    expect(router.history.length).toBe(length);
  });

  it.each([
    ["?mode=maximize", "maximized"],
    ["?mode=full", "in the page"],
  ])("opens %s %s", async (search, text) => {
    await open(`/services/srv-a/shell/lqtnn${search}`);
    expect(await screen.findByText(text)).toBeVisible();
  });

  it.each([
    ["?mode=maximize", 1],
    ["", 0],
  ])(
    "draws the route's frame on %s with the maximized overlay %i times",
    async (search, overlays) => {
      await open(`/services/srv-a/shell${search}`, { pending: true });
      await waitFor(() =>
        expect(
          document.querySelector('[data-route-skeleton="service-shell"]'),
        ).not.toBeNull(),
      );
      expect(document.querySelectorAll("[data-shell-overlay]")).toHaveLength(
        overlays,
      );
    },
  );

  it("keeps the terminal maximized when the instance changes", async () => {
    const router = await open("/services/srv-a/shell?mode=maximize");
    for (const [button, pathname] of [
      ["several", "/services/srv-a/shell/other"],
      ["one", "/services/srv-a/shell"],
    ] as const) {
      await userEvent.click(
        await screen.findByRole("button", { name: button }),
      );
      await waitFor(() =>
        expect(router.state.location.pathname).toBe(pathname),
      );
      expect(router.state.location.search).toEqual({ mode: "maximize" });
      expect(screen.getByText("maximized")).toBeVisible();
    }
  });
});
