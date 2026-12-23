import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { useEffect } from "react";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { ServiceDetailLayout } from "@/features/services/components/service-detail-layout";
import { ServiceLogsPage } from "@/features/services/components/service-logs-page";
import type { ServiceView } from "@/features/services/types";
import type { UseServerResult } from "@/features/services/hooks/use-server";
import type { CachedServiceSource } from "@/features/services/hooks/use-cached-service-type";
import type { InstanceTypeView } from "@/features/services/hooks/use-instance-types";
import { useLatestDeploy } from "@/features/deploys/hooks/use-latest-deploy";
import { useLatestDeployScaling } from "@/features/deploys/hooks/use-deploy-scaling";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  LOGS_REASON,
  billingCapabilities,
  contributorCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";

// The layout reads useServer for the header and drives lifecycle.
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
// What the cache says of the service's source while its read is in flight.
const cachedSource: { value: CachedServiceSource | null } = { value: null };
// The type the cache holds, which the frame at a bare service URL lands on.
const cachedType: { value: string | null } = { value: null };
// The not-found page reads the missing service's cached name over Apollo.
vi.mock("@/common/hooks/use-missing-resource-context", () => ({
  useMissingServiceContext: () => ({ name: null, projectId: null, type: null }),
}));
vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceType: () => cachedType.value,
  useCachedServiceSource: () => cachedSource.value,
  useCachedServiceName: () => null,
  useCachedRunsInstances: () => null,
  useCachedServiceShellAccess: () => null,
  // The cached read the frame's spin-down notice follows (w4/m727).
  useCachedFreeSpinDown: () => serverState.service?.plan === "free",
  // And the one the Metrics frame's Free card follows (w4/m728).
  useCachedFreeMetricsCard: () => serverState.service?.plan === "free",
  // And the one the Disk frame's upgrade dialog follows (w1/m693).
  useCachedUpgradeDialog: () => serverState.service?.plan === "free",
  // And the latest deploy the header's frame lays out (w1/168).
  useCachedLatestDeploy: () => null,
}));

vi.mock("@/features/capabilities/hooks/use-resource-actions", async () => {
  const { mockAllowedResourceActions } =
    await import("@/test/mocks/resource-actions");
  return mockAllowedResourceActions("app");
});

vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("@apollo/client/react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@apollo/client/react")>();
  return {
    ...actual,
    useApolloClient: () => ({
      query: vi.fn().mockResolvedValue({
        data: {
          serverActions: [
            {
              action: "suspend",
              outcome: "allowed",
              reason: null,
              precondition: null,
            },
            {
              action: "resume",
              outcome: "allowed",
              reason: null,
              precondition: null,
            },
          ],
          deployActions: [
            {
              action: "deploy",
              outcome: "allowed",
              reason: null,
              precondition: null,
            },
          ],
        },
      }),
    }),
  };
});

// The shared topbar's service switcher reads sibling services and project /
// environment context. This routing test has no ApolloProvider, so keep those
// navigation hooks aligned with the mocked service state above.
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: serverState.service ? [serverState.service] : [],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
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
// A deploy's page adds its crumb, whose menu reads the recent deploys (w1/165).
vi.mock("@/features/deploys/hooks/use-recent-deploy-ids", () => ({
  useRecentDeployIds: () => ({
    deployIds: [],
    loading: false,
    error: undefined,
    retry: vi.fn(),
  }),
}));
const NO_LATEST_DEPLOY = { deploy: null, loading: false, error: undefined };
vi.mock("@/features/deploys/hooks/use-latest-deploy", () => ({
  useLatestDeploy: vi.fn(() => NO_LATEST_DEPLOY),
}));
// The header's Instances fact (w1/168) reads over Apollo: stub it too.
vi.mock(
  "@/features/deploys/hooks/use-deploy-scaling",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/deploys/hooks/use-deploy-scaling")
    >()),
    useLatestDeployScaling: vi.fn(() => null),
  }),
);
const run = vi.fn();
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({ pending: null, run }),
}));

