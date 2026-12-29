import { SERVICE_TYPE_CREATE_PATHS } from "@/features/services/lib/create-context";
import { render, waitFor, within } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import type { ComponentProps, ComponentType } from "react";
import { describe, expect, it, vi } from "vitest";
import en from "@/i18n/resources-en";
import { viewerCapabilities } from "@/test/mocks/capabilities";
import { memoryStorage } from "@/test/mocks/storage";
import {
  AccountSettingsPageSkeleton,
  BlueprintCreatePageSkeleton,
  BlueprintResourceTableFrame,
  BlueprintResourcesSkeleton,
  BlueprintSettingsSkeleton,
  BlueprintSyncsSkeleton,
  DatabaseAppsSkeleton,
  DatabasePlanSkeleton,
  DatabaseRecoverySkeleton,
  DatastoreLogsSkeleton,
  EnvGroupsListPageSkeleton,
  KeyValueInfoSkeleton,
  KeyValuePlanSkeleton,
  NotificationsPageSkeleton,
  OverviewPopulatedSkeleton,
  ProjectEnvironmentSectionSkeleton,
  ProjectOverviewPageSkeleton,
  ServiceComputeSkeleton,
  ServiceCreatePageSkeleton,
  ServiceLogsSkeleton,
  ServiceRouteContentSkeleton,
  ServiceSettingsSkeleton,
  StaticEdgeRulesSkeleton,
  WebhookCreatePageSkeleton,
  WebhookSettingsSkeleton,
} from "@/common/components/route-skeletons";
import { BillingPageSkeleton } from "@/features/usage/components/billing-page-skeleton";
import { DatabaseInfoSkeleton } from "@/features/databases/components/database-info-skeleton";
import {
  DatabaseCreatePageSkeleton,
  KeyValueCreatePageSkeleton,
} from "@/common/components/datastore-create-skeletons";
import { EnvGroupDetailContentSkeleton } from "@/features/env-groups/components/env-group-detail-skeleton";
import { ServiceEnvironmentSkeleton } from "@/features/services/components/service-environment-skeleton";
import { NETWORK_FILTER_CLASS } from "@/features/metrics/lib/network-filters";
import {
  DatabaseMetricsSkeleton,
  DatastoreMetricsSkeleton,
} from "@/features/metrics/components/datastore-metrics-skeleton";
import { ServiceMetricsSkeleton } from "@/features/services/components/service-metrics-skeleton";
import { ServiceShellSkeleton } from "@/features/services/components/service-shell-skeleton";
import { WorkspaceSettingsPageSkeleton } from "@/features/workspaces/components/workspace-settings-skeleton";
import { AuthWidgetSkeleton } from "@/common/components/auth-route-skeletons";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import { useCachedGitConnected } from "@/features/git/hooks/use-cached-git-connected";
import { CreateSwitch, SwitchSkeleton } from "@/common/components/create-form";
import { Switch } from "@/common/components/ui/switch";
import {
  useCachedDatabasePlans,
  useCachedKeyValuePlans,
} from "@/common/hooks/use-cached-datastore-plans";
import type { DatabaseInstanceTypeView } from "@/features/databases/types";
import type { KeyValueInstanceTypeView } from "@/features/keyvalue/types";
import { Route as EnvironmentDatabaseRoute } from "@/routes/project.$projectId_.environment.$environmentId.new.database";
import { Route as EnvironmentKeyValueRoute } from "@/routes/project.$projectId_.environment.$environmentId.new.redis";
import { Route as DatabaseCreateRoute } from "@/routes/new.database";
import { Route as KeyValueCreateRoute } from "@/routes/new.redis";

// The Settings frame's Team row reads the root route's session (w7/095), and
// several frames here render without a router.
// The Settings frame reads the service's cached action decisions through
// Apollo, which these tests do not render; services.$serviceId.settings.test.tsx
// covers the no-permission cards.
vi.mock("@/features/services/hooks/use-no-permission-card", () => ({
  useNoPermissionCard: () => () => null,
}));
vi.mock("@/common/hooks/use-root-context", () => ({
  useRootContext: () => ({ session: null }),
}));

function regions(container: HTMLElement): string[] {
  return [...container.querySelectorAll<HTMLElement>("[data-skeleton-region]")]
    .map((element) => element.dataset.skeletonRegion)
    .filter((name): name is string => Boolean(name));
}

function renderServiceCreateSkeleton(path: string) {
  const rootRoute = createRootRoute();
  // The type is the path, Render's create URLs (/web/new …).
  const createRouteNodes = Object.values(SERVICE_TYPE_CREATE_PATHS).map(
    (createPath) =>
      createRoute({
        getParentRoute: () => rootRoute,
        path: createPath,
        component: ServiceCreatePageSkeleton,
      }),
  );
  const router = createRouter({
    routeTree: rootRoute.addChildren(createRouteNodes),
    history: createMemoryHistory({ initialEntries: [path] }),
    context: {},
  });
  return render(<RouterProvider router={router} />);
}

function renderServiceRootSkeleton(
  base: "/services" | "/static",
  serviceType: string | null = null,
) {
  const rootRoute = createRootRoute({ component: Outlet });
  const resourceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: base === "/services" ? "/services/$serviceId" : "/static/$serviceId",
    component: Outlet,
  });
  const indexRoute = createRoute({
    getParentRoute: () => resourceRoute,
    path: "/",
    component: () => (
      <ServiceRouteContentSkeleton base={base} serviceType={serviceType} />
    ),
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([resourceRoute.addChildren([indexRoute])]),
    history: createMemoryHistory({ initialEntries: [`${base}/srv-1`] }),
    context: {},
  });
  return render(<RouterProvider router={router} />);
}

function renderServiceTabParentSkeleton(
  serviceType: string | null,
  tab: "compute" | "disk" | "metrics" | "shell" | "shell/$instance" = "compute",
  props: Partial<ComponentProps<typeof ServiceRouteContentSkeleton>> = {},
) {
  const rootRoute = createRootRoute({ component: Outlet });
  const resourceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId",
    component: () => (
      <ServiceRouteContentSkeleton
        base="/services"
        serviceType={serviceType}
        {...props}
      />
    ),
  });
  const computeRoute = createRoute({
    getParentRoute: () => resourceRoute,
    path: `/${tab}`,
    component: () => null,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      resourceRoute.addChildren([computeRoute]),
    ]),
    history: createMemoryHistory({
      initialEntries: [`/services/srv-1/${tab.replace("$instance", "lqtnn")}`],
    }),
    context: {},
  });
  return render(<RouterProvider router={router} />);
}

