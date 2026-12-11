import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { SidebarProvider } from "@/common/components/ui/sidebar.tsx";
import { DashboardSidebar } from "../dashboard-sidebar";
import type { SandboxGroupDetail } from "@/features/sandbox-groups/hooks/use-sandbox-groups";

// w1/m658 + w3/139: a sandbox group's pages swap the workspace nav for the
// group's own sidebar. While the SandboxGroup read loads, its title slot draws
// a matching skeleton line rather than the raw sbg- id.
const groupState = {
  group: null as SandboxGroupDetail | null,
  loading: false,
  error: undefined as Error | undefined,
  notFound: false,
  refetch: vi.fn(),
};
const groupReads = vi.hoisted(() => [] as string[]);
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroup: (id: string) => {
    groupReads.push(id);
    return groupState;
  },
}));
vi.mock(
  "@/common/components/dashboard-layout/use-router-nav-available",
  () => ({
    useRouterNavAvailable: () => false,
  }),
);

function renderAt(pathname: string) {
  const rootRoute = createRootRoute();
  const sidebar = () => (
    <SidebarProvider>
      <DashboardSidebar />
    </SidebarProvider>
  );
  const routes = [
    "/sandbox-groups/$sandboxGroupId",
    "/sandbox-groups/$sandboxGroupId/credentials",
    "/sandbox-groups/$sandboxGroupId/snapshots",
    "/sandbox-groups/$sandboxGroupId/images",
    "/sandbox-groups/$sandboxGroupId/settings",
  ].map((path) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: sidebar }),
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

const linkNames = () =>
  screen
    .getAllByRole("link")
    .map((link) => link.textContent)
    .filter(Boolean);
const activeNames = () =>
  screen
    .getAllByRole("link")
    .filter((link) => link.getAttribute("data-active") === "true")
    .map((link) => link.textContent);

beforeEach(() => {
  groupState.group = {
    id: "sbg-1",
    name: "default-sandboxes",
  } as SandboxGroupDetail;
  groupState.loading = false;
  groupReads.length = 0;
});

describe("SandboxGroupSidebar (w1/m658, w3/139)", () => {
  // w6/m865: Render's order, Sandboxes and Settings, then under Manage:
  // Credentials ahead of Snapshots and Images, Render's word for the entry
  // (w6/254).
  it("draws the Dashboard back link, the name, then Sandboxes / Settings / Manage: Credentials / Snapshots / Images", async () => {
    renderAt("/sandbox-groups/sbg-1/snapshots");

    expect(await screen.findByText("default-sandboxes")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Dashboard" })).toHaveAttribute(
      "href",
      "/",
    );
    expect(linkNames()).toEqual([
      "Dashboard",
      "Sandboxes",
      "Settings",
      "Credentials",
      "Snapshots",
      "Images",
    ]);
    expect(activeNames()).toEqual(["Snapshots"]);
    const manage = screen.getByText("Manage");
    const credentials = screen.getByRole("link", { name: "Credentials" });
    expect(
      manage.compareDocumentPosition(credentials) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(credentials).toHaveAttribute(
      "href",
      "/sandbox-groups/sbg-1/credentials",
    );
    expect(groupReads.length).toBeGreaterThan(0);
    expect(groupReads.every((id) => id === "sbg-1")).toBe(true);
  });

  it("draws every entry and a skeleton title (never the sbg- id) while the group loads (w3/139)", async () => {
    groupState.group = null;
    groupState.loading = true;
    const { container } = renderAt("/sandbox-groups/sbg-1");

    await screen.findByRole("link", { name: "Sandboxes" });
    expect(linkNames()).toEqual([
      "Dashboard",
      "Sandboxes",
      "Settings",
      "Credentials",
      "Snapshots",
      "Images",
    ]);
    expect(screen.queryByText("sbg-1")).toBeNull();
    const titleSlot = container.querySelector(
      '[data-skeleton-region="resource-sidebar-title"]',
    );
    expect(titleSlot).toBeInTheDocument();
    expect(
      titleSlot?.querySelector('[data-slot="skeleton"]'),
    ).toBeInTheDocument();
  });

  it("marks Credentials as the open page on its route", async () => {
    renderAt("/sandbox-groups/sbg-1/credentials");
    await screen.findByRole("link", { name: "Credentials" });
    expect(activeNames()).toEqual(["Credentials"]);
  });

  it("hides the group nav (not the back link) and stops showing the skeleton for a group the caller can't see", async () => {
    groupState.group = null;
    const { container } = renderAt("/sandbox-groups/sbg-1");

    expect(
      await screen.findByRole("link", { name: "Dashboard" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Sandboxes" })).toBeNull();
    expect(
      container.querySelector('[data-skeleton-region="resource-sidebar-title"]'),
    ).toBeNull();
    expect(screen.getByText("sbg-1")).toBeInTheDocument();
  });
});
