import { render, screen } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { describe, expect, it, vi } from "vitest";
import en from "@/i18n/resources-en";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";
import { NAV_GROUPS } from "../dashboard-nav";

vi.mock("@/features/build-sources/hooks/use-build-source", () => ({
  useBuildSource: () => ({
    buildSource: { id: "bs-1", name: "api-image" },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroup: () => ({
    group: { id: "evg-1", name: "shared-env", environmentId: null },
  }),
}));

vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useEnvGroupScopeIndex: () => ({
    projects: [],
    environments: [],
    byId: new Map(),
    ready: true,
  }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprint", () => ({
  useBlueprint: () => ({
    blueprint: { id: "exs-1", name: "platform" },
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: () => ({
    blueprints: [{ id: "exs-1", name: "platform" }],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/blueprints/hooks/use-cached-blueprints", () => ({
  useCachedBlueprints: () => [{ id: "exs-1", name: "platform" }],
}));

vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroup: () => ({
    group: {
      id: "sbg-1",
      name: "Default",
      isDefault: true,
      environmentId: null,
    },
    loading: false,
    error: undefined,
    notFound: false,
    refetch: vi.fn(),
  }),
  useCachedSandboxGroup: () => null,
}));

vi.mock("@/features/webhooks/hooks/use-webhook", () => ({
  useWebhook: () => ({
    endpoint: {
      id: "whk-1",
      name: "Deploy hook",
      url: "https://hooks.example.com/deploy",
      ownerId: "tea-one",
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: (id: string) => ({
    service: { id, name: "web-api", type: "web_service" },
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));

vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceName: () => null,
  useCachedServiceType: () => null,
  useCachedServiceShellAccess: () => null,
  useCachedUpgradeDialog: () => false,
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

const NAV_ITEMS = NAV_GROUPS.flatMap((group) => group.items);
const UNKNOWN_FALLBACK_PATH = "/__unknown-breadcrumb-sentinel";
const EXTRA_BREADCRUMB_PATHS = [
  "/new",
  "/settings",
  "/webhooks/new",
  "/automations/new",
  "/build-sources/new",
  "/blueprint/new",
  "/new/env-group",
  "/sandbox-group/new",
  "/web/new",
  "/services",
  "/services/$serviceId",
  "/build-sources/$buildSourceId",
  "/env-groups/$groupId",
  "/blueprints/$blueprintId",
  "/sandbox-groups/$sandboxGroupId",
  "/sandboxes/$sandboxId",
  "/sandbox-snapshots/$snapshotId",
  "/webhook/$webhookId",
  "/billing/update-plan",
  "/billing/update-plan-preview",
  "/billing/update-plan-confirm",
  "/$",
];

type RenderedBreadcrumbLink = {
  text: string;
  href: string | null;
  ariaLabel: string | null;
  ariaCurrent: string | null;
  dataStatus: string | null;
};

async function renderBreadcrumb(pathname: string) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const paths = [
    ...new Set([
      ...NAV_ITEMS.map((item) => item.to),
      ...EXTRA_BREADCRUMB_PATHS,
      UNKNOWN_FALLBACK_PATH,
    ]),
  ];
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
  const links: RenderedBreadcrumbLink[] = Array.from(
    nav.querySelectorAll("a"),
  ).map((anchor) => ({
    text: anchor.textContent?.trim() ?? "",
    href: anchor.getAttribute("href"),
    ariaLabel: anchor.getAttribute("aria-label"),
    ariaCurrent: anchor.getAttribute("aria-current"),
    dataStatus: anchor.getAttribute("data-status"),
  }));
  view.unmount();
  return { text, iconClass, links };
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

describe("create-page and ancestor breadcrumbs (w3-routine/206)", () => {
  it.each([
    {
      path: "/webhooks/new",
      parentHref: "/webhooks",
      parentLabel: en["common.navWebhooks"],
      leafLabel: en["webhooks.newTitle"],
    },
    {
      path: "/automations/new",
      parentHref: "/automations",
      parentLabel: en["common.navAutomations"],
      leafLabel: en["agentAutomations.createTitle"],
    },
    {
      path: "/build-sources/new",
      parentHref: "/build-sources",
      parentLabel: en["common.navBuildSources"],
      leafLabel: en["buildSources.createTitle"],
    },
    {
      path: "/blueprint/new",
      parentHref: "/blueprints",
      parentLabel: en["common.navBlueprints"],
      leafLabel: en["blueprints.createTitle"],
    },
    {
      path: "/new/env-group",
      parentHref: "/env-groups",
      parentLabel: en["common.navEnvGroups"],
      leafLabel: en["envGroups.newButton"],
    },
    {
      path: "/sandbox-group/new",
      parentHref: "/sandbox-groups",
      parentLabel: en["common.navSandboxGroups"],
      leafLabel: en["sandboxGroups.createTitle"],
    },
    {
      path: "/new",
      parentHref: "/",
      parentLabel: en["common.navProjects"],
      leafLabel: en["services.createTitle"],
    },
    {
      path: "/settings",
      parentHref: "/",
      parentLabel: en["common.navProjects"],
      leafLabel: en["common.userMenuSettings"],
    },
  ])(
    "renders a non-current parent link on $path",
    async ({ path, parentHref, parentLabel, leafLabel }) => {
      const result = await renderBreadcrumb(path);
      expect(result.links).toHaveLength(1);
      expect(result.links[0]).toEqual({
        text: parentLabel,
        href: parentHref,
        ariaLabel: parentLabel,
        ariaCurrent: null,
        dataStatus: null,
      });
      expect(result.text).toContain(parentLabel);
      expect(result.text).toContain(leafLabel);
    },
  );

  it.each([
    {
      path: "/web/new",
      parentHref: "/",
      parentLabel: en["common.navProjects"],
    },
    {
      path: "/build-sources/bs-1",
      parentHref: "/build-sources",
      parentLabel: en["common.navBuildSources"],
    },
    {
      path: "/env-groups/evg-1",
      parentHref: "/env-groups",
      parentLabel: en["common.navEnvGroups"],
    },
    {
      path: "/blueprints/exs-1",
      parentHref: "/blueprints",
      parentLabel: en["common.navBlueprints"],
    },
    {
      path: "/sandbox-groups/sbg-1",
      parentHref: "/sandbox-groups",
      parentLabel: en["common.navSandboxGroups"],
    },
    {
      path: "/webhook/whk-1",
      parentHref: "/",
      parentLabel: en["common.navProjects"],
      then: ["/webhooks"],
    },
  ])(
    "does not mark the section it starts with current on $path",
    async ({ path, parentHref, parentLabel, then = [] }) => {
      const result = await renderBreadcrumb(path);
      expect(result.links.slice(1).map((link) => link.href)).toEqual(then);
      expect(result.links[0]).toEqual({
        text: parentLabel,
        href: parentHref,
        ariaLabel: parentLabel,
        ariaCurrent: null,
        dataStatus: null,
      });
    },
  );

  it("keeps /webhooks and /automations list pages single-crumb without parent links", async () => {
    const webhooks = await renderBreadcrumb("/webhooks");
    expect(webhooks.text).toBe(en["common.navWebhooks"]);
    expect(webhooks.links).toEqual([]);

    const automations = await renderBreadcrumb("/automations");
    expect(automations.text).toBe(en["common.navAutomations"]);
    expect(automations.links).toEqual([]);
  });
});

describe("catch-all /$ Overview fallback breadcrumbs (w3-routine/218)", () => {
  it.each([
    "/settings/account",
    "/notifications/extra",
    "/network-access/extra",
    "/workspace/settings/extra",
    "/agents/extra/sub",
    "/webhooks/extra/sub",
    "/sandboxes",
    "/sandboxes/a/b",
    "/sandbox-snapshots",
    "/sandbox-snapshots/a/b",
    "/unknown-path",
  ])(
    "renders the Projects breadcrumb for unrouted %s caught by /$",
    async (path) => {
      const result = await renderBreadcrumb(path);
      expect(result.text).toBe(en["common.navProjects"]);
      expect(result.iconClass).toContain("lucide-folder-kanban");
      expect(result.links).toEqual([]);
    },
  );

  it.each([
    ["/notifications", en["common.navNotifications"], "lucide-bell"],
    ["/network-access", en["common.navNetworkAccess"], "lucide-shield"],
    [
      "/workspace/settings",
      en["common.topbarWorkspaceSettings"],
      "lucide-settings",
    ],
    ["/agents", en["common.navAgents"], "lucide-bot"],
    ["/billing", en["common.navUsage"], "lucide-credit-card"],
  ] as const)(
    "keeps the section breadcrumb on valid route %s",
    async (path, expectedLabel, expectedIcon) => {
      const result = await renderBreadcrumb(path);
      expect(result.text).toBe(expectedLabel);
      expect(result.iconClass).toContain(expectedIcon);
    },
  );
});

describe("direct sandbox and snapshot link breadcrumbs (w3-routine/221)", () => {
  it.each([
    {
      path: "/sandboxes/sbx-123",
      leafLabel: en["sandboxGroupPages.navSandboxes"],
    },
    {
      path: "/sandbox-snapshots/snp-123",
      leafLabel: en["sandboxGroupPages.navSnapshots"],
    },
  ])(
    "renders clickable Sandbox Groups parent link and $leafLabel leaf on $path",
    async ({ path, leafLabel }) => {
      const result = await renderBreadcrumb(path);
      expect(result.links).toEqual([
        {
          text: en["common.navSandboxGroups"],
          href: "/sandbox-groups",
          ariaLabel: en["common.navSandboxGroups"],
          ariaCurrent: null,
          dataStatus: null,
        },
      ]);
      expect(result.text).toContain(en["common.navSandboxGroups"]);
      expect(result.text).toContain(leafLabel);
      expect(result.text).not.toBe(en["common.appName"]);
      expect(result.iconClass).toContain("lucide-box");
      expect(result.iconClass).not.toContain("lucide-globe-2");
    },
  );
});

describe("billing plan-change breadcrumbs (w3-routine/224)", () => {
  it.each([
    "/billing/update-plan",
    "/billing/update-plan-preview",
    "/billing/update-plan-confirm",
  ])(
    "renders clickable Billing parent link and Change plan leaf on %s",
    async (path) => {
      const result = await renderBreadcrumb(path);
      expect(result.links).toEqual([
        {
          text: en["common.navUsage"],
          href: "/billing",
          ariaLabel: en["common.navUsage"],
          ariaCurrent: null,
          dataStatus: null,
        },
      ]);
      expect(result.text).toBe(
        `${en["common.navUsage"]}${en["workspaces.updatePlanPageTitle"]}`,
      );
      expect(result.iconClass).toContain("lucide-credit-card");
    },
  );

  it("keeps /billing single-crumb without parent links", async () => {
    const result = await renderBreadcrumb("/billing");
    expect(result.text).toBe(en["common.navUsage"]);
    expect(result.links).toEqual([]);
  });
});

describe("Render /services home alias breadcrumbs (w3-routine/226)", () => {
  it.each(["/services", "/services/"])(
    "renders Projects with FolderKanban icon on %s instead of appName fallback",
    async (path) => {
      const result = await renderBreadcrumb(path);
      expect(result.text).toBe(en["common.navProjects"]);
      expect(result.text).not.toBe(en["common.appName"]);
      expect(result.iconClass).toContain("lucide-folder-kanban");
      expect(result.iconClass).not.toContain("lucide-globe-2");
      expect(result.links).toEqual([]);
    },
  );

  it("keeps /services/$serviceId routed through ServiceBreadcrumbs", async () => {
    const result = await renderBreadcrumb("/services/srv-1");
    expect(result.text).toContain(en["common.navProjects"]);
    expect(result.text).toContain("web-api");
    expect(result.links).toEqual([
      {
        text: en["common.navProjects"],
        href: "/",
        ariaLabel: en["common.navProjects"],
        ariaCurrent: null,
        dataStatus: null,
      },
    ]);
  });
});