// (The service sidebar — w1/m45's resource-scoped nav that replaced the tab
// strip — reads the same useServer hook as the shell, mocked above, so the
// two agree on whether the service exists by construction.)

// The header's instance-type chip + Manual Deploy button both go through Apollo;
// stub them at the hook boundary so this routing test needs no ApolloProvider.
const STARTER: InstanceTypeView = {
  id: "starter",
  name: "Starter",
  cpu: "500m",
  memory: "512Mi",
  monthlyUsd: "4.90",
  available: true,
  unavailableReason: "",
};
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({
    instanceTypes: [STARTER],
    loading: false,
    error: undefined,
    byID: (id: string | null | undefined) =>
      id === "starter" ? STARTER : undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-trigger-deploy", () => ({
  useTriggerDeploy: () => ({
    deploying: false,
    trigger: vi.fn(),
    restart: vi.fn(),
  }),
}));
vi.mock("@/features/services/hooks/use-auto-deploy", () => ({
  useAutoDeploy: () => ({ setAutoDeploy: vi.fn(), busy: false }),
}));

// The Logs tab's data layer hits Apollo + SSE; this routing test only cares
// that the viewer mounts under the shared chrome, so stub both to empty.
vi.mock("@/features/logs/hooks/use-log-history", () => ({
  useLogHistory: () => ({
    lines: [],
    loading: false,
    error: undefined,
    storeUnavailable: false,
  }),
}));
vi.mock("@/features/logs/hooks/use-live-logs", () => ({
  useLiveLogs: () => ({ lines: [], status: "idle" }),
  useNewLogsWatch: () => ({ available: false, dismiss: () => undefined }),
}));
// The Logs tab reads the running instances for SSH into instance (w3/m528).
vi.mock("@/features/services/hooks/use-service-instances", () => ({
  useServiceInstances: () => ({
    instances: [],
    loading: false,
    refetch: () => undefined,
  }),
}));
// The plan's log window (w9/m389) is its own query; this route test has no
// ApolloProvider, so the range picker stays unbounded.
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
  useRequestLogsLocked: () => false,
}));
// The filter bar's dropdowns discover values over Apollo — stub so this routing
// test needs no ApolloProvider.
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useLogLabelDiscovery: () => ({ values: [], resolved: false }),
  useLogLabelValues: () => [],
}));
vi.mock("@/features/logs/hooks/use-verified-domains", () => ({
  useVerifiedDomains: () => undefined,
}));

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "app",
    name: "app",
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://app.onbex.co",
    createdAt: "2026-01-01T00:00:00Z",
    replicas: 1,
    revision: "r1",
    plan: "starter",
    ...overrides,
  } as ServiceView;
}

// Rebuilds the real layout + the Logs child as a router rooted at `initialPath`,
// mirroring the generated nesting (every tab lives under the
// `/services/$serviceId` layout). The other tabs are file routes that read
// their own params over Apollo, so they mount here as stand-ins: whether the
// service header shows is the layout's decision, made from the path alone.
function renderAt(initialPath: string) {
  const rootRoute = createRootRoute();
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>services home</div>,
  });
  const layoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId",
    component: () => <ServiceDetailLayout serviceId="app" />,
  });
  const logsRoute = createRoute({
    getParentRoute: () => layoutRoute,
    path: "logs",
    component: () => <ServiceLogsPage serviceId="app" />,
  });
  const standIns = [
    "events",
    "settings",
    "env",
    "deploys",
    "metrics",
    "shell",
    "deploys/$deployId",
    "deploys/$deployId/rollback",
  ].map((path) =>
    createRoute({
      getParentRoute: () => layoutRoute,
      path,
      component: () => <p>{`${path} page`}</p>,
    }),
  );
  const staticLayoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/static/$serviceId",
    component: () => <ServiceDetailLayout serviceId="app" base="/static" />,
  });
  const staticStandIns = ["metrics", "settings"].map((path) =>
    createRoute({
      getParentRoute: () => staticLayoutRoute,
      path,
      component: () => <p>{`static ${path} page`}</p>,
    }),
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      homeRoute,
      layoutRoute.addChildren([logsRoute, ...standIns]),
      staticLayoutRoute.addChildren(staticStandIns),
    ]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  serverState.service = svc();
  serverState.loading = false;
  serverState.error = undefined;
  serverState.refetch = vi.fn(async () => []);
  cachedSource.value = null;
  cachedType.value = null;
  run.mockReset();
});

