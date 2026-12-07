import { render, screen } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { describe, expect, it } from "vitest";
import { en } from "@/i18n";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";
import { NAV_GROUPS } from "../dashboard-nav";

const NAV_ITEMS = NAV_GROUPS.flatMap((group) => group.items);
const UNKNOWN_FALLBACK_PATH = "/__unknown-breadcrumb-sentinel";

async function renderBreadcrumb(pathname: string) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const paths = [...new Set([...NAV_ITEMS.map((item) => item.to), UNKNOWN_FALLBACK_PATH])];
  const routes = paths.map((path) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: DashboardBreadcrumbs,
    }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  await router.load();
  const view = render(<RouterProvider router={router} />);
  const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
  const text = nav.textContent?.trim() ?? "";
  const iconClass = nav.querySelector("svg")?.getAttribute("class") ?? "";
  view.unmount();
  return { text, iconClass };
}

describe("sidebar page breadcrumbs (w3-routine/204)", () => {
  it("renders Network Access with the Shield icon on /network-access", async () => {
    const result = await renderBreadcrumb("/network-access");
    expect(result.text).toBe(en["common.navNetworkAccess"]);
    expect(result.text).not.toBe(en["common.appName"]);
    expect(result.iconClass).toContain("lucide-shield");
    expect(result.iconClass).not.toContain("lucide-globe-2");
  });

  it("gives every NAV_GROUPS destination a non-fallback breadcrumb", async () => {
    const fallback = await renderBreadcrumb(UNKNOWN_FALLBACK_PATH);
    expect(fallback.text).toBe(en["common.appName"]);
    expect(fallback.iconClass).toContain("lucide-globe-2");

    for (const item of NAV_ITEMS) {
      const result = await renderBreadcrumb(item.to);
      expect(result.text, `breadcrumb text for ${item.to}`).not.toBe("");
      expect(result.text, `breadcrumb text for ${item.to}`).not.toBe(
        fallback.text,
      );
      expect(result.iconClass, `breadcrumb icon for ${item.to}`).not.toBe("");
      expect(result.iconClass, `breadcrumb icon for ${item.to}`).not.toBe(
        fallback.iconClass,
      );
    }
  });
});
