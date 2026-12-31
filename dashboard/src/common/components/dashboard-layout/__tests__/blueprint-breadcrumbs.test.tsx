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
import type { BlueprintView } from "@/features/blueprints/types";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w3/135: a Blueprint's breadcrumb name opens a menu of the workspace's
// Blueprints, with the open one checked and each entry opening its Resources
// page, matching Render's Blueprint layout crumb.

// The list arrives only once its read is enabled, as a network read would,
// and lands in the cache the crumb reads; `cached` is what the cache already
// holds of it before.
const state = vi.hoisted(() => ({
  blueprint: null as BlueprintView | null,
  blueprintLoading: false,
  blueprints: [] as BlueprintView[],
  cached: [] as BlueprintView[],
  listRead: false,
  blueprintsLoading: false,
  blueprintCalls: [] as Array<{ id: string; poll?: boolean }>,
  blueprintsCalls: [] as Array<{ poll?: boolean; enabled?: boolean }>,
}));

vi.mock("@/features/blueprints/hooks/use-blueprint", () => ({
  useBlueprint: (id: string, options?: { poll?: boolean }) => {
    state.blueprintCalls.push({ id, poll: options?.poll });
    return {
      blueprint: state.blueprint,
      loading: state.blueprintLoading,
      error: undefined,
      refetch: vi.fn(),
    };
  },
}));

vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: (options?: { poll?: boolean; enabled?: boolean }) => {
    state.blueprintsCalls.push({
      poll: options?.poll,
      enabled: options?.enabled,
    });
    const enabled = options?.enabled !== false;
    if (enabled) state.listRead = true;
    return {
      blueprints: enabled ? state.blueprints : [],
      loading: enabled && state.blueprintsLoading,
      error: undefined,
      refetch: vi.fn(async () => undefined),
    };
  },
}));

vi.mock("@/features/blueprints/hooks/use-cached-blueprints", () => ({
  useCachedBlueprints: () => (state.listRead ? state.blueprints : state.cached),
}));

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

function bp(id: string, name: string): BlueprintView {
  return {
    id,
    name,
    resourceSuffix: "",
    repo: `acme/${name}`,
    branch: "main",
    path: "render.yaml",
    autoSync: true,
    manifest: "",
    status: "synced",
    lastSync: null,
    resources: null,
    createdAt: null,
    updatedAt: null,
  };
}