// w4/m236: the parent route's pending frame must never mount the live tab
// page. The probe child stands in for a tab page (Metrics in production): it
// records mounts and renders the heading whose duplication was the symptom.
const probeMounts: string[] = [];
function ProbeTab() {
  useEffect(() => {
    probeMounts.push("mount");
    return () => {
      probeMounts.push("unmount");
    };
  }, []);
  return <h2>Application Metrics</h2>;
}

function renderPendingAt(initialPath: string) {
  let resolveLoader: (value: unknown) => void = () => {};
  const loaderPending = new Promise((resolve) => {
    resolveLoader = resolve;
  });
  const rootRoute = createRootRoute();
  const layoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId",
    component: () => <ServiceDetailLayout serviceId="app" />,
    // The routes' real shape: a dedicated pending frame (layout with
    // routePending) at 0ms while the title loader runs.
    pendingComponent: () => (
      <ServiceDetailLayout serviceId="app" routePending />
    ),
    pendingMs: 0,
    loader: () => loaderPending,
  });
  const metricsRoute = createRoute({
    getParentRoute: () => layoutRoute,
    path: "metrics",
    component: ProbeTab,
  });
  // The Deploys tab's real id, "/services/$serviceId/deploys/".
  const deploysRoute = createRoute({
    getParentRoute: () => layoutRoute,
    path: "deploys",
  });
  const deploysIndexRoute = createRoute({
    getParentRoute: () => deploysRoute,
    path: "/",
    component: ProbeTab,
  });
  const eventsRoute = createRoute({
    getParentRoute: () => layoutRoute,
    path: "events",
    component: ProbeTab,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      layoutRoute.addChildren([
        metricsRoute,
        deploysRoute.addChildren([deploysIndexRoute]),
        eventsRoute,
      ]),
    ]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return { router, resolveLoader };
}