describe("route-shaped skeleton geometry (w5/m79)", () => {
  it.each([
    [
      <EnvGroupsListPageSkeleton key="env-groups" />,
      "env-groups-list",
      ["page-header", "search", "env-groups-table"],
    ],
    [
      <ServiceLogsSkeleton key="logs" />,
      "service-logs",
      ["log-filters", "log-panel"],
    ],
    [
      <DatastoreLogsSkeleton key="datastore-logs" />,
      "datastore-logs",
      ["log-filters", "log-lines"],
    ],
    [
      <BlueprintCreatePageSkeleton key="blueprint-create" />,
      "blueprint-create",
      ["page-header", "source-picker", "settings", "preview", "actions"],
    ],
    [
      <WebhookCreatePageSkeleton key="webhook-create" />,
      "webhook-create",
      ["page-header", "identity", "events", "status", "actions"],
    ],
    [
      <WebhookSettingsSkeleton key="webhook-settings" />,
      "webhook-settings",
      ["settings-general", "settings-events", "danger-zone"],
    ],
    [
      <StaticEdgeRulesSkeleton key="edge-rules" />,
      "static-edge-rules",
      ["rules-editor"],
    ],
    // A Postgres database's pages (w3/m641), as the manifest lists them.
    [
      <DatabaseInfoSkeleton key="database-info" />,
      "database-info",
      [
        "metadata",
        "connection",
        "credential-rotation",
        "networking",
        "sql-console",
        "danger-zone",
      ],
    ],
    [
      <DatabasePlanSkeleton key="database-plan" />,
      "database-plan",
      ["plan", "high-availability"],
    ],
    [<DatabaseAppsSkeleton key="database-apps" />, "database-apps", ["apps"]],
    [
      <DatabaseRecoverySkeleton key="database-recovery" />,
      "database-recovery",
      ["recovery"],
    ],
    // A Key Value instance's Info page (w3/m649), as the manifest lists it.
    [
      <KeyValueInfoSkeleton key="keyvalue-info" />,
      "keyvalue-info",
      [
        "metadata",
        "maxmemory-policy",
        "persistence-mode",
        "plan",
        "connection",
        "networking",
        "danger-zone",
      ],
    ],
    // A Key Value instance's standalone plan chooser (w3/127).
    [<KeyValuePlanSkeleton key="keyvalue-plan" />, "keyvalue-plan", ["plan"]],
    // A Blueprint's pages (w3/m677), as the manifest lists them.
    [
      <BlueprintResourcesSkeleton key="blueprint-resources" />,
      "blueprint-resources",
      ["resources"],
    ],
    [
      <BlueprintSyncsSkeleton key="blueprint-syncs" />,
      "blueprint-syncs",
      ["sync-history"],
    ],
    [
      <BlueprintSettingsSkeleton key="blueprint-settings" />,
      "blueprint-settings",
      ["settings", "details", "manifest", "validation", "disconnect"],
    ],
  ])("renders the %s contract", (component, shape, expectedRegions) => {
    const { container, unmount } = render(component);
    const frame = container.querySelector<HTMLElement>(
      `[data-route-skeleton="${shape}"]`,
    );
    expect(frame).not.toBeNull();
    for (const region of expectedRegions) {
      expect(regions(frame!)).toContain(region);
    }
    unmount();
  });

  it("previews the create source picker's search, connection control, and repository list", async () => {
    // A connected workspace: the loader's cached connections list one.
    vi.mocked(useCachedGitConnected).mockReturnValue(true);
    const { container } = renderServiceCreateSkeleton("/web/new");
    await waitFor(() =>
      expect(
        container.querySelector('[data-skeleton-region="source-toolbar"]'),
      ).not.toBeNull(),
    );
    const toolbar = container.querySelector<HTMLElement>(
      '[data-skeleton-region="source-toolbar"]',
    );
    const repositories = container.querySelector<HTMLElement>(
      '[data-skeleton-region="source-repositories"]',
    );

    // The picker's own shape: the search and the accounts button on one row,
    // over the repository list's fixed box (the frame the picker itself shows
    // while its repositories load).
    expect(toolbar).not.toBeNull();
    expect(toolbar).toHaveClass("flex", "flex-wrap");
    expect(toolbar?.children).toHaveLength(2);
    const list = repositories?.querySelector("[data-repo-list]");
    expect(list).toHaveClass("h-52", "sm:h-[17rem]");
    expect(list).toHaveAttribute("aria-busy", "true");
  });

  // w9/082: the Team region is TeamPanel's own structure (static header,
  // Invite action, search, table header, one member-shaped row), so it
  // neither grows nor pops in on load. Leave workspace is the caller's own
  // row's menu since w10/m1107, so no danger-zone card stands for it.
  it("draws the Settings Team card in its loaded shape", () => {
    const { container, unmount } = render(<WorkspaceSettingsPageSkeleton />);
    const team = container.querySelector('[data-skeleton-region="team"]')!;
    const card = team.querySelector('[data-testid="team-panel-skeleton"]')!;
    expect(card).not.toBeNull();
    expect(card.querySelector("[data-slot=card-title]")).toHaveTextContent(
      "Team",
    );
    expect(card.querySelector("[data-slot=card-action]")).toHaveTextContent(
      "Invite",
    );
    expect(
      card.querySelectorAll("[data-skeleton-region=member-row]"),
    ).toHaveLength(1);
    expect(
      container.querySelector('[data-testid="leave-workspace-skeleton"]'),
    ).toBeNull();
    unmount();
  });

  // w3/155: Workspace Settings no longer holds Inbound IP Rules (moved to
  // `/network-access`), so its skeleton omits that region between Build
  // Pipeline and Team.
  it("omits Inbound IP Rules from Workspace Settings' skeleton", () => {
    const { container, unmount } = render(<WorkspaceSettingsPageSkeleton />);
    const order = regions(container).filter((name) =>
      ["build-pipeline", "inbound-ip-rules", "team"].includes(name),
    );
    expect(order).toEqual(["build-pipeline", "team"]);
    expect(
      container.querySelector('[data-skeleton-region="inbound-ip-rules"]'),
    ).toBeNull();
    unmount();
  });

  it.each([[<ServiceSettingsSkeleton key="service" />, 10]])(
    "keeps long-page section navigation at narrow and wide breakpoints",
    (component, count) => {
      const { container, unmount } = render(component);
      const nav = container.querySelector<HTMLElement>(
        '[data-skeleton-region="section-navigation"]',
      );

      expect(nav).not.toBeNull();
      expect(nav).toHaveClass("sticky", "@4xl/page:col-start-2");
      expect(nav).toHaveClass("min-w-0");
      expect(nav).not.toHaveClass("max-w-full");
      expect(nav).not.toHaveClass("hidden");
      const rows = nav!.querySelectorAll('[data-slot="skeleton"]');
      expect(rows).toHaveLength(count);
      // A rail row is a link's 36px (its text and py-2), not a 32px pill (w3/104).
      for (const row of rows) expect(row).toHaveClass("@4xl/page:h-9");
      unmount();
    },
  );

  // A repo-backed service's Source opens its Build card, as Render's Build
  // section opens with Source (w3-routine/241): no Source card of its own.
  it("opens a repo-backed service's Build card with its Source and Branch rows", () => {
    const { container } = render(<ServiceSettingsSkeleton />);
    expect(
      container.querySelector('[data-skeleton-region="source"]'),
    ).toBeNull();
    const content = container.querySelector(
      '[data-skeleton-region="build"] > [data-slot="card"] [data-slot="card-content"]',
    );
    expect(
      [...(content?.children ?? [])]
        .slice(0, 3)
        .map((row) => row.getAttribute("data-skeleton-row")),
    ).toEqual(["source", "branch", "editable-field"]);
    const source = content?.querySelector('[data-skeleton-row="source"]');
    expect(source).toHaveTextContent("Source");
    expect(source).toHaveTextContent("The build source for your Web Service");
    expect(source).toHaveTextContent("github.com · example / app");
    // Edit, touch-responsive like the ready row's button.
    expect(source?.querySelector(".invisible.h-8")).toHaveClass(
      "max-lg:h-11",
      "pointer-coarse:h-11",
    );
    expect(
      content?.querySelector('[data-skeleton-row="branch"]'),
    ).toHaveTextContent("Branchmain");
  });

  it("matches the compact ready-state Source card instead of an editable form", () => {
    const { container } = render(
      <ServiceSettingsSkeleton
        service={{ type: "web_service", repo: null, buildSourceId: "bds-1" }}
      />,
    );
    const source = container.querySelector<HTMLElement>(
      '[data-skeleton-region="source"]',
    );
    const fields = source?.querySelector<HTMLElement>(
      '[data-skeleton-region="source-fields"]',
    );

    expect(fields).not.toBeNull();
    expect(fields).toHaveClass("grid", "sm:grid-cols-2", "text-sm");
    expect(fields?.children).toHaveLength(2);
    expect(fields?.querySelector(".h-9")).toBeNull();
    const heading = source?.querySelector('[data-slot="card-header"]');
    // Edit sits in the header's action slot as a touch-responsive ReservedButton.
    expect(
      heading?.querySelector('[data-slot="card-action"] .invisible'),
    ).toHaveClass("h-8", "max-lg:h-11", "pointer-coarse:h-11");
    expect(
      heading?.querySelector('[data-slot="card-title"] .invisible'),
    ).toHaveTextContent("Build");
    const description = heading?.querySelector(
      '[data-slot="card-description"]',
    );
    expect(description).toHaveClass("relative");
    expect(description?.querySelector("span")).toHaveClass("invisible");
    expect(description?.querySelector("span")).toHaveTextContent(
      "The build source for your Web Service",
    );
    expect(description?.querySelector('[data-slot="skeleton"]')).toHaveClass(
      "absolute",
      "inset-0",
    );
  });

  it("reserves Credential in place of Branch for a known image source", () => {
    const { container } = render(
      <ServiceSettingsSkeleton service={{ type: "web_service", repo: null }} />,
    );
    const fields = container.querySelector(
      '[data-skeleton-region="source-fields"]',
    );
    const description = container.querySelector(
      '[data-skeleton-region="source"] [data-slot="card-description"] span',
    );
    expect(description).toHaveClass("invisible");
    expect(description).toHaveTextContent(
      "The image source for your Web Service",
    );
    expect(fields?.children).toHaveLength(2);
    expect(fields?.children[1]).toHaveTextContent("Credential");
    expect(fields?.children[1]).toHaveTextContent("No credentials");
    expect(fields?.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(4);
  });

  // Build and Deploy are two sections, as on Render (w1/m1125): an image
  // service previews its Image and Deploy, a repo-backed one its Build and
  // Deploy.
  it.each([
    ["an image", null, ["source", "deploy"]],
    ["a repo-backed", "https://github.com/acme/app", ["build", "deploy"]],
  ])("previews %s service's own Deploy section", (_, repo, regions) => {
    const { container } = render(
      <ServiceSettingsSkeleton service={{ type: "web_service", repo }} />,
    );
    const drawn = [
      ...container.querySelectorAll<HTMLElement>(
        "[data-skeleton-frame] > div > [data-skeleton-region]",
      ),
    ].map((region) => region.dataset.skeletonRegion);
    const start = drawn.indexOf(regions[0]);
    expect(drawn.slice(start, start + 2)).toEqual(regions);
  });

  it("reserves the Docker Build Context Directory row in a Dockerfile build's Build card (w8/m128)", () => {
    const buildCard = (runtime: string) => {
      const { container } = render(
        <ServiceSettingsSkeleton
          service={{
            type: "web_service",
            repo: "https://github.com/acme/app",
            runtime,
            builder: runtime === "docker" ? "dockerfile" : "native",
          }}
        />,
      );
      const card = container.querySelector(
        '[data-skeleton-region="build"] > [data-slot="card"]',
      );
      const rows = [
        ...(card?.querySelectorAll('[data-skeleton-row="editable-field"]') ??
          []),
      ];
      return {
        text: rows.map((row) => row.textContent).join("\n"),
        editableRows: rows.length,
      };
    };
    const docker = buildCard("docker");
    expect(docker.text).toContain("Dockerfile Path");
    expect(docker.text).toContain("Docker Build Context Directory");
    expect(docker.text).not.toContain("Build Command");
    expect(docker.editableRows).toBe(3);

    const native = buildCard("node");
    expect(native.text).toContain("Build Command");
    expect(native.text).not.toContain("Dockerfile Path");
    expect(native.text).not.toContain("Docker Build Context Directory");
    expect(native.editableRows).toBe(2);
  });

  // w3/067: each Account Settings section is its real heading over the frames
  // its cards draw while they load, not generic cards that grow on arrival.
  it("draws every Account Settings section from its cards' own loading frames", () => {
    const { container, unmount } = render(<AccountSettingsPageSkeleton />);
    const section = (name: string) =>
      container.querySelector<HTMLElement>(`[data-skeleton-region="${name}"]`)!;
    const frames = (name: string) =>
      [
        ...section(name).querySelectorAll<HTMLElement>(
          ":scope > [data-testid]",
        ),
      ].map((element) => element.dataset.testid);

    expect(
      [
        "account",
        "appearance",
        "integrations",
        "access",
        "security",
        "danger-zone",
      ].map((name) => section(name).querySelector("h2")?.textContent),
    ).toEqual([
      "Account",
      "Appearance",
      "Integrations",
      "Access credentials",
      "Security",
      "Danger zone",
    ]);
    // The Kratos flow's six cards, in the order Ory draws them, each with Ory's
    // own title reserved.
    expect(frames("account")).toEqual([
      "account-settings-flow-skeleton",
      // Render's Avatar row after the profile (w1/m648).
      "account-avatar-card-skeleton",
    ]);
    const cards = [
      ...section("account").querySelectorAll<HTMLElement>("[data-ory-group]"),
    ];
    expect(cards.map((card) => card.dataset.oryGroup)).toEqual([
      "profile",
      "password",
      "oidc",
      "lookup_secret",
      "webauthn",
      "totp",
    ]);
    expect(cards[0]).toHaveTextContent("Profile Settings");
    expect(cards[5]).toHaveTextContent("Authenticator App");
    // Render's Appearance (w3/m528, w3/m531): the card's three rows.
    expect(frames("appearance")).toEqual(["appearance-card-skeleton"]);
    expect(section("appearance")).toHaveTextContent("Dashboard Theme");
    expect(section("appearance")).toHaveTextContent("Log Explorer Theme");
    expect(section("appearance")).toHaveTextContent("High Contrast Mode");
    expect(frames("integrations")).toEqual(["connect-github-card-skeleton"]);
    expect(
      section("integrations").querySelector(
        '[data-testid="git-connections-skeleton"]',
      ),
    ).not.toBeNull();
    expect(frames("access")).toEqual([
      "api-keys-panel-skeleton",
      "ssh-keys-panel-skeleton",
    ]);
    expect(frames("security")).toEqual([
      "connected-agents-panel-skeleton",
      "active-sessions-panel-skeleton",
    ]);
    expect(
      section("security").querySelectorAll('[data-testid="panel-table-frame"]'),
    ).toHaveLength(2);
    expect(
      section("security").querySelector(
        '[data-testid="current-session-placeholder"]',
      ),
    ).not.toBeNull();
    expect(frames("danger-zone")).toEqual(["account-deletion-skeleton"]);
    unmount();
  });

  it.each([
    // The test setup grants every capability, so the pending rail adds Build
    // Pipeline (billing managers', w6/m309) and Audit Logs (reserved until the
    // role loads) to the every-member sections (w3/m305), Google login
    // (w7/m465) among them; Inbound IP Rules moved to `/network-access`
    // (w3/155). The Danger Zone link is every caller's, as Render's Delete
    // Workspace is (w10/074), so the setup's one workspace has 11 rail links.
    [
      <WorkspaceSettingsPageSkeleton key="workspace" />,
      "workspace-settings",
      11,
    ],
    [<AccountSettingsPageSkeleton key="account" />, "account-settings", 6],
    // Billing email joined the Billing page's rail in w6/m627, billing info
    // in w6/m628.
    [<BillingPageSkeleton key="billing" />, "billing", 9],
    [<NotificationsPageSkeleton key="notifications" />, "notifications", 3],
  ])(
    "renders %s pending through the settings page frame, with its real rail",
    (component, shape, links) => {
      const { container, unmount } = render(component);
      const frame = container.querySelector<HTMLElement>(
        `[data-route-skeleton="${shape}"]`,
      );
      expect(frame).toHaveAttribute("data-page-scroll");
      // The ready page's own heading and navigation, not bars standing in.
      expect(
        frame!.querySelector('[data-skeleton-region="page-header"] h1'),
      ).not.toBeNull();
      const rail = frame!.querySelector<HTMLElement>(
        '[data-skeleton-region="navigation"]',
      );
      expect(rail).toHaveClass("sticky", "@4xl/page:col-start-2");
      expect(rail!.querySelectorAll("nav a[href^='#']")).toHaveLength(links);
      unmount();
    },
  );

  // Render's create template (create-form.tsx): rows in the standard-width
  // frame, the ready page's action bar pinned in the frame's footer.
  it.each([
    [<BlueprintCreatePageSkeleton key="blueprint" />, "blueprint-create"],
    [<KeyValueCreatePageSkeleton key="keyvalue" />, "keyvalue-create"],
    [<DatabaseCreatePageSkeleton key="database" />, "database-create"],
  ])(
    "lays the %s rows out in the standard frame above the pinned action bar",
    (component, shape) => {
      const { container, unmount } = render(component);
      const frame = container.querySelector<HTMLElement>(
        `[data-route-skeleton="${shape}"]`,
      );
      expect(frame?.querySelector(".max-w-5xl")).not.toBeNull();
      expect(
        frame!.querySelector('[data-skeleton-region="page-header"] h1')
          ?.textContent,
      ).not.toBe("");
      const footer = frame!.querySelector(
        '[data-skeleton-region="page-footer"]',
      );
      expect(footer).toHaveClass("sticky");
      expect(
        footer!.querySelector('[data-skeleton-region="actions"] button'),
      ).toBeDisabled();
      unmount();
    },
  );

  // w4/m727: Free is the plan New Postgres opens on, so its frame carries
  // Render's Free note above the plan rows, where the ready form puts it.
  it("draws New Postgres's Free note above the plan rows", () => {
    const { container, unmount } = render(<DatabaseCreatePageSkeleton />);
    const picker = container.querySelector(
      '[data-skeleton-region="plan-picker"]',
    );
    const rows = picker?.querySelector('[aria-hidden="true"]');
    expect(rows?.previousElementSibling).toHaveTextContent(
      "Free databases expire after 30 days and are intended for testing and prototyping.",
    );
    unmount();
  });

  // w1/182: once the loader's catalog read lands, the frames reserve what the
  // preselected plan (the catalog's first) puts in three rows that wrap at
  // 390 px. Production's first Postgres plan is Free: a fixed 1 GB disk, no
  // high availability.
  const POSTGRES_PLAN: DatabaseInstanceTypeView = {
    id: "free",
    name: "Free",
    cpu: "100m",
    memory: "256Mi",
    storageGB: 1,
    maxStorageGB: 1,
    supportsDiskAutoscaling: false,
    supportsConnectionPooling: false,
    maxReadReplicas: 0,
    readReplicaMinStorageGB: 10,
    supportsHighAvailability: false,
    monthlyUsd: "0.00",
    storageMonthlyUsdPerGB: "0.00",
  };
  const PAID_POSTGRES_PLAN: DatabaseInstanceTypeView = {
    ...POSTGRES_PLAN,
    id: "1c-2g",
    name: "1c-2g",
    cpu: "1",
    memory: "2Gi",
    storageGB: 10,
    maxStorageGB: 16384,
    supportsHighAvailability: true,
    monthlyUsd: "28.00",
    storageMonthlyUsdPerGB: "0.21",
  };
  function databaseFrameRows() {
    const { container, unmount } = render(<DatabaseCreatePageSkeleton />);
    const region = (name: string) =>
      container.querySelector<HTMLElement>(`[data-skeleton-region="${name}"]`)!;
    return {
      picker: region("plan-picker"),
      storage: region("storage"),
      ha: region("high-availability"),
      total: region("monthly-total"),
      footer: region("actions"),
      unmount,
    };
  }

  it("reserves New Postgres's fixed-disk sentence and HA reason from the read catalog", () => {
    vi.mocked(useCachedDatabasePlans).mockReturnValue([
      POSTGRES_PLAN,
      PAID_POSTGRES_PLAN,
    ]);
    const { picker, storage, ha, unmount } = databaseFrameRows();
    expect(storage).toHaveTextContent(
      "This plan includes a fixed 1 GB disk. Choose a larger plan to set storage yourself.",
    );
    expect(storage.querySelector(".h-11.w-40")).toBeNull();
    expect(ha).toHaveTextContent(
      "Free does not offer high availability. Choose a plan with at least 1 CPU.",
    );
    expect(ha.querySelector(".w-3\\/4")).toBeNull();
    expect(picker).toHaveTextContent("Free databases expire after 30 days");
    unmount();
  });

  it("draws the size input and no reason for a preselected plan that grows and offers HA", () => {
    vi.mocked(useCachedDatabasePlans).mockReturnValue([PAID_POSTGRES_PLAN]);
    const { picker, storage, ha, unmount } = databaseFrameRows();
    expect(storage.querySelector(".h-11.w-40")).not.toBeNull();
    expect(storage).not.toHaveTextContent("fixed");
    expect(ha).not.toHaveTextContent("does not offer");
    expect(ha.querySelector(".w-3\\/4")).toBeNull();
    expect(picker).not.toHaveTextContent("Free databases expire");
    unmount();
  });

  // w3-routine/286: the frame prices the form as it opens, its storage empty and
  // high availability off, with the page's own lines, inkless.
  it("reserves the price New Postgres opens with from the read catalog", () => {
    vi.mocked(useCachedDatabasePlans).mockReturnValue([PAID_POSTGRES_PLAN]);
    const { storage, ha, total, footer, unmount } = databaseFrameRows();
    const lines = [...total.querySelectorAll("li")];
    expect(lines.map((line) => line.textContent)).toEqual([
      "Compute 1c-2g$28.00/month",
      "Storage 10 GB$2.10/month",
      "Total$30.10/month",
    ]);
    for (const line of lines) {
      for (const part of line.children) {
        expect(part.firstElementChild).toHaveClass("invisible");
      }
    }
    expect(storage).toHaveTextContent("$2.10/month");
    expect(ha).toHaveTextContent("$28.00/month");
    expect(footer).toHaveTextContent("$30.10/month1 CPU2 GB RAM10 GB Storage");
    // Inkless: nothing to focus or click.
    expect(
      within(footer).queryByRole("button", { name: /Storage/ }),
    ).toBeNull();
    unmount();
  });

  it("holds the Storage input's and the HA reason's line until the catalog is read", () => {
    const { storage, ha, unmount } = databaseFrameRows();
    expect(storage.querySelector(".h-11.w-40")).not.toBeNull();
    expect(storage).not.toHaveTextContent("fixed");
    expect(ha.querySelector(".w-3\\/4")).not.toBeNull();
    unmount();
  });

  // At 390 px the ready Switch's inline 20 px box, with a reason under it,
  // sets the High Availability row's height: the frame's switch is that box.
  it("draws a Switch row's control as the ready Switch's own inline box", () => {
    const box = (element: Element) =>
      ["inline-flex", "h-5", "w-9", "shrink-0", "items-center", "border-2"]
        .filter((name) => element.classList.contains(name))
        .join(" ");
    const ready = render(<Switch />);
    const readySwitch = ready.container.querySelector('[data-slot="switch"]')!;
    const frame = render(<SwitchSkeleton />);
    const pending = frame.container.firstElementChild!;
    expect(box(pending)).toBe(box(readySwitch));
    expect(box(pending)).toBe(
      "inline-flex h-5 w-9 shrink-0 items-center border-2",
    );
    // The thumb, which gives the inline box its baseline.
    expect(pending.firstElementChild).toHaveClass("block", "size-4");
    expect(readySwitch.firstElementChild).toHaveClass("block", "h-4", "w-4");
  });

  it("reserves each Key Value plan row's connections from the read catalog", () => {
    const tier = (
      id: string,
      name: string,
      memory: string,
      connectionLimit: number,
      monthlyUsd: string,
    ): KeyValueInstanceTypeView => ({
      id,
      name,
      cpu: "100m",
      memory,
      storageGB: 0,
      monthlyUsd,
      connectionLimit,
      available: true,
      unavailableReason: "",
    });
    const plans = [
      tier("free", "Free", "25Mi", 50, "0.00"),
      tier("starter", "Starter", "256Mi", 250, "7.00"),
      tier("standard", "Standard", "1Gi", 1000, "14.00"),
      tier("3g", "3 GB", "3Gi", 3000, "42.00"),
      tier("pro", "Pro", "5Gi", 5000, "70.00"),
      tier("pro_plus", "Pro Plus", "10Gi", 10000, "140.00"),
    ];
    const rowsText = () => {
      const { container, unmount } = render(<KeyValueCreatePageSkeleton />);
      const list = container.querySelector(
        '[data-skeleton-region="plan-picker"] [aria-hidden="true"]',
      )!;
      const rows = [...list.children].map((row) => row.textContent);
      unmount();
      return rows;
    };
    // Before the read: bars only, four rows and the Show all plans button.
    expect(rowsText()).toEqual(["", "", "", "", ""]);
    vi.mocked(useCachedKeyValuePlans).mockReturnValue(plans);
    expect(rowsText()).toEqual([
      "0.1 CPU25 MB RAM50 connections$0.00/month",
      "0.1 CPU256 MB RAM250 connections$7.00/month",
      "0.1 CPU1 GB RAM1,000 connections$14.00/month",
      "0.1 CPU3 GB RAM3,000 connections$42.00/month",
      "",
    ]);
  });

  // w1/190: both forms open with Submit held by the name, and at 390 px that
  // reason wraps under the plan's price, so the frame's pinned bar reserves
  // both, with the preselected plan's words once the loader's catalog lands.
  it.each([
    [
      "Postgres",
      () => <DatabaseCreatePageSkeleton />,
      () => vi.mocked(useCachedDatabasePlans).mockReturnValue([POSTGRES_PLAN]),
      "$0.00/month0.1 CPU256 MB RAM",
    ],
    [
      "Key Value",
      () => <KeyValueCreatePageSkeleton />,
      () =>
        vi.mocked(useCachedKeyValuePlans).mockReturnValue([
          {
            id: "free",
            name: "Free",
            cpu: "100m",
            memory: "25Mi",
            storageGB: 0,
            monthlyUsd: "0.00",
            connectionLimit: 50,
            available: true,
            unavailableReason: "",
          },
        ]),
      "$0.00/month0.1 CPU25 MB RAM",
    ],
  ])(
    "reserves the %s bar's plan summary and opening reason",
    (_name, frame, readCatalog, summary) => {
      const barRow = () => {
        const { container, unmount } = render(frame());
        const row = container.querySelector(
          '[data-skeleton-region="actions"] .gap-y-0\\.5',
        )!;
        const boxes = [...row.children].map((box) => ({
          text: box.textContent,
          loading: box.querySelector(".w-60") !== null,
        }));
        unmount();
        return boxes;
      };
      // Before the read: the ready bar's own loading place for the price.
      expect(barRow()).toEqual([
        { text: "", loading: true },
        { text: "Enter a name to continue.", loading: false },
      ]);
      readCatalog();
      expect(barRow()).toEqual([
        { text: summary, loading: false },
        { text: "Enter a name to continue.", loading: false },
      ]);
    },
  );

  it.each([
    [undefined, "Choose a repository to continue."],
    ["https://github.com/example/web", "Reviewing the Blueprint file…"],
  ])(
    "reserves the reason the Blueprint form opens with (linked repo: %s)",
    (linkedRepo, reason) => {
      const { container } = render(
        <BlueprintCreatePageSkeleton linkedRepo={linkedRepo} />,
      );
      const actions = container.querySelector(
        '[data-skeleton-region="actions"]',
      )!;
      expect(actions.querySelector(".invisible")).toHaveTextContent(reason);
    },
  );

  // w1/246: each row, and the review under them, reserves the ready page's own
  // words, which wrap differently in each language, rather than guessed bars.
  const reserved = (element: Element) =>
    [...element.querySelectorAll(".invisible")].map((word) => word.textContent);
  it("reserves the Blueprint form's Name, Branch and Path rows' own words", () => {
    const { container } = render(<BlueprintCreatePageSkeleton />);
    const rows = container.querySelector(
      '[data-skeleton-region="settings"]',
    )!.children;
    expect([...rows].map(reserved)).toEqual([
      [
        en["blueprints.createNameLabel"],
        en["blueprints.createNameDescription"],
      ],
      [en["blueprints.createBranchLabel"], en["blueprints.createBranchHint"]],
      [en["blueprints.createPathLabel"], en["blueprints.createPathHint"]],
    ]);
  });

  it("reserves the Blueprint review's prompt before a source is chosen", () => {
    const { container } = render(<BlueprintCreatePageSkeleton />);
    const preview = container.querySelector(
      '[data-skeleton-region="preview"]',
    )!;
    expect(reserved(preview)).toEqual([
      en["blueprints.previewTitle"],
      en["blueprints.previewSelectSource"],
    ]);
  });

  it.each([
    [undefined, "render.yaml"],
    ["infra/production.yaml", "infra/production.yaml"],
  ])(
    "opens a linked Blueprint on Public Git while reviewing %s",
    (path, file) => {
      const repo = "https://github.com/example/web";
      const { container } = render(
        <BlueprintCreatePageSkeleton linkedRepo={repo} path={path} />,
      );
      const source = container.querySelector<HTMLElement>(
        '[data-skeleton-region="source-picker"]',
      )!;
      const publicGit = within(source).getByText(
        en["services.createTabPublicGit"],
      );
      expect(publicGit.closest("[role=tab]")).toHaveAttribute(
        "aria-selected",
        "true",
      );
      expect(within(source).getByDisplayValue(repo)).toHaveAttribute(
        "readonly",
      );
      const preview = container.querySelector(
        '[data-skeleton-region="preview"]',
      )!;
      expect(preview).toHaveTextContent(
        `Fetching ${file} from your repository…`,
      );
      expect(preview.querySelector("svg.animate-spin")).toBeInTheDocument();
    },
  );

  // w1/190: before hydration Radix's Switch adds a hidden checkbox beside the
  // switch. As the control column's last child it handed the switch the
  // column's gap, and the Public access row shrank 4 px at 390 px once it
  // went. In a form (as on the server) Radix keeps it, so it shows here.
  it("keeps a create row's switch and Radix's checkbox in one inline box", () => {
    const { container } = render(
      <form>
        <div className="space-y-2" data-testid="column">
          <CreateSwitch id="db-public" checked onCheckedChange={vi.fn()} />
        </div>
      </form>,
    );
    const column = container.querySelector('[data-testid="column"]')!;
    expect(column.children).toHaveLength(1);
    const box = column.firstElementChild!;
    // The inline box the frame's switch is (SwitchSkeleton), on the same line.
    expect(box).toHaveClass("inline-flex");
    expect(box.querySelector('[data-slot="switch"]')).toHaveAttribute(
      "id",
      "db-public",
    );
    expect(box.querySelector('input[type="checkbox"]')).not.toBeNull();
  });

  // w1/m686: a frame has the Project row exactly where its form does, which
  // reads the same rule: not for a workspace's first resource, unless the URL
  // names the environment. Every other row stays, in the same order.
  it.each<[string, { options: { pendingComponent?: unknown } }, boolean]>([
    ["/new/database", DatabaseCreateRoute, false],
    ["/new/redis", KeyValueCreateRoute, false],
    ["…/environment/$id/new/database", EnvironmentDatabaseRoute, true],
    ["…/environment/$id/new/redis", EnvironmentKeyValueRoute, true],
  ])(
    "draws the Project row on %s only where the form has one",
    (_path, route, keepsRow) => {
      const Pending = route.options.pendingComponent as ComponentType;
      let slash: Element | null = null;
      const regionsWhen = (first: boolean) => {
        vi.mocked(useFirstResource).mockReturnValue(first);
        const { container, unmount } = render(<Pending />);
        const found = regions(container);
        slash = container.querySelector(
          '[data-skeleton-region="project-environment"] [data-slot="project-selects-separator"]',
        );
        unmount();
        return found;
      };
      const later = regionsWhen(false);
      expect(later).toContain("project-environment");
      // The page's own slash, inkless (w1/197).
      expect(slash).toHaveClass("invisible");
      expect(regionsWhen(true)).toEqual(
        keepsRow
          ? later
          : later.filter((name) => name !== "project-environment"),
      );
    },
  );

  it.each([[<WebhookCreatePageSkeleton key="webhook" />, "webhook-create"]])(
    "titles the create form above its card, in the form-width frame",
    (component, shape) => {
      const { container, unmount } = render(component);
      const frame = container.querySelector<HTMLElement>(
        `[data-route-skeleton="${shape}"]`,
      );
      expect(frame?.querySelector(".max-w-2xl")).not.toBeNull();
      const title = frame!.querySelector(
        '[data-skeleton-region="page-header"] h1',
      );
      expect(title?.textContent).not.toBe("");
      expect(title?.closest('[data-slot="card"]')).toBeNull();
      unmount();
    },
  );

  // The ready header is the eyebrow's 16px line over the 32px name row, and
  // the environments row's buttons wrap under the picker at 390px; a 12px
  // eyebrow with an 8px gap and a 20px heading put the card 4px off (w4/715).
  it("reserves the project page's header and environments row at their ready heights", () => {
    const { container } = render(<ProjectOverviewPageSkeleton />);
    const header = container.querySelector<HTMLElement>(
      '[data-skeleton-region="project-header"]',
    )!;
    expect(header).not.toHaveClass("space-y-2");
    const eyebrow = header.firstElementChild!;
    expect(eyebrow).toHaveClass("text-xs", "uppercase", "tracking-wide");
    expect(eyebrow).toHaveTextContent("Project");
    // Render's header carries + Add environment (w1/m682).
    expect(header).toHaveTextContent("Add environment");

    const environments = container.querySelector<HTMLElement>(
      '[data-skeleton-region="environments"]',
    )!;
    // One section: its 28px name line over the switcher row and search.
    expect(environments.querySelector(".h-7 > .h-5")).not.toBeNull();
    expect(environments).toHaveTextContent("Env Groups (0)");
    // Render's New row under the table, at its 48px box (w1/m684), its bar
    // 12 px in, where the ready row's icon-led label starts (w1/190).
    expect(
      environments.querySelector("[data-skeleton-item] .h-12.border-t.px-3"),
    ).not.toBeNull();
  });

  it("uses editor-card geometry for the service environment skeleton", () => {
    const { container } = render(<ServiceEnvironmentSkeleton />);
    expect(container.querySelectorAll('[data-slot="card"]')).toHaveLength(3);
  });

  it.each([
    ["/services", null, "deploys-list"],
    ["/services", "web_service", "deploys-list"],
    // A cron job's bare URL opens Runs, as on Render (w3/m554).
    ["/services", "cron_job", "cron-runs"],
    // A static site's bare URL opens Deploys, as on Render (w4/841).
    ["/static", null, "deploys-list"],
    ["/static", "static_site", "deploys-list"],
  ] as const)(
    "selects the canonical root destination for %s (%s)",
    async (base, serviceType, expectedShape) => {
      const { container } = renderServiceRootSkeleton(base, serviceType);
      await waitFor(() =>
        expect(
          container.querySelector(`[data-route-skeleton="${expectedShape}"]`),
        ).not.toBeNull(),
      );
    },
  );

  it("uses a full Ory-card silhouette for in-page flow loading", () => {
    const { container } = render(<AuthWidgetSkeleton flow="recovery" />);
    const widget = container.querySelector(
      '[data-skeleton-region="auth-widget"]',
    );
    // Ory's card: square with only its bottom border below `sm`.
    expect(widget).toHaveClass(
      "border-b",
      "p-6",
      "sm:rounded-xl",
      "sm:border",
      "sm:p-8",
    );
    // Title, subtitle, the e-mail field's label and input, and "Continue".
    expect(widget!.querySelectorAll('[data-slot="skeleton"]')).toHaveLength(5);
  });

  // w3/103: a cron job's ready page is the range picker alone, then Network
  // Metrics with Outbound Bandwidth (its plot and event lane) and no controls.
  it("draws a cron job's metrics frame as the range picker and Outbound Bandwidth", () => {
    const { container } = render(
      <ServiceMetricsSkeleton service={{ type: "cron_job" }} />,
    );
    const region = (name: string) =>
      container.querySelector(`[data-skeleton-region="${name}"]`)!;
    const toolbar = region("metrics-filters").querySelectorAll(
      '[data-slot="skeleton"]',
    );
    expect(toolbar).toHaveLength(1);
    expect(toolbar[0].parentElement).toHaveClass("h-8", "min-w-40");
    const plots = [
      ...region("network-metrics").querySelectorAll('[data-slot="skeleton"]'),
    ].filter((el) => (el as HTMLElement).style.aspectRatio !== "");
    expect(plots).toHaveLength(1);
    expect(plots[0].previousElementSibling).toHaveClass("h-6");
    // The title, the section's title, its plot and the line under it, and the
    // usage box's total and four figures (w6/m868): no subtitle (Render's comes with request
    // charts, w4/m728) and no filters.
    expect(
      region("network-metrics").querySelectorAll('[data-slot="skeleton"]'),
    ).toHaveLength(9);
  });

  // w3/106, w37/020: MetricsFilters' row has the range select, 160 px or as
  // wide as its label, on the left and the events picker + 38 px timeline
  // toggle grouped on the right, each 44 px tall below lg (the touch rule).
  it("draws a service's metrics toolbar at the ready row's sizes", () => {
    const { container } = render(<ServiceMetricsSkeleton />);
    const toolbar = container.querySelector(
      '[data-skeleton-region="metrics-filters"] > *',
    )!;
    expect(toolbar).toHaveClass("max-sm:flex-nowrap", "max-sm:gap-2");
    const [range, events, toggle] = toolbar.querySelectorAll(
      '[data-slot="skeleton"]',
    );
    expect(range.parentElement).toHaveClass(
      "h-8",
      "min-w-40",
      "max-lg:h-11",
      "max-sm:flex-1",
    );
    expect(events).toHaveClass("h-8", "w-36", "max-lg:h-11", "max-sm:size-11");
    expect(toggle).toHaveClass("h-8", "w-[38px]", "max-lg:size-11");
    expect(events.parentElement).toHaveClass("ml-auto");
  });

  it("keeps static metrics free of the application-metrics region", () => {
    const { container } = render(
      <ServiceMetricsSkeleton service={{ type: "static_site" }} />,
    );
    expect(regions(container)).toContain("network-metrics");
    expect(regions(container)).not.toContain("application-metrics");
  });

  // w6/m1100: the Metrics pages open with Render's metrics stream banner, so
  // their frames hold its place, its words laid out unseen, until it is
  // dismissed; a static site's page has none.
  it("holds the metrics stream banner's place until it is dismissed", () => {
    vi.stubGlobal("localStorage", memoryStorage());
    try {
      const PROMPT =
        "Want to stream your metrics to another observability tool?";
      const banner = (root: HTMLElement) =>
        within(root).queryByText(PROMPT)?.closest(".invisible") ?? null;
      for (const frame of [
        <ServiceMetricsSkeleton key="service" />,
        <ServiceMetricsSkeleton key="cron" service={{ type: "cron_job" }} />,
        <DatabaseMetricsSkeleton key="route" />,
        <DatastoreMetricsSkeleton key="database" kind="database" />,
        <DatastoreMetricsSkeleton key="keyvalue" kind="keyvalue" />,
      ]) {
        const { container, unmount } = render(frame);
        expect(banner(container)).not.toBeNull();
        unmount();
      }
      const site = render(
        <ServiceMetricsSkeleton service={{ type: "static_site" }} />,
      );
      expect(within(site.container).queryByText(PROMPT)).toBeNull();
      site.unmount();

      localStorage.setItem("bex-otel-banner-dismissed", "true");
      const dismissed = render(<ServiceMetricsSkeleton />);
      expect(within(dismissed.container).queryByText(PROMPT)).toBeNull();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  // w4/446: each service chart section reserves the ready event lane above a
  // plot at the chart's own ratio, not a fixed 180px bar.
  it("previews each service chart's event lane and ratio-sized plot", () => {
    const { container } = render(<ServiceMetricsSkeleton />);
    const plots = [
      ...container.querySelectorAll('[data-slot="skeleton"]'),
    ].filter((el) => (el as HTMLElement).style.aspectRatio !== "");
    expect(plots).toHaveLength(6);
    for (const plot of plots) {
      expect(plot.previousElementSibling).toHaveClass("h-6");
    }
  });

  // The ready page opens on its heading and the Source Code row; the
  // settings and the action bar wait for a source, so the pending frame draws
  // neither. Its tabs are the page's own (w1/189): a static site has neither
  // an Existing Image nor a Build Source tab.
  const ALL_SOURCE_TABS = [
    en["services.createTabGitHub"],
    en["services.createTabPublicGit"],
    en["services.createTabImage"],
    en["services.sourceTabBuildSource"],
  ];
  it.each([
    ["/web/new", "New Web Service", ALL_SOURCE_TABS],
    ["/pserv/new", "New Private Service", ALL_SOURCE_TABS],
    ["/worker/new", "New Background Worker", ALL_SOURCE_TABS],
    ["/cron/new", "New Cron Job", ALL_SOURCE_TABS],
    ["/static/new", "New Static Site", ALL_SOURCE_TABS.slice(0, 2)],
    // Another case paints the page the browser moves it to (w1/244).
    ["/WORKER/new", "New Background Worker", ALL_SOURCE_TABS],
  ] as const)(
    "draws %s's heading and Source Code row alone",
    async (path, title, tabs) => {
      vi.mocked(useCachedGitConnected).mockReturnValue(true);
      const { container } = renderServiceCreateSkeleton(path);

      await waitFor(() =>
        expect(
          container.querySelector('[data-route-skeleton="service-create"]'),
        ).not.toBeNull(),
      );
      expect(regions(container)).toEqual([
        "page-header",
        "service-form",
        "source-picker",
        "source-toolbar",
        "source-repositories",
      ]);
      expect(
        container.querySelector('[data-skeleton-region="page-header"] h1')
          ?.textContent,
      ).toBe(title);
      const source = container.querySelector(
        '[data-skeleton-region="source-picker"]',
      )!;
      expect(source).toHaveTextContent("Source Code");
      // The page's underline tabs, each label laid out invisibly under a bar,
      // and none selected.
      const triggers = [...source.querySelectorAll('[role="tab"]')];
      expect(triggers.map((tab) => tab.textContent)).toEqual(tabs);
      for (const tab of triggers) {
        expect(tab).toHaveAttribute("data-state", "inactive");
        expect(tab.querySelector("span.invisible")).toHaveTextContent(
          tab.textContent!,
        );
        expect(tab.querySelector('[data-slot="skeleton"]')).not.toBeNull();
      }
      expect(
        container.querySelector('[data-skeleton-region="page-footer"]'),
      ).toBeNull();
    },
  );

  // w1/189: a workspace without a GitHub connection opens on the Connect
  // GitHub prompt, not a repository list 126 px taller; the frame draws the
  // prompt's own words under bars. Until the loader's read lands it draws the
  // prompt too, as the picker itself does while its read is out.
  it.each([
    ["has no GitHub connection", false],
    ["has not read its connections yet", undefined],
  ] as const)(
    "draws the Connect GitHub prompt when the workspace %s",
    async (_state, connected) => {
      vi.mocked(useCachedGitConnected).mockReturnValue(connected);
      const { container } = renderServiceCreateSkeleton("/worker/new");

      await waitFor(() =>
        expect(
          container.querySelector('[data-route-skeleton="service-create"]'),
        ).not.toBeNull(),
      );
      expect(regions(container)).toEqual([
        "page-header",
        "service-form",
        "source-picker",
        "source-connect",
      ]);
      const prompt = container.querySelector<HTMLElement>(
        '[data-preview="git-connect"]',
      )!;
      expect(prompt).toHaveClass("rounded-lg", "border", "p-6");
      expect(prompt).toHaveTextContent(
        en["services.createGitConnectPromptTitle"],
      );
      expect(prompt).toHaveTextContent(
        en["services.createGitConnectPromptBody"],
      );
      expect(prompt).toHaveTextContent(en["git.connectButton"]);
      expect(prompt.querySelector("[data-repo-list]")).toBeNull();
      expect(
        container.querySelectorAll(
          '[data-skeleton-region="source-picker"] [role="tab"]',
        ),
      ).toHaveLength(4);
    },
  );

  // The Blueprint page lists GitHub and Public Git, from the same cache.
  it.each([
    ["source-repositories", true],
    ["source-connect", false],
  ] as const)(
    "draws the Blueprint frame's two tabs over its %s (connected: %s)",
    (region, connected) => {
      vi.mocked(useCachedGitConnected).mockReturnValue(connected);
      const { container } = render(<BlueprintCreatePageSkeleton />);
      const source = container.querySelector(
        '[data-skeleton-region="source-picker"]',
      )!;
      expect(
        [...source.querySelectorAll('[role="tab"]')].map(
          (tab) => tab.textContent,
        ),
      ).toEqual(ALL_SOURCE_TABS.slice(0, 2));
      expect(regions(source as HTMLElement)).toContain(region);
    },
  );
});

describe("service compute pending frame (w6/m483)", () => {
  function regions(container: HTMLElement): string[] {
    return [
      ...container.querySelectorAll(
        '[data-route-skeleton="service-compute"] [data-skeleton-region]',
      ),
    ].map((region) => region.getAttribute("data-skeleton-region")!);
  }

  const SCALABLE = [
    "compute-plan",
    "autoscaling",
    "manual-scaling",
    "recent-metrics",
  ];

  it.each([
    ["web_service", SCALABLE],
    ["private_service", SCALABLE],
    ["background_worker", SCALABLE],
    // Undecided: reserve the sections every other compute type has.
    [null, SCALABLE],
  ])(
    "parent-pending Compute frame for %s reserves its ready sections",
    async (serviceType, expected) => {
      const { container } = renderServiceTabParentSkeleton(serviceType);
      await waitFor(() => expect(regions(container)).toEqual(expected));
      // The Compute plan card's title is static copy, drawn as on the ready card
      // (distinct from the layout's page-level "Compute" h2, w3-routine/208).
      expect(
        container.querySelector(
          '[data-skeleton-region="compute-plan"] [data-slot="card-title"]',
        ),
      ).toHaveTextContent("Compute plan");
    },
  );

  // A cron job has no Compute page: its Compute URL lands on Settings, whose
  // frame the parent's pending state previews instead (w3/m554).
  it("previews Settings for a cron job's Compute URL", async () => {
    const { container } = renderServiceTabParentSkeleton("cron_job");
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-settings"]'),
      ).not.toBeNull(),
    );
    expect(regions(container)).toEqual([]);
  });

  // w4/753: a disk-backed service's Compute page replaces Autoscaling and
  // Manual Scaling with Render's notice, so its pending frame previews that
  // exact structure with no live link before the route resolves.
  it("previews the disk notice instead of scaling cards when hasDisk is true", () => {
    const { container } = render(
      <ServiceComputeSkeleton
        serviceType="web_service"
        currentPlan="starter"
        hasDisk
      />,
    );
    expect(regions(container)).toEqual([
      "compute-plan",
      "scaling-disk-notice",
      "recent-metrics",
    ]);
    expect(container).toHaveTextContent(
      "Scaling is not supported for servers with disks.",
    );
    expect(container).toHaveTextContent("Change disk settings");
    expect(container.querySelector("a, button")).toBeNull();
  });
});

describe("service metrics pending frame (w3/103)", () => {
  // w3/103: the parent's pending state previews a cron job's Metrics page as
  // the range picker and Outbound Bandwidth, a worker's with its event
  // controls and Application card.
  it.each([
    [
      "cron_job",
      ["stream-banner", "metrics-filters", "network-metrics", "stream-footer"],
      1,
    ],
    [
      "background_worker",
      [
        "stream-banner",
        "metrics-filters",
        "application-metrics",
        "network-metrics",
        "stream-footer",
        "event-timeline",
      ],
      3,
    ],
  ])(
    "previews a %s's Metrics page",
    async (serviceType, expected, toolbarSlots) => {
      const { container } = renderServiceTabParentSkeleton(
        serviceType,
        "metrics",
      );
      await waitFor(() =>
        expect(
          container.querySelector('[data-route-skeleton="service-metrics"]'),
        ).not.toBeNull(),
      );
      expect(regions(container)).toEqual(expected);
      expect(
        container.querySelectorAll(
          '[data-skeleton-region="metrics-filters"] [data-slot="skeleton"]',
        ),
      ).toHaveLength(toolbarSlots);
    },
  );
});

// w3/124: the Metrics frame drew each card as a title over a subtitle with
// three 36 px boxes beside it, and each section as a 28 px row with 8 px gaps
// around the event lane, so the Application card was 76 px taller than the
// ready one at 1440 and 48 px at 390, and the Network card took the same
// shape. Each card now lays out the ready card's own controls and titles.
describe("service metrics cards on their ready geometry (w3/124)", () => {
  const region = (container: HTMLElement, name: string) =>
    container.querySelector(`[data-skeleton-region="${name}"]`)!;
  const words = (element: Element) =>
    [...element.querySelectorAll("span.invisible")].map(
      (span) => span.textContent,
    );
  const sections = (card: Element) => [
    ...card.querySelector('[data-slot="card-content"]')!.children,
  ];
  /** The "Usage this month" box under Outbound Bandwidth, settling (w6/m868). */
  function expectUsageBox(el: Element) {
    expect(el).toHaveAttribute("aria-label", "Usage this month");
    expect(el).toHaveAttribute("aria-busy", "true");
    expect(el.querySelectorAll("dt")).toHaveLength(4);
  }
  // A section is MetricSection's title row, the event lane and the plot.
  function expectChartSection(section: Element, title: string) {
    const [row, lane, plot] = section.children;
    expect(row).toHaveClass("mb-2", "flex", "flex-wrap", "gap-y-1");
    expect(row.firstElementChild).toHaveClass("relative", "text-sm");
    expect(row.querySelector("span.invisible")).toHaveTextContent(title);
    expect(lane).toHaveClass("h-6");
    expect((plot as HTMLElement).style.aspectRatio).not.toBe("");
  }

  it("draws the Application card's title alone and its controls under it", () => {
    const { container } = render(<ServiceMetricsSkeleton />);
    const card = region(container, "application-metrics");
    const header = card.querySelector('[data-slot="card-header"]')!;
    expect(header).toHaveClass("flex-row", "flex-wrap", "gap-3");
    const [title, controls] = header.children;
    expect(title).toHaveClass("h-4");
    const [filter, aggregate, mode] = controls.children;
    expect(filter).toHaveClass(
      "h-9",
      "w-36",
      "max-lg:h-11",
      "pointer-coarse:h-11",
    );
    expect(words(aggregate)).toEqual(["Raw", "Min", "Max", "Avg"]);
    expect(words(mode)).toEqual(["Percentage", "Total"]);
    // The segmented controls grow to 50 px where each tab takes 44.
    expect(aggregate).toHaveClass("h-9", "p-[3px]", "max-lg:h-auto");
    expect(aggregate.querySelector("span.invisible")).toHaveClass(
      "px-2",
      "max-lg:min-h-11",
      "pointer-coarse:min-h-11",
    );
    const charts = sections(card);
    expect(charts).toHaveLength(3);
    ["Memory", "CPU", "Total Instances"].forEach((name, index) =>
      expectChartSection(charts[index], name),
    );
  });

  it("leaves the instance filter out while the service runs no instances", () => {
    const { container } = render(
      <ServiceMetricsSkeleton runsInstances={false} />,
    );
    const controls = region(container, "application-metrics").querySelector(
      '[data-slot="card-header"] > :nth-child(2)',
    )!;
    expect(controls.children).toHaveLength(2);
    expect(words(controls)).toEqual([
      "Raw",
      "Min",
      "Max",
      "Avg",
      "Percentage",
      "Total",
    ]);
  });

  it("draws the Network card's filters, request charts and month-to-date line", () => {
    const { container } = render(<ServiceMetricsSkeleton />);
    const card = region(container, "network-metrics");
    const [heading, filters] = card.querySelector(
      '[data-slot="card-header"]',
    )!.children;
    expect(words(heading)).toEqual(["Aggregated across all instances"]);
    // The page's three filter buttons, which share a phone's line.
    expect([...filters.children].map(words)).toEqual([
      ["Status Code", "All"],
      ["Host", "All"],
      ["Path", "All"],
    ]);
    for (const select of filters.children) {
      expect(select).toHaveClass(
        "h-8",
        "max-lg:min-h-11",
        ...NETWORK_FILTER_CLASS.split(" "),
      );
    }
    const [requests, latency, bandwidth, monthToDate] = sections(card);
    expectChartSection(requests, "Total Requests");
    expect(words(requests)).toEqual([
      "Total Requests",
      "Group by",
      "All requests",
    ]);
    expectChartSection(latency, "Response Times");
    expect(words(latency)).toEqual(["Response Times", "Percentile", "p90"]);
    expectChartSection(bandwidth, "Outbound Bandwidth");
    expectUsageBox(monthToDate);
  });

  it("draws a worker's Network card as Outbound Bandwidth and the month-to-date line", () => {
    const { container } = render(
      <ServiceMetricsSkeleton service={{ type: "background_worker" }} />,
    );
    const card = region(container, "network-metrics");
    const header = card.querySelector('[data-slot="card-header"]')!;
    expect(header.children).toHaveLength(1);
    // Render subtitles the card only when it has request charts (w4/m728).
    expect(words(header)).toEqual([]);
    const [bandwidth, monthToDate] = sections(card);
    expectChartSection(bandwidth, "Outbound Bandwidth");
    expectUsageBox(monthToDate);
  });

  // w4/766: Render's request charts are web-only, so a static site's page is
  // Outbound Bandwidth alone, from the static route's own frame and from the
  // service layout's.
  it("draws a static site's Metrics page as Outbound Bandwidth alone", async () => {
    const own = render(
      <ServiceMetricsSkeleton service={{ type: "static_site" }} />,
    );
    const fromLayout = renderServiceTabParentSkeleton(
      "static_site",
      "metrics",
      { base: "/static" },
    );
    await waitFor(() =>
      expect(region(fromLayout.container, "network-metrics")).not.toBeNull(),
    );
    for (const { container } of [own, fromLayout]) {
      expect(regions(container)).toEqual([
        "metrics-filters",
        "network-metrics",
        "event-timeline",
      ]);
      const card = region(container, "network-metrics");
      const header = card.querySelector('[data-slot="card-header"]')!;
      expect(header.children).toHaveLength(1);
      expect(words(header)).toEqual([]);
      const [bandwidth, monthToDate, ...rest] = sections(card);
      expectChartSection(bandwidth, "Outbound Bandwidth");
      // The page's line under the chart, which wraps on a phone.
      expect(bandwidth.lastElementChild).toHaveTextContent(
        en["metrics.bandwidthResolution"],
      );
      expectUsageBox(monthToDate);
      expect(rest).toEqual([]);
    }
  });

  // w4/m728: a Free service's page is Outbound Bandwidth alone, then the
  // greyed Application Metrics card, which needs no data, so the frame the
  // service layout draws from the cache has it where the ready page does.
  it("previews a Free service's Metrics page: Outbound Bandwidth, then the upgrade card", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "metrics",
      { freeServiceId: "srv-1" },
    );
    await waitFor(() =>
      expect(region(container, "free-application-metrics")).not.toBeNull(),
    );
    expect(regions(container)).toEqual([
      "stream-banner",
      "metrics-filters",
      "network-metrics",
      "free-application-metrics",
      "stream-footer",
      "event-timeline",
    ]);
    const network = region(container, "network-metrics");
    expect(words(network.querySelector('[data-slot="card-header"]')!)).toEqual(
      [],
    );
    const [bandwidth, monthToDate] = sections(network);
    expectChartSection(bandwidth, "Outbound Bandwidth");
    expectUsageBox(monthToDate);
    // The ready card itself, inert until the page replaces it.
    const free = region(container, "free-application-metrics");
    expect(free.firstElementChild).toHaveAttribute("inert");
    expect(free).toHaveTextContent(
      "Upgrade to any paid compute plan to view application metrics like memory and CPU usage.",
    );
    expect(
      free.querySelector('a[href="/services/srv-1/compute"]'),
    ).toHaveTextContent("Upgrade");
  });

  it("previews a suspended service's Metrics page from the parent with no instance filter", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "metrics",
      { runsInstances: false },
    );
    await waitFor(() =>
      expect(
        container.querySelector('[data-skeleton-region="application-metrics"]'),
      ).not.toBeNull(),
    );
    expect(
      container.querySelector(
        '[data-skeleton-region="application-metrics"] [data-slot="card-header"] > :nth-child(2)',
      )!.children,
    ).toHaveLength(2);
  });
});

