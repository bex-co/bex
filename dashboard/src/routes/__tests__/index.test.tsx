import { afterEach, describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
} from "@tanstack/react-router";
import { HomePage } from "@/features/projects/pages/home-page";
import { Route } from "../index";
import { Route as ServicesIndexRoute } from "../services.index";
import { Route as SplatRoute } from "../$";
import { OverviewPageSkeleton } from "@/common/components/route-skeletons";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { memoryStorage } from "@/test/mocks/storage";

// The Overview page (Render parity: dashboard.render.com's workspace
// homepage — a project card grid + an ungrouped-resources table) is a pure
// client of the services/databases/key-value/projects hooks; mock them so
// the test drives the list/loading/error/empty/grouped states directly.
const servicesState: {
  services: ServiceView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<ServiceView[]>;
} = {
  services: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
};
// Service row actions guard moves against stranding a linked env group
// (w4/m238); the home page renders them, so the guard needs a resolved stub.
vi.mock("@/features/env-groups/hooks/use-stranded-link-guard", () => ({
  useStrandedLinkGuard: () => ({
    groups: [],
    ready: true,
    loading: false,
    error: undefined,
    retry: () => undefined,
    strandedFor: () => [],
    scopeNameFor: () => undefined,
  }),
}));
// "+ New > Sandbox Group" reads the workspace's environments while it is open
// (w22/m412). This file's Apollo stub answers no projects or environments, and
// hands the hook a new client on every render, so a resolved empty index stands
// in: the dialog is then its name-only form, as before.
const resolvedEnvironmentIndex = vi.hoisted(() => ({
  ready: true,
  loading: false,
  error: undefined,
  projects: [],
  environments: [],
  byId: new Map(),
  retry: () => undefined,
}));
vi.mock(
  "@/features/env-groups/hooks/use-env-group-scope-index",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/env-groups/hooks/use-env-group-scope-index")
    >()),
    useWorkspaceEnvironmentIndex: () => resolvedEnvironmentIndex,
  }),
);
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => servicesState,
}));

const run = vi.fn();
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({ pending: null, run }),
}));

vi.mock("@/features/capabilities/hooks/use-resource-actions", async () => {
  const { mockAllowedResourceActions } =
    await import("@/test/mocks/resource-actions");
  return mockAllowedResourceActions();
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

const databasesState: {
  databases: DatabaseView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<DatabaseView[]>;
  startPolling: (ms: number) => void;
  stopPolling: () => void;
} = {
  databases: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
  startPolling: vi.fn(),
  stopPolling: vi.fn(),
};
// The empty-workspace getting-started card (ADR075 D2) reads these.
const gettingStarted = vi.hoisted(() => ({ gitConnected: false, members: 1 }));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnections: () => ({
    connections: [],
    connected: gettingStarted.gitConnected,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/team/hooks/use-team", () => ({
  useTeam: () => ({
    members: Array.from({ length: gettingStarted.members }, (_, i) => ({
      id: `m${i}`,
    })),
    invites: [],
    loading: false,
    canManage: true,
  }),
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => databasesState,
}));

const keyValuesState: {
  keyValues: KeyValueView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<KeyValueView[]>;
  startPolling: (ms: number) => void;
  stopPolling: () => void;
} = {
  keyValues: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => []),
  startPolling: vi.fn(),
  stopPolling: vi.fn(),
};
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => keyValuesState,
}));

const projectsState: {
  projects: ProjectView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = {
  projects: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => undefined),
};
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => projectsState,
}));

// DatabaseRowActions/KeyValueRowActions call their lifecycle hooks
// unconditionally (not gated behind the closed "•••" menu).
vi.mock("@/features/databases/hooks/use-database-lifecycle", () => ({
  useDatabaseLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value-lifecycle", () => ({
  useKeyValueLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
const createProject = vi.fn();
vi.mock("@/features/projects/hooks/use-create-project", () => ({
  useCreateProject: () => ({ create: createProject, busy: false }),
}));
// The sandbox group dialog mounts with the page too; its hook is stubbed like
// the other create hooks (the constants the dialog reads stay real).
const createSandboxGroup = vi.fn();
vi.mock(
  "@/features/sandbox-groups/hooks/use-create-sandbox-group",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-groups/hooks/use-create-sandbox-group")
    >()),
    useCreateSandboxGroup: () => ({
      create: createSandboxGroup,
      busy: false,
      refusal: null,
      clearRefusal: vi.fn(),
    }),
  }),
);
// The sandbox group dialog's Environment selector reads environments over
// Apollo when OPEN — same stub keyvalue.new.test.tsx uses.
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({
    environments: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => undefined),
  }),
}));

