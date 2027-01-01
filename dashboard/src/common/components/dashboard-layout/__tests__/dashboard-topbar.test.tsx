import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderToString } from "react-dom/server";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";
import { GlobalSearch } from "../global-search";
import { HelpMenu } from "../dashboard-header";
import type { ServiceView } from "@/features/services/types";

const mocks = vi.hoisted(() => ({
  // The `Server` read still in flight, and what the cache already names the
  // service meanwhile (the workspace's list, after a click from it, w3/119).
  serverLoading: false,
  cachedName: null as string | null,
  cachedType: null as string | null,
  service: {
    id: "srv-api",
    name: "storefront-api",
    type: "web_service",
    // The trail places the service by its own read (w3-routine/234).
    projectId: "prj-storefront",
    environmentId: "env-production",
  },
  services: [
    { id: "srv-api", name: "storefront-api", type: "web_service" },
    { id: "srv-worker", name: "queue-worker", type: "background_worker" },
    { id: "srv-billing", name: "billing-api", type: "web_service" },
    // Renamed: its immutable name and slug stay in its host (w4/147).
    {
      id: "srv-dash",
      name: "eden-dash-v3",
      immutableName: "block-eden-mono",
      slug: "block-eden-mono",
      type: "web_service",
    },
  ],
  projects: [
    {
      id: "prj-storefront",
      name: "Storefront",
      ownerId: "tea-one",
      serviceIds: ["srv-api", "srv-worker"],
      databaseIds: [],
      keyValueIds: [],
    },
    {
      id: "prj-billing",
      name: "Billing",
      ownerId: "tea-one",
      serviceIds: ["srv-billing"],
      databaseIds: [],
      keyValueIds: [],
    },
  ],
  environments: [
    {
      id: "env-production",
      projectId: "prj-storefront",
      name: "Production",
      ownerId: "tea-one",
      createdAt: null,
      serviceIds: ["srv-api", "srv-worker"],
      databaseIds: [],
      keyValueIds: [],
      envGroupIds: [],
      protectedStatus: "unprotected",
      networkIsolationEnabled: false,
      ipAllowListEntries: [],
    },
  ],
}));

vi.mock("@/features/services/hooks/use-server", () => ({
  useServer: () => ({
    service: mocks.serverLoading ? null : (mocks.service as ServiceView),
    loading: mocks.serverLoading,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));

vi.mock("@/features/services/hooks/use-cached-service-type", () => ({
  useCachedServiceName: () => mocks.cachedName,
  useCachedServiceType: () => mocks.cachedType,
  useCachedServiceShellAccess: () => null,
  useCachedUpgradeDialog: () => false,
}));

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: mocks.services.map((row) => ({
      phase: "Running",
      ...row,
    })) as ServiceView[],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: mocks.projects,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: mocks.environments,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: { projects: mocks.projects, environments: mocks.environments },
    error: undefined,
  }),
}));

vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => ({
    databases: [{ id: "dpg-main", name: "primary-db", status: "available" }],
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => ({
    keyValues: [
      { id: "red-cache", name: "session-cache", status: "available" },
    ],
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/build-sources/hooks/use-build-sources-list", () => ({
  useBuildSourcesList: () => ({
    buildSources: [],
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: () => ({
    blueprints: [{ id: "blp-forum", name: "discourse_docker" }],
    loading: false,
    error: undefined,
  }),
}));

vi.mock("@/features/webhooks/hooks/use-webhooks", () => ({
  useWebhooks: () => ({ endpoints: [], loading: false }),
}));
vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroups: () => ({ groups: [], loading: false }),
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({
    groups: [{ id: "evg-shared", name: "Shared secrets" }],
    loading: false,
    error: undefined,
  }),
}));

