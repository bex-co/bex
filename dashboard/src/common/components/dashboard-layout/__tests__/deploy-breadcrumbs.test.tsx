import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { a11yViolations } from "@/test/axe";
import type { ServiceView } from "@/features/services/types";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w1/165: on a deploy's page and its Confirm Rollback page the trail adds the
// deploy, whose crumb opens Render's "Switch Deploy" menu: the service's
// recent deploys with the open one checked, each landing on its deploy page,
// and All deploys at the foot landing on the list.

const state = vi.hoisted(() => ({
  deployIds: [] as string[],
  loading: false,
  error: undefined as Error | undefined,
  retry: (() => undefined) as () => void,
  activityDenied: false,
  calls: [] as Array<{ serviceId: string; skip: boolean }>,
}));

vi.mock("@/features/deploys/hooks/use-recent-deploy-ids", () => ({
  useRecentDeployIds: (serviceId: string, { skip }: { skip: boolean }) => {
    state.calls.push({ serviceId, skip });
    return skip
      ? { deployIds: [], loading: false, error: undefined, retry: state.retry }
      : {
          deployIds: state.deployIds,
          loading: state.loading,
          error: state.error,
          retry: state.retry,
        };
  },
}));

vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({
    denied: (action: string) =>
      action === "can_view_activity" && state.activityDenied,
  }),
}));

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: { id, name: "storefront-api", type: "web_service" } as ServiceView,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));

vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceName: () => null,
  useCachedServiceType: () => null,
  useCachedServiceShellAccess: () => null,
  useCachedUpgradeDialog: () => false,
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

beforeEach(() => {
  state.deployIds = ["dep-new", "dep-open", "dep-old"];
  state.loading = false;
  state.error = undefined;
  state.retry = vi.fn();
  state.activityDenied = false;
  state.calls.length = 0;
});