// w9/m621: Render's role table gives the Billing role no "View service
// events", which is where Render's deploys live, so the header's latest-deploy
// badge neither shows nor reads for it. A Viewer sees it as an Admin does.
describe("service header's latest deploy per role (w9/m621)", () => {
  beforeEach(() => {
    vi.mocked(useLatestDeploy).mockClear();
    vi.mocked(useLatestDeploy).mockImplementation(
      (_serviceId, { skip = false } = {}) => ({
        deploy: skip ? null : { id: "dep-1", status: "live" },
        loading: false,
        error: undefined,
      }),
    );
  });
  afterEach(() => {
    vi.mocked(useLatestDeploy).mockImplementation(() => NO_LATEST_DEPLOY);
    vi.mocked(useLatestDeployScaling).mockReturnValue(null);
  });

  it("a Billing member gets no badge, and the read is skipped", async () => {
    vi.mocked(useCapabilities).mockReturnValue(billingCapabilities());
    renderAt("/services/app/settings");

    expect(
      await screen.findByRole("heading", { name: "app" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Latest deploy")).not.toBeInTheDocument();
    expect(useLatestDeploy).toHaveBeenCalledWith("app", { skip: true });
    expect(useLatestDeploy).not.toHaveBeenCalledWith("app", { skip: false });
  });

  it("a Viewer sees the latest deploy", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    renderAt("/services/app/settings");

    expect(await screen.findByText("Latest deploy")).toBeInTheDocument();
    expect(useLatestDeploy).toHaveBeenCalledWith("app", { skip: false });
  });

  // w1/168: the layout hands the header its latest deploy's count, which it
  // reads for that deploy.
  it("counts the latest deploy's instances beside its badge", async () => {
    vi.mocked(useLatestDeployScaling).mockReturnValue({
      deployed: 1,
      total: 2,
    });
    renderAt("/services/app/settings");

    expect(await screen.findByText("1 / 2")).toBeInTheDocument();
    expect(screen.getByText("Instances:")).toBeInTheDocument();
    expect(vi.mocked(useLatestDeployScaling).mock.lastCall?.[2]).toEqual({
      id: "dep-1",
      status: "live",
    });
  });
});

// w9/145: Render's role table gives neither a Viewer nor a Billing member
// "View service logs"; a Contributor has it. A denied deep link keeps the
// tab's heading over the role's reason, and the viewer never mounts.
describe("service Logs tab per role (w9/145)", () => {
  it.each([
    ["a Viewer", viewerCapabilities],
    ["a Billing member", billingCapabilities],
  ])(
    "%s gets the role's reason, and no log viewer",
    async (_, capabilities) => {
      vi.mocked(useCapabilities).mockReturnValue(capabilities());
      renderAt("/services/app/logs");

      expect(await screen.findByText(LOGS_REASON)).toBeVisible();
      expect(screen.getByRole("heading", { name: "Logs" })).toBeInTheDocument();
      expect(
        screen.queryByPlaceholderText("Search logs"),
      ).not.toBeInTheDocument();
    },
  );

  it("a Contributor reads the logs", async () => {
    vi.mocked(useCapabilities).mockReturnValue(contributorCapabilities());
    renderAt("/services/app/logs");

    expect(await screen.findByPlaceholderText("Search logs")).toBeVisible();
    expect(screen.queryByText(LOGS_REASON)).not.toBeInTheDocument();
  });
});

describe("service-detail layout routing", () => {
  it("renders the Logs viewer tab at /services/$serviceId/logs under the shared chrome", async () => {
    renderAt("/services/app/logs");

    // the viewer's filter bar (search box) marks the logs tab as rendered
    const search = await screen.findByPlaceholderText("Search logs");
    expect(search).toBeInTheDocument();
    // …under the tab's heading, in the page's scroll container, beside the
    // service's sidebar nav (w1/m45), which sits outside it.
    const heading = screen.getByRole("heading", { name: "Logs" });
    const scrollContainer = heading.closest(".overflow-auto");
    expect(scrollContainer).toContainElement(search);
    const eventsLink = await screen.findByRole("link", { name: "Events" });
    expect(scrollContainer).not.toContainElement(eventsLink);
  });

  it("draws the service header above a tab, in the tab's scroll container", async () => {
    renderAt("/services/app/settings");

    expect(await screen.findByText("settings page")).toBeInTheDocument();
    // the header shows the name, type, and live URL
    const heading = screen.getByRole("heading", { name: "app" });
    expect(screen.getByText("Web Service")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "https://app.onbex.co" }),
    ).toHaveAttribute("href", "https://app.onbex.co");
    // The service header and tab content share one scroll container, so the
    // header scrolls away instead of staying frozen above it.
    const scrollContainer = heading.closest(".overflow-auto");
    expect(scrollContainer).toContainElement(screen.getByText("settings page"));
  });

  // w3/106: Render's service and cron layouts pass `hideResourceHeader` on
  // Logs, Metrics and Shell and on a deploy's page (walked signed in
  // 2026-11-25), so those tools get the page's full height. The sidebar and
  // the breadcrumb still name the service.
  // w3-routine/228: when the resource header (which owns the sole `<h1>`) is
  // hidden, the tab heading promotes from `<h2>` to `<h1>` so each full-height
  // page keeps a single `<h1>` landmark.
  it.each([
    ["Logs", "/services/app/logs", "Logs", "web_service"],
    ["Metrics", "/services/app/metrics", "Metrics", "web_service"],
    ["Shell", "/services/app/shell", "Shell", "web_service"],
    ["Static site Metrics", "/static/app/metrics", "Metrics", "static_site"],
    ["a deploy's page", "/services/app/deploys/dep-1", null, "web_service"],
  ])("%s has no service header", async (_, path, tabHeading, serviceType) => {
    serverState.service = svc({ type: serviceType });
    renderAt(path);

    expect(
      await screen.findByRole("link", { name: "Events" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "app" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Web Service")).not.toBeInTheDocument();
    expect(screen.queryByText("Static Site")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Manual Deploy/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("navigation", { name: "Breadcrumbs" }),
    ).toHaveTextContent("app");
    if (tabHeading) {
      const h1s = screen.getAllByRole("heading", { level: 1 });
      expect(h1s).toHaveLength(1);
      expect(h1s[0]).toHaveTextContent(tabHeading);
      expect(
        screen.queryByRole("heading", { level: 2, name: tabHeading }),
      ).toBeNull();
    } else {
      expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
      expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
    }
    // Nothing reads the header's Instances fact (w1/168) without a header.
    expect(vi.mocked(useLatestDeployScaling).mock.lastCall?.[3]).toBe(false);
  });

  it.each([
    ["Events", "/services/app/events", "Events", "web_service", "Web Service"],
    [
      "Deploys",
      "/services/app/deploys",
      "Deploys",
      "web_service",
      "Web Service",
    ],
    [
      "Environment",
      "/services/app/env",
      "Environment",
      "web_service",
      "Web Service",
    ],
    [
      "Settings",
      "/services/app/settings",
      "Settings",
      "web_service",
      "Web Service",
    ],
    [
      "Static site Settings",
      "/static/app/settings",
      "Settings",
      "static_site",
      "Static Site",
    ],
  ])(
    "%s keeps the service header",
    async (_, path, tabHeading, serviceType, typeLabel) => {
      serverState.service = svc({ type: serviceType });
      renderAt(path);

      expect(
        await screen.findByRole("heading", { level: 1, name: "app" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("heading", { level: 2, name: tabHeading }),
      ).toBeInTheDocument();
      expect(screen.getByText(typeLabel)).toBeInTheDocument();
      // The header's Instances fact (w1/168) is read for it.
      expect(vi.mocked(useLatestDeployScaling).mock.lastCall?.[3]).toBe(true);
    },
  );

  it("leaves document-title ownership with the parent route head", async () => {
    serverState.service = svc({ id: "app", name: "friendly" });
    document.title = "route-owned title";
    renderAt("/services/app/settings");

    expect(
      await screen.findByRole("heading", { name: "friendly" }),
    ).toBeInTheDocument();
    expect(document.title).toBe("route-owned title");
  });

  it("keeps Events directly reachable in the Render tab set, with no Overview tab", async () => {
    renderAt("/services/app/logs");

    // Events remains a direct sibling even though the service root now lands
    // on Deploys (pinned by service-root-redirect.test.ts).
    const tabs = await screen.findAllByRole("link");
    const names = tabs.map((el) => el.textContent);
    expect(names).not.toContain("Overview");
    expect(await screen.findByRole("link", { name: "Events" })).toHaveAttribute(
      "href",
      "/services/app/events",
    );
    expect(screen.getByRole("link", { name: "Logs" })).toHaveAttribute(
      "href",
      "/services/app/logs",
    );
  });

  // w3/m706: Render's "Service not found" in place of every tab at once.
  it("draws Service not found in place of any tab for an unknown service id", async () => {
    serverState.service = null;
    serverState.loading = false;
    const router = renderAt("/services/app/logs");

    // the shell draws the state above every tab — no service chrome, no
    // outlet, and never a child tab borrowing another service's data
    expect(
      await screen.findByRole("heading", { name: "Service not found" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/services/app/logs");
    expect(screen.queryByText("services home")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Events" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByPlaceholderText("Search logs"),
    ).not.toBeInTheDocument();
  });

  it("never mounts the tab page inside the pending frame (w4/m236)", async () => {
    probeMounts.length = 0;
    const { resolveLoader } = renderPendingAt("/services/app/metrics");

    // While the parent loader is pending, the frame is chrome + skeleton:
    // the tab page has not mounted at all (the pre-fix pending copy rendered
    // the layout's <Outlet/>, streaming a second live copy of the page into
    // the SSR shell that hydration left behind as a dead duplicate).
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 50));
    });
    expect(screen.queryByText("Application Metrics")).not.toBeInTheDocument();
    expect(probeMounts).toEqual([]);

    await act(async () => {
      resolveLoader({});
    });
    expect(await screen.findByText("Application Metrics")).toBeInTheDocument();
    expect(screen.getAllByText("Application Metrics")).toHaveLength(1);
    expect(probeMounts).toEqual(["mount"]);
  });

  // w10/m375, w35/m1083: the pending frame on Deploys mirrors the ready page's
  // manual-only banner for unreachable repos, and shows no banner when the
  // owner simply turned Auto-Deploy Off on a covered repo.
  it.each([
    ["unavailable", true],
    ["github_app", false],
  ] as const)(
    "the pending frame on Deploys mirrors the manual-only banner (pushDeliveryMethod %s: banner %s)",
    async (pushDeliveryMethod, banner) => {
      probeMounts.length = 0;
      serverState.service = svc({
        repo: "https://github.com/acme/app",
        branch: "main",
        autoDeploy: false,
        pushDeliveryMethod,
      });
      const { resolveLoader } = renderPendingAt("/services/app/deploys");

      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      // Still the layout's frame: its header is the skeleton, the tab unmounted.
      expect(
        document.querySelector('[data-skeleton-region="service-header"]'),
      ).not.toBeNull();
      expect(probeMounts).toEqual([]);
      const tab = document.querySelector('[data-skeleton-region="active-tab"]');
      expect(
        tab?.querySelector('[data-route-skeleton="deploys-list"]'),
      ).not.toBeNull();
      const shown = tab?.querySelector(
        '[data-testid="auto-deploy-off-banner"]',
      );
      if (banner) {
        expect(shown).toHaveTextContent("Deploys are manual");
        expect(shown?.querySelector("a")).toBeNull();
      } else {
        expect(shown).toBeNull();
      }

      await act(async () => {
        resolveLoader({});
      });
    },
  );

  // w4/m727: the frame on Events and Deploys opens on the spin-down notice
  // the ready page opens on for a Free web service, so the tab does not
  // shift when the title loader resolves.
  it.each([
    ["/services/app/events", "service-events", "free", true],
    ["/services/app/deploys", "deploys-list", "free", true],
    ["/services/app/events", "service-events", "starter", false],
    ["/services/app/deploys", "deploys-list", "starter", false],
  ])(
    "the pending frame on %s mirrors the page's spin-down notice (plan %s: %s)",
    async (path, frame, plan, shown) => {
      probeMounts.length = 0;
      serverState.service = svc({ plan });
      const { resolveLoader } = renderPendingAt(path);

      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      expect(probeMounts).toEqual([]);
      const tab = document.querySelector('[data-skeleton-region="active-tab"]');
      expect(
        tab?.querySelector(`[data-route-skeleton="${frame}"]`),
      ).not.toBeNull();
      const notice = tab?.querySelector('[data-free-notice="spin-down"]');
      if (shown) {
        expect(notice?.querySelector("a")).toHaveAttribute(
          "href",
          "/services/app/compute",
        );
      } else {
        expect(notice).toBeNull();
      }

      await act(async () => {
        resolveLoader({});
      });
    },
  );

  // w4/m727: a click from a list opens the bare service URL, whose frame
  // previews the tab it lands on. It names that tab as the ready page does,
  // so the tab below, a Free service's spin-down notice first, stays put
  // (production, 2026-12-01: it dropped 52px when Deploys replaced it).
  it.each([
    [null, "free", "Deploys", "deploys-list", true],
    ["web_service", "starter", "Deploys", "deploys-list", false],
    ["cron_job", "starter", "Runs", "cron-runs", false],
  ])(
    "the pending frame at the bare URL names its landing tab (cached type %s, plan %s: %s)",
    async (type, plan, heading, frame, notice) => {
      probeMounts.length = 0;
      cachedType.value = type;
      serverState.service = svc({ plan });
      const { resolveLoader } = renderPendingAt("/services/app");

      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      const tab = document.querySelector('[data-skeleton-region="active-tab"]');
      expect(tab?.querySelector("h2")).toHaveTextContent(heading);
      expect(
        tab?.querySelector(`[data-route-skeleton="${frame}"]`),
      ).not.toBeNull();
      expect(
        tab?.querySelector('[data-free-notice="spin-down"]') !== null,
      ).toBe(notice);

      await act(async () => {
        resolveLoader({});
      });
    },
  );

  // w4/m728: the frame on Metrics draws the Free card under Outbound
  // Bandwidth where the ready page does, and a paid service's frame keeps its
  // Application card.
  it.each([
    ["free", "free-application-metrics", "application-metrics"],
    ["starter", "application-metrics", "free-application-metrics"],
  ])(
    "the pending frame on Metrics follows the cached plan (%s)",
    async (plan, present, absent) => {
      probeMounts.length = 0;
      serverState.service = svc({ plan });
      const { resolveLoader } = renderPendingAt("/services/app/metrics");

      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      expect(probeMounts).toEqual([]);
      const frame = document.querySelector(
        '[data-skeleton-region="active-tab"] [data-route-skeleton="service-metrics"]',
      );
      expect(
        frame?.querySelector(`[data-skeleton-region="${present}"]`),
      ).not.toBeNull();
      expect(
        frame?.querySelector(`[data-skeleton-region="${absent}"]`),
      ).toBeNull();
      if (plan === "free") {
        expect(
          frame?.querySelector('a[href="/services/app/compute"]'),
        ).toHaveTextContent("Upgrade");
      }

      await act(async () => {
        resolveLoader({});
      });
    },
  );

  // w3/094: the header's second row wraps, and an image-backed service has
  // no repository item, so at 1024 its row is a line shorter than a Git
  // service's. The pending frame draws the items the cache says the ready
  // header will, and a Git service's when nothing cached has said.
  it.each([
    ["nothing cached", null, ["repository"]],
    [
      "an image-backed service",
      {
        repository: false,
        registryCredential: false,
        cron: false,
        suspendedNotice: null,
      },
      [],
    ],
    [
      "an image pulled with a registry credential",
      {
        repository: false,
        registryCredential: true,
        cron: false,
        suspendedNotice: null,
      },
      ["registry-credential"],
    ],
    [
      "a Git service",
      {
        repository: true,
        registryCredential: false,
        cron: false,
        suspendedNotice: null,
      },
      ["repository"],
    ],
  ])(
    "the pending header draws the source items of %s",
    async (_, source, items) => {
      cachedSource.value = source;
      const { resolveLoader } = renderPendingAt("/services/app/deploys");

      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      const header = document.querySelector(
        '[data-skeleton-region="service-header"]',
      );
      expect(header).not.toBeNull();
      const drawn = Array.from(
        header!.querySelectorAll(
          '[data-skeleton-item="repository"], [data-skeleton-item="registry-credential"]',
        ),
        (item) => item.getAttribute("data-skeleton-item"),
      );
      expect(drawn).toEqual(items);

      await act(async () => {
        resolveLoader({});
      });
    },
  );

  // w3/112: the frame lays the row's items out in the cached words, so the
  // row wraps where the ready one does (at 640 the URL wraps under the
  // repository).
  it("the pending header lays out the cached repository, branch and URL", async () => {
    cachedSource.value = {
      repository: true,
      registryCredential: false,
      cron: false,
      suspendedNotice: null,
      id: "app",
      repo: "https://github.com/bex-co/hello-go.git",
      branch: "main",
      url: "https://app.onbex.co",
    };
    const { resolveLoader } = renderPendingAt("/services/app/deploys");

    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 50));
    });
    const header = document.querySelector(
      '[data-skeleton-region="service-header"]',
    )!;
    expect(
      header.querySelector('[data-skeleton-item="repository"]'),
    ).toHaveTextContent("github.com · bex-co / hello-gomain");
    expect(
      header.querySelector('[data-skeleton-item="service-url"]'),
    ).toHaveTextContent("https://app.onbex.co");

    await act(async () => {
      resolveLoader({});
    });
  });

  // w3/106: the pending frame of a page with no service header draws no
  // header frame either, so the tab's skeleton starts where its page will.
  it("the pending frame on Metrics has no header frame, and the ready page no header", async () => {
    probeMounts.length = 0;
    const { resolveLoader } = renderPendingAt("/services/app/metrics");

    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 50));
    });
    expect(probeMounts).toEqual([]);
    expect(
      document.querySelector('[data-skeleton-region="active-tab"]'),
    ).not.toBeNull();
    expect(
      document.querySelector('[data-skeleton-region="service-header"]'),
    ).toBeNull();
    expect(
      screen.getByRole("heading", { level: 1, name: "Metrics" }),
    ).toBeVisible();

    await act(async () => {
      resolveLoader({});
    });
    expect(await screen.findByText("Application Metrics")).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "app" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1, name: "Metrics" }),
    ).toBeVisible();
  });

  it("draws An error occurred instead of not found when the service query fails", async () => {
    serverState.service = null;
    serverState.loading = false;
    serverState.error = new Error("Cannot query field ipAllowList");
    renderAt("/services/app/logs");

    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/could not be loaded\./)).toBeInTheDocument();
    expect(screen.queryByText("Service not found")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Events" }),
    ).not.toBeInTheDocument();
  });

  // w35/m1083: Render's Auto-Deploy disabled banner rides the service header
  // (`Lye` / `xye`): shown on Deploys, Events, Environment and Settings, and
  // omitted on Logs, Metrics, Shell and the deploy detail / rollback pages.
  it.each([
    ["/services/app/deploys", true, "deploys page"],
    ["/services/app/events", true, "events page"],
    ["/services/app/env", true, "env page"],
    ["/services/app/settings", true, "settings page"],
    ["/services/app/logs", false, "Logs"],
    ["/services/app/metrics", false, "metrics page"],
    ["/services/app/shell", false, "shell page"],
    ["/services/app/deploys/dep-1", false, "deploys/$deployId page"],
    [
      "/services/app/deploys/dep-1/rollback",
      false,
      "deploys/$deployId/rollback page",
    ],
  ])(
    "after a rollback, %s shows the Auto-Deploy disabled banner: %s",
    async (path, expected, marker) => {
      serverState.service = svc({
        autoDeploy: false,
        autoDeployDisabledReason: "rollback",
      });
      renderAt(path);

      if (expected) {
        const banner = await screen.findByTestId("auto-deploy-disabled-banner");
        expect(banner).toHaveTextContent(
          "Auto-Deploy has been disabled to prevent accidental deploys.",
        );
        expect(banner).toHaveTextContent(
          "This service was rolled back to a previous deploy.",
        );
      } else {
        if (marker === "Logs") {
          await screen.findByRole("heading", { level: 1, name: "Logs" });
        } else {
          await screen.findByText(marker);
        }
        expect(screen.queryByTestId("auto-deploy-disabled-banner")).toBeNull();
      }
    },
  );
});
