import { act, Suspense, type ReactNode } from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
} from "@tanstack/react-router";
import {
  SidebarProvider,
  SidebarTrigger,
} from "@/common/components/ui/sidebar.tsx";
import { DashboardSidebar } from "../dashboard-sidebar";
import {
  AGENT_SESSIONS_RAIL,
  contextualRailKind,
  createPreloadableRail,
  preloadContextualRail,
  preloadContextualRailForMatches,
} from "../contextual-rails";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { DatabaseDetailView } from "@/features/databases/types";

const serverState = vi.hoisted(() => ({
  service: {
    id: "srv-1",
    name: "api-prod",
    type: "web_service",
  } as { id: string; name: string; type: string } | null,
  loading: false,
}));

const databaseState = vi.hoisted(() => ({
  database: {
    id: "dpg-1",
    name: "orders-db",
  } as DatabaseDetailView | null,
  loading: false,
}));

const projectState = vi.hoisted(() => ({
  project: {
    id: "prj-1",
    name: "Core Platform",
    ownerId: "tea-1",
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
  } as {
    id: string;
    name: string;
    ownerId: string;
    serviceIds: string[];
    databaseIds: string[];
    keyValueIds: string[];
  } | null,
  loading: false,
}));

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({
    service: serverState.service,
    loading: serverState.loading,
  }),
}));

vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceName: () => null,
  useCachedServiceType: () => null,
  useCachedUpgradeDialog: () => false,
  useCachedServiceShellAccess: () => null,
}));

vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({
    database: databaseState.database,
    loading: databaseState.loading,
  }),
}));

vi.mock("@/features/projects/hooks/use-project", () => ({
  useProject: () => ({
    project: projectState.project,
    loading: projectState.loading,
    error: undefined,
  }),
}));

vi.mock("@/features/projects/hooks/use-saved-searches", () => ({
  useSavedSearches: () => ({
    views: [],
    loading: false,
  }),
}));

const viewport = vi.hoisted(() => ({ mobile: false }));
vi.mock("@/common/hooks/use-mobile", () => ({
  useIsMobile: () => viewport.mobile,
}));

vi.mock("../use-router-nav-available", () => ({
  useRouterNavAvailable: () => false,
}));

beforeEach(() => {
  viewport.mobile = false;
  serverState.service = {
    id: "srv-1",
    name: "api-prod",
    type: "web_service",
  };
  serverState.loading = false;
  databaseState.database = {
    id: "dpg-1",
    name: "orders-db",
  } as DatabaseDetailView;
  databaseState.loading = false;
  projectState.project = {
    id: "prj-1",
    name: "Core Platform",
    ownerId: "tea-1",
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
  };
  projectState.loading = false;
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

function buildSidebarRouter(
  routePath: string,
  initialHref: string,
  header?: ReactNode,
) {
  const rootRoute = createRootRoute({
    component: () => (
      <SidebarProvider defaultOpen>
        <DashboardSidebar />
        {header}
        <Outlet />
      </SidebarProvider>
    ),
  });
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: routePath,
    component: () => <div>detail</div>,
  });
  return createRouter({
    routeTree: rootRoute.addChildren([detailRoute]),
    history: createMemoryHistory({ initialEntries: [initialHref] }),
    context: { client: {} as never, session: null },
  });
}

vi.mock("../agent-sessions-nav-section", () => ({
  AgentSessionsNavSection: () => <nav>Session history</nav>,
}));

describe("agent sessions rail", () => {
  it.each(["/agents", "/agents/ags-1"])(
    "preloads %s before the first render",
    async (pathname) => {
      const preload = vi.spyOn(AGENT_SESSIONS_RAIL, "preload");
      try {
        await preloadContextualRailForMatches(pathname, [{ params: {} }]);
        expect(preload).toHaveBeenCalledOnce();
        const html = renderToString(
          <Suspense fallback={<div>Blank</div>}>
            <AGENT_SESSIONS_RAIL.Component />
          </Suspense>,
        );
        expect(html).toContain("Session history");
        expect(html).not.toContain("Blank");
        await preloadContextualRailForMatches("/agents-other", []);
        expect(preload).toHaveBeenCalledOnce();
      } finally {
        preload.mockRestore();
      }
    },
  );
});

describe("contextualRailKind (w3/170)", () => {
  it("maps every contextual rail route and excludes environment create paths", () => {
    expect(contextualRailKind("/", {})).toBeNull();
    expect(
      contextualRailKind("/services/srv-1/deploys", { serviceId: "srv-1" }),
    ).toBe("service");
    expect(contextualRailKind("/static/srv-2", { serviceId: "srv-2" })).toBe(
      "service",
    );
    expect(
      contextualRailKind("/databases/dpg-1/logs", { databaseId: "dpg-1" }),
    ).toBe("database");
    expect(contextualRailKind("/keyvalue/red-1", { keyValueId: "red-1" })).toBe(
      "keyValue",
    );
    expect(
      contextualRailKind("/project/prj-1/settings", { projectId: "prj-1" }),
    ).toBe("project");
    expect(
      contextualRailKind("/project/prj-1/environment/evm-1/new", {
        projectId: "prj-1",
      }),
    ).toBeNull();
    expect(
      contextualRailKind("/blueprints/exs-1/syncs", { blueprintId: "exs-1" }),
    ).toBe("blueprint");
    expect(
      contextualRailKind("/sandbox-groups/sbg-1", { sandboxGroupId: "sbg-1" }),
    ).toBe("sandboxGroup");
  });
});

