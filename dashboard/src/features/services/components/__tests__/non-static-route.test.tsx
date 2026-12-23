import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { NonStaticRoute } from "../non-static-route";
import type { ServiceView } from "@/features/services/types";
import type { UseServerResult } from "@/features/services/hooks/use-server";

const serverState: UseServerResult = {
  service: null,
  loading: false,
  error: undefined,
  stale: false,
  refetch: vi.fn(async () => []),
};
vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => serverState,
}));

type Tab = "shell" | "shell/$instance" | "disk" | "compute" | "logs";

// Mounts the guard on a `/services` tab at `href`, beside the tab's twin
// under /static (w5/m57, w4/840), so the Navigate has a real destination to
// resolve.
function renderGuarded(tab: Tab = "shell", href = "/services/srv-1/shell") {
  const rootRoute = createRootRoute();
  const serviceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: `/services/$serviceId/${tab}`,
    component: () => (
      <NonStaticRoute serviceId="srv-1">
        <p>runtime tab content</p>
      </NonStaticRoute>
    ),
  });
  const staticRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: `/static/$serviceId/${tab}`,
    component: () => <p>static site page</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([serviceRoute, staticRoute]),
    history: createMemoryHistory({ initialEntries: [href] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  serverState.service = null;
  serverState.loading = false;
});

describe("NonStaticRoute (w5/m57: a static site's tabs live under /static)", () => {
  it("renders the tab for a web service", async () => {
    serverState.service = { id: "srv-1", type: "web_service" } as ServiceView;
    renderGuarded();

    expect(await screen.findByText("runtime tab content")).toBeInTheDocument();
  });

  // w4/840: Render's tree draws its Shell, Disk and Compute for a static
  // site, and its Logs (w4/828), each at `/static/<id>/…`.
  it.each([
    ["shell", "/services/srv-1/shell?mode=maximize", "/static/srv-1/shell"],
    [
      "shell/$instance",
      "/services/srv-1/shell/lqtnn",
      "/static/srv-1/shell/lqtnn",
    ],
    ["disk", "/services/srv-1/disk?range=24h", "/static/srv-1/disk"],
    ["compute", "/services/srv-1/compute", "/static/srv-1/compute"],
    ["logs", "/services/srv-1/logs?level=error", "/static/srv-1/logs"],
  ] as const)(
    "sends a static site's %s to its own under /static, query and hash kept",
    async (tab, href, pathname) => {
      serverState.service = { id: "srv-1", type: "static_site" } as ServiceView;
      const router = renderGuarded(tab, `${href}#top`);

      expect(await screen.findByText("static site page")).toBeInTheDocument();
      expect(screen.queryByText("runtime tab content")).not.toBeInTheDocument();
      expect(router.state.location.pathname).toBe(pathname);
      const query = href.indexOf("?");
      expect(router.state.location.searchStr).toBe(
        query < 0 ? "" : href.slice(query),
      );
      expect(router.state.location.hash).toBe("top");
    },
  );

  it("keeps rendering while the type is still loading (no flash for web services)", async () => {
    serverState.service = null;
    serverState.loading = true;
    renderGuarded();

    expect(await screen.findByText("runtime tab content")).toBeInTheDocument();
  });
});
