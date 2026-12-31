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
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w3/169: every frame `WorkspaceAliasSkeleton` draws (`/organization/<id>/billing`,
// `/w/<id>`, `/w/<id>/billing`, `/w/<id>/…`) must title the topbar with the
// same label and icon as the page it opens, never falling back to "bex" with
// the globe icon.
async function renderBreadcrumb(pathname: string) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const routes = [
    "/",
    "/billing",
    "/billing/update-plan",
    "/billing/update-plan-confirm",
    "/billing/update-plan-preview",
    "/workspace/settings",
    "/webhooks",
    "/new/workspace",
    "/new/team",
    "/organization/$orgId/new/workspace",
    "/organization/$",
    "/w/$",
  ].map((path) =>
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
  const links = Array.from(nav.querySelectorAll("a")).map((anchor) => ({
    text: anchor.textContent?.trim() ?? "",
    href: anchor.getAttribute("href"),
    ariaCurrent: anchor.getAttribute("aria-current"),
  }));
  view.unmount();
  return { text, iconClass, links };
}

describe("workspace and organization alias breadcrumbs (w3/169)", () => {
  it.each([
    ["/organization/org-acme/billing", "/billing", "Billing"],
    ["/organization/org-acme/billing/", "/billing", "Billing"],
    ["/w/tea-canary", "/", "Projects"],
    ["/w/tea-canary/", "/", "Projects"],
    ["/w/tea-canary/billing", "/billing", "Billing"],
    [
      "/w/tea-canary/billing/update-plan",
      "/billing/update-plan",
      "BillingChange plan",
    ],
    [
      "/w/tea-canary/billing/update-plan-confirm",
      "/billing/update-plan-confirm",
      "BillingChange plan",
    ],
    [
      "/w/tea-canary/billing/update-plan-preview",
      "/billing/update-plan-preview",
      "BillingChange plan",
    ],
    ["/w/tea-canary/billing/invoices", "/billing", "Billing"],
    ["/w/tea-canary/settings", "/workspace/settings", "Workspace Settings"],
    [
      "/w/tea-canary/settings/team",
      "/workspace/settings",
      "Workspace Settings",
    ],
    ["/w/tea-canary/members", "/workspace/settings", "Workspace Settings"],
    ["/w/settings", "/workspace/settings", "Workspace Settings"],
    ["/w", "/workspace/settings", "Workspace Settings"],
  ])(
    "matches %s to %s (%s)",
    async (aliasPath, destinationPath, expectedLabel) => {
      const alias = await renderBreadcrumb(aliasPath);
      const destination = await renderBreadcrumb(destinationPath);
      expect(alias.text).toBe(expectedLabel);
      expect(alias.iconClass).not.toBe("");
      expect(alias).toEqual(destination);
    },
  );

  it("keeps the neighboring /webhooks on its own breadcrumb", async () => {
    const webhooks = await renderBreadcrumb("/webhooks");
    expect(webhooks.text).toBe("Webhooks");
  });

  // Render draws its New Workspace page at its older `/new/team` too (w1/244),
  // and at an organization's address (w3/157).
  it.each([
    "/new/workspace",
    "/new/team",
    "/organization/org-acme/new/workspace",
  ])("leads home from New Workspace on %s (w3-routine/355)", async (path) => {
    const { text, links } = await renderBreadcrumb(path);
    expect(text).toBe("ProjectsNew Workspace");
    expect(links).toEqual([{ text: "Projects", href: "/", ariaCurrent: null }]);
  });

  // w3-routine/224: plan-change routes and their /w/<id>/billing/update-plan*
  // aliases render a clickable Billing parent link before Change plan.
  it.each([
    "/w/tea-canary/billing/update-plan",
    "/w/tea-canary/billing/update-plan-confirm",
    "/w/tea-canary/billing/update-plan-preview",
    "/billing/update-plan",
    "/billing/update-plan-confirm",
    "/billing/update-plan-preview",
  ])("links Billing parent without aria-current on %s", async (path) => {
    const result = await renderBreadcrumb(path);
    expect(result.text).toBe("BillingChange plan");
    expect(result.links).toEqual([
      {
        text: "Billing",
        href: "/billing",
        ariaCurrent: null,
      },
    ]);
  });
});
