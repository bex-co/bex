import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ServiceDetailLayout } from "@/features/services/components/service-detail-layout";
import { ServiceComputePage } from "@/features/services/components/service-compute-page";
import { CronPlanPage } from "@/features/services/components/cron-plan-page";
import { SettingsSectionSkeleton } from "@/features/services/components/service-settings-skeleton";
import { ServiceCronPlanSkeleton } from "@/common/components/route-skeletons";
import { ServiceRedirectsPage } from "@/features/services/components/service-redirects-page";
import { ServiceHeadersPage } from "@/features/services/components/service-headers-page";
import { Route as DatabaseMetricsRoute } from "../databases.$databaseId.metrics";
import { Route as DatabaseRecoveryRoute } from "../databases.$databaseId.recovery";
import { Route as DatabaseAppsRoute } from "../databases.$databaseId.apps";
import { Route as KeyValueMetricsRoute } from "../keyvalue.$keyValueId.metrics";
import {
  renderDatabasePages,
  renderDatastorePendingFrame,
  renderKeyValuePages,
} from "@/test/datastore-pages";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import type { ServiceView } from "@/features/services/types";

// w3-routine/207: parent detail layouts emit the authoritative page-level <h2>
// for each tab above <Outlet />, so single-card child panels and their
// skeletons must not repeat the same heading as a <CardTitle> directly under it.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));
vi.mock("@/common/components/deferred-mount", () => ({
  DeferredMount: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock("@/features/workspaces/hooks/use-adopt-resource-workspace", () => ({
  useAdoptResourceWorkspace: () => false,
}));
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({
    session: { identity: { traits: { email: "qa@example.com" } } },
  }),
}));

const staticService: ServiceView = {
  id: "srv-static-1",
  name: "qa-static",
  type: "static_site",
  phase: "Running",
  suspended: false,
  plan: "free",
  routes: [{ type: "rewrite", source: "/*", destination: "/index.html" }],
  headers: [{ path: "/*", name: "X-Frame-Options", value: "DENY" }],
} as ServiceView;

let currentService: ServiceView = staticService;
let currentCachedType: string | null = "static_site";
const serviceReads = vi.fn();

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string, options: unknown) => {
    serviceReads(id, options);
    return {
      service: currentService,
      loading: false,
      error: undefined,
      refetch: vi.fn(async () => []),
    };
  },
}));
vi.mock("@/features/services/hooks/use-autoscaling", () => ({
  useAutoscaling: () => ({
    enabled: false,
    loading: false,
    saving: false,
    minInstances: 1,
    maxInstances: 3,
    targetCPUPercent: null,
    targetMemoryPercent: null,
    disabledCPUPercent: null,
    disabledMemoryPercent: null,
    metricsUnavailable: false,
    save: vi.fn(async () => true),
    disable: vi.fn(async () => true),
  }),
}));
vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => ({
    instanceTypes: [
      {
        id: "starter",
        planId: "0.5c-512mb",
        name: "Starter",
        cpu: "500m",
        memory: "512Mi",
        monthlyUsd: "5.25",
        available: true,
        unavailableReason: "",
      },
    ],
    loading: false,
    error: undefined,
    byID: () => undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-update-plan", () => ({
  useUpdatePlan: () => ({
    updatePlan: vi.fn(async () => ({ ok: true as const, deployId: null })),
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-scale-service", () => ({
  useScaleService: () => ({
    scaleService: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock("@/features/metrics/hooks/use-metrics", () => ({
  useMetrics: () => ({
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    degradedSources: [],
    error: undefined,
  }),
}));
vi.mock("@/features/metrics/hooks/use-month-to-date-bandwidth", () => ({
  useMonthToDateBandwidth: () => ({
    figures: null,
    degradedSources: [],
    loading: false,
    error: undefined,
  }),
}));
vi.mock("@/features/services/hooks/use-static-site", () => ({
  useStaticSiteMutations: () => ({
    setRoutes: vi.fn(async () => ({ ok: true, saved: [] })),
    setHeaders: vi.fn(async () => ({ ok: true, saved: [] })),
    setPublishPath: vi.fn(async () => true),
    busy: false,
  }),
}));
vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceType: () => currentCachedType,
  useCachedServiceSource: () => null,
  useCachedServiceName: () => currentService.name,
  useCachedRunsInstances: () => true,
  useCachedServiceShellAccess: () => false,
  useCachedFreeSpinDown: () => false,
  useCachedFreeMetricsCard: () => false,
  useCachedUpgradeDialog: () => false,
  useCachedLatestDeploy: () => null,
}));
vi.mock("@/features/services/components/service-detail-header", () => ({
  ServiceDetailHeader: ({ service }: { service: { name: string } }) => (
    <h1>{service.name}</h1>
  ),
  ServiceDetailHeaderSkeleton: () => <div data-testid="service-header-skel" />,
}));
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/deploys/hooks/use-latest-deploy", () => ({
  useLatestDeploy: () => ({ latestDeploy: null, loading: false }),
}));
vi.mock("@/features/deploys/hooks/use-deploy-scaling", () => ({
  useLatestDeployScaling: () => ({ scaling: null, loading: false }),
}));
vi.mock("@/common/hooks/use-missing-resource-context", () => ({
  useMissingServiceContext: () => ({ name: null, projectId: null, type: null }),
}));

vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: (id: string) => ({
    database: {
      id,
      name: "qa-pg",
      ownerId: "tea-1",
      status: "available",
      statusReasonCode: null,
      versionUpgradeAvailable: null,
      plan: "basic-1gb",
      version: "16",
      diskSizeGB: 10,
      createdAt: null,
      public: false,
      suspended: "not_suspended",
      highAvailabilityEnabled: false,
      readReplicas: [],
      databaseName: "orders",
      backupsEnabled: true,
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/databases/hooks/use-database-instance-types", () => ({
  useDatabaseInstanceTypes: () => ({ instanceTypes: [], error: undefined }),
}));
vi.mock("@/features/databases/hooks/use-database-storage", () => ({
  useDatabaseStorage: () => null,
}));
vi.mock("@/features/databases/components/insights-panel", () => ({
  InsightsPanel: () => <div data-testid="insights-stub" />,
}));
vi.mock("@/features/databases/hooks/use-recovery", () => ({
  useRecovery: () => ({
    info: {
      enabled: true,
      earliestRecoveryTime: "2026-12-01T00:00:00Z",
      latestRecoveryTime: "2026-12-07T00:00:00Z",
      backups: [],
      retention: null,
      recoveryPlans: [],
    },
    exports: [],
    exportInProgress: false,
    loading: false,
    error: undefined,
    exporting: false,
    recovering: false,
    createExport: vi.fn(),
    downloadExport: vi.fn(),
    downloadingExportId: null,
    recover: vi.fn(),
  }),
}));
vi.mock("@/features/databases/hooks/use-postgres-admin-apps", () => ({
  usePostgresAdminApps: () => ({
    apps: [
      {
        id: "pgadmin",
        name: "pgAdmin",
        plan: "starter",
        diskSizeGB: 1,
        monthlyUsd: "4.90",
        diskMonthlyUsd: "0.175",
        service: null,
      },
      {
        id: "pghero",
        name: "PgHero",
        plan: "free",
        diskSizeGB: null,
        monthlyUsd: "0.00",
        diskMonthlyUsd: null,
        service: null,
      },
    ],
    projectId: null,
    environmentId: null,
    loading: false,
    error: undefined,
    deploy: vi.fn(),
  }),
}));
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({ environments: [], loading: false }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: (id: string) => ({
    keyValue: {
      id,
      name: "qa-kv",
      ownerId: "tea-1",
      status: "available",
      plan: "starter",
      version: "8",
      createdAt: null,
      externalHost: null,
      public: false,
      suspended: false,
      region: null,
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-instance-types", () => ({
  useKeyValueInstanceTypes: () => ({ instanceTypes: [] }),
}));
vi.mock("@/features/metrics/hooks/use-datastore-metrics", () => ({
  useDatastoreMetrics: () => ({
    series: [],
    loading: false,
    unavailable: false,
    storeUnavailable: false,
    throttled: false,
    error: undefined,
    degradedSources: [],
  }),
}));
vi.mock("@/features/metrics/hooks/use-metrics-retention", () => ({
  useMetricsRetentionBound: () => undefined,
}));
// A Postgres's chart markers read its events through Apollo (w37/m969).
vi.mock("@/features/metrics/hooks/use-database-events", () => ({
  useDatabaseEvents: () => ({ events: [] }),
}));

const apolloClient = vi.hoisted(() => ({}));
vi.mock("@apollo/client/react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@apollo/client/react")>()),
  useApolloClient: () => apolloClient,
}));

