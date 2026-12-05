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
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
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
const setGroupsEnvironment = vi.fn();
vi.mock(
  "@/features/sandbox-groups/hooks/use-set-sandbox-group-environment",
  () => ({
    useSetSandboxGroupEnvironment: () => ({
      setGroupsEnvironment,
      busyId: null,
    }),
  }),
);
// The workspace's sandbox groups: those in no environment are ungrouped rows,
// as on Render's home page (w22/031).
const sandboxGroupsState = vi.hoisted(() => ({
  groups: [] as SandboxGroupItem[],
  loading: false,
}));
vi.mock(
  "@/features/sandbox-groups/hooks/use-sandbox-groups",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/sandbox-groups/hooks/use-sandbox-groups")
    >()),
    useSandboxGroups: () => ({
      ...sandboxGroupsState,
      error: undefined,
      refetch: vi.fn(),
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

function sandboxGroup(
  id: string,
  name: string,
  environmentId: string | null,
  isDefault = false,
): SandboxGroupItem {
  return {
    __typename: "SandboxGroup",
    id,
    name,
    ownerId: "tea-test",
    region: "oregon",
    isDefault,
    environmentId,
    concurrencyLimit: 1000,
    createdAt: null,
    updatedAt: null,
  };
}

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
  sandboxGroupsState.groups = [];
  sandboxGroupsState.loading = false;
  setGroupsEnvironment.mockReset();
  setGroupsEnvironment.mockImplementation(
    async (_environment: unknown, moves: Array<{ id: string }>) =>
      new Set(moves.map((move) => move.id)),
  );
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
    expect(setGroupsEnvironment).toHaveBeenCalledWith(production, []);
    expect(screen.getByText("Selected: 0")).toBeInTheDocument();
  });

  // w22/031: Render's home page appends the workspace's sandbox groups that
  // are in no environment to its ungrouped table.
  it("lists the sandbox groups in no environment among the ungrouped resources", async () => {
    servicesState.services = [svc({ id: "api", name: "api" })];
    sandboxGroupsState.groups = [
      sandboxGroup("sbg-default", "default", null, true),
      sandboxGroup("sbg-placed", "placed", "env-prod"),
    ];

    renderHomePage();

    const table = await screen.findByRole("table");
    const row = within(table).getByRole("row", { name: /default/ });
    expect(within(row).getByText("default").closest("a")).toHaveAttribute(
      "href",
      "/sandbox-groups/sbg-default",
    );
    expect(
      within(row).getByRole("img", { name: "Sandbox Group" }),
    ).toBeInTheDocument();
    expect(within(row).getByText("Default")).toBeInTheDocument();
    expect(within(row).getByText("Ready")).toBeInTheDocument();
    expect(
      within(row).getByRole("checkbox", { name: "Select default" }),
    ).toBeInTheDocument();
    // No row menu, but its slot stays, so the row is as tall as a service's
    // and the preview's rows.
    expect(within(row).queryByRole("button")).toBeNull();
    expect(row.querySelector("[data-touch-spacer]")).not.toBeNull();
    // A group in an environment is its project's, not ungrouped.
    expect(within(table).queryByText("placed")).toBeNull();
    expect(within(table).getAllByRole("row")).toHaveLength(3);
  });

  it("moves a selected sandbox group into a workspace environment with the services", async () => {
    servicesState.services = [svc({ id: "api", name: "api" })];
    sandboxGroupsState.groups = [
      sandboxGroup("sbg-default", "default", null, true),
      sandboxGroup("sbg-batch", "batch", null),
    ];
    moveTargets.current = [
      { environment: production, label: "Shop / Production" },
    ];
    // The second group's write is refused: it stays selected for a retry.
    setGroupsEnvironment.mockResolvedValue(new Set(["sbg-default"]));
    const user = userEvent.setup();
    renderHomePage();

    const table = await screen.findByRole("table");
    await user.click(
      within(table).getByRole("checkbox", {
        name: "Select all visible resources",
      }),
    );
    expect(screen.getByText("Selected: 3")).toBeInTheDocument();
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    // No project page, so no workspace item: an ungrouped row is in none.
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Shop / Production"]);
    await user.click(screen.getByRole("option", { name: "Shop / Production" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    expect(setServices).toHaveBeenCalledWith("env-prod", "Production", [
      "already-there",
      "api",
    ]);
    expect(setGroupsEnvironment).toHaveBeenCalledTimes(1);
    expect(setGroupsEnvironment).toHaveBeenCalledWith(production, [
      { id: "sbg-default", name: "default" },
      { id: "sbg-batch", name: "batch" },
    ]);
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
    expect(
      within(table).getByRole("checkbox", { name: "Select batch" }),
    ).toBeChecked();
  });

  it("shows a workspace whose only resource is an ungrouped sandbox group, not the empty state", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    sandboxGroupsState.groups = [
      sandboxGroup("sbg-default", "default", null, true),
    ];

    renderHomePage();

    const table = await screen.findByRole("table");
    expect(within(table).getByText("default")).toBeInTheDocument();
    expect(screen.queryByText("No resources yet")).toBeNull();
    expect(screen.queryByTestId("getting-started-card")).toBeNull();
    // Its skeleton previews the row the page draws (w3/047).
    await waitFor(() =>
      expect(window.localStorage.getItem("bex.overviewShape.tea-test")).toBe(
        "populated:0:1",
      ),
    );
  });

  it("waits for the sandbox groups before deciding the workspace is empty", async () => {
    vi.stubGlobal("localStorage", memoryStorage());
    window.localStorage.setItem("bex.overviewShape.tea-test", "populated:0:1");
    sandboxGroupsState.loading = true;

    const { container } = renderHomePage();

    await screen.findByText("Overview");
    expect(screen.queryByText("No resources yet")).toBeNull();
    expect(
      container.querySelectorAll('[data-skeleton-item="resource-row"]'),
    ).toHaveLength(1);
    // Nothing was recorded from a page still reading its groups.
    expect(window.localStorage.getItem("bex.overviewShape.tea-test")).toBe(
      "populated:0:1",
    );
  });

  it("keeps the preview while the services are unread, though the groups answered", async () => {
    servicesState.loading = true;
    sandboxGroupsState.groups = [
      sandboxGroup("sbg-default", "default", null, true),
    ];

    const { container } = renderHomePage();

    await screen.findByText("Overview");
    // A table of groups alone would grow once the services answer.
    expect(
      container.querySelector('[data-skeleton-region="resources"]'),
    ).not.toBeNull();
    expect(screen.queryByText("default")).toBeNull();
    expect(screen.queryByText("No resources yet")).toBeNull();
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

  // the skeleton rule (w3/m176 t004): a workspace last seen empty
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

  it("sends the old ?new=sandbox-group link to the Sandbox Group create page (w3/156)", async () => {
    const rootRoute = createRootRoute();
    const indexRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: HomePage,
      validateSearch: Route.options.validateSearch,
      beforeLoad: (ctx) => Route.options.beforeLoad?.(ctx as never),
    });
    const newSandboxGroupRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: "/sandbox-group/new",
      component: () => <p>Sandbox Group create page</p>,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([indexRoute, newSandboxGroupRoute]),
      history: createMemoryHistory({
        initialEntries: ["/?new=sandbox-group&projectId=prj-1"],
      }),
      context: { client: {} as never, session: null },
    });
    render(<RouterProvider router={router} />);
    expect(
      await screen.findByText("Sandbox Group create page"),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/sandbox-group/new");
    expect(router.state.location.search).toEqual({ projectId: "prj-1" });
  });

  it("plain / opens no dialog", () => {
    renderHomePage("/");
    expect(screen.queryByText("New Project")).not.toBeInTheDocument();
    expect(screen.queryByText("New Sandbox Group")).not.toBeInTheDocument();
  });

  // w3/156: Render's "+ New > Sandbox Group" links to `/sandbox-group/new`.
  it("lists Sandbox Group in the New menu and links to /sandbox-group/new", async () => {
    const user = userEvent.setup();
    renderHomePage("/");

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
    expect(
      screen.getByRole("menuitem", { name: "New Sandbox Group" }),
    ).toHaveAttribute("href", "/sandbox-group/new");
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