function renderAt(pathname: string) {
  // Mount DashboardBreadcrumbs in the root layout, as RootComponent's
  // persistent DashboardHeader does in production, so navigating between
  // Blueprints updates the crumb in place without unmounting the menu mid-close.
  const root = createRootRoute({
    component: () => (
      <>
        <DashboardBreadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = [
    "/blueprints",
    "/blueprints/$blueprintId",
    "/blueprints/$blueprintId/resources",
    "/blueprints/$blueprintId/syncs",
    "/blueprints/$blueprintId/sync/$syncId",
    "/blueprints/$blueprintId/settings",
  ].map((path) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: () => null,
    }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  const view = render(<RouterProvider router={router} />);
  return { router, unmount: view.unmount };
}

beforeEach(() => {
  state.blueprints = [
    bp("exs-platform", "platform"),
    bp("exs-billing", "billing-stack"),
    bp("exs-docs", "docs-site"),
  ];
  state.blueprint = state.blueprints[0];
  state.cached = [];
  state.listRead = false;
  state.blueprintLoading = false;
  state.blueprintsLoading = false;
  state.blueprintCalls.length = 0;
  state.blueprintsCalls.length = 0;
});

describe("BlueprintBreadcrumbs (w3/135)", () => {
  it("lists the workspace's Blueprints with the open one checked and no extra polling", async () => {
    const user = userEvent.setup();
    renderAt("/blueprints/exs-platform/syncs");

    const blueprintsLink = await screen.findByRole("link", {
      name: "Blueprints",
    });
    expect(blueprintsLink).toHaveAttribute("href", "/blueprints");

    const trigger = screen.getByRole("button", {
      name: "platform: switch Blueprint",
    });
    expect(trigger).toHaveTextContent("platform");
    expect(
      state.blueprintCalls.every(
        (call) => call.id === "exs-platform" && call.poll === false,
      ),
    ).toBe(true);
    expect(state.blueprintsCalls.every((call) => call.poll === false)).toBe(
      true,
    );
    // w36/m1149: a closed switcher reads no list.
    expect(state.blueprintsCalls.length).toBeGreaterThan(0);
    expect(state.blueprintsCalls.every((call) => call.enabled === false)).toBe(
      true,
    );

    await user.click(trigger);
    expect(state.blueprintsCalls.at(-1)).toEqual({
      poll: false,
      enabled: true,
    });

    const menu = screen.getByRole("menu");
    expect(within(menu).getByText("Switch Blueprint")).toBeInTheDocument();
    const items = within(menu).getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "platform",
      "billing-stack",
      "docs-site",
    ]);

    const currentItem = within(menu).getByRole("menuitem", {
      name: "platform",
    });
    expect(currentItem).toHaveAttribute("aria-current", "page");
    expect(currentItem.querySelector(".lucide-check")).toBeInTheDocument();

    const otherItem = within(menu).getByRole("menuitem", {
      name: "billing-stack",
    });
    expect(otherItem).not.toHaveAttribute("aria-current");
    expect(otherItem.querySelector(".lucide-check")).toBeNull();
    expect(otherItem).toHaveAttribute("href", "/blueprints/exs-billing");
  });

  it.each([
    "/blueprints/exs-platform",
    "/blueprints/exs-platform/resources",
    "/blueprints/exs-platform/syncs",
    "/blueprints/exs-platform/sync/exe-1",
    "/blueprints/exs-platform/settings",
  ])(
    "navigates to another Blueprint's Resources page from %s",
    async (startPath) => {
      const user = userEvent.setup();
      const { router } = renderAt(startPath);

      await user.click(
        await screen.findByRole("button", {
          name: "platform: switch Blueprint",
        }),
      );
      await user.click(screen.getByRole("menuitem", { name: "docs-site" }));

      expect(router.state.location.pathname).toBe("/blueprints/exs-docs");
    },
  );

  it("opens and navigates with the keyboard and has no accessibility violations", async () => {
    const user = userEvent.setup();
    const { router, unmount } = renderAt("/blueprints/exs-platform/settings");

    const trigger = await screen.findByRole("button", {
      name: "platform: switch Blueprint",
    });
    const closedHtml = document.body.innerHTML;

    trigger.focus();
    expect(trigger).toHaveFocus();
    await user.keyboard("{Enter}");

    const menu = await screen.findByRole("menu");
    expect(menu).toBeInTheDocument();
    const openHtml = document.body.innerHTML;

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(trigger).toHaveFocus();

    await user.keyboard("{ArrowDown}");
    await screen.findByRole("menu");
    await user.keyboard("{ArrowDown}{Enter}");

    expect(router.state.location.pathname).toBe("/blueprints/exs-billing");
    expect(screen.queryByRole("menu")).toBeNull();

    // Check closed and open snapshots after unmount. axe-core's jsdom
    // elementsFromPoint polyfill leaves pointer-events: none !important on
    // body/html when documentElement wasn't hit; clear both in finally.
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

  it("checks the open Blueprint when reached through a legacy blp- bookmark", async () => {
    const user = userEvent.setup();
    const xid = "db136288mmqc73d4hpug";
    state.blueprint = bp(`exs-${xid}`, "platform");
    state.blueprints = [state.blueprint, bp("exs-billing", "billing-stack")];
    renderAt(`/blueprints/blp-${xid}/settings`);

    await user.click(
      await screen.findByRole("button", {
        name: "platform: switch Blueprint",
      }),
    );

    expect(state.blueprintCalls.every((call) => call.id === `exs-${xid}`)).toBe(
      true,
    );
    expect(screen.getByRole("menuitem", { name: "platform" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("opens on the open Blueprint, wherever the list has it (w3-routine/342)", async () => {
    const user = userEvent.setup();
    state.blueprint = state.blueprints[1];
    renderAt("/blueprints/exs-billing");

    await user.click(
      await screen.findByRole("button", {
        name: "billing-stack: switch Blueprint",
      }),
    );

    expect(
      screen.getByRole("menuitem", { name: "billing-stack" }),
    ).toHaveFocus();
  });

  it("lets the Blueprint crumb shrink and truncate so a long name fits a 390px topbar", async () => {
    const longName = "very-long-production-infrastructure-blueprint-name";
    state.blueprint = bp("exs-platform", longName);
    state.blueprints = [state.blueprint, bp("exs-billing", "billing-stack")];
    renderAt("/blueprints/exs-platform");

    const trigger = await screen.findByRole("button", {
      name: `${longName}: switch Blueprint`,
    });
    // Mirrors w4/374: tailwind-merge replaces Button's shrink-0 with the
    // crumb's own factor, so it truncates instead of pushing the page's crumb
    // off a 390px trail.
    const tokens = trigger.className.split(/\s+/);
    expect(tokens).toContainEqual(expect.stringMatching(/^shrink-\[/));
    expect(tokens).not.toContain("shrink-0");
    expect(trigger.querySelector(".truncate")).toHaveTextContent(longName);
  });

  it("reads the cached list name while the single-Blueprint read loads, and shows a skeleton on a cold read", async () => {
    state.blueprint = null;
    state.blueprintLoading = true;
    state.cached = state.blueprints;
    const { router, unmount } = renderAt("/blueprints/exs-platform");

    expect(
      await screen.findByRole("button", {
        name: "platform: switch Blueprint",
      }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints/exs-platform");
    // The name came from the cache: the list's own read is still held back.
    expect(state.blueprintsCalls.every((call) => call.enabled === false)).toBe(
      true,
    );
    unmount();

    state.blueprints = [];
    state.cached = [];
    renderAt("/blueprints/exs-cold");
    const nav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(within(nav).queryByRole("button")).toBeNull();
    expect(nav.querySelector("[data-slot='skeleton']")).toBeInTheDocument();
  });

  it("keeps the open Blueprint checked even when the list cache has not included it yet", async () => {
    const user = userEvent.setup();
    state.blueprint = bp("exs-fresh", "fresh-stack");
    state.blueprints = [bp("exs-billing", "billing-stack")];
    renderAt("/blueprints/exs-fresh");

    await user.click(
      await screen.findByRole("button", {
        name: "fresh-stack: switch Blueprint",
      }),
    );

    const items = screen.getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "fresh-stack",
      "billing-stack",
    ]);
    expect(
      screen.getByRole("menuitem", { name: "fresh-stack" }),
    ).toHaveAttribute("aria-current", "page");
  });

  it("omits the switcher on a missing Blueprint instead of showing an infinite skeleton", async () => {
    state.blueprint = null;
    state.blueprintLoading = false;
    state.blueprints = [bp("exs-billing", "billing-stack")];
    renderAt("/blueprints/exs-missing");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(
      within(nav).getByRole("link", { name: "Blueprints" }),
    ).toBeInTheDocument();
    expect(within(nav).queryByRole("button")).toBeNull();
    expect(nav.querySelector("[data-slot='skeleton']")).toBeNull();
  });
});