function buildRouter(pathname: string, component: () => React.ReactNode) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const index = createRoute({
    getParentRoute: () => root,
    path: "/",
    component,
  });
  const service = createRoute({
    getParentRoute: () => root,
    path: "/services/$serviceId/$",
    component,
  });
  const project = createRoute({
    getParentRoute: () => root,
    path: "/project/$projectId",
    component: () => null,
  });
  const database = createRoute({
    getParentRoute: () => root,
    path: "/databases/$databaseId",
    component: () => null,
  });
  const keyValue = createRoute({
    getParentRoute: () => root,
    path: "/keyvalue/$keyValueId",
    component: () => null,
  });
  const envGroup = createRoute({
    getParentRoute: () => root,
    path: "/env-groups/$groupId",
    component: () => null,
  });
  const blueprint = createRoute({
    getParentRoute: () => root,
    path: "/blueprints/$blueprintId",
    component: () => null,
  });
  return createRouter({
    routeTree: root.addChildren([
      index,
      service,
      project,
      database,
      keyValue,
      envGroup,
      blueprint,
    ]),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
}

beforeEach(() => {
  mocks.service.id = "srv-api";
  mocks.service.name = "storefront-api";
  mocks.serverLoading = false;
  mocks.cachedName = null;
  mocks.cachedType = null;
  mocks.projects[0].serviceIds = ["srv-api", "srv-worker"];
  mocks.environments[0].serviceIds = ["srv-api", "srv-worker"];
});

// The documents bex offers: none, unless a test says so.
const offered = vi.hoisted(() => ({ documents: [] as { id: string }[] }));
vi.mock("@/features/documents/hooks/use-documents", () => ({
  useDocuments: () => offered,
}));

/** The search palette's headings, in order. */
const headings = () =>
  [...document.querySelectorAll("[cmdk-group-heading]")].map(
    (heading) => heading.textContent,
  );

describe("dashboard topbar navigation", () => {
  it("lists Render's Help entries in order, a divider, then Contact support", async () => {
    const user = userEvent.setup();
    render(<HelpMenu />);

    await user.click(
      screen.getByRole("button", { name: "Help and resources" }),
    );
    await screen.findByRole("menuitem", { name: "Documentation" });

    const items = screen.getAllByRole("menuitem");
    expect(
      items.map((item) => [item.textContent, item.getAttribute("href")]),
    ).toEqual([
      ["Documentation", "https://bex.co/docs"],
      ["API reference", "https://bex.co/docs/platform/api-reference"],
      ["MCP Server", "https://bex.co/docs/mcp-server"],
      ["Community", "https://discord.gg/eWZvE4RSBw"],
      ["Feedback", "https://github.com/bex-co/bex/issues/new"],
      ["Contact support", "mailto:support@bex.co"],
    ]);
    for (const item of items.slice(0, 5)) {
      expect(item).toHaveAttribute("target", "_blank");
    }
    expect(items[5]).not.toHaveAttribute("target");
    const separators = screen.getAllByRole("separator");
    expect(separators).toHaveLength(1);
    expect(
      items[4].compareDocumentPosition(separators[0]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      separators[0].compareDocumentPosition(items[5]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByRole("menuitem", { name: "CLI guide" }),
    ).not.toBeInTheDocument();
  });

  it("adds Compliance and documents above Contact support once there is a document (w4/m1211)", async () => {
    const user = userEvent.setup();
    offered.documents = [{ id: "handbook" }];
    const router = buildRouter("/", HelpMenu);
    render(<RouterProvider router={router} />);

    await user.click(
      await screen.findByRole("button", { name: "Help and resources" }),
    );
    const entry = await screen.findByRole("menuitem", {
      name: "Compliance and documents",
    });
    expect(entry).toHaveAttribute("href", "/documents");
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual([
      "Documentation",
      "API reference",
      "MCP Server",
      "Community",
      "Feedback",
      "Compliance and documents",
      "Contact support",
    ]);
    expect(
      screen.getByRole("separator").compareDocumentPosition(entry) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    offered.documents = [];
  });

  it("shows a switchable project / environment / service hierarchy", async () => {
    const user = userEvent.setup();
    const router = buildRouter(
      "/services/srv-api/settings",
      DashboardBreadcrumbs,
    );
    render(<RouterProvider router={router} />);

    expect(
      await screen.findByRole("navigation", { name: "Breadcrumbs" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Storefront" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Production" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Switch service" }));
    expect(
      await screen.findByRole("menuitem", { name: /queue-worker/ }),
    ).toHaveAttribute("href", "/services/srv-worker");
    expect(
      screen.queryByRole("menuitem", { name: /billing-api/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("menuitem", { name: "All resources" }),
    ).toHaveAttribute("href", "/");
  });

  // w3-routine/234: lists read before the service was created do not hold
  // it. The trail is placed by the service's own read, which does, and the
  // service stays in its own switcher.
  it("places a service the cached Projects and Environments lists do not hold yet", async () => {
    const user = userEvent.setup();
    mocks.projects[0].serviceIds = ["srv-worker"];
    mocks.environments[0].serviceIds = ["srv-worker"];
    render(
      <RouterProvider
        router={buildRouter("/services/srv-api/settings", DashboardBreadcrumbs)}
      />,
    );

    expect(
      await screen.findByRole("link", { name: "Storefront" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Production" }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Switch service" }));
    expect(
      await screen.findByRole("menuitem", { name: /storefront-api/ }),
    ).toHaveAttribute("href", "/services/srv-api");
    expect(
      screen.getByRole("menuitem", { name: /queue-worker/ }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("menuitem", { name: /billing-api/ }),
    ).not.toBeInTheDocument();
  });

  // w3/119: the header's frame names the service from the list cache while
  // its read loads; the service crumb must not read the id beside it.
  it("names the service from the cache while its read loads, the id with nothing cached", async () => {
    mocks.serverLoading = true;
    mocks.cachedName = "storefront-api";
    mocks.cachedType = "cron_job";
    const view = render(
      <RouterProvider
        router={buildRouter("/services/srv-api/settings", DashboardBreadcrumbs)}
      />,
    );
    const crumb = await screen.findByRole("link", { name: "storefront-api" });
    expect(crumb.querySelector(".lucide-clock")).toBeInTheDocument();
    expect(screen.queryByText("srv-api")).not.toBeInTheDocument();
    view.unmount();

    mocks.cachedName = null;
    mocks.cachedType = null;
    render(
      <RouterProvider
        router={buildRouter("/services/srv-api/settings", DashboardBreadcrumbs)}
      />,
    );
    const unread = await screen.findByRole("link", { name: "srv-api" });
    // No icon: a guessed type would be the wrong one.
    expect(unread.querySelector("svg")).toBeNull();
  });

  it("lets the crumbs shrink so long labels truncate instead of overlapping Search (w4/374)", async () => {
    const router = buildRouter(
      "/services/srv-api/settings",
      DashboardBreadcrumbs,
    );
    render(<RouterProvider router={router} />);

    for (const name of ["Storefront", "Production", "storefront-api"]) {
      const crumb = await screen.findByRole("link", { name });
      // A `shrink-0` kept every crumb at content width until it painted over
      // the header's Search button.
      const tokens = crumb.className.split(/\s+/);
      expect(tokens).toContainEqual(expect.stringMatching(/^shrink-\[/));
      expect(tokens).not.toContain("shrink-0");
      expect(crumb.querySelector(".truncate")).toHaveTextContent(name);
    }
  });

  it("renders the platform-neutral shortcut on the server, then the Mac glyph after mount", async () => {
    // Regression for the every-page React #418: on a non-Mac SSR host
    // navigator.platform is not "MacIntel", so reading it during render made
    // the Mac client's first paint ("⌘ K") disagree with the server ("Ctrl K")
    // — a hydration text mismatch on every page (this lives in the header).
    // Force a Mac platform and assert the SERVER render is still "Ctrl K" (so
    // the client's first render can match it), then that the client swaps to
    // "⌘ K" only after mount.
    const original = Object.getOwnPropertyDescriptor(navigator, "platform");
    Object.defineProperty(navigator, "platform", {
      value: "MacIntel",
      configurable: true,
    });
    try {
      const ssrRouter = buildRouter("/", GlobalSearch);
      await ssrRouter.load();
      const html = renderToString(<RouterProvider router={ssrRouter} />);
      expect(html).toContain("Ctrl K");
      expect(html).not.toContain("⌘");

      const router = buildRouter("/", GlobalSearch);
      render(<RouterProvider router={router} />);
      // After mount, platform detection upgrades the hint to the Mac glyph.
      await waitFor(() => expect(screen.getByText("⌘ K")).toBeInTheDocument());
    } finally {
      if (original) {
        Object.defineProperty(navigator, "platform", original);
      }
    }
  });

  it("opens workspace-wide search with the keyboard and navigates to a resource", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    expect(
      await screen.findByPlaceholderText("Search pages and resources…"),
    ).toBeInTheDocument();
    // cmdk's label prop names the combobox (m101/t011); aria-label alone is not enough.
    expect(
      screen.getByRole("combobox", { name: "Search" }),
    ).toBeInTheDocument();
    await user.type(screen.getByRole("combobox"), "database");
    expect(screen.getByText("primary-db")).toBeInTheDocument();
    expect(screen.getByText("session-cache")).toBeInTheDocument();

    await user.clear(screen.getByRole("combobox"));
    await user.type(screen.getByRole("combobox"), "storefront-api");
    await user.click(screen.getByText("storefront-api"));
    expect(router.state.location.pathname).toBe("/services/srv-api");
  });

  // w39/m8: the result is the router's own link. An `onSelect` beside it would
  // navigate a second time.
  it.each(["click", "Enter"])("navigates once on a plain %s", async (how) => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);
    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await user.type(await screen.findByRole("combobox"), "storefront-api");
    const navigate = vi.spyOn(router, "navigate");
    const row = await screen.findByRole("option", {
      name: /^storefront-api Web Service Storefront \/ Production/,
    });
    await (how === "click" ? user.click(row) : user.keyboard("{Enter}"));
    expect(router.state.location.pathname).toBe("/services/srv-api");
    expect(navigate).toHaveBeenCalledOnce();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  // w6/m50: cmdk's bundled fuzzy scorer treated a subsequence match against a
  // resource's ~20-char id as relevant, so a short realistic query like "db"
  // returned most of the workspace instead of narrowing it. Names are fuzzy
  // since w39/m7, at Render's threshold; ids stay literal.
  it("narrows to only resources whose name, id or type the query matches, dropping unrelated ones (w6/m50)", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    // None of storefront-api / queue-worker / billing-api / the projects /
    // key value / env group contain "db" — only the "primary-db" database does.
    await user.type(screen.getByRole("combobox"), "db");

    expect(await screen.findByText("primary-db")).toBeInTheDocument();
    expect(screen.queryByText("storefront-api")).not.toBeInTheDocument();
    expect(screen.queryByText("queue-worker")).not.toBeInTheDocument();
    expect(screen.queryByText("billing-api")).not.toBeInTheDocument();
    expect(screen.queryByText("Storefront")).not.toBeInTheDocument();
    expect(screen.queryByText("Billing")).not.toBeInTheDocument();
    expect(screen.queryByText("session-cache")).not.toBeInTheDocument();
  });

  // w4/147: a renamed service answers to its original name and slug, and
  // blueprints are indexed.
  it("finds a renamed service by its original name, showing why it matched", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    await user.type(screen.getByRole("combobox"), "block-eden-mono");

    expect(await screen.findByText("eden-dash-v3")).toBeInTheDocument();
    expect(screen.getByText("block-eden-mono")).toBeInTheDocument();
    expect(screen.queryByText("storefront-api")).not.toBeInTheDocument();
  });

  it("finds a blueprint by name and opens it", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    await user.type(screen.getByRole("combobox"), "discourse");

    await user.click(await screen.findByText("discourse_docker"));
    expect(router.state.location.pathname).toBe("/blueprints/blp-forum");
  });

  it("still finds a resource by a raw id fragment (w6/m50)", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    // "dpg-ma" only appears in the database's id (dpg-main), not its name
    // (primary-db) or type — a pure id-fragment paste.
    await user.type(screen.getByRole("combobox"), "dpg-ma");

    expect(await screen.findByText("primary-db")).toBeInTheDocument();
    expect(screen.queryByText("session-cache")).not.toBeInTheDocument();
  });

  // w6/046: with shouldFilter={false}, cmdk never prunes an itemless group —
  // the pages' heading floated over zero children whenever a query matched
  // only resources (and the resources' had the mirror-image artifact).
  it("hides the Shortcuts heading when a query matches only resources (w6/046)", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    // "primary-db" matches only the primary-db database, zero navigation pages.
    await user.type(screen.getByRole("combobox"), "primary-db");

    expect(await screen.findByText("primary-db")).toBeInTheDocument();
    expect(headings()).toEqual(["Services"]);
  });

  it("hides the resource headings when a query matches only pages (w6/046)", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    // "webhooks" matches only the Webhooks nav page — no resource name, id,
    // or type-label contains it.
    await user.type(screen.getByRole("combobox"), "webhooks");

    expect(
      await screen.findByRole("option", { name: "Webhooks" }),
    ).toBeInTheDocument();
    expect(headings()).toEqual(["Shortcuts"]);
  });

  it("shows the empty state when the query matches nothing (w6/m50)", async () => {
    const user = userEvent.setup();
    const router = buildRouter("/", GlobalSearch);
    render(<RouterProvider router={router} />);

    await screen.findByRole("button", { name: "Search" });
    fireEvent.keyDown(document, { key: "k", metaKey: true });
    await screen.findByPlaceholderText("Search pages and resources…");
    await user.type(screen.getByRole("combobox"), "zzznonexistentxyz999");

    expect(
      await screen.findByText("No matching pages or resources."),
    ).toBeInTheDocument();
  });
});