async function renderStaticEdgeTab(
  tab: "redirects" | "headers",
  routePending = false,
) {
  const Page = tab === "redirects" ? ServiceRedirectsPage : ServiceHeadersPage;
  const root = createRootRoute();
  const layout = createRoute({
    getParentRoute: () => root,
    path: "/static/$serviceId",
    component: () => (
      <ServiceDetailLayout
        serviceId="srv-static-1"
        base="/static"
        routePending={routePending}
      />
    ),
  });
  const child = createRoute({
    getParentRoute: () => layout,
    path: `/${tab}`,
    component: () => <Page serviceId="srv-static-1" />,
  });
  const router = createRouter({
    routeTree: root.addChildren([layout.addChildren([child])]),
    history: createMemoryHistory({
      initialEntries: [`/static/srv-static-1/${tab}`],
    }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  return render(<RouterProvider router={router} />);
}

async function renderServiceDetailTab(
  service: ServiceView,
  tab: "compute" | "plan",
  routePending = false,
) {
  currentService = service;
  currentCachedType = service.type;
  const Page = tab === "compute" ? ServiceComputePage : CronPlanPage;
  const root = createRootRoute();
  const layout = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId",
    component: () => (
      <ServiceDetailLayout
        serviceId={service.id}
        base="/services"
        routePending={routePending}
      />
    ),
  });
  const child = createRoute({
    getParentRoute: () => layout,
    path: `/${tab}`,
    component: () => <Page serviceId={service.id} />,
  });
  const router = createRouter({
    routeTree: root.addChildren([layout.addChildren([child])]),
    history: createMemoryHistory({
      initialEntries: [`/services/${service.id}/${tab}`],
    }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  document.body.innerHTML = "";
  serviceReads.mockClear();
  currentService = staticService;
  currentCachedType = "static_site";
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
});

it("keeps Compute and the header on a single scaling-aware poll owner", async () => {
  const service = { ...staticService, type: "web_service", plan: "starter" };
  await renderServiceDetailTab(service, "compute");
  await screen.findByRole("heading", { level: 2, name: "Compute" });
  expect(serviceReads).toHaveBeenCalledWith(service.id, { trackScaling: true });
  expect(serviceReads).toHaveBeenCalledWith(service.id, { poll: false });
});

describe("detail tabs render their page heading once, not stacked with a duplicate CardTitle (w3-routine/207)", () => {
  it.each([
    ["redirects", "Redirects/Rewrites", "Redirects & rewrites"],
    ["headers", "Headers", "Response headers"],
  ] as const)(
    "/static/$serviceId/%s renders %s once in settled and pending states",
    async (tab, pageHeading, sectionHeading) => {
      const { container, unmount } = await renderStaticEdgeTab(tab, false);
      expect(await screen.findByText(sectionHeading)).toBeInTheDocument();
      expect(
        screen.getAllByRole("heading", { level: 2, name: pageHeading }),
      ).toHaveLength(1);
      expect(container.querySelector('[data-slot="card-title"]')).toBeNull();
      expect(container.querySelector('[data-slot="card-header"]')).toBeNull();
      unmount();

      const pending = await renderStaticEdgeTab(tab, true);
      expect(
        screen.getAllByRole("heading", { level: 2, name: pageHeading }),
      ).toHaveLength(1);
      expect(
        pending.container.querySelector('[data-slot="card-title"]'),
      ).toBeNull();
      expect(
        pending.container.querySelector('[data-slot="card-header"]'),
      ).toBeNull();
    },
  );

  it.each([
    [
      "/databases/dpg-1/metrics",
      "Metrics",
      1,
      { "/metrics": DatabaseMetricsRoute },
      "database" as const,
      () => screen.findByRole("combobox", { name: "Time range" }),
    ],
    [
      "/databases/dpg-1/recovery",
      "Recovery",
      2,
      { "/recovery": DatabaseRecoveryRoute },
      "database" as const,
      () => screen.findByRole("button", { name: "Restore to new instance" }),
    ],
    [
      "/databases/dpg-1/apps",
      "Apps",
      2,
      { "/apps": DatabaseAppsRoute },
      "database" as const,
      () => screen.findAllByRole("button", { name: "Deploy app" }),
    ],
  ])(
    "%s renders %s once in settled and pending states",
    async (href, heading, level, routes, kind, waitForSettled) => {
      await renderDatabasePages(routes, href);
      await waitForSettled();
      expect(
        screen.getAllByRole("heading", { level, name: heading }),
      ).toHaveLength(1);
      expect(stackedCardTitles()).toEqual([]);

      document.body.innerHTML = "";
      await renderDatastorePendingFrame(kind, href);
      await waitFor(() =>
        expect(
          screen.getAllByRole("heading", { level, name: heading }),
        ).toHaveLength(1),
      );
      expect(stackedCardTitles()).toEqual([]);
    },
  );

  it("/keyvalue/$keyValueId/metrics renders Metrics once in settled and pending states", async () => {
    await renderKeyValuePages(
      { "/metrics": KeyValueMetricsRoute },
      "/keyvalue/red-1/metrics",
    );
    await screen.findByRole("combobox", { name: "Time range" });
    expect(
      screen.getAllByRole("heading", { level: 1, name: "Metrics" }),
    ).toHaveLength(1);
    expect(stackedCardTitles()).toEqual([]);

    document.body.innerHTML = "";
    await renderDatastorePendingFrame("keyValue", "/keyvalue/red-1/metrics");
    await waitFor(() =>
      expect(
        screen.getAllByRole("heading", { level: 1, name: "Metrics" }),
      ).toHaveLength(1),
    );
    expect(stackedCardTitles()).toEqual([]);
  });
});

/**
 * The page's card titles that could stack under its heading: a datastore's
 * Metrics page adds Render's Network Metrics card (w6/m868), a card of its own
 * under the panel, not a second page heading.
 */
function stackedCardTitles() {
  return [...document.querySelectorAll('[data-slot="card-title"]')]
    .map((el) => el.textContent)
    .filter((title) => title !== "Network Metrics");
}

describe("service Compute tab renders Compute once above Compute plan, while Cron Job keeps Compute (w3-routine/208)", () => {
  const h2Texts = (root: ParentNode) =>
    [...root.querySelectorAll("h2")].map((h) => h.textContent);

  it.each(["web_service", "private_service", "background_worker"] as const)(
    "/services/$serviceId/compute for %s renders Compute once and Compute plan on the first card in settled and pending states",
    async (type) => {
      const service = {
        id: "srv-comp-1",
        name: "hello-go",
        type,
        phase: "Running",
        suspended: false,
        plan: "starter",
        replicas: 1,
      } as ServiceView;

      const settled = await renderServiceDetailTab(service, "compute", false);
      await screen.findByText("Manual Scaling");
      expect(h2Texts(settled.container)).toEqual([
        "Compute",
        "Compute plan",
        "Autoscaling",
        "Manual Scaling",
        "Recent Metrics",
      ]);
      expect(
        settled.container.querySelector('[data-slot="card-title"]'),
      ).toHaveTextContent("Compute plan");
      settled.unmount();

      const pending = await renderServiceDetailTab(service, "compute", true);
      expect(h2Texts(pending.container)).toEqual([
        "Compute",
        "Compute plan",
        "Autoscaling",
        "Manual Scaling",
        "Recent Metrics",
      ]);
      expect(
        pending.container.querySelector('[data-slot="card-title"]'),
      ).toHaveTextContent("Compute plan");
    },
  );

  it("keeps Compute as the card title on Cron Job /services/$serviceId/plan in settled and pending states", async () => {
    const cron = {
      id: "srv-cron-1",
      name: "nightly",
      type: "cron_job",
      phase: "Running",
      suspended: false,
      plan: "starter",
    } as ServiceView;

    const settled = await renderServiceDetailTab(cron, "plan", false);
    await screen.findByRole("radiogroup", { name: "Compute plan" });
    expect(h2Texts(settled.container)).toEqual(["Compute"]);
    expect(
      settled.container.querySelector('[data-slot="card-title"]'),
    ).toHaveTextContent("Compute");
    settled.unmount();

    const pending = render(<ServiceCronPlanSkeleton currentPlan="starter" />);
    expect(h2Texts(pending.container)).toEqual(["Compute"]);
    expect(
      pending.container.querySelector('[data-slot="card-title"]'),
    ).toHaveTextContent("Compute");
  });

  it("keeps Compute as the card title on Cron Job Settings pending skeleton", () => {
    const { container } = render(
      <SettingsSectionSkeleton
        section="compute"
        service={{ type: "cron_job", plan: "starter" }}
      />,
    );
    expect(
      container.querySelector('[data-slot="card-title"]'),
    ).toHaveTextContent("Compute");
  });
});