describe("createPreloadableRail (w3/170)", () => {
  it("keeps server-rendered markup intact through hydration once preloaded, never mounting the Suspense fallback", async () => {
    function SampleRail({ label }: { label: string }) {
      return <nav data-testid="sample-rail">{label}</nav>;
    }
    const loader = vi.fn(async () => SampleRail);

    // Server and client have separate module state: preload a fresh client
    // rail before hydrating the server's HTML (mirrors SSR + router.hydrate).
    const serverRail = createPreloadableRail(loader);
    await serverRail.preload();
    const html = renderToString(
      <Suspense fallback={<div data-testid="empty-fallback" />}>
        <serverRail.Component label="Dashboard orders-db Info Monitor" />
      </Suspense>,
    );
    expect(html).toContain("Dashboard orders-db Info Monitor");
    expect(html).not.toContain("empty-fallback");

    const clientRail = createPreloadableRail(loader);
    await clientRail.preload();
    expect(loader).toHaveBeenCalledTimes(2);
    const clientTree = (
      <Suspense fallback={<div data-testid="empty-fallback" />}>
        <clientRail.Component label="Dashboard orders-db Info Monitor" />
      </Suspense>
    );

    const container = document.createElement("div");
    container.innerHTML = html;
    document.body.appendChild(container);
    const ssrNav = container.querySelector('[data-testid="sample-rail"]');
    expect(ssrNav).not.toBeNull();

    let sawFallback = false;
    let sawEmpty = false;
    const observer = new MutationObserver(() => {
      if (container.querySelector('[data-testid="empty-fallback"]')) {
        sawFallback = true;
      }
      if (!container.textContent?.trim()) {
        sawEmpty = true;
      }
    });
    observer.observe(container, {
      childList: true,
      subtree: true,
      characterData: true,
    });

    const recovered: unknown[] = [];
    let root: ReturnType<typeof hydrateRoot> | undefined;
    try {
      await act(async () => {
        root = hydrateRoot(container, clientTree, {
          onRecoverableError: (err) => recovered.push(err),
        });
      });
      expect(sawFallback).toBe(false);
      expect(sawEmpty).toBe(false);
      expect(recovered).toEqual([]);
      // The exact SSR DOM node survived hydration in place.
      expect(container.querySelector('[data-testid="sample-rail"]')).toBe(
        ssrNav,
      );
      expect(container.textContent).toContain(
        "Dashboard orders-db Info Monitor",
      );
    } finally {
      observer.disconnect();
      act(() => root?.unmount());
      container.remove();
    }
  });

  it("retries after a transient chunk-load failure", async () => {
    function RecoveredRail() {
      return <span>recovered</span>;
    }
    let attempt = 0;
    const rail = createPreloadableRail(async () => {
      attempt++;
      if (attempt === 1) throw new Error("chunk network error");
      return RecoveredRail;
    });

    await expect(rail.preload()).rejects.toThrow("chunk network error");
    await expect(rail.preload()).resolves.toBeUndefined();
    expect(attempt).toBe(2);
  });
});

// w3-routine/322: a screen reader's list of landmarks offers the menu.
describe("the sidebar's navigation landmark", () => {
  const sidebars = [
    ["workspace", "/webhooks", "/webhooks", "Projects"],
    ["project", "/project/$projectId", "/project/prj-1", "Overview"],
    ["service", "/services/$serviceId", "/services/srv-1", "Deploys"],
  ] as const;

  it.each(sidebars)(
    "holds every link of the %s sidebar",
    async (_, routePath, href, link) => {
      render(<RouterProvider router={buildSidebarRouter(routePath, href)} />);
      await screen.findByRole("link", { name: link });

      const nav = screen.getByRole("navigation", { name: "Main menu" });
      expect(within(nav).getAllByRole("link")).toEqual(
        screen.getAllByRole("link"),
      );
      expect(
        within(nav).getByRole("separator", { name: "Resize sidebar" }),
      ).toBeInTheDocument();
    },
  );

  it.each(sidebars)(
    "holds every link of the %s sidebar in the phone's drawer",
    async (_, routePath, href, link) => {
      viewport.mobile = true;
      const router = buildSidebarRouter(routePath, href, <SidebarTrigger />);
      render(<RouterProvider router={router} />);

      await userEvent.click(
        await screen.findByRole("button", { name: "Toggle Sidebar" }),
      );
      await screen.findByRole("link", { name: link });
      const drawer = screen.getByRole("dialog", { name: "Sidebar" });
      const nav = within(drawer).getByRole("navigation", { name: "Main menu" });
      expect(within(nav).getAllByRole("link")).toEqual(
        screen.getAllByRole("link"),
      );
    },
  );
});