// The ungrouped list's selection toolbar (w4/m550): its Move writes through
// the four environment setters and lists the workspace's environments from a
// watched query, so both are stubbed here as the environment card's tests do.
const setServices = vi.fn();
const setDatabases = vi.fn();
const setKeyValues = vi.fn();
vi.mock("@/features/environments/hooks/use-set-environment-services", () => ({
  useSetEnvironmentServices: () => ({ setServices, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-databases", () => ({
  useSetEnvironmentDatabases: () => ({ setDatabases, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-keyvalues", () => ({
  useSetEnvironmentKeyValues: () => ({ setKeyValues, busyId: null }),
}));
vi.mock("@/features/environments/hooks/use-set-environment-env-groups", () => ({
  useSetEnvironmentEnvGroups: () => ({ setEnvGroups: vi.fn(), busyId: null }),
}));
vi.mock(
  "@/features/sandbox-groups/hooks/use-set-sandbox-group-environment",
  () => ({
    useSetSandboxGroupEnvironment: () => ({
      setGroupsEnvironment: vi.fn(async () => new Set<string>()),
      busyId: null,
    }),
  }),
);
const moveTargets = vi.hoisted(() => ({
  current: [] as Array<{ environment: EnvironmentView; label: string }>,
}));
vi.mock("@/features/projects/hooks/use-workspace-move-targets", () => ({
  useWorkspaceMoveTargets: () => moveTargets.current,
}));

function svc(overrides: Partial<ServiceView> = {}): ServiceView {
  return {
    id: "app",
    name: "app",
    slug: null,
    type: "web_service",
    suspended: false,
    phase: "Running",
    url: "https://app.onbex.co",
    internalAddress: null,
    createdAt: null,
    sshAddress: null,
    replicas: 1,
    revision: "r1",
    plan: null,
    idleTTLSeconds: null,
    schedule: null,
    command: null,
    runs: [],
    repo: null,
    branch: null,
    rootDir: null,
    runtime: null,
    builder: null,
    buildCommand: null,
    startCommand: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
    autoDeploy: null,
    autoDeployTrigger: null,
    notifyOnFail: null,
    notificationsToSend: null,
    healthCheckPath: null,
    maxShutdownDelaySeconds: null,
    preDeployCommand: null,
    renderSubdomainPolicy: null,
    publishPath: null,
    routes: [],
    headers: [],
    ipAllowList: null,
    ipAllowListEntries: null,
    maintenanceMode: null,
    outboundIps: null,
    ...overrides,
  };
}

function db(overrides: Partial<DatabaseView> = {}): DatabaseView {
  return {
    id: "shop-db",
    name: "shop-db",
    status: "available",
    plan: "free",
    version: "18",
    diskSizeGB: 1,
    createdAt: null,
    public: false,
    suspended: "not_suspended",
    ...overrides,
  };
}

function kv(overrides: Partial<KeyValueView> = {}): KeyValueView {
  return {
    id: "sessions-cache",
    name: "sessions-cache",
    status: "available",
    plan: "starter",
    version: "8",
    createdAt: null,
    externalHost: null,
    public: false,
    suspended: false,
    ...overrides,
  };
}

function renderHomePage(initialPath = "/") {
  const rootRoute = createRootRoute();
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: HomePage,
    validateSearch: Route.options.validateSearch,
  });
  const databaseRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/databases/$databaseId",
    component: () => <p>Database destination</p>,
  });
  const projectRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/$projectId",
    component: () => <p>Project destination</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute, databaseRoute, projectRoute]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  vi.clearAllMocks();
  servicesState.services = [];
  servicesState.loading = false;
  servicesState.error = undefined;
  databasesState.databases = [];
  databasesState.loading = false;
  databasesState.error = undefined;
  keyValuesState.keyValues = [];
  keyValuesState.loading = false;
  keyValuesState.error = undefined;
  projectsState.projects = [];
  projectsState.loading = false;
  projectsState.error = undefined;
  createSandboxGroup.mockResolvedValue({
    __typename: "SandboxGroup",
    id: "sbg-returned-id",
    name: "ci",
    region: "oregon",
    isDefault: true,
    concurrencyLimit: 1000,
  });
  createProject.mockResolvedValue("prj-returned-id");
  run.mockReset();
  moveTargets.current = [];
  for (const set of [setServices, setDatabases, setKeyValues]) {
    set.mockReset();
    set.mockResolvedValue(true);
  }
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("HomePage", () => {
  it("renders ungrouped resources together with a Type column", async () => {
    servicesState.services = [svc({ id: "hello-go", name: "hello-go" })];
    databasesState.databases = [db({ id: "shop-db", name: "shop-db" })];
    keyValuesState.keyValues = [
      kv({ id: "sessions-cache", name: "sessions-cache" }),
    ];

    renderHomePage();

    const table = await screen.findByRole("table");
    expect(within(table).getByText("hello-go")).toBeInTheDocument();
    expect(within(table).getByText("shop-db")).toBeInTheDocument();
    expect(within(table).getByText("sessions-cache")).toBeInTheDocument();

    // Each row shows its specific resource type icon with its localized label
    // as both tooltip and accessible name (w4/047, w3/m721).
    expect(
      within(table).getByRole("columnheader", { name: "Service Name" }),
    ).toBeInTheDocument();
    expect(
      within(table).getByRole("img", { name: "Web Service" }),
    ).toBeInTheDocument();
    expect(
      within(table).getByRole("img", { name: "Postgres" }),
    ).toBeInTheDocument();
    expect(
      within(table).getByRole("img", { name: "Key Value" }),
    ).toBeInTheDocument();

    // each row still links to its own kind's detail page
    expect(within(table).getByText("hello-go").closest("a")).toHaveAttribute(
      "href",
      "/services/hello-go",
    );
    expect(within(table).getByText("shop-db").closest("a")).toHaveAttribute(
      "href",
      "/databases/shop-db",
    );
    expect(
      within(table).getByText("sessions-cache").closest("a"),
    ).toHaveAttribute("href", "/keyvalue/sessions-cache");

    // one actions trigger per row, each naming its own resource (w4/511)
    const triggers = within(table).getAllByRole("button", {
      name: /^Actions for /,
    });
    expect(triggers).toHaveLength(3);
    expect(
      new Set(triggers.map((b) => b.getAttribute("aria-label"))).size,
    ).toBe(3);
  });

  // w4/m550: Render moves ungrouped services in bulk from the workspace's
  // service list. Two services and a database land in the chosen environment,
  // each kind in one write that keeps the environment's existing members.
  it("moves selected ungrouped resources into a workspace environment", async () => {
    servicesState.services = [
      svc({ id: "api", name: "api" }),
      svc({ id: "worker", name: "worker", type: "background_worker" }),
      svc({ id: "docs", name: "docs" }),
    ];
    databasesState.databases = [db({ id: "shop-db", name: "shop-db" })];
    const production: EnvironmentView = {
      id: "env-prod",
      projectId: "prj-shop",
      name: "Production",
      ownerId: "tea-test",
      createdAt: null,
      serviceIds: ["already-there"],
      databaseIds: [],
      keyValueIds: [],
      envGroupIds: [],
      protectedStatus: "unprotected",
      networkIsolationEnabled: false,
      ipAllowListEntries: [],
    };
    moveTargets.current = [
      { environment: production, label: "Shop / Production" },
    ];
    const user = userEvent.setup();
    renderHomePage();

    const table = await screen.findByRole("table");
    await user.click(
      within(table).getByRole("checkbox", { name: "Select api" }),
    );
    await user.click(
      within(table).getByRole("checkbox", { name: "Select worker" }),
    );
    await user.click(
      within(table).getByRole("checkbox", { name: "Select shop-db" }),
    );
    expect(screen.getByText("Selected: 3")).toBeInTheDocument();

    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(screen.getByRole("option", { name: "Shop / Production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    expect(setServices).toHaveBeenCalledTimes(1);
    expect(setServices).toHaveBeenCalledWith("env-prod", "Production", [
      "already-there",
      "api",
      "worker",
    ]);
    expect(setDatabases).toHaveBeenCalledWith("env-prod", "Production", [
      "shop-db",
    ]);
    expect(setKeyValues).not.toHaveBeenCalled();
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  it("renders a project card linking to the project's own page", async () => {
    servicesState.services = [svc({ id: "grouped-svc", name: "grouped-svc" })];
    databasesState.databases = [
      db({ id: "ungrouped-db", name: "ungrouped-db" }),
    ];
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: ["grouped-svc"],
        databaseIds: [],
        keyValueIds: [],
      },
    ];

    renderHomePage();

    const card = (await screen.findByText("storefront")).closest("a");
    expect(card).toHaveAttribute("href", "/project/prj-1");
    // healthy (Running) service in the project -> the green status line
    expect(
      within(card!).getByText("All resources running"),
    ).toBeInTheDocument();

    // the ungrouped database still shows in the ungrouped table, not the card
    expect(screen.getByText("ungrouped-db")).toBeInTheDocument();
    expect(screen.getByText("Ungrouped Resources")).toBeInTheDocument();
  });

  it("shows an unhealthy count on a project card when a resource needs attention", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: [],
        databaseIds: ["broken-db"],
        keyValueIds: [],
      },
    ];
    databasesState.databases = [db({ id: "broken-db", status: "unavailable" })];

    renderHomePage();

    const card = (await screen.findByText("storefront")).closest("a");
    expect(
      within(card!).getByText("1 resource needs attention"),
    ).toBeInTheDocument();
  });

  it("shows an in-progress count instead of an attention warning while a resource is building", async () => {
    projectsState.projects = [
      {
        id: "prj-1",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: ["building-svc"],
        databaseIds: [],
        keyValueIds: [],
      },
    ];
    servicesState.services = [svc({ id: "building-svc", phase: "Building" })];

    renderHomePage();

    const card = (await screen.findByText("storefront")).closest("a");
    expect(
      within(card!).getByText("1 resource in progress"),
    ).toBeInTheDocument();
    expect(
      within(card!).queryByText("1 resource needs attention"),
    ).not.toBeInTheDocument();
  });

  it("shows skeleton placeholders while loading with no data", async () => {
    servicesState.loading = true;
    renderHomePage();

    await screen.findByText("Overview");
    expect(
      screen.queryByRole("button", { name: /^Actions for / }),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("No resources yet")).not.toBeInTheDocument();
    expect(
      screen.queryByText("Couldn't load resources"),
    ).not.toBeInTheDocument();
  });

  it("shows an error card when a query fails with no data", async () => {
    servicesState.error = new Error("network down");
    renderHomePage();

    expect(
      await screen.findByText("Couldn't load resources"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows an empty state when there are no resources or projects", async () => {
    renderHomePage();

    expect(await screen.findByText("No resources yet")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  // ADR075 D1+D2: the empty workspace offers its next step instead of dead text.
  it("offers the create-service action and the getting-started card on an empty workspace", async () => {
    renderHomePage();

    expect(
      await screen.findByRole("link", { name: "Create a service" }),
    ).toHaveAttribute("href", "/web/new");
    expect(screen.getByTestId("getting-started-card")).toBeInTheDocument();
  });

  // AGENTS.md skeleton rule (w3/m176 t004): a workspace last seen empty
  // previews the getting-started layout, not the resource list.
  it("remembers an empty workspace and previews its layout while loading", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    const first = renderHomePage();
    await screen.findByText("No resources yet");
    expect(window.localStorage.getItem("bex.overviewShape.tea-test")).toBe(
      "empty",
    );
    first.unmount();

    servicesState.loading = true;
    const { container } = renderHomePage();
    await screen.findByText("Overview");
    expect(
      container.querySelector('[data-skeleton-region="getting-started"]'),
    ).not.toBeNull();
    expect(
      container.querySelector('[data-skeleton-region="empty-state"]'),
    ).not.toBeNull();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("omits the card from the preview once the card was dismissed", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    window.localStorage.setItem("bex.overviewShape.tea-test", "empty");
    window.localStorage.setItem("bex.gettingStarted.dismissed.tea-test", "1");
    servicesState.loading = true;
    const { container } = renderHomePage();
    await screen.findByText("Overview");
    expect(
      container.querySelector('[data-skeleton-region="getting-started"]'),
    ).toBeNull();
    expect(
      container.querySelector('[data-skeleton-region="empty-state"]'),
    ).not.toBeNull();
  });

  it("records a workspace with resources as populated, with its counts", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    window.localStorage.setItem("bex.overviewShape.tea-test", "empty");
    servicesState.services = [svc({ id: "hello-go", name: "hello-go" })];
    renderHomePage();
    // No projects, one ungrouped row (w3/047).
    await waitFor(() =>
      expect(window.localStorage.getItem("bex.overviewShape.tea-test")).toBe(
        "populated:0:1",
      ),
    );
  });

  // w3/047: the preview draws the remembered number of project cards and
  // ungrouped rows, so a small workspace does not jump on every visit.
  it("previews the remembered project cards and rows while loading", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    window.localStorage.setItem("bex.overviewShape.tea-test", "populated:2:3");
    const { container } = render(<OverviewPageSkeleton />);
    const projects = container.querySelector(
      '[data-skeleton-region="projects"]',
    );
    expect(
      projects?.querySelectorAll('[data-skeleton-item="project-card"]'),
    ).toHaveLength(2);
    expect(
      projects?.querySelectorAll('[data-skeleton-item="new-project-card"]'),
    ).toHaveLength(1);
    const resources = container.querySelector(
      '[data-skeleton-region="resources"]',
    );
    expect(
      resources?.querySelectorAll('[data-skeleton-item="resource-row"]'),
    ).toHaveLength(3);
  });

  it("bounds the preview: an unknown or legacy value shows 2 + 2, huge counts are capped", () => {
    vi.stubGlobal("localStorage", memoryStorage());
    const count = (value: string, item: string) => {
      window.localStorage.setItem("bex.overviewShape.tea-test", value);
      const { container, unmount } = render(<OverviewPageSkeleton />);
      const n = container.querySelectorAll(
        `[data-skeleton-item="${item}"]`,
      ).length;
      unmount();
      return n;
    };
    expect(count("populated", "project-card")).toBe(2);
    expect(count("populated", "resource-row")).toBe(2);
    expect(count("populated:999999:999999", "project-card")).toBe(6);
    expect(count("populated:999999:999999", "resource-row")).toBe(8);
  });

  it("omits the resource table from the preview when there were no ungrouped rows", () => {
    vi.stubGlobal("localStorage", memoryStorage());
    window.localStorage.setItem("bex.overviewShape.tea-test", "populated:1:0");
    const { container } = render(<OverviewPageSkeleton />);
    expect(
      container.querySelector('[data-skeleton-region="resources"]'),
    ).toBeNull();
  });
});

// w1/m45: the URL owns the create dialogs, so Render's New-menu aliases
// (`/new/project`) can land straight in them.
describe("URL-owned create dialogs (w1/m45)", () => {
  // Postgres has Render's full create page now; a saved `?new=database` link
  // lands there, signing in on the way as any create page does.
  it("sends the old ?new=database link to the Postgres create page", async () => {
    const rootRoute = createRootRoute();
    const indexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: HomePage,
      validateSearch: Route.options.validateSearch,
      // The real route's beforeLoad, typed for the app's root context.
      beforeLoad: (ctx) => Route.options.beforeLoad?.(ctx as never),
    });
    const newDatabaseRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/new/database",
      component: () => <p>Postgres create page</p>,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([indexRoute, newDatabaseRoute]),
      history: createMemoryHistory({ initialEntries: ["/?new=database"] }),
      context: { client: {} as never, session: null },
    });
    render(<RouterProvider router={router} />);
    expect(await screen.findByText("Postgres create page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/new/database");
    expect(router.state.location.search).toEqual({});
  });

  it("?new=project opens the project create dialog", async () => {
    renderHomePage("/?new=project");
    expect(await screen.findByText("New Project")).toBeInTheDocument();
  });

  it("?new=sandbox-group opens the sandbox group create dialog (w22/m311)", async () => {
    renderHomePage("/?new=sandbox-group");
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("New Sandbox Group")).toBeInTheDocument();
    // A name only: bex-api places the group in the platform's region (w32/016).
    expect(within(dialog).getByLabelText("Name")).toBeInTheDocument();
    expect(within(dialog).queryByLabelText("Region")).not.toBeInTheDocument();
  });

  it("plain / opens no dialog", () => {
    renderHomePage("/");
    expect(screen.queryByText("New Project")).not.toBeInTheDocument();
    expect(screen.queryByText("New Sandbox Group")).not.toBeInTheDocument();
  });

  // w22/m311: Render's "+ New > Sandbox Group". The overview's own New menu
  // lists it beside the other creates and opens the same URL-owned dialog.
  it("lists Sandbox Group in the New menu and opens its dialog through the URL", async () => {
    const user = userEvent.setup();
    const { router } = renderHomePage("/");

    // The overview's own menu, beside its heading — the top bar has another.
    const heading = await screen.findByRole("heading", { level: 1 });
    await user.click(
      within(heading.closest<HTMLElement>("[data-page-header]")!).getByRole(
        "button",
        { name: "New" },
      ),
    );
    const items = (await screen.findAllByRole("menuitem")).map(
      (item) => item.textContent,
    );
    // Flat, as Render's New menu (2026-11-21): the create types, then the
    // overview's own dialogs.
    expect(items).toEqual([
      "Static Site",
      "Web Service",
      "Private Service",
      "Background Worker",
      "Cron Job",
      "Postgres",
      "Key Value",
      "New Project",
      "New Sandbox Group",
    ]);
    await user.click(
      screen.getByRole("menuitem", { name: "New Sandbox Group" }),
    );

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", { name: "New Sandbox Group" }),
    ).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ new: "sandbox-group" });
  });

  it("confirms a created sandbox group in place and closes back to a clean URL", async () => {
    const user = userEvent.setup();
    const { router } = renderHomePage("/?new=sandbox-group");

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "ci");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Sandbox Group" }),
    );

    // No environment chosen: the dialog passes null (w22/m412).
    expect(createSandboxGroup).toHaveBeenCalledWith("ci", null);
    expect(
      await within(dialog).findByText("sbg-returned-id"),
    ).toBeInTheDocument();
    // No list or detail page exists for a group, so it stays on the overview.
    expect(router.state.location.pathname).toBe("/");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(router.state.location.search).toEqual({}));
    expect(router.state.location.pathname).toBe("/");
  });

  it("keeps the sandbox group form and route in place when create fails", async () => {
    createSandboxGroup.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    const { router } = renderHomePage("/?new=sandbox-group");

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "ci");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Sandbox Group" }),
    );

    await waitFor(() => expect(createSandboxGroup).toHaveBeenCalled());
    expect(router.state.location.search).toEqual({ new: "sandbox-group" });
    expect(within(dialog).getByLabelText("Name")).toHaveValue("ci");
  });

  it("lands a new Project on the returned immutable id after closing its search dialog", async () => {
    const user = userEvent.setup();
    const { router } = renderHomePage("/?new=project");

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "Friendly project");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Project" }),
    );

    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/project/prj-returned-id"),
    );
    expect(router.state.location.search).toEqual({});
    expect(projectsState.refetch).toHaveBeenCalled();
  });

  it("keeps the Project form and route in place when create fails", async () => {
    createProject.mockResolvedValueOnce(null);
    const user = userEvent.setup();
    const { router } = renderHomePage("/?new=project");

    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "Friendly project");
    await user.click(
      within(dialog).getByRole("button", { name: "Create Project" }),
    );

    await waitFor(() => expect(createProject).toHaveBeenCalled());
    expect(router.state.location.pathname).toBe("/");
    expect(router.state.location.search).toEqual({ new: "project" });
    expect(within(dialog).getByLabelText("Name")).toHaveValue(
      "Friendly project",
    );
  });
});