function renderAt(pathname: string) {
  // Mounted in the root layout, as RootComponent's persistent header is, so a
  // switch updates the crumb in place.
  const root = createRootRoute({
    component: () => (
      <>
        <DashboardBreadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = ["/services", "/static"].flatMap((base) =>
    [
      `${base}/$serviceId`,
      `${base}/$serviceId/settings`,
      `${base}/$serviceId/deploys`,
      `${base}/$serviceId/deploys/$deployId`,
      `${base}/$serviceId/deploys/$deployId/rollback`,
    ].map((path) =>
      createRoute({
        getParentRoute: () => root,
        path,
        component: () => null,
      }),
    ),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  const view = render(<RouterProvider router={router} />);
  return { router, unmount: view.unmount };
}

const trigger = () => screen.findByRole("button", { name: "Switch deploy" });

describe("the deploy crumb's Switch deploy menu (w1/165)", () => {
  it("lists the recent deploys with the open one checked, and All deploys at the foot", async () => {
    const user = userEvent.setup();
    renderAt("/services/srv-api/deploys/dep-open");

    await user.click(await trigger());

    const menu = screen.getByRole("menu");
    expect(within(menu).getByText("Switch deploy")).toBeInTheDocument();
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(["dep-new", "dep-open", "dep-old", "All deploys"]);

    const current = within(menu).getByRole("menuitem", { name: "dep-open" });
    expect(current).toHaveAttribute("aria-current", "page");
    expect(current.querySelector(".lucide-check")).toBeInTheDocument();
    expect(current).toHaveAttribute(
      "href",
      "/services/srv-api/deploys/dep-open",
    );
    const other = within(menu).getByRole("menuitem", { name: "dep-old" });
    expect(other).not.toHaveAttribute("aria-current");
    expect(other.querySelector(".lucide-check")).toBeNull();
    expect(other).toHaveAttribute("href", "/services/srv-api/deploys/dep-old");
    const list = within(menu).getByRole("menuitem", { name: "All deploys" });
    expect(list).toHaveAttribute("href", "/services/srv-api/deploys");
    expect(list).not.toHaveAttribute("aria-current");
  });

  it.each([
    ["a web deploy page", "/services", "/services/srv-api/deploys/dep-open"],
    [
      "a web Confirm Rollback page",
      "/services",
      "/services/srv-api/deploys/dep-open/rollback",
    ],
    ["a static deploy page", "/static", "/static/srv-api/deploys/dep-open"],
    [
      "a static Confirm Rollback page",
      "/static",
      "/static/srv-api/deploys/dep-open/rollback",
    ],
  ])(
    "from %s, an entry lands on its deploy and All deploys on the list",
    async (_, base, start) => {
      const user = userEvent.setup();
      const { router } = renderAt(start);

      await user.click(await trigger());
      // The open deploy's own entry leads to its deploy page, the way back
      // from its Confirm Rollback page, and is checked on both.
      const current = screen.getByRole("menuitem", { name: "dep-open" });
      expect(current).toHaveAttribute(
        "href",
        `${base}/srv-api/deploys/dep-open`,
      );
      expect(current).toHaveAttribute("aria-current", "page");
      await user.click(screen.getByRole("menuitem", { name: "dep-new" }));
      expect(router.state.location.pathname).toBe(
        `${base}/srv-api/deploys/dep-new`,
      );

      expect(screen.getByText("dep-new")).toBeInTheDocument();
      await user.click(await trigger());
      await user.click(screen.getByRole("menuitem", { name: "All deploys" }));
      expect(router.state.location.pathname).toBe(`${base}/srv-api/deploys`);
      // The list is the service's page again: its trail ends at the service.
      expect(
        screen.queryByRole("button", { name: "Switch deploy" }),
      ).toBeNull();
    },
  );

  it.each(["/services/srv-api/settings", "/services/srv-api/deploys"])(
    "leaves the deploy crumb off %s",
    async (path) => {
      renderAt(path);
      expect(
        await screen.findByRole("navigation", { name: "Breadcrumbs" }),
      ).toHaveTextContent("storefront-api");
      expect(
        screen.queryByRole("button", { name: "Switch deploy" }),
      ).toBeNull();
      expect(state.calls).toEqual([]);
    },
  );

  it("reads the list only once the crumb is hovered, focused or opened", async () => {
    const user = userEvent.setup();
    renderAt("/services/srv-api/deploys/dep-open");
    await trigger();
    expect(state.calls.length).toBeGreaterThan(0);
    expect(state.calls.every((call) => call.skip)).toBe(true);

    // Its name is as much of the crumb as its arrow.
    await user.hover(screen.getByText("dep-open"));
    expect(state.calls.at(-1)).toEqual({ serviceId: "srv-api", skip: false });
  });

  it("reads the list once the crumb takes the keyboard's focus", async () => {
    renderAt("/services/srv-api/deploys/dep-open");
    const button = await trigger();
    expect(state.calls.every((call) => call.skip)).toBe(true);

    button.focus();
    await vi.waitFor(() =>
      expect(state.calls.at(-1)).toEqual({ serviceId: "srv-api", skip: false }),
    );
  });

  it("draws the same crumb while the list loads as once it has", async () => {
    const user = userEvent.setup();
    const crumbWhile = async (loading: boolean) => {
      state.loading = loading;
      state.deployIds = loading ? [] : ["dep-new", "dep-open"];
      const view = renderAt("/services/srv-api/deploys/dep-open");
      const button = await trigger();
      await user.hover(button);
      // Radix numbers its ids per mount; the rest is the crumb's markup.
      const html = button.parentElement!.outerHTML.replace(
        /radix-[^"]*/g,
        "radix",
      );
      await user.click(button);
      const items = screen
        .getAllByRole("menuitem")
        .map((item) => item.textContent);
      await user.keyboard("{Escape}");
      view.unmount();
      return { html, items };
    };

    const loading = await crumbWhile(true);
    expect(loading.items).toEqual(["Loading…", "All deploys"]);
    const ready = await crumbWhile(false);
    expect(ready.items).toEqual(["dep-new", "dep-open", "All deploys"]);
    expect(ready.html).toBe(loading.html);
  });

  it("says when the list could not be read, and reads it again whenever the menu opens", async () => {
    const user = userEvent.setup();
    state.error = new Error("deploys unavailable");
    state.deployIds = [];
    renderAt("/services/srv-api/deploys/dep-open");
    const button = await trigger();

    // Hovering starts the read; it has failed by the time the menu opens.
    await user.hover(button);
    expect(state.retry).not.toHaveBeenCalled();
    await user.click(button);
    expect(
      screen.getByText("Couldn't load deploys. Close and reopen to retry."),
    ).toBeInTheDocument();
    expect(state.retry).toHaveBeenCalledTimes(1);
    await user.keyboard("{Escape}");

    await user.click(button);
    expect(state.retry).toHaveBeenCalledTimes(2);
  });

  it("makes no read for a role that views no deploys, and still offers the list", async () => {
    const user = userEvent.setup();
    state.activityDenied = true;
    renderAt("/services/srv-api/deploys/dep-open");

    await user.click(await trigger());
    expect(state.calls.every((call) => call.skip)).toBe(true);
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["All deploys"]);
  });

  it("opens and switches with the keyboard and has no accessibility violations", async () => {
    const user = userEvent.setup();
    const { router, unmount } = renderAt(
      "/services/srv-api/deploys/dep-open/rollback",
    );
    const button = await trigger();
    const closedHtml = document.body.innerHTML;

    button.focus();
    await user.keyboard("{Enter}");
    await screen.findByRole("menu");
    const openHtml = document.body.innerHTML;
    await user.keyboard("{Escape}");
    expect(button).toHaveFocus();

    await user.keyboard("{ArrowDown}");
    await screen.findByRole("menu");
    // The menu opens on the open deploy; the newer one is above it.
    expect(screen.getByRole("menuitem", { name: "dep-open" })).toHaveFocus();
    await user.keyboard("{ArrowUp}{Enter}");
    expect(router.state.location.pathname).toBe(
      "/services/srv-api/deploys/dep-new",
    );

    // Checked after unmount, as blueprint-breadcrumbs.test.tsx does: axe-core's
    // jsdom polyfill leaves pointer-events on body/html, cleared in finally.
    unmount();
    for (const html of [closedHtml, openHtml]) {
      const host = document.createElement("div");
      host.innerHTML = html;
      document.body.appendChild(host);
      try {
        expect(await a11yViolations(host)).toEqual([]);
      } finally {
        host.remove();
        document.body.removeAttribute("style");
        document.documentElement.removeAttribute("style");
      }
    }
  });
});