describe("DashboardSidebar hydration and client navigation (w3/170)", () => {
  it.each([
    {
      label: "service",
      routePath: "/services/$serviceId",
      href: "/services/srv-1",
      params: { serviceId: "srv-1" },
      expectedTexts: ["Dashboard", "api-prod", "Deploys"],
    },
    {
      label: "Postgres database",
      routePath: "/databases/$databaseId",
      href: "/databases/dpg-1",
      params: { databaseId: "dpg-1" },
      expectedTexts: ["Dashboard", "orders-db", "Info", "Logs"],
    },
    {
      label: "project",
      routePath: "/project/$projectId",
      href: "/project/prj-1",
      params: { projectId: "prj-1" },
      expectedTexts: ["Dashboard", "Core Platform", "Overview", "Settings"],
    },
  ])(
    "keeps the server-rendered $label rail intact through hydration without blanking",
    async ({ routePath, href, params, expectedTexts }) => {
      await preloadContextualRail(href, params);

      const ssrRouter = buildSidebarRouter(routePath, href);
      await ssrRouter.load();
      const html = renderToString(<RouterProvider router={ssrRouter} />);

      const container = document.createElement("div");
      container.innerHTML = html;
      document.body.appendChild(container);

      const ssrContent = container.querySelector(
        '[data-slot="sidebar-content"]',
      );
      expect(ssrContent).not.toBeNull();
      for (const text of expectedTexts) {
        expect(ssrContent?.textContent).toContain(text);
      }

      let sawEmptyContent = false;
      const observer = new MutationObserver(() => {
        const content = container.querySelector(
          '[data-slot="sidebar-content"]',
        );
        if (!content || !content.textContent?.trim()) {
          sawEmptyContent = true;
        }
      });
      observer.observe(container, {
        childList: true,
        subtree: true,
        characterData: true,
      });

      const clientRouter = buildSidebarRouter(routePath, href);
      await clientRouter.load();
      const recovered: unknown[] = [];
      let root: ReturnType<typeof hydrateRoot> | undefined;
      try {
        await act(async () => {
          root = hydrateRoot(
            container,
            <RouterProvider router={clientRouter} />,
            {
              onRecoverableError: (err) => recovered.push(err),
            },
          );
        });

        expect(sawEmptyContent).toBe(false);
        expect(recovered).toEqual([]);
        const hydratedContent = container.querySelector(
          '[data-slot="sidebar-content"]',
        );
        expect(hydratedContent).toBe(ssrContent);
        for (const text of expectedTexts) {
          expect(hydratedContent?.textContent).toContain(text);
        }
      } finally {
        observer.disconnect();
        act(() => root?.unmount());
        container.remove();
      }
    },
  );

  it("never leaves sidebar-content empty during a client navigation from / into a service with pendingMs: 0", async () => {
    let releaseLoader!: () => void;
    const loaderGate = new Promise<void>((resolve) => {
      releaseLoader = resolve;
    });

    const rootRoute = createRootRoute({
      beforeLoad: async ({ matches, location }) => {
        await preloadContextualRailForMatches(location.pathname, matches);
      },
      component: () => (
        <SidebarProvider defaultOpen>
          <DashboardSidebar />
          <Outlet />
        </SidebarProvider>
      ),
    });
    const indexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: () => <div data-testid="home-page">home</div>,
    });
    const serviceRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId",
      pendingMs: 0,
      pendingComponent: () => (
        <div data-testid="service-pending">loading frame</div>
      ),
      loader: async () => {
        await loaderGate;
        return { ready: true };
      },
      component: () => <div data-testid="service-ready">ready</div>,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([indexRoute, serviceRoute]),
      history: createMemoryHistory({ initialEntries: ["/"] }),
      context: { client: {} as never, session: null },
    });

    const { container } = render(<RouterProvider router={router} />);
    expect(await screen.findByText("Integrations")).toBeInTheDocument();

    const observed: string[] = [];
    const sample = () => {
      const text =
        container
          .querySelector('[data-slot="sidebar-content"]')
          ?.textContent?.trim() ?? "";
      observed.push(text);
    };
    sample();

    const observer = new MutationObserver(sample);
    observer.observe(container, {
      childList: true,
      subtree: true,
      characterData: true,
    });

    let navPromise: Promise<void>;
    await act(async () => {
      navPromise = router.navigate({
        to: "/services/$serviceId",
        params: { serviceId: "srv-1" },
      });
    });

    // Pending frame is mounted and the service rail is already populated.
    expect(await screen.findByTestId("service-pending")).toBeInTheDocument();
    expect(screen.getByText("api-prod")).toBeInTheDocument();

    await act(async () => {
      releaseLoader();
      await navPromise!;
    });
    expect(await screen.findByTestId("service-ready")).toBeInTheDocument();

    observer.disconnect();
    expect(observed.length).toBeGreaterThan(0);
    expect(observed.every((text) => text.length > 0)).toBe(true);
  });
});