// w3/146: Render's root router table mounts its home page component on `*`
// and `/services` alongside `/`, keeping the URL in place.
describe("Render home fallbacks (/services and /*, w3/146)", () => {
  function renderFallbackHome(initialPath: string) {
    const rootRoute = createRootRoute();
    const indexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: HomePage,
      validateSearch: Route.options.validateSearch,
    });
    const servicesIndexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/",
      component: HomePage,
      validateSearch: ServicesIndexRoute.options.validateSearch,
    });
    const splatRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/$",
      component: HomePage,
      validateSearch: SplatRoute.options.validateSearch,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([
        indexRoute,
        servicesIndexRoute,
        splatRoute,
      ]),
      history: createMemoryHistory({ initialEntries: [initialPath] }),
      context: { client: {} as never, session: null },
    });
    return { ...render(<RouterProvider router={router} />), router };
  }

  function renderFallbackBeforeLoad(
    initialPath: string,
    authenticated: boolean,
  ) {
    const rootRoute = createRootRoute();
    const servicesIndexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/",
      component: () => <p>Home rendered</p>,
      validateSearch: ServicesIndexRoute.options.validateSearch,
      beforeLoad: (ctx) =>
        ServicesIndexRoute.options.beforeLoad?.(ctx as never),
    });
    const splatRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/$",
      component: () => <p>Home rendered</p>,
      validateSearch: SplatRoute.options.validateSearch,
      beforeLoad: (ctx) => SplatRoute.options.beforeLoad?.(ctx as never),
    });
    const loginRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/auth/login",
      component: () => <p>Login destination</p>,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([
        servicesIndexRoute,
        splatRoute,
        loginRoute,
      ]),
      history: createMemoryHistory({ initialEntries: [initialPath] }),
      context: {
        client: {} as never,
        session: authenticated ? ({ id: "sess-1" } as never) : null,
      },
    });
    return { ...render(<RouterProvider router={router} />), router };
  }

  it.each([
    ["/services", "/services"],
    ["/no-such-page", "/no-such-page"],
    ["/no-such-page/deep", "/no-such-page/deep"],
  ])(
    "draws the home page for %s while keeping the URL",
    async (initialPath, expectedPathname) => {
      servicesState.services = [svc({ id: "hello-go", name: "hello-go" })];
      const { router } = renderFallbackHome(initialPath);

      expect(
        await screen.findByRole("heading", { level: 1, name: "Overview" }),
      ).toBeInTheDocument();
      expect(await screen.findByText("hello-go")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(expectedPathname);
      expect(screen.queryByText("404")).not.toBeInTheDocument();
    },
  );

  it.each(["/services", "/no-such-page"])(
    "opens and closes the New Project dialog on %s without changing pathname",
    async (initialPath) => {
      const user = userEvent.setup();
      const { router } = renderFallbackHome(initialPath);

      const heading = await screen.findByRole("heading", {
        level: 1,
        name: "Overview",
      });
      await user.click(
        within(heading.closest<HTMLElement>("[data-page-header]")!).getByRole(
          "button",
          { name: "New" },
        ),
      );
      await user.click(
        await screen.findByRole("menuitem", { name: "New Project" }),
      );

      expect(await screen.findByRole("dialog")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(initialPath);
      expect(router.state.location.search).toEqual({ new: "project" });

      await user.keyboard("{Escape}");
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );
      expect(router.state.location.pathname).toBe(initialPath);
      expect(router.state.location.search).toEqual({});
    },
  );

  it.each(["/services", "/no-such-page"])(
    "requires authentication on %s and preserves next",
    async (initialPath) => {
      const { router } = renderFallbackBeforeLoad(initialPath, false);

      expect(await screen.findByText("Login destination")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/auth/login");
      expect(router.state.location.search).toMatchObject({ next: initialPath });
    },
  );

  it.each(["/services", "/no-such-page"])(
    "admits an authenticated visitor on %s without redirecting",
    async (initialPath) => {
      const { router } = renderFallbackBeforeLoad(initialPath, true);

      expect(await screen.findByText("Home rendered")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(initialPath);
    },
  );

  it("mounts both /services/ and /$ inside dashboard chrome", () => {
    expect(ServicesIndexRoute.options.staticData).toEqual({ chrome: true });
    expect(SplatRoute.options.staticData).toEqual({ chrome: true });
  });
});