// w3/124: the Shell frame drew the Web Shell and a full-width SSH card for
// every service, where a Free, suspended or shell-less service lands on one
// "Shell access isn't available" card (174 px at 1440), and the ready SSH
// card keeps a reading measure.
describe("service shell frame (w3/124)", () => {
  const region = (container: HTMLElement, name: string) =>
    container.querySelector(`[data-skeleton-region="${name}"]`)!;

  it("previews the Web Shell: Render's header with its placeholder bar, over its frame", () => {
    const { container } = render(
      <ServiceShellSkeleton access={{ eligible: true }} />,
    );
    expect(regions(container)).toEqual(["description", "web-terminal"]);
    // The description is the page's own line, wrapping where it does.
    const description = region(container, "description").firstElementChild!;
    expect(description).toHaveClass("relative", "max-w-prose", "-mt-3");
    expect(description.querySelector("span.invisible")).toHaveTextContent(
      en["services.shellDescription"],
    );
    const terminal = region(container, "web-terminal");
    // Render's frame draws "Web Shell" over its bar (w1/198).
    expect(
      within(terminal as HTMLElement).getByRole("heading", {
        name: en["services.shellWebTitle"],
        hidden: true,
      }),
    ).toBeInTheDocument();
    // No card and no icon (w1/250).
    expect(terminal.querySelector('[data-slot="card"]')).toBeNull();
    expect(terminal.querySelector("h2 svg")).toBeNull();
    const bar = terminal.querySelector(
      'header > div > [data-shell-line="pending"] > [data-slot="skeleton"]',
    )!;
    expect(bar).toHaveClass("h-4", "w-full", "max-w-96");
    // The line holds two rows where the header is too narrow for the command
    // on one, so the wrapped command moves nothing when it arrives.
    expect(bar.parentElement!.parentElement).toHaveClass(
      "min-h-5",
      "@max-lg:min-h-10",
    );
    expect(terminal.querySelector("header")).toHaveClass("@container");
    const picker = terminal.querySelector(".w-\\[220px\\]")!;
    expect(picker).toHaveClass("h-8", "max-lg:h-11", "min-w-0");
    // Render's frame draws a disabled Maximize at the row's end (w1/m763).
    const maximize = within(terminal as HTMLElement).getByRole("button", {
      name: "Maximize",
      hidden: true,
    });
    expect(maximize).toBeDisabled();
    expect(maximize.parentElement).toBe(picker.parentElement);
    expect(maximize).toHaveClass("ml-auto");
    // Render's divider under the row, above the box (w1/235).
    const divider = picker.parentElement!.nextElementSibling!;
    expect(divider).toHaveAttribute("data-slot", "separator");
    expect(divider).toHaveAttribute("data-orientation", "horizontal");
    // The terminal's box as it starts, Render's spinner and "Connecting…" at
    // its first cell and no status bar (w1/203), in the page's own box
    // (w1/m692), measured as the page's is (w1/m763), last in Render's dark
    // frame (w1/250).
    const box = terminal.querySelector('[data-shell-box="page"]');
    expect(box?.querySelector("[data-shell-starting]")).toHaveTextContent(
      en["services.shellConnecting"],
    );
    expect(box?.querySelector(':scope > [role="status"]')).toBeNull();
    expect(box?.querySelector('[data-slot="skeleton"]')).toBeNull();
    const frame = box?.closest("[data-shell-window]");
    expect(frame).toHaveClass("dark", "border");
    expect(frame).toContainElement(picker as HTMLElement);
    expect(frame?.lastElementChild).toContainElement(box as HTMLElement);
    expect(terminal.querySelector("[data-shell-overlay]")).toBeNull();
  });

  // w1/201: before its first release goes live, a service's shell is
  // refused, and its page draws the Web Shell with the refusal. The
  // frame drew the unavailable card instead, 570 to 590 px shorter at 1440.
  it.each([false, true])(
    "draws the refused Web Shell before the first release goes live (maximized: %s)",
    (maximized) => {
      const { container } = render(
        <ServiceShellSkeleton
          access={{ eligible: true, unreleased: true }}
          maximized={maximized}
        />,
      );
      expect(regions(container)).toEqual(["description", "web-terminal"]);
      const terminal = region(container, "web-terminal") as HTMLElement;
      // The line is the refusal's sentence, laid out as it wraps.
      const line = terminal.querySelector("header > div")!;
      expect(line.querySelector('[data-shell-line="pending"]')).toBeNull();
      expect(line.querySelector("span.invisible")).toHaveTextContent(
        en["services.shellHeaderWithoutSsh"],
      );
      // The picker's row, empty at its height, with no Maximize, over the
      // refusal's box with no status bar, in the page whatever the URL says.
      expect(terminal.querySelector(".w-\\[220px\\]")).toBeNull();
      expect(
        within(terminal).queryByRole("button", { hidden: true }),
      ).toBeNull();
      const box = terminal.querySelector('[data-shell-box="page"]')!;
      expect(box).toHaveAttribute("data-testid", "web-shell-refused");
      expect(box.querySelector('[role="status"]')).toBeNull();
      expect(box.closest("[data-shell-window]")!.firstElementChild).toHaveClass(
        "h-8",
      );
      expect(terminal.querySelector("[data-shell-overlay]")).toBeNull();
      expect(box.closest('[data-slot="card"]')).toBeNull();
    },
  );

  it("previews the refused Web Shell from the parent's cached access", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "shell",
      { shellAccess: { eligible: true, unreleased: true } },
    );
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-shell"]'),
      ).not.toBeNull(),
    );
    expect(regions(container)).toEqual(["description", "web-terminal"]);
    expect(
      container.querySelector('[data-testid="web-shell-refused"]'),
    ).not.toBeNull();
  });

  it("draws the terminal while the service's access is unknown", () => {
    const { container } = render(<ServiceShellSkeleton />);
    expect(regions(container)).toContain("web-terminal");
  });

  // w1/m763: a load of `?mode=maximize` lands maximized, so its frame does.
  it("draws the maximized overlay with a disabled Minimize", () => {
    const { container } = render(
      <ServiceShellSkeleton access={{ eligible: true }} maximized />,
    );
    const terminal = region(container, "web-terminal") as HTMLElement;
    const overlay = terminal.querySelector("[data-shell-overlay]")!;
    expect(overlay).toHaveClass("fixed", "inset-0", "p-4");
    expect(
      within(overlay as HTMLElement).getByRole("button", {
        name: "Minimize",
        hidden: true,
      }),
    ).toBeDisabled();
    expect(
      overlay.querySelector(
        '[data-shell-box="maximized"] [data-shell-starting]',
      ),
    ).not.toBeNull();
    // The picker's row stays behind, with no Maximize.
    expect(overlay).not.toContainElement(
      terminal.querySelector(".w-\\[220px\\]") as HTMLElement,
    );
    expect(
      within(terminal).queryByRole("button", {
        name: "Maximize",
        hidden: true,
      }),
    ).toBeNull();
  });

  it.each([
    [true, '[data-shell-overlay] [data-shell-box="maximized"]'],
    [false, '[data-shell-box="page"]'],
  ])(
    "previews the Shell maximized: %s, from the parent's frame",
    async (shellMaximized, box) => {
      const { container } = renderServiceTabParentSkeleton(
        "web_service",
        "shell",
        { shellAccess: { eligible: true }, shellMaximized },
      );
      await waitFor(() =>
        expect(
          container.querySelector('[data-route-skeleton="service-shell"]'),
        ).not.toBeNull(),
      );
      expect(container.querySelector(box)).not.toBeNull();
    },
  );

  it.each([
    [
      "a suspended service",
      {
        reason: "services.sshUnavailableSuspended",
        label: "services.sshRemedyResume",
      },
      en["services.sshUnavailableSuspended"],
      en["services.sshRemedyResume"],
    ],
    [
      "a service the gateway gives no address",
      { reason: "services.sshUnavailableHint", label: null },
      en["services.shellUnavailableBody"],
      en["services.shellManageKeys"],
    ],
  ] as const)(
    "draws %s as the one unavailable card",
    (_, remedy, description, button) => {
      const { container } = render(
        <ServiceShellSkeleton
          access={{
            eligible: false,
            upgrade: false,
            remedy: {
              reason: remedy.reason,
              action: remedy.label
                ? { label: remedy.label, path: "plan" }
                : null,
            },
          }}
        />,
      );
      expect(regions(container)).toEqual(["description", "ssh-connection"]);
      const card = region(container, "ssh-connection").querySelector(
        '[data-slot="card"]',
      )!;
      expect(card).toHaveClass("max-w-3xl");
      expect(
        card.querySelector('[data-slot="card-description"] span.invisible'),
      ).toHaveTextContent(description);
      // The button grows with the touch rule, as the ready link does.
      const action = card.querySelector("[data-touch-spacer]")!;
      expect(action).toHaveTextContent(button);
    },
  );

  it("previews the unavailable card from the parent's cached access", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "shell",
      {
        shellAccess: {
          eligible: false,
          upgrade: false,
          remedy: { reason: "services.sshUnavailableHint", action: null },
        },
      },
    );
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-shell"]'),
      ).not.toBeNull(),
    );
    expect(regions(container)).toEqual(["description", "ssh-connection"]);
  });

  // w1/m693: a Free service's page is the sample terminal under Render's
  // upgrade dialog, which floats over it, so the frame has no card.
  it("draws a Free service's sample terminal box, and no card", () => {
    const { container } = render(
      <ServiceShellSkeleton access={{ eligible: false, upgrade: true }} />,
    );
    expect(regions(container)).toEqual(["description", "sample-terminal"]);
    // Render's 300 px (w1/m763).
    const box = region(container, "sample-terminal").querySelector(
      '[data-shell-box="sample"]',
    );
    expect(box).toHaveClass("h-[300px]");
    // The page's sample terminal has no status bar.
    expect(box?.querySelector('[role="status"]')).toBeNull();
    expect(container.querySelector('[role="dialog"]')).toBeNull();
  });

  // w1/m693: a Free service's Disk tab is its description under Render's
  // upgrade dialog, with no disk card.
  it.each([
    ["a paid service", false, ["disk-description", "disk-card"]],
    ["a Free service", true, ["disk-description"]],
  ] as const)(
    "previews %s's Disk tab from the parent's cache",
    async (_, diskUpgrade, want) => {
      const { container } = renderServiceTabParentSkeleton(
        "web_service",
        "disk",
        { diskUpgrade },
      );
      await waitFor(() =>
        expect(
          container.querySelector('[data-route-skeleton="service-disk"]'),
        ).not.toBeNull(),
      );
      expect(regions(container)).toEqual(want);
      // The description is the page's own line, wrapping where it does.
      const description = region(
        container,
        "disk-description",
      ).firstElementChild!;
      expect(description).toHaveClass("relative", "max-w-prose", "-mt-3");
      expect(description.querySelector("span.invisible")).toHaveTextContent(
        en["services.diskDescription"],
      );
    },
  );

  it("previews a Free service's Shell from the parent's cached access", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "shell",
      { shellAccess: { eligible: false, upgrade: true } },
    );
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-shell"]'),
      ).not.toBeNull(),
    );
    expect(regions(container)).toEqual(["description", "sample-terminal"]);
  });

  // w1/m691: a URL on one instance is the same page, not the Deploys fallback.
  it("previews the Shell at its URL on an instance", async () => {
    const { container } = renderServiceTabParentSkeleton(
      "web_service",
      "shell/$instance",
      { shellAccess: { eligible: true } },
    );
    await waitFor(() =>
      expect(
        container.querySelector('[data-route-skeleton="service-shell"]'),
      ).not.toBeNull(),
    );
    expect(regions(container)).toEqual(["description", "web-terminal"]);
  });
});

