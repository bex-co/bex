import { beforeEach, describe, it, expect, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { SidebarProvider } from "@/common/components/ui/sidebar.tsx";
import { DashboardSidebar } from "../dashboard-sidebar";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";

// Whether the workspace is offered Router (flag AND companion service). Its own
// test covers the probe; here only the sidebar's reaction to it matters.
const gates = vi.hoisted(() => ({ router: false, agents: false }));
vi.mock("../use-router-nav-available", () => ({
  useRouterNavAvailable: () => gates.router,
}));
vi.mock("@/config/use-growthbook", () => ({
  useAgentsFeatureEnabled: () => gates.agents,
}));
vi.mock("../agent-sessions-nav-section", () => ({
  AgentSessionsNavSection: () => (
    <div data-testid="agent-sessions-nav-section" />
  ),
}));

beforeEach(() => {
  gates.router = false;
  gates.agents = false;
});

function renderAt(pathname: string, defaultOpen = true, href = pathname) {
  const rootRoute = createRootRoute();
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: pathname,
    component: () => (
      <SidebarProvider defaultOpen={defaultOpen}>
        <DashboardSidebar />
      </SidebarProvider>
    ),
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([route]),
    history: createMemoryHistory({ initialEntries: [href] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

// Render's global sidebar grouping (w1/m45, updated w3/155 —
// docs/render-artifacts/dashboard-routes.md § Sidebar navigation): an
// unlabeled top section, then Integrations, Networking (Network Access) and
// Workspace groups.
describe("DashboardSidebar (w1/m45, w3/155 — Render's nav grouping)", () => {
  it("renders the four groups with their entries", async () => {
    renderAt("/");

    expect(await screen.findByText("Integrations")).toBeInTheDocument();
    expect(screen.getByText("Networking")).toBeInTheDocument();
    expect(screen.getByText("Workspace")).toBeInTheDocument();

    for (const [name, href] of [
      ["Projects", "/"],
      ["Blueprints", "/blueprints"],
      ["Environment Groups", "/env-groups"],
      ["Build Sources", "/build-sources"],
      ["Webhooks", "/webhooks"],
      ["Notifications", "/notifications"],
      ["Network Access", "/network-access"],
      ["Billing", "/billing"],
      ["Settings", "/workspace/settings"],
    ] as const) {
      expect(screen.getByRole("link", { name })).toHaveAttribute("href", href);
    }
  });

  // An environment's create pages keep the create pages' own sidebar, as
  // `/web/new` does, not the project's (w1/m684).
  it.each([
    "/project/$projectId/environment/$environmentId/new",
    "/project/$projectId/environment/$environmentId/$serviceTypeSlug/new",
    "/project/$projectId/environment/$environmentId/new/env-group",
  ])("keeps the workspace's groups on %s", async (path) => {
    renderAt(
      path,
      true,
      path
        .replace("$projectId", "prj-1")
        .replace("$environmentId", "evm-1")
        .replace("$serviceTypeSlug", "web"),
    );
    expect(await screen.findByText("Integrations")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Projects" })).toHaveAttribute(
      "data-active",
      "true",
    );
    expect(
      screen.getByRole("link", { name: "Environment Groups" }),
    ).toHaveAttribute("data-active", "false");
  });

  it("groups Webhooks/Notifications under Integrations, Network Access under Networking, and Billing/Settings under Workspace", async () => {
    renderAt("/");

    const integrations = (await screen.findByText("Integrations")).closest(
      '[data-slot="sidebar-group"]',
    ) as HTMLElement;
    expect(within(integrations).getByText("Webhooks")).toBeInTheDocument();
    expect(within(integrations).getByText("Notifications")).toBeInTheDocument();

    const networking = screen
      .getByText("Networking")
      .closest('[data-slot="sidebar-group"]') as HTMLElement;
    expect(within(networking).getByText("Network Access")).toBeInTheDocument();

    const workspace = screen
      .getByText("Workspace")
      .closest('[data-slot="sidebar-group"]') as HTMLElement;
    expect(within(workspace).getByText("Billing")).toBeInTheDocument();
    expect(within(workspace).getByText("Settings")).toBeInTheDocument();
    // Networking sits between Integrations and Workspace, matching Render.
    expect(
      integrations.compareDocumentPosition(networking) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      networking.compareDocumentPosition(workspace) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("keeps collapsed group labels from intercepting the preceding icon links", async () => {
    renderAt("/", false);

    const labels = await screen.findAllByText(
      /^(Integrations|Networking|Workspace)$/,
    );
    expect(labels).toHaveLength(3);
    for (const label of labels) {
      expect(label).toHaveClass(
        "group-data-[collapsible=icon]:pointer-events-none",
      );
    }
  });

  // w21/042: Router shows in the rail exactly when the shared gate says so, the
  // same answer the ⌘K palette reads.
  it("lists Router only where the workspace is offered it", async () => {
    renderAt("/");
    await screen.findByText("Integrations");
    expect(screen.queryByRole("link", { name: "Router" })).toBeNull();
  });

  // w9/m620: billing details are Admin, Developer and Billing, as on Render.
  it("drops Billing for a Contributor or a Viewer once the role is confirmed", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canViewBilling: false }),
    );
    renderAt("/");
    await screen.findByText("Workspace");
    expect(screen.queryByRole("link", { name: "Billing" })).toBeNull();
    expect(screen.getByRole("link", { name: "Settings" })).toBeInTheDocument();
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("lists Router when the workspace is offered it", async () => {
    gates.router = true;
    renderAt("/");
    expect(await screen.findByRole("link", { name: "Router" })).toHaveAttribute(
      "href",
      "/router",
    );
  });
});

function renderWithCatchAll(initialPath: string) {
  const rootRoute = createRootRoute();
  const component = () => (
    <SidebarProvider defaultOpen>
      <DashboardSidebar />
    </SidebarProvider>
  );
  const paths = [
    "/",
    "/settings",
    "/notifications",
    "/network-access",
    "/workspace/settings",
    "/agents",
    "/env-groups",
    "/new/env-group",
    "/webhooks",
    "/webhooks/new",
    "/webhook/$webhookId",
    "/webhook/$webhookId/activity",
    "/webhook/$webhookId/settings",
    "/sandbox-groups",
    "/sandboxes/$sandboxId",
    "/sandbox-snapshots/$snapshotId",
    "/billing",
    "/$",
  ];
  const routes = paths.map((path) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      component,
    }),
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

describe("DashboardSidebar catch-all /$ Overview fallback (w3-routine/218)", () => {
  it.each([
    "/settings/account",
    "/notifications/extra",
    "/network-access/extra",
    "/workspace/settings/extra",
    "/agents/extra/sub",
    "/webhooks/extra/sub",
    "/webhook/extra/sub",
    "/new/env-group/extra",
    "/sandboxes",
    "/sandboxes/a/b",
    "/sandbox-snapshots",
    "/sandbox-snapshots/a/b",
    "/unknown-path",
  ])(
    "highlights only Projects and omits AgentSessionsNavSection on unrouted %s",
    async (path) => {
      gates.agents = true;
      renderWithCatchAll(path);

      const projects = await screen.findByRole("link", { name: "Projects" });
      expect(projects).toHaveAttribute("data-active", "true");

      for (const inactiveLabel of [
        "Environment Groups",
        "Sandbox Groups",
        "Notifications",
        "Network Access",
        "Settings",
        "Agents",
        "Webhooks",
        "Billing",
      ]) {
        expect(
          screen.getByRole("link", { name: inactiveLabel }),
        ).toHaveAttribute("data-active", "false");
      }

      // Let any lazy AgentSessionsNavSection promise settle if it tried to mount.
      await Promise.resolve();
      expect(screen.queryByTestId("agent-sessions-nav-section")).toBeNull();
    },
  );

  it.each([
    { path: "/notifications", activeLabel: "Notifications" },
    { path: "/network-access", activeLabel: "Network Access" },
    { path: "/workspace/settings", activeLabel: "Settings" },
    { path: "/agents", activeLabel: "Agents" },
    { path: "/env-groups", activeLabel: "Environment Groups" },
    { path: "/new/env-group", activeLabel: "Environment Groups" },
    { path: "/webhooks/new", activeLabel: "Webhooks" },
    { path: "/webhook/whk-1", activeLabel: "Webhooks" },
    { path: "/webhook/whk-1/activity", activeLabel: "Webhooks" },
    { path: "/webhook/whk-1/settings", activeLabel: "Webhooks" },
    { path: "/sandboxes/sbx-123", activeLabel: "Sandbox Groups" },
    { path: "/sandbox-snapshots/snp-123", activeLabel: "Sandbox Groups" },
    { path: "/billing", activeLabel: "Billing" },
  ])(
    "keeps $activeLabel highlighted on valid route $path",
    async ({ path, activeLabel }) => {
      gates.agents = true;
      renderWithCatchAll(path);

      const activeLink = await screen.findByRole("link", { name: activeLabel });
      expect(activeLink).toHaveAttribute("data-active", "true");
      expect(screen.getByRole("link", { name: "Projects" })).toHaveAttribute(
        "data-active",
        "false",
      );

      if (path === "/agents") {
        expect(
          await screen.findByTestId("agent-sessions-nav-section"),
        ).toBeInTheDocument();
      } else {
        expect(screen.queryByTestId("agent-sessions-nav-section")).toBeNull();
      }
    },
  );

  it("keeps no top-level workspace item active on /settings", async () => {
    renderWithCatchAll("/settings");

    const projects = await screen.findByRole("link", { name: "Projects" });
    expect(projects).toHaveAttribute("data-active", "false");
    expect(screen.getByRole("link", { name: "Settings" })).toHaveAttribute(
      "data-active",
      "false",
    );
  });
});