// w3/121: a held Database read drew the Recovery card 76 px short at 390,
// because its header and scope line were bars of fixed height where the ready
// copy wraps. The frame now lays out the ready copy invisibly under its bars.
describe("database Info pending frame for a role that changes nothing (w6/448)", () => {
  const cardTexts = () => {
    const { container, unmount } = render(<DatabaseInfoSkeleton />);
    const texts = ["credential-rotation", "networking"].map((name) => {
      const region = container.querySelector(
        `[data-skeleton-region="${name}"]`,
      )!;
      return region.querySelector('[data-slot="no-permission-card"]')
        ?.textContent;
    });
    unmount();
    return texts;
  };

  it("draws the page's two locked cards, and the full cards' space otherwise", () => {
    expect(cardTexts()).toEqual([undefined, undefined]);
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    expect(cardTexts()).toEqual([
      en["databases.credentialsUnusableTitle"],
      en["databases.networkingTitle"],
    ]);
  });
});

describe("database recovery pending frame (w3/121)", () => {
  function reservedText(element: Element | null | undefined) {
    const copy = element?.querySelector(":scope > span.invisible");
    expect(element).toHaveClass("relative");
    expect(
      element?.querySelector(':scope > [data-slot="skeleton"]'),
    ).toHaveClass("absolute", "inset-0");
    return copy?.textContent;
  }

  it("lays out the ready description without a duplicate CardTitle, so the header wraps as the ready one", () => {
    const { container } = render(
      <DatabaseRecoverySkeleton databaseId="dpg-c185th5c2rvvnhbfiltg" />,
    );
    const header = container.querySelector('[data-slot="card-header"]');
    expect(header?.children).toHaveLength(1);
    expect(reservedText(header?.children[0])).toBe(
      "Point-in-time recovery and backups. Restore always creates a new database — this one is never modified.",
    );
    // No duplicate heading inside the frame: the page's h2 names it (w3-routine/207).
    expect(header?.querySelector('[data-slot="card-title"]')).toBeNull();
    expect(header?.querySelector("h2")).toBeNull();
  });

  it("names the database a create names none for in the scope line before the read lands", () => {
    const { container } = render(
      <DatabaseRecoverySkeleton databaseId="dpg-c185th5c2rvvnhbfiltg" />,
    );
    const skeleton = container.querySelector(
      '[data-testid="recovery-skeleton"]',
    );
    expect(skeleton?.textContent).toContain(
      "An export contains the database dpg_c185th5c2rvvnhbfiltg only.",
    );
    // The actions and the list headings are the ready copy too, and the one
    // backup row is a single line at every width.
    expect(skeleton?.textContent).toContain("Restore to new instance");
    expect(skeleton?.textContent).toContain("Create export");
    expect(skeleton?.textContent).toContain("Backups");
    expect(skeleton?.textContent).toContain("No exports yet.");
    const row = container.querySelector(
      '[data-testid="recovery-skeleton-backup"]',
    );
    expect(row).toHaveClass("h-10");
    expect(row?.className).not.toMatch(/(^|\s)h-\[/);
  });

  it("names a known database's own name, and leaves the line out where it has none", () => {
    const { container, rerender } = render(
      <DatabaseRecoverySkeleton
        database={{ backupsEnabled: true, databaseName: "orders" }}
        databaseId="dpg-c185th5c2rvvnhbfiltg"
      />,
    );
    const text = () =>
      container.querySelector('[data-testid="recovery-skeleton"]')?.textContent;
    expect(text()).toContain("An export contains the database orders only.");
    rerender(
      <DatabaseRecoverySkeleton
        database={{ backupsEnabled: true, databaseName: null }}
        databaseId="dpg-c185th5c2rvvnhbfiltg"
      />,
    );
    expect(text()).not.toContain("An export contains");
  });

  it("lays out the disabled line's copy for a database without backups", () => {
    const { container } = render(
      <DatabaseRecoverySkeleton
        database={{ backupsEnabled: false, databaseName: "orders" }}
      />,
    );
    const line = container.querySelector(
      '[data-testid="recovery-skeleton"] > p',
    );
    expect(reservedText(line)).toBe(
      "Backups aren't enabled for this plan, so recovery isn't available. Upgrade to a plan with backups to enable point-in-time recovery.",
    );
  });
});

// The Runtime and Edge Caching cards reserve the heights measured in Chromium
// at 390/640/768/1024/1280/1440 (en), one per breakpoint where the ready card
type SettingsService = ComponentProps<
  typeof ServiceSettingsSkeleton
>["service"];

/** The index-th card a Settings skeleton draws for a section. */
function settingsRegion(
  service: SettingsService,
  region: string,
): Element | null {
  const { container } = render(<ServiceSettingsSkeleton service={service} />);
  return container.querySelector(`[data-skeleton-region="${region}"]`);
}
function settingsCard(
  service: SettingsService,
  region: string,
  index = 0,
): Element | undefined {
  const { container } = render(<ServiceSettingsSkeleton service={service} />);
  return [
    ...container.querySelectorAll(
      `[data-skeleton-region="${region}"] > [data-slot="card"]`,
    ),
  ][index];
}
const imageSource = { repo: null, runtime: "image" };
const FSN1 = { id: "fsn1", name: "Falkenstein, Germany" };
const nativeSource = {
  repo: "https://github.com/example/app",
  runtime: "node",
  builder: "native",
};
const dockerSource = {
  repo: "https://github.com/example/app",
  runtime: "docker",
  builder: "dockerfile",
};

// w3/175: every Settings section card is drawn structurally with ReservedText
// and touch-responsive controls instead of fixed pixel heights, so cards track
// every hint wrap continuously from 640 to 1460 px (and 390 px) with either
// pointer and in every locale.
describe("service settings structural card skeletons (w3/175)", () => {
  const web = { type: "web_service", plan: "starter", ...nativeSource };
  const staticSite = { type: "static_site", ...nativeSource };

  it.each<[string, SettingsService]>([
    ["native web service", { ...web, dataCenter: FSN1 }],
    ["free native web service", { ...web, plan: "free", dataCenter: FSN1 }],
    ["Dockerfile web service", { ...web, ...dockerSource, plan: "free" }],
    [
      "image web service",
      { type: "web_service", plan: "free", ...imageSource },
    ],
    ["private service", { type: "private_service", ...nativeSource }],
    ["worker", { type: "background_worker", ...imageSource, dataCenter: FSN1 }],
    [
      "native cron job",
      { type: "cron_job", ...nativeSource, dataCenter: FSN1 },
    ],
    ["image cron job", { type: "cron_job", ...imageSource, dataCenter: FSN1 }],
    ["static site", staticSite],
  ])("draws every card of a %s without fixed pixel heights", (_, service) => {
    const { container } = render(<ServiceSettingsSkeleton service={service} />);
    const cards = [
      ...container.querySelectorAll(
        '[data-skeleton-region] > [data-slot="card"]',
      ),
    ];
    expect(cards.length).toBeGreaterThan(0);
    for (const card of cards) {
      expect(card.className).not.toMatch(/\bh-\[\d+px\]/);
      expect(card.className).not.toContain("@max-");
    }
  });

  // w1/m1128: General has no Max shutdown delay row, as Render's has none.
  it("reserves General rows for each service shape: Data center and Compute Plan", () => {
    const paidWeb = settingsCard(
      { ...web, id: "srv-1234567890abcdefghij", dataCenter: FSN1 },
      "general",
    );
    expect(paidWeb?.textContent).toContain("srv-1234567890abcdefghij");
    expect(paidWeb?.textContent).toContain("Data center");
    expect(paidWeb?.textContent).not.toContain("Region");
    expect(paidWeb?.textContent).toContain("Compute Plan");
    expect(paidWeb?.textContent).not.toContain("Max shutdown delay");

    const freeWeb = settingsCard({ ...web, plan: "free" }, "general");
    // No data center known yet: no row to reserve.
    expect(freeWeb?.textContent).not.toContain("Data center");
    expect(freeWeb?.textContent).toContain("Compute Plan");
    expect(freeWeb?.textContent).not.toContain("Max shutdown delay");

    const cron = settingsCard(
      { type: "cron_job", ...imageSource, dataCenter: FSN1 },
      "general",
    );
    expect(cron?.textContent).toContain("Data center");
    expect(cron?.textContent).not.toContain("Compute Plan");
    expect(cron?.textContent).not.toContain("Max shutdown delay");

    const staticCard = settingsCard(
      { ...staticSite, dataCenter: FSN1 },
      "general",
    );
    // A static site runs in the data center too, so its card reserves the
    // row Render's omits with Region (w10/m1021).
    expect(staticCard?.textContent).toContain("Data center");
    expect(staticCard?.textContent).not.toContain("Compute Plan");
  });

  // Render's Delete or suspend is a bare button group (w1/m1200): the frame
  // reserves the two buttons, labelled with the type, and no card or sentence.
  it.each([
    [
      "a running web service",
      { type: "web_service" },
      "Delete Web Service",
      "Suspend Web Service",
    ],
    [
      "a running static site",
      { type: "static_site" },
      "Delete Static Site",
      "Suspend Static Site",
    ],
    [
      "a running cron job",
      { type: "cron_job" },
      "Delete Cron Job",
      "Suspend Cron Job",
    ],
    [
      "a running worker",
      { type: "background_worker" },
      "Delete Background Worker",
      "Suspend Background Worker",
    ],
    [
      "a suspended web service",
      { type: "web_service", suspended: true },
      "Delete Web Service",
      "Resume Web Service",
    ],
    [
      "a suspended cron job",
      { type: "cron_job", suspended: true },
      "Delete Cron Job",
      "Resume Cron Job",
    ],
  ])(
    "reserves Render's Delete or suspend buttons, with no card, for %s",
    (_, shape, deleteLabel, suspendLabel) => {
      const region = settingsRegion(
        { ...imageSource, ...shape },
        "delete-or-suspend",
      );
      expect(region?.querySelector('[data-slot="card"]')).toBeNull();
      const group = region?.querySelector<HTMLElement>(
        '[data-skeleton-row="delete-or-suspend"]',
      );
      expect(group).toHaveClass("inline-flex", "flex-wrap", "gap-4");
      expect(group?.textContent).toBe(`${deleteLabel}${suspendLabel}`);
      expect(group?.querySelectorAll(".max-lg\\:h-11")).toHaveLength(2);
    },
  );

  it("reserves Delete alone while billing holds the service, and Resume beside a crash loop (w1/294)", () => {
    const buttons = (shape: object) =>
      settingsRegion(
        { ...web, suspended: true, billingSuspended: true, ...shape },
        "delete-or-suspend",
      )?.querySelector('[data-skeleton-row="delete-or-suspend"]')?.textContent;
    expect(buttons({})).toBe("Delete Web Service");
    expect(buttons({ crashLoopSuspended: true })).toBe(
      "Delete Web ServiceResume Web Service",
    );
  });

  // PlatformSubdomainSection draws an http(s) URL as an inline-flex link with
  // its external-link icon, one box that wraps as a whole: a frame that sets
  // the URL as plain text breaks a long one across lines where the page does
  // not, and the section grows when it lands (w1/m1125's 390 px walk).
  it("reserves the platform URL as the page's link box, icon included", () => {
    const url = "https://a-long-service-name-for-the-walk.onbex.co";
    const card = settingsCard({ ...web, url }, "domains");
    const link = [
      ...(card?.querySelectorAll<HTMLElement>("span.inline-flex") ?? []),
    ].find((el) => el.textContent === url);
    expect(link).toHaveClass("font-medium", "break-all");
    expect(link?.lastElementChild).toHaveClass("size-3");
  });

  // w3-routine/271: with the subdomain off, url is "" or a custom domain.
  it.each([
    ["enabled", "", "is reachable"],
    ["disabled", "", "is not reachable"],
    ["disabled", "https://app.example.com", "is not reachable"],
  ])(
    "reserves the platform subdomain by name while %s with url %j",
    (renderSubdomainPolicy, url, state) => {
      const card = settingsCard(
        { ...web, renderSubdomainPolicy, url },
        "domains",
      );
      expect(card?.textContent).toContain(
        `Your service ${state} at its platform subdomain.`,
      );
      expect(card?.textContent).not.toContain("app.example.com");
    },
  );

  it("draws the Free Pre-Deploy row locked with no note, a paid one editable, and Optional badge on Docker/image commands only", () => {
    // Render's locked input (w1/m1126): the lock sits inside the input, so
    // the frame reserves no line under the row and no pencil beside it. A
    // Free service's row is locked whatever it holds, as Render's is (w1/285).
    const preDeployRow = (card: Element | null | undefined) =>
      [
        ...(card?.querySelectorAll('[data-skeleton-row="editable-field"]') ??
          []),
      ].find((row) => row.textContent?.includes("Pre-Deploy Command"));
    const freeImage = settingsCard(
      { type: "web_service", ...imageSource, plan: "free" },
      "deploy",
    );
    expect(freeImage?.textContent).toContain("Docker Command");
    expect(freeImage?.textContent).not.toMatch(/paid/i);
    expect(
      preDeployRow(freeImage)?.querySelector("[data-touch-spacer]"),
    ).not.toBeNull();

    const paidImage = settingsCard(
      { type: "web_service", ...imageSource, plan: "starter" },
      "deploy",
    );
    expect(
      preDeployRow(paidImage)?.querySelector("[data-touch-spacer]"),
    ).toBeNull();

    const nativeDeploy = settingsCard(web, "deploy");
    const dockerDeploy = settingsCard({ ...web, ...dockerSource }, "deploy");
    expect(nativeDeploy?.textContent).toContain("Start Command");
    expect(dockerDeploy?.textContent).toContain("Docker Command");
    // The loaded rows' Render hint, so the frame's height matches (w3-routine/253).
    for (const card of [dockerDeploy, paidImage]) {
      expect(card?.textContent).toContain(
        "Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service.",
      );
    }
    // Native Start Command is required (only Pre-Deploy carries Optional);
    // Docker Command carries Optional too.
    expect(nativeDeploy?.querySelectorAll('[data-slot="badge"]')).toHaveLength(
      1,
    );
    expect(dockerDeploy?.querySelectorAll('[data-slot="badge"]')).toHaveLength(
      2,
    );
  });

  it("reserves the Build Command help the loaded row will show (w3-routine/261)", () => {
    const skip = "Leave blank to skip the build command.";
    const native = settingsCard(web, "build");
    expect(native?.textContent).toContain("bex runs this command to build");
    expect(native?.textContent).not.toContain(skip);
    expect(
      settingsCard({ type: "static_site", ...nativeSource }, "build")
        ?.textContent,
    ).toContain(skip);
  });

  it("reserves Cron Deploy schedule preview and Optional badge on non-native commands only", () => {
    const nativeCron = settingsCard(
      { type: "cron_job", ...nativeSource, schedule: "0 * * * *" },
      "deploy",
    );
    // The schedule's words wait for the loaded row (cronstrue stays out of the
    // eager skeletons, w36/m1146 t003); its line is reserved meanwhile.
    expect(nativeCron?.textContent).not.toContain("every hour");
    expect(
      nativeCron?.querySelectorAll('[data-skeleton-item="under-row"]'),
    ).toHaveLength(1);
    expect(nativeCron?.textContent).toContain("Command");
    expect(nativeCron?.textContent).toContain(
      "The command to run periodically.",
    );
    expect(nativeCron?.querySelectorAll('[data-slot="badge"]')).toHaveLength(0);

    const dockerCron = settingsCard(
      { type: "cron_job", ...dockerSource, schedule: "0 * * * *" },
      "deploy",
    );
    expect(dockerCron?.textContent).toContain("Docker Command");
    expect(dockerCron?.textContent).toContain(
      "Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service.",
    );
    expect(dockerCron?.querySelectorAll('[data-slot="badge"]')).toHaveLength(1);

    const unscheduledCron = settingsCard(
      { type: "cron_job", ...nativeSource, schedule: "" },
      "deploy",
    );
    expect(
      unscheduledCron?.querySelectorAll('[data-skeleton-item="under-row"]'),
    ).toHaveLength(0);
  });

  it("reserves Edge Caching and Maintenance plan-dependent copy and touch controls", () => {
    const paidEdge = settingsCard(web, "edge-caching");
    const cachingEdge = settingsCard(
      { ...web, cacheProfile: "origin-controlled" },
      "edge-caching",
    );
    const freeEdge = settingsCard({ ...web, plan: "free" }, "edge-caching");
    // Render's Last purged row and Purge cache only while the service caches.
    expect(paidEdge?.textContent).not.toContain("Last purged");
    expect(
      cachingEdge?.querySelector('[data-skeleton-row="edge-cache-last-purged"]')
        ?.textContent,
    ).toBe("Last purgedPurge cache");
    expect(
      freeEdge?.querySelector('[data-skeleton-item="paid-only-footer"]')
        ?.textContent,
    ).toContain("Edge Caching is only available for paid instances.");

    const paidMaint = settingsCard(web, "maintenance");
    const freeMaint = settingsCard({ ...web, plan: "free" }, "maintenance");
    expect(paidMaint?.textContent).toContain("Every host this service serves");
    expect(
      freeMaint?.querySelector('[data-skeleton-item="paid-only-footer"]')
        ?.textContent,
    ).toContain("Maintenance mode is only available for paid instances.");
    // Label keeps 20px line-height (no leading-none), matching `<Label className="text-sm">`.
    expect(
      paidMaint?.querySelector('[data-slot="card-content"] .leading-none'),
    ).toBeNull();
  });

  it("reserves touch-responsive controls on every interactive Settings card", () => {
    const webSections = [
      "general",
      "build",
      "deploy",
      "domains",
      "edge-caching",
      "notifications",
      "health-checks",
      "maintenance",
      "delete-or-suspend",
    ] as const;
    for (const section of webSections) {
      // Delete or suspend has no card (w1/m1200): its buttons are the region's.
      const card =
        section === "delete-or-suspend"
          ? settingsRegion(web, section)
          : settingsCard(web, section);
      const touchControls = card?.querySelectorAll(
        ".max-lg\\:h-11, .max-lg\\:min-h-11, .max-lg\\:size-11",
      );
      expect(touchControls?.length ?? 0, `section ${section}`).toBeGreaterThan(
        0,
      );
    }
  });
});

describe("unified resource-table pending frames (w3/m721)", () => {
  const EXPECTED_HEADERS = [
    "",
    "Type",
    "Service Name",
    "Status",
    "Runtime",
    "Data center",
    "Updated",
    "Actions",
  ];

  it.each([
    [
      "OverviewPopulatedSkeleton",
      () => <OverviewPopulatedSkeleton projects={1} rows={2} />,
      false,
    ],
    [
      "BlueprintResourceTableFrame",
      () => <BlueprintResourceTableFrame rows={2} />,
      false,
    ],
    [
      "ProjectEnvironmentSectionSkeleton",
      () => <ProjectEnvironmentSectionSkeleton />,
      true,
    ],
  ])(
    "%s renders Render's unified resource-table columns and matches touch-region action sizing",
    (_, renderFrame, expectsTouchAction) => {
      const { container } = render(renderFrame());
      const headers = [...container.querySelectorAll("thead th")].map(
        (th) => th.textContent?.trim() ?? "",
      );
      expect(headers).toEqual(EXPECTED_HEADERS);

      const firstRow = container.querySelector("tbody tr");
      expect(firstRow).not.toBeNull();
      const actionSkeleton = firstRow!.querySelector("td:last-child > div");
      expect(actionSkeleton).not.toBeNull();
      if (expectsTouchAction) {
        expect(actionSkeleton!.className).toContain("max-lg:size-11");
      } else {
        expect(actionSkeleton!.className).not.toContain("max-lg:size-11");
      }

      // In a touch region each ready column head is a sort button style.css
      // grows to 44px; the frame's static labels stand at that height, or its
      // header row is 4 to 8.5px short at 390px (w1/m764 t006).
      const labels = [
        ...container.querySelectorAll("thead th:not(:first-child) > span"),
      ].filter((span) => !span.classList.contains("sr-only"));
      expect(labels.length).toBeGreaterThan(0);
      for (const label of labels) {
        if (expectsTouchAction) {
          expect(label).toHaveClass(
            "inline-flex",
            "max-lg:h-11",
            "pointer-coarse:h-11",
          );
        } else {
          expect(label).not.toHaveClass("max-lg:h-11");
        }
      }
    },
  );
});

describe("EnvGroupDetailContentSkeleton (w3/168)", () => {
  it("draws metadata (4 cols), variables, secret files, linked services, and footer actions", () => {
    const { container } = render(<EnvGroupDetailContentSkeleton />);
    const frame = container.querySelector<HTMLElement>(
      '[data-route-skeleton="env-group-detail"]',
    )!;
    // Group Metadata: one four-column definition list, matching EnvGroupMetadata.
    const metadata = frame.querySelector<HTMLElement>(
      '[data-skeleton-region="metadata"]',
    )!;
    const dl = metadata.querySelector("dl");
    expect(dl).not.toBeNull();
    expect(dl!.className).toContain("sm:grid-cols-4");
    const terms = [...dl!.querySelectorAll("dt span.invisible")].map(
      (node) => node.textContent,
    );
    expect(terms).toEqual(["Owner", "Environment", "Created", "Updated"]);
    expect(dl!.querySelectorAll("dd")).toHaveLength(4);

    // Environment Variables: Export + Edit actions and one non-touch read row.
    const [envEditor, secretFiles] = frame.querySelectorAll<HTMLElement>(
      '[data-skeleton-region="environment-editor"] [data-slot="card"]',
    );
    expect(envEditor.textContent).toContain("Environment Variables");
    expect(envEditor.textContent).toContain("Export");
    expect(envEditor.textContent).toContain("Edit");
    const envActionBars = [
      ...envEditor.querySelectorAll(
        '[data-slot="card-content"] [data-slot="skeleton"]',
      ),
    ];
    expect(
      envActionBars.some((node) => node.className.includes("max-lg:h-11")),
    ).toBe(false);

    // Secret Files: sits between variables and linked services, with edit-mode
    // actions in its header for the empty-state footprint (w35/006).
    expect(secretFiles.textContent).toContain("Secret Files");
    const secretFilesActions = secretFiles.querySelector(
      '[data-slot="card-action"]',
    );
    expect(secretFilesActions).not.toBeNull();
    expect(secretFilesActions!.textContent).toContain("Add secret file");
    expect(secretFilesActions!.textContent).toContain("Upload files");
    expect(
      secretFiles.querySelector('[data-slot="card-content"] button'),
    ).toBeNull();

    // Linked Services: picker + Link Service button, then one representative
    // linked row while the group's own count is not known (w1/214).
    const linked = frame.querySelector<HTMLElement>(
      '[data-skeleton-region="linked-services"]',
    )!;
    expect(linked.textContent).toContain("Linked Services");
    expect(linked.textContent).toContain("Link Service");
    expect(linked.querySelectorAll("li")).toHaveLength(1);
    expect(linked.textContent).toContain("Unlink");
    expect(linked.querySelector(".border-dashed")).toBeNull();

    const footerActions = frame.querySelector<HTMLElement>(
      '[data-skeleton-region="footer-actions"]',
    )!;
    expect(footerActions.textContent).toContain("Delete Env Group");
    expect(footerActions.textContent).toContain("Clone Env Group");
  });

  it("draws the group's own linked rows when the count is known, and the empty box for none (w1/214)", () => {
    const linkedRegion = (count: number) => {
      const { container, unmount } = render(
        <EnvGroupDetailContentSkeleton
          group={{
            envVarKeys: [],
            secretFileNames: [],
            serviceLinks: Array.from({ length: count }, (_, i) => `srv-${i}`),
          }}
        />,
      );
      const region = container.querySelector<HTMLElement>(
        '[data-skeleton-region="linked-services"]',
      )!;
      const drawn = {
        rows: region.querySelectorAll("li").length,
        emptyBox: region.querySelector(".border-dashed") != null,
        text: region.textContent,
      };
      unmount();
      return drawn;
    };

    expect(linkedRegion(3)).toMatchObject({ rows: 3, emptyBox: false });
    const none = linkedRegion(0);
    expect(none).toMatchObject({ rows: 0, emptyBox: true });
    expect(none.text).toContain(en["envGroups.noLinkedServices"]);
  });
});
